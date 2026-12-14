package orchestrator

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

type resumeTurnSettlementAgentManager struct {
	*mockAgentManager
	repo        *sqliterepo.Repository
	sessionID   string
	turnService TurnService
	startedTurn string
	running     atomic.Bool
}

func (m *resumeTurnSettlementAgentManager) IsAgentRunningForSession(context.Context, string) bool {
	return m.running.Load()
}

func (m *resumeTurnSettlementAgentManager) IsAgentReadyForPrompt(context.Context, string) bool {
	return m.running.Load()
}

func (m *resumeTurnSettlementAgentManager) StartAgentProcess(ctx context.Context, _ string) error {
	turn, err := m.turnService.StartTurn(ctx, m.sessionID)
	if err != nil {
		return err
	}
	m.startedTurn = turn.ID
	m.running.Store(true)
	session, err := m.repo.GetTaskSession(ctx, m.sessionID)
	if err != nil {
		return err
	}
	session.State = models.TaskSessionStateWaitingForInput
	session.UpdatedAt = time.Now().UTC()
	return m.repo.UpdateTaskSession(ctx, session)
}

// @covers AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.7
func TestResumeTaskSession_PredecessorTurnSettlesBeforeBootReadyStartsQueuedTurn(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	const taskID, sessionID = "task-turn-settle", "session-turn-settle"
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)

	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	session.AgentProfileID = "profile1"
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	seedExecutorRunning(t, repo, sessionID, taskID, "exec-turn-settle")

	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.turnService = &repoTurnService{repo: repo}
	predecessor, err := svc.turnService.StartTurn(ctx, sessionID)
	require.NoError(t, err)

	manager := &resumeTurnSettlementAgentManager{
		mockAgentManager: &mockAgentManager{
			repoForExecutionLookup: repo,
			launchAgentFunc: func(_ context.Context, _ *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
				return &executor.LaunchAgentResponse{
					AgentExecutionID: "exec-turn-settle-resumed", Status: v1.AgentStatusStarting,
				}, nil
			},
		},
		repo: repo, sessionID: sessionID, turnService: svc.turnService,
	}
	svc.agentManager = manager
	svc.executor = withTestExecutorActor(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))

	execution, err := svc.ResumeTaskSessionWithOptions(ctx, taskID, sessionID, executor.ResumeOptions{
		StartAgentSynchronously: true,
	})
	require.NoError(t, err)
	require.NotNil(t, execution)
	require.NotEmpty(t, manager.startedTurn, "successful startup must publish readiness")

	predecessorAfter, err := repo.GetTurn(ctx, predecessor.ID)
	require.NoError(t, err)
	require.NotNil(t, predecessorAfter.CompletedAt,
		"the resume must settle the turn that predated runtime admission")

	active, err := repo.GetActiveTurnBySessionID(ctx, sessionID)
	require.NoError(t, err)
	require.NotNil(t, active, "a turn started after boot readiness must stay open")
	require.Equal(t, manager.startedTurn, active.ID)
	require.Nil(t, active.CompletedAt)
}
