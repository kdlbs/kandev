package orchestrator

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	wfmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

// activeSessionListFailureRepo fails only the active session list read so a
// fallback test can prove the trigger neither acts nor consumes its cycle.
type activeSessionListFailureRepo struct {
	repoStore
	fail atomic.Bool
}

func (r *activeSessionListFailureRepo) ListActiveTaskSessionsByTaskID(
	ctx context.Context, taskID string,
) ([]*models.TaskSession, error) {
	if r.fail.Load() {
		return nil, errors.New("active session list unavailable")
	}
	return r.repoStore.ListActiveTaskSessionsByTaskID(ctx, taskID)
}

// TestProcessOnChildrenCompleted_PrefersActivePrimary pins the parent-source
// choice when a newer helper session is waiting: the active primary
// conversation owns the transition, receives the reset and prompt, and stays
// primary only when the destination keeps the current conversation.
func TestProcessOnChildrenCompleted_PrefersActivePrimary(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedParentWithNewerWaitingHelper(t, repo)

	stepGetter := newMockStepGetter()
	stepGetter.steps["step_wait"] = &wfmodels.WorkflowStep{
		ID: "step_wait", WorkflowID: "wf1", Name: "Wait", Position: 0,
		Events: wfmodels.StepEvents{
			OnChildrenCompleted: []wfmodels.GenericAction{{Type: wfmodels.GenericActionMoveToNext}},
		},
	}
	stepGetter.steps["step_done"] = &wfmodels.WorkflowStep{
		ID: "step_done", WorkflowID: "wf1", Name: "Verify", Position: 1, Prompt: "VERIFY",
		Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{
			{Type: wfmodels.OnEnterResetAgentContext},
			{Type: wfmodels.OnEnterAutoStartAgent},
		}},
	}

	agentMgr := &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo}
	svc := createEngineService(t, repo, stepGetter, agentMgr)
	recorder := &fakeStepHistoryRecorder{}
	svc.stepHistoryRecorder = recorder
	onEnterDone := make(chan struct{}, 1)
	svc.onProcessOnEnterComplete = func() { onEnterDone <- struct{}{} }

	now := time.Now().UTC()
	requireCreateTask(t, repo, &models.Task{
		ID: "child", WorkflowID: "wf1", Title: "Child", State: v1.TaskStateCompleted,
		ParentID: "parent", CreatedAt: now, UpdatedAt: now,
	})

	require.True(t, svc.processOnChildrenCompleted(ctx, "parent"))
	waitForChildrenCompletedOnEnter(t, onEnterDone)

	calls := recorder.Calls()
	require.Len(t, calls, 1)
	require.Equal(t, "session-a", calls[0].sessionID)
	require.Equal(t, "step_wait", calls[0].fromStepID)
	require.Equal(t, "step_done", calls[0].toStepID)
	require.Equal(t, wfmodels.StepTransitionTriggerChildrenCompleted, calls[0].trigger)

	agentMgr.mu.Lock()
	restartCalls := append([]string(nil), agentMgr.restartProcessCalls...)
	promptCalls := append([]promptCall(nil), agentMgr.capturedPromptCalls...)
	agentMgr.mu.Unlock()
	require.Equal(t, []string{"exec-a"}, restartCalls, "only the primary conversation may be reset")
	require.Len(t, promptCalls, 1, "only the primary conversation may receive the step prompt")
	require.Equal(t, "exec-a", promptCalls[0].ExecutionID)
	require.Contains(t, promptCalls[0].Prompt, "VERIFY")

	requireParentPrimarySessions(t, repo, "session-a", "session-b")

	require.False(t, svc.processOnChildrenCompleted(ctx, "parent"), "redelivery must be idempotent")
	assertNoChildrenCompletedOnEnter(t, onEnterDone)
	require.Len(t, recorder.Calls(), 1)
	agentMgr.mu.Lock()
	require.Len(t, agentMgr.capturedPromptCalls, 1)
	agentMgr.mu.Unlock()
	requireParentPrimarySessions(t, repo, "session-a", "session-b")
}

func seedParentWithNewerWaitingHelper(t *testing.T, repo *sqliterepo.Repository) {
	t.Helper()
	ctx := context.Background()
	seedSession(t, repo, "parent", "session-a", "step_wait")
	require.NoError(t, repo.UpdateTaskSessionState(
		ctx, "session-a", models.TaskSessionStateWaitingForInput, "",
	))
	require.NoError(t, repo.SetSessionPrimary(ctx, "session-a"))
	seedExecutorRunning(t, repo, "session-a", "parent", "exec-a")

	sessionA, err := repo.GetTaskSession(ctx, "session-a")
	require.NoError(t, err)
	startedB := sessionA.StartedAt.Add(time.Minute)
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-b", TaskID: "parent", State: models.TaskSessionStateWaitingForInput,
		StartedAt: startedB, UpdatedAt: startedB,
	}))
	seedExecutorRunning(t, repo, "session-b", "parent", "exec-b")

	sessions, err := repo.ListTaskSessions(ctx, "parent")
	require.NoError(t, err)
	require.Len(t, sessions, 2)
	require.Equal(t, "session-b", sessions[0].ID, "the helper must be the newer active session")
	require.False(t, sessions[0].IsPrimary)
	require.Equal(t, "session-a", sessions[1].ID)
	require.True(t, sessions[1].IsPrimary)
}

func requireParentPrimarySessions(t *testing.T, repo *sqliterepo.Repository, primaryID string, otherID string) {
	t.Helper()
	sessions, err := repo.ListTaskSessions(context.Background(), "parent")
	require.NoError(t, err)
	require.Len(t, sessions, 2)
	for _, session := range sessions {
		switch session.ID {
		case primaryID:
			require.True(t, session.IsPrimary, "session %s must remain primary", primaryID)
		case otherID:
			require.False(t, session.IsPrimary, "session %s must not be promoted", otherID)
		}
	}
}

// TestProcessOnChildrenCompleted_ActiveSessionFallback covers the selection
// and skip boundaries around the active-primary preference.
func TestProcessOnChildrenCompleted_ActiveSessionFallback(t *testing.T) {
	t.Run("inactive primary uses the newest active session", func(t *testing.T) {
		ctx := context.Background()
		repo := setupTestRepo(t)
		seedSession(t, repo, "parent", "session-a", "step_wait")
		require.NoError(t, repo.SetSessionPrimary(ctx, "session-a"))
		require.NoError(t, repo.UpdateTaskSessionState(ctx, "session-a", models.TaskSessionStateIdle, ""))
		sessionA, err := repo.GetTaskSession(ctx, "session-a")
		require.NoError(t, err)
		for i, id := range []string{"session-b", "session-c"} {
			started := sessionA.StartedAt.Add(time.Duration(i+1) * time.Minute)
			require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
				ID: id, TaskID: "parent", State: models.TaskSessionStateWaitingForInput,
				StartedAt: started, UpdatedAt: started,
			}))
			seedExecutorRunning(t, repo, id, "parent", "exec-"+id)
		}

		stepGetter := newMockStepGetter()
		stepGetter.steps["step_wait"] = &wfmodels.WorkflowStep{
			ID: "step_wait", WorkflowID: "wf1", Name: "Wait", Position: 0,
			Events: wfmodels.StepEvents{
				OnChildrenCompleted: []wfmodels.GenericAction{{Type: wfmodels.GenericActionMoveToNext}},
			},
		}
		stepGetter.steps["step_done"] = &wfmodels.WorkflowStep{
			ID: "step_done", WorkflowID: "wf1", Name: "Verify", Position: 1, Prompt: "VERIFY",
			Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{
				{Type: wfmodels.OnEnterResetAgentContext},
				{Type: wfmodels.OnEnterAutoStartAgent},
			}},
		}

		agentMgr := &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo}
		svc := createEngineService(t, repo, stepGetter, agentMgr)
		recorder := &fakeStepHistoryRecorder{}
		svc.stepHistoryRecorder = recorder
		onEnterDone := make(chan struct{}, 1)
		svc.onProcessOnEnterComplete = func() { onEnterDone <- struct{}{} }

		now := time.Now().UTC()
		requireCreateTask(t, repo, &models.Task{
			ID: "child", WorkflowID: "wf1", Title: "Child", State: v1.TaskStateCompleted,
			ParentID: "parent", CreatedAt: now, UpdatedAt: now,
		})

		require.True(t, svc.processOnChildrenCompleted(ctx, "parent"))
		waitForChildrenCompletedOnEnter(t, onEnterDone)

		calls := recorder.Calls()
		require.Len(t, calls, 1)
		require.Equal(t, "session-c", calls[0].sessionID,
			"the newest active session must win when no active session is primary")
		agentMgr.mu.Lock()
		require.Equal(t, []string{"exec-session-c"}, agentMgr.restartProcessCalls)
		require.Len(t, agentMgr.capturedPromptCalls, 1)
		require.Equal(t, "exec-session-c", agentMgr.capturedPromptCalls[0].ExecutionID)
		agentMgr.mu.Unlock()
	})

	t.Run("no eligible session skips without consuming the cycle", func(t *testing.T) {
		ctx := context.Background()
		repo := setupTestRepo(t)
		seedSession(t, repo, "parent", "session-a", "step_wait")
		require.NoError(t, repo.SetSessionPrimary(ctx, "session-a"))
		require.NoError(t, repo.UpdateTaskSessionState(ctx, "session-a", models.TaskSessionStateIdle, ""))

		stepGetter := childrenCompletedStepGetter()
		svc := createEngineService(t, repo, stepGetter, &mockAgentManager{repoForExecutionLookup: repo})
		recorder := &fakeStepHistoryRecorder{}
		svc.stepHistoryRecorder = recorder
		onEnterDone := make(chan struct{}, 1)
		svc.onProcessOnEnterComplete = func() { onEnterDone <- struct{}{} }

		now := time.Now().UTC()
		requireCreateTask(t, repo, &models.Task{
			ID: "child", WorkflowID: "wf1", Title: "Child", State: v1.TaskStateCompleted,
			ParentID: "parent", CreatedAt: now, UpdatedAt: now,
		})
		rows, err := repo.ListChildCompletionRows(ctx, "parent")
		require.NoError(t, err)
		operationID := childCompletionOperationID("parent", rows)

		require.False(t, svc.processOnChildrenCompleted(ctx, "parent"))
		assertParentWaitingForChildren(t, ctx, repo)
		assertNoChildrenCompletedOnEnter(t, onEnterDone)
		require.Empty(t, recorder.Calls())
		assertChildCompletionOperationNotApplied(t, ctx, svc, operationID)
		sessions, err := repo.ListTaskSessions(ctx, "parent")
		require.NoError(t, err)
		require.Len(t, sessions, 1, "an inactive primary must not cause session creation")

		require.NoError(t, repo.UpdateTaskSessionState(ctx, "session-a", models.TaskSessionStateWaitingForInput, ""))
		require.True(t, svc.processOnChildrenCompleted(ctx, "parent"),
			"a later eligible delivery must still resolve the same completion")
		waitForChildrenCompletedOnEnter(t, onEnterDone)
		assertParentMovedToDone(t, ctx, repo)
		assertChildCompletionOperationApplied(t, ctx, svc, operationID)
		require.Equal(t, "session-a", recorder.Calls()[0].sessionID)
	})

	t.Run("active session read failure retries the same wave", func(t *testing.T) {
		ctx := context.Background()
		repo := setupTestRepo(t)
		seedSession(t, repo, "parent", "session-a", "step_wait")
		require.NoError(t, repo.UpdateTaskSessionState(ctx, "session-a", models.TaskSessionStateWaitingForInput, ""))
		require.NoError(t, repo.SetSessionPrimary(ctx, "session-a"))
		seedExecutorRunning(t, repo, "session-a", "parent", "exec-a")

		stepGetter := childrenCompletedStepGetter()
		svc := createEngineService(t, repo, stepGetter,
			&mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo})
		recorder := &fakeStepHistoryRecorder{}
		svc.stepHistoryRecorder = recorder
		onEnterDone := make(chan struct{}, 1)
		svc.onProcessOnEnterComplete = func() { onEnterDone <- struct{}{} }
		failingRepo := &activeSessionListFailureRepo{repoStore: repo}
		svc.repo = failingRepo

		now := time.Now().UTC()
		requireCreateTask(t, repo, &models.Task{
			ID: "child", WorkflowID: "wf1", Title: "Child", State: v1.TaskStateCompleted,
			ParentID: "parent", CreatedAt: now, UpdatedAt: now,
		})
		rows, err := repo.ListChildCompletionRows(ctx, "parent")
		require.NoError(t, err)
		operationID := childCompletionOperationID("parent", rows)

		failingRepo.fail.Store(true)
		require.False(t, svc.processOnChildrenCompleted(ctx, "parent"))
		assertParentWaitingForChildren(t, ctx, repo)
		assertNoChildrenCompletedOnEnter(t, onEnterDone)
		require.Empty(t, recorder.Calls())
		assertChildCompletionOperationNotApplied(t, ctx, svc, operationID)

		failingRepo.fail.Store(false)
		require.True(t, svc.processOnChildrenCompleted(ctx, "parent"),
			"the same wave must succeed after the active session read recovers")
		waitForChildrenCompletedOnEnter(t, onEnterDone)
		assertParentMovedToDone(t, ctx, repo)
		assertChildCompletionOperationApplied(t, ctx, svc, operationID)
		require.Equal(t, "session-a", recorder.Calls()[0].sessionID)
	})
}
