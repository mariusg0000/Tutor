// WHAT: Renders authenticated workspace navigation and account controls.
// HOW: Receives workspace state and actions through props while owning only the account disclosure interaction.
import { useEffect, useRef, type ReactNode } from "react";
import type { AvailableLanguage, AuthUser } from "../../api";
import type { Locale, MessageKey, Translator } from "../../localization";

export function WorkspaceHeader({
  mode,
  user,
  logoutBusy,
  logoutError,
  onCode,
  onLessons,
  onAdmin,
  onLogout,
  projectControls,
  t,
  availableLanguages,
  languageBusy,
  languageError,
  onLanguage,
}: {
  mode: "code" | "lessons" | "admin";
  user: AuthUser;
  logoutBusy: boolean;
  logoutError: MessageKey | "";
  onCode: () => void;
  onLessons: () => void;
  onAdmin: () => void;
  onLogout: () => void;
  projectControls?: ReactNode;
  t: Translator;
  availableLanguages: AvailableLanguage[];
  languageBusy: boolean;
  languageError: MessageKey | "";
  onLanguage: (language: Locale) => Promise<boolean>;
}) {
  const accountDetailsRef = useRef<HTMLDetailsElement>(null);

  useEffect(() => {
    const handleDocumentPointerDown = (event: globalThis.PointerEvent) => {
      const details = accountDetailsRef.current;
      if (details?.open && event.target instanceof Node && !details.contains(event.target)) {
        details.open = false;
      }
    };

    document.addEventListener("pointerdown", handleDocumentPointerDown);
    return () => document.removeEventListener("pointerdown", handleDocumentPointerDown);
  }, []);

  return (
    <header className="compact-header">
        <div className="workspace-modes" role="group" aria-label={t("workspaceMode")}>
        <button
          className={`mode-control ${mode === "code" ? "mode-control-selected" : ""}`}
          type="button"
          aria-pressed={mode === "code"}
          onClick={onCode}
        >
          {t("codeMode")}
        </button>
        <button
          className={`mode-control ${mode === "lessons" ? "mode-control-selected" : ""}`}
          type="button"
          aria-pressed={mode === "lessons"}
          onClick={onLessons}
        >
          {t("lessonsMode")}
        </button>
        {user.role === "admin" && (
          <button
            className={`mode-control ${mode === "admin" ? "mode-control-selected" : ""}`}
            type="button"
            aria-pressed={mode === "admin"}
            onClick={onAdmin}
          >
            {t("admin")}
          </button>
        )}
      </div>
      {projectControls}
       <details ref={accountDetailsRef} className="account-control">
         <summary aria-label={t("account")}>
           {user.avatar === null ? (
             <span aria-hidden="true">👤</span>
           ) : (
             <img className="account-avatar" src={`/assets/avatar/${user.avatar}.png`} alt="" aria-hidden="true" />
           )}
         </summary>
        <div className="account-menu">
           <span className="account-username">{user.username}</span>
           <label className="account-language" htmlFor="account-language">{t("language")}</label>
           <select
             id="account-language"
             value={user.language}
             onChange={async (event) => {
               const saved = await onLanguage(event.target.value as Locale);
               if (saved) {
                 accountDetailsRef.current!.open = false;
               }
             }}
             disabled={languageBusy || logoutBusy}
           >
             {availableLanguages.map((language) => <option key={language.code} value={language.code}>{language.name}</option>)}
           </select>
           <button type="button" disabled>{t("settings")}</button>
           <button type="button" onClick={onLogout} disabled={logoutBusy}>
             {logoutBusy ? t("loggingOut") : t("logOut")}
           </button>
           {languageBusy && <span className="logout-error" aria-live="polite">{t("savingLanguage")}</span>}
           {languageError && <span className="logout-error" aria-live="polite">{t(languageError)}</span>}
           {logoutError && <span className="logout-error" aria-live="polite">{t(logoutError)}</span>}
        </div>
      </details>
    </header>
  );
}
