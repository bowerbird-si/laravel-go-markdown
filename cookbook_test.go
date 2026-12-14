package markdown_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-markdown"
)

func TestCookbookInspectDocument(t *testing.T) {
	result, err := markdown.ConvertDefault("# A *heading*\n\nBody")
	if err != nil {
		t.Fatal(err)
	}
	blocks := result.Document().Blocks()
	if len(blocks) != 2 {
		t.Fatalf("got %d blocks, want 2", len(blocks))
	}
	heading := blocks[0]
	if heading.Kind() != markdown.NodeHeading || heading.HeadingLevel() != 1 || heading.Text() != "A heading" {
		t.Fatalf("unexpected heading: %v %d %q", heading.Kind(), heading.HeadingLevel(), heading.Text())
	}
	if want := "<h1>A <em>heading</em></h1>\n<p>Body</p>\n"; result.Content() != want {
		t.Fatalf("got %q, want %q", result.Content(), want)
	}
}

func TestCookbookResourceLimits(t *testing.T) {
	cfg := markdown.DefaultConfig()
	cfg.MaxInputBytes = 100
	cfg.MaxParseDepth = 8
	cfg.MaxNestingLevel = 1
	cfg.MaxDelimitersPerLine = 6

	converter, err := markdown.NewConverter(markdown.NewEnvironment(cfg))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := converter.Convert(strings.Repeat("> ", 20)); !errors.Is(err, markdown.ErrNestingLimitExceeded) {
		t.Fatalf("got %v, want ErrNestingLimitExceeded", err)
	}
	if _, err := converter.Convert(strings.Repeat("é", 51)); !errors.Is(err, markdown.ErrInputTooLarge) {
		t.Fatalf("got %v, want ErrInputTooLarge", err)
	}
	res, err := converter.Convert("> > x")
	if err != nil {
		t.Fatal(err)
	}
	if want := "<blockquote>\n<p>&gt; x</p>\n</blockquote>\n"; res.Content() != want {
		t.Fatalf("got %q, want %q", res.Content(), want)
	}
}

func TestCookbookCustomRenderers(t *testing.T) {
	cfg := markdown.DefaultConfig()
	env := markdown.NewEnvironment(cfg).
		AddExtension(markdown.ExtensionStrikethrough).
		AddExtension(markdown.ExtensionTaskList)

	env.AddRenderer(markdown.NodeStrikethrough, markdown.NodeRendererFunc(
		func(node *markdown.Node, ctx *markdown.RenderContext) (string, bool, error) {
			body, err := ctx.RenderChildren(node)
			if err != nil {
				return "", false, err
			}
			return markdown.NewHTMLElement("s", body).String(), true, nil
		},
	), 10)

	env.AddRenderer(markdown.NodeListItem, markdown.NodeRendererFunc(
		func(node *markdown.Node, ctx *markdown.RenderContext) (string, bool, error) {
			if p := node.FirstChild(); p != nil && p.Kind() == markdown.NodeParagraph {
				if m := p.FirstChild(); m != nil && m.Kind() == markdown.NodeTaskListItemMarker {
					html, err := ctx.RenderDefaultWithAttribute(node, "class", "task-list-item")
					return html, true, err
				}
			}
			return "", false, nil
		},
	), 10)

	converter, err := markdown.NewConverter(env)
	if err != nil {
		t.Fatal(err)
	}
	res, err := converter.Convert("~~old~~\n\n- [x] done\n- plain")
	if err != nil {
		t.Fatal(err)
	}
	want := "<p><s>old</s></p>\n<ul>\n<li class=\"task-list-item\"><input checked=\"\" disabled=\"\" type=\"checkbox\"> done</li>\n<li>plain</li>\n</ul>\n"
	if res.Content() != want {
		t.Fatalf("got %q, want %q", res.Content(), want)
	}
}
