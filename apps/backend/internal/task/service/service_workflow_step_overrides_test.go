package service

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

func overrideBool(v bool) *bool { return &v }

type recordingMovePreflight struct {
	step *wfmodels.WorkflowStep
}

func (p *recordingMovePreflight) PreflightWorkflowStepMove(
	_ context.Context, _ string, _ *models.TaskSession, step *wfmodels.WorkflowStep,
) error {
	p.step = step
	return nil
}

type stepOverrideTaskStore interface {
	GetTask(context.Context, string) (*models.Task, error)
	UpdateTask(context.Context, *models.Task) error
}

func setupStepOverrideMove(t *testing.T, taskID string, withSession bool) (*Service, context.Context) {
	svc, ctx, _ := setupStepOverrideMoveWithRepo(t, taskID, withSession)
	return svc, ctx
}

func setupStepOverrideMoveWithRepo(t *testing.T, taskID string, withSession bool) (*Service, context.Context, stepOverrideTaskStore) {
	t.Helper()
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	seedMoveWorkflows(t, ctx, repo)
	svc.SetWorkflowStepGetter(&fakeWorkflowStepGetter{steps: map[string]*wfmodels.WorkflowStep{
		"step-source": {ID: "step-source", WorkflowID: "wf-source", Name: "Source", Position: 0},
		"step-manual": {ID: "step-manual", WorkflowID: "wf-source", Name: "Manual", Position: 1},
		"step-auto": {ID: "step-auto", WorkflowID: "wf-source", Name: "Auto", Position: 2,
			Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}}}},
	}})
	svc.agentProfiles = workflowAgentOverrideProfilesStub{profiles: map[string]*settingsmodels.AgentProfile{
		"profile-qa":          {ID: "profile-qa", Enabled: true},
		"profile-disabled":    {ID: "profile-disabled", Enabled: false},
		"profile-passthrough": {ID: "profile-passthrough", Enabled: true, CLIPassthrough: true},
	}}
	createMoveTask(t, ctx, repo, taskID, "wf-source", "step-source", nil)
	if withSession {
		createMoveSession(t, ctx, repo, "session-"+taskID, taskID, models.TaskSessionStateWaitingForInput, models.ReviewStatusNone)
	}
	return svc, ctx, repo
}

func moveWithOptions(svc *Service, ctx context.Context, taskID, stepID string, opts *workflowmove.EntryOptions) error {
	_, err := svc.MoveTaskWithOptions(ctx, taskID, "wf-source", stepID, 0, MoveTaskOptions{
		AllowActivePrimarySession: true,
		EntryOptions:              opts,
	})
	return err
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.5
func TestService_MoveTaskStepOverrides_ForcedAutoStartSatisfiesRecipientRule(t *testing.T) {
	svc, ctx := setupStepOverrideMove(t, "task-forced", false)
	if err := moveWithOptions(svc, ctx, "task-forced", "step-manual", &workflowmove.EntryOptions{
		Instructions: "go", AutoStart: overrideBool(true),
	}); err != nil {
		t.Fatalf("forced auto-start into a manual step without a session should be accepted, got %v", err)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.5
func TestService_MoveTaskStepOverrides_SuppressedAutoStartNeedsSession(t *testing.T) {
	svc, ctx := setupStepOverrideMove(t, "task-suppressed", false)
	err := moveWithOptions(svc, ctx, "task-suppressed", "step-auto", &workflowmove.EntryOptions{
		Instructions: "later", AutoStart: overrideBool(false),
	})
	if !errors.Is(err, workflowmove.ErrEntryTargetUnavailable) {
		t.Fatalf("expected ErrEntryTargetUnavailable, got %v", err)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4
func TestService_MoveTaskStepOverrides_RejectsUnavailableProfile(t *testing.T) {
	for _, profileID := range []string{"profile-missing", "profile-disabled"} {
		svc, ctx := setupStepOverrideMove(t, "task-"+profileID, true)
		err := moveWithOptions(svc, ctx, "task-"+profileID, "step-auto", &workflowmove.EntryOptions{AgentProfileID: profileID})
		if !errors.Is(err, workflowmove.ErrEntryProfileUnavailable) {
			t.Fatalf("%s: expected ErrEntryProfileUnavailable, got %v", profileID, err)
		}
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.5
func TestService_MoveTaskStepOverrides_RejectsSessionConfigForPassthroughProfile(t *testing.T) {
	svc, ctx := setupStepOverrideMove(t, "task-pt", true)
	err := moveWithOptions(svc, ctx, "task-pt", "step-auto", &workflowmove.EntryOptions{
		AgentProfileID: "profile-passthrough", Model: "gpt-luna",
	})
	if !errors.Is(err, workflowmove.ErrEntryOptionsUnsupported) {
		t.Fatalf("expected ErrEntryOptionsUnsupported, got %v", err)
	}
	if err := moveWithOptions(svc, ctx, "task-pt", "step-auto", &workflowmove.EntryOptions{
		AgentProfileID: "profile-passthrough",
	}); err != nil {
		t.Fatalf("a passthrough profile override without session config should be accepted, got %v", err)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4
func TestService_MoveTaskStepOverrides_PreflightSeesOverlaidProfile(t *testing.T) {
	svc, ctx := setupStepOverrideMove(t, "task-preflight", true)
	preflight := &recordingMovePreflight{}
	svc.SetWorkflowMovePreflight(preflight)
	if err := moveWithOptions(svc, ctx, "task-preflight", "step-auto", &workflowmove.EntryOptions{AgentProfileID: "profile-qa"}); err != nil {
		t.Fatalf("move: %v", err)
	}
	if preflight.step == nil || preflight.step.AgentProfileID != "profile-qa" ||
		preflight.step.EntryOverride() == nil || !preflight.step.EntryOverride().Profile {
		t.Fatalf("preflight step = %+v, want overlaid profile-qa", preflight.step)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.5
func TestService_MoveTaskStepOverrides_RejectsSessionOverridesForOfficeTask(t *testing.T) {
	svc, ctx, repo := setupStepOverrideMoveWithRepo(t, "task-office", true)
	task, err := repo.GetTask(ctx, "task-office")
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	task.ProjectID = "project-office"
	if err := repo.UpdateTask(ctx, task); err != nil {
		t.Fatalf("UpdateTask: %v", err)
	}
	err = moveWithOptions(svc, ctx, "task-office", "step-auto", &workflowmove.EntryOptions{PlanMode: overrideBool(true)})
	if !errors.Is(err, workflowmove.ErrEntryOptionsUnsupported) {
		t.Fatalf("expected ErrEntryOptionsUnsupported, got %v", err)
	}
}

type erroringAgentProfiles struct{ err error }

func (p erroringAgentProfiles) GetAgentProfile(context.Context, string) (*settingsmodels.AgentProfile, error) {
	return nil, p.err
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4: only a missing or disabled
// profile is unavailable; any other lookup failure keeps its cause.
func TestService_MoveTaskStepOverrides_ProfileLookupErrors(t *testing.T) {
	storage := errors.New("profile store unavailable")
	for name, tc := range map[string]struct {
		err         error
		unavailable bool
	}{
		"missing row":   {err: sql.ErrNoRows, unavailable: true},
		"storage error": {err: storage},
	} {
		svc, ctx := setupStepOverrideMove(t, "task-lookup", true)
		svc.agentProfiles = erroringAgentProfiles{err: tc.err}
		err := moveWithOptions(svc, ctx, "task-lookup", "step-auto", &workflowmove.EntryOptions{AgentProfileID: "profile-qa"})
		if got := errors.Is(err, workflowmove.ErrEntryProfileUnavailable); got != tc.unavailable {
			t.Fatalf("%s: unavailable = %v, want %v (err %v)", name, got, tc.unavailable, err)
		}
		if !tc.unavailable && !errors.Is(err, storage) {
			t.Fatalf("%s: err = %v, want the lookup cause", name, err)
		}
	}
}
