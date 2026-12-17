package orchestrator

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// sessionlessAdmissionFixture records the task's launch executor in metadata.
// The tests pass no current session, as a move of a task without one does.
func sessionlessAdmissionFixture(t *testing.T) *workflowExecutorAdmissionFixture {
	t.Helper()
	ctx := context.Background()
	fixture := newWorkflowExecutorAdmissionFixture(t, v1.TaskStateCreated, models.TaskSessionStateCreated)
	task, err := fixture.repo.GetTask(ctx, "task-1")
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	task.Metadata = map[string]interface{}{
		models.MetaKeyExecutorID: "exec-1", models.MetaKeyExecutorProfileID: "deleted-profile",
	}
	if err := fixture.service.repo.UpdateTask(ctx, task); err != nil {
		t.Fatalf("update task: %v", err)
	}
	fixture.executor.SetExecutorAdmission(func(ctx context.Context, _, executorID, profileID string) (context.Context, error) {
		fixture.admissionCalls++
		fixture.admissionExecutorID = executorID
		fixture.admissionProfileID = profileID
		return ctx, repoerrors.ErrExecutorProfileNotFound
	})
	return fixture
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4
func TestPreflightWorkflowStepMove_SessionlessForcedStartChecksLaunchExecutor(t *testing.T) {
	ctx := context.Background()
	fixture := sessionlessAdmissionFixture(t)
	step := &wfmodels.WorkflowStep{ID: "step-2", WorkflowID: "wf-1"}
	forced := workflowmove.OverlayStep(step, &workflowmove.EntryOptions{AutoStart: boolPtrForTest(true)})

	err := fixture.service.PreflightWorkflowStepMove(ctx, "task-1", nil, forced)
	if !errors.Is(err, workflowmove.ErrDestinationExecutorUnavailable) {
		t.Fatalf("PreflightWorkflowStepMove() error = %v, want destination-executor refusal", err)
	}
	if fixture.admissionExecutorID != "exec-1" || fixture.admissionProfileID != "deleted-profile" {
		t.Fatalf("admission selection = (%q, %q), want the task's launch executor",
			fixture.admissionExecutorID, fixture.admissionProfileID)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4: a sessionless move that starts
// nothing, or carries no step overrides, keeps today's behavior.
func TestPreflightWorkflowStepMove_SessionlessWithoutForcedStartSkipsAdmission(t *testing.T) {
	ctx := context.Background()
	fixture := sessionlessAdmissionFixture(t)
	step := &wfmodels.WorkflowStep{ID: "step-2", WorkflowID: "wf-1"}

	for name, target := range map[string]*wfmodels.WorkflowStep{
		"no options": step,
		"no start":   workflowmove.OverlayStep(step, &workflowmove.EntryOptions{AgentProfileID: "profile-b"}),
	} {
		if err := fixture.service.PreflightWorkflowStepMove(ctx, "task-1", nil, target); err != nil {
			t.Fatalf("%s: PreflightWorkflowStepMove() error = %v, want nil", name, err)
		}
	}
	if fixture.admissionCalls != 0 {
		t.Fatalf("admission calls = %d, want 0", fixture.admissionCalls)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4: any one session override on a
// session-less move into an auto-start step checks the launch executor.
func TestPreflightWorkflowStepMove_SessionlessAutoStartChecksEachOverride(t *testing.T) {
	ctx := context.Background()
	step := &wfmodels.WorkflowStep{
		ID: "step-2", WorkflowID: "wf-1",
		Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}}},
	}
	for name, options := range map[string]*workflowmove.EntryOptions{
		"profile":        {AgentProfileID: "profile-b"},
		"model":          {Model: "mock-smart"},
		"config options": {ConfigOptions: map[string]string{"effort": "high"}},
		"session mode":   {SessionMode: "plan"},
		"plan mode on":   {PlanMode: boolPtrForTest(true)},
		"plan mode off":  {PlanMode: boolPtrForTest(false)},
	} {
		t.Run(name, func(t *testing.T) {
			fixture := sessionlessAdmissionFixture(t)
			err := fixture.service.PreflightWorkflowStepMove(ctx, "task-1", nil, workflowmove.OverlayStep(step, options))
			if !errors.Is(err, workflowmove.ErrDestinationExecutorUnavailable) {
				t.Fatalf("PreflightWorkflowStepMove() error = %v, want destination-executor refusal", err)
			}
		})
	}
}
