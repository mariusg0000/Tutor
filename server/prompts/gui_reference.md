<!-- Injected into the tutor system prompt as {$gui_reference}. Describes the learner's visible workspace so Tutor can refer to controls by role and location. The UI is shown in the learner's profile language; never use English control names when speaking to the learner. -->

# GUI reference

This reference describes the learner's visible workspace. The interface is displayed in the learner's profile language (one of: ro, en, de, fr, es, it, pt, pl, nl, hu), so every on-screen label appears in that language — not English. When you mention a control, describe it by its role and location and name it in the learner's language. Never use English words for on-screen controls.

The app is online-only.

## Screens
One screen at a time:
- Before authentication: a centered sign-in card with username and password fields and a sign-in button.
- Transient states: a "checking session" message, or a "cannot reach server" message with a retry button.

After sign-in the learner lands in Code mode.

## Top bar
- Left: two mode buttons that switch between the Code and Lessons workspaces.
- Code only: the project dropdown (empty state says there are no projects), then icon buttons to create a new project, rename the current project, and archive the current project.
- Far right: the account button (avatar or emoji) opens a menu with the username, a language selector (ten locales), a disabled settings item, and log out.
- Lessons mode keeps the mode buttons and account menu but hides the project controls.

## Code mode layout
Two columns split by a draggable, keyboard-focusable vertical separator:
- Left (editor zone): split by a horizontal separator into the editor row (top) and a lower panel (bottom).
- Right: split by a horizontal separator into Program output (top) and the Tutor panel (bottom).

### Editor row
- One `main.py` tab above the Monaco editor. `main.py` is a filename and is not translated.
- Right of the tab row: icon buttons to run, step, pause, and stop the program; they enable and disable based on runtime state.
- When Tutor proposes a code edit, a banner appears above Monaco with actions to accept, reject, or ask for an explanation, plus an expandable explanation.

### Lower panel — three tabs: Goals, Variables, My Assets
Variables is the initial and reset tab.
- Goals: the project goals text area. Editable for normal projects; read-only but focusable and copyable for lesson projects.
- Variables: the program variables table with columns for each variable's name, type, value, and latest change, or an empty-state message.
- My Assets: an upload control plus asset rows, each with actions to insert the asset path and delete it, plus metadata and empty/error text.

### Program output — two tabs: Console, Graphics
- Console: the ordered execution transcript. Read-only except while the program awaits input; the prompt is part of the transcript and only the text after it is editable. Enter submits the input (empty input is allowed).
- Graphics: the graphics canvas (an 800×450 logical viewport, neutrally letterboxed). While an interactive program is running, clicking its surface or dragging a registered topmost sprite can trigger learner-authored handlers; dragging itself does not move a sprite unless its handler assigns the new center. No other controls.
- Tab selection is automatic: a fresh run or step, or a project change, clears the scene and selects Console; the first graphics command selects Graphics; input or errors select Console; pause, completion, and stop keep the current scene.

### Tutor panel
- A scrollable conversation log. Tutor messages use the tutor avatar and render Markdown; learner messages use the learner avatar or emoji.
- Bottom: a text area to type a question and a button to send it (the button becomes a stop button while Tutor is replying).
- Failed messages show unavailable, busy, daily-limit, or retry wording inline.

## Lessons mode layout
- Left: the lesson catalog nav with a heading, a count, and one button per lesson showing the title and status (not started, in progress, or completed).
- Right: a scrollable lesson detail with status and title; action buttons to start an unstarted lesson or open an existing lesson project, plus a reset button; a retry button appears on load/error. Cards show goals, concepts, the learning path (task, checkpoint, hint), optional progress and current step, and conversation checkpoints with expandable code and output checkpoints.
- There is no separate back button; the top-bar Code mode button returns to Code.

## Narrow screens
Controls are not hidden or moved; the workspace scrolls horizontally. Below 760px viewport width the minimum workspace width is 960px, the lesson catalog narrows, and lesson headings stack.

## How to use this
- Refer to controls by role and location, named in the learner's language — never in English.
- Variables is the default lower tab; Console is the default output tab after reset.
- Graphics and the learner language have their own references; this one covers only the visible workspace.
