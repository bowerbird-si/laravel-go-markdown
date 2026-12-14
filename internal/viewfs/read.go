// Package viewfs reads regular UTF-8 view files within the adapters' filesystem boundaries.
package viewfs

import (
	"fmt"
	"io"
	"io/fs"
	"math"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/bowerbird-si/laravel-go-markdown"
)

// HasParent reports whether a path contains a parent component before cleaning.
func HasParent(name string) bool {
	return strings.Contains("/"+filepath.ToSlash(name)+"/", "/../")
}

// Read checks the file type and reads at most limit+1 bytes when limit is positive.
func Read(file fs.File, limit int) (string, fs.FileInfo, error) {
	info, err := file.Stat()
	if err != nil {
		return "", nil, err
	}
	if !info.Mode().IsRegular() {
		return "", nil, fmt.Errorf("%w: expected a regular file", fs.ErrInvalid)
	}
	var reader io.Reader = file
	if limit > 0 {
		if info.Size() > int64(limit) {
			return "", nil, markdown.ErrInputTooLarge
		}
		if int64(limit) < math.MaxInt64 {
			reader = io.LimitReader(file, int64(limit)+1)
		}
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return "", nil, err
	}
	if limit > 0 && len(data) > limit {
		return "", nil, markdown.ErrInputTooLarge
	}
	if !utf8.Valid(data) {
		return "", nil, fmt.Errorf("%w: expected utf-8 text", fs.ErrInvalid)
	}
	return string(data), info, nil
}

// OpenFS opens a regular file in a trusted, stable fs.FS while checking for
// symlinks. Disk trees that may change concurrently must use OpenDirectory.
func OpenFS(files fs.FS, name string) (fs.File, error) {
	if files == nil || name == "." || !fs.ValidPath(name) || strings.Contains(name, "\\") {
		return nil, fs.ErrInvalid
	}
	parent := "."
	parts := strings.Split(name, "/")
	for i, part := range parts {
		if err := checkEntry(files, parent, part, i < len(parts)-1); err != nil {
			return nil, err
		}
		parent = path.Join(parent, part)
	}
	return files.Open(name)
}

func checkEntry(files fs.FS, parent, name string, directory bool) error {
	if links, ok := files.(fs.ReadLinkFS); ok {
		info, err := links.Lstat(path.Join(parent, name))
		if err != nil {
			return err
		}
		return checkMode(info.Mode(), directory)
	}
	entries, err := fs.ReadDir(files, parent)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() == name {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			return checkMode(info.Mode(), directory)
		}
	}
	return fs.ErrNotExist
}

func checkMode(mode fs.FileMode, directory bool) error {
	if directory && mode.IsDir() || !directory && mode.IsRegular() {
		return nil
	}
	return fs.ErrInvalid
}
