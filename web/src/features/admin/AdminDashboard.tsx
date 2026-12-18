// WHAT: Provides the authenticated administrator's user, statistics, and settings dashboard.
// HOW: Loads protected resources together; keeps editable user and settings drafts local until submitted; user editing uses a modal; the users table supports search and sort; unsaved settings are guarded on refresh.
import { useEffect, useMemo, useState, type FormEvent, type ReactNode } from "react";
import {
  approveAdminUser, createAdminUser, deleteAdminUser, getAdminAIModels, getAdminSettings, getAdminStats, getAdminUserDetail, listAdminUsers,
  saveAdminSettings, updateAdminUser, type AdminAIModel, type AdminSettings, type AdminStats, type AdminStatsDay, type AdminUser, type AdminUserDetail,
  type AuthUser, type CreateAdminUserInput, type UpdateAdminSettingsInput,
} from "../../api";
import type { MessageKey, Translator } from "../../localization";
import { aiSettingsDirty, aiUpdateFromDraft, draftFromAISettings, modelOptionLabel, shouldSendAISettings, type AISettingsDraft } from "./ai-settings";

const LANGUAGE_NAMES: Record<string, string> = { ro: "Română", en: "English", de: "Deutsch", fr: "Français", es: "Español", it: "Italiano", pt: "Português", pl: "Polski", nl: "Nederlands", hu: "Magyar" };
const LANGUAGES = ["ro", "en", "de", "fr", "es", "it", "pt", "pl", "nl", "hu"];
const AVATAR_CODES = ["boy01", "boy02", "boy03", "boy04", "boy05", "girl01", "girl02", "girl03", "girl04", "girl05"];

function formatBytes(n: number): string { return n < 1024 ? `${n} B` : n < 1024 ** 2 ? `${(n / 1024).toFixed(1)} KB` : `${(n / 1024 ** 2).toFixed(1)} MB`; }
function formatCount(n: number): string { return n < 1000 ? String(n) : n < 1000000 ? `${(n / 1000).toFixed(1)} K` : `${(n / 1000000).toFixed(1)} M`; }
function formatUnixDate(ts: number): string { return new Date(ts * 1000).toLocaleDateString(); }

type StatTone = "users" | "projects" | "lessons" | "assets" | "ai";
const STAT_ICONS: Record<StatTone, ReactNode> = {
  users: (<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><circle cx="9" cy="8" r="3.2" /><path d="M3.5 19c0-3 2.5-5 5.5-5s5.5 2 5.5 5" /><path d="M16 6.5a3 3 0 0 1 0 5.8" /><path d="M17.5 14c2.4.4 4 2.3 4 5" /></svg>),
  projects: (<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M4 6.5A1.5 1.5 0 0 1 5.5 5H9l2 2h7.5A1.5 1.5 0 0 1 20 8.5v9A1.5 1.5 0 0 1 18.5 19h-13A1.5 1.5 0 0 1 4 17.5z" /></svg>),
  lessons: (<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M5 4.5A1.5 1.5 0 0 1 6.5 3H19a1 1 0 0 1 1 1v14a1.5 1.5 0 0 1-1.5 1.5H6.5A1.5 1.5 0 0 1 5 18z" /><path d="M9 3v15" /></svg>),
  assets: (<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><rect x="4" y="5" width="16" height="14" rx="2" /><circle cx="9" cy="10" r="1.6" /><path d="M5 17l4.5-4.5 3 3L16 12l3 3" /></svg>),
  ai: (<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M12 3l1.8 4.4L18 9l-4.2 1.6L12 15l-1.8-4.4L6 9l4.2-1.6z" /><path d="M18.5 14l.9 2.1L21.5 17l-2.1.9L18.5 20l-.9-2.1L15.5 17l2.1-.9z" /></svg>),
};

type SettingsDraft = {
  bindAddress: string; databasePath: string; assetStoragePath: string; cookieSecure: boolean;
  ttsQuotaProject: string; registrationMode: string; ai: AISettingsDraft;
};

const emptyUser: CreateAdminUserInput = { username: "", password: "", role: "learner", language: "en", age: 8, sex: "male", avatar: null, tts_voice: "" };
function draftFromSettings(s: AdminSettings): SettingsDraft {
  return { bindAddress: s.bind_address, databasePath: s.database_path, assetStoragePath: s.asset_storage_path, cookieSecure: s.session_cookie_secure, ttsQuotaProject: s.tts_quota_project, registrationMode: s.registration_mode, ai: s.ai === null ? { ...draftFromAISettings(null), provider: "chatgpt" } : draftFromAISettings(s.ai) };
}

type Notice = { type: "success" | "error"; text: string };
type SortKey = "username" | "role" | "language" | "age" | "tts_voice" | "disabled";
type Column = { key: SortKey | "sex" | "actions"; label: MessageKey; sortable: boolean };

export function AdminDashboard({ user, t }: { user: AuthUser; t: Translator }) {
  const [users, setUsers] = useState<AdminUser[] | null>(null);
  const [settings, setSettings] = useState<AdminSettings | null>(null);
  const [stats, setStats] = useState<AdminStats | null>(null);
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [notice, setNotice] = useState<Notice | null>(null);
  const [saveError, setSaveError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [savingSettings, setSavingSettings] = useState(false);
  const [formMode, setFormMode] = useState<"create" | "edit" | null>(null);
  const [editingId, setEditingId] = useState<number | null>(null);
  const [confirmDeleteId, setConfirmDeleteId] = useState<number | null>(null);
  const [confirmDisableId, setConfirmDisableId] = useState<number | null>(null);
  const [form, setForm] = useState(emptyUser);
  const [draft, setDraft] = useState<SettingsDraft | null>(null);
  const [query, setQuery] = useState("");
  const [sort, setSort] = useState<{ key: SortKey; dir: "asc" | "desc" }>({ key: "username", dir: "asc" });
  const [hoverDay, setHoverDay] = useState<number | null>(null);
  const [detailId, setDetailId] = useState<number | null>(null);
  const [detail, setDetail] = useState<AdminUserDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [detailError, setDetailError] = useState<string | null>(null);
  const [detailHoverDay, setDetailHoverDay] = useState<number | null>(null);
  const [models, setModels] = useState<AdminAIModel[] | null>(null);
  const [modelsLoading, setModelsLoading] = useState(false);
  const [modelsError, setModelsError] = useState(false);

  const load = () => {
    setLoading(true); setLoadError(null);
    void Promise.all([listAdminUsers(), getAdminSettings(), getAdminStats()]).then(([loadedUsers, loadedSettings, loadedStats]) => {
      setUsers(loadedUsers); setSettings(loadedSettings); setStats(loadedStats); setDraft(draftFromSettings(loadedSettings));
    }).catch(() => setLoadError(t("adminLoadError"))).finally(() => setLoading(false));
  };
  useEffect(() => { load(); }, []);
  useEffect(() => {
    if (!formMode) return;
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") closeForm(); };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [formMode]);
  useEffect(() => {
    if (detailId === null) return;
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") closeDetail(); };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [detailId]);
  useEffect(() => {
    const provider = draft?.ai.provider ?? "";
    if (provider === "") { setModels(null); setModelsLoading(false); setModelsError(false); return; }
    let cancelled = false;
    setModels(null); setModelsLoading(true); setModelsError(false);
    void getAdminAIModels(provider)
      .then((loaded) => { if (!cancelled) setModels(loaded); })
      .catch(() => { if (!cancelled) setModelsError(true); })
      .finally(() => { if (!cancelled) setModelsLoading(false); });
    return () => { cancelled = true; };
  }, [draft?.ai.provider]);
  const settingsDirty = useMemo(() => {
    if (!draft || !settings) return false;
    const base = draftFromSettings(settings);
    const nonAIChanged = draft.bindAddress !== base.bindAddress
      || draft.databasePath !== base.databasePath
      || draft.assetStoragePath !== base.assetStoragePath
      || draft.cookieSecure !== base.cookieSecure
      || draft.ttsQuotaProject !== base.ttsQuotaProject
      || draft.registrationMode !== base.registrationMode;
    const aiChanged = settings.ai === null
      ? JSON.stringify(draft.ai) !== JSON.stringify(base.ai)
      : aiSettingsDirty(draft.ai, settings.ai);
    return nonAIChanged || aiChanged;
  }, [draft, settings]);
  const guardedLoad = () => {
    if (settingsDirty && !window.confirm(t("refreshUnsaved"))) return;
    load();
  };

  const refreshUsersStats = () => Promise.all([listAdminUsers(), getAdminStats()]).then(([loadedUsers, loadedStats]) => { setUsers(loadedUsers); setStats(loadedStats); });
  const mutate = (operation: Promise<unknown>, message: string, after = refreshUsersStats) => {
    setBusy(true); setSaveError(null); setNotice(null);
    void operation.then(after).then(() => { setNotice({ type: "success", text: message }); setConfirmDeleteId(null); setConfirmDisableId(null); }).catch(() => setSaveError(t("adminSaveError"))).finally(() => setBusy(false));
  };
  const closeForm = () => { setFormMode(null); setEditingId(null); setForm(emptyUser); };
  const handleApprove = (u: AdminUser) => {
    mutate(approveAdminUser(u.id), t("userApproved"), refreshUsersStats);
  };
  const openCreate = () => { setForm(emptyUser); setEditingId(null); setFormMode("create"); };
  const openEdit = (u: AdminUser) => {
    setForm({ username: u.username, password: "", role: u.role, language: u.language, age: u.age, sex: u.sex, avatar: u.avatar, tts_voice: u.tts_voice });
    setEditingId(u.id); setFormMode("edit");
  };
  const openDetail = (id: number) => {
    setDetailId(id); setDetail(null); setDetailError(null); setDetailHoverDay(null); setDetailLoading(true);
    void getAdminUserDetail(id).then(setDetail).catch(() => setDetailError(t("adminLoadError"))).finally(() => setDetailLoading(false));
  };
  const closeDetail = () => { setDetailId(null); setDetail(null); setDetailLoading(false); setDetailError(null); setDetailHoverDay(null); };
  const submitUser = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (formMode === null) return;
    const input = { ...form, age: Number(form.age), avatar: form.avatar || null };
    if (formMode === "create") {
      if (!form.username || !form.password) return;
      mutate(createAdminUser(input), t("userCreated"), refreshUsersStats); closeForm();
    } else if (editingId !== null) {
      const { password, username: _username, ...profile } = input;
      mutate(updateAdminUser(editingId, password ? { ...profile, password } : profile), t("userUpdated"), refreshUsersStats); closeForm();
    }
  };
  const saveSettings = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault(); if (!draft || !settings) return;
    const input: UpdateAdminSettingsInput = { bind_address: draft.bindAddress, database_path: draft.databasePath, asset_storage_path: draft.assetStoragePath, session_cookie_secure: draft.cookieSecure, tts_quota_project: draft.ttsQuotaProject, registration_mode: draft.registrationMode, ...(shouldSendAISettings(draft.ai, settings.ai) ? { ai: aiUpdateFromDraft(draft.ai) } : {}) };
    setSavingSettings(true); setSaveError(null); setNotice(null);
    void saveAdminSettings(input).then((result) => { setSettings(result); setDraft(draftFromSettings(result)); setNotice({ type: "success", text: t("settingsSaved") }); }).catch(() => setSaveError(t("adminSaveError"))).finally(() => setSavingSettings(false));
  };
  const setField = (key: keyof SettingsDraft, value: string | boolean) => setDraft((current) => current ? { ...current, [key]: value } : current);
  const setAIField = (key: keyof AISettingsDraft, value: string) => setDraft((current) => current ? { ...current, ai: { ...current.ai, [key]: value } } : current);

  const ttsVoiceOptions = useMemo(() => {
    const languageName = LANGUAGE_NAMES[form.language] ?? form.language;
    const voices = settings?.tts_voices;
    const candidates = [
      voices?.en && { value: voices.en.voice_name, label: `${LANGUAGE_NAMES.en} — ${t("ttsVoiceWavenet")}` },
      voices?.en && { value: voices.en.chirp3_name, label: `${LANGUAGE_NAMES.en} — ${t("ttsVoiceChirp3")}` },
      voices?.[form.language] && { value: voices[form.language].voice_name, label: `${languageName} — ${t("ttsVoiceWavenet")}` },
      voices?.[form.language] && { value: voices[form.language].chirp3_name, label: `${languageName} — ${t("ttsVoiceChirp3")}` },
    ].filter((option): option is { value: string; label: string } => Boolean(option));
    const options = candidates.filter((option, index) => candidates.findIndex((candidate) => candidate.value === option.value) === index);
    if (form.tts_voice && !options.some((option) => option.value === form.tts_voice)) {
      options.push({ value: form.tts_voice, label: form.tts_voice });
    }
    return options;
  }, [form.language, form.tts_voice, settings, t]);
  const defaultTTSVoice = settings?.tts_voices[form.language]?.voice_name ?? "";

  const visibleUsers = useMemo(() => {
    const list = users ?? [];
    const q = query.trim().toLowerCase();
    const filtered = q
      ? list.filter((u) => u.username.toLowerCase().includes(q) || (LANGUAGE_NAMES[u.language] ?? u.language).toLowerCase().includes(q) || u.role.toLowerCase().includes(q) || (u.tts_voice ?? "").toLowerCase().includes(q))
      : list;
    const sorted = [...filtered].sort((a, b) => {
      const av = a[sort.key]; const bv = b[sort.key];
      if (typeof av === "number" && typeof bv === "number") return sort.dir === "asc" ? av - bv : bv - av;
      if (typeof av === "boolean" && typeof bv === "boolean") return sort.dir === "asc" ? Number(av) - Number(bv) : Number(bv) - Number(av);
      return String(av).localeCompare(String(bv)) * (sort.dir === "asc" ? 1 : -1);
    });
    return sorted;
  }, [users, query, sort]);

  if (user.role !== "admin") return null;

  const toggleSort = (key: SortKey) => setSort((s) => (s.key === key ? { key, dir: s.dir === "asc" ? "desc" : "asc" } : { key, dir: "asc" }));

  const columns: Column[] = [
    { key: "username", label: "adminColumnUser", sortable: true },
    { key: "role", label: "role", sortable: true },
    { key: "language", label: "language", sortable: true },
    { key: "age", label: "age", sortable: true },
    { key: "sex", label: "sex", sortable: false },
    { key: "tts_voice", label: "ttsVoice", sortable: true },
    { key: "disabled", label: "status", sortable: true },
    { key: "actions", label: "adminColumnActions", sortable: false },
  ];

  const days = stats?.ai_usage.days ?? [];
  const hasUsage = days.some((day) => day.requests > 0);
  const renderUsageChart = (empty: boolean, chartDays: AdminStatsDay[], hover: number | null, onHover: (index: number | null) => void) => {
    const chartMaxRequests = Math.max(1, ...chartDays.map((day) => day.requests));
    return empty ? <div className="admin-chart-empty">{t("adminNoUsage")}</div> : <div className="admin-chart-wrap"><svg viewBox="0 0 560 160" className="admin-chart" preserveAspectRatio="none">{[0, 0.25, 0.5, 0.75, 1].map((g) => <line key={g} x1="0" x2="560" y1={140 - g * 130} y2={140 - g * 130} className="admin-chart-grid" />)}{chartDays.map((day, i) => { const h = Math.max(2, Math.round(day.requests / chartMaxRequests * 130)); return <rect key={day.date} className={`admin-bar${hover === i ? " admin-bar-hover" : ""}`} x={i * 40 + 4} width="32" rx="4" y={140 - h} height={h} opacity={day.requests === 0 ? 0.3 : 1} onMouseEnter={() => onHover(i)} onMouseLeave={() => onHover(null)}><title>{`${day.date} · ${t("adminSubRequests", { count: day.requests })} · ${t("adminSubTokens", { count: day.tokens })}`}</title></rect>; })}</svg><div className="admin-chart-axis"><span>{chartDays[0]?.date.slice(8, 10)}.{chartDays[0]?.date.slice(5, 7)}</span><span>{chartDays[chartDays.length - 1]?.date.slice(8, 10)}.{chartDays[chartDays.length - 1]?.date.slice(5, 7)}</span></div></div>;
  };

  const statCards: { tone: StatTone; value: string | number; label: string; sub: string }[] = stats ? [
    { tone: "users", value: stats.users.total, label: t("adminOverview"), sub: `${t("adminSubAdmins", { count: stats.users.admins })} · ${t("adminSubLearners", { count: stats.users.learners })}${stats.users.disabled > 0 ? ` · ${t("adminSubDisabled", { count: stats.users.disabled })}` : ""}` },
    { tone: "projects", value: stats.projects.total, label: t("adminStatsProjects"), sub: t("adminSubArchived", { count: stats.projects.archived }) },
    { tone: "lessons", value: stats.lesson_sessions.total, label: t("adminStatsLessonSessions"), sub: t("adminSubCompleted", { count: stats.lesson_sessions.completed }) },
    { tone: "assets", value: stats.assets.count, label: t("adminStatsAssets"), sub: formatBytes(stats.assets.bytes) },
    { tone: "ai", value: formatCount(stats.ai_usage.requests), label: t("adminStatsAIUsage"), sub: t("adminSubTokens", { count: stats.ai_usage.tokens }) },
  ] : [];

  return (
    <main className="admin-dashboard">
      <header className="admin-header">
        <div>
          <h1>{t("admin")}</h1>
          <p className="admin-subtitle">{t("adminSubtitle")}</p>
        </div>
        <button type="button" disabled={busy || loading} onClick={guardedLoad}>{t("refresh")}</button>
      </header>
      {notice && <div className={`admin-toast admin-toast-${notice.type}`} role="status">{notice.text}</div>}
      {saveError && <div className="admin-toast admin-toast-error" role="alert">{saveError}</div>}
      {loading && users === null ? <div className="admin-loading">{t("loading")}</div> : loadError && users === null ? <div className="admin-error-panel"><p>{loadError}</p><button type="button" onClick={load}>{t("retry")}</button></div> : stats && users && draft && settings && <>
        <section className="admin-overview">
          {statCards.map((card) => <article className={`admin-stat-card admin-stat-${card.tone}`} key={card.tone}><span className="admin-stat-icon">{STAT_ICONS[card.tone]}</span><span className="admin-stat-body"><strong className="admin-stat-value">{card.value}</strong><span className="admin-stat-label">{card.label}</span><small className="admin-stat-sub">{card.sub}</small></span></article>)}
          <article className="admin-chart-card">
            <div className="admin-chart-head"><h2>{t("adminUsageLast14Days")}</h2>{hoverDay !== null && days[hoverDay] && <span className="admin-chart-tip">{days[hoverDay].date} · {t("adminSubRequests", { count: days[hoverDay].requests })} · {t("adminSubTokens", { count: days[hoverDay].tokens })}</span>}</div>
             {renderUsageChart(!hasUsage, days, hoverDay, setHoverDay)}
          </article>
        </section>
        <div className="admin-columns">
          <section className="admin-panel">
            <div className="admin-panel-heading"><h2>{t("adminUsers")}</h2><button type="button" disabled={busy} onClick={openCreate}>{t("createUser")}</button></div>
            <div className="admin-toolbar">
              <input className="admin-search" type="search" placeholder={t("searchUsers")} value={query} onChange={(e) => setQuery(e.target.value)} aria-label={t("searchUsers")} />
              <span className="admin-count">{visibleUsers.length}<span className="admin-count-sep"> / </span>{users.length}</span>
            </div>
            <div className="admin-table-wrap">
              <table className="admin-table">
                <thead><tr>{columns.map((col) => <th key={col.key} className={col.sortable ? "admin-th-sortable" : ""} aria-sort={col.sortable ? (sort.key === col.key ? (sort.dir === "asc" ? "ascending" : "descending") : "none") : undefined} onClick={col.sortable ? () => toggleSort(col.key as SortKey) : undefined}>{t(col.label)}{col.sortable && sort.key === col.key && <span className="admin-sort-ind">{sort.dir === "asc" ? "▲" : "▼"}</span>}</th>)}</tr></thead>
                <tbody>
                  {visibleUsers.length === 0 ? <tr><td colSpan={columns.length} className="admin-empty">{t("noUsersMatch")}</td></tr> : visibleUsers.map((u) => <tr key={u.id}>
                     <td><span className="admin-user-cell">{u.avatar ? <img className="admin-avatar" src={`/assets/avatar/${u.avatar}.png`} alt="" /> : <span className="admin-avatar-placeholder">{u.username[0]}</span>}<button type="button" className="admin-username-link" onClick={() => openDetail(u.id)}>{u.username}</button></span></td>
                    <td><span className={`admin-role-badge admin-role-${u.role}`}>{u.role === "admin" ? t("roleAdmin") : t("roleLearner")}</span></td>
                    <td>{LANGUAGE_NAMES[u.language] ?? u.language} ({u.language})</td>
                    <td>{u.age}</td>
                    <td>{u.sex === "male" ? t("sexMale") : t("sexFemale")}</td>
                    <td>{u.tts_voice || "—"}</td>
                    <td>{!u.approved
                      ? <span className="admin-status-badge admin-status-pending">{t("pendingApproval")}</span>
                      : <span className={`admin-status-badge ${u.disabled ? "admin-status-disabled" : "admin-status-enabled"}`}>{u.disabled ? t("statusDisabled") : t("statusEnabled")}</span>}</td>
                     <td className="admin-row-actions">
                       <button type="button" onClick={() => openDetail(u.id)}>{t("view")}</button>
                      <button type="button" disabled={busy} onClick={() => openEdit(u)}>{t("edit")}</button>
                      {!u.approved
                        ? <button type="button" className="admin-btn-approve" disabled={busy} onClick={() => handleApprove(u)}>{t("approve")}</button>
                        : (u.disabled
                          ? <button type="button" disabled={busy} onClick={() => mutate(updateAdminUser(u.id, { disabled: false }), t("userUpdated"))}>{t("enable")}</button>
                          : (confirmDisableId === u.id
                            ? <><button className="admin-btn-danger" type="button" disabled={busy} onClick={() => mutate(updateAdminUser(u.id, { disabled: true }), t("userUpdated"))}>{t("confirm")}</button><button type="button" disabled={busy} onClick={() => setConfirmDisableId(null)}>{t("cancel")}</button></>
                            : <button className="admin-btn-danger" type="button" disabled={busy} onClick={() => setConfirmDisableId(u.id)}>{t("disable")}</button>))}
                      {u.id !== user.id && (confirmDeleteId === u.id
                        ? <><button className="admin-btn-danger" type="button" disabled={busy} onClick={() => mutate(deleteAdminUser(u.id), t("userDeleted"))}>{t("confirm")}</button><button type="button" disabled={busy} onClick={() => setConfirmDeleteId(null)}>{t("cancel")}</button></>
                        : <button className="admin-btn-danger" type="button" disabled={busy} onClick={() => setConfirmDeleteId(u.id)}>{t("delete")}</button>)}
                    </td>
                  </tr>)}
                </tbody>
              </table>
            </div>
          </section>
          <section className="admin-panel">
            <h2>{t("adminSettings")}</h2>
            <form className="admin-settings-form" onSubmit={saveSettings}>
              <fieldset><legend>{t("adminSettingsServer")}</legend><label>{t("bindAddress")}<input value={draft.bindAddress} onChange={(e) => setField("bindAddress", e.target.value)} /></label><label>{t("databasePath")}<input value={draft.databasePath} onChange={(e) => setField("databasePath", e.target.value)} /></label><label>{t("assetStoragePath")}<input value={draft.assetStoragePath} onChange={(e) => setField("assetStoragePath", e.target.value)} /></label><small>{t("restartRequired")} — {t("restartRequiredHint")}</small></fieldset>
              <fieldset><legend>{t("adminSettingsTTS")}</legend><label>{t("ttsQuotaProject")}<input value={draft.ttsQuotaProject} onChange={(e) => setField("ttsQuotaProject", e.target.value)} /></label></fieldset>
              <fieldset><legend>{t("adminSettingsSecurity")}</legend><label className="admin-checkbox"><input type="checkbox" checked={draft.cookieSecure} onChange={(e) => setField("cookieSecure", e.target.checked)} />{t("sessionCookieSecure")}</label></fieldset>
              <fieldset><legend>{t("registrationMode")}</legend><select value={draft.registrationMode} onChange={(e) => setField("registrationMode", e.target.value)}><option value="open">{t("registrationOpen")}</option><option value="approval">{t("registrationApproval")}</option><option value="closed">{t("registrationClosed")}</option></select></fieldset>
              <fieldset><legend>{t("providerSettings")}</legend>{settings.ai === null && <p>{t("providerNotConfigured")}</p>}<label>{t("aiProvider")}<select value={draft.ai.provider} onChange={(e) => setAIField("provider", e.target.value)}><option value="chatgpt">{t("providerChatgpt")}</option><option value="opencode_go">{t("providerOpencodeGo")}</option><option value="commandcode">{t("providerCommandcode")}</option></select></label><label>{t("selectedModel")}<select value={draft.ai.model} onChange={(e) => setAIField("model", e.target.value)}>{draft.ai.model !== "" && !(models ?? []).some((model) => model.id === draft.ai.model) && <option value={draft.ai.model}>{draft.ai.model}</option>}{(models ?? []).map((model) => <option key={model.id} value={model.id}>{modelOptionLabel(model)}</option>)}</select></label>{modelsLoading && <small>{t("aiModelsLoading")}</small>}{modelsError && <small>{t("aiModelsUnavailable")}</small>}<label>{t("providerOpencodeGo")} — {t("aiApiKey")}<input type="password" autoComplete="new-password" value={draft.ai.openCodeKey} placeholder={settings.ai?.api_keys_configured.opencode_go ? t("aiKeyConfigured") : t("aiKeyMissing")} onChange={(e) => setAIField("openCodeKey", e.target.value)} /></label><label>{t("providerCommandcode")} — {t("aiApiKey")}<input type="password" autoComplete="new-password" value={draft.ai.commandCodeKey} placeholder={settings.ai?.api_keys_configured.commandcode ? t("aiKeyConfigured") : t("aiKeyMissing")} onChange={(e) => setAIField("commandCodeKey", e.target.value)} /></label><label>{t("dailyTokenLimit")}<input type="number" min="0" value={draft.ai.dailyTokenLimit} onChange={(e) => setAIField("dailyTokenLimit", e.target.value)} /></label>{settings.ai?.chatgpt && <><p>{t("endpoint")}: {settings.ai.chatgpt.endpoint}</p><p>{t("clientVersion")}: {settings.ai.chatgpt.client_version}</p><p>{t("originator")}: {settings.ai.chatgpt.originator}</p><span className="admin-status-badge admin-status-enabled">{settings.ai.chatgpt.authenticated ? t("providerAuthenticated") : t("providerNotAuthenticated")}</span></>}</fieldset>
              <div className="admin-form-actions"><button type="submit" disabled={savingSettings}>{t("save")}</button>{settingsDirty && <small className="admin-dirty">{t("unsavedChanges")}</small>}</div>
            </form>
          </section>
        </div>
      </>}

      {formMode && <div className="admin-modal-overlay" onClick={closeForm}><div className="admin-modal" role="dialog" aria-modal="true" aria-label={formMode === "create" ? t("createUser") : t("editUser")} onClick={(e) => e.stopPropagation()}>
        <div className="admin-modal-head"><h2>{formMode === "create" ? t("createUser") : t("editUser")}</h2><button type="button" className="admin-modal-close" onClick={closeForm} aria-label={t("close")}>×</button></div>
        <form className="admin-user-form" onSubmit={submitUser}>
          <label>{t("username")}<input required value={form.username} disabled={formMode === "edit"} onChange={(e) => setForm({ ...form, username: e.target.value })} /></label>
          <label>{t("password")}<input type="text" required={formMode === "create"} value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} /><small>{t("passwordHint")}</small></label>
          <label>{t("role")}<select value={form.role} onChange={(e) => setForm({ ...form, role: e.target.value })}><option value="admin">{t("roleAdmin")}</option><option value="learner">{t("roleLearner")}</option></select></label>
          <label>{t("language")}<select value={form.language} onChange={(e) => setForm({ ...form, language: e.target.value })}>{LANGUAGES.map((code) => <option key={code} value={code}>{LANGUAGE_NAMES[code]} ({code})</option>)}</select></label>
          <label>{t("age")}<input type="number" min="1" max="150" required value={form.age} onChange={(e) => setForm({ ...form, age: Number(e.target.value) })} /></label>
          <label>{t("sex")}<select value={form.sex} onChange={(e) => setForm({ ...form, sex: e.target.value })}><option value="male">{t("sexMale")}</option><option value="female">{t("sexFemale")}</option></select></label>
          <label>{t("avatar")}<select value={form.avatar ?? ""} onChange={(e) => setForm({ ...form, avatar: e.target.value || null })}><option value="">{t("avatarNone")}</option>{AVATAR_CODES.map((code) => <option key={code} value={code}>{code}</option>)}</select>{form.avatar && <img className="admin-avatar" src={`/assets/avatar/${form.avatar}.png`} alt="" />}</label>
           <label>{t("ttsVoice")}<select value={form.tts_voice || defaultTTSVoice} onChange={(e) => setForm({ ...form, tts_voice: e.target.value })}>{ttsVoiceOptions.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}</select></label>
          <div className="admin-form-actions"><button type="submit" disabled={busy}>{formMode === "create" ? t("create") : t("save")}</button><button type="button" disabled={busy} onClick={closeForm}>{t("cancel")}</button></div>
       </form>
       </div></div>}
      {detailId !== null && <div className="admin-modal-overlay" onClick={closeDetail}><div className="admin-modal admin-modal-detail" role="dialog" aria-modal="true" aria-label={t("adminUserDetails")} onClick={(e) => e.stopPropagation()}>
        <div className="admin-modal-head"><h2>{t("adminUserDetails")}</h2><button type="button" className="admin-modal-close" onClick={closeDetail} aria-label={t("close")}>×</button></div>
        <div className="admin-detail-body">
          {detailLoading && <div className="admin-loading">{t("loading")}</div>}
          {!detailLoading && detailError && <div className="admin-error-panel"><p>{detailError}</p><button type="button" onClick={() => openDetail(detailId)}>{t("retry")}</button></div>}
          {!detailLoading && !detailError && detail && <>
            <div className="admin-detail-identity">{detail.user.avatar ? <img className="admin-avatar" src={`/assets/avatar/${detail.user.avatar}.png`} alt="" /> : <span className="admin-avatar-placeholder">{detail.user.username[0]}</span>}<span className="admin-detail-name">{detail.user.username}</span><span className={`admin-role-badge admin-role-${detail.user.role}`}>{detail.user.role === "admin" ? t("roleAdmin") : t("roleLearner")}</span>{!detail.user.approved ? <span className="admin-status-badge admin-status-pending">{t("pendingApproval")}</span> : <span className={`admin-status-badge ${detail.user.disabled ? "admin-status-disabled" : "admin-status-enabled"}`}>{detail.user.disabled ? t("statusDisabled") : t("statusEnabled")}</span>}<button type="button" onClick={() => { closeDetail(); openEdit(detail.user); }}>{t("edit")}</button></div>
            <div className="admin-detail-grid">{[[t("language"), `${LANGUAGE_NAMES[detail.user.language] ?? detail.user.language} (${detail.user.language})`], [t("age"), detail.user.age], [t("sex"), detail.user.sex === "male" ? t("sexMale") : t("sexFemale")], [t("ttsVoice"), detail.user.tts_voice || "—"], [t("adminMemberSince"), detail.created_at]].map(([label, value]) => <div className="admin-detail-item" key={String(label)}><span className="admin-detail-label">{label}</span><span className="admin-detail-value">{value}</span></div>)}</div>
            <div className="admin-detail-stats"><div className="admin-detail-stat"><div className="admin-detail-stat-value">{detail.projects.length}</div><div className="admin-detail-stat-label">{t("adminStatsProjects")}</div></div><div className="admin-detail-stat"><div className="admin-detail-stat-value">{detail.lesson_sessions.length}</div><div className="admin-detail-stat-label">{t("adminStatsLessonSessions")}</div></div><div className="admin-detail-stat"><div className="admin-detail-stat-value">{detail.usage.tokens.toLocaleString()}</div><div className="admin-detail-stat-label">{t("adminSubTokens")}</div></div><div className="admin-detail-stat"><div className="admin-detail-stat-value">{detail.usage.requests.toLocaleString()}</div><div className="admin-detail-stat-label">{t("adminSubRequests")}</div></div></div>
            <div className="admin-detail-section"><div className="admin-chart-head"><h2>{t("adminStatsAIUsage")}</h2>{detailHoverDay !== null && detail.usage.days[detailHoverDay] && <span className="admin-chart-tip">{detail.usage.days[detailHoverDay].date} · {t("adminSubRequests", { count: detail.usage.days[detailHoverDay].requests })} · {t("adminSubTokens", { count: detail.usage.days[detailHoverDay].tokens })}</span>}</div>{renderUsageChart(detail.usage.requests === 0, detail.usage.days, detailHoverDay, setDetailHoverDay)}</div>
            <div className="admin-detail-section"><h2>{t("adminAchievements")}</h2>{detail.achievements === "" ? <div className="admin-detail-empty">{t("adminNoAchievements")}</div> : <div className="admin-detail-achievements">{detail.achievements}</div>}</div>
            <div className="admin-detail-section"><h2>{t("adminStatsProjects")}</h2>{detail.projects.length === 0 ? <div className="admin-detail-empty">{t("adminNoProjects")}</div> : <div className="admin-detail-list">{detail.projects.map((p) => <div className="admin-detail-list-row" key={p.id}><span className="admin-detail-list-name">{p.name}</span>{p.lesson_linked && <span className="admin-badge admin-badge-lesson">{t("lessonLinked")}</span>}{p.archived && <span className="admin-badge admin-badge-archived">{t("adminSubArchived", { count: 1 })}</span>}<span className="admin-detail-meta">{formatUnixDate(p.updated_at)}</span></div>)}</div>}</div>
            <div className="admin-detail-section"><h2>{t("adminStatsLessonSessions")}</h2>{detail.lesson_sessions.length === 0 ? <div className="admin-detail-empty">{t("adminNoLessonSessions")}</div> : <div className="admin-detail-list">{detail.lesson_sessions.map((s) => <div className="admin-detail-list-row" key={`${s.lesson_id}-${s.started_at}`}><span className="admin-detail-list-name">{s.lesson_id}</span><span className={`admin-badge ${s.status === "completed" ? "admin-badge-completed" : "admin-badge-progress"}`}>{s.status === "completed" ? t("adminSubCompleted") : t("lessonInProgress")}</span><span className="admin-detail-meta">{t("adminStep")} {s.current_step}</span><span className="admin-detail-meta">{formatUnixDate(s.started_at)}</span>{s.completed_at !== null && <span className="admin-detail-meta">{formatUnixDate(s.completed_at)}</span>}</div>)}</div>}</div>
          </>}
        </div>
      </div></div>}
    </main>
  );
}
