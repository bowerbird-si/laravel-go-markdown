package blademarkdown

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"

	"github.com/bowerbird-si/goblade"
	"github.com/bowerbird-si/laravel-go-markdown/internal/viewfs"
)

const (
	bladeHTML = ".md.blade.html"
	bladePHP  = ".md.blade.php"

	// Match Goblade's default source limit before handing it the source bytes.
	maxSourceBytes = 4 << 20
)

// DirLoader serves compound Markdown templates from a disk root on Unix. Use
// goblade.ChainLoader to combine it with loaders for ordinary Blade layouts.
// For example, guides.start.md.blade.html reads guides/start.md.blade.html.
func DirLoader(dir string) goblade.Loader {
	return templateLoader{open: func(name string) (fs.File, error) {
		root, err := viewfs.OpenDirectory(dir, false)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		file, err := root.OpenRegular(filepath.FromSlash(name))
		if err != nil {
			return nil, err
		}
		return file, nil
	}}
}

// FSLoader serves compound Markdown templates from a trusted, stable fs.FS,
// such as embed.FS. Use DirLoader for mutable disk trees.
func FSLoader(files fs.FS) goblade.Loader {
	return templateLoader{open: func(name string) (fs.File, error) { return viewfs.OpenFS(files, name) }}
}

type templateLoader struct {
	open func(string) (fs.File, error)
}

func (l templateLoader) Load(key string) (goblade.Source, error) {
	if err := goblade.ValidateViewName(key); err != nil {
		return goblade.Source{}, err
	}
	namespace, local, qualified := strings.Cut(key, "::")
	if !qualified {
		local = namespace
	}
	suffix := bladeSuffix(local)
	if suffix == "" {
		return goblade.Source{}, missingBlade(key, fs.ErrNotExist)
	}
	stem := strings.TrimSuffix(local, suffix)
	if err := goblade.ValidateViewName(stem); err != nil {
		return goblade.Source{}, err
	}
	name := strings.ReplaceAll(stem, ".", "/") + suffix
	if qualified {
		name = path.Join("vendor", namespace, name)
	}
	file, err := l.open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return goblade.Source{}, missingBlade(key, err)
	}
	if err != nil {
		return goblade.Source{}, fmt.Errorf("open markdown blade view %q: %w", name, err)
	}
	defer file.Close()
	text, _, err := viewfs.Read(file, maxSourceBytes)
	if err != nil {
		return goblade.Source{}, fmt.Errorf("read markdown blade view %q: %w", name, err)
	}
	return goblade.Source{Name: name, Text: text, Revision: fmt.Sprintf("%x", sha256.Sum256([]byte(text)))}, nil
}

func (l templateLoader) Exists(key string) bool {
	_, err := l.Load(key)
	return err == nil
}

func bladeSuffix(name string) string {
	switch {
	case strings.HasSuffix(name, bladeHTML):
		return bladeHTML
	case strings.HasSuffix(name, bladePHP):
		return bladePHP
	default:
		return ""
	}
}

func missingBlade(key string, cause error) error {
	return fmt.Errorf("%w: %q: %w", goblade.ErrMissingView, key, cause)
}
