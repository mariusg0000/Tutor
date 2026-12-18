# Server configuration

Copy `tutor.example.json` to the ignored local path `config/tutor.json`, then run the server binary from `bin/` (the configuration path is derived from the binary location: `../config/tutor.json`):

```text
./tutor-server
```

The configuration has these required fields:

- `bind_address` is a loopback IP socket address such as `127.0.0.1:8080`.
- `session_cookie_secure` is required; use `false` only for trusted-LAN plain HTTP, and use `true` when Tutor is accessed through HTTPS, including a future HTTPS reverse proxy. Changing the mode requires restarting the server. `HttpOnly` and `SameSite=Strict` remain enabled in both modes.
- `database_path` is a non-empty SQLite path resolved relative to the process working directory.
- `asset_storage_path` selects the server-private root for opaque user asset objects; relative paths resolve from the process working directory.
- `registration_mode` is the future self-registration policy. It accepts exactly `open`, `approval`, or `closed` and defaults to `closed`; it does not add self-registration in this release.

JSON stores static settings. Profiles live in SQLite and are read from SQLite at runtime.

`user create` writes the complete base profile to SQLite. `PUT /api/settings/language` accepts the same ten exact lowercase codes and persists the change. `age` has no range. `sex` is exactly `male|female`.

Credentials, tokens, private provider settings, and real local configuration must never be committed or served publicly.
Keep this directory outside the public web root; browsers and learner Python access objects only through authenticated Tutor routes.

The optional `ai` block selects the single active AI provider:

- `provider` is exactly `chatgpt`, `opencode_go`, or `commandcode`.
- `model` is the selected model slug; model lists are loaded live from the provider catalog, not hardcoded.
- `daily_token_limit` is the one global positive per-user daily token limit for the active provider.
- `api_keys` maps `opencode_go` and `commandcode` to their write-only API keys; the key for the selected provider is required.
- `chatgpt_subscription` holds the ChatGPT credentials and is required when `chatgpt` is selected. It carries no model or limit fields.

Omit `ai` to run without AI. The former top-level `chatgpt_subscription`, and the `selected_model`, `vision_model`, and `analyzer_model` fields, are removed and rejected; graphics and lesson analysis use the selected `model` when the provider supports them.
