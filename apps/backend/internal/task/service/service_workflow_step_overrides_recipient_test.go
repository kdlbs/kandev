package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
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

type routedRecipientPreflight struct {
	recordingMovePreflight
	passthrough bool
	task        *models.Task
	session     *models.TaskSession
}

func (p *routedRecipientPreflight) MoveRecipientPassthrough(
	_ context.Context, task *models.Task, session *models.TaskSession, _ *wfmodels.WorkflowStep,
) (bool, error) {
	p.task, p.session = task, session
	return p.passthrough, nil
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.5: the passthrough check follows the
// orchestrator's routing of the entry, not the current session.
func TestService_MoveTaskStepOverrides_PassthroughFollowsRoutedRecipient(t *testing.T) {
	svc, ctx := setupStepOverrideMove(t, "task-routed", true)
	routed := &routedRecipientPreflight{passthrough: true}
	svc.SetWorkflowMovePreflight(routed)
	err := moveWithOptions(svc, ctx, "task-routed", "step-auto", &workflowmove.EntryOptions{Model: "gpt-luna"})
	if !errors.Is(err, workflowmove.ErrEntryOptionsUnsupported) {
		t.Fatalf("a model for a routed CLI recipient: expected ErrEntryOptionsUnsupported, got %v", err)
	}
	if routed.task == nil || routed.session == nil {
		t.Fatalf("the routed check did not receive the task and current session")
	}
	routed.passthrough = false
	if err := moveWithOptions(svc, ctx, "task-routed", "step-auto", &workflowmove.EntryOptions{Model: "gpt-luna"}); err != nil {
		t.Fatalf("a model for a routed ACP recipient should be accepted, got %v", err)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.5: a session-less move whose skip
// keeps the auto-start step idle has no recipient for its session settings.
func TestService_MoveTaskStepOverrides_SkippedStartNeedsRecipientForSettings(t *testing.T) {
	svc, ctx := setupStepOverrideMove(t, "task-skip-model", false)
	err := moveWithOptions(svc, ctx, "task-skip-model", "step-auto", &workflowmove.EntryOptions{
		SkipStepPrompt: true, Model: "gpt-luna",
	})
	if !errors.Is(err, workflowmove.ErrEntryTargetUnavailable) {
		t.Fatalf("expected ErrEntryTargetUnavailable, got %v", err)
	}
	if err := moveWithOptions(svc, ctx, "task-skip-model", "step-auto", &workflowmove.EntryOptions{
		SkipStepPrompt: true, Instructions: "only this", Model: "gpt-luna",
	}); err != nil {
		t.Fatalf("skip with instructions still starts the agent, got %v", err)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.5: a session mode applies only to an
// existing session, so a session-less move cannot carry one.
func TestService_MoveTaskStepOverrides_SessionModeNeedsAnExistingSession(t *testing.T) {
	svc, ctx := setupStepOverrideMove(t, "task-mode-sessionless", false)
	err := moveWithOptions(svc, ctx, "task-mode-sessionless", "step-auto", &workflowmove.EntryOptions{SessionMode: "plan"})
	if !errors.Is(err, workflowmove.ErrEntryOptionsUnsupported) {
		t.Fatalf("expected ErrEntryOptionsUnsupported, got %v", err)
	}
	svc, ctx = setupStepOverrideMove(t, "task-mode-session", true)
	if err := moveWithOptions(svc, ctx, "task-mode-session", "step-auto", &workflowmove.EntryOptions{SessionMode: "plan"}); err != nil {
		t.Fatalf("a mode for an existing session should be accepted, got %v", err)
	}
}
