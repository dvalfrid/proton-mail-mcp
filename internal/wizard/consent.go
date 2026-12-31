package wizard

import (
	"errors"

	"github.com/dvalfrid/proton-mail-mcp/internal/config"
)

// The owner's answer to whether what Claude reads may be sent to its AI
// provider (issue #234), as the page gets it.
const (
	consentYes = "yes" // agreed to the current policy
	consentNo  = "no"  // no, withdrawn, or a new setup without an answer: Claude has no access
	consentAsk = "ask" // set up before setup asked, or agreed to an older policy: Claude keeps its access
)

// ConsentState is the saved answer.
type ConsentState struct {
	Answer string `json:"answer"`
	Date   string `json:"date,omitempty"` // when it was given or withdrawn
}

// ConsentResult is the outcome of setConsent.
type ConsentResult struct {
	State   State    `json:"state"`
	Removed []string `json:"removed"`           // the clients the server was removed from
	Problem string   `json:"problem,omitempty"` // withdrawn, but a client still lists the server
}

// errConsent means the page asked to add the server without the owner's yes.
var errConsent = errors.New("agree first: without that, Proton Mail MCP isn't added to Claude")

func (b *Backend) consent() ConsentState {
	s, err := config.ReadSettings(config.SettingsFile(b.o.Dir))
	switch {
	case err != nil || s.AccessOff():
		c := ConsentState{Answer: consentNo}
		if s.Consent != nil {
			c.Date = s.Consent.Date
		}
		return c
	case s.ConsentCurrent():
		return ConsentState{Answer: consentYes, Date: s.Consent.Date}
	}
	return ConsentState{Answer: consentAsk}
}

// setConsent saves the owner's answer from the Settings page. No takes away
// Claude's access at once and removes the server from Claude.
func (b *Backend) setConsent(agree bool) (ConsentResult, error) {
	s, err := config.ReadSettings(config.SettingsFile(b.o.Dir))
	if err != nil {
		return ConsentResult{}, err
	}
	if s.User == "" {
		return ConsentResult{}, errOrder
	}
	r := ConsentResult{Removed: []string{}}
	if agree {
		if err := b.o.SaveConsent(true); err != nil {
			return ConsentResult{}, err
		}
	} else {
		removed, err := b.o.Withdraw()
		if err != nil && b.consent().Answer != consentNo {
			return ConsentResult{}, errors.New(capitalize(err.Error()))
		}
		if err != nil {
			r.Problem = capitalize(err.Error())
		}
		r.Removed = append(r.Removed, removed...)
	}
	r.State = b.state()
	return r, nil
}
