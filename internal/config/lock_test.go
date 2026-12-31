package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A withdrawal saved while another program is saving an option isn't
// overwritten: the save waits for the lock and then reads the file anew.
func TestSaveOptionsKeepsAWithdrawal(t *testing.T) {
	t.Parallel()
	file := SettingsFile(filepath.Join(t.TempDir(), "x"))
	before := Settings{User: "alice@example.com", Consent: NewConsent(true)}
	if err := WriteSettings(file, before); err != nil {
		t.Fatal(err)
	}
	unlock, err := LockSettings(file)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- SaveOptions(file, OptionValues{MaxChanges: 7}, nil, false) }()
	select {
	case err := <-done:
		t.Fatalf("saved without waiting for the lock: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	before.Consent = NewConsent(false)
	if err := WriteSettings(file, before); err != nil {
		t.Fatal(err)
	}
	unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if s, err := ReadSettings(file); err != nil || !s.AccessOff() || s.MaxChanges != 7 {
		t.Errorf("settings = %+v, %v", s, err)
	}
}

// Windows doesn't replace a file that is being read, and the server reads
// the settings on every call: the write tries again, but not for ever.
func TestWriteWhileBeingRead(t *testing.T) {
	t.Parallel()
	file := SettingsFile(t.TempDir())
	if err := WriteSettings(file, Settings{User: "alice@example.com"}); err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(150*time.Millisecond, func() { _ = reader.Close() })
	if err := WriteSettings(file, Settings{User: "alice@example.com", MaxChanges: 7}); err != nil {
		t.Fatalf("a short read stopped the write: %v", err)
	}
	if s, err := ReadSettings(file); err != nil || s.MaxChanges != 7 {
		t.Errorf("settings = %+v, %v", s, err)
	}
}
