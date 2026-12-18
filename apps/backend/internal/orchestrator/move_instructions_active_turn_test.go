package orchestrator

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.3: a move with Start agent Off and
// instructions into a session that is mid-turn queues the instructions once for
// the agent's next turn, and never the step prompt.
func TestMoveInstructionsQueueDuringActiveTurnWithStartAgentOff(t *testing.T) {
	for name, extra := range map[string][]wfmodels.OnEnterAction{
		"no other on-enter action": nil,
		"another on-enter action":  {{Type: wfmodels.OnEnterEnablePlanMode}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			seedSession(t, repo, "t1", "s1", "step1")
			session, err := repo.GetTaskSession(ctx, "s1")
			require.NoError(t, err)
			session.State = models.TaskSessionStateRunning
			session.AgentExecutionID = "exec-1"
			seedExecutorRunning(t, repo, session.ID, session.TaskID, "exec-1")
			require.NoError(t, repo.UpdateTaskSession(ctx, session))

			agentMgr := &mockAgentManager{isAgentRunning: true}
			svc := createTestServiceWithAgent(repo, newQueueTestStepGetter("step1"), newMockTaskRepo(), agentMgr)
			queue := newSQLiteQueueForTaskRepo(t, repo)
			svc.messageQueue = queue
			svc.activeTurns.Store(session.ID, "turn-live")

			actions := append([]wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}}, extra...)
			step := workflowmove.OverlayStep(&wfmodels.WorkflowStep{
				ID: "step2", WorkflowID: "wf1", Name: "Review", Prompt: "Durable review instructions.",
				Events: wfmodels.StepEvents{OnEnter: actions},
			}, &workflowmove.EntryOptions{Instructions: "check the migration", AutoStart: boolPtrForTest(false)})

			svc.processOnEnter(ctx, "t1", session, step, "task description", 0, nil)

			queued, ok := queue.TakeQueued(ctx, session.ID)
			require.True(t, ok, "the move's instructions were not queued for the next turn")
			require.Contains(t, queued.Content, "check the migration")
			require.NotContains(t, queued.Content, "Durable review instructions.")
			_, again := queue.TakeQueued(ctx, session.ID)
			require.False(t, again, "the instructions were queued more than once")
		})
	}
}
