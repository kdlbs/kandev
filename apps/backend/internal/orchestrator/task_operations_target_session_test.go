package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
)

func TestStartTaskWithLaunchContextUsesTargetSession(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-target-session", "session-primary", models.TaskSessionStateWaitingForInput)
	primary, err := repo.GetTaskSession(ctx, "session-primary")
	require.NoError(t, err)
	primary.AgentProfileID = "profile-1"
	require.NoError(t, repo.UpdateTaskSession(ctx, primary))

	now := time.Now().UTC()
	target := &models.TaskSession{
		ID:             "session-target",
		TaskID:         "task-target-session",
		AgentProfileID: "profile-1",
		State:          models.TaskSessionStateWaitingForInput,
		StartedAt:      now.Add(-time.Hour),
		UpdatedAt:      now.Add(-time.Minute),
	}
	require.NoError(t, repo.CreateTaskSession(ctx, target))

	task, err := repo.GetTask(ctx, "task-target-session")
	require.NoError(t, err)
	taskRepo := newMockTaskRepo()
	taskRepo.tasks[task.ID] = task.ToAPI()

	var launchReq *executor.LaunchAgentRequest
	agentMgr := &mockAgentManager{
		launchAgentFunc: func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			launchReq = req
			return &executor.LaunchAgentResponse{AgentExecutionID: "exec-target"}, nil
		},
	}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, agentMgr)

	_, err = svc.StartTaskWithLaunchContext(ctx, task.ID, "profile-1", executor.LaunchContext{
		Prompt:          "Reply to the selected conversation",
		TargetSessionID: "session-target",
	})
	require.NoError(t, err)
	require.NotNil(t, launchReq)
	require.Equal(t, "session-target", launchReq.SessionID)
}
