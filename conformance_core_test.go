package markdown

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func readJSON(t *testing.T, path string, target any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatal(err)
	}
}

func configured(t testing.TB, env *Environment) *Converter {
	t.Helper()
	c, err := NewConverter(env)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func assertHTML(t *testing.T, c *Converter, input, want string) {
	t.Helper()
	got, err := c.Convert(input)
	if err != nil {
		t.Fatal(err)
	}
	if got.Content() != want {
		t.Errorf("got  %q\nwant %q", got.Content(), want)
	}
}

func bookstack(env *Environment) {
	env.AddRenderer(NodeStrikethrough, NodeRendererFunc(func(node *Node, ctx *RenderContext) (string, bool, error) {
		body, err := ctx.RenderChildren(node)
		return NewHTMLElement("s", body).String(), true, err
	}), 10)
	env.AddRenderer(NodeListItem, NodeRendererFunc(func(node *Node, ctx *RenderContext) (string, bool, error) {
		if p := node.FirstChild(); p != nil && p.Kind() == NodeParagraph {
			if marker := p.FirstChild(); marker != nil && marker.Kind() == NodeTaskListItemMarker {
				html, err := ctx.RenderDefaultWithAttribute(node, "class", "task-list-item")
				return html, true, err
			}
		}
		return "", false, nil
	}), 10)
}

func TestPHPConformance(t *testing.T) {
	for _, group := range []string{"core", "config", "html", "extensions", "directive"} {
		t.Run(group, func(t *testing.T) {
			var inputs struct {
				Cases []struct {
					ID, Fn, Input string
					Config        json.RawMessage
					Passes        int
				}
			}
			var fixtures struct {
				Cases []struct {
					ID  string
					Out []string
				}
			}
			readJSON(t, filepath.Join("testdata", "conformance", "cases", group+".json"), &inputs)
			readJSON(t, filepath.Join("testdata", "conformance", "fixtures", group+".json"), &fixtures)
			expected := make(map[string][]string, len(fixtures.Cases))
			for _, fixture := range fixtures.Cases {
				expected[fixture.ID] = fixture.Out
			}
			if len(inputs.Cases) != len(expected) {
				t.Fatalf("case count %d does not match fixture count %d", len(inputs.Cases), len(expected))
			}
			for _, tc := range inputs.Cases {
				t.Run(tc.ID, func(t *testing.T) {
					want := expected[tc.ID]
					if len(want) != tc.Passes || tc.Passes == 0 {
						t.Fatal("missing or incomplete fixture")
					}
					cfg := DefaultConfig()
					if err := json.Unmarshal(tc.Config, &cfg); err != nil {
						t.Fatal(err)
					}
					if tc.ID == "unsafe-default" {
						assertHTML(t, NewDefaultConverter(), tc.Input, "<p><a>Click me</a></p>\n")
						cfg.AllowUnsafeLinks = true
					}
					env := NewEnvironment(cfg)
					if tc.Fn == "bookstack" {
						bookstack(env)
					}
					converter := configured(t, env)
					switch tc.ID {
					case "delimiter-budget-exceeded":
						if _, err := converter.Convert(tc.Input); !errors.Is(err, ErrDelimiterLimitExceeded) {
							t.Fatalf("expected a delimiter limit error, got %v", err)
						}
						return
					case "unsafe-entity":
						want = []string{"<p><a>x</a> <a>y</a> <a>z</a></p>\n"}
					case "unsafe-controls":
						want = []string{`<p><a>x</a> <a>y</a> <img src="" alt="z" title="title" /></p>` + "\n"}
					}
					for _, html := range want {
						if tc.Fn == "directive" {
							got, err := NewCommonMarkDirective(converter).Render(tc.Input)
							if err != nil || got != html {
								t.Errorf("got %q (%v), want %q", got, err, html)
							}
						} else {
							assertHTML(t, converter, tc.Input, html)
						}
					}
				})
			}
		})
	}
}
