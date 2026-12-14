//go:build unix

package blademarkdown_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/bowerbird-si/goblade"
	"github.com/bowerbird-si/laravel-go-markdown/blademarkdown"
	"github.com/bowerbird-si/laravel-go-markdown/laravelmarkdown"
	"golang.org/x/sys/unix"
)

func TestBladeDiskLoaderAndPlainViews(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	views := filepath.Join(root, "views")
	if err := os.Mkdir(views, 0700); err != nil {
		t.Fatal(err)
	}
	plain := loadViewCases(t)["plain-md"]
	for name, text := range map[string]string{
		"plain.md": plain.Input, "compound.md.blade.html": "# {{ title }}", "compound.md.blade.php": "## {{ title }}",
	} {
		if err := os.WriteFile(filepath.Join(views, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	loader := blademarkdown.DirLoader(views)
	compiler := laravelmarkdown.NewCommonMarkCompiler(nil, []string{views}, filepath.Join(root, "cache"))
	engine := blademarkdown.NewEngine(goblade.New(goblade.WithLoader(loader)), nil, blademarkdown.WithCompiler(compiler))
	for name, want := range map[string]string{
		"plain.md": plain.Out[0], "compound.md.blade.html": "<h1>Title</h1>\n", "compound.md.blade.php": "<h2>Title</h2>\n",
	} {
		if html, err := engine.Render(name, map[string]any{"title": "Title"}); err != nil || html != want {
			t.Errorf("%s: %q, %v, want %q", name, html, err, want)
		}
	}

	if err := os.Mkdir(filepath.Join(views, "vendor"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{
		"rootlink":                 views,
		"views/leaf.md.blade.html": filepath.Join(views, "compound.md.blade.html"),
		"views/sub":                views,
		"views/vendor/shared":      views,
	} {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := unix.Mkfifo(filepath.Join(views, "pipe.md.blade.html"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := blademarkdown.DirLoader(filepath.Join(root, "rootlink")).Load("compound.md.blade.html"); err == nil {
		t.Error("loader accepted a symlinked root")
	}
	for _, name := range []string{
		"leaf.md.blade.html", "sub.compound.md.blade.html", "shared::compound.md.blade.php",
		"../compound.md.blade.php", "pipe.md.blade.html",
	} {
		if _, err := loader.Load(name); err == nil || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("loader did not reject %q: %v", name, err)
		}
	}
}
