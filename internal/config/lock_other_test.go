//go:build !windows

package config

import (
	"errors"
	"syscall"
	"testing"
	"time"
)

// "Not supported" (a network drive) and "busy" are told apart: only the
// first lets a change go on without the lock.
func TestLockDirErrors(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ flock, want error }{
		{syscall.EBADF, errLockUnsupported},
		{syscall.ENOLCK, errLockUnsupported},
		{syscall.EOPNOTSUPP, errLockUnsupported},
		{syscall.EWOULDBLOCK, ErrLockBusy},
		{syscall.EIO, syscall.EIO},
	} {
		_, err := lockDir(t.TempDir(), 50*time.Millisecond, func(int, int) error { return tt.flock })
		if !errors.Is(err, tt.want) || errors.Is(err, errLockUnsupported) != errors.Is(tt.want, errLockUnsupported) {
			t.Errorf("flock says %v: err = %v, want %v", tt.flock, err, tt.want)
		}
	}
}
