# Platform Server

WHAT: Private Go server contract for configuration, authentication, owner-scoped persistence, administration, CLI, usage controls, private assets, and deployment integration.
HOW: Validated configuration and SQLite are server authority; every authenticated route scopes data to session owner; nginx serves browser assets separately (see [architecture.md](architecture.md)).

## Scope

Self-locating startup, configuration validation and atomic persistence, SQLite schema ownership, cookie-session authentication and registration modes, HTTP and CLI account administration, AI provider administration, usage quotas and concurrency, private assets, projects, per-user preferences, and deployment integration. Excludes learning/conversation content rules beyond persistence and quota boundaries they consume.

## Requirements

### [~] Self-locating startup and command dispatch

Executable resolves configuration as `<binary dir>/../config/tutor.json` (symlinks evaluated), with no mandatory positional config argument. No arguments runs server; `user ...` runs local account administration against database; `auth chatgpt --no-browser` runs ChatGPT headless authentication flow and stores result through configuration path. Malformed invocations other than bare `user` fail parsing, print usage to stderr, and exit `1`; errors from load/run likewise exit `1`. Bare `tutor-server user` with no second argument panics with index out of range in `Parse` instead of printing usage. CLI user commands open same configured database path as serve mode, so database and asset paths resolve relative to process working directory.
Partial: `tutor-server user` with no second argument panics instead of printing usage and exiting non-zero cleanly.
Sources: `cmd/tutor-server/main.go` (`main`), `internal/config/config.go` (`DefaultPath`), `internal/cli/cli.go` (`Parse`, `Usage`)

### [X] Configuration validation

Configuration JSON decoded with unknown fields rejected, then validated in fixed order. `registration_mode` defaults to `closed` when empty and must be exactly `open`, `approval`, or `closed`. `bind_address` must parse as host:port with loopback IP host. `database_path` and `asset_storage_path` must be non-empty. Optional `ai` block: `provider` exactly `chatgpt`, `opencode_go`, or `commandcode`; `model` non-empty; `daily_token_limit` positive; `api_keys` keys only for `opencode_go`/`commandcode` with non-empty values; selected OpenAI-compatible provider requires its key; `chatgpt` requires subscription block with non-empty access/refresh tokens, positive expiry, endpoint `https` or loopback `http`, and fixed metadata `client_version` `0.144.0` with `originator` `codex_cli_rs`. Omitting `ai` runs server without AI provider. Example configuration uses `127.0.0.1:8080`, `session_cookie_secure: false`, `registration_mode: "closed"`.
Sources: `internal/config/config.go` (`Load`, `Validate`, `AIConfig.Validate`, `ChatGptSubscriptionConfig.validate`), `config/tutor.example.json`, `config/README.md`

### [X] Atomic configuration persistence

Configuration writes marshal indented JSON to private `0600` temporary file in destination directory, sync file, close, then rename over destination. Temporary file removed on failure paths; destination replaced only by synced complete file.
Sources: `internal/config/config.go` (`WriteAtomic`)

### [~] Startup wiring, health, and shutdown

Serve startup order: open database, load embedded lesson catalog (failure aborts before binding), initialize asset storage root, assemble state (with nil provider runtime), build provider from configuration when `ai` present and install it via `SetProvider`, create listener, serve. `SIGINT`/`SIGTERM` trigger graceful shutdown with 10-second timeout; database closed on return. `GET /health` runs `SELECT 1`: success returns `200 {"status":"ok"}`, failure returns `503 {"status":"unavailable"}`. Panicking handler is recovered as `500 server_error`. `ParseJSONBody` rejects bodies over 10 MiB and unknown fields where used (auth, projects, settings, conversations tool-result handlers); admin routes reject unknown fields via local `decode` but have no 10 MiB cap.
Partial: admin routes lack 10 MiB JSON body cap.
Sources: `internal/app/app.go` (`Run`), `internal/routes/routes.go` (`Router`, `healthHandler`, `recoverMiddleware`), `internal/persistence/persistence.go` (`Connect`), `internal/errorutil/errorutil.go` (`ParseJSONBody`), `internal/admin/admin.go` (`decode`)

### [X] SQLite connection and schema ownership

Database opened with foreign keys enforced, `busy_timeout(5000)`, pool capped at 5 connections. Go startup does not create or migrate tables; `server/schema.sql` is applied externally when a fresh database is built, and server assumes migrated database at configured path. Schema defines: `users` (username `COLLATE NOCASE` unique, role `admin|learner`, `disabled`, `approved`), `sessions` (unique `token_hash`), `projects`/`project_files`/`project_contexts`, `lesson_sessions`/`lesson_messages`, `ai_usage` (unique user+request, `operation='chat'` only, status `completed|failed|cancelled`), `assets` (user or project scope enforced by check constraint, SHA-256 digest length/charset checked, unique logical path per user scope and per project scope), `user_profiles`, `user_sound_preferences`, `user_layout_preferences` (ratio ranges checked), `user_achievements`, `chat_tts_audio`. Dependent rows cascade on user/project/session deletion via foreign keys. Indexes cover session expiry/user, project owner, lesson owner/session, and usage user+date.
Sources: `internal/persistence/persistence.go` (`Connect`), `server/schema.sql`

### [X] Passwords, usernames, and profiles

Usernames 3–32 bytes: first byte ASCII lowercase letter, rest ASCII lowercase letters, digits, `_`, or `-`; uniqueness case-insensitive. Passwords stored only as Argon2id PHC strings (16-byte random salt, `m=19456,t=2,p=1`, 32-byte key); verification parses stored parameters, rejects malformed encodings, and compares in constant time. Every account has complete profile row created in same transaction as user row: language exactly one of ten registry codes (`ro`, `en`, `de`, `fr`, `es`, `it`, `pt`, `pl`, `nl`, `hu`), `sex` exactly `male|female`, age integer with no range check, avatar optional and if present one of ten codes (`boy01`–`boy05`, `girl01`–`girl05`), plus optional TTS voice. Profile reads validate language, sex, and avatar against registries.
Sources: `internal/users/users.go` (`ValidateUsername`, `HashPassword`, `VerifyPassword`, `Create`, `LanguageRegistry`, `AvatarCodes`, `Profile`)

### [X] Cookie sessions

Login verifies password and requires account approved and not disabled; unknown user, wrong password, disabled, and unapproved all return `invalid_credentials`. Successful login generates 32 random bytes encoded as opaque token; only SHA-256 digest stored in `sessions`. Session lifetime 7 days (`604800` seconds). Cookie `tutor_session`: `Path=/`, `HttpOnly`, `SameSite=Strict`, `Max-Age` equals session lifetime, `Secure` only when `session_cookie_secure` configured. Every authentication rechecks token digest, expiry, `disabled=0`, `approved=1`, and joined profile language/avatar validity. Logout deletes session row for presented token and always returns removal cookie. Password change and disabling account revoke all user sessions in same transaction as update.
Sources: `internal/auth/auth.go` (`SESSION_SECONDS`, `SessionCookie`, `RemovalCookie`, `Authenticate`, `Login`, `Logout`), `internal/users/users.go` (`SetPassword`, `SetDisabled`)

### [X] Registration modes

`POST /api/auth/register` is public only in non-closed modes: `closed` returns `403 registration_closed`. `open` creates approved account that can sign in immediately; `approval` creates pending account (`approved=0`) that cannot sign in until administrator approves. Request requires valid username, non-empty password, registry language, valid sex, and valid avatar when present; invalid input returns `400 invalid_registration`, duplicate username returns `409 username_taken`, success returns `201 {"approved":<bool>}`. Registration always creates `learner` role. `GET /api/auth/languages` publicly returns ten registry languages.
Sources: `internal/auth/auth.go` (`Register`, `RegisterAccountHandler`, `LanguagesHandler`), `internal/config/config.go` (`RegistrationOpen`, `RegistrationApproval`, `RegistrationClosed`)

### [X] HTTP account administration

All `/api/admin/...` routes require authenticated user with `admin` role: unauthenticated returns `401 authentication_required`, non-admin returns `403 admin_required`. Surface: list users, create user (approved immediately, role `admin|learner`), patch user (profile fields, role, disabled flag, password; disabling and password change revoke sessions), get user, delete user, approve user. Delete refuses self-deletion (`400 cannot_delete_self`), removes user's asset objects before deleting account row, then cascaded rows disappear. User detail adds usage days, projects, and lesson sessions for that user. Stats route returns user/project/lesson/asset totals plus 14-day AI usage series (today plus previous 13 days, `Europe/Bucharest` dates, zero-filled).
Sources: `internal/admin/admin.go` (`Register`, `requireAdmin`, `createUser`, `patchUser`, `deleteUser`, `approveUser`, `getStats`, `userDetailHandler`), `internal/users/users.go` (`ListUsers`, `GetUserByID`, `UpdateProfile`, `SetRole`, `DeleteUser`, `SetApproved`)

### [X] AI provider administration and model catalog

`GET /api/admin/settings` returns safe view only: bind/database/asset paths, cookie-secure flag, TTS quota project, registration mode, TTS voice options, and AI selection (`provider`, `model`, `daily_token_limit`, per-provider `api_keys_configured` booleans, ChatGPT endpoint/authenticated flag/client metadata). Secret values (API keys, ChatGPT tokens) never appear in response. `PUT /api/admin/settings` applies partial update to cloned candidate (empty API-key string means unchanged; ChatGPT credentials are not editable through this route), validates candidate, and builds new provider before persisting. Only after provider builds successfully does it atomically write configuration, swap live configuration, and swap live provider; rejected update leaves running provider and on-disk configuration unchanged. Changes to bind address, database path, asset path, and cookie-secure flag persist to file but take effect only on restart, while provider/model/limit changes take effect without restart. `GET /api/admin/ai/models?provider=...` is admin-only, accepts exactly three provider ids, requires active ChatGPT provider for `chatgpt` (otherwise `502 provider_unavailable`), and returns live catalog models or `502 provider_unavailable` on provider failure.
Sources: `internal/admin/admin.go` (`safe`, `getSettings`, `putSettings`, `buildProvider`, `listAIModels`), `internal/config/config.go` (`WriteAtomic`), `internal/usage/usage.go` (`SetProvider`)

### [~] CLI account administration

`user create <username>` interactively prompts language (ten codes), age, sex, avatar (required code), and password with confirmation (no-echo read, preferring `/dev/tty`); creates approved `learner` in one transaction. `user set-password` prompts with confirmation, updates hash, and revokes sessions. `user set-avatar <username> <code>` accepts only valid avatar codes. `user set-role <username> <admin|learner>` changes role. `user disable|enable` toggles disabled flag, revoking sessions on disable. `user list` prints tab-aligned `ID USERNAME ROLE STATUS LANGUAGE AGE AVATAR` table (`active|disabled|pending`, `-` for no avatar) or `No users.` when empty. Unknown or malformed invocations other than bare `user` print exact usage string to stderr and exit `1`; bare `tutor-server user` panics with index out of range.
Partial: `tutor-server user` with no second argument panics instead of printing usage and exiting non-zero cleanly.
Sources: `internal/cli/cli.go` (`Parse`, `RunAdmin`, `printUserList`, `PromptPassword`, `ParseProfile`), `internal/users/users.go` (`SetAvatar`, `SetRole`), `cmd/tutor-server/main.go` (`main`)

### [X] Usage quotas and provider concurrency

AI runtime holds optional provider behind lock; provider replacement is atomic for later requests, nil provider means AI unavailable. Admission per user: at most one outstanding request per user (`request_active`), at most 9 outstanding reservations globally (`queue_full`). Provider permit: single global slot; acquisition times out after 30 seconds (`queue_timeout`). Daily quota sums `ai_usage.total_tokens` for user on current `Europe/Bucharest` local date (UTC fallback if timezone load fails) and rejects when current total reaches configured `daily_token_limit`. Usage recording upserts by `(user_id, request_id)`, merges input/output/total tokens, replaces terminal status, keeps maximum estimated flag; token estimation is `(chars+3)/4` when provider totals absent; total falls back to non-negative input+output sum.
Sources: `internal/usage/usage.go` (`AiRuntime`, `Reserve`, `AcquireProvider`, `LocalDate`, `CurrentTotal`, `RecordUsage`, `EstimateTokens`, `NormalizeTotal`), `internal/conversations/conversations.go`

### [X] Private user assets

Asset HTTP surface is authenticated and user-scoped only (`scope='user'`): list, upload, download content, delete. Upload requires exactly one multipart part named `file` (extra non-`file` parts are skipped and accepted, a second `file` part is rejected); filename reduced to final component and must be single valid component (non-empty, not `.`/`..`, no `/`, `\`, or NUL). Limits: 10 MiB per file, and per-user user-scope totals at most 200 files and 100 MiB combined (`409 storage_limit` when exceeded); duplicate logical path returns `409 asset_name_exists`. Physical objects stored opaque at `<asset_storage_path>/<userID>/<uuid>` via temp file, sync, rename; records store new UUID id and storage key, size, media type (default `application/octet-stream`), and SHA-256 digest encoded raw-URL base64 (43 chars). Content responses set stored media type, `X-Content-Type-Options: nosniff`, and `Cache-Control: private, no-store`. Delete removes metadata row then object; account deletion removes all user asset objects first. Asset paths and objects are never served from filesystem paths directly; browser access goes through authenticated routes.
Sources: `internal/assets/assets.go` (`MAX_FILE_BYTES`, `MAX_GLOBAL_BYTES`, `MAX_GLOBAL_COUNT`, `AssetStorage`, `Register`, `readUpload`, `createAssetHandler`, `assetContentHandler`, `DeleteUserAssets`)

### [X] Owner-scoped projects

Project routes require authentication and scope every query to session owner; foreign or archived projects return `404 project_not_found` and are excluded from list/detail/update. Create trims name and requires 1–80 runes, creates project, single `main.py` file, and empty chat context in one transaction, returns complete detail. Rename applies same name rule. File update accepts only path `main.py` with content at most 200,000 bytes. Goals accept at most 2,000 runes and become read-only once a lesson session links to project (`409 project_goals_read_only`); detail exposes `goals_read_only` from same linkage. Archiving marks project archived, deletes its lesson sessions and cached speech rows, removes cached speech objects, and returns `204`.
Sources: `internal/projects/projects.go` (`Register`, `CreateForUser`, `DetailWithTx`, `ProjectName`, `FileContent`, `putProjectFilesHandler`, `putProjectGoalsHandler`, `archiveProjectHandler`)

### [X] Per-user preferences

Settings routes require authentication and scope rows to session user. Sound preference defaults to on when no row exists; update upserts `sound_on`. Layout preferences default to main `0.5`, right `0.5`, asset `0.15` when no row exists; update requires finite ratios with main/right in `[0.25, 0.75]` and asset in `[0.10, 0.50]`, otherwise `400 invalid_layout_preferences`, and upserts complete row. Language update accepts only ten registry codes, otherwise `400 invalid_language`, and persists to profile row read by session authentication.
Sources: `internal/settings/settings.go` (`Register`, `ValidLayout`, `getSoundHandler`, `putSoundHandler`, `getLayoutHandler`, `putLayoutHandler`, `putLanguageHandler`)

## Constraints

- Deployment tooling (`deploy/`, `dev.sh`) is local, gitignored, and untracked by git. nginx and systemd files under `deploy/` are local untracked templates rendered from local `.env` values by deployment script. Normal deploy builds browser, builds static `CGO_ENABLED=0` Go binary locally, transfers binary, rendered user systemd unit, `server/schema.sql`, and browser build; it never transfers or deletes private config, database, or asset storage. When neither bootstrap flag is set, remote service stops, fresh database is built from schema, existing rows copied table-by-table (users handle legacy rows without `role` column), old database renamed to timestamped `.bak`, new database moved into place, and remote schema copy removed. `--bootstrap-config` installs example configuration only when private config absent; `--bootstrap-system` installs nginx/systemd units and requires sudo, after which normal deploys need no sudo except possible `sudo apt-get install sqlite3` when remote `sqlite3` is missing (local deploy script behavior). Service runs as user systemd unit with restart `on-failure`, `NoNewPrivileges`, and `PrivateTmp`. Deploy finishes by polling loopback `/health` up to 10 times requiring exact `{"status":"ok"}`, then checking nginx serves `/` on its listen address. Local development script builds binary under `target/` (so binary-relative config resolves repository config) and runs server and Vite together in separate process groups.
- Loopback-only bind is validated at startup; deployment exposure depends on nginx/proxy in front of loopback server.
- Server assumes database already matches `server/schema.sql`; no startup migration path exists in Go code.
- The NAS has no `gcloud`, so Google TTS token refresh fails there; the server CLI must run from the deployment root (`cd <remote-root> && bin/tutor-server ...`) because the configuration path derives from the binary and `database_path` is relative.
- Credentials live only in private configuration file under `config/` (local config ignored by version control) and are never returned by admin settings routes.
- Relative database and asset paths resolve from process working directory; only configuration path is binary-relative.
