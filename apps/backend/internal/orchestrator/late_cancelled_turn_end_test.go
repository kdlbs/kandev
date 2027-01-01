package orchestrator

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-003.4
func TestLateCancelledTurnEndClosesReopenedTurn(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	steps, ids := buildWorkflowFromJSON(t, developmentWorkflowJSON)
	step := ids["New Step"]
	// Stop already evaluated this step, so its late end must not advance it again.
	steps.steps[step].CancelTriggersTurnComplete = true
	seedSession(t, repo, "task", "session", step)
	setSessionExecID(t, repo, "session", "exec")
	setSessionState(t, ctx, repo, "session", models.TaskSessionStateWaitingForInput)

	var prompts int
	manager := &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo}
	manager.promptAgentFunc = func(context.Context, string, string, []v1.MessageAttachment, bool) (*executor.PromptResult, error) {
		prompts++
		return &executor.PromptResult{StopReason: "end_turn"}, nil
	}
	svc := createEngineService(t, repo, steps, manager)
	svc.turnService = &repoTurnService{repo: repo}

	// Late output of the stopped prompt reopened the session.
	require.NotEmpty(t, svc.startTurnForSession(ctx, "session"))
	svc.setSessionRunning(ctx, "task", "session")
	require.Equal(t, models.TaskSessionStateRunning, mustGetSession(t, repo, "session").State)

	svc.handleAgentReady(ctx, watcher.AgentEventData{
		TaskID: "task", SessionID: "session", AgentExecutionID: "exec",
		DeliveryStreamID: "stream", DeliverySequence: 9,
		DeliveryOutcome: string(models.DeliverySubmissionCancelled), CancelledPromptEnd: true,
	})

	require.Equal(t, models.TaskSessionStateWaitingForInput, mustGetSession(t, repo, "session").State)
	active, err := svc.peekActiveTurnID(ctx, "session")
	require.NoError(t, err)
	require.Empty(t, active, "the reopened turn is still open")
	task, err := repo.GetTask(ctx, "task")
	require.NoError(t, err)
	require.Equal(t, step, task.WorkflowStepID, "the late end advanced the workflow")
	block, err := svc.GetOpenSessionRecoveryBlock(ctx, "session")
	require.NoError(t, err)
	require.Nil(t, block)

	_, err = svc.PromptTask(ctx, "task", "session", "next", "", false, nil, false)
	require.NoError(t, err)
	require.Equal(t, 1, prompts)
}
