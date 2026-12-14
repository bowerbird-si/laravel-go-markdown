package laravelmarkdown_test

import (
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-markdown/laravelmarkdown"
)

// Example installs PHP's MarkdownServiceProvider equivalent and uses the facade in a route.
func Example() {
	_ = laravel.Options{
		Packages: []laravel.Package{laravelmarkdown.New()},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/help", func(r *web.Request) *web.Response {
					doc, err := laravelmarkdown.Convert(r.Context(), "# Help")
					if err != nil {
						return web.Fail(err)
					}
					return web.HTML(doc.Content())
				})
			},
		},
	}
}
