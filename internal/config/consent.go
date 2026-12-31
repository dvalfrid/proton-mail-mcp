package config

import (
	"errors"
	"fmt"
	"time"
)

// PolicyVersion is the date of the PRIVACY.md the owner is asked to agree
// to. Change it only when what is sent, or to whom, changes: everyone is
// then asked again. A correction of the text doesn't need it.
const PolicyVersion = "2026-12-31"

// Consent is the owner's answer to setup's question: may what Claude reads
// in the mailbox be sent to Anthropic, or another AI provider they connect
// (issue #234).
type Consent struct {
	Given  bool   `json:"given"`
	Date   string `json:"date,omitempty"`   // the day it was given or withdrawn; empty when not answered yet
	Policy string `json:"policy,omitempty"` // the PolicyVersion it was given for
}

// NewConsent is the answer given today.
func NewConsent(given bool) *Consent {
	c := &Consent{Given: given, Date: time.Now().Format(time.DateOnly)}
	if given {
		c.Policy = PolicyVersion
	}
	return c
}

// ConsentCurrent reports whether the owner has agreed to the current policy,
// so there is nothing to ask.
func (s Settings) ConsentCurrent() bool {
	return s.Consent != nil && s.Consent.Given && s.Consent.Policy == PolicyVersion
}

// AccessOff reports whether the owner has said no, withdrawn, or not
// answered in a setup that asks. Settings from before setup asked have no
// answer (nil) and keep working: an update must not switch them off.
func (s Settings) AccessOff() bool { return s.Consent != nil && !s.Consent.Given }

// ErrNoConsent means Claude has no access, because the owner hasn't agreed.
var ErrNoConsent = errors.New("the owner hasn't agreed to let Claude read this mailbox, or has withdrawn it, so nothing was read or changed. " +
	"Only the owner can change that, outside Claude: open Proton Mail MCP from the Start menu and choose Settings, or run `proton-mail-mcp setup` in a terminal")

// CheckConsent reads the settings in dir and fails with ErrNoConsent when
// access is off. Settings that can't be read are a no: the answer is unknown.
func CheckConsent(dir string) error {
	s, err := ReadSettings(SettingsFile(dir))
	if err != nil {
		return fmt.Errorf("can't tell whether the owner lets Claude read this mailbox: %w", err)
	}
	if s.AccessOff() {
		return ErrNoConsent
	}
	return nil
}
