# Sandbox

WHAT: Browser-owned execution boundary for learner programs.
HOW: One generation-scoped dedicated worker per session, correlated typed messages, saved-source snapshots, replace-on-stop cancellation, and no server/host capability; language contract in [Language](language.md).

## Scope

Worker lifecycle, saved-source execution, interactive I/O, capability exclusions, bounded execution, stale-message handling, and learner evidence. Graphics rendering and pointer hit-testing are browser-surface concerns outside this boundary.

## Requirements

### [X] Dedicated worker lifecycle

One dedicated module worker runs the interpreter per workspace session. `createWorker` (initial mount, project change, and stop) terminates the previous worker, stops learner audio, clears scene resources, and increments a generation counter; workspace unmount terminates the worker. A new run/step via `prepareNewPython` reuses the existing worker — it does not terminate or create a worker — and posts a new `start-run` to it, where the worker replaces its `Interpreter` instance. Stop (`stopPython`) terminates and replaces the worker rather than sending a stop message, so a stopped session cannot resume. A terminal result does not terminate the worker: worker-side it only drops the interpreter instance for non-`completed` statuses, and workspace-side `completeExecution` likewise does not replace the worker (its non-`completed` branch only stops learner audio). The worker posts `ready` on startup; the workspace then accepts execution requests.
Sources: `web/src/features/workspace/Workspace.tsx`, `web/src/workers/interpreter.worker.ts`

### [X] Typed correlated protocol and stale rejection

All browser-to-worker and worker-to-browser messages are typed request/response unions. Session requests carry a numeric `requestId`; responses include `ready`, `output`, `snapshot`, `graphics`, `audio-command`, `drag-registration`, `event-idle`, `input-request`, `paused`, and `terminal-result`. The workspace ignores messages whose worker generation or `requestId` does not match the active session. The worker likewise ignores requests whose `requestId` is not the active one. Audio commands carry incrementing `commandId`s scoped to the session; audio failures are accepted only when request, command, generation, and attempt still match, otherwise they are treated as stale and ignored.
Sources: `web/src/contracts/index.ts`, `web/src/workers/interpreter.worker.ts`, `web/src/features/workspace/Workspace.tsx`

### [X] Saved-source execution and evidence boundary

Each run or step session starts only after `saveProjectSnapshot` resolves `true` for the source captured when `prepareNewPython` was called. That save can return `true` even if the current editor source has since changed (the changed-source case returns `true` without marking the captured snapshot saved), and `prepareNewPython`/`beginPython` do not recheck the current editor source before starting, so the worker receives the captured immutable source snapshot plus asset descriptors (id, path, media type) and never live editor state. Learner terminal results may send bounded execution evidence (status, diagnostic line/message in English, reduced console text, code-change summary). Tutor-originated runs are excluded from learner evidence. Save failure (resolving `false`) aborts starting a new session. The server does not execute learner code.
Sources: `web/src/features/workspace/Workspace.tsx`, `web/src/workers/interpreter.worker.ts`, `web/src/contracts/index.ts`

### [X] Run, step, pause, input, and sleep control

`start-run` begins in run or step mode. Run mode executes continuously in time slices until input suspension, sleep, event-idle, pause, or terminal result. Step mode executes one statement (or one handler statement after an event) and then posts `paused`. `pause` stops the run loop, preserves sleep remaining time, and freezes handler execution; `resume-run` resumes run mode and resumes paused learner audio. Input requests flush pending output/graphics/snapshot first, suspend without blocking the browser, and on `input` submission execution continues in run mode or returns to paused in step mode. `sleep` is timed in the worker with a cancellable/pausable timer, flushing batched state before the wait. Keys and pointer events arriving for the active request are forwarded to the interpreter; pointer events only advance an event-idle session in run mode, or one statement when step is armed.
Sources: `web/src/workers/interpreter.worker.ts`, `web/src/contracts/index.ts`, `web/src/features/workspace/Workspace.tsx`

### [~] Time-slice yielding and batched output

The worker runs in approximately 12 ms time slices instead of a fixed step count, yielding to the event loop between slices. Within a slice, graphics commands, output text, and variable snapshots/changes are buffered and normally posted once per kind per slice (one `commands` array, one concatenated output text, one snapshot with per-variable latest changes), but `flush()` also runs mid-slice immediately before an `audio-command` post and before a `drag-registration` post when eligible ids change, so batches of a kind can split within a single ~12 ms slice. Buffers flush at slice end and before any message that must reflect latest state: input request, sleep start, pause, single step completion, drag-registration change, audio command, event-idle, and terminal result. Terminal results emitted by the worker carry status (`completed` | `syntax-error` | `runtime-error` | `limit-error`), duration, optional line, optional English error, optional structured diagnostic, and an `outputTruncated` flag; the interpreter's terminal step excludes `cancelled`. Stopping is handled workspace-side in `stopPython` (local cancelled state, audio stopped, worker terminated/replaced via `createWorker`), not by a worker terminal result. On non-completed terminal results the worker drops its interpreter instance; editor state already committed in the workspace is retained.
Partial: `cancelled` exists in the `PythonWorkerResponse` protocol type but the worker never emits it.
Sources: `web/src/workers/interpreter.worker.ts`, `web/src/contracts/index.ts`

### [X] Interactive event dispatch and cancellation

After sequential initialization, a program with handlers or an active audio loop becomes interactive and posts `event-idle` instead of terminating; idle does not busy-poll. Pointer events accepted by the interpreter queue serially (clicks bounded, drags coalesced per sprite); drag-eligible sprite ids are posted when registration changes. Pause freezes handler execution; step at event-idle arms one statement of the next event handler. Stop, a new run, project change, error, and unmount end the interactive session, terminate/replace the worker, and clean up learner audio. A late learner-audio failure updates local execution state to a visible runtime failure but cannot amend execution evidence already submitted to the server.
Sources: `web/src/workers/interpreter.worker.ts`, `web/src/features/workspace/Workspace.tsx`, `web/src/features/execution/interpreter.ts`

### [X] Tutor-originated bounded observation

Tutor-originated runs execute in the same worker but do not autoplay learner audio. At first input request or event-idle, the pending Tutor tool result is completed with a bounded `waiting_for_input` observation (prompt and reduced console, or a graphics-interaction waiting note) while the learner program remains active in the browser. Tutor runs produce no learner execution evidence.
Sources: `web/src/features/workspace/Workspace.tsx`, `web/src/workers/interpreter.worker.ts`

## Constraints

The worker has no browser DOM, host, network, package, filesystem, process, native, or privileged-server capability; it receives only source text and asset descriptors and posts typed commands. Learner asset access is by approved asset path/id through the browser, never arbitrary URLs or filesystem paths from learner code. Capability exclusions and language limits are specified in [Language](language.md).
