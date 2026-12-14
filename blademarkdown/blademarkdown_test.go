package blademarkdown_test

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/bowerbird-si/goblade"
	blade "github.com/bowerbird-si/goblade/laravel"
	"github.com/bowerbird-si/laravel-go-markdown"
	"github.com/bowerbird-si/laravel-go-markdown/blademarkdown"
	"github.com/bowerbird-si/laravel-go-markdown/laravelmarkdown"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

type printable string

func (p printable) String() string { return string(p) }

func TestDirectiveIndentationAndInlineHelper(t *testing.T) {
	loader := goblade.MemoryLoader(map[string]string{
		"dir":    "<div>\n    @markdown\n    foo\n    bar\n\n        baz\n\n    bat\n    @endmarkdown\n</div>\n",
		"bad":    "<div>\n    @markdown\n    foo\n\n  baz\n    @endmarkdown\n</div>\n",
		"qux":    "@markdown\n# {{ title }}\n@endmarkdown",
		"inline": "{{ markdown(text) }}",
	})
	env := goblade.New(append(blademarkdown.Options(nil), goblade.WithLoader(loader))...)
	for _, tc := range []struct {
		name, want string
		data       map[string]any
	}{
		{name: "dir", want: "<div>\n    <p>foo\nbar</p>\n<pre><code>baz\n</code></pre>\n<p>bat</p>\n</div>\n"},
		{name: "bad", want: "<div>\n    <pre><code>foo\n</code></pre>\n<p>baz</p>\n</div>\n"},
		{name: "qux", want: "<h1>Qux</h1>\n", data: map[string]any{"title": "Qux"}},
		{name: "inline", want: "<h1>Baz</h1>\n", data: map[string]any{"text": "# Baz"}},
		{name: "inline", want: "<h1>Stringer</h1>\n", data: map[string]any{"text": printable("# Stringer")}},
		{name: "inline", want: "<h1>HTML</h1>\n", data: map[string]any{"text": goblade.TrustedHTML("# HTML")}},
	} {
		got, err := env.Render(tc.name, tc.data)
		if err != nil || got != tc.want {
			t.Errorf("%s: %q, %v, want %q", tc.name, got, err, tc.want)
		}
	}
	if _, err := env.Render("inline", map[string]any{"text": 42}); err == nil {
		t.Error("inline markdown accepted a number")
	}
}

func TestDirectiveDeferredParentBehavior(t *testing.T) {
	loader := goblade.MemoryLoader(map[string]string{
		"layout":  "@section('body')Parent @show",
		"inside":  "@extends('layout')@section('body')@markdown\n@parent\n\n**Child**\n@endmarkdown\n@endsection",
		"outside": "@extends('layout')@section('body')@parent @markdown\n**Child**\n@endmarkdown\n@endsection",
	})
	env := goblade.New(goblade.WithLoader(loader), blademarkdown.DirectiveOption(nil))
	for name, want := range map[string]string{
		"inside": "<p><strong>Child</strong></p>\n", "outside": "Parent  <p><strong>Child</strong></p>\n",
	} {
		got, err := env.Render(name, nil)
		if err != nil || got != want {
			t.Errorf("%s: %q, %v, want %q", name, got, err, want)
		}
	}
}

func TestBladeSafeDefaults(t *testing.T) {
	env := goblade.New(blademarkdown.Options(nil)...)
	const text = "**safe** <img src=x onerror=alert(1)> [x](javascript:x) @include('missing')"
	const want = "<p><strong>safe</strong>  <a>x</a></p>\n"
	got, err := env.RenderString("@markdown\n**safe** <img src=x onerror=alert(1)> [x](javascript:x)\n@endmarkdown", nil)
	if err != nil || got != want {
		t.Fatalf("block: %q, %v", got, err)
	}
	got, err = env.RenderString("{{ markdown(untrusted) }}", map[string]any{"untrusted": text})
	if err != nil || !strings.Contains(got, "<p><strong>safe</strong>  <a>x</a> @include(") ||
		strings.Contains(got, "<img") || strings.Contains(got, "javascript:") {
		t.Fatalf("inline: %q, %v", got, err)
	}
}

type viewCase struct {
	ID    string
	Input string
	Data  map[string]any
	Out   []string
}

func loadViewCases(t *testing.T) map[string]viewCase {
	t.Helper()
	cases := make(map[string]viewCase)
	for _, name := range []string{"cases", "fixtures"} {
		file, err := os.Open("../testdata/conformance/" + name + "/views.json")
		if err != nil {
			t.Fatal(err)
		}
		var payload struct{ Cases []viewCase }
		err = json.NewDecoder(file).Decode(&payload)
		_ = file.Close()
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range payload.Cases {
			if name == "fixtures" {
				entry := cases[row.ID]
				entry.Out = row.Out
				cases[row.ID] = entry
			} else {
				cases[row.ID] = row
			}
		}
	}
	for _, id := range []string{"blade-md", "plain-md", "php-md"} {
		if row := cases[id]; row.Input == "" || len(row.Out) != 1 {
			t.Fatalf("missing view fixture %s", id)
		}
	}
	return cases
}

func TestBladeMarkdownViewsFixturesAndPHPDivergence(t *testing.T) {
	cases := loadViewCases(t)
	plain, compound, php := cases["plain-md"], cases["blade-md"], cases["php-md"]
	source := strings.ReplaceAll(compound.Input, "$title", "title") // Use Goblade’s native variable syntax.
	files := fstest.MapFS{
		"guide/title.md.blade.html":  {Data: []byte(source)},
		"guide/title.md.blade.php":   {Data: []byte(source)},
		"guide/layout.md.blade.html": {Data: []byte("@extends('layout')@section('body')# {{ shared() }} {{ title }}@endsection")},
		"php.md.php":                 {Data: []byte(php.Input)},
	}
	env := goblade.New(
		goblade.WithLoader(goblade.ChainLoader([]goblade.Loader{
			blademarkdown.FSLoader(files),
			goblade.MemoryLoader(map[string]string{"layout": "@yield('body')"}),
		}, nil)),
		goblade.WithShare("shared", func() string { return "Shared" }),
	)
	compiler := laravelmarkdown.NewCommonMarkCompiler(nil, nil, "")
	if html, err := compiler.CompileFS(fstest.MapFS{"plain.md": {Data: []byte(plain.Input)}}, "plain.md"); err != nil || html != plain.Out[0] {
		t.Fatalf("plain-md: %q, %v", html, err)
	}
	engine := blademarkdown.NewEngine(env, nil, blademarkdown.WithCompiler(compiler))
	for name, want := range map[string]string{
		"guide.title.md.blade.html":  compound.Out[0],
		"guide.title.md.blade.php":   compound.Out[0],
		"guide.layout.md.blade.html": "<h1>Shared Bar &amp; Oak</h1>\n",
	} {
		if html, err := engine.Render(name, compound.Data); err != nil || html != want {
			t.Errorf("%s: %q, %v, want %q", name, html, err, want)
		}
	}
	if html, err := engine.Render("php.md.php", php.Data); !errors.Is(err, markdown.ErrViewNotFound) || html != "" || php.Out[0] != "<h1>Foo</h1>\n" {
		t.Fatalf("php-md: %q, %v, PHP rendered %q", html, err, php.Out[0])
	}
	for _, invalid := range []string{"guide..title.md.blade.html", "../guide/title.md.blade.html", "missing.md.blade.php"} {
		if _, err := engine.Render(invalid, nil); !errors.Is(err, markdown.ErrViewNotFound) {
			t.Errorf("render %q: %v", invalid, err)
		}
	}
}

func TestLaravelAndGobladeUseApplicationMarkdown(t *testing.T) {
	files := fstest.MapFS{
		"page.md.blade.html": {Data: []byte("# {{ config('app.name') }} {{ title }}")},
	}
	app, err := laravel.New(laravel.Options{
		Env:    config.NewEnv(map[string]string{"APP_BASE_PATH": t.TempDir(), "SESSION_DRIVER": "memory", "APP_URL": "https://example.test"}),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Remove(middleware.EncryptCookies{})
		},
		Packages: []laravel.Package{
			laravelmarkdown.New(func(c *laravelmarkdown.Config) {
				c.Extensions = []func(*markdown.Environment){func(env *markdown.Environment) {
					env.AddRenderer(markdown.NodeHeading, markdown.NodeRendererFunc(func(node *markdown.Node, ctx *markdown.RenderContext) (string, bool, error) {
						body, err := ctx.RenderChildren(node)
						return "<h2>" + body + "</h2>", true, err
					}), 10)
				}}
			}),
			blade.Package(
				blademarkdown.LaravelOptions(nil),
				blade.WithConfig("app.name", "Town Hall"),
				blade.WithPrependedLoader(blademarkdown.FSLoader(files)),
				blade.WithPrependedLoader(goblade.MemoryLoader(map[string]string{
					"helper": "{{ markdown(text) }}",
					"block":  "@markdown\n# Block\n@endmarkdown",
				})),
			),
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/page", func(r *web.Request) *web.Response {
					return blademarkdown.View(r.Context(), "page.md.blade.html", map[string]any{"title": "News"})
				})
				route.Get("/examples", func(r *web.Request) *web.Response {
					ctx := r.Context()
					helper, err := blade.Render(ctx, "helper", map[string]any{"text": "# Inline\n\n<a onclick=x>unsafe</a> [x](javascript:x)"})
					if err != nil {
						return web.Fail(err)
					}
					block, err := blade.Render(ctx, "block", nil)
					if err != nil {
						return web.Fail(err)
					}
					return web.HTML(helper + block)
				})
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Error(err)
		}
	})
	for path, want := range map[string]string{
		"/page":     "<h2>Town Hall News</h2>\n",
		"/examples": "<h2>Inline</h2>\n<p>unsafe <a>x</a></p>\n<h2>Block</h2>\n",
	} {
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest("GET", "https://example.test"+path, nil))
		if rec.Code != 200 || rec.Body.String() != want {
			t.Errorf("%s: status %d, body %q, want %q", path, rec.Code, rec.Body.String(), want)
		}
	}
}

func TestLaravelBladeViewsDisabled(t *testing.T) {
	app, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{"APP_BASE_PATH": t.TempDir(), "MARKDOWN_VIEWS": "false"}),
		Packages: []laravel.Package{
			laravelmarkdown.New(),
			blade.Package(blademarkdown.LaravelOptions(nil), blade.WithPrependedLoader(
				goblade.MemoryLoader(map[string]string{"helper": "{{ markdown('text') }}"}),
			)),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	ctx := app.Context(t.Context())
	for _, render := range []func() (string, error){
		func() (string, error) { return blade.Render(ctx, "helper", nil) },
		func() (string, error) { return blademarkdown.RenderFromContext(ctx, "page.md", nil) },
	} {
		if _, err := render(); err == nil || !strings.Contains(err.Error(), "markdown view integration is disabled") {
			t.Errorf("expected disabled view error, got %v", err)
		}
	}
}
