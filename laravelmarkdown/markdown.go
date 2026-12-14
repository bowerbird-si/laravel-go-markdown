package laravelmarkdown

import (
	"context"
	"errors"
	"html/template"
	"path/filepath"
	"slices"

	"github.com/bowerbird-si/laravel-go-markdown"
	laravel "go.laravel.com"
)

// Package is PHP's MarkdownServiceProvider for Laravel for Go. Its zero value
// installs the defaults, and each registration builds per-application state.
type Package struct {
	configure []func(*Config)
}

var _ laravel.Package = (*Package)(nil)

// New constructs a MarkdownServiceProvider. Call New() for defaults or pass
// callbacks to override settings after the MARKDOWN_* variables are read.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: slices.Clone(configure)}
}

// Register binds the Markdown services and, when Views is enabled, the
// markdown function for templates such as {{ markdown .Summary }}.
func (p *Package) Register(app *laravel.Registrar) error {
	if p == nil {
		return &markdown.Error{Kind: markdown.ErrConfig, Cause: errors.New("markdown package is nil")}
	}
	cfg := DefaultConfig()
	cfg.readFrom(app.Env())
	if err := app.Env().Err(); err != nil {
		return &markdown.Error{Kind: markdown.ErrConfig, Cause: err}
	}
	base := app.Config().App.BasePath
	for _, configure := range p.configure {
		if configure != nil {
			configure(&cfg)
		}
	}
	if len(cfg.ViewRoots) == 0 {
		cfg.ViewRoots = []string{filepath.Join(base, "resources", "views")}
	}
	if cfg.CompiledDirectory == "" {
		cfg.CompiledDirectory = filepath.Join(base, "storage", "framework", "views", "markdown")
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	env := markdown.NewEnvironment(cfg.Config)
	for _, register := range cfg.Extensions {
		if register != nil {
			register(env)
		}
	}
	converter, err := markdown.NewConverter(env)
	if err != nil {
		return err
	}
	cfg.Config = converter.Environment().Config()
	app.Services(&service{
		converter: converter,
		directive: markdown.NewCommonMarkDirective(converter),
		compiler:  NewCommonMarkCompiler(converter, cfg.ViewRoots, cfg.CompiledDirectory),
		config:    cfg.clone(),
	})
	if cfg.Views {
		app.ViewFuncs(func(context.Context) template.FuncMap {
			return template.FuncMap{"markdown": func(input string) (template.HTML, error) {
				rendered, err := converter.Convert(input)
				if err != nil {
					return "", err
				}
				return template.HTML(rendered.Content()), nil
			}}
		})
	}
	return nil
}

type service struct {
	converter *markdown.Converter
	directive *markdown.CommonMarkDirective
	compiler  *CommonMarkCompiler
	config    Config
}

func serviceFrom(ctx context.Context) *service {
	return laravel.ServicesOf[*service](ctx)
}

// From resolves PHP's Markdown facade. It panics if ctx has no registered
// Markdown service. Use From(r.Context()).Convert(text) from a route.
func From(ctx context.Context) *markdown.Converter { return serviceFrom(ctx).converter }

// Lookup resolves the Markdown facade, returning ErrConfig when the application
// context or package is missing.
func Lookup(ctx context.Context) (converter *markdown.Converter, err error) {
	// Laravel v0.3.0 exposes service lookup through ServicesOf, which panics
	// when either the application scope or requested service is absent.
	defer func() {
		if recover() != nil {
			err = &markdown.Error{Kind: markdown.ErrConfig, Cause: errors.New("install laravelmarkdown in the application")}
		}
	}()
	return From(ctx), nil
}

// Convert renders Markdown through the application's Markdown facade.
func Convert(ctx context.Context, input string) (*markdown.RenderedContent, error) {
	converter, err := Lookup(ctx)
	if err != nil {
		return nil, err
	}
	return converter.Convert(input)
}

// EnvironmentFrom returns an editable copy of the active League environment.
// For example, inspect EnvironmentFrom(ctx).Config().HTMLInput.
func EnvironmentFrom(ctx context.Context) *markdown.Environment { return From(ctx).Environment() }

// DirectiveFrom resolves the application's equivalent of PHP's
// CommonMarkDirective, for example DirectiveFrom(ctx).Render(body).
func DirectiveFrom(ctx context.Context) *markdown.CommonMarkDirective {
	return serviceFrom(ctx).directive
}

// CompilerFrom resolves PHP's CommonMarkCompiler, for example
// CompilerFrom(ctx).Compile("help.md").
func CompilerFrom(ctx context.Context) *CommonMarkCompiler { return serviceFrom(ctx).compiler }

// ConfigFrom returns a copy of the active config/markdown.php settings.
func ConfigFrom(ctx context.Context) Config { return serviceFrom(ctx).config.clone() }
