package wizard

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

// focusEverything runs in the page: it answers the page's calls with
// invented data, gives the focus to everything that can have it on every
// page and setup step, and reports where the page itself, rather than its
// content, scrolled or could scroll.
const focusEverything = `
window.__pmcpReady = () => {};
window.__pmcp = (id, method) => {
  const settings = { setUp: true, locked: {}, maxChanges: 200, defaultMaxChanges: 200, labelColors: {}, colors: [{ name: 'blue', emoji: '🔵' }] };
  for (let i = 0; i < 12; i++) settings.labelColors['Label ' + i] = 'blue';
  const replies = {
    state: { platform: 'windows', mode: 'app', version: '1.0.0', user: 'alice@example.com', accent: {}, tools: [],
      consent: { answer: 'yes', date: '2026-12-31' }, consentText: ['Invented.'], clients: [{ name: 'Claude Desktop', registered: false }] },
    runCheck: { failed: false, steps: [{ name: 'login', title: 'Login', status: 'ok', detail: 'fine' }] },
    findBridge: { addr: '127.0.0.1:1143', answers: true, isBridge: true, ownerKnown: true, ownerPath: 'bridge.exe', verified: false },
    getSettings: settings, saveSettings: settings,
  };
  Promise.resolve().then(() => window.__pmcpDone(id, true, replies[method] ?? null));
  return Promise.resolve();
};
addEventListener('load', () => setTimeout(() => {
  const r = { focused: 0, switches: 0, moved: [] };
  const root = document.documentElement;
  const visit = where => {
    for (const el of document.querySelectorAll('button, input, select, a, summary, [tabindex]')) {
      el.focus();
      if (document.activeElement !== el) continue;
      r.focused++;
      if (el.getAttribute('role') === 'switch') r.switches++;
      if (root.scrollTop || document.body.scrollTop || root.scrollHeight > root.clientHeight) {
        r.moved.push(where + ': ' + (el.id || el.outerHTML.slice(0, 60)));
        root.scrollTop = document.body.scrollTop = 0;
      }
    }
  };
  try {
    for (const view of ['settings', 'status', 'about']) { show(view); visit(view); }
    S.state.mode = 'setup'; S.state.consent = { answer: 'no' };
    for (let step = 0; step < 5; step++) { go(step); visit('setup step ' + step); }
  } catch (e) { r.moved.push('error: ' + e.message); }
  window.chrome.webview.postMessage(JSON.stringify(r));
}, 0));`

// runPage runs the page in WebView2, in the program's own window, which stays
// hidden. script runs before the page's own; runPage returns what it posts.
func runPage(t *testing.T, script string) string {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// WebView2 needs COM on its thread. The program gets it on the main thread
	// from the webview2 package; a test runs on another.
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil {
		t.Fatal(err)
	}
	defer windows.CoUninitialize()
	// Not t.TempDir: WebView2 keeps its files open until this process ends,
	// so they can't be removed. One folder, used again each time.
	dir := filepath.Join(os.TempDir(), "proton-mail-mcp-page-test")

	w := &window{thread: windows.GetCurrentThreadId()}
	current = w
	defer func() { current = nil }()
	if err := w.create("page test", 1, background[false]); err != nil {
		t.Fatal(err)
	}
	defer func() { // so the test can run again in this process
		_, _, _ = user32.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("ProtonMailMCPSetup"))), 0)
	}()
	w.wv = edge.NewChromium()
	w.wv.DataPath = dir
	var got string
	w.wv.MessageCallback = func(m string) { got = m; w.close() }
	if !w.wv.Embed(w.hwnd) {
		w.close()
		if os.Getenv("CI") != "" {
			t.Fatal("WebView2 isn't available")
		}
		t.Skip("WebView2 isn't available")
	}
	w.wv.Resize()
	w.wv.Init(script)
	w.wv.NavigateToString(Page)
	timeout := time.AfterFunc(30*time.Second, func() { w.dispatch(w.close) })
	defer timeout.Stop()
	w.loop()
	return got
}

// Only the content scrolls, never the page: giving the focus to a switch far
// down on Settings once moved the menu out of the window (issue #236).
func TestFocusNeverMovesThePage(t *testing.T) {
	got := runPage(t, focusEverything)
	var r struct {
		Focused, Switches int
		Moved             []string
	}
	if err := json.Unmarshal([]byte(got), &r); err != nil {
		t.Fatalf("the page answered %q: %v", got, err)
	}
	if r.Focused < 40 || r.Switches != 3 {
		t.Errorf("focused %d elements and %d switches: the test doesn't reach the page's controls", r.Focused, r.Switches)
	}
	if len(r.Moved) > 0 {
		t.Errorf("the page itself scrolled or can scroll:\n%q", r.Moved)
	}
}
