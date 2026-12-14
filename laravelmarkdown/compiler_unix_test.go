//go:build unix

package laravelmarkdown_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-markdown"
	"github.com/bowerbird-si/laravel-go-markdown/laravelmarkdown"
	"golang.org/x/sys/unix"
)

func writeFile(t *testing.T, name, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func testRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func cachePath(t *testing.T, compiler *laravelmarkdown.CommonMarkCompiler, source string) string {
	t.Helper()
	path, err := compiler.CompiledPath(source)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCompilerCacheAndInvalidation(t *testing.T) {
	root := testRoot(t)
	views, cache := filepath.Join(root, "views"), filepath.Join(root, "cache")
	source := filepath.Join(views, "page.md")
	writeFile(t, source, "# First")
	c := laravelmarkdown.NewCommonMarkCompiler(nil, []string{views}, cache)
	first := cachePath(t, c, "page.md")
	if first != cachePath(t, c, source) || filepath.Dir(first) != cache {
		t.Fatalf("unexpected cache path %q", first)
	}

	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			html, err := c.Compile("page.md")
			if err != nil || html != "<h1>First</h1>\n" {
				t.Errorf("initial compile: %q, %v", html, err)
			}
		})
	}
	group.Wait()
	entries, err := os.ReadDir(cache)
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(first) {
		t.Fatalf("cache entries: %v, %v", entries, err)
	}
	writeFile(t, first, "cached html")
	if html, err := c.Compile(source); err != nil || html != "cached html" {
		t.Fatalf("cache hit: %q, %v", html, err)
	}

	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, source, "# Other")
	if err := os.Chtimes(source, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	second := cachePath(t, c, source)
	if second == first {
		t.Fatal("content change with identical mtime did not invalidate cache")
	}
	if html, err := c.Compile(source); err != nil || html != "<h1>Other</h1>\n" {
		t.Fatalf("compile changed content: %q, %v", html, err)
	}
	later := info.ModTime().Add(2 * time.Second)
	if err := os.Chtimes(source, later, later); err != nil {
		t.Fatal(err)
	}
	third := cachePath(t, c, source)
	if third == second {
		t.Fatal("mtime-only change did not invalidate cache")
	}
	cfg := markdown.DefaultConfig()
	cfg.HTMLInput = markdown.HTMLEscape
	custom, err := markdown.NewConverter(markdown.NewEnvironment(cfg))
	if err != nil {
		t.Fatal(err)
	}
	if cachePath(t, laravelmarkdown.NewCommonMarkCompiler(custom, []string{views}, cache), source) == third {
		t.Fatal("configuration change did not invalidate cache")
	}
	renamed := filepath.Join(views, "other.md")
	if err := os.Rename(source, renamed); err != nil {
		t.Fatal(err)
	}
	if cachePath(t, c, renamed) == third {
		t.Fatal("source path change did not invalidate cache")
	}
}

func TestCompilerRefusesPathAndSymlinkEscape(t *testing.T) {
	root := testRoot(t)
	views, cache := filepath.Join(root, "views"), filepath.Join(root, "cache")
	outside := filepath.Join(root, "outside.md")
	writeFile(t, outside, "outside")
	writeFile(t, filepath.Join(views, "inside.md"), "inside")
	symlink(t, outside, filepath.Join(views, "link.md"))
	symlink(t, "inside.md", filepath.Join(views, "local.md"))
	symlink(t, root, filepath.Join(views, "dir"))
	if err := unix.Mkfifo(filepath.Join(views, "pipe.md"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{
		outside, "../outside.md", "sub/../inside.md", "link.md", "local.md", "dir/outside.md", "outside.php", "pipe.md",
	} {
		c := laravelmarkdown.NewCommonMarkCompiler(nil, []string{views}, cache)
		if _, err := c.Compile(source); !errors.Is(err, markdown.ErrViewNotFound) {
			t.Errorf("compile %q: %v", source, err)
		}
		if _, err := c.CompiledPath(source); !errors.Is(err, markdown.ErrViewNotFound) {
			t.Errorf("compiled path %q: %v", source, err)
		}
	}
	c := laravelmarkdown.NewCommonMarkCompiler(nil, []string{views}, cache)
	if err := os.Mkdir(cache, 0700); err != nil {
		t.Fatal(err)
	}
	name := cachePath(t, c, "inside.md")
	symlink(t, outside, name)
	if _, err := c.Compile("inside.md"); err == nil {
		t.Fatal("compiler accepted a symlinked cache entry")
	}
	data, err := os.ReadFile(outside)
	if err != nil || string(data) != "outside" {
		t.Fatalf("outside file changed: %q, %v", data, err)
	}
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(name, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Compile("inside.md"); err == nil {
		t.Fatal("compiler accepted a cache fifo")
	}
}

func TestCompilerRefusesSymlinkedRootsAndCacheAncestors(t *testing.T) {
	root := testRoot(t)
	real := filepath.Join(root, "real")
	views := filepath.Join(real, "views")
	writeFile(t, filepath.Join(views, "page.md"), "ok")
	link := filepath.Join(root, "link")
	symlink(t, real, link)
	rootLink := filepath.Join(root, "views")
	symlink(t, views, rootLink)
	for _, viewRoot := range []string{rootLink, filepath.Join(link, "views")} {
		c := laravelmarkdown.NewCommonMarkCompiler(nil, []string{viewRoot}, filepath.Join(root, "cache"))
		if _, err := c.Compile("page.md"); !errors.Is(err, markdown.ErrViewNotFound) {
			t.Errorf("accepted symlink in view root %q: %v", viewRoot, err)
		}
	}
	for _, cache := range []string{link, filepath.Join(link, "must-not-create", "cache")} {
		c := laravelmarkdown.NewCommonMarkCompiler(nil, []string{views}, cache)
		if _, err := c.Compile("page.md"); err == nil {
			t.Errorf("accepted symlink in cache directory %q", cache)
		}
	}
	if _, err := os.Lstat(filepath.Join(real, "must-not-create")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("cache directory created through a symlink: %v", err)
	}
}

func TestCompilerBypassesCacheForStatefulHTML(t *testing.T) {
	root := testRoot(t)
	writeFile(t, filepath.Join(root, "page.md"), "# Test")
	for _, kind := range []string{"renderer", "environment slug"} {
		t.Run(kind, func(t *testing.T) {
			cfg := markdown.DefaultConfig()
			env := markdown.NewEnvironment(cfg)
			if kind == "renderer" {
				env.AddRenderer(markdown.NodeHeading, markdown.NodeRendererFunc(func(*markdown.Node, *markdown.RenderContext) (string, bool, error) {
					return "<h1>Custom</h1>", true, nil
				}), 10)
			} else {
				env.ConfigMut().Extensions = append(cfg.Extensions, markdown.ExtensionHeadingPermalink)
				env.ConfigMut().SlugNormalizer.Unique = markdown.SlugUniqueEnvironment
			}
			converter, err := markdown.NewConverter(env)
			if err != nil {
				t.Fatal(err)
			}
			cache := filepath.Join(root, "cache")
			c := laravelmarkdown.NewCommonMarkCompiler(converter, []string{root}, cache)
			first, err := c.Compile("page.md")
			if err != nil {
				t.Fatal(err)
			}
			second, err := c.Compile("page.md")
			if err != nil {
				t.Fatal(err)
			}
			if kind == "renderer" && first != "<h1>Custom</h1>\n" || kind != "renderer" && first == second {
				t.Fatalf("unexpected stateful output: %q, %q", first, second)
			}
			if _, err := os.Lstat(cache); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("stateful conversion touched disk cache: %v", err)
			}
		})
	}
}

func TestCompilerBoundsDiskReads(t *testing.T) {
	root := testRoot(t)
	writeFile(t, filepath.Join(root, "large.md"), "exceeds")
	writeFile(t, filepath.Join(root, "bad.md"), "\xff")
	writeFile(t, filepath.Join(root, "fit.md"), "# ok")
	cfg := markdown.DefaultConfig()
	cfg.MaxInputBytes = 4
	converter, err := markdown.NewConverter(markdown.NewEnvironment(cfg))
	if err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(root, "cache")
	c := laravelmarkdown.NewCommonMarkCompiler(converter, []string{root}, cache)
	if _, err := c.Compile("large.md"); !errors.Is(err, markdown.ErrInputTooLarge) {
		t.Fatalf("oversized source: %v", err)
	}
	if _, err := c.Compile("bad.md"); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("invalid source: %v", err)
	}
	if html, err := c.Compile("fit.md"); err != nil || html != "<h1>ok</h1>\n" {
		t.Fatalf("expanded output: %q, %v", html, err)
	}
	name := cachePath(t, c, "fit.md")
	if _, err := os.Stat(name); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expanded output should not have a cache entry: %v", err)
	}
	writeFile(t, name, "exceeds")
	if _, err := c.Compile("fit.md"); !errors.Is(err, markdown.ErrInputTooLarge) {
		t.Fatalf("oversized cache: %v", err)
	}
}

func TestCompilerBypassesCacheForInvalidUTF8Config(t *testing.T) {
	root := testRoot(t)
	writeFile(t, filepath.Join(root, "page.md"), "one\n\ntwo")
	cache := filepath.Join(root, "cache")
	cfg := markdown.DefaultConfig()
	cfg.Renderer.BlockSeparator = "\uFFFD"
	valid, err := markdown.NewConverter(markdown.NewEnvironment(cfg))
	if err != nil {
		t.Fatal(err)
	}
	first := laravelmarkdown.NewCommonMarkCompiler(valid, []string{root}, cache)
	if html, err := first.Compile("page.md"); err != nil || html != "<p>one</p>\uFFFD<p>two</p>\n" {
		t.Fatalf("valid separator: %q, %v", html, err)
	}
	cfg.Renderer.BlockSeparator = "\xff"
	invalid, err := markdown.NewConverter(markdown.NewEnvironment(cfg))
	if err != nil {
		t.Fatal(err)
	}
	second := laravelmarkdown.NewCommonMarkCompiler(invalid, []string{root}, cache)
	for range 2 {
		if html, err := second.Compile("page.md"); err != nil || html != "<p>one</p>\xff<p>two</p>\n" {
			t.Fatalf("invalid separator: %q, %v", html, err)
		}
	}
	entries, err := os.ReadDir(cache)
	if err != nil || len(entries) != 1 {
		t.Fatalf("cache entries: %v, %v", entries, err)
	}
}

func TestCompilerOutputBudgetAndCacheKey(t *testing.T) {
	root := testRoot(t)
	writeFile(t, filepath.Join(root, "page.md"), "x")
	cache := filepath.Join(root, "cache")
	cfg := markdown.DefaultConfig()
	cfg.MaxOutputBytes = 9
	converter, err := markdown.NewConverter(markdown.NewEnvironment(cfg))
	if err != nil {
		t.Fatal(err)
	}
	limited := laravelmarkdown.NewCommonMarkCompiler(converter, []string{root}, cache)
	defaults := laravelmarkdown.NewCommonMarkCompiler(nil, []string{root}, cache)
	name := cachePath(t, limited, "page.md")
	if name == cachePath(t, defaults, "page.md") {
		t.Fatal("output limit did not change the cache key")
	}
	if html, err := limited.Compile("page.md"); err != nil || html != "<p>x</p>\n" {
		t.Fatalf("compile at output limit: %q, %v", html, err)
	}
	writeFile(t, name, "0123456789")
	if _, err := limited.Compile("page.md"); !errors.Is(err, markdown.ErrOutputTooLarge) {
		t.Fatalf("oversized cached HTML: %v", err)
	}
}
