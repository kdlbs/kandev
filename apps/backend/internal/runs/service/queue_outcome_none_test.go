package service_test

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/workflow/engine"

	runsservice "github.com/kdlbs/kandev/apps/backend/internal/runs/service"
)

// TestQueueOutcomeNone_MatchesEngineDeclaration pins the "both MUST match"
// invariant both QueueOutcomeNone doc comments carry: runs/service and
// workflow/engine declare the same string type and zero-value constant
// independently, and a change to one without the other would silently break
// callers comparing an outcome received from one package against a constant
// imported from the other.
func TestQueueOutcomeNone_MatchesEngineDeclaration(t *testing.T) {
	if string(runsservice.QueueOutcomeNone) != string(engine.QueueOutcomeNone) {
		t.Fatalf("runsservice.QueueOutcomeNone = %q, engine.QueueOutcomeNone = %q; both MUST match",
			runsservice.QueueOutcomeNone, engine.QueueOutcomeNone)
	}
}

// TestQueueOutcomeRateLimited_MatchesEngineDeclaration is
// TestQueueOutcomeNone_MatchesEngineDeclaration's twin for the value added
// by REQ-OFFICE-ASSIGN-RATE-001: both packages declare QueueOutcome and
// its members independently, so the engine adapter cannot report a refused
// assignment wake unless the two stay in sync.
func TestQueueOutcomeRateLimited_MatchesEngineDeclaration(t *testing.T) {
	if string(runsservice.QueueOutcomeRateLimited) != string(engine.QueueOutcomeRateLimited) {
		t.Fatalf("runsservice.QueueOutcomeRateLimited = %q, engine.QueueOutcomeRateLimited = %q; both MUST match",
			runsservice.QueueOutcomeRateLimited, engine.QueueOutcomeRateLimited)
	}
}
