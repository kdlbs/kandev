package orchestrator

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

func TestResolveStepAgentProfileForTaskUsesPinnedOrderAndIgnoresLiveEdits(t *testing.T) {
	ctx := context.Background()
	svc := &Service{}
	step := &wfmodels.WorkflowStep{ID: "implement", WorkflowID: "wf-1", AgentProfileID: "profile-live-step"}
	workflow := &models.Workflow{ID: "wf-1", AgentProfileID: "profile-live-default"}
	_ = workflow
	pinnedTask := &models.Task{
		WorkflowID: "wf-1",
		WorkflowProfileSnapshot: &models.WorkflowProfileSnapshot{
			WorkflowID:       "wf-1",
			DefaultProfileID: "profile-pinned-default",
			Steps: []models.WorkflowProfileSnapshotStep{
				{StepID: "implement", ProfileID: "profile-pinned-step"},
				{StepID: "inherit", ProfileID: ""},
			},
		},
	}
	if got, err := svc.resolveStepAgentProfileForTask(ctx, pinnedTask, step); err != nil || got != "profile-pinned-step" {
		t.Fatalf("pinned step profile = %q", got)
	}
	step.AgentProfileID = "profile-edited-step"
	if got, err := svc.resolveStepAgentProfileForTask(ctx, pinnedTask, step); err != nil || got != "profile-pinned-step" {
		t.Fatalf("after settings edit = %q, want pinned profile", got)
	}
	inheritStep := &wfmodels.WorkflowStep{ID: "inherit", WorkflowID: "wf-1", AgentProfileID: "profile-edited-step"}
	if got, err := svc.resolveStepAgentProfileForTask(ctx, pinnedTask, inheritStep); err != nil || got != "profile-pinned-default" {
		t.Fatalf("inherited step = %q, want pinned default", got)
	}
	newStep := &wfmodels.WorkflowStep{ID: "added-later", WorkflowID: "wf-1", AgentProfileID: "profile-live-step"}
	if got, err := svc.resolveStepAgentProfileForTask(ctx, pinnedTask, newStep); err != nil || got != "profile-live-step" {
		t.Fatalf("step added later = %q, want live step profile", got)
	}
	newStep.AgentProfileID = ""
	if got, err := svc.resolveStepAgentProfileForTask(ctx, pinnedTask, newStep); err != nil || got != "profile-pinned-default" {
		t.Fatalf("step added later without profile = %q, want pinned default", got)
	}

	overridden, err := models.SetWorkflowStepChoice(nil, "wf-1", "implement", "profile-pinned-step", "profile-choice")
	if err != nil {
		t.Fatalf("SetWorkflowStepChoice: %v", err)
	}
	pinnedTask.WorkflowAgentOverrides = overridden
	if got, err := svc.resolveStepAgentProfileForTask(ctx, pinnedTask, step); err != nil || got != "profile-choice" {
		t.Fatalf("choice profile = %q", got)
	}
}

func TestResolveStepAgentProfileForTaskUnpinnedUsesLiveAndChoice(t *testing.T) {
	ctx := context.Background()
	stepGetter := newMockStepGetter()
	stepGetter.workflowAgentProfileID = "profile-default"
	svc := createTestService(setupTestRepo(t), stepGetter, newMockTaskRepo())
	step := &wfmodels.WorkflowStep{ID: "implement", WorkflowID: "wf-1"}
	task := &models.Task{ID: "task-live", WorkflowID: "wf-1"}
	if got, err := svc.resolveStepAgentProfileForTask(ctx, task, step); err != nil || got != "profile-default" {
		t.Fatalf("unpinned default = %q", got)
	}
	overrides, err := models.SetWorkflowStepChoice(nil, "wf-1", "implement", "profile-default", "profile-choice")
	if err != nil {
		t.Fatalf("SetWorkflowStepChoice: %v", err)
	}
	task.WorkflowAgentOverrides = overrides
	if got, err := svc.resolveStepAgentProfileForTask(ctx, task, step); err != nil || got != "profile-choice" {
		t.Fatalf("unpinned choice = %q", got)
	}
}

func TestResolveTaskAgentProfileUsesPinnedDefaultWithoutLiveFallback(t *testing.T) {
	ctx := context.Background()
	stepGetter := newMockStepGetter()
	stepGetter.steps["implement"] = &wfmodels.WorkflowStep{
		ID: "implement", WorkflowID: "wf-1", AgentProfileID: "profile-live",
	}
	stepGetter.workflowAgentProfileID = "profile-live-default"
	svc := createTestService(setupTestRepo(t), stepGetter, newMockTaskRepo())
	task := &models.Task{
		ID: "task-pinned", WorkspaceID: "ws1", WorkflowID: "wf-1", WorkflowStepID: "implement",
		WorkflowProfileSnapshot: &models.WorkflowProfileSnapshot{
			WorkflowID: "wf-1", DefaultProfileID: "profile-pinned-default",
			Steps: []models.WorkflowProfileSnapshotStep{{StepID: "implement", ProfileID: ""}},
		},
	}
	if got, _, err := svc.resolveTaskAgentProfile(ctx, task); err != nil || got != "profile-pinned-default" {
		t.Fatalf("pinned default resolution = %q", got)
	}
	// A pinned task with no recorded default must not fall back to live settings.
	task.WorkflowProfileSnapshot.DefaultProfileID = ""
	if got, _, _ := svc.resolveTaskAgentProfile(ctx, task); got == "profile-live-default" || got == "profile-live" {
		t.Fatalf("pinned task fell back to live profile %q", got)
	}
}
