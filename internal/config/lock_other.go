//go:build !windows

package config

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// lock takes an advisory lock on the settings folder itself. Without the
// folder there are no settings another program could be changing.
func lock(path string) (func(), error) {
	dir, err := os.Open(filepath.Dir(path))
	if errors.Is(err, os.ErrNotExist) {
		return func() {}, nil
	}
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(dir.Fd()), syscall.LOCK_EX)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		_ = dir.Close() // the lock's error is the one to report
		return nil, err
	}
	return func() { _ = dir.Close() }, nil // closing releases the lock
}
