package orchestrator

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

// moveModelOverrideStep returns an auto-start step whose configure_session rule
// would set a different model, overlaid with a one-off model override.
func moveModelOverrideStep(id string) *wfmodels.WorkflowStep {
	durable := configureSessionStep(id, "codex", "set", "gpt-5.6-sol", nil)
	durable.Events.OnEnter = append(durable.Events.OnEnter, wfmodels.OnEnterAction{Type: wfmodels.OnEnterAutoStartAgent})
	return workflowmove.OverlayStep(durable, &workflowmove.EntryOptions{
		Model: "gpt-5.6-luna", ConfigOptions: map[string]string{"reasoning_effort": "low"},
	})
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.1, 003.2, 003.3
func TestProcessOnEnter_MoveModelOverrideAppliesToNonOriginalSession(t *testing.T) {
	ctx := context.Background()
	repo, svc, agent, _, session := seedConfigureSessionTest(t, "task-move-model", "session-move-model", "codex")
	// A profile-switched session is not the task's original session; the
	// durable configure_session rule would refuse it, the move override must not.
	if err := repo.SetSessionMetadataKey(ctx, session.ID, models.SessionMetaKeyOrigin, "workflow_switch"); err != nil {
		t.Fatalf("mark non-original session: %v", err)
	}

	svc.processOnEnter(ctx, "task-move-model", session, moveModelOverrideStep("step-session-move-model"), "", 0, nil)

	if len(agent.setSessionModelCalls) != 1 || agent.setSessionModelCalls[0].ModelID != "gpt-5.6-luna" {
		t.Fatalf("model calls = %#v, want one luna switch", agent.setSessionModelCalls)
	}
	updated, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	overrides, ok := models.LoadSessionRuntimeConfigOverrides(updated.Metadata)
	if !ok || overrides.Model != "gpt-5.6-luna" || overrides.ConfigOptions["reasoning_effort"] != "low" {
		t.Fatalf("runtime overrides = %#v, want the move override persisted", overrides)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.4
func TestProcessOnEnter_MoveModelOverrideFailureWarns(t *testing.T) {
	ctx := context.Background()
	_, svc, agent, messages, session := seedConfigureSessionTest(t, "task-move-fail", "session-move-fail", "codex")
	agent.setSessionModelSupported = false

	svc.processOnEnter(ctx, "task-move-fail", session, moveModelOverrideStep("step-session-move-fail"), "", 0, nil)

	if warnings := messages.workflowSessionConfigWarnings(); len(warnings) != 1 {
		t.Fatalf("warnings = %#v, want one session configuration warning", warnings)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.1
func TestApplyWorkflowSessionConfigBeforeLaunchForStep_UsesMoveOverride(t *testing.T) {
	ctx := context.Background()
	repo, svc, _, _, session := seedConfigureSessionTest(t, "task-move-launch", "session-move-launch", "codex")
	stepGetter := newMockStepGetter()
	stepGetter.steps["step-launch"] = &wfmodels.WorkflowStep{
		ID: "step-launch", WorkflowID: "wf1",
		Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}}},
	}
	svc.workflowStepGetter = stepGetter

	svc.applyWorkflowSessionConfigBeforeLaunchForStep(ctx, "task-move-launch", session.ID, "step-launch",
		&workflowmove.EntryOptions{Model: "gpt-5.6-luna"})

	updated, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	overrides, ok := models.LoadSessionRuntimeConfigOverrides(updated.Metadata)
	if !ok || overrides.Model != "gpt-5.6-luna" {
		t.Fatalf("runtime overrides = %#v, want launch model from the move override", overrides)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.1
func TestProcessOnEnter_MoveModelOverrideAppliesOnStepWithoutActions(t *testing.T) {
	ctx := context.Background()
	repo, svc, agent, _, session := seedConfigureSessionTest(t, "task-move-manual", "session-move-manual", "codex")
	// The only on_enter action is the configure_session rule the override
	// replaces, so the overlaid step has no on_enter actions left.
	step := workflowmove.OverlayStep(
		configureSessionStep("step-move-manual", "codex", "set", "gpt-5.6-sol", nil),
		&workflowmove.EntryOptions{Model: "gpt-5.6-luna"},
	)
	if len(step.Events.OnEnter) != 0 {
		t.Fatalf("on_enter = %#v, want no actions after the overlay", step.Events.OnEnter)
	}

	svc.processOnEnter(ctx, "task-move-manual", session, step, "", 0, nil)

	if len(agent.setSessionModelCalls) != 1 || agent.setSessionModelCalls[0].ModelID != "gpt-5.6-luna" {
		t.Fatalf("model calls = %#v, want one luna switch", agent.setSessionModelCalls)
	}
	updated, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	if overrides, ok := models.LoadSessionRuntimeConfigOverrides(updated.Metadata); !ok || overrides.Model != "gpt-5.6-luna" {
		t.Fatalf("runtime overrides = %#v, want the move override persisted", overrides)
	}
}
