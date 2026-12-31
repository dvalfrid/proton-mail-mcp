package check

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dvalfrid/proton-mail-mcp/internal/config"
	"github.com/dvalfrid/proton-mail-mcp/internal/keystore"
)

// A credential store that fails is reported as such, not as a missing
// password; a password that simply isn't stored is the usual error (#74).
func TestLoadWithStoreReportsStoreFailure(t *testing.T) {
	t.Parallel()
	files := config.FromMap(map[string]string{config.EnvUser: "alice@example.com", config.EnvCert: "bridge.pem"})
	_, err := loadWithStore(files, func(string) (string, error) { return "", errors.New("the keychain is locked") })
	if err == nil || !strings.Contains(err.Error(), "credential store could not be read") || !strings.Contains(err.Error(), "keychain is locked") {
		t.Errorf("store failure: err = %v", err)
	}
	_, err = loadWithStore(files, func(string) (string, error) { return "", keystore.ErrNotFound })
	if err == nil || strings.Contains(err.Error(), "credential store could not be read") {
		t.Errorf("no password stored: err = %v", err)
	}
}

// The advice fits the cause: setting up again is offered only for what setup
// saves, not for a mistake in .env, the environment or an option it keeps.
func TestLoadErrorAdvice(t *testing.T) {
	for _, key := range slices.Concat(config.OptionKeys, config.ConnectionKeys) {
		if v, ok := os.LookupEnv(key); ok {
			t.Setenv(key, v) // restored afterwards
			_ = os.Unsetenv(key)
		}
	}
	password := func(string) (string, error) { return "invented", nil }
	good := config.Settings{User: "alice@example.com", CertFile: "bridge.pem"}
	badOption := good
	badOption.UpdateChannel = "nightly"
	tests := []struct {
		name, dotenv, env string
		saved             config.Settings
		get               func(string) (string, error)
		want              string // in the hint
		setup             bool   // setting up again is the fix
	}{
		{name: "a line in .env", dotenv: "nonsense", saved: good, get: password, want: ".env"},
		{name: "a value in .env", dotenv: config.EnvAllowSend + "=perhaps", saved: good, get: password, want: config.EnvAllowSend + " in "},
		{name: "the environment", env: "perhaps", saved: good, get: password, want: "environment variable " + config.EnvAllowSend},
		{name: "an option in config.json", saved: badOption, get: password, want: "config.json"},
		{name: "a locked store", saved: good, get: func(string) (string, error) { return "", errors.New("locked") }, want: "unlock"},
		{name: "nothing saved", get: password, want: setUpAgain, setup: true},
		{name: "no password", saved: good, get: func(string) (string, error) { return "", keystore.ErrNotFound }, want: setUpAgain, setup: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.env != "" {
				t.Setenv(config.EnvAllowSend, tt.env)
			}
			dir := t.TempDir()
			envFile := filepath.Join(dir, "test.env")
			if err := os.WriteFile(envFile, []byte(tt.dotenv), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := config.WriteSettings(config.SettingsFile(dir), tt.saved); err != nil {
				t.Fatal(err)
			}
			_, where, err := Load(envFile, dir, tt.get)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want advice with %q", err, tt.want)
			}
			s := Run(context.Background(), Input{LoadErr: err, SettingsFile: where})[0]
			if (s.Fix != "") != tt.setup || !strings.Contains(s.Hint, tt.want) {
				t.Errorf("step = %+v, want setup as the fix: %v", s, tt.setup)
			}
		})
	}
}

// Settings from before setup asked are unanswered; settings only from .env
// are not asked about.
func TestLoadConsentUnanswered(t *testing.T) {
	t.Parallel()
	password := func(string) (string, error) { return "invented", nil }
	for name, tt := range map[string]struct {
		consent *config.Consent
		want    bool
	}{
		"not asked": {nil, true}, "yes": {config.NewConsent(true), false}, "no": {config.NewConsent(false), false},
		"an older policy": {&config.Consent{Given: true, Policy: "2020-01-01"}, true},
	} {
		dir := t.TempDir()
		if err := config.WriteSettings(config.SettingsFile(dir), config.Settings{User: "alice@example.com", CertFile: "bridge.pem", Consent: tt.consent}); err != nil {
			t.Fatal(err)
		}
		cfg, _, err := Load(filepath.Join(dir, "none.env"), dir, password)
		if err != nil || cfg.ConsentUnanswered != tt.want {
			t.Errorf("%s: unanswered = %v, %v", name, cfg.ConsentUnanswered, err)
		}
	}
}
