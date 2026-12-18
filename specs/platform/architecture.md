# Platform Architecture

WHAT: Boundaries between browser application, bounded learner-code worker, headless Go server, and nginx deployment layer.
HOW: Browser and worker own presentation and local execution; server owns authentication, private state, provider access, and durable application work; nginx owns static assets and same-origin proxying in deployment. Server details: [server.md](server.md).

## Scope

Browser/server composition, authenticated transport, worker execution, integrated graphics, speech playback, and static-asset serving. Excludes module-internal contracts owned by other subjects, except where they define a cross-boundary fact.

## Requirements

### [X] Browser and server ownership

Browser owns authentication state presentation, workspace interaction, educational interpreter execution, graphics rendering, and audio playback. Go server owns authentication, per-user persistence, private assets, provider and speech access, quotas, and application responses. Server persists learner code and never executes it; execution happens only in browser worker. Provider credentials and server internals stay server-side and do not enter browser or worker state.
Sources: `web/src/App.tsx`, `web/src/features/workspace/Workspace.tsx`, `internal/routes/routes.go`, `internal/projects/projects.go` (`MAIN_PATH`, `putProjectFilesHandler`)

### [X] Headless server composition

Server binary embeds lessons, prompts, and text-to-speech voice data, so runtime does not read those trees from filesystem. Startup connects database, loads embedded lesson catalog, initializes asset storage, assembles shared state (with nil provider runtime), builds optional provider and installs it via `SetProvider`, then binds listener. Route assembly mounts health plus module routes (`auth`, `projects`, `assets`, `admin`, `learning`, `conversations`, `settings`, `tts`) behind panic recovery that returns `500` `server_error`.
Sources: `embed.go`, `internal/app/app.go` (`Run`), `internal/state/state.go` (`AppState`), `internal/routes/routes.go` (`Router`, `recoverMiddleware`)

### [~] Authenticated same-origin transport

Browser reaches server only through same-origin HTTP API (`/api/...`): Vite dev proxy forwards to loopback server, deployed nginx proxies `/api/` to loopback server. Authenticated requests carry opaque session cookie; server rechecks account state per request (see [server.md](server.md)). JSON request bodies decoded via `ParseJSONBody` (auth, projects, settings, conversations tool-result handlers) are capped at 10 MiB and reject unknown fields; admin routes decode via local `decode` with unknown fields rejected but no 10 MiB cap; errors returned as `{"error":"<code>"}`. Chat and execution flows preserve correlation: browser tracks active chat `requestId` and ignores events not matching active project/request/message; worker protocol carries numeric `requestId` on every session message.
Partial: admin routes lack 10 MiB JSON body cap.
Sources: `web/vite.config.ts`, `internal/errorutil/errorutil.go` (`ParseJSONBody`, `WriteError`), `internal/admin/admin.go` (`decode`), `web/src/features/workspace/Workspace.tsx`, `web/src/contracts/index.ts` (`PythonWorkerRequest`, `PythonWorkerResponse`)

### [X] Bounded worker execution

Dedicated ES worker runs dependency-free educational interpreter. Worker code path uses no DOM, filesystem, network, or provider access; all input arrives as typed worker messages and all results leave as typed responses. Worker processes one active run, gates control messages (`resume-run`, `step`, `pause`, `input`, `keys`, `pointer`, `audio-failure`) on matching active `requestId`, runs interpreter in bounded time slices, and buffers output/graphics/snapshots flushed at slice boundaries or before input, pause, sleep, and terminal messages. Interpreter limits: source 200,000 characters, 100,000 statements, 100,000 output characters, 100,000 string characters, nesting depth 64, graphics commands 10,000 per run surface batch. Terminal statuses are `completed`, `syntax-error`, `runtime-error`, `limit-error`, `cancelled`.
Sources: `web/src/workers/interpreter.worker.ts` (`SLICE_BUDGET_MS`, `onmessage`), `web/src/features/execution/interpreter.ts` (`MAX_SOURCE_CHARACTERS`, `MAX_STATEMENTS`, `MAX_OUTPUT_CHARACTERS`, `MAX_STRING_CHARACTERS`, `MAX_NESTING`, `MAX_GRAPHICS_COMMANDS`), `web/src/contracts/index.ts`

### [X] Integrated graphics surface

Browser owns the single graphics surface (`surfaceId: "main"`); worker emits graphics commands, browser renders them. Browser ignores worker messages whose `requestId`, scene generation, or worker generation does not match active run, including stale sprite-load completions. Pointer and key events flow browser-to-worker under same correlation; sprite assets are descriptors (`id`, `path`, `media_type`) resolved by browser through authenticated asset routes, not by worker.
Sources: `web/src/contracts/index.ts` (`PythonWorkerResponse`), `web/src/features/graphics/GraphicsCanvas.tsx`, `web/src/features/workspace/Workspace.tsx`, `web/src/features/execution/interpreter.ts` (`GraphicsCommand`, `AssetDescriptor`)

### [X] Speech synthesis and playback ownership

Server owns speech synthesis: authenticated route resolves owner-scoped assistant message, synthesizes only valid completed Tutor transcript through external speech provider, stores MP3 bytes as private cached object, and serves cached audio on repeat requests. Browser owns playback: workspace holds one `AudioContext` for Tutor speech; automatic playback occurs only for completed messages with `speech_available` when persisted sound preference is on; explicit Play stays available for valid completed content regardless of automatic-playback preference. Learner-game audio is separate browser playback path driven by worker audio commands.
Sources: `internal/tts/tts.go` (`Register`, `speechHandler`), `internal/settings/settings.go` (`SoundPreferences`), `web/src/features/workspace/Workspace.tsx`, `web/src/features/execution/learner-audio.ts`, `web/src/api/index.ts`

### [X] Provider session projection

Raw provider chat session is persisted server-side per project. Sanitization runs on load: invalid or incomplete tool rounds are dropped before use or persistence. Browser receives text-only projection (message id, role, text, outcome, failure, timestamp, `speech_available`); tool calls, tool arguments, tool results, and provider-private data are not part of browser projection. Project detail returns this projection as its `context`.
Sources: `internal/project_context/project_context.go` (`Sanitize`, `Response`, `ProjectContextResponse`), `internal/projects/projects.go` (`DetailWithTx`)

### [~] Static assets and deployment proxy boundary

Production: nginx serves built browser assets and proxies `/api/`; Go serves API only. Immutable one-year cache for content-hashed JS/CSS under `/assets/`, `no-cache` for `index.html`/SPA fallback/stable-named assets, SPA fallback to `index.html`, disabled proxy buffering/cache, forwarded host/IP/forwarding headers, and 190s proxy read timeout are settings in local untracked nginx deployment config, not version-controlled in this repo and unverified here. Development: Vite serves browser app and proxies only `/api` to loopback server; worker output format is ES.
Partial: nginx cache, fallback, and timeout values are local untracked deployment settings, unverified in public repo.
Sources: `web/vite.config.ts`, `internal/config/config.go` (`Validate`)

## Constraints

- Go bind address must be loopback; external exposure is through nginx/proxy layer in front, never direct browser-to-provider access.
- No offline synchronization contract: local browser continuation is transient; durable shared state requires authenticated server request.
- External providers (selected AI provider, speech provider) remain server-side dependencies; browser and worker never receive provider credentials.
