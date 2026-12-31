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
let state, checked = null, registered = [], steps = [], failAdd = '', during;
const app = (name, registered, other) => ({ name, registered: !!registered, other });
// The steps the check makes from the answer and the Claude apps.
const claudeSteps = () => [
  ...(state.consent.answer === 'no' ? [{ name: 'access', title: 'Access for Claude', status: 'advice', detail: 'withdrawn' }] : []),
  (checked || state.clients).some(c => c.registered) ? { name: 'registered in Claude', title: 'Added to Claude', status: 'ok', detail: 'x' }
    : { name: 'registered in Claude', title: 'Not added to Claude', status: 'advice', detail: 'x' }];
const details = () => { const was = S.detailsOpen, id = document.activeElement.id; S.detailsOpen = true; renderApp(); const t = $('.details').innerText; S.detailsOpen = was; renderApp(); if (id) focusOn('#' + id); return t; };
window.__pmcp = (id, method, args) => {
  let r = null;
  if (method === 'state') r = state;
  if (method === 'runCheck') r = { failed: steps.length > 0, clients: checked || state.clients, steps: [...steps, ...claudeSteps(), { name: 'login', title: 'Login', status: 'ok', detail: 'fine' }, { name: 'port owner', title: 'Port', status: 'advice', detail: 'a note' }] };
  if (method === 'getSettings') r = { setUp: true, locked: {}, maxChanges: 200, labelColors: {}, colors: [] };
  if (method === 'setConsent') {
    state = { ...state, consent: { answer: args.agree ? 'yes' : 'no', date: '2026-12-31' }, clients: state.clients.map(c => app(c.name)) };
    r = { state, removed: ['Claude Code'] };
  }
  if (method === 'register') during = see();
  if (method === 'register' && failAdd) r = args.names.map(name => ({ name, ok: false, error: failAdd }));
  else if (method === 'register') {
    registered.push(...args.names);
    state = { ...state, clients: state.clients.map(c => args.names.includes(c.name) ? app(c.name, true) : c) };
    r = args.names.map(name => ({ name, ok: true }));
  }
  Promise.resolve().then(() => window.__pmcpDone(id, true, r));
  return Promise.resolve();
};
const base = { exe: 'C:\\this.exe', platform: 'windows', mode: 'app', version: '1.0.0', user: 'alice@example.com', accent: {}, tools: [], consentText: ['Invented.'], consent: { answer: 'yes', date: '2026-12-31' } };
state = { ...base, clients: [] };
const see = () => ({ view: S.state.mode === 'setup' ? 'step ' + S.step : S.view, title: $('.htitle')?.textContent || '', text: $('#content').innerText, mark: $('.mark')?.getAttribute('aria-label') || '',
  focus: document.activeElement.id || document.activeElement.getAttribute('aria-label') || '', details: S.state.mode === 'app' && S.view === 'status' && S.status && !S.checking ? details() : '', add: document.querySelectorAll('[data-add]').length, warnings: document.querySelectorAll('#content .warnc').length, registered: [...registered] });
// Not setTimeout: a hidden window's timers run once a second.
const tick = () => new Promise(r => { const c = new MessageChannel(); c.port1.onmessage = r; c.port2.postMessage(0); });
const settled = async () => { for (let i = 0; i < 20; i++) await tick(); };
addEventListener('load', async () => {
  const out = {};
  // As when the window opens: S.view is not chosen yet.
  const open = async (clients, answer = 'yes') => {
    state = { ...base, clients, consent: { answer, date: '2026-12-31' } };
    S.state = { ...state }; S.view = null; S.step = 0; S.fromApp = false; registered = [];
    await runStatus(); await settled();
  };
  try {
    await settled();
    await open([app('Claude Code'), app('Claude Desktop')]); out.none = see();
    $('#add-claude').click(); await settled(); out.step = see();
    $('#cancel').click(); await settled(); out.notNow = see();
    await open([app('Claude Code', true), app('Claude Desktop')]); out.opensOn = S.view; show('status'); out.one = see();
    S.detailsOpen = undefined; await open([app('Claude Code'), app('Claude Desktop')]); $('[data-add]').click(); await settled(); out.first = see();
    await open([app('Claude Code', true), app('Claude Desktop')]); show('status'); $('[data-add]').click(); await settled(); out.added = see(); out.during = during;
    failAdd = 'the config is locked'; await open([app('Claude Code'), app('Claude Desktop')]); document.querySelectorAll('[data-add]')[1].click(); await settled(); out.failed = see(); failAdd = '';
    const smtp = { name: 'SMTP', title: 'Sending fails', status: 'fail', detail: 'x' };
    steps = [smtp]; await open([app('Claude Code')]); out.smtp = see();
    steps = [smtp, { ...smtp, name: 'login' }]; await open([app('Claude Code')]); out.login = see(); steps = [];
    await open([app('Claude Code', true)]); await setConsent(false); out.markAfter = $('.mark')?.getAttribute('aria-label'); show('status'); out.withdrawn = see(); await setConsent(true); show('status'); out.agreed = see();
    await open([app('Claude Code')]); checked = [app('Claude Code', true)]; $('#content'); await runStatus(); out.outside = see(); checked = null;
    await open([app('Claude Code', true), app('Claude Desktop')], 'ask'); show('status'); $('[data-add]').click(); await settled(); out.ask = see();
    await open([app('Claude Code'), app('Claude Desktop')], 'no'); show('status'); out.no = see();
    await open([app('Claude Code', false, 'C:\\other.exe')]); out.other = see();
    await open([]); out.noApps = see(); $('#add-claude').click(); await settled(); S.addOnly = false; notNow(); await settled(); out.noAppsEnd = see();
    await open([{ ...app('Claude Code', false, 'C:\\other.exe'), manual: true }]); out.manual = see(); $('#add-claude').click(); await settled(); out.manualStep = see();
  } catch (e) { out.error = String(e.stack || e); }
  window.chrome.webview.postMessage(JSON.stringify(out));
});`

// Status never says that everything works when no Claude app has the
// program, and leads to adding it (issue #243).
func TestStatusWhenNotInClaude(t *testing.T) {
	type seen struct {
		View, Title, Text, Focus, Mark, Details string
		Add, Warnings                           int
		Registered                              []string
	}
	var r struct {
		None, Step, NotNow, One, Added, During, Failed, SMTP, Login, Withdrawn, Ask, No, Other, NoApps, NoAppsEnd, Manual, ManualStep, First, Agreed, Outside seen
		OpensOn, MarkAfter, Error                                                                                                                             string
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
	const isIn, notIn = "Added to Claude", "Not added to Claude"
	check("right after Add, the details agree with the heading", r.First.Title == works && strings.Contains(r.First.Details, isIn) && !strings.Contains(r.First.Details, notIn), r.First)
	check("right after withdrawing too", strings.Contains(r.Withdrawn.Details, notIn) && strings.Contains(r.Withdrawn.Details, "Access for Claude"), r.Withdrawn)
	check("and after agreeing again", r.Agreed.Title == notYet && strings.Contains(r.Agreed.Details, notIn) && !strings.Contains(r.Agreed.Details, "Access for Claude"), r.Agreed)
	if r.MarkAfter != "works" {
		t.Errorf("on Settings, the mark in the menu says %q after withdrawing", r.MarkAfter)
	}
	check("added outside the window: Check again sees it", r.Outside.Title == works && strings.Contains(r.Outside.Text, "Connected"), r.Outside)
	check("in no app: opens on Status, says so and leads to adding it",
		r.None.View == "status" && r.None.Title == notYet && r.None.Focus == "add-claude" && !strings.Contains(r.None.Text, works), r.None)
	check("a note isn't a passed check", strings.Contains(r.None.Text, "1 check passed, 2 notes"), r.None)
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
	check("while adding, it says so and keeps the focus", strings.Contains(r.During.Text, "Adding…") && r.During.Focus == "adding", r.During)
	check("then the focus is on what it says", r.Added.Focus == "add-note", r.Added)
	check("when adding fails, it says why and the button can be tried again",
		strings.Contains(r.Failed.Text, "the config is locked") && r.Failed.Focus == "Add to Claude Desktop" && r.Failed.Title == notYet, r.Failed)
	check("only sending fails: it can still be added", r.SMTP.Title == "Sending fails" && r.SMTP.Add == 1, r.SMTP)
	check("signing in fails too: nothing to add yet", r.Login.Add == 0, r.Login)
	check("after withdrawing", r.Withdrawn.Title == "Claude has no access" && r.Withdrawn.Add == 0 && !strings.Contains(r.Withdrawn.Text, works), r.Withdrawn)
	check("without an answer, Add asks first",
		r.Ask.View == "step 3" && len(r.Ask.Registered) == 0 && strings.Contains(r.Ask.Text, "Where your mail goes"), r.Ask)
	check("after a no, nothing offers to add it", r.No.Title == "Claude has no access" && r.No.Add == 0, r.No)
	check("another copy", r.Other.Title == "Claude starts another copy" && r.Other.Add == 1 && r.Other.Mark == "Claude starts another copy", r.Other)
	check("no Claude app", r.NoApps.Title == notYet && strings.Contains(r.NoApps.Text, "How to add it"), r.NoApps)
	check("no Claude app: the last step names the button Status has", strings.Contains(r.NoAppsEnd.Text, "choose How to add it"), r.NoAppsEnd)
	check("an app this window can't change", r.Manual.Title == "Claude starts another copy" && r.Manual.Add == 0 && strings.Contains(r.Manual.Text, "How to change it"), r.Manual)
	check("then how to change it by hand, with this program's path", strings.Contains(r.ManualStep.Text, "Connecting to Claude") && strings.Contains(r.ManualStep.Text, "C:\\this.exe") && !strings.Contains(r.ManualStep.Text, "Choose where"), r.ManualStep)
}
