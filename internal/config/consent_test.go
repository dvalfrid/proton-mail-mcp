package config

import (
	"errors"
	"os"
	"testing"
)

// Only an answer that is there and isn't yes switches access off: settings
// from before setup asked keep working, so an update breaks nothing.
func TestConsent(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		c            *Consent
		off, current bool
	}{
		{"set up before setup asked", nil, false, false},
		{"not answered in a new setup", &Consent{}, true, false},
		{"yes", NewConsent(true), false, true},
		{"yes to an older policy", &Consent{Given: true, Date: "2020-01-01", Policy: "2020-01-01"}, false, false},
		{"withdrawn", NewConsent(false), true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			if err := WriteSettings(SettingsFile(dir), Settings{User: "alice@example.com", Consent: tt.c}); err != nil {
				t.Fatal(err)
			}
			s, err := ReadSettings(SettingsFile(dir))
			if err != nil || s.AccessOff() != tt.off || s.ConsentCurrent() != tt.current {
				t.Errorf("off = %v, current = %v, %v", s.AccessOff(), s.ConsentCurrent(), err)
			}
			if err := CheckConsent(dir); errors.Is(err, ErrNoConsent) != tt.off || (err != nil) != tt.off {
				t.Errorf("CheckConsent = %v", err)
			}
			if kept := (Settings{}).KeepOptions(s); kept.AccessOff() != tt.off || kept.ConsentCurrent() != tt.current {
				t.Error("running setup again lost the answer")
			}
		})
	}
}

// Without a settings file (.env only) the server works; with one that can't
// be read the answer is unknown, which is a no.
func TestCheckConsentFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := CheckConsent(dir); err != nil {
		t.Errorf("no settings file: %v", err)
	}
	if err := os.WriteFile(SettingsFile(dir), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckConsent(dir); err == nil {
		t.Error("access although the answer can't be read")
	}
}
