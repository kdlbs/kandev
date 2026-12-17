package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

// seedRecipientSessions seeds an older initial session and a newer current
// session with the given passthrough flags and returns the current session.
func seedRecipientSessions(t *testing.T, initialPassthrough, currentPassthrough bool) (*Service, *models.TaskSession) {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s-initial", "step1")
	initial, err := repo.GetTaskSession(ctx, "s-initial")
	require.NoError(t, err)
	initial.IsPassthrough = initialPassthrough
	initial.AgentProfileID = "profile-initial"
	initial.StartedAt = time.Now().UTC().Add(-time.Hour)
	require.NoError(t, repo.UpdateTaskSession(ctx, initial))
	now := time.Now().UTC()
	current := &models.TaskSession{
		ID: "s-current", TaskID: "t1", AgentProfileID: "profile-current", IsPassthrough: currentPassthrough,
		State: models.TaskSessionStateWaitingForInput, StartedAt: now, UpdatedAt: now,
		Metadata: map[string]interface{}{models.SessionMetaKeyCreatedBy: models.SessionCreatedByWorkflowSwitch},
	}
	require.NoError(t, repo.CreateTaskSession(ctx, current))
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	return svc, current
}

func initialTargetStep() *wfmodels.WorkflowStep {
	return &wfmodels.WorkflowStep{
		ID: "step2", WorkflowID: "wf1", Position: 1,
		SessionTarget: &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetInitial},
		Events:        wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}}},
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.5: the passthrough check uses the
// session the step's explicit target routes to, not the current session.
func TestMoveRecipientPassthrough_ExplicitTargetUsesTheTargetSession(t *testing.T) {
	ctx := context.Background()

	svc, current := seedRecipientSessions(t, true, false)
	task, err := svc.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	passthrough, err := svc.MoveRecipientPassthrough(ctx, task, current, initialTargetStep())
	require.NoError(t, err)
	require.True(t, passthrough, "a CLI initial session was accepted as an ACP recipient")

	svc, current = seedRecipientSessions(t, false, true)
	task, err = svc.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	passthrough, err = svc.MoveRecipientPassthrough(ctx, task, current, initialTargetStep())
	require.NoError(t, err)
	require.False(t, passthrough, "a valid ACP initial session was rejected")
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.5: a session-less move checks the
// profile its first start resolves to.
func TestMoveRecipientPassthrough_SessionlessUsesTheFirstStartProfile(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedChainStepTask(t, repo, deferredChainTaskID)
	agentMgr := &mockAgentManager{isPassthrough: true}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	task, err := repo.GetTask(ctx, deferredChainTaskID)
	require.NoError(t, err)
	step := &wfmodels.WorkflowStep{
		ID: "step2", WorkflowID: task.WorkflowID, AgentProfileID: "profile-cli",
		Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}}},
	}

	passthrough, err := svc.MoveRecipientPassthrough(ctx, task, nil, step)
	require.NoError(t, err)
	require.True(t, passthrough, "a session-less start on a CLI profile was accepted")
}
