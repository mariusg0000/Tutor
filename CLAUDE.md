# Project: Tutor

Project Status: development
Versioning: none

## Mandatory Rules

NAS deployment: From the repository root, run `./deploy/deploy-nas.sh` without flags. Use bootstrap flags only for deliberate first-time setup.

When the database structure changes, do not create migration files; build a fresh database from `server/schema.sql` with the SQLite CLI, export only the old database's data into it via CLI, and replace the old database file. The application must never run migrations at startup.

## Overview

Tutor is an online-only browser application for beginner learners aged 8 and up. Authenticated users work in Code and Lessons modes. Code: Monaco editor with one `main.py`, a Python-like educational interpreter, Console, an integrated graphics surface, Goals/Variables/My Assets panels, projects, and an AI Tutor chat. Lessons: localized catalog and detail, linked read-only projects with fixed Goals, guided Tutor interaction, completion via `lesson_done`. Administrators manage accounts, profiles, and the AI provider through a browser dashboard and a CLI. Ten locales: `ro`, `en`, `de`, `fr`, `es`, `it`, `pt`, `pl`, `nl`, `hu`.

## Operating Model

- Browser (`web/`, React/Vite/TypeScript) gates on a cookie session, then mounts the workspace. Same-origin requests carry the HttpOnly cookie; the browser never sees tokens.
- Learner code runs only in a dedicated Web Worker on immutable saved `main.py` snapshots through a typed correlated protocol. The worker has no server, network, filesystem, or process capability; the server never executes learner code.
- Headless Go server (`cmd/tutor-server`, `internal/`) owns SQLite persistence, private assets, sessions, quotas, provider traffic, Google TTS, and embedded lessons and prompts. Configuration is JSON, loaded from `<binary dir>/../config/tutor.json`; the server takes no config argument.
- One active AI provider (ChatGPT Subscription, OpenCode Go, or CommandCode) with live model catalogs and write-only keys. Chat is correlated SSE; Tutor tools run through the browser; credentials and private lesson context stay server-side.
- Database structure lives only in `server/schema.sql`; there are no startup migrations.
- NAS deployment: `deploy/` builds the browser and a static Go binary locally and transfers them; nginx serves the browser and proxies the API, behind Nginx Proxy Manager (public URL https://tutor.rolive.duckdns.org/). Trusted-LAN HTTP; HTTPS by configuration. The server CLI runs from the deployment root. Local builds do not verify NAS, proxy, or browser runtime.
- Local development: `./dev.sh` (needs `config/tutor.json` copied from `config/tutor.example.json`).

## Source Authority

Current code establishes implemented behavior; `[X]` sections in `specs/` document it. Specifications may lag source; undocumented behavior is not necessarily absent. Conflicts are flagged, not reconciled by assumption. Rationale lives in `specs/` and commit messages.

## Project Map

- `specs/specs.md`: on-demand index of all specifications by module (`ai`, `graphics`, `interpreter`, `learning`, `platform`, `web`).
- `web/src/App.tsx`, `web/src/features/workspace/`: session gate, workspace, header; `web/src/features/` other feature folders; `web/src/workers/`, `web/src/contracts/`: interpreter worker and protocol; `web/src/localization.ts`: locale strings.
- `cmd/tutor-server/main.go`, `internal/`: Go server by package; `embed.go`: embedded lessons, prompts, voices.
- `server/schema.sql`: database definition; `server/lessons/`: lesson authoring; `server/prompts/`: Tutor prompt files.
- `deploy/`, `dev.sh`: local, git-ignored NAS/nginx tooling and development supervisor; `config/`: configuration example and guide.
