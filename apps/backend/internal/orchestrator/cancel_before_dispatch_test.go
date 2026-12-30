package orchestrator

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const (
	stoppedTaskID    = "task-stopped"
	stoppedSessionID = "session-stopped"
	stoppedPrompt    = "stopped prompt"
	nextPrompt       = "next prompt"
)

// heldHandover models an agent manager that holds the first prompt before
// dispatch. A cancel resolves that prompt as proven unsent.
type heldHandover struct {
	*retentionPromptAgentManager
	entered chan struct{}
	stopped chan struct{}
	stop    sync.Once

	mu   sync.Mutex
	sent []string
	held bool
}

func (h *heldHandover) prompt(
	_ context.Context, _, prompt string, _ []v1.MessageAttachment, _ bool,
) (*executor.PromptResult, error) {
	h.mu.Lock()
	first := !h.held
	h.held = true
	if !first {
		h.sent = append(h.sent, prompt)
	}
	h.mu.Unlock()
	if !first {
		return &executor.PromptResult{StopReason: "end_turn"}, nil
	}
	close(h.entered)
	<-h.stopped
	return nil, agentruntime.MarkPromptNotDispatched(
		&agentruntime.RequestNotSentError{Err: agentruntime.ErrPromptCancelledBeforeDispatch},
	)
}

func (h *heldHandover) stopHeldPrompt() {
	h.stop.Do(func() { close(h.stopped) })
}

func (h *heldHandover) StopPromptBeforeDispatch(context.Context, string) (bool, error) {
	h.stopHeldPrompt()
	return true, nil
}

func (h *heldHandover) sentPrompts() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.sent...)
}

type stoppedDispatchFixture struct {
	service  *Service
	repo     *sqliterepo.Repository
	manager  *heldHandover
	messages *mockMessageCreator
	storage  messagequeue.ManagedInputStorage
	entries  func() []messagequeue.QueuedMessage
}

func newStoppedDispatchFixture(t *testing.T) *stoppedDispatchFixture {
	t.Helper()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, stoppedTaskID, stoppedSessionID, models.TaskSessionStateWaitingForInput)
	seedExecutorRunning(t, repo, stoppedSessionID, stoppedTaskID, "exec-stopped")
	queueRepo, err := messagequeue.NewSQLiteRepository(repo.DBX(), repo.DBX())
	require.NoError(t, err)

	manager := &heldHandover{entered: make(chan struct{}), stopped: make(chan struct{})}
	manager.retentionPromptAgentManager = &retentionPromptAgentManager{durableDeliveryTestAgentManager: &durableDeliveryTestAgentManager{
		mockAgentManager: &mockAgentManager{
			isAgentRunning:         true,
			repoForExecutionLookup: repo,
			promptAgentFunc:        manager.prompt,
			cancelAgentFunc: func(context.Context, string) error {
				manager.stopHeldPrompt()
				return nil
			},
		},
		advertised: true,
		capability: agentruntime.DurableDeliveryCapability{Version: journal.CurrentVersion, Durable: true},
	}}
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, stoppedTaskID, v1.TaskStateInProgress)
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, manager)
	svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))
	svc.turnService = &repoTurnService{repo: repo}
	messages := &mockMessageCreator{}
	svc.messageCreator = messages
	svc.messageQueue = messagequeue.NewService(queueRepo, messagequeue.DefaultMaxPerSession, testLogger())
	svc.SetManagedInputStorage(svc.messageQueue.ManagedInputStorage())
	return &stoppedDispatchFixture{
		service: svc, repo: repo, manager: manager, messages: messages, storage: svc.messageQueue.ManagedInputStorage(),
		entries: func() []messagequeue.QueuedMessage {
			entries, listErr := queueRepo.ListBySession(context.Background(), stoppedSessionID)
			require.NoError(t, listErr)
			return entries
		},
	}
}

func (f *stoppedDispatchFixture) queue(t *testing.T, queuedBy string) *messagequeue.QueuedMessage {
	t.Helper()
	entry, err := f.service.messageQueue.QueueMessage(
		context.Background(), stoppedSessionID, stoppedTaskID, stoppedPrompt, "", queuedBy, false, nil,
	)
	require.NoError(t, err)
	return entry
}

func (f *stoppedDispatchFixture) sendDirect(*testing.T) {
	_, _ = f.service.PromptTask(
		context.Background(), stoppedTaskID, stoppedSessionID, stoppedPrompt, "", false, nil, false,
	)
}

func (f *stoppedDispatchFixture) sendQueued(t *testing.T) {
	ctx := context.Background()
	identity, err := f.service.messageQueue.ResolveSessionIdentity(ctx, stoppedTaskID, stoppedSessionID)
	require.NoError(t, err)
	reserved, dispatched, autoRun, err := f.service.messageQueue.ReserveQueuedWithAutoRunForSession(ctx, identity)
	require.NoError(t, err)
	require.True(t, autoRun && dispatched && reserved != nil)
	f.service.markQueuedDispatchInFlight(stoppedSessionID, reserved.ID)
	f.service.executeQueuedMessage(stoppedSessionID, reserved)
}

func (f *stoppedDispatchFixture) sendNow(t *testing.T) {
	ctx := context.Background()
	identity, err := f.service.messageQueue.ResolveSessionIdentity(ctx, stoppedTaskID, stoppedSessionID)
	require.NoError(t, err)
	claim, err := f.service.messageQueue.ClaimSendNowForSession(ctx, identity, f.entries())
	require.NoError(t, err)
	f.service.markQueuedDispatchInFlight(stoppedSessionID, claim.Dispatch.ID)
	f.service.executeSendNowClaim(claim)
}

// hold runs send until its prompt waits before dispatch, and returns a channel
// that closes when send returns.
func (f *stoppedDispatchFixture) hold(t *testing.T, send func(*testing.T)) <-chan struct{} {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		send(t)
	}()
	waitForStoppedDispatch(t, f.manager.entered, "the prompt did not reach its handover")
	return done
}

func waitForStoppedDispatch(t *testing.T, done <-chan struct{}, message string) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal(message)
	}
}

func (f *stoppedDispatchFixture) count(t *testing.T, query string) int {
	t.Helper()
	var count int
	require.NoError(t, f.repo.DBX().Get(&count, query, stoppedSessionID))
	return count
}

func TestCancelBeforeDispatchSettlesSession(t *testing.T) {
	cases := map[string]struct {
		queued bool
		send   func(*stoppedDispatchFixture, *testing.T)
	}{
		"direct":   {send: (*stoppedDispatchFixture).sendDirect},
		"queue":    {queued: true, send: (*stoppedDispatchFixture).sendQueued},
		"send now": {queued: true, send: (*stoppedDispatchFixture).sendNow},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			fixture := newStoppedDispatchFixture(t)
			if tc.queued {
				fixture.queue(t, messagequeue.QueuedByUser)
			}
			done := fixture.hold(t, func(t *testing.T) { tc.send(fixture, t) })

			require.NoError(t, fixture.service.CancelAgent(ctx, stoppedSessionID))
			waitForStoppedDispatch(t, done, "the stopped send did not return")

			session, err := fixture.repo.GetTaskSession(ctx, stoppedSessionID)
			require.NoError(t, err)
			require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
			require.Empty(t, fixture.entries(), "a stopped message must not return to the queue")
			require.Equal(t, 1, fixture.count(t, `SELECT COUNT(*) FROM task_session_turns WHERE task_session_id = ?`))
			require.Zero(t, fixture.count(t,
				`SELECT COUNT(*) FROM task_session_turns WHERE task_session_id = ? AND completed_at IS NULL`))
			require.Equal(t, 1, fixture.count(t,
				`SELECT COUNT(*) FROM agent_delivery_submissions WHERE session_id = ? AND state = 'failed'`))
			block, err := fixture.service.GetOpenSessionRecoveryBlock(ctx, stoppedSessionID)
			require.NoError(t, err)
			require.Nil(t, block)
			require.Len(t, fixture.messages.sessionMessages, 1, "one cancel message")

			_, err = fixture.service.PromptTask(ctx, stoppedTaskID, stoppedSessionID, nextPrompt, "", false, nil, false)
			require.NoError(t, err)
			sent := fixture.manager.sentPrompts()
			require.Len(t, sent, 1)
			require.Contains(t, sent[0], nextPrompt)
			require.NotContains(t, sent[0], stoppedPrompt)
		})
	}
}

func TestCancelBeforeDispatchByPeerKeepsQueuedMessage(t *testing.T) {
	fixture := newStoppedDispatchFixture(t)
	entry := fixture.queue(t, messagequeue.QueuedByUser)
	require.NotNil(t, entry)
	done := fixture.hold(t, fixture.sendQueued)

	require.NoError(t, fixture.manager.CancelAgent(context.Background(), stoppedSessionID))
	waitForStoppedDispatch(t, done, "the cancelled send did not return")

	entries := fixture.entries()
	require.Len(t, entries, 1, "only the user's Stop finishes an unsent message")
	require.Equal(t, stoppedPrompt, entries[0].Content)
}
