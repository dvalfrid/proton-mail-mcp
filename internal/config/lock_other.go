//go:build !windows

package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// lock takes an advisory lock on the settings folder itself. Without the
// folder there are no settings another program could be changing.
func lock(path string, wait time.Duration) (func(), error) {
	return lockDir(filepath.Dir(path), wait, syscall.Flock)
}

func lockDir(path string, wait time.Duration, flock func(fd, how int) error) (func(), error) {
	dir, err := os.Open(path) //nolint:gosec // G304: our own settings folder
	if errors.Is(err, os.ErrNotExist) {
		return func() {}, nil
	}
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(wait)
	for {
		err = flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() { _ = dir.Close() }, nil // closing releases the lock
		}
		busy := errors.Is(err, syscall.EWOULDBLOCK)
		if !busy && !errors.Is(err, syscall.EINTR) {
			break
		}
		if time.Now().After(deadline) {
			err = ErrLockBusy
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = dir.Close() // the lock's error is the one to report
	if noLocks(err) {
		return nil, fmt.Errorf("%w: %w", errLockUnsupported, err)
	}
	return nil, err
}

// noLocks reports whether flock failed because the file system can't lock
// the folder. NFS on Linux answers EBADF: it wants a file open for writing,
// which a folder never is.
func noLocks(err error) bool {
	for _, e := range []error{syscall.EBADF, syscall.ENOLCK, syscall.ENOSYS, syscall.ENOTSUP, syscall.EOPNOTSUPP, syscall.EINVAL} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

// inUse: elsewhere than on Windows a file can be replaced while it is read.
func inUse(error) bool { return false }
