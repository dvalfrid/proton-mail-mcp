// Package check diagnoses the connection to Proton Mail Bridge, one step at
// a time, for the `proton-mail-mcp check` command and for start-up. Each
// step says what is wrong and how to fix it. It never reads mail content
// and never prints secrets.
package check

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/dvalfrid/proton-mail-mcp/internal/bridge"
	"github.com/dvalfrid/proton-mail-mcp/internal/config"
	"github.com/dvalfrid/proton-mail-mcp/internal/help"
	"github.com/dvalfrid/proton-mail-mcp/internal/mail"
)

// Status is the outcome of a step.
type Status int

// Step outcomes. Advice is informational: it doesn't fail the check.
const (
	OK Status = iota
	Fail
	Advice
)

// Step is one line of the report.
type Step struct {
	Name   string // short, for the terminal report
	Title  string // for the Status page: what is checked, or for Fail what is wrong
	Status Status
	Detail string     // what was found
	Hint   string     // how to fix it, for Fail and Advice
	Help   help.Topic // the troubleshooting section, for Fail and Advice; Troubleshoot for none
	// Fix is set when running setup again is the fix: what the Status page
	// says next to its Set up again button, in place of Hint.
	Fix string
	// Suspect: something other than Bridge may be on the port. The Status
	// page then warns first and doesn't push the button (issue #232).
	Suspect bool
}

// setUpAgain is how to run setup, from the window or a terminal.
const setUpAgain = "run setup again (in the Proton Mail MCP window choose Set up again, or run `proton-mail-mcp setup` in a terminal)"

// failTitles are the titles of failed steps: a failed "Proton Mail Bridge is
// running" would say the opposite of what is wrong (issue #241). A step that
// can fail in more than one way sets its own.
var failTitles = map[string]string{
	"settings":              "The settings can't be used",
	"Bridge reachable":      "Proton Mail Bridge isn't answering",
	"is Proton Mail Bridge": "Another program is on Bridge's port",
	"certificate":           "Bridge's certificate can't be read",
	"login":                 "Couldn't sign in to Bridge",
	"SMTP":                  "Sending through Bridge doesn't work",
}

// The steps' titles, by name.
var titles = map[string]string{
	"settings":              "Settings",
	"access":                "Access for Claude",
	"options":               "Options",
	"Bridge reachable":      "Proton Mail Bridge is running",
	"is Proton Mail Bridge": "It is Proton Mail Bridge",
	"certificate":           "Bridge's certificate",
	"login":                 "Signing in to Bridge",
	"SMTP":                  "Bridge's SMTP (sending)",
	"port owner":            "The program on Bridge's port",
	"registered in Claude":  "Added to Claude",
}

// Input is what the check needs. LoadErr is the error from loading the
// settings, if any; then the other fields are unused.
type Input struct {
	Config       config.Config
	LoadErr      error
	SettingsFile string // where settings were looked for, for the hint
	Logger       *slog.Logger
	// HomeDir, ConfigDir and LocalAppData locate the Claude client configs;
	// empty means the user's own.
	HomeDir, ConfigDir, LocalAppData string
	// PortOwner is bridge.PortOwner; tests replace it.
	PortOwner func(port int) (bridge.Owner, error)
}

// Run performs the steps in order. It stops early when a later step can't
// mean anything (no settings, Bridge not reachable).
func Run(ctx context.Context, in Input) []Step {
	if in.PortOwner == nil {
		in.PortOwner = bridge.PortOwner
	}
	var steps []Step
	add := func(s Step) {
		if s.Title == "" && s.Status == Fail {
			s.Title = failTitles[s.Name]
		}
		if s.Title == "" {
			s.Title = titles[s.Name]
		}
		steps = append(steps, s)
	}

	if in.LoadErr != nil {
		if where := (*sourceError)(nil); errors.As(in.LoadErr, &where) { // setting up again wouldn't help
			add(Step{Name: "settings", Status: Fail, Detail: where.err.Error(), Help: help.NotSetUp, Hint: where.hint})
			return steps
		}
		add(Step{Name: "settings", Status: Fail, Detail: in.LoadErr.Error(), Help: help.NotSetUp,
			Hint: setUpAgain + ", or fill in " + in.SettingsFile,
			Fix:  "The saved settings or password can't be used. Set up again to save them anew."})
		return steps
	}
	cfg := in.Config
	add(Step{Name: "settings", Status: OK, Detail: "user, password and certificate are set (" + in.SettingsFile + ")"})
	if len(cfg.Options) > 0 {
		lines := make([]string, 0, len(cfg.Options))
		for _, o := range cfg.Options {
			lines = append(lines, o.Name+": "+o.Value+" ("+o.Origin+")")
		}
		add(Step{Name: "options", Status: OK, Detail: strings.Join(lines, "; ")})
	}

	if cfg.AccessOff {
		add(Step{Name: "access", Status: Advice, Detail: "Claude has no access: you haven't agreed to it, or you have withdrawn it", Help: help.NoConsent,
			Hint: "to give Claude access, on Windows choose Settings in the Proton Mail MCP window, elsewhere run `proton-mail-mcp settings set consent yes` in a terminal"})
	}
	if cfg.ConsentUnanswered {
		add(Step{Name: "access", Status: Advice, Help: help.NoConsent,
			Detail: "what Claude reads in your mailbox is sent to Anthropic, or another AI provider you connect, and you haven't answered whether that is all right; Claude keeps its access until you do",
			Hint:   "on Windows choose Settings in the Proton Mail MCP window, elsewhere run `proton-mail-mcp settings set consent yes` (or no) in a terminal"})
	}

	imapAddr := cfg.IMAPAddr()
	greeting, err := bridge.IMAPGreeting(ctx, imapAddr)
	if err != nil {
		add(Step{Name: "Bridge reachable", Status: Fail, Detail: "nothing answers on " + imapAddr, Help: help.BridgeDown,
			Hint: "start Proton Mail Bridge and sign in, then check again. If it is already running, it may use another port than " + strconv.Itoa(cfg.IMAPPort) + ": the help shows what to do"})
		return steps
	}
	add(Step{Name: "Bridge reachable", Status: OK, Detail: imapAddr})

	if bridge.IsBridgeGreeting(greeting) {
		add(Step{Name: "is Proton Mail Bridge", Status: OK, Detail: "the IMAP greeting names Proton Mail Bridge"})
	} else {
		add(Step{Name: "is Proton Mail Bridge", Status: Fail, Detail: "the server on " + imapAddr + " does not identify itself as Proton Mail Bridge",
			Hint: "compare the port with the IMAP port Bridge shows (your account → Mailbox details). The help shows how to change it", Help: help.NotBridge})
		return steps
	}

	pin, pinErr := readPin(cfg.CertFile)
	served, err := bridge.IMAPCertificate(ctx, imapAddr, cfg.Host)
	switch {
	case err != nil && pinErr == nil:
		add(Step{Name: "certificate", Status: Fail, Detail: "could not read Bridge's certificate: " + err.Error(), Help: help.Certificate,
			Hint: "restart Proton Mail Bridge, then check again"})
		return steps
	case pinErr != nil:
		add(certificateStep(in, served, pinErr.Error(), "The saved certificate can't be read", "The copy saved at setup is missing or damaged."))
		return steps
	case bridge.Fingerprint(served) != bridge.Fingerprint(pin):
		add(certificateStep(in, served, "Bridge presents "+bridge.Fingerprint(served)+", but "+bridge.Fingerprint(pin)+" is pinned",
			"Bridge has a new certificate", "This happens when Bridge has been updated, reset or reinstalled."))
		return steps
	default:
		add(Step{Name: "certificate", Status: OK, Detail: "matches the pinned certificate " + bridge.Fingerprint(pin)})
	}

	add(loginStep(ctx, cfg, in.Logger))
	add(smtpStep(ctx, cfg, pin))
	if s, ok := ownerStep(in); ok {
		add(s)
	}
	add(registrationStep(in.HomeDir, in.ConfigDir, in.LocalAppData))
	return steps
}

// certificateStep is the failure when Bridge's certificate isn't the pinned
// one, or the pin can't be read. Setting up again is the plain fix only when
// the program on the port is Proton's signed Bridge, installed or in its
// update folder, with the kind of certificate Bridge makes. Setup still asks
// about one in the update folder. Otherwise something may be
// posing as Bridge, and the warning comes first (issue #232). served is nil
// when no certificate could be read. title and why say what is wrong when it
// is Bridge.
func certificateStep(in Input, served *x509.Certificate, detail, title, why string) Step {
	s := Step{Name: "certificate", Status: Fail, Help: help.Certificate, Detail: detail}
	owner, err := in.PortOwner(in.Config.IMAPPort)
	if err == nil && owner.ProtonBridge() && served != nil && bridge.LooksLikeBridge(served) {
		s.Detail += "; the port belongs to " + owner.Describe()
		s.Title = title
		s.Hint = title + ". " + why + " To approve Bridge's certificate, " + setUpAgain
		s.Fix = why + " Set up again to approve Bridge's certificate."
		return s
	}
	program := "which program holds the port is not known"
	if err == nil && owner.Path != "" {
		program = "the port belongs to " + owner.Describe()
	}
	s.Suspect = true
	s.Title = "This may not be Proton Mail Bridge"
	s.Detail += "; " + program
	s.Hint = "Another program may be posing as Proton Mail Bridge: this check couldn't confirm that it is Bridge. " +
		"Don't type your Bridge password until you know. If you have just updated, reset or reinstalled Bridge yourself, " + setUpAgain
	s.Fix = "Another program may be posing as Proton Mail Bridge. This check couldn't confirm that it is Bridge, so don't type your Bridge password until you know. " +
		"If you have just updated, reset or reinstalled Bridge yourself, you can set up again."
	return s
}

func readPin(path string) (*x509.Certificate, error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: the operator's own configured certificate
	if err != nil {
		return nil, fmt.Errorf("read pinned certificate: %w", err)
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("no PEM certificate in %s", path)
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse pinned certificate: %w", err)
	}
	return cert, nil
}

func loginStep(ctx context.Context, cfg config.Config, logger *slog.Logger) Step {
	tlsCfg, err := mail.TLSConfig(cfg.Host, cfg.CertFile)
	if err != nil {
		return Step{Name: "login", Status: Fail, Detail: err.Error(), Help: help.Certificate, Hint: setUpAgain}
	}
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	c := mail.New(mail.Options{Addr: cfg.IMAPAddr(), User: cfg.User, Password: cfg.Password, TLSConfig: tlsCfg, Timeout: bridge.Timeout, Logger: logger})
	defer func() { _ = c.Close() }() // best effort
	if err := c.Ping(ctx); err != nil {
		s := Step{Name: "login", Status: Fail, Detail: err.Error(), Help: help.LoginFailed,
			Hint: setUpAgain + " with the Bridge password from Bridge → your account → Mailbox details (not your Proton password); it changes if the account is removed and added again in Bridge"}
		if errors.Is(err, mail.ErrLoginFailed) {
			s.Title = "Bridge didn't accept the sign-in"
			s.Fix = "Bridge didn't accept the saved password, usually because it changed when Bridge was reset. Set up again with the password Bridge shows now: open your account in Bridge and choose Mailbox details."
		}
		return s
	}
	return Step{Name: "login", Status: OK, Detail: "logged in as " + cfg.User}
}

func smtpStep(ctx context.Context, cfg config.Config, pin *x509.Certificate) Step {
	addr := cfg.SMTPAddr()
	served, err := bridge.SMTPCertificate(ctx, addr, cfg.Host)
	switch {
	case err != nil:
		return Step{Name: "SMTP", Status: Fail, Detail: "SMTP on " + addr + ": " + err.Error(), Help: help.SMTP,
			Hint: "compare the port with the SMTP port Bridge shows (your account → Mailbox details). The help shows how to change it. Only sending needs it: reading and drafts still work"}
	case bridge.Fingerprint(served) != bridge.Fingerprint(pin):
		return Step{Name: "SMTP", Status: Fail, Detail: "SMTP on " + addr + " presents a different certificate than IMAP", Help: help.SMTP,
			Hint: "something other than Bridge may be on the SMTP port"}
	}
	return Step{Name: "SMTP", Status: OK, Detail: addr + ", STARTTLS with the same certificate"}
}

// ownerStep is advice on Windows: which program owns the port, and whether
// it is signed. Elsewhere there is no step.
func ownerStep(in Input) (Step, bool) {
	if runtime.GOOS != "windows" {
		return Step{}, false
	}
	o, err := in.PortOwner(in.Config.IMAPPort)
	if err != nil {
		return Step{Name: "port owner", Status: Advice, Detail: "could not tell which program owns the port: " + err.Error()}, true
	}
	if o.ProtonBridge() {
		return Step{Name: "port owner", Status: OK, Detail: o.Describe()}, true
	}
	return Step{Name: "port owner", Status: Advice, Detail: o.Describe(), Help: help.NotBridge,
		Hint: "expected Proton Mail Bridge's bridge.exe, signed by Proton AG, under Program Files or in Bridge's own update folder; check what this program is"}, true
}

// registrationStep looks for the server in the Claude clients' configs. It
// only reports where it is registered; it changes nothing.
func registrationStep(home, configDir, localAppData string) Step {
	var err error
	if home == "" {
		if home, err = os.UserHomeDir(); err != nil {
			return Step{Name: "registered in Claude", Status: Advice, Detail: err.Error()}
		}
	}
	if configDir == "" {
		if configDir, err = os.UserConfigDir(); err != nil {
			return Step{Name: "registered in Claude", Status: Advice, Detail: err.Error()}
		}
	}
	if localAppData == "" {
		localAppData = os.Getenv("LOCALAPPDATA")
	}
	var found, missing []string
	if p := filepath.Join(home, ".claude.json"); registeredIn(p) { // Claude Code, user and local scope
		found = append(found, p)
	}
	// A Claude Desktop config that exists but lacks the server is reported:
	// registered in one Desktop config is not registered in the one the app
	// reads (issue #42).
	for _, d := range config.ClaudeDesktopConfigs(configDir, localAppData) {
		switch {
		case registeredIn(d.Path):
			found = append(found, d.Path)
		case exists(d.Path):
			missing = append(missing, d.Path)
		}
	}
	switch {
	case len(found) == 0:
		return Step{Name: "registered in Claude", Title: "Not added to Claude", Status: Advice, Detail: "no Claude Desktop or Claude Code config names a server for proton-mail-mcp, so Claude can't reach your mailbox", Help: help.NoTools,
			Hint: "in the Proton Mail MCP window choose Add to Claude on the Status page, or run `proton-mail-mcp setup` in a terminal, or see README → Connecting to Claude"}
	case len(missing) > 0:
		return Step{Name: "registered in Claude", Title: "Added to Claude, but not everywhere", Status: Advice, Detail: "in " + strings.Join(found, ", ") + "; not in " + strings.Join(missing, ", "), Help: help.NoTools,
			Hint: "if you want it there too, choose Add next to that app in the Proton Mail MCP window, or run `proton-mail-mcp setup` in a terminal"}
	}
	return Step{Name: "registered in Claude", Status: OK, Detail: strings.Join(found, ", ")}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// registeredIn reports whether a client config lists a server whose command
// is proton-mail-mcp. Only mcpServers is read; the rest of the file is not
// looked at.
func registeredIn(path string) bool {
	data, err := os.ReadFile(path) //nolint:gosec // G304: the user's own Claude config, read-only
	if err != nil {
		return false
	}
	var cfg struct {
		MCPServers map[string]struct {
			Command string `json:"command"`
		} `json:"mcpServers"`
	}
	if json.Unmarshal(data, &cfg) != nil {
		return false
	}
	for _, s := range cfg.MCPServers {
		if strings.Contains(strings.ToLower(filepath.Base(s.Command)), "proton-mail-mcp") {
			return true
		}
	}
	return false
}

// Failed reports whether any step failed.
func Failed(steps []Step) bool {
	for _, s := range steps {
		if s.Status == Fail {
			return true
		}
	}
	return false
}

// Print writes the report, one line per step with its hint below.
func Print(w io.Writer, steps []Step) {
	marks := map[Status]string{OK: "ok  ", Fail: "FAIL", Advice: "note"}
	for _, s := range steps {
		_, _ = fmt.Fprintf(w, "%s  %-22s %s\n", marks[s.Status], s.Name, s.Detail) // a broken terminal can't be reported anywhere
		if s.Hint != "" && s.Status != OK {
			_, _ = fmt.Fprintf(w, "      %-22s → %s\n", "", s.Hint)
		}
		if s.Help != help.Troubleshoot && s.Status != OK {
			_, _ = fmt.Fprintf(w, "      %-22s   help: %s\n", "", help.URL(s.Help))
		}
	}
	if Failed(steps) {
		_, _ = fmt.Fprintf(w, "\nMore help: %s\n", help.URL(help.Troubleshoot))
	}
}

// ErrBridgeNotReady is logged at start-up when Bridge isn't usable yet. The
// server still starts: Bridge may be started later.
var ErrBridgeNotReady = errors.New("the connection to Proton Mail Bridge is not ready")

// Startup runs the quick, offline-safe part of the check (reachable, is
// Bridge, certificate) and returns the first problem, or nil. It never logs
// in, so it can run on every start.
func Startup(ctx context.Context, cfg config.Config) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	addr := cfg.IMAPAddr()
	greeting, err := bridge.IMAPGreeting(ctx, addr)
	if err != nil {
		return fmt.Errorf("%w: nothing answers on %s (start Bridge, or set %s if it uses another port)", ErrBridgeNotReady, addr, config.EnvIMAPPort)
	}
	if !bridge.IsBridgeGreeting(greeting) {
		return fmt.Errorf("%w: the server on %s is not Proton Mail Bridge", ErrBridgeNotReady, addr)
	}
	pin, err := readPin(cfg.CertFile)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrBridgeNotReady, err)
	}
	served, err := bridge.IMAPCertificate(ctx, addr, cfg.Host)
	if err != nil {
		return fmt.Errorf("%w: read certificate: %w", ErrBridgeNotReady, err)
	}
	if bridge.Fingerprint(served) != bridge.Fingerprint(pin) {
		return fmt.Errorf("%w: Bridge's certificate is not the pinned one (was Bridge updated, reset or reinstalled?); run `proton-mail-mcp check`", ErrBridgeNotReady)
	}
	return nil
}
