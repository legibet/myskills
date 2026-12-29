//go:build !windows

package store

import (
	"errors"
	"os"
	"syscall"
)

func syncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	err = f.Sync()
	if errors.Is(err, syscall.EINVAL) {
		// Some filesystems do not support fsync on directories.
		err = nil
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}
