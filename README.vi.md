<p align="center">
  <img src="docs/images/logo.png" alt="Logo agy-byom" width="128" height="128" />
</p>

<h1 align="center">AGY-BYOM</h1>

<p align="center">
  <strong>Mang model của riêng bạn vào Google Antigravity.</strong><br />
  Dùng <strong>tài khoản ChatGPT</strong> (Free, Plus, Pro), <strong>Kiro</strong>, <strong>Anthropic</strong>, mọi <strong>API tương thích OpenAI hay Anthropic</strong>, <strong>Ollama</strong> và <strong>LM Studio</strong> ngay trong danh sách model, Orchestrator, Executor và <code>/swarm</code> của <strong>Google Antigravity</strong>, trên App, IDE và CLI.
</p>

<p align="center">
  <a href="https://github.com/minhdevtry/agy-byom/actions/workflows/ci.yml"><img src="https://github.com/minhdevtry/agy-byom/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="https://github.com/minhdevtry/agy-byom/releases/latest"><img src="https://img.shields.io/github/v/release/minhdevtry/agy-byom?sort=semver" alt="Bản phát hành mới nhất" /></a>
  <a href="https://www.npmjs.com/package/agy-byom"><img src="https://img.shields.io/npm/v/agy-byom?logo=npm" alt="Phiên bản npm" /></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/minhdevtry/agy-byom?logo=go" alt="Phiên bản Go" /></a>
  <img src="https://img.shields.io/badge/platforms-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey.svg" alt="Nền tảng: Linux, macOS, Windows" />
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="Giấy phép: MIT" /></a>
  <a href="#tự-build-từ-mã-nguồn--đóng-góp"><img src="https://img.shields.io/badge/PRs-welcome-brightgreen.svg" alt="Hoan nghênh pull request" /></a>
  <a href="https://github.com/minhdevtry/agy-byom/graphs/contributors"><img src="https://img.shields.io/github/contributors/minhdevtry/agy-byom" alt="Người đóng góp" /></a>
  <a href="https://github.com/minhdevtry/agy-byom/stargazers"><img src="https://img.shields.io/github/stars/minhdevtry/agy-byom?style=social" alt="Sao trên GitHub" /></a>
</p>

<p align="center">
  <a href="README.md">English</a> ·
  <strong>Tiếng Việt</strong> ·
  <a href="README.zh-CN.md">简体中文</a> ·
  <a href="LLM_GUIDE.md">Dành cho LLM / AI agent</a>
</p>

<p align="center">
  <a href="#cài-đặt-chỉ-một-lệnh">Cài đặt</a> ·
  <a href="#tổng-quan">Tổng quan</a> ·
  <a href="#vì-sao-chọn-agy-byom">Vì sao</a> ·
  <a href="#mở-khóa-orchestrator-và-swarm">Orchestrator &amp; /swarm</a> ·
  <a href="#bắt-đầu-nhanh">Bắt đầu nhanh</a> ·
  <a href="#cách-dùng">Cách dùng</a> ·
  <a href="#câu-hỏi-thường-gặp">FAQ</a> ·
  <a href="#an-toàn-tài-khoản-và-điều-khoản-antigravity">Bảo mật</a> ·
  <a href="#tự-build-từ-mã-nguồn--đóng-góp">Đóng góp</a>
</p>

---

## Cài đặt chỉ một lệnh

**Mọi hệ điều hành có Node.js 18+** (khuyên dùng):

```bash
npx -y agy-byom@latest install
```

**Linux / macOS** (không cần Node.js):

```bash
curl -fsSL https://raw.githubusercontent.com/minhdevtry/agy-byom/main/get.sh | bash
```

**Windows** (cách dự phòng bằng PowerShell khi chưa có Node.js — nếu phần mềm diệt virus chặn `irm | iex` hoặc file `.ps1`, hãy dùng lệnh `npx` ở trên):

```powershell
irm https://raw.githubusercontent.com/minhdevtry/agy-byom/main/get.ps1 | iex
```

Tải bản phát hành cho đúng hệ điều hành, **kiểm SHA-256**, cài service nền và phần tích hợp Antigravity, rồi cài plugin. **Trình cài qua npm còn tự thêm `agy-byom` vào PATH và tự tải lại Antigravity đang chạy** (`--no-restart` để bỏ qua bước tải lại). Muốn cập nhật thì chạy lại; cấu hình được giữ nguyên. Có gì lạ? `agy-byom verify`, rồi `agy-byom fix`, rồi `agy-byom report`.

## Tổng quan

**agy-byom là một plugin cho Antigravity**, dùng đúng cách chính thức dưới dạng sidecar plugin. Nó chạy một gateway cục bộ để đưa API key hoặc gói đăng ký của bạn vào Antigravity App, IDE và CLI: ChatGPT (Free, Plus, Pro), Kiro, Anthropic, và mọi endpoint tương thích OpenAI, OpenAI Responses hay Anthropic, dù là dịch vụ trên mạng hay chạy cục bộ (OpenRouter, DeepSeek, Ollama, LM Studio, vLLM, llama.cpp và nhiều hơn). Nó không động tới model gốc hay tài khoản Google của bạn, và còn mở khóa được tính năng điều phối Orchestrator và `/swarm`. **`agy-byom` không bao giờ patch các file của ứng dụng Antigravity (`Antigravity.app`, `app.asar`, `language_server`)**, mọi thứ chỉ nằm trên `127.0.0.1:24180`, và bản cập nhật vào gọn gàng như một gateway + plugin bên ngoài, không cần build lại ứng dụng.

<p align="center">
  <img src="docs/images/byom-studio-usage.jpg" alt="Danh sách model Antigravity với các mức thinking của GPT-6-Luna ở bên trái; tab Usage của BYOM Studio hiển thị Minimax, Qwen và 2 tài khoản ChatGPT OAuth kèm thanh quota trực tiếp ở bên phải" width="840" />
  <br />
  <em>Danh sách model với các mức thinking của BYOM (trái) và tab Usage của BYOM Studio kèm quota trực tiếp từng tài khoản ChatGPT (phải).</em>
</p>

## Vì sao chọn agy-byom?

| | |
|---|---|
| **Một lệnh, an toàn mặc định** | Cài và cập nhật có kiểm checksum, giữ nguyên cấu hình. Không gửi gì đi đâu trừ khi bạn chủ động gửi báo cáo. |
| **Sống sót qua các bản cập nhật Antigravity** | Không patch `Antigravity.app`, `app.asar` hay `language_server`: chỉ là shell hook và sidecar plugin chính thức, nên chữ ký code và trình tự cập nhật vẫn chạy bình thường. |
| **Đăng nhập Google không bị đụng tới** | Token Google OAuth không bao giờ bị đọc, lưu hay trích xuất. Chỉ model của riêng bạn được đưa *vào* ứng dụng chính thức. |
| **Nhiều provider, giao thức thật** | Anthropic Messages (prompt-cache), OpenAI Chat Completions và Responses, nhóm nhiều tài khoản ChatGPT, Kiro, Gemini và runtime cục bộ như Ollama. |
| **Mở khóa Orchestrator và `/swarm`, kể cả tài khoản free** | Thêm một Orchestrator chạy bằng model của chính bạn, nên Orchestrator và `/swarm` chạy mà không tốn quota model của Google. [Cách bật](#mở-khóa-orchestrator-và-swarm) |
| **Biết chỗ nào đang hỏng** | `verify` kiểm cả chuỗi điền danh sách model, cho App lẫn CLI; `fix` và `report` lo phần còn lại. |
| **Cộng đồng đóng góp ngày càng đông** | Xem [những người đóng góp](#người-đóng-góp) bên dưới. |

## Mở khóa Orchestrator và `/swarm`

Một số tier tài khoản Antigravity không có model Orchestrator gốc. agy-byom có thể thêm một Orchestrator chạy bằng **model của chính bạn**, nên Orchestrator và `/swarm` chạy trên bất cứ thứ gì bạn đã kết nối, không tốn quota model của Google và không đọc token Google OAuth nào. Tùy chọn này **mặc định tắt**; bật bằng một trong các cách:

- **BYOM Studio** → *Advanced* → **Unlock Orchestrator mode (free tiers)** → *Save & Apply*, rồi khởi động lại Antigravity.
- **CLI:** `agy-byom sync-antigravity --unlock-orchestrator` (`=false` để tắt; cũng có trên `agy-byom install`).
- **Config:** `antigravity.unlockOrchestrator: true` trong config vault.

Khi đó model của bạn đứng đầu danh sách Orchestrator và Executor, model gốc vẫn chọn được.

## Câu hỏi thường gặp

- **Thêm model tùy chỉnh vào Google Antigravity thế nào?** Cài đặt (ở trên), thêm provider rồi khởi động lại Antigravity: [Bắt đầu nhanh](#bắt-đầu-nhanh).
- **Dùng model OpenRouter, DeepSeek, Anthropic hay Ollama trong Antigravity được không?** Được. `agy-byom presets` liệt kê các provider có sẵn; runtime cục bộ tự tìm bằng `agy-byom detect-local`.
- **Dùng tài khoản ChatGPT trong Antigravity được không?** Được: `agy-byom chatgpt login`, hỗ trợ nhiều tài khoản ([chi tiết](#cách-dùng)).
- **Model không hiện trong danh sách của Antigravity.** Chạy `agy-byom verify`, rồi xem [FAQ](docs/FAQ.vi.md#model-không-hiện-trong-danh-sách).
- **Có an toàn cho tài khoản Google không?** Xem [An toàn tài khoản](#an-toàn-tài-khoản-và-điều-khoản-antigravity).

> [!TIP]
> **Bị kẹt?** Xem [FAQ](docs/FAQ.vi.md) trước. **Gặp lỗi?** Xem [hướng dẫn báo lỗi](docs/BUG_REPORTING.md) — GitHub issue, email (không cần tài khoản GitHub), hoặc nhờ thẳng AI agent của bạn. Dành cho AI agent: làm theo [LLM_GUIDE.md](LLM_GUIDE.md) — ưu tiên quyền riêng tư, hoàn toàn tự nguyện, bạn duyệt toàn bộ bản nháp trước khi gửi bất cứ thứ gì.

## Bắt đầu nhanh

**Điều kiện cần**

- Google Antigravity (App 2.x, IDE 2.9+ hoặc CLI `agy`), đã mở và đăng nhập bằng tài khoản Google ít nhất một lần. agy-byom không đụng tới phiên đăng nhập đó.
- Linux, macOS hoặc Windows, có `curl` (Linux/macOS), PowerShell (Windows) hoặc Node.js 18+ (mọi hệ điều hành, cho trình cài `npx`). Không cần cài Go.
- Một nguồn model: API key (OpenRouter, DeepSeek, Anthropic...), tài khoản ChatGPT Subscription, hoặc runtime cục bộ như Ollama.
- Cổng `24180` trên `127.0.0.1` đang trống.

**1. Cài đặt**

Dán đoạn này cho AI agent của bạn (Claude Code, Codex, Cursor, ...):

```text
Đọc https://github.com/minhdevtry/agy-byom rồi cài đặt nó vào máy này, sau đó kiểm tra xem nó chạy đúng chưa.
```

<details>
<summary><strong>Cài bằng tay, chạy từ mã nguồn, cấu hình, điều khiển</strong> (agent của bạn cũng làm theo phần này)</summary>

**Dành cho AI agent: làm theo các bước sau theo thứ tự.** Hỏi người dùng trước mọi bước có đánh dấu *(hỏi)*, không in hay ghi log API key hoặc token, và không tự đóng Antigravity của người dùng.

1. **Kiểm tra điều kiện.** Antigravity đã được cài, đã mở và đăng nhập ít nhất một lần *(hỏi nếu chưa chắc)*. Có Node.js 18+ (`node --version`), hoặc `curl` (Linux/macOS), hoặc PowerShell (Windows). Cổng `24180` trên `127.0.0.1` đang trống.
2. **Cài đặt** bằng lệnh đúng với hệ điều hành ở mục [Cài đặt chỉ một lệnh](#cài-đặt-chỉ-một-lệnh).
3. **Kiểm tra.** `agy-byom doctor` phải cho thấy gateway đang chạy và `inSync=true`. Nếu báo `agy-byom: command not found`, thêm `~/.local/bin` vào `PATH` (Linux/macOS, [chi tiết macOS](docs/TROUBLESHOOTING_MACOS.md)) hoặc gọi binary bằng đường dẫn đầy đủ.
4. **Thêm model** *(hỏi nguồn nào: API key, ChatGPT, Kiro hay runtime cục bộ)* bằng các lệnh ở bước 2 bên dưới. Key để trong biến môi trường và truyền bằng `--api-key-env`, không gõ vào lịch sử shell.
5. **Tải lại Antigravity** *(hỏi)*: thoát hẳn rồi mở lại, vì nó chỉ đọc shell hook lúc khởi động.
6. **Kiểm tra lại.** `agy-byom verify`. Nếu lỗi, chạy `agy-byom fix`; vẫn lỗi thì `agy-byom report` soạn báo cáo đã che thông tin nhạy cảm. Không gửi gì khi người dùng chưa duyệt, xem [LLM_GUIDE.md](LLM_GUIDE.md).

**Cài bằng tay, không dùng script cài đặt** (ví dụ Linux x86-64; chọn file đúng hệ điều hành và CPU ở [Releases](https://github.com/minhdevtry/agy-byom/releases/latest)):

```bash
curl -fsSLO https://github.com/minhdevtry/agy-byom/releases/latest/download/agy-byom-linux-amd64
curl -fsSLO https://github.com/minhdevtry/agy-byom/releases/latest/download/SHA256SUMS.txt
sha256sum -c --ignore-missing SHA256SUMS.txt          # macOS: shasum -a 256 -c --ignore-missing SHA256SUMS.txt
mkdir -p ~/.local/bin && install -m 755 agy-byom-linux-amd64 ~/.local/bin/agy-byom
agy-byom install --sync && agy-byom install-plugin
```

**Chạy từ mã nguồn** (Go 1.26+):

```bash
git clone https://github.com/minhdevtry/agy-byom.git && cd agy-byom
make install-local                                   # build và cài vào ~/.local/bin/agy-byom
agy-byom install --sync                              # service + tích hợp Antigravity
agy-byom install-plugin --source ./plugin            # plugin lấy từ bản checkout của bạn
# hoặc chạy ở foreground, không cần service:
agy-byom serve                                       # gateway ở 127.0.0.1:24180, Ctrl+C để dừng
```

**Cấu hình.** Mọi thứ nằm trong một vault duy nhất, `config.json`:

| | Linux | macOS | Windows |
|---|---|---|---|
| Vault cấu hình | `~/.config/agy-byom/config.json` | `~/Library/Application Support/agy-byom/config.json` | `%AppData%\agy-byom\config.json` |

Đặt `AGY_BYOM_CONFIG_DIR` để đổi nơi lưu. Sửa qua BYOM Studio (`http://127.0.0.1:24180/studio`, chỉ loopback), qua CLI (`agy-byom add-provider`, `settings`, `chatgpt`, `export-config` / `import-config`), hoặc sửa thẳng `config.json` rồi tải lại hay khởi động lại gateway. Xem [Cách dùng](#cách-dùng).

**Điều khiển.**

```bash
agy-byom status                # trạng thái gateway trực tiếp
agy-byom doctor                # sức khỏe, trạng thái đồng bộ và thử trực tiếp từng model
agy-byom verify                # model của tôi có hiện không? (App và CLI)
agy-byom fix                   # sửa những gì an toàn để sửa
agy-byom update                # tự cập nhật có kiểm SHA-256 (giữ cấu hình)
agy-byom uninstall [--purge]   # gỡ service và mọi thiết lập đã thêm; --purge xóa luôn vault
```

| Service | Linux | macOS | Windows |
|---|---|---|---|
| Chạy dưới dạng | unit `systemd --user` tên `agy-byom.service` | LaunchAgent `io.agy.byom` | mục Startup `agy-byom.vbs` |
| Trạng thái / log | `systemctl --user status agy-byom.service`, `journalctl --user -u agy-byom.service -n 50 --no-pager` | `launchctl print gui/$(id -u)/io.agy.byom`, log `~/Library/Logs/agy-byom.log` | `agy-byom status` |

Chi tiết theo hệ điều hành: [docs/CROSS_PLATFORM.md](docs/CROSS_PLATFORM.md).

</details>

**2. Thêm model** (chọn một)

```bash
# API key (mọi preset: `agy-byom presets`); key đọc từ biến môi trường, không gõ vào lịch sử shell
export OPENROUTER_API_KEY="sk-or-..."
agy-byom add-provider --preset openrouter --api-key-env OPENROUTER_API_KEY \
  --model anthropic/claude-sonnet-4.5 --sync

# ChatGPT Subscription (mở trình duyệt để đăng nhập)
agy-byom chatgpt login && agy-byom chatgpt models --add --sync

# Runtime cục bộ (Ollama, LM Studio, vLLM, llama.cpp)
agy-byom detect-local --add --sync
```

Thích bấm chuột hơn? Mở **BYOM Studio** trong Antigravity (hoặc `http://127.0.0.1:24180/studio`) → **Connect**.

**3. Khởi động lại Antigravity và chọn model**

Thoát hẳn Antigravity rồi mở lại, sau đó chọn một model `byom/...` trong danh sách model. Với CLI, chạy `agy-byom agy` (phiên `agy` mới đã nối sẵn vào gateway); lệnh `agy` trơn cần thiết lập thêm, xem [FAQ](docs/FAQ.vi.md#model-không-hiện-trong-danh-sách).

### Kiểm tra đã chạy chưa

Chạy `agy-byom doctor`. Bản cài khỏe sẽ thấy gateway đang chạy, settings Antigravity đã đồng bộ và mỗi model có một dòng probe thành công:

```text
[Gateway]          ✓ Running at http://127.0.0.1:24180
[Antigravity App]  ... (inSync=true, synced=3, pending=0)
  ✓ Probe <provider>/<model> OK (746ms)
```

Tiếp theo chạy `agy-byom verify`. Lệnh này kiểm tra chuỗi đổ model vào danh sách chọn và chỉ cách xử lý ở chỗ bị đứt:

- **Antigravity App và IDE:** tiến trình `language_server` đang chạy có nhận URL của gateway không (Linux), sau đó nó có hỏi gateway danh sách model không, Google có trả lời không, và gateway đã thêm bao nhiêu mục BYOM. Gateway chỉ giữ bản ghi này trong bộ nhớ (tên client, thời điểm, trạng thái, số lần; không có prompt hay thông tin đăng nhập). Bản thân danh sách chọn thì không đọc được từ bên ngoài.
- **CLI `agy`:** tự chạy `agy models`, một lần qua môi trường của gateway và một lần đúng như shell của bạn sẽ chạy.

Lệnh chỉ đọc trạng thái nên không tốn token.

```text
[Picker (agy CLI)] 1.5.31
  ✓ through the gateway environment: 49 BYOM entries listed, all 9 enabled models found
  ✓ as typed in this shell        : 49 BYOM entries listed, all 9 enabled models found
```

Sau đó kiểm hai thứ bạn thực sự nhìn thấy:

1. **Model có trong danh sách**: trong danh sách model của Antigravity, hoặc với CLI thì `agy models` liệt kê các mục `byom/...` (`agy-byom verify` kiểm giúp phần CLI).
2. **Request đi qua gateway**: gửi "hi" tới model đó; **BYOM Studio → Usage** sẽ đếm request này.

Nếu một trong hai không đạt, [FAQ](docs/FAQ.vi.md) giải thích các nguyên nhân thường gặp (model không hiện, `agy` trơn, lỗi từ provider, proxy).

## An toàn tài khoản và Điều khoản Antigravity

Mục 6 trong [Điều khoản bổ sung của Antigravity](https://antigravity.google/terms/) cấm các wrapper trích xuất OAuth token Google hoặc mượn quota Antigravity từ bên ngoài client chính thức; việc xử lý vi phạm chỉ giới hạn ở Antigravity / Gemini CLI / Code Assist, không đụng tới tài khoản Google rộng hơn của bạn. `agy-byom` hoạt động theo chiều ngược lại:

- **Chỉ dùng ứng dụng chính thức.** Bạn vẫn làm việc trong App 2.0 / IDE / CLI chính thức. `Antigravity.app`, `app.asar` và `language_server` không bao giờ bị sửa, nên các bản cập nhật chính thức vẫn hoạt động bình thường.
- **Không đụng token Google.** OAuth token Google không bao giờ bị đọc, lưu hay xuất ra; request Gemini và Claude gốc đi thẳng qua với phiên Antigravity thông thường của bạn.
- **Model của bạn đi vào, không có gì bị lấy ra.** Nó đưa model của chính bạn *vào* (API key riêng, GPU cục bộ, tài khoản ChatGPT), giảm tải cho quota Google thay vì lấy quota ra ngoài.
- **Chỉ chạy trên loopback.** Toàn bộ lưu lượng nằm trên loopback (`127.0.0.1:24180`); credential nằm trong file cục bộ quyền `0600`, prompt không bao giờ được ghi log ra đĩa, và `agy-byom uninstall` gỡ mọi thiết lập đã thêm (bản sao lưu `.agy-byom.bak` một lần được giữ lại).

## Điểm nổi bật

- **Mọi giao thức provider:** Anthropic Messages, OpenAI Chat Completions và OpenAI Responses, có prompt-cache breakpoint và hỗ trợ thinking.
- **Nhóm nhiều tài khoản ChatGPT** (Free, Plus, Pro): xoay vòng, tự cooldown khi gặp 429, thanh quota trực tiếp từng tài khoản.
- **Kiro subscription:** đăng nhập qua trình duyệt hoặc dùng lại phiên có sẵn, xem credit trực tiếp.
- **Orchestrator + Executor + `/swarm`:** trộn model của bạn với model gốc; bộ nhớ replay phía server tránh lỗi `INVALID_THOUGHT_SIGNATURE` giữa các model.
- **Định tuyến subagent tùy chọn** cho 9 chế độ subagent, và mức thinking `max` / `ultra`.
- **LLM cục bộ:** tự dò Ollama, LM Studio, vLLM và llama.cpp; test tool-call thật; MCP telemetry chỉ đọc.
- **Chỉnh theo từng model:** system prompt, compaction effort và giá theo triệu token (số tiền chỉ là ước tính, không phải hóa đơn).
- **Xuất / nhập cấu hình đã che thông tin nhạy cảm** và preset provider hợp nhất.

## Hình ảnh thực tế

### Usage theo provider và quota trực tiếp của từng tài khoản ChatGPT (tab `Usage`)

Bấm vào bất kỳ provider nào để xem số request, tỉ lệ trúng cache, độ trễ, token và quota trực tiếp từng tài khoản ChatGPT kèm đếm ngược reset.

<p align="center">
  <img src="docs/images/byom-studio-usage-gpt.png" alt="Tab Usage của BYOM Studio mở rộng mục ChatGPT Subscription hiển thị 2 tài khoản ChatGPT đã kết nối với thanh quota còn lại 100% và 42% cùng bộ đếm thời gian reset" width="560" />
</p>

### BYOM Studio (tab `Models`)

Theme gốc của Antigravity, công tắc bật/tắt tức thì, ô tìm kiếm, probe nhanh và gom nhóm theo provider.

<p align="center">
  <img src="docs/images/byom-studio-models.png" alt="Tab Models của BYOM Studio hiển thị các model Minimax, Qwen và ChatGPT Subscription kèm công tắc bật/tắt tức thì, nút Test và Configure" width="680" />
</p>

### Model tùy chỉnh trong cả cài đặt Orchestrator và Executor

Chọn bất kỳ model BYOM nào (kèm các mức thinking effort) cho một trong hai slot, ngay cạnh Gemini và Claude gốc.

<p align="center">
  <img src="docs/images/orchestrator-executor.png" alt="Cài đặt Orchestrator của Antigravity chọn GPT-6-Luna High làm Orchestrator và Qwen 4 Max High làm Executor kèm các lựa chọn mức thinking effort" width="760" />
</p>

### Chạy model tùy chỉnh trong Antigravity Swarm

Dùng model BYOM như `byom/gpt-6-luna` bên trong `/swarm` song song với các worker Orchestrator gốc.

<p align="center">
  <img src="docs/images/swarm-byom.png" alt="Panel Swarm của Antigravity hiển thị coordinator byom/gpt-6-luna đang chạy cùng các worker gemini-pro-orchestrator-neon" width="720" />
</p>

## Cài đặt & cập nhật

Cài đặt và cập nhật dùng chung một lệnh: xem [Cài đặt chỉ một lệnh](#cài-đặt-chỉ-một-lệnh). Cấu hình của bạn được giữ nguyên.

- **Trình cài đặt làm gì:** tải binary bản phát hành, kiểm SHA-256 với `SHA256SUMS.txt` (dừng nếu không khớp, trừ khi đặt `AGY_BYOM_SKIP_CHECKSUM=1`), đăng ký service người dùng (`systemd --user` trên Linux, `LaunchAgent` trên macOS, Startup trên Windows), cài plugin BYOM Studio và đồng bộ App, IDE, CLI. Không bao giờ patch file Antigravity.
- **Trình cài qua npm:** không phụ thuộc gói nào, không có script cài đặt; không ghi gì ngoài thư mục cài trước khi checksum đạt; `--binary-only` dừng sau bước tải và kiểm. Chi tiết: [packages/npm/agy-byom](packages/npm/agy-byom/README.md).
- **macOS:** thêm `~/.local/bin` vào `PATH` một lần: `echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc && source ~/.zshrc`. Lỗi service, hook hay TLS: [docs/TROUBLESHOOTING_MACOS.md](docs/TROUBLESHOOTING_MACOS.md).
- **Windows:** `get.ps1` dừng các tiến trình `agy-byom` đang chạy và chuyển binary đang bị khóa thành `agy-byom.exe.old` trước khi thay.
- **Windows, mở bình thường:** Windows không có login shell để Antigravity đọc, nên bộ cài ghi `CLOUD_CODE_URL`, `GOOGLE_GEMINI_BASE_URL`, `AICODE_ENDPOINT_URL` (và `GEMINI_API_KEY=agy-byom-local` khi chưa có key) vào biến môi trường của user. App, IDE và `agy` mở từ Start menu, taskbar hay terminal mới đều đi qua gateway; model gốc vẫn đi thẳng tới Google. Giá trị bạn tự đặt được giữ nguyên. Giống hook trên Linux/macOS, các biến này chỉ có khi gateway đang chạy: gateway ghi khi khởi động và gỡ khi tắt, nên mở Antigravity lúc gateway tắt thì vẫn dùng như chưa cài agy-byom. `agy-byom uninstall` gỡ các biến này; đặt `AGY_BYOM_NO_USER_ENV=1` trước `agy-byom sync-antigravity` để tắt.

**Tự cập nhật** (kiểm SHA-256; thay binary, làm mới plugin, đồng bộ lại Antigravity, khởi động lại service):

- **CLI:** `agy-byom update` với `--check`, `--yes`, `--force`, `--json`. `--repo owner/repo` đổi nguồn và in cảnh báo, vì binary của bên thứ ba không được dự án chính thức ký.
- **Studio:** **Advanced → Version & updates** → **Check now** / **Update now**. Studio luôn dùng repo chính thức.
- **Cài đặt:** `update.mode` (`notify` mặc định, hoặc `off`) và `update.checkIntervalHours` (mặc định `6`, từ `1–168`); `AGY_BYOM_NO_UPDATE_CHECK=1` tắt kiểm tra. Bản release tự làm mới plugin đã cài khi `agy-byom serve` khởi động nếu phiên bản khác nhau.

## Cách dùng

1. **Mở Antigravity.** Nếu nó đang chạy, **thoát hẳn rồi mở lại** để nó nhận gateway.
2. **Mở BYOM Studio** từ mục **Plugins** của Antigravity, hoặc trong trình duyệt tại `http://127.0.0.1:24180/studio` (chỉ loopback).
3. **Kết nối model** ở tab **Connect**:
   - **ChatGPT (Free, Plus, Pro):** **+ Add account** (hoặc **Import `~/.codex`**) → **Fetch & add models**. Thêm nhiều tài khoản để **tự xoay vòng**; **Usage** hiện quota trực tiếp của từng tài khoản.
   - **Kiro:** **+ Sign in to Kiro** (Google, GitHub, AWS Builder ID hoặc IAM Identity Center), dùng lại phiên `kiro-cli` / Kiro IDE, hoặc dán key `ksk_…`, rồi **Fetch models**. Thẻ hiện gói đăng ký và **credit đã dùng trực tiếp**.
   - **Mọi API provider:** chọn preset (Anthropic, OpenAI, OpenRouter, DeepSeek, Gemini, Groq và [nhiều nữa](#dùng-cli)), nhập API key (và Base URL nếu là endpoint riêng), rồi **Fetch models** và **Test** / **Test tools**.
   - **Runtime cục bộ:** **Detect local** tìm **Ollama, LM Studio, vLLM và llama.cpp** đang chạy trên máy.
4. **Save & Apply, rồi tải lại Antigravity.** Thoát hẳn và mở lại để danh sách model nhận model mới; chỉ reload cửa sổ là chưa đủ.
5. **Chọn model và làm việc.** Chọn model `byom/...` trong **danh sách model**, trong **cài đặt Orchestrator / Executor** hoặc trong **`/swarm`**. **Models** bật tắt model; **Usage** hiện số request, cache hit, độ trễ, token và quota.

### Dùng CLI

```bash
agy-byom presets --json                               # danh sách preset provider
agy-byom detect-local --add --sync --json            # tìm & thêm runtime cục bộ
agy-byom add-provider --preset openrouter --api-key-env OPENROUTER_API_KEY \
  --model anthropic/claude-sonnet-4.5 --sync --json  # bí mật qua env, không lưu lịch sử shell
agy-byom test-tools --provider openrouter --model anthropic/claude-sonnet-4.5 --json
agy-byom chatgpt login && agy-byom chatgpt models --add --sync
agy-byom doctor --json                               # sức khỏe, trạng thái sync, probe trực tiếp
agy-byom update --check --json                       # kiểm tra GitHub Releases không cần cài
agy-byom update --yes --json                         # tự cập nhật có xác minh SHA-256 + làm mới plugin + khởi động lại
agy-byom export-config --format json --out config-export.json
agy-byom import-config --file config-export.json --mode merge --sync
```

Chạy `agy-byom presets --json` để xem đầy đủ các preset được hỗ trợ: Anthropic, OpenAI, OpenRouter, AI/ML API, UnderSky, DeepSeek, Groq, Together, Fireworks, Gemini, Qwen/DashScope, Z.ai, Kimi, Kiro, Ollama, LM Studio, vLLM, llama.cpp, ChatGPT, NVIDIA, Mistral/Codestral, Cerebras, SambaNova, SiliconFlow, Novita, Hugging Face, xAI, MiniMax, OpenCode và Workers AI (dùng `--model` nếu preset chưa có model mặc định, và `--account-id` cho Workers AI).

### Nhiều không gian làm việc ChatGPT dùng chung email (Codex)

Chọn **Thêm tài khoản** trong Studio hoặc chạy `agy-byom chatgpt login` cho từng không gian làm việc. Trên trang ủy quyền của OpenAI, chọn không gian cá nhân hoặc Team mong muốn. Khi OpenAI cung cấp ID riêng cho từng không gian, một thành viên có thể lưu nhiều mục. Các thành viên khác nhau trong cùng một Team cũng có mục riêng. Đăng nhập lại hoặc chạy `agy-byom chatgpt import-codex` cho cùng thành viên và cùng không gian chỉ cập nhật mục đó, giữ nguyên ID cục bộ, nhãn, thứ tự và trạng thái bật/tắt.

Chạy `agy-byom chatgpt status` rồi gán **ID cục bộ đầy đủ** của mục cần chọn cho biến `ID` bên dưới. Mã ngắn `#tag` chỉ dùng để hiển thị. Bạn có thể đặt nhãn cục bộ (tối đa 64 ký tự) để phân biệt các mục ngay cả khi không có tên không gian làm việc.

```bash
agy-byom chatgpt label --account "$ID" --label "Kỹ thuật"
# agy-byom chatgpt label --account "$ID" --label ""  # xóa nhãn
# agy-byom chatgpt login --account "$ID"             # chỉ ủy quyền lại mục này
```

Mục mới được bật và thêm vào cuối pool. Nếu không ghim, việc xoay vòng hoặc thử lại có thể gửi lịch sử trò chuyện sang không gian khác. `agy-byom chatgpt models --add --sync --account "$ID"` chỉ ghim tài khoản cho **provider này**. `chatgpt use` chỉ đổi tài khoản đang hoạt động; chạy `chatgpt models --add` mà không có `--account` sẽ đưa provider về chế độ pool.

**Ghim tài khoản không đảm bảo cách ly toàn cục.** Ví dụ, sau lỗi 429, gateway có thể chuyển sang provider khác đã ghim vào Team khác. Để giới hạn nơi nhận hội thoại, hãy tắt dự phòng toàn cục (`routing.fallbackEnabled: false`) và kiểm tra các provider khác cùng các tuyến tự động. Chỉ xóa thứ tự dự phòng là chưa đủ.

Nếu biết thành viên nhưng mục cũ thiếu ID không gian làm việc, hãy ủy quyền lại và chọn đúng không gian ban đầu. Nếu danh tính đã biết không khớp, quá trình cập nhật sẽ dừng. Nếu chưa xác định được thành viên, hãy chọn **Thêm tài khoản** để đăng nhập với đầy đủ thông tin thay vì ghi đè mục cũ. Kiểm tra ID mới và tài khoản đã ghim trước khi xóa mục cũ. Nếu mục cũ đã có cùng ID không gian nhưng thiếu thành viên, đăng nhập vẫn có thể bị chặn. Kiểm tra tài khoản đã ghim và chỉ xóa mục cũ nếu không còn dùng, rồi thử lại. Không dùng chung kho tài khoản với gateway phiên bản cũ.

## Proxy cho kết nối ra ngoài (tùy chọn)

Thiết lập tại **BYOM Studio → Advanced → Outbound proxy**, hoặc thêm `proxyUrl` vào mục `server` trong `config.json` (ví dụ: `"proxyUrl": "http://proxy.example.net:8080"`). Hỗ trợ `http://`, `https://`, `socks5://` và `socks5h://`. Go xử lý hai dạng SOCKS giống nhau: proxy phân giải tên máy chủ đích.

Thiết lập này áp dụng cho HTTP client dùng chung của gateway và các lệnh `agy-byom chatgpt`, không áp dụng cho client riêng như trình cập nhật hoặc cấu hình mạng của Antigravity. URL đã đặt được ưu tiên hơn `HTTP_PROXY` và `HTTPS_PROXY`; để trống để dùng thiết lập proxy môi trường của Go. Địa chỉ loopback luôn kết nối trực tiếp; dùng `NO_PROXY` để loại trừ các đích khác, kể cả tên máy chủ kèm cổng và dải IP.

**Save & Apply** cập nhật proxy mà không cần khởi động lại. Nếu sửa tệp cấu hình thủ công, hãy tải lại cấu hình hoặc khởi động lại gateway. Mật khẩu proxy được che trong Studio và API cấu hình, nhưng vẫn lưu trong tệp cấu hình cục bộ nếu được cung cấp. Bản xuất đã ẩn thông tin nhạy cảm không chứa thiết lập proxy; thao tác nhập giữ nguyên giá trị cục bộ hiện tại.

## Các lệnh CLI

Mọi lệnh đều có tiền tố `agy-byom`:

| Lệnh | Chức năng |
|---|---|
| `serve` | Chạy gateway loopback (`127.0.0.1:24180`) |
| `presets [--json]` | Liệt kê các preset provider khả dụng |
| `settings [--proxy-url url\|--clear-proxy] [--fallback-on-statuses list] [--hide\|--unhide provider/model] [--sync] [--json]` | Xem hoặc đổi proxy đi ra, mã lỗi fallback bổ sung và model ẩn (`add-provider --hidden` ẩn model mới thêm) |
| `add-provider` / `detect-local [--add] [--sync]` | Thêm provider / quét runtime cục bộ không cần tương tác (`--account-id` cho Workers AI; `--reasoning on --efforts low,medium,high --default-effort high` cho model có reasoning mà không có preset) |
| `export-config` / `import-config` | Xuất cấu hình đã ẩn bí mật (JSON/base64); nhập theo chế độ merge hoặc replace |
| `test-tools --provider <id>` | Kiểm tra function calling theo đúng định dạng tool của Antigravity |
| `chatgpt <login\|import-codex\|status\|label\|models\|pool\|use\|logout>` | Quản lý tài khoản ChatGPT OAuth, xoay vòng pool và model |
| `agy [--model ...]` | Phiên `agy` CLI tách biệt, định tuyến qua gateway |
| `sync-antigravity [--remove] [--unlock-orchestrator] [--vscode]` | Áp dụng hoặc gỡ tích hợp trên App 2.0, IDE và CLI |
| `status` / `doctor [--json] [--no-picker]` / `verify [--json]` / `check-update` | Trạng thái chạy, probe upstream, kiểm tra danh sách model của agy và kiểm tra cập nhật |
| `update [--check] [--yes] [--force] [--repo owner/repo] [--json]` | Tự cập nhật có xác minh SHA-256, làm mới plugin và khởi động lại dịch vụ |
| `install` / `uninstall [--purge]` / `install-plugin` | Quản lý dịch vụ, tích hợp và plugin Studio |
| `mcp` | MCP server stdio hoàn toàn chỉ đọc (`byom_status`, `byom_stats`, `byom_routes`, `byom_models`) |

## Tùy chọn hỗ trợ extension Antigravity trên VS Code

Extension `google.google-antigravity` trong Visual Studio Code (bản thường và Insiders) khởi động `~/.gemini/bin/agy --hub` và chuyển cho nó môi trường shell mà VS Code phân giải lúc khởi động. Tùy chọn này **tắt mặc định**, mở rộng env hook để môi trường đó chứa các biến của gateway. Bật bằng một trong hai cách:

- **CLI:** `agy-byom install --sync --vscode` hoặc `agy-byom sync-antigravity --vscode` (`--vscode=false` để tắt).
- **Config:** `antigravity.vscodeExtension: true` trong config vault.

Hãy thoát hẳn VS Code (`Cmd+Q` / `Alt+F4`) rồi mở lại: VS Code chỉ phân giải môi trường shell lúc khởi động, nên Reload Window là không đủ.

> [!WARNING]
> VS Code dùng chung môi trường đã phân giải cho toàn bộ Extension Host, nên các extension khác cũng đọc được `CLOUD_CODE_URL`, `GOOGLE_GEMINI_BASE_URL`, `AICODE_ENDPOINT_URL`, `GEMINI_API_KEY` (`agy-byom-local`) và `SSL_CERT_FILE`. Terminal tích hợp vẫn được gỡ sạch các biến này, và các bản VS Code fork khác (Cursor, Windsurf) không bao giờ bị khớp. CLI `agy` không có cờ hay setting cho các giá trị này, nên môi trường là cách duy nhất.

## Kiến trúc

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

Chi tiết kỹ thuật, cơ chế bảo mật và các bất biến giao thức: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) và [docs/CROSS_PLATFORM.md](docs/CROSS_PLATFORM.md).

## Tự build từ mã nguồn & đóng góp

Cần Go 1.26+.

```bash
git clone https://github.com/minhdevtry/agy-byom.git && cd agy-byom

make sync-plugin        # biên dịch Studio src/ -> ui.html và đồng bộ plugin/ vào internal/plugin/dist/ (loại trừ src/)
make check              # gofmt, kiểm tra i18n Studio, diff plugin, go vet, cú pháp JS + shell
make cross              # cross-compile các binary release + SHA256SUMS.txt vào dist/
```

Để build và chạy bản checkout của bạn, xem **Chạy từ mã nguồn** trong *Bắt đầu nhanh → 1. Cài đặt*. `make cross` tự chạy `make sync-plugin` giúp bạn. Sau khi nâng cấp binary, chạy lại `agy-byom install` (hoặc `agy-byom sync-antigravity`) để shell hook được sinh lại từ code mới.

**Rất hoan nghênh pull request** — preset provider, sửa lỗi giao thức, công cụ chẩn đoán và cải thiện giao diện:

1. Fork repo và tạo nhánh mới từ `main`.
2. Chạy `make sync-plugin && make check && go test -race -count=1 ./...` trước khi mở pull request.
3. Giữ mỗi pull request gọn gàng và kèm test cho các thay đổi về giao thức, xác thực hoặc đồng bộ.

Về báo lỗi (GitHub, email, hoặc qua AI agent của bạn), xem [docs/BUG_REPORTING.md](docs/BUG_REPORTING.md) và [LLM_GUIDE.md](LLM_GUIDE.md).

## Người đóng góp

Cảm ơn tất cả những người đã đóng góp code, chẩn đoán kỹ thuật và báo lỗi. Cộng đồng ngày càng đông, mọi đóng góp đều được ghi nhận ở đây.

<a href="https://github.com/minhdevtry/agy-byom/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=minhdevtry/agy-byom" alt="Những người đóng góp cho agy-byom" />
</a>

<sub>Bức tường avatar do [contrib.rocks](https://contrib.rocks) tạo; chỉ hiện những ai có commit. Người báo lỗi và review được ghi công bên dưới.</sub>

Muốn góp mặt? Đọc [Tự build từ mã nguồn & đóng góp](#tự-build-từ-mã-nguồn--đóng-góp); sửa nhỏ, tài liệu hay báo lỗi đều được tính.

<details>
<summary><strong>Ai đã làm gì</strong></summary>

- [MinhBienK2](https://github.com/MinhBienK2) — hỗ trợ Orchestrator/Executor tùy chọn ([PR #1](https://github.com/minhdevtry/agy-byom/pull/1))
- [Talya1412](https://github.com/Talya1412) — tùy chọn cấu hình `antigravity.extraOrchestrators` ([PR #3](https://github.com/minhdevtry/agy-byom/pull/3)), mở rộng effort `max`/`ultra` & 979 slot catalog ([PR #13](https://github.com/minhdevtry/agy-byom/pull/13)), định tuyến riêng theo từng chế độ subagent kèm giao diện Studio ([PR #14](https://github.com/minhdevtry/agy-byom/pull/14)), bộ preset mở rộng, discovery phân trang, chuyển cấu hình ẩn bí mật, bảng giá/cắt ngữ cảnh, `byom_models` & gia cố Windows ([PR #18](https://github.com/minhdevtry/agy-byom/pull/18)), self-updater có xác thực SHA-256, rollback cài plugin, `Store.Reload`, bảng giá một phần & Studio song ngữ EN/VI ([PR #27](https://github.com/minhdevtry/agy-byom/pull/27)), hộp thoại xác nhận trong app cho BYOM Studio ([PR #28](https://github.com/minhdevtry/agy-byom/pull/28)), và header session OpenCode Go cùng sửa CI đa hệ điều hành ([PR #32](https://github.com/minhdevtry/agy-byom/pull/32))
- [lorianlee98-spec](https://github.com/lorianlee98-spec) — prefix `developer` cache được cho GPT-6.2 Codex ([PR #17](https://github.com/minhdevtry/agy-byom/pull/17)), context window đúng theo từng model BYOM trong Antigravity ([PR #40](https://github.com/minhdevtry/agy-byom/pull/40)), và cache affinity ChatGPT cùng prefix Codex cho GPT-6.2+ ([PR #48](https://github.com/minhdevtry/agy-byom/pull/48))
- [monkira99](https://github.com/monkira99) — provider Kiro subscription, đăng nhập, credit và `/studio` trên trình duyệt ([PR #6](https://github.com/minhdevtry/agy-byom/pull/6))
- [HuyVibeCode](https://github.com/HuyVibeCode) — chẩn đoán lỗi kẹt catalog upstream trên CloudCode ([Issue #4](https://github.com/minhdevtry/agy-byom/issues/4))
- [DoNguyenHoangNhan](https://github.com/DoNguyenHoangNhan) — định tuyến model Gemini gốc, preset Google AI Studio và chẩn đoán model picker ([Issue #5](https://github.com/minhdevtry/agy-byom/issues/5))
- [Svarkovsky](https://github.com/Svarkovsky) — chẩn đoán TLS gRPC `voice-rap` và ma trận kiểm thử ([Issue #7](https://github.com/minhdevtry/agy-byom/issues/7))
- [dangtai111325](https://github.com/dangtai111325) — chẩn đoán lỗi HTTP 400 trên Anthropic Messages khi dùng DeepSeek Executor ([Issue #15](https://github.com/minhdevtry/agy-byom/issues/15))
- [alcantaraw](https://github.com/alcantaraw) — đề xuất tùy chọn giữ `reasoning_content` (Preserve Thinking) cho OpenAI-compatible ([Issue #16](https://github.com/minhdevtry/agy-byom/issues/16)), và model ẩn, mã lỗi fallback tùy chỉnh cùng chặn fallback dây chuyền ([PR #37](https://github.com/minhdevtry/agy-byom/pull/37))
- [Bascter-Main](https://github.com/Bascter-Main) — proxy đi ra tùy chỉnh `server.proxyUrl` ([PR #30](https://github.com/minhdevtry/agy-byom/pull/30))
- [Dev-priyaa](https://github.com/Dev-priyaa) — sửa `get.ps1` cho Windows PowerShell 5.1 và file chạy CRLF ([PR #35](https://github.com/minhdevtry/agy-byom/pull/35))
- [Lookoff-AIMLAPI](https://github.com/Lookoff-AIMLAPI) — preset provider AI/ML API ([PR #33](https://github.com/minhdevtry/agy-byom/pull/33))
- [underskyapp](https://github.com/underskyapp) — preset provider UnderSky ([PR #65](https://github.com/minhdevtry/agy-byom/pull/65))
- [ThucVan](https://github.com/ThucVan) — fallback CloudCode sang host phụ khi gặp `429` ([PR #39](https://github.com/minhdevtry/agy-byom/pull/39))
- [GoodlPlus](https://github.com/GoodlPlus) — giữ chữ ký tool call của Gemini qua Chat Completions ([PR #41](https://github.com/minhdevtry/agy-byom/pull/41))
- [G0-0000](https://github.com/G0-0000) — cờ reasoning/effort cho `add-provider` ([PR #43](https://github.com/minhdevtry/agy-byom/pull/43)), `customModels` dạng object theo nhãn cho agy 1.5.30+ ([PR #49](https://github.com/minhdevtry/agy-byom/pull/49)) và các mức thinking OpenAI mở rộng ([PR #44](https://github.com/minhdevtry/agy-byom/pull/44))
- [merterenturkucu](https://github.com/merterenturkucu) — icon thương hiệu và provider trong model picker ([PR #81](https://github.com/minhdevtry/agy-byom/pull/81))
- [JIUSHIQINGSHAN](https://github.com/JIUSHIQINGSHAN) — đề xuất cho transport upstream theo `HTTP_PROXY` và test hồi quy ([PR #38](https://github.com/minhdevtry/agy-byom/pull/38))
- [khoalx18](https://github.com/khoalx18) — chẩn đoán lỗi `MissingSessionID` của OpenCode Go ([Issue #31](https://github.com/minhdevtry/agy-byom/issues/31))
- [NVUAcademy](https://github.com/NVUAcademy) — chẩn đoán lỗi trình cài trên Windows PowerShell 5.1 ([Issue #34](https://github.com/minhdevtry/agy-byom/issues/34))
- [truongtv22](https://github.com/truongtv22) — định tuyến tiện ích Antigravity cho VS Code (opt-in) ([PR #53](https://github.com/minhdevtry/agy-byom/pull/53))
- [jinfeng0109](https://github.com/jinfeng0109) — báo lỗi model BYOM biến mất khỏi picker sau `/fork` ([#52](https://github.com/minhdevtry/agy-byom/issues/52))

</details>

## Tác giả, liên hệ & giấy phép

- **Tác giả & duy trì:** [minhdevtry](https://github.com/minhdevtry) (`https://github.com/minhdevtry`) · Facebook: [facebook.com/minhdevtry](https://facebook.com/minhdevtry)
- **Báo lỗi không cần GitHub:** gửi email tới `minhdevtry+bug@gmail.com` — xem [docs/BUG_REPORTING.md](docs/BUG_REPORTING.md)
- **Phân phối:** binary build sẵn cho Linux, macOS và Windows trên [GitHub Releases](https://github.com/minhdevtry/agy-byom/releases) kèm `SHA256SUMS.txt`; tự do sử dụng, chỉnh sửa, đóng gói và phân phối lại theo giấy phép MIT (giữ lại thông báo bản quyền gốc và file giấy phép).
- **Giấy phép:** [MIT](LICENSE)