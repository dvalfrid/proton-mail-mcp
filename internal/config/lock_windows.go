//go:build windows

package config

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// lock takes a mutex named after the settings file.
func lock(path string, wait time.Duration) (func(), error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(fmt.Sprintf(`Local\proton-mail-mcp-settings-%x`, sha256.Sum256([]byte(strings.ToLower(abs)))))
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return nil, ErrLockBusy // held by a program run as administrator
	}
	if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return nil, err
	}
	runtime.LockOSThread() // a mutex belongs to the thread that took it
	// An abandoned mutex (its program ended while holding it) is ours too:
	// the settings file is replaced as a whole, so it isn't half written.
	ev, err := windows.WaitForSingleObject(h, uint32(wait.Milliseconds())) //nolint:gosec // G115: a few seconds
	if ev != windows.WAIT_OBJECT_0 && ev != windows.WAIT_ABANDONED {
		runtime.UnlockOSThread()
		_ = windows.CloseHandle(h) // the wait's error is the one to report
		if ev == uint32(windows.WAIT_TIMEOUT) {
			return nil, ErrLockBusy
		}
		return nil, fmt.Errorf("wait: %w", err)
	}
	return func() {
		_ = windows.ReleaseMutex(h) // held by this thread
		_ = windows.CloseHandle(h)
		runtime.UnlockOSThread()
	}, nil
}

// inUse reports whether a file couldn't be replaced because another program
// has it open at this moment: Windows then answers "Access is denied".
func inUse(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_SHARING_VIOLATION)
}
