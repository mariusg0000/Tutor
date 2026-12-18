# Chat

WHAT: Authenticated learner chat through server proxy: owner-scoped context assembly, correlated SSE streaming with browser-mediated tool round trips, persisted ordered provider sessions, daily token quota, and bounded concurrency.
HOW: Browser sends correlated requests and renders sanitized text projection only. Server owns provider traffic, credentials, raw lesson content, and hidden instructions; provider selection and adapters are specified in [provider](provider.md).

## Scope

Ordinary learner turns, automatic execution-evidence turns, and automatic session-opening turns; server-owned context; correlated SSE; browser tool results; session persistence; quota and admission. Tool schemas and provider protocols belong to [provider](provider.md).

## Requirements

### [X] Authenticated server-proxied chat requests
`POST /api/ai/chat` requires authentication; unauthenticated requests are rejected before any provider work. Body is strictly parsed and validated (`project_id`, UUID `request_id`/`user_message_id`/`assistant_message_id`, kind-specific fields). Project and Goals must be owned by requesting user, otherwise `404 project_not_found`. No configured provider yields `503 ai_unavailable`. Three request kinds: learner text, execution evidence (attempt status, diagnostic, console text, code change), session opening. Session opening is accepted only for empty project context (`409 ai_opening_not_available` otherwise) and its provider-only instruction is never persisted.
Sources: `internal/conversations/conversations.go` (`chatHandler`, `ValidateRequest`, `parseRequest`), `internal/routes/routes.go` (`Router`)

### [X] Server-owned context assembly
Server builds provider instructions and ordered inputs per provider round from freshly loaded data: learner profile with language from account settings, owner-scoped saved Goals (presented as outcome context, not instructions), learner achievements text, ordered saved session, and linked lesson Markdown when project is lesson project. Lesson style directives replace general project directives for lesson projects; lesson content including Starter Code, Completion Criteria, and Tutor Guidance is used privately and never quoted to learner. Browser receives no credentials, raw lesson Markdown, prompts, or hidden instructions.
Sources: `internal/conversations/conversations.go` (`RunChat`), `internal/conversations/context_builder.go` (`Build`, `FormatUserInfo`, `SESSION_OPENING_INSTRUCTION`), `internal/project_context/project_context.go` (`LoadOwnerScoped`), `internal/learning/learning.go` (`RawMarkdownForProject`), `internal/achievements/achievements.go`

### [X] Correlated streaming, cancellation, and tool round trips
Chat streams as SSE (`text/event-stream`, no-cache). Every event carries `project_id`, `request_id`, `user_message_id`, `assistant_message_id`. Event flow: `phase` (`queued` then `streaming`), `text_delta`, optional `tool_call`, `lesson_completed` where applicable, and exactly one `terminal` outcome (`completed`/`failed`/`cancelled`). Browser abort cancels server work via request context. Provider tool calls suspend interaction until browser posts matching result to `POST /api/ai/chat/tool-result` (owner, correlation, call id, and tool name must match pending call; validated result shape) or 30s tool wait expires. Stale or mismatched events/results are rejected or ignored by correlation checks in browser and server.
Sources: `internal/conversations/conversations.go` (`RunChat`, `SendEvent`, `waitForTool`, `toolResultHandler`), `web/src/api/index.ts` (`streamTutorChat`), `web/src/features/workspace/Workspace.tsx`

### [X] Persisted ordered provider sessions and browser projection
Raw session per project is ordered `user`/`assistant`/`tool` messages stored server-side, owner-scoped on load. Content bounded at 20,000 characters per message and 8,000 characters per tool-call arguments. On every load, incomplete tool rounds and stray tool results are removed and sanitized form is persisted back. Browser projection derives only visible user/assistant text (tool messages excluded, speech transcript split from visible assistant text); browser history is not persistence format.
Sources: `internal/project_context/project_context.go` (`Validate`, `Sanitize`, `LoadOwnerScoped`, `AppendUser`, `SaveAssistant`, `AppendTool`, `Response`, `SplitTutorResponse`)

### [X] Daily quota, usage recording, and concurrency admission
Usage counted per user per Europe/Bucharest calendar day against single global `daily_token_limit` of active provider; at/over limit admission returns `429 ai_limit_reached`, also rechecked before each provider round. On completed interactions, missing input/output figures are estimated at `(chars+3)/4` tokens for the input/output fields and flagged estimated (also when only the total is missing), but the total is `NormalizeTotal` on the original provider fields (missing counts as 0, positive provider total wins, else non-negative input+output), so estimated input/output are excluded from the total; failed interactions estimate both figures, are flagged estimated, and their total is the sum of the estimates. Usage persisted per user/request/model/status and merged across tool rounds of one request. Admission: at most one outstanding interaction per user (`409 ai_request_active`), at most 9 outstanding reservations globally (`503 ai_queue_full`), one global provider permit held per provider round with 30s acquisition timeout (`ai_queue_timeout`). Learner UI shows no numeric token count, remaining quota, or monthly quota; non-AI lesson, editor, interpreter, and graphics features remain usable when chat is limited or unavailable.
Sources: `internal/usage/usage.go` (`Reserve`, `AcquireProvider`, `LocalDate`, `CurrentTotal`, `RecordUsage`, `EstimateTokens`, `NormalizeTotal`), `internal/conversations/conversations.go` (`UsageAccumulator`)

## Constraints

- Provider is single global active provider; per-user provider or model selection does not exist. See [provider](provider.md).
- Credentials and raw provider payloads stay server-side; errors sent to browser are bounded codes, not provider bodies.
