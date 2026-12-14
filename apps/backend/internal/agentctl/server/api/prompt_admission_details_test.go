package api

import (
	"errors"
	"fmt"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestPromptAdmissionErrorDetailsMarksRecoveringRefusal(t *testing.T) {
	details := promptAdmissionErrorDetails(fmt.Errorf("admit: %w", journal.ErrJournalClosed))
	if details["kind"] != streams.PromptRefusalDeliveryRecovering {
		t.Fatalf("closed journal must be marked recovering, got %v", details)
	}
}

func TestPromptAdmissionErrorDetailsLeavesOtherRefusalsUnmarked(t *testing.T) {
	if details := promptAdmissionErrorDetails(errors.New("rejected")); details != nil {
		t.Fatalf("unrelated refusal must carry no details, got %v", details)
	}
}
