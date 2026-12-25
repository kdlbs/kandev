package orchestrator

import (
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

func previewDefaultsFixture(t *testing.T) (*Service, string) {
	t.Helper()
	ctx := t.Context()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-defaults", "session-defaults", "step-source")
	if err := repo.SetSessionMetadataKey(ctx, "session-defaults", models.SessionMetaKeyOrigin, models.SessionOriginTaskInitial); err != nil {
		t.Fatalf("mark original: %v", err)
	}
	if err := repo.SetSessionMetadataKey(ctx, "session-defaults", "plan_mode", true); err != nil {
		t.Fatalf("seed plan mode: %v", err)
	}
	steps := newMockStepGetter()
	steps.steps["step-source"] = &wfmodels.WorkflowStep{ID: "step-source", WorkflowID: "wf1", Position: 0}
	steps.steps["step-target"] = &wfmodels.WorkflowStep{
		ID: "step-target", WorkflowID: "wf1", Position: 1, Prompt: "build it",
		Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}}},
	}
	return createTestServiceWithAgent(repo, steps, newMockTaskRepo(), &mockAgentManager{}), "step-target"
}

func previewForTest(t *testing.T, svc *Service, stepID string, options *workflowmove.EntryOptions) *WorkflowMovePreview {
	t.Helper()
	preview, err := svc.PreviewWorkflowMove(t.Context(), WorkflowMovePreviewRequest{
		TaskID: "task-defaults", WorkflowID: "wf1", WorkflowStepID: stepID, EntryOptions: options,
	})
	if err != nil {
		t.Fatalf("PreviewWorkflowMove: %v", err)
	}
	return preview
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.3, 006.7
func TestPreviewWorkflowMove_ReportsPlanMode(t *testing.T) {
	svc, stepID := previewDefaultsFixture(t)

	// The fixture session still carries plan_mode from an earlier step. The
	// entry turn and the chat follow only the destination, so it is off.
	plain := previewForTest(t, svc, stepID, nil)
	if !plain.PlanMode.Known || plain.PlanMode.Enabled {
		t.Fatalf("plan mode = %+v, want off for a step without enable_plan_mode", plain.PlanMode)
	}
	on := previewForTest(t, svc, stepID, &workflowmove.EntryOptions{PlanMode: boolPtrForTest(true)})
	if !on.PlanMode.Known || !on.PlanMode.Enabled {
		t.Fatalf("plan mode with plan_mode true = %+v, want on", on.PlanMode)
	}
	off := previewForTest(t, svc, stepID, &workflowmove.EntryOptions{PlanMode: boolPtrForTest(false)})
	if !off.PlanMode.Known || off.PlanMode.Enabled {
		t.Fatalf("plan mode with plan_mode false = %+v, want off", off.PlanMode)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.7
func TestPreviewWorkflowMove_DefaultsIgnoreTheirOwnOverrides(t *testing.T) {
	svc, stepID := previewDefaultsFixture(t)
	plain := previewForTest(t, svc, stepID, nil)

	overridden := previewForTest(t, svc, stepID, &workflowmove.EntryOptions{
		Model: "gpt-5.6-terra", PlanMode: boolPtrForTest(true), AutoStart: boolPtrForTest(false),
	})
	defaults := overridden.Defaults
	if defaults == nil {
		t.Fatal("defaults missing")
	}
	if defaults.Model.ID != plain.Model.After.ID || defaults.ProfileID != plain.Recipient.ProfileID {
		t.Fatalf("defaults = %+v, want the un-overridden model %q and profile %q",
			defaults, plain.Model.After.ID, plain.Recipient.ProfileID)
	}
	if !defaults.PlanMode.Known || defaults.PlanMode.Enabled {
		t.Fatalf("default plan mode = %+v, want the step's own off", defaults.PlanMode)
	}
	if !defaults.AutoStart.Known || !defaults.AutoStart.Enabled {
		t.Fatalf("default auto-start = %+v, want on for an auto-start step", defaults.AutoStart)
	}
	if overridden.Dispatch == WorkflowMovePreviewDispatchPrompt {
		t.Fatalf("dispatch = %q, the override itself still applies to the projection", overridden.Dispatch)
	}
}
