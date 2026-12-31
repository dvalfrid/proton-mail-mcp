package setup

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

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
