package repository

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/workflow/models"
)

func TestRecordStepDecision_SupersedesEarlierStepByDeciderRole(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	firstStep := newPhase2TestStep(t, repo, "Review")
	secondStep := newPhase2TestStep(t, repo, "Final review")

	if err := repo.RecordStepDecision(ctx, &models.WorkflowStepDecision{
		TaskID: "t-cross-step", StepID: firstStep.ID, ParticipantID: "p1",
		Decision: "approved", DeciderType: "agent", DeciderID: "alice", Role: "reviewer",
	}); err != nil {
		t.Fatalf("record first step: %v", err)
	}
	if err := repo.RecordStepDecision(ctx, &models.WorkflowStepDecision{
		TaskID: "t-cross-step", StepID: secondStep.ID, ParticipantID: "p2",
		Decision: "changes_requested", DeciderType: "agent", DeciderID: "alice", Role: "reviewer",
	}); err != nil {
		t.Fatalf("record second step: %v", err)
	}
	active, err := repo.ListActiveTaskDecisions(ctx, "t-cross-step")
	if err != nil {
		t.Fatalf("list active: %v", err)
	}
	if len(active) != 1 || active[0].Decision != "changes_requested" {
		t.Fatalf("active decisions = %#v, want only the current rejection", active)
	}
}
