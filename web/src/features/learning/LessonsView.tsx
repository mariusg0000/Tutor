// WHAT: Presents the learner's lesson catalog, current guidance, checkpoints, and lesson actions.
// HOW: Renders only browser-safe lesson responses and delegates authentication and persistence to the parent.
import type { LessonDetail, LessonStatus, LessonSummary } from "../../api";
import type { Translator } from "../../localization";

type LessonsViewProps = {
  lessons: LessonSummary[];
  selectedLesson: LessonDetail | null;
  loading: boolean;
  busy: boolean;
  error: string;
  t: Translator;
  onSelect: (id: string) => void;
  onStart: () => void;
  onOpenProject: () => void;
  onReset: () => void;
  onRetry: () => void;
};

function statusLabel(status: LessonStatus, t: Translator): string {
  return t(status === "not_started" ? "notStarted" : status === "in_progress" ? "inProgress" : "completed");
}

export default function LessonsView({
  lessons,
  selectedLesson,
  loading,
  busy,
  error,
  t,
  onSelect,
  onStart,
  onOpenProject,
  onReset,
  onRetry,
}: LessonsViewProps) {
  return (
    <section className="lesson-surface" aria-label={t("lessons")}>
      <nav className="lesson-list" aria-label={t("lessonCatalog")}>
        <div className="lesson-section-heading">
          <h1>{t("lessons")}</h1>
          <span>{t("lessonsAvailable", { count: lessons.length })}</span>
        </div>
        {lessons.length === 0 && !loading && !error && (
          <p className="lesson-empty">{t("noLessons")}</p>
        )}
        {lessons.map((lesson) => (
          <button
            className={`lesson-list-item ${selectedLesson?.id === lesson.id ? "lesson-list-item-selected" : ""}`}
            type="button"
            key={lesson.id}
            onClick={() => onSelect(lesson.id)}
            aria-current={selectedLesson?.id === lesson.id ? "page" : undefined}
          >
            <span className="lesson-list-title">{lesson.title}</span>
            <span className={`lesson-status lesson-status-${lesson.status}`}>
              <span aria-hidden="true">{lesson.status === "completed" ? "✓" : lesson.status === "in_progress" ? "▶" : "○"}</span>
              {statusLabel(lesson.status, t)}
            </span>
          </button>
        ))}
      </nav>

      <section className="lesson-detail" aria-live="polite" aria-busy={loading || busy}>
        {loading && <p className="lesson-state">{t("loadingLessons")}</p>}
        {!loading && error && (
          <div className="lesson-state lesson-state-error">
            <p>{error}</p>
            <button type="button" onClick={onRetry}>{t("retry")}</button>
          </div>
        )}
        {!loading && !error && selectedLesson && (
          <>
            <header className="lesson-detail-heading">
              <div>
                <p className={`lesson-status lesson-status-${selectedLesson.status}`}>
                  <span aria-hidden="true">{selectedLesson.status === "completed" ? "✓" : selectedLesson.status === "in_progress" ? "▶" : "○"}</span>
                  {statusLabel(selectedLesson.status, t)}
                </p>
                <h2>{selectedLesson.title}</h2>
              </div>
              <div className="lesson-actions">
                {selectedLesson.session_id === null ? (
                  <button type="button" onClick={onStart} disabled={busy}>{t("startLesson")}</button>
                ) : (
                    <button type="button" onClick={onOpenProject} disabled={busy}>{t("openProject")}</button>
                )}
                {selectedLesson.session_id !== null && (
                  <button className="lesson-reset" type="button" onClick={onReset} disabled={busy}>
                    {t("resetLesson")}
                  </button>
                )}
              </div>
            </header>
            <div className="lesson-detail-scroll">
              <section className="lesson-card" aria-labelledby="lesson-goals-title">
                 <h3 id="lesson-goals-title">{t("goals")}</h3>
                <ul>
                  {selectedLesson.goals.map((goal) => <li key={goal}>{goal}</li>)}
                </ul>
              </section>
              <section className="lesson-card" aria-labelledby="lesson-concepts-title">
                 <h3 id="lesson-concepts-title">{t("concepts")}</h3>
                <ul className="lesson-concepts">
                  {selectedLesson.concepts.map((concept) => <li key={concept}>{concept}</li>)}
                </ul>
              </section>
              <section className="lesson-card" aria-labelledby="lesson-learning-path-title">
                 <h3 id="lesson-learning-path-title">{t("learningPath")}</h3>
                <ol className="lesson-learning-path">
                  {selectedLesson.learning_path.map((step) => (
                    <li key={step.title}>
                      <article className="lesson-step">
                        <h4>{step.title}</h4>
                        <p>{step.explanation}</p>
                         <p className="lesson-step-task"><strong>{t("task")}</strong> {step.task}</p>
                         <p className="lesson-step-checkpoint"><strong>{t("checkpoint")}</strong> {step.checkpoint}</p>
                         <p className="lesson-step-hint"><strong>{t("hint")}</strong> {step.hint}</p>
                      </article>
                    </li>
                  ))}
                </ol>
              </section>
              {(selectedLesson.current_step || selectedLesson.progress_summary) && (
                <section className="lesson-card" aria-labelledby="lesson-progress-title">
                   <h3 id="lesson-progress-title">{t("progress")}</h3>
                   {selectedLesson.current_step && <p><strong>{t("currentStep")}</strong> {selectedLesson.current_step}</p>}
                  {selectedLesson.progress_summary && <p>{selectedLesson.progress_summary}</p>}
                </section>
              )}
              {selectedLesson.messages.length > 0 && (
                <section className="lesson-card lesson-conversation" aria-labelledby="lesson-conversation-title">
                 <h3 id="lesson-conversation-title">{t("conversationCheckpoints")}</h3>
                  {selectedLesson.messages.map((message) => (
                    <article className="lesson-message" key={message.id}>
                      <p className="lesson-message-role">{message.role}</p>
                      <p>{message.content}</p>
                      {message.code_snapshot && (
                        <details>
                           <summary>{t("codeCheckpoint")}</summary>
                          <pre>{message.code_snapshot}</pre>
                        </details>
                      )}
                      {message.output_snapshot && (
                        <details>
                           <summary>{t("outputCheckpoint")}</summary>
                          <pre>{message.output_snapshot}</pre>
                        </details>
                      )}
                    </article>
                  ))}
                </section>
              )}
            </div>
          </>
        )}
      </section>
    </section>
  );
}
