package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// loadJSON writes source to a temporary file and loads it through Load.
func loadJSON(t *testing.T, source string) (*Config, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return Load(path)
}

func TestValidConfig(t *testing.T) {
	config, err := loadJSON(t, `{"bind_address":"127.0.0.1:8080","database_path":"/tmp/db.sqlite3","asset_storage_path":"/tmp/assets","session_cookie_secure":false,"user_profiles":{}}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if config.BindAddress != "127.0.0.1:8080" {
		t.Errorf("BindAddress = %q, want %q", config.BindAddress, "127.0.0.1:8080")
	}
	if config.DatabasePath != "/tmp/db.sqlite3" {
		t.Errorf("DatabasePath = %q, want %q", config.DatabasePath, "/tmp/db.sqlite3")
	}
	if config.AssetStoragePath != "/tmp/assets" {
		t.Errorf("AssetStoragePath = %q, want %q", config.AssetStoragePath, "/tmp/assets")
	}
	if config.SessionCookieSecure {
		t.Error("SessionCookieSecure = true, want false")
	}
	if config.AI != nil {
		t.Error("AI = non-nil, want nil")
	}
	if len(config.UserProfiles) != 0 {
		t.Errorf("UserProfiles = %v, want empty", config.UserProfiles)
	}
}

func TestNonLoopbackBindRejected(t *testing.T) {
	_, err := loadJSON(t, `{"bind_address":"0.0.0.0:8080","database_path":"/tmp/db.sqlite3","asset_storage_path":"/tmp/assets","session_cookie_secure":false,"user_profiles":{}}`)
	if err == nil {
		t.Fatal("Load = nil, want error")
	}
	if !strings.Contains(err.Error(), "bind address is not loopback: 0.0.0.0:8080") {
		t.Errorf("error = %q, want loopback rejection", err)
	}
}

func TestUnknownFieldRejected(t *testing.T) {
	_, err := loadJSON(t, `{"bind_address":"127.0.0.1:8080","database_path":"/tmp/db.sqlite3","asset_storage_path":"/tmp/assets","session_cookie_secure":false,"user_profiles":{},"bogus":1}`)
	if err == nil {
		t.Fatal("Load = nil, want error")
	}
}

func TestEmptyAssetPathRejected(t *testing.T) {
	_, err := loadJSON(t, `{"bind_address":"127.0.0.1:8080","database_path":"/tmp/db.sqlite3","asset_storage_path":"","session_cookie_secure":false,"user_profiles":{}}`)
	if err == nil {
		t.Fatal("Load = nil, want error")
	}
	if !strings.Contains(err.Error(), "asset storage path is empty") {
		t.Errorf("error = %q, want empty asset storage path rejection", err)
	}
}

// chatGptBlockJSON is a valid ChatGPT credential block without the former
// selected_model, vision_model, analyzer_model, and daily_token_limit fields.
const chatGptBlockJSON = `{"endpoint":"https://chatgpt.com/backend-api/codex","access_token":"tok","refresh_token":"ref","expires_at":2000000000,"client_version":"0.144.0","originator":"codex_cli_rs"}`

const (
	validChatGptAI     = `{"provider":"chatgpt","model":"gpt-5","daily_token_limit":100,"chatgpt_subscription":` + chatGptBlockJSON + `}`
	validOpenCodeGoAI  = `{"provider":"opencode_go","model":"model-x","daily_token_limit":100,"api_keys":{"opencode_go":"key"}}`
	validCommandCodeAI = `{"provider":"commandcode","model":"model-y","daily_token_limit":100,"api_keys":{"commandcode":"key"}}`
)

func loadAIConfig(t *testing.T, aiJSON string) error {
	t.Helper()
	_, err := loadJSON(t, `{"bind_address":"127.0.0.1:8080","database_path":"/tmp/db.sqlite3","asset_storage_path":"/tmp/assets","session_cookie_secure":false,"ai":`+aiJSON+`,"user_profiles":{}}`)
	return err
}

func TestAIValidation(t *testing.T) {
	for _, valid := range []string{validChatGptAI, validOpenCodeGoAI, validCommandCodeAI} {
		if err := loadAIConfig(t, valid); err != nil {
			t.Fatalf("valid AI block rejected: %v\n%s", err, valid)
		}
	}
	cases := []struct {
		name string
		json string
	}{
		{"unknown provider", strings.Replace(validOpenCodeGoAI, `"provider":"opencode_go"`, `"provider":"bogus"`, 1)},
		{"empty model", strings.Replace(validOpenCodeGoAI, `"model":"model-x"`, `"model":""`, 1)},
		{"non-positive limit", strings.Replace(validOpenCodeGoAI, `"daily_token_limit":100`, `"daily_token_limit":0`, 1)},
		{"missing key for provider", `{"provider":"opencode_go","model":"model-x","daily_token_limit":100}`},
		{"missing chatgpt block", `{"provider":"chatgpt","model":"gpt-5","daily_token_limit":100}`},
		{"bad chatgpt endpoint", strings.Replace(validChatGptAI, `"endpoint":"https://chatgpt.com/backend-api/codex"`, `"endpoint":"ftp://x"`, 1)},
		{"empty chatgpt access token", strings.Replace(validChatGptAI, `"access_token":"tok"`, `"access_token":""`, 1)},
		{"wrong chatgpt client version", strings.Replace(validChatGptAI, `"client_version":"0.144.0"`, `"client_version":"0.1.0"`, 1)},
		{"chatgpt expiry zero", strings.Replace(validChatGptAI, `"expires_at":2000000000`, `"expires_at":0`, 1)},
		{"removed chatgpt fields rejected", `{"provider":"chatgpt","model":"gpt-5","daily_token_limit":100,"chatgpt_subscription":` + strings.Replace(chatGptBlockJSON, `"originator":"codex_cli_rs"`, `"originator":"codex_cli_rs","selected_model":"gpt-5"`, 1) + `}`},
		{"unknown api key provider", `{"provider":"chatgpt","model":"gpt-5","daily_token_limit":100,"api_keys":{"bogus":"key"},"chatgpt_subscription":` + chatGptBlockJSON + `}`},
		{"empty api key value", `{"provider":"opencode_go","model":"model-x","daily_token_limit":100,"api_keys":{"opencode_go":""}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := loadAIConfig(t, tc.json); err == nil {
				t.Fatal("Load = nil, want error")
			}
		})
	}
}

func TestOldTopLevelChatGptSubscriptionRejected(t *testing.T) {
	_, err := loadJSON(t, `{"bind_address":"127.0.0.1:8080","database_path":"/tmp/db.sqlite3","asset_storage_path":"/tmp/assets","session_cookie_secure":false,"chatgpt_subscription":`+chatGptBlockJSON+`,"user_profiles":{}}`)
	if err == nil {
		t.Fatal("Load = nil, want rejection of the old top-level chatgpt_subscription")
	}
}
