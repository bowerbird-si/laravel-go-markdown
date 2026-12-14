package markdown

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
)

// Unlimited disables a finite nesting, delimiter, or output budget.
const Unlimited = math.MaxInt

// DefaultMaxOutputBytes is the Go expansion and HTML output limit used by DefaultConfig.
const DefaultMaxOutputBytes = 10 << 20

// HTMLInput is League's html_input setting. Use HTMLStrip for untrusted input.
type HTMLInput string

const (
	// HTMLStrip suppresses raw HTML.
	HTMLStrip HTMLInput = "strip"
	// HTMLEscape renders raw HTML as text.
	HTMLEscape HTMLInput = "escape"
	// HTMLAllow emits raw HTML and requires trusted input.
	HTMLAllow HTMLInput = "allow"
)

// ParseHTMLInput parses League's strip, escape, and allow modes.
func ParseHTMLInput(name string) (HTMLInput, error) {
	switch name {
	case "strip":
		return HTMLStrip, nil
	case string(HTMLEscape), string(HTMLAllow):
		return HTMLInput(name), nil
	default:
		return HTMLStrip, configError("unknown HTML input mode %q", name)
	}
}

// UnmarshalJSON reads League's html_input string.
func (m *HTMLInput) UnmarshalJSON(data []byte) error {
	var name string
	if err := json.Unmarshal(data, &name); err != nil {
		return err
	}
	mode, err := ParseHTMLInput(name)
	if err == nil {
		*m = mode
	}
	return err
}

// MarshalJSON writes League's html_input string.
func (m HTMLInput) MarshalJSON() ([]byte, error) {
	if m == "" {
		return json.Marshal("strip")
	}
	return json.Marshal(string(m))
}

// Extension identifies a built-in League extension. For example, add ExtensionTable to parse pipe tables.
type Extension string

const (
	// ExtensionCommonMarkCore enables the standard syntax and renderers.
	ExtensionCommonMarkCore Extension = "commonmark_core"
	// ExtensionTable enables GFM pipe tables.
	ExtensionTable Extension = "table"
	// ExtensionStrikethrough enables single- and double-tilde spans.
	ExtensionStrikethrough Extension = "strikethrough"
	// ExtensionTaskList enables task item checkboxes.
	ExtensionTaskList Extension = "task_list"
	// ExtensionAutolink enables bare URL and email links.
	ExtensionAutolink Extension = "autolink"
	// ExtensionDisallowedRawHTML escapes configured GFM raw HTML tags.
	ExtensionDisallowedRawHTML Extension = "disallowed_raw_html"
	// ExtensionSmartPunct enables typographic punctuation.
	ExtensionSmartPunct Extension = "smart_punct"
	// ExtensionGithubFlavoredMarkdown bundles Table, Strikethrough, TaskList, Autolink and DisallowedRawHTML.
	ExtensionGithubFlavoredMarkdown Extension = "github_flavored_markdown"
	// ExtensionFootnote enables footnotes and backlinks.
	ExtensionFootnote Extension = "footnote"
	// ExtensionHeadingPermalink enables heading anchors.
	ExtensionHeadingPermalink Extension = "heading_permalink"
)

func extensionKey(name string) string {
	name = strings.ToLower(name)
	name = strings.TrimSuffix(name, "extension")
	return strings.NewReplacer("_", "", "-", "").Replace(name)
}

// ParseExtension accepts League class names and snake-case or kebab-case names.
func ParseExtension(name string) (Extension, error) {
	short := name[strings.LastIndexByte(name, '\\')+1:]
	key := extensionKey(short)
	for _, ext := range []Extension{
		ExtensionCommonMarkCore, ExtensionTable, ExtensionStrikethrough, ExtensionTaskList,
		ExtensionAutolink, ExtensionDisallowedRawHTML, ExtensionSmartPunct,
		ExtensionGithubFlavoredMarkdown, ExtensionFootnote, ExtensionHeadingPermalink,
	} {
		if extensionKey(string(ext)) == key {
			return ext, nil
		}
	}
	return "", configError("unknown Markdown extension %q", name)
}

// UnmarshalJSON parses a League extension name.
func (e *Extension) UnmarshalJSON(data []byte) error {
	var name string
	if err := json.Unmarshal(data, &name); err != nil {
		return err
	}
	ext, err := ParseExtension(name)
	if err == nil {
		*e = ext
	}
	return err
}

// Register adds the League extension to an environment.
func (e Extension) Register(env *Environment) {
	if !slices.Contains(env.config.Extensions, e) {
		env.config.Extensions = append(env.config.Extensions, e)
	}
}

// SlugUniqueness is League's slug_normalizer.unique scope.
type SlugUniqueness string

const (
	// SlugUniqueDocument reserves a slug within one document.
	SlugUniqueDocument SlugUniqueness = "document"
	// SlugUniqueEnvironment reserves a slug across conversions sharing an environment.
	SlugUniqueEnvironment SlugUniqueness = "environment"
	// SlugUniqueNone allows duplicates.
	SlugUniqueNone SlugUniqueness = "none"
)

// UnmarshalJSON accepts League's document, environment and false settings, plus "none".
func (s *SlugUniqueness) UnmarshalJSON(data []byte) error {
	if bytes.Equal(data, []byte("false")) {
		*s = SlugUniqueNone
		return nil
	}
	var name string
	if err := json.Unmarshal(data, &name); err != nil {
		return err
	}
	switch SlugUniqueness(name) {
	case SlugUniqueDocument, SlugUniqueEnvironment, SlugUniqueNone:
		*s = SlugUniqueness(name)
		return nil
	default:
		return configError("unknown slug uniqueness %q", name)
	}
}

// PermalinkPosition is League's heading_permalink.insert setting.
type PermalinkPosition string

const (
	// PermalinkBefore places the link before the heading text.
	PermalinkBefore PermalinkPosition = "before"
	// PermalinkAfter places the link after the heading text.
	PermalinkAfter PermalinkPosition = "after"
	// PermalinkNone omits the link.
	PermalinkNone PermalinkPosition = "none"
)

// RendererConfig League's renderer settings. For example, set SoftBreak to " " to join lines.
type RendererConfig struct {
	// BlockSeparator separates sibling blocks.
	BlockSeparator string `json:"block_separator"`
	// InnerSeparator surrounds the contents of block containers.
	InnerSeparator string `json:"inner_separator"`
	// SoftBreak replaces an inline soft break.
	SoftBreak string `json:"soft_break"`
}

// CommonMarkConfig League's commonmark syntax settings. For example, turn off UseAsterisk to keep asterisks literal in emphasis.
type CommonMarkConfig struct {
	// EnableEm enables emphasis.
	EnableEm bool `json:"enable_em"`
	// EnableStrong enables strong emphasis.
	EnableStrong bool `json:"enable_strong"`
	// UseAsterisk enables the asterisk as an emphasis delimiter.
	UseAsterisk bool `json:"use_asterisk"`
	// UseUnderscore enables the underscore as an emphasis delimiter.
	UseUnderscore bool `json:"use_underscore"`
	// UnorderedListMarkers selects unordered list markers.
	UnorderedListMarkers []rune `json:"unordered_list_markers"`
}

// SlugNormalizerConfig League's slug_normalizer settings. For example, set MaxLength to 0 for unlimited length.
type SlugNormalizerConfig struct {
	// MaxLength limits the length in runes before suffixing.
	MaxLength int `json:"max_length"`
	// Unique selects the scope for collision suffixes.
	Unique SlugUniqueness `json:"unique"`
	// Prefix precedes the input to normalization.
	Prefix string `json:"prefix"`
	// Reserved lists pre-normalized slugs to exclude.
	Reserved []string `json:"reserved"`
}

// HeadingPermalinkConfig League's heading_permalink settings. For example, set Insert to PermalinkAfter to append the link.
type HeadingPermalinkConfig struct {
	// Insert selects link placement.
	Insert PermalinkPosition `json:"insert"`
	// IDPrefix prefixes the anchor ID.
	IDPrefix string `json:"id_prefix"`
	// FragmentPrefix prefixes the link fragment.
	FragmentPrefix string `json:"fragment_prefix"`
	// HTMLClass sets the link class.
	HTMLClass string `json:"html_class"`
	// Symbol sets the visible link text.
	Symbol string `json:"symbol"`
	// Title sets the link title.
	Title string `json:"title"`
	// HeadingClass sets the heading class.
	HeadingClass string `json:"heading_class"`
	// AriaHidden hides the link from the accessibility tree.
	AriaHidden bool `json:"aria_hidden"`
	// MinHeadingLevel sets the lowest eligible heading level.
	MinHeadingLevel int `json:"min_heading_level"`
	// MaxHeadingLevel sets the highest eligible heading level.
	MaxHeadingLevel int `json:"max_heading_level"`
	// ApplyIDToHeading places the ID on the heading.
	ApplyIDToHeading bool `json:"apply_id_to_heading"`
}

// TableConfig League's table settings. For example, set Wrap.Enabled to wrap tables in a div.
type TableConfig struct {
	// MaxAutocompletedCells caps synthesized cells per table.
	MaxAutocompletedCells int `json:"max_autocompleted_cells"`
	// Wrap configures an optional wrapper.
	Wrap TableWrapConfig `json:"wrap"`
	// Class sets the table class.
	Class string `json:"class"`
	// AlignmentAttributes overrides attributes for left, center and right alignment.
	AlignmentAttributes map[string]map[string]string `json:"alignment_attributes"`
}

// TableWrapConfig League's table.wrap settings. For example, set Tag to "section" to use a section element.
type TableWrapConfig struct {
	// Enabled enables the wrapper.
	Enabled bool `json:"enabled"`
	// Tag names the wrapper element.
	Tag string `json:"tag"`
	// Attributes sets wrapper attributes.
	Attributes map[string]string `json:"attributes"`
	// Class sets the wrapper class.
	Class string `json:"class"`
}

// FootnoteConfig League's footnote settings. For example, disable ContainerAddHR to omit the divider.
type FootnoteConfig struct {
	// ContainerAddHR adds a thematic break before the notes.
	ContainerAddHR bool `json:"container_add_hr"`
	// EnableInlineFootnotes Recognizes anonymous inline footnotes.
	EnableInlineFootnotes bool `json:"enable_inline_footnotes"`
	// RefClass sets the reference link class.
	RefClass string `json:"ref_class"`
	// RefIDPrefix prefixes reference IDs.
	RefIDPrefix string `json:"ref_id_prefix"`
	// FootnoteClass sets the class of each footnote item.
	FootnoteClass string `json:"footnote_class"`
	// FootnoteIDPrefix prefixes footnote IDs.
	FootnoteIDPrefix string `json:"footnote_id_prefix"`
	// ContainerClass sets the note container class.
	ContainerClass string `json:"container_class"`
	// BackrefClass sets the backlink class.
	BackrefClass string `json:"backref_class"`
	// BackrefSymbol sets the visible backlink text.
	BackrefSymbol string `json:"backref_symbol"`
}

// DisallowedRawHTMLConfig League's disallowed_raw_html settings. For example, use []string{"script"} to filter script tags only.
type DisallowedRawHTMLConfig struct {
	// DisallowedTags names the HTML tags to escape regardless of case.
	DisallowedTags []string `json:"disallowed_tags"`
}

// Config Holds the settings from PHP's config/markdown.php and Go resource limits. Start with DefaultConfig().
type Config struct {
	// Views enables view integration in adapters.
	Views bool `json:"views"`
	// Extensions selects built-in extensions.
	Extensions []Extension `json:"extensions"`
	// Renderer configures HTML separators.
	Renderer RendererConfig `json:"renderer"`
	// CommonMark configures emphasis and list markers.
	CommonMark CommonMarkConfig `json:"commonmark"`
	// HTMLInput selects how raw HTML is handled.
	HTMLInput HTMLInput `json:"html_input"`
	// AllowUnsafeLinks permits otherwise restricted URL schemes.
	AllowUnsafeLinks bool `json:"allow_unsafe_links"`
	// MaxNestingLevel limits Markdown block openings, preserving excess syntax as text where supported.
	MaxNestingLevel int `json:"max_nesting_level"`
	// MaxDelimitersPerLine limits potential delimiters per physical line.
	MaxDelimitersPerLine int `json:"max_delimiters_per_line"`
	// MaxParseDepth limits AST depth, subject to a hard ceiling of 512.
	MaxParseDepth int `json:"max_parse_depth"`
	// MaxInputBytes limits input bytes, with zero allowing any size.
	MaxInputBytes int `json:"max_input_bytes"`
	// MaxOutputBytes limits both AST expansion and rendered HTML. Use Unlimited to disable it.
	MaxOutputBytes int `json:"max_output_bytes"`
	// SlugNormalizer configures heading slug normalization.
	SlugNormalizer SlugNormalizerConfig `json:"slug_normalizer"`
	// HeadingPermalink configures heading anchors.
	HeadingPermalink HeadingPermalinkConfig `json:"heading_permalink"`
	// Table configures tables.
	Table TableConfig `json:"table"`
	// Footnote configures footnotes.
	Footnote FootnoteConfig `json:"footnote"`
	// DisallowedRawHTML configures GFM raw HTML filtering.
	DisallowedRawHTML DisallowedRawHTMLConfig `json:"disallowed_raw_html"`
}

// UnmarshalJSON accepts single-character strings as League's unordered_list_markers.
func (c *CommonMarkConfig) UnmarshalJSON(data []byte) error {
	type commonmark CommonMarkConfig
	decoded := struct {
		*commonmark
		Markers json.RawMessage `json:"unordered_list_markers"`
	}{commonmark: (*commonmark)(c)}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	if decoded.Markers == nil {
		return nil
	}
	var names []string
	if err := json.Unmarshal(decoded.Markers, &names); err != nil {
		return json.Unmarshal(decoded.Markers, &c.UnorderedListMarkers)
	}
	c.UnorderedListMarkers = make([]rune, 0, len(names))
	for _, name := range names {
		runes := []rune(name)
		if len(runes) != 1 {
			return configError("list marker %q must be one character", name)
		}
		c.UnorderedListMarkers = append(c.UnorderedListMarkers, runes[0])
	}
	return nil
}

// DefaultConfig returns Laravel Markdown defaults with unsafe URLs disabled.
func DefaultConfig() Config {
	return Config{
		Views:      true,
		Extensions: []Extension{ExtensionCommonMarkCore, ExtensionTable},
		Renderer:   RendererConfig{BlockSeparator: "\n", InnerSeparator: "\n", SoftBreak: "\n"},
		CommonMark: CommonMarkConfig{
			EnableEm: true, EnableStrong: true, UseAsterisk: true, UseUnderscore: true,
			UnorderedListMarkers: []rune{'-', '+', '*'},
		},
		HTMLInput:       HTMLStrip,
		MaxNestingLevel: Unlimited, MaxDelimitersPerLine: Unlimited, MaxParseDepth: 256,
		MaxOutputBytes: DefaultMaxOutputBytes,
		SlugNormalizer: SlugNormalizerConfig{MaxLength: 255, Unique: SlugUniqueDocument},
		HeadingPermalink: HeadingPermalinkConfig{
			Insert: PermalinkBefore, IDPrefix: "content", FragmentPrefix: "content",
			HTMLClass: "heading-permalink", Symbol: "¶", Title: "Permalink",
			AriaHidden: true, MinHeadingLevel: 1, MaxHeadingLevel: 6,
		},
		Table: TableConfig{MaxAutocompletedCells: 10000, Wrap: TableWrapConfig{Tag: "div"}},
		Footnote: FootnoteConfig{
			ContainerAddHR: true, EnableInlineFootnotes: true, RefClass: "footnote-ref",
			RefIDPrefix: "fnref:", FootnoteClass: "footnote", FootnoteIDPrefix: "fn:",
			ContainerClass: "footnotes", BackrefClass: "footnote-backref", BackrefSymbol: "↩",
		},
		DisallowedRawHTML: DisallowedRawHTMLConfig{
			DisallowedTags: []string{"title", "textarea", "style", "xmp", "iframe", "noembed", "noframes", "script", "plaintext"},
		},
	}
}

// Validate checks League settings and returns an ErrConfig error for invalid values.
func (c Config) Validate() error {
	switch {
	case c.MaxInputBytes < 0:
		return configError("max_input_bytes must be non-negative")
	case c.MaxOutputBytes < 0:
		return configError("max_output_bytes must be non-negative")
	case c.MaxNestingLevel < 0:
		return configError("max_nesting_level must be non-negative")
	case c.MaxDelimitersPerLine < 0:
		return configError("max_delimiters_per_line must be non-negative")
	case c.MaxParseDepth <= 0:
		return configError("max_parse_depth must be positive")
	case c.Table.MaxAutocompletedCells < 0:
		return configError("table.max_autocompleted_cells must be non-negative")
	case c.SlugNormalizer.MaxLength < 0:
		return configError("slug_normalizer.max_length must be non-negative")
	case c.Table.Wrap.Enabled && !validTag(c.Table.Wrap.Tag):
		return configError("invalid table wrapper tag %q", c.Table.Wrap.Tag)
	}
	switch c.HTMLInput {
	case "", HTMLStrip, HTMLEscape, HTMLAllow:
	default:
		return configError("unknown HTML input mode %q", c.HTMLInput)
	}
	switch c.SlugNormalizer.Unique {
	case "", SlugUniqueDocument, SlugUniqueEnvironment, SlugUniqueNone:
	default:
		return configError("unknown slug uniqueness %q", c.SlugNormalizer.Unique)
	}
	switch c.HeadingPermalink.Insert {
	case "", PermalinkBefore, PermalinkAfter, PermalinkNone:
	default:
		return configError("unknown permalink position %q", c.HeadingPermalink.Insert)
	}
	for _, ext := range c.Extensions {
		if canonical, err := ParseExtension(string(ext)); err != nil || canonical != ext {
			return configError("unknown extension %q", ext)
		}
	}
	return nil
}

// Clone returns independent copies of the League configuration's mutable fields.
func (c Config) Clone() Config {
	c.Extensions = slices.Clone(c.Extensions)
	c.CommonMark.UnorderedListMarkers = slices.Clone(c.CommonMark.UnorderedListMarkers)
	c.SlugNormalizer.Reserved = slices.Clone(c.SlugNormalizer.Reserved)
	c.DisallowedRawHTML.DisallowedTags = slices.Clone(c.DisallowedRawHTML.DisallowedTags)
	c.Table.Wrap.Attributes = maps.Clone(c.Table.Wrap.Attributes)
	c.Table.AlignmentAttributes = maps.Clone(c.Table.AlignmentAttributes)
	for name, attrs := range c.Table.AlignmentAttributes {
		c.Table.AlignmentAttributes[name] = maps.Clone(attrs)
	}
	return c
}

func configError(format string, args ...any) error {
	return &Error{Kind: ErrConfig, Cause: fmt.Errorf(format, args...)}
}
