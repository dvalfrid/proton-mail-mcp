package config

import (
	"fmt"
	"sync"
)

// LockSettings waits for the lock on the settings file at path and returns
// the function that releases it, to be called on the same goroutine. Whoever
// changes the file holds the lock from reading it to writing it, so two
// programs (the window and a terminal) can't undo each other's change: a
// withdrawn consent stays withdrawn. It writes no file, and the system
// releases the lock if the program ends.
func LockSettings(path string) (unlock func(), err error) {
	release, err := lock(path)
	if err != nil {
		return nil, fmt.Errorf("lock the settings: %w", err)
	}
	return sync.OnceFunc(release), nil
}
