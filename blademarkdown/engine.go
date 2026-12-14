package blademarkdown

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/bowerbird-si/goblade"
	blade "github.com/bowerbird-si/goblade/laravel"
	"github.com/bowerbird-si/laravel-go-markdown"
	"github.com/bowerbird-si/laravel-go-markdown/laravelmarkdown"
	"go.laravel.com/web"
)

// BladeCommonMarkEngine is PHP's BladeCommonMarkEngine backed by a configured
// Goblade engine. Call Render("help.md.blade.html", data) to render Blade
// first and convert its output to Markdown HTML.
type BladeCommonMarkEngine struct {
	blade     *goblade.Engine
	converter *markdown.Converter
	compiler  *laravelmarkdown.CommonMarkCompiler
}

// EngineOption configures NewEngine, for example WithCompiler(compiler).
type EngineOption func(*BladeCommonMarkEngine)

// WithCompiler enables plain .md views through PHP's CommonMarkCompiler equivalent.
func WithCompiler(compiler *laravelmarkdown.CommonMarkCompiler) EngineOption {
	return func(engine *BladeCommonMarkEngine) { engine.compiler = compiler }
}

// NewEngine shares an existing Goblade engine and its configured loader,
// layouts, helpers, and directives. A nil converter uses Markdown defaults.
func NewEngine(bladeEnv *goblade.Engine, converter *markdown.Converter, opts ...EngineOption) *BladeCommonMarkEngine {
	if converter == nil {
		converter = markdown.NewDefaultConverter()
	}
	engine := &BladeCommonMarkEngine{blade: bladeEnv, converter: converter}
	for _, option := range opts {
		if option != nil {
			option(engine)
		}
	}
	return engine
}

// Render renders .md through the plain compiler and compound Markdown through
// Goblade. For example, pass "guides.start.md.blade.html" as a Goblade key.
func (e *BladeCommonMarkEngine) Render(name string, data map[string]any, opts ...goblade.RenderOption) (string, error) {
	return render(name, e.compiler, e.converter, func(key string) (string, error) {
		if e.blade == nil {
			return "", fmt.Errorf("%w: a goblade engine is required", markdown.ErrConfig)
		}
		return e.blade.Render(key, data, opts...)
	})
}

// RenderFromContext renders through the application's Markdown and Goblade
// installations, including Laravel's request-scoped Blade data and helpers.
// Add DirLoader or FSLoader with blade.WithPrependedLoader for compound views.
func RenderFromContext(ctx context.Context, name string, data map[string]any, opts ...goblade.RenderOption) (string, error) {
	converter, err := applicationConverter(ctx)
	if err != nil {
		return "", err
	}
	return render(name, laravelmarkdown.CompilerFrom(ctx), converter, func(key string) (string, error) {
		return blade.Render(ctx, key, data, opts...)
	})
}

// View returns an HTML response for a Markdown view, for example
// View(r.Context(), "help.md.blade.html", data) from a route.
func View(ctx context.Context, name string, data map[string]any, opts ...goblade.RenderOption) *web.Response {
	html, err := RenderFromContext(ctx, name, data, opts...)
	if err != nil {
		return web.Fail(err)
	}
	return web.HTML(html)
}

func render(name string, compiler *laravelmarkdown.CommonMarkCompiler, converter *markdown.Converter, renderBlade func(string) (string, error)) (string, error) {
	switch {
	case strings.HasSuffix(name, ".md"):
		if compiler == nil {
			return "", unavailable(name, fmt.Errorf("configure a plain markdown compiler"))
		}
		return compiler.Compile(name)
	case bladeSuffix(name) != "":
		if err := goblade.ValidateViewName(name); err != nil {
			return "", unavailable(name, err)
		}
		text, err := renderBlade(name)
		if errors.Is(err, goblade.ErrMissingView) {
			return "", unavailable(name, err)
		}
		if err != nil {
			return "", err
		}
		html, err := converter.Convert(text)
		if err != nil {
			return "", err
		}
		return html.Content(), nil
	default:
		return "", unavailable(name, fmt.Errorf("expected a .md, .md.blade.html, or .md.blade.php view"))
	}
}

func unavailable(name string, cause error) error {
	return &markdown.Error{Kind: markdown.ErrViewNotFound, Cause: fmt.Errorf("%q: %w", name, cause)}
}
