package conversations

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	ai "tutor-server/internal/ai/providers"
	"tutor-server/internal/project_context"
)

func TestEvidenceTextExactStrings(t *testing.T) {
	line := int64(8)
	message := "name is missing"

	cases := []struct {
		name        string
		status      string
		line        *int64
		message     *string
		consoleText string
		codeChange  string
		want        string
	}{
		{
			name:        "completed no diagnostic",
			status:      "completed",
			consoleText: "output",
			want:        "I ran the code. This is the console output:\noutput",
		},
		{
			name:        "empty console",
			status:      "completed",
			consoleText: "",
			want:        "I ran the code. This is the console output:\n",
		},
		{
			name:        "code change only",
			status:      "completed",
			consoleText: "output",
			codeChange:  "print(2 + 3)",
			want:        "I ran the code.\nprint(2 + 3)\nThis is the console output:\noutput",
		},
		{
			name:        "code change and error",
			status:      "runtime-error",
			line:        &line,
			message:     &message,
			consoleText: "output",
			codeChange:  "print(2 + 3)",
			want:        "I ran the code. The run ended with an error on line 8: name is missing.\nprint(2 + 3)\nThis is the console output:\noutput",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := EvidenceText(tc.status, tc.line, tc.message, tc.consoleText, tc.codeChange)
			if got != tc.want {
				t.Fatalf("EvidenceText mismatch\n got: %q\nwant: %q", got, tc.want)
			}
		})
	}
}

func evidenceRequest(consoleText, codeChange, status string) ChatRequest {
	return ChatRequest{
		Kind: "execution_evidence",
		ExecutionEvidence: &ExecutionEvidenceRequest{
			Type:               "execution_evidence",
			ProjectID:          1,
			RequestID:          "00000000-0000-4000-8000-000000000001",
			UserMessageID:      "00000000-0000-4000-8000-000000000002",
			AssistantMessageID: "00000000-0000-4000-8000-000000000003",
			AttemptID:          "00000000-0000-4000-8000-000000000004",
			Status:             status,
			ConsoleText:        consoleText,
			CodeChange:         codeChange,
		},
	}
}

func TestValidateRequestRejectsOverlongEvidence(t *testing.T) {
	if err := ValidateRequest(evidenceRequest(strings.Repeat("x", MAX_EVIDENCE_CHARACTERS+1), "", "completed")); err == nil {
		t.Fatal("expected overlong console_text to be rejected")
	}
	if err := ValidateRequest(evidenceRequest("", strings.Repeat("x", MAX_CODE_CHANGE_CHARACTERS+1), "completed")); err == nil {
		t.Fatal("expected overlong code_change to be rejected")
	}
	if err := ValidateRequest(evidenceRequest("ok", "", "bogus")); err == nil {
		t.Fatal("expected invalid status to be rejected")
	}
	if err := ValidateRequest(evidenceRequest("ok", "", "completed")); err != nil {
		t.Fatalf("expected valid evidence to pass, got %v", err)
	}
}

func TestToolResultValueAcceptsPNGAndRejectsNonImage(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString(PNG_SIGNATURE)
	raw, _ := json.Marshal(encoded)
	result, err := ToolResultValue(raw, "read_graphics")
	if err != nil {
		t.Fatalf("expected PNG-signature base64 to be accepted, got %v", err)
	}
	if result.Kind != "graphics" || result.PNGBase64 != encoded {
		t.Fatalf("unexpected graphics result: %+v", result)
	}

	nonImage := base64.StdEncoding.EncodeToString([]byte("not-an-image"))
	rawNonImage, _ := json.Marshal(nonImage)
	if _, err := ToolResultValue(rawNonImage, "read_graphics"); err == nil {
		t.Fatal("expected non-image base64 to be rejected")
	}
}

func TestBuildLessonTranscriptExactBlockText(t *testing.T) {
	ctx := project_context.ProjectContext{
		Messages: []project_context.ContextMessage{
			{Role: "user", Content: strPtr("hello")},
			{Role: "assistant", Content: strPtr("hi there")},
			{Role: "tool", Content: strPtr("1 | print(1)"), ToolCallID: "call-1", Name: "read_code"},
		},
	}
	call := ai.ProviderToolCall{CallID: "call-1", Name: "read_code", Arguments: "{}"}
	got := BuildLessonTranscript(ctx, "", call)
	want := "Learner: hello\n\nTutor: hi there\n\nTool result read_code: 1 | print(1)\n\nTutor calls read_code with arguments: {}"
	if got != want {
		t.Fatalf("BuildLessonTranscript mismatch\n got: %q\nwant: %q", got, want)
	}
}

func TestTranscriptStreamCrossDeltaValidMarkerEmitsOnlyVisiblePrefix(t *testing.T) {
	deltas := []string{"Visible answer", "\n[tts_", "transcript]\nspoken suffix"}
	raw := strings.Join(deltas, "")
	visible, _, valid := project_context.SplitTutorResponse(raw)
	if !valid {
		t.Fatal("expected the cross-delta transcript marker to be valid")
	}
	if visible != "Visible answer" {
		t.Fatalf("expected only the visible prefix, got %q", visible)
	}
}

func TestTranscriptStreamCrossDeltaInvalidRepeatedMarkersEmitsOriginalResponse(t *testing.T) {
	deltas := []string{"Visible answer", "\n[tts_", "transcript]\nfirst", "\n[tts_", "transcript]\nsecond suffix"}
	raw := strings.Join(deltas, "")
	visible, transcript, valid := project_context.SplitTutorResponse(raw)
	if valid {
		t.Fatal("expected repeated transcript markers to be invalid")
	}
	if visible != raw || transcript != "" {
		t.Fatalf("expected the complete original response, got visible=%q transcript=%q", visible, transcript)
	}
}
