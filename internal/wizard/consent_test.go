package wizard

import (
	"testing"

	"github.com/dvalfrid/proton-mail-mcp/internal/config"
	"github.com/dvalfrid/proton-mail-mcp/internal/testutil"
)

func (f *fixture) signedIn(t *testing.T) SignInResult {
	t.Helper()
	_ = f.call(t, "findBridge", nil, nil)
	var r SignInResult
	if err := f.call(t, "signIn", signIn{testutil.User, testutil.Password}, &r); err != nil || !r.OK {
		t.Fatalf("signIn = %+v, %v", r, err)
	}
	return r
}

// Guardrail (issue #234): the backend, not the page, refuses to add the
// server to Claude without the owner's yes, and saves the yes with it.
func TestRegisterNeedsConsent(t *testing.T) {
	t.Parallel()
	f := newFixture(t, true)
	if r := f.signedIn(t); r.Consent.Answer != consentNo {
		t.Errorf("a new setup starts at %q", r.Consent.Answer)
	}
	names := []string{"Fake Claude"}
	if err := f.call(t, "register", map[string]any{"names": names}, nil); err == nil || f.client.got != "" {
		t.Fatalf("added without consent: %v", err)
	}
	if err := config.CheckConsent(f.o.Dir); err == nil {
		t.Error("the server has access without consent")
	}
	if err := f.call(t, "register", map[string]any{"names": names, "agree": true}, nil); err != nil || f.client.got == "" {
		t.Fatalf("not added with consent: %v", err)
	}
	if s, err := config.ReadSettings(config.SettingsFile(f.o.Dir)); err != nil || !s.ConsentCurrent() {
		t.Errorf("saved %+v, %v", s.Consent, err)
	}
}

// Withdrawing on the Settings page stops the server and removes it from
// Claude; agreeing again gives access back.
func TestWithdrawAndAgreeAgain(t *testing.T) {
	t.Parallel()
	f := newFixture(t, true)
	f.signedIn(t)
	if err := f.call(t, "register", map[string]any{"names": []string{"Fake Claude"}, "agree": true}, nil); err != nil {
		t.Fatal(err)
	}
	var r ConsentResult
	if err := f.call(t, "setConsent", map[string]any{"agree": false}, &r); err != nil {
		t.Fatal(err)
	}
	if r.State.Consent.Answer != consentNo || r.State.Consent.Date == "" || len(r.Removed) != 1 || f.client.got != "" || config.CheckConsent(f.o.Dir) == nil {
		t.Errorf("withdrawn: %+v, registered %q", r, f.client.got)
	}
	if err := f.call(t, "setConsent", map[string]any{"agree": true}, &r); err != nil || r.State.Consent.Answer != consentYes || config.CheckConsent(f.o.Dir) != nil {
		t.Errorf("agreed again: %+v, %v", r, err)
	}
	if err := f.call(t, "setConsent", map[string]any{}, nil); err == nil {
		t.Error("an answer that isn't there was taken")
	}
}

// A client whose config can't be changed doesn't undo the withdrawal.
func TestWithdrawHoldsWhenAClientIsStuck(t *testing.T) {
	t.Parallel()
	f := newFixture(t, true)
	f.signedIn(t)
	f.client.got, f.client.stuck = f.o.Exe, true
	var r ConsentResult
	if err := f.call(t, "setConsent", map[string]any{"agree": false}, &r); err != nil || r.Problem == "" || config.CheckConsent(f.o.Dir) == nil {
		t.Errorf("setConsent = %+v, %v", r, err)
	}
}

// Someone who set up before setup asked is asked, and keeps access until
// they answer. Changing an option isn't an answer.
func TestExistingSetupIsAsked(t *testing.T) {
	t.Parallel()
	f := newFixture(t, true)
	if err := f.call(t, "setConsent", map[string]any{"agree": true}, nil); err == nil {
		t.Error("consent before setup")
	}
	if err := config.WriteSettings(config.SettingsFile(f.o.Dir), config.Settings{User: testutil.User}); err != nil {
		t.Fatal(err)
	}
	var st State
	if err := f.call(t, "state", nil, &st); err != nil || st.Consent.Answer != consentAsk || len(st.ConsentText) == 0 {
		t.Errorf("state = %+v, %v", st.Consent, err)
	}
	if err := f.call(t, "saveSettings", map[string]any{"maxChanges": 5}, nil); err != nil {
		t.Fatal(err)
	}
	if err := config.CheckConsent(f.o.Dir); err != nil {
		t.Errorf("an existing setup lost its access: %v", err)
	}
}
