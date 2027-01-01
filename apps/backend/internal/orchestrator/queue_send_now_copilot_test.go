package orchestrator

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/stretchr/testify/require"
)

type agentStartedQueueManager struct {
	*mockAgentManager
	retired atomic.Bool
	resumes atomic.Int32
}

func (m *agentStartedQueueManager) EnsureAgentStartedTurnResumed(_ context.Context, sessionID string) error {
	if sessionID == "session-copilot" && m.retired.Swap(false) {
		m.resumes.Add(1)
	}
	return nil
}

type copilotSendNowFixture struct {
	ctx     context.Context
	repo    *sqliterepo.Repository
	service *Service
	manager *agentStartedQueueManager
	turns   *repoTurnService
	turn    *models.Turn
}

func newCopilotSendNowFixture(t *testing.T, cancelBlock chan struct{}, cancelEntered chan struct{}) *copilotSendNowFixture {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-copilot", "session-copilot", "step-copilot")
	seedExecutorRunning(t, repo, "session-copilot", "task-copilot", "exec-copilot")

	turns := &repoTurnService{repo: repo}
	turn, err := turns.StartTurn(ctx, "session-copilot")
	require.NoError(t, err)
	require.NoError(t, repo.UpdateTaskSessionState(
		ctx, "session-copilot", models.TaskSessionStateRunning, "",
	))

	manager := &agentStartedQueueManager{mockAgentManager: &mockAgentManager{
		repoForExecutionLookup: repo,
		cancelAgentBlock:       cancelBlock,
		cancelAgentEntered:     cancelEntered,
		promptDone:             make(chan struct{}),
	}}
	manager.isAgentRunningFn = func(context.Context, string) bool { return !manager.retired.Load() }
	manager.cancelAgentFunc = func(context.Context, string) error {
		manager.retired.Store(true)
		return nil
	}
	service := createTestServiceWithAgent(
		repo,
		newMockStepGetter(),
		newMockTaskRepo(),
		manager,
	)
	service.turnService = turns
	service.activeTurns.Store("session-copilot", turn.ID)
	service.executor = withTestCapabilities(executor.NewExecutor(
		manager,
		repo,
		testLogger(),
		executor.ExecutorConfig{},
	))
	service.messageCreator = &mockMessageCreator{}
	require.NoError(t, service.messageQueue.SetAutoRun(ctx, "session-copilot", false))
	service.messageQueue.SetAutoMergeEnabled(false)

	return &copilotSendNowFixture{
		ctx:     ctx,
		repo:    repo,
		service: service,
		manager: manager,
		turns:   turns,
		turn:    turn,
	}
}

func (f *copilotSendNowFixture) queueEntry(t *testing.T, content string) messagequeue.QueuedMessage {
	t.Helper()
	entry, err := f.service.messageQueue.QueueMessage(
		f.ctx,
		"session-copilot",
		"task-copilot",
		content,
		"",
		messagequeue.QueuedByUser,
		false,
		nil,
	)
	require.NoError(t, err)
	return *entry
}

func TestSendNowAgentStarted(t *testing.T) {
	t.Run("unconfirmed interruption retains all entries", func(t *testing.T) {
		fixture := newCopilotSendNowFixture(t, nil, nil)
		first := fixture.queueEntry(t, "first")
		middle := fixture.queueEntry(t, "middle")
		last := fixture.queueEntry(t, "last")

		fixture.manager.cancelAgentFunc = func(context.Context, string) error {
			return lifecycle.ErrAgentStartedInterruptUnconfirmed
		}

		_, err := fixture.service.SendQueuedNow(
			fixture.ctx,
			"session-copilot",
			QueueSendNowScopeEntry,
			middle.ID,
		)
		require.ErrorIs(t, err, lifecycle.ErrAgentStartedInterruptUnconfirmed)
		require.Equal(t, int32(1), fixture.manager.cancelAgentCalls.Load())

		status := fixture.service.messageQueue.GetStatus(fixture.ctx, "session-copilot")
		require.Equal(t, 3, status.Count)
		require.Equal(t, []string{first.ID, middle.ID, last.ID}, []string{
			status.Entries[0].ID,
			status.Entries[1].ID,
			status.Entries[2].ID,
		})
		require.Empty(t, fixture.manager.capturedPrompts)
	})

	t.Run("confirmed interruption dispatches middle once", func(t *testing.T) {
		block := make(chan struct{})
		entered := make(chan struct{}, 1)
		fixture := newCopilotSendNowFixture(t, block, entered)
		first := fixture.queueEntry(t, "first")
		middle := fixture.queueEntry(t, "middle")
		last := fixture.queueEntry(t, "last")

		done := make(chan error, 1)
		go func() {
			_, err := fixture.service.SendQueuedNow(
				fixture.ctx,
				"session-copilot",
				QueueSendNowScopeEntry,
				middle.ID,
			)
			done <- err
		}()

		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal("Send Now did not reach lifecycle cancellation")
		}
		require.Empty(t, fixture.manager.capturedPrompts)
		require.Equal(t, 3, fixture.service.messageQueue.GetStatus(
			fixture.ctx,
			"session-copilot",
		).Count)

		close(block)
		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(5 * time.Second):
			t.Fatal("Send Now did not finish after confirmed interruption")
		}
		select {
		case <-fixture.manager.promptDone:
		case <-time.After(5 * time.Second):
			t.Fatal("selected replacement prompt did not reach the provider")
		}

		require.Equal(t, int32(1), fixture.manager.cancelAgentCalls.Load())
		require.Equal(t, int32(1), fixture.manager.resumes.Load())
		require.Equal(t, []string{"middle"}, fixture.manager.capturedPrompts)
		status := fixture.service.messageQueue.GetStatus(fixture.ctx, "session-copilot")
		require.Len(t, status.Entries, 2)
		require.Equal(t, first.ID, status.Entries[0].ID)
		require.Equal(t, last.ID, status.Entries[1].ID)

		turn, err := fixture.repo.GetTurn(fixture.ctx, fixture.turn.ID)
		require.NoError(t, err)
		require.NotNil(t, turn.CompletedAt)
		task, err := fixture.repo.GetTask(fixture.ctx, "task-copilot")
		require.NoError(t, err)
		require.Equal(t, "step-copilot", task.WorkflowStepID)
	})
}
