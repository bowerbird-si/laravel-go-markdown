package markdown

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The pinned Goldmark module ships the official 0.31.2 examples byte for byte.
// Use its local module cache so the test runs offline without vendoring the spec.
// Source and license: https://spec.commonmark.org/0.31.2/
func TestCommonMark0312(t *testing.T) {
	dir, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/yuin/goldmark").Output()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(dir)), "_test", "spec.json"))
	if err != nil {
		t.Fatal(err)
	}
	const officialSHA = "d431b29d97b6f73e69d547109cf5081578fac931e72afe95639ebe766c1b2a20"
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != officialSHA {
		t.Fatalf("unexpected CommonMark 0.31.2 corpus SHA-256 %s", got)
	}
	var cases []struct {
		Markdown, HTML, Section string
		Example                 int
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.Extensions = []Extension{ExtensionCommonMarkCore}
	safe := configured(t, NewEnvironment(cfg))
	cfg.HTMLInput, cfg.AllowUnsafeLinks = HTMLAllow, true
	spec := configured(t, NewEnvironment(cfg))
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s/%d", tc.Section, tc.Example), func(t *testing.T) {
			assertHTML(t, spec, tc.Markdown, tc.HTML)
			result, err := safe.Convert(tc.Markdown)
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case strings.Contains(result.Content(), "<!--"):
				t.Errorf("safe conversion preserved an HTML comment: %q", result.Content())
			case !containsPolicyNode(result.Document().Root()) && result.Content() != tc.HTML:
				t.Errorf("safe mode changed unrestricted HTML: got %q, want %q", result.Content(), tc.HTML)
			}
		})
	}
}

func containsPolicyNode(root *Node) bool {
	pending := []*Node{root}
	for len(pending) > 0 {
		last := len(pending) - 1
		node := pending[last]
		pending = pending[:last]
		if node.Kind() == NodeHTMLBlock || node.Kind() == NodeHTMLInline || node.unsafe {
			return true
		}
		pending = append(pending, node.children...)
	}
	return false
}

func TestCommonMarkSafeDefaults(t *testing.T) {
	c := NewDefaultConverter()
	assertHTML(t, c, "<div>block</div>\n\nx <i>inline</i>", "\n<p>x inline</p>\n")
	assertHTML(t, c, "[click](javascript:alert(1)) ![image](file:///a)", `<p><a>click</a> <img src="" alt="image" /></p>`+"\n")
	assertHTML(t, c, "[click](https://example.test) ![image](data:image/webp,abc)", `<p><a href="https://example.test">click</a> <img src="data:image/webp,abc" alt="image" /></p>`+"\n")
}
