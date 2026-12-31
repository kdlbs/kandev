package routingpolicy

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
)

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.8
func TestStorageFailureDoesNotEnterDynamicRetryOrFallback(t *testing.T) {
	classified := routingerr.Classify(routingerr.Input{
		Phase:      routingerr.PhasePromptSend,
		ProviderID: "opencode-acp",
		ErrorKind:  routingerr.OpenCodeSessionStoreFailureErrorKind,
		Stderr:     "Internal error: Failed to execute statement",
	})
	if classified.Code != routingerr.CodeAgentStorageUnavailable {
		t.Fatalf("classification = %+v, want agent_storage_unavailable", classified)
	}
	document := DefaultDocument()
	document.Transient = policyWithRetry(3)
	got := Evaluate(document, EvaluationInput{
		Failure:    classified,
		Now:        time.Date(2026, time.December, 30, 12, 0, 0, 0, time.UTC),
		EffectSafe: true,
	})
	if got.Kind != DecisionStop {
		t.Fatalf("dynamic policy decision = %s, want %s (%+v)", got.Kind, DecisionStop, got)
	}
}
