package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func newSendNowFailureNoticeFixture(
	t *testing.T,
	prompt func(attempt int32) (*executor.PromptResult, error),
) (*sendNowRestoreDrainFixture, *mockMessageCreator) {
	t.Helper()
	fixture := newSendNowRestoreDrainFixture(t, prompt, nil)
	messages := &mockMessageCreator{}
	fixture.svc.messageCreator = messages
	return fixture, messages
}

func holdRestoredSendNowQueue(t *testing.T, fixture *sendNowRestoreDrainFixture) {
	t.Helper()
	require.NoError(t, fixture.svc.messageQueue.SetAutoRun(context.Background(), "session-1", false))
}

func requireSendNowFailureWarning(t *testing.T, messages *mockMessageCreator, rawError string) {
	t.Helper()
	require.Len(t, messages.sessionMessages, 1, "one failed attempt must add exactly one warning")
	warning := messages.sessionMessages[0]
	require.Equal(t, "task-1", warning.taskID)
	require.Equal(t, "session-1", warning.sessionID)
	require.Equal(t, string(v1.MessageTypeStatus), warning.messageType)
	require.Empty(t, warning.turnID, "the warning must not adopt an active turn")
	require.Equal(t, "warning", warning.metadata["variant"])
	require.Equal(t, "send_now_failed", warning.metadata["kind"])
	require.NotContains(t, warning.content, rawError)
	require.NotContains(t, fmt.Sprint(warning.metadata), rawError)
}

func TestSendNowFailureNoticeForHeldRestoredQueue(t *testing.T) {
	const rawError = "provider exploded: secret raw detail"
	fixture, messages := newSendNowFailureNoticeFixture(t, func(int32) (*executor.PromptResult, error) {
		return nil, errors.New(rawError)
	})
	holdRestoredSendNowQueue(t, fixture)

	fixture.runWorker(context.Background())

	status := fixture.svc.messageQueue.GetStatus(context.Background(), "session-1")
	require.Equal(t, 1, status.Count)
	require.Equal(t, "queued while the turn runs", status.Entries[0].Content)
	requireSendNowFailureWarning(t, messages, rawError)
	_, active := fixture.svc.activeTurns.Load("session-1")
	require.False(t, active, "the warning must not start a turn")
}

func TestSendNowFailureNoticeSkipsDeliveredMessage(t *testing.T) {
	fixture, messages := newSendNowFailureNoticeFixture(t, func(int32) (*executor.PromptResult, error) {
		return &executor.PromptResult{StopReason: "end_turn"}, nil
	})
	holdRestoredSendNowQueue(t, fixture)

	fixture.runWorker(context.Background())

	require.Equal(t, 0, fixture.svc.messageQueue.GetStatus(context.Background(), "session-1").Count)
	require.Empty(t, messages.sessionMessages, "a delivered Send Now must not add a failure warning")
}

func TestSendNowFailureNoticeAddsOneWarningPerAttempt(t *testing.T) {
	fixture, messages := newSendNowFailureNoticeFixture(t, func(int32) (*executor.PromptResult, error) {
		return nil, errors.New("provider could not start")
	})
	holdRestoredSendNowQueue(t, fixture)

	fixture.runWorker(context.Background())
	status := fixture.svc.messageQueue.GetStatus(context.Background(), "session-1")
	require.Equal(t, 1, status.Count)
	claim, err := fixture.svc.messageQueue.ClaimSendNow(
		context.Background(), "session-1", []messagequeue.QueuedMessage{status.Entries[0]},
	)
	require.NoError(t, err)
	fixture.claim = claim
	fixture.svc.markQueuedDispatchInFlight("session-1", claim.Dispatch.ID)
	holdRestoredSendNowQueue(t, fixture)

	fixture.runWorker(context.Background())

	require.Len(t, messages.sessionMessages, 2, "each failed attempt adds its own warning")
}

func TestSendNowFailureNoticeSkipsUserStop(t *testing.T) {
	fixture, messages := newSendNowFailureNoticeFixture(t, func(int32) (*executor.PromptResult, error) {
		return nil, agentruntime.MarkPromptNotDispatched(
			&agentruntime.RequestNotSentError{Err: agentruntime.ErrPromptCancelledBeforeDispatch},
		)
	})
	fixture.svc.markQueuedDispatchStoppedByUser("session-1")

	fixture.runWorker(context.Background())

	require.Equal(t, 0, fixture.svc.messageQueue.GetStatus(context.Background(), "session-1").Count)
	require.Empty(t, messages.sessionMessages, "a user Stop must not add the failure warning")
}

func TestSendNowFailureNoticeSkipsBackendShutdown(t *testing.T) {
	fixture, messages := newSendNowFailureNoticeFixture(t, func(int32) (*executor.PromptResult, error) {
		return nil, errors.New("provider unavailable during shutdown")
	})
	workerCtx, cancel := context.WithCancel(context.Background())
	cancel()

	fixture.runWorker(workerCtx)

	require.Equal(t, 1, fixture.svc.messageQueue.GetStatus(context.Background(), "session-1").Count,
		"shutdown still restores the claimed message")
	require.Empty(t, messages.sessionMessages, "backend shutdown must not add the failure warning")
}

func TestSendNowFailureNoticeWriteFailureKeepsQueue(t *testing.T) {
	fixture, messages := newSendNowFailureNoticeFixture(t, func(int32) (*executor.PromptResult, error) {
		return nil, errors.New("provider could not start")
	})
	messages.sessionMessageErr = errors.New("history write failed")
	holdRestoredSendNowQueue(t, fixture)

	fixture.runWorker(context.Background())

	require.Equal(t, 1, fixture.svc.messageQueue.GetStatus(context.Background(), "session-1").Count)
	require.Empty(t, messages.sessionMessages)
}

type replaceableIdentityQueueRepository struct {
	messagequeue.Repository
	mu       sync.Mutex
	replaced bool
}

func (r *replaceableIdentityQueueRepository) replaceIdentity() {
	r.mu.Lock()
	r.replaced = true
	r.mu.Unlock()
}

func (r *replaceableIdentityQueueRepository) ResolveSessionIdentity(
	ctx context.Context,
	taskID, sessionID string,
) (messagequeue.QueueSessionIdentity, error) {
	identity, err := r.Repository.ResolveSessionIdentity(ctx, taskID, sessionID)
	if err != nil {
		return identity, err
	}
	r.mu.Lock()
	replaced := r.replaced
	r.mu.Unlock()
	if replaced {
		identity.SessionIncarnationID += "-replaced"
	}
	return identity, nil
}

func newSendNowIdentityChangeFixture(
	t *testing.T,
	onPrompt func(*replaceableIdentityQueueRepository),
) (*sendNowRestoreDrainFixture, *mockMessageCreator) {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "step-1")
	seedExecutorRunning(t, repo, "session-1", "task-1", "exec-1")
	session, err := repo.GetTaskSession(ctx, "session-1")
	require.NoError(t, err)
	session.State = models.TaskSessionStateWaitingForInput
	require.NoError(t, repo.UpdateTaskSession(ctx, session))

	queueRepo := &replaceableIdentityQueueRepository{
		Repository: messagequeue.NewMemoryRepository(),
	}
	fixture := &sendNowRestoreDrainFixture{workerDone: make(chan struct{})}
	fixture.agentMgr = &mockAgentManager{
		isAgentRunning:         true,
		repoForExecutionLookup: repo,
		promptAgentFunc: func(
			context.Context, string, string, []v1.MessageAttachment, bool,
		) (*executor.PromptResult, error) {
			if onPrompt != nil {
				onPrompt(queueRepo)
			}
			return nil, errors.New("provider failed after the session identity changed")
		},
	}
	fixture.svc = createTestServiceWithAgent(repo, newQueueTestStepGetter("step-1"), newMockTaskRepo(), fixture.agentMgr)
	fixture.svc.executor = withTestCapabilities(executor.NewExecutor(fixture.agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	messages := &mockMessageCreator{}
	fixture.svc.messageCreator = messages

	queue := messagequeue.NewService(queueRepo, messagequeue.DefaultMaxPerSession, testLogger())
	fixture.svc.messageQueue = queue
	identity, err := queue.ResolveSessionIdentity(ctx, "task-1", "session-1")
	require.NoError(t, err)
	source, err := queue.QueueMessageWithMetadataForSession(
		ctx, identity, "queued while the turn runs", "", messagequeue.QueuedByUser, false, nil, nil,
	)
	require.NoError(t, err)
	claim, err := queue.ClaimSendNowForSession(ctx, identity, []messagequeue.QueuedMessage{*source})
	require.NoError(t, err)
	fixture.claim = claim
	fixture.svc.markQueuedDispatchInFlight("session-1", claim.Dispatch.ID)
	require.NoError(t, queue.SetAutoRun(ctx, "session-1", false))
	if onPrompt == nil {
		queueRepo.replaceIdentity()
	}
	return fixture, messages
}

func TestSendNowFailureNoticeSkipsReplacedSession(t *testing.T) {
	fixture, messages := newSendNowIdentityChangeFixture(t, nil)

	fixture.runWorker(context.Background())

	require.Equal(t, 1, fixture.svc.messageQueue.GetStatus(context.Background(), "session-1").Count)
	require.Empty(t, messages.sessionMessages, "a replaced session must not add the failure warning")
}

func TestSendNowFailureNoticeSkipsIdentityChangedDuringPrompt(t *testing.T) {
	fixture, messages := newSendNowIdentityChangeFixture(t, func(repo *replaceableIdentityQueueRepository) {
		repo.replaceIdentity()
	})

	fixture.runWorker(context.Background())

	require.Equal(t, 1, fixture.svc.messageQueue.GetStatus(context.Background(), "session-1").Count)
	require.Empty(t, messages.sessionMessages,
		"a session replaced while the prompt failed must not add the failure warning")
}

func TestSendNowFailureNoticeSkipsCapacityWait(t *testing.T) {
	ctx := context.Background()
	svc, manager, repo := capacityTestService(t, 1)
	messages := &mockMessageCreator{}
	svc.messageCreator = messages
	seedTaskAndSession(t, repo, "filler-task", "filler-session", models.TaskSessionStateRunning)
	seedTaskAndSession(t, repo, "task-1", "session-1", models.TaskSessionStateWaitingForInput)
	seedExecutorRunning(t, repo, "session-1", "task-1", "exec-1")
	markTargetPromptReady(t, svc, "task-1", "session-1", "exec-1")
	filler, refusal := svc.sessionCeiling.admitTurn(ctx, turnAdmissionRequest{
		taskID: "filler-task", sessionID: "filler-session",
		intent: turnCapacityBounded, seam: "filler",
	})
	require.Nil(t, refusal)
	defer filler.release()
	source, err := svc.messageQueue.QueueMessage(
		ctx, "session-1", "task-1", "external follow-up", "", messagequeue.QueuedByUser, false, nil,
	)
	require.NoError(t, err)
	require.NoError(t, svc.messageQueue.SetAutoRun(ctx, "session-1", false))
	identity, err := svc.messageQueue.ResolveSessionIdentity(ctx, "task-1", "session-1")
	require.NoError(t, err)
	claim, err := svc.messageQueue.ClaimSendNowForSessionPreservingAutoRun(
		ctx, identity, []messagequeue.QueuedMessage{*source},
	)
	require.NoError(t, err)
	claim.CapacityBounded = true
	svc.markQueuedDispatchInFlight("session-1", claim.Dispatch.ID)

	svc.executeSendNowClaimWithContext(ctx, claim, nil)

	require.Empty(t, manager.capturedPrompts)
	require.Equal(t, 1, svc.messageQueue.GetStatus(ctx, "session-1").Count)
	require.Empty(t, messages.sessionMessages, "waiting for session capacity is not a failed start")
}

func TestSendNowFailureNoticeShowsWhenAnotherFIFODispatchIsInFlight(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "step-1")
	seedExecutorRunning(t, repo, "session-1", "task-1", "exec-1")
	session, err := repo.GetTaskSession(ctx, "session-1")
	require.NoError(t, err)
	session.State = models.TaskSessionStateWaitingForInput
	require.NoError(t, repo.UpdateTaskSession(ctx, session))

	fifoStarted := make(chan struct{})
	releaseFIFO := make(chan struct{})
	var fifoOnce sync.Once
	var prompts atomic.Int32
	agentMgr := &mockAgentManager{
		isAgentRunning:         true,
		repoForExecutionLookup: repo,
		promptAgentFunc: func(
			context.Context, string, string, []v1.MessageAttachment, bool,
		) (*executor.PromptResult, error) {
			if prompts.Add(1) == 1 {
				return nil, errors.New("provider could not start")
			}
			fifoOnce.Do(func() { close(fifoStarted) })
			<-releaseFIFO
			return &executor.PromptResult{}, nil
		},
	}
	svc := createTestServiceWithAgent(repo, newQueueTestStepGetter("step-1"), newMockTaskRepo(), agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	messages := &mockMessageCreator{}
	svc.messageCreator = messages
	queue := messagequeue.NewService(
		newAuthoritativeMemoryRepository(repo), messagequeue.DefaultMaxPerSession, testLogger(),
	)
	svc.messageQueue = queue
	queue.SetAutoMergeEnabled(false)
	_, err = queue.QueueMessage(
		ctx, "session-1", "task-1", "older FIFO message", "", messagequeue.QueuedByUser, false, nil,
	)
	require.NoError(t, err)
	target, err := queue.QueueMessage(
		ctx, "session-1", "task-1", "queued while the turn runs", "", messagequeue.QueuedByUser, false, nil,
	)
	require.NoError(t, err)
	claim, err := queue.ClaimSendNow(ctx, "session-1", []messagequeue.QueuedMessage{*target})
	require.NoError(t, err)
	svc.markQueuedDispatchInFlight("session-1", claim.Dispatch.ID)

	fifoDone := make(chan struct{})
	var fifoDoneOnce sync.Once
	svc.onQueuedMessageExecutionComplete = func() {
		fifoDoneOnce.Do(func() { close(fifoDone) })
	}

	svc.executeSendNowClaimWithContext(ctx, claim, nil)
	select {
	case <-fifoStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("the deferred drain did not start the older FIFO entry")
	}
	status := queue.GetStatus(ctx, "session-1")
	require.Equal(t, 1, status.Count)
	require.Equal(t, "queued while the turn runs", status.Entries[0].Content)
	requireSendNowFailureWarning(t, messages, "provider could not start")

	close(releaseFIFO)
	select {
	case <-fifoDone:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the in-flight FIFO dispatch to complete")
	}
}
