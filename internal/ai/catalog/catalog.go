// Package catalog lists the live model catalogs of the selectable AI
// providers. It fetches each provider's own catalog on demand, filters it to
// models usable over Chat Completions, caches the result in memory for ten
// minutes, and falls back to the stale list when a refresh fails.
package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"tutor-server/internal/config"
)

const (
	openCodeGoBaseURL  = "https://opencode.ai/inference/go/openai/v1"
	commandCodeBaseURL = "https://api.commandcode.ai/provider/v1"
	openCodeGoModels   = "https://opencode.ai/inference/go/openai/v1/models"
	commandCodeModels  = "https://api.commandcode.ai/provider/v1/models"
	cacheTTL           = 10 * time.Minute
	requestTimeout     = 60 * time.Second
	maximumBodyBytes   = 4 << 20
)

// Model is one selectable model with its resolved endpoint and capabilities.
type Model struct {
	ID             string
	Name           string
	BaseURL        string
	ContextLimit   int64
	OutputLimit    int64
	SupportsTools  bool
	SupportsVision bool
}

// DefaultBaseURL returns the fixed Chat Completions base URL for providerID.
func DefaultBaseURL(providerID string) string {
	switch providerID {
	case config.AIProviderOpenCodeGo:
		return openCodeGoBaseURL
	case config.AIProviderCommandCode:
		return commandCodeBaseURL
	default:
		return ""
	}
}

// ErrorKind identifies a catalog failure class.
type ErrorKind int

const (
	ErrorCancelled ErrorKind = iota
	ErrorAuthenticationRequired
	ErrorConfiguration
	ErrorUnavailable
	ErrorProtocol
	ErrorResponseTooLong
)

// Error is a secret-free catalog failure.
type Error struct {
	Kind ErrorKind
}

func (e *Error) Error() string {
	switch e.Kind {
	case ErrorCancelled:
		return "provider request cancelled"
	case ErrorAuthenticationRequired:
		return "provider authentication required"
	case ErrorConfiguration:
		return "provider configuration failed"
	case ErrorUnavailable:
		return "provider unavailable"
	case ErrorProtocol:
		return "provider protocol failed"
	case ErrorResponseTooLong:
		return "provider response is too long"
	default:
		return "provider unavailable"
	}
}

type cacheEntry struct {
	models  []Model
	fetched time.Time
}

// Service owns the in-memory model catalog cache.
type Service struct {
	client        *http.Client
	chatGptModels func() ([]string, error)
	mu            sync.Mutex
	entries       map[string]cacheEntry
}

// New builds a catalog service. The chatGptModels closure supplies the
// account-scoped ChatGPT model slugs; a nil closure makes ChatGPT listing fail
// as unavailable.
func New(client *http.Client, chatGptModels func() ([]string, error)) *Service {
	return &Service{
		client:        client,
		chatGptModels: chatGptModels,
		entries:       map[string]cacheEntry{},
	}
}

// List returns the filtered catalog for providerID, reusing the cache for ten
// minutes and falling back to a stale list when a refresh fails.
func (s *Service) List(ctx context.Context, providerID string) ([]Model, error) {
	now := time.Now()
	s.mu.Lock()
	entry, cached := s.entries[providerID]
	s.mu.Unlock()
	if cached && now.Sub(entry.fetched) < cacheTTL {
		return copyModels(entry.models), nil
	}
	models, err := s.fetch(ctx, providerID)
	if err != nil {
		if cached {
			return copyModels(entry.models), nil
		}
		return nil, err
	}
	s.mu.Lock()
	s.entries[providerID] = cacheEntry{models: models, fetched: time.Now()}
	s.mu.Unlock()
	return copyModels(models), nil
}

// SupportsVision reports the cached vision capability; unknown providers or
// models count as supported so the tool stays available.
func (s *Service) SupportsVision(providerID, model string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[providerID]
	if !ok {
		return true
	}
	for _, m := range entry.models {
		if m.ID == model {
			return m.SupportsVision
		}
	}
	return true
}

// BaseURL returns the cached per-model base URL when one was recorded.
func (s *Service) BaseURL(providerID, model string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[providerID]
	if !ok {
		return "", false
	}
	for _, m := range entry.models {
		if m.ID == model && m.BaseURL != "" {
			return m.BaseURL, true
		}
	}
	return "", false
}

func copyModels(models []Model) []Model {
	if models == nil {
		return nil
	}
	out := make([]Model, len(models))
	copy(out, models)
	return out
}

func (s *Service) fetch(ctx context.Context, providerID string) ([]Model, error) {
	switch providerID {
	case config.AIProviderChatGpt:
		return s.fetchChatGpt()
	case config.AIProviderOpenCodeGo:
		return s.fetchOpenCodeGo(ctx)
	case config.AIProviderCommandCode:
		return s.fetchCommandCode(ctx)
	default:
		return nil, &Error{Kind: ErrorProtocol}
	}
}

func (s *Service) fetchChatGpt() ([]Model, error) {
	if s.chatGptModels == nil {
		return nil, &Error{Kind: ErrorUnavailable}
	}
	ids, err := s.chatGptModels()
	if err != nil {
		return nil, err
	}
	models := make([]Model, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		models = append(models, Model{ID: id, Name: id, SupportsTools: true, SupportsVision: true})
	}
	if len(models) == 0 {
		return nil, &Error{Kind: ErrorProtocol}
	}
	return models, nil
}

type openCodeGoPayload struct {
	Data []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Type string `json:"type"`
		API  map[string]struct {
			BaseURL string `json:"base_url"`
		} `json:"api"`
		Capabilities struct {
			Tools struct {
				Supported *bool `json:"supported"`
			} `json:"tools"`
		} `json:"capabilities"`
		Modalities struct {
			Input []string `json:"input"`
		} `json:"modalities"`
		Limit struct {
			Context int64 `json:"context"`
			Output  int64 `json:"output"`
		} `json:"limit"`
	} `json:"data"`
}

func (s *Service) fetchOpenCodeGo(ctx context.Context) ([]Model, error) {
	body, err := s.get(ctx, openCodeGoModels)
	if err != nil {
		return nil, err
	}
	var payload openCodeGoPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, &Error{Kind: ErrorProtocol}
	}
	var models []Model
	for _, entry := range payload.Data {
		if entry.Type != "chat" {
			continue
		}
		api, ok := entry.API["chat-completions"]
		if !ok || api.BaseURL == "" {
			continue
		}
		if entry.Capabilities.Tools.Supported != nil && !*entry.Capabilities.Tools.Supported {
			continue
		}
		vision := false
		for _, modality := range entry.Modalities.Input {
			if strings.HasPrefix(modality, "image/") {
				vision = true
				break
			}
		}
		name := entry.Name
		if name == "" {
			name = entry.ID
		}
		models = append(models, Model{
			ID:             entry.ID,
			Name:           name,
			BaseURL:        api.BaseURL,
			ContextLimit:   entry.Limit.Context,
			OutputLimit:    entry.Limit.Output,
			SupportsTools:  true,
			SupportsVision: vision,
		})
	}
	if len(models) == 0 {
		return nil, &Error{Kind: ErrorProtocol}
	}
	return models, nil
}

type commandCodePayload struct {
	Data []struct {
		ID                 string   `json:"id"`
		Name               string   `json:"name"`
		SupportedEndpoints []string `json:"supported_endpoints"`
		ContextLength      int64    `json:"context_length"`
	} `json:"data"`
}

func (s *Service) fetchCommandCode(ctx context.Context) ([]Model, error) {
	body, err := s.get(ctx, commandCodeModels)
	if err != nil {
		return nil, err
	}
	var payload commandCodePayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, &Error{Kind: ErrorProtocol}
	}
	var models []Model
	for _, entry := range payload.Data {
		supported := false
		for _, endpoint := range entry.SupportedEndpoints {
			if endpoint == "/chat/completions" {
				supported = true
				break
			}
		}
		if !supported || entry.ID == "" {
			continue
		}
		name := entry.Name
		if name == "" {
			name = entry.ID
		}
		models = append(models, Model{
			ID:             entry.ID,
			Name:           name,
			BaseURL:        commandCodeBaseURL,
			ContextLimit:   entry.ContextLength,
			SupportsTools:  true,
			SupportsVision: true,
		})
	}
	if len(models) == 0 {
		return nil, &Error{Kind: ErrorProtocol}
	}
	return models, nil
}

func (s *Service) get(ctx context.Context, endpoint string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, &Error{Kind: ErrorUnavailable}
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, &Error{Kind: ErrorUnavailable}
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, &Error{Kind: ErrorAuthenticationRequired}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &Error{Kind: ErrorUnavailable}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maximumBodyBytes))
	if err != nil {
		return nil, &Error{Kind: ErrorUnavailable}
	}
	return bytes.TrimSpace(body), nil
}
