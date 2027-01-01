package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

type refusedQueueFixture struct {
	svc      *Service
	agent    *mockAgentManager
	messages *mockMessageCreator
	logs     *observer.ObservedLogs
	// refusals is the number of prompt attempts the provider still refuses.
	refusals atomic.Int32
	// onRefusal runs while the dispatch worker still owns the queue entry.
	onRefusal func()
}

func newRefusedQueueFixture(t *testing.T) *refusedQueueFixture {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	seedExecutorRunning(t, repo, "s1", "t1", "exec-1")
	session, err := repo.GetTaskSession(ctx, "s1")
	require.NoError(t, err)
	session.State = models.TaskSessionStateWaitingForInput
	require.NoError(t, repo.UpdateTaskSession(ctx, session))

	f := &refusedQueueFixture{messages: &mockMessageCreator{}}
	f.agent = &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo}
	f.agent.promptAgentFunc = func(context.Context, string, string, []v1.MessageAttachment, bool) (*executor.PromptResult, error) {
		if f.refusals.Add(-1) < 0 {
			return &executor.PromptResult{}, nil
		}
		if f.onRefusal != nil {
			f.onRefusal()
		}
		return nil, fmt.Errorf("%w: %w",
			agentruntime.MarkPromptNotDispatched(errors.New("prompt admission deferred")),
			streams.ErrPromptAdmissionDeferred)
	}
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, "t1", v1.TaskStateReview)
	steps := newMockStepGetter()
	steps.steps["step1"] = &wfmodels.WorkflowStep{ID: "step1", WorkflowID: "wf1"}
	f.svc = createTestServiceWithAgent(repo, steps, taskRepo, f.agent)
	f.svc.executor = withTestCapabilities(executor.NewExecutor(f.agent, repo, testLogger(), executor.ExecutorConfig{}))
	f.svc.turnService = &repoTurnService{repo: repo}
	f.svc.messageCreator = f.messages
	core, logs := observer.New(zapcore.InfoLevel)
	f.logs = logs
	f.svc.logger, err = logger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	return f
}

// queue adds a message; different senders keep entries from auto-merging.
func (f *refusedQueueFixture) queue(t *testing.T, content, queuedBy string) {
	t.Helper()
	_, err := f.svc.messageQueue.QueueMessage(
		context.Background(), "s1", "t1", content, "", queuedBy, false, nil,
	)
	require.NoError(t, err)
}

func (f *refusedQueueFixture) dispatchHead(t *testing.T) {
	t.Helper()
	require.True(t, f.svc.drainQueuedMessageForPromptableSession(context.Background(), "s1"))
}

func (f *refusedQueueFixture) reportIdle(sequence uint64) {
	data := wakeNativeAsyncCompletion("s1", "stream-refused", sequence)
	data.TaskID, data.AgentExecutionID = "t1", "exec-1"
	f.svc.handleAgentReady(context.Background(), data)
}

func (f *refusedQueueFixture) queued() []messagequeue.QueuedMessage {
	return f.svc.messageQueue.GetStatus(context.Background(), "s1").Entries
}

func (f *refusedQueueFixture) promptCount() int {
	f.agent.mu.Lock()
	defer f.agent.mu.Unlock()
	return len(f.agent.capturedPrompts)
}

func (f *refusedQueueFixture) trackExecutions() <-chan struct{} {
	done := make(chan struct{}, 8)
	f.svc.onQueuedMessageExecutionComplete = func() { done <- struct{}{} }
	return done
}

func awaitExecution(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("queued dispatch did not finish")
	}
}

func (f *refusedQueueFixture) requireDeliveredInOrder(t *testing.T) {
	t.Helper()
	f.agent.mu.Lock()
	prompts := append([]string(nil), f.agent.capturedPrompts...)
	f.agent.mu.Unlock()
	require.Len(t, prompts, 3)
	require.Contains(t, prompts[0], "first message")
	require.Contains(t, prompts[1], "first message")
	require.Contains(t, prompts[2], "second message")
	require.Empty(t, f.queued())
	for _, stored := range f.messages.sessionMessages {
		require.NotContains(t, []string{"error", "warning"}, stored.messageType)
		require.NotContains(t, stored.content, "deferred")
	}
	require.Empty(t, f.logs.FilterLevelExact(zapcore.ErrorLevel).All())
}

// @covers AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.3, AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.5
func TestRefusedPromptQueueDeliversWhenIdleArrivesBeforeRequeue(t *testing.T) {
	f := newRefusedQueueFixture(t)
	done := f.trackExecutions()
	f.queue(t, "first message", messagequeue.QueuedByUser)
	f.queue(t, "second message", messagequeue.QueuedByAgent)
	f.refusals.Store(1)
	readyReturned := make(chan struct{})
	f.onRefusal = func() {
		go func() {
			defer close(readyReturned)
			f.reportIdle(1)
		}()
		// The ready handler waits for this dispatch's turn reservation, so it
		// may only return after the refusal does.
		select {
		case <-readyReturned:
		case <-time.After(200 * time.Millisecond):
		}
	}

	f.dispatchHead(t)
	awaitExecution(t, done) // refused
	awaitExecution(t, done) // delivered by the pending drain
	<-readyReturned
	// The accepted prompt ends with an ordinary ready event.
	f.svc.handleAgentReady(context.Background(), watcher.AgentEventData{
		TaskID: "t1", SessionID: "s1", AgentExecutionID: "exec-1",
	})
	awaitExecution(t, done)

	f.requireDeliveredInOrder(t)
}

// @covers AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.3
func TestRefusedPromptQueueDeliversOncePerIdleAfterRequeue(t *testing.T) {
	f := newRefusedQueueFixture(t)
	done := f.trackExecutions()
	f.queue(t, "first message", messagequeue.QueuedByUser)
	f.refusals.Store(2)

	f.dispatchHead(t)
	awaitExecution(t, done)
	require.Equal(t, 1, f.promptCount(), "a refusal must not retry without a new ready event")
	require.Len(t, f.queued(), 1)

	f.reportIdle(1)
	awaitExecution(t, done)
	require.Equal(t, 2, f.promptCount())
	require.Len(t, f.queued(), 1)

	f.reportIdle(2)
	awaitExecution(t, done)
	require.Equal(t, 3, f.promptCount())
	require.Empty(t, f.queued())
	require.Empty(t, f.logs.FilterLevelExact(zapcore.ErrorLevel).All())
}

// @covers AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.3
func TestRefusedPromptQueueStaysBlocked(t *testing.T) {
	ctx := context.Background()
	for name, block := range map[string]func(*testing.T, *refusedQueueFixture){
		"paused queue": func(t *testing.T, f *refusedQueueFixture) {
			require.NoError(t, f.svc.messageQueue.SetAutoRun(ctx, "s1", false))
		},
		"recovery block": func(t *testing.T, f *refusedQueueFixture) {
			require.NoError(t, f.svc.recordSessionRecoveryBlock(ctx, "s1", "queue_dispatch",
				&sessionRecoveryRequiredError{
					Block: &models.SessionRecoveryBlock{Reason: unknownQueueDispatchRecoveryReason},
				}))
			require.Error(t, f.svc.checkSessionRecoveryBlock(ctx, "s1"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newRefusedQueueFixture(t)
			done := f.trackExecutions()
			f.queue(t, "first message", messagequeue.QueuedByUser)
			f.refusals.Store(1)
			f.onRefusal = func() {
				block(t, f)
				f.svc.markQueuedDispatchDrainPending("s1")
			}

			f.dispatchHead(t)
			awaitExecution(t, done)
			f.reportIdle(1)

			require.Equal(t, 1, f.promptCount())
			require.Len(t, f.queued(), 1)
		})
	}
}

// @covers AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.3
func TestRefusedPromptQueueIgnoresStaleReadyDuringDispatch(t *testing.T) {
	f := newRefusedQueueFixture(t)
	done := f.trackExecutions()
	f.queue(t, "first message", messagequeue.QueuedByUser)
	f.refusals.Store(1)
	readyReturned := make(chan struct{})
	f.onRefusal = func() {
		numbered := watcher.AgentEventData{
			TaskID: "t1", SessionID: "s1", AgentExecutionID: "exec-1", PromptGeneration: 1,
		}
		otherExecution := wakeNativeAsyncCompletion("s1", "stream-refused", 1)
		otherExecution.TaskID, otherExecution.AgentExecutionID = "t1", "exec-old"
		go func() {
			defer close(readyReturned)
			f.svc.handleAgentReady(context.Background(), numbered)
			f.svc.handleAgentReady(context.Background(), otherExecution)
		}()
		select {
		case <-readyReturned:
		case <-time.After(200 * time.Millisecond):
		}
	}

	f.dispatchHead(t)
	awaitExecution(t, done)
	<-readyReturned
	require.Never(t, func() bool { return f.promptCount() > 1 }, 200*time.Millisecond, 10*time.Millisecond)
	require.Len(t, f.queued(), 1)

	f.reportIdle(2)
	awaitExecution(t, done)
	require.Equal(t, 2, f.promptCount())
	require.Empty(t, f.queued())
}

// @covers AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.3
func TestRefusedPromptQueueIdleStaysWithItsReservation(t *testing.T) {
	svc := &Service{logger: testLogger()}
	replaced, replacement := &queuedDispatchReservation{}, &queuedDispatchReservation{}
	drainPending := func() bool {
		_, pending := svc.queuedDispatchDrainPending.LoadAndDelete("s1")
		return pending
	}

	replaced.idleDuringDispatch.Store(true)
	svc.dispatchingQueued.Store("s1", replacement)
	svc.consumeIdleDuringDispatch("s1", replacement, true)
	require.False(t, drainPending(), "a replacement does not inherit the report")
	svc.consumeIdleDuringDispatch("s1", replaced, true)
	require.False(t, drainPending(), "a replaced dispatch must not retry its replacement")

	replacement.idleDuringDispatch.Store(true)
	svc.consumeIdleDuringDispatch("s1", replacement, true)
	require.True(t, drainPending())
	svc.consumeIdleDuringDispatch("s1", replacement, true)
	require.False(t, drainPending(), "a report is consumed once")
}
