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
let conflict = false, status, cancelResult = true, mockChatGPTModels = [{ id: 'b-only', contextWindow: 200000, maxTokens: 64000 }];
const sidecar = { fetch: async (path, opts) => {
  calls.push([path, opts.method, opts.body && JSON.parse(opts.body)]);
  let data = { ok: true }, code = 200;
  if (path === '/api/chatgpt/signin') {
    if (conflict) { code = 409; data = { conflict: true, status: { status: 'pending', startedAt: 'other-flow' } }; }
    else data.status = { startedAt: 'ours' };
  } else if (path === '/api/chatgpt/signin/status') data.status = status;
  else if (path === '/api/chatgpt/cancel') data.cancelled = cancelResult;
  else if (path === '/api/chatgpt/models') data.models = mockChatGPTModels;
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
  // Thinking Off, supportsTools=false, defaultMaxOut, and pinned toast, while applying
  // upstream contextWindow / maxTokens reductions (and clamping oversized defaultMaxOut).
  state.config.providers[0] = {
    id: 'chatgpt-sub', auth: 'chatgpt-oauth', api: 'openai-responses', baseUrl: 'https://chatgpt.com/backend-api/codex',
    accountId: b.id, enabled: false, fastMode: true, customHeaders: { 'X-Keep': '1' },
    models: [{
      id: 'b-only', alias: 'custom-b', hidden: true, preserveReasoning: true,
      reasoning: false, thinking: { mode: 'off', defaultLevel: 'off' },
      supportsTools: false, contextWindow: 500000, maxTokens: 200000, defaultMaxOut: 2048,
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
  assert.equal(refreshedProv.models[0].contextWindow, 200000);
  assert.equal(refreshedProv.models[0].maxTokens, 64000);
  assert.equal(refreshedProv.models[0].defaultMaxOut, 2048);
  assert.equal(messages.pop()[0], t('account.chatgpt_models_fetched_pinned', { count: 1, name: chatGPTAccountName(b) }));
  // Oversized saved defaultMaxOut clamps to reduced upstream maxTokens.
  state.config.providers[0].models[0].defaultMaxOut = 100000;
  await fetchModels.onclick({ currentTarget: fetchModels });
  assert.equal(state.config.providers[0].models[0].defaultMaxOut, 64000);
  // Omitted or invalid non-positive upstream limits must NOT clobber saved limits/defaultMaxOut.
  state.config.providers[0].models[0].contextWindow = 320000;
  state.config.providers[0].models[0].maxTokens = 256000;
  state.config.providers[0].models[0].defaultMaxOut = 200000;
  for (const upstream of [[{ id: 'b-only' }], [{ id: 'b-only', contextWindow: -1, maxTokens: -1 }]]) {
    mockChatGPTModels = upstream;
    await fetchModels.onclick({ currentTarget: fetchModels });
    assert.equal(state.config.providers[0].models[0].contextWindow, 320000);
    assert.equal(state.config.providers[0].models[0].maxTokens, 256000);
    assert.equal(state.config.providers[0].models[0].defaultMaxOut, 200000);
  }
  mockChatGPTModels = [{ id: 'b-only', contextWindow: 200000, maxTokens: 64000 }];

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

func TestStudioBindProviderEventsTypedIDCollision(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is required to exercise the Studio script")
	}
	const script = `
const fs = require('fs'), vm = require('vm'), assert = require('assert').strict;
const html = fs.readFileSync(process.argv[1], 'utf8');
const source = html.match(/<script>([\s\S]*?)<\/script>/)[1].replace(/\binit\(\);\s*$/, '');

function makeEl(cls = '', extra = {}) {
  const listeners = {};
  const classSet = new Set(cls ? cls.split(/\s+/) : []);
  return {
    value: '',
    checked: false,
    disabled: false,
    dataset: {},
    listeners,
    addEventListener(type, fn) { (listeners[type] ||= []).push(fn); },
    emit(type, evt = {}) {
      for (const fn of listeners[type] || []) fn({ target: this, currentTarget: this, ...evt });
    },
    matches(sel) {
      return sel.split(',').some((s) => {
        const name = s.trim().replace(/^\./, '');
        return classSet.has(name);
      });
    },
    remove() {},
    querySelector: () => null,
    querySelectorAll: () => [],
    ...extra,
  };
}

function makeProviderCard(pi, p) {
  const pEn = makeEl('p-en', { checked: p.enabled !== false });
  const pId = makeEl('p-id', { value: p.id });
  const pName = makeEl('p-name', { value: p.name });
  const pUrl = makeEl('p-url', { value: p.baseUrl });
  const pApi = makeEl('p-api', { value: p.api || 'openai-compatible' });
  const pAuth = makeEl('p-auth', { value: p.auth || 'bearer' });
  const pKey = makeEl('p-key', { value: p.apiKey || '' });
  const bodyInputs = [pId, pName, pUrl, pApi, pAuth, pKey];
  const bodyMap = {
    '.p-id': pId, '.p-name': pName, '.p-url': pUrl,
    '.p-api': pApi, '.p-auth': pAuth, '.p-key': pKey,
  };
  const body = {
    querySelector: (s) => bodyMap[s] || null,
    querySelectorAll: (s) => (s === '.hdr-row' ? [] : []),
  };
  const modelItems = (p.models || []).map((m, mi) => {
    const mEn = makeEl('m-en', { checked: m.enabled !== false });
    const mId = makeEl('m-id', { value: m.id });
    const mTest = makeEl('m-test');
    const mDel = makeEl('m-del');
    const itemMap = { '.m-en': mEn, '.m-id': mId, '.m-test': mTest, '.m-del': mDel };
    return {
      dataset: { mi: String(mi) },
      mEn, mId, mTest, mDel,
      querySelector: (s) => itemMap[s] || null,
      querySelectorAll: () => [],
    };
  });
  const chip = makeEl('picker-chip', { dataset: { mid: 'new-model' } });
  const pickerFilter = makeEl('picker-filter');
  const pickerList = makeEl('picker-list');
  const pickerAddAll = makeEl('picker-add-all');
  const pickerClose = makeEl('picker-close');
  const pickerMap = {
    '.picker-filter': pickerFilter, '.picker-list': pickerList,
    '.picker-add-all': pickerAddAll, '.picker-close': pickerClose,
  };
  const picker = {
    chip, pickerFilter, pickerAddAll, pickerClose,
    querySelector: (s) => pickerMap[s] || null,
    querySelectorAll: (s) => (s.includes('.picker-chip') ? [chip] : []),
  };
  const pToggle = makeEl('p-toggle');
  const pProbe = makeEl('p-probe');
  const pTestTools = makeEl('p-test-tools');
  const pFetch = makeEl('p-fetch-models');
  const pDel = makeEl('p-del');
  const mQuickId = makeEl('m-quick-id');
  const mQuickAdd = makeEl('m-quick-add');
  const cardMap = {
    '.p-en': pEn, '.prov-body': body, '.p-id': pId,
    '.p-toggle': pToggle, '.p-probe': pProbe, '.p-test-tools': pTestTools,
    '.p-fetch-models': pFetch, '.p-del': pDel,
    '.m-quick-id': mQuickId, '.m-quick-add': mQuickAdd,
    '.picker-box': picker,
  };
  return {
    dataset: { pi: String(pi), pid: p.id },
    pEn, pId, pName, pUrl, pKey, pDel, modelItems, picker,
    querySelector: (s) => cardMap[s] || null,
    querySelectorAll: (s) => {
      if (s === '.prov-body input, .prov-body select') return bodyInputs;
      if (s === '.model-item') return modelItems;
      return [];
    },
  };
}

let cards = [];
const doc = {
  querySelector: () => null,
  querySelectorAll: (s) => (s === '.prov-card' ? cards : []),
  addEventListener() {},
  removeEventListener() {},
};
const ctx = {
  document: doc,
  window: {},
  setInterval() {},
  setTimeout: (f) => f(),
  requestAnimationFrame() {},
};
vm.runInNewContext(source + '\nglobalThis.test = { state, bindProviderEvents };', ctx);
const { state, bindProviderEvents } = ctx.test;
ctx.markDirty = () => {};
ctx.renderProviders = () => {};
ctx.rerenderRoutingFormPreservingDrafts = () => {};
ctx.toast = () => {};
ctx.confirmAction = async () => true;

async function run() {
  state.config = {
    providers: [
      { id: 'ollama', name: 'Ollama Desktop', baseUrl: 'http://desktop:11434/v1', api: 'openai-compatible', auth: 'bearer', apiKey: 'sk-desktop', enabled: true, models: [{ id: 'm1', alias: 'm1', enabled: true }] },
      { id: 'ollama-2', name: 'Ollama Server', baseUrl: 'http://server:11434/v1', api: 'openai-compatible', auth: 'bearer', apiKey: 'sk-server', enabled: true, models: [{ id: 'm2', alias: 'm2', enabled: true }] },
    ],
    routing: { fallbackPools: { p1: { models: ['ollama/m1', 'ollama-2/m2'] } } },
  };
  cards = state.config.providers.map((p, pi) => makeProviderCard(pi, p));
  bindProviderEvents();

  // 1. Typing "ollama-b" on card 1 passes through "ollama" (colliding with card 0).
  // Card 0 ("Ollama Desktop") AND its discovery cache must remain completely untouched
  // and pool refs must retarget cleanly.
  state.discovered['ollama'] = { models: [{ id: 'desktop-only' }], filter: '', auth: 'bearer', accountId: '', baseUrl: 'http://desktop:11434/v1' };
  for (const partial of ['o', 'ol', 'oll', 'olla', 'ollam', 'ollama', 'ollama-', 'ollama-b']) {
    cards[1].pId.value = partial;
    cards[1].pId.emit('input');
  }
  cards[1].pId.emit('change');
  assert.equal(state.config.providers[0].id, 'ollama');
  assert.equal(state.config.providers[0].name, 'Ollama Desktop');
  assert.equal(state.config.providers[0].baseUrl, 'http://desktop:11434/v1');
  assert.equal(state.config.providers[0].apiKey, 'sk-desktop');
  assert.deepEqual(state.discovered['ollama']?.models, [{ id: 'desktop-only' }], 'transient collision must not steal card 0 discovery cache');
  assert.equal(state.discovered['ollama-b'], undefined, 'card 1 must not inherit card 0 discovery cache');
  assert.equal(state.config.providers[1].id, 'ollama-b');
  assert.equal(state.config.providers[1].name, 'Ollama Server');
  assert.equal(state.config.providers[1].baseUrl, 'http://server:11434/v1');
  assert.deepEqual(state.config.routing.fallbackPools.p1.models, ['ollama/m1', 'ollama-b/m2']);

  // 2. After a 3.5s poll replaces state.config with a fresh object (no re-render),
  // both single .picker-chip and bulk .picker-add-all mutate LIVE providers[1], not the old object.
  const oldP1 = state.config.providers[1];
  state.discovered['ollama-b'] = { models: [{ id: 'new-model' }, { id: 'bulk-model' }], filter: '', auth: 'bearer', accountId: '', baseUrl: 'http://server:11434/v1' };
  state.config = JSON.parse(JSON.stringify(state.config));
  cards[1].picker.chip.onclick();
  assert.equal(oldP1.models.length, 1, 'detached old provider object must not be mutated by chip');
  assert.equal(state.config.providers[1].models.some((m) => m.id === 'new-model'), true, 'live provider received single discovered model');

  const oldP1BeforeAll = state.config.providers[1];
  state.config = JSON.parse(JSON.stringify(state.config));
  cards[1].picker.pickerAddAll.onclick();
  assert.equal(oldP1BeforeAll.models.some((m) => m.id === 'bulk-model'), false, 'detached old provider object must not be mutated by add-all');
  assert.equal(state.config.providers[1].models.some((m) => m.id === 'bulk-model'), true, 'live provider received bulk discovered model');
  // Repeat add-all must deduplicate cleanly.
  const countBeforeRepeat = state.config.providers[1].models.length;
  cards[1].picker.pickerAddAll.onclick();
  assert.equal(state.config.providers[1].models.length, countBeforeRepeat, 'repeat add-all duplicated models');

  // 3. Poll-reorder + typed-ID collision: if a 3.5s poll reorders [Desktop, Server] -> [Server, Desktop]
  // without re-rendering focused card 1, typing through "ollama" must STILL update Server, never Desktop.
  state.config.providers = [state.config.providers[1], state.config.providers[0]];
  state.config = JSON.parse(JSON.stringify(state.config));
  for (const partial of ['o', 'ol', 'oll', 'olla', 'ollam', 'ollama', 'ollama-', 'ollama-c']) {
    cards[1].pId.value = partial;
    cards[1].pId.emit('input');
  }
  cards[1].pId.emit('change');
  assert.equal(state.config.providers[0].id, 'ollama-c', 'reordered Server updated to ollama-c');
  assert.equal(state.config.providers[0].name, 'Ollama Server');
  assert.equal(state.config.providers[1].id, 'ollama', 'reordered Desktop ID corrupted after poll reorder + collision');
  assert.equal(state.config.providers[1].name, 'Ollama Desktop', 'reordered Desktop name corrupted');
  assert.equal(state.config.providers[1].apiKey, 'sk-desktop', 'reordered Desktop apiKey corrupted');
  // Restore [Desktop, Server] order for remaining assertions.
  state.config.providers = [state.config.providers[1], state.config.providers[0]];
  state.config = JSON.parse(JSON.stringify(state.config));
  cards = state.config.providers.map((p, pi) => makeProviderCard(pi, p));
  bindProviderEvents();

  // 4. Poll-delete: if an external poll removes card 1 while stale card DOM still exists,
  // editing stale card 1 must NOT corrupt another provider at that index.
  state.config.providers.push({ id: 'third', name: 'Third', baseUrl: 'http://third:11434/v1', api: 'openai-compatible', auth: 'bearer', apiKey: 'sk-third', enabled: true, models: [] });
  state.config = JSON.parse(JSON.stringify(state.config));
  cards = state.config.providers.map((p, pi) => makeProviderCard(pi, p));
  bindProviderEvents();
  // Poll deletes index 1 (ollama-c), leaving [ollama, third].
  state.config = JSON.parse(JSON.stringify({ ...state.config, providers: [state.config.providers[0], state.config.providers[2]] }));
  cards[1].pName.value = 'Corrupted';
  cards[1].pName.emit('input');
  assert.equal(state.config.providers[1].id, 'third');
  assert.equal(state.config.providers[1].name, 'Third', 'editing deleted provider card corrupted provider shifted into old index');

  // Re-seed [Desktop, Server] for duplicate-ID action/delete checks.
  state.config = {
    providers: [
      { id: 'ollama', name: 'Ollama Desktop', baseUrl: 'http://desktop:11434/v1', api: 'openai-compatible', auth: 'bearer', apiKey: 'sk-desktop', enabled: true, models: [{ id: 'm1', alias: 'm1', enabled: true }] },
      { id: 'ollama-c', name: 'Ollama Server', baseUrl: 'http://server:11434/v1', api: 'openai-compatible', auth: 'bearer', apiKey: 'sk-server', enabled: true, models: [{ id: 'm2', alias: 'm2', enabled: true }] },
    ],
    routing: { fallbackPools: { p1: { models: ['ollama/m1', 'ollama-c/m2'] } } },
  };
  cards = state.config.providers.map((p, pi) => makeProviderCard(pi, p));
  bindProviderEvents();

  // 5. When two providers are left with the same ID ("ollama"), model toggle, model remove,
  // and provider delete on card 1 must act on providers[1], never providers[0].
  cards[1].pId.value = 'ollama';
  cards[1].pId.emit('input');
  assert.equal(state.config.providers[0].id, 'ollama');
  assert.equal(state.config.providers[1].id, 'ollama');

  cards[1].modelItems[0].mEn.checked = false;
  cards[1].modelItems[0].mEn.emit('change');
  assert.equal(state.config.providers[0].models[0].enabled, true, 'card 0 model must stay enabled');
  assert.equal(state.config.providers[1].models[0].enabled, false, 'card 1 model toggled');

  await cards[1].modelItems[0].mDel.onclick();
  assert.equal(state.config.providers[0].models.length, 1, 'card 0 model must not be removed');
  assert.equal(state.config.providers[1].models.some((m) => m.id === 'm2'), false, 'card 1 model removed');

  await cards[1].pDel.onclick();
  assert.equal(state.config.providers.length, 1);
  assert.equal(state.config.providers[0].name, 'Ollama Desktop', 'card 0 must survive card 1 delete');
}

process.exitCode = 1;
run().then(() => { process.exitCode = 0; }, (err) => console.error(err));
`
	cmd := exec.Command(node, "-e", script, "../../plugin/sidecars/byom_studio/ui.html")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Studio typed-ID collision VM test failed: %v\n%s", err, out)
	}
}
