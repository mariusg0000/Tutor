// Package providers defines the normalized AI provider boundary and its
// adapters. One active provider serves chat, tools, graphics analysis, and
// lesson analysis; adapters own their protocol and credential handling.
package providers

import (
	"encoding/json"

	"tutor-server/internal/ai/catalog"
)

const (
	MAX_OUTPUT_CHARACTERS = 20000
	VISION_INSTRUCTIONS   = "Analyze only the supplied graphics image for Tutor. Describe visible programming-relevant shapes, text, colors, positions, and relationships requested by the user. Do not claim access to code, files, application state, or anything outside the image."
	ANALYSIS_INSTRUCTIONS = "You are the lesson analyzer for Tutor. Follow the task in the user message exactly and return only the updated achievements text."
)

// ProviderRole identifies a lowered message role.
const (
	ProviderRoleUser      = "user"
	ProviderRoleAssistant = "assistant"
)

// ProviderMessage is one lowered user or assistant message.
type ProviderMessage struct {
	Role    string
	Content string
}

// ProviderInput is one lowered input item: a message, a function call, or a
// function call output.
type ProviderInput struct {
	Kind    string // message | function_call | function_call_output
	Message *ProviderMessage
	Call    *ProviderToolCall
	Result  *ProviderToolResult
}

// ProviderToolDefinition is one tool offered to the model.
type ProviderToolDefinition struct {
	Name        string
	Description string
	Parameters  json.RawMessage
}

// ProviderToolCall is one assembled tool invocation.
type ProviderToolCall struct {
	CallID    string
	Name      string
	Arguments string
}

// ProviderToolResult is the output of one executed tool call.
type ProviderToolResult struct {
	CallID string
	Output string
}

// ProviderStreamEventKind identifies a streamed event.
const (
	EventTextDelta    = "text_delta"
	EventFunctionCall = "function_call"
	EventCompleted    = "completed"
)

// ProviderStreamEvent is one correlated streamed event.
type ProviderStreamEvent struct {
	Kind  string
	Delta string
	Call  *ProviderToolCall
	Usage *ProviderUsage
}

// ProviderUsage holds optional token totals from a completed response.
type ProviderUsage struct {
	InputTokens  *int64
	OutputTokens *int64
	TotalTokens  *int64
}

// ProviderCompletion is the assembled result of one interaction stream.
type ProviderCompletion struct {
	Usage            ProviderUsage
	OutputCharacters int
	ToolCalls        []ProviderToolCall
}

// ProviderVisionCompletion is the trimmed text result of a no-tool request.
type ProviderVisionCompletion struct {
	Text             string
	Usage            ProviderUsage
	OutputCharacters int
}

// ProviderError is a secret-free provider failure, shared with the catalog.
type ProviderError = catalog.Error

// ProviderErrorKind identifies a provider failure class.
type ProviderErrorKind = catalog.ErrorKind

const (
	ProviderCancelled              = catalog.ErrorCancelled
	ProviderAuthenticationRequired = catalog.ErrorAuthenticationRequired
	ProviderConfiguration          = catalog.ErrorConfiguration
	ProviderUnavailable            = catalog.ErrorUnavailable
	ProviderProtocol               = catalog.ErrorProtocol
	ProviderResponseTooLong        = catalog.ErrorResponseTooLong
)

// Provider is the normalized interface every selectable AI provider implements.
// A nil Provider means AI is disabled.
type Provider interface {
	Model() string
	DailyTokenLimit() int64
	SupportsVision() bool
	ToolDefinitions() []ProviderToolDefinition
	// StreamInteraction streams one interaction. sessionID is a stable
	// identifier for the provider conversation, used by providers that require
	// one to route requests.
	StreamInteraction(sessionID, model, instructions string, inputs []ProviderInput, onEvent func(ProviderStreamEvent) error) (ProviderCompletion, error)
	AnalyzeVision(analysisRequest, pngBase64 string) (ProviderVisionCompletion, error)
	AnalyzeLesson(instructions string) (ProviderVisionCompletion, error)
}

// TutorToolDefinitions returns the fixed Tutor browser-tool inventory. The
// graphics tool is offered only when the provider supports vision.
func TutorToolDefinitions(vision bool) []ProviderToolDefinition {
	tools := []ProviderToolDefinition{
		{
			Name:        "read_code",
			Description: "Read an inclusive range of the current learner source.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"line_start":{"type":"integer"},"line_end":{"type":"integer"}},"additionalProperties":false}`),
		},
		{
			Name:        "run_code",
			Description: "Run the learner's current program without inventing input.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
		},
		{
			Name:        "propose_code_edit",
			Description: "Propose a learner-approved source edit without changing the editor.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"expected_revision":{"type":"integer"},"start_line":{"type":"integer"},"end_line":{"type":"integer"},"old_text":{"type":"string"},"new_text":{"type":"string"},"explanation":{"type":"string"}},"required":["expected_revision","start_line","end_line","old_text","new_text","explanation"],"additionalProperties":false}`),
		},
	}
	if vision {
		tools = append(tools, ProviderToolDefinition{
			Name:        "read_graphics",
			Description: "Analyze the retained logical graphics frame with Vision.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"analysis_request":{"type":"string"}},"required":["analysis_request"],"additionalProperties":false}`),
		})
	}
	tools = append(tools, ProviderToolDefinition{
		Name:        "lesson_done",
		Description: "report that the learner finished the current lesson; the server analyzes the whole conversation and updates the learner's achievements; only for lesson projects",
		Parameters:  json.RawMessage(`{"type":"object","properties":{"outcome":{"type":"string","enum":["success","partial"]},"summary":{"type":"string"}},"required":["outcome","summary"],"additionalProperties":false}`),
	})
	return tools
}
