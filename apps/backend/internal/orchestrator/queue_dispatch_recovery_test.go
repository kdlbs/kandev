package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestOrdinaryQueueDispatchRestoresAfterProcessRestart(t *testing.T) {
	ctx := context.Background()
	dbPath := t.TempDir() + "/queue.db"
	queue, db := newWorkflowTransferQueue(t, dbPath)
	source, err := queue.QueueMessage(
		ctx, "session-1", "task-1", "ordinary prompt", "", messagequeue.QueuedByUser, false, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	reserved, ok := queue.ReserveQueued(ctx, "session-1")
	if !ok || reserved.ID != source.ID {
		t.Fatalf("reserved = %#v, ok=%t", reserved, ok)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	restartedQueue, restartedDB := newWorkflowTransferQueue(t, dbPath)
	t.Cleanup(func() { _ = restartedDB.Close() })
	restarted := &Service{logger: testLogger(), messageQueue: restartedQueue}
	reconciler, ok := any(restarted).(interface {
		reconcilePendingQueueDispatchesOnStartup(context.Context) error
	})
	if !ok {
		t.Fatal("orchestrator cannot recover pending ordinary queue dispatches")
	}
	if err := reconciler.reconcilePendingQueueDispatchesOnStartup(ctx); err != nil {
		t.Fatal(err)
	}
	status := restartedQueue.GetStatus(ctx, "session-1")
	if len(status.Entries) != 1 || status.Entries[0].ID != source.ID {
		t.Fatalf("queue after ordinary dispatch recovery = %#v, want source %s", status.Entries, source.ID)
	}
}

func TestUnknownQueueDispatchOutcomeParksWithRecoveryBlock(t *testing.T) {
	for _, kind := range []string{"absent", "wrong hash", "other attempt", "other generation", "other incarnation", "unfinished"} {
		t.Run(kind, func(t *testing.T) { checkUnconfirmedDispatch(t, kind) })
	}
}

func checkUnconfirmedDispatch(t *testing.T, kind string) {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-unknown-queue", "session-unknown-queue", "step-1")
	queue, db := newWorkflowTransferQueue(t, t.TempDir()+"/queue.db")
	t.Cleanup(func() { _ = db.Close() })
	source, err := queue.QueueMessage(
		ctx, "session-unknown-queue", "task-unknown-queue", "unknown prompt", "", messagequeue.QueuedByUser, false, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	reserved, ok := queue.ReserveQueued(ctx, source.SessionID)
	if !ok || reserved.ID != source.ID {
		t.Fatalf("reserved = %#v, ok=%t", reserved, ok)
	}

	if kind != "absent" {
		session, err := repo.GetTaskSession(ctx, source.SessionID)
		require.NoError(t, err)
		_, id, _ := reserved.DeliverySubmission()
		require.NoError(t, queue.SetPendingQueueDispatchDelivery(ctx, reserved, messagequeue.DeliveryProtocolV1, id, "exact"))
		sub := &models.AgentDeliverySubmission{ID: normalizeDeliverySubmissionID(id), SessionID: source.SessionID,
			IncarnationID: session.QueueIncarnationID, HarnessGeneration: 1, OwnerGeneration: 1,
			DispatchAttemptID: id, PayloadHash: "exact", Payload: []byte(source.Content),
			State: models.DeliverySubmissionCompleted, Outcome: "completed"}
		switch kind {
		case "wrong hash":
			sub.PayloadHash = "other"
		case "other attempt":
			sub.DispatchAttemptID = "queue:other"
		case "other generation":
			sub.HarnessGeneration = 2
			sub.OwnerGeneration = 2
		case "unfinished":
			sub.State = models.DeliverySubmissionDispatching
			sub.Outcome = ""
		}
		created, err := repo.PrepareAgentDeliverySubmission(ctx, sub)
		require.NoError(t, err)
		require.True(t, created)
		if kind == "other incarnation" {
			_, err = repo.DB().ExecContext(ctx, "UPDATE task_sessions SET queue_incarnation_id='replacement' WHERE id=?", source.SessionID)
			require.NoError(t, err)
		}
	}
	svc := &Service{logger: testLogger(), repo: repo, messageQueue: queue}
	if err := svc.reconcilePendingQueueDispatchesOnStartup(ctx); err != nil {
		t.Fatal(err)
	}
	require.NoError(t, svc.reconcilePendingQueueDispatchesOnStartup(ctx))
	if status := queue.GetStatus(ctx, source.SessionID); status.Count != 0 {
		t.Fatalf("unknown queue dispatch was restored at startup: %#v", status.Entries)
	}
	pending, err := queue.ListPendingQueueDispatches(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].Message.ID != source.ID {
		t.Fatalf("pending dispatch = %#v, want parked source %s", pending, source.ID)
	}
	block, err := svc.GetOpenSessionRecoveryBlock(ctx, source.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if block == nil || block.Reason != unknownQueueDispatchRecoveryReason {
		t.Fatalf("recovery block = %#v, want %s", block, unknownQueueDispatchRecoveryReason)
	}
	require.NoError(t, svc.restorePendingQueueDispatchesForRecovery(ctx, source.SessionID))
	require.NoError(t, svc.restorePendingQueueDispatchesForRecovery(ctx, source.SessionID))
	restored := queue.GetStatus(ctx, source.SessionID)
	require.Len(t, restored.Entries, 1)
	require.Equal(t, source.ID, restored.Entries[0].ID)
}

func TestAcceptedOrdinaryQueueDispatchIsAcknowledgedAfterProcessRestart(t *testing.T) {
	ctx := context.Background()
	dbPath := t.TempDir() + "/queue.db"
	queue, db := newWorkflowTransferQueue(t, dbPath)
	source, err := queue.QueueMessage(
		ctx, "session-1", "task-1", "ordinary prompt", "", messagequeue.QueuedByUser, false, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	reserved, ok := queue.ReserveQueued(ctx, "session-1")
	if !ok || reserved.ID != source.ID {
		t.Fatalf("reserved = %#v, ok=%t", reserved, ok)
	}
	if err := queue.MarkPendingQueueDispatchAccepted(ctx, reserved); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	restartedQueue, restartedDB := newWorkflowTransferQueue(t, dbPath)
	t.Cleanup(func() { _ = restartedDB.Close() })
	restarted := &Service{logger: testLogger(), messageQueue: restartedQueue}
	if err := restarted.reconcilePendingQueueDispatchesOnStartup(ctx); err != nil {
		t.Fatal(err)
	}
	status := restartedQueue.GetStatus(ctx, "session-1")
	if len(status.Entries) != 0 {
		t.Fatalf("queue after accepted ordinary dispatch recovery = %#v, want empty", status.Entries)
	}
	pending, err := restartedQueue.ListPendingQueueDispatches(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("pending dispatches = %#v, want empty", pending)
	}
}

func TestOrdinaryQueueDispatchCallbackPersistsAcceptance(t *testing.T) {
	ctx := context.Background()
	queue, db := newWorkflowTransferQueue(t, t.TempDir()+"/queue.db")
	t.Cleanup(func() { _ = db.Close() })
	source, err := queue.QueueMessage(
		ctx, "session-1", "task-1", "ordinary prompt", "", messagequeue.QueuedByUser, false, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	reserved, ok := queue.ReserveQueued(ctx, "session-1")
	if !ok || reserved.ID != source.ID {
		t.Fatalf("reserved = %#v, ok=%t", reserved, ok)
	}
	service := &Service{logger: testLogger(), messageQueue: queue}
	afterDispatch := service.queuedMessageAfterDispatch(ctx, reserved, false)
	if afterDispatch == nil {
		t.Fatal("ordinary queue dispatch has no durable acceptance callback")
	}
	if err := afterDispatch(); err != nil {
		t.Fatal(err)
	}
	pending, err := queue.ListPendingQueueDispatches(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || !pending[0].Accepted || pending[0].Message.ID != source.ID {
		t.Fatalf("pending dispatches = %#v, want accepted %s", pending, source.ID)
	}
}

func TestClearedOrdinaryQueueDispatchIsNotRestored(t *testing.T) {
	ctx := context.Background()
	dbPath := t.TempDir() + "/queue.db"
	queue, db := newWorkflowTransferQueue(t, dbPath)
	source, err := queue.QueueMessage(
		ctx, "session-1", "task-1", "ordinary prompt", "", messagequeue.QueuedByUser, false, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	reserved, ok := queue.ReserveQueued(ctx, "session-1")
	if !ok || reserved.ID != source.ID {
		t.Fatalf("reserved = %#v, ok=%t", reserved, ok)
	}
	if _, err := queue.CancelAll(ctx, "session-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	restartedQueue, restartedDB := newWorkflowTransferQueue(t, dbPath)
	t.Cleanup(func() { _ = restartedDB.Close() })
	restarted := &Service{logger: testLogger(), messageQueue: restartedQueue}
	if err := restarted.reconcilePendingQueueDispatchesOnStartup(ctx); err != nil {
		t.Fatal(err)
	}
	if status := restartedQueue.GetStatus(ctx, "session-1"); len(status.Entries) != 0 {
		t.Fatalf("queue after cleared dispatch recovery = %#v, want empty", status.Entries)
	}
}

func TestAcceptedOrdinaryDispatchFailureAcknowledgesRecoveryClaim(t *testing.T) {
	ctx := context.Background()
	queue, db := newWorkflowTransferQueue(t, t.TempDir()+"/queue.db")
	t.Cleanup(func() { _ = db.Close() })
	source, err := queue.QueueMessage(
		ctx, "session-1", "task-1", "ordinary prompt", "", messagequeue.QueuedByUser, false, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	reserved, ok := queue.ReserveQueued(ctx, "session-1")
	if !ok || reserved.ID != source.ID {
		t.Fatalf("reserved = %#v, ok=%t", reserved, ok)
	}
	service := &Service{logger: testLogger(), messageQueue: queue}
	service.finishQueuedMessageExecution(
		ctx, "session-1", "session-1", reserved, nil, false, false, false,
		&acceptedPromptDispatchError{err: errors.New("durable acceptance publication failed")},
	)
	pending, err := queue.ListPendingQueueDispatches(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("pending dispatches = %#v, want empty", pending)
	}
}

func TestTransferredOrdinaryDispatchRestoresToDestinationAfterRestart(t *testing.T) {
	ctx := context.Background()
	dbPath := t.TempDir() + "/queue.db"
	queue, db := newWorkflowTransferQueue(t, dbPath)
	source, err := queue.QueueMessage(
		ctx, "session-old", "task-1", "ordinary prompt", "", messagequeue.QueuedByUser, false, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	reserved, ok := queue.ReserveQueued(ctx, source.SessionID)
	if !ok || reserved.ID != source.ID {
		t.Fatalf("reserved = %#v, ok=%t", reserved, ok)
	}
	if err := queue.TransferSession(ctx, source.SessionID, "session-new"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	restartedQueue, restartedDB := newWorkflowTransferQueue(t, dbPath)
	t.Cleanup(func() { _ = restartedDB.Close() })
	restarted := &Service{logger: testLogger(), messageQueue: restartedQueue}
	if err := restarted.reconcilePendingQueueDispatchesOnStartup(ctx); err != nil {
		t.Fatal(err)
	}
	if status := restartedQueue.GetStatus(ctx, source.SessionID); len(status.Entries) != 0 {
		t.Fatalf("source queue after transfer recovery = %#v, want empty", status.Entries)
	}
	status := restartedQueue.GetStatus(ctx, "session-new")
	if len(status.Entries) != 1 || status.Entries[0].ID != source.ID {
		t.Fatalf("destination queue after transfer recovery = %#v, want %s", status.Entries, source.ID)
	}
}

// TestCancelledResumeLeftoverClaimRestoresAfterSessionRecovery pins the shutdown
// boundary documented by REQ-TASKS-RESUME-PROMPT-QUEUE-004.1: when Stop reaches
// the reserved-prompt callback teardown before the cancelled-resume restore
// runs, the entry is not lost. Startup reconciliation parks the claim
// (unknown_queue_dispatch_outcome) and an explicit session recovery returns the
// original entry to its queue.
func TestCancelledResumeLeftoverClaimRestoresAfterSessionRecovery(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-cancelled-resume", "session-cancelled-resume", "step-1")
	queue, db := newWorkflowTransferQueue(t, t.TempDir()+"/queue.db")
	t.Cleanup(func() { _ = db.Close() })
	source, err := queue.QueueMessage(
		ctx, "session-cancelled-resume", "task-cancelled-resume", "cancelled resume prompt",
		"", messagequeue.QueuedByUser, false, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	reserved, ok := queue.ReserveQueued(ctx, source.SessionID)
	if !ok || reserved.ID != source.ID {
		t.Fatalf("reserved = %#v, ok=%t", reserved, ok)
	}
	// The cancelled resume left the claim behind: the entry is reserved and no
	// restore ran, exactly the Stop-race shape.
	service := &Service{logger: testLogger(), repo: repo, messageQueue: queue}
	if err := service.reconcilePendingQueueDispatchesOnStartup(ctx); err != nil {
		t.Fatal(err)
	}
	if status := queue.GetStatus(ctx, source.SessionID); status.Count != 0 {
		t.Fatalf("leftover cancelled-resume claim was restored before recovery: %#v", status.Entries)
	}
	block, err := service.GetOpenSessionRecoveryBlock(ctx, source.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if block == nil || block.Reason != unknownQueueDispatchRecoveryReason {
		t.Fatalf("recovery block = %#v, want %s", block, unknownQueueDispatchRecoveryReason)
	}
	// The operator completes explicit session recovery, which releases the
	// parked claim and returns the entry to its queue.
	if err := service.restorePendingQueueDispatchesForRecovery(ctx, source.SessionID); err != nil {
		t.Fatal(err)
	}
	status := queue.GetStatus(ctx, source.SessionID)
	if len(status.Entries) != 1 || status.Entries[0].ID != source.ID {
		t.Fatalf("queue after session recovery = %#v, want the original entry %s back", status.Entries, source.ID)
	}
}

func TestQueuedHandoffRestart(t *testing.T) {
	t.Run("created", func(t *testing.T) { checkHandoffLaunch(t, false) })
	t.Run("fallback", func(t *testing.T) { checkHandoffLaunch(t, true) })
	t.Run("live", checkLiveHandoff)
}

func checkLiveHandoff(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	const taskID, sessionID = "live-task", "live-session"
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	seedExecutorRunning(t, repo, sessionID, taskID, "live-exec")
	manager := &retentionPromptAgentManager{durableDeliveryTestAgentManager: &durableDeliveryTestAgentManager{
		mockAgentManager: &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo},
		advertised:       true, capability: agentruntime.DurableDeliveryCapability{Version: journal.CurrentVersion, Durable: true},
	}}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
	svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))
	q, db := newWorkflowTransferQueue(t, t.TempDir()+"/live.db")
	defer db.Close()
	svc.messageQueue = q
	_, err := q.QueueMessage(ctx, sessionID, taskID, "peer report", "", messagequeue.QueuedByUser, false, nil)
	require.NoError(t, err)
	msg, prompt, _, _, _ := svc.takeAndMergeHandoffMessage(ctx, sessionID, "step")
	require.NotNil(t, msg)
	_, id, _ := msg.DeliverySubmission()
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	state := &autoStartStepPromptState{ctx: ctx, queueCtx: ctx, taskID: taskID, sessionID: sessionID, session: session, takenMsg: msg, dispatchPrompt: prompt}
	require.NoError(t, svc.retryAutoStartStepPrompt(state))
	require.Equal(t, []string{normalizeDeliverySubmissionID(id)}, manager.submissionIDs)
	require.NoError(t, svc.reconcilePendingQueueDispatchesOnStartup(ctx))
	pending, err := q.ListPendingQueueDispatches(ctx)
	require.NoError(t, err)
	require.Empty(t, pending)
}

func checkHandoffLaunch(t *testing.T, fallback bool) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	const taskID, sessionID, execID = "task-handoff", "session-handoff", "exec-handoff"
	seedSession(t, repo, taskID, sessionID, "step-1")
	seedExecutorRunning(t, repo, sessionID, taskID, execID)
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateCreated
	session.AgentProfileID = "profile-1"
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	manager := &retentionInitialPromptManager{durableDeliveryTestAgentManager: &durableDeliveryTestAgentManager{
		mockAgentManager: &mockAgentManager{repoForExecutionLookup: repo}, advertised: true, capability: agentruntime.DurableDeliveryCapability{Version: journal.CurrentVersion, Durable: true},
	}}
	taskRepo := newMockTaskRepo()
	taskRepo.tasks[taskID] = &v1.Task{ID: taskID, State: v1.TaskStateInProgress}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, manager)
	svc.messageCreator = &mockMessageCreator{}
	path := t.TempDir() + "/queue.db"
	q, db := newWorkflowTransferQueue(t, path)
	defer db.Close()
	svc.messageQueue = q
	_, err = q.QueueMessage(ctx, sessionID, taskID, "peer report", "", messagequeue.QueuedByUser, false, nil)
	require.NoError(t, err)
	msg, prompt, _, _, _ := svc.takeAndMergeHandoffMessage(ctx, sessionID, "step")
	require.NotNil(t, msg)
	_, attempt, _ := msg.DeliverySubmission()
	require.NotEmpty(t, attempt)
	admitted := make(chan error, 1)
	manager.startAgentProcessFunc = func(ctx context.Context, id string) error {
		manager.mu.Lock()
		admit := manager.initialPromptAdmissionCallback
		manager.mu.Unlock()
		admitted <- admit(ctx, prompt+" prepared", []v1.MessageAttachment{{Type: "resource", AttachmentID: "one", Name: "file.txt"}})
		return nil
	}
	state := &autoStartStepPromptState{ctx: ctx, taskID: taskID, sessionID: sessionID, session: session, takenMsg: msg, prompt: prompt, recordedPrompt: prompt, agentPrompt: prompt, dispatchInputPresent: true}
	if fallback {
		require.NoError(t, svc.fallbackFreshLaunchOnMissingExecution(ctx, taskID, sessionID, prompt, true, prompt, false, "", false, msg, nil, nil, false))
	} else {
		require.NoError(t, svc.launchCreatedAutoStartStepPrompt(state))
	}
	select {
	case err := <-admitted:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("missing admission")
	}
	require.Equal(t, attempt, manager.boundID)
	runtime := agentDeliverySubmissionRuntime{store: repo, id: normalizeDeliverySubmissionID(attempt), sessionID: sessionID}
	require.NoError(t, runtime.markCompleted(ctx))
	claims, err := q.ListPendingQueueDispatches(ctx)
	require.NoError(t, err)
	require.Len(t, claims, 1)
	_, _, hash := claims[0].Message.DeliverySubmission()
	stored, err := repo.GetAgentDeliverySubmission(ctx, runtime.id)
	require.NoError(t, err)
	require.Equal(t, stored.PayloadHash, hash)
	if fallback {
		require.NoError(t, svc.recordSessionRecoveryBlock(ctx, sessionID, "queue_dispatch", &sessionRecoveryRequiredError{
			Block: &models.SessionRecoveryBlock{Reason: unknownQueueDispatchRecoveryReason},
		}))
		other, err := q.QueueMessage(ctx, sessionID, taskID, "another handoff", "", messagequeue.QueuedByUser, false, nil)
		require.NoError(t, err)
		reserved, ok := q.ReserveQueued(ctx, sessionID)
		require.True(t, ok)
		require.Equal(t, other.ID, reserved.ID)
		require.NoError(t, svc.resolveCompletedQueueBlock(ctx, &claims[0]))
		block, err := svc.GetOpenSessionRecoveryBlock(ctx, sessionID)
		require.NoError(t, err)
		require.NotNil(t, block, "a second unresolved claim still needs recovery")
		require.NoError(t, q.DeletePendingQueueDispatch(ctx, reserved))
	}
	require.NoError(t, db.Close())
	for range 2 {
		restart, conn := newWorkflowTransferQueue(t, path)
		s := &Service{repo: repo, messageQueue: restart, logger: testLogger()}
		require.NoError(t, s.reconcilePendingQueueDispatchesOnStartup(ctx))
		pending, err := restart.ListPendingQueueDispatches(ctx)
		require.NoError(t, err)
		require.Empty(t, pending)
		block, err := s.GetOpenSessionRecoveryBlock(ctx, sessionID)
		require.NoError(t, err)
		require.Nil(t, block)
		require.Zero(t, restart.GetStatus(ctx, sessionID).Count)
		require.NoError(t, conn.Close())
	}
	manager.mu.Lock()
	defer manager.mu.Unlock()
	require.Len(t, manager.startAgentProcessCalls, 1)
}

func TestHandoffAdmissionFailureRestoresReservation(t *testing.T) {
	ctx := t.Context()
	q, db := newWorkflowTransferQueue(t, t.TempDir()+"/failure.db")
	defer db.Close()
	source, err := q.QueueMessage(ctx, "session", "task", "peer report", "", messagequeue.QueuedByUser, false, nil)
	require.NoError(t, err)
	msg, ok := q.ReserveQueued(ctx, source.SessionID)
	require.True(t, ok)
	s := &Service{messageQueue: q, logger: testLogger()}
	options := s.handoffLaunchOptions(ctx, msg, false)
	rejected := errors.New("admission unavailable")
	launch := &executor.LaunchOptions{BeforeInitialPromptDispatch: func(context.Context, string, string, []v1.MessageAttachment) error {
		return rejected
	}}
	s.configureInitialDeliveryAdmission(&models.TaskSession{ID: source.SessionID}, options, launch)
	require.ErrorIs(t, launch.BeforeInitialPromptDispatch(ctx, "execution", source.Content, nil), rejected)
	entries := q.GetStatus(ctx, source.SessionID).Entries
	require.Len(t, entries, 1)
	require.Equal(t, source.ID, entries[0].ID)
}

func TestHandoffCapacityRetry(t *testing.T) {
	ctx := t.Context()
	svc, manager, repo := capacityTestService(t, 1)
	db := sqlx.NewDb(repo.DB(), "sqlite3")
	queueRepo, err := messagequeue.NewSQLiteRepository(db, db)
	require.NoError(t, err)
	svc.messageQueue = messagequeue.NewService(queueRepo, messagequeue.DefaultMaxPerSession, testLogger())
	manager.promptDone = make(chan struct{})
	seedTaskAndSession(t, repo, "filler-task", "filler-session", models.TaskSessionStateRunning)
	seedTaskAndSession(t, repo, "target-task", "target-session", models.TaskSessionStateWaitingForInput)
	seedExecutorRunning(t, repo, "target-session", "target-task", "target-exec")
	markTargetPromptReady(t, svc, "target-task", "target-session", "target-exec")
	filler, refusal := svc.sessionCeiling.admitTurn(ctx, turnAdmissionRequest{
		taskID: "filler-task", sessionID: "filler-session",
		intent: turnCapacityBounded, seam: "filler",
	})
	require.Nil(t, refusal)
	queued, err := svc.messageQueue.QueueMessageWithMetadata(
		ctx, "target-session", "target-task", "queued follow-up", "", messagequeue.QueuedByUser,
		false, nil, nil,
	)
	require.NoError(t, err)
	require.NotEmpty(t, queued.ID)

	msg, prompt, _, _, _ := svc.takeAndMergeHandoffMessage(ctx, "target-session", "step instructions")
	require.NotNil(t, msg)
	_, attempt, _ := msg.DeliverySubmission()
	require.NotEmpty(t, attempt)
	session, err := repo.GetTaskSession(ctx, "target-session")
	require.NoError(t, err)
	state := &autoStartStepPromptState{ctx: ctx, queueCtx: ctx, taskID: session.TaskID, sessionID: session.ID,
		session: session, takenMsg: msg, prompt: prompt, dispatchPrompt: prompt, userMessageRecorded: true}
	require.NoError(t, svc.retryAutoStartStepPrompt(state))
	require.Equal(t, 1, svc.messageCapacityWaitRegistry().len())
	identity, err := svc.messageQueue.ResolveSessionIdentity(ctx, "target-task", "target-session")
	require.NoError(t, err)
	status, err := svc.messageQueue.Snapshot(ctx, identity)
	require.NoError(t, err)
	require.Len(t, status.Entries, 1)
	require.Equal(t, queued.ID, status.Entries[0].ID, "the same accepted entry must be restored")
	require.Equal(t, prompt, status.Entries[0].Content)
	require.Equal(t, true, status.Entries[0].Metadata[metaKeyUserMessageRecorded])
	require.Equal(t, queued.Position, status.Entries[0].Position, "queue position must be preserved")

	filler.release()
	svc.retryMessageCapacityWaits(ctx)
	select {
	case <-manager.promptDone:
	case <-time.After(3 * time.Second):
		t.Fatal("capacity release must deliver the waiting entry")
	}
	manager.mu.Lock()
	prompts := append([]string(nil), manager.capturedPrompts...)
	manager.mu.Unlock()
	require.Equal(t, []string{"step instructions\n\nqueued follow-up"}, prompts)
	require.Eventually(t, func() bool {
		pending, err := svc.messageQueue.ListPendingQueueDispatches(ctx)
		return err == nil && len(pending) == 0
	}, 3*time.Second, 10*time.Millisecond)
	status, err = svc.messageQueue.Snapshot(ctx, identity)
	require.NoError(t, err)
	require.Zero(t, status.Count)
	svc.retryMessageCapacityWaits(ctx)
	require.Zero(t, svc.messageCapacityWaitRegistry().len())
}
