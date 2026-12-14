package markdown

import (
	"maps"
	"slices"
	"sort"

	"github.com/yuin/goldmark/parser"
)

// EnvironmentExtension is League's extension registration interface.
// For example, ExtensionTaskList registers task syntax and its checkbox renderer.
type EnvironmentExtension interface {
	// Register adds syntax or renderers to the League environment.
	Register(*Environment)
}

type rendererRegistration struct {
	renderer NodeRenderer
	priority int
}

// Environment holds League configuration, extensions and renderer registrations.
// Configure it before creating a converter. Converter snapshots can be used concurrently.
type Environment struct {
	config    Config
	renderers map[NodeKind][]rendererRegistration
	slugger   *SlugNormalizer
}

// NewEnvironment creates a League environment with a copy of cfg.
func NewEnvironment(cfg Config) *Environment {
	return &Environment{config: cfg.Clone(), slugger: NewSlugNormalizer()}
}

// NewDefaultEnvironment creates an environment with DefaultConfig.
func NewDefaultEnvironment() *Environment {
	return NewEnvironment(DefaultConfig())
}

// Config returns an independent copy of the active League configuration.
func (e *Environment) Config() Config { return e.config.Clone() }

// ConfigMut returns editable League settings for subsequent converter creation.
func (e *Environment) ConfigMut() *Config { return &e.config }

// AddExtension registers a built-in or custom League extension.
func (e *Environment) AddExtension(ext EnvironmentExtension) *Environment {
	ext.Register(e)
	return e
}

// AddRenderer registers a League renderer. Higher priorities run first and ties use registration order.
// A priority of 10 lets a custom renderer run before the standard renderer at 0.
func (e *Environment) AddRenderer(kind NodeKind, r NodeRenderer, priority int) *Environment {
	if e.renderers == nil {
		e.renderers = make(map[NodeKind][]rendererRegistration)
	}
	chain := e.renderers[kind]
	i := sort.Search(len(chain), func(i int) bool { return chain[i].priority < priority })
	e.renderers[kind] = slices.Insert(chain, i, rendererRegistration{r, priority})
	return e
}

// HasExtension reports whether a League extension is enabled directly or by the GFM bundle.
func (e *Environment) HasExtension(ext Extension) bool {
	if slices.Contains(e.config.Extensions, ext) {
		return true
	}
	switch ext {
	case ExtensionTable, ExtensionStrikethrough, ExtensionTaskList, ExtensionAutolink, ExtensionDisallowedRawHTML:
		return slices.Contains(e.config.Extensions, ExtensionGithubFlavoredMarkdown)
	default:
		return false
	}
}

// CanCacheHTML reports whether repeated conversions can reuse Markdown HTML.
func (e *Environment) CanCacheHTML() bool {
	return len(e.renderers) == 0 &&
		!(e.HasExtension(ExtensionHeadingPermalink) && e.config.SlugNormalizer.Unique == SlugUniqueEnvironment)
}

// Clone copies configuration and renderer registrations while sharing the League slug history.
func (e *Environment) Clone() *Environment {
	clone := &Environment{config: e.config.Clone(), slugger: e.slugger, renderers: maps.Clone(e.renderers)}
	for kind, chain := range clone.renderers {
		clone.renderers[kind] = slices.Clone(chain)
	}
	return clone
}

// Converter is League's MarkdownConverter, with an immutable environment snapshot.
// Custom renderers must support concurrent use when the converter is shared.
type Converter struct {
	env    *Environment
	parser parser.Parser
}

// NewConverter validates and snapshots a League environment. A nil environment uses DefaultConfig.
func NewConverter(env *Environment) (*Converter, error) {
	if env == nil {
		env = NewDefaultEnvironment()
	}
	env = env.Clone()
	if err := env.config.Validate(); err != nil {
		return nil, err
	}
	if env.slugger == nil {
		env.slugger = NewSlugNormalizer()
	}
	return &Converter{env: env, parser: newParser(env)}, nil
}

var defaultConverter = func() *Converter {
	c, err := NewConverter(nil)
	if err != nil {
		panic(err)
	}
	return c
}()

// NewDefaultConverter returns a League converter configured with safe defaults.
func NewDefaultConverter() *Converter { return defaultConverter }

// ConvertDefault renders Markdown with the default League environment.
func ConvertDefault(input string) (*RenderedContent, error) {
	return defaultConverter.Convert(input)
}

// ConvertDefault renders Markdown with package defaults independently of the receiver's settings.
func (*Converter) ConvertDefault(input string) (*RenderedContent, error) {
	return ConvertDefault(input)
}

// Environment returns an editable copy of the settings used by the League converter.
func (c *Converter) Environment() *Environment { return c.env.Clone() }

// Convert parses Markdown into an owned document and renders it to HTML.
func (c *Converter) Convert(input string) (*RenderedContent, error) {
	document, err := c.parse(input)
	if err != nil {
		return nil, err
	}
	content, err := render(document, c.env)
	if err != nil {
		return nil, err
	}
	return &RenderedContent{content: content, document: document}, nil
}

// RenderedContent is League's rendered HTML and its owned document.
type RenderedContent struct {
	content  string
	document *Document
}

// Content returns the HTML, like League's getContent.
func (r *RenderedContent) Content() string { return r.content }

// String returns the HTML, like League's string conversion.
func (r *RenderedContent) String() string { return r.content }

// Document returns the parsed document, like League's getDocument.
func (r *RenderedContent) Document() *Document { return r.document }
