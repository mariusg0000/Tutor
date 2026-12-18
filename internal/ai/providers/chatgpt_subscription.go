// Package providers implements the ChatGPT Subscription provider: headless
// OAuth PKCE, secure refresh persistence, model discovery, Responses-protocol
// lowering, retries, SSE parsing, and the CLI authenticate flow. It is the sole
// owner of provider traffic and credentials.
package providers

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"tutor-server/internal/config"
)

const (
	CLIENT_ID                = "app_EMoamEEZ73f0CkXaXp7hrann"
	CLIENT_VERSION           = "0.144.0"
	ORIGINATOR               = "codex_cli_rs"
	REDIRECT_URI             = "http://localhost:1455/auth/callback"
	AUTHORIZATION_ENDPOINT   = "https://auth.openai.com/oauth/authorize"
	TOKEN_ENDPOINT           = "https://auth.openai.com/oauth/token"
	PRODUCTION_ENDPOINT      = "https://chatgpt.com/backend-api/codex"
	CALLBACK_ADDRESS         = "127.0.0.1:1455"
	CALLBACK_TIMEOUT_SECONDS = 300
)

// ChatGptProvider owns the authenticated ChatGPT Subscription credentials and
// the Responses-protocol traffic.
type ChatGptProvider struct {
	mu          sync.RWMutex
	AI          config.AIConfig
	ConfigPath  string
	ToLLMPath   string
	FromLLMPath string
	RefreshMu   sync.Mutex
	Client      *http.Client
}

// New builds a provider from a validated configuration, deriving the debug
// file paths from the database directory.
func New(cfg *config.Config, configPath string) (*ChatGptProvider, error) {
	if err := cfg.Validate(); err != nil {
		return nil, &ProviderError{Kind: ProviderConfiguration}
	}
	if cfg.AI == nil || cfg.AI.Provider != config.AIProviderChatGpt || cfg.AI.ChatGptSubscription == nil {
		return nil, &ProviderError{Kind: ProviderAuthenticationRequired}
	}
	debugDir := filepath.Dir(cfg.DatabasePath)
	if debugDir == "" {
		debugDir = "."
	}
	client := &http.Client{
		Transport: &http.Transport{
			DialContext: (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		},
	}
	return &ChatGptProvider{
		AI:          *cfg.AI,
		ConfigPath:  configPath,
		ToLLMPath:   filepath.Join(debugDir, "to_llm.json"),
		FromLLMPath: filepath.Join(debugDir, "from_llm.json"),
		Client:      client,
	}, nil
}

func (p *ChatGptProvider) snapshot() config.ChatGptSubscriptionConfig {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.AI.ChatGptSubscription == nil {
		return config.ChatGptSubscriptionConfig{}
	}
	return *p.AI.ChatGptSubscription
}

// Model returns the selected primary model.
func (p *ChatGptProvider) Model() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.AI.Model
}

// DailyTokenLimit returns the configured daily token limit.
func (p *ChatGptProvider) DailyTokenLimit() int64 {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.AI.DailyTokenLimit
}

// SupportsVision reports that the ChatGPT Responses path accepts image input.
func (p *ChatGptProvider) SupportsVision() bool { return true }

// EnsureFresh refreshes the access token when it is near expiry, persisting the
// merged credentials atomically.
func (p *ChatGptProvider) EnsureFresh() error {
	p.RefreshMu.Lock()
	defer p.RefreshMu.Unlock()
	current := p.snapshot()
	if err := current.Validate(); err != nil {
		return &ProviderError{Kind: ProviderConfiguration}
	}
	now := time.Now().Unix()
	if current.ExpiresAt > now+30 {
		return nil
	}
	if current.RefreshToken == "" {
		return &ProviderError{Kind: ProviderAuthenticationRequired}
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", current.RefreshToken)
	form.Set("client_id", CLIENT_ID)
	req, err := http.NewRequest(http.MethodPost, TOKEN_ENDPOINT, strings.NewReader(form.Encode()))
	if err != nil {
		return &ProviderError{Kind: ProviderAuthenticationRequired}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	resp, err := p.Client.Do(req.WithContext(ctx))
	if err != nil {
		return &ProviderError{Kind: ProviderAuthenticationRequired}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &ProviderError{Kind: ProviderAuthenticationRequired}
	}
	var replacement refreshTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&replacement); err != nil {
		return &ProviderError{Kind: ProviderAuthenticationRequired}
	}
	if replacement.AccessToken == "" || replacement.ExpiresIn <= 0 {
		return &ProviderError{Kind: ProviderAuthenticationRequired}
	}
	updated := mergeRefresh(current, replacement, now)
	if updated == nil {
		return &ProviderError{Kind: ProviderAuthenticationRequired}
	}
	complete, err := config.Load(p.ConfigPath)
	if err != nil {
		return &ProviderError{Kind: ProviderConfiguration}
	}
	if complete.AI == nil {
		return &ProviderError{Kind: ProviderConfiguration}
	}
	complete.AI.ChatGptSubscription = updated
	if err := complete.WriteAtomic(p.ConfigPath); err != nil {
		return &ProviderError{Kind: ProviderConfiguration}
	}
	p.mu.Lock()
	p.AI.ChatGptSubscription = updated
	p.mu.Unlock()
	return nil
}

// refreshTokenResponse is the token-endpoint refresh response.
type refreshTokenResponse struct {
	AccessToken  string  `json:"access_token"`
	RefreshToken string  `json:"refresh_token"`
	ExpiresIn    int64   `json:"expires_in"`
	IdToken      *string `json:"id_token"`
	AccountId    *string `json:"account_id"`
}

// mergeRefresh merges a refresh response into the current credentials, keeping
// omitted optional fields from the current value.
func mergeRefresh(current config.ChatGptSubscriptionConfig, replacement refreshTokenResponse, now int64) *config.ChatGptSubscriptionConfig {
	expiresAt := now + replacement.ExpiresIn
	if expiresAt <= 0 {
		return nil
	}
	updated := current
	updated.AccessToken = replacement.AccessToken
	if replacement.RefreshToken != "" {
		updated.RefreshToken = replacement.RefreshToken
	}
	if replacement.IdToken != nil && *replacement.IdToken != "" {
		updated.IdToken = replacement.IdToken
	}
	if replacement.AccountId != nil && *replacement.AccountId != "" {
		updated.AccountId = replacement.AccountId
	}
	updated.ExpiresAt = expiresAt
	updated.ClientVersion = CLIENT_VERSION
	updated.Originator = ORIGINATOR
	return &updated
}

// DiscoverModels lists the live non-empty model slugs in server order.
func (p *ChatGptProvider) DiscoverModels() ([]string, error) {
	if err := p.EnsureFresh(); err != nil {
		return nil, err
	}
	config := p.snapshot()
	endpoint := strings.TrimRight(config.Endpoint, "/") + "/models?client_version=" + CLIENT_VERSION
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, &ProviderError{Kind: ProviderUnavailable}
	}
	req.Header = p.ProviderHeaders()
	req.Header.Set("Accept", "application/json")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	resp, err := p.Client.Do(req.WithContext(ctx))
	if err != nil {
		return nil, &ProviderError{Kind: ProviderUnavailable}
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, &ProviderError{Kind: ProviderAuthenticationRequired}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &ProviderError{Kind: ProviderUnavailable}
	}
	var parsed struct {
		Models []struct {
			Slug string `json:"slug"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, &ProviderError{Kind: ProviderProtocol}
	}
	var slugs []string
	for _, m := range parsed.Models {
		if m.Slug != "" {
			slugs = append(slugs, m.Slug)
		}
	}
	if len(slugs) == 0 {
		return nil, &ProviderError{Kind: ProviderProtocol}
	}
	return slugs, nil
}

// ProviderHeaders returns the fixed provider request headers.
func (p *ChatGptProvider) ProviderHeaders() http.Header {
	config := p.snapshot()
	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+config.AccessToken)
	headers.Set("Originator", ORIGINATOR)
	headers.Set("User-Agent", "codex_cli_rs/0.144.0")
	headers.Set("OpenAI-Beta", "responses=experimental")
	if config.AccountId != nil {
		headers.Set("ChatGPT-Account-Id", *config.AccountId)
	}
	return headers
}

// ToolDefinitions returns the fixed Tutor browser-tool inventory.
func (p *ChatGptProvider) ToolDefinitions() []ProviderToolDefinition {
	return TutorToolDefinitions(true)
}

// BuildInteractionRequestJSON builds the logical interaction request map.
func BuildInteractionRequestJSON(model, instructions string, inputs []ProviderInput, tools []ProviderToolDefinition) map[string]any {
	request := map[string]any{}
	if len(tools) > 0 {
		lowered := make([]any, 0, len(tools))
		for _, t := range tools {
			lowered = append(lowered, lowerStandardTool(t))
		}
		request["tools"] = lowered
	}
	request["instructions"] = instructions
	request["input"] = lowerInputs(inputs)
	if len(tools) > 0 {
		request["tool_choice"] = "auto"
	}
	request["model"] = model
	request["store"] = false
	request["stream"] = true
	request["include"] = []string{"reasoning.encrypted_content"}
	request["text"] = map[string]string{"verbosity": "low"}
	request["parallel_tool_calls"] = false
	return request
}

// BuildVisionRequestJSON builds the no-tool multimodal vision request map.
func BuildVisionRequestJSON(model, analysisRequest, pngBase64 string) map[string]any {
	image := "data:image/png;base64," + pngBase64
	message := map[string]any{
		"role": "user",
		"content": []any{
			map[string]any{"type": "input_text", "text": analysisRequest},
			map[string]any{"type": "input_image", "image_url": image},
		},
	}
	return map[string]any{
		"model":               model,
		"input":               []any{message},
		"instructions":        VISION_INSTRUCTIONS,
		"store":               false,
		"stream":              true,
		"include":             []string{"reasoning.encrypted_content"},
		"text":                map[string]string{"verbosity": "low"},
		"parallel_tool_calls": false,
	}
}

// BuildCollectedTextRequestJSON builds the no-tool text-only request map.
func BuildCollectedTextRequestJSON(model, systemInstruction, content string) map[string]any {
	message := map[string]any{
		"role": "user",
		"content": []any{
			map[string]any{"type": "input_text", "text": content},
		},
	}
	return map[string]any{
		"model":               model,
		"input":               []any{message},
		"instructions":        systemInstruction,
		"store":               false,
		"stream":              true,
		"include":             []string{"reasoning.encrypted_content"},
		"text":                map[string]string{"verbosity": "low"},
		"parallel_tool_calls": false,
	}
}

func lowerStandardTool(t ProviderToolDefinition) map[string]any {
	return map[string]any{
		"type":        "function",
		"name":        t.Name,
		"description": t.Description,
		"parameters":  t.Parameters,
		"strict":      false,
	}
}

func lowerInputs(inputs []ProviderInput) []any {
	out := make([]any, 0, len(inputs))
	for _, in := range inputs {
		switch in.Kind {
		case "message":
			if in.Message.Role == ProviderRoleUser {
				out = append(out, map[string]any{
					"role":    "user",
					"content": []any{map[string]any{"type": "input_text", "text": in.Message.Content}},
				})
			} else {
				out = append(out, map[string]any{
					"role":    "assistant",
					"content": []any{map[string]any{"type": "output_text", "text": in.Message.Content}},
				})
			}
		case "function_call":
			out = append(out, map[string]any{
				"type":      "function_call",
				"call_id":   in.Call.CallID,
				"name":      in.Call.Name,
				"arguments": in.Call.Arguments,
			})
		case "function_call_output":
			out = append(out, map[string]any{
				"type":    "function_call_output",
				"call_id": in.Result.CallID,
				"output":  in.Result.Output,
			})
		}
	}
	return out
}

// interactionRequestJSON preserves the required top-level key order.
type interactionRequestJSON struct {
	Tools             []loweredTool     `json:"tools,omitempty"`
	Instructions      string            `json:"instructions"`
	Input             []any             `json:"input"`
	ToolChoice        string            `json:"tool_choice,omitempty"`
	Model             string            `json:"model"`
	Store             bool              `json:"store"`
	Stream            bool              `json:"stream"`
	Include           []string          `json:"include"`
	Text              map[string]string `json:"text"`
	ParallelToolCalls bool              `json:"parallel_tool_calls"`
}

// textRequestJSON preserves the required top-level key order for no-tool
// requests (vision and collected text).
type textRequestJSON struct {
	Model             string            `json:"model"`
	Input             []any             `json:"input"`
	Instructions      string            `json:"instructions"`
	Store             bool              `json:"store"`
	Stream            bool              `json:"stream"`
	Include           []string          `json:"include"`
	Text              map[string]string `json:"text"`
	ParallelToolCalls bool              `json:"parallel_tool_calls"`
}

type loweredTool struct {
	Type        string          `json:"type"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
	Strict      bool            `json:"strict"`
}

// marshalRequestJSON serializes a request map preserving the prescribed key
// order, choosing the interaction order when tools are present.
func marshalRequestJSON(request map[string]any) ([]byte, error) {
	if _, hasTools := request["tools"]; hasTools {
		s := interactionRequestJSON{}
		if v, ok := request["tools"].([]any); ok {
			for _, t := range v {
				if m, ok := t.(map[string]any); ok {
					s.Tools = append(s.Tools, loweredToolFromMap(m))
				}
			}
		}
		s.Instructions, _ = request["instructions"].(string)
		s.Input, _ = request["input"].([]any)
		s.ToolChoice, _ = request["tool_choice"].(string)
		s.Model, _ = request["model"].(string)
		s.Store, _ = request["store"].(bool)
		s.Stream, _ = request["stream"].(bool)
		s.Include, _ = request["include"].([]string)
		s.Text, _ = request["text"].(map[string]string)
		s.ParallelToolCalls, _ = request["parallel_tool_calls"].(bool)
		return json.Marshal(s)
	}
	s := textRequestJSON{}
	s.Model, _ = request["model"].(string)
	s.Input, _ = request["input"].([]any)
	s.Instructions, _ = request["instructions"].(string)
	s.Store, _ = request["store"].(bool)
	s.Stream, _ = request["stream"].(bool)
	s.Include, _ = request["include"].([]string)
	s.Text, _ = request["text"].(map[string]string)
	s.ParallelToolCalls, _ = request["parallel_tool_calls"].(bool)
	return json.Marshal(s)
}

func loweredToolFromMap(m map[string]any) loweredTool {
	t := loweredTool{}
	t.Type, _ = m["type"].(string)
	t.Name, _ = m["name"].(string)
	t.Description, _ = m["description"].(string)
	if p, ok := m["parameters"].(json.RawMessage); ok {
		t.Parameters = p
	}
	t.Strict, _ = m["strict"].(bool)
	return t
}

// StreamInteraction streams one primary interaction with the fixed tool
// inventory, emitting text deltas, then function calls and completion.
func (p *ChatGptProvider) StreamInteraction(_ string, model, instructions string, inputs []ProviderInput, onEvent func(ProviderStreamEvent) error) (ProviderCompletion, error) {
	if err := p.EnsureFresh(); err != nil {
		return ProviderCompletion{}, err
	}
	request := BuildInteractionRequestJSON(model, instructions, inputs, p.ToolDefinitions())
	for attempt := 0; attempt < 3; attempt++ {
		completion, err := p.RunAttempt(request, onEvent)
		if err == nil {
			for _, call := range completion.ToolCalls {
				c := call
				if err := onEvent(ProviderStreamEvent{Kind: EventFunctionCall, Call: &c}); err != nil {
					return ProviderCompletion{}, &ProviderError{Kind: ProviderCancelled}
				}
			}
			usage := completion.Usage
			if err := onEvent(ProviderStreamEvent{Kind: EventCompleted, Usage: &usage}); err != nil {
				return ProviderCompletion{}, &ProviderError{Kind: ProviderCancelled}
			}
			return completion, nil
		}
		failure, ok := err.(*attemptFailure)
		if !ok {
			return ProviderCompletion{}, err
		}
		if failure.retryable && attempt < 2 {
			retrySleep(attempt)
			continue
		}
		return ProviderCompletion{}, failure.err
	}
	return ProviderCompletion{}, &ProviderError{Kind: ProviderUnavailable}
}

// AnalyzeVision performs one configured Vision analysis and returns its text.
func (p *ChatGptProvider) AnalyzeVision(analysisRequest, pngBase64 string) (ProviderVisionCompletion, error) {
	if analysisRequest == "" || pngBase64 == "" {
		return ProviderVisionCompletion{}, &ProviderError{Kind: ProviderConfiguration}
	}
	if err := p.EnsureFresh(); err != nil {
		return ProviderVisionCompletion{}, err
	}
	request := BuildVisionRequestJSON(p.Model(), analysisRequest, pngBase64)
	return p.collectAttempts(request)
}

// AnalyzeLesson performs one lesson analysis with the selected model.
func (p *ChatGptProvider) AnalyzeLesson(instructions string) (ProviderVisionCompletion, error) {
	return p.CollectText(p.Model(), ANALYSIS_INSTRUCTIONS, instructions)
}

// CollectText performs one no-tool text-only request and returns its text.
func (p *ChatGptProvider) CollectText(model, systemInstruction, content string) (ProviderVisionCompletion, error) {
	if model == "" || systemInstruction == "" {
		return ProviderVisionCompletion{}, &ProviderError{Kind: ProviderConfiguration}
	}
	if err := p.EnsureFresh(); err != nil {
		return ProviderVisionCompletion{}, err
	}
	request := BuildCollectedTextRequestJSON(model, systemInstruction, content)
	return p.collectAttempts(request)
}

// collectAttempts runs a no-tool request with retries, accumulating and
// trimming the streamed text.
func (p *ChatGptProvider) collectAttempts(request map[string]any) (ProviderVisionCompletion, error) {
	var text strings.Builder
	for attempt := 0; attempt < 3; attempt++ {
		text.Reset()
		completion, err := p.RunAttempt(request, func(ev ProviderStreamEvent) error {
			if ev.Kind == EventTextDelta {
				text.WriteString(ev.Delta)
			}
			return nil
		})
		if err == nil {
			trimmed := strings.TrimSpace(text.String())
			if trimmed == "" {
				return ProviderVisionCompletion{}, &ProviderError{Kind: ProviderProtocol}
			}
			return ProviderVisionCompletion{
				Text:             trimmed,
				Usage:            completion.Usage,
				OutputCharacters: utf8.RuneCountInString(trimmed),
			}, nil
		}
		failure, ok := err.(*attemptFailure)
		if !ok {
			return ProviderVisionCompletion{}, err
		}
		if failure.retryable && attempt < 2 {
			retrySleep(attempt)
			continue
		}
		return ProviderVisionCompletion{}, failure.err
	}
	return ProviderVisionCompletion{}, &ProviderError{Kind: ProviderUnavailable}
}

// RunAttempt performs one provider request attempt and parses its SSE stream.
func (p *ChatGptProvider) RunAttempt(request map[string]any, onEvent func(ProviderStreamEvent) error) (ProviderCompletion, error) {
	config := p.snapshot()
	truncateDebugFile(p.FromLLMPath)
	body, err := json.MarshalIndent(request, "", "  ")
	if err != nil {
		return ProviderCompletion{}, &attemptFailure{err: &ProviderError{Kind: ProviderUnavailable}, retryable: true}
	}
	readable := strings.ReplaceAll(string(body), "\\n", "\n")
	writeDebugFile(p.ToLLMPath, []byte(readable))

	endpoint := strings.TrimRight(config.Endpoint, "/") + "/responses"
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return ProviderCompletion{}, &attemptFailure{err: &ProviderError{Kind: ProviderUnavailable}, retryable: true}
	}
	req.Header = p.ProviderHeaders()
	req.Header.Set("Content-Type", "application/json")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	resp, err := p.Client.Do(req.WithContext(ctx))
	if err != nil {
		return ProviderCompletion{}, &attemptFailure{err: &ProviderError{Kind: ProviderUnavailable}, retryable: true}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		retryable := resp.StatusCode == http.StatusRequestTimeout ||
			resp.StatusCode == http.StatusTooManyRequests ||
			resp.StatusCode >= 500
		kind := ProviderUnavailable
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			kind = ProviderAuthenticationRequired
			retryable = false
		}
		return ProviderCompletion{}, &attemptFailure{err: &ProviderError{Kind: kind}, retryable: retryable}
	}
	return p.ParseSSEResponse(resp.Body, onEvent)
}

// attemptFailure carries a provider error and whether it may be retried.
type attemptFailure struct {
	err       error
	retryable bool
}

func (f *attemptFailure) Error() string { return f.err.Error() }

func retrySleep(attempt int) {
	if attempt == 0 {
		time.Sleep(1 * time.Second)
	} else {
		time.Sleep(2 * time.Second)
	}
}

// ParseSSEResponse parses a Responses SSE stream, assembling text, usage, and
// tool calls.
func (p *ChatGptProvider) ParseSSEResponse(body io.Reader, onEvent func(ProviderStreamEvent) error) (ProviderCompletion, error) {
	truncateDebugFile(p.FromLLMPath)
	parser := &sseParser{}
	semantic := false
	var completion *ProviderUsage
	outputCharacters := 0
	toolCalls := newToolCallAssembly()

	buf := make([]byte, 32*1024)
	for {
		n, err := readChunk(body, buf)
		if err != nil {
			if err == errIdleTimeout {
				return ProviderCompletion{}, &attemptFailure{err: &ProviderError{Kind: ProviderUnavailable}, retryable: !semantic}
			}
			if err == io.EOF {
				break
			}
			return ProviderCompletion{}, &attemptFailure{err: &ProviderError{Kind: ProviderUnavailable}, retryable: !semantic}
		}
		records, perr := parser.feed(buf[:n])
		if perr != nil {
			return ProviderCompletion{}, &attemptFailure{err: perr, retryable: false}
		}
		for _, payload := range parser.takeDebugPayloads() {
			if payload != "[DONE]" {
				appendDebugPayload(p.FromLLMPath, payload)
			}
		}
		for _, record := range records {
			if err := processRecord(record, &semantic, &completion, &outputCharacters, toolCalls, onEvent); err != nil {
				return ProviderCompletion{}, &attemptFailure{err: err, retryable: false}
			}
		}
	}
	records, perr := parser.finish()
	if perr != nil {
		return ProviderCompletion{}, &attemptFailure{err: perr, retryable: false}
	}
	for _, payload := range parser.takeDebugPayloads() {
		if payload != "[DONE]" {
			appendDebugPayload(p.FromLLMPath, payload)
		}
	}
	for _, record := range records {
		if err := processRecord(record, &semantic, &completion, &outputCharacters, toolCalls, onEvent); err != nil {
			return ProviderCompletion{}, &attemptFailure{err: err, retryable: false}
		}
	}
	if completion == nil {
		return ProviderCompletion{}, &attemptFailure{err: &ProviderError{Kind: ProviderProtocol}, retryable: !semantic}
	}
	calls, err := toolCalls.finish()
	if err != nil {
		return ProviderCompletion{}, &attemptFailure{err: err, retryable: false}
	}
	return ProviderCompletion{Usage: *completion, OutputCharacters: outputCharacters, ToolCalls: calls}, nil
}

var errIdleTimeout = errors.New("idle timeout")

// readChunk reads one chunk with a per-read idle timeout.
func readChunk(r io.Reader, buf []byte) (int, error) {
	type result struct {
		n   int
		err error
	}
	ch := make(chan result, 1)
	go func() {
		n, err := r.Read(buf)
		ch <- result{n, err}
	}()
	select {
	case res := <-ch:
		return res.n, res.err
	case <-time.After(180 * time.Second):
		return 0, errIdleTimeout
	}
}

// processRecord handles one SSE record.
func processRecord(record string, semantic *bool, completion **ProviderUsage, outputCharacters *int, toolCalls *toolCallAssembly, onEvent func(ProviderStreamEvent) error) error {
	if record == "[DONE]" {
		return nil
	}
	var value map[string]any
	if err := json.Unmarshal([]byte(record), &value); err != nil {
		return &ProviderError{Kind: ProviderProtocol}
	}
	if value == nil {
		return nil
	}
	eventType, _ := value["type"].(string)
	if eventType == "" {
		return nil
	}
	recognized := eventType == "response.output_text.delta" ||
		eventType == "response.completed" ||
		eventType == "response.failed" ||
		eventType == "error" ||
		eventType == "response.output_item.added" ||
		eventType == "response.output_item.done" ||
		eventType == "response.function_call_arguments.delta" ||
		eventType == "response.function_call_arguments.done"
	if *completion != nil && recognized {
		return &ProviderError{Kind: ProviderProtocol}
	}
	switch eventType {
	case "response.output_text.delta":
		*semantic = true
		delta, ok := value["delta"].(string)
		if !ok {
			return &ProviderError{Kind: ProviderProtocol}
		}
		count := utf8.RuneCountInString(delta)
		if *outputCharacters+count > MAX_OUTPUT_CHARACTERS {
			return &ProviderError{Kind: ProviderResponseTooLong}
		}
		*outputCharacters += count
		if err := onEvent(ProviderStreamEvent{Kind: EventTextDelta, Delta: delta}); err != nil {
			return &ProviderError{Kind: ProviderCancelled}
		}
	case "response.completed":
		*semantic = true
		usage, err := parseUsage(value["response"])
		if err != nil {
			return err
		}
		*completion = &usage
	case "response.output_item.added", "response.output_item.done":
		*semantic = true
		if item, ok := value["item"].(map[string]any); ok {
			if err := toolCalls.item(item); err != nil {
				return err
			}
		}
	case "response.function_call_arguments.delta":
		*semantic = true
		itemID, ok := value["item_id"].(string)
		if !ok {
			return &ProviderError{Kind: ProviderProtocol}
		}
		delta, ok := value["delta"].(string)
		if !ok {
			return &ProviderError{Kind: ProviderProtocol}
		}
		toolCalls.delta(itemID, delta)
	case "response.function_call_arguments.done":
		*semantic = true
		itemID, ok := value["item_id"].(string)
		if !ok {
			return &ProviderError{Kind: ProviderProtocol}
		}
		arguments, ok := value["arguments"].(string)
		if !ok {
			return &ProviderError{Kind: ProviderProtocol}
		}
		toolCalls.done(itemID, arguments)
	case "response.failed", "error":
		*semantic = true
		return &ProviderError{Kind: ProviderUnavailable}
	}
	return nil
}

func parseUsage(response any) (ProviderUsage, error) {
	var usage ProviderUsage
	if response == nil {
		return usage, nil
	}
	resp, ok := response.(map[string]any)
	if !ok {
		return usage, &ProviderError{Kind: ProviderProtocol}
	}
	u, ok := resp["usage"].(map[string]any)
	if !ok {
		return usage, nil
	}
	var err error
	if usage.InputTokens, err = optionalInt64(u, "input_tokens"); err != nil {
		return usage, err
	}
	if usage.OutputTokens, err = optionalInt64(u, "output_tokens"); err != nil {
		return usage, err
	}
	if usage.TotalTokens, err = optionalInt64(u, "total_tokens"); err != nil {
		return usage, err
	}
	return usage, nil
}

func optionalInt64(m map[string]any, key string) (*int64, error) {
	v, ok := m[key]
	if !ok {
		return nil, nil
	}
	switch n := v.(type) {
	case float64:
		i := int64(n)
		return &i, nil
	case json.Number:
		i, err := n.Int64()
		if err != nil {
			return nil, &ProviderError{Kind: ProviderProtocol}
		}
		return &i, nil
	default:
		return nil, &ProviderError{Kind: ProviderProtocol}
	}
}

// toolCallAssembly assembles tool calls from streamed item and argument events.
type toolCallAssembly struct {
	calls   map[string]*partialToolCall
	itemIDs map[string]string
	order   []string
}

type partialToolCall struct {
	callID    string
	name      string
	arguments string
}

func newToolCallAssembly() *toolCallAssembly {
	return &toolCallAssembly{
		calls:   map[string]*partialToolCall{},
		itemIDs: map[string]string{},
	}
}

func (a *toolCallAssembly) item(item map[string]any) error {
	if item["type"] != "function_call" {
		return nil
	}
	itemID, _ := item["id"].(string)
	if itemID == "" {
		itemID, _ = item["call_id"].(string)
	}
	if itemID == "" {
		return &ProviderError{Kind: ProviderProtocol}
	}
	callID, _ := item["call_id"].(string)
	if callID == "" {
		callID = itemID
	}
	name, _ := item["name"].(string)
	key := callID
	if _, exists := a.calls[key]; !exists {
		a.order = append(a.order, key)
	}
	call := a.calls[key]
	if call == nil {
		call = &partialToolCall{}
		a.calls[key] = call
	}
	call.callID = callID
	if name != "" {
		call.name = name
	}
	if args, ok := item["arguments"].(string); ok {
		call.arguments = args
	}
	a.itemIDs[itemID] = key
	return nil
}

func (a *toolCallAssembly) keyFor(itemID string) string {
	if key, ok := a.itemIDs[itemID]; ok {
		return key
	}
	key := itemID
	if _, exists := a.calls[key]; !exists {
		a.order = append(a.order, key)
		a.calls[key] = &partialToolCall{callID: key}
	}
	a.itemIDs[itemID] = key
	return key
}

func (a *toolCallAssembly) delta(itemID, delta string) {
	key := a.keyFor(itemID)
	a.calls[key].arguments += delta
}

func (a *toolCallAssembly) done(itemID, arguments string) {
	key := a.keyFor(itemID)
	a.calls[key].arguments = arguments
}

func (a *toolCallAssembly) finish() ([]ProviderToolCall, error) {
	var calls []ProviderToolCall
	for _, key := range a.order {
		call := a.calls[key]
		if call.callID == "" || call.name == "" {
			return nil, &ProviderError{Kind: ProviderProtocol}
		}
		var v any
		if err := json.Unmarshal([]byte(call.arguments), &v); err != nil {
			return nil, &ProviderError{Kind: ProviderProtocol}
		}
		calls = append(calls, ProviderToolCall{CallID: call.callID, Name: call.name, Arguments: call.arguments})
	}
	return calls, nil
}

// sseParser splits a byte stream into SSE records.
type sseParser struct {
	buffer       []byte
	dataLines    []string
	debugPayload []string
}

func (p *sseParser) takeDebugPayloads() []string {
	payloads := p.debugPayload
	p.debugPayload = nil
	return payloads
}

func (p *sseParser) feed(chunk []byte) ([]string, error) {
	p.buffer = append(p.buffer, chunk...)
	var records []string
	for {
		idx := bytes.IndexByte(p.buffer, '\n')
		if idx < 0 {
			break
		}
		line := p.buffer[:idx]
		p.buffer = p.buffer[idx+1:]
		if err := p.line(line, &records); err != nil {
			return nil, err
		}
	}
	return records, nil
}

func (p *sseParser) finish() ([]string, error) {
	var records []string
	if len(p.buffer) > 0 {
		if err := p.line(p.buffer, &records); err != nil {
			return nil, err
		}
		p.buffer = nil
	}
	if len(p.dataLines) > 0 {
		records = append(records, strings.Join(p.dataLines, "\n"))
		p.dataLines = nil
	}
	return records, nil
}

func (p *sseParser) line(line []byte, records *[]string) error {
	line = bytes.TrimSuffix(line, []byte("\r"))
	if len(line) == 0 {
		if len(p.dataLines) > 0 {
			*records = append(*records, strings.Join(p.dataLines, "\n"))
			p.dataLines = nil
		}
		return nil
	}
	s := string(line)
	if strings.HasPrefix(s, "data:") {
		payload := strings.TrimPrefix(s, "data:")
		payload = strings.TrimPrefix(payload, " ")
		p.debugPayload = append(p.debugPayload, payload)
		p.dataLines = append(p.dataLines, payload)
	}
	return nil
}

func writeDebugFile(path string, contents []byte) {
	_ = os.WriteFile(path, contents, 0o600)
}

func truncateDebugFile(path string) {
	writeDebugFile(path, nil)
}

func appendDebugPayload(path, payload string) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(payload)
	_, _ = f.WriteString("\n")
}

// Authenticate runs the headless OAuth PKCE flow and persists the selected
// model and daily token limit.
func Authenticate(cfg *config.Config, configPath string) error {
	state, err := randomURLValue()
	if err != nil {
		return errors.New("unable to create the authorization URL")
	}
	verifier, err := randomURLValue()
	if err != nil {
		return errors.New("unable to create the authorization URL")
	}
	challenge := pkceChallenge(verifier)
	authorization, err := authorizationURL(state, challenge)
	if err != nil {
		return errors.New("unable to create the authorization URL")
	}
	listener, err := net.Listen("tcp", CALLBACK_ADDRESS)
	if err != nil {
		return errors.New("unable to bind 127.0.0.1:1455")
	}
	resultCh := make(chan callbackResult, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/auth/callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		code := q.Get("code")
		if q.Get("error") != "" || q.Get("state") != state || code == "" {
			_, _ = w.Write([]byte("<p>Authentication failed. You may close this window.</p>"))
			resultCh <- callbackResult{ok: false}
			return
		}
		_, _ = w.Write([]byte("<p>Authentication succeeded. You may close this window.</p>"))
		resultCh <- callbackResult{code: code, ok: true}
	})
	server := &http.Server{Handler: mux}
	go func() { _ = server.Serve(listener) }()
	fmt.Println(authorization)
	var code string
	select {
	case res := <-resultCh:
		if !res.ok {
			_ = server.Close()
			return errors.New("OAuth callback was rejected")
		}
		code = res.code
	case <-time.After(CALLBACK_TIMEOUT_SECONDS * time.Second):
		_ = server.Close()
		return errors.New("OAuth login timed out after five minutes")
	}
	_ = server.Close()

	token, err := exchangeCode(code, verifier)
	if err != nil {
		return err
	}
	expiresAt := time.Now().Unix() + token.ExpiresIn
	if expiresAt <= 0 {
		return errors.New("received an invalid OAuth token response")
	}
	accountID := accountIDFromIDToken(token.IdToken)
	staged := config.ChatGptSubscriptionConfig{
		Endpoint:      PRODUCTION_ENDPOINT,
		AccessToken:   token.AccessToken,
		RefreshToken:  token.RefreshToken,
		IdToken:       token.IdToken,
		AccountId:     accountID,
		ExpiresAt:     expiresAt,
		ClientVersion: CLIENT_VERSION,
		Originator:    ORIGINATOR,
	}
	// Selecting ChatGPT authentication makes ChatGPT the active provider.
	var keys map[string]string
	if cfg.AI != nil {
		keys = cfg.AI.APIKeys
	}
	cfg.AI = &config.AIConfig{
		Provider:            config.AIProviderChatGpt,
		Model:               "pending",
		DailyTokenLimit:     1,
		APIKeys:             keys,
		ChatGptSubscription: &staged,
	}
	if err := cfg.Validate(); err != nil {
		return errors.New("unable to validate temporary ChatGPT configuration")
	}
	provider, err := New(cfg, configPath)
	if err != nil {
		return errors.New("unable to validate temporary ChatGPT configuration")
	}
	slugs, err := provider.DiscoverModels()
	if err != nil {
		return errors.New("unable to load the ChatGPT model list")
	}
	for i, slug := range slugs {
		fmt.Printf("%d. %s\n", i+1, slug)
	}
	selected, err := readSelection(slugs)
	if err != nil {
		return err
	}
	limit, err := readLimit()
	if err != nil {
		return err
	}
	finalConfig, err := config.Load(configPath)
	if err != nil {
		return errors.New("unable to reload configuration")
	}
	credentials := provider.snapshot()
	if finalConfig.AI == nil {
		finalConfig.AI = &config.AIConfig{}
	}
	finalConfig.AI.Provider = config.AIProviderChatGpt
	finalConfig.AI.Model = slugs[selected]
	finalConfig.AI.DailyTokenLimit = limit
	finalConfig.AI.ChatGptSubscription = &config.ChatGptSubscriptionConfig{
		Endpoint:      PRODUCTION_ENDPOINT,
		AccessToken:   credentials.AccessToken,
		RefreshToken:  credentials.RefreshToken,
		IdToken:       credentials.IdToken,
		AccountId:     credentials.AccountId,
		ExpiresAt:     credentials.ExpiresAt,
		ClientVersion: CLIENT_VERSION,
		Originator:    ORIGINATOR,
	}
	if err := finalConfig.Validate(); err != nil {
		return errors.New("unable to save configuration")
	}
	if err := finalConfig.WriteAtomic(configPath); err != nil {
		return errors.New("unable to save configuration")
	}
	fmt.Println("ChatGPT authentication saved.")
	return nil
}

type callbackResult struct {
	code string
	ok   bool
}

// initialTokenResponse is the token-endpoint authorization-code response.
type initialTokenResponse struct {
	AccessToken  string  `json:"access_token"`
	RefreshToken string  `json:"refresh_token"`
	ExpiresIn    int64   `json:"expires_in"`
	IdToken      *string `json:"id_token"`
}

func exchangeCode(code, verifier string) (*initialTokenResponse, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", REDIRECT_URI)
	form.Set("client_id", CLIENT_ID)
	form.Set("code_verifier", verifier)
	req, err := http.NewRequest(http.MethodPost, TOKEN_ENDPOINT, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, errors.New("unable to exchange the authorization code")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := &http.Client{
		Transport: &http.Transport{
			DialContext: (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	resp, err := client.Do(req.WithContext(ctx))
	if err != nil {
		return nil, errors.New("unable to exchange the authorization code")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, errors.New("unable to exchange the authorization code")
	}
	var token initialTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&token); err != nil {
		return nil, errors.New("received an invalid OAuth token response")
	}
	if token.AccessToken == "" || token.RefreshToken == "" || token.ExpiresIn <= 0 {
		return nil, errors.New("received an invalid OAuth token response")
	}
	return &token, nil
}

// pkceChallenge derives the S256 PKCE challenge from a verifier.
func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func randomURLValue() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

// authorizationURL builds the authorization URL with query pairs in the exact
// prescribed order.
func authorizationURL(state, challenge string) (string, error) {
	u, err := url.Parse(AUTHORIZATION_ENDPOINT)
	if err != nil {
		return "", err
	}
	pairs := [][2]string{
		{"client_id", CLIENT_ID},
		{"redirect_uri", REDIRECT_URI},
		{"response_type", "code"},
		{"scope", "openid profile email offline_access api.connectors.read api.connectors.invoke"},
		{"code_challenge", challenge},
		{"code_challenge_method", "S256"},
		{"state", state},
		{"id_token_add_organizations", "true"},
		{"codex_cli_simplified_flow", "true"},
		{"client_version", CLIENT_VERSION},
		{"originator", ORIGINATOR},
	}
	var sb strings.Builder
	for i, pair := range pairs {
		if i > 0 {
			sb.WriteByte('&')
		}
		sb.WriteString(url.QueryEscape(pair[0]))
		sb.WriteByte('=')
		sb.WriteString(url.QueryEscape(pair[1]))
	}
	u.RawQuery = sb.String()
	return u.String(), nil
}

// accountIDFromIDToken extracts the account id from the id_token JWT payload.
func accountIDFromIDToken(idToken *string) *string {
	if idToken == nil {
		return nil
	}
	parts := strings.Split(*idToken, ".")
	if len(parts) < 2 {
		return nil
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	var data map[string]any
	if err := json.Unmarshal(payload, &data); err != nil {
		return nil
	}
	var id string
	if v, ok := data["chatgpt_account_id"].(string); ok && v != "" {
		id = v
	} else if v, ok := data["https://api.openai.com/auth.chatgpt_account_id"].(string); ok && v != "" {
		id = v
	} else if orgs, ok := data["organizations"].([]any); ok && len(orgs) > 0 {
		if org, ok := orgs[0].(map[string]any); ok {
			if v, ok := org["id"].(string); ok && v != "" {
				id = v
			}
		}
	}
	if id == "" {
		return nil
	}
	return &id
}

func readSelection(slugs []string) (int, error) {
	fmt.Print("Select a model number: ")
	var input string
	if _, err := fmt.Scanln(&input); err != nil {
		return 0, errors.New("invalid model selection")
	}
	input = strings.TrimSpace(input)
	if input == "" || !allASCIIDigits(input) {
		return 0, errors.New("invalid model selection")
	}
	n, err := strconv.Atoi(input)
	if err != nil || n < 1 || n > len(slugs) {
		return 0, errors.New("invalid model selection")
	}
	return n - 1, nil
}

func readLimit() (int64, error) {
	fmt.Print("Daily token limit: ")
	var input string
	if _, err := fmt.Scanln(&input); err != nil {
		return 0, errors.New("invalid daily token limit")
	}
	input = strings.TrimSpace(input)
	if input == "" || !allASCIIDigits(input) {
		return 0, errors.New("invalid daily token limit")
	}
	n, err := strconv.ParseInt(input, 10, 64)
	if err != nil || n <= 0 {
		return 0, errors.New("invalid daily token limit")
	}
	return n, nil
}

func allASCIIDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
