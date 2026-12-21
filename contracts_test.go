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
		func(c *Config) { c.MaxOutputBytes = -1 },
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

func TestReferenceExpansionBudget(t *testing.T) {
	for _, tc := range []struct {
		name       string
		limit      int
		urlBytes   int
		references int
	}{
		{"configured", 4096, 1024, 400},
		{"default", DefaultMaxOutputBytes, 10 << 10, 1200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			if tc.name == "configured" {
				cfg.MaxOutputBytes = tc.limit
			}
			cfg.MaxInputBytes = 32 << 10
			c := configured(t, NewEnvironment(cfg))
			input := strings.Repeat("[x][r] ", tc.references) + "\n\n[r]: https://example.test/" + strings.Repeat("x", tc.urlBytes)
			if _, err := c.parse(input); !errors.Is(err, ErrOutputTooLarge) {
				t.Fatalf("snapshot: got %v, want output limit error", err)
			}
			if result, err := c.Convert(input); result != nil || !errors.Is(err, ErrOutputTooLarge) {
				t.Fatalf("conversion: got result=%t, err=%v", result != nil, err)
			}
		})
	}
}

func TestRenderedOutputBudget(t *testing.T) {
	for _, tc := range []struct {
		name, input, want string
		configure         func(*Environment)
	}{
		{"escaped text", "a & b", "<p>a &amp; b</p>\n", nil},
		{"escaped URL", "[a](<https://example.test/é?a=1&b=2>)", "<p><a href=\"https://example.test/%C3%A9?a=1&amp;b=2\">a</a></p>\n", nil},
		{"custom siblings", "a *b* c", "<p>abcdefghij<em>abcdefghij</em>abcdefghij</p>\n", func(env *Environment) {
			env.AddRenderer(NodeText, fixed("abcdefghij"), 1)
		}},
		{"delegated", "a & b", "<p>a &amp; b</p>\n", func(env *Environment) {
			env.AddRenderer(NodeParagraph, NodeRendererFunc(func(node *Node, ctx *RenderContext) (string, bool, error) {
				html, err := ctx.RenderDefault(node)
				return html, true, err
			}), 1)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			for _, limit := range []int{len(tc.want), len(tc.want) - 1, len(tc.want) - 2, Unlimited} {
				cfg.MaxOutputBytes = limit
				env := NewEnvironment(cfg)
				if tc.configure != nil {
					tc.configure(env)
				}
				c := configured(t, env)
				if limit >= len(tc.want) {
					assertHTML(t, c, tc.input, tc.want)
				} else if out, err := c.Convert(tc.input); out != nil || !errors.Is(err, ErrOutputTooLarge) {
					t.Fatalf("limit %d: got result=%t, err=%v", limit, out != nil, err)
				}
			}
		})
	}
	cfg := DefaultConfig()
	cfg.MaxOutputBytes = 0
	c := configured(t, NewEnvironment(cfg))
	assertHTML(t, c, "", "")
	if _, err := c.Convert("---"); !errors.Is(err, ErrOutputTooLarge) {
		t.Fatalf("zero-byte budget: %v", err)
	}
}

func TestTableAutocompletionDeficits(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Table.MaxAutocompletedCells = 0
	c := configured(t, NewEnvironment(cfg))
	assertHTML(t, c, "| a |\n| - | - |", "<p>| a |\n| - | - |</p>\n")
	assertHTML(t, c, "|||\n| - | - |", "<p>|||\n| - | - |</p>\n")
	header := "<table>\n<thead>\n<tr>\n<th>a</th>\n<th>b</th>\n</tr>\n</thead>"
	input := "| a | b |\n| - | - |\n||\n| later | row |"
	assertHTML(t, c, input, header+"\n</table>\n")
	cfg.Table.MaxAutocompletedCells = 1
	c = configured(t, NewEnvironment(cfg))
	assertHTML(t, c, input, header+"\n</table>\n")
	assertHTML(t, c, "| a |\n| - | - |\n| b |", strings.Replace(header, "<th>b</th>", "<th></th>", 1)+"\n</table>\n")
	cfg.Table.MaxAutocompletedCells = 2
	c = configured(t, NewEnvironment(cfg))
	assertHTML(t, c, input, header+"\n<tbody>\n<tr>\n<td></td>\n<td></td>\n</tr>\n<tr>\n<td>later</td>\n<td>row</td>\n</tr>\n</tbody>\n</table>\n")
}

func TestTableEscapedPipeLinearWork(t *testing.T) {
	const rows = 1000
	c := configured(t, NewDefaultEnvironment())
	assertHTML(t, c,
		"| a | b |\n| - | - |\n"+strings.Repeat("| `x\\|y` `z\\|w` | second |\n", rows),
		"<table>\n<thead>\n<tr>\n<th>a</th>\n<th>b</th>\n</tr>\n</thead>\n<tbody>\n"+
			strings.Repeat("<tr>\n<td><code>x|y</code> <code>z|w</code></td>\n<td>second</td>\n</tr>\n", rows)+
			"</tbody>\n</table>\n")
}

func TestTableTrailingEscapedPipe(t *testing.T) {
	c := configured(t, NewDefaultEnvironment())
	assertHTML(t, c,
		"| a | b |\n| - | - |\n| one | two\\|",
		"<table>\n<thead>\n<tr>\n<th>a</th>\n<th>b</th>\n</tr>\n</thead>\n<tbody>\n<tr>\n<td>one</td>\n<td>two|</td>\n</tr>\n</tbody>\n</table>\n")
	// Pinned league/commonmark removes one backslash immediately before any pipe
	// during table splitting before inline parsing, so \\| renders as |, \\\| as \|,
	// and a\\|b stays in one cell as a|b.
	assertHTML(t, c,
		"| a | b |\n| - | - |\n| one | two\\\\|",
		"<table>\n<thead>\n<tr>\n<th>a</th>\n<th>b</th>\n</tr>\n</thead>\n<tbody>\n<tr>\n<td>one</td>\n<td>two|</td>\n</tr>\n</tbody>\n</table>\n")
	assertHTML(t, c,
		"| a | b |\n| - | - |\n| one | two\\\\\\|",
		"<table>\n<thead>\n<tr>\n<th>a</th>\n<th>b</th>\n</tr>\n</thead>\n<tbody>\n<tr>\n<td>one</td>\n<td>two\\|</td>\n</tr>\n</tbody>\n</table>\n")
	assertHTML(t, c,
		"| a | b |\n| - | - |\n| a\\\\|b | c |",
		"<table>\n<thead>\n<tr>\n<th>a</th>\n<th>b</th>\n</tr>\n</thead>\n<tbody>\n<tr>\n<td>a|b</td>\n<td>c</td>\n</tr>\n</tbody>\n</table>\n")
	assertHTML(t, c,
		"| a |\n| - |\n| `x\\|`",
		"<table>\n<thead>\n<tr>\n<th>a</th>\n</tr>\n</thead>\n<tbody>\n<tr>\n<td><code>x|</code></td>\n</tr>\n</tbody>\n</table>\n")
	assertHTML(t, c,
		"| a |\n| - |\n| `x\\\\|`",
		"<table>\n<thead>\n<tr>\n<th>a</th>\n</tr>\n</thead>\n<tbody>\n<tr>\n<td><code>x\\|</code></td>\n</tr>\n</tbody>\n</table>\n")
	assertHTML(t, c,
		"| a |\n| - |\n| [x](/a\\\\|b) |",
		"<table>\n<thead>\n<tr>\n<th>a</th>\n</tr>\n</thead>\n<tbody>\n<tr>\n<td><a href=\"/a%7Cb\">x</a></td>\n</tr>\n</tbody>\n</table>\n")
}

func TestFootnoteLinearLookup(t *testing.T) {
	const count = 500
	var input strings.Builder
	for i := count; i > 0; i-- {
		fmt.Fprintf(&input, "[^note-%d] ", i)
	}
	fmt.Fprintf(&input, "[^note-%d]\n", count)
	for i := 1; i <= count; i++ {
		fmt.Fprintf(&input, "\n[^note-%d]: definition %d\n", i, i)
	}
	c := configured(t, NewDefaultEnvironment().AddExtension(ExtensionFootnote))
	result, err := c.Convert(input.String())
	if err != nil {
		t.Fatal(err)
	}
	blocks := result.Document().Blocks()
	if len(blocks) != count+1 {
		t.Fatalf("got %d blocks, want %d", len(blocks), count+1)
	}
	for i, note := range blocks[1:] {
		want := fmt.Sprintf("definition %d", count-i)
		if note.Kind() != NodeFootnote || note.Text() != want {
			t.Fatalf("footnote %d: got %q, want %q", i+1, note.Text(), want)
		}
	}
	if !strings.Contains(result.Content(), `href="#fnref:note-500__2"`) {
		t.Fatal("missing repeated reference backlink")
	}
}

func TestSoftNestingSuppressesTablesAndFootnotes(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxNestingLevel = 0
	c := configured(t, NewEnvironment(cfg).AddExtension(ExtensionFootnote))
	assertHTML(t, c, "| a | b |\n| - | - |\n\n[^a]: note", "<p>| a | b |\n| - | - |</p>\n<p>[^a]: note</p>\n")
	assertHTML(t, c, "[x]: /page\n[^a]: note\n\n[x]", "<p>[^a]: note</p>\n<p><a href=\"/page\">x</a></p>\n")
	cfg.MaxNestingLevel = 1
	c = configured(t, NewEnvironment(cfg).AddExtension(ExtensionFootnote))
	assertHTML(t, c, "> | a | b |\n> | - | - |\n>\n> [^a]: note",
		"<blockquote>\n<p>| a | b |\n| - | - |</p>\n<p>[^a]: note</p>\n</blockquote>\n")
}

func TestUnicodeHeadingSlugs(t *testing.T) {
	cfg := DefaultConfig()
	cfg.HeadingPermalink.Insert = PermalinkNone
	cfg.HeadingPermalink.ApplyIDToHeading = true
	c := configured(t, NewEnvironment(cfg).AddExtension(ExtensionHeadingPermalink))
	assertHTML(t, c, "# ΟΣ\n\n# ΣΟΣ\n\n# İSTANBUL\n\n# ΟΣ.Α",
		"<h1 id=\"content-ος\">ΟΣ</h1>\n<h1 id=\"content-σος\">ΣΟΣ</h1>\n"+
			"<h1 id=\"content-i\u0307stanbul\">İSTANBUL</h1>\n<h1 id=\"content-οσα\">ΟΣ.Α</h1>\n")
}

func TestMultilineAndEscapedInlineFootnotes(t *testing.T) {
	c := configured(t, NewDefaultEnvironment().AddExtension(ExtensionFootnote))
	result, err := c.Convert("A^[line1\nline2], B^[a \\] b].\n\n^[unclosed\n\nother]")
	if err != nil {
		t.Fatal(err)
	}
	html := result.Content()
	for _, want := range []string{
		`id="fnref:line1-line2"`, "<p>line1\nline2&nbsp;", `id="fnref:a--b"`, "<p>a \\] b&nbsp;",
		"<p>^[unclosed</p>\n<p>other]</p>",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in %q", want, html)
		}
	}
}

func TestSnapshotDecodedByteBudget(t *testing.T) {
	// &nGt; is 5 source bytes and decodes to 6 UTF-8 bytes ("\u226b\u20d2").
	// Test c.parse() directly so the HTML renderer cannot mask snapshot overruns.
	cases := []struct {
		name  string
		input string
		limit int
	}{
		{"text-entity", "&nGt;", 5},
		{"link-destination-entity", "[x](&nGt;)", 6},
		{"link-title-entity", `[x](/a "&nGt;")`, 8},
		{"code-info-entity", "```&nGt;\n```\n", 5},
		// U+023A (2 UTF-8 bytes) lowercases to U+2C65 (3 UTF-8 bytes).
		{"footnote-label-lowercase", "A[^Ⱥ]\n\n[^Ⱥ]: x", 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.MaxOutputBytes = tc.limit
			c := configured(t, NewEnvironment(cfg).AddExtension(ExtensionFootnote))
			if _, err := c.parse(tc.input); !errors.Is(err, ErrOutputTooLarge) {
				t.Fatalf("parse(%q) with limit %d: got %v, want ErrOutputTooLarge", tc.input, tc.limit, err)
			}
			cfg.MaxOutputBytes = tc.limit + 2
			c = configured(t, NewEnvironment(cfg).AddExtension(ExtensionFootnote))
			if _, err := c.parse(tc.input); err != nil {
				t.Fatalf("parse(%q) with headroom %d: got unexpected error %v", tc.input, cfg.MaxOutputBytes, err)
			}
		})
	}
}
