# Language

WHAT: Dependency-free Python-like educational language executed for learner programs.
HOW: Parser and resumable evaluator with typed values, structured diagnostics, bounded execution, graphics/audio commands, and top-level event handlers; worker boundary in [Sandbox](sandbox.md).

## Scope

Supported educational subset only; not Python compatibility. No filesystem, package, network, browser, host, process, or native access from learner code.

## Requirements

### [X] Values, expressions, and sequential statements

Finite decimal/exponent numbers, strings with `\n`, `\r`, `\t`, `\\`, `\'`, `\"` escapes, booleans `True`/`False`, case-sensitive ASCII identifiers, `#` comments, and exactly four spaces per indentation level (no tabs) are supported. Expressions cover parentheses, unary `not`/`+`/`-`, `*`, `/`, `//`, `%`, binary `+`/`-`, comparisons, and short-circuit `and`/`or`. `+` combines two numbers or two strings; comparisons require matching kinds, and booleans support only `==`/`!=` ordering-free equality. Statements cover simple assignment, `print(...)`, `if`/`elif`/`else`, `while`, and `for name in range(...)` with 1–3 integer arguments, exclusive stop, negative steps allowed, step zero rejected. `sleep(seconds)` accepts `0..60` and suspends without blocking. Division or modulo by zero, non-finite results, undefined variables, and type mismatches are runtime errors with source positions.
Sources: `web/src/features/execution/interpreter.ts`, `server/prompts/language_reference.md`

### [~] Restricted calls, input, and key queries

Calls are not general expressions in most positions. Assignment right-hand sides may use `Sprite(...)` and `key_pressed(...)` with call-free arguments, plus the input wrappers in the next sentence; nested/arbitrary calls and method composition on call results are rejected there. Conditions, `print` arguments, graphics arguments, and `range` arguments accept no calls, so a key query must be assigned to a variable before use in a condition. Exception: `sleep(...)` and audio-statement (`play`/`play_loop`) arguments are parsed via `expression()` without `rejectCalls`, so `Sprite(...)`/`key_pressed(...)` calls there parse and evaluate and fail only at runtime type checks. Input is assignment-only: `input([prompt])`, `int(input([prompt]))`, `float(input([prompt]))`, `str(input([prompt]))`. Input suspends execution as a resumable pending-input state; `int`/`float` conversion failures are runtime errors. `key_pressed(name)` requires one string naming `left`, `right`, `up`, `down`, `space`, `enter`, `escape`, one letter, or one digit, and returns the browser-reported pressed-key state as a boolean.
Partial: Calls in `sleep`/audio arguments are not rejected at parse time, unlike other non-assignment positions.
Sources: `web/src/features/execution/interpreter.ts`, `server/prompts/language_reference.md`

### [X] Graphics statements and sprites

Standalone statements `clear([color])`, `line(x1, y1, x2, y2[, color[, width]])`, `rectangle(x, y, width, height[, color[, filled]])`, `circle(x, y, radius[, color[, filled]])`, and `ellipse(x, y, radius_x, radius_y[, color[, filled]])` emit ordered typed graphics commands and a matching console call preserving supplied argument count. Defaults: clear white, other shapes black, line width 2, unfilled. Colors are named colors or six-digit hex strings; dimensions and radii must be positive; line width is at most 100. `Sprite(path)` requires one non-empty path resolving to an uploaded image asset (png/jpeg/gif/webp) and creates a sprite centered at (400, 225) with angle 0, scale 1, alpha 255, visible. Writable sprite properties are `center_x`, `center_y`, `angle`, `scale` (positive), `alpha` (integer 0..255), and `visible`; reading `width`/`height` or any other property is an error, and there is no `draggable` property. `sprite.remove()` removes a live sprite once; a second `remove()` is an error. Using a removed sprite errors only on member read, sprite-property assignment, and `remove()`; a bare variable read of a removed sprite — including passing it to `print(...)` or assigning it to another variable (alias) — succeeds unchecked. Sprite positions are never clamped or wrapped: an assigned center outside the 800x450 logical surface is kept exactly; if the sprite still overlaps the surface it is partly drawn (surface clip plus `drawImage`), and only a sprite fully outside draws nothing visible. The workspace reports sprites that left the surface by asset path.
Rationale: Silent correction of learner state would hide what the program actually does; the learner decides how to bring a sprite back.
Sources: `web/src/features/execution/interpreter.ts`, `web/src/features/graphics/GraphicsCanvas.tsx`, `web/src/features/graphics/sprite-visibility.ts`, `server/prompts/language_reference.md`

### [X] Top-level interactive event handlers

A program may end with one top-level `events:` section after all sequential initialization, with no sequential code after it. The section holds at most one `on_click:` handler and at most one `on_drag(spriteVariable):` handler per variable, each with an indented body; nested handler declarations are not allowed. There are no user functions, callbacks, or polling. Sequential initialization runs once; the program then waits interactively until stopped. Handlers run serially, one event at a time, with per-event statement and graphics bounds reset. Pending clicks are capped at 32 and pending drag movement for a sprite is coalesced to the latest position. `click_x`/`click_y` exist only inside `on_click`, and `drag_x`/`drag_y` only inside the matching `on_drag`; all four are read-only and cannot be assigned. A drag handler must name a live sprite created during initialization. Dragging does not move a sprite by itself: handler code assigns `center_x`/`center_y` explicitly. Pointer hit-testing, grab offset, and click-suppression during an active drag are browser-surface behavior exercised through typed pointer events.
Sources: `web/src/features/execution/interpreter.ts`, `web/src/features/graphics/GraphicsCanvas.tsx`, `web/src/workers/interpreter.worker.ts`

### [X] Learner audio statements

`play(path[, volume])`, `play_loop(path[, volume])`, and `stop_sound()` are standalone statements. Path must resolve to an uploaded audio asset (media type `audio/*`); volume defaults to 1 and must be a finite number in `0..1`. There is one learner-audio channel: starting a sound replaces the current one, and `stop_sound()` stops it. Non-looping playback does not keep sequential execution alive and may finish after successful completion; an active loop keeps the session in event-idle until stopped. Playback runs in the browser via Web Audio using authenticated asset fetches, independent of Tutor speech; the worker emits typed audio commands and gains no network access. Pause suspends and resumes playback from elapsed offset; stop, new run, project change, error, and unmount clean up playback. Playback failures are runtime failures, including failures discovered after successful sequential completion; stale commands are ignored.
Sources: `web/src/features/execution/interpreter.ts`, `web/src/features/execution/learner-audio.ts`, `server/prompts/language_reference.md`

### [X] Variable snapshots and change reporting

Every variable carries a typed snapshot value (`number`, `string`, `boolean`, or `sprite`, rendered as text, sprites as `Sprite(<asset path>)`). Assignment reports created/changed changes with previous and current typed values; sprite property assignment reports the variable with its old/new property value and property name. The snapshot message carries the line of the execution step that last changed state, for editor highlighting and the Variables panel. The browser merge keeps, per variable name, only the latest incoming change record.
Sources: `web/src/features/execution/interpreter.ts`, `web/src/features/execution/variable-changes.ts`, `web/src/contracts/index.ts`

### [X] Structured diagnostics and localization

Every diagnostic is a structured `{category, code, params, line, column}` value with category `syntax`, `runtime`, or `limit`, drawn from a fixed set of error codes. Dedicated codes cover unsupported Python keywords (`def`, `class`, `import`, `from`, `try`, `except`, `finally`, `return`, `break`, `continue`, `lambda`, `global`, `nonlocal`, `with`, `pass`, `yield`, `del`, `assert`, `raise`), augmented assignment (`x += 1` and kin), and unsupported characters including brackets, rather than a generic parse failure. Canonical kid-friendly English text lives in the interpreter keyed by code, with `{placeholder}` parameter substitution; the interpreter stays dependency-free and does not import localization. Browser presentation localizes location prefix and message per active locale (10 locales) through the same code-to-message mapping; the terminal error string remains English `Line L, column C: ...` and bounded server evidence keeps the English message. Exact diagnostic wording is not a compatibility guarantee.
Sources: `web/src/features/execution/interpreter.ts`, `web/src/localization.ts`, `web/src/contracts/index.ts`

### [X] Execution limits

Source is bounded to 200,000 characters; 100,000 statements per sequential run and per event handler; 100,000 retained output characters (further output truncated and flagged); 100,000 characters per string; nesting (parentheses, blocks, indentation) to 64; 10,000 graphics commands per sequential run/handler; pending clicks to 32 with drag coalescing; `sleep` to 60 seconds. Exceeding a bound is a limit-category diagnostic. Excluded: lists/collections, user functions/classes, imports/packages, exceptions, comprehensions, augmented assignment, `break`, `continue`, general conversions, arbitrary calls, graphics text, timers.
Sources: `web/src/features/execution/interpreter.ts`, `server/prompts/language_reference.md`

## Constraints

Learner code never runs on the server and runtime files are not synchronized; the browser interpreter is the sole execution authority for this language. Tutor-facing guidance must describe only enforced syntax and must not claim full Python support.
