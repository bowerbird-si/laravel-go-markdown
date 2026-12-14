# Blade integration

Use the optional `blademarkdown` subpackage to add `@markdown ... @endmarkdown` blocks, `{{ markdown(text) }}`, and `.md.blade.html` / `.md.blade.php` compound views to Goblade.

The root `markdown` package and `laravelmarkdown` adapter do not import [Goblade](https://oss.bowerbird.si/goblade/). Import `github.com/bowerbird-si/laravel-go-markdown/blademarkdown` only in applications that render Blade templates.

## Standalone Goblade engine

Pass `blademarkdown.Options(converter)` to `goblade.New` (a `nil` converter uses `markdown.NewDefaultConverter()`):

```go
package main

import (
	"fmt"

	"github.com/bowerbird-si/goblade"
	"github.com/bowerbird-si/laravel-go-markdown/blademarkdown"
)

func main() {
	engine := goblade.New(blademarkdown.Options(nil)...)
	html, err := engine.RenderString(`{{ markdown(summary) }}`, map[string]any{
		"summary": "**Ready** for release.",
	})
	if err != nil {
		panic(err)
	}
	fmt.Print(html)
}
```

Use `blademarkdown.DirectiveOption(converter)` or `blademarkdown.HelperOption(converter)` when you only want one of the two registrations.

Inside a `.blade.html` template:

```blade
<article>
    {{ markdown(summary) }}

    @markdown
        ## Terms

        Read the **whole document**.
    @endmarkdown
</article>
```

`@markdown ... @endmarkdown` evaluates Blade inside the block, adjusts shared leading indentation using PHP's whitespace rules (`markdown.AdjustDirectiveIndentation`), and converts the resulting text through the configured converter.

Goblade v0.8.0 registers directives in one namespace keyed by name, so `@markdown` cannot be both a block and inline directive. Use `{{ markdown(expr) }}` for inline expressions. Goblade also stores deferred `@parent` offsets separately from block text, so place `@parent` outside `@markdown ... @endmarkdown` when extending a parent section.

## Compound `.md.blade.html` and `.md.blade.php` views

Use `blademarkdown.NewEngine` to evaluate compound Blade Markdown templates through a `*goblade.Engine` before Markdown conversion. Combine `blademarkdown.DirLoader` (on Unix) or `blademarkdown.FSLoader` (for `embed.FS`) with `goblade.ChainLoader`:

```go
loader := goblade.ChainLoader([]goblade.Loader{
	blademarkdown.FSLoader(embeddedViews),
	goblade.FSLoader(embeddedViews),
}, nil)
bladeEnv := goblade.New(append([]goblade.Option{goblade.WithLoader(loader)}, blademarkdown.Options(converter)...)...)
engine := blademarkdown.NewEngine(bladeEnv, converter, blademarkdown.WithCompiler(compiler))
html, err := engine.Render("article.md.blade.html", map[string]any{"title": "Bar & Oak"})
```

`BladeCommonMarkEngine.Render` routes:

- `.md` keys to the configured `*laravelmarkdown.CommonMarkCompiler` (with disk caching);
- `.md.blade.html` and `.md.blade.php` keys to the shared `*goblade.Engine` followed by `converter.Convert`;
- `.md.php` and other suffixes to `markdown.ErrViewNotFound`.

## Laravel for Go with Goblade

Register both `laravelmarkdown.New(...)` and `blade.Package(blademarkdown.LaravelOptions(nil), ...)`:

```go
laravel.Options{
	Packages: []laravel.Package{
		laravelmarkdown.New(),
		blade.Package(
			blade.WithPrependedLoader(blademarkdown.DirLoader(viewsDir)),
			blademarkdown.LaravelOptions(nil),
		),
	},
}
```

Passing `nil` to `blademarkdown.LaravelOptions(nil)` resolves the application's registered `*markdown.Converter` (including `MARKDOWN_*` settings and custom extensions). In a route handler, return `blademarkdown.View(r.Context(), "article.md.blade.html", data)` or call `blademarkdown.RenderFromContext(r.Context(), "article.md.blade.html", data)`.

When `MARKDOWN_VIEWS=false`, `laravelmarkdown` keeps `From`, `Convert`, `DirectiveFrom`, and `CompilerFrom` registered. `blademarkdown.LaravelOptions` returns a registration option whose runtime directive and helper fail with `markdown.ErrConfig`, `RenderFromContext` returns `markdown.ErrConfig`, and `View` returns a failed `*web.Response` wrapping `markdown.ErrConfig`.

## Next steps

- [Cookbook](cookbook.md) — copy complete tested Blade and Laravel recipes.
- [Security and limits](security.md) — understand Blade trust boundaries and symlink confinement.
- [Troubleshooting](troubleshooting.md) — fix `@markdown`, `@parent`, and view loader errors.
