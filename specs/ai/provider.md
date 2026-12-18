# Provider

WHAT: Single active server-owned AI provider behind normalized interface: selectable ChatGPT Subscription, OpenCode Go, or CommandCode; live model catalogs; write-only API keys; streamed interaction plus bounded vision and lesson analysis.
HOW: Exactly one provider active at a time. Adapters own protocol and credentials. Administration validates candidate, builds new provider, persists atomically, then swaps runtime provider. Chat consumption is specified in [chat](chat.md).

## Scope

Provider selection and configuration validation, credentials, live catalogs, normalized interface, Chat Completions adapter, ChatGPT Subscription adapter, runtime swap, administrator settings/model endpoints. Per-user provider selection, Anthropic Messages routing, and endpoint overrides are excluded.

## Requirements

### [X] Single active provider configuration
Optional `ai` block carries `provider` (`chatgpt`, `opencode_go`, `commandcode`), `model`, global `daily_token_limit`, per-provider `api_keys`, and `chatgpt_subscription` credential block. Loading uses strict decoding and rejects: unknown provider, empty model, non-positive limit, empty or unknown-provider API keys, missing key for selected key-based provider, missing ChatGPT block when ChatGPT selected, and any present ChatGPT block failing validation (non-empty HTTPS or loopback-HTTP endpoint, non-empty access/refresh tokens, positive expiry, fixed client version `0.144.0` and originator `codex_cli_rs`). Absent `ai` block means AI disabled (chat returns unavailable). Same selected model serves chat, vision, and lesson analysis; no separate vision/analyzer model fields.
Sources: `internal/config/config.go` (`AIConfig`, `Validate`, `Load`, `ChatGptSubscriptionConfig`)

### [X] Normalized provider interface
Conversation flow, usage admission, and administration depend only on interface exposing: selected model, daily token limit, vision support, tool inventory, one streamed interaction (`StreamInteraction` with stable session id), one bounded graphics analysis, and one bounded lesson analysis. Streamed events normalized to text deltas, assembled function calls, and completion with optional usage. Failures normalized to kinds: cancelled, authentication required, configuration, unavailable, protocol, response too long. Maximum output 20,000 characters. Tool inventory fixed: `read_code`, `run_code`, `propose_code_edit`, `lesson_done` always; `read_graphics` only when vision supported.
Sources: `internal/ai/providers/provider.go` (`Provider`, `TutorToolDefinitions`, `MAX_OUTPUT_CHARACTERS`)

### [~] OpenAI-compatible adapter (OpenCode Go, CommandCode)
Lowers normalized input to Chat Completions messages: system instructions, ordered user/assistant/tool messages, function tools; consecutive assistant text and calls merged to protocol-required order. Streams text deltas, assembles tool calls by index, reads streamed usage, enforces output ceiling. Sends `User-Agent: Tutor/1.0`; OpenCode Go also receives `x-opencode-session` (stable per project-conversation session id for interactions, per-instance id for analysis), other providers and catalog requests do not. Vision sends one bounded PNG data-URL image. Request timeout 60s; retries bounded at 3 attempts. The streamed interaction path retries only before the first delivered event, but the vision/lesson `collect()` path discards `runAttempt`'s delivered flag (its local `delivered` stays `false`), so its retry guard never blocks retries after internally delivered text. Transport, authentication, protocol, and cancellation failures map to shared provider error kinds. Construction performs no network access.
Partial: `collect()` vision/lesson path can retry after internally delivered text.
Sources: `internal/ai/providers/openai_compatible.go` (`NewOpenAICompatible`, `StreamInteraction`, `interact`, `collect`, `AnalyzeVision`, `AnalyzeLesson`)

### [X] ChatGPT Subscription adapter
Headless OAuth PKCE with state validation, 300s flow timeout; authorization `redirect_uri` sent is `http://localhost:1455/auth/callback` while the local listener binds `127.0.0.1:1455`; authorization URL printed for operator (SSH-tunneled/login flow is operator procedure, tokens never leave server). Access token refreshed under lock when expiry within 30s or expired, before model discovery and each interaction/analysis; merged credentials persisted atomically to config before in-memory update. Model slugs discovered live from account-scoped endpoint, in server order; no invented fallback catalog. Interaction lowered to Responses protocol over configured endpoint `/responses`, SSE stream parsed and assembled (text, usage, tool calls), retries only safe pre-semantic failures. `SupportsVision` is true. `auth chatgpt --no-browser` stages temporary block, discovers models, prompts for model and daily limit, then writes ChatGPT as active provider preserving stored API keys.
Sources: `internal/ai/providers/chatgpt_subscription.go` (`Authenticate`, `EnsureFresh`, `DiscoverModels`, `StreamInteraction`, `ParseSSEResponse`), `internal/cli/cli.go`

### [X] Live model catalogs with cache
Catalogs fetched live from each provider: OpenCode Go `GET https://opencode.ai/inference/go/openai/v1/models`, CommandCode `GET https://api.commandcode.ai/provider/v1/models` (both 60s timeout, 4 MiB body cap); ChatGPT delegated to account-scoped discovery in active provider. Filtered to Chat-Completions-usable models with tool support (OpenCode Go requires `chat-completions` API entry; CommandCode requires `/chat/completions` in `supported_endpoints`); models offering only Anthropic Messages path excluded. Each model carries id, display name, context/output limits when declared, per-model base URL, and vision capability. Cached in memory 10 minutes per provider; failed refresh returns stale list when one exists; no catalog request at startup. For a catalogued model, vision capability is the catalogued flag — an OpenCode Go model with modalities missing/unlisted or without an `image/` input modality has `SupportsVision=false`; only an unknown provider/model id (provider not cached or model not in the cached list) counts as supported, and actual provider rejection surfaces as a bounded tool failure. CommandCode declares no vision/output limits, so vision supported and output limit zero.
Sources: `internal/ai/catalog/catalog.go` (`Service`, `List`, `SupportsVision`, `DefaultBaseURL`)

### [X] Administrator settings, live swap, and write-only keys
`GET /api/admin/settings` reports active provider, model, global limit, per-provider key-configured booleans only, and ChatGPT endpoint/authenticated/client-version/originator — never key or token values. `PUT /api/admin/settings` applies provider/model/limit/write-only keys (empty key value means unchanged) to candidate config, validates, builds new provider, persists atomically (private 0600 temp file, fsynced, renamed), then atomically swaps runtime provider; any failure leaves prior config and running provider unchanged. In-flight requests finish on provider they started with. `GET /api/admin/ai/models?provider=<id>` returns filtered catalog, `400` for unknown provider, `200` with the stale cached list on refresh failure when a cached list exists, and `502` only when `List` returns an error (no stale cache) or, for ChatGPT, the active provider is not a ChatGPT provider.
Sources: `internal/admin/admin.go` (`getSettings`, `putSettings`, `buildProvider`, `listAIModels`), `internal/config/config.go` (`WriteAtomic`), `internal/usage/usage.go` (`SetProvider`), `web/src/features/admin/ai-settings.ts`

## Constraints

- Provider traffic, credentials, and request bodies remain server-side; API keys and tokens never returned by administration, logged, or projected to browsers.
- One global daily token limit belongs to active provider; global permit and queue (see [chat](chat.md)) are provider-independent and unaffected by swap.
