package wizard

import (
	"encoding/json"
	"strings"
	"testing"
)

// statusStates opens the window's page with invented data, once for each
// combination of Claude apps and answer, and reports what it shows.
const statusStates = `
window.__pmcpReady = () => {};
let state, registered = [];
const app = (name, registered, other) => ({ name, registered: !!registered, other });
window.__pmcp = (id, method, args) => {
  let r = null;
  if (method === 'state') r = state;
  if (method === 'runCheck') r = { failed: false, steps: [{ name: 'login', title: 'Login', status: 'ok', detail: 'fine' }, { name: 'port owner', title: 'Port', status: 'advice', detail: 'a note' }] };
  if (method === 'getSettings') r = { setUp: true, locked: {}, maxChanges: 200, labelColors: {}, colors: [] };
  if (method === 'register') {
    registered.push(...args.names);
    state = { ...state, clients: state.clients.map(c => args.names.includes(c.name) ? app(c.name, true) : c) };
    r = args.names.map(name => ({ name, ok: true }));
  }
  Promise.resolve().then(() => window.__pmcpDone(id, true, r));
  return Promise.resolve();
};
const base = { platform: 'windows', mode: 'app', version: '1.0.0', user: 'alice@example.com', accent: {}, tools: [], consentText: ['Invented.'], consent: { answer: 'yes', date: '2026-12-31' } };
state = { ...base, clients: [] };
const settled = () => new Promise(r => setTimeout(r, 30));
addEventListener('load', async () => {
  const out = {};
  // As when the window opens: S.view is not chosen yet.
  const open = async (clients, answer = 'yes') => {
    state = { ...base, clients, consent: { answer, date: '2026-12-31' } };
    S.state = { ...state }; S.view = null; S.step = 0; S.fromApp = false; registered = [];
    await runStatus(); await settled();
  };
  const see = () => ({ view: S.state.mode === 'setup' ? 'step ' + S.step : S.view, title: $('.htitle')?.textContent || '', text: $('#content').innerText,
    focus: document.activeElement.id, add: document.querySelectorAll('[data-add]').length, warnings: document.querySelectorAll('#content .warnc').length, registered: [...registered] });
  try {
    await settled();
    await open([app('Claude Code'), app('Claude Desktop')]); out.none = see();
    $('#add-claude').click(); await settled(); out.step = see();
    $('#cancel').click(); await settled(); out.notNow = see();
    await open([app('Claude Code', true), app('Claude Desktop')]); out.opensOn = S.view; show('status'); out.one = see();
    $('[data-add]').click(); await settled(); out.added = see();
    await open([app('Claude Code', true), app('Claude Desktop')], 'ask'); show('status'); $('[data-add]').click(); await settled(); out.ask = see();
    await open([app('Claude Code'), app('Claude Desktop')], 'no'); show('status'); out.no = see();
    await open([app('Claude Code', false, 'C:\\other.exe')]); out.other = see();
    await open([]); out.noApps = see();
  } catch (e) { out.error = String(e.stack || e); }
  window.chrome.webview.postMessage(JSON.stringify(out));
});`

// Status never says that everything works when no Claude app has the
// program, and leads to adding it (issue #243).
func TestStatusWhenNotInClaude(t *testing.T) {
	type seen struct {
		View, Title, Text, Focus string
		Add, Warnings            int
		Registered               []string
	}
	var r struct {
		None, Step, NotNow, One, Added, Ask, No, Other, NoApps seen
		OpensOn, Error                                         string
	}
	got := runPage(t, statusStates)
	if err := json.Unmarshal([]byte(got), &r); err != nil || r.Error != "" {
		t.Fatalf("the page answered %q: %v", got, err)
	}
	check := func(what string, ok bool, s seen) {
		if !ok {
			t.Errorf("%s: %+v", what, s)
		}
	}
	const notYet, works = "Not added to Claude yet", "Everything works"
	check("in no app: opens on Status, says so and leads to adding it",
		r.None.View == "status" && r.None.Title == notYet && r.None.Focus == "add-claude" && !strings.Contains(r.None.Text, works), r.None)
	check("a note isn't a passed check", strings.Contains(r.None.Text, "1 check passed, 1 note"), r.None)
	check("the button goes straight to the Claude step, with the saved yes",
		r.Step.View == "step 3" && strings.Contains(r.Step.Text, "You agreed on") && len(r.Step.Registered) == 0, r.Step)
	check("Not now goes back to Status", r.NotNow.View == "status" && r.NotNow.Title == notYet, r.NotNow)
	if r.OpensOn != "settings" {
		t.Errorf("in one app: opens on %q", r.OpensOn)
	}
	check("in one app: works, and the other can be added without a warning",
		r.One.Title == works && r.One.Add == 1 && r.One.Warnings == 0, r.One)
	check("Add adds only that app",
		len(r.Added.Registered) == 1 && r.Added.Registered[0] == "Claude Desktop" && r.Added.Add == 0 && strings.Contains(r.Added.Text, "Restart Claude Desktop"), r.Added)
	check("without an answer, Add asks first",
		r.Ask.View == "step 3" && len(r.Ask.Registered) == 0 && strings.Contains(r.Ask.Text, "Where your mail goes"), r.Ask)
	check("after a no, nothing offers to add it", r.No.Title == "Claude has no access" && r.No.Add == 0, r.No)
	check("another copy", r.Other.Title == "Claude starts another copy" && r.Other.Add == 1, r.Other)
	check("no Claude app", r.NoApps.Title == notYet && strings.Contains(r.NoApps.Text, "How to add it"), r.NoApps)
}
