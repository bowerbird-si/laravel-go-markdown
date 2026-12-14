package laravelmarkdown

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"github.com/bowerbird-si/laravel-go-markdown"
	"github.com/bowerbird-si/laravel-go-markdown/internal/viewfs"
	"go.laravel.com/config"
)

// Config holds PHP's config/markdown.php settings and the application's view
// paths. For example, set cfg.Config.Extensions to select built-in extensions.
type Config struct {
	markdown.Config

	// ViewRoots lists plain Markdown source directories in finder order.
	ViewRoots []string

	// CompiledDirectory is the application-owned HTML cache directory.
	CompiledDirectory string

	// Extensions adds application registrations after the built-in settings.
	// Use a callback to register a custom node renderer on the environment.
	Extensions []func(*markdown.Environment)
}

// DefaultConfig returns the PHP configuration defaults with raw HTML stripped,
// unsafe URLs blocked, and view integration enabled.
func DefaultConfig() Config { return Config{Config: markdown.DefaultConfig()} }

// Validate checks configuration values without touching the filesystem.
func (c Config) Validate() error {
	for _, root := range c.ViewRoots {
		if root == "" || invalidPath(root) {
			return &markdown.Error{Kind: markdown.ErrConfig, Cause: errors.New("invalid markdown view root")}
		}
	}
	if invalidPath(c.CompiledDirectory) {
		return &markdown.Error{Kind: markdown.ErrConfig, Cause: errors.New("invalid markdown compiled directory")}
	}
	return c.Config.Validate()
}

func invalidPath(path string) bool {
	return viewfs.HasParent(path) || strings.ContainsRune(path, 0)
}

func (c Config) clone() Config {
	c.Config = c.Config.Clone()
	c.ViewRoots = slices.Clone(c.ViewRoots)
	c.Extensions = slices.Clone(c.Extensions)
	return c
}

// String describes the active safety settings and resource limits for logging.
func (c Config) String() string {
	return fmt.Sprintf("laravelmarkdown.Config{Views:%t, HTMLInput:%s, AllowUnsafeLinks:%t, MaxNestingLevel:%d, MaxDelimitersPerLine:%d, MaxParseDepth:%d, MaxInputBytes:%d, MaxOutputBytes:%d, ViewRoots:%d, Extensions:%d}",
		c.Views, c.HTMLInput, c.AllowUnsafeLinks, c.MaxNestingLevel, c.MaxDelimitersPerLine,
		c.MaxParseDepth, c.MaxInputBytes, c.MaxOutputBytes, len(c.ViewRoots), len(c.Extensions))
}

// GoString returns the same diagnostic representation as String.
func (c Config) GoString() string { return c.String() }

// LogValue returns the diagnostic representation for slog.
func (c Config) LogValue() slog.Value { return slog.StringValue(c.String()) }

func (c *Config) readFrom(env *config.Env) {
	c.Views = env.Bool("MARKDOWN_VIEWS", c.Views)
	c.AllowUnsafeLinks = env.Bool("MARKDOWN_ALLOW_UNSAFE_LINKS", c.AllowUnsafeLinks)
	c.HTMLInput = env.Value("MARKDOWN_HTML_INPUT", c.HTMLInput, parseHTMLInput)
	c.MaxNestingLevel = env.Value("MARKDOWN_MAX_NESTING_LEVEL", c.MaxNestingLevel, parseBudget)
	c.MaxDelimitersPerLine = env.Value("MARKDOWN_MAX_DELIMITERS_PER_LINE", c.MaxDelimitersPerLine, parseBudget)
	c.MaxParseDepth = env.Value("MARKDOWN_MAX_PARSE_DEPTH", c.MaxParseDepth, parseDepth)
	c.MaxInputBytes = env.Value("MARKDOWN_MAX_INPUT_BYTES", c.MaxInputBytes, parseNonnegative)
	c.MaxOutputBytes = env.Value("MARKDOWN_MAX_OUTPUT_BYTES", c.MaxOutputBytes, func(raw string) (int, error) {
		if strings.EqualFold(raw, "unlimited") {
			return markdown.Unlimited, nil
		}
		return parseDepth(raw)
	})
	c.Config.Extensions = env.Value("MARKDOWN_EXTENSIONS", c.Config.Extensions, parseExtensions)
	c.CompiledDirectory = env.Value("MARKDOWN_COMPILED_DIR", c.CompiledDirectory, func(raw string) (string, error) {
		if invalidPath(raw) {
			return "", errors.New("isn't a valid compiled directory")
		}
		return raw, nil
	})
}

func parseHTMLInput(raw string) (markdown.HTMLInput, error) {
	mode := markdown.HTMLInput(strings.ToLower(raw))
	switch mode {
	case markdown.HTMLStrip, markdown.HTMLEscape, markdown.HTMLAllow:
		return mode, nil
	default:
		return "", errors.New("isn't strip, escape, or allow")
	}
}

func parseBudget(raw string) (int, error) {
	if strings.EqualFold(raw, "unlimited") {
		return markdown.Unlimited, nil
	}
	return parseNonnegative(raw)
}

func parseNonnegative(raw string) (int, error) {
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0, errors.New("isn't a non-negative integer")
	}
	return n, nil
}

func parseDepth(raw string) (int, error) {
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, errors.New("isn't a positive integer")
	}
	return n, nil
}

func parseExtensions(raw string) ([]markdown.Extension, error) {
	var extensions []markdown.Extension
	for item := range strings.SplitSeq(raw, ",") {
		ext, err := markdown.ParseExtension(strings.TrimSpace(item))
		if err != nil {
			return nil, errors.New("isn't a list of known markdown extensions")
		}
		extensions = append(extensions, ext)
	}
	return extensions, nil
}
