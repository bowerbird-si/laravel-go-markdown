package markdown_test

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-markdown"
)

func Example() {
	result, err := markdown.ConvertDefault("# CommonMark\n\nHello, *Markdown*.")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Print(result)
	// Output:
	// <h1>CommonMark</h1>
	// <p>Hello, <em>Markdown</em>.</p>
}
