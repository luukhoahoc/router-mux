<p align="center">
  <img src="assets/logo.svg" alt="router-mux logo: three lanes joining into one" width="128">
</p>

<h1 align="center">router-mux</h1>

<p align="center">
  <b>Stop pasting API keys into every tool.</b><br>
  router-mux finds the AI providers you already set up and serves them all from one local address.<br>
  <sub>OpenAI- and Anthropic-compatible. One static Go binary.</sub>
</p>

<p align="center">English · <a href="README.vi.md">Tiếng Việt</a></p>

<p align="center">
  <a href="https://cdn.jsdelivr.net/gh/LuuKhoaHoc/router-mux@8fe511951a3f41334dbe81b6173883e50dc4ad64/assets/demo/router-mux-en.mp4"><img src="assets/demo/router-mux-en.webp" alt="Three AI tools share three providers through one local address; Claude Code, Codex and omp all answer; the mux adds 0.45 ms per request" width="960"></a>
  <br>
  <sub><a href="https://cdn.jsdelivr.net/gh/LuuKhoaHoc/router-mux@8fe511951a3f41334dbe81b6173883e50dc4ad64/assets/demo/router-mux-en.mp4">Watch the 44-second film with sound</a> · music: "Tech Live" by Kevin MacLeod (incompetech.com), <a href="https://creativecommons.org/licenses/by/4.0/">CC BY 4.0</a>, slowed from 124 to 120 BPM and mixed with effects</sub>
</p>

The commands and output in the film are real, from a throwaway HOME: the OpenRouter and Groq keys are samples, and model answers come through `gateway`. The +0.45 ms is a median measured against a stub server that answers at once (31 Dec 2026, Ryzen 5 5600H).

Codex has one key, opencode has another, and Zed keeps its own. Trying one new model means editing all three again. Run this instead:

```text
$ router-mux discover
found  openai     env  openai     https://api.openai.com/v1       key=env:OPENAI_API_KEY
found  anthropic  env  anthropic  https://api.anthropic.com       key=env:ANTHROPIC_API_KEY
found  groq       env  openai     https://api.groq.com/openai/v1  key=env:GROQ_API_KEY

nothing written: add --write to append these to the config (keys stay references, never copied)
```

From then on Codex, opencode, omp, Zed, Claude Code and anything else that takes a base URL talk to `http://127.0.0.1:18780/v1`. The mux picks the provider from the model id, adds the right key, and gives you controls those tools lack: reasoning effort and fast mode you can switch live, secret redaction, a request ledger.

[Install](#install) · [Quick start](#quick-start) · [Providers](#providers) · [Reasoning effort](#reasoning-effort) · [Dashboard](#dashboard-and-quota-read-only) · [Risks](#experimental-providers-use-at-your-own-risk)

- **Finds providers for you.** `router-mux discover` reads what other tools already have (Codex, opencode, omp, Zed, Hermes, Claude Code configs, well-known `*_API_KEY` variables, local servers such as Ollama / LM Studio / 9Router) and writes provider entries that *point at* those keys, never copying them.
- **Plugs itself into your tools.** `router-mux link opencode --apply` adds a marked block to their config; `unlink` removes exactly that block.
- **Effort per request.** `#high` at the start of a message, `x-mux-effort` header, `model@high` suffix, or a live `router-mux effort set`.
- **Fast mode on/off.** `service_tier: priority` where the provider supports it, switchable globally, per provider or per client, no restart.
- **Secure by default.** Loopback bind, mandatory token, Host/Origin gates, key references instead of key values, optional outbound secret redaction. See [SECURITY.md](SECURITY.md).
- **Small.** One static Go binary, no runtime to install. Two dependencies: `BurntSushi/toml` and `yaml.v3`.

> **Status: 0.3, experimental.** Built for one person's setup first, now being opened up. 0.2 was a Go port of the 0.1 Python version (tag `python-v0.1.1`) and matched it on golden vectors, 221 HTTP cases and 47 CLI commands ([conformance/](conformance/)); 0.3 adds behaviour on top, listed in [CHANGELOG.md](CHANGELOG.md). Expect rough edges and breaking changes. The `claude-oauth`, `codex-login` and `zed` providers reuse personal subscription logins and may violate vendor terms; they are off by default. Read the [warning](#experimental-providers-use-at-your-own-risk) before enabling them.

## Install

```bash
go install github.com/LuuKhoaHoc/router-mux/cmd/router-mux@latest   # needs Go 1.26+
```

Or download a binary for Linux, macOS or Windows from the [releases](https://github.com/LuuKhoaHoc/router-mux/releases) page (check it against `checksums.txt`), put it on your `PATH`, and run `router-mux --version`.

## Quick start

```bash
router-mux init                   # config + token (mode 600) in ~/.config/router-mux
router-mux discover               # show what was found; nothing is written
router-mux discover --write       # add it to config.toml (keys stay references)
router-mux doctor                 # check keys, token permissions, running mux
router-mux service install        # systemd user unit / launchd agent (or: router-mux serve)

router-mux link all               # dry-run diffs for every installed tool
router-mux link opencode --apply  # write one
```

Clients use the mux token as their API key (`router-mux token` prints it) and `provider/model` as the model id, for example `openai/gpt-5-mini`, `claude/claude-sonnet-5-5`, `ollama/qwen3:8b`. `router-mux models` lists everything.

## Providers

```toml
[providers.openai]
kind = "openai"                         # any OpenAI-compatible server
base_url = "https://api.openai.com/v1"
api_key = "env:OPENAI_API_KEY"

[providers.claude]
kind = "anthropic"                      # Anthropic API key; /v1/messages passes straight through
api_key = "env:ANTHROPIC_API_KEY"
```

| Kind | What | Notes |
|---|---|---|
| `openai` | OpenAI, OpenRouter, Groq, Gemini (OpenAI endpoint), Ollama, LM Studio, vLLM, LiteLLM, 9Router, ... | chat, responses, embeddings pass through; options `fix_empty_stream`, `hide_models`, `discover_models`, `headers`, `timeout` |
| `anthropic` | api.anthropic.com with an API key | Messages API native; chat/completions and Responses are translated |
| `claude-oauth` | Claude Code login | **experimental** |
| `codex-login` | ChatGPT login from `~/.codex/auth.json` | **experimental** |
| `zed` | Zed hosted models via the keyring | **experimental** |

**Key references** (`api_key = ...`): `env:NAME`, `file:/path`, `key:/path/to/other-tool.json#provider.x.apiKey` (reads the value from another tool's own file, so rotation there keeps working), `cmd:some command`. A bare literal is accepted but flagged by `doctor`.

For a Chat Completions-only upstream, set `responses_via_chat = true` under its `kind = "openai"` provider. Mux then translates `POST /v1/responses` to upstream `/chat/completions` and converts the JSON response or SSE stream back. This supports Codex's inline history and client-side function/custom tools. It does not provide stored responses, background mode, or hosted Responses tools. Native Chat Completions and providers without this option are unchanged.

`messages_via_chat = true` does the same for `POST /v1/messages` on any kind without native Messages support (`openai`, `zed`), so Claude Code and Claude Desktop can use it. Tools, images, effort and streaming are translated. `count_tokens` answers 404; the client then uses its own estimate.

**Codex multi-agent v2.** OpenAI encrypts the messages between Codex agents, which no other provider can read, and it rejects the plain text that other providers put in the same field. The mux handles both: it offers the reserved `collaboration` tool namespace under another name, so agents on OpenAI models write those messages in plain text, and it repairs `agent_message` items on the way through. Messages between your agents are therefore **not encrypted**.

Full example: [examples/config.toml](examples/config.toml).

## Reasoning effort

Levels: `none minimal low medium high xhigh max`. Highest priority wins:

1. `#high` at the start of the user message (stripped before sending; the latest marker in the conversation sticks until changed)
2. `x-mux-effort: high` header
3. `model@high` suffix on the model id
4. the client's own `reasoning_effort` / `reasoning.effort`
5. live state (`router-mux effort set high [--client X | --provider P | --model P/M]`)
6. `config.toml`: model, provider, client, then global `[effort] default` (`force = true` overrides the client's own value)

The level is clamped to what the provider declares in `efforts = [...]` and sent in the provider's shape (`reasoning_effort`, `reasoning.effort`, Anthropic `output_config.effort`). A provider with `efforts = []` never receives one.

## Fast mode

```bash
router-mux fast on                       # everywhere a provider has fast = true
router-mux fast off --client codex_desktop
router-mux fast auto --provider openai   # back to "the client decides"
```

The Codex Fast plugin's per-client file (`~/.local/state/router-mux/fast.json`, `{"codex_desktop": false}`) is read as client switches too; `state.json` (the CLI) wins per key.

Per request: `x-mux-fast: 1|0` header or `model@fast`. Scope order: client, provider, global; inside one scope a live switch beats the config file. Only providers with `fast = true` (optionally `fast_models = ["gpt-5*"]`) honour it, so a tier is never sent to a provider that would reject it.

## Commands

`init` · `token [--rotate]` · `serve` · `doctor [--online]` · `providers` · `models` · `discover [--write]` · `link|unlink <tool|all> [--apply]` · `effort` · `fast` · `stats [--since 24h] [--by provider|client|model|endpoint|status]` · `quota [--json]` · `service install|uninstall`

The config is hot-reloaded (checked every 2 s); a broken edit keeps the running config. The ledger (`~/.local/state/router-mux/ledger.jsonl`) records provider, client, timings, status and effort source; never prompts or keys.

`GET /v1/<provider>/models` returns one provider's own model list (with whatever metadata it has). `service install [--env-file FILE]` writes a systemd user unit (or launchd agent) that loads `KEY=value` files, because a service does not see your shell profile.

`link` supports Codex, omp, opencode, Zed and Claude Code. Tools with a custom base URL field in their UI (Antigravity, Cursor, ...) just take `http://127.0.0.1:18780/v1` and the token.

## Experimental providers: use at your own risk

`claude-oauth`, `codex-login` and `zed` use a login that belongs to a personal subscription, from outside the vendor's official client. That may violate the vendor's terms of service, may get the account limited or suspended, and relies on undocumented endpoints that can change without notice. They are **disabled unless** you set:

```toml
[experimental]
accept_risk = true
```

and add the provider yourself. The mux never spends a refresh token itself; when a login expires, run the official client once. For `claude-oauth` you can set `refresh_cmd` (see `examples/config.toml`) so the mux runs your Claude Code to renew it: one run however many requests are waiting, never killed by the request, and no retry for 5 minutes if it renews nothing. A dead refresh token still needs `claude auth login`, and restarting the mux service stops a run in progress. This project is not affiliated with Anthropic, OpenAI or Zed.

## Dashboard and quota (read-only)

Run `router-mux serve`, then open `http://127.0.0.1:<port>/dashboard` (port from `[server]`). Auth is on by default: paste the token into the page. The token is sent as a header; it is never put in the URL, the ledger or the page. The page refreshes every 15 seconds. `GET /dashboard/data` returns the same data as JSON, and `router-mux quota` prints the quota report in the terminal (`--json` for JSON).

How to read the numbers:

- **Usage and cost, last 24 h.** Token counts are what the upstream reported in its response, read as the bytes pass through; nothing is buffered. A request without a usage report shows `unknown`, never `0`. Cost is tokens times the price per million, for requests that have both. The price comes from `[pricing."<model>"]` in config first, then from `internal/pricing/fallback.json`, a dated snapshot of the vendors' public price pages (not fetched at runtime). Cache reads need `cache_read` and cache writes need `cache_write` in that row; without them the request is `unpriced`. Cache writes are priced at the 5 minute rate; with `cache_ttl = "1h"` on a Claude provider, set `cache_write` to 2x input in `[pricing]`.
- **Quota windows.** Only providers whose login exposes a plan endpoint report windows: `codex-login`, and `claude` from `~/.claude/.credentials.json` or omp's local database. Both are read-only and tokens are never refreshed. Each entry shows when it was read and whether it is `fresh` or `stale`; a failed read keeps the last good numbers, marked stale. Other providers show `no_quota_api`.
- **Routing.** Per request: the provider and model the router chose, the effort the client asked for and the level sent upstream (`clamped` when they differ), and fast as `requested` and `sent`. Fast is confirmed only when the upstream echoes `service_tier: priority`.

Rows written before this version lack the new fields and show `unknown`. Rows without a provider (health probes, auth errors before routing) are left out of the totals and still listed in routing.

```toml
[pricing."claude-sonnet-5-5"]
input = 2            # USD per 1M tokens
output = 10
cache_read = 0.10
cache_write = 2.50   # 5 minute write price
source = "https://platform.claude.com/docs/en/about-claude/pricing"
as_of = "2026-12-21"
```

## Development

```bash
go vet ./... && go test -race ./...    # offline
```

Tests run against golden vectors recorded from the Python version and against fake upstreams; nothing touches the network or your real config (`ROUTER_MUX_HOME` is redirected). Behaviour checks against the Python reference: [conformance/](conformance/).

## Roadmap

Under consideration: cross-provider failover before the first byte, a per-provider spend ledger, a Windows service helper.

## License

MIT, see [LICENSE](LICENSE).
