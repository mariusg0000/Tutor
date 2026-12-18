// Package config loads, validates, and atomically persists the server JSON
// configuration. Credentials
// stay optional, unsafe credential endpoints are rejected, and files are
// replaced only after a fully synced private temporary file is ready.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"

	"tutor-server/internal/users"
)

// Config is the validated server configuration.
type Config struct {
	BindAddress         string    `json:"bind_address"`
	DatabasePath        string    `json:"database_path"`
	AssetStoragePath    string    `json:"asset_storage_path"`
	SessionCookieSecure bool      `json:"session_cookie_secure"`
	RegistrationMode    string    `json:"registration_mode"`
	AI                  *AIConfig `json:"ai"`
	TTSQuotaProject     string    `json:"tts_quota_project"`
	// Deprecated: profiles are stored and read from SQLite at runtime.
	UserProfiles map[string]users.UserProfile `json:"user_profiles"`
}

// AI provider identifiers accepted in the ai.provider field.
const (
	AIProviderChatGpt     = "chatgpt"
	AIProviderOpenCodeGo  = "opencode_go"
	AIProviderCommandCode = "commandcode"
)

// AIConfig selects the single active AI provider and holds its credentials.
type AIConfig struct {
	Provider            string                     `json:"provider"`
	Model               string                     `json:"model"`
	DailyTokenLimit     int64                      `json:"daily_token_limit"`
	APIKeys             map[string]string          `json:"api_keys"`
	ChatGptSubscription *ChatGptSubscriptionConfig `json:"chatgpt_subscription"`
}

// DefaultPath returns the configuration path relative to the server binary.
func DefaultPath() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		resolved = executable
	}
	dir := filepath.Dir(resolved)
	return filepath.Join(dir, "..", "config", "tutor.json"), nil
}

const (
	RegistrationOpen     = "open"
	RegistrationApproval = "approval"
	RegistrationClosed   = "closed"
)

// ChatGptSubscriptionConfig holds the optional ChatGPT Subscription provider
// credentials and protocol metadata.
type ChatGptSubscriptionConfig struct {
	Endpoint      string  `json:"endpoint"`
	AccessToken   string  `json:"access_token"`
	RefreshToken  string  `json:"refresh_token"`
	IdToken       *string `json:"id_token"`
	AccountId     *string `json:"account_id"`
	ExpiresAt     int64   `json:"expires_at"`
	ClientVersion string  `json:"client_version"`
	Originator    string  `json:"originator"`
}

// Load reads, parses, and validates the configuration at path.
func Load(path string) (*Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	var config Config
	if err := decoder.Decode(&config); err != nil {
		return nil, err
	}
	if err := config.Validate(); err != nil {
		return nil, err
	}
	return &config, nil
}

// Validate checks the configuration invariants in a fixed order.
func (c *Config) Validate() error {
	if c.RegistrationMode == "" {
		c.RegistrationMode = RegistrationClosed
	}
	if c.RegistrationMode != RegistrationOpen && c.RegistrationMode != RegistrationApproval && c.RegistrationMode != RegistrationClosed {
		return fmt.Errorf("invalid registration mode: %s", c.RegistrationMode)
	}
	host, _, err := net.SplitHostPort(c.BindAddress)
	if err != nil || !isLoopbackIP(host) {
		return fmt.Errorf("bind address is not loopback: %s", c.BindAddress)
	}
	if c.DatabasePath == "" {
		return errors.New("database path is empty")
	}
	if c.AssetStoragePath == "" {
		return errors.New("asset storage path is empty")
	}
	if c.AI != nil {
		if err := c.AI.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// Validate checks the active AI provider configuration invariants.
func (a *AIConfig) Validate() error {
	switch a.Provider {
	case AIProviderChatGpt, AIProviderOpenCodeGo, AIProviderCommandCode:
	default:
		return fmt.Errorf("invalid AI provider: %s", a.Provider)
	}
	if a.Model == "" {
		return errors.New("AI model is empty")
	}
	if a.DailyTokenLimit <= 0 {
		return errors.New("AI daily token limit is invalid")
	}
	for provider, key := range a.APIKeys {
		if provider != AIProviderOpenCodeGo && provider != AIProviderCommandCode {
			return fmt.Errorf("invalid AI API key provider: %s", provider)
		}
		if key == "" {
			return errors.New("AI API key is empty")
		}
	}
	if a.ChatGptSubscription != nil {
		if err := a.ChatGptSubscription.validate(); err != nil {
			return err
		}
	}
	if a.Provider == AIProviderChatGpt && a.ChatGptSubscription == nil {
		return errors.New("ChatGPT configuration is required")
	}
	if a.Provider == AIProviderOpenCodeGo || a.Provider == AIProviderCommandCode {
		if a.APIKeys[a.Provider] == "" {
			return errors.New("AI API key is required")
		}
	}
	return nil
}

// Validate checks the ChatGPT subscription configuration invariants.
func (c *ChatGptSubscriptionConfig) Validate() error {
	return c.validate()
}

func (c *ChatGptSubscriptionConfig) validate() error {
	if c.Endpoint == "" {
		return errors.New("ChatGPT configuration contains an empty value")
	}
	endpoint, err := url.Parse(c.Endpoint)
	if err != nil {
		return errors.New("ChatGPT endpoint is invalid")
	}
	https := endpoint.Scheme == "https"
	loopbackHTTP := endpoint.Scheme == "http" && isLoopbackHost(endpoint.Hostname())
	if !https && !loopbackHTTP {
		return errors.New("ChatGPT endpoint is invalid")
	}
	for _, value := range []string{c.AccessToken, c.RefreshToken} {
		if value == "" {
			return errors.New("ChatGPT configuration contains an empty value")
		}
	}
	if (c.IdToken != nil && *c.IdToken == "") ||
		(c.AccountId != nil && *c.AccountId == "") {
		return errors.New("ChatGPT configuration contains an empty value")
	}
	if c.ExpiresAt <= 0 {
		return errors.New("ChatGPT expiry is invalid")
	}
	if c.ClientVersion != "0.144.0" || c.Originator != "codex_cli_rs" {
		return errors.New("ChatGPT metadata is invalid")
	}
	return nil
}

func isLoopbackHost(host string) bool {
	return host == "localhost" || isLoopbackIP(host)
}

func isLoopbackIP(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// WriteAtomic persists the configuration to path via a private temporary file
// in the same directory that is fsynced and renamed over the destination.
func (c *Config) WriteAtomic(path string) error {
	body, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".tutor-config-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0o600); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(body); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, path)
}
