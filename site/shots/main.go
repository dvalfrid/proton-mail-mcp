//go:build ignore

// shots shows the window's real page (internal/wizard/page.html) at one
// setup step or one app page, with invented data (alice@example.com)
// instead of a real backend, in a window titled "pmcp-shot", for
// site/shots/shots.ps1 to capture. Windows only (WebView2). Usage:
//
//	go run site/shots/main.go <step 0-4 | status | settings | about> <light|dark>
//
// and, to review the page in states the website doesn't show:
//
//	<claude-yes | done-no | status-ask | status-off | status-not-added | status-one-app | status-down | status-smtp | status-cert |
//	 status-suspect | status-login | settings-ask | settings-off | settings-withdraw> <light|dark>
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	webview2 "github.com/jchv/go-webview2"

	"github.com/dvalfrid/proton-mail-mcp/internal/setup"
	"github.com/dvalfrid/proton-mail-mcp/internal/wizard"
)

// Twice the window's 780x720, for sharp images on high-density screens.
const zoom, width, height = 2, 780, 720

// mock answers the page's calls with invented data.
const mock = `
const consent = window.__case === 'settings-off' || window.__case === 'status-off' ? { answer: 'no', date: '2026-12-31' }
  : /-ask$/.test(window.__case) || !window.__app ? { answer: window.__app ? 'ask' : 'no' } : { answer: 'yes', date: '2026-12-31' };
const base = [{ name: 'settings', title: 'Settings', status: 'ok', detail: 'config.json and the saved password' },
  { name: 'bridge', title: 'Proton Mail Bridge', status: 'ok', detail: '127.0.0.1:1143 answers' }];
const failing = {
  'status-down': { name: 'Bridge reachable', title: "Proton Mail Bridge isn't answering", status: 'fail', help: 'bridge-not-running', detail: 'nothing answers on 127.0.0.1:1143',
    hint: 'start Proton Mail Bridge and sign in, then check again. If it is already running, it may use another port than 1143: the help shows what to do' },
  'status-smtp': { name: 'SMTP', title: "Sending through Bridge doesn't work", status: 'fail', help: 'smtp-not-reachable', detail: 'SMTP on 127.0.0.1:1025: connection refused',
    hint: 'compare the port with the SMTP port Bridge shows (your account → Mailbox details). The help shows how to change it. Only sending needs it: reading and drafts still work' },
  'status-cert': { name: 'certificate', title: 'Bridge has a new certificate', status: 'fail', help: 'certificate-does-not-match',
    detail: 'Bridge presents 5C:1E:9A:04, but 0B:D8:6F:12 is pinned; the port belongs to C:\\Program Files\\Proton AG\\Proton Mail Bridge\\bridge.exe (signed by Proton AG, in Program Files)',
    fix: "This happens when Bridge has been updated, reset or reinstalled. Set up again to approve Bridge's certificate." },
  'status-suspect': { name: 'certificate', title: 'This may not be Proton Mail Bridge', status: 'fail', help: 'certificate-does-not-match', suspect: true,
    detail: 'Bridge presents 5C:1E:9A:04, but 0B:D8:6F:12 is pinned; the port belongs to C:\\Users\\alice\\Downloads\\bridge.exe (signed, but not by Proton AG, outside Program Files)',
    fix: "Another program may be posing as Proton Mail Bridge. This check couldn't confirm that it is Bridge, so don't type your Bridge password until you know. If you have just updated, reset or reinstalled Bridge yourself, you can set up again." },
  'status-login': { name: 'login', title: "Bridge didn't accept the sign-in", status: 'fail', help: 'login-failed', detail: 'login refused by Proton Mail Bridge for alice@example.com',
    fix: "Bridge didn't accept the saved password, usually because it changed when Bridge was reset. Set up again with the password Bridge shows now: open your account in Bridge and choose Mailbox details." },
}[window.__case];
window.__pmcp = (id, method, args) => {
  const reply = v => setTimeout(() => window.__pmcpDone(id, true, v), 0);
  switch (method) {
    case 'state': reply(window.__app ? { platform: 'windows', mode: 'app', version: window.__version, user: 'alice@example.com', savedPassword: true,
      store: 'Windows Credential Manager', canVerifyOwner: true, accent: {}, consent, consentText: window.__consentText,
      exe: 'C:\\Users\\alice\\AppData\\Local\\Programs\\proton-mail-mcp\\proton-mail-mcp.exe',
      clients: [{ name: 'Claude Desktop', registered: consent.answer !== 'no' && !/-not-added$|-one-app$/.test(window.__case) }, { name: 'Claude Code', registered: consent.answer !== 'no' && !/-not-added$/.test(window.__case) }], tools: [] }
      : { platform: 'windows', version: window.__version, user: 'alice@example.com', savedPassword: false,
      store: 'Windows Credential Manager', canVerifyOwner: true, accent: {}, consent, consentText: window.__consentText,
      exe: 'C:\\Program Files\\proton-mail-mcp\\proton-mail-mcp.exe',
      clients: [{ name: 'Claude Desktop', registered: false }, { name: 'Claude Code', registered: false }] }); break;
    case 'runCheck': reply(failing ? { failed: true, steps: [...(window.__case === 'status-down' ? base.slice(0, 1) : base), failing] } : { failed: false, steps: [
      { name: 'settings', title: 'Settings', status: 'ok', detail: 'config.json and the saved password' },
      { name: 'bridge', title: 'Proton Mail Bridge', status: 'ok', detail: '127.0.0.1:1143 answers' },
      { name: 'cert', title: 'Certificate', status: 'ok', detail: 'matches the pinned one' },
      { name: 'login', title: 'Sign-in', status: 'ok', detail: 'alice@example.com' },
      { name: 'smtp', title: 'Sending', status: 'ok', detail: '127.0.0.1:1025 answers' }] }); break;
    case 'getSettings': case 'saveSettings': reply({ setUp: true, allowRemoteImages: false, attachmentDir: '',
      defaultAttachmentDir: 'C:\\Users\\alice\\Downloads\\Proton Mail MCP', outboxDir: '',
      defaultOutboxDir: 'C:\\Users\\alice\\Documents\\Proton Mail MCP outbox', maxChanges: 200, defaultMaxChanges: 200, allowSend: true, locked: {},
      labelColors: { Work: 'blue', Family: 'green', Receipts: 'yellow' },
      colors: [['red', '🔴'], ['orange', '🟠'], ['yellow', '🟡'], ['green', '🟢'], ['blue', '🔵'], ['purple', '🟣'], ['brown', '🟤'], ['black', '⚫'], ['white', '⚪']].map(([name, emoji]) => ({ name, emoji })) }); break;
    case 'checkUpdate': reply({ running: window.__version, latest: window.__version, update_available: false, message: 'You have the latest version (' + window.__version + ').' }); break;
    case 'findBridge': reply({ addr: '127.0.0.1:1143', answers: true, isBridge: true, installed: true,
      fingerprint: '5C:1E:9A:04:7D:B2:63:F0:8A:21:CE:47:93:0B:D8:6F:12:A5:3E:C9:70:4D:E1:88:2B:96:F4:0C:57:A3:1D:6E',
      looksLikeBridge: true, ownerKnown: true, verified: window.__case !== 'bridge-updated', updated: window.__case === 'bridge-updated',
      ownerPath: window.__case === 'bridge-updated' ? 'C:\\Users\\alice\\AppData\\Roaming\\protonmail\\bridge-v3\\updates\\3.27.3\\bridge.exe' : 'C:\\Program Files\\Proton AG\\Proton Mail Bridge\\bridge.exe' }); break;
    default: reply(null);
  }
  return Promise.resolve();
};`

// released is the latest stable version, as release-please records it, so the
// screenshots show the release they were taken for.
func released() string {
	data, err := os.ReadFile(".release-please-manifest.json")
	if err != nil {
		log.Fatal("run from the repository root: ", err)
	}
	var manifest map[string]string
	if err := json.Unmarshal(data, &manifest); err != nil || manifest["."] == "" {
		log.Fatal("no version in .release-please-manifest.json: ", err)
	}
	return manifest["."]
}

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: go run site/shots/main.go <step 0-4 | status | settings | about> <light|dark>")
	}
	arg := os.Args[1]
	page, _, _ := strings.Cut(arg, "-")
	step, err := strconv.Atoi(page)
	switch arg {
	case "bridge-updated":
		step, err = 1, nil
	case "claude-yes":
		step, err = 3, nil
	case "done-no":
		step, err = 4, nil
	}
	app := page == "status" || page == "settings" || page == "about"
	if !app && (err != nil || step < 0 || step > 4) {
		log.Fatal("give a step 0 to 4, or status, settings or about")
	}
	mode := os.Args[2]

	w := webview2.NewWithOptions(webview2.WebViewOptions{WindowOptions: webview2.WindowOptions{Title: "pmcp-shot", Center: true}})
	if w == nil {
		log.Fatal("WebView2 is not available")
	}
	defer w.Destroy()
	w.SetSize(width*zoom, height*zoom, webview2.HintFixed)
	if app {
		w.Init("window.__app = true;")
	}
	text, err := json.Marshal(setup.ConsentText)
	if err != nil {
		log.Fatal(err)
	}
	w.Init(fmt.Sprintf("window.__case = %q; window.__consentText = %s;", arg, text))
	w.Init(fmt.Sprintf("window.__version = %q;", released()))
	w.Init(mock)
	// After the page has loaded its state: the mode, the zoom, and the step.
	w.Init(fmt.Sprintf(`addEventListener('load', () => setTimeout(() => {
  document.documentElement.style.zoom = '%d';
  document.querySelector('.window').style.height = '%dpx';
  const mode = () => { document.body.className = 'win %s'; };
  mode(); theme = mode;
  const step = %d, view = '%s';
  S.user = 'alice@example.com';
  if (view) { setTimeout(() => { show(view); if (view === 'about') checkUpdate(); if (window.__case === 'settings-withdraw') document.querySelector('#withdraw').click(); }, 600); }
  else if (step === 3) { S.step = 3; if (window.__case === 'claude-yes') { S.agree = true; S.pick['Claude Desktop'] = true; } render(); }
  else if (step === 4) { S.step = 4; if (window.__case === 'done-no') notNow(); else { S.registered = [{ name: 'Claude Desktop', ok: true }, { name: 'Claude Code', ok: true }]; render(); } }
  else { go(step); }
  if (step === 2) setTimeout(() => { document.querySelector('#pass').value = 'bridge-password'; document.activeElement?.blur(); render(); }, 50);
}, 300));`, zoom, height, mode, step, map[bool]string{true: page}[app]))
	w.SetHtml(wizard.Page)
	w.Run()
}
