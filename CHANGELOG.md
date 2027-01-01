# Changelog

## 0.4.0 - 2027-01-01

Upgrading from 0.3.0 needs no config change: `refresh_cmd` is off unless you set it.

### Added

- `refresh_cmd` on `claude-oauth` providers: when the Claude Code login has expired, the mux runs your Claude Code to renew it, once for all waiting requests. Off unless set.

### Fixed

- A streaming `/v1/chat/completions` request to a `claude-oauth`, `codex-login` or `zed` provider that fails before the first byte (for example an expired login) now answers with that status and message. It used to answer 200 with an empty stream.

## 0.3.0 - 2026-12-31

Upgrading from 0.2.0 needs no config change: everything new is off by default or read-only.

### Added

- `messages_via_chat = true` on a provider without a native Messages API (`openai`, `zed`): `/v1/messages` is translated to Chat Completions, so Claude Code and Claude Desktop can use it. Text, tools, images, effort and streaming are translated; `count_tokens` answers 404.
- `responses_via_chat = true` on a Chat Completions-only `openai` provider: stateless `/v1/responses`, including Codex's client-side tools.
- A read-only dashboard at `/dashboard` and a `router-mux quota` command: usage and estimated cost over 24 hours, plan windows where the login exposes them, and what was routed where.
- Token counts, cost, requested effort and fast mode in the request ledger. Rows written by 0.2.0 show `unknown` for the new fields.
- `[pricing."<model>"]` in the config, with a dated fallback price list.
- The `[1m]` model suffix on Claude providers, for the 1M context window.
- `cache_ttl = "1h"` on Claude providers.

### Changed

- **Codex multi-agent v2:** the `collaboration` tool namespace is offered under another name, so that any provider can read the messages between agents. Those messages are therefore not encrypted.
- **Claude Code in ultracode sessions:** for `cx/*` models sent through an `anthropic` kind provider, the mux appends a short note on how to call the `Workflow` tool to the system prompt.

### Fixed

- Images returned by a tool reach Responses and Claude providers instead of being dropped.
- Developer messages sent mid-conversation no longer lose the Claude prompt cache.
- Prompt cache reads and writes survive the API translations.
- Model ids that are not `claude-*` are no longer rewritten by `anthropic` kind providers.
- Reasoning items tagged by Claude are dropped before `/v1/responses` goes to another upstream.
- Repeated tool outputs are merged before translation to non-OpenAI providers.
- Refusals are reported instead of returning an empty success.
- Effort and pricing for the newest Claude models.
- `visualize` references render again in Codex.

## 0.2.0

The Go port of the Python 0.1 version (tag `python-v0.1.1`).
