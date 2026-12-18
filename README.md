<div align="center">

<img src=".github/banner.svg" alt="Tutor — Learn Python by coding, with an AI tutor beside you" width="100%">

[![Release](https://img.shields.io/github/v/release/mariusg0000/Tutor)](https://github.com/mariusg0000/Tutor/releases)
[![CI](https://github.com/mariusg0000/Tutor/actions/workflows/ci.yml/badge.svg)](https://github.com/mariusg0000/Tutor/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.23-00ADD8?logo=go&logoColor=white)
![Platform](https://img.shields.io/badge/platform-Linux-informational)
[![License](https://img.shields.io/badge/license-MIT-green)](LICENSE)

</div>

# Tutor

Tutor is a browser-based learning app that teaches Python to beginners aged 8 and up. Learners write code in an editor, run it in a sandboxed interpreter with a graphics surface, follow guided lessons, and ask an AI tutor for help — entirely in the browser, in ten languages.

## Features

- **Code mode** — Monaco editor with a single `main.py`, a Python-like educational interpreter, console, Goals / Variables / My Assets panels, saved projects, and an integrated AI Tutor chat.
- **Lessons mode (AI-driven)** — a localized lesson catalog where the AI tutor drives the lesson: it leads the learner conversationally, step by step, through a linked read-only project with fixed goals, follows their progress against those goals, and completes the lesson via its `lesson_done` tool when the goals are met.
- **Sandboxed execution** — learner code runs only in a dedicated Web Worker on immutable saved snapshots. The server never executes learner code and the worker has no network, filesystem, or process access.
- **Graphics** — an 800×450 drawing surface with sprites and learner-uploaded assets (with per-user quotas).
- **AI Tutor** — chat over correlated SSE with one active provider (ChatGPT Subscription, OpenCode Go, or CommandCode). API keys stay server-side and write-only; tutor tools run through the browser.
- **Administration** — accounts, profiles, and the AI provider are managed from a browser dashboard and a CLI.
- **Localization** — interface and tutor in Romanian, English, German, French, Spanish, Italian, Portuguese, Polish, Dutch, and Hungarian. The embedded lesson catalog is complete in English and partial in Romanian (11 lessons).

## How it works

- `web/` — React + Vite + TypeScript browser app. It gates on a cookie session, then mounts the workspace; learner code runs in `web/src/workers/` through a typed, correlated protocol.
- `cmd/tutor-server`, `internal/` — a headless Go server owning SQLite persistence, sessions, quotas, assets, provider traffic, text-to-speech, and the embedded lessons and prompts. It loads JSON configuration from `<binary dir>/../config/tutor.json`.
- `server/schema.sql` — the whole database definition; there are no startup migrations.
- `specs/` — living specifications indexed by `specs/specs.md`; `CLAUDE.md` is a short orientation map.

In production the browser build and the static Go binary are served behind nginx (static files + API proxy). Deployment tooling is intentionally kept outside this repository; `config/tutor.example.json` documents the configuration format.

## Run locally

Prerequisites: Go (see `go.mod`) and Node.js.

```bash
cp config/tutor.example.json config/tutor.json

# terminal 1 — server
go build -o target/tutor-server ./cmd/tutor-server
./target/tutor-server            # http://127.0.0.1:8080

# terminal 2 — browser dev server
cd web && npm install
npm run dev                      # http://127.0.0.1:5173
```

Checks:

```bash
go test ./...
cd web && npm run typecheck && npm test && npm run build
```

## License

MIT — see [LICENSE](LICENSE).
