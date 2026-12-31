package check

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dvalfrid/proton-mail-mcp/internal/config"
	"github.com/dvalfrid/proton-mail-mcp/internal/keystore"
)

// EnvFile is the .env file the server at exe reads: the one named by
// PROTON_MCP_ENV_FILE, else .env next to the server.
func EnvFile(exe string) string {
	if p := os.Getenv("PROTON_MCP_ENV_FILE"); p != "" {
		return p
	}
	return filepath.Join(filepath.Dir(exe), ".env")
}

// Load reads the settings as the server does: the environment over the .env
// file over the settings from setup (in dir), with the password from get
// (the OS credential store) when it is in neither. The second result names
// where settings were looked for. The server, `proton-mail-mcp check` and the
// setup window's Status page all load through here, so they can't disagree.
func Load(envFile, dir string, get func(user string) (string, error)) (config.Config, string, error) {
	where := envFile + " or " + config.SettingsFile(dir)
	dotenv, err := config.ReadDotEnv(envFile)
	if err != nil {
		return config.Config{}, where, &sourceError{err, "correct the .env file " + envFile + ", then check again"}
	}
	saved, err := config.ReadSettings(config.SettingsFile(dir))
	if err != nil {
		return config.Config{}, where, err
	}
	files := config.Chain(config.Lookup(dotenv), config.FromMap(saved.Values()))
	cfg, err := loadWithStore(files, get)
	if err != nil {
		if hint := notSetups(err, dotenv, saved, envFile, dir); hint != "" {
			return config.Config{}, where, &sourceError{err, hint}
		}
		return config.Config{}, where, fmt.Errorf("%w (%s, or see %s)", err, setUpAgain, where)
	}
	cfg.Options = config.Options(cfg, dotenv, saved)
	cfg.AccessOff = saved.AccessOff()
	// Settings only from .env have no setup to answer in: not asked.
	cfg.ConsentUnanswered = saved.User != "" && !saved.AccessOff() && !saved.ConsentCurrent()
	return cfg, where, nil
}

// sourceError is a loading error that setting up again doesn't fix, with
// what does.
type sourceError struct {
	err  error
	hint string
}

func (e *sourceError) Error() string { return e.err.Error() + " (" + e.hint + ")" }
func (e *sourceError) Unwrap() error { return e.err }

// errStoreRead means the OS credential store failed, rather than having no
// password.
var errStoreRead = errors.New("the OS credential store could not be read")

// notSetups says how to fix a loading error whose cause isn't setup's to
// fix: the credential store, or a value from the environment, .env or an
// option in config.json (setup keeps those). "" when setup is the fix.
func notSetups(err error, dotenv map[string]string, saved config.Settings, envFile, dir string) string {
	if errors.Is(err, errStoreRead) {
		return "unlock or repair the credential store, then check again; or put the Bridge password in " + envFile + ", readable only by you"
	}
	for _, key := range slices.Concat(config.OptionKeys, config.ConnectionKeys) {
		if !strings.Contains(err.Error(), key) {
			continue
		}
		switch config.Origin(key, dotenv, saved) {
		case config.FromEnvironment:
			return "correct or remove the environment variable " + key + ", then restart the programs that use it and check again"
		case config.FromDotEnv:
			return "correct or remove " + key + " in " + envFile + ", then check again"
		case config.FromSettings:
			if !slices.Contains(config.OptionKeys, key) {
				continue // setup writes it anew
			}
			return "correct the value for " + key + " in " + config.SettingsFile(dir) + ", or choose it again on the Settings page or with `proton-mail-mcp settings set`"
		}
	}
	return ""
}

// loadWithStore loads the settings, with the password from the credential
// store when it is in neither the environment nor .env. A store that fails
// (locked, no D-Bus) is reported as such, not as a missing password
// (issue #74).
func loadWithStore(files func(string) (string, bool), get func(string) (string, error)) (config.Config, error) {
	var storeErr error
	cfg, err := config.Load(config.Chain(files, config.PasswordFrom(files, func(user string) (string, error) {
		pw, err := get(user)
		if err != nil && !errors.Is(err, keystore.ErrNotFound) {
			storeErr = err
		}
		return pw, err
	})))
	if err != nil && storeErr != nil {
		return config.Config{}, fmt.Errorf("%w (%w): %w", errStoreRead, storeErr, err)
	}
	return cfg, err
}

// Diagnose loads the settings as the server exe does and runs every step:
// what `proton-mail-mcp check` prints and the Status page shows.
func Diagnose(ctx context.Context, exe, dir string, get func(string) (string, error)) []Step {
	cfg, where, err := Load(EnvFile(exe), dir, get)
	return Run(ctx, Input{Config: cfg, LoadErr: err, SettingsFile: where, Exe: exe})
}
