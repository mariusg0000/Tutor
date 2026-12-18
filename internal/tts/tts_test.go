package tts

import (
	"testing"
	"tutor-server/internal/users"
)

func TestResolveVoice(t *testing.T) {
	code, name, ok := ResolveVoice(users.UserProfile{Language: "ro"})
	if !ok || code != "ro-RO" || name != "ro-RO-Wavenet-B" {
		t.Fatalf("unexpected Romanian voice: %q %q %v", code, name, ok)
	}
	code, name, ok = ResolveVoice(users.UserProfile{Language: "ro", TTSVoice: "custom-voice"})
	if !ok || code != "custom-voice" || name != "custom-voice" {
		t.Fatalf("unexpected override: %q %q %v", code, name, ok)
	}
}
