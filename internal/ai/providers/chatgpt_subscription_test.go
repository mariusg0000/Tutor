package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"tutor-server/internal/ai/catalog"
	"tutor-server/internal/config"
)

func TestPKCEChallenge(t *testing.T) {
	got := pkceChallenge("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk")
	want := "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	if got != want {
		t.Fatalf("pkceChallenge = %q, want %q", got, want)
	}
}

func TestBuildInteractionRequestJSON(t *testing.T) {
	inputs := []ProviderInput{
		{Kind: "message", Message: &ProviderMessage{Role: ProviderRoleUser, Content: "hello"}},
	}
	tools := []ProviderToolDefinition{
		{Name: "read_code", Description: "Read code.", Parameters: json.RawMessage(`{"type":"object"}`)},
	}
	req := BuildInteractionRequestJSON("model-x", "instructions-y", inputs, tools)
	if req["tool_choice"] != "auto" {
		t.Fatalf("tool_choice = %v, want auto", req["tool_choice"])
	}
	if _, ok := req["reasoning"]; ok {
		t.Fatalf("request must not contain a reasoning key")
	}
	data, err := marshalRequestJSON(req)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	raw := string(data)
	ti := strings.Index(raw, `"tools"`)
	ii := strings.Index(raw, `"instructions"`)
	pi := strings.Index(raw, `"input"`)
	if ti < 0 || ii < 0 || pi < 0 {
		t.Fatalf("marshaled output missing keys: %s", raw)
	}
	if !(ti < ii && ii < pi) {
		t.Fatalf("key order wrong: tools=%d instructions=%d input=%d in %s", ti, ii, pi, raw)
	}
}

func TestToolDefinitions(t *testing.T) {
	provider := &ChatGptProvider{}
	tools := provider.ToolDefinitions()
	var readCode *ProviderToolDefinition
	var lessonDone *ProviderToolDefinition
	var readGraphics bool
	for i := range tools {
		switch tools[i].Name {
		case "read_code":
			readCode = &tools[i]
		case "lesson_done":
			lessonDone = &tools[i]
		case "read_graphics":
			readGraphics = true
		}
	}
	if readCode == nil {
		t.Fatalf("read_code tool missing")
	}
	if !readGraphics {
		t.Fatalf("read_graphics must be present with vision support")
	}
	if lessonDone == nil {
		t.Fatalf("lesson_done must always be present")
	}
	var params map[string]any
	if err := json.Unmarshal(readCode.Parameters, &params); err != nil {
		t.Fatalf("read_code parameters invalid: %v", err)
	}
	if _, ok := params["required"]; ok {
		t.Fatalf("read_code must have no required field")
	}

	var lp map[string]any
	if err := json.Unmarshal(lessonDone.Parameters, &lp); err != nil {
		t.Fatalf("lesson_done parameters invalid: %v", err)
	}
	props, _ := lp["properties"].(map[string]any)
	outcome, _ := props["outcome"].(map[string]any)
	enum, _ := outcome["enum"].([]any)
	if len(enum) != 2 || enum[0] != "success" || enum[1] != "partial" {
		t.Fatalf("lesson_done outcome enum = %v", enum)
	}
	required, _ := lp["required"].([]any)
	if len(required) != 2 || required[0] != "outcome" || required[1] != "summary" {
		t.Fatalf("lesson_done required = %v", required)
	}

	for _, tool := range TutorToolDefinitions(false) {
		if tool.Name == "read_graphics" {
			t.Fatalf("read_graphics must be absent without vision support")
		}
	}
}

func TestParseSSEResponse(t *testing.T) {
	p := &ChatGptProvider{FromLLMPath: t.TempDir() + "/from_llm.json"}
	body := strings.NewReader(
		"data: {\"type\":\"response.output_text.delta\",\"delta\":\"Hel\"}\n\n" +
			"data: {\"type\":\"response.output_text.delta\",\"delta\":\"lo\"}\n\n" +
			"data: {\"type\":\"response.completed\",\"response\":{\"usage\":{\"input_tokens\":10,\"output_tokens\":5,\"total_tokens\":15}}}\n\n" +
			"data: [DONE]\n\n",
	)
	var text strings.Builder
	completion, err := p.ParseSSEResponse(body, func(ev ProviderStreamEvent) error {
		if ev.Kind == EventTextDelta {
			text.WriteString(ev.Delta)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("ParseSSEResponse: %v", err)
	}
	if text.String() != "Hello" {
		t.Fatalf("accumulated text = %q, want Hello", text.String())
	}
	if completion.Usage.InputTokens == nil || *completion.Usage.InputTokens != 10 {
		t.Fatalf("input_tokens = %v, want 10", completion.Usage.InputTokens)
	}
	if completion.Usage.OutputTokens == nil || *completion.Usage.OutputTokens != 5 {
		t.Fatalf("output_tokens = %v, want 5", completion.Usage.OutputTokens)
	}
	if completion.Usage.TotalTokens == nil || *completion.Usage.TotalTokens != 15 {
		t.Fatalf("total_tokens = %v, want 15", completion.Usage.TotalTokens)
	}

	tooLong := strings.NewReader(
		"data: {\"type\":\"response.output_text.delta\",\"delta\":\"" + strings.Repeat("a", MAX_OUTPUT_CHARACTERS+1) + "\"}\n\n",
	)
	_, err = p.ParseSSEResponse(tooLong, func(ev ProviderStreamEvent) error { return nil })
	if err == nil {
		t.Fatalf("expected ResponseTooLong error")
	}
	if err.Error() != "provider response is too long" {
		t.Fatalf("error = %v, want provider response is too long", err)
	}
}

func TestParseUsage(t *testing.T) {
	usage, err := parseUsage(nil)
	if err != nil {
		t.Fatalf("parseUsage(nil): %v", err)
	}
	if usage.InputTokens != nil || usage.OutputTokens != nil || usage.TotalTokens != nil {
		t.Fatalf("parseUsage(nil) = %+v, want zero usage", usage)
	}

	_, err = parseUsage("not a map")
	providerErr, ok := err.(*ProviderError)
	if !ok || providerErr.Kind != ProviderProtocol {
		t.Fatalf("parseUsage(non-object) error = %v, want ProviderProtocol", err)
	}

	usage, err = parseUsage(map[string]any{
		"usage": map[string]any{
			"input_tokens":  float64(10),
			"output_tokens": float64(20),
			"total_tokens":  float64(30),
		},
	})
	if err != nil {
		t.Fatalf("parseUsage(valid): %v", err)
	}
	if usage.InputTokens == nil || *usage.InputTokens != 10 {
		t.Fatalf("input_tokens = %v, want 10", usage.InputTokens)
	}
	if usage.OutputTokens == nil || *usage.OutputTokens != 20 {
		t.Fatalf("output_tokens = %v, want 20", usage.OutputTokens)
	}
	if usage.TotalTokens == nil || *usage.TotalTokens != 30 {
		t.Fatalf("total_tokens = %v, want 30", usage.TotalTokens)
	}
}

func newOpenAITestProvider(t *testing.T, endpoint string) *OpenAICompatibleProvider {
	t.Helper()
	provider, err := NewOpenAICompatible(&config.AIConfig{
		Provider:        config.AIProviderOpenCodeGo,
		Model:           "model-x",
		DailyTokenLimit: 100,
		APIKeys:         map[string]string{config.AIProviderOpenCodeGo: "secret"},
	}, catalog.New(nil, nil))
	if err != nil {
		t.Fatalf("NewOpenAICompatible: %v", err)
	}
	typed := provider.(*OpenAICompatibleProvider)
	typed.baseURL = endpoint
	return typed
}

func newCommandCodeTestProvider(t *testing.T, endpoint string) *OpenAICompatibleProvider {
	t.Helper()
	provider, err := NewOpenAICompatible(&config.AIConfig{
		Provider:        config.AIProviderCommandCode,
		Model:           "model-x",
		DailyTokenLimit: 100,
		APIKeys:         map[string]string{config.AIProviderCommandCode: "secret"},
	}, catalog.New(nil, nil))
	if err != nil {
		t.Fatalf("NewOpenAICompatible: %v", err)
	}
	typed := provider.(*OpenAICompatibleProvider)
	typed.baseURL = endpoint
	return typed
}

func TestOpenAICompatibleOpenCodeGoSessionHeaders(t *testing.T) {
	var userAgent, session string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userAgent = r.Header.Get("User-Agent")
		session = r.Header.Get("x-opencode-session")
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"Hi"}}]}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	provider := newOpenAITestProvider(t, server.URL)
	var text strings.Builder
	_, err := provider.StreamInteraction("ses-123", "model-x", "be brief", nil, func(ev ProviderStreamEvent) error {
		if ev.Kind == EventTextDelta {
			text.WriteString(ev.Delta)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("StreamInteraction: %v", err)
	}
	if userAgent != clientUserAgent {
		t.Fatalf("User-Agent = %q, want %q", userAgent, clientUserAgent)
	}
	if session != "ses-123" {
		t.Fatalf("x-opencode-session = %q, want ses-123", session)
	}
	if text.String() != "Hi" {
		t.Fatalf("text = %q, want Hi", text.String())
	}
}

func TestOpenAICompatibleOpenCodeGoAnalysisHeaders(t *testing.T) {
	var userAgent, session string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userAgent = r.Header.Get("User-Agent")
		session = r.Header.Get("x-opencode-session")
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"achievements"}}]}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	provider := newOpenAITestProvider(t, server.URL)
	if _, err := provider.AnalyzeLesson("lesson transcript"); err != nil {
		t.Fatalf("AnalyzeLesson: %v", err)
	}
	if userAgent != clientUserAgent {
		t.Fatalf("User-Agent = %q, want %q", userAgent, clientUserAgent)
	}
	if !strings.HasPrefix(session, "tutor-analysis-") {
		t.Fatalf("x-opencode-session = %q, want tutor-analysis- prefix", session)
	}
}

func TestOpenAICompatibleCommandCodeOmitsSessionHeader(t *testing.T) {
	var present bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, present = r.Header["X-Opencode-Session"]
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	provider := newCommandCodeTestProvider(t, server.URL)
	if _, err := provider.StreamInteraction("ses-123", "model-x", "x", nil, func(ev ProviderStreamEvent) error { return nil }); err != nil {
		t.Fatalf("StreamInteraction: %v", err)
	}
	if present {
		t.Fatalf("CommandCode request must not carry x-opencode-session")
	}
}

func TestOpenAICompatibleStreamInteraction(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer secret" {
			t.Errorf("Authorization = %q", got)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		records := []string{
			`{"choices":[{"delta":{"content":"Hel"}}]}`,
			`{"choices":[{"delta":{"content":"lo"}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"read_code","arguments":"{\"line_start\":"}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"1}"}}]}}]}`,
			`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`,
			`[DONE]`,
		}
		for _, record := range records {
			fmt.Fprintf(w, "data: %s\n\n", record)
		}
	}))
	defer server.Close()

	provider := newOpenAITestProvider(t, server.URL)
	var text strings.Builder
	var call *ProviderToolCall
	completion, err := provider.StreamInteraction("ses-test", "model-x", "be brief", []ProviderInput{
		{Kind: "message", Message: &ProviderMessage{Role: ProviderRoleUser, Content: "hello"}},
	}, func(ev ProviderStreamEvent) error {
		if ev.Kind == EventTextDelta {
			text.WriteString(ev.Delta)
		}
		if ev.Kind == EventFunctionCall {
			call = ev.Call
		}
		return nil
	})
	if err != nil {
		t.Fatalf("StreamInteraction: %v", err)
	}
	if text.String() != "Hello" {
		t.Fatalf("text = %q, want Hello", text.String())
	}
	if call == nil || call.CallID != "call_1" || call.Name != "read_code" || call.Arguments != `{"line_start":1}` {
		t.Fatalf("call = %+v", call)
	}
	if len(completion.ToolCalls) != 1 || completion.ToolCalls[0].Arguments != `{"line_start":1}` {
		t.Fatalf("completion calls = %+v", completion.ToolCalls)
	}
	if completion.Usage.InputTokens == nil || *completion.Usage.InputTokens != 10 {
		t.Fatalf("input tokens = %v", completion.Usage.InputTokens)
	}
	if completion.Usage.OutputTokens == nil || *completion.Usage.OutputTokens != 5 {
		t.Fatalf("output tokens = %v", completion.Usage.OutputTokens)
	}
	if completion.Usage.TotalTokens == nil || *completion.Usage.TotalTokens != 15 {
		t.Fatalf("total tokens = %v", completion.Usage.TotalTokens)
	}
}

func TestOpenAICompatibleRequestShape(t *testing.T) {
	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &captured)
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	provider := newOpenAITestProvider(t, server.URL)
	_, err := provider.StreamInteraction("ses-test", "model-x", "system text", []ProviderInput{
		{Kind: "message", Message: &ProviderMessage{Role: ProviderRoleAssistant, Content: "thinking"}},
		{Kind: "function_call", Call: &ProviderToolCall{CallID: "call_1", Name: "read_code", Arguments: `{"line_start":1,"line_end":2}`}},
		{Kind: "function_call_output", Result: &ProviderToolResult{CallID: "call_1", Output: "1 | print(1)"}},
		{Kind: "message", Message: &ProviderMessage{Role: ProviderRoleUser, Content: "hi"}},
	}, func(ev ProviderStreamEvent) error { return nil })
	if err != nil {
		t.Fatalf("StreamInteraction: %v", err)
	}
	if captured["model"] != "model-x" {
		t.Fatalf("model = %v", captured["model"])
	}
	if captured["tool_choice"] != "auto" || captured["parallel_tool_calls"] != false {
		t.Fatalf("tool settings = %v / %v", captured["tool_choice"], captured["parallel_tool_calls"])
	}
	streamOptions, _ := captured["stream_options"].(map[string]any)
	if streamOptions["include_usage"] != true {
		t.Fatalf("stream_options = %v", streamOptions)
	}
	if _, ok := captured["tools"].([]any); !ok {
		t.Fatalf("tools missing")
	}
	messages, _ := captured["messages"].([]any)
	if len(messages) != 4 {
		t.Fatalf("messages length = %d, want 4", len(messages))
	}
	system, _ := messages[0].(map[string]any)
	if system["role"] != "system" || system["content"] != "system text" {
		t.Fatalf("system message = %v", system)
	}
	assistant, _ := messages[1].(map[string]any)
	if assistant["role"] != "assistant" || assistant["content"] != "thinking" {
		t.Fatalf("assistant message = %v", assistant)
	}
	calls, _ := assistant["tool_calls"].([]any)
	if len(calls) != 1 {
		t.Fatalf("assistant tool_calls = %v", calls)
	}
	tool, _ := messages[2].(map[string]any)
	if tool["role"] != "tool" || tool["tool_call_id"] != "call_1" || tool["content"] != "1 | print(1)" {
		t.Fatalf("tool message = %v", tool)
	}
	user, _ := messages[3].(map[string]any)
	if user["role"] != "user" || user["content"] != "hi" {
		t.Fatalf("user message = %v", user)
	}
}

func TestOpenAICompatibleVisionRequestShape(t *testing.T) {
	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &captured)
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"a red square"}}]}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	provider := newOpenAITestProvider(t, server.URL)
	result, err := provider.AnalyzeVision("what is shown", "abc")
	if err != nil {
		t.Fatalf("AnalyzeVision: %v", err)
	}
	if result.Text != "a red square" {
		t.Fatalf("text = %q", result.Text)
	}
	if _, ok := captured["tools"]; ok {
		t.Fatalf("vision request must not include tools")
	}
	messages, _ := captured["messages"].([]any)
	if len(messages) != 2 {
		t.Fatalf("messages length = %d, want 2", len(messages))
	}
	system, _ := messages[0].(map[string]any)
	if system["content"] != VISION_INSTRUCTIONS {
		t.Fatalf("system content = %v", system["content"])
	}
	user, _ := messages[1].(map[string]any)
	content, _ := user["content"].([]any)
	if len(content) != 2 {
		t.Fatalf("user content = %v", content)
	}
	textPart, _ := content[0].(map[string]any)
	if textPart["type"] != "text" || textPart["text"] != "what is shown" {
		t.Fatalf("text part = %v", textPart)
	}
	imagePart, _ := content[1].(map[string]any)
	imageURL, _ := imagePart["image_url"].(map[string]any)
	if imagePart["type"] != "image_url" || imageURL["url"] != "data:image/png;base64,abc" {
		t.Fatalf("image part = %v", imagePart)
	}
}

func TestOpenAICompatibleLessonRequestShape(t *testing.T) {
	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &captured)
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"achievements"}}]}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	provider := newOpenAITestProvider(t, server.URL)
	if _, err := provider.AnalyzeLesson("lesson transcript"); err != nil {
		t.Fatalf("AnalyzeLesson: %v", err)
	}
	if _, ok := captured["tools"]; ok {
		t.Fatalf("lesson request must not include tools")
	}
	messages, _ := captured["messages"].([]any)
	if len(messages) != 2 {
		t.Fatalf("messages length = %d, want 2", len(messages))
	}
	system, _ := messages[0].(map[string]any)
	if system["content"] != ANALYSIS_INSTRUCTIONS {
		t.Fatalf("system content = %v", system["content"])
	}
	user, _ := messages[1].(map[string]any)
	if user["content"] != "lesson transcript" {
		t.Fatalf("user content = %v", user["content"])
	}
}

func TestOpenAICompatibleAuthenticationError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	provider := newOpenAITestProvider(t, server.URL)
	_, err := provider.StreamInteraction("ses-test", "model-x", "x", nil, func(ev ProviderStreamEvent) error { return nil })
	var providerErr *ProviderError
	if !errors.As(err, &providerErr) || providerErr.Kind != ProviderAuthenticationRequired {
		t.Fatalf("error = %v, want ProviderAuthenticationRequired", err)
	}
}

func TestOpenAICompatibleRetriesBeforeEvent(t *testing.T) {
	var attempts int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&attempts, 1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"ok"}}]}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	provider := newOpenAITestProvider(t, server.URL)
	var text strings.Builder
	_, err := provider.StreamInteraction("ses-test", "model-x", "x", nil, func(ev ProviderStreamEvent) error {
		if ev.Kind == EventTextDelta {
			text.WriteString(ev.Delta)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("StreamInteraction: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
	if text.String() != "ok" {
		t.Fatalf("text = %q", text.String())
	}
}

func TestOpenAICompatibleNoRetryAfterEvent(t *testing.T) {
	var attempts int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&attempts, 1)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"partial"}}]}`+"\n\n")
		w.(http.Flusher).Flush()
		if hijacker, ok := w.(http.Hijacker); ok {
			conn, _, _ := hijacker.Hijack()
			conn.Close()
		}
	}))
	defer server.Close()

	provider := newOpenAITestProvider(t, server.URL)
	_, err := provider.StreamInteraction("ses-test", "model-x", "x", nil, func(ev ProviderStreamEvent) error { return nil })
	if err == nil {
		t.Fatalf("expected an error after the stream broke")
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
}

func TestOpenAICompatibleOutputCeiling(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		payload, _ := json.Marshal(map[string]any{
			"choices": []any{map[string]any{"delta": map[string]any{"content": strings.Repeat("a", MAX_OUTPUT_CHARACTERS+1)}}},
		})
		fmt.Fprintf(w, "data: %s\n\n", payload)
	}))
	defer server.Close()

	provider := newOpenAITestProvider(t, server.URL)
	_, err := provider.StreamInteraction("ses-test", "model-x", "x", nil, func(ev ProviderStreamEvent) error { return nil })
	var providerErr *ProviderError
	if !errors.As(err, &providerErr) || providerErr.Kind != ProviderResponseTooLong {
		t.Fatalf("error = %v, want ProviderResponseTooLong", err)
	}
}

func TestOpenAICompatibleContextCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	provider := newOpenAITestProvider(t, server.URL)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := provider.interact(ctx, "ses-test", "model-x", "x", nil, func(ev ProviderStreamEvent) error { return nil })
	var providerErr *ProviderError
	if !errors.As(err, &providerErr) || providerErr.Kind != ProviderCancelled {
		t.Fatalf("error = %v, want ProviderCancelled", err)
	}
}
