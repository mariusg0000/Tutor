# Audience

WHAT: Beginner learner audience, accessible localized interface, and the boundary between lesson-linked and ordinary-project tutoring.
HOW: Profile age and language drive browser locale, Tutor language and tone, and mode-specific prompt selection; private lesson content stays server-side (see [lessons](lessons.md)).

## Scope
The beginner audience aged 8 and up, the ten-locale GUI and Tutor language registry, accessible learner-facing controls, age-adaptive Tutor tone, distinct lesson and ordinary-project tutoring modes, and shared completed-response speech. Lesson authoring, safe lesson projections, linked-project Goals, and completion are defined in [lessons](lessons.md).

## Requirements

### [X] Beginner audience and age-adaptive interaction
Tutor targets beginner coding learners aged 8 and up. Each profile stores age, sex, language, avatar, and speech voice; the learner's age and sex reach Tutor on every request, and Tutor matches vocabulary, sentence length, examples, and humour to the learner's exact age. The interface is a capable coding tool, not a children's game surface: readable text, large controls, simple encouraging language, and constructive error wording.
Sources: `internal/users/users.go` (`UserProfile`), `internal/conversations/context_builder.go` (`FormatUserInfo`), `server/prompts/instructions.md`, `web/src/features/workspace/Workspace.tsx`

### [X] Localization registry and locale selection
One ten-locale registry is shared by GUI and Tutor: `ro`, `en`, `de`, `fr`, `es`, `it`, `pt`, `pl`, `nl`, `hu`, in that order. English defines the exact GUI message-key shape; every other locale must supply every key, and the translator substitutes `{param}` placeholders. Before authentication, the browser locale derives from the primary subtag of the browser language, falling back to English when unsupported; logout and session expiry return to that derivation. After authentication the profile language wins, and changing language persists it to the profile after registry validation; unknown codes are rejected. Code, identifiers, keywords, and payload values are never translated; only comments and interface text localize.
Sources: `web/src/localization.ts` (`LOCALES`, `messages`, `createTranslator`, `initialLocale`), `internal/users/users.go` (`LanguageRegistry`, `LanguageFromCode`, `UpdateProfile`), `web/src/App.tsx`

### [X] Accessible learner-facing controls
New, Rename, and Archive project controls are icon buttons with localized `aria-label` and `title`; they disable while an operation is busy, while the program runs, or when no project is loaded. Archiving is owner-scoped, unlinks any matching lesson session, and the workspace then selects the first remaining project or enters the no-project state. Lesson catalog and detail use labelled navigation, `aria-current` on the selected lesson, and a polite live region for detail changes.
Sources: `web/src/features/workspace/Workspace.tsx`, `internal/projects/projects.go` (`archiveProjectHandler`), `web/src/features/learning/LessonsView.tsx`

### [X] Tutor language and tone boundary
Tutor writes all conversation and code comments in the learner's profile language, naming visible GUI controls in that language by role and location, never by their English words. Warm, playful tone is permitted in short measure and yields to calm when the learner is frustrated. Tutor stays on coding and learning topics, never asks for passwords or personal or family information, invents no grades, scores, or quizzes, and claims no access to hidden context or other projects.
Sources: `server/prompts/instructions.md`, `server/prompts/gui_reference.md`, `internal/conversations/context_builder.go` (`Build`)

### [X] Distinct tutoring modes
Prompt construction selects the tutoring mode at one boundary: a lesson-linked project receives lesson directives plus the private lesson definition, an ordinary project receives project directives and no lesson section. Lesson mode follows the Learning Path in order, teaches one concept before the learner uses it, checks understanding with a focused question, has the learner apply it in their own code, verifies against real code or output, and ends every non-final reply with exactly one next question or request; after successful completion it closes without a new task. Ordinary-project mode is learner-directed: answer the actual question first, then guide the smallest useful step, based on observed evidence, with no lesson sequencing and no `lesson_done`. In both modes `propose_code_edit` is a last resort for a small mechanical fix.
Sources: `internal/conversations/context_builder.go` (`Build`), `server/prompts/lessons_directives.md`, `server/prompts/project_directives.md`, `server/prompts/instructions.md`

### [X] Shared completed-response speech
Every final Tutor reply carries a visible Markdown answer plus a plain-text speech transcript in the learner's language, with code explained naturally rather than read symbol by symbol. Tool-call turns carry neither prose nor transcript. Completed replies in lessons and ordinary projects alike are spoken through the same server-side speech path, resolved from the learner profile voice; there is no lesson-specific narration system.
Sources: `server/prompts/instructions.md`, `internal/tts/tts.go` (`speechHandler`, `ResolveVoice`), `internal/project_context/project_context.go` (`SplitTutorResponse`)

## Constraints
Private lesson context, localized lesson projections, and completion behaviour are owned by [lessons](lessons.md); learner data and privacy handling belong to the owning account and chat specifications. No grades, scores, or quizzes exist in the delivered experience.
