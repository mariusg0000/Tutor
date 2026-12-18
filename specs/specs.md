# Specifications

Progress legend: `[X]` implemented and verified; `[~]` partial; `[ ]` planned; `[P]` postponed.

## ai

- [X] [ai/chat.md](ai/chat.md) — Authenticated server-proxied Tutor chat with correlated SSE streaming, context assembly, sessions, daily quota, and bounded concurrency.
  Keywords: chat, streaming, SSE, context, sessions, quota, concurrency, privacy, correlation, projection
- [X] [ai/code-collaboration.md](ai/code-collaboration.md) — Learner-controlled, revision-safe Tutor proposals for `main.py`, staged in the editor and never run automatically.
  Keywords: proposals, staging, acceptance, revision, editor, undo, invalidation, source, collaboration, learner
- [~] [ai/provider.md](ai/provider.md) — Single active server-owned AI provider, live model catalogs, write-only keys, and normalized streaming.
  Keywords: provider, ChatGPT, OpenCode, CommandCode, catalogs, models, keys, streaming, OAuth, capabilities
- [X] [ai/tutoring-tools.md](ai/tutoring-tools.md) — Bounded execution evidence, browser-mediated Tutor tools, lesson completion, and server-side prompt assembly.
  Keywords: evidence, tools, read_code, run_code, read_graphics, lesson_done, prompts, round-trips, projection, completion

## graphics

- [X] [graphics/graphics.md](graphics/graphics.md) — Retained 800x450 drawing surface with typed commands, sprites, incremental rendering, pointer events, and visibility reporting.
  Keywords: graphics, canvas, drawing, sprites, rendering, pointer, drag, viewport, export, visibility

## interpreter

- [~] [interpreter/language.md](interpreter/language.md) — Dependency-free Python-like educational language, event handlers, learner audio, limits, and localized diagnostics.
  Keywords: language, syntax, evaluator, events, audio, diagnostics, localization, limits, variables, statements
- [~] [interpreter/sandbox.md](interpreter/sandbox.md) — Dedicated-worker execution boundary with a typed correlated protocol, time slices, and capability exclusions.
  Keywords: worker, sandbox, protocol, lifecycle, isolation, time-slices, cancellation, snapshots, evidence, stale-messages

## learning

- [X] [learning/audience.md](learning/audience.md) — Beginner audience, accessible localized experience, and lesson versus ordinary-project tutoring.
  Keywords: audience, beginners, accessibility, localization, locales, tone, projects, lessons, speech, profiles
- [X] [learning/lessons.md](learning/lessons.md) — Embedded localized lessons, safe catalog projection, fixed Goals, private context, and provider-driven completion.
  Keywords: lessons, Markdown, catalog, locales, goals, validation, context, completion, achievements, progress

## platform

- [~] [platform/architecture.md](platform/architecture.md) — Boundaries between the browser, the learner worker, the headless Go server, and the nginx layer.
  Keywords: architecture, browser, worker, server, transport, ownership, nginx, speech, graphics, deployment
- [~] [platform/server.md](platform/server.md) — Go server configuration, authentication, SQLite persistence, administration, CLI, quotas, assets, and deployment.
  Keywords: server, configuration, authentication, SQLite, sessions, administration, CLI, quotas, assets, deployment

## web

- [X] [web/web.md](web/web.md) — Authenticated browser workspace: Code, Lessons, and Admin modes, panels, autosave, Tutor chat, speech, and localization.
  Keywords: workspace, editor, console, panels, autosave, lessons, admin, chat, speech, localization
