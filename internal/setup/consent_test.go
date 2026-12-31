package setup

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/dvalfrid/proton-mail-mcp/internal/config"
	"github.com/dvalfrid/proton-mail-mcp/internal/testutil"
)

func run(t *testing.T, f *fixture) (config.Settings, error) {
	t.Helper()
	err := Run(context.Background(), f.o)
	s, readErr := config.ReadSettings(config.SettingsFile(f.o.Dir))
	if readErr != nil {
		t.Fatal(readErr)
	}
	return s, err
}

// Setup says where the mail goes and needs a typed yes: an empty answer or
// anything else is asked again. Then it is saved with date and policy.
func TestSetupAsksForConsent(t *testing.T) {
	t.Parallel()
	f := newFixture(t, &script{confirms: []bool{true, true}, lines: []string{testutil.User, "", "sure", "yes"}, secrets: []string{testutil.Password}})
	s, err := run(t, f)
	if err != nil || !s.ConsentCurrent() || s.Consent.Date == "" || f.client.got == "" {
		t.Fatalf("consent = %+v, registered %q, %v", s.Consent, f.client.got, err)
	}
	for _, want := range append([]string{PrivacyURL, "settings set consent no"}, ConsentText...) {
		if !strings.Contains(f.out.String(), want) {
			t.Errorf("setup doesn't say %q", want)
		}
	}

	// Running setup again doesn't ask again.
	f.o.Prompt = &script{confirms: []bool{true}, lines: []string{testutil.User}, secrets: []string{testutil.Password}}
	if _, err := run(t, f); err != nil {
		t.Errorf("setup again: %v", err)
	}
}

// Without a yes the server isn't added to Claude and has no access; no
// answer at all (no terminal, end of input) is not a yes.
func TestSetupWithoutConsent(t *testing.T) {
	t.Parallel()
	for name, lines := range map[string][]string{"no": {testutil.User, "no"}, "no answer": {testutil.User}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, &script{confirms: []bool{true}, lines: lines, secrets: []string{testutil.Password}})
			s, err := run(t, f)
			if (err != nil) != (name == "no answer") {
				t.Errorf("err = %v", err)
			}
			if !s.AccessOff() || f.client.got != "" {
				t.Errorf("consent = %+v, registered %q", s.Consent, f.client.got)
			}
		})
	}
}

// A setup from before setup asked keeps its access when the question goes
// unanswered, and loses it, and its place in Claude, on a no.
func TestSetupAgainFromBeforeConsent(t *testing.T) {
	t.Parallel()
	for name, lines := range map[string][]string{"no": {testutil.User, "no"}, "no answer": {testutil.User}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, &script{confirms: []bool{true}, lines: lines, secrets: []string{testutil.Password}})
			f.client.got = f.o.Exe
			if err := config.WriteSettings(config.SettingsFile(f.o.Dir), config.Settings{User: testutil.User}); err != nil {
				t.Fatal(err)
			}
			s, _ := run(t, f)
			if said := name == "no"; s.AccessOff() != said || (f.client.got == "") != said {
				t.Errorf("consent = %+v, registered %q", s.Consent, f.client.got)
			}
		})
	}
}

// The question comes also when the password can't be saved: with it in .env
// the server works, but not without an answer.
func TestSetupAsksWhenTheStoreFails(t *testing.T) {
	t.Parallel()
	for answer, off := range map[string]bool{"yes": false, "no": true} {
		t.Run(answer, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, &script{confirms: []bool{true}, lines: []string{testutil.User, answer}, secrets: []string{testutil.Password}})
			f.o.Store = failingStore{}
			s, err := run(t, f)
			if !errors.Is(err, ErrStore) || s.AccessOff() != off || f.client.got != "" {
				t.Errorf("err = %v, consent %+v, registered %q", err, s.Consent, f.client.got)
			}
			if checkErr := config.CheckConsent(f.o.Dir); (checkErr != nil) != off {
				t.Errorf("the server's check: %v", checkErr)
			}
		})
	}
}

// holdLock takes the settings' lock, as another program would, and returns
// the release.
func holdLock(t *testing.T, o *Options) (release func()) {
	t.Helper()
	unlock, err := config.LockSettings(config.SettingsFile(o.Dir))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unlock)
	return unlock
}

// The answer is saved under the lock, reading the file only once it has it:
// an option another program saves meanwhile is kept, and so is the answer.
func TestSaveConsentWaitsForTheLock(t *testing.T) {
	t.Parallel()
	for name, save := range map[string]func(*Options) error{
		"yes": func(o *Options) error { return o.SaveConsent(true) },
		"no":  func(o *Options) error { _, err := o.Withdraw(); return err },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := &Options{Dir: t.TempDir()}
			file := config.SettingsFile(o.Dir)
			if err := config.WriteSettings(file, config.Settings{User: testutil.User}); err != nil {
				t.Fatal(err)
			}
			release := holdLock(t, o)
			done := make(chan error, 1)
			go func() { done <- save(o) }()
			select {
			case err := <-done:
				t.Fatalf("saved without waiting for the lock: %v", err)
			case <-time.After(100 * time.Millisecond):
			}
			if err := config.WriteSettings(file, config.Settings{User: testutil.User, MaxChanges: 7}); err != nil {
				t.Fatal(err)
			}
			release()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if s, err := config.ReadSettings(file); err != nil || s.Consent == nil || s.Consent.Given != (name == "yes") || s.MaxChanges != 7 {
				t.Errorf("settings = %+v, %v", s, err)
			}
		})
	}
}

// A program that hangs with the lock stops a yes, with an error, but not a
// withdrawal: that is saved, and the owner is told to look again.
func TestWithdrawWhenTheLockIsStuck(t *testing.T) {
	t.Parallel()
	client := &fakeClient{available: true, got: "/opt/proton-mail-mcp"}
	o := &Options{Dir: t.TempDir(), Exe: client.got, Clients: []Client{client}}
	if err := config.WriteSettings(config.SettingsFile(o.Dir), config.Settings{User: testutil.User}); err != nil {
		t.Fatal(err)
	}
	holdLock(t, o)
	yes, no := make(chan error, 1), make(chan error, 1)
	go func() { yes <- o.SaveConsent(true) }()
	if err := <-yes; !errors.Is(err, config.ErrLockBusy) {
		t.Errorf("yes: err = %v, want ErrLockBusy", err)
	}
	go func() { _, err := o.Withdraw(); no <- err }()
	if err := <-no; !errors.Is(err, config.ErrLockBusy) || !strings.Contains(err.Error(), "your no is saved") {
		t.Errorf("no: err = %v", err)
	}
	if err := config.CheckConsent(o.Dir); !errors.Is(err, config.ErrNoConsent) || client.got != "" {
		t.Errorf("Claude still has access: %v, registered %q", err, client.got)
	}
}

// `settings set consent` gives or withdraws. Giving it says what it means
// and needs a typed yes.
func TestSettingsCommandConsent(t *testing.T) {
	t.Parallel()
	c, out := settingsCmd(t, "")
	client := &fakeClient{available: true, got: "/opt/proton-mail-mcp"}
	c.Exe, c.Clients = client.got, []Client{client}
	if err := c.Run([]string{"set", "consent", "yes"}); err == nil || saved(t, c).Consent != nil {
		t.Errorf("agreed without a typed yes: %v", err)
	}
	if err := c.Run([]string{"set", "consent", "no"}); err != nil {
		t.Fatal(err)
	}
	if s := saved(t, c); !s.AccessOff() || s.User == "" || client.got != "" {
		t.Errorf("saved %+v, still registered %q", s, client.got)
	}
	if !strings.Contains(out.String(), "Removed from Fake Claude") {
		t.Errorf("output:\n%s", out)
	}
	c.Out = io.Discard
	if err := c.Run([]string{"set", "max_changes", "30"}); err != nil || !saved(t, c).AccessOff() {
		t.Errorf("changing another option gave access back: %v", err)
	}
	out.Reset()
	c.Out, c.In = out, strings.NewReader("yes\n")
	if err := c.Run([]string{"set", "consent", "yes"}); err != nil || !saved(t, c).ConsentCurrent() {
		t.Errorf("agreeing: %v", err)
	}
	if !strings.Contains(out.String(), ConsentText[0]) || !strings.Contains(out.String(), PrivacyURL) {
		t.Errorf("agreed without being told to what:\n%s", out)
	}
}
