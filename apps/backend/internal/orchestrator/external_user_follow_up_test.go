package orchestrator

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

type externalFollowUpFixture struct {
	service  *Service
	repo     *sqliterepo.Repository
	agentMgr *mockAgentManager
	messages *mockMessageCreator
	identity messagequeue.QueueSessionIdentity
}

func newExternalFollowUpFixture(t *testing.T) *externalFollowUpFixture {
	t.Helper()
	repo := setupTestRepo(t)
	seedSession(t, repo, "external-task", "external-session", "step-1")
	ctx := context.Background()
	session, err := repo.GetTaskSession(ctx, "external-session")
	require.NoError(t, err)
	require.NotEmpty(t, session.QueueIncarnationID)
	session.State = models.TaskSessionStateWaitingForInput
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	seedExecutorRunning(t, repo, "external-session", "external-task", "external-execution")
	agentMgr := &mockAgentManager{
		repoForExecutionLookup: repo,
		isAgentRunning:         true,
		promptDone:             make(chan struct{}),
	}
	svc := createEngineService(t, repo, newMockStepGetter(), agentMgr)
	svc.messageQueue.SetAutoMergeEnabled(false)
	messages := &mockMessageCreator{}
	svc.messageCreator = messages
	svc.turnService = &repoTurnService{repo: repo}
	t.Cleanup(svc.stopSendNowWorkers)
	return &externalFollowUpFixture{
		service: svc, repo: repo, agentMgr: agentMgr, messages: messages,
		identity: messagequeue.QueueSessionIdentity{
			TaskID: "external-task", SessionID: "external-session",
			SessionIncarnationID: session.QueueIncarnationID,
		},
	}
}

func (f *externalFollowUpFixture) request(content string) ExternalUserFollowUpRequest {
	return ExternalUserFollowUpRequest{
		Identity:        f.identity,
		QueueID:         messagequeue.ExternalQueueAdmissionIDPrefix + uuid.NewString(),
		ClientMessageID: uuid.NewString(),
		UserID:          "external-user",
		Content:         content,
		DeliveryMode:    ExternalFollowUpDeliveryQueued,
	}
}

func (f *externalFollowUpFixture) queueExternalEntry(
	t *testing.T,
	req ExternalUserFollowUpRequest,
) *messagequeue.QueuedMessage {
	t.Helper()
	ctx := t.Context()
	resolved, err := f.service.messageQueue.ResolveSessionIdentity(ctx, f.identity.TaskID, f.identity.SessionID)
	require.NoError(t, err)
	require.Equal(t, f.identity, resolved)
	admitted, replay, err := f.service.messageQueue.QueueMessageWithMetadataForSessionWithClientQueueIDInStates(
		ctx, f.identity, req.QueueID, req.Content, "", req.UserID, false, nil,
		externalFollowUpMetadata(req), nil, externalFollowUpAllowedStates(),
	)
	require.NoError(t, err)
	require.False(t, replay)
	return admitted
}

func TestExternalUserFollowUp_AdmissionAndDispatch(t *testing.T) {
	f := newExternalFollowUpFixture(t)
	ctx := context.Background()
	req := f.request("please continue")

	result, err := f.service.SendExternalUserFollowUp(ctx, req)
	require.NoError(t, err)
	require.Equal(t, req.QueueID, result.QueueEntryID)
	require.False(t, result.Replayed)
	require.True(t, result.DispatchRequested)
	require.False(t, result.Deferred)

	select {
	case <-f.agentMgr.promptDone:
	case <-time.After(5 * time.Second):
		t.Fatal("external follow-up was not dispatched")
	}
	f.agentMgr.mu.Lock()
	prompts := append([]string(nil), f.agentMgr.capturedPrompts...)
	f.agentMgr.mu.Unlock()
	require.Contains(t, prompts, "please continue")

	f.messages.mu.Lock()
	userMessages := append([]mockUserMessage(nil), f.messages.userMessages...)
	f.messages.mu.Unlock()
	require.Len(t, userMessages, 1)
	require.Equal(t, f.identity.TaskID, userMessages[0].taskID)
	require.Equal(t, f.identity.SessionID, userMessages[0].sessionID)
	require.Equal(t, "please continue", userMessages[0].content)

	replayed, err := f.service.SendExternalUserFollowUp(ctx, req)
	require.NoError(t, err)
	require.True(t, replayed.Replayed)
	require.Equal(t, result.QueueEntryID, replayed.QueueEntryID)
	require.False(t, replayed.DispatchRequested)

	f.agentMgr.mu.Lock()
	require.Len(t, f.agentMgr.capturedPrompts, 1)
	f.agentMgr.mu.Unlock()

	changed := req
	changed.Content = "different request"
	_, err = f.service.SendExternalUserFollowUp(ctx, changed)
	require.ErrorIs(t, err, messagequeue.ErrQueueIDConflict)
}

func TestExternalUserFollowUpClearsLowDiskResume(t *testing.T) {
	f := newExternalFollowUpFixture(t)
	ctx := context.Background()
	require.NoError(t, f.repo.SetSessionMetadataKey(ctx, f.identity.SessionID, models.SessionMetaKeyLowDiskResume,
		models.LowDiskResumeRecord{
			SubmissionID: "submission-external-follow-up", ExecutionID: "external-execution", ResumeCount: 2,
			StorageReason: models.AgentStorageReasonFilesystemFull,
			DispatchState: models.LowDiskResumeWaiting,
		}))

	_, err := f.service.SendExternalUserFollowUp(ctx, f.request("user follow-up"))
	require.NoError(t, err)
	session, err := f.repo.GetTaskSession(ctx, f.identity.SessionID)
	require.NoError(t, err)
	_, hasResume := models.LoadLowDiskResumeRecord(session.Metadata)
	require.False(t, hasResume, "accepted external user input resets the consecutive resume count")
}

func TestExternalUserFollowUp_ConcurrentReplay(t *testing.T) {
	f := newExternalFollowUpFixture(t)
	ctx := context.Background()
	session, err := f.repo.GetTaskSession(ctx, f.identity.SessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateRunning
	require.NoError(t, f.repo.UpdateTaskSession(ctx, session))
	require.NoError(t, f.repo.CreateTurn(ctx, &models.Turn{
		ID: "busy-turn", TaskID: f.identity.TaskID, TaskSessionID: f.identity.SessionID,
		StartedAt: time.Now().UTC(),
	}))
	req := f.request("concurrent replay")
	const workers = 8
	var wait sync.WaitGroup
	results := make([]*ExternalUserFollowUpResult, workers)
	errs := make([]error, workers)
	for index := 0; index < workers; index++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			results[index], errs[index] = f.service.SendExternalUserFollowUp(ctx, req)
		}(index)
	}
	wait.Wait()
	fresh := 0
	for index := 0; index < workers; index++ {
		require.NoError(t, errs[index])
		require.Equal(t, req.QueueID, results[index].QueueEntryID)
		if !results[index].Replayed {
			fresh++
		}
	}
	require.Equal(t, 1, fresh)
	entries, _, err := f.service.messageQueue.SnapshotSessionForIdentity(ctx, f.identity)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func TestExternalUserFollowUp_PreservesPausedAutoRun(t *testing.T) {
	f := newExternalFollowUpFixture(t)
	ctx := context.Background()
	require.NoError(t, f.service.messageQueue.SetAutoRun(ctx, f.identity.SessionID, false))

	result, err := f.service.SendExternalUserFollowUp(ctx, f.request("dispatch without resuming"))
	require.NoError(t, err)
	require.True(t, result.DispatchRequested)
	select {
	case <-f.agentMgr.promptDone:
	case <-time.After(5 * time.Second):
		t.Fatal("external follow-up was not dispatched")
	}
	status, err := f.service.messageQueue.Snapshot(ctx, f.identity)
	require.NoError(t, err)
	require.False(t, status.AutoRun, "external dispatch must not resume a paused queue")
}

func TestExternalUserFollowUp_BusySessionStaysQueued(t *testing.T) {
	f := newExternalFollowUpFixture(t)
	ctx := context.Background()
	session, err := f.repo.GetTaskSession(ctx, f.identity.SessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateRunning
	require.NoError(t, f.repo.UpdateTaskSession(ctx, session))
	require.NoError(t, f.repo.CreateTurn(ctx, &models.Turn{
		ID: "busy-turn", TaskID: f.identity.TaskID, TaskSessionID: f.identity.SessionID,
		StartedAt: time.Now().UTC(),
	}))

	result, err := f.service.SendExternalUserFollowUp(ctx, f.request("queue while busy"))
	require.NoError(t, err)
	require.False(t, result.DispatchRequested)
	require.True(t, result.Deferred)

	entries, _, err := f.service.messageQueue.SnapshotSessionForIdentity(ctx, f.identity)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, "queue while busy", entries[0].Content)

	f.agentMgr.mu.Lock()
	require.Empty(t, f.agentMgr.capturedPrompts)
	f.agentMgr.mu.Unlock()
}

func TestExternalUserFollowUp_EndedSessionDuringDispatchRestoresEntry(t *testing.T) {
	f := newExternalFollowUpFixture(t)
	ctx := context.Background()
	require.NoError(t, f.service.messageQueue.SetAutoRun(ctx, f.identity.SessionID, false))
	req := f.request("must not resume ended session")
	admitted := f.queueExternalEntry(t, req)
	session, err := f.repo.GetTaskSession(ctx, f.identity.SessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateCompleted
	require.NoError(t, f.repo.UpdateTaskSession(ctx, session))

	dispatched, err := f.service.claimAndDispatchSendNowWithPolicy(
		ctx, &f.identity, f.identity.SessionID, QueueSendNowScopeEntry,
		[]messagequeue.QueuedMessage{*admitted}, true, true, externalFollowUpAllowedStates(),
	)
	require.NoError(t, err)
	require.True(t, dispatched)
	require.Eventually(t, func() bool {
		entries, _, snapshotErr := f.service.messageQueue.SnapshotSessionForIdentity(ctx, f.identity)
		return snapshotErr == nil && len(entries) == 1
	}, 3*time.Second, 10*time.Millisecond)
	f.agentMgr.mu.Lock()
	require.Empty(t, f.agentMgr.capturedPrompts)
	f.agentMgr.mu.Unlock()
}

func TestExternalUserFollowUp_IdleDispatchHonorsReadinessGates(t *testing.T) {
	t.Run("WIP blocked task", func(t *testing.T) {
		f := newExternalFollowUpFixture(t)
		ctx := context.Background()
		task, err := f.repo.GetTask(ctx, f.identity.TaskID)
		require.NoError(t, err)
		task.WIPAdmitted = false
		task.QueuedForStepID = "next-step"
		require.NoError(t, f.repo.UpdateTask(ctx, task))

		result, err := f.service.SendExternalUserFollowUp(ctx, f.request("wait for WIP"))
		require.NoError(t, err)
		require.False(t, result.DispatchRequested)
		require.True(t, result.Deferred)
		entries, _, err := f.service.messageQueue.SnapshotSessionForIdentity(ctx, f.identity)
		require.NoError(t, err)
		require.Len(t, entries, 1)
	})

	t.Run("pending FIFO reservation", func(t *testing.T) {
		f := newExternalFollowUpFixture(t)
		f.service.dispatchingQueued.Store(f.identity.SessionID, &queuedDispatchReservation{
			sessionID: f.identity.SessionID, entryID: "older-entry", identity: f.identity,
		})
		result, err := f.service.SendExternalUserFollowUp(context.Background(), f.request("wait behind FIFO"))
		require.NoError(t, err)
		require.False(t, result.DispatchRequested)
		require.True(t, result.Deferred)
		f.agentMgr.mu.Lock()
		require.Empty(t, f.agentMgr.capturedPrompts)
		f.agentMgr.mu.Unlock()
	})
}

func TestExternalUserFollowUp_RejectsEndedSessionBeforeAdmission(t *testing.T) {
	f := newExternalFollowUpFixture(t)
	ctx := context.Background()
	session, err := f.repo.GetTaskSession(ctx, f.identity.SessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateCompleted
	require.NoError(t, f.repo.UpdateTaskSession(ctx, session))

	_, err = f.service.SendExternalUserFollowUp(ctx, f.request("too late"))
	require.ErrorIs(t, err, ErrExternalFollowUpSessionState)
	entries, _, err := f.service.messageQueue.SnapshotSessionForIdentity(ctx, f.identity)
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestExternalUserTurnControl_ExactReplacement(t *testing.T) {
	f := newExternalFollowUpFixture(t)
	ctx := context.Background()
	session, err := f.repo.GetTaskSession(ctx, f.identity.SessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateRunning
	require.NoError(t, f.repo.UpdateTaskSession(ctx, session))
	require.NoError(t, f.repo.CreateTurn(ctx, &models.Turn{
		ID: "observed-turn", TaskID: f.identity.TaskID, TaskSessionID: f.identity.SessionID,
		StartedAt: time.Now().UTC(),
	}))
	f.agentMgr.currentPromptExecutionID = "external-execution"
	f.agentMgr.currentPromptGeneration.Store(1)
	f.agentMgr.currentPromptActivityEpoch.Store(1)

	req := f.request("replace the turn")
	req.DeliveryMode = ExternalFollowUpDeliveryInterrupt
	req.ExpectedTurnID = "observed-turn"
	result, err := f.service.SendExternalUserFollowUp(ctx, req)
	require.NoError(t, err)
	require.True(t, result.DispatchRequested)
	require.Equal(t, int32(1), f.agentMgr.cancelAgentCalls.Load())

	select {
	case <-f.agentMgr.promptDone:
	case <-time.After(5 * time.Second):
		t.Fatal("interrupt replacement was not dispatched")
	}

	replayed, err := f.service.SendExternalUserFollowUp(ctx, req)
	require.NoError(t, err)
	require.True(t, replayed.Replayed)
	require.Equal(t, int32(1), f.agentMgr.cancelAgentCalls.Load(),
		"replaying an accepted interrupt must not cancel again")
}

func TestExternalUserTurnControl_QueueEditBeforeClaimDefersCancellation(t *testing.T) {
	f := newExternalFollowUpFixture(t)
	ctx := context.Background()
	session, err := f.repo.GetTaskSession(ctx, f.identity.SessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateRunning
	require.NoError(t, f.repo.UpdateTaskSession(ctx, session))
	require.NoError(t, f.repo.CreateTurn(ctx, &models.Turn{
		ID: "observed-turn", TaskID: f.identity.TaskID, TaskSessionID: f.identity.SessionID,
		StartedAt: time.Now().UTC(),
	}))
	f.agentMgr.currentPromptExecutionID = "external-execution"
	f.agentMgr.currentPromptGeneration.Store(1)
	f.agentMgr.currentPromptActivityEpoch.Store(1)

	req := f.request("accepted replacement")
	req.DeliveryMode = ExternalFollowUpDeliveryInterrupt
	req.ExpectedTurnID = "observed-turn"
	admitted := f.queueExternalEntry(t, req)
	require.NoError(t, f.service.messageQueue.UpdateMessageWithMetadataForSession(
		ctx, f.identity, admitted.ID, "edited after admission", admitted.Attachments, nil, admitted.QueuedBy,
	))

	dispatched, err := f.service.SendQueuedNowForSessionWithExpectedTurn(ctx, f.identity, *admitted, "observed-turn")
	require.NoError(t, err)
	require.False(t, dispatched)
	require.Zero(t, f.agentMgr.cancelAgentCalls.Load())
	require.Zero(t, f.agentMgr.cancelAgentForPromptCalls.Load())
	active, err := f.repo.GetActiveTurnBySessionID(ctx, f.identity.SessionID)
	require.NoError(t, err)
	require.Equal(t, "observed-turn", active.ID)
}

func TestSendQueuedNowAtTurnLeavesEntryQueuedWhenSuccessorOwnsSession(t *testing.T) {
	f := newExternalFollowUpFixture(t)
	ctx := context.Background()
	session, err := f.repo.GetTaskSession(ctx, f.identity.SessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateRunning
	require.NoError(t, f.repo.UpdateTaskSession(ctx, session))
	startedAt := time.Now().UTC()
	for _, turnID := range []string{"observed-turn", "successor-turn"} {
		require.NoError(t, f.repo.CreateTurn(ctx, &models.Turn{
			ID: turnID, TaskID: f.identity.TaskID, TaskSessionID: f.identity.SessionID,
			StartedAt: startedAt,
		}))
		startedAt = startedAt.Add(time.Millisecond)
	}
	entry := f.queueExternalEntry(t, f.request("keep this correction queued"))

	_, err = f.service.SendQueuedNowForSessionAtTurn(
		ctx, f.identity, QueueSendNowScopeEntry, entry.ID, "observed-turn",
	)

	require.ErrorIs(t, err, ErrSendNowTurnChanged)
	require.Zero(t, f.agentMgr.cancelAgentCalls.Load())
	active, err := f.repo.GetActiveTurnBySessionID(ctx, f.identity.SessionID)
	require.NoError(t, err)
	require.Equal(t, "successor-turn", active.ID)
	entries, _, err := f.service.messageQueue.SnapshotSessionForIdentity(ctx, f.identity)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, entry.ID, entries[0].ID)
}

func TestSendQueuedNowAtTurnRechecksTurnAfterWaitingForCancellationGuard(t *testing.T) {
	f := newExternalFollowUpFixture(t)
	ctx := context.Background()
	session, err := f.repo.GetTaskSession(ctx, f.identity.SessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateRunning
	require.NoError(t, f.repo.UpdateTaskSession(ctx, session))
	startedAt := time.Now().UTC()
	require.NoError(t, f.repo.CreateTurn(ctx, &models.Turn{
		ID: "observed-turn", TaskID: f.identity.TaskID, TaskSessionID: f.identity.SessionID,
		StartedAt: startedAt,
	}))
	entry := f.queueExternalEntry(t, f.request("keep this correction queued"))
	guard, releaseGuard := f.service.acquireCancelInFlightGuard(f.identity.SessionID)
	guard.Lock()
	guardLocked := true
	defer func() {
		if guardLocked {
			guard.Unlock()
		}
		releaseGuard()
	}()

	type result struct {
		err error
	}
	resultCh := make(chan result, 1)
	go func() {
		_, sendErr := f.service.SendQueuedNowForSessionAtTurn(
			ctx, f.identity, QueueSendNowScopeEntry, entry.ID, "observed-turn",
		)
		resultCh <- result{err: sendErr}
	}()
	waitForCancelInFlightMutexWaiters(t, guard, 1)

	require.NoError(t, f.repo.CreateTurn(ctx, &models.Turn{
		ID: "successor-turn", TaskID: f.identity.TaskID, TaskSessionID: f.identity.SessionID,
		StartedAt: startedAt.Add(time.Millisecond),
	}))
	guard.Unlock()
	guardLocked = false

	select {
	case outcome := <-resultCh:
		require.ErrorIs(t, outcome.err, ErrSendNowTurnChanged)
	case <-time.After(5 * time.Second):
		t.Fatal("turn-fenced Send Now did not finish after the cancellation guard was released")
	}
	require.Zero(t, f.agentMgr.cancelAgentCalls.Load())
	active, err := f.repo.GetActiveTurnBySessionID(ctx, f.identity.SessionID)
	require.NoError(t, err)
	require.Equal(t, "successor-turn", active.ID)
	entries, _, err := f.service.messageQueue.SnapshotSessionForIdentity(ctx, f.identity)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, entry.ID, entries[0].ID)
}

func TestExternalUserTurnControl_EditLeaseDefersCancellation(t *testing.T) {
	f := newExternalFollowUpFixture(t)
	ctx := context.Background()
	require.NoError(t, f.repo.CreateTurn(ctx, &models.Turn{
		ID: "observed-turn", TaskID: f.identity.TaskID, TaskSessionID: f.identity.SessionID,
		StartedAt: time.Now().UTC(),
	}))
	f.agentMgr.currentPromptExecutionID = "external-execution"
	f.agentMgr.currentPromptGeneration.Store(1)
	f.agentMgr.currentPromptActivityEpoch.Store(1)
	req := f.request("edited concurrently")
	req.UserID = messagequeue.QueuedByUser
	req.DeliveryMode = ExternalFollowUpDeliveryInterrupt
	req.ExpectedTurnID = "observed-turn"
	admitted := f.queueExternalEntry(t, req)
	lease, err := f.service.messageQueue.BeginEdit(ctx, f.identity.SessionID, admitted.ID, "browser-connection")
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = f.service.messageQueue.EndEdit(ctx, f.identity.SessionID, admitted.ID, lease.LeaseID, "browser-connection")
	})

	dispatched, err := f.service.SendQueuedNowForSessionWithExpectedTurn(ctx, f.identity, *admitted, "observed-turn")
	require.NoError(t, err)
	require.False(t, dispatched)
	require.Zero(t, f.agentMgr.cancelAgentCalls.Load())
}

func TestExternalUserTurnControl_PendingInputDefersInterrupt(t *testing.T) {
	t.Run("provider permission", func(t *testing.T) {
		f := newExternalFollowUpFixture(t)
		ctx := context.Background()
		require.NoError(t, f.repo.CreateTurn(ctx, &models.Turn{
			ID: "observed-turn", TaskID: f.identity.TaskID, TaskSessionID: f.identity.SessionID,
			StartedAt: time.Now().UTC(),
		}))
		f.agentMgr.currentPromptExecutionID = "external-execution"
		f.agentMgr.currentPromptGeneration.Store(1)
		f.agentMgr.currentPromptActivityEpoch.Store(1)
		f.agentMgr.listPermissionsFunc = func(context.Context, string) ([]streams.PendingAgentPermission, error) {
			return []streams.PendingAgentPermission{{RequestID: "permission-1"}}, nil
		}
		req := f.request("must wait for permission")
		req.DeliveryMode = ExternalFollowUpDeliveryInterrupt
		req.ExpectedTurnID = "observed-turn"
		admitted := f.queueExternalEntry(t, req)

		dispatched, err := f.service.SendQueuedNowForSessionWithExpectedTurn(ctx, f.identity, *admitted, "observed-turn")
		require.NoError(t, err)
		require.False(t, dispatched)
		require.Zero(t, f.agentMgr.cancelAgentCalls.Load())
		entries, _, err := f.service.messageQueue.SnapshotSessionForIdentity(ctx, f.identity)
		require.NoError(t, err)
		require.Len(t, entries, 1)
	})

	t.Run("clarification after admission", func(t *testing.T) {
		f := newExternalFollowUpFixture(t)
		ctx := context.Background()
		require.NoError(t, f.repo.CreateTurn(ctx, &models.Turn{
			ID: "observed-turn", TaskID: f.identity.TaskID, TaskSessionID: f.identity.SessionID,
			StartedAt: time.Now().UTC(),
		}))
		f.agentMgr.currentPromptExecutionID = "external-execution"
		f.agentMgr.currentPromptGeneration.Store(1)
		f.agentMgr.currentPromptActivityEpoch.Store(1)
		req := f.request("must wait for clarification")
		req.DeliveryMode = ExternalFollowUpDeliveryInterrupt
		req.ExpectedTurnID = "observed-turn"
		admitted := f.queueExternalEntry(t, req)
		require.NoError(t, f.repo.CreateMessage(ctx, &models.Message{
			ID: "late-clarification", TaskSessionID: f.identity.SessionID, TaskID: f.identity.TaskID,
			TurnID: "observed-turn", AuthorType: models.MessageAuthorAgent,
			Type: models.MessageTypeClarificationRequest, Content: "Q?", CreatedAt: time.Now().UTC(),
			Metadata: map[string]interface{}{"pending_id": "late-pending", "status": "pending"},
		}))

		dispatched, err := f.service.SendQueuedNowForSessionWithExpectedTurn(ctx, f.identity, *admitted, "observed-turn")
		require.NoError(t, err)
		require.False(t, dispatched)
		require.Zero(t, f.agentMgr.cancelAgentCalls.Load())
	})
}

func TestExternalUserTurnControl_InterruptKeepsOtherQueuedEntries(t *testing.T) {
	f := newExternalFollowUpFixture(t)
	ctx := context.Background()
	session, err := f.repo.GetTaskSession(ctx, f.identity.SessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateRunning
	require.NoError(t, f.repo.UpdateTaskSession(ctx, session))
	require.NoError(t, f.repo.CreateTurn(ctx, &models.Turn{
		ID: "observed-turn", TaskID: f.identity.TaskID, TaskSessionID: f.identity.SessionID,
		StartedAt: time.Now().UTC(),
	}))
	f.agentMgr.currentPromptExecutionID = "external-execution"
	f.agentMgr.currentPromptGeneration.Store(1)
	f.agentMgr.currentPromptActivityEpoch.Store(1)

	pending := f.request("earlier queued message")
	pendingResult, err := f.service.SendExternalUserFollowUp(ctx, pending)
	require.NoError(t, err)
	require.True(t, pendingResult.Deferred)

	req := f.request("replace with this message")
	req.DeliveryMode = ExternalFollowUpDeliveryInterrupt
	req.ExpectedTurnID = "observed-turn"
	result, err := f.service.SendExternalUserFollowUp(ctx, req)
	require.NoError(t, err)
	require.True(t, result.DispatchRequested)

	select {
	case <-f.agentMgr.promptDone:
	case <-time.After(5 * time.Second):
		t.Fatal("interrupt replacement was not dispatched")
	}
	f.agentMgr.mu.Lock()
	prompts := append([]string(nil), f.agentMgr.capturedPrompts...)
	f.agentMgr.mu.Unlock()
	require.Contains(t, prompts, "replace with this message")
	require.NotContains(t, prompts, "earlier queued message")

	entries, _, err := f.service.messageQueue.SnapshotSessionForIdentity(ctx, f.identity)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, "earlier queued message", entries[0].Content)
}

func TestExternalUserTurnControl_StaleTurnDoesNotCancelSuccessor(t *testing.T) {
	f := newExternalFollowUpFixture(t)
	ctx := context.Background()
	session, err := f.repo.GetTaskSession(ctx, f.identity.SessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateRunning
	require.NoError(t, f.repo.UpdateTaskSession(ctx, session))
	require.NoError(t, f.repo.CreateTurn(ctx, &models.Turn{
		ID: "successor-turn", TaskID: f.identity.TaskID, TaskSessionID: f.identity.SessionID,
		StartedAt: time.Now().UTC(),
	}))
	f.agentMgr.currentPromptExecutionID = "external-execution"

	req := f.request("stale replacement")
	req.DeliveryMode = ExternalFollowUpDeliveryInterrupt
	req.ExpectedTurnID = "old-turn"
	result, err := f.service.SendExternalUserFollowUp(ctx, req)
	require.NoError(t, err)
	require.False(t, result.DispatchRequested)
	require.True(t, result.Deferred)
	require.Zero(t, f.agentMgr.cancelAgentCalls.Load(),
		"a stale expected turn must not cancel the successor")
	require.Zero(t, f.agentMgr.cancelAgentForPromptCalls.Load())

	active, err := f.repo.GetActiveTurnBySessionID(ctx, f.identity.SessionID)
	require.NoError(t, err)
	require.Equal(t, "successor-turn", active.ID)
}

func TestExternalUserTurnControl_EndedTurnDefersToQueue(t *testing.T) {
	f := newExternalFollowUpFixture(t)
	ctx := context.Background()
	require.NoError(t, f.service.messageQueue.SetAutoRun(ctx, f.identity.SessionID, false))
	req := f.request("turn already ended")
	req.DeliveryMode = ExternalFollowUpDeliveryInterrupt
	req.ExpectedTurnID = "observed-turn"
	result, err := f.service.SendExternalUserFollowUp(ctx, req)
	require.NoError(t, err)
	require.False(t, result.DispatchRequested)
	require.True(t, result.Deferred)

	entries, _, err := f.service.messageQueue.SnapshotSessionForIdentity(ctx, f.identity)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	f.agentMgr.mu.Lock()
	require.Empty(t, f.agentMgr.capturedPrompts)
	f.agentMgr.mu.Unlock()
}

func TestExternalUserFollowUpStatus_NotFoundAndAccepted(t *testing.T) {
	f := newExternalFollowUpFixture(t)
	ctx := context.Background()
	missing, err := f.service.LookupExternalFollowUp(ctx, f.identity, messagequeue.ExternalQueueAdmissionIDPrefix+uuid.NewString())
	require.NoError(t, err)
	require.False(t, missing.Found)

	req := f.request("status lookup")
	_, err = f.service.SendExternalUserFollowUp(ctx, req)
	require.NoError(t, err)
	status, err := f.service.LookupExternalFollowUp(ctx, f.identity, req.QueueID)
	require.NoError(t, err)
	require.True(t, status.Found)
	require.Equal(t, req.QueueID, status.QueueEntryID)
}

func TestSendNowCapacityIntentKeepsBrowserOverride(t *testing.T) {
	require.Equal(t, turnCapacityOverride, sendNowCapacityIntent(&messagequeue.SendNowClaim{}))
	require.Equal(t, turnCapacityBounded, sendNowCapacityIntent(&messagequeue.SendNowClaim{CapacityBounded: true}))
}

func TestExternalUserFollowUp_RejectsChangedDeliveryMode(t *testing.T) {
	f := newExternalFollowUpFixture(t)
	req := f.request("mode conflict")
	_, err := f.service.SendExternalUserFollowUp(context.Background(), req)
	require.NoError(t, err)
	req.DeliveryMode = ExternalFollowUpDeliveryInterrupt
	req.ExpectedTurnID = "turn"
	_, err = f.service.SendExternalUserFollowUp(context.Background(), req)
	require.True(t, errors.Is(err, messagequeue.ErrQueueIDConflict))
}
