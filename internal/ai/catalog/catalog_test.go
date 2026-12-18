package catalog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"tutor-server/internal/config"
)

// rewriteTransport redirects the provider's fixed catalog URLs to the test
// server while preserving the request path.
type rewriteTransport struct {
	target *url.URL
}

func (t rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = t.target.Scheme
	clone.URL.Host = t.target.Host
	return http.DefaultTransport.RoundTrip(clone)
}

func testService(t *testing.T, server *httptest.Server, chatGpt func() ([]string, error)) *Service {
	t.Helper()
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse server URL: %v", err)
	}
	return New(&http.Client{Transport: rewriteTransport{target: target}}, chatGpt)
}

func TestDefaultBaseURL(t *testing.T) {
	if got := DefaultBaseURL(config.AIProviderOpenCodeGo); got != "https://opencode.ai/inference/go/openai/v1" {
		t.Fatalf("opencode_go base URL = %q", got)
	}
	if got := DefaultBaseURL(config.AIProviderCommandCode); got != "https://api.commandcode.ai/provider/v1" {
		t.Fatalf("commandcode base URL = %q", got)
	}
	if got := DefaultBaseURL(config.AIProviderChatGpt); got != "" {
		t.Fatalf("chatgpt base URL = %q, want empty", got)
	}
}

func TestOpenCodeGoFiltering(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[
			{"id":"chat-vision","name":"Chat Vision","type":"chat","api":{"chat-completions":{"base_url":"https://custom.example/v1"}},"capabilities":{"tools":{"supported":true}},"modalities":{"input":["text","image/png"]},"limit":{"context":200000,"output":8192}},
			{"id":"embed","name":"Embed","type":"embedding","api":{"chat-completions":{"base_url":"https://custom.example/v1"}},"capabilities":{"tools":{"supported":true}},"modalities":{"input":["text"]},"limit":{"context":1,"output":1}},
			{"id":"anthropic-only","name":"Anthropic","type":"chat","api":{"messages":{"base_url":"https://custom.example/v1"}},"capabilities":{"tools":{"supported":true}},"modalities":{"input":["text"]},"limit":{"context":1,"output":1}},
			{"id":"no-tools","name":"No Tools","type":"chat","api":{"chat-completions":{"base_url":"https://custom.example/v1"}},"capabilities":{"tools":{"supported":false}},"modalities":{"input":["text"]},"limit":{"context":1,"output":1}},
			{"id":"chat-text","name":"","type":"chat","api":{"chat-completions":{"base_url":"https://custom.example/v1"}},"modalities":{"input":["text"]},"limit":{"context":1000,"output":100}}
		]}`))
	}))
	defer server.Close()

	service := testService(t, server, nil)
	models, err := service.List(context.Background(), config.AIProviderOpenCodeGo)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(models) != 2 {
		t.Fatalf("models = %d, want 2: %+v", len(models), models)
	}
	if models[0].ID != "chat-vision" || models[0].Name != "Chat Vision" || models[0].BaseURL != "https://custom.example/v1" {
		t.Fatalf("first model = %+v", models[0])
	}
	if models[0].ContextLimit != 200000 || models[0].OutputLimit != 8192 || !models[0].SupportsTools || !models[0].SupportsVision {
		t.Fatalf("first model capabilities = %+v", models[0])
	}
	if models[1].ID != "chat-text" || models[1].Name != "chat-text" || !models[1].SupportsTools {
		t.Fatalf("second model = %+v", models[1])
	}
}

func TestCommandCodeFiltering(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[
			{"id":"chat-model","name":"Chat Model","supported_endpoints":["/chat/completions"],"context_length":200000},
			{"id":"messages-model","name":"Messages Model","supported_endpoints":["/messages"],"context_length":100000}
		]}`))
	}))
	defer server.Close()

	service := testService(t, server, nil)
	models, err := service.List(context.Background(), config.AIProviderCommandCode)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(models) != 1 {
		t.Fatalf("models = %d, want 1", len(models))
	}
	model := models[0]
	if model.ID != "chat-model" || model.BaseURL != commandCodeBaseURL || model.ContextLimit != 200000 || !model.SupportsTools || !model.SupportsVision {
		t.Fatalf("model = %+v", model)
	}
}

func TestChatGptDelegation(t *testing.T) {
	service := New(nil, func() ([]string, error) { return []string{"gpt-5", "gpt-5-mini"}, nil })
	models, err := service.List(context.Background(), config.AIProviderChatGpt)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(models) != 2 || models[0].ID != "gpt-5" || models[0].BaseURL != "" || !models[0].SupportsTools || !models[0].SupportsVision {
		t.Fatalf("models = %+v", models)
	}
}

func TestCacheReuseWithinTTL(t *testing.T) {
	var requests int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		_, _ = w.Write([]byte(`{"data":[{"id":"m","name":"M","type":"chat","api":{"chat-completions":{"base_url":"https://x"}},"modalities":{"input":["text"]},"limit":{"context":1,"output":1}}]}`))
	}))
	defer server.Close()

	service := testService(t, server, nil)
	for i := 0; i < 3; i++ {
		if _, err := service.List(context.Background(), config.AIProviderOpenCodeGo); err != nil {
			t.Fatalf("List: %v", err)
		}
	}
	if requests != 1 {
		t.Fatalf("requests = %d, want 1", requests)
	}
}

func TestStaleFallbackAfterFailedRefresh(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	service := testService(t, server, nil)
	service.entries[config.AIProviderOpenCodeGo] = cacheEntry{
		models:  []Model{{ID: "stale", Name: "Stale"}},
		fetched: time.Now().Add(-time.Hour),
	}
	models, err := service.List(context.Background(), config.AIProviderOpenCodeGo)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(models) != 1 || models[0].ID != "stale" {
		t.Fatalf("models = %+v", models)
	}
}

func TestStatusMapping(t *testing.T) {
	cases := []struct {
		status int
		kind   ErrorKind
	}{
		{http.StatusUnauthorized, ErrorAuthenticationRequired},
		{http.StatusForbidden, ErrorAuthenticationRequired},
		{http.StatusInternalServerError, ErrorUnavailable},
	}
	for _, tc := range cases {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
		}))
		service := testService(t, server, nil)
		_, err := service.List(context.Background(), config.AIProviderOpenCodeGo)
		server.Close()
		catalogErr, ok := err.(*Error)
		if !ok || catalogErr.Kind != tc.kind {
			t.Fatalf("status %d error = %v, want kind %d", tc.status, err, tc.kind)
		}
	}
}

func TestMalformedPayloadAndEmptyList(t *testing.T) {
	for _, body := range []string{"not json", `{"data":[]}`} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(body))
		}))
		service := testService(t, server, nil)
		_, err := service.List(context.Background(), config.AIProviderOpenCodeGo)
		server.Close()
		catalogErr, ok := err.(*Error)
		if !ok || catalogErr.Kind != ErrorProtocol {
			t.Fatalf("body %q error = %v, want ErrorProtocol", body, err)
		}
	}
}

func TestSupportsVisionUsesCacheOnly(t *testing.T) {
	service := New(nil, nil)
	if !service.SupportsVision(config.AIProviderOpenCodeGo, "unknown") {
		t.Fatalf("unknown provider must count as vision-supported")
	}
	service.entries[config.AIProviderOpenCodeGo] = cacheEntry{models: []Model{
		{ID: "vision", SupportsVision: true},
		{ID: "text", SupportsVision: false},
	}}
	if !service.SupportsVision(config.AIProviderOpenCodeGo, "vision") {
		t.Fatalf("vision model must be supported")
	}
	if service.SupportsVision(config.AIProviderOpenCodeGo, "text") {
		t.Fatalf("text model must not be supported")
	}
	if !service.SupportsVision(config.AIProviderOpenCodeGo, "missing") {
		t.Fatalf("unknown model must count as supported")
	}
}
