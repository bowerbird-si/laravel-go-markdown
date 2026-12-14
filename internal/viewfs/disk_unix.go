//go:build unix

package viewfs

import (
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

const directoryFlags = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC

// Directory pins a directory for descriptor-relative operations.
type Directory struct {
	fd int
}

// OpenDirectory walks from the filesystem root with no-follow opens. If create
// is true, missing components are created relative to their opened parents.
func OpenDirectory(name string, create bool) (*Directory, error) {
	if name == "" || HasParent(name) {
		return nil, fs.ErrInvalid
	}
	abs, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	fd, err := unix.Open("/", directoryFlags, 0)
	if err != nil {
		return nil, err
	}
	for part := range strings.SplitSeq(strings.TrimPrefix(abs, "/"), "/") {
		if part == "" {
			continue
		}
		next, openErr := openDirectoryAt(fd, part, create)
		_ = unix.Close(fd)
		if openErr != nil {
			return nil, &fs.PathError{Op: "open directory", Path: abs, Err: openErr}
		}
		fd = next
	}
	return &Directory{fd: fd}, nil
}

func openDirectoryAt(fd int, name string, create bool) (int, error) {
	child, err := unix.Openat(fd, name, directoryFlags, 0)
	if !create || !errors.Is(err, fs.ErrNotExist) {
		return child, err
	}
	if err := unix.Mkdirat(fd, name, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return -1, err
	}
	return unix.Openat(fd, name, directoryFlags, 0)
}

// Close releases the directory descriptor.
func (d *Directory) Close() error { return unix.Close(d.fd) }

// OpenRegular opens a relative path by descending through pinned directories.
// The caller owns the returned file.
func (d *Directory) OpenRegular(name string) (*os.File, error) {
	if !filepath.IsLocal(name) || HasParent(name) {
		return nil, fs.ErrInvalid
	}
	parts := strings.Split(filepath.Clean(name), "/")
	fd := d.fd
	for _, part := range parts[:len(parts)-1] {
		next, err := openDirectoryAt(fd, part, false)
		if fd != d.fd {
			_ = unix.Close(fd)
		}
		if err != nil {
			return nil, err
		}
		fd = next
	}
	if fd != d.fd {
		defer unix.Close(fd)
	}
	leaf := parts[len(parts)-1]
	fileFD, err := unix.Openat(fd, leaf, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fileFD), name)
	info, err := file.Stat()
	if err == nil && info.Mode().IsRegular() {
		return file, nil
	}
	_ = file.Close()
	if err == nil {
		err = fs.ErrInvalid
	}
	return nil, err
}

// Publish writes text through an exclusive temporary file and atomically
// replaces a single directory entry. Rename never follows the destination.
func (d *Directory) Publish(name, text string) error {
	if name != filepath.Base(name) || name == "." || name == ".." {
		return fs.ErrInvalid
	}
	temp := "." + rand.Text() + ".tmp"
	fd, err := unix.Openat(d.fd, temp, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if err != nil {
		return err
	}
	defer unix.Unlinkat(d.fd, temp, 0)
	file := os.NewFile(uintptr(fd), temp)
	_, writeErr := io.WriteString(file, text)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return unix.Renameat(d.fd, temp, d.fd, name)
}
