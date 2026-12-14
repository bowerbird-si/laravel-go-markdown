package blademarkdown

import (
	"context"
	"fmt"

	"github.com/bowerbird-si/goblade"
	blade "github.com/bowerbird-si/goblade/laravel"
	"github.com/bowerbird-si/laravel-go-markdown"
	"github.com/bowerbird-si/laravel-go-markdown/laravelmarkdown"
)

// Options adds the PHP CommonMarkDirective block and inline markdown helper
// to an engine. A nil converter uses the package defaults.
func Options(converter *markdown.Converter) []goblade.Option {
	resolve := standalone(converter)
	return []goblade.Option{directiveOption(resolve), helperOption(resolve)}
}

// DirectiveOption registers PHP's CommonMarkDirective as an
// @markdown ... @endmarkdown block. Goblade v0.8.0 stores deferred @parent
// offsets separately from body text, so @parent inside this block contributes
// no content. Place @parent outside the block to inherit the parent section.
func DirectiveOption(converter *markdown.Converter) goblade.Option {
	return directiveOption(standalone(converter))
}

// HelperOption registers {{ markdown(text) }} as the inline form of PHP's
// Markdown facade. It accepts a string or fmt.Stringer (including goblade.HTML).
func HelperOption(converter *markdown.Converter) goblade.Option {
	return helperOption(standalone(converter))
}

// LaravelOptions installs the Markdown directive and helper through Goblade's
// Laravel package. For example, pass LaravelOptions(nil) to blade.Package to
// use the application's registered converter, including extension callbacks.
// When views are disabled in Laravel, the helper and directive return errors.
func LaravelOptions(converter *markdown.Converter) blade.Option {
	resolve := func(ctx context.Context) (*markdown.Converter, error) {
		active, err := applicationConverter(ctx)
		if err != nil {
			return nil, err
		}
		if converter != nil {
			return converter, nil
		}
		return active, nil
	}
	return blade.WithExtensions(directiveOption(resolve), helperOption(resolve))
}

type converterResolver func(context.Context) (*markdown.Converter, error)

func standalone(converter *markdown.Converter) converterResolver {
	if converter == nil {
		converter = markdown.NewDefaultConverter()
	}
	return func(context.Context) (*markdown.Converter, error) { return converter, nil }
}

func applicationConverter(ctx context.Context) (*markdown.Converter, error) {
	converter, err := laravelmarkdown.Lookup(ctx)
	if err != nil {
		return nil, err
	}
	if !converter.Environment().Config().Views {
		return nil, fmt.Errorf("%w: markdown view integration is disabled", markdown.ErrConfig)
	}
	return converter, nil
}

func directiveOption(resolve converterResolver) goblade.Option {
	return goblade.WithBlockDirective("markdown", "endmarkdown", func(ctx *goblade.DirectiveContext, body goblade.HTML) (goblade.HTML, error) {
		if err := ctx.ChargeWork(len(body.String())); err != nil {
			return goblade.HTML{}, err
		}
		converter, err := resolve(ctx.Context)
		if err != nil {
			return goblade.HTML{}, err
		}
		html, err := markdown.NewCommonMarkDirective(converter).Render(body.String())
		if err != nil {
			return goblade.HTML{}, err
		}
		return goblade.TrustedHTML(html), nil
	})
}

func helperOption(resolve converterResolver) goblade.Option {
	return goblade.WithShare("markdown", func(ctx context.Context, input any) (goblade.HTML, error) {
		var text string
		switch value := input.(type) {
		case string:
			text = value
		case fmt.Stringer:
			text = value.String()
		default:
			return goblade.HTML{}, fmt.Errorf("markdown expects a string or fmt.Stringer, got %T", input)
		}
		converter, err := resolve(ctx)
		if err != nil {
			return goblade.HTML{}, err
		}
		html, err := converter.Convert(text)
		if err != nil {
			return goblade.HTML{}, err
		}
		return goblade.TrustedHTML(html.Content()), nil
	})
}
