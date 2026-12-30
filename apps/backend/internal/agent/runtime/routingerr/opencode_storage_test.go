package routingerr

import (
	"testing"
	"time"
)

const testOpenCodeStoreErrorKind = "opencode.session_store_failure"

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.1
// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.8
func TestClassifyOpenCodeStorageFailure(t *testing.T) {
	resetInjection()
	got := Classify(Input{
		Phase:      PhasePromptSend,
		ProviderID: "opencode-acp",
		ErrorKind:  testOpenCodeStoreErrorKind,
		Stderr:     "Internal error: Failed to execute statement",
	})
	if got.Code != Code("agent_storage_unavailable") || got.ClassifierRule != testOpenCodeStoreErrorKind {
		t.Fatalf("classification = %+v, want high-confidence agent_storage_unavailable", got)
	}
	if got.Confidence != ConfHigh || got.Class != ClassTransient || !got.AutoRetryable || got.FallbackAllowed || got.UserAction {
		t.Fatalf("storage recovery flags violated: %+v", got)
	}
	if got.Phase != PhasePromptSend {
		t.Fatalf("phase = %q, want %q", got.Phase, PhasePromptSend)
	}
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.8
func TestClassifyStorageErrorKindRequiresOpenCodeProvider(t *testing.T) {
	resetInjection()
	for _, provider := range []string{"", "claude-acp", "codex-acp", "mock-agent"} {
		t.Run("provider-"+provider, func(t *testing.T) {
			got := Classify(Input{
				Phase:      PhasePromptSend,
				ProviderID: provider,
				ErrorKind:  testOpenCodeStoreErrorKind,
				Stderr:     "Internal error: Failed to execute statement",
			})
			if got.Code == Code("agent_storage_unavailable") {
				t.Fatalf("provider %q acquired OpenCode storage recovery: %+v", provider, got)
			}
		})
	}
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.8
func TestOpenCodeStorageFailureDecisions(t *testing.T) {
	resetInjection()
	classified := Classify(Input{
		Phase:      PhasePromptSend,
		ProviderID: "opencode-acp",
		ErrorKind:  testOpenCodeStoreErrorKind,
		Stderr:     "Internal error: Failed to execute statement",
	})
	now := time.Date(2026, time.December, 30, 12, 0, 0, 0, time.UTC)
	if got := Decide(ContextKanban, classified, now); got != DecisionShortRetry {
		t.Fatalf("Decide(ContextKanban, ...) = %q, want %q", got, DecisionShortRetry)
	}
	if got := Decide(ContextOffice, classified, now); got != DecisionPark {
		t.Fatalf("Decide(ContextOffice, ...) = %q, want %q (Office behavior must stay unchanged)", got, DecisionPark)
	}
	if !IsShortRetryable(ContextKanban, classified, now) {
		t.Fatal("IsShortRetryable(ContextKanban, ...) = false, want true")
	}
	if IsShortRetryable(ContextOffice, classified, now) {
		t.Fatal("IsShortRetryable(ContextOffice, ...) = true, want false")
	}
}
