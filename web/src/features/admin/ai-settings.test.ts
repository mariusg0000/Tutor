// WHAT: Covers the pure administrator AI-provider settings draft, save payload, and label derivations.
// HOW: Exercises the helpers with in-memory saved blocks; no DOM or network is involved.
import { describe, expect, it } from "vitest";
import { aiSettingsDirty, aiUpdateFromDraft, draftFromAISettings, modelOptionLabel, shouldSendAISettings } from "./ai-settings";
import type { AdminAIModel, AdminAIProviderSettings } from "../../api";

const savedChatGpt: AdminAIProviderSettings = {
  provider: "chatgpt",
  model: "gpt-5",
  daily_token_limit: 50000,
  api_keys_configured: { opencode_go: false, commandcode: false },
  chatgpt: { endpoint: "https://example.test", authenticated: true, client_version: "1.0", originator: "codex" },
};

describe("draftFromAISettings", () => {
  it("maps the saved ChatGPT block and never copies keys", () => {
    expect(draftFromAISettings(savedChatGpt)).toEqual({
      provider: "chatgpt",
      model: "gpt-5",
      dailyTokenLimit: "50000",
      openCodeKey: "",
      commandCodeKey: "",
    });
  });

  it("returns empty fields for a null block", () => {
    expect(draftFromAISettings(null)).toEqual({
      provider: "",
      model: "",
      dailyTokenLimit: "",
      openCodeKey: "",
      commandCodeKey: "",
    });
  });
});

describe("aiUpdateFromDraft", () => {
  it("omits api_keys when both key fields are blank", () => {
    const update = aiUpdateFromDraft({ provider: "opencode_go", model: "kimi", dailyTokenLimit: "1200", openCodeKey: "", commandCodeKey: "" });
    expect(update).toEqual({ provider: "opencode_go", model: "kimi", daily_token_limit: 1200 });
    expect("api_keys" in update).toBe(false);
  });

  it("includes only the typed key", () => {
    const update = aiUpdateFromDraft({ provider: "commandcode", model: "cc", dailyTokenLimit: "0", openCodeKey: "", commandCodeKey: "secret" });
    expect(update).toEqual({ provider: "commandcode", model: "cc", daily_token_limit: 0, api_keys: { commandcode: "secret" } });
    expect(update.api_keys).not.toHaveProperty("opencode_go");
  });
});

describe("aiSettingsDirty", () => {
  const base = draftFromAISettings(savedChatGpt);

  it("is false for unchanged fields", () => {
    expect(aiSettingsDirty(base, savedChatGpt)).toBe(false);
  });

  it("is true for a changed provider", () => {
    expect(aiSettingsDirty({ ...base, provider: "opencode_go" }, savedChatGpt)).toBe(true);
  });

  it("is true for a changed model", () => {
    expect(aiSettingsDirty({ ...base, model: "gpt-5-mini" }, savedChatGpt)).toBe(true);
  });

  it("is true for a changed limit", () => {
    expect(aiSettingsDirty({ ...base, dailyTokenLimit: "1" }, savedChatGpt)).toBe(true);
  });

  it("is true for a typed key", () => {
    expect(aiSettingsDirty({ ...base, commandCodeKey: "secret" }, savedChatGpt)).toBe(true);
  });
});

describe("shouldSendAISettings", () => {
  const emptyDraft = draftFromAISettings(null);
  const openCodeDraft = { ...emptyDraft, provider: "opencode_go", model: "kimi", dailyTokenLimit: "1200", openCodeKey: "secret" };

  it("is false for an untouched default draft without a saved block", () => {
    expect(shouldSendAISettings({ ...emptyDraft, provider: "chatgpt" }, null)).toBe(false);
  });

  it("is false for a ChatGPT selection without a saved block", () => {
    expect(shouldSendAISettings({ ...emptyDraft, provider: "chatgpt", model: "gpt-5", dailyTokenLimit: "100" }, null)).toBe(false);
  });

  it("is true for a complete OpenCode Go block", () => {
    expect(shouldSendAISettings(openCodeDraft, null)).toBe(true);
  });

  it("is false for CommandCode without a key", () => {
    expect(shouldSendAISettings({ ...openCodeDraft, provider: "commandcode", openCodeKey: "" }, null)).toBe(false);
  });

  it("is false for an empty model or a zero limit", () => {
    expect(shouldSendAISettings({ ...openCodeDraft, model: "  " }, null)).toBe(false);
    expect(shouldSendAISettings({ ...openCodeDraft, dailyTokenLimit: "0" }, null)).toBe(false);
  });

  it("is true for an existing saved block", () => {
    expect(shouldSendAISettings(draftFromAISettings(savedChatGpt), savedChatGpt)).toBe(true);
  });
});

describe("modelOptionLabel", () => {
  const model: AdminAIModel = { id: "gpt-5", name: "gpt-5", context_limit: 1, output_limit: 1, supports_tools: true, supports_vision: false };

  it("uses the name alone when it equals the id", () => {
    expect(modelOptionLabel(model)).toBe("gpt-5");
  });

  it("appends the id when the name differs", () => {
    expect(modelOptionLabel({ ...model, name: "GPT-5" })).toBe("GPT-5 (gpt-5)");
  });

  it("adds the vision suffix", () => {
    expect(modelOptionLabel({ ...model, name: "GPT-5", supports_vision: true })).toBe("GPT-5 (gpt-5) · vision");
  });
});
