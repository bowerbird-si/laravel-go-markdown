package laravelmarkdown

import (
	"crypto/sha256"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/bowerbird-si/laravel-go-markdown"
	"github.com/bowerbird-si/laravel-go-markdown/internal/viewfs"
)

// CommonMarkCompiler is PHP's plain Markdown view compiler. For example, call
// Compile("help.md") with an application-owned source root and cache directory.
type CommonMarkCompiler struct {
	converter   *markdown.Converter
	roots       []string
	compiled    string
	inputLimit  int
	outputLimit int
	cacheable   bool
	fingerprint [sha256.Size]byte
}

// NewCommonMarkCompiler constructs a compiler with the given roots and cache
// directory. A nil converter uses the package defaults. An empty compiledDir
// disables disk caching. Confined disk operations are available on Unix.
func NewCommonMarkCompiler(converter *markdown.Converter, viewRoots []string, compiledDir string) *CommonMarkCompiler {
	if converter == nil {
		converter = markdown.NewDefaultConverter()
	}
	env := converter.Environment()
	cfg := env.Config()
	// Reject ambiguous cache keys for malformed UTF-8 in application config.
	canonical, err := json.Marshal(cfg, json.Deterministic(true))
	return &CommonMarkCompiler{
		converter:   converter,
		roots:       slices.Clone(viewRoots),
		compiled:    compiledDir,
		inputLimit:  cfg.MaxInputBytes,
		outputLimit: cfg.MaxOutputBytes,
		cacheable:   err == nil && compiledDir != "" && env.CanCacheHTML() && cfg.SlugNormalizer.Unique != markdown.SlugUniqueEnvironment,
		fingerprint: sha256.Sum256(canonical),
	}
}

// CompiledDirectory returns the cache directory corresponding to PHP's view.compiled.
func (c *CommonMarkCompiler) CompiledDirectory() string { return c.compiled }

// Compile reads a regular .md file beneath a configured root and returns its
// HTML. Use an absolute path within a root or a path relative to the roots.
func (c *CommonMarkCompiler) Compile(source string) (string, error) {
	file, err := c.readSource(source)
	if err != nil {
		return "", err
	}
	return c.compile(file)
}

// CompiledPath returns the hash-named cache path for the current source
// contents, even if the cache has yet to be populated.
func (c *CommonMarkCompiler) CompiledPath(source string) (string, error) {
	file, err := c.readSource(source)
	if err != nil {
		return "", err
	}
	return filepath.Join(c.compiled, c.cacheName(file)), nil
}

// CompileFS compiles a plain .md view in a trusted, stable fs.FS such as
// embed.FS. Use Compile for a disk tree that can change concurrently.
func (c *CommonMarkCompiler) CompileFS(files fs.FS, name string) (string, error) {
	if path.Ext(name) != ".md" {
		return "", viewError(name, nil)
	}
	file, err := viewfs.OpenFS(files, name)
	if err != nil {
		return "", viewError(name, err)
	}
	defer file.Close()
	text, info, err := viewfs.Read(file, c.inputLimit)
	if err != nil {
		return "", err
	}
	return c.compile(sourceFile{name: "fs:" + name, text: text, mtime: info.ModTime()})
}

type sourceFile struct {
	name  string
	text  string
	mtime time.Time
}

func (c *CommonMarkCompiler) readSource(source string) (sourceFile, error) {
	if filepath.Ext(source) != ".md" || invalidPath(source) {
		return sourceFile{}, viewError(source, nil)
	}
	var openErr error
	for _, root := range c.roots {
		if root == "" || invalidPath(root) {
			openErr = fs.ErrInvalid
			continue
		}
		absRoot, err := filepath.Abs(root)
		if err != nil {
			return sourceFile{}, err
		}
		relative := source
		if filepath.IsAbs(source) {
			relative, err = filepath.Rel(absRoot, source)
			if err != nil || !filepath.IsLocal(relative) {
				continue
			}
		}
		dir, err := viewfs.OpenDirectory(absRoot, false)
		if err != nil {
			openErr = err
			continue
		}
		file, err := dir.OpenRegular(relative)
		_ = dir.Close()
		if err != nil {
			openErr = err
			continue
		}
		defer file.Close()
		text, info, err := viewfs.Read(file, c.inputLimit)
		if err != nil {
			return sourceFile{}, err
		}
		return sourceFile{name: filepath.Join(absRoot, relative), text: text, mtime: info.ModTime()}, nil
	}
	return sourceFile{}, viewError(source, openErr)
}

func viewError(source string, cause error) error {
	if cause == nil {
		cause = fs.ErrNotExist
	}
	return &markdown.Error{Kind: markdown.ErrViewNotFound, Cause: fmt.Errorf("%q: %w", source, cause)}
}

func (c *CommonMarkCompiler) cacheName(file sourceFile) string {
	// Fixed-width digests keep the boundaries between all fields unambiguous.
	hash := sha256.New()
	for _, field := range []string{markdown.Version, file.name, file.text, file.mtime.UTC().Format(time.RFC3339Nano)} {
		digest := sha256.Sum256([]byte(field))
		hash.Write(digest[:])
	}
	hash.Write(c.fingerprint[:])
	return fmt.Sprintf("%x.md", hash.Sum(nil))
}

func (c *CommonMarkCompiler) compile(source sourceFile) (string, error) {
	if !c.cacheable {
		return c.convert(source.text)
	}
	dir, err := viewfs.OpenDirectory(c.compiled, true)
	if err != nil {
		return "", fmt.Errorf("open markdown cache: %w", err)
	}
	defer dir.Close()
	name := c.cacheName(source)
	file, err := dir.OpenRegular(name)
	if err == nil {
		defer file.Close()
		limit := c.inputLimit
		// Read treats zero as unbounded. Read at most one byte for a
		// zero output budget so an empty cached result can still fit.
		outputReadLimit := max(1, c.outputLimit)
		outputControlsRead := c.outputLimit != markdown.Unlimited && (limit == 0 || outputReadLimit < limit)
		if outputControlsRead {
			limit = outputReadLimit
		}
		html, _, err := viewfs.Read(file, limit)
		if len(html) > c.outputLimit || outputControlsRead && errors.Is(err, markdown.ErrInputTooLarge) {
			return "", &markdown.Error{Kind: markdown.ErrOutputTooLarge}
		}
		return html, err
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("open compiled markdown: %w", err)
	}
	html, err := c.convert(source.text)
	if err != nil {
		return "", err
	}
	// The HTML may expand beyond the input limit. Return it without caching
	// when a later bounded cache read could not read it.
	if !utf8.ValidString(html) || c.inputLimit > 0 && len(html) > c.inputLimit {
		return html, nil
	}
	if err := dir.Publish(name, html); err != nil {
		return "", fmt.Errorf("publish compiled markdown: %w", err)
	}
	return html, nil
}

func (c *CommonMarkCompiler) convert(input string) (string, error) {
	rendered, err := c.converter.Convert(input)
	if err != nil {
		return "", err
	}
	return rendered.Content(), nil
}
