# Web Workspace

WHAT: Authenticated browser workspace: auth gate, Code/Lessons/Admin modes, editor and execution panels, learner tools, Tutor chat with speech, lessons, and localization.
HOW: App owns session and locale state behind cookie auth; Workspace owns project, execution, chat, and layout lifecycles and delegates rendering to header, lessons, admin, graphics, and celebration features. Graphics surface contract: [graphics](../graphics/graphics.md).

## Scope

Browser UI only. Interpreter language/execution and server contracts are inputs consumed through `web/src/api/index.ts` and the execution worker; this document covers layout, modes, persistence triggers, panels, and presentation. One `main.py` editor tab; no multiple tabs or quizzes.

## Requirements

### [X] Session gate and account lifecycle

Workspace mounts only after a cookie-authenticated session check succeeds. States: checking, unavailable (retry), unauthenticated (sign-in/register forms), authenticated. Sign-in and registration (username, password, language, age, sex, optional avatar, optional TTS voice) go through the API layer; registration outcome distinguishes created vs pending approval. Logout clears user and returns to sign-in. A 401 from an authenticated call expires the session back to the gate. Session responses supply user (`id`, `username`, `role`, `language`, `avatar`), available languages, and the persisted locale, which becomes the active UI locale.
Sources: `web/src/App.tsx` (`App`, `handleLogout`, `handleSessionExpired`), `web/src/api/index.ts` (`getSession`, `login`, `logout`, `registerUser`)

### [X] Header and account menu

Header shows mode controls (Code, Lessons, and Admin only for `role === "admin"`) with `aria-pressed` selection state, optional project controls in Code mode, and an account disclosure: avatar image or generic icon, username, language selector populated from server-available languages, a disabled Settings button, and Log out. Clicking outside the disclosure closes it. Language change persists through the API before the menu closes; busy and error states (saving, failure, logout failure) render inline. Locale state lives in the parent and is passed down as translator.
Sources: `web/src/features/workspace/WorkspaceHeader.tsx` (`WorkspaceHeader`), `web/src/App.tsx` (`handleLanguage`)

### [X] Code and Lessons modes, Admin mode

Mode is local workspace state (`code` default). Entering Lessons while a program is running, paused, or waiting for input calls `stopPython()` and then proceeds into Lessons mode (it is not blocked); entering while already in Lessons mode is a no-op. Lessons mode renders the lesson catalog/detail surface; Code mode renders the full workspace; Admin mode (admin role only) renders the dashboard. The celebration overlay can appear over any mode.
Sources: `web/src/features/workspace/Workspace.tsx` (`mode`, `handleEnterLessons`, `handleEnterAdmin`), `web/src/features/workspace/WorkspaceHeader.tsx` (`WorkspaceHeader`)

### [X] Resizable three-zone layout with persisted splits

Code mode is a split grid: editor zone left, output zone middle/right-column top, Tutor chat right. Three splitters (main editor/output, editor/lower panel, output/chat) are pointer- and keyboard-operable separators with clamped ratios — main and right splits 0.25-0.75, lower-panel split 0.10-0.50. Split ratios load from per-user layout preferences on mount, are clamped to those ranges, and save back debounced 500 ms after the last change, only after hydration. A 401 during load/save expires the session.
Sources: `web/src/features/workspace/Workspace.tsx` (`MIN_RATIO`, `MAX_RATIO`, `MIN_ASSET_RATIO`, split handlers), `web/src/api/index.ts` (`getLayoutPreferences`, `saveLayoutPreferences`)

### [X] Editor, projects, and execution controls

Exactly one editor tab, `main.py`, in a Python Monaco editor (dark theme, minimap off, font size 16). Project controls select, create, and rename projects; with zero projects a gate prompts creation instead of the editor. Run/Step/Pause/Stop buttons enable per runtime state: Run disabled while loading/running/waiting-input and starts from ready/failed or resumes from paused; Step disabled while loading/running/waiting-input; Pause only while running; Stop while running/paused/waiting-input. Editor drag-and-drop and asset insertion edit the source. Starting a fresh run/step first saves the source snapshot, then clears the execution view (transcript, variables, scene, highlight) and posts `start-run` with source and asset descriptors to the worker.
Sources: `web/src/features/workspace/Workspace.tsx` (`runPython`, `stepPython`, `pausePython`, `prepareNewPython`, `beginPython`, `clearExecutionView`)

### [X] Console panel and ordered input

Output panel has Console and Graphics tabs; the first graphics command of a scene switches to Graphics, and switching back to Console clears focused graphics key state. Console is a single ordered transcript (program output plus echoed input). While the worker waits for input, the transcript textarea becomes editable only for the trailing prompt+answer segment: edits outside that suffix, or containing newlines, are rejected; Enter (no modifiers) submits, appending prompt and answer to the transcript and recording the input value on the attempt. Output truncation is surfaced to the learner. Text sent to Tutor as execution evidence is reduced: beyond 10 lines, first 5 and last 5 lines are kept with an omitted-lines marker.
Sources: `web/src/features/workspace/Workspace.tsx` (`reduceConsoleText`, `handleInputChange`, `submitInput`, `selectOutputTab`)

### [X] Lower panel: Goals, Variables, My Assets

Lower panel tabs default to Variables. Goals is a textarea bound to project goals; Variables renders the snapshot table with per-variable latest-change records merged across batches (a batch with no change for a variable leaves its previous entry intact) plus a transient highlight for the latest batch; the editor highlight is set unconditionally to `message.line` on each worker `output`, `snapshot`, and `input-request` event (no variable-change priority or fallback to the last executed line), when `line` is present on a terminal result, and on learner-audio failure for a completed attempt. Sprite property changes are reported with property name and old/new values. My Assets lists authenticated assets with `assets/`-prefixed paths, upload, delete, and insert-path into the editor.
Sources: `web/src/features/workspace/Workspace.tsx` (lower panel rendering), `web/src/features/execution/variable-changes.ts` (`mergeVariableChanges`)

### [X] Autosave and flush boundaries

Source autosaves 500 ms after the last edit per project (snapshot-based; stale snapshots do not overwrite). Goals autosave 500 ms after the last edit, chained after any in-flight goals save, and are skipped entirely for read-only goals. Pending goals saves flush before sending a Tutor question, but pending code saves do not; a fresh Run/Step saves the current source snapshot directly before execution (via `prepareNewPython`), while `flushCodeSave` (code, then goals) is used only by `prepareProjectSwitch` before leaving the current project. There is no explicit Save control for source or goals. Layout splits autosave as described above; sound preference persists separately (see speech).
Sources: `web/src/features/workspace/Workspace.tsx` (`saveProjectSnapshot`, `saveGoalsSnapshot`, `flushPendingGoalsSave`, `flushCodeSave`, `prepareNewPython`, `prepareProjectSwitch`, autosave effects), `web/src/api/index.ts` (`saveProjectFile`, `saveProjectGoals`)

### [X] Lessons surface

Catalog lists lessons with count and per-lesson status (not started, in progress, completed). Selecting a lesson loads detail: goals, concepts, ordered learning path (explanation, task, checkpoint, hint per step), progress summary/current step, and conversation checkpoints with optional code/output snapshots. Actions: Start when no session exists, Open project when a session exists, Reset only with a session (confirmation copy states conversation, progress, and code are permanently deleted). Loading, error-with-retry, and empty states are rendered. Progress display is read-only in this surface; linked lesson project Goals are read-only in Code mode.
Sources: `web/src/features/learning/LessonsView.tsx` (`LessonsView`), `web/src/features/workspace/Workspace.tsx` (lesson handlers), `web/src/api/index.ts` (`listLessons`, `getLesson`, `startLesson`, `resetLesson`)

### [X] Tutor chat, code proposals, and tool results

Chat panel shows an ordered transcript (learner and tutor messages with avatars), a compose box disabled while a request is active, and a send/stop control. Sending awaits only a pending goals flush first (no code flush) before `streamTutorChat`. Tutor code proposals render as staged removed/added diffs with explanation and accept/reject/explain controls, dismissible by undo/redo keys; acceptance applies only the staged range. Tool results for tutor-initiated runs, input waits, and graphics reads are submitted back through the API layer with reduced console text. Failed replies clear any staged proposal and surface a localized failure message.
Sources: `web/src/features/workspace/Workspace.tsx` (`submitTutorQuestion`, `flushPendingGoalsSave`, chat rendering, proposal staging, tutor tool handling), `web/src/api/index.ts` (`streamTutorChat`, `submitTutorToolResult`)

### [X] Tutor speech and learner audio channels

Two independent Web Audio channels. Tutor speech: completed tutor replies with available speech auto-play when the sound preference is on; the preference toggles from the chat sound button and persists via sound preferences, loaded at workspace start. Per-message play/stop fetches speech audio for that message; a second play stops the first (single channel, token-guarded). Learner audio: worker play/loop/stop commands fetch authenticated asset audio, decode, and play through a generation-token controller; Pause suspends at elapsed offset (loop-aware), resume restarts from offset, Stop/New-run/project-change cancels in-flight fetch/decode. Failure of either channel never breaks execution or chat.
Sources: `web/src/features/workspace/Workspace.tsx` (`playTutorSpeech`, `toggleSound`, `clearAudio`), `web/src/features/execution/learner-audio.ts` (`LearnerAudioController`), `web/src/api/index.ts` (`fetchTutorSpeech`, `fetchAssetContent`, `getSoundPreferences`, `saveSoundPreferences`)

### [X] Lesson completion celebration

A `lesson_completed` event shows a modal celebration card with success or partial outcome text and a Continue button that dismisses it. Success outcome additionally plays a Web Audio victory fanfare (six-note fanfare ending on a sustained high note, lowpass-filtered sawtooth); partial outcome shows the card without fanfare. Fanfare failure is swallowed silently. The fanfare channel is separate from tutor speech and learner audio.
Sources: `web/src/features/workspace/Workspace.tsx` (celebration overlay rendering), `web/src/features/celebration/sound.ts` (`playVictoryFanfare`)

### [X] Localization registry

UI text resolves through a translator created from the active locale over a messages record keyed by locale. Supported locales: `ro en de fr es it pt pl nl hu`; English defines the exact message-key shape, each locale supplies the full shape, and later locales in the file layer over earlier ones with explicit overrides. Message parameters interpolate `{name}` placeholders; unknown placeholders are left as-is. Interpreter diagnostics render as localized `Line L, column C:` prefix plus localized message resolved by error code; English diagnostic text is derived from the interpreter's English messages, other locales carry explicit translations. Initial locale comes from the browser language when supported, else English; after sign-in the account language wins.
Sources: `web/src/localization.ts` (`LOCALES`, `createTranslator`, `formatDiagnostic`, `initialLocale`, `messages`)

### [X] Admin dashboard UI

Admin mode loads users, settings, and stats together, with loading and retry-on-error states. Overview shows user counts (admins, learners, disabled) and a 14-day AI-usage chart with per-day requests/tokens on hover. Users panel: searchable, sortable table with create/edit modal (username, password, role, language, age, sex, avatar, TTS voice; blank password keeps current), approve for pending users, enable/disable, and confirmed delete (self-delete blocked in copy). User detail modal shows member-since, per-user AI usage chart, achievements text, projects (with lesson-linked badges), and lesson sessions. Settings form holds server fields (bind address, database path, asset storage path, secure-cookie flag, TTS quota project, registration mode with restart-required hint) and AI provider fields (provider, model list with vision annotation, per-provider write-only API keys, daily token limit, ChatGPT endpoint/auth status). API keys are never prefilled: blank keys are omitted from the sent AI block, keeping the configured key. The AI block is sent whenever a saved AI block exists (`settings.ai !== null`, regardless of dirty state); when none exists it is sent only with a recognized provider, non-empty model, positive-integer daily token limit, and that provider's non-empty key. `aiSettingsDirty` only feeds the refresh-with-unsaved-settings confirmation, not the send decision. Refresh with unsaved settings asks for confirmation; save errors and success notices render inline.
Sources: `web/src/features/admin/AdminDashboard.tsx` (`AdminDashboard`), `web/src/features/admin/ai-settings.ts` (`draftFromAISettings`, `aiUpdateFromDraft`, `aiSettingsDirty`, `shouldSendAISettings`, `modelOptionLabel`), `web/src/api/index.ts` (`listAdminUsers`, `getAdminSettings`, `getAdminStats`, `saveAdminSettings`)

### [X] API client boundary

All server calls go through one module using relative routes with the session cookie included; it owns multipart upload encoding and binary (asset/speech) responses, typed request/response shapes for auth, projects, goals, assets, lessons, layout/sound preferences, tutor chat streaming and tool results, and admin operations. Callers handle `ApiError` status (401 expires session) and map failures to localized messages.
Sources: `web/src/api/index.ts` (`ApiError`, `streamTutorChat`, `fetchAssetContent`, `fetchTutorSpeech`)

## Constraints

- All workspace state resets on project change (execution view, scene, learner audio) and on session expiry; creating the worker re-runs its generation guard so stale worker messages are ignored.
- Settings button in the account menu is rendered disabled; account settings beyond language, avatar display, and logout are not exposed in the workspace UI.
