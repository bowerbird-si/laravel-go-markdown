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

Import `laravelmarkdown` (which requires `go.laravel.com` v0.4.0 and does not depend on Goblade) and add `laravelmarkdown.New()` to `laravel.Options.Packages`:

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

Direct Go module dependencies:

| Module | Role | Licence |
| --- | --- | --- |
| [`github.com/yuin/goldmark`](https://github.com/yuin/goldmark) | CommonMark 0.31.2 parser and GFM extensions in core (`markdown`) | MIT |
| [`golang.org/x/sys`](https://pkg.go.dev/golang.org/x/sys) | Unix `openat` / `O_NOFOLLOW` / `O_NONBLOCK` confinement (`internal/viewfs`) | BSD-3-Clause |
| [`go.laravel.com`](https://go.laravel.com) | Laravel for Go application integration (`laravelmarkdown`) | MIT |
| [`github.com/bowerbird-si/goblade`](https://github.com/bowerbird-si/goblade) | Optional Blade directives and compound views (`blademarkdown`) | MIT |

The root `markdown` package imports only `github.com/yuin/goldmark` and the Go standard library. When `laravelmarkdown` or `blademarkdown` are compiled, `go.laravel.com` and `goblade` bring in 31 transitive modules under permissive licences:

- **MIT:** `github.com/bowerbird-si/laravel-go-format`, `github.com/cenkalti/backoff/v5`, `github.com/cespare/xxhash/v2`, `github.com/dlclark/regexp2`, `github.com/gabriel-vasile/mimetype`, `github.com/gertd/go-pluralize`, `github.com/joho/godotenv`, `github.com/rs/cors`, `go.uber.org/atomic`.
- **BSD-2-Clause:** `github.com/redis/go-redis/v9`.
- **BSD-3-Clause:** `github.com/google/uuid`, `github.com/grpc-ecosystem/grpc-gateway/v2`, `golang.org/x/crypto`, `golang.org/x/net`, `golang.org/x/term`, `golang.org/x/text`, `google.golang.org/protobuf`.
- **Apache-2.0:** `github.com/go-logr/logr`, `github.com/go-logr/stdr`, `go.opentelemetry.io/auto/sdk`, `go.opentelemetry.io/otel` (plus `exporters/otlp/otlptrace`, `exporters/otlp/otlptrace/otlptracehttp`, `log`, `metric`, `sdk`, `trace`), `go.opentelemetry.io/proto/otlp`, `google.golang.org/genproto/googleapis/api`, `google.golang.org/genproto/googleapis/rpc`, `google.golang.org/grpc`.

## Next steps

- [Configuration](configuration.md) — set `MARKDOWN_*` environment variables, extensions, slugs, and limits.
- [Blade integration](blade.md) — add `@markdown ... @endmarkdown`, `{{ markdown(text) }}`, and `.md.blade.*` views with Goblade.
- [Cookbook](cookbook.md) — copy tested end-to-end recipes.
- [Migrating from PHP](migrating-from-php.md) — map `graham-campbell/markdown` APIs and config to Go.
