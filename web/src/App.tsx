// WHAT: Gates the Tutor workspace behind cookie-authenticated browser sessions.
// HOW: Checks the session before mounting the generation-scoped worker workspace and keeps authentication state in the parent.
import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import {
  ApiError,
  getAuthLanguages,
  getSession,
  login,
  logout,
  registerUser,
  saveLanguage,
  type AvailableLanguage,
  type AuthUser,
  type RegisterInput,
} from "./api";
import { createTranslator, initialLocale, type Locale, type MessageKey } from "./localization";
import { Workspace } from "./features/workspace/Workspace";

type AuthStatus = "checking" | "unauthenticated" | "authenticated" | "unavailable";

export default function App() {
  const [locale, setLocale] = useState<Locale>(initialLocale);
  const t = useMemo(() => createTranslator(locale), [locale]);
  const [status, setStatus] = useState<AuthStatus>("checking");
  const [user, setUser] = useState<AuthUser | null>(null);
  const [availableLanguages, setAvailableLanguages] = useState<AvailableLanguage[]>([]);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [loginBusy, setLoginBusy] = useState(false);
  const [loginError, setLoginError] = useState<MessageKey | "">("");
  const [logoutBusy, setLogoutBusy] = useState(false);
  const [logoutError, setLogoutError] = useState<MessageKey | "">("");
  const [languageBusy, setLanguageBusy] = useState(false);
  const [languageError, setLanguageError] = useState<MessageKey | "">("");
  const [sessionCheckAttempt, setSessionCheckAttempt] = useState(0);
  const [, setSessionError] = useState<string | null>(null);
  const [authView, setAuthView] = useState<"signin" | "register">("signin");
  const [authLanguages, setAuthLanguages] = useState<AvailableLanguage[]>([]);
  const [regUsername, setRegUsername] = useState("");
  const [regPassword, setRegPassword] = useState("");
  const [regConfirm, setRegConfirm] = useState("");
  const [regLanguage, setRegLanguage] = useState<Locale>(initialLocale());
  const [regAge, setRegAge] = useState<number>(10);
  const [regSex, setRegSex] = useState<"male" | "female">("male");
  const [regAvatar, setRegAvatar] = useState<string | null>(null);
  const [regTtsVoice, setRegTtsVoice] = useState("");
  const [regBusy, setRegBusy] = useState(false);
  const [regError, setRegError] = useState<MessageKey | "">("");
  const [regSuccess, setRegSuccess] = useState<"" | "success" | "pending">("");

  useEffect(() => {
    let active = true;
    setStatus("checking");
    setSessionError(null);

    getSession()
      .then((session) => {
        if (!active) {
          return;
        }
        setUser(session.user);
        setAvailableLanguages(session.available_languages);
        setLocale(session.user.language);
        setStatus("authenticated");
      })
      .catch((error: unknown) => {
        if (!active) {
          return;
        }
        setUser(null);
        if (error instanceof ApiError && error.status === 401) {
          setStatus("unauthenticated");
        } else {
          setStatus("unavailable");
        }
      });

    return () => {
      active = false;
    };
  }, [sessionCheckAttempt]);

  useEffect(() => {
    if (authView !== "register" || authLanguages.length > 0) {
      return;
    }
    let active = true;
    getAuthLanguages()
      .then((languages) => {
        if (active) {
          setAuthLanguages(languages);
        }
      })
      .catch(() => {
        if (active) {
          setAuthLanguages([]);
        }
      });
    return () => {
      active = false;
    };
  }, [authView, authLanguages.length]);

  const handleRegister = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setRegError("");
    setRegSuccess("");
    if (regPassword !== regConfirm) {
      setRegError("passwordMismatch");
      return;
    }
    setRegBusy(true);
    const input: RegisterInput = {
      username: regUsername.trim(),
      password: regPassword,
      language: regLanguage,
      age: regAge,
      sex: regSex,
      avatar: regAvatar,
      tts_voice: regTtsVoice.trim(),
    };
    registerUser(input)
      .then((result) => {
        setRegPassword("");
        setRegConfirm("");
        setRegSuccess(result.approved ? "success" : "pending");
      })
      .catch((error: unknown) => {
        if (error instanceof ApiError && error.status === 409) {
          setRegError("usernameTaken");
        } else if (error instanceof ApiError && error.status === 403) {
          setRegError("registrationClosed");
        } else {
          setRegError("registrationFailed");
        }
      })
      .finally(() => setRegBusy(false));
  };

  const handleLogin = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setLoginError("");
    setLoginBusy(true);

    login(username, password)
      .then((session) => {
        setPassword("");
         setUser(session.user);
         setAvailableLanguages(session.available_languages);
         setLocale(session.user.language);
         setStatus("authenticated");
      })
      .catch((error: unknown) => {
        setPassword("");
        if (error instanceof ApiError && error.status === 401) {
          setLoginError("incorrectCredentials");
        } else {
          setLoginError("loginUnavailable");
        }
      })
      .finally(() => {
        setLoginBusy(false);
      });
  };

  const handleLogout = () => {
    if (logoutBusy) {
      return;
    }
    setLogoutError("");
    setLogoutBusy(true);

    logout()
      .then(() => {
        setUser(null);
        setPassword("");
        setLocale(initialLocale());
        setStatus("unauthenticated");
      })
      .catch(() => {
        setLogoutError("logoutError");
      })
      .finally(() => {
        setLogoutBusy(false);
      });
  };

  const handleLanguage = (language: Locale): Promise<boolean> => {
    if (user === null || language === user.language || languageBusy) {
      return Promise.resolve(false);
    }
    setLanguageError("");
    setLanguageBusy(true);
    return saveLanguage(language)
      .then((saved) => {
        setUser((current) => current === null ? current : { ...current, language: saved.language });
        setLocale(saved.language);
        return true;
      })
      .catch((error: unknown) => {
        if (error instanceof ApiError && error.status === 401) {
          handleSessionExpired();
          return false;
        }
        setLanguageError("languageChangeError");
        return false;
      })
      .finally(() => setLanguageBusy(false));
  };

  const handleSessionExpired = useCallback(() => {
    setUser(null);
    setPassword("");
    setLocale(initialLocale());
    setStatus("unauthenticated");
  }, []);

  if (status === "authenticated" && user !== null) {
    return (
      <Workspace
        user={user}
        availableLanguages={availableLanguages}
        logoutBusy={logoutBusy}
        logoutError={logoutError}
        languageBusy={languageBusy}
        languageError={languageError}
        onLanguage={handleLanguage}
        t={t}
        locale={locale}
        onLogout={handleLogout}
        onSessionExpired={handleSessionExpired}
      />
    );
  }

  if (status === "checking") {
    return (
      <main className="auth-shell">
        <section className="auth-card auth-status" aria-live="polite">
          <div className="auth-identity">Tutor</div>
          <h1>{t("checkingSession")}</h1>
        </section>
      </main>
    );
  }

  if (status === "unavailable") {
    return (
      <main className="auth-shell">
        <section className="auth-card auth-status">
          <div className="auth-identity">Tutor</div>
          <h1>{t("cannotReachServer")}</h1>
          <p className="auth-instruction">{t("checkConnection")}</p>
          <button type="button" className="auth-action" onClick={() => setSessionCheckAttempt((current) => current + 1)}>
            {t("retry")}
          </button>
        </section>
      </main>
    );
  }

  if (authView === "register") {
    return (
      <main className="auth-shell">
        <section className="auth-card">
          <div className="auth-identity">Tutor</div>
          <h1>{t("registerTitle")}</h1>
          <p className="auth-instruction">{t("registerInstruction")}</p>
          {regError && <p className="auth-error" aria-live="polite">{t(regError)}</p>}
          {regSuccess === "success" && <p className="auth-success" aria-live="polite">{t("registrationSuccess")}</p>}
          {regSuccess === "pending" && <p className="auth-success" aria-live="polite">{t("registrationPending")}</p>}
          {regSuccess === "" && (
            <form className="auth-form" onSubmit={handleRegister}>
              <label htmlFor="reg-username">{t("username")}</label>
              <input
                id="reg-username"
                type="text"
                autoComplete="username"
                value={regUsername}
                onChange={(event) => setRegUsername(event.target.value)}
              />
              <label htmlFor="reg-password">{t("password")}</label>
              <input
                id="reg-password"
                type="password"
                autoComplete="new-password"
                value={regPassword}
                onChange={(event) => setRegPassword(event.target.value)}
              />
              <label htmlFor="reg-confirm">{t("confirmPassword")}</label>
              <input
                id="reg-confirm"
                type="password"
                autoComplete="new-password"
                value={regConfirm}
                onChange={(event) => setRegConfirm(event.target.value)}
              />
              <label htmlFor="reg-language">{t("language")}</label>
              <select id="reg-language" value={regLanguage} onChange={(event) => setRegLanguage(event.target.value as Locale)}>
                {authLanguages.map((language) => <option key={language.code} value={language.code}>{language.name}</option>)}
              </select>
              <label htmlFor="reg-age">{t("age")}</label>
              <input
                id="reg-age"
                type="number"
                min={1}
                max={120}
                value={regAge}
                onChange={(event) => setRegAge(Number(event.target.value))}
              />
              <label htmlFor="reg-sex">{t("sex")}</label>
              <select id="reg-sex" value={regSex} onChange={(event) => setRegSex(event.target.value as "male" | "female")}>
                <option value="male">{t("sexMale")}</option>
                <option value="female">{t("sexFemale")}</option>
              </select>
              <label htmlFor="reg-avatar">{t("avatar")}</label>
              <select id="reg-avatar" value={regAvatar ?? ""} onChange={(event) => setRegAvatar(event.target.value === "" ? null : event.target.value)}>
                <option value="">{t("avatarNone")}</option>
                {["boy01", "boy02", "boy03", "boy04", "boy05", "girl01", "girl02", "girl03", "girl04", "girl05"].map((avatar) => (
                  <option key={avatar} value={avatar}>{avatar}</option>
                ))}
              </select>
              <label htmlFor="reg-tts">{t("ttsVoice")}</label>
              <input
                id="reg-tts"
                type="text"
                value={regTtsVoice}
                onChange={(event) => setRegTtsVoice(event.target.value)}
              />
              <button type="submit" className="auth-action" disabled={regBusy || regUsername.trim().length === 0}>
                {regBusy ? t("signingIn") : t("register")}
              </button>
            </form>
          )}
          <button
            type="button"
            className="auth-switch"
            onClick={() => {
              setUsername(regUsername.trim());
              setRegSuccess("");
              setAuthView("signin");
            }}
          >
            {t("haveAccount")}
          </button>
        </section>
      </main>
    );
  }

  return (
    <main className="auth-shell">
      <section className="auth-card">
        <div className="auth-identity">Tutor</div>
        <h1>{t("signInContinue")}</h1>
        <p className="auth-instruction">{t("welcomeBack")}</p>
        {loginError && <p className="auth-error" aria-live="polite">{t(loginError)}</p>}
        <form className="auth-form" onSubmit={handleLogin}>
          <label htmlFor="username">{t("username")}</label>
          <input
            id="username"
            type="text"
            autoComplete="username"
            value={username}
            onChange={(event) => setUsername(event.target.value)}
          />
          <label htmlFor="password">{t("password")}</label>
          <input
            id="password"
            type="password"
            autoComplete="current-password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
          <button type="submit" className="auth-action" disabled={loginBusy || username.length === 0}>
            {loginBusy ? t("signingIn") : t("signIn")}
          </button>
        </form>
        <button type="button" className="auth-switch" onClick={() => setAuthView("register")}>
          {t("register")}
        </button>
      </section>
    </main>
  );
}
