package conversations

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"tutor-server/internal/achievements"
	ai "tutor-server/internal/ai/providers"
	"tutor-server/internal/auth"
	"tutor-server/internal/errorutil"
	"tutor-server/internal/learning"
	"tutor-server/internal/project_context"
	"tutor-server/internal/projects"
	"tutor-server/internal/usage"
	"tutor-server/internal/users"
)

const (
	MAX_EVIDENCE_CHARACTERS     = 8000
	MAX_CODE_CHANGE_CHARACTERS  = 8000
	MAX_DIAGNOSTIC_CHARACTERS   = 1000
	MAX_TOOL_TEXT               = 20000
	MAX_PNG_BASE64              = 2000000
	MAX_PNG_BYTES               = 1500000
	TOOL_WAIT                   = 30 * time.Second
	LESSON_TRANSCRIPT_BUDGET    = 40000
	LESSON_TRANSCRIPT_BLOCK_CAP = 4000
	evidenceTextTotalLimit      = MAX_EVIDENCE_CHARACTERS + MAX_CODE_CHANGE_CHARACTERS + MAX_DIAGNOSTIC_CHARACTERS + 256
)

// PNG_SIGNATURE is the fixed PNG file signature required of read_graphics
// results.
var PNG_SIGNATURE = []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}

// LearnerChatRequest is a normal learner chat turn.
type LearnerChatRequest struct {
	ProjectID          int64  `json:"project_id"`
	RequestID          string `json:"request_id"`
	UserMessageID      string `json:"user_message_id"`
	AssistantMessageID string `json:"assistant_message_id"`
	Text               string `json:"text"`
}

// ExecutionEvidenceRequest is an automatic run/step evidence turn.
type ExecutionEvidenceRequest struct {
	Type               string  `json:"type"`
	ProjectID          int64   `json:"project_id"`
	RequestID          string  `json:"request_id"`
	UserMessageID      string  `json:"user_message_id"`
	AssistantMessageID string  `json:"assistant_message_id"`
	AttemptID          string  `json:"attempt_id"`
	Status             string  `json:"status"`
	DiagnosticLine     *int64  `json:"diagnostic_line"`
	DiagnosticMessage  *string `json:"diagnostic_message"`
	ConsoleText        string  `json:"console_text"`
	CodeChange         string  `json:"code_change"`
}

// SessionOpeningRequest is an automatic opening turn for a new session.
type SessionOpeningRequest struct {
	Type               string `json:"type"`
	ProjectID          int64  `json:"project_id"`
	RequestID          string `json:"request_id"`
	UserMessageID      string `json:"user_message_id"`
	AssistantMessageID string `json:"assistant_message_id"`
}

// ChatRequest is the dispatched union of the three request shapes.
type ChatRequest struct {
	Kind              string
	Learner           *LearnerChatRequest
	ExecutionEvidence *ExecutionEvidenceRequest
	SessionOpening    *SessionOpeningRequest
}

// Correlation carries the four browser correlation identifiers.
type Correlation struct {
	ProjectID          int64
	RequestID          string
	UserMessageID      string
	AssistantMessageID string
}

// Correlation returns the request's correlation identifiers.
func (r ChatRequest) Correlation() Correlation {
	switch r.Kind {
	case "execution_evidence":
		return Correlation{ProjectID: r.ExecutionEvidence.ProjectID, RequestID: r.ExecutionEvidence.RequestID, UserMessageID: r.ExecutionEvidence.UserMessageID, AssistantMessageID: r.ExecutionEvidence.AssistantMessageID}
	case "session_opening":
		return Correlation{ProjectID: r.SessionOpening.ProjectID, RequestID: r.SessionOpening.RequestID, UserMessageID: r.SessionOpening.UserMessageID, AssistantMessageID: r.SessionOpening.AssistantMessageID}
	default:
		return Correlation{ProjectID: r.Learner.ProjectID, RequestID: r.Learner.RequestID, UserMessageID: r.Learner.UserMessageID, AssistantMessageID: r.Learner.AssistantMessageID}
	}
}

// Automatic reports whether the request is an automatic execution-evidence
// turn.
func (r ChatRequest) Automatic() bool { return r.Kind == "execution_evidence" }

// IsSessionOpening reports whether the request is an automatic opening turn.
func (r ChatRequest) IsSessionOpening() bool { return r.Kind == "session_opening" }

// Text returns the user-visible text for the request.
func (r ChatRequest) Text() string {
	switch r.Kind {
	case "execution_evidence":
		ev := r.ExecutionEvidence
		return EvidenceText(ev.Status, ev.DiagnosticLine, ev.DiagnosticMessage, ev.ConsoleText, ev.CodeChange)
	case "session_opening":
		return ""
	default:
		return r.Learner.Text
	}
}

// parseRequest decodes the body into the correct request shape based on its
// type and attempt_id fields.
func parseRequest(body []byte) (ChatRequest, error) {
	var probe struct {
		Type      string `json:"type"`
		AttemptID string `json:"attempt_id"`
	}
	if err := json.Unmarshal(body, &probe); err != nil {
		return ChatRequest{}, err
	}
	switch {
	case probe.Type == "session_opening":
		var r SessionOpeningRequest
		if err := decodeStrict(body, &r); err != nil {
			return ChatRequest{}, err
		}
		return ChatRequest{Kind: "session_opening", SessionOpening: &r}, nil
	case probe.Type == "execution_evidence" || probe.AttemptID != "":
		var r ExecutionEvidenceRequest
		if err := decodeStrict(body, &r); err != nil {
			return ChatRequest{}, err
		}
		return ChatRequest{Kind: "execution_evidence", ExecutionEvidence: &r}, nil
	default:
		var r LearnerChatRequest
		if err := decodeStrict(body, &r); err != nil {
			return ChatRequest{}, err
		}
		return ChatRequest{Kind: "learner", Learner: &r}, nil
	}
}

func decodeStrict(body []byte, dst any) error {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	if decoder.More() {
		return errors.New("trailing data")
	}
	return nil
}

func validUUID(s string) bool {
	id, err := uuid.Parse(s)
	if err != nil {
		return false
	}
	return id != uuid.Nil
}

// ValidateRequest checks the request shape, correlation, and length bounds.
func ValidateRequest(req ChatRequest) error {
	corr := req.Correlation()
	if corr.ProjectID <= 0 || !validUUID(corr.RequestID) || !validUUID(corr.UserMessageID) || !validUUID(corr.AssistantMessageID) {
		return errors.New("invalid")
	}
	if corr.RequestID == corr.UserMessageID || corr.RequestID == corr.AssistantMessageID || corr.UserMessageID == corr.AssistantMessageID {
		return errors.New("invalid")
	}
	switch req.Kind {
	case "learner":
		if req.Learner.Text == "" || utf8.RuneCountInString(req.Learner.Text) > 8000 {
			return errors.New("invalid")
		}
	case "execution_evidence":
		ev := req.ExecutionEvidence
		if ev.Type != "" && ev.Type != "execution_evidence" {
			return errors.New("invalid")
		}
		if !validUUID(ev.AttemptID) {
			return errors.New("invalid")
		}
		switch ev.Status {
		case "completed", "syntax-error", "runtime-error", "limit-error", "cancelled":
		default:
			return errors.New("invalid")
		}
		if utf8.RuneCountInString(ev.ConsoleText) > MAX_EVIDENCE_CHARACTERS {
			return errors.New("invalid")
		}
		if utf8.RuneCountInString(ev.CodeChange) > MAX_CODE_CHANGE_CHARACTERS {
			return errors.New("invalid")
		}
		if ev.DiagnosticMessage != nil && utf8.RuneCountInString(*ev.DiagnosticMessage) > MAX_DIAGNOSTIC_CHARACTERS {
			return errors.New("invalid")
		}
		if ev.DiagnosticLine != nil && (*ev.DiagnosticLine < 1 || *ev.DiagnosticLine > 1000000) {
			return errors.New("invalid")
		}
		if utf8.RuneCountInString(EvidenceText(ev.Status, ev.DiagnosticLine, ev.DiagnosticMessage, ev.ConsoleText, ev.CodeChange)) > evidenceTextTotalLimit {
			return errors.New("invalid")
		}
	case "session_opening":
		if req.SessionOpening.Type != "session_opening" {
			return errors.New("invalid")
		}
	}
	return nil
}

// EvidenceText renders the learner-facing execution evidence text.
func EvidenceText(status string, line *int64, message *string, consoleText, codeChange string) string {
	if codeChange == "" {
		if line == nil && message == nil {
			return "I ran the code. This is the console output:\n" + consoleText
		}
		var sb strings.Builder
		sb.WriteString("I ran the code. The run ended with an error")
		if line != nil {
			fmt.Fprintf(&sb, " on line %d", *line)
		}
		if message != nil {
			sb.WriteString(": ")
			sb.WriteString(*message)
		}
		sb.WriteString(".\nThis is the console output:\n")
		sb.WriteString(consoleText)
		return sb.String()
	}
	var sb strings.Builder
	sb.WriteString("I ran the code.")
	if line != nil || message != nil {
		sb.WriteString(" The run ended with an error")
		if line != nil {
			fmt.Fprintf(&sb, " on line %d", *line)
		}
		if message != nil {
			sb.WriteString(": ")
			sb.WriteString(*message)
		}
		sb.WriteString(".")
	}
	sb.WriteString("\n")
	sb.WriteString(codeChange)
	sb.WriteString("\nThis is the console output:\n")
	sb.WriteString(consoleText)
	return sb.String()
}

// PendingTool is one browser tool round waiting for its result.
type PendingTool struct {
	UserID      int64
	Correlation Correlation
	Call        ai.ProviderToolCall
	Result      chan ValidatedToolResult
}

// pendingTools holds the in-flight browser tool rounds keyed by request_id.
var pendingTools sync.Map

// ValidatedToolResult is a validated browser tool result.
type ValidatedToolResult struct {
	Kind      string
	Text      string
	PNGBase64 string
}

// ToolResultValue validates a browser tool result against the expected tool.
func ToolResultValue(value json.RawMessage, expectedName string) (ValidatedToolResult, error) {
	if expectedName == "read_graphics" {
		var encoded string
		var s string
		if err := json.Unmarshal(value, &s); err == nil {
			encoded = s
		} else {
			var obj struct {
				Base64 string `json:"base64"`
			}
			if err := json.Unmarshal(value, &obj); err != nil || obj.Base64 == "" {
				return ValidatedToolResult{}, errors.New("invalid")
			}
			encoded = obj.Base64
		}
		if encoded == "" || len(encoded) > MAX_PNG_BASE64 {
			return ValidatedToolResult{}, errors.New("invalid")
		}
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return ValidatedToolResult{}, errors.New("invalid")
		}
		if len(decoded) > MAX_PNG_BYTES || !bytes.HasPrefix(decoded, PNG_SIGNATURE) {
			return ValidatedToolResult{}, errors.New("invalid")
		}
		return ValidatedToolResult{Kind: "graphics", PNGBase64: encoded}, nil
	}
	if expectedName != "read_code" && expectedName != "run_code" && expectedName != "propose_code_edit" {
		return ValidatedToolResult{}, errors.New("invalid")
	}
	var text string
	var s string
	if err := json.Unmarshal(value, &s); err == nil {
		text = s
	} else {
		var obj struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(value, &obj); err != nil {
			return ValidatedToolResult{}, errors.New("invalid")
		}
		text = obj.Text
	}
	if utf8.RuneCountInString(text) > MAX_TOOL_TEXT {
		return ValidatedToolResult{}, errors.New("invalid")
	}
	return ValidatedToolResult{Kind: "text", Text: text}, nil
}

// Runtime is the narrow application surface the conversation handlers consume.
// It intentionally does not import internal/state.
type Runtime interface {
	Database() *sql.DB
	AIRuntime() *usage.AiRuntime
	LessonCatalog() *learning.LessonCatalog
	UserProfile(username string) (*users.UserProfile, bool)
	CookieSecure() bool
}

func requireAuth(runtime Runtime, w http.ResponseWriter, r *http.Request) (*auth.AuthenticatedUser, bool) {
	user, err := auth.Authenticate(runtime.Database(), r)
	if err != nil {
		if err.Error() == "authentication_required" {
			errorutil.WriteError(w, http.StatusUnauthorized, "authentication_required")
		} else {
			log.Printf("chat: authenticate: %v", err)
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
		}
		return nil, false
	}
	return user, true
}

type toolResultRequest struct {
	ProjectID          int64           `json:"project_id"`
	RequestID          string          `json:"request_id"`
	UserMessageID      string          `json:"user_message_id"`
	AssistantMessageID string          `json:"assistant_message_id"`
	CallID             string          `json:"call_id"`
	ToolName           string          `json:"tool_name"`
	Result             json.RawMessage `json:"result"`
}

func toolResultHandler(runtime Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(runtime, w, r)
		if !ok {
			return
		}
		var request toolResultRequest
		if err := errorutil.ParseJSONBody(r, &request); err != nil {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_ai_request")
			return
		}
		if request.ProjectID <= 0 || !validUUID(request.RequestID) || !validUUID(request.UserMessageID) || !validUUID(request.AssistantMessageID) || request.CallID == "" || utf8.RuneCountInString(request.CallID) > 200 || request.ToolName == "" || utf8.RuneCountInString(request.ToolName) > 100 {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_ai_request")
			return
		}
		entryValue, ok := pendingTools.Load(request.RequestID)
		if !ok {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_ai_request")
			return
		}
		entry := entryValue.(*PendingTool)
		if entry.UserID != user.ID || entry.Correlation.ProjectID != request.ProjectID || entry.Correlation.UserMessageID != request.UserMessageID || entry.Correlation.AssistantMessageID != request.AssistantMessageID || entry.Call.CallID != request.CallID || entry.Call.Name != request.ToolName {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_ai_request")
			return
		}
		result, err := ToolResultValue(request.Result, entry.Call.Name)
		if err != nil {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_ai_request")
			return
		}
		pendingTools.Delete(request.RequestID)
		select {
		case entry.Result <- result:
			w.WriteHeader(http.StatusNoContent)
		default:
			errorutil.WriteError(w, http.StatusConflict, "server_error")
		}
	}
}

func chatHandler(runtime Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireAuth(runtime, w, r)
		if !ok {
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_ai_request")
			return
		}
		req, err := parseRequest(body)
		if err != nil {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_ai_request")
			return
		}
		if err := ValidateRequest(req); err != nil {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_ai_request")
			return
		}
		correlation := req.Correlation()
		ctx, err := project_context.LoadOwnerScoped(runtime.Database(), user.ID, correlation.ProjectID)
		if err != nil {
			if err.Error() == "not_found" {
				errorutil.WriteError(w, http.StatusNotFound, "project_not_found")
			} else {
				log.Printf("chat: load project context: %v", err)
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			}
			return
		}
		if req.IsSessionOpening() && len(ctx.Messages) > 0 {
			errorutil.WriteError(w, http.StatusConflict, "ai_opening_not_available")
			return
		}
		goals, err := projects.GoalsForUser(runtime.Database(), user.ID, correlation.ProjectID)
		if err != nil {
			if err.Error() == "not_found" {
				errorutil.WriteError(w, http.StatusNotFound, "project_not_found")
			} else {
				log.Printf("chat: load project goals: %v", err)
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			}
			return
		}
		provider := runtime.AIRuntime().Provider()
		if provider == nil {
			errorutil.WriteError(w, http.StatusServiceUnavailable, "ai_unavailable")
			return
		}
		configuredProfile, ok := runtime.UserProfile(user.Username)
		if !ok {
			log.Printf("chat: user profile missing: %v", errors.New("profile not found"))
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		profile := *configuredProfile
		profile.Language = user.Language
		lessonMarkdown, err := learning.RawMarkdownForProject(runtime.Database(), user.ID, correlation.ProjectID, runtime.LessonCatalog())
		if err != nil {
			log.Printf("chat: load lesson markdown: %v", err)
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		date := usage.LocalDate()
		currentTotal, err := usage.CurrentTotal(runtime.Database(), user.ID, date)
		if err != nil {
			log.Printf("chat: read usage total: %v", err)
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if currentTotal >= provider.DailyTokenLimit() {
			errorutil.WriteError(w, http.StatusTooManyRequests, "ai_limit_reached")
			return
		}
		release, err := runtime.AIRuntime().Reserve(user.ID)
		if err != nil {
			if errors.Is(err, usage.ErrRequestActive) {
				errorutil.WriteError(w, http.StatusConflict, "ai_request_active")
			} else {
				errorutil.WriteError(w, http.StatusServiceUnavailable, "ai_queue_full")
			}
			return
		}
		if !req.IsSessionOpening() {
			text := req.Text()
			if err := project_context.AppendUser(runtime.Database(), user.ID, correlation.ProjectID, text, correlation.UserMessageID); err != nil {
				release()
				errorutil.WriteError(w, http.StatusConflict, "ai_request_active")
				return
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		flusher, ok := w.(http.Flusher)
		if !ok {
			release()
			log.Printf("chat: response flusher unavailable: %v", errors.New("http.Flusher unavailable"))
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		flusher.Flush()
		RunChat(w, r, runtime, user, req, profile, goals, lessonMarkdown, "", ctx, release)
	}
}

// SendEvent writes one correlated SSE record and flushes, returning false on a
// write error.
func SendEvent(w http.ResponseWriter, flusher http.Flusher, correlation Correlation, payload map[string]any) bool {
	payload["project_id"] = correlation.ProjectID
	payload["request_id"] = correlation.RequestID
	payload["user_message_id"] = correlation.UserMessageID
	payload["assistant_message_id"] = correlation.AssistantMessageID
	data, err := json.Marshal(payload)
	if err != nil {
		return false
	}
	if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
		return false
	}
	if flusher != nil {
		flusher.Flush()
	}
	return true
}

var (
	errCancelled   = errors.New("cancelled")
	errUnavailable = errors.New("unavailable")
)

func isCancelled(err error) bool {
	var pe *ai.ProviderError
	return errors.As(err, &pe) && pe.Kind == ai.ProviderCancelled
}

func providerErrorCode(err error) string {
	var pe *ai.ProviderError
	if errors.As(err, &pe) {
		switch pe.Kind {
		case ai.ProviderAuthenticationRequired:
			return "provider_auth_required"
		case ai.ProviderResponseTooLong:
			return "response_too_long"
		default:
			return "provider_unavailable"
		}
	}
	return "provider_unavailable"
}

func isAllowedTool(name string) bool {
	switch name {
	case "read_code", "run_code", "propose_code_edit", "read_graphics", "lesson_done":
		return true
	}
	return false
}

func providerInputCharacters(inputs []ai.ProviderInput) int {
	total := 0
	for _, in := range inputs {
		switch in.Kind {
		case "message":
			if in.Message != nil {
				total += utf8.RuneCountInString(in.Message.Content)
			}
		case "function_call":
			if in.Call != nil {
				total += utf8.RuneCountInString(in.Call.Arguments)
			}
		case "function_call_output":
			if in.Result != nil {
				total += utf8.RuneCountInString(in.Result.Output)
			}
		}
	}
	return total
}

func strPtr(s string) *string { return &s }

func int64Ptr(v int64) *int64 { return &v }

func saturatingAdd(a, b int64) int64 {
	if b > 0 && a > math.MaxInt64-b {
		return math.MaxInt64
	}
	if b < 0 && a < math.MinInt64-b {
		return math.MinInt64
	}
	return a + b
}

func derefOrZero(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// UsageAccumulator aggregates token usage across one logical interaction.
type UsageAccumulator struct {
	InputTokens  int64
	OutputTokens int64
	TotalTokens  int64
	Estimated    bool
	Invoked      bool
}

// Completed records a successful provider interaction.
func (a *UsageAccumulator) Completed(usageInfo ai.ProviderUsage, input, output int) {
	inputTokens := usageInfo.InputTokens
	if inputTokens == nil {
		t := usage.EstimateTokens(input)
		inputTokens = &t
	}
	outputTokens := usageInfo.OutputTokens
	if outputTokens == nil {
		t := usage.EstimateTokens(output)
		outputTokens = &t
	}
	if usageInfo.InputTokens == nil || usageInfo.OutputTokens == nil || usageInfo.TotalTokens == nil {
		a.Estimated = true
	}
	a.InputTokens = saturatingAdd(a.InputTokens, max64(*inputTokens, 0))
	a.OutputTokens = saturatingAdd(a.OutputTokens, max64(*outputTokens, 0))
	a.TotalTokens = saturatingAdd(a.TotalTokens, usage.NormalizeTotal(derefOrZero(usageInfo.InputTokens), derefOrZero(usageInfo.OutputTokens), usageInfo.TotalTokens))
	a.Invoked = true
}

// Failed records a failed provider interaction with estimated tokens.
func (a *UsageAccumulator) Failed(input, output int) {
	inputTokens := usage.EstimateTokens(input)
	outputTokens := usage.EstimateTokens(output)
	a.InputTokens = saturatingAdd(a.InputTokens, inputTokens)
	a.OutputTokens = saturatingAdd(a.OutputTokens, outputTokens)
	a.TotalTokens = saturatingAdd(a.TotalTokens, inputTokens+outputTokens)
	a.Estimated = true
	a.Invoked = true
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// BuildLessonTranscript serializes the project context plus the trailing
// assistant tool round into a bounded lesson-analysis transcript.
func BuildLessonTranscript(ctx project_context.ProjectContext, outputText string, call ai.ProviderToolCall) string {
	messages := ctx.Messages
	appended := project_context.ContextMessage{Role: "assistant"}
	if outputText != "" {
		appended.Content = &outputText
	}
	appended.ToolCalls = []project_context.ContextToolCall{{CallID: call.CallID, Name: call.Name, Arguments: call.Arguments}}
	messages = append(messages, appended)

	var blocks []string
	for _, msg := range messages {
		block := serializeLessonTranscriptBlock(msg)
		if block != "" {
			blocks = append(blocks, block)
		}
	}
	var kept []string
	total := 0
	for i := len(blocks) - 1; i >= 0; i-- {
		separator := 0
		if len(kept) > 0 {
			separator = 2
		}
		candidate := total + utf8.RuneCountInString(blocks[i]) + separator
		if len(kept) == 0 || candidate <= LESSON_TRANSCRIPT_BUDGET {
			total = candidate
			kept = append(kept, blocks[i])
		} else {
			break
		}
	}
	omitted := len(blocks) - len(kept)
	for i, j := 0, len(kept)-1; i < j; i, j = i+1, j-1 {
		kept[i], kept[j] = kept[j], kept[i]
	}
	transcript := strings.Join(kept, "\n\n")
	if omitted > 0 {
		transcript = fmt.Sprintf("[%d earlier messages were omitted to stay within the size limit.]\n\n%s", omitted, transcript)
	}
	return transcript
}

func serializeLessonTranscriptBlock(msg project_context.ContextMessage) string {
	var block string
	switch msg.Role {
	case "user":
		content := ""
		if msg.Content != nil {
			content = *msg.Content
		}
		block = "Learner: " + content
	case "assistant":
		if msg.Content != nil && *msg.Content != "" {
			block = "Tutor: " + *msg.Content
		}
		for _, call := range msg.ToolCalls {
			if block != "" {
				block += "\n"
			}
			block += fmt.Sprintf("Tutor calls %s with arguments: %s", call.Name, call.Arguments)
		}
	case "tool":
		content := ""
		if msg.Content != nil {
			content = *msg.Content
		}
		block = fmt.Sprintf("Tool result %s: %s", msg.Name, content)
	}
	if utf8.RuneCountInString(block) > LESSON_TRANSCRIPT_BLOCK_CAP {
		truncated := string([]rune(block)[:LESSON_TRANSCRIPT_BLOCK_CAP])
		truncated += "\n[block truncated]"
		return truncated
	}
	return block
}

func waitForTool(w http.ResponseWriter, flusher http.Flusher, correlation Correlation, userID int64, call ai.ProviderToolCall, r *http.Request) (ValidatedToolResult, error) {
	entry := &PendingTool{
		UserID:      userID,
		Correlation: correlation,
		Call:        call,
		Result:      make(chan ValidatedToolResult, 1),
	}
	pendingTools.Store(correlation.RequestID, entry)
	if !SendEvent(w, flusher, correlation, map[string]any{"type": "tool_call", "call_id": call.CallID, "name": call.Name, "arguments": call.Arguments}) {
		pendingTools.Delete(correlation.RequestID)
		return ValidatedToolResult{}, errCancelled
	}
	select {
	case result := <-entry.Result:
		return result, nil
	case <-time.After(TOOL_WAIT):
		pendingTools.Delete(correlation.RequestID)
		return ValidatedToolResult{}, errUnavailable
	case <-r.Context().Done():
		pendingTools.Delete(correlation.RequestID)
		return ValidatedToolResult{}, errUnavailable
	}
}

type failureTuple struct {
	outcome string
	failure *string
}

// RunChat drives one correlated chat interaction to completion, streaming SSE
// events and recording one aggregate usage row.
func RunChat(w http.ResponseWriter, r *http.Request, runtime Runtime, user *auth.AuthenticatedUser, req ChatRequest, profile users.UserProfile, goals, lessonMarkdown, achievementsText string, ctx project_context.ProjectContext, release func()) {
	defer release()
	correlation := req.Correlation()
	sessionID := fmt.Sprintf("tutor-%d-%d", user.ID, correlation.ProjectID)
	flusher, _ := w.(http.Flusher)
	provider := runtime.AIRuntime().Provider()
	model := provider.Model()
	requestID := correlation.RequestID
	automatic := req.Automatic()
	var accumulated string
	var streamed strings.Builder
	var finalSpeechAvailable bool
	var aggregate UsageAccumulator
	phaseSent := false

	if !SendEvent(w, flusher, correlation, map[string]any{"type": "phase", "phase": "queued"}) {
		return
	}

	outcome := "completed"
	var failure *string

loop:
	for {
		date := usage.LocalDate()
		limit := provider.DailyTokenLimit()

		type permitResult struct {
			release func()
			err     error
		}
		permitCh := make(chan permitResult, 1)
		go func() {
			release, err := runtime.AIRuntime().AcquireProvider()
			permitCh <- permitResult{release, err}
		}()
		var permit func()
		select {
		case res := <-permitCh:
			if res.err != nil {
				outcome, failure = "failed", strPtr("ai_queue_timeout")
				break loop
			}
			permit = res.release
		case <-r.Context().Done():
			outcome, failure = "cancelled", nil
			break loop
		}

		currentTotal, err := usage.CurrentTotal(runtime.Database(), user.ID, date)
		if err != nil {
			permit()
			log.Printf("chat: read usage total during run: %v", err)
			outcome, failure = "failed", strPtr("server_error")
			break loop
		}
		if currentTotal+aggregate.TotalTokens >= limit {
			permit()
			outcome, failure = "failed", strPtr("ai_limit_reached")
			break loop
		}
		if !phaseSent {
			if !SendEvent(w, flusher, correlation, map[string]any{"type": "phase", "phase": "streaming"}) {
				permit()
				outcome, failure = "cancelled", nil
				break loop
			}
			phaseSent = true
		}
		freshCtx, err := project_context.LoadOwnerScoped(runtime.Database(), user.ID, correlation.ProjectID)
		if err != nil {
			permit()
			log.Printf("chat: reload project context: %v", err)
			outcome, failure = "failed", strPtr("server_error")
			break loop
		}
		freshAchievements, err := achievements.Load(runtime.Database(), user.ID)
		if err != nil {
			permit()
			log.Printf("chat: load achievements: %v", err)
			outcome, failure = "failed", strPtr("server_error")
			break loop
		}
		instructions, inputs, err := Build(profile, goals, lessonMarkdown, freshAchievements, freshCtx, req.IsSessionOpening())
		if err != nil {
			permit()
			log.Printf("chat: build provider input: %v", err)
			outcome, failure = "failed", strPtr("server_error")
			break loop
		}
		invocationInputChars := providerInputCharacters(inputs)

		eventCh := make(chan ai.ProviderStreamEvent, 32)
		type interactionResult struct {
			completion ai.ProviderCompletion
			err        error
		}
		done := make(chan interactionResult, 1)
		go func() {
			completion, err := provider.StreamInteraction(sessionID, model, instructions, inputs, func(ev ai.ProviderStreamEvent) error {
				select {
				case eventCh <- ev:
					return nil
				case <-r.Context().Done():
					return &ai.ProviderError{Kind: ai.ProviderCancelled}
				}
			})
			done <- interactionResult{completion, err}
		}()

		var output strings.Builder
		var tool *ai.ProviderToolCall
		var providerErr error
		var completion ai.ProviderCompletion
		interactionDone := false
		for !interactionDone {
			select {
			case ev := <-eventCh:
				switch ev.Kind {
				case ai.EventTextDelta:
					output.WriteString(ev.Delta)
					if !automatic {
						streamed.WriteString(ev.Delta)
						current := streamed.String()
						safe := current
						marker := "\n[tts_transcript]"
						if idx := strings.Index(current, marker); idx >= 0 {
							safe = current[:idx]
						} else {
							for n := 1; n < len(marker) && n <= len(current); n++ {
								if strings.HasSuffix(current, marker[:n]) {
									safe = current[:len(current)-n]
									break
								}
							}
						}
						if len(safe) > 0 {
							streamed.Reset()
							streamed.WriteString(current[len(safe):])
							if !SendEvent(w, flusher, correlation, map[string]any{"type": "text_delta", "delta": safe}) {
								providerErr = &ai.ProviderError{Kind: ai.ProviderCancelled}
								interactionDone = true
							}
						}
					}
				case ai.EventFunctionCall:
					if tool != nil {
						providerErr = &ai.ProviderError{Kind: ai.ProviderProtocol}
						interactionDone = true
					} else {
						tool = ev.Call
					}
				case ai.EventCompleted:
				}
			case res := <-done:
				completion = res.completion
				providerErr = res.err
				interactionDone = true
			case <-r.Context().Done():
				providerErr = &ai.ProviderError{Kind: ai.ProviderCancelled}
				interactionDone = true
			}
		}
		permit()

		outputText := output.String()
		if providerErr != nil {
			aggregate.Failed(invocationInputChars, utf8.RuneCountInString(outputText))
			if isCancelled(providerErr) {
				outcome, failure = "cancelled", nil
			} else {
				outcome, failure = "failed", strPtr(providerErrorCode(providerErr))
			}
			break loop
		}

		aggregate.Completed(completion.Usage, invocationInputChars, utf8.RuneCountInString(outputText))
		accumulated += outputText
		call := tool
		contextCalls := make([]project_context.ContextToolCall, 0, len(completion.ToolCalls))
		for _, c := range completion.ToolCalls {
			contextCalls = append(contextCalls, project_context.ContextToolCall{CallID: c.CallID, Name: c.Name, Arguments: c.Arguments})
		}
		messageID := ""
		if call == nil {
			messageID = correlation.AssistantMessageID
		}
		if err := project_context.SaveAssistant(runtime.Database(), user.ID, correlation.ProjectID, outputText, messageID, contextCalls); err != nil {
			log.Printf("chat: save assistant message: %v", err)
			outcome, failure = "failed", strPtr("server_error")
			break loop
		}
		if call == nil {
			_, _, finalSpeechAvailable = project_context.SplitTutorResponse(accumulated)
			outcome, failure = "completed", nil
			break loop
		}
		if utf8.RuneCountInString(call.Arguments) > 8000 || !isAllowedTool(call.Name) {
			aggregate.Failed(invocationInputChars, utf8.RuneCountInString(outputText))
			outcome, failure = "failed", strPtr("provider_unavailable")
			break loop
		}
		if call.Name == "lesson_done" {
			var args map[string]any
			if err := json.Unmarshal([]byte(call.Arguments), &args); err != nil {
				args = nil
			}
			outcomeStr, _ := args["outcome"].(string)
			summaryStr, _ := args["summary"].(string)
			if (outcomeStr != "success" && outcomeStr != "partial") || summaryStr == "" {
				invalid := "Invalid lesson_done arguments: outcome must be \"success\" or \"partial\" and summary is required."
				if err := project_context.AppendTool(runtime.Database(), user.ID, correlation.ProjectID, call.CallID, call.Name, invalid); err != nil {
					log.Printf("chat: append invalid lesson tool result: %v", err)
					outcome, failure = "failed", strPtr("server_error")
					break loop
				}
				continue loop
			}
			summary := summaryStr
			if utf8.RuneCountInString(summary) > 2000 {
				summary = string([]rune(summary)[:2000])
			}
			lesson, err := learning.LessonForProject(runtime.Database(), user.ID, correlation.ProjectID, runtime.LessonCatalog())
			if err != nil {
				log.Printf("chat: load lesson: %v", err)
				outcome, failure = "failed", strPtr("server_error")
				break loop
			}
			if lesson == nil {
				noneResult := "No active lesson for this project."
				if err := project_context.AppendTool(runtime.Database(), user.ID, correlation.ProjectID, call.CallID, call.Name, noneResult); err != nil {
					log.Printf("chat: append no-lesson tool result: %v", err)
					outcome, failure = "failed", strPtr("server_error")
					break loop
				}
				continue loop
			}
			transcript := BuildLessonTranscript(freshCtx, outputText, *call)
			promptName := users.LanguagePromptName(profile.Language)
			achievementsDisplay := freshAchievements
			if achievementsDisplay == "" {
				achievementsDisplay = "(none recorded yet)"
			}
			userInfo := fmt.Sprintf("Learner language: %s\nLearner profile: age %d; sex %s.\nCurrent achievements:\n%s", promptName, profile.Age, profile.Sex, achievementsDisplay)
			conversation := fmt.Sprintf("Lesson: %s\nDate: %s\nTutor verdict: %s — %s\n\n%s", lesson.ID, usage.LocalDate(), outcomeStr, summary, transcript)
			assembled := prompt("lesson_analysis.md")
			assembled = strings.ReplaceAll(assembled, "{$user_info}", userInfo)
			assembled = strings.ReplaceAll(assembled, "{$lesson}", lesson.RawMarkdown)
			assembled = strings.ReplaceAll(assembled, "{$conversation}", conversation)
			permit2, err := runtime.AIRuntime().AcquireProvider()
			if err != nil {
				failed := "Lesson analysis failed; achievements were not updated. You may try lesson_done again."
				if err := project_context.AppendTool(runtime.Database(), user.ID, correlation.ProjectID, call.CallID, call.Name, failed); err != nil {
					log.Printf("chat: append lesson-analysis failure: %v", err)
					outcome, failure = "failed", strPtr("server_error")
					break loop
				}
				outcome, failure = "failed", strPtr("ai_queue_timeout")
				break loop
			}
			analysis, aerr := provider.AnalyzeLesson(assembled)
			permit2()
			if aerr != nil {
				aggregate.Failed(utf8.RuneCountInString(assembled), 0)
				failed := "Lesson analysis failed; achievements were not updated. You may try lesson_done again."
				if err := project_context.AppendTool(runtime.Database(), user.ID, correlation.ProjectID, call.CallID, call.Name, failed); err != nil {
					log.Printf("chat: append analysis failure: %v", err)
					outcome, failure = "failed", strPtr("server_error")
					break loop
				}
				continue loop
			}
			aggregate.Completed(analysis.Usage, utf8.RuneCountInString(assembled), analysis.OutputCharacters)
			savedAchievements := analysis.Text
			if utf8.RuneCountInString(savedAchievements) > 8000 {
				savedAchievements = string([]rune(savedAchievements)[:8000])
			}
			tx, err := runtime.Database().Begin()
			if err != nil {
				log.Printf("chat: begin lesson completion transaction: %v", err)
				outcome, failure = "failed", strPtr("server_error")
				break loop
			}
			if err := achievements.Save(tx, user.ID, savedAchievements); err != nil {
				tx.Rollback()
				log.Printf("chat: save achievements: %v", err)
				outcome, failure = "failed", strPtr("server_error")
				break loop
			}
			completed, err := learning.CompleteSession(tx, user.ID, correlation.ProjectID, summary)
			if err != nil {
				tx.Rollback()
				log.Printf("chat: complete lesson session: %v", err)
				outcome, failure = "failed", strPtr("server_error")
				break loop
			}
			if err := tx.Commit(); err != nil {
				tx.Rollback()
				log.Printf("chat: commit lesson completion transaction: %v", err)
				outcome, failure = "failed", strPtr("server_error")
				break loop
			}
			completionResult := "Lesson was already completed. Do not call lesson_done again."
			if completed {
				completionResult = "Lesson completed successfully; achievements were updated. Do not call lesson_done again."
			}
			if err := project_context.AppendTool(runtime.Database(), user.ID, correlation.ProjectID, call.CallID, call.Name, completionResult); err != nil {
				log.Printf("chat: append lesson completion result: %v", err)
				outcome, failure = "failed", strPtr("server_error")
				break loop
			}
			if completed {
				SendEvent(w, flusher, correlation, map[string]any{"type": "lesson_completed", "outcome": outcomeStr})
			}
			continue loop
		}

		result, werr := waitForTool(w, flusher, correlation, user.ID, *call, r)
		if werr != nil {
			if errors.Is(werr, errCancelled) {
				outcome, failure = "cancelled", nil
			} else {
				outcome, failure = "failed", strPtr("provider_unavailable")
			}
			break loop
		}
		var failureAfterSave *failureTuple
		var toolOutput string
		switch result.Kind {
		case "text":
			toolOutput = result.Text
		case "graphics":
			var analysisRequest string
			var args map[string]any
			if err := json.Unmarshal([]byte(call.Arguments), &args); err == nil {
				if s, ok := args["analysis_request"].(string); ok {
					analysisRequest = s
				}
			}
			if analysisRequest == "" {
				failureAfterSave = &failureTuple{outcome: "failed", failure: strPtr("provider_unavailable")}
				toolOutput = "Vision analysis failed: provider_unavailable"
			} else {
				permit2, err := runtime.AIRuntime().AcquireProvider()
				if err != nil {
					failureAfterSave = &failureTuple{outcome: "failed", failure: strPtr("ai_queue_timeout")}
					toolOutput = "Vision analysis failed: provider_unavailable"
				} else {
					vision, verr := provider.AnalyzeVision(analysisRequest, result.PNGBase64)
					permit2()
					if verr != nil {
						aggregate.Failed(utf8.RuneCountInString(analysisRequest)+utf8.RuneCountInString(result.PNGBase64), 0)
						toolOutput = "Vision analysis failed: " + providerErrorCode(verr)
					} else {
						aggregate.Completed(vision.Usage, utf8.RuneCountInString(analysisRequest)+utf8.RuneCountInString(result.PNGBase64), vision.OutputCharacters)
						toolOutput = vision.Text
					}
				}
			}
		}
		if err := project_context.AppendTool(runtime.Database(), user.ID, correlation.ProjectID, call.CallID, call.Name, toolOutput); err != nil {
			log.Printf("chat: append tool result: %v", err)
			outcome, failure = "failed", strPtr("server_error")
			break loop
		}
		if failureAfterSave != nil {
			outcome, failure = failureAfterSave.outcome, failureAfterSave.failure
			break loop
		}
	}

	status := outcome
	if outcome == "completed" && !automatic {
		if len(streamed.String()) > 0 {
			visible, _, valid := project_context.SplitTutorResponse(accumulated)
			delta := streamed.String()
			if valid {
				delta = ""
			} else {
				delta = streamed.String()
			}
			if delta != "" && !SendEvent(w, flusher, correlation, map[string]any{"type": "text_delta", "delta": delta}) {
				return
			}
			_ = visible
		}
	} else if automatic && outcome == "completed" && accumulated != "null" {
		text := accumulated
		if visible, _, valid := project_context.SplitTutorResponse(accumulated); valid {
			text = visible
		}
		if !SendEvent(w, flusher, correlation, map[string]any{"type": "text_delta", "delta": text}) {
			return
		}
	}
	if aggregate.Invoked {
		if err := usage.RecordUsage(runtime.Database(), user.ID, requestID, model, int64Ptr(aggregate.InputTokens), int64Ptr(aggregate.OutputTokens), aggregate.TotalTokens, status, aggregate.Estimated); err != nil {
			log.Printf("chat: record usage: %v", err)
			SendEvent(w, flusher, correlation, map[string]any{"type": "terminal", "outcome": "failed", "error": "server_error"})
			return
		}
	}
	payload := map[string]any{"type": "terminal", "outcome": outcome}
	if failure != nil {
		payload["error"] = *failure
	}
	if outcome == "completed" {
		payload["speech_available"] = finalSpeechAvailable
	}
	SendEvent(w, flusher, correlation, payload)
}

// Register mounts the authenticated AI chat routes on mux.
func Register(mux *http.ServeMux, runtime Runtime) {
	mux.HandleFunc("POST /api/ai/chat", chatHandler(runtime))
	mux.HandleFunc("POST /api/ai/chat/tool-result", toolResultHandler(runtime))
}
