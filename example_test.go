package markdown_test

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-markdown"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	fmt.Println(markdown.Version != "")
	// Output: true
}
