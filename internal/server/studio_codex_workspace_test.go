package server

import (
	"os/exec"
	"testing"
)

func TestStudioCodexWorkspace(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is required to exercise the Studio script")
	}
	const script = `
const fs = require('fs'), vm = require('vm'), assert = require('assert').strict;
const html = fs.readFileSync(process.argv[1], 'utf8');
const source = html.match(/<script>([\s\S]*?)<\/script>/)[1].replace(/\binit\(\);\s*$/, '');
const elements = {}, calls = [], messages = [];
const el = (key) => elements[key] ||= {
  listeners: {}, dataset: {}, classList: { add() {}, remove() {}, toggle() {} },
  addEventListener(k, f) { this.listeners[k] = f; },
  removeEventListener(k) { delete this.listeners[k]; },
  setAttribute() {}, removeAttribute() {}, remove() {}, after() {},
  focus() { doc.activeElement = this; },
  setCustomValidity(s) { this.error = s; }, reportValidity() { return !this.error; },
  querySelectorAll: () => [],
};
const doc = { querySelector: el, querySelectorAll: () => [], createElement: () => el(Symbol()), addEventListener() {}, removeEventListener() {} };
const member = { email: 'user@example.test', authMode: 'codex', planType: 'Team', status: 'connected' };
const a = { ...member, id: 'chatgpt-codex-local-A', workspaceLabel: 'A<"&>', workspaceName: 'Ignored', workspaceTag: '5F1A03' };
const b = { ...member, id: 'chatgpt-codex-local-B', workspaceName: 'Beta', workspaceTag: '5F1A04' };
const legacy = { ...member, id: 'legacy', workspaceTag: '123456', workspaceMissing: true };
const opaque = { ...legacy, id: 'opaque', workspaceMemberMissing: true };
const rows = [a, b, legacy, opaque];
const button = (selector, row) => el(selector + ':' + row.id);
el('#chatgpt-accounts').querySelectorAll = selector => rows.map(row => {
  const btn = button(selector, row);
  btn.dataset.id = row.id;
  return btn;
});
let conflict = false, status;
const sidecar = { fetch: async (path, opts) => {
  calls.push([path, opts.method, opts.body && JSON.parse(opts.body)]);
  let data = { ok: true }, code = 200;
  if (path === '/api/chatgpt/signin') {
    if (conflict) { code = 409; data = { conflict: true, status }; }
    else data.status = { startedAt: 'ours' };
  } else if (path === '/api/chatgpt/signin/status') data.status = status;
  else if (path === '/api/chatgpt/models') data.models = [{ id: 'b-only' }];
  else if (path === '/api/chatgpt/import-codex') data.account = status.account;
  return { status: code, ok: code === 200, json: async () => data };
} };
const ctx = { document: doc, window: { sidecar }, setInterval() {}, setTimeout: f => f(),
  requestAnimationFrame() {}, MutationObserver: class { observe() {} } };
vm.runInNewContext(source + '\nglobalThis.test = { state, I18N, t, isConfirmOpen, chatGPTAccountName };', ctx);
const { state, I18N, t, isConfirmOpen, chatGPTAccountName } = ctx.test;
for (const fn of ['renderHeaderAndAlerts', 'loadAll', 'syncTheme', 'bindTablistKeys']) ctx[fn] = () => {};
ctx.toast = (text, type) => messages.push([text, type]);
ctx.init();
state.overview = { chatgptAccounts: rows };
state.config = { providers: [{ id: 'sub', auth: 'chatgpt-oauth', accountId: b.id, models: [] }] };
state.openSettings.sub = true;
const nameA = 'A&lt;&quot;&amp;&gt; · user@example.test · Team · #5F1A03';
const nameB = 'Beta · user@example.test · Team · #5F1A04';
for (const lang of ['en', 'zh', 'vi']) {
  state.lang = lang;
  ctx.renderChatGPTAccounts();
  ctx.renderProviders();
  const accounts = el('#chatgpt-accounts').innerHTML, providers = el('#providers-list').innerHTML;
  const usage = ctx.renderChatGPTQuotaSection('sub');
  for (const text of [accounts, usage]) {
    assert.ok(text.includes('A&lt;&quot;&amp;&gt;</span>'));
    assert.ok(text.includes('user@example.test · Team · #5F1A03'));
    assert.ok(text.includes('Beta</span>'));
    assert.ok(text.includes('user@example.test · Team · #5F1A04'));
    assert.ok(!text.includes(a.workspaceLabel) && !text.includes(a.workspaceName));
  }
  assert.ok(providers.includes(nameA) && providers.includes(nameB));
  state.overview.summary = { recentRequests: [{ timestamp: '2026-12-28T00:00:00Z', requestedModel: 'gpt-test', modelRef: 'sub/gpt-test', routeReason: 'direct', statusCode: 200, accountId: a.id }] };
  state.feedSearch = 'a<"&>';
  ctx.renderActivity();
  const feed = el('#feed-list').innerHTML;
  assert.ok(feed.includes('A&lt;&quot;&amp;&gt;</span>') && feed.includes('user@example.test · Team · #5F1A03'));
  state.feedSearch = '';
  assert.ok(accounts.includes(I18N[lang]['account.workspace_missing']));
  assert.ok(accounts.includes(I18N[lang]['account.member_missing']));
  assert.ok(!accounts.includes('cgpt-reauth" data-id="opaque"'));
  assert.ok(accounts.includes('cgpt-reauth" data-id="legacy"'));
  assert.ok(accounts.includes('cgpt-label" data-id="' + a.id + '"'));
  assert.ok(providers.includes('value="' + b.id + '" selected>' + nameB));
  assert.ok(ctx.providerKindLabel(state.config.providers[0]).includes(nameB));
  state.overview.chatgptAccounts = [a];
  ctx.renderProviders();
  const options = el('#providers-list').innerHTML.match(/<select class="p-account">(.*?)<\/select>/)[1];
  assert.ok(options.includes('value="' + b.id + '" selected disabled>' + t('provider.account_unavailable', { id: b.id })));
  assert.doesNotMatch(options, /value="" selected/);
  assert.equal(state.config.providers[0].accountId, b.id);
  state.overview.chatgptAccounts = rows;
  assert.equal(chatGPTAccountName(legacy), 'user@example.test · Team · #123456');
}
const confirm = () => el('#confirm-ok').listeners.click();
const cancel = () => el('#confirm-cancel').listeners.click();
async function run() {
  const del = button('.cgpt-del', b).onclick();
  assert.ok(el('#confirm-msg').textContent.includes(nameB));
  cancel(); await del;
  const edit = button('.cgpt-label', a);
  let pending = edit.onclick();
  assert.equal(doc.activeElement.value, a.workspaceLabel);
  cancel(); await pending;
  assert.equal(calls.length, 0);
  for (const label of ['😀'.repeat(64), '']) {
    pending = edit.onclick();
    const field = doc.activeElement;
    field.value = '😀'.repeat(65); field.oninput(); confirm();
    assert.ok(isConfirmOpen());
    field.value = ' ' + label + ' '; field.oninput(); confirm(); await pending;
    assert.deepEqual(calls.pop(), ['/api/chatgpt/label', 'POST', { accountId: a.id, label }]);
  }
  el('#chatgpt-auth-mode').value = 'siwc';
  status = { status: 'success', startedAt: 'ours', account: { ...a, updatedExisting: true } };
  pending = button('.cgpt-reauth', a).onclick();
  assert.ok(el('#confirm-msg').textContent.includes(chatGPTAccountName(a)));
  confirm(); await pending;
  assert.deepEqual(calls.shift(), ['/api/chatgpt/signin', 'POST', { mode: 'codex', accountId: a.id }]);
  assert.equal(el('#chatgpt-auth-mode').value, 'siwc');
  assert.equal(messages.pop()[0], t('account.workspace_updated', { name: chatGPTAccountName(a) }));
  pending = button('.cgpt-reauth', legacy).onclick();
  assert.equal(el('#confirm-msg').textContent, t('account.workspace_bind', { name: chatGPTAccountName(legacy) }));
  cancel(); await pending;
  for (const failure of ['conflict', 'different flow', 'different account']) {
    calls.length = 0;
    conflict = failure === 'conflict';
    status.startedAt = failure === 'different flow' ? 'theirs' : 'ours';
    status.account = failure === 'different account' ? b : a;
    pending = button('.cgpt-reauth', a).onclick(); confirm(); await pending;
    assert.equal(messages.pop()[1], 'err');
    assert.equal(calls.length, conflict ? 1 : 2, 'do not poll an existing flow on conflict');
  }
  calls.length = 0;
  el('#chatgpt-auth-mode').value = 'codex';
  await el('#btn-chatgpt-signin').onclick();
  assert.deepEqual(calls.shift(), ['/api/chatgpt/signin', 'POST', { mode: 'codex' }]);
  assert.equal(messages.pop()[0], t('account.workspace_added', { name: nameB }));
  const fetchModels = el('#btn-chatgpt-models');
  state.config.providers[0].id = 'chatgpt-sub';
  pending = fetchModels.onclick({ currentTarget: fetchModels });
  state.config.providers[0].accountId = a.id;
  await pending;
  assert.equal(state.config.providers[0].models.length, 0);
  assert.equal(state.config.providers[0].accountId, a.id);
  assert.deepEqual(calls.pop(), ['/api/chatgpt/models', 'POST', { accountId: b.id }]);
  const importer = el('#btn-chatgpt-import-codex');
  status.account = { ...b, updatedExisting: true };
  await importer.onclick({ currentTarget: importer });
  assert.deepEqual(calls.pop(), ['/api/chatgpt/import-codex', 'POST', {}]);
  assert.equal(messages.pop()[0], t('account.workspace_updated', { name: nameB }));
}
// An unresolved modal promise alone would otherwise let Node exit successfully.
process.exitCode = 1;
run().then(() => { process.exitCode = 0; }, err => console.error(err));
`
	cmd := exec.Command(node, "-e", script, "../../plugin/sidecars/byom_studio/ui.html")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Studio workspace VM test failed: %v\n%s", err, out)
	}
}
