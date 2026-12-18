// WHAT: Provides the browser's cookie-authenticated session, project, lesson, and asset operations.
// HOW: Uses relative API routes, includes the session cookie, and keeps multipart boundaries and binary responses browser-owned.
import type { Locale } from "../localization";

export type Avatar = "boy01" | "boy02" | "boy03" | "boy04" | "boy05" | "girl01" | "girl02" | "girl03" | "girl04" | "girl05";

export type AuthUser = {
  id: number;
  username: string;
  role: string;
  language: Locale;
  avatar: Avatar | null;
};

export type AdminUser = {
  id: number;
  username: string;
  role: string;
  disabled: boolean;
  approved: boolean;
  language: string;
  age: number;
  sex: string;
  avatar: string | null;
  tts_voice: string;
};

export type AdminUserUsage = { requests: number; tokens: number; days: AdminStatsDay[] };
export type AdminUserProject = { id: number; name: string; created_at: number; updated_at: number; archived: boolean; lesson_linked: boolean };
export type AdminUserLessonSession = { lesson_id: string; status: string; current_step: string; started_at: number; updated_at: number; completed_at: number | null };
export type AdminUserDetail = { user: AdminUser; created_at: string; achievements: string; usage: AdminUserUsage; projects: AdminUserProject[]; lesson_sessions: AdminUserLessonSession[] };

export type AdminAIProviderSettings = {
  provider: "chatgpt" | "opencode_go" | "commandcode";
  model: string;
  daily_token_limit: number;
  api_keys_configured: { opencode_go: boolean; commandcode: boolean };
  chatgpt: { endpoint: string; authenticated: boolean; client_version: string; originator: string } | null;
};

export interface TTSVoiceOption {
  language_code: string;
  voice_name: string;
  chirp3_name: string;
}

export type AdminSettings = {
  bind_address: string;
  database_path: string;
  asset_storage_path: string;
  session_cookie_secure: boolean;
  tts_quota_project: string;
  registration_mode: string;
  tts_voices: Record<string, TTSVoiceOption>;
  ai: AdminAIProviderSettings | null;
};

export type AdminAIModel = {
  id: string;
  name: string;
  context_limit: number;
  output_limit: number;
  supports_tools: boolean;
  supports_vision: boolean;
};

export type AdminStatsDay = { date: string; requests: number; tokens: number };

export type AdminStats = {
  users: { total: number; admins: number; learners: number; disabled: number };
  projects: { total: number; archived: number };
  lesson_sessions: { total: number; completed: number };
  assets: { count: number; bytes: number };
  ai_usage: { requests: number; tokens: number; days: AdminStatsDay[] };
};

export type CreateAdminUserInput = {
  username: string;
  password: string;
  role: string;
  language: string;
  age: number;
  sex: string;
  avatar: string | null;
  tts_voice: string;
};

export type RegisterInput = {
  username: string;
  password: string;
  language: string;
  age: number;
  sex: string;
  avatar: string | null;
  tts_voice: string;
};

export type RegisterResult = { approved: boolean };

export type UpdateAdminUserInput = {
  language?: string;
  age?: number;
  sex?: string;
  avatar?: string | null;
  tts_voice?: string;
  role?: string;
  disabled?: boolean;
  password?: string;
};

export type UpdateAdminSettingsInput = {
  bind_address?: string;
  database_path?: string;
  asset_storage_path?: string;
  session_cookie_secure?: boolean;
  tts_quota_project?: string;
  registration_mode?: string;
  ai?: {
    provider?: string;
    model?: string;
    daily_token_limit?: number;
    api_keys?: { opencode_go?: string; commandcode?: string };
  };
};

export type AvailableLanguage = {
  code: Locale;
  name: string;
};

export type AuthSession = {
  authenticated: true;
  user: AuthUser;
  available_languages: AvailableLanguage[];
};

export type LayoutPreferences = {
  mainSplitRatio: number;
  rightSplitRatio: number;
  assetSplitRatio: number;
};

export type SoundPreferences = {
  sound_on: boolean;
};

export type ProjectSummary = {
  id: number;
  name: string;
  created_at: number;
  updated_at: number;
};

export type ProjectFile = {
  path: string;
  content: string;
  updated_at: number;
};

export type ProjectDetail = {
  id: number;
  name: string;
  created_at: number;
  updated_at: number;
  files: ProjectFile[];
  goals: string;
  goals_read_only: boolean;
  context: ProjectContext;
};

export type ProjectGoals = {
  goals: string;
  goals_read_only: boolean;
};

export type ProjectContextMessage = {
  id: string;
  role: "user" | "assistant";
  text: string;
  outcome: "pending" | "completed" | "cancelled" | "failed";
  failure: string | null;
  created_at: string;
  speech_available: boolean;
};

export type ProjectContext = {
  version: number;
  messages: ProjectContextMessage[];
};

export type AssetSummary = {
  id: string;
  path: string;
  media_type: string;
  size_bytes: number;
  sha256: string;
};

export type LessonStatus = "not_started" | "in_progress" | "completed";

export type LessonSummary = {
  id: string;
  version: number;
  title: string;
  goals: string[];
  concepts: string[];
  learning_path: LessonLearningStep[];
  status: LessonStatus;
  session_id: number | null;
  project_id: number | null;
  current_step: string;
  progress_summary: string;
  started_at: number | null;
  updated_at: number | null;
  completed_at: number | null;
};

export type LessonLearningStep = {
  title: string;
  explanation: string;
  task: string;
  checkpoint: string;
  hint: string;
};

export type LessonMessage = {
  id: number;
  sequence: number;
  role: string;
  content: string;
  code_snapshot: string;
  output_snapshot: string | null;
  created_at: number;
};

export type LessonDetail = LessonSummary & {
  messages: LessonMessage[];
};

export class ApiError extends Error {
  public readonly status: number;
  public readonly code: string | null;

  constructor(status: number, code: string | null = null) {
    super(`API request failed with status ${status}`);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

export type TutorLearnerChatRequest = {
  project_id: number;
  request_id: string;
  user_message_id: string;
  assistant_message_id: string;
  text: string;
};

/** WHAT: Carries one bounded completed interpreter attempt to Tutor without treating it as learner chat. */
export type TutorExecutionEvidenceRequest = {
  type: "execution_evidence";
  project_id: number;
  request_id: string;
  user_message_id: string;
  assistant_message_id: string;
  attempt_id: string;
  status: "completed" | "syntax-error" | "runtime-error" | "limit-error" | "cancelled";
  diagnostic_line?: number;
  diagnostic_message?: string;
  console_text: string;
  code_change: string;
};

/** WHAT: Carries one automatic session-opening request to Tutor without learner chat text. */
export type TutorSessionOpeningRequest = {
  type: "session_opening";
  project_id: number;
  request_id: string;
  user_message_id: string;
  assistant_message_id: string;
};

export type TutorChatRequest = TutorLearnerChatRequest | TutorExecutionEvidenceRequest | TutorSessionOpeningRequest;

export type TutorChatEvent =
  | {
      type: "phase";
      project_id: number;
      request_id: string;
      user_message_id: string;
      assistant_message_id: string;
      phase: "queued" | "streaming";
    }
  | {
      type: "text_delta";
      project_id: number;
      request_id: string;
      user_message_id: string;
      assistant_message_id: string;
      delta: string;
    }
  | {
      type: "tool_call";
      project_id: number;
      request_id: string;
      user_message_id: string;
      assistant_message_id: string;
      call_id: string;
      name: string;
      arguments: string;
    }
  | {
      type: "terminal";
      project_id: number;
      request_id: string;
      user_message_id: string;
      assistant_message_id: string;
       outcome: "completed" | "failed" | "cancelled";
       speech_available: boolean;
       error?: string;
    }
  | {
      type: "lesson_completed";
      project_id: number;
      request_id: string;
      user_message_id: string;
      assistant_message_id: string;
      outcome: "success" | "partial";
    };

async function request<T>(
  path: string,
  init: RequestInit,
  decode: boolean,
): Promise<T | void> {
  const response = await fetch(path, {
    ...init,
    credentials: "include",
  });

  if (!response.ok) {
    let code: string | null = null;
    try {
      code = errorCode(await response.json());
    } catch {
      code = null;
    }
    throw new ApiError(response.status, code);
  }

  return decode ? response.json() as Promise<T> : undefined;
}

function multipartRequest<T>(path: string, file: File): Promise<T> {
  const body = new FormData();
  body.append("file", file, file.name);
  return request<T>(path, { method: "POST", body }, true) as Promise<T>;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

function decodeTutorChatEvent(
  value: unknown,
  request: TutorChatRequest,
): TutorChatEvent {
  if (!isRecord(value)
    || value.project_id !== request.project_id
    || value.request_id !== request.request_id
    || value.user_message_id !== request.user_message_id
    || value.assistant_message_id !== request.assistant_message_id
    || typeof value.type !== "string") {
    throw new Error("Invalid tutor chat event");
  }

  if (value.type === "phase"
    && (value.phase === "queued" || value.phase === "streaming")) {
    return {
      type: "phase",
      project_id: request.project_id,
      request_id: request.request_id,
      user_message_id: request.user_message_id,
      assistant_message_id: request.assistant_message_id,
      phase: value.phase,
    };
  }

  if (value.type === "text_delta" && typeof value.delta === "string") {
    return {
      type: "text_delta",
      project_id: request.project_id,
      request_id: request.request_id,
      user_message_id: request.user_message_id,
      assistant_message_id: request.assistant_message_id,
      delta: value.delta,
    };
  }

  if (value.type === "tool_call"
    && typeof value.call_id === "string"
    && typeof value.name === "string"
    && typeof value.arguments === "string") {
    return {
      type: "tool_call",
      project_id: request.project_id,
      request_id: request.request_id,
      user_message_id: request.user_message_id,
      assistant_message_id: request.assistant_message_id,
      call_id: value.call_id,
      name: value.name,
      arguments: value.arguments,
    };
  }

  if (value.type === "terminal"
    && (value.outcome === "completed" || value.outcome === "failed" || value.outcome === "cancelled")
    && typeof value.speech_available === "boolean"
    && (value.error === undefined || typeof value.error === "string")) {
    return {
      type: "terminal",
      project_id: request.project_id,
      request_id: request.request_id,
      user_message_id: request.user_message_id,
      assistant_message_id: request.assistant_message_id,
      outcome: value.outcome,
       speech_available: value.speech_available,
      ...(value.error === undefined ? {} : { error: value.error }),
    };
  }

  if (value.type === "lesson_completed"
    && (value.outcome === "success" || value.outcome === "partial")) {
    return {
      type: "lesson_completed",
      project_id: request.project_id,
      request_id: request.request_id,
      user_message_id: request.user_message_id,
      assistant_message_id: request.assistant_message_id,
      outcome: value.outcome,
    };
  }

  throw new Error("Invalid tutor chat event");
}

function errorCode(value: unknown): string | null {
  return isRecord(value) && typeof value.error === "string" ? value.error : null;
}

function abortError(): DOMException {
  return new DOMException("The operation was aborted.", "AbortError");
}

/** WHAT: Streams one authenticated tutor response as validated correlated SSE events. */
export async function streamTutorChat(
  request: TutorChatRequest,
  signal: AbortSignal,
  onEvent: (event: TutorChatEvent) => void,
): Promise<void> {
  let response: Response;
  try {
    response = await fetch("/api/ai/chat", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      credentials: "include",
      body: JSON.stringify(request),
      signal,
    });
  } catch (error: unknown) {
    if (signal.aborted) {
      throw abortError();
    }
    throw error;
  }

  if (signal.aborted) {
    throw abortError();
  }
  if (!response.ok) {
    let code: string | null = null;
    try {
      code = errorCode(await response.json());
    } catch {
      code = null;
    }
    throw new ApiError(response.status, code);
  }

  const contentType = response.headers.get("content-type")?.split(";", 1)[0].trim().toLowerCase();
  if (contentType !== "text/event-stream" || response.body === null) {
    throw new Error("Invalid tutor chat response");
  }

  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  const streamState: { value: "awaiting-queued" | "queued" | "streaming" | "terminal" } = {
    value: "awaiting-queued",
  };

  const processFrame = (frame: string, trailing: boolean) => {
    if (signal.aborted) {
      throw abortError();
    }
    const lines = frame.split(/\r?\n/);
    const dataLines = lines
      .filter((line) => line.startsWith("data:"))
      .map((line) => line.startsWith("data: ") ? line.slice(6) : line.slice(5));
    if (dataLines.length === 0) {
      if (trailing && frame.trim().length > 0) {
        throw new Error("Invalid tutor chat stream");
      }
      return;
    }
    const data = dataLines.join("\n");
    let parsed: unknown;
    try {
      parsed = JSON.parse(data);
    } catch {
      throw new Error("Invalid tutor chat event");
    }
    const event = decodeTutorChatEvent(parsed, request);
    if (streamState.value === "awaiting-queued") {
      if (event.type !== "phase" || event.phase !== "queued") {
        throw new Error("Invalid tutor chat stream order");
      }
      streamState.value = "queued";
    } else if (streamState.value === "queued") {
      if (event.type === "phase" && event.phase === "streaming") {
        streamState.value = "streaming";
      } else if (event.type === "terminal" && event.outcome === "failed") {
        streamState.value = "terminal";
      } else {
        throw new Error("Invalid tutor chat stream order");
      }
    } else if (streamState.value === "streaming") {
      if (event.type === "text_delta" || event.type === "tool_call" || event.type === "lesson_completed") {
        // Text and lesson completion are accepted only between the streaming phase and its terminal event.
      } else if (event.type === "terminal" && (event.outcome === "completed" || event.outcome === "failed")) {
        streamState.value = "terminal";
      } else {
        throw new Error("Invalid tutor chat stream order");
      }
    } else {
      throw new Error("Invalid tutor chat stream order");
    }
    if (signal.aborted) {
      throw abortError();
    }
    onEvent(event);
  };

  try {
    while (true) {
      const result = await reader.read();
      if (result.done) {
        break;
      }
      if (signal.aborted) {
        throw abortError();
      }
      buffer += decoder.decode(result.value, { stream: true });
      let boundary = /\r?\n\r?\n/.exec(buffer);
      while (boundary !== null) {
        processFrame(buffer.slice(0, boundary.index), false);
        buffer = buffer.slice(boundary.index + boundary[0].length);
        boundary = /\r?\n\r?\n/.exec(buffer);
      }
    }
  } catch (error: unknown) {
    if (signal.aborted) {
      throw abortError();
    }
    throw error;
  }

  if (signal.aborted) {
    throw abortError();
  }
  buffer += decoder.decode();
  if (buffer.length > 0) {
    processFrame(buffer, true);
  }
  if (streamState.value !== "terminal") {
    throw new Error("Invalid tutor chat stream termination");
  }
}

/** WHAT: Carries the only browser result shapes accepted by the correlated tool route. */
export type TutorToolResult =
  | { type: "text"; text: string }
  | { type: "png"; base64: string };

/** WHAT: Returns one correlated browser tool result to the waiting tutor interaction. */
export function submitTutorToolResult(
  correlation: Pick<TutorLearnerChatRequest, "project_id" | "request_id" | "user_message_id" | "assistant_message_id">,
  callId: string,
  toolName: string,
  result: TutorToolResult,
): Promise<void> {
  return requestApiToolResult(correlation, callId, toolName, result);
}

async function requestApiToolResult(
  correlation: Pick<TutorLearnerChatRequest, "project_id" | "request_id" | "user_message_id" | "assistant_message_id">,
  callId: string,
  toolName: string,
  result: TutorToolResult,
): Promise<void> {
  await request(
    "/api/ai/chat/tool-result",
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        ...correlation,
        call_id: callId,
        tool_name: toolName,
        result,
      }),
    },
    false,
  );
}

/** WHAT: Returns the authenticated browser session. */
export function getSession(): Promise<AuthSession> {
  return request<AuthSession>("/api/auth/session", { method: "GET" }, true) as Promise<AuthSession>;
}

/** WHAT: Authenticates a user with the supplied credentials. */
export function login(username: string, password: string): Promise<AuthSession> {
  return request<AuthSession>(
    "/api/auth/login",
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ username, password }),
    },
    true,
  ) as Promise<AuthSession>;
}

/** WHAT: Ends the current cookie-authenticated session. */
export function logout(): Promise<void> {
  return request("/api/auth/logout", { method: "POST" }, false) as Promise<void>;
}

/** WHAT: Persists the authenticated user's GUI and lesson language. */
export function saveLanguage(language: Locale): Promise<{ language: Locale }> {
  return request<{ language: Locale }>(
    "/api/settings/language",
    {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ language }),
    },
    true,
  ) as Promise<{ language: Locale }>;
}

/** WHAT: Loads the authenticated user's persisted workspace splitter ratios. */
export function getLayoutPreferences(): Promise<LayoutPreferences> {
  return request<LayoutPreferences>("/api/settings/layout", { method: "GET" }, true) as Promise<LayoutPreferences>;
}

/** WHAT: Persists the authenticated user's complete workspace splitter ratios. */
export function saveLayoutPreferences(preferences: LayoutPreferences): Promise<LayoutPreferences> {
  return request<LayoutPreferences>(
    "/api/settings/layout",
    {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(preferences),
    },
    true,
  ) as Promise<LayoutPreferences>;
}

/** WHAT: Loads and persists the authenticated user's Tutor sound preference. */
export function getSoundPreferences(): Promise<SoundPreferences> {
  return request<SoundPreferences>("/api/settings/sound", { method: "GET" }, true) as Promise<SoundPreferences>;
}

export function saveSoundPreferences(sound_on: boolean): Promise<SoundPreferences> {
  return request<SoundPreferences>(
    "/api/settings/sound",
    {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ sound_on }),
    },
    true,
  ) as Promise<SoundPreferences>;
}

/** WHAT: Requests one completed Tutor message as MP3 bytes. */
export async function fetchTutorSpeech(projectId: number, messageId: string): Promise<Blob> {
  const response = await fetch(`/api/ai/chat/${projectId}/messages/${encodeURIComponent(messageId)}/speech`, {
    method: "POST",
    credentials: "include",
  });
  if (!response.ok) {
    throw new ApiError(response.status);
  }
  return response.blob();
}

/** WHAT: Lists the authenticated user's projects. */
export function listProjects(): Promise<ProjectSummary[]> {
  return request<ProjectSummary[]>("/api/projects", { method: "GET" }, true) as Promise<ProjectSummary[]>;
}

/** WHAT: Creates an authenticated project with the supplied name. */
export function createProject(name: string): Promise<ProjectDetail> {
  return request<ProjectDetail>(
    "/api/projects",
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name }),
    },
    true,
  ) as Promise<ProjectDetail>;
}

/** WHAT: Loads one authenticated project and its files. */
export function getProject(id: number): Promise<ProjectDetail> {
  return request<ProjectDetail>(`/api/projects/${id}`, { method: "GET" }, true) as Promise<ProjectDetail>;
}

/** WHAT: Renames one authenticated project. */
export function renameProject(id: number, name: string): Promise<ProjectDetail> {
  return request<ProjectDetail>(
    `/api/projects/${id}`,
    {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name }),
    },
    true,
  ) as Promise<ProjectDetail>;
}

/** WHAT: Archives one authenticated project.
 * HOW: Sends the cookie-authenticated archive command and accepts its empty 204 response.
 */
export function archiveProject(projectId: number): Promise<void> {
  return request(`/api/projects/${projectId}/archive`, { method: "POST" }, false) as Promise<void>;
}

/** WHAT: Saves one authenticated project file. */
export function saveProjectFile(id: number, path: string, content: string): Promise<ProjectFile> {
  return request<ProjectFile>(
    `/api/projects/${id}/files`,
    {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ path, content }),
    },
    true,
  ) as Promise<ProjectFile>;
}

/** WHAT: Persists the editable goals for one authenticated project. */
export function saveProjectGoals(projectId: number, goals: string): Promise<ProjectGoals> {
  return request<ProjectGoals>(
    `/api/projects/${projectId}/goals`,
    {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ goals }),
    },
    true,
  ) as Promise<ProjectGoals>;
}

/** WHAT: Lists all authenticated user-global asset metadata. */
export function listAssets(): Promise<AssetSummary[]> {
  return request<AssetSummary[]>("/api/assets", { method: "GET" }, true) as Promise<AssetSummary[]>;
}

/** WHAT: Uploads one authenticated user-global asset without choosing a multipart boundary. */
export function uploadAsset(file: File): Promise<AssetSummary> {
  return multipartRequest<AssetSummary>("/api/assets", file);
}

/** WHAT: Deletes one authenticated user-global asset. */
export function deleteAsset(assetId: string): Promise<void> {
  return request(`/api/assets/${encodeURIComponent(assetId)}`, { method: "DELETE" }, false) as Promise<void>;
}

/** WHAT: Fetches authenticated bytes for one user asset. */
export async function fetchAssetContent(assetId: string, signal?: AbortSignal): Promise<Blob> {
  const response = await fetch(`/api/assets/${encodeURIComponent(assetId)}/content`, { credentials: "include", ...(signal === undefined ? {} : { signal }) });
  if (!response.ok) throw new ApiError(response.status);
  return response.blob();
}

/** WHAT: Lists the authenticated user's safe lesson catalog and current progress. */
export function listLessons(): Promise<LessonSummary[]> {
  return request<LessonSummary[]>("/api/lessons", { method: "GET" }, true) as Promise<LessonSummary[]>;
}

/** WHAT: Loads one safe lesson detail and its stored learner checkpoints. */
export function getLesson(id: string): Promise<LessonDetail> {
  return request<LessonDetail>(`/api/lessons/${encodeURIComponent(id)}`, { method: "GET" }, true) as Promise<LessonDetail>;
}

/** WHAT: Starts a lesson or returns its existing current session. */
export function startLesson(id: string): Promise<LessonDetail> {
  return request<LessonDetail>(
    `/api/lessons/${encodeURIComponent(id)}/start`,
    { method: "POST" },
    true,
  ) as Promise<LessonDetail>;
}

/** WHAT: Permanently replaces the authenticated user's current lesson session. */
export function resetLesson(id: string): Promise<LessonDetail> {
  return request<LessonDetail>(
    `/api/lessons/${encodeURIComponent(id)}/reset`,
    { method: "POST" },
    true,
  ) as Promise<LessonDetail>;
}

/** WHAT: Lists users for the authenticated administrator. */
export function listAdminUsers(): Promise<AdminUser[]> {
  return request<AdminUser[]>("/api/admin/users", { method: "GET" }, true) as Promise<AdminUser[]>;
}

/** WHAT: Creates one administrator-managed user. */
export function createAdminUser(input: CreateAdminUserInput): Promise<AdminUser> {
  return request<AdminUser>(
    "/api/admin/users",
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input),
    },
    true,
  ) as Promise<AdminUser>;
}

/** WHAT: Updates one administrator-managed user. */
export function updateAdminUser(id: number, input: UpdateAdminUserInput): Promise<AdminUser> {
  return request<AdminUser>(
    `/api/admin/users/${id}`,
    {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input),
    },
    true,
  ) as Promise<AdminUser>;
}

/** WHAT: Deletes one administrator-managed user. */
export function deleteAdminUser(id: number): Promise<void> {
  return request(`/api/admin/users/${id}`, { method: "DELETE" }, false) as Promise<void>;
}

/** WHAT: Loads administrator-managed application settings. */
export function getAdminSettings(): Promise<AdminSettings> {
  return request<AdminSettings>("/api/admin/settings", { method: "GET" }, true) as Promise<AdminSettings>;
}

/** WHAT: Lists the live model catalog for one AI provider. */
export function getAdminAIModels(provider: string): Promise<AdminAIModel[]> {
  return request<{ models: AdminAIModel[] }>(
    `/api/admin/ai/models?provider=${encodeURIComponent(provider)}`,
    { method: "GET" },
    true,
  ).then((body) => (body as { models: AdminAIModel[] }).models);
}

export function getAdminUserDetail(id: number): Promise<AdminUserDetail> {
  return request<AdminUserDetail>(`/api/admin/users/${id}`, { method: "GET" }, true) as Promise<AdminUserDetail>;
}

export function getAdminStats(): Promise<AdminStats> {
  return request<AdminStats>("/api/admin/stats", { method: "GET" }, true) as Promise<AdminStats>;
}

/** WHAT: Saves administrator-managed application settings. */
export function saveAdminSettings(input: UpdateAdminSettingsInput): Promise<AdminSettings> {
  return request<AdminSettings>(
    "/api/admin/settings",
    {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input),
    },
    true,
  ) as Promise<AdminSettings>;
}

/** WHAT: Lists the public registry languages for the registration form. */
export function getAuthLanguages(): Promise<AvailableLanguage[]> {
  return request<AvailableLanguage[]>("/api/auth/languages", { method: "GET" }, true) as Promise<AvailableLanguage[]>;
}

/** WHAT: Registers a new account using the public registration endpoint. */
export function registerUser(input: RegisterInput): Promise<RegisterResult> {
  return request<RegisterResult>(
    "/api/auth/register",
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input),
    },
    true,
  ) as Promise<RegisterResult>;
}

/** WHAT: Approves one pending administrator-managed user. */
export function approveAdminUser(id: number): Promise<AdminUser> {
  return request<AdminUser>(
    `/api/admin/users/${id}/approve`,
    { method: "POST" },
    true,
  ) as Promise<AdminUser>;
}
