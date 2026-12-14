package markdown

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestDepthAndInputLimits(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxNestingLevel, cfg.MaxParseDepth, cfg.MaxInputBytes = 1, 8, 100
	c := configured(t, NewEnvironment(cfg))
	for _, tc := range []struct {
		input string
		want  error
	}{
		{strings.Repeat("> ", 20), ErrNestingLimitExceeded},
		{strings.Repeat("é", 51), ErrInputTooLarge},
		{strings.Repeat("*", 20) + "x" + strings.Repeat("*", 20), ErrNestingLimitExceeded},
	} {
		if _, err := c.Convert(tc.input); !errors.Is(err, tc.want) {
			t.Errorf("got %v, want %v", err, tc.want)
		}
	}
	assertHTML(t, c, "> > x", "<blockquote>\n<p>&gt; x</p>\n</blockquote>\n")
	assertHTML(t, c, strings.Repeat("é", 50), "<p>"+strings.Repeat("é", 50)+"</p>\n")
	if _, err := NewCommonMarkDirective(c).Render(strings.Repeat(" ", 101)); !errors.Is(err, ErrInputTooLarge) {
		t.Errorf("directive size limit: %v", err)
	}
	cfg.MaxDelimitersPerLine = 2
	c = configured(t, NewEnvironment(cfg))
	assertHTML(t, c, "*a*\r_b_\r\n~c~\n", "<p><em>a</em>\n<em>b</em>\n~c~</p>\n")
	if _, err := c.Convert("don't 'quote'"); !errors.Is(err, ErrDelimiterLimitExceeded) {
		t.Errorf("delimiter budget: %v", err)
	}
}

func TestDocumentOutlivesConverter(t *testing.T) {
	result, err := configured(t, NewDefaultEnvironment()).Convert("# A *heading*\n\nBody")
	if err != nil {
		t.Fatal(err)
	}
	blocks := result.Document().Blocks()
	heading := blocks[0]
	if heading.Kind() != NodeHeading || heading.HeadingLevel() != 1 || heading.Text() != "A heading" {
		t.Fatalf("unexpected heading: %s %d %q", heading.Kind(), heading.HeadingLevel(), heading.Text())
	}
	blocks[0] = nil
	if result.Document().Root().FirstChild() != heading || result.Content() != result.String() {
		t.Fatal("document and content must remain independent of caller edits")
	}
}

func TestEnvironmentSnapshot(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Table.AlignmentAttributes = map[string]map[string]string{"left": {"class": "left"}}
	env := NewEnvironment(cfg)
	c := configured(t, env)
	cfg.CommonMark.UnorderedListMarkers[0] = '~'
	env.ConfigMut().Table.AlignmentAttributes["left"]["class"] = "changed"
	c.Environment().ConfigMut().HTMLInput = HTMLAllow
	env.AddRenderer(NodeHeading, fixed("changed"), 10)
	assertHTML(t, c, "<b>x</b>\n\n# hi", "<p>x</p>\n<h1>hi</h1>\n")
	if !c.Environment().CanCacheHTML() || env.CanCacheHTML() || c.Environment().Config().Table.AlignmentAttributes["left"]["class"] != "left" {
		t.Fatal("converter settings changed after construction")
	}
}

func TestSlugAllocationAcrossClones(t *testing.T) {
	cfg := DefaultConfig()
	cfg.SlugNormalizer.Unique = SlugUniqueEnvironment
	env := NewEnvironment(cfg).AddExtension(ExtensionHeadingPermalink)
	if env.CanCacheHTML() {
		t.Fatal("environment slugs change each conversion")
	}
	var group sync.WaitGroup
	outputs := make(chan string, 16)
	for range cap(outputs) {
		c := configured(t, env.Clone())
		group.Go(func() {
			result, err := c.Convert("# Repeated")
			if err != nil {
				t.Error(err)
				return
			}
			outputs <- result.Content()
		})
	}
	group.Wait()
	close(outputs)
	seen := make(map[string]bool)
	for html := range outputs {
		seen[html] = true
	}
	if len(seen) != cap(outputs) {
		t.Fatalf("got %d distinct outputs", len(seen))
	}
}

func TestAdjustPreservesBailoutEndingsAndPHPTrim(t *testing.T) {
	for input, want := range map[string]string{
		"  foo\rbar\r\n  ":      "  foo\rbar\r\n  ",
		"foo\rbar\r\n":          "foo\nbar\n",
		"\x00\x0bfoo\r\x00\x0b": "foo\n",
		"  foo\r  \x0c":         "  foo\n  \x0c",
	} {
		if got := AdjustDirectiveIndentation(input); got != want {
			t.Errorf("%q => %q, want %q", input, got, want)
		}
	}
}

func TestHardDepthCeiling(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxParseDepth = Unlimited
	c := configured(t, NewEnvironment(cfg))
	got, err := c.Convert(strings.Repeat("> ", 510) + "bottom")
	if err != nil {
		t.Fatal(err)
	}
	if html := got.Content(); strings.Count(html, "<blockquote>") != 510 || !strings.Contains(html, "<p>bottom</p>") {
		t.Fatal("510 quotes must render")
	}
	for _, source := range []string{
		strings.Repeat("> ", 511) + "bottom",
		strings.Repeat("> ", 10000) + "bottom",
		strings.Repeat("- ", 10000) + "bottom",
	} {
		if _, err := c.Convert(source); !errors.Is(err, ErrNestingLimitExceeded) {
			t.Errorf("want nesting limit error for %d bytes, got %v", len(source), err)
		}
	}
}

func fixed(s string) NodeRendererFunc {
	return func(*Node, *RenderContext) (string, bool, error) { return s, true, nil }
}

func TestPrioritiesInterleaveWithCoreAndRawHTMLFilter(t *testing.T) {
	for _, tc := range []struct {
		priority             int
		heading, raw, inline string
	}{
		{-10, "<h1>x</h1>\n", "&lt;script>x&lt;/script>\n", "<p>x &lt;script>y&lt;/script></p>\n"},
		{10, "custom\n", "&lt;script>x&lt;/script>\n", "<p>x &lt;script>y&lt;/script></p>\n"},
		{100, "custom\n", "custom\n", "<p>x customycustom</p>\n"},
	} {
		t.Run(fmt.Sprint(tc.priority), func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.HTMLInput = HTMLAllow
			env := NewEnvironment(cfg).AddExtension(ExtensionDisallowedRawHTML)
			for _, kind := range []NodeKind{NodeHeading, NodeHTMLBlock, NodeHTMLInline} {
				env.AddRenderer(kind, fixed("custom"), tc.priority)
				env.AddRenderer(kind, fixed("second"), tc.priority)
			}
			c := configured(t, env)
			assertHTML(t, c, "# x", tc.heading)
			assertHTML(t, c, "<script>x</script>", tc.raw)
			assertHTML(t, c, "x <script>y</script>", tc.inline)
		})
	}
}

func TestMissingCoreExtension(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Extensions = []Extension{ExtensionTable}
	_, err := configured(t, NewEnvironment(cfg)).Convert("# heading")
	if !errors.Is(err, ErrRender) || !strings.Contains(err.Error(), "Document") {
		t.Fatalf("missing core error: %v", err)
	}
}

func TestCustomRendererRecursion(t *testing.T) {
	env := NewDefaultEnvironment().AddRenderer(NodeBlockQuote, NodeRendererFunc(func(node *Node, ctx *RenderContext) (string, bool, error) {
		html, err := ctx.RenderDefault(node)
		return html, true, err
	}), 10)
	c := configured(t, env)
	if _, err := c.Convert(strings.Repeat("> ", 32) + "x"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Convert(strings.Repeat("> ", 33) + "x"); !errors.Is(err, ErrNestingLimitExceeded) {
		t.Fatalf("custom renderer limit: %v", err)
	}
	cause := errors.New("callback failed")
	env.AddRenderer(NodeHeading, NodeRendererFunc(func(*Node, *RenderContext) (string, bool, error) {
		return "", false, cause
	}), 1)
	_, err := configured(t, env).Convert("# heading")
	var typed *Error
	if !errors.Is(err, ErrRender) || !errors.Is(err, cause) || !errors.As(err, &typed) {
		t.Fatalf("missing renderer failure or underlying cause: %v", err)
	}
}

func TestConfigValidation(t *testing.T) {
	for _, edit := range []func(*Config){
		func(c *Config) { c.MaxInputBytes = -1 },
		func(c *Config) { c.MaxParseDepth = 0 },
		func(c *Config) { c.MaxNestingLevel = -1 },
		func(c *Config) { c.MaxDelimitersPerLine = -1 },
		func(c *Config) { c.HTMLInput = "invalid" },
	} {
		cfg := DefaultConfig()
		edit(&cfg)
		if _, err := NewConverter(NewEnvironment(cfg)); !errors.Is(err, ErrConfig) {
			t.Errorf("expected ErrConfig, got %v", err)
		}
	}
}

func TestUnsafeSchemeControls(t *testing.T) {
	for _, dest := range []string{
		" javascript:x", "ja\x01vascript:x", "ja\x7fvascript:x", "%20Ja%00Va%7fScRipt:x",
		"java&#x09;script:x", "java&#13;script:x", "java&#0;script:x", "j&#0097;vascript:x",
		"java&Tab;script:x", "j&#x61;vascript&colon;x", "file:///tmp/x", "vbscript:x",
		"data:image/png-extra,abc", "data:image/svg+xml,abc", "data:image/jpeg", "data:image/gif%2Cabc",
	} {
		t.Run(fmt.Sprintf("%q", dest), func(t *testing.T) {
			assertHTML(t, NewDefaultConverter(), "[x](<"+dest+">) ![y](<"+dest+">)", `<p><a>x</a> <img src="" alt="y" /></p>`+"\n")
		})
	}
	for _, format := range []string{"png", "gif", "jpeg", "webp"} {
		for _, separator := range []string{";base64,", ","} {
			dest := "DATA:image/" + format + separator + "abc"
			assertHTML(t, NewDefaultConverter(), "![y]("+dest+")", `<p><img src="`+dest+`" alt="y" /></p>`+"\n")
		}
	}
}

func TestTagFilterConfiguration(t *testing.T) {
	cfg := DefaultConfig()
	cfg.HTMLInput = HTMLAllow
	cfg.DisallowedRawHTML.DisallowedTags = []string{"My-Tag"}
	c := configured(t, NewEnvironment(cfg).AddExtension(ExtensionDisallowedRawHTML))
	assertHTML(t, c, "x <MY-tag /> <script>x</script>", "<p>x &lt;MY-tag /> <script>x</script></p>\n")
}
