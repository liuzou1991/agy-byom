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
const el = (key) => elements[key] ||= (() => {
  const classes = new Set(['hidden']);
  return {
    listeners: {}, dataset: {},
    classList: {
      add(c) { classes.add(c); },
      remove(c) { classes.delete(c); },
      toggle(c, force) {
        if (force === undefined) { if (classes.has(c)) classes.delete(c); else classes.add(c); }
        else if (force) classes.add(c);
        else classes.delete(c);
      },
      contains(c) { return classes.has(c); },
    },
    addEventListener(k, f) { this.listeners[k] = f; },
    removeEventListener(k) { delete this.listeners[k]; },
    setAttribute() {}, removeAttribute() {}, remove() {}, after() {},
    focus() { doc.activeElement = this; },
    setCustomValidity(s) { this.error = s; }, reportValidity() { return !this.error; },
    querySelectorAll: () => [],
  };
})();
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
let conflict = false, status, cancelResult = true;
const sidecar = { fetch: async (path, opts) => {
  calls.push([path, opts.method, opts.body && JSON.parse(opts.body)]);
  let data = { ok: true }, code = 200;
  if (path === '/api/chatgpt/signin') {
    if (conflict) { code = 409; data = { conflict: true, status: { status: 'pending', startedAt: 'other-flow' } }; }
    else data.status = { startedAt: 'ours' };
  } else if (path === '/api/chatgpt/signin/status') data.status = status;
  else if (path === '/api/chatgpt/cancel') data.cancelled = cancelResult;
  else if (path === '/api/chatgpt/models') data.models = [{ id: 'b-only', maxTokens: 64000 }];
  else if (path === '/api/models') data.models = [{ id: 'discovered-b' }];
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
  for (const failure of ['conflict', 'different flow', 'different account', 'workspace mismatch']) {
    calls.length = 0;
    conflict = failure === 'conflict';
    status = failure === 'workspace mismatch'
      ? { status: 'error', startedAt: 'ours', error: 'ChatGPT member or workspace does not match the selected account' }
      : { status: 'success', startedAt: failure === 'different flow' ? 'theirs' : 'ours', account: failure === 'different account' ? b : a };
    pending = button('.cgpt-reauth', a).onclick(); confirm(); await pending;
    assert.equal(messages.pop()[1], 'err');
    assert.equal(calls.length, conflict ? 1 : 2, 'do not poll an existing flow on conflict');
    assert.equal(el('#chatgpt-signin-error').classList.contains('hidden'), false, 'persistent error banner shown on ' + failure);
    assert.equal(el('#btn-chatgpt-error-cancel').classList.contains('hidden'), !conflict, 'cancel button only on 409 conflict');
    if (conflict) {
      cancelResult = false;
      const beforeToasts = messages.length;
      await el('#btn-chatgpt-error-cancel').onclick();
      assert.deepEqual(calls.pop(), ['/api/chatgpt/cancel', 'POST', { startedAt: 'other-flow' }]);
      assert.equal(messages.length, beforeToasts, 'cancelled:false must not toast false cancellation');
      assert.equal(el('#chatgpt-signin-error').classList.contains('hidden'), true);
      cancelResult = true;
      pending = button('.cgpt-reauth', a).onclick(); confirm(); await pending;
      await el('#btn-chatgpt-error-cancel').onclick();
      assert.deepEqual(calls.pop(), ['/api/chatgpt/cancel', 'POST', { startedAt: 'other-flow' }]);
      assert.equal(messages.pop()[0], t('account.chatgpt_cancelled'));
      assert.equal(el('#chatgpt-signin-error').classList.contains('hidden'), true);
    } else if (failure === 'workspace mismatch') {
      assert.ok(el('#chatgpt-signin-error-msg').textContent.includes('does not match'));
      el('#btn-chatgpt-error-dismiss').onclick();
      assert.equal(el('#chatgpt-signin-error').classList.contains('hidden'), true);
    }
  }
  status = { status: 'success', startedAt: 'ours', account: b };
  el('#chatgpt-signin-error').classList.remove('hidden');
  calls.length = 0;
  el('#chatgpt-auth-mode').value = 'codex';
  await el('#btn-chatgpt-signin').onclick();
  assert.deepEqual(calls.shift(), ['/api/chatgpt/signin', 'POST', { mode: 'codex' }]);
  assert.equal(el('#chatgpt-signin-error').classList.contains('hidden'), true, 'successful sign-in clears persistent error banner');
  assert.equal(messages.pop()[0], t('account.workspace_added', { name: nameB }));
  const fetchModels = el('#btn-chatgpt-models');
  state.config.providers[0] = {
    id: 'chatgpt-sub', auth: 'chatgpt-oauth', api: 'openai-responses', baseUrl: 'https://chatgpt.com/backend-api/codex',
    accountId: b.id, enabled: false, fastMode: true, customHeaders: { 'X-Keep': '1' },
    models: [{ id: 'b-only', alias: 'custom-b', hidden: true, preserveReasoning: true }],
  };
  pending = fetchModels.onclick({ currentTarget: fetchModels });
  state.config.providers[0].accountId = a.id;
  await pending;
  assert.equal(state.config.providers[0].models.length, 1);
  assert.equal(state.config.providers[0].accountId, a.id);
  assert.deepEqual(calls.pop(), ['/api/chatgpt/models', 'POST', { accountId: b.id }]);
  // Stable pinned refresh preserves fastMode, enabled, customHeaders, model hidden flag,
  // Thinking Off, supportsTools=false, defaultMaxOut, and pinned toast.
  state.config.providers[0] = {
    id: 'chatgpt-sub', auth: 'chatgpt-oauth', api: 'openai-responses', baseUrl: 'https://chatgpt.com/backend-api/codex',
    accountId: b.id, enabled: false, fastMode: true, customHeaders: { 'X-Keep': '1' },
    models: [{
      id: 'b-only', alias: 'custom-b', hidden: true, preserveReasoning: true,
      reasoning: false, thinking: { mode: 'off', defaultLevel: 'off' },
      supportsTools: false, defaultMaxOut: 2048,
    }],
  };
  await fetchModels.onclick({ currentTarget: fetchModels });
  const refreshedProv = state.config.providers[0];
  assert.equal(refreshedProv.fastMode, true);
  assert.equal(refreshedProv.enabled, false);
  assert.equal(refreshedProv.customHeaders['X-Keep'], '1');
  assert.equal(refreshedProv.models[0].hidden, true);
  assert.equal(refreshedProv.models[0].preserveReasoning, true);
  assert.equal(refreshedProv.models[0].reasoning, false);
  assert.equal(refreshedProv.models[0].thinking.mode, 'off');
  assert.equal(refreshedProv.models[0].thinking.defaultLevel, 'off');
  assert.equal(refreshedProv.models[0].supportsTools, false);
  assert.equal(refreshedProv.models[0].defaultMaxOut, 2048);
  assert.equal(messages.pop()[0], t('account.chatgpt_models_fetched_pinned', { count: 1, name: chatGPTAccountName(b) }));

  // Provider card model discovery discards late responses if accountId changes mid-flight,
  // stores source auth/accountId on success, and ignores stale cache when accountId changes later.
  const cardBtn = el('#card-fetch-btn');
  pending = ctx.fetchModelsForProvider(0, cardBtn);
  state.config.providers[0].accountId = a.id;
  await pending;
  assert.equal(state.discovered['chatgpt-sub'], undefined);
  await ctx.fetchModelsForProvider(0, cardBtn);
  assert.equal(state.discovered['chatgpt-sub'].auth, 'chatgpt-oauth');
  assert.equal(state.discovered['chatgpt-sub'].accountId, a.id);
  // Switching accountId invalidates the previously cached discovery list.
  state.config.providers[0].accountId = b.id;
  assert.equal(ctx.matchingDiscovered(state.config.providers[0]), null);
  assert.equal(state.discovered['chatgpt-sub'], undefined);

  // Stale cancel response for flow A must not wipe a newer flow B error banner.
  let releaseCancelA;
  const origApi = ctx.api;
  ctx.api = (path, method, body) => {
    if (path === '/api/chatgpt/cancel') {
      return new Promise((resolve) => { releaseCancelA = () => resolve({ ok: true, cancelled: true }); });
    }
    return origApi(path, method, body);
  };
  ctx.showChatGPTSignInError('flow A conflict', { canCancel: true, cancelStartedAt: 'flow-a' });
  const cancelAPromise = ctx.cancelChatGPTSignIn('flow-a');
  ctx.showChatGPTSignInError('flow B conflict', { canCancel: true, cancelStartedAt: 'flow-b' });
  releaseCancelA();
  await cancelAPromise;
  assert.equal(el('#chatgpt-signin-error').classList.contains('hidden'), false, 'late cancel A cleared flow B banner');
  assert.equal(el('#chatgpt-signin-error-msg').textContent, 'flow B conflict');
  assert.equal(state.chatGPTSignInCancelStartedAt, 'flow-b');
  ctx.api = origApi;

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
