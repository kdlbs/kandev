package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestDeferredMoveQueue(t *testing.T) {
	t.Run("switch", testDeferredMoveSwitch)
	t.Run("claimed", testDeferredMoveClaimed)
	t.Run("release", testDeferredMoveRelease)
	t.Run("claimed-completed", testDeferredMoveCompletedClaim)
}

// @covers AC-TASKS-RESUME-PROMPT-QUEUE-006.1
func testDeferredMoveSwitch(t *testing.T) {
	sc := buildPendingMoveScenarioWithQueue(t, true)
	sc.stepGetter.steps[stepInReviewID].ProfileSessionEndPolicy = models.WorkflowProfileSessionEndPolicyPark
	started, resume := make(chan struct{}), make(chan struct{})
	launch := sc.agentMgr.launchAgentFunc
	sc.agentMgr.launchAgentFunc = func(ctx context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		if req.SessionID != sc.reviewSessionID {
			close(started)
			<-resume
		}
		return launch(ctx, req)
	}
	sc.agentMgr.isAgentRunning = true
	done := make(chan struct{}, 2)
	sc.svc.onQueuedMessageExecutionComplete = func() { done <- struct{}{} }
	var received []v1.MessageAttachment
	sc.agentMgr.promptAgentFunc = func(_ context.Context, _, _ string, attachments []v1.MessageAttachment, _ bool) (*executor.PromptResult, error) {
		received = attachments
		return &executor.PromptResult{}, nil
	}
	attachment := messagequeue.MessageAttachment{Type: "resource", Name: "note.txt", Data: "bm90ZQ==", MimeType: "text/plain"}
	_, err := sc.svc.messageQueue.QueueMessage(sc.ctx, sc.reviewSessionID, "task-1", "second", "", messagequeue.QueuedByUser, false, []messagequeue.MessageAttachment{attachment})
	require.NoError(t, err)
	sc.finishReviewTurn()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		close(resume)
		t.Fatal("destination preparation did not start")
	}
	dispatched, err := sc.svc.DrainQueuedMessageIfAutoRun(sc.ctx, sc.reviewSessionID)
	remaining := sc.svc.messageQueue.GetStatus(sc.ctx, sc.reviewSessionID)
	close(resume)
	require.NoError(t, err)
	require.False(t, dispatched, "source claimed queue during switch")
	require.Len(t, remaining.Entries, 2)
	require.Eventually(t, func() bool {
		return len(capturedExecutionDescriptionsForExecution(sc.agentMgr, sc.implRelaunchExec)) > 0
	}, 5*time.Second, 10*time.Millisecond)
	require.True(t, sc.waitForAgentStart(5*time.Second))
	require.Empty(t, capturedPromptsForExecution(sc.agentMgr, "ae-review"))
	descriptions := capturedExecutionDescriptionsForExecution(sc.agentMgr, sc.implRelaunchExec)
	require.Len(t, descriptions, 1)
	require.Contains(t, descriptions[0], "fibonacci.py")
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("second message not dispatched")
	}
	prompts := capturedPromptsForExecution(sc.agentMgr, sc.implRelaunchExec)
	require.Len(t, prompts, 1)
	require.Contains(t, prompts[0], "second")
	require.Len(t, received, 1)
	require.Equal(t, attachment.Data, received[0].Data)
	reloaded := newSQLiteQueueForTaskRepo(t, sc.repo)
	claims, err := reloaded.ListPendingQueueDispatches(sc.ctx)
	require.NoError(t, err)
	require.Empty(t, claims)
	require.Empty(t, reloaded.GetStatus(sc.ctx, sc.reviewSessionID).Entries)
	block, err := sc.svc.GetOpenSessionRecoveryBlock(sc.ctx, sc.reviewSessionID)
	require.NoError(t, err)
	require.Nil(t, block)
}

// @covers AC-TASKS-RESUME-PROMPT-QUEUE-006.2
func testDeferredMoveClaimed(t *testing.T) {
	sc, _, id := reserveDeferredMoveClaim(t)
	q := sc.svc.messageQueue
	sc.finishReviewTurn()
	_, pending := q.GetPendingMove(sc.ctx, sc.reviewSessionID)
	require.True(t, pending, "move consumed while an earlier attempt is unresolved")
	block, err := sc.svc.GetOpenSessionRecoveryBlock(sc.ctx, sc.reviewSessionID)
	require.NoError(t, err)
	require.NotNil(t, block)
	require.Equal(t, unknownQueueDispatchRecoveryReason, block.Reason)
	for range 2 {
		svc := &Service{logger: testLogger(), repo: sc.repo, messageQueue: newSQLiteQueueForTaskRepo(t, sc.repo)}
		require.NoError(t, svc.reconcilePendingQueueDispatchesOnStartup(sc.ctx))
		claims, err := svc.messageQueue.ListPendingQueueDispatches(sc.ctx)
		require.NoError(t, err)
		require.Len(t, claims, 1)
		require.Equal(t, id, claims[0].SubmissionID)
		require.Equal(t, sc.reviewSessionID, claims[0].Message.SessionID)
		block, err := svc.GetOpenSessionRecoveryBlock(sc.ctx, sc.reviewSessionID)
		require.NoError(t, err)
		require.NotNil(t, block)
	}
}

// @covers AC-TASKS-RESUME-PROMPT-QUEUE-006.3
func testDeferredMoveRelease(t *testing.T) {
	for _, auto := range []bool{true, false} {
		sc := buildPendingMoveScenarioWithQueue(t, true)
		sc.agentMgr.isAgentRunning = true
		sc.agentMgr.isAgentReadyFn = nil
		target := sc.stepGetter.steps[stepInProgressID]
		target.AgentProfileID = profileReview
		target.Events.OnEnter = nil
		seedExecutorRunning(t, sc.repo, sc.reviewSessionID, "task-1", "ae-review")
		q := sc.svc.messageQueue
		require.NoError(t, q.SetAutoRun(sc.ctx, sc.reviewSessionID, auto))
		identity, err := q.ResolveSessionIdentity(sc.ctx, "task-1", sc.reviewSessionID)
		require.NoError(t, err)
		done := make(chan struct{})
		sc.svc.onQueuedMessageExecutionComplete = func() { close(done) }
		sc.finishReviewTurn()
		require.Eventually(t, func() bool {
			_, moving := sc.svc.deferredMoveDrains.Load(identity)
			return !moving
		}, 5*time.Second, 10*time.Millisecond)
		if auto {
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("same-session drain stalled")
			}
			require.Len(t, capturedPromptsForExecution(sc.agentMgr, "ae-review"), 1)
		} else {
			require.Len(t, q.GetStatus(sc.ctx, sc.reviewSessionID).Entries, 1)
			require.Empty(t, capturedPromptsForExecution(sc.agentMgr, "ae-review"))
		}
	}
}

// @covers AC-TASKS-RESUME-PROMPT-QUEUE-006.2
func testDeferredMoveCompletedClaim(t *testing.T) {
	sc, msg, id := reserveDeferredMoveClaim(t)
	q := sc.svc.messageQueue
	session, err := sc.repo.GetTaskSession(sc.ctx, sc.reviewSessionID)
	require.NoError(t, err)
	_, err = sc.repo.PrepareAgentDeliverySubmission(sc.ctx, &models.AgentDeliverySubmission{
		ID: normalizeDeliverySubmissionID(id), SessionID: session.ID, IncarnationID: session.QueueIncarnationID,
		HarnessGeneration: 1, OwnerGeneration: 1, DispatchAttemptID: id, PayloadHash: "exact", Payload: []byte(msg.Content),
		State: models.DeliverySubmissionCompleted, Outcome: "completed",
	})
	require.NoError(t, err)
	sc.finishReviewTurn()
	require.True(t, sc.waitForAgentStart(5*time.Second))
	claims, err := q.ListPendingQueueDispatches(sc.ctx)
	require.NoError(t, err)
	require.Empty(t, claims)
	for _, prompt := range capturedExecutionDescriptionsForExecution(sc.agentMgr, sc.implRelaunchExec) {
		require.NotContains(t, prompt, "fibonacci.py")
	}
}

func reserveDeferredMoveClaim(t *testing.T) (*pendingMoveScenario, *messagequeue.QueuedMessage, string) {
	t.Helper()
	sc := buildPendingMoveScenarioWithQueue(t, true)
	q := sc.svc.messageQueue
	msg, ok := q.ReserveQueued(sc.ctx, sc.reviewSessionID)
	require.True(t, ok)
	_, id, _ := msg.DeliverySubmission()
	require.NoError(t, q.SetPendingQueueDispatchDelivery(sc.ctx, msg, messagequeue.DeliveryProtocolV1, id, "exact"))
	return sc, msg, id
}

func (sc *pendingMoveScenario) finishReviewTurn() {
	sc.svc.handleAgentReady(sc.ctx, watcher.AgentEventData{
		TaskID: "task-1", SessionID: sc.reviewSessionID, AgentExecutionID: "ae-review", AgentProfileID: profileReview,
	})
}
