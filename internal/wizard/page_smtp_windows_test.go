package wizard

import (
	"encoding/json"
	"testing"
)

const smtpFails = `
window.__pmcpReady = () => {};
window.__pmcp = (id, method) => { Promise.resolve().then(() => window.__pmcpDone(id, true, method === 'state' ? { mode: 'setup', platform: 'windows', clients: [] } : null)); return Promise.resolve(); };
addEventListener('load', () => setTimeout(() => {
  const says = (answer, registered, name = 'SMTP') => {
    S.state = { mode: 'app', platform: 'windows', consent: { answer }, consentText: [], clients: [{ name: 'Claude Code', registered }] };
    S.status = { failed: true, steps: [{ name, title: 'Failed', status: 'fail', detail: 'x' }] };
    show('status');
    return $('.hero .sub').textContent;
  };
  window.chrome.webview.postMessage(JSON.stringify([says('yes', true), says('ask', true), says('no', true), says('yes', false), says('yes', true, 'login')]));
}, 0));`

// When only sending fails, Status says that Claude can read the mail, but
// only where Claude has access: not without the owner's yes, and not when no
// Claude app has the program.
func TestStatusWhenOnlySendingFails(t *testing.T) {
	const reads, bridgeOnly = "Claude can read your mail and write drafts, but not send.", "Bridge works for reading mail, but not for sending."
	want := []string{reads, reads, bridgeOnly, bridgeOnly, "Claude can't reach your mailbox until this works."}
	var got []string
	if raw := runPage(t, smtpFails); json.Unmarshal([]byte(raw), &got) != nil || len(got) != len(want) {
		t.Fatalf("the page answered %q", raw)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("state %d says %q, want %q", i, got[i], want[i])
		}
	}
}
