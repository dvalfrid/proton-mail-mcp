package setup

import (
	"errors"
	"fmt"
	"strings"

	"github.com/dvalfrid/proton-mail-mcp/internal/config"
)

// ConsentText is what the owner is told before Claude gets access. The
// window and the terminal show the same words (issue #234).
var ConsentText = []string{
	"What Claude reads in your mailbox is sent to Anthropic, the company behind Claude, or to another AI provider if you connect one. " +
		"That covers what you ask Claude to list, search or open: senders, subjects, message text, images and names of attachments.",
	"Proton's encryption doesn't protect what has been sent there. The provider handles it under its own terms and your settings with it.",
}

// PrivacyURL is the privacy policy the owner agrees to.
const PrivacyURL = "https://github.com/dvalfrid/proton-mail-mcp/blob/main/PRIVACY.md"

// SaveConsent records the owner's answer in the settings file, changing
// nothing else in it.
func (o *Options) SaveConsent(given bool) error {
	unlock, err := config.LockSettings(config.SettingsFile(o.Dir))
	if err != nil {
		return err
	}
	defer unlock()
	return o.writeConsent(given)
}

func (o *Options) writeConsent(given bool) error {
	file := config.SettingsFile(o.Dir)
	s, err := config.ReadSettings(file)
	if err != nil {
		return err
	}
	s.Consent = config.NewConsent(given)
	return config.WriteSettings(file, s)
}

// Withdraw takes away Claude's access: the server refuses every call from
// now on, and is removed from the clients that start this copy. It returns
// the clients it was removed from. The refusal is saved first, so it holds
// even if a client's configuration can't be changed.
//
// It doesn't depend on the lock: a program that hangs with it must not keep
// Claude's access alive. That program could still write the old answer back,
// so the owner is told to look again.
func (o *Options) Withdraw() ([]string, error) {
	var removed []string
	var errs []error
	unlock, lockErr := config.LockSettings(config.SettingsFile(o.Dir))
	if lockErr != nil {
		unlock = func() {}
	}
	err := o.writeConsent(false)
	unlock()
	if err != nil {
		return nil, fmt.Errorf("the answer could not be saved, so Claude still has access: %w", errors.Join(err, lockErr))
	}
	if lockErr != nil {
		errs = append(errs, fmt.Errorf("your no is saved and claude has no access, but another program may overwrite it: check your answer again in a moment, in Settings or with `proton-mail-mcp settings`: %w", lockErr))
	}
	for _, c := range o.Clients {
		if !c.Available() {
			continue
		}
		ok, err := c.Unregister(o.Exe)
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("claude has no access any more, but it is still listed in %s: %w", c.Name(), err))
		case ok:
			removed = append(removed, c.Name())
		}
	}
	return removed, errors.Join(errs...)
}

// askConsent asks the terminal user, with no default: only a typed yes is a
// yes. An answer that can't be read (no terminal, end of input) is an error
// and changes nothing.
func (o *Options) askConsent(say func(string, ...any)) (bool, error) {
	s, err := config.ReadSettings(config.SettingsFile(o.Dir))
	if err != nil {
		return false, err
	}
	if s.ConsentCurrent() {
		say("✓ You agreed on %s that Claude may read your mail (withdraw: `proton-mail-mcp settings set consent no`)", s.Consent.Date)
		return true, nil
	}
	for _, p := range ConsentText {
		say("  %s", p)
	}
	say("  Privacy policy: %s", PrivacyURL)
	say("  You can withdraw at any time: run `proton-mail-mcp settings set consent no`, or uninstall the program.")
	say("  If you answer no, Claude gets no access, and Proton Mail MCP is removed from Claude if it is there.")
	for {
		a, err := o.Prompt.Line("May Claude read your mail, and may what it reads be sent there? Type yes or no", "")
		if err != nil {
			return false, fmt.Errorf("no answer, so nothing was added to Claude: %w", err)
		}
		switch strings.ToLower(strings.TrimSpace(a)) {
		case "yes", "y", "ja", "j":
			return true, o.SaveConsent(true)
		case "no", "n", "nej":
			return false, nil
		}
	}
}
