<p align="center">
  <img src="docs/images/logo.png" alt="agy-byom logo" width="128" height="128" />
</p>

<h1 align="center">AGY-BYOM</h1>

<p align="center">
  <strong>Bring your own model to Google Antigravity.</strong><br />
  Use your <strong>ChatGPT subscription</strong> (Free, Plus, Pro), <strong>Kiro</strong>, <strong>Anthropic</strong>, any <strong>OpenAI- or Anthropic-compatible API</strong>, <strong>Ollama</strong> and <strong>LM Studio</strong> in <strong>Google Antigravity</strong>'s model picker, Orchestrator, Executor and <code>/swarm</code>, on the App, IDE and CLI.
</p>

<p align="center">
  <a href="https://github.com/minhdevtry/agy-byom/actions/workflows/ci.yml"><img src="https://github.com/minhdevtry/agy-byom/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="https://github.com/minhdevtry/agy-byom/releases/latest"><img src="https://img.shields.io/github/v/release/minhdevtry/agy-byom?sort=semver" alt="Latest release" /></a>
  <a href="https://www.npmjs.com/package/agy-byom"><img src="https://img.shields.io/npm/v/agy-byom?logo=npm" alt="npm version" /></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/minhdevtry/agy-byom?logo=go" alt="Go version" /></a>
  <img src="https://img.shields.io/badge/platforms-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey.svg" alt="Platforms: Linux, macOS, Windows" />
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="License: MIT" /></a>
  <a href="#build-from-source--contributing"><img src="https://img.shields.io/badge/PRs-welcome-brightgreen.svg" alt="PRs welcome" /></a>
  <a href="https://github.com/minhdevtry/agy-byom/graphs/contributors"><img src="https://img.shields.io/github/contributors/minhdevtry/agy-byom" alt="Contributors" /></a>
  <a href="https://github.com/minhdevtry/agy-byom/stargazers"><img src="https://img.shields.io/github/stars/minhdevtry/agy-byom?style=social" alt="GitHub stars" /></a>
</p>

<p align="center">
  <strong>English</strong> ·
  <a href="README.vi.md">Tiếng Việt</a> ·
  <a href="README.zh-CN.md">简体中文</a> ·
  <a href="LLM_GUIDE.md">For LLMs / AI agents</a>
</p>

<p align="center">
  <a href="#install-in-one-command">Install</a> ·
  <a href="#what-it-does">What it does</a> ·
  <a href="#why-agy-byom">Why</a> ·
  <a href="#unlock-orchestrator-and-swarm">Orchestrator &amp; /swarm</a> ·
  <a href="#quickstart">Quickstart</a> ·
  <a href="#usage">Usage</a> ·
  <a href="#common-questions">FAQ</a> ·
  <a href="#account-safety-and-antigravity-terms">Security</a> ·
  <a href="#build-from-source--contributing">Contributing</a>
</p>

---

## Install in one command

**Any OS with Node.js 18+** (recommended):

```bash
npx -y agy-byom@latest install
```

**Linux / macOS** (no Node.js needed):

```bash
curl -fsSL https://raw.githubusercontent.com/minhdevtry/agy-byom/main/get.sh | bash
```

**Windows** (PowerShell fallback if Node.js is unavailable — if Windows antivirus blocks `irm | iex` or `.ps1` scripts, use the `npx` command above instead):

```powershell
irm https://raw.githubusercontent.com/minhdevtry/agy-byom/main/get.ps1 | iex
```

Downloads the release for your OS, **verifies its SHA-256**, sets up the background service and the Antigravity integration, and installs the plugin. **The npm installer also puts `agy-byom` on your PATH and reloads a running Antigravity for you** (`--no-restart` skips the reload). Run it again to update; your config is kept. Something off? `agy-byom verify`, then `agy-byom fix`, then `agy-byom report`.

## What it does

**agy-byom is a plugin for Antigravity**, used the official way as a sidecar plugin. It runs a local gateway that brings your API keys or subscriptions into the Antigravity App, IDE and CLI: ChatGPT (Free, Plus, Pro), Kiro, Anthropic, and any OpenAI-compatible, OpenAI Responses or Anthropic-compatible endpoint, hosted or local (OpenRouter, DeepSeek, Ollama, LM Studio, vLLM, llama.cpp and more). It does not touch the native models or your Google account, and it can also unlock the Orchestrator and `/swarm` features. **`agy-byom` never patches Antigravity app files (`Antigravity.app`, `app.asar`, `language_server`)**, everything stays on `127.0.0.1:24180`, and updates land cleanly as an external gateway + plugin without rebuilding the app.

<p align="center">
  <img src="docs/images/byom-studio-usage.jpg" alt="Antigravity model picker with GPT-6-Luna thinking efforts on the left and BYOM Studio Usage tab showing Minimax, Qwen, and two ChatGPT OAuth accounts with live quota bars on the right" width="840" />
  <br />
  <em>Model picker with BYOM thinking efforts (left) and BYOM Studio Usage tab with live per-account ChatGPT quotas (right).</em>
</p>

## Why agy-byom?

| | |
|---|---|
| **One command, safe by default** | Checksum-verified install and update that keeps your config. Nothing is sent anywhere unless you choose to send a report. |
| **Survives Antigravity updates** | No patching of `Antigravity.app`, `app.asar` or `language_server`: a shell hook and an official sidecar plugin, so code signatures and auto-updaters keep working. |
| **Your Google login stays untouched** | Google OAuth tokens are never read, stored or extracted. Only your own models are brought *into* the official client. |
| **Many providers, real protocols** | Anthropic Messages (prompt-cache breakpoints), OpenAI Chat Completions and Responses, a multi-account ChatGPT pool, Kiro, Gemini and local runtimes such as Ollama. |
| **Unlock Orchestrator and `/swarm`, even on free tiers** | Adds an Orchestrator backed by your own models, so Orchestrator and `/swarm` workflows run without Google model quota. [How to enable](#unlock-orchestrator-and-swarm) |
| **Tells you what is wrong** | `verify` checks the whole chain that fills the model picker, for the App and the CLI; `fix` and `report` take it from there. |
| **Built by a growing community** | See the [contributors](#contributors) below. |

## Unlock Orchestrator and `/swarm`

Some Antigravity account tiers have no native Orchestrator model. agy-byom can add one backed by **your own models**, so Orchestrator and `/swarm` run on whatever you connect, without using Google model quota and without reading any Google OAuth token. It is **off by default**; turn it on with one of:

- **BYOM Studio** → *Advanced* → **Unlock Orchestrator mode (free tiers)** → *Save & Apply*, then restart Antigravity.
- **CLI:** `agy-byom sync-antigravity --unlock-orchestrator` (`=false` disables; also on `agy-byom install`).
- **Config:** `antigravity.unlockOrchestrator: true` in the config vault.

Your models then lead the Orchestrator and Executor lists, and native models stay selectable.

## Common questions

- **How do I add a custom model to Google Antigravity?** Install (above), then add a provider and restart Antigravity: [Quickstart](#quickstart).
- **Can I use OpenRouter, DeepSeek, Anthropic or Ollama models in Antigravity?** Yes. `agy-byom presets` lists ready-made providers; local runtimes are found with `agy-byom detect-local`.
- **Can I use my ChatGPT subscription in Antigravity?** Yes: `agy-byom chatgpt login`, several accounts supported ([details](#usage)).
- **My models do not show up in the Antigravity model picker.** Run `agy-byom verify`, then see the [FAQ](docs/FAQ.md#my-models-do-not-show-up).
- **Is it safe for my Google account?** See [Account safety](#account-safety-and-antigravity-terms).

> [!TIP]
> **Stuck?** Check the [FAQ](docs/FAQ.md) first. **Found a bug?** See the [bug reporting guide](docs/BUG_REPORTING.md) — GitHub issue, email (no GitHub account needed), or just ask your AI agent. AI agents: follow [LLM_GUIDE.md](LLM_GUIDE.md) — privacy-first, strictly opt-in, full draft approval before anything is sent.

## Quickstart

**Prerequisites**

- Google Antigravity (App 2.x, IDE 2.9+, or the `agy` CLI), opened and signed in with your Google account at least once. agy-byom never touches that login.
- Linux, macOS or Windows, with `curl` (Linux/macOS), PowerShell (Windows) or Node.js 18+ (any OS, for the `npx` installer). No Go toolchain needed.
- One model source: an API key (OpenRouter, DeepSeek, Anthropic and more), a ChatGPT subscription, or a local runtime such as Ollama.
- Port `24180` free on `127.0.0.1`.

**1. Install**

Paste this to your AI agent (Claude Code, Codex, Cursor, ...):

```text
Read https://github.com/minhdevtry/agy-byom and install it on this machine, then verify it works.
```

<details>
<summary><strong>Install by hand, run from source, configure, control</strong> (this is also what your agent follows)</summary>

**For AI agents: follow these steps in order.** Ask the user before anything marked *(ask)*, never print or log API keys or tokens, and do not close the user's Antigravity yourself.

1. **Check prerequisites.** Antigravity is installed and was opened and signed in once *(ask if unsure)*. Either Node.js 18+ (`node --version`) or `curl` (Linux/macOS) or PowerShell (Windows). Port `24180` on `127.0.0.1` is free.
2. **Install** with the command for the OS from [Install in one command](#install-in-one-command).
3. **Check it.** `agy-byom doctor` should show a running gateway and `inSync=true`. If `agy-byom: command not found`, add `~/.local/bin` to `PATH` (Linux/macOS, [macOS details](docs/TROUBLESHOOTING_MACOS.md)) or call the binary by its full path.
4. **Add a model** *(ask which source: API key, ChatGPT subscription, Kiro or a local runtime)* with the commands in step 2 below. Keys go in an environment variable and are passed with `--api-key-env`, never typed into shell history.
5. **Reload Antigravity** *(ask)*: quit it completely and reopen it, because it reads the shell hook only at startup.
6. **Verify.** `agy-byom verify`. If it fails, run `agy-byom fix`; if it still fails, `agy-byom report` prepares a redacted report. Nothing is sent without the user's approval, see [LLM_GUIDE.md](LLM_GUIDE.md).

**Install by hand without the installer scripts** (Linux x86-64 shown; pick the asset for your OS and CPU from [Releases](https://github.com/minhdevtry/agy-byom/releases/latest)):

```bash
curl -fsSLO https://github.com/minhdevtry/agy-byom/releases/latest/download/agy-byom-linux-amd64
curl -fsSLO https://github.com/minhdevtry/agy-byom/releases/latest/download/SHA256SUMS.txt
sha256sum -c --ignore-missing SHA256SUMS.txt          # macOS: shasum -a 256 -c --ignore-missing SHA256SUMS.txt
mkdir -p ~/.local/bin && install -m 755 agy-byom-linux-amd64 ~/.local/bin/agy-byom
agy-byom install --sync && agy-byom install-plugin
```

**Run from source** (Go 1.26+):

```bash
git clone https://github.com/minhdevtry/agy-byom.git && cd agy-byom
make install-local                                   # build and install to ~/.local/bin/agy-byom
agy-byom install --sync                              # service + Antigravity integration
agy-byom install-plugin --source ./plugin            # the plugin from your checkout
# or run in the foreground without a service:
agy-byom serve                                       # gateway on 127.0.0.1:24180, Ctrl+C to stop
```

**Configure.** Everything lives in one vault, `config.json`:

| | Linux | macOS | Windows |
|---|---|---|---|
| Config vault | `~/.config/agy-byom/config.json` | `~/Library/Application Support/agy-byom/config.json` | `%AppData%\agy-byom\config.json` |

Set `AGY_BYOM_CONFIG_DIR` to move it. Change it through BYOM Studio (`http://127.0.0.1:24180/studio`, loopback only), the CLI (`agy-byom add-provider`, `settings`, `chatgpt`, `export-config` / `import-config`), or by editing `config.json` and then reloading or restarting the gateway. See [Usage](#usage).

**Control.**

```bash
agy-byom status                # live gateway status
agy-byom doctor                # health, sync state and a live probe per model
agy-byom verify                # will my models show up? (App and CLI)
agy-byom fix                   # repair what is safe to repair
agy-byom update                # SHA-256 verified self-update (keeps your config)
agy-byom uninstall [--purge]   # remove the service and every setting it added; --purge also deletes the vault
```

| Service | Linux | macOS | Windows |
|---|---|---|---|
| Runs as | `systemd --user` unit `agy-byom.service` | LaunchAgent `io.agy.byom` | Startup entry `agy-byom.vbs` |
| Status / logs | `systemctl --user status agy-byom.service`, `journalctl --user -u agy-byom.service -n 50 --no-pager` | `launchctl print gui/$(id -u)/io.agy.byom`, log `~/Library/Logs/agy-byom.log` | `agy-byom status` |

More per-OS detail: [docs/CROSS_PLATFORM.md](docs/CROSS_PLATFORM.md).

</details>

**2. Add a model** (pick one)

```bash
# API key (any preset: `agy-byom presets`); the key is read from an env var, not typed into history
export OPENROUTER_API_KEY="sk-or-..."
agy-byom add-provider --preset openrouter --api-key-env OPENROUTER_API_KEY \
  --model anthropic/claude-sonnet-4.5 --sync

# ChatGPT subscription (opens a browser sign-in)
agy-byom chatgpt login && agy-byom chatgpt models --add --sync

# Local runtime (Ollama, LM Studio, vLLM, llama.cpp)
agy-byom detect-local --add --sync
```

Prefer clicking? Open **BYOM Studio** in Antigravity (or `http://127.0.0.1:24180/studio`) → **Connect**.

**3. Restart Antigravity and pick your model**

Quit Antigravity completely and reopen it, then choose a `byom/...` model in the model picker. For the CLI, run `agy-byom agy` (a new `agy` session already wired to the gateway); plain `agy` needs extra setup, see the [FAQ](docs/FAQ.md#my-models-do-not-show-up).

### Verify it works

Run `agy-byom doctor`. A healthy install shows a running gateway, in-sync Antigravity settings and one passing probe per model:

```text
[Gateway]          ✓ Running at http://127.0.0.1:24180
[Antigravity App]  ... (inSync=true, synced=3, pending=0)
  ✓ Probe <provider>/<model> OK (746ms)
```

Then run `agy-byom verify`. It checks the chain that fills the picker and tells you what to do where it breaks:

- **Antigravity App and IDE:** whether the running `language_server` got the gateway URL (Linux), whether it then asked the gateway for the model catalog, whether Google answered, and how many BYOM entries the gateway added. The gateway keeps this record in memory only (client name, time, status, count; no prompts or credentials). The picker itself cannot be read from outside.
- **`agy` CLI:** it runs `agy models` itself, once through the gateway environment and once exactly as your shell would run it.

It reads state only, so it costs no tokens.

```text
[Picker (agy CLI)] 1.5.31
  ✓ through the gateway environment: 49 BYOM entries listed, all 9 enabled models found
  ✓ as typed in this shell        : 49 BYOM entries listed, all 9 enabled models found
```

Then check the two things you will actually see:

1. **The model is listed**: in the Antigravity picker, or for the CLI `agy models` shows `byom/...` entries (`agy-byom verify` checks this for the CLI).
2. **A request goes through**: send "hi" to that model; **BYOM Studio → Usage** counts the request.

If either check fails, the [FAQ](docs/FAQ.md) covers the usual causes (model missing from the picker, plain `agy`, provider errors, proxies).

## Account safety and Antigravity Terms

Section 6 of [Antigravity's Additional Terms](https://antigravity.google/terms/) bans wrappers that extract Google OAuth tokens or piggyback on Antigravity quota from outside the official client; enforcement is scoped to Antigravity / Gemini CLI / Code Assist, not your wider Google Account. `agy-byom` runs in the opposite direction:

- **Official client only.** You stay inside the official App 2.0 / IDE / CLI. `Antigravity.app`, `app.asar`, and `language_server` are never modified, so official updates keep working.
- **No Google tokens touched.** Google OAuth tokens are never read, stored, or exported; native Gemini and Claude requests pass straight through with your normal session.
- **Your models come in, nothing goes out.** It brings your own models *in* (API keys, local GPUs, ChatGPT accounts), taking load off your Google quota instead of pulling quota out.
- **Loopback only.** All traffic stays on loopback (`127.0.0.1:24180`); credentials live in a `0600` local file, prompts are never logged to disk, and `agy-byom uninstall` removes every setting it added (one-time `.agy-byom.bak` backups are kept).

## Highlights

- **Any provider protocol:** Anthropic Messages, OpenAI Chat Completions and OpenAI Responses, with prompt-cache breakpoints and thinking support.
- **Multi-account ChatGPT pool** (Free, Plus, Pro): rotation, automatic 429 cooldown, live per-account quota bars.
- **Kiro subscription:** browser sign-in or session reuse, live credit usage.
- **Orchestrator + Executor + `/swarm`:** mix your models with native ones; a server-side replay cache avoids cross-model `INVALID_THOUGHT_SIGNATURE` errors.
- **Opt-in subagent routing** for 9 subagent modes, and `max` / `ultra` thinking efforts.
- **Local LLMs:** auto-detect Ollama, LM Studio, vLLM and llama.cpp; real tool-call tests; read-only MCP telemetry.
- **Per-model control:** system prompt, compaction effort and per-million-token pricing (cost figures are estimates, not invoices).
- **Redacted config export / import** and unified provider presets.

## Screenshots

### Per-provider usage and live ChatGPT account quotas (`Usage` tab)

Click any provider to inspect requests, cache hit rate, latency, tokens, and live per-account ChatGPT quotas with reset countdowns.

<p align="center">
  <img src="docs/images/byom-studio-usage-gpt.png" alt="BYOM Studio Usage tab expanded on ChatGPT Subscription showing two connected ChatGPT accounts with 100% and 42% remaining quota bars and reset timers" width="560" />
</p>

### BYOM Studio (`Models` tab)

Native Antigravity theme, instant on/off switches, search, quick probe, and provider grouping.

<p align="center">
  <img src="docs/images/byom-studio-models.png" alt="BYOM Studio Models tab showing Minimax, Qwen, and ChatGPT Subscription models with instant switches, Test, and Configure buttons" width="680" />
</p>

### Custom models in both Orchestrator and Executor settings

Pick any BYOM model (with thinking effort levels) for either slot, right alongside native Gemini and Claude.

<p align="center">
  <img src="docs/images/orchestrator-executor.png" alt="Antigravity Orchestrator Settings with GPT-6-Luna High as Orchestrator and Qwen 4 Max High selected in Executor with thinking effort options" width="760" />
</p>

### Running custom models inside Antigravity Swarm

Use BYOM models such as `byom/gpt-6-luna` inside `/swarm` alongside native Orchestrator workers.

<p align="center">
  <img src="docs/images/swarm-byom.png" alt="Antigravity Swarm panel showing byom/gpt-6-luna coordinator running with gemini-pro-orchestrator-neon workers" width="720" />
</p>

## Install & update

Install and update use the same command: see [Install in one command](#install-in-one-command). Your config is kept.

- **What the installer does:** downloads the release binary, verifies its SHA-256 against `SHA256SUMS.txt` (aborts on mismatch unless `AGY_BYOM_SKIP_CHECKSUM=1`), registers the user service (`systemd --user` on Linux, `LaunchAgent` on macOS, Startup on Windows), installs the BYOM Studio plugin and syncs the App, IDE and CLI. It never patches Antigravity files.
- **npm installer:** no dependencies and no install scripts; nothing is written outside the install directory before the checksum passes; `--binary-only` stops after the verified download. Details: [packages/npm/agy-byom](packages/npm/agy-byom/README.md).
- **macOS:** add `~/.local/bin` to `PATH` once: `echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc && source ~/.zshrc`. Service, hook or TLS issues: [docs/TROUBLESHOOTING_MACOS.md](docs/TROUBLESHOOTING_MACOS.md).
- **Windows:** `get.ps1` stops running `agy-byom` processes and stages locked binaries as `agy-byom.exe.old` before swapping.
- **Windows, normal launch:** Windows has no login shell for Antigravity to read, so the installer writes `CLOUD_CODE_URL`, `GOOGLE_GEMINI_BASE_URL`, `AICODE_ENDPOINT_URL` (and `GEMINI_API_KEY=agy-byom-local` when no key is set) to your user environment. The App, the IDE and `agy` then use the gateway when started from the Start menu, the taskbar or a new terminal; native models pass through to Google. Values you set yourself are kept. Like the Linux/macOS hook, they are only there while the gateway runs: the gateway writes them when it starts and removes them when it stops, so Antigravity opened while it is stopped works as if agy-byom were not installed. `agy-byom uninstall` removes the variables; `AGY_BYOM_NO_USER_ENV=1` before `agy-byom sync-antigravity` opts out.

**Self-updater** (SHA-256 verified; swaps the binary, refreshes the plugin, re-syncs Antigravity, restarts the service):

- **CLI:** `agy-byom update` with `--check`, `--yes`, `--force`, `--json`. `--repo owner/repo` overrides the source and prints a warning, because third-party binaries are not signed by the official project.
- **Studio:** **Advanced → Version & updates** → **Check now** / **Update now**. Studio always uses the official repository.
- **Settings:** `update.mode` (`notify` by default, or `off`) and `update.checkIntervalHours` (default `6`, range `1–168`); `AGY_BYOM_NO_UPDATE_CHECK=1` disables checks. Release builds refresh an installed plugin on `agy-byom serve` startup when the versions differ.

## Usage

1. **Open Antigravity.** If it is already running, **quit it completely and reopen it** so it picks up the gateway.
2. **Open BYOM Studio** from Antigravity's **Plugins**, or in a browser at `http://127.0.0.1:24180/studio` (loopback only).
3. **Connect your models** in the **Connect** tab:
   - **ChatGPT (Free, Plus, Pro):** **+ Add account** (or **Import `~/.codex`**) → **Fetch & add models**. Add several accounts for **automatic rotation**; **Usage** shows each account's live quota.
   - **Kiro:** **+ Sign in to Kiro** (Google, GitHub, AWS Builder ID or IAM Identity Center), reuse a `kiro-cli` / Kiro IDE sign-in, or paste a `ksk_…` key, then **Fetch models**. The card shows the plan and **live credit use**.
   - **Any API provider:** pick a preset (Anthropic, OpenAI, OpenRouter, DeepSeek, Gemini, Groq and [many more](#from-the-cli)), enter the API key (and the Base URL for a custom endpoint), then **Fetch models** and **Test** / **Test tools**.
   - **Local runtimes:** **Detect local** finds **Ollama, LM Studio, vLLM and llama.cpp** running on this machine.
4. **Save & Apply, then reload Antigravity.** Quit it completely and reopen it so the model picker loads your new models; reloading only the window is not enough.
5. **Pick a model and work.** Choose a `byom/...` model in the **model picker**, in **Orchestrator / Executor settings** or in **`/swarm`**. **Models** switches models on and off; **Usage** shows requests, cache hits, latency, tokens and quotas.

### From the CLI

```bash
agy-byom presets --json                               # current provider preset keys
agy-byom detect-local --add --sync --json            # find & add local runtimes
agy-byom add-provider --preset openrouter --api-key-env OPENROUTER_API_KEY \
  --model anthropic/claude-sonnet-4.5 --sync --json  # secrets via env, not shell history
agy-byom test-tools --provider openrouter --model anthropic/claude-sonnet-4.5 --json
agy-byom chatgpt login && agy-byom chatgpt models --add --sync
agy-byom doctor --json                               # health, sync state, live probes
agy-byom update --check --json                       # check GitHub Releases without installing
agy-byom update --yes --json                         # SHA-256 verified self-update + plugin refresh + restart
agy-byom export-config --format json --out config-export.json
agy-byom import-config --file config-export.json --mode merge --sync
```

Run `agy-byom presets --json` for the full list. It includes Anthropic, OpenAI, OpenRouter, AI/ML API, UnderSky, DeepSeek, Groq, Together, Fireworks, Gemini, Qwen/DashScope, Z.ai, Kimi, Kiro, Ollama, LM Studio, vLLM, llama.cpp, ChatGPT, NVIDIA, Mistral/Codestral, Cerebras, SambaNova, SiliconFlow, Novita, Hugging Face, xAI, MiniMax, OpenCode and Workers AI. Supply `--model` when a preset has no default, and `--account-id` for Workers AI.

### Multiple ChatGPT workspaces with one email (Codex)

Choose **Add account** in Studio or run `agy-byom chatgpt login` once per workspace. Select the intended personal or Team workspace on the OpenAI authorization page. When OpenAI supplies distinct workspace IDs, the same member can keep both logins. Members of the same Team also get separate entries. Signing in again or running `agy-byom chatgpt import-codex` for the same member and workspace updates that entry in place, keeping its local ID, label, order and enabled state.

Run `agy-byom chatgpt status` and copy the **full local ID** into `ID` below. The short `#tag` is for display only. A local label (up to 64 characters) helps distinguish entries even if no workspace name is available.

```bash
agy-byom chatgpt label --account "$ID" --label "Engineering"
# agy-byom chatgpt label --account "$ID" --label ""  # clear the label
# agy-byom chatgpt login --account "$ID"             # reauthorize this entry only
```

New entries join the pool enabled. An unpinned pool can send conversation history to another workspace on rotation or retry. `agy-byom chatgpt models --add --sync --account "$ID"` pins **only this provider** to one account. `chatgpt use` changes the active account, not the pin; `chatgpt models --add` without `--account` restores pool mode.

**A pin is not a global isolation policy.** For example, after a 429 the gateway can fall back to another enabled provider pinned to a different Team. To restrict where conversations go, disable global fallback (`routing.fallbackEnabled: false`) and review other providers and automatic routes. Clearing the fallback order alone is not enough.

If an older entry has a known member but no workspace ID, reauthorize it and select its original workspace. A known mismatch stops the update. If the member is unknown, use **Add account** with a fully identified login instead of overwriting the old entry. Check the new ID and provider pins before retiring the old entry. If the old entry already names the same workspace but lacks a member, sign-in can still be blocked. Verify its pins and remove it only if unused, then sign in again. Do not share the store with an older gateway.

## Optional outbound proxy

Set **BYOM Studio → Advanced → Outbound proxy**, or add `proxyUrl` under `server` in `config.json` (for example, `"proxyUrl": "http://proxy.example.net:8080"`). Supported schemes are `http://`, `https://`, `socks5://`, and `socks5h://`. Go treats both SOCKS schemes the same: the proxy resolves the destination hostname.

The setting covers the gateway's shared upstream client and `agy-byom chatgpt` commands. It does not configure separate clients such as the updater, or Antigravity's own network settings. A configured URL takes precedence over `HTTP_PROXY` and `HTTPS_PROXY`; leaving it blank falls back to Go's proxy environment settings. Loopback destinations always connect directly, and `NO_PROXY` can exclude additional destinations (including host-and-port rules and IP ranges).

**Save & Apply** updates the proxy without restarting. After a manual config edit, reload the gateway config or restart it. Proxy passwords are masked in Studio and the config API, but are stored in the local config when supplied. Redacted exports omit the entire proxy setting, and imports preserve the current local value.

## CLI commands

All commands take the `agy-byom` prefix:

| Command | Purpose |
|---|---|
| `serve` | Run the loopback gateway (`127.0.0.1:24180`) |
| `presets [--json]` | List available provider preset keys |
| `settings [--proxy-url url\|--clear-proxy] [--fallback-on-statuses list] [--hide\|--unhide provider/model] [--sync] [--json]` | Show or change the outbound proxy, extra fallback statuses and hidden models (`add-provider --hidden` hides new models) |
| `add-provider` / `detect-local [--add] [--sync]` | Add providers / scan local runtimes non-interactively (`--account-id` for Workers AI; `--reasoning on --efforts low,medium,high --default-effort high` for reasoning models without a preset) |
| `export-config` / `import-config` | Export redacted JSON/base64; import with merge or replace |
| `test-tools --provider <id>` | Verify function calling against Antigravity's tool format |
| `chatgpt <login\|import-codex\|status\|label\|models\|pool\|use\|logout>` | Manage ChatGPT OAuth accounts, pool rotation, and models |
| `agy [--model ...]` | Isolated `agy` CLI session routed through the gateway |
| `sync-antigravity [--remove] [--unlock-orchestrator] [--vscode]` | Apply or remove integration across App 2.0, IDE, and CLI |
| `status` / `doctor [--json] [--no-picker]` / `verify [--json]` / `check-update` | Live status, upstream probes, the agy model-picker check, and update check |
| `update [--check] [--yes] [--force] [--repo owner/repo] [--json]` | SHA-256 verified self-update, plugin refresh, and service restart |
| `install` / `uninstall [--purge]` / `install-plugin` | Manage the service, integrations, and Studio plugin |
| `mcp` | Strictly read-only stdio MCP server (`byom_status`, `byom_stats`, `byom_routes`, `byom_models`) |

## Optional VS Code Antigravity extension support

The `google.google-antigravity` extension in Visual Studio Code (stable and Insiders) starts `~/.gemini/bin/agy --hub` and passes it the shell environment that VS Code resolves at startup. This **off-by-default** setting extends the env hook so that environment contains the gateway variables. Enable it (pick one):

- **CLI:** `agy-byom install --sync --vscode` or `agy-byom sync-antigravity --vscode` (`--vscode=false` disables).
- **Config:** `antigravity.vscodeExtension: true` in the config vault.

Quit VS Code completely (`Cmd+Q` / `Alt+F4`) and reopen it: VS Code resolves the shell environment only at startup, so Reload Window is not enough.

> [!WARNING]
> VS Code shares the resolved environment with its whole Extension Host, so other extensions can also read `CLOUD_CODE_URL`, `GOOGLE_GEMINI_BASE_URL`, `AICODE_ENDPOINT_URL`, `GEMINI_API_KEY` (`agy-byom-local`) and `SSL_CERT_FILE`. Integrated terminals are still scrubbed, and other VS Code forks (Cursor, Windsurf) are never matched. The `agy` CLI has no flag or setting for these values, so the environment is the only way to reach it.

## Architecture

```mermaid
flowchart LR
    A["Antigravity App 2.0 / IDE / CLI"] -->|"Gemini wire"| B["agy-byom (127.0.0.1:24180)"]
    A -->|"CloudCode / AICode"| C["Catalog + Orchestrator & Executor Roles"]
    B --> D["Guardrails + Smart Router"]
    D --> E["Protocol Translator + ReplayCache\n(Anthropic / OpenAI Chat / Responses)"]
    E -->|"HTTPS + SSRF guard"| F["Your API Keys / Local LLMs / ChatGPT Pool"]
    C -.->|"Direct OAuth passthrough"| G["Native Google / Claude / GPT"]
    B --> H["BYOM Studio (Models · Usage · Connect · More · Advanced) + MCP"]
```

Technical details, security controls, and protocol invariants: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) and [docs/CROSS_PLATFORM.md](docs/CROSS_PLATFORM.md).

## Build from source & contributing

Requires Go 1.26+.

```bash
git clone https://github.com/minhdevtry/agy-byom.git && cd agy-byom

make sync-plugin        # compile Studio src/ -> ui.html and mirror plugin/ into internal/plugin/dist/ (excludes src/)
make check              # gofmt, Studio i18n check, plugin diff, go vet, JS + shell syntax
make cross              # cross-compile release binaries + SHA256SUMS.txt into dist/
```

To build and run your checkout, see **Run from source** under *Quickstart → 1. Install*. `make cross` runs `make sync-plugin` for you. After upgrading the binary, re-run `agy-byom install` (or `agy-byom sync-antigravity`) to regenerate the shell hook from the new code.

**Pull requests are welcome** — provider presets, protocol fixes, diagnostics, and UI improvements:

1. Fork the repository and branch from `main`.
2. Run `make sync-plugin && make check && go test -race -count=1 ./...` before opening the pull request.
3. Keep pull requests focused and include tests for protocol, auth, or sync changes.

For bug reports (GitHub, email, or via your AI agent), see [docs/BUG_REPORTING.md](docs/BUG_REPORTING.md) and [LLM_GUIDE.md](LLM_GUIDE.md).

## Contributors

Thank you to everyone who contributed code, diagnostics and bug reports. The community keeps growing, and every contribution shows up here.

<a href="https://github.com/minhdevtry/agy-byom/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=minhdevtry/agy-byom" alt="agy-byom contributors" />
</a>

<sub>Avatar wall by [contrib.rocks](https://contrib.rocks); it lists people with commits. Reporters and reviewers are credited below.</sub>

Want to join them? Read [Build from source & contributing](#build-from-source--contributing); small fixes, docs and bug reports all count.

<details>
<summary><strong>Who did what</strong></summary>

- [MinhBienK2](https://github.com/MinhBienK2) — opt-in Orchestrator/Executor support ([PR #1](https://github.com/minhdevtry/agy-byom/pull/1))
- [Talya1412](https://github.com/Talya1412) — `antigravity.extraOrchestrators` ([PR #3](https://github.com/minhdevtry/agy-byom/pull/3)), extended `max`/`ultra` thinking efforts & 979-slot catalog support ([PR #13](https://github.com/minhdevtry/agy-byom/pull/13)), opt-in per-subagent mode routing & Studio controls ([PR #14](https://github.com/minhdevtry/agy-byom/pull/14)), expanded presets, paginated discovery, redacted transfer, pricing/context controls, `byom_models`, & Windows hardening ([PR #18](https://github.com/minhdevtry/agy-byom/pull/18)), verified self-updater, plugin rollback/priority, `Store.Reload`, partial pricing, & bilingual EN/VI Studio ([PR #27](https://github.com/minhdevtry/agy-byom/pull/27)), in-app confirm dialogs for BYOM Studio ([PR #28](https://github.com/minhdevtry/agy-byom/pull/28)), and OpenCode Go session headers & cross-OS CI fixes ([PR #32](https://github.com/minhdevtry/agy-byom/pull/32))
- [lorianlee98-spec](https://github.com/lorianlee98-spec) — cacheable GPT-6.2 Codex `developer` system-prompt prefix ([PR #17](https://github.com/minhdevtry/agy-byom/pull/17)), real per-model BYOM context windows in Antigravity ([PR #40](https://github.com/minhdevtry/agy-byom/pull/40)), and ChatGPT cache affinity & GPT-6.2+ Codex prefix ([PR #48](https://github.com/minhdevtry/agy-byom/pull/48))
- [monkira99](https://github.com/monkira99) — Kiro subscription provider, sign-in, credits, and browser `/studio` ([PR #6](https://github.com/minhdevtry/agy-byom/pull/6))
- [HuyVibeCode](https://github.com/HuyVibeCode) — CloudCode upstream catalog pinning diagnosis ([Issue #4](https://github.com/minhdevtry/agy-byom/issues/4))
- [DoNguyenHoangNhan](https://github.com/DoNguyenHoangNhan) — native Gemini routing, Google AI Studio preset, and picker diagnostics ([Issue #5](https://github.com/minhdevtry/agy-byom/issues/5))
- [Svarkovsky](https://github.com/Svarkovsky) — `voice-rap` gRPC TLS diagnostics and test matrix ([Issue #7](https://github.com/minhdevtry/agy-byom/issues/7))
- [dangtai111325](https://github.com/dangtai111325) — DeepSeek Executor Anthropic Messages HTTP 400 diagnosis ([Issue #15](https://github.com/minhdevtry/agy-byom/issues/15))
- [alcantaraw](https://github.com/alcantaraw) — opt-in OpenAI-compatible `reasoning_content` Preserve Thinking proposal ([Issue #16](https://github.com/minhdevtry/agy-byom/issues/16)), and hidden models, configurable fallback statuses & fallback-storm guards ([PR #37](https://github.com/minhdevtry/agy-byom/pull/37))
- [Bascter-Main](https://github.com/Bascter-Main) — configurable outbound proxy `server.proxyUrl` ([PR #30](https://github.com/minhdevtry/agy-byom/pull/30))
- [Dev-priyaa](https://github.com/Dev-priyaa) — Windows PowerShell 5.1 `get.ps1` and CRLF launcher fixes ([PR #35](https://github.com/minhdevtry/agy-byom/pull/35))
- [Lookoff-AIMLAPI](https://github.com/Lookoff-AIMLAPI) — AI/ML API provider preset ([PR #33](https://github.com/minhdevtry/agy-byom/pull/33))
- [underskyapp](https://github.com/underskyapp) — UnderSky provider preset ([PR #65](https://github.com/minhdevtry/agy-byom/pull/65))
- [ThucVan](https://github.com/ThucVan) — CloudCode `429` fallback to the secondary host ([PR #39](https://github.com/minhdevtry/agy-byom/pull/39))
- [GoodlPlus](https://github.com/GoodlPlus) — Gemini tool-call signatures over Chat Completions ([PR #41](https://github.com/minhdevtry/agy-byom/pull/41))
- [G0-0000](https://github.com/G0-0000) — `add-provider` reasoning/effort flags ([PR #43](https://github.com/minhdevtry/agy-byom/pull/43)), label-keyed `customModels` for agy 1.5.30+ ([PR #49](https://github.com/minhdevtry/agy-byom/pull/49)) and extended OpenAI thinking efforts ([PR #44](https://github.com/minhdevtry/agy-byom/pull/44))
- [merterenturkucu](https://github.com/merterenturkucu) — brand and provider icons in the model picker ([PR #81](https://github.com/minhdevtry/agy-byom/pull/81))
- [JIUSHIQINGSHAN](https://github.com/JIUSHIQINGSHAN) — `HTTP_PROXY` upstream transport proposal and regression test ([PR #38](https://github.com/minhdevtry/agy-byom/pull/38))
- [khoalx18](https://github.com/khoalx18) — OpenCode Go `MissingSessionID` diagnosis ([Issue #31](https://github.com/minhdevtry/agy-byom/issues/31))
- [NVUAcademy](https://github.com/NVUAcademy) — Windows PowerShell 5.1 installer diagnosis ([Issue #34](https://github.com/minhdevtry/agy-byom/issues/34))
- [truongtv22](https://github.com/truongtv22) — opt-in VS Code Antigravity extension routing ([PR #53](https://github.com/minhdevtry/agy-byom/pull/53))
- [jinfeng0109](https://github.com/jinfeng0109) — `/fork` BYOM model-picker regression report ([#52](https://github.com/minhdevtry/agy-byom/issues/52))

</details>

## Author, contact & license

- **Author & maintainer:** [minhdevtry](https://github.com/minhdevtry) (`https://github.com/minhdevtry`) · Facebook: [facebook.com/minhdevtry](https://facebook.com/minhdevtry)
- **Bug reports without GitHub:** email `minhdevtry+bug@gmail.com` — see [docs/BUG_REPORTING.md](docs/BUG_REPORTING.md)
- **Distribution:** prebuilt Linux, macOS, and Windows binaries on [GitHub Releases](https://github.com/minhdevtry/agy-byom/releases) with `SHA256SUMS.txt`; free to use, modify, package, and redistribute under the MIT License (retain the original copyright notice and license file).
- **License:** [MIT](LICENSE)