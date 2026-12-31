package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/dvalfrid/proton-mail-mcp/internal/config"
	"github.com/dvalfrid/proton-mail-mcp/internal/testutil"
)

// TestBinaryOverStdio builds the real binary and drives it the way an MCP
// client does: over stdin/stdout, configured by a .env file, against an
// in-memory IMAP server. It catches anything that breaks the stdio protocol
// (a stray write to stdout) and checks configuration loading end to end.
func TestBinaryOverStdio(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	srv := testutil.NewIMAPServer(t)
	srv.AddMessage(t, "INBOX", "From: bob@example.org\nSubject: Hello\nDate: Mon, 02 Nov 2026 10:00:00 +0000\n\nHi.\n")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	dir := t.TempDir()
	bin := buildBinary(ctx, t, dir)

	envFile := filepath.Join(dir, "test.env")
	env := strings.Join([]string{
		"PROTON_BRIDGE_USER=" + testutil.User,
		"PROTON_BRIDGE_PASSWORD=" + testutil.Password,
		"PROTON_BRIDGE_IMAP_PORT=" + strconv.Itoa(srv.Port),
		"PROTON_BRIDGE_CERT=" + srv.CertFile(t),
	}, "\n")
	if err := os.WriteFile(envFile, []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}

	configDir := t.TempDir()
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = append(cleanEnv(), "PROTON_MCP_ENV_FILE="+envFile, "PROTON_MCP_CONFIG_DIR="+configDir) // never the developer's own setup
	// The process writes stderr from another goroutine while the test reads
	// it: the buffer must be synchronised.
	stderr := &syncBuffer{}
	cmd.Stderr = stderr

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "test"}, nil)
	cs, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("connect: %v\nstderr:\n%s", err, stderr.String())
	}
	defer func() { _ = cs.Close() }() // stops the process

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_messages", Arguments: map[string]any{"folder": "INBOX"}})
	if err != nil {
		t.Fatalf("call: %v\nstderr:\n%s", err, stderr.String())
	}
	if res.IsError {
		t.Fatalf("tool error: %+v\nstderr:\n%s", res.Content, stderr.String())
	}
	tc, ok := res.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(tc.Text, "Hello") {
		t.Fatalf("result = %+v", res.Content)
	}

	// The owner withdraws the consent while Claude runs the server: the next
	// call is refused (issue #234).
	if err := config.WriteSettings(config.SettingsFile(configDir), config.Settings{Consent: config.NewConsent(false)}); err != nil {
		t.Fatal(err)
	}
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_messages", Arguments: map[string]any{"folder": "INBOX"}})
	if err != nil || !res.IsError || strings.Contains(res.Content[0].(*mcp.TextContent).Text, "Hello") {
		t.Fatalf("after withdrawing: %+v, %v", res, err)
	}
	if strings.Contains(stderr.String(), testutil.Password) {
		t.Fatal("the password appears in the server's log output")
	}
}

// TestCheckTellsThisCopyFromAnother runs `proton-mail-mcp check` in the real
// binary, with invented Claude configs: it says when Claude starts another
// copy than the one that runs (issue #243).
func TestCheckTellsThisCopyFromAnother(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	br := testutil.NewBridge(t)
	dir, home := t.TempDir(), t.TempDir()
	bin := buildBinary(ctx, t, dir)
	env := append(cleanEnv(), "PROTON_MCP_ENV_FILE="+filepath.Join(dir, "none.env"), "PROTON_MCP_CONFIG_DIR="+dir,
		"PROTON_BRIDGE_USER="+testutil.User, "PROTON_BRIDGE_PASSWORD="+testutil.Password, "PROTON_BRIDGE_CERT="+br.CertFile(t),
		"PROTON_BRIDGE_IMAP_PORT="+portOf(t, br.IMAPAddr), "PROTON_BRIDGE_SMTP_PORT="+portOf(t, br.SMTPAddr),
		// Every folder the Claude configs are looked for in, on each system.
		"HOME="+home, "USERPROFILE="+home, "APPDATA="+home, "LOCALAPPDATA="+home, "XDG_CONFIG_HOME="+home)
	for command, another := range map[string]bool{bin: false, filepath.Join(home, "elsewhere", "proton-mail-mcp"): true} {
		data, err := json.Marshal(map[string]any{"mcpServers": map[string]any{"proton-mail": map[string]any{"command": command}}})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, ".claude.json"), data, 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, bin, "check")
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "registered in Claude") {
			t.Fatalf("check: %v\n%s", err, out)
		}
		if strings.Contains(string(out), "not this copy") != another {
			t.Errorf("Claude starts %s, the check in %s says:\n%s", command, bin, out)
		}
	}
}

// buildBinary builds the server in dir and returns its path.
func buildBinary(ctx context.Context, t *testing.T, dir string) string {
	t.Helper()
	bin := filepath.Join(dir, "proton-mail-mcp")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.CommandContext(ctx, "go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return bin
}

func portOf(t *testing.T, addr string) string {
	t.Helper()
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	return port
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// cleanEnv is the test's environment without PROTON_* variables, so a
// developer's own settings cannot leak into (or satisfy) the test.
func cleanEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "PROTON_") {
			out = append(out, kv)
		}
	}
	return out
}
