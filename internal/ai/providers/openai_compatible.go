// Package providers contains the OpenAI-compatible Chat Completions adapter
// used by the OpenCode Go and CommandCode providers. It lowers the normalized
// provider input into Chat Completions messages, streams text, assembles tool
// calls by index, and maps protocol failures to the shared provider errors.
package providers

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"tutor-server/internal/ai/catalog"
	"tutor-server/internal/config"
)

const (
	openAIRequestTimeout = 60 * time.Second
	openAIMaxAttempts    = 3
	clientUserAgent      = "Tutor/1.0"
)

// OpenAICompatibleProvider is the Chat Completions adapter for the key-based
// providers.
type OpenAICompatibleProvider struct {
	providerID      string
	model           string
	limit           int64
	apiKey          string
	baseURL         string
	catalog         *catalog.Service
	client          *http.Client
	analysisSession string
}

// NewOpenAICompatible builds a key-based provider from a validated ai block.
// It performs no network access.
func NewOpenAICompatible(cfg *config.AIConfig, cat *catalog.Service) (Provider, error) {
	if cfg == nil {
		return nil, &ProviderError{Kind: ProviderConfiguration}
	}
	if cfg.Provider != config.AIProviderOpenCodeGo && cfg.Provider != config.AIProviderCommandCode {
		return nil, &ProviderError{Kind: ProviderConfiguration}
	}
	key := cfg.APIKeys[cfg.Provider]
	if key == "" || cfg.Model == "" || cfg.DailyTokenLimit <= 0 {
		return nil, &ProviderError{Kind: ProviderConfiguration}
	}
	baseURL := catalog.DefaultBaseURL(cfg.Provider)
	if cached, ok := cat.BaseURL(cfg.Provider, cfg.Model); ok {
		baseURL = cached
	}
	client := &http.Client{
		Transport: &http.Transport{
			DialContext: (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		},
	}
	return &OpenAICompatibleProvider{
		providerID:      cfg.Provider,
		model:           cfg.Model,
		limit:           cfg.DailyTokenLimit,
		apiKey:          key,
		baseURL:         baseURL,
		catalog:         cat,
		client:          client,
		analysisSession: "tutor-analysis-" + strconv.FormatInt(time.Now().UnixNano(), 10),
	}, nil
}

// Model returns the selected model.
func (p *OpenAICompatibleProvider) Model() string { return p.model }

// DailyTokenLimit returns the global daily token limit.
func (p *OpenAICompatibleProvider) DailyTokenLimit() int64 { return p.limit }

// SupportsVision reports the catalog capability; unknown counts as supported.
func (p *OpenAICompatibleProvider) SupportsVision() bool {
	return p.catalog.SupportsVision(p.providerID, p.model)
}

// ToolDefinitions returns the Tutor tool inventory with the graphics tool when
// vision is supported.
func (p *OpenAICompatibleProvider) ToolDefinitions() []ProviderToolDefinition {
	return TutorToolDefinitions(p.SupportsVision())
}

// StreamInteraction streams one Chat Completions interaction, emitting text
// deltas and the assembled tool calls and completion.
func (p *OpenAICompatibleProvider) StreamInteraction(sessionID, model, instructions string, inputs []ProviderInput, onEvent func(ProviderStreamEvent) error) (ProviderCompletion, error) {
	return p.interact(context.Background(), sessionID, model, instructions, inputs, onEvent)
}

// AnalyzeVision performs one bounded image analysis and returns its text.
func (p *OpenAICompatibleProvider) AnalyzeVision(analysisRequest, pngBase64 string) (ProviderVisionCompletion, error) {
	if analysisRequest == "" || pngBase64 == "" {
		return ProviderVisionCompletion{}, &ProviderError{Kind: ProviderConfiguration}
	}
	messages := []any{
		map[string]any{"role": "system", "content": VISION_INSTRUCTIONS},
		map[string]any{"role": "user", "content": []any{
			map[string]any{"type": "text", "text": analysisRequest},
			map[string]any{"type": "image_url", "image_url": map[string]any{"url": "data:image/png;base64," + pngBase64}},
		}},
	}
	return p.collect(context.Background(), messages)
}

// AnalyzeLesson performs one lesson analysis and returns its text.
func (p *OpenAICompatibleProvider) AnalyzeLesson(instructions string) (ProviderVisionCompletion, error) {
	messages := []any{
		map[string]any{"role": "system", "content": ANALYSIS_INSTRUCTIONS},
		map[string]any{"role": "user", "content": instructions},
	}
	return p.collect(context.Background(), messages)
}

func (p *OpenAICompatibleProvider) interact(ctx context.Context, session string, model, instructions string, inputs []ProviderInput, onEvent func(ProviderStreamEvent) error) (ProviderCompletion, error) {
	body, err := p.buildBody(model, lowerMessages(instructions, inputs), p.ToolDefinitions())
	if err != nil {
		return ProviderCompletion{}, &ProviderError{Kind: ProviderUnavailable}
	}
	for attempt := 0; attempt < openAIMaxAttempts; attempt++ {
		completion, delivered, failure := p.runAttempt(ctx, session, body, onEvent)
		if failure == nil {
			for _, call := range completion.ToolCalls {
				c := call
				if onEvent(ProviderStreamEvent{Kind: EventFunctionCall, Call: &c}) != nil {
					return ProviderCompletion{}, &ProviderError{Kind: ProviderCancelled}
				}
			}
			usage := completion.Usage
			if onEvent(ProviderStreamEvent{Kind: EventCompleted, Usage: &usage}) != nil {
				return ProviderCompletion{}, &ProviderError{Kind: ProviderCancelled}
			}
			return completion, nil
		}
		if !failure.retryable || delivered || attempt == openAIMaxAttempts-1 {
			return ProviderCompletion{}, failure.err
		}
		retrySleep(attempt)
	}
	return ProviderCompletion{}, &ProviderError{Kind: ProviderUnavailable}
}

func (p *OpenAICompatibleProvider) collect(ctx context.Context, messages []any) (ProviderVisionCompletion, error) {
	body, err := p.buildBody(p.model, messages, nil)
	if err != nil {
		return ProviderVisionCompletion{}, &ProviderError{Kind: ProviderUnavailable}
	}
	var text strings.Builder
	for attempt := 0; attempt < openAIMaxAttempts; attempt++ {
		text.Reset()
		delivered := false
		completion, _, failure := p.runAttempt(ctx, p.analysisSession, body, func(ev ProviderStreamEvent) error {
			if ev.Kind == EventTextDelta {
				text.WriteString(ev.Delta)
			}
			return nil
		})
		if failure == nil {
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
		if !failure.retryable || delivered || attempt == openAIMaxAttempts-1 {
			return ProviderVisionCompletion{}, failure.err
		}
		retrySleep(attempt)
	}
	return ProviderVisionCompletion{}, &ProviderError{Kind: ProviderUnavailable}
}

func (p *OpenAICompatibleProvider) buildBody(model string, messages []any, tools []ProviderToolDefinition) ([]byte, error) {
	request := map[string]any{
		"model":          model,
		"messages":       messages,
		"stream":         true,
		"stream_options": map[string]bool{"include_usage": true},
	}
	if len(tools) > 0 {
		request["tools"] = openAITools(tools)
		request["tool_choice"] = "auto"
		request["parallel_tool_calls"] = false
	}
	return json.Marshal(request)
}

// runAttempt performs one request and returns the assembled completion, whether
// any stream event was delivered, and a possibly retryable failure.
func (p *OpenAICompatibleProvider) runAttempt(ctx context.Context, session string, body []byte, onEvent func(ProviderStreamEvent) error) (ProviderCompletion, bool, *attemptFailure) {
	attemptCtx, cancel := context.WithTimeout(ctx, openAIRequestTimeout)
	defer cancel()
	endpoint := strings.TrimRight(p.baseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(attemptCtx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return ProviderCompletion{}, false, &attemptFailure{err: &ProviderError{Kind: ProviderUnavailable}, retryable: true}
	}
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("User-Agent", clientUserAgent)
	if p.providerID == config.AIProviderOpenCodeGo && session != "" {
		req.Header.Set("x-opencode-session", session)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ProviderCompletion{}, false, &attemptFailure{err: &ProviderError{Kind: ProviderCancelled}}
		}
		return ProviderCompletion{}, false, &attemptFailure{err: &ProviderError{Kind: ProviderUnavailable}, retryable: true}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		kind := ProviderProtocol
		retryable := false
		switch {
		case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
			kind = ProviderAuthenticationRequired
		case resp.StatusCode == http.StatusRequestTimeout || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
			kind = ProviderUnavailable
			retryable = true
		}
		return ProviderCompletion{}, false, &attemptFailure{err: &ProviderError{Kind: kind}, retryable: retryable}
	}
	delivered := false
	completion, failure := p.parseStream(attemptCtx, resp.Body, onEvent, &delivered)
	return completion, delivered, failure
}

func (p *OpenAICompatibleProvider) parseStream(ctx context.Context, body io.Reader, onEvent func(ProviderStreamEvent) error, delivered *bool) (ProviderCompletion, *attemptFailure) {
	parser := &openAIStreamParser{calls: newOpenAIToolAssembly(), delivered: delivered, onEvent: onEvent}
	reader := bufio.NewReader(body)
	for {
		line, err := reader.ReadString('\n')
		if len(line) > 0 {
			if failure := parser.line(strings.TrimRight(line, "\r\n")); failure != nil {
				return ProviderCompletion{}, failure
			}
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			if ctx.Err() != nil {
				return ProviderCompletion{}, &attemptFailure{err: &ProviderError{Kind: ProviderCancelled}}
			}
			return ProviderCompletion{}, &attemptFailure{err: &ProviderError{Kind: ProviderUnavailable}, retryable: !*delivered}
		}
		if parser.done {
			break
		}
	}
	if !parser.done {
		if failure := parser.flush(); failure != nil {
			return ProviderCompletion{}, failure
		}
	}
	calls, failure := parser.calls.finish()
	if failure != nil {
		return ProviderCompletion{}, failure
	}
	return ProviderCompletion{Usage: parser.usage, OutputCharacters: parser.outputCharacters, ToolCalls: calls}, nil
}

func lowerMessages(instructions string, inputs []ProviderInput) []any {
	messages := []any{map[string]any{"role": "system", "content": instructions}}
	var assistantText strings.Builder
	var assistantCalls []any
	flush := func() {
		if assistantText.Len() == 0 && len(assistantCalls) == 0 {
			return
		}
		message := map[string]any{"role": "assistant"}
		if assistantText.Len() > 0 {
			message["content"] = assistantText.String()
		} else {
			message["content"] = nil
		}
		if len(assistantCalls) > 0 {
			message["tool_calls"] = assistantCalls
		}
		messages = append(messages, message)
		assistantText.Reset()
		assistantCalls = nil
	}
	for _, in := range inputs {
		switch in.Kind {
		case "message":
			if in.Message.Role == ProviderRoleAssistant {
				assistantText.WriteString(in.Message.Content)
			} else {
				flush()
				messages = append(messages, map[string]any{"role": "user", "content": in.Message.Content})
			}
		case "function_call":
			assistantCalls = append(assistantCalls, map[string]any{
				"id":   in.Call.CallID,
				"type": "function",
				"function": map[string]any{
					"name":      in.Call.Name,
					"arguments": in.Call.Arguments,
				},
			})
		case "function_call_output":
			flush()
			messages = append(messages, map[string]any{"role": "tool", "tool_call_id": in.Result.CallID, "content": in.Result.Output})
		}
	}
	flush()
	return messages
}

func openAITools(tools []ProviderToolDefinition) []any {
	out := make([]any, 0, len(tools))
	for _, tool := range tools {
		out = append(out, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        tool.Name,
				"description": tool.Description,
				"parameters":  tool.Parameters,
			},
		})
	}
	return out
}

type openAIStreamParser struct {
	dataLines        []string
	text             strings.Builder
	outputCharacters int
	calls            *openAIToolAssembly
	usage            ProviderUsage
	done             bool
	delivered        *bool
	onEvent          func(ProviderStreamEvent) error
}

func (p *openAIStreamParser) line(line string) *attemptFailure {
	if line == "" {
		return p.flush()
	}
	if strings.HasPrefix(line, "data:") {
		payload := strings.TrimPrefix(line, "data:")
		payload = strings.TrimPrefix(payload, " ")
		p.dataLines = append(p.dataLines, payload)
	}
	return nil
}

func (p *openAIStreamParser) flush() *attemptFailure {
	if len(p.dataLines) == 0 {
		return nil
	}
	payload := strings.Join(p.dataLines, "\n")
	p.dataLines = nil
	return p.record(payload)
}

func (p *openAIStreamParser) record(payload string) *attemptFailure {
	if payload == "[DONE]" {
		p.done = true
		return nil
	}
	var value map[string]any
	if err := json.Unmarshal([]byte(payload), &value); err != nil {
		return &attemptFailure{err: &ProviderError{Kind: ProviderProtocol}}
	}
	if raw, ok := value["error"]; ok && raw != nil {
		return &attemptFailure{err: &ProviderError{Kind: ProviderProtocol}}
	}
	if raw, ok := value["usage"]; ok && raw != nil {
		usage, ok := raw.(map[string]any)
		if !ok {
			return &attemptFailure{err: &ProviderError{Kind: ProviderProtocol}}
		}
		var err error
		if p.usage.InputTokens, err = optionalInt64(usage, "prompt_tokens"); err != nil {
			return &attemptFailure{err: err}
		}
		if p.usage.OutputTokens, err = optionalInt64(usage, "completion_tokens"); err != nil {
			return &attemptFailure{err: err}
		}
		if p.usage.TotalTokens, err = optionalInt64(usage, "total_tokens"); err != nil {
			return &attemptFailure{err: err}
		}
	}
	choices, _ := value["choices"].([]any)
	for _, rawChoice := range choices {
		choice, ok := rawChoice.(map[string]any)
		if !ok {
			continue
		}
		delta, ok := choice["delta"].(map[string]any)
		if !ok {
			continue
		}
		if content, ok := delta["content"].(string); ok && content != "" {
			count := utf8.RuneCountInString(content)
			if p.outputCharacters+count > MAX_OUTPUT_CHARACTERS {
				return &attemptFailure{err: &ProviderError{Kind: ProviderResponseTooLong}}
			}
			p.outputCharacters += count
			p.text.WriteString(content)
			*p.delivered = true
			if err := p.onEvent(ProviderStreamEvent{Kind: EventTextDelta, Delta: content}); err != nil {
				return &attemptFailure{err: &ProviderError{Kind: ProviderCancelled}}
			}
		}
		if rawCalls, ok := delta["tool_calls"].([]any); ok {
			for _, rawCall := range rawCalls {
				call, ok := rawCall.(map[string]any)
				if !ok {
					continue
				}
				p.calls.add(call)
			}
		}
	}
	return nil
}

type openAIToolAssembly struct {
	calls map[int]*openAIPartialCall
	order []int
}

type openAIPartialCall struct {
	id        string
	name      string
	arguments strings.Builder
}

func newOpenAIToolAssembly() *openAIToolAssembly {
	return &openAIToolAssembly{calls: map[int]*openAIPartialCall{}}
}

func (a *openAIToolAssembly) add(call map[string]any) {
	index := 0
	if v, ok := call["index"].(float64); ok {
		index = int(v)
	}
	partial := a.calls[index]
	if partial == nil {
		partial = &openAIPartialCall{}
		a.calls[index] = partial
		a.order = append(a.order, index)
	}
	if id, ok := call["id"].(string); ok && id != "" {
		partial.id = id
	}
	if function, ok := call["function"].(map[string]any); ok {
		if name, ok := function["name"].(string); ok && name != "" {
			partial.name = name
		}
		if arguments, ok := function["arguments"].(string); ok {
			partial.arguments.WriteString(arguments)
		}
	}
}

func (a *openAIToolAssembly) finish() ([]ProviderToolCall, *attemptFailure) {
	calls := make([]ProviderToolCall, 0, len(a.order))
	for _, index := range a.order {
		partial := a.calls[index]
		if partial.id == "" || partial.name == "" {
			return nil, &attemptFailure{err: &ProviderError{Kind: ProviderProtocol}}
		}
		calls = append(calls, ProviderToolCall{CallID: partial.id, Name: partial.name, Arguments: partial.arguments.String()})
	}
	return calls, nil
}
