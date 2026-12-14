//go:build !unix

package viewfs

import (
	"errors"
	"os"
)

// Directory represents a confined disk directory on supported platforms.
type Directory struct{}

// OpenDirectory reports that confined disk operations are unavailable.
func OpenDirectory(string, bool) (*Directory, error) { return nil, errors.ErrUnsupported }

// Close releases the directory.
func (*Directory) Close() error { return errors.ErrUnsupported }

// OpenRegular reports that confined disk operations are unavailable.
func (*Directory) OpenRegular(string) (*os.File, error) { return nil, errors.ErrUnsupported }

// Publish reports that confined disk operations are unavailable.
func (*Directory) Publish(string, string) error { return errors.ErrUnsupported }
