//go:build windows

package config

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/sys/windows"
)

// lock takes a mutex named after the settings file.
func lock(path string) (func(), error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(fmt.Sprintf(`Local\proton-mail-mcp-settings-%x`, sha256.Sum256([]byte(strings.ToLower(abs)))))
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateMutex(nil, false, name)
	if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return nil, err
	}
	runtime.LockOSThread() // a mutex belongs to the thread that took it
	// An abandoned mutex (its program ended while holding it) is ours too:
	// the settings file is replaced as a whole, so it isn't half written.
	if ev, err := windows.WaitForSingleObject(h, windows.INFINITE); ev != windows.WAIT_OBJECT_0 && ev != windows.WAIT_ABANDONED {
		runtime.UnlockOSThread()
		_ = windows.CloseHandle(h) // the wait's error is the one to report
		return nil, fmt.Errorf("wait: %w", err)
	}
	return func() {
		_ = windows.ReleaseMutex(h) // held by this thread
		_ = windows.CloseHandle(h)
		runtime.UnlockOSThread()
	}, nil
}
