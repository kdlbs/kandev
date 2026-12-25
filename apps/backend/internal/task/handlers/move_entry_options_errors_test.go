package handlers

import (
	"fmt"
	"testing"

	workflowmove "github.com/kandev/kandev/internal/workflow/move"
	ws "github.com/kandev/kandev/pkg/websocket"
)

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4, 003.5
func TestMoveEntryOptionsErrorsMapToValidation(t *testing.T) {
	for _, sentinel := range []error{workflowmove.ErrEntryProfileUnavailable, workflowmove.ErrEntryOptionsUnsupported} {
		err := fmt.Errorf("wrapped: %w", sentinel)
		code, _, ok := moveEntryOptionsWSError(err)
		if !ok || code != ws.ErrorCodeValidation {
			t.Fatalf("moveEntryOptionsWSError(%v) = (%q, %t), want validation", sentinel, code, ok)
		}
		if !isValidationError(err) {
			t.Fatalf("isValidationError(%v) = false, want true", sentinel)
		}
	}
}
