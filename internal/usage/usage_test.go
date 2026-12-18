package usage

import (
	"testing"

	ai "tutor-server/internal/ai/providers"
)

// testProvider is a comparable stub used to observe provider swaps.
type testProvider struct {
	name string
}

func (p testProvider) Model() string                                { return p.name }
func (p testProvider) DailyTokenLimit() int64                       { return 0 }
func (p testProvider) SupportsVision() bool                         { return false }
func (p testProvider) ToolDefinitions() []ai.ProviderToolDefinition { return nil }
func (p testProvider) StreamInteraction(string, string, string, []ai.ProviderInput, func(ai.ProviderStreamEvent) error) (ai.ProviderCompletion, error) {
	return ai.ProviderCompletion{}, nil
}
func (p testProvider) AnalyzeVision(string, string) (ai.ProviderVisionCompletion, error) {
	return ai.ProviderVisionCompletion{}, nil
}
func (p testProvider) AnalyzeLesson(string) (ai.ProviderVisionCompletion, error) {
	return ai.ProviderVisionCompletion{}, nil
}

func TestSetProviderVisibleToReaders(t *testing.T) {
	first := testProvider{name: "first"}
	second := testProvider{name: "second"}
	runtime := New(first)
	if runtime.Provider() != first {
		t.Fatalf("initial provider = %v, want first", runtime.Provider())
	}
	runtime.SetProvider(second)
	if runtime.Provider() != second {
		t.Fatalf("swapped provider = %v, want second", runtime.Provider())
	}
	runtime.SetProvider(nil)
	if runtime.Provider() != nil {
		t.Fatalf("provider after nil swap = %v, want nil", runtime.Provider())
	}
}
