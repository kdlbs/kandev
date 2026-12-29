package orchestrator

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// setWorkflowDefaultProfile stores the default that the capture reads, matching
// what a test's step getter reports.
func setWorkflowDefaultProfile(t *testing.T, repo *sqliterepo.Repository, workflowID, profileID string) {
	t.Helper()
	ctx := context.Background()
	workflow, err := repo.GetWorkflow(ctx, workflowID)
	require.NoError(t, err)
	workflow.AgentProfileID = profileID
	require.NoError(t, repo.UpdateWorkflow(ctx, workflow))
}

// A prompt can be the first agent start of a session whose workspace was
// prepared earlier. That start pins the task and runs the recorded profile.
// A start that fails after recording the task leaves the session unchanged, so
// the next start applies the record.
// @covers AC-TASKS-WORKFLOW-PROFILE-PINNING-001.1, AC-TASKS-WORKFLOW-PROFILE-PINNING-001.3, AC-TASKS-WORKFLOW-PROFILE-PINNING-001.7
func TestPreparedSessionFirstStartPinsTaskAndUsesRecordedProfile(t *testing.T) {
	for _, tc := range []struct {
		name        string
		adHoc       bool
		failFirst   bool
		pinnedFirst bool
		wantPinned  bool
		wantProfile string
	}{
		{name: "workflow session", wantPinned: true, wantProfile: "profile-current"},
		{name: "workflow session after a failed start", failFirst: true, wantPinned: true, wantProfile: "profile-current"},
		{name: "ad hoc session", adHoc: true, wantProfile: "profile-prepared"},
		{name: "ad hoc session on a pinned task", adHoc: true, pinnedFirst: true, wantPinned: true, wantProfile: "profile-prepared"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			seedTaskAndSessionWithStep(t, repo, "task1", "session1", "step1")
			seedExecutorRunning(t, repo, "session1", "task1", "exec-prepared")
			setWorkflowDefaultProfile(t, repo, "wf1", "profile-current")
			session, err := repo.GetTaskSession(ctx, "session1")
			require.NoError(t, err)
			session.State = models.TaskSessionStateCreated
			session.AgentExecutionID = "exec-prepared"
			session.AgentProfileID = "profile-prepared"
			require.NoError(t, repo.UpdateTaskSession(ctx, session))
			if tc.adHoc {
				require.NoError(t, repo.SetSessionMetadataKey(ctx, "session1", models.SessionMetaKeyAdHoc, true))
			}

			stepGetter := newMockStepGetter()
			stepGetter.steps["step1"] = &wfmodels.WorkflowStep{ID: "step1", WorkflowID: "wf1"}
			stepGetter.workflowAgentProfileID = "profile-current"
			started := false
			agentManager := &sessionUpdatingAgentManager{
				mockAgentManager: &mockAgentManager{
					getExecutionIDForSessionFunc: func(context.Context, string) (string, error) { return "exec-prepared", nil },
					isAgentReadyFn:               func(context.Context, string) bool { return started },
				},
				repo: repo, sessionID: "session1", taskID: "task1", onStartCalled: &started,
			}
			taskRepo := newMockTaskRepo()
			taskRepo.tasks["task1"] = &v1.Task{ID: "task1", Title: "Task", State: v1.TaskStateInProgress}
			svc := createTestServiceWithScheduler(repo, stepGetter, taskRepo, agentManager)

			if tc.pinnedFirst {
				_, captured, err := repo.CaptureWorkflowProfileSnapshot(ctx, "task1", false)
				require.NoError(t, err)
				require.True(t, captured)
			}
			if tc.failFirst {
				readErr := errors.New("workflow step unavailable")
				stepGetter.getStepFunc = func(context.Context, string) (*wfmodels.WorkflowStep, error) { return nil, readErr }
				session, err = repo.GetTaskSession(ctx, "session1")
				require.NoError(t, err)
				require.ErrorIs(t, svc.ensureSessionRunning(ctx, "session1", session, launchOriginManual), readErr)
				require.False(t, started, "a failed start must not run the prepared profile")
				stepGetter.getStepFunc = nil
			}

			session, err = repo.GetTaskSession(ctx, "session1")
			require.NoError(t, err)
			require.NoError(t, svc.ensureSessionRunning(ctx, "session1", session, launchOriginManual))

			require.True(t, started, "the agent must start")
			task, err := repo.GetTask(ctx, "task1")
			require.NoError(t, err)
			require.Equal(t, tc.wantPinned, task.WorkflowProfileSnapshot != nil)
			stored, err := repo.GetTaskSession(ctx, "session1")
			require.NoError(t, err)
			require.Equal(t, tc.wantProfile, stored.AgentProfileID)
		})
	}
}

// A task without its own or a workflow profile previews the profile it was
// created with, even when workflow settings cannot be read.
func TestPreviewStepAgentProfileKeepsTaskProfileWhenWorkflowReadFails(t *testing.T) {
	ctx := context.Background()
	stepGetter := newMockStepGetter()
	stepGetter.workflowMetaErr = errors.New("workflow settings unavailable")
	svc := createTestService(setupTestRepo(t), stepGetter, newMockTaskRepo())
	step := &wfmodels.WorkflowStep{ID: "step1", WorkflowID: "wf1"}
	task := &models.Task{
		ID: "task1", WorkflowID: "wf1",
		Metadata: map[string]interface{}{models.MetaKeyAgentProfileID: "profile-task"},
	}

	profileID, err := svc.previewStepAgentProfile(ctx, step, task, true)
	require.NoError(t, err)
	require.Equal(t, "profile-task", profileID)

	_, err = svc.previewStepAgentProfile(ctx, step, task, false)
	require.ErrorIs(t, err, stepGetter.workflowMetaErr, "a task with a session must not hide the failed read")
}
