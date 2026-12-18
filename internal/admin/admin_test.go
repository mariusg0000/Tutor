package admin

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tutor-server/internal/ai/catalog"
	ai "tutor-server/internal/ai/providers"
	"tutor-server/internal/auth"
	"tutor-server/internal/config"
	"tutor-server/internal/persistence"
	"tutor-server/internal/state"
	"tutor-server/internal/usage"
)

const testSessionToken = "test-session-token"

// sentinelProvider is an inert runtime provider used to observe swaps.
type sentinelProvider struct{}

func (sentinelProvider) Model() string          { return "sentinel" }
func (sentinelProvider) DailyTokenLimit() int64 { return 0 }
func (sentinelProvider) SupportsVision() bool   { return false }
func (sentinelProvider) ToolDefinitions() []ai.ProviderToolDefinition {
	return nil
}
func (sentinelProvider) StreamInteraction(string, string, string, []ai.ProviderInput, func(ai.ProviderStreamEvent) error) (ai.ProviderCompletion, error) {
	return ai.ProviderCompletion{}, nil
}
func (sentinelProvider) AnalyzeVision(string, string) (ai.ProviderVisionCompletion, error) {
	return ai.ProviderVisionCompletion{}, nil
}
func (sentinelProvider) AnalyzeLesson(string) (ai.ProviderVisionCompletion, error) {
	return ai.ProviderVisionCompletion{}, nil
}

func chatGptAIConfig() *config.AIConfig {
	return &config.AIConfig{
		Provider:        config.AIProviderChatGpt,
		Model:           "old-model",
		DailyTokenLimit: 100,
		APIKeys: map[string]string{
			config.AIProviderOpenCodeGo:  "opencode-secret",
			config.AIProviderCommandCode: "command-secret",
		},
		ChatGptSubscription: &config.ChatGptSubscriptionConfig{
			Endpoint:      "http://127.0.0.1:9999/codex",
			AccessToken:   "access-secret",
			RefreshToken:  "refresh-secret",
			ExpiresAt:     time.Now().Add(time.Hour).Unix(),
			ClientVersion: "0.144.0",
			Originator:    "codex_cli_rs",
		},
	}
}

// adminTestState assembles an authenticated administrator state with an
// in-memory-backed SQLite database initialized from the repository schema.
func adminTestState(t *testing.T, aiConfig *config.AIConfig, initialConfig []byte) (*state.AppState, string) {
	t.Helper()
	dir := t.TempDir()
	db, err := persistence.Connect(filepath.Join(dir, "test.sqlite3"))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	schema, err := os.ReadFile("../../server/schema.sql")
	if err != nil {
		t.Fatalf("read schema: %v", err)
	}
	if _, err := db.Exec(string(schema)); err != nil {
		t.Fatalf("apply schema: %v", err)
	}
	if _, err := db.Exec("INSERT INTO users (id, username, password_hash, role, disabled, approved) VALUES (1, 'admin', 'x', 'admin', 0, 1)"); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := db.Exec("INSERT INTO user_profiles (user_id, language, age, sex, avatar) VALUES (1, 'en', 30, 'male', 'boy01')"); err != nil {
		t.Fatalf("insert profile: %v", err)
	}
	digest := sha256.Sum256([]byte(testSessionToken))
	now := time.Now().Unix()
	if _, err := db.Exec("INSERT INTO sessions (user_id, token_hash, expires_at, created_at) VALUES (1, ?, ?, ?)", digest[:], now+3600, now); err != nil {
		t.Fatalf("insert session: %v", err)
	}
	configPath := filepath.Join(dir, "tutor.json")
	if initialConfig != nil {
		if err := os.WriteFile(configPath, initialConfig, 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}
	}
	cfg := &config.Config{
		BindAddress:      "127.0.0.1:8080",
		DatabasePath:     filepath.Join(dir, "tutor.sqlite3"),
		AssetStoragePath: filepath.Join(dir, "assets"),
		RegistrationMode: config.RegistrationClosed,
		AI:               aiConfig,
	}
	return &state.AppState{
		DB:         db,
		Cfg:        cfg,
		AI:         usage.New(sentinelProvider{}),
		Catalog:    catalog.New(nil, nil),
		ConfigPath: configPath,
	}, configPath
}

func adminRequest(method, target, body string) *http.Request {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: testSessionToken})
	return req
}

func decodeError(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %q: %v", recorder.Body.String(), err)
	}
	return body["error"]
}

func TestSafeReportsAISettingsWithoutSecrets(t *testing.T) {
	t.Run("chatgpt", func(t *testing.T) {
		st := &state.AppState{Cfg: &config.Config{AI: chatGptAIConfig()}}
		data, err := json.Marshal(safe(st))
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		var decoded struct {
			AI struct {
				Provider        string `json:"provider"`
				Model           string `json:"model"`
				DailyTokenLimit int64  `json:"daily_token_limit"`
				APIKeys         struct {
					OpenCodeGo  bool `json:"opencode_go"`
					CommandCode bool `json:"commandcode"`
				} `json:"api_keys_configured"`
				ChatGpt *struct {
					Endpoint      string `json:"endpoint"`
					Authenticated bool   `json:"authenticated"`
					ClientVersion string `json:"client_version"`
					Originator    string `json:"originator"`
				} `json:"chatgpt"`
			} `json:"ai"`
		}
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if decoded.AI.Provider != config.AIProviderChatGpt || decoded.AI.Model != "old-model" || decoded.AI.DailyTokenLimit != 100 {
			t.Fatalf("ai settings = %+v", decoded.AI)
		}
		if !decoded.AI.APIKeys.OpenCodeGo || !decoded.AI.APIKeys.CommandCode {
			t.Fatalf("api_keys_configured = %+v", decoded.AI.APIKeys)
		}
		if decoded.AI.ChatGpt == nil || decoded.AI.ChatGpt.Endpoint != "http://127.0.0.1:9999/codex" || !decoded.AI.ChatGpt.Authenticated || decoded.AI.ChatGpt.ClientVersion != "0.144.0" || decoded.AI.ChatGpt.Originator != "codex_cli_rs" {
			t.Fatalf("chatgpt settings = %+v", decoded.AI.ChatGpt)
		}
		for _, secret := range []string{"opencode-secret", "command-secret", "access-secret", "refresh-secret"} {
			if bytes.Contains(data, []byte(secret)) {
				t.Fatalf("safe settings leaked %q: %s", secret, data)
			}
		}
	})

	t.Run("opencode_go", func(t *testing.T) {
		st := &state.AppState{Cfg: &config.Config{AI: &config.AIConfig{
			Provider:        config.AIProviderOpenCodeGo,
			Model:           "model-x",
			DailyTokenLimit: 50,
			APIKeys:         map[string]string{config.AIProviderOpenCodeGo: "opencode-secret"},
		}}}
		data, err := json.Marshal(safe(st))
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		var decoded struct {
			AI struct {
				Provider        string `json:"provider"`
				Model           string `json:"model"`
				DailyTokenLimit int64  `json:"daily_token_limit"`
				APIKeys         struct {
					OpenCodeGo  bool `json:"opencode_go"`
					CommandCode bool `json:"commandcode"`
				} `json:"api_keys_configured"`
				ChatGpt *json.RawMessage `json:"chatgpt"`
			} `json:"ai"`
		}
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if decoded.AI.Provider != config.AIProviderOpenCodeGo || decoded.AI.Model != "model-x" || decoded.AI.DailyTokenLimit != 50 {
			t.Fatalf("ai settings = %+v", decoded.AI)
		}
		if !decoded.AI.APIKeys.OpenCodeGo || decoded.AI.APIKeys.CommandCode {
			t.Fatalf("api_keys_configured = %+v", decoded.AI.APIKeys)
		}
		if decoded.AI.ChatGpt != nil {
			t.Fatalf("chatgpt = %s, want null", *decoded.AI.ChatGpt)
		}
		if bytes.Contains(data, []byte("opencode-secret")) {
			t.Fatalf("safe settings leaked the API key: %s", data)
		}
	})
}

func TestPutSettingsPersistsAndSwapsProvider(t *testing.T) {
	st, configPath := adminTestState(t, chatGptAIConfig(), nil)
	recorder := httptest.NewRecorder()
	putSettings(st, recorder, adminRequest(http.MethodPut, "/api/admin/settings", `{"ai":{"model":"new-model","daily_token_limit":200}}`))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read written config: %v", err)
	}
	var written struct {
		AI struct {
			Model           string `json:"model"`
			DailyTokenLimit int64  `json:"daily_token_limit"`
		} `json:"ai"`
	}
	if err := json.Unmarshal(data, &written); err != nil {
		t.Fatalf("decode written config: %v", err)
	}
	if written.AI.Model != "new-model" || written.AI.DailyTokenLimit != 200 {
		t.Fatalf("written ai = %+v", written.AI)
	}
	if st.Cfg.AI == nil || st.Cfg.AI.Model != "new-model" || st.Cfg.AI.DailyTokenLimit != 200 {
		t.Fatalf("in-memory ai = %+v", st.Cfg.AI)
	}
	if _, ok := st.AI.Provider().(*ai.ChatGptProvider); !ok {
		t.Fatalf("provider = %T, want the newly built ChatGPT provider", st.AI.Provider())
	}
}

func TestPutSettingsRejectsInvalidUpdates(t *testing.T) {
	cases := []struct {
		name     string
		aiConfig func() *config.AIConfig
		body     string
	}{
		{"unknown provider", chatGptAIConfig, `{"ai":{"provider":"bogus"}}`},
		{"empty model", chatGptAIConfig, `{"ai":{"model":""}}`},
		{"non-positive limit", chatGptAIConfig, `{"ai":{"daily_token_limit":0}}`},
		{"missing opencode key", func() *config.AIConfig {
			c := chatGptAIConfig()
			c.APIKeys = nil
			return c
		}, `{"ai":{"provider":"opencode_go","model":"model-x","daily_token_limit":10}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			initial := []byte("initial-config")
			st, configPath := adminTestState(t, tc.aiConfig(), initial)
			recorder := httptest.NewRecorder()
			putSettings(st, recorder, adminRequest(http.MethodPut, "/api/admin/settings", tc.body))
			if recorder.Code != http.StatusBadRequest || decodeError(t, recorder) != "invalid_settings" {
				t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
			}
			after, err := os.ReadFile(configPath)
			if err != nil {
				t.Fatalf("read config: %v", err)
			}
			if !bytes.Equal(after, initial) {
				t.Fatalf("config changed: %q", after)
			}
			if _, ok := st.AI.Provider().(sentinelProvider); !ok {
				t.Fatalf("provider = %T, want the sentinel provider", st.AI.Provider())
			}
		})
	}
}

func TestListAIModelsRejectsUnknownProvider(t *testing.T) {
	st, _ := adminTestState(t, chatGptAIConfig(), nil)
	recorder := httptest.NewRecorder()
	listAIModels(st, recorder, adminRequest(http.MethodGet, "/api/admin/ai/models?provider=bogus", ""))
	if recorder.Code != http.StatusBadRequest || decodeError(t, recorder) != "invalid_settings" {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestListAIModelsChatGptNeedsActiveProvider(t *testing.T) {
	st, _ := adminTestState(t, chatGptAIConfig(), nil)
	recorder := httptest.NewRecorder()
	listAIModels(st, recorder, adminRequest(http.MethodGet, "/api/admin/ai/models?provider=chatgpt", ""))
	if recorder.Code != http.StatusBadGateway || decodeError(t, recorder) != "provider_unavailable" {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}
