package service

import (
	"errors"
	"testing"

	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.5
func TestService_MoveTaskStepOverrides_PassthroughFollowsStepProfile(t *testing.T) {
	svc, ctx := setupStepOverrideMove(t, "task-step-pt", true)
	svc.SetWorkflowStepGetter(&fakeWorkflowStepGetter{steps: map[string]*wfmodels.WorkflowStep{
		"step-source": {ID: "step-source", WorkflowID: "wf-source", Name: "Source", Position: 0},
		"step-pinned-pt": {ID: "step-pinned-pt", WorkflowID: "wf-source", Name: "Pinned", Position: 1,
			AgentProfileID: "profile-passthrough"},
	}})
	err := moveWithOptions(svc, ctx, "task-step-pt", "step-pinned-pt", &workflowmove.EntryOptions{Model: "gpt-luna"})
	if !errors.Is(err, workflowmove.ErrEntryOptionsUnsupported) {
		t.Fatalf("a model for a step pinned to a passthrough profile: expected ErrEntryOptionsUnsupported, got %v", err)
	}
	if err := moveWithOptions(svc, ctx, "task-step-pt", "step-pinned-pt", &workflowmove.EntryOptions{
		AgentProfileID: "profile-qa", Model: "gpt-luna",
	}); err != nil {
		t.Fatalf("a profile override replaces the step's passthrough profile, got %v", err)
	}
}
