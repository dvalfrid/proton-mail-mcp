package check

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/dvalfrid/proton-mail-mcp/internal/config"
	"github.com/dvalfrid/proton-mail-mcp/internal/help"
	"github.com/dvalfrid/proton-mail-mcp/internal/setup"
)

// claudeCode is Claude Code's name, as setup shows it.
var claudeCode = setup.ClaudeCode{}.Name()

// Registration is one Claude app that has the server.
type Registration struct {
	Client  string // the app, by the name setup gives it
	Where   string // its config file
	Command string // the program it starts
	// ByHand: the window can't change it, so its button isn't there.
	ByHand bool
}

// Registrations is where the Claude apps' configs have the server.
type Registrations struct {
	Found []Registration
	// Missing are the Claude Desktop configs that exist but don't have it.
	Missing []string
	// Err: the configs could not be located.
	Err error
}

// FindRegistrations looks for the server in the Claude apps' configs, under
// any name. It changes nothing. Empty arguments mean the user's own folders.
func FindRegistrations(home, configDir, localAppData string) Registrations {
	var homeErr, configErr error
	if home == "" {
		home, homeErr = os.UserHomeDir()
	}
	if configDir == "" {
		configDir, configErr = os.UserConfigDir()
	}
	if err := errors.Join(homeErr, configErr); err != nil {
		return Registrations{Err: err}
	}
	if localAppData == "" {
		localAppData = os.Getenv("LOCALAPPDATA")
	}
	var r Registrations
	code := filepath.Join(home, ".claude.json") // Claude Code, user scope
	for _, cmd := range commandsIn(code) {
		r.Found = append(r.Found, Registration{Client: claudeCode, Where: code, Command: cmd})
	}
	for _, d := range config.ClaudeDesktopConfigs(configDir, localAppData) {
		cmds := commandsIn(d.Path)
		for _, cmd := range cmds {
			r.Found = append(r.Found, Registration{Client: d.Label, Where: d.Path, Command: cmd})
		}
		if len(cmds) == 0 && exists(d.Path) {
			r.Missing = append(r.Missing, d.Path)
		}
	}
	return r
}

// Starts reports whether a config's command starts exe: the same path, a link
// to it, or its name found on PATH.
func Starts(command, exe string) bool {
	if setup.SameExe(command, exe) {
		return true
	}
	if !filepath.IsAbs(command) {
		p, err := exec.LookPath(command)
		if err != nil {
			return false
		}
		command = p
	}
	a, err := os.Stat(command)
	if err != nil {
		return false
	}
	b, err := os.Stat(exe)
	return err == nil && os.SameFile(a, b)
}

// RegistrationStep reports whether a Claude app starts exe. The terminal and
// the window's Status page both use it (issue #243). An empty exe takes any
// copy for this one.
func RegistrationStep(r Registrations, exe string) Step {
	const name = "registered in Claude"
	if r.Err != nil {
		return Step{Name: name, Title: titles[name], Status: Advice, Detail: r.Err.Error()}
	}
	var where, others []string
	this, byHand := false, len(r.Found) > 0
	desktops := len(r.Missing)
	for _, f := range r.Found {
		where = append(where, f.Where)
		others = append(others, f.Where+" starts "+f.Command)
		byHand = byHand && f.ByHand
		this = this || exe == "" || Starts(f.Command, exe)
		if f.Client != claudeCode {
			desktops++
		}
	}
	switch {
	case len(r.Found) == 0:
		return Step{Name: name, Title: "Not added to Claude", Status: Advice, Help: help.NoTools,
			Detail: "no Claude Desktop or Claude Code config names a server for proton-mail-mcp, so Claude can't reach your mailbox",
			Hint:   "in the Proton Mail MCP window add it to a Claude app on the Status page, or run `proton-mail-mcp setup` in a terminal, or see README → Connecting to Claude"}
	case !this:
		s := Step{Name: name, Title: "Claude starts another copy", Status: Advice, Help: help.NoTools,
			Detail: "not this copy, " + exe + ": " + strings.Join(others, "; "),
			Hint:   "to use this copy, change it on the Status page of the Proton Mail MCP window, or run `proton-mail-mcp setup` in a terminal"}
		if byHand {
			s.Hint = "to use this copy, change it by hand, because the command `claude` wasn't found: see README → Connecting to Claude, with the program at " + exe
		}
		return s
	case len(r.Missing) > 0:
		s := Step{Name: name, Title: "Added to Claude, but not everywhere", Status: Advice, Help: help.NoTools,
			Detail: "in " + strings.Join(where, ", ") + "; not in " + strings.Join(r.Missing, ", "),
			Hint:   "if you want it there too, choose Add next to that app in the Proton Mail MCP window, or run `proton-mail-mcp setup` in a terminal"}
		if desktops > 1 {
			// Registered in one Desktop config is not registered in the one
			// the app reads (issue #42).
			s.Hint = "Claude Desktop has more than one config folder and may read the one that lacks it: if the tools don't show there, choose Add next to that app in the Proton Mail MCP window, or run `proton-mail-mcp setup` in a terminal"
		}
		return s
	}
	return Step{Name: name, Title: titles[name], Status: OK, Detail: strings.Join(where, ", ")}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// commandsIn are the commands in a client config that start proton-mail-mcp.
// Only mcpServers is read; the rest of the file is not looked at.
func commandsIn(path string) []string {
	data, err := os.ReadFile(path) //nolint:gosec // G304: the user's own Claude config, read-only
	if err != nil {
		return nil
	}
	var cfg struct {
		MCPServers map[string]struct {
			Command string `json:"command"`
		} `json:"mcpServers"`
	}
	if json.Unmarshal(data, &cfg) != nil {
		return nil
	}
	var cmds []string
	for _, s := range cfg.MCPServers {
		if strings.Contains(strings.ToLower(filepath.Base(s.Command)), "proton-mail-mcp") {
			cmds = append(cmds, s.Command)
		}
	}
	return cmds
}
