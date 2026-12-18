# Code Collaboration

WHAT: Learner-controlled, revision-safe Tutor code proposals for `main.py`: one staged proposal at a time in the workspace, applied only after explicit learner acceptance, never executed automatically.
HOW: Proposals arrive through the correlated chat stream as `propose_code_edit` tool calls. The browser validates identity, revision, range, and exact text before staging, and revalidates before applying one undo-bracketed edit. Chat transport is specified in [chat](chat.md); tool inventory is specified in [provider](provider.md).

## Scope

Proposal schema and validation, single-proposal staging with removed/added/explanation presentation, Accept/Reject/Explain controls, invalidation of staged work, and the no-automatic-execution boundary. Execution evidence and other browser tools are specified in [tutoring-tools](tutoring-tools.md).

## Requirements

### [X] Correlated revision-safe proposal transport
A `propose_code_edit` proposal carries `expected_revision` (integer), inclusive `start_line`/`end_line`, exact `old_text`, `new_text`, and `explanation`, all required. It targets `main.py` only: a `file` argument, when present, must equal `main.py`. The browser rejects fail-closed — returning a rejection text result to the model, staging nothing — when arguments are malformed or non-integer, the expected revision differs from the current source revision, the range is missing, inverted, or past the last line, the selected lines do not exactly equal `old_text`, or another proposal is already staged. Rejected proposals are never rebased onto changed source. A valid proposal is staged and acknowledged to the model as staged for learner acceptance; staging alone changes no source.
Sources: `internal/ai/providers/provider.go` (`TutorToolDefinitions`), `web/src/features/workspace/Workspace.tsx` (`handleTutorEvent`, `StagedCodeProposal`)

### [X] Single staged proposal presentation
Exactly one proposal can be staged. The workspace shows a proposal panel over the editor with the line range, the removed text, the added text, and the explanation in a collapsed details element, plus Accept, Reject, and Explain controls. Explain only expands the explanation; it changes no source. Reject clears the staged proposal only — source and undo history are untouched. The staged panel is presentation state, separate from committed source: the editor model is unchanged until acceptance.
Sources: `web/src/features/workspace/Workspace.tsx` (`StagedCodeProposal`, `acceptStagedProposal`, `rejectStagedProposal`, `explainStagedProposal`)

### [X] Learner-controlled acceptance without execution
Accept revalidates against current state: staged proposal present, editor model present, source revision still equal to `expected_revision`, selected lines still exactly `old_text`, and the model still reaching `end_line`. Any mismatch discards the staged proposal without editing. On success the browser applies one edit spanning the full selected lines with `new_text`, bracketed by undo stops (`tutor-proposal` edit source), then clears the stage. The edit flows through the normal editor change path, so it increments the source revision, clears any staged proposal, and enters the ordinary debounced autosave. Acceptance never runs the program; accepted code executes only when the learner runs it.
Sources: `web/src/features/workspace/Workspace.tsx` (`acceptStagedProposal`, `updateSource`)

### [X] Invalidation of staged and pending work
Any source change clears the staged proposal, because the change handler discards it while incrementing the revision; manual edits therefore invalidate a stage rather than letting it apply to drifted text. Undo/redo keyboard shortcuts in the editor also clear the stage. Cancelling or stopping a Tutor response, a failed terminal chat outcome, session expiry, and transport errors clear both the staged proposal and any pending Tutor tool (including a pending `run_code`) without altering committed source. Accepted edits are unaffected by later failures or cancellations.
Sources: `web/src/features/workspace/Workspace.tsx` (`updateSource`, `cancelTutorResponse`, `stopTutorResponse`, `handleTutorEvent`)

### [X] Educational-language guidance
Tutor guidance targets the documented Python-like educational subset through the language reference injected into provider instructions, and proposals are confined to exact line-range replacements in `main.py`. `new_text` is not grammar-validated before staging or acceptance.
Sources: `internal/conversations/context_builder.go` (`Build`), `server/prompts/language_reference.md`

## Constraints

- The browser is the acceptance boundary: the server can stage a proposal via tool result acknowledgement, but only learner Accept in the browser modifies source.
- One proposal at a time, one file (`main.py`), one undo-bracketed edit per acceptance.
