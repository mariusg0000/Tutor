// WHAT: Derives the administrator AI-provider settings draft, its save payload, and its dirty state.
// HOW: Keeps write-only API keys out of the loaded saved block so they never leave the typing session; the saved model and limit stay comparable through a string draft.
import type { AdminAIProviderSettings, AdminAIModel, UpdateAdminSettingsInput } from "../../api";

export type AISettingsDraft = {
  provider: string;
  model: string;
  dailyTokenLimit: string;
  openCodeKey: string;
  commandCodeKey: string;
};

export function draftFromAISettings(ai: AdminAIProviderSettings | null): AISettingsDraft {
  if (ai === null) {
    return { provider: "", model: "", dailyTokenLimit: "", openCodeKey: "", commandCodeKey: "" };
  }
  return { provider: ai.provider, model: ai.model, dailyTokenLimit: String(ai.daily_token_limit), openCodeKey: "", commandCodeKey: "" };
}

export function aiUpdateFromDraft(draft: AISettingsDraft): NonNullable<UpdateAdminSettingsInput["ai"]> {
  const apiKeys: { opencode_go?: string; commandcode?: string } = {};
  if (draft.openCodeKey !== "") apiKeys.opencode_go = draft.openCodeKey;
  if (draft.commandCodeKey !== "") apiKeys.commandcode = draft.commandCodeKey;
  return {
    provider: draft.provider,
    model: draft.model,
    daily_token_limit: Number(draft.dailyTokenLimit),
    ...(draft.openCodeKey === "" && draft.commandCodeKey === "" ? {} : { api_keys: apiKeys }),
  };
}

export function aiSettingsDirty(draft: AISettingsDraft, ai: AdminAIProviderSettings): boolean {
  return draft.provider !== ai.provider
    || draft.model.trim() !== ai.model
    || Number(draft.dailyTokenLimit) !== ai.daily_token_limit
    || draft.openCodeKey !== ""
    || draft.commandCodeKey !== "";
}

export function shouldSendAISettings(draft: AISettingsDraft, ai: AdminAIProviderSettings | null): boolean {
  if (ai !== null) return true;
  if (draft.provider !== "opencode_go" && draft.provider !== "commandcode") return false;
  if (draft.model.trim() === "") return false;
  const limit = Number(draft.dailyTokenLimit);
  if (!Number.isInteger(limit) || limit <= 0) return false;
  return (draft.provider === "opencode_go" ? draft.openCodeKey : draft.commandCodeKey) !== "";
}

export function modelOptionLabel(model: AdminAIModel): string {
  const base = model.name === model.id ? model.name : `${model.name} (${model.id})`;
  return model.supports_vision ? `${base} · vision` : base;
}
