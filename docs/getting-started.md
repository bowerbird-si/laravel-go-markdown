# Getting started

Install `laravel-go-markdown`, convert CommonMark strings to HTML with safe defaults, and register the Laravel for Go package in your application.

Requires Go 1.27 or later.

```shellscript
go get github.com/bowerbird-si/laravel-go-markdown
```

## Convert Markdown directly

Import the framework-free root package (`markdown`) to convert CommonMark and GFM pipe tables without pulling in Laravel for Go or Goblade:

```go
package main

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-markdown"
)

func main() {
	result, err := markdown.ConvertDefault("# CommonMark\n\nHello, *Markdown*.")
	if err != nil {
		panic(err)
	}
	fmt.Print(result)
}
```

Output:

```html
<h1>CommonMark</h1>
<p>Hello, <em>Markdown</em>.</p>
```

The returned `*markdown.RenderedContent` keeps both the rendered HTML (`result.Content()`) and a read-only `*markdown.Document` (`result.Document().Blocks()`) so you can inspect headings or structure without parsing twice.

Raw HTML is stripped (`markdown.HTMLStrip`) and unsafe URL schemes are blocked (`AllowUnsafeLinks: false`) by default.

## Register in Laravel for Go

Import `laravelmarkdown` (which requires `go.laravel.com` v0.3.0 and does not depend on Goblade) and add `laravelmarkdown.New()` to `laravel.Options.Packages`:

```go
package main

import (
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-markdown"
	"github.com/bowerbird-si/laravel-go-markdown/laravelmarkdown"
)

func options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{
			laravelmarkdown.New(func(cfg *laravelmarkdown.Config) {
				cfg.MaxInputBytes = 128 * 1024
				cfg.Config.Extensions = append(cfg.Config.Extensions, markdown.ExtensionSmartPunct)
			}),
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/help", func(r *web.Request) *web.Response {
					doc, err := laravelmarkdown.Convert(r.Context(), "# Help\n\nWelcome.")
					if err != nil {
						return web.Fail(err)
					}
					return web.HTML(doc.Content())
				})
			},
		},
	}
}
```

When `Views` is enabled (the default), `laravelmarkdown.New()` also registers a `markdown` helper function for Go `html/template` views (`{{ markdown .Summary }}`).

## Dependencies and licences

| Module | Role | Licence |
| --- | --- | --- |
| [`github.com/yuin/goldmark`](https://github.com/yuin/goldmark) | CommonMark 0.31.2 parser and GFM extensions in core | MIT |
| [`go.laravel.com`](https://go.laravel.com) | Laravel for Go application integration (`laravelmarkdown`) | MIT |
| [`github.com/bowerbird-si/goblade`](https://github.com/bowerbird-si/goblade) | Optional Blade directives and compound views (`blademarkdown`) | MIT |

## Next steps

- [Configuration](configuration.md) — set `MARKDOWN_*` environment variables, extensions, slugs, and limits.
- [Blade integration](blade.md) — add `@markdown ... @endmarkdown`, `{{ markdown(text) }}`, and `.md.blade.*` views with Goblade.
- [Cookbook](cookbook.md) — copy tested end-to-end recipes.
- [Migrating from PHP](migrating-from-php.md) — map `graham-campbell/markdown` APIs and config to Go.
