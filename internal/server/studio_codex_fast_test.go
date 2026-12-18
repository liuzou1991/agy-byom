package server

import (
	"os/exec"
	"testing"
)

func TestStudioCodexFastCatalogAndRefresh(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is required to exercise the Studio script")
	}
	const script = `
const fs = require('fs'), vm = require('vm'), assert = require('assert/strict');
const html = fs.readFileSync(process.argv[1], 'utf8');
const source = html.match(/<script>([\s\S]*?)<\/script>/)[1].replace(/\binit\(\);\s*$/, '');
const nodes = {}, $ = s => nodes[s] ||= { addEventListener() {} };
const fast = { dataset: { p: 'chatgpt-sub', m: 'test' } };
const host = $('#models-catalog');
host.querySelectorAll = s => s === '.cat-fast' ? [fast] : [];
const ctx = {
  console, window: {}, document: { querySelector: $, querySelectorAll: () => [] },
  MutationObserver: class { observe() {} }, requestAnimationFrame() {}, setInterval() {},
};
vm.runInNewContext(source + '\nglobalThis.state = state;', ctx);
for (const name of ['applyI18n', 'syncTheme', 'renderHeaderAndAlerts', 'renderProviders', 'renderRoutingForm',
                    'rerenderRoutingFormPreservingDrafts', 'loadAll', 'toast']) ctx[name] = () => {};
ctx.init();
const { state } = ctx;
const model = { id: 'test', name: 'Example', enabled: false, codexFastSupported: true,
  systemPrompt: 'keep me', pricing: { inputPerM: 3 } };
const provider = { id: 'chatgpt-sub', auth: 'chatgpt-oauth', accountId: 'pinned', baseUrl: 'https://example.test', enabled: true,
  models: [model, { id: 'manual', enabled: true }] };
let saved = { providers: [provider, { id: 'other', auth: 'bearer', models: [{...model}] }] };
state.config = structuredClone(saved);
const current = () => state.config.providers[0].models[0];
const discover = async (models, authMode = 'codex', generic = false) => {
  let accountId;
  ctx.api = async (path, method, body) => {
    accountId = body.accountId;
    return { ok: true, models, authMode };
  };
  if (generic) await ctx.fetchModelsForProvider(0, {});
  else await $('#btn-chatgpt-models').onclick({ currentTarget: {} });
  assert.equal(accountId, 'pinned');
};
(async () => {
  ctx.renderModelCatalog();
  assert.equal((host.innerHTML.match(/class="cat-fast"/g) || []).length, 1);
  assert.match(host.innerHTML, /class="cat-fast" aria-label="[^"]*Example[^"]*" aria-describedby="catalog-fast-note-0"/);
  assert.doesNotMatch(host.innerHTML, /class="cat-fast"[^>]*checked/);
  assert.match(host.innerHTML, /quota/);

  // Only the selected field may escape a pending Connect draft into the immediate PUT.
  current().name = 'Unsaved';
  state.dirty = true;
  let writes = 0;
  ctx.api = async (path, method, body) => {
    assert.equal(path, '/api/config');
    if (method === 'GET') return { config: structuredClone(saved) };
    assert.equal(method, 'PUT');
    writes++;
    saved = body;
    return { config: body };
  };
  fast.checked = true;
  await fast.onchange();
  assert.equal(writes, 1);
  assert.deepEqual(saved.providers[0].models, [{ ...model, codexFastMode: true }, { id: 'manual', enabled: true }]);
  assert.equal(current().name, 'Unsaved');
  assert.equal(current().codexFastMode, true);
  assert.equal(state.dirty, true);
  assert.doesNotMatch(host.innerHTML, /class="cat-en"[^>]*data-m="test"[^>]*checked/);
  await ctx.toggleCatalogModel(provider.id, model.id, { checked: true });
  assert.equal(saved.providers[0].models[0].enabled, true);
  assert.equal(saved.providers[0].models[0].codexFastMode, true);

  ctx.api = async () => { throw new Error('offline'); };
  fast.checked = false;
  await fast.onchange();
  assert.equal(fast.checked, true);
  assert.equal(current().codexFastMode, true);
  assert.equal(state.savingConfig, false);

  for (const generic of [true, false]) {
    state.config = structuredClone(saved);
    await discover([model], 'codex', generic);
    assert.equal(current().codexFastMode, true);
    await discover([{ id: 'test' }], 'codex', generic);
    assert.ok(!current().codexFastMode && !current().codexFastSupported);
    assert.equal(current().systemPrompt, 'keep me');
    assert.equal(current().pricing.inputPerM, 3);
    assert.doesNotMatch(host.innerHTML, /class="cat-fast"/);
    await discover([model], 'codex', generic);
    assert.equal(current().codexFastSupported, true);
    assert.ok(!current().codexFastMode);
    current().codexFastMode = true;
    await discover([{ id: 'manual' }], 'siwc', generic);
    const retained = state.config.providers[0].models.find(m => m.id === 'test');
    assert.ok(retained && !retained.codexFastSupported && !retained.codexFastMode);
    assert.deepEqual(state.config.providers[1], saved.providers[1]);
  }
  state.config = structuredClone(saved);
  ctx.setModelID(state.config.providers[0], current(), 'test');
  assert.equal(current().codexFastMode, true);
  ctx.setModelID(state.config.providers[0], current(), 'another-model');
  assert.equal(current().id, 'another-model');
  assert.ok(!current().codexFastSupported && !current().codexFastMode);
  assert.equal(current().systemPrompt, 'keep me');
  for (const [auth, account] of [['bearer', 'pinned'], ['chatgpt-oauth', 'another'], ['chatgpt-oauth', '']]) {
    state.config = structuredClone(saved);
    const p = state.config.providers[0];
    state.discovered[p.id] = { models: [model] };
    ctx.setProviderAuth(p, p.auth, p.accountId);
    assert.equal(current().codexFastMode, true);
    ctx.setProviderAuth(p, auth, account);
    assert.ok(!current().codexFastMode && !current().codexFastSupported && !state.discovered[p.id]);
    assert.equal(current().systemPrompt, 'keep me');
  }
  state.config = structuredClone(saved);
  ctx.setProviderAuth(state.config.providers[0], 'chatgpt-oauth', '');
  let poolQuery;
  ctx.api = async (path, method, body) => {
    poolQuery = [path, body.accountId];
    return { ok: true, models: [model], authMode: 'codex' };
  };
  const refresh = ctx.fetchModelsForProvider(0, {});
  state.config = structuredClone(state.config);
  await refresh;
  assert.deepEqual(poolQuery, ['/api/chatgpt/models', '']);
  assert.ok(current().codexFastSupported && !current().codexFastMode);
  for (const generic of [true, false]) {
    state.config = structuredClone(saved);
    const p = state.config.providers[0];
    const late = discover([model], 'codex', generic);
    ctx.setProviderAuth(p, p.auth, 'another');
    await late;
    assert.ok(!current().codexFastSupported && !current().codexFastMode);
  }
  state.config = { providers: [{ ...provider, models: [{ id: 'legacy' }] }] };
  ctx.renderModelCatalog();
  assert.match(host.innerHTML, /Configure.*Fetch.*Save &amp; Apply/);
})().catch(err => { console.error(err); process.exitCode = 1; });
`
	cmd := exec.Command(node, "-e", script, "../../plugin/sidecars/byom_studio/ui.html")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Studio Codex Fast catalog and refresh: %v\n%s", err, out)
	}
}

func TestCodexFastDraftIdentity(t *testing.T) {
	for _, field := range []string{"label", "model", "account", "auth"} {
		t.Run(field, func(t *testing.T) {
			srv := newCodexTestServer(t, newFakeSIWCIssuer(t), "http://localhost.invalid")
			cfg := srv.store.Get()
			enableTestFast(&cfg)
			if err := srv.store.Save(cfg); err != nil {
				t.Fatal(err)
			}
			draft := srv.store.Get()
			p := &draft.Providers[0]
			switch field {
			case "label":
				p.Models[0].Name = "Renamed"
			case "model":
				p.Models[0].ID = "not-discovered"
			case "account":
				p.AccountID = "another-pin"
			case "auth":
				p.AuthType = "none"
			}
			saved, err := srv.store.UpdateFromAPI(draft)
			if err != nil {
				t.Fatal(err)
			}
			m := saved.Providers[0].Models[0]
			want := field == "label"
			if m.CodexFastSupported != want || m.CodexFastMode != want {
				t.Fatal("unexpected Fast state after edit")
			}
		})
	}
}
