package blademarkdown_test

import (
	"fmt"

	"github.com/bowerbird-si/goblade"
	"github.com/bowerbird-si/laravel-go-markdown/blademarkdown"
)

// ExampleOptions installs the Markdown directive and inline helper in Goblade.
func ExampleOptions() {
	engine := goblade.New(blademarkdown.Options(nil)...)
	html, err := engine.RenderString("{{ markdown(summary) }}", map[string]any{"summary": "**Ready**"})
	if err != nil {
		panic(err)
	}
	fmt.Print(html)
	// Output: <p><strong>Ready</strong></p>
}
