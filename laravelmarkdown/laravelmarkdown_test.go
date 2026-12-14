package laravelmarkdown_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/bowerbird-si/laravel-go-markdown"
	"github.com/bowerbird-si/laravel-go-markdown/laravelmarkdown"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/view"
)

func bootMarkdown(t *testing.T, opts laravel.Options) context.Context {
	t.Helper()
	app, err := laravel.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Error(err)
		}
	})
	return app.Context(context.Background())
}

func TestPackageDefaultsAndHTMLTemplateFunction(t *testing.T) {
	base := t.TempDir()
	ctx := bootMarkdown(t, laravel.Options{
		Env:      config.NewEnv(map[string]string{"APP_BASE_PATH": base}),
		Packages: []laravel.Package{&laravelmarkdown.Package{}},
		Views:    fstest.MapFS{"page.html": {Data: []byte("{{ markdown . }}")}},
	})
	cfg := laravelmarkdown.ConfigFrom(ctx)
	if cfg.HTMLInput != markdown.HTMLStrip || cfg.AllowUnsafeLinks || !cfg.Views {
		t.Fatalf("unexpected defaults: %v", cfg)
	}
	if !reflect.DeepEqual(cfg.ViewRoots, []string{filepath.Join(base, "resources", "views")}) ||
		cfg.CompiledDirectory != filepath.Join(base, "storage", "framework", "views", "markdown") {
		t.Fatalf("unexpected view paths: %v, %q", cfg.ViewRoots, cfg.CompiledDirectory)
	}
	html, err := view.Render(ctx, "page", "**bold** <img src=x onerror=alert(1)> [x](javascript:x)")
	if err != nil || string(html) != "<p><strong>bold</strong>  <a>x</a></p>\n" {
		t.Fatalf("render: %q, %v", html, err)
	}
}

func TestViewsDisabledKeepsAllBindings(t *testing.T) {
	ctx := bootMarkdown(t, laravel.Options{
		Env:      config.NewEnv(map[string]string{"APP_BASE_PATH": t.TempDir(), "MARKDOWN_VIEWS": "off"}),
		Packages: []laravel.Package{laravelmarkdown.New()},
	})
	if laravelmarkdown.EnvironmentFrom(ctx).Config().Views || laravelmarkdown.ConfigFrom(ctx).Views {
		t.Fatal("views enabled")
	}
	res, err := laravelmarkdown.From(ctx).Convert("foo")
	if err != nil || res.Content() != "<p>foo</p>\n" {
		t.Fatalf("converter: %v, %v", res, err)
	}
	html, err := laravelmarkdown.DirectiveFrom(ctx).Render("foo")
	if err != nil || html != "<p>foo</p>\n" {
		t.Fatalf("directive: %q, %v", html, err)
	}
	if dir := laravelmarkdown.CompilerFrom(ctx).CompiledDirectory(); filepath.Base(dir) != "markdown" {
		t.Fatalf("compiler directory: %q", dir)
	}
	app, err := laravel.New(laravel.Options{
		Env:      config.NewEnv(map[string]string{"APP_BASE_PATH": t.TempDir(), "MARKDOWN_VIEWS": "0"}),
		Packages: []laravel.Package{laravelmarkdown.New()},
		Views:    fstest.MapFS{"page.html": {Data: []byte("{{ markdown . }}")}},
	})
	if app != nil {
		defer app.Close()
	}
	if err == nil || !strings.Contains(err.Error(), `function "markdown" not defined`) {
		t.Fatalf("expected no registered template function, got %v", err)
	}
}

func TestFacadeOverridesAndApplicationExtensions(t *testing.T) {
	roots := []string{"pages"}
	ctx := bootMarkdown(t, laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_BASE_PATH": t.TempDir(), "MARKDOWN_HTML_INPUT": "strip", "MARKDOWN_ALLOW_UNSAFE_LINKS": "true",
		}),
		Packages: []laravel.Package{laravelmarkdown.New(func(c *laravelmarkdown.Config) {
			c.HTMLInput = markdown.HTMLEscape
			c.AllowUnsafeLinks = false
			c.ViewRoots = roots
			c.Extensions = []func(*markdown.Environment){func(env *markdown.Environment) {
				env.AddRenderer(markdown.NodeHeading, markdown.NodeRendererFunc(func(*markdown.Node, *markdown.RenderContext) (string, bool, error) {
					return "<h1>custom</h1>", true, nil
				}), 10)
			}}
		})},
		Views: fstest.MapFS{"page.html": {Data: []byte("{{ markdown . }}")}},
	})
	roots[0] = "changed"
	cfg := laravelmarkdown.ConfigFrom(ctx)
	cfg.ViewRoots[0] = "also changed"
	cfg.Config.Extensions[0] = markdown.ExtensionAutolink
	cfg.Extensions[0] = nil
	env := laravelmarkdown.EnvironmentFrom(ctx)
	env.ConfigMut().HTMLInput = markdown.HTMLAllow
	current := laravelmarkdown.ConfigFrom(ctx)
	if current.ViewRoots[0] != "pages" || current.Config.Extensions[0] != markdown.ExtensionCommonMarkCore ||
		current.Extensions[0] == nil || laravelmarkdown.EnvironmentFrom(ctx).Config().HTMLInput != markdown.HTMLEscape {
		t.Fatalf("configuration was mutated: %v", current)
	}
	for _, input := range []string{"# title", "<em>say</em> [x](javascript:x)"} {
		result, err := laravelmarkdown.Convert(ctx, input)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]string{
			"# title":                        "<h1>custom</h1>\n",
			"<em>say</em> [x](javascript:x)": "<p>&lt;em&gt;say&lt;/em&gt; <a>x</a></p>\n",
		}[input]
		if result.Content() != want {
			t.Fatalf("facade for %q: %q", input, result.Content())
		}
		if html, err := view.Render(ctx, "page", input); err != nil || string(html) != want {
			t.Fatalf("template for %q: %q, %v", input, html, err)
		}
	}
}

func TestMarkdownEnvSettings(t *testing.T) {
	env := map[string]string{
		"APP_BASE_PATH": t.TempDir(), "MARKDOWN_VIEWS": "false", "MARKDOWN_HTML_INPUT": "allow",
		"MARKDOWN_ALLOW_UNSAFE_LINKS": "yes", "MARKDOWN_MAX_NESTING_LEVEL": "unlimited",
		"MARKDOWN_MAX_DELIMITERS_PER_LINE": "12", "MARKDOWN_MAX_PARSE_DEPTH": "42",
		"MARKDOWN_MAX_INPUT_BYTES": "256", "MARKDOWN_EXTENSIONS": "commonmark-core, strikethrough",
		"MARKDOWN_COMPILED_DIR": "rendered", "MARKDOWN_MAX_OUTPUT_BYTES": "512",
	}
	ctx := bootMarkdown(t, laravel.Options{
		Env: config.NewEnv(env), Packages: []laravel.Package{laravelmarkdown.New()},
	})
	cfg := laravelmarkdown.ConfigFrom(ctx)
	if cfg.Views || cfg.HTMLInput != markdown.HTMLAllow || !cfg.AllowUnsafeLinks ||
		cfg.MaxNestingLevel != markdown.Unlimited || cfg.MaxDelimitersPerLine != 12 ||
		cfg.MaxParseDepth != 42 || cfg.MaxInputBytes != 256 || cfg.MaxOutputBytes != 512 || cfg.CompiledDirectory != "rendered" ||
		!reflect.DeepEqual(cfg.Config.Extensions, []markdown.Extension{markdown.ExtensionCommonMarkCore, markdown.ExtensionStrikethrough}) {
		t.Fatalf("unexpected environment config: %v", cfg)
	}
	if cfg.GoString() != cfg.String() || cfg.LogValue().String() != cfg.String() || !strings.Contains(cfg.String(), "MaxOutputBytes:512") {
		t.Fatal("configuration log representations disagree")
	}
}

func TestMarkdownEnvFailsClosed(t *testing.T) {
	for name, bad := range map[string]string{
		"MARKDOWN_VIEWS": "maybe", "MARKDOWN_HTML_INPUT": "raw", "MARKDOWN_ALLOW_UNSAFE_LINKS": "sure",
		"MARKDOWN_MAX_NESTING_LEVEL": "-1", "MARKDOWN_MAX_DELIMITERS_PER_LINE": "1.5",
		"MARKDOWN_MAX_PARSE_DEPTH": "0", "MARKDOWN_MAX_INPUT_BYTES": "-1", "MARKDOWN_MAX_OUTPUT_BYTES": "0",
		"MARKDOWN_EXTENSIONS": "table, unknown", "MARKDOWN_COMPILED_DIR": "../elsewhere",
	} {
		t.Run(name, func(t *testing.T) {
			app, err := laravel.New(laravel.Options{
				Env: config.NewEnv(map[string]string{"APP_BASE_PATH": t.TempDir(), name: bad}),
				Packages: []laravel.Package{laravelmarkdown.New(func(c *laravelmarkdown.Config) {
					*c = laravelmarkdown.DefaultConfig()
				})},
			})
			if app != nil {
				defer app.Close()
			}
			if !errors.Is(err, markdown.ErrConfig) || !strings.Contains(err.Error(), name) {
				t.Fatalf("expected typed error naming %s, got %v", name, err)
			}
		})
	}
}

func TestFacadeMissingRegistration(t *testing.T) {
	unregistered := bootMarkdown(t, laravel.Options{
		Env: config.NewEnv(map[string]string{"APP_BASE_PATH": t.TempDir()}),
	})
	for _, ctx := range []context.Context{context.Background(), unregistered} {
		converter, err := laravelmarkdown.Lookup(ctx)
		if converter != nil || !errors.Is(err, markdown.ErrConfig) {
			t.Fatalf("lookup: %v, %v", converter, err)
		}
		if _, err := laravelmarkdown.Convert(ctx, "x"); !errors.Is(err, markdown.ErrConfig) {
			t.Fatalf("convert: %v", err)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("expected From to panic for a missing service")
		}
	}()
	laravelmarkdown.From(unregistered)
}

func TestMarkdownEnvUnlimitedOutput(t *testing.T) {
	ctx := bootMarkdown(t, laravel.Options{
		Env:      config.NewEnv(map[string]string{"APP_BASE_PATH": t.TempDir(), "MARKDOWN_MAX_OUTPUT_BYTES": "unlimited"}),
		Packages: []laravel.Package{laravelmarkdown.New()},
	})
	if cfg := laravelmarkdown.ConfigFrom(ctx); cfg.MaxOutputBytes != markdown.Unlimited {
		t.Fatalf("unexpected output budget: %d", cfg.MaxOutputBytes)
	}
}
