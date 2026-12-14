package orchestrator

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/watcher"
	wfmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

type countingLifecycleStepGetter struct {
	*mockStepGetter
	getStepCalls int
}

func (g *countingLifecycleStepGetter) GetStep(ctx context.Context, stepID string) (*wfmodels.WorkflowStep, error) {
	g.getStepCalls++
	return g.mockStepGetter.GetStep(ctx, stepID)
}

// A durable lifecycle reservation made by handleAgentReady must reserve its
// dispatch token while the ready handler still owns the session guard. If it
// waits until after releasing the guard, a concurrent manual drain can reserve
// the same durable row and start a second delivery attempt.
func TestHandleAgentReady_PassthroughLifecycleReservationBlocksConcurrentDrain(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	seedExecutorRunning(t, repo, "s1", "t1", "exec-1")

	agentMgr := &mockAgentManager{
		isPassthrough:          true,
		isAgentRunning:         true,
		repoForExecutionLookup: repo,
	}
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, "t1", v1.TaskStateReview)
	steps := newMockStepGetter()
	steps.steps["step1"] = &wfmodels.WorkflowStep{ID: "step1", WorkflowID: "wf1"}
	svc := createTestServiceWithAgent(repo, steps, taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	messages := &mockMessageCreator{}
	svc.messageCreator = messages

	_, _, accepted, err := svc.messageQueue.QueueLifecycleMessageWithCoalesceKey(
		ctx, "s1", "t1", "merged lifecycle prompt", "", messagequeue.QueuedByWorkflow,
		false, nil, map[string]interface{}{"origin": githubPRAutomationOrigin}, "github-pr:repo:1:merged", true,
	)
	if err != nil || !accepted {
		t.Fatalf("queue lifecycle prompt: accepted=%v err=%v", accepted, err)
	}

	deferred := make(chan struct{})
	releaseDeferred := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-releaseDeferred:
		default:
			close(releaseDeferred)
		}
	})
	svc.afterReadyLifecycleReservation = func() {
		close(deferred)
		<-releaseDeferred
	}
	readyDone := make(chan struct{})
	go func() {
		svc.handleAgentReady(ctx, watcher.AgentEventData{TaskID: "t1", SessionID: "s1"})
		close(readyDone)
	}()
	select {
	case <-deferred:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for deferred lifecycle dispatch")
	}

	drained, err := svc.DrainQueuedMessage(ctx, "s1")
	if err != nil {
		t.Fatalf("concurrent manual drain: %v", err)
	}
	if drained {
		t.Fatal("concurrent manual drain started a duplicate lifecycle dispatch")
	}
	close(releaseDeferred)
	select {
	case <-readyDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for lifecycle dispatch")
	}

	if got := len(messages.userMessages); got != 1 {
		t.Fatalf("visible lifecycle messages = %d, want 1", got)
	}
	if got := len(agentMgr.passthroughStdinCalls); got != 1 {
		t.Fatalf("PTY lifecycle prompts = %d, want 1", got)
	}
	if got := svc.messageQueue.GetStatus(ctx, "s1").Count; got != 0 {
		t.Fatalf("durable lifecycle queue entries after acceptance = %d, want 0", got)
	}

	// The following ready event completes the accepted prompt. The durable row
	// has already been acknowledged, so it must not deliver another prompt.
	svc.handleAgentReady(ctx, watcher.AgentEventData{TaskID: "t1", SessionID: "s1"})
	if got := len(messages.userMessages); got != 1 {
		t.Fatalf("visible lifecycle messages after next ready = %d, want 1", got)
	}
	if got := len(agentMgr.passthroughStdinCalls); got != 1 {
		t.Fatalf("PTY lifecycle prompts after next ready = %d, want 1", got)
	}
}

func TestHandleAgentReady_PassthroughOrdinaryReservationRejectsRecreatedSession(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	seedExecutorRunning(t, repo, "s1", "t1", "exec-1")

	agentMgr := &mockAgentManager{
		isPassthrough:          true,
		isAgentRunning:         true,
		repoForExecutionLookup: repo,
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	if _, err := svc.messageQueue.QueueMessage(
		ctx, "s1", "t1", "must not reach replacement", "", messagequeue.QueuedByAgent, false, nil,
	); err != nil {
		t.Fatalf("queue ordinary prompt: %v", err)
	}
	svc.afterReadyLifecycleReservation = func() {
		if _, err := repo.DB().ExecContext(
			ctx,
			`UPDATE task_sessions SET queue_incarnation_id = ? WHERE id = ?`,
			"replacement-incarnation",
			"s1",
		); err != nil {
			t.Fatalf("replace session incarnation: %v", err)
		}
	}

	svc.handleAgentReady(ctx, watcher.AgentEventData{TaskID: "t1", SessionID: "s1"})

	if got := len(agentMgr.passthroughStdinCalls); got != 0 {
		t.Fatalf("replacement session PTY prompts = %d, want 0", got)
	}
}

func TestHandleAgentReady_PassthroughOrdinaryDispatchDoesNotHoldQueueLockDuringPTYWrite(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	seedExecutorRunning(t, repo, "s1", "t1", "exec-1")

	var queueWriteBlocked atomic.Bool
	agentMgr := &mockAgentManager{
		isPassthrough:          true,
		isAgentRunning:         true,
		repoForExecutionLookup: repo,
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	identity, err := svc.messageQueue.ResolveSessionIdentity(ctx, "t1", "s1")
	if err != nil {
		t.Fatalf("resolve session identity: %v", err)
	}
	agentMgr.passthroughStdinFunc = func(writeCtx context.Context, _, _ string) error {
		writeDone := make(chan error, 1)
		go func() {
			_, queueErr := svc.messageQueue.QueueMessageWithMetadataForSession(
				writeCtx, identity, "concurrent prompt", "", messagequeue.QueuedByAgent, false, nil, nil,
			)
			writeDone <- queueErr
		}()
		select {
		case queueErr := <-writeDone:
			return queueErr
		case <-time.After(100 * time.Millisecond):
			queueWriteBlocked.Store(true)
			return nil
		}
	}
	if _, err := svc.messageQueue.QueueMessage(
		ctx, "s1", "t1", "ordinary prompt", "", messagequeue.QueuedByAgent, false, nil,
	); err != nil {
		t.Fatalf("queue ordinary prompt: %v", err)
	}

	svc.handleAgentReady(ctx, watcher.AgentEventData{TaskID: "t1", SessionID: "s1"})

	if queueWriteBlocked.Load() {
		t.Fatal("PTY write ran while the queue session lock was held")
	}
}

func TestHandleAgentReady_PassthroughOrdinaryReservationRejectsArchivedTask(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	seedExecutorRunning(t, repo, "s1", "t1", "exec-1")

	agentMgr := &mockAgentManager{
		isPassthrough:          true,
		isAgentRunning:         true,
		repoForExecutionLookup: repo,
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	if _, err := svc.messageQueue.QueueMessage(
		ctx, "s1", "t1", "must not reach archived task", "", messagequeue.QueuedByAgent, false, nil,
	); err != nil {
		t.Fatalf("queue ordinary prompt: %v", err)
	}
	svc.afterReadyLifecycleReservation = func() {
		if err := repo.ArchiveTask(ctx, "t1"); err != nil {
			t.Fatalf("archive task after reservation: %v", err)
		}
	}

	svc.handleAgentReady(ctx, watcher.AgentEventData{TaskID: "t1", SessionID: "s1"})

	if got := len(agentMgr.passthroughStdinCalls); got != 0 {
		t.Fatalf("archived task PTY prompts = %d, want 0", got)
	}
}

// Archive may win after handleAgentReady reserves a durable lifecycle row and
// releases its session guard, but before the deferred dispatch begins. That
// stale entry must be discarded before it can trigger a workflow turn-start,
// resume runtime state, create a visible message, or retry itself.
func TestHandleAgentReady_PassthroughLifecycleArchiveBeforeDeferredDispatchHasNoSideEffects(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	seedExecutorRunning(t, repo, "s1", "t1", "exec-1")

	agentMgr := &mockAgentManager{
		isPassthrough:          true,
		isAgentRunning:         true,
		repoForExecutionLookup: repo,
	}
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, "t1", v1.TaskStateReview)
	steps := &countingLifecycleStepGetter{mockStepGetter: newMockStepGetter()}
	steps.steps["step1"] = &wfmodels.WorkflowStep{ID: "step1", WorkflowID: "wf1"}
	svc := createTestServiceWithAgent(repo, steps.mockStepGetter, taskRepo, agentMgr)
	// Preserve the counter wrapper while retaining the test helper's normal
	// construction of every other service dependency.
	svc.workflowStepGetter = steps
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	messages := &mockMessageCreator{}
	svc.messageCreator = messages

	_, _, accepted, err := svc.messageQueue.QueueLifecycleMessageWithCoalesceKey(
		ctx, "s1", "t1", "merged lifecycle prompt", "", messagequeue.QueuedByWorkflow,
		false, nil, map[string]interface{}{"origin": githubPRAutomationOrigin}, "github-pr:repo:1:merged", true,
	)
	if err != nil || !accepted {
		t.Fatalf("queue lifecycle prompt: accepted=%v err=%v", accepted, err)
	}

	reserved := make(chan struct{})
	releaseDispatch := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-releaseDispatch:
		default:
			close(releaseDispatch)
		}
	})
	svc.afterReadyLifecycleReservation = func() {
		close(reserved)
		<-releaseDispatch
	}
	readyDone := make(chan struct{})
	go func() {
		svc.handleAgentReady(ctx, watcher.AgentEventData{TaskID: "t1", SessionID: "s1"})
		close(readyDone)
	}()
	select {
	case <-reserved:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for deferred lifecycle reservation")
	}
	turnStartCallsBeforeArchive := steps.getStepCalls

	if err := repo.ArchiveTask(ctx, "t1"); err != nil {
		t.Fatalf("archive task after lifecycle reservation: %v", err)
	}
	close(releaseDispatch)
	select {
	case <-readyDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for deferred lifecycle dispatch")
	}

	if got := steps.getStepCalls; got != turnStartCallsBeforeArchive {
		t.Fatalf("stale lifecycle dispatch invoked workflow step lookup %d additional times, want 0", got-turnStartCallsBeforeArchive)
	}
	if got := len(messages.userMessages); got != 0 {
		t.Fatalf("visible lifecycle messages after archive = %d, want 0", got)
	}
	if got := len(agentMgr.passthroughStdinCalls); got != 0 {
		t.Fatalf("PTY lifecycle prompts after archive = %d, want 0", got)
	}
	if got := svc.messageQueue.GetStatus(ctx, "s1").Count; got != 0 {
		t.Fatalf("stale lifecycle queue entries after archive = %d, want 0", got)
	}
}
