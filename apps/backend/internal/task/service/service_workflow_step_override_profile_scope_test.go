package service

import (
	"context"
	"errors"
	"testing"

	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/task/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

type rejectingMoveProfileValidator struct {
	rejected string
	checked  []string
}

func (v *rejectingMoveProfileValidator) ValidateAgentProfileForExecutor(
	_ context.Context, profile *settingsmodels.AgentProfile, _ *models.Executor, _ *models.ExecutorProfile,
) error {
	v.checked = append(v.checked, profile.ID)
	if profile.ID == v.rejected {
		return errors.New("profile cannot run on this executor")
	}
	return nil
}

func scopedMoveProfiles() workflowAgentOverrideProfilesStub {
	return workflowAgentOverrideProfilesStub{profiles: map[string]*settingsmodels.AgentProfile{
		"profile-global":  {ID: "profile-global", Enabled: true},
		"profile-same":    {ID: "profile-same", Enabled: true, WorkspaceID: "ws-1"},
		"profile-foreign": {ID: "profile-foreign", Enabled: true, WorkspaceID: "ws-2"},
	}}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4
func TestService_MoveTaskStepOverrides_ProfileWorkspaceScope(t *testing.T) {
	cases := []struct {
		profileID string
		wantErr   bool
	}{
		{profileID: "profile-global"},
		{profileID: "profile-same"},
		{profileID: "profile-foreign", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.profileID, func(t *testing.T) {
			taskID := "task-" + tc.profileID
			svc, ctx, repo := setupStepOverrideMoveWithRepo(t, taskID, true)
			svc.agentProfiles = scopedMoveProfiles()
			err := moveWithOptions(svc, ctx, taskID, "step-auto", &workflowmove.EntryOptions{AgentProfileID: tc.profileID})
			if tc.wantErr != errors.Is(err, workflowmove.ErrEntryProfileUnavailable) || (!tc.wantErr && err != nil) {
				t.Fatalf("move with %s: err = %v, want rejection %v", tc.profileID, err, tc.wantErr)
			}
			task, getErr := repo.GetTask(ctx, taskID)
			if getErr != nil {
				t.Fatalf("GetTask: %v", getErr)
			}
			wantStep := "step-auto"
			if tc.wantErr {
				wantStep = "step-source"
			}
			if task.WorkflowStepID != wantStep {
				t.Fatalf("task step = %q, want %q", task.WorkflowStepID, wantStep)
			}
		})
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4
func TestService_ValidateMoveOverrideProfile_RejectsForeignWorkspace(t *testing.T) {
	svc, ctx, repo := setupStepOverrideMoveWithRepo(t, "task-preview-scope", true)
	svc.agentProfiles = scopedMoveProfiles()
	task, err := repo.GetTask(ctx, "task-preview-scope")
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if err := svc.ValidateMoveOverrideProfile(ctx, task, "profile-foreign"); !errors.Is(err, workflowmove.ErrEntryProfileUnavailable) {
		t.Fatalf("foreign profile: err = %v, want ErrEntryProfileUnavailable", err)
	}
	if err := svc.ValidateMoveOverrideProfile(ctx, task, "profile-same"); err != nil {
		t.Fatalf("same-workspace profile: %v", err)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4
func TestService_MoveTaskStepOverrides_ProfileExecutorCompatibility(t *testing.T) {
	svc, ctx, repo := setupStepOverrideMoveWithRepo(t, "task-executor", true)
	svc.agentProfiles = scopedMoveProfiles()
	defaultExecutor := "executor-move-default"
	must(t, repo.(interface {
		CreateExecutor(context.Context, *models.Executor) error
	}).CreateExecutor(ctx, &models.Executor{
		ID: defaultExecutor, Name: defaultExecutor, Type: models.ExecutorTypeLocal,
		Status: models.ExecutorStatusActive, Resumable: true,
	}))
	workspaces := repo.(interface {
		GetWorkspace(context.Context, string) (*models.Workspace, error)
		UpdateWorkspace(context.Context, *models.Workspace) error
	})
	workspace, err := workspaces.GetWorkspace(ctx, "ws-1")
	if err != nil {
		t.Fatalf("GetWorkspace: %v", err)
	}
	workspace.DefaultExecutorID = &defaultExecutor
	must(t, workspaces.UpdateWorkspace(ctx, workspace))
	validator := &rejectingMoveProfileValidator{rejected: "profile-same"}
	svc.agentProfileExecutorValidator = validator

	err = moveWithOptions(svc, ctx, "task-executor", "step-auto", &workflowmove.EntryOptions{AgentProfileID: "profile-same"})
	if !errors.Is(err, workflowmove.ErrEntryProfileUnavailable) {
		t.Fatalf("incompatible profile: err = %v, want ErrEntryProfileUnavailable", err)
	}
	task, err := repo.GetTask(ctx, "task-executor")
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if task.WorkflowStepID != "step-source" {
		t.Fatalf("rejected move changed the task step to %q", task.WorkflowStepID)
	}
	if err := moveWithOptions(svc, ctx, "task-executor", "step-auto", &workflowmove.EntryOptions{AgentProfileID: "profile-global"}); err != nil {
		t.Fatalf("compatible profile: %v", err)
	}
	if len(validator.checked) != 2 {
		t.Fatalf("validator checked %v, want both profiles", validator.checked)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4
func TestService_MoveTaskStepOverrides_ImplicitExecutorDefersCompatibility(t *testing.T) {
	svc, ctx, repo := setupStepOverrideMoveWithRepo(t, "task-implicit-executor", true)
	svc.agentProfiles = scopedMoveProfiles()
	validator := &rejectingMoveProfileValidator{rejected: "profile-same"}
	svc.agentProfileExecutorValidator = validator

	err := moveWithOptions(svc, ctx, "task-implicit-executor", "step-auto", &workflowmove.EntryOptions{AgentProfileID: "profile-same"})
	if err != nil {
		t.Fatalf("move without a configured executor: %v", err)
	}
	if len(validator.checked) != 0 {
		t.Fatalf("validator checked %v without a configured executor", validator.checked)
	}
	task, err := repo.GetTask(ctx, "task-implicit-executor")
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if task.WorkflowStepID != "step-auto" {
		t.Fatalf("task step = %q, want step-auto", task.WorkflowStepID)
	}
}
