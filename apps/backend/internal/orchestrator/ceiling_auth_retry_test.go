package orchestrator

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestAuthBootstrapFailureReleasesOwnedDispatchCommit(t *testing.T) {
	fixture := newCeilingDispatchFixture(t)
	session, err := fixture.repo.GetTaskSession(context.Background(), "dispatch-session")
	require.NoError(t, err)
	session.State = models.TaskSessionStateStarting
	require.NoError(t, fixture.repo.UpdateTaskSession(context.Background(), session))

	ctx, release, err := fixture.svc.commitCeilingEntryDispatch(
		context.Background(), fixture.task.ID, &fixture.binding,
	)
	require.NoError(t, err)
	defer release()

	failure := &lifecycle.BootstrapFailure{
		Operation: models.AgentErrorCauseOperationResume,
		Code:      models.AgentErrorCauseCodeAuthenticationRequired,
		Detail:    "Agent authentication is required.",
	}
	require.True(t, fixture.svc.handleAgentStartFailed(
		ctx, fixture.task.ID, "dispatch-session", "dispatch-execution", failure, true,
	))

	fixture.svc.ceilingEntryDispatchCommitsMu.Lock()
	remaining := fixture.svc.ceilingEntryDispatchCommits[fixture.task.ID]
	fixture.svc.ceilingEntryDispatchCommitsMu.Unlock()
	require.Nil(t, remaining, "an owned terminal startup failure must release the dispatch reservation")

	_, releaseRetry, err := fixture.svc.commitCeilingEntryDispatch(
		context.Background(), fixture.task.ID, &fixture.binding,
	)
	require.NoError(t, err, "fresh_start after authentication must acquire the released dispatch reservation")
	releaseRetry()
}

// @covers AC-AGENTS-SESSION-AUTHENTICATION-001.4
func TestStaleCeilingEntryDispatchReleasePreservesSuccessorCommit(t *testing.T) {
	fixture := newCeilingDispatchFixture(t)
	oldCtx, releaseOld, err := fixture.svc.commitCeilingEntryDispatch(
		context.Background(), fixture.task.ID, &fixture.binding,
	)
	require.NoError(t, err)
	oldCommit := ceilingEntryDispatchCommitFromContext(oldCtx)
	require.NotNil(t, oldCommit)
	releaseOld()

	successorCtx, releaseSuccessor, err := fixture.svc.commitCeilingEntryDispatch(
		context.Background(), fixture.task.ID, &fixture.binding,
	)
	require.NoError(t, err)
	defer releaseSuccessor()
	successorCommit := ceilingEntryDispatchCommitFromContext(successorCtx)

	fixture.svc.releaseCeilingEntryDispatchCommit(fixture.task.ID, oldCommit)

	fixture.svc.ceilingEntryDispatchCommitsMu.Lock()
	remaining := fixture.svc.ceilingEntryDispatchCommits[fixture.task.ID]
	fixture.svc.ceilingEntryDispatchCommitsMu.Unlock()
	require.Same(t, successorCommit, remaining, "a stale release must preserve the successor dispatch reservation")
}

func TestFreshStartAfterAuthBootstrapFailureReleasesDispatchCommit(t *testing.T) {
	fixture := newFreshStartWorkflowFixture(t, freshStartWorkflowOptions{
		withReceipt:    true,
		receiptContent: "run the requested task",
		stepPrompt:     "{{task_prompt}}",
	})
	route := models.WorkflowSessionRoute{
		OperationID:       "auth-retry-route",
		DestinationStepID: fixture.stepID,
		EntryIdentity:     fixture.svc.workflowEntryIdentity(fixture.ctx, fixture.taskID),
		TargetKind:        "new_session",
		DestinationID:     fixture.sessionID,
		Phase:             "committed",
	}
	require.NoError(t, fixture.repo.SetTaskMetadataKey(
		fixture.ctx, fixture.taskID, models.MetaKeyWorkflowSessionRoute, route,
	))

	bootstrapFailure := &lifecycle.BootstrapFailure{
		Operation: models.AgentErrorCauseOperationResume,
		Code:      models.AgentErrorCauseCodeAuthenticationRequired,
		Detail:    "Agent authentication is required.",
	}
	startEntered := make(chan struct{}, 2)
	failureHandled := make(chan struct{})
	commitAtStartupFailure := make(chan *ceilingEntryDispatchCommit, 1)
	var failureOnce sync.Once
	startupFailureCleanup := make(chan struct{})
	var startupFailureCleanupOnce sync.Once
	fixture.manager.mu.Lock()
	fixture.manager.launchAgentFunc = func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		seedExecutorRunning(t, fixture.repo, req.SessionID, fixture.taskID, "fresh-start-workflow-execution")
		return &executor.LaunchAgentResponse{AgentExecutionID: "fresh-start-workflow-execution"}, nil
	}
	fixture.manager.mu.Unlock()
	fixture.manager.mu.Lock()
	fixture.manager.stopAgentWithReasonFunc = func(ctx context.Context, executionID, _ string, _ bool) error {
		if executionID != "fresh-start-workflow-execution" {
			return nil
		}
		startupFailureCleanupOnce.Do(func() { close(startupFailureCleanup) })
		return nil
	}
	fixture.manager.mu.Unlock()
	fixture.svc.executor.SetOnAgentStartFailed(func(
		ctx context.Context,
		taskID, sessionID, executionID string,
		err error,
		fromResume bool,
	) bool {
		handled := fixture.svc.handleAgentStartFailed(ctx, taskID, sessionID, executionID, err, fromResume)
		fixture.svc.ceilingEntryDispatchCommitsMu.Lock()
		commit := fixture.svc.ceilingEntryDispatchCommits[taskID]
		fixture.svc.ceilingEntryDispatchCommitsMu.Unlock()
		commitAtStartupFailure <- commit
		failureOnce.Do(func() { close(failureHandled) })
		return handled
	})
	fixture.manager.mu.Lock()
	fixture.manager.startAgentProcessFunc = func(context.Context, string) error {
		startEntered <- struct{}{}
		return bootstrapFailure
	}
	fixture.manager.mu.Unlock()

	firstDone := make(chan error, 1)
	go func() {
		_, err := fixture.svc.RecoverSessionWithOptions(
			fixture.ctx, fixture.taskID, fixture.sessionID, "fresh_start", RecoverSessionOptions{},
		)
		firstDone <- err
	}()
	select {
	case <-startEntered:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for auth-rejected startup")
	}
	select {
	case <-failureHandled:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for authentication failure handling")
	}
	select {
	case commit := <-commitAtStartupFailure:
		require.Nil(t, commit, "the owned startup failure must release its dispatch reservation before prompt callbacks")
	case <-time.After(3 * time.Second):
		t.Fatal("timed out observing dispatch ownership after authentication failure")
	}
	select {
	case err := <-firstDone:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for first fresh_start recovery")
	}
	select {
	case <-startupFailureCleanup:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for failed execution cleanup")
	}
	require.NoError(t, fixture.repo.DeleteExecutorRunningBySessionID(fixture.ctx, fixture.sessionID))

	fixture.manager.mu.Lock()
	fixture.manager.startAgentProcessFunc = func(context.Context, string) error {
		startEntered <- struct{}{}
		return nil
	}
	fixture.manager.mu.Unlock()
	secondDone := make(chan error, 1)
	go func() {
		_, err := fixture.svc.RecoverSessionWithOptions(
			fixture.ctx, fixture.taskID, fixture.sessionID, "fresh_start", RecoverSessionOptions{},
		)
		secondDone <- err
	}()
	var secondErr error
	select {
	case <-startEntered:
		select {
		case <-fixture.processed:
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for retried provider process startup")
		}
		attempt, ok := fixture.svc.resumeAttemptStore().current(fixture.sessionID)
		require.True(t, ok)
		require.Eventually(t, func() bool { return attempt.execution() != "" }, 3*time.Second, 10*time.Millisecond)
		fixture.svc.handleAgentBootReady(fixture.ctx, watcher.AgentEventData{
			TaskID: fixture.taskID, SessionID: fixture.sessionID,
			AgentExecutionID: attempt.execution(), AttemptID: attempt.identity(),
		})
		select {
		case secondErr = <-secondDone:
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for retried fresh_start recovery")
		}
	case secondErr = <-secondDone:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for retried fresh_start recovery to start")
	}
	require.NoError(t, secondErr, "a fresh_start after authentication must not inherit the previous dispatch fence")

	fixture.svc.ceilingEntryDispatchCommitsMu.Lock()
	remaining := fixture.svc.ceilingEntryDispatchCommits[fixture.taskID]
	fixture.svc.ceilingEntryDispatchCommitsMu.Unlock()
	require.Nil(t, remaining, "terminal startup and prompt settlement must release the dispatch commit")
}

func TestCeilingEntryDispatchCommitRejectsConcurrentDispatch(t *testing.T) {
	fixture := newCeilingDispatchFixture(t)
	ctx := context.Background()
	_, release, err := fixture.svc.commitCeilingEntryDispatch(ctx, fixture.task.ID, &fixture.binding)
	require.NoError(t, err)
	t.Cleanup(release)

	_, _, err = fixture.svc.commitCeilingEntryDispatch(ctx, fixture.task.ID, &fixture.binding)
	require.ErrorIs(t, err, ErrCeilingEntryDispatchCommitted)

	release()
	fixture.svc.ceilingEntryDispatchCommitsMu.Lock()
	remaining := fixture.svc.ceilingEntryDispatchCommits[fixture.task.ID]
	fixture.svc.ceilingEntryDispatchCommitsMu.Unlock()
	require.Nil(t, remaining)
}
