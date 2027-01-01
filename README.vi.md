<p align="center">
  <img src="assets/logo.svg" alt="logo router-mux: ba làn đường nhập làm một" width="128">
</p>

<h1 align="center">router-mux</h1>

<p align="center">
  <b>Khỏi dán API key vào từng công cụ.</b><br>
  router-mux tìm các nhà cung cấp AI bạn đã cài sẵn và phục vụ tất cả từ một địa chỉ local.<br>
  <sub>Tương thích OpenAI và Anthropic. Một file binary Go.</sub>
</p>

<p align="center"><a href="README.md">English</a> · Tiếng Việt</p>

<p align="center">
  <a href="https://cdn.jsdelivr.net/gh/LuuKhoaHoc/router-mux@8fe511951a3f41334dbe81b6173883e50dc4ad64/assets/demo/router-mux-vi.mp4"><img src="assets/demo/router-mux-vi.webp" alt="Ba công cụ AI dùng ba nhà cung cấp qua một địa chỉ local; Claude Code, Codex và omp cùng trả lời; mux cộng thêm 0,45 ms mỗi request" width="960"></a>
  <br>
  <sub><a href="https://cdn.jsdelivr.net/gh/LuuKhoaHoc/router-mux@8fe511951a3f41334dbe81b6173883e50dc4ad64/assets/demo/router-mux-vi.mp4">Xem phim 44 giây có tiếng</a> · nhạc: “Tech Live”, Kevin MacLeod (incompetech.com), <a href="https://creativecommons.org/licenses/by/4.0/">CC BY 4.0</a>, chỉnh nhịp 124 → 120 BPM và trộn thêm tiếng động</sub>
</p>

Lệnh và kết quả trong phim là chạy thật, trong một HOME dùng tạm: khóa OpenRouter và Groq là khóa mẫu, câu trả lời của model đi qua `gateway`. Con số +0,45 ms là trung vị đo với máy chủ giả trả lời ngay (31/12/2026, Ryzen 5 5600H).

Codex giữ một khóa, opencode giữ khóa khác, Zed lại giữ riêng. Muốn thử một model mới thì phải sửa cả ba. Thay vào đó, chạy lệnh này:

```text
$ router-mux discover
found  openai     env  openai     https://api.openai.com/v1       key=env:OPENAI_API_KEY
found  anthropic  env  anthropic  https://api.anthropic.com       key=env:ANTHROPIC_API_KEY
found  groq       env  openai     https://api.groq.com/openai/v1  key=env:GROQ_API_KEY

nothing written: add --write to append these to the config (keys stay references, never copied)
```

Từ đó Codex, opencode, omp, Zed, Claude Code và mọi công cụ cho đặt base URL đều nói chuyện với `http://127.0.0.1:18780/v1`. Mux chọn nhà cung cấp theo model id, gắn đúng khóa, và cho bạn những nút điều khiển mà các công cụ kia không có: mức suy luận và fast mode đổi được ngay khi đang chạy, che secret trong prompt, sổ ghi request.

[Cài đặt](#cài-đặt) · [Bắt đầu nhanh](#bắt-đầu-nhanh) · [Nhà cung cấp](#nhà-cung-cấp) · [Mức suy luận](#mức-suy-luận) · [Dashboard](#dashboard-và-quota-chỉ-đọc) · [Rủi ro](#nhà-cung-cấp-thử-nghiệm-tự-chịu-rủi-ro)

- **Tự tìm nhà cung cấp.** `router-mux discover` đọc những gì công cụ khác đã có (config của Codex, opencode, omp, Zed, Hermes, Claude Code, các biến `*_API_KEY` quen thuộc, máy chủ local như Ollama / LM Studio / 9Router) rồi ghi mục nhà cung cấp *trỏ tới* các khóa đó, không chép khóa.
- **Tự cắm vào công cụ của bạn.** `router-mux link opencode --apply` thêm một khối có đánh dấu vào config của nó; `unlink` gỡ đúng khối đó.
- **Mức suy luận theo từng request.** `#high` ở đầu tin nhắn, header `x-mux-effort`, hậu tố `model@high`, hoặc đổi ngay bằng `router-mux effort set`.
- **Bật tắt fast mode.** `service_tier: priority` ở nhà cung cấp nào hỗ trợ, đổi cho tất cả, theo nhà cung cấp hoặc theo client, không cần khởi động lại.
- **Mặc định an toàn.** Chỉ nghe trên loopback, bắt buộc token, chặn theo Host/Origin, config giữ tham chiếu tới khóa thay vì giá trị khóa, có tùy chọn che secret gửi ra ngoài. Xem [SECURITY.md](SECURITY.md).
- **Gọn.** Một binary Go, không cần cài runtime. Hai thư viện ngoài: `BurntSushi/toml` và `yaml.v3`.

> **Trạng thái: 0.3, thử nghiệm.** Ban đầu viết cho máy của một người, giờ mới mở ra. Bản 0.2 là bản chuyển sang Go của bản Python 0.1 (tag `python-v0.1.1`) và khớp với nó ở golden vector, 221 trường hợp HTTP và 47 lệnh CLI ([conformance/](conformance/)); bản 0.3 thêm hành vi mới, liệt kê trong [CHANGELOG.md](CHANGELOG.md). Vẫn còn chỗ thô và có thể đổi không tương thích. Các provider `claude-oauth`, `codex-login` và `zed` dùng lại đăng nhập thuê bao cá nhân, có thể vi phạm điều khoản của hãng; chúng tắt mặc định. Đọc [cảnh báo](#nhà-cung-cấp-thử-nghiệm-tự-chịu-rủi-ro) trước khi bật.

## Cài đặt

```bash
go install github.com/LuuKhoaHoc/router-mux/cmd/router-mux@latest   # cần Go 1.26+
```

Hoặc tải binary cho Linux, macOS, Windows ở trang [releases](https://github.com/LuuKhoaHoc/router-mux/releases) (đối chiếu với `checksums.txt`), đặt vào `PATH`, rồi chạy `router-mux --version`.

## Bắt đầu nhanh

```bash
router-mux init                   # config + token (mode 600) trong ~/.config/router-mux
router-mux discover               # xem tìm được gì; chưa ghi gì
router-mux discover --write       # thêm vào config.toml (khóa vẫn là tham chiếu)
router-mux doctor                 # kiểm khóa, quyền file token, mux đang chạy
router-mux service install        # systemd user unit / launchd agent (hoặc: router-mux serve)

router-mux link all               # xem trước diff cho mọi công cụ đã cài
router-mux link opencode --apply  # ghi cho một công cụ
```

Client dùng token của mux làm API key (`router-mux token` in ra) và `provider/model` làm model id, ví dụ `openai/gpt-5-mini`, `claude/claude-sonnet-5-5`, `ollama/qwen3:8b`. `router-mux models` liệt kê tất cả.

## Nhà cung cấp

```toml
[providers.openai]
kind = "openai"                         # máy chủ bất kỳ tương thích OpenAI
base_url = "https://api.openai.com/v1"
api_key = "env:OPENAI_API_KEY"

[providers.claude]
kind = "anthropic"                      # API key của Anthropic; /v1/messages đi thẳng
api_key = "env:ANTHROPIC_API_KEY"
```

| Kind | Là gì | Ghi chú |
|---|---|---|
| `openai` | OpenAI, OpenRouter, Groq, Gemini (endpoint kiểu OpenAI), Ollama, LM Studio, vLLM, LiteLLM, 9Router, ... | chat, responses, embeddings đi thẳng; tùy chọn `fix_empty_stream`, `hide_models`, `discover_models`, `headers`, `timeout` |
| `anthropic` | api.anthropic.com với API key | Messages API gốc; chat/completions và Responses được dịch |
| `claude-oauth` | Đăng nhập Claude Code | **thử nghiệm** |
| `codex-login` | Đăng nhập ChatGPT từ `~/.codex/auth.json` | **thử nghiệm** |
| `zed` | Model do Zed host, qua keyring | **thử nghiệm** |

**Tham chiếu khóa** (`api_key = ...`): `env:TÊN`, `file:/đường/dẫn`, `key:/đường/dẫn/tool-khác.json#provider.x.apiKey` (đọc giá trị từ chính file của công cụ kia, nên họ đổi khóa thì vẫn chạy), `cmd:một lệnh`. Ghi thẳng khóa vào vẫn được nhận nhưng `doctor` sẽ cảnh báo.

Với upstream chỉ có Chat Completions, đặt `responses_via_chat = true` dưới provider `kind = "openai"` của nó. Mux dịch `POST /v1/responses` sang `/chat/completions` của upstream rồi đổi JSON hoặc luồng SSE ngược lại. Cách này hỗ trợ lịch sử gửi kèm của Codex và các function/custom tool chạy phía client. Nó không có stored responses, background mode hay tool Responses do máy chủ chạy. Chat Completions gốc và các provider không bật tùy chọn này không đổi.

`messages_via_chat = true` làm tương tự cho `POST /v1/messages` trên kind không hỗ trợ Messages (`openai`, `zed`), nên Claude Code và Claude Desktop dùng được. Tool, ảnh, effort và streaming đều được dịch. `count_tokens` trả 404; client tự ước lượng.

**Codex multi-agent v2.** OpenAI mã hóa tin nhắn giữa các agent Codex, nhà cung cấp khác không đọc được, và OpenAI cũng từ chối chữ thường mà bên khác đặt vào cùng trường đó. Mux xử lý cả hai: nó đưa namespace tool dành riêng `collaboration` ra dưới tên khác, để agent chạy model OpenAI viết các tin đó bằng chữ thường, và sửa các mục `agent_message` khi đi qua. Vì vậy tin nhắn giữa các agent của bạn **không được mã hóa**.

Ví dụ đầy đủ: [examples/config.toml](examples/config.toml).

## Mức suy luận

Các mức: `none minimal low medium high xhigh max`. Ưu tiên cao nhất thắng:

1. `#high` ở đầu tin nhắn của user (bị cắt bỏ trước khi gửi; dấu mới nhất trong hội thoại giữ hiệu lực tới khi đổi)
2. header `x-mux-effort: high`
3. hậu tố `model@high` trên model id
4. `reasoning_effort` / `reasoning.effort` do chính client gửi
5. trạng thái đang chạy (`router-mux effort set high [--client X | --provider P | --model P/M]`)
6. `config.toml`: model, provider, client, rồi `[effort] default` chung (`force = true` ghi đè giá trị của client)

Mức được ép về những gì provider khai trong `efforts = [...]` và gửi đúng dạng của provider (`reasoning_effort`, `reasoning.effort`, `output_config.effort` của Anthropic). Provider có `efforts = []` không bao giờ nhận.

## Fast mode

```bash
router-mux fast on                       # ở mọi provider có fast = true
router-mux fast off --client codex_desktop
router-mux fast auto --provider openai   # trả lại "client tự quyết"
```

File theo client của plugin Codex Fast (`~/.local/state/router-mux/fast.json`, `{"codex_desktop": false}`) cũng được đọc như công tắc theo client; `state.json` (CLI) thắng theo từng khóa.

Theo request: header `x-mux-fast: 1|0` hoặc `model@fast`. Thứ tự phạm vi: client, provider, chung; trong cùng phạm vi, công tắc đang bật thắng file config. Chỉ provider có `fast = true` (kèm `fast_models = ["gpt-5*"]` nếu muốn) mới nhận, nên tier không bao giờ được gửi tới nơi sẽ từ chối nó.

## Lệnh

`init` · `token [--rotate]` · `serve` · `doctor [--online]` · `providers` · `models` · `discover [--write]` · `link|unlink <tool|all> [--apply]` · `effort` · `fast` · `stats [--since 24h] [--by provider|client|model|endpoint|status]` · `quota [--json]` · `service install|uninstall`

Config được nạp lại khi đang chạy (kiểm mỗi 2 giây); sửa hỏng thì giữ config cũ. Sổ ghi (`~/.local/state/router-mux/ledger.jsonl`) lưu provider, client, thời gian, status và nguồn của effort; không lưu prompt hay khóa.

`GET /v1/<provider>/models` trả danh sách model của riêng một provider (kèm metadata nó có). `service install [--env-file FILE]` ghi systemd user unit (hoặc launchd agent) có nạp file `KEY=value`, vì service không thấy profile shell của bạn.

`link` hỗ trợ Codex, omp, opencode, Zed và Claude Code. Công cụ có ô base URL riêng trong giao diện (Antigravity, Cursor, ...) chỉ cần điền `http://127.0.0.1:18780/v1` và token.

## Nhà cung cấp thử nghiệm: tự chịu rủi ro

`claude-oauth`, `codex-login` và `zed` dùng đăng nhập của thuê bao cá nhân từ bên ngoài client chính thức của hãng. Việc đó có thể vi phạm điều khoản dịch vụ, có thể khiến tài khoản bị giới hạn hoặc khóa, và dựa trên endpoint không công bố nên có thể đổi bất cứ lúc nào. Chúng **bị tắt** trừ khi bạn đặt:

```toml
[experimental]
accept_risk = true
```

và tự thêm provider. Mux không bao giờ tự dùng refresh token; đăng nhập hết hạn thì chạy client chính thức một lần. Với `claude-oauth` bạn có thể đặt `refresh_cmd` (xem `examples/config.toml`) để mux chạy Claude Code của bạn làm mới: chỉ chạy một lần dù bao nhiêu request đang chờ, request không giết lệnh, và nếu không làm mới được thì 5 phút sau mới thử lại. Refresh token đã chết thì vẫn phải `claude auth login`, và restart service mux sẽ dừng lệnh đang chạy. Dự án không liên kết với Anthropic, OpenAI hay Zed.

## Dashboard và quota (chỉ đọc)

Chạy `router-mux serve`, rồi mở `http://127.0.0.1:<port>/dashboard` (port ở `[server]`). Xác thực bật mặc định: dán token vào trang. Token được gửi trong header, không bao giờ nằm trong URL, sổ ghi hay trang. Trang tự làm mới mỗi 15 giây. `GET /dashboard/data` trả cùng dữ liệu dạng JSON, còn `router-mux quota` in báo cáo quota ra terminal (`--json` để lấy JSON).

Cách đọc số:

- **Lượng dùng và chi phí, 24 giờ gần nhất.** Số token là số upstream báo trong phản hồi, đọc khi dữ liệu đi ngang qua; không đệm lại gì. Request không có báo cáo usage hiện `unknown`, không bao giờ là `0`. Chi phí là token nhân giá mỗi triệu, cho request có đủ cả hai. Giá lấy từ `[pricing."<model>"]` trong config trước, rồi tới `internal/pricing/fallback.json`, bản chụp có ghi ngày từ trang giá công khai của các hãng (không tải lúc chạy). Đọc cache cần `cache_read`, ghi cache cần `cache_write` trong dòng đó; thiếu thì request là `unpriced`. Ghi cache tính theo giá 5 phút; nếu đặt `cache_ttl = "1h"` cho provider Claude thì đặt `cache_write` bằng 2 lần giá input trong `[pricing]`.
- **Cửa sổ quota.** Chỉ provider mà đăng nhập có endpoint gói cước mới báo: `codex-login`, và `claude` từ `~/.claude/.credentials.json` hoặc database local của omp. Cả hai chỉ đọc, token không bao giờ được làm mới. Mỗi mục ghi thời điểm đọc và `fresh` hay `stale`; đọc lỗi thì giữ số tốt gần nhất và đánh dấu stale. Provider khác hiện `no_quota_api`.
- **Định tuyến.** Theo từng request: provider và model router đã chọn, effort client xin và mức gửi lên (`clamped` khi khác nhau), và fast ở dạng `requested` và `sent`. Fast chỉ được xác nhận khi upstream trả lại `service_tier: priority`.

Dòng ghi từ trước phiên bản này thiếu các trường mới nên hiện `unknown`. Dòng không có provider (dò health, lỗi xác thực trước khi định tuyến) không tính vào tổng nhưng vẫn nằm trong phần định tuyến.

```toml
[pricing."claude-sonnet-5-5"]
input = 2            # USD cho 1 triệu token
output = 10
cache_read = 0.10
cache_write = 2.50   # giá ghi cache 5 phút
source = "https://platform.claude.com/docs/en/about-claude/pricing"
as_of = "2026-12-21"
```

## Phát triển

```bash
go vet ./... && go test -race ./...    # không cần mạng
```

Test chạy với golden vector ghi từ bản Python và với upstream giả; không chạm mạng hay config thật của bạn (`ROUTER_MUX_HOME` được chuyển hướng). Kiểm hành vi so với bản Python gốc: [conformance/](conformance/).

## Lộ trình

Đang cân nhắc: chuyển sang nhà cung cấp khác khi lỗi trước byte đầu tiên, sổ chi tiêu theo nhà cung cấp, tiện ích chạy service trên Windows.

## Giấy phép

MIT, xem [LICENSE](LICENSE).
