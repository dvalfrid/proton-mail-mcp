package config

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// lockWait is how long LockSettings waits. The lock is held only while a
// small file is read and written, so a longer wait means a program hangs.
const lockWait = 3 * time.Second

// ErrLockBusy means another program has held the settings' lock for all of
// lockWait.
var ErrLockBusy = errors.New("another program is changing Proton Mail MCP's settings; close other Proton Mail MCP windows and terminals, then try again")

// errLockUnsupported means the file system has no locks for the folder, as
// some network drives.
var errLockUnsupported = errors.New("the file system doesn't support locks")

// LockSettings waits for the lock on the settings file at path and returns
// the function that releases it, to be called on the same goroutine. Whoever
// changes the file holds the lock from reading it to writing it, so two
// programs (the window and a terminal) can't undo each other's change: a
// withdrawn consent stays withdrawn. It writes no file, and the system
// releases the lock if the program ends.
//
// It gives up with ErrLockBusy after a few seconds. Where the file system
// has no locks it succeeds without one: a change that is overwritten in a
// rare moment is better than settings that can't be changed at all.
func LockSettings(path string) (unlock func(), err error) {
	release, err := lock(path, lockWait)
	if errors.Is(err, errLockUnsupported) {
		return func() {}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("lock the settings: %w", err)
	}
	return sync.OnceFunc(release), nil
}
