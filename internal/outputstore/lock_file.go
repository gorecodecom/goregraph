package outputstore

import (
	"errors"
	"fmt"
	"os"
)

func openLockFile(path string, shared, createMissing bool) (*os.File, error) {
	access := os.O_RDWR
	if shared {
		access = os.O_RDONLY
	}
	file, err := os.OpenFile(path, access, 0)
	if !errors.Is(err, os.ErrNotExist) {
		return file, err
	}
	if !createMissing {
		if !shared {
			return nil, err
		}
		return nil, fmt.Errorf("output read lock is missing; initialize it with an authorized GoreGraph build or context command first: %w", err)
	}
	// Legacy outputs and optional roots may not have a lock yet. Creation still
	// requires a writable parent; never bypass synchronization on read failure.
	// O_EXCL keeps a dangling symlink from creating a file somewhere else.
	file, err = os.OpenFile(path, access|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return os.OpenFile(path, access, 0) // another process created it first
	}
	return file, err
}
