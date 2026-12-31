package wizard

import (
	"cmp"
	"context"
	"slices"
	"sync"

	"github.com/dvalfrid/proton-mail-mcp/internal/check"
	"github.com/dvalfrid/proton-mail-mcp/internal/help"
	"github.com/dvalfrid/proton-mail-mcp/internal/setup"
)

// StatusResult is the Status page: the steps of `proton-mail-mcp check`, run
// by the same code on settings loaded the same way.
type StatusResult struct {
	Failed bool         `json:"failed"`
	Steps  []StatusStep `json:"steps"`
	// Clients are the Claude apps as they are now. The page takes its
	// heading from them, and the last step is made from the same answer.
	Clients []ClientState `json:"clients"`
}

// StatusStep is one step, as the page shows it.
type StatusStep struct {
	Name   string `json:"name"`
	Title  string `json:"title"`
	Status string `json:"status"` // "ok", "fail" or "advice"
	Detail string `json:"detail"`
	Hint   string `json:"hint,omitempty"`
	Help   string `json:"help,omitempty"` // a troubleshooting topic, for openLink "help:<topic>"
	// Fix is set when setting up again is the fix: the page shows it, with a
	// Set up again button, in place of Hint. The button only starts setup.
	Fix     string `json:"fix,omitempty"`
	Suspect bool   `json:"suspect,omitempty"` // warn first; the button is not the obvious choice
}

var statusNames = map[check.Status]string{check.OK: "ok", check.Fail: "fail", check.Advice: "advice"}

// runCheck runs the check for the server this window sets up: its .env
// file, the settings in o.Dir and the password in the credential store. The
// password stays in this process; the steps never contain it.
func (b *Backend) runCheck(ctx context.Context) StatusResult {
	// At the same time: asking Claude Code takes a third of a second.
	var clients []ClientState
	var regs check.Registrations
	var wg sync.WaitGroup
	wg.Go(func() { clients, regs = b.clients() })
	steps := check.Diagnose(ctx, b.o.Exe, b.o.Dir, b.o.Store.Get)
	wg.Wait()
	for i, s := range steps {
		if s.Name == "registered in Claude" {
			steps[i] = check.RegistrationStep(regs, b.o.Exe)
		}
	}
	r := statusResult(steps)
	r.Clients = clients
	return r
}

// clients are the Claude apps, and where they have the server. Two sources
// are joined into one answer (issue #243): what each app says itself, which
// needs `claude` on PATH and the name setup uses, and the configs, which show
// a server added by hand too.
func (b *Backend) clients() ([]ClientState, check.Registrations) {
	regs := b.find()
	list := []ClientState{}
	for _, c := range b.o.Clients {
		if !c.Available() {
			continue
		}
		cs := ClientState{Name: c.Name()}
		if cmd, ok := c.Registration(); ok {
			cs.starts(cmd, b.o.Exe)
			if !slices.ContainsFunc(regs.Found, func(r check.Registration) bool { return r.Client == cs.Name && setup.SameExe(r.Command, cmd) }) {
				regs.Found = append(regs.Found, check.Registration{Client: cs.Name, Where: cs.Name, Command: cmp.Or(cmd, "another program")})
			}
		}
		list = append(list, cs)
	}
	for n, r := range regs.Found {
		i := slices.IndexFunc(list, func(c ClientState) bool { return c.Name == r.Client })
		if i < 0 {
			i, list = len(list), append(list, ClientState{Name: r.Client, Manual: true})
		}
		list[i].starts(r.Command, b.o.Exe)
		regs.Found[n].ByHand = list[i].Manual
	}
	return list, regs
}

// starts notes that the app starts cmd.
func (c *ClientState) starts(cmd, exe string) {
	if c.Registered || check.Starts(cmd, exe) {
		c.Registered, c.Other = true, ""
		return
	}
	c.Other = cmp.Or(c.Other, cmd, "another program")
}

func statusResult(steps []check.Step) StatusResult {
	r := StatusResult{Failed: check.Failed(steps), Steps: make([]StatusStep, 0, len(steps))}
	for _, s := range steps {
		st := StatusStep{Name: s.Name, Title: s.Title, Status: statusNames[s.Status], Detail: s.Detail}
		if s.Status != check.OK {
			st.Hint, st.Fix, st.Suspect = s.Hint, s.Fix, s.Suspect
			if s.Help != help.Troubleshoot {
				st.Help = string(s.Help)
			}
		}
		r.Steps = append(r.Steps, st)
	}
	return r
}
