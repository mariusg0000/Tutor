package project_context

import "testing"

func TestSplitTutorResponse(t *testing.T) {
	visible, transcript, ok := SplitTutorResponse("Hello\n[tts_transcript]\nSay hello")
	if !ok || visible != "Hello" || transcript != "Say hello" {
		t.Fatalf("unexpected split: %q %q %v", visible, transcript, ok)
	}
	for _, raw := range []string{"Hello", "Hello\n[tts_transcript]\n", "Hello\n[tts_transcript]\nOne\n[tts_transcript]\nTwo", "\n[tts_transcript]\nSay hello"} {
		visible, transcript, ok := SplitTutorResponse(raw)
		if ok || visible != raw || transcript != "" {
			t.Fatalf("expected malformed response for %q", raw)
		}
	}
}
