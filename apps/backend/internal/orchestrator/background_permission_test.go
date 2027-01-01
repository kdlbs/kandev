package orchestrator

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-AGENTS-ACP-V2-002.7
func TestBackgroundPermissionTurnAttribution(t *testing.T) {
	ctx := context.Background()
	request := func(svc *Service, creator *mockMessageCreator) string {
		var turnID string
		creator.permissionMessageCreateFn = func(_ context.Context, _, _, _, _, _, _, id string, _ []map[string]interface{}, _ string, _ map[string]interface{}, _ models.PermissionRequestMessageOptions) (string, error) {
			turnID = id
			return "permission-message-1", nil
		}
		svc.handlePermissionRequest(ctx, watcher.PermissionRequestData{
			TaskID: "task-1", TaskSessionID: "session-1", Background: true,
			RequestID: "request-1", PendingID: "pending-1", Title: "read",
			DeliveryStreamID: "stream-1", DeliverySequence: 5, ParentToolCallID: "agent-1",
		})
		require.Equal(t, "agent-1", creator.permissionMessageOptions.ParentToolCallID)
		return turnID
	}

	t.Run("idle foreground joins the latest turn and stays waiting", func(t *testing.T) {
		svc, creator, repo := wakeSettlementService(t)
		var handledTurnID string
		svc.SetUnattendedPermissionHandler(func(_ context.Context, _, _, _, turnID string) { handledTurnID = turnID })
		turn, err := svc.turnService.StartTurn(ctx, "session-1")
		require.NoError(t, err)
		require.NoError(t, svc.turnService.CompleteTurn(ctx, turn.ID))

		require.Equal(t, turn.ID, request(svc, creator))
		require.Equal(t, turn.ID, handledTurnID)
		svc.markSessionRunningAfterPermission(ctx, "session-1")

		turns, err := repo.ListTurnsBySession(ctx, "session-1")
		require.NoError(t, err)
		require.Len(t, turns, 1, "a background request must not open a turn")
		session, err := repo.GetTaskSession(ctx, "session-1")
		require.NoError(t, err)
		require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
	})

	t.Run("open foreground turn owns the request and resumes", func(t *testing.T) {
		svc, creator, repo := wakeSettlementService(t)
		turn, err := svc.turnService.StartTurn(ctx, "session-1")
		require.NoError(t, err)

		require.Equal(t, turn.ID, request(svc, creator))
		svc.markSessionRunningAfterPermission(ctx, "session-1")
		session, err := repo.GetTaskSession(ctx, "session-1")
		require.NoError(t, err)
		require.Equal(t, models.TaskSessionStateRunning, session.State)
	})
}

type backgroundBlockingAgentManager struct {
	*mockAgentManager
	blocked []string
}

func (m *backgroundBlockingAgentManager) BlockBackgroundRequestsBySessionID(_ context.Context, sessionID string) error {
	m.blocked = append(m.blocked, sessionID)
	return nil
}

// @covers AC-AGENTS-ACP-V2-002.7
func TestStopOnIdleSessionBlocksBackgroundRequests(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-stop", "session-stop", models.TaskSessionStateWaitingForInput)
	agentManager := &backgroundBlockingAgentManager{
		mockAgentManager: &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentManager)
	svc.turnService = &inactiveTurnService{}

	require.NoError(t, svc.CancelAgent(ctx, "session-stop"))
	require.Equal(t, []string{"session-stop"}, agentManager.blocked)
	require.Zero(t, agentManager.cancelAgentCalls.Load(), "an idle agent must not be cancelled")
}

// @covers AC-AGENTS-ACP-V2-002.7
func TestBackgroundPermissionDoesNotHoldPrompts(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	background := true
	agentManager := &mockAgentManager{
		repoForExecutionLookup: repo,
		listPermissionsFunc: func(context.Context, string) ([]streams.PendingAgentPermission, error) {
			return []streams.PendingAgentPermission{{PendingID: "pending", Background: background}}, nil
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentManager)
	svc.executor = executor.NewExecutor(agentManager, repo, testLogger(), executor.ExecutorConfig{})

	require.False(t, svc.sessionHasLivePendingPermission(ctx, "session"))
	require.True(t, svc.sessionHasAnyPendingPermission(ctx, "session"))
	background = false
	require.True(t, svc.sessionHasLivePendingPermission(ctx, "session"))
}

func TestSessionHasPendingUserInputIncludesOnlyForegroundPermissions(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-refresh-input", "session-refresh-input", models.TaskSessionStateWaitingForInput)
	background := false
	agentManager := &mockAgentManager{
		repoForExecutionLookup: repo,
		listPermissionsFunc: func(context.Context, string) ([]streams.PendingAgentPermission, error) {
			return []streams.PendingAgentPermission{{PendingID: "pending-permission", Background: background}}, nil
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentManager)
	svc.executor = executor.NewExecutor(agentManager, repo, testLogger(), executor.ExecutorConfig{})

	require.True(t, svc.SessionHasPendingUserInput(ctx, "session-refresh-input"),
		"a foreground permission keeps scheduled prompts behind the permission")
	background = true
	require.False(t, svc.SessionHasPendingUserInput(ctx, "session-refresh-input"),
		"a background permission does not hold foreground input")
}
