package check

import (
	"bytes"
	"context"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/dvalfrid/proton-mail-mcp/internal/bridge"
	"github.com/dvalfrid/proton-mail-mcp/internal/config"
	"github.com/dvalfrid/proton-mail-mcp/internal/help"
	"github.com/dvalfrid/proton-mail-mcp/internal/testutil"
)

func port(t *testing.T, addr string) int {
	t.Helper()
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(p)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// newInput returns a fake Bridge and settings that match it, with empty Claude
// config dirs.
func newInput(t *testing.T) (*testutil.Bridge, Input) {
	t.Helper()
	b := testutil.NewBridge(t)
	cfg := config.Config{
		User: testutil.User, Password: config.Secret(testutil.Password), Host: "127.0.0.1",
		IMAPPort: port(t, b.IMAPAddr), SMTPPort: port(t, b.SMTPAddr), CertFile: b.CertFile(t),
	}
	return b, Input{Config: cfg, SettingsFile: ".env", HomeDir: t.TempDir(), ConfigDir: t.TempDir(), LocalAppData: t.TempDir()}
}

func find(t *testing.T, steps []Step, name string) Step {
	t.Helper()
	for _, s := range steps {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no step %q in %+v", name, steps)
	return Step{}
}

func TestAllGood(t *testing.T) {
	t.Parallel()
	_, in := newInput(t)
	steps := Run(context.Background(), in)
	if Failed(steps) {
		var out bytes.Buffer
		Print(&out, steps)
		t.Fatalf("check failed against a good Bridge:\n%s", out.String())
	}
	for _, name := range []string{"settings", "Bridge reachable", "is Proton Mail Bridge", "certificate", "login", "SMTP"} {
		if s := find(t, steps, name); s.Status != OK {
			t.Errorf("%s = %+v", name, s)
		}
	}
	if s := find(t, steps, "registered in Claude"); s.Status != Advice {
		t.Errorf("no Claude config: %+v, want advice", s)
	}
	// The same as the window's Status page says (issue #243).
	var out strings.Builder
	Print(&out, steps)
	for _, want := range []string{"note  registered in Claude", "Claude can't reach your mailbox", "add it to a Claude app on the Status page", "proton-mail-mcp setup"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the terminal check doesn't say %q:\n%s", want, out.String())
		}
	}
}

func TestFailures(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(t *testing.T, b *testutil.Bridge, in *Input)
		step   string
		want   string // in Detail or Hint
	}{
		{"settings missing", func(_ *testing.T, _ *testutil.Bridge, in *Input) {
			in.LoadErr = errors.New("PROTON_BRIDGE_PASSWORD is not set")
		}, "settings", "PROTON_BRIDGE_PASSWORD"},
		{"nothing listening", func(t *testing.T, _ *testutil.Bridge, in *Input) {
			ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			in.Config.IMAPPort = port(t, ln.Addr().String())
			_ = ln.Close() // now nothing listens there
		}, "Bridge reachable", "start Proton Mail Bridge"},
		{"not Bridge", func(t *testing.T, b *testutil.Bridge, in *Input) {
			in.Config.IMAPPort = port(t, b.Addr()) // the plain IMAP server, without Bridge's greeting
		}, "is Proton Mail Bridge", "the IMAP port Bridge shows"},
		{"certificate changed", func(t *testing.T, _ *testutil.Bridge, in *Input) {
			in.Config.CertFile = testutil.NewIMAPServer(t).CertFile(t) // another server's certificate
		}, "certificate", "posing as Proton Mail Bridge"},
		{"wrong password", func(_ *testing.T, _ *testutil.Bridge, in *Input) {
			in.Config.Password = "not-the-password"
		}, "login", "Bridge password"},
		{"no SMTP", func(t *testing.T, _ *testutil.Bridge, in *Input) {
			ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			in.Config.SMTPPort = port(t, ln.Addr().String())
			_ = ln.Close()
		}, "SMTP", "the SMTP port Bridge shows"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b, in := newInput(t)
			tt.change(t, b, &in)
			steps := Run(context.Background(), in)
			s := find(t, steps, tt.step)
			if s.Status != Fail || !strings.Contains(s.Detail+" "+s.Hint, tt.want) {
				t.Errorf("%s = %+v, want a failure mentioning %q", tt.step, s, tt.want)
			}
			// The Status page shows the title, the hint and the help link.
			if s.Title == "" || s.Hint == "" || s.Help == help.Troubleshoot {
				t.Errorf("%s has no title, hint or help section: %+v", tt.step, s)
			}
			// The title says what is wrong, not what should have been right,
			// and nothing the window can't do is advised (issue #241).
			if s.Title == titles[s.Name] || strings.Contains(s.Hint, "PROTON_BRIDGE_") {
				t.Errorf("%s: title %q, hint %q", tt.step, s.Title, s.Hint)
			}
			if !Failed(steps) {
				t.Error("Failed() = false")
			}
		})
	}
}

// Guardrail: the report never contains the password, whatever fails.
func TestReportHasNoSecrets(t *testing.T) {
	t.Parallel()
	for _, pw := range []string{testutil.Password, "wrong-password-7c2e"} {
		_, in := newInput(t)
		in.Config.Password = config.Secret(pw)
		var out bytes.Buffer
		Print(&out, Run(context.Background(), in))
		if strings.Contains(out.String(), pw) {
			t.Errorf("report contains the password:\n%s", out.String())
		}
	}
}

func TestRegistrationFound(t *testing.T) {
	t.Parallel()
	_, in := newInput(t)
	desktop := filepath.Join(in.ConfigDir, "Claude", "claude_desktop_config.json")
	if err := os.MkdirAll(filepath.Dir(desktop), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := `{"mcpServers": {"proton-mail": {"command": "C:\\Tools\\proton-mail-mcp\\proton-mail-mcp.exe"}}}`
	if err := os.WriteFile(desktop, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	if s := RegistrationStep(FindRegistrations(in.HomeDir, in.ConfigDir, in.LocalAppData), ""); s.Status != OK || !strings.Contains(s.Detail, "claude_desktop_config.json") {
		t.Errorf("registration = %+v", s)
	}
}

// Registered for Claude Code but not in an existing Claude Desktop config is
// a note, not ok: Desktop may read exactly that config (issue #42).
func TestRegistrationMissingInDesktop(t *testing.T) {
	t.Parallel()
	_, in := newInput(t)
	code := `{"mcpServers": {"proton-mail": {"command": "/opt/proton-mail-mcp"}}}`
	if err := os.WriteFile(filepath.Join(in.HomeDir, ".claude.json"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}
	desktop := filepath.Join(in.ConfigDir, "Claude", "claude_desktop_config.json")
	if err := os.MkdirAll(filepath.Dir(desktop), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(desktop, []byte(`{"preferences": {}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := RegistrationStep(FindRegistrations(in.HomeDir, in.ConfigDir, in.LocalAppData), "")
	if s.Status != Advice || !strings.Contains(s.Detail, "not in "+desktop) {
		t.Errorf("registration = %+v", s)
	}
}

// Two Claude Desktop config folders, and only one has the server: the app may
// read the other, so the check says so (issue #42). One that the owner left
// out of another app is only a choice.
func TestRegistrationInOneOfTwoDesktopFolders(t *testing.T) {
	t.Parallel()
	const code, a, b = "Claude Code", "Claude Desktop", "Claude Desktop (Microsoft Store)"
	found := func(client string) []Registration {
		return []Registration{{Client: client, Where: client + ".json", Command: "/opt/proton-mail-mcp"}}
	}
	const warning = "may read the one that lacks it"
	if s := RegistrationStep(Registrations{Found: found(a), Missing: []string{b}}, "/opt/proton-mail-mcp"); s.Status != Advice || !strings.Contains(s.Hint, warning) {
		t.Errorf("in one of two Desktop folders: %+v", s)
	}
	if s := RegistrationStep(Registrations{Found: found(code), Missing: []string{a}}, "/opt/proton-mail-mcp"); s.Status != Advice || strings.Contains(s.Hint, warning) {
		t.Errorf("in Claude Code, not in Desktop: %+v", s)
	}
}

// Where the window has no button for it, the hint doesn't name one, but says
// what to do by hand.
func TestRegistrationChangedByHand(t *testing.T) {
	t.Parallel()
	const exe = "/opt/proton-mail-mcp"
	reg := Registration{Client: "Claude Code", Where: "x.json", Command: "/elsewhere/proton-mail-mcp"}
	if s := RegistrationStep(Registrations{Found: []Registration{reg}}, exe); !strings.Contains(s.Hint, "Status page") {
		t.Errorf("%+v", s)
	}
	reg.ByHand = true
	if s := RegistrationStep(Registrations{Found: []Registration{reg}}, exe); strings.Contains(s.Hint, "Status page") || !strings.Contains(s.Hint, "by hand") || !strings.Contains(s.Hint, exe) {
		t.Errorf("%+v", s)
	}
}

// The check tells this copy from another, as the window does.
func TestRegistrationOfAnotherCopy(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	exe, link, other := filepath.Join(dir, "proton-mail-mcp"), filepath.Join(dir, "link"), filepath.Join(dir, "other-proton-mail-mcp")
	for _, f := range []string{exe, other} {
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(exe, link); err != nil {
		t.Fatal(err)
	}
	for command, want := range map[string]Status{exe: OK, link: OK, other: Advice} {
		s := RegistrationStep(Registrations{Found: []Registration{{Client: "Claude Code", Where: "x.json", Command: command}}}, exe)
		if s.Status != want || (want == Advice && (s.Title != "Claude starts another copy" || !strings.Contains(s.Detail, other))) {
			t.Errorf("%s: %+v", command, s)
		}
	}
}

func TestStartup(t *testing.T) {
	t.Parallel()
	b, in := newInput(t)
	if err := Startup(context.Background(), in.Config); err != nil {
		t.Errorf("good Bridge: %v", err)
	}
	bad := in.Config
	bad.IMAPPort = port(t, b.Addr())
	if err := Startup(context.Background(), bad); !errors.Is(err, ErrBridgeNotReady) || !strings.Contains(err.Error(), "not Proton Mail Bridge") {
		t.Errorf("not Bridge: %v", err)
	}
	bad = in.Config
	bad.CertFile = testutil.NewIMAPServer(t).CertFile(t)
	if err := Startup(context.Background(), bad); err == nil || !strings.Contains(err.Error(), "pinned") {
		t.Errorf("certificate changed: %v", err)
	}
}

// A failed check ends with the troubleshooting link; a passing one doesn't.
func TestPrintLinksHelpOnFailure(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	Print(&out, []Step{{Name: "login", Status: Fail, Detail: "refused", Hint: "run setup"}})
	if !strings.Contains(out.String(), "More help: https://github.com/dvalfrid/proton-mail-mcp/blob/main/docs/troubleshooting.md") {
		t.Errorf("no help link after a failure:\n%s", out.String())
	}
	out.Reset()
	Print(&out, []Step{{Name: "login", Status: OK, Detail: "fine"}})
	if strings.Contains(out.String(), "More help") {
		t.Errorf("help link after a pass:\n%s", out.String())
	}
}

// A changed certificate is offered setup as the plain fix only when the port
// belongs to Proton's signed Bridge; otherwise the warning comes first
// (issue #232). A wrong password is always offered it.
func TestSetUpAgainAsTheFix(t *testing.T) {
	t.Parallel()
	trusted := bridge.Owner{Path: filepath.Join("Proton AG", "Proton Mail Bridge", "bridge.exe"), Signed: true, Proton: true, ProtectedDir: true}
	updated := bridge.Owner{Path: filepath.Join("bridge-v3", "updates", "3.27.3", "bridge.exe"), Signed: true, Proton: true, UpdateDir: true}
	tests := []struct {
		name    string
		owner   bridge.Owner
		err     error
		suspect bool
	}{
		{"signed Bridge", trusted, nil, false},
		{"signed Bridge that has updated itself", updated, nil, false},
		{"another signer in the update folder", bridge.Owner{Path: updated.Path, Signed: true, UpdateDir: true}, nil, true},
		{"signed by Proton, but in another folder", bridge.Owner{Path: filepath.Join("Temp", "bridge.exe"), Signed: true, Proton: true}, nil, true},
		{"unsigned", bridge.Owner{Path: trusted.Path, ProtectedDir: true}, nil, true},
		{"unknown owner", bridge.Owner{}, errors.New("not on this system"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, in := newInput(t)
			in.PortOwner = func(int) (bridge.Owner, error) { return tt.owner, tt.err }
			good := in.Config.CertFile
			for _, pin := range []string{testutil.NewIMAPServer(t).CertFile(t), filepath.Join(t.TempDir(), "missing.pem")} {
				in.Config.CertFile = pin
				s := find(t, Run(context.Background(), in), "certificate")
				if s.Status != Fail || s.Suspect != tt.suspect || s.Fix == "" || strings.HasPrefix(s.Fix, "Another program may be posing") != tt.suspect {
					t.Errorf("certificate = %+v, want suspect %v", s, tt.suspect)
				}
			}
			in.Config.CertFile, in.Config.Password = good, "not-the-password"
			if s := find(t, Run(context.Background(), in), "login"); s.Fix == "" || s.Suspect {
				t.Errorf("login = %+v", s)
			}
		})
	}
}

// Proton's Bridge with a certificate of another kind than Bridge makes is
// not offered setup as the plain fix: the certificate counts too.
func TestCertificateNotLikeBridges(t *testing.T) {
	t.Parallel()
	_, in := newInput(t)
	in.PortOwner = func(int) (bridge.Owner, error) {
		return bridge.Owner{Path: "bridge.exe", Signed: true, Proton: true, ProtectedDir: true}, nil
	}
	other := &x509.Certificate{Subject: pkix.Name{CommonName: "127.0.0.1", Organization: []string{"Someone Else"}}}
	if s := certificateStep(in, other, "changed", "New", "Why."); !s.Suspect {
		t.Errorf("step = %+v", s)
	}
}

// Bridge 3.27.3 on Windows makes itself a new certificate with another name:
// it is still Bridge, but only when the program on the port is (issue #240).
func TestCertificateFromBridgeUpdate(t *testing.T) {
	t.Parallel()
	_, in := newInput(t)
	name := pkix.Name{CommonName: "Proton Mail Bridge", Organization: []string{"Proton AG"}, OrganizationalUnit: []string{"Proton Mail"}}
	served := &x509.Certificate{Subject: name, Issuer: name}
	for _, proton := range []bool{true, false} {
		in.PortOwner = func(int) (bridge.Owner, error) {
			return bridge.Owner{Path: filepath.Join("bridge-v3", "updates", "3.27.3", "bridge.exe"), Signed: true, Proton: proton, UpdateDir: true}, nil
		}
		s := certificateStep(in, served, "changed", "Bridge has a new certificate", "Why.")
		if s.Suspect == proton || (s.Title == "Bridge has a new certificate") != proton {
			t.Errorf("signed by Proton %v: step = %+v", proton, s)
		}
	}
}

// Set up before setup asked, or under an older policy: the check says how to
// answer, on every system (macOS and Linux have no window that asks).
func TestConsentUnanswered(t *testing.T) {
	t.Parallel()
	_, in := newInput(t)
	in.Config.ConsentUnanswered = true
	steps := Run(context.Background(), in)
	if s := find(t, steps, "access"); s.Status != Advice || !strings.Contains(s.Hint, "settings set consent yes") || Failed(steps) {
		t.Errorf("access = %+v, failed %v", s, Failed(steps))
	}
}

// Without consent the check says so, as advice: the connection isn't broken.
func TestAccessOff(t *testing.T) {
	t.Parallel()
	_, in := newInput(t)
	in.Config.AccessOff = true
	steps := Run(context.Background(), in)
	if s := find(t, steps, "access"); s.Status != Advice || s.Hint == "" || s.Help != help.NoConsent || Failed(steps) {
		t.Errorf("access = %+v, failed %v", s, Failed(steps))
	}
}
