package orchestrator

import (
	"context"
	"testing"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestLowDiskResumeLimit(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	record := waitingLowDiskResumeRecord()
	record.ResumeCount = lowDiskResumeMaxCount
	setLowDiskResumeRecord(t, service, record)

	service.dispatchLowDiskResume(context.Background(), "session-low-disk", "submission-low-disk")

	current := loadLowDiskResumeRecord(t, service)
	require.NotNil(t, current)
	require.Equal(t, lowDiskResumeMaxCount, current.ResumeCount)
	require.Equal(t, models.LowDiskResumeWaiting, current.DispatchState)
	identity, err := service.messageQueue.ResolveSessionIdentity(context.Background(), "task-low-disk", "session-low-disk")
	require.NoError(t, err)
	status, err := service.messageQueue.Snapshot(context.Background(), identity)
	require.NoError(t, err)
	require.Empty(t, status.Entries)
}

func TestLowDiskResumeDispatchRecoversFailedPromptStream(t *testing.T) {
	service, manager := newLowDiskResumeFixture(t)
	setLowDiskResumeRecord(t, service, waitingLowDiskResumeRecord())
	ready := false
	manager.isAgentReadyFn = func(context.Context, string) bool { return ready }
	manager.recoverPrompt = func(context.Context, string) error {
		ready = true
		return nil
	}

	service.dispatchLowDiskResume(context.Background(), "session-low-disk", "submission-low-disk")

	current := loadLowDiskResumeRecord(t, service)
	require.NotNil(t, current)
	require.Equal(t, models.LowDiskResumeSending, current.DispatchState)
	require.Equal(t, 1, current.ResumeCount)
}

func TestLowDiskResumeReceiptReplayDoesNotClearRecord(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	setLowDiskResumeRecord(t, service, waitingLowDiskResumeRecord())

	err := service.WithUserQueueAdmission(context.Background(), "session-low-disk", func() (bool, error) {
		return false, nil
	})

	require.NoError(t, err)
	require.NotNil(t, loadLowDiskResumeRecord(t, service), "a replay did not admit new user input")
}

func TestLowDiskResumeQueuedMessageRequiresCurrentRecord(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	record := waitingLowDiskResumeRecord()
	record.DispatchState = models.LowDiskResumeSending
	record.ResumeCount = 1
	setLowDiskResumeRecord(t, service, record)
	message := &messagequeue.QueuedMessage{
		ID: "queue-low-disk", SessionID: "session-low-disk",
		Metadata: map[string]interface{}{
			lowDiskResumeMetadataID: "submission-low-disk",
			"low_disk_resume_count": 1,
		},
	}

	current, err := service.lowDiskResumeQueueEntryCurrent(context.Background(), message)
	require.NoError(t, err)
	require.True(t, current, "a queue insert with an unsaved queue ID remains authorized by its sending record")

	record.QueueMessageID = "another-queue-id"
	setLowDiskResumeRecord(t, service, record)
	current, err = service.lowDiskResumeQueueEntryCurrent(context.Background(), message)
	require.NoError(t, err)
	require.True(t, current, "a lifecycle retry can replace the queue ID while preserving attempt identity")

	record.QueueMessageID = message.ID
	record.ResumeCount++
	setLowDiskResumeRecord(t, service, record)
	current, err = service.lowDiskResumeQueueEntryCurrent(context.Background(), message)
	require.NoError(t, err)
	require.False(t, current, "a stale attempt must not retain dispatch authority")
}

func TestLowDiskResumeLifecycleRetryUpdatesQueueIdentity(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	record := recordForCAS(waitingLowDiskResumeRecord(), 1)
	record.QueueMessageID = "old-queue-id"
	setLowDiskResumeRecord(t, service, record)
	metadata := map[string]interface{}{
		lowDiskResumeMetadataID: record.SubmissionID,
		"low_disk_resume_count": record.ResumeCount,
	}
	original := &messagequeue.QueuedMessage{
		ID: "old-queue-id", SessionID: "session-low-disk", Metadata: metadata,
	}
	requeued := &messagequeue.QueuedMessage{
		ID: "new-queue-id", SessionID: "session-low-disk", Metadata: metadata,
	}

	require.True(t, service.persistLowDiskResumeQueueIdentityAfterRequeue(
		context.Background(), original, requeued,
	))
	current := loadLowDiskResumeRecord(t, service)
	require.NotNil(t, current)
	require.Equal(t, requeued.ID, current.QueueMessageID)
	currentEntry, err := service.lowDiskResumeQueueEntryCurrent(context.Background(), requeued)
	require.NoError(t, err)
	require.True(t, currentEntry)
}

func TestLowDiskResumeQueueRefusalRestoresWaitingRecord(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	service.messageQueue.SetMaxPerSession(1)
	identity, err := service.messageQueue.ResolveSessionIdentity(
		context.Background(), "task-low-disk", "session-low-disk",
	)
	require.NoError(t, err)
	_, _, accepted, err := service.messageQueue.QueueLifecycleMessageWithCoalesceKeyForSession(
		context.Background(), identity, "server lifecycle item", "", messagequeue.QueuedByServer,
		false, nil, nil, "low-disk-refusal-filler", true,
	)
	require.NoError(t, err)
	require.True(t, accepted)
	record := waitingLowDiskResumeRecord()
	record.ResumeCount = 2
	setLowDiskResumeRecord(t, service, record)
	service.recoveryLifecycleCtx = context.Background()

	service.dispatchLowDiskResume(context.Background(), "session-low-disk", record.SubmissionID)

	current := loadLowDiskResumeRecord(t, service)
	require.NotNil(t, current)
	require.Equal(t, models.LowDiskResumeWaiting, current.DispatchState)
	require.Equal(t, record.ResumeCount, current.ResumeCount)
	status, err := service.messageQueue.Snapshot(context.Background(), identity)
	require.NoError(t, err)
	require.Len(t, status.Entries, 1)
	_, continuationQueued := status.Entries[0].Metadata[lowDiskResumeMetadataID]
	require.False(t, continuationQueued, "queue refusal must leave no continuation row")
}

func TestLowDiskResumeStorageChangeAfterSendingCASKeepsQueueLinked(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	record := waitingLowDiskResumeRecord()
	setLowDiskResumeRecord(t, service, record)
	service.recoveryLifecycleCtx = context.Background()
	service.repo = &lowDiskResumeCancelAfterSendingCAS{
		sessionExecutorStore: service.repo,
		metadataCAS:          service.repo.(lowDiskResumeMetadataCAS),
		afterSending: func(sessionID string) {
			service.observeLowDiskResumeStorageChanged(context.Background(), sessionID)
		},
	}
	dispatchWindowDone := make(chan struct{})
	service.lowDiskResumeWait = func(context.Context, time.Duration) error {
		close(dispatchWindowDone)
		return nil
	}
	service.scheduleLowDiskResumeAfter(
		context.Background(), "session-low-disk", &record, time.Nanosecond, true,
	)
	select {
	case <-dispatchWindowDone:
	case <-time.After(time.Second):
		t.Fatal("low-disk dispatch timer did not run")
	}
	identity, err := service.messageQueue.ResolveSessionIdentity(
		context.Background(), "task-low-disk", "session-low-disk",
	)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		current := loadLowDiskResumeRecord(t, service)
		if current == nil || current.DispatchState != models.LowDiskResumeSending || current.QueueMessageID == "" {
			return false
		}
		status, snapshotErr := service.messageQueue.Snapshot(context.Background(), identity)
		if snapshotErr != nil || len(status.Entries) != 1 {
			return false
		}
		return status.Entries[0].ID == current.QueueMessageID
	}, time.Second, 10*time.Millisecond, "storage changes after sending must not cancel queue insertion")
}

type lowDiskResumeCancelAfterSendingCAS struct {
	sessionExecutorStore
	metadataCAS  lowDiskResumeMetadataCAS
	afterSending func(string)
}

func (r *lowDiskResumeCancelAfterSendingCAS) SetSessionMetadataKeyIfAbsent(
	ctx context.Context,
	sessionID, key string,
	value interface{},
) (bool, error) {
	return r.metadataCAS.SetSessionMetadataKeyIfAbsent(ctx, sessionID, key, value)
}

func (r *lowDiskResumeCancelAfterSendingCAS) SetSessionMetadataKeyIfJSONValue(
	ctx context.Context,
	sessionID, key string,
	expected, value interface{},
) (bool, error) {
	updated, err := r.metadataCAS.SetSessionMetadataKeyIfJSONValue(
		ctx, sessionID, key, expected, value,
	)
	if err == nil && updated {
		if record, ok := value.(models.LowDiskResumeRecord); ok &&
			record.DispatchState == models.LowDiskResumeSending && r.afterSending != nil {
			r.afterSending(sessionID)
		}
	}
	return updated, err
}

func (r *lowDiskResumeCancelAfterSendingCAS) RemoveSessionMetadataKeyIfJSONValue(
	ctx context.Context,
	sessionID, key string,
	expected interface{},
) (bool, error) {
	return r.metadataCAS.RemoveSessionMetadataKeyIfJSONValue(ctx, sessionID, key, expected)
}

func TestLowDiskContinuationDoesNotHoldAdmissionLockDuringProviderAdmission(t *testing.T) {
	service, manager := newLowDiskResumeFixture(t)
	repo := service.repo.(*sqliterepo.Repository)
	seedExecutorRunning(t, repo, "session-low-disk", "task-low-disk", "execution-low-disk")
	manager.isAgentRunning = true
	service.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))
	manager.promptAcceptedBeforeResult = true
	providerAdmissionEntered := make(chan struct{}, 1)
	providerAdmissionRelease := make(chan struct{})
	manager.promptAdmissionEntered = providerAdmissionEntered
	manager.promptAdmissionRelease = providerAdmissionRelease
	manager.promptAgentFunc = func(
		context.Context, string, string, []v1.MessageAttachment, bool,
	) (*executor.PromptResult, error) {
		return &executor.PromptResult{}, nil
	}
	ctx := context.Background()
	identity, err := service.messageQueue.ResolveSessionIdentity(ctx, "task-low-disk", "session-low-disk")
	require.NoError(t, err)
	record := recordForCAS(waitingLowDiskResumeRecord(), 1)
	setLowDiskResumeRecord(t, service, record)
	queued, _, accepted, err := service.messageQueue.QueueLifecycleMessageWithCoalesceKeyForSession(
		ctx, identity, lowDiskResumePrompt, "", messagequeue.QueuedByServer, false, nil,
		map[string]interface{}{lowDiskResumeMetadataID: record.SubmissionID, "low_disk_resume_count": record.ResumeCount},
		"low-disk-resume:"+record.SubmissionID, true,
	)
	require.NoError(t, err)
	require.True(t, accepted)
	require.NotNil(t, queued)
	record.QueueMessageID = queued.ID
	setLowDiskResumeRecord(t, service, record)
	require.NoError(t, service.messageQueue.SetAutoRun(ctx, identity.SessionID, true))
	taken, ok, _, err := service.messageQueue.ReserveQueuedWithAutoRunForSession(ctx, identity)
	require.NoError(t, err)
	require.True(t, ok)
	reservation := service.markQueuedDispatchInFlightWithIdentityLocked(ctx, identity, taken.ID, taken)
	require.NotNil(t, reservation)
	dispatchDone := make(chan struct{})
	var cancelDone <-chan struct{}
	go func() {
		service.executeQueuedMessageWithReservation(identity.SessionID, taken, reservation)
		close(dispatchDone)
	}()
	t.Cleanup(func() {
		select {
		case <-providerAdmissionRelease:
		default:
			close(providerAdmissionRelease)
		}
		select {
		case <-dispatchDone:
		case <-time.After(3 * time.Second):
			t.Error("continuation dispatch did not finish during cleanup")
		}
		if cancelDone != nil {
			select {
			case <-cancelDone:
			case <-time.After(3 * time.Second):
				t.Error("Stop lock-order check did not finish during cleanup")
			}
		}
	})
	select {
	case <-providerAdmissionEntered:
	case <-time.After(time.Second):
		t.Fatal("continuation did not reach provider admission")
	}
	cancelDoneCh := make(chan struct{})
	cancelDone = cancelDoneCh
	go func() {
		guard := service.lockCancelInFlightGuard(identity.SessionID)
		service.clearLowDiskResumeAfterUserAction(ctx, identity.SessionID)
		guard.release()
		close(cancelDoneCh)
	}()
	select {
	case <-cancelDone:
	case <-time.After(time.Second):
		t.Fatal("Stop lock order blocked while provider admission was pending")
	}
	admissionDone := make(chan error, 1)
	go func() {
		admissionDone <- service.WithUserQueueAdmission(ctx, identity.SessionID, func() (bool, error) {
			_, err := service.messageQueue.QueueMessage(
				ctx, identity.SessionID, identity.TaskID, "user follow-up", "",
				messagequeue.QueuedByUser, false, nil,
			)
			return err == nil, err
		})
	}()
	select {
	case err := <-admissionDone:
		require.NoError(t, err)
		require.Nil(t, loadLowDiskResumeRecord(t, service))
	case <-time.After(time.Second):
		t.Fatal("user admission blocked while provider admission was pending")
	}
	close(providerAdmissionRelease)
	select {
	case <-dispatchDone:
	case <-time.After(3 * time.Second):
		t.Fatal("continuation dispatch did not finish after provider release")
	}
}

func TestLowDiskContinuationOnTurnStartTransitionDoesNotDeadlock(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	ctx := context.Background()
	record := recordForCAS(waitingLowDiskResumeRecord(), 1)
	setLowDiskResumeRecord(t, service, record)
	message := &messagequeue.QueuedMessage{
		ID: "queue-low-disk-turn-start", TaskID: "task-low-disk", SessionID: "session-low-disk",
		Metadata: map[string]interface{}{
			lowDiskResumeMetadataID: record.SubmissionID,
			"low_disk_resume_count": record.ResumeCount,
		},
	}
	afterClaim := service.lowDiskResumeClaimAdmission(
		ctx, message.SessionID, message, true,
		func() error {
			service.clearLowDiskResumeForTaskStep(ctx, message.TaskID, record.WorkflowStepID)
			return nil
		},
	)

	done := make(chan error, 1)
	go func() { done <- afterClaim() }()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("on_turn_start transition deadlocked while clearing the low-disk record")
	}
	require.Nil(t, loadLowDiskResumeRecord(t, service))
}

func TestLowDiskResumeClaimRevocationSurvivesPromptClaimRollback(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	ctx := context.Background()
	record := recordForCAS(waitingLowDiskResumeRecord(), 1)
	setLowDiskResumeRecord(t, service, record)
	message := &messagequeue.QueuedMessage{
		ID: "queue-low-disk-revoked", TaskID: "task-low-disk", SessionID: "session-low-disk",
		Metadata: map[string]interface{}{
			lowDiskResumeMetadataID: record.SubmissionID,
			"low_disk_resume_count": record.ResumeCount,
		},
	}
	continuation, err := service.validateLowDiskResumeQueueEntry(ctx, message)
	require.NoError(t, err)
	require.True(t, continuation)
	service.clearLowDiskResumeAfterUserAction(ctx, message.SessionID)

	afterClaim := service.lowDiskResumeClaimAdmission(ctx, message.SessionID, message, true, nil)
	err = service.acknowledgePromptClaim(
		ctx, message.TaskID, message.SessionID, afterClaim,
		promptClaimRollback{previousSessionState: models.TaskSessionStateWaitingForInput},
	)
	require.ErrorIs(t, err, errLowDiskResumeSuperseded)
}

func TestLowDiskManualActionAlertStaysSilentForQueuedUser(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	failureEvents := &mockEventBus{}
	service.eventBus = failureEvents
	ctx := context.Background()
	_, err := service.messageQueue.QueueMessage(
		ctx, "session-low-disk", "task-low-disk", "user follow-up", "",
		messagequeue.QueuedByUser, false, nil,
	)
	require.NoError(t, err)

	service.notifyLowDiskResumeManualAction(ctx, watcher.AgentEventData{
		TaskID: "task-low-disk", SessionID: "session-low-disk", TurnID: "turn-low-disk",
	})

	require.Empty(t, publishedTurnFailures(failureEvents), "queued user work supersedes the manual recovery alert")
}

func TestLowDiskResumeClearedRecordRevokesUnlinkedQueueRow(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	record := waitingLowDiskResumeRecord()
	record.DispatchState = models.LowDiskResumeSending
	record.ResumeCount = 1
	setLowDiskResumeRecord(t, service, record)
	identity, err := service.messageQueue.ResolveSessionIdentity(
		context.Background(), "task-low-disk", "session-low-disk",
	)
	require.NoError(t, err)
	queued, _, accepted, err := service.messageQueue.QueueLifecycleMessageWithCoalesceKeyForSession(
		context.Background(), identity, lowDiskResumePrompt, "", messagequeue.QueuedByServer,
		false, nil, map[string]interface{}{
			lowDiskResumeMetadataID: record.SubmissionID,
			"low_disk_resume_count": record.ResumeCount,
		}, "low-disk-resume:"+record.SubmissionID, true,
	)
	require.NoError(t, err)
	require.True(t, accepted)
	require.NotNil(t, queued)

	service.clearLowDiskResumeRecord(context.Background(), identity.SessionID)
	current, err := service.lowDiskResumeQueueEntryCurrent(context.Background(), queued)
	require.NoError(t, err)
	require.False(t, current, "clearing metadata revokes an inserted row even when its ID was never saved")
	service.discardSupersededLowDiskResumeQueueEntry(context.Background(), nil, queued)

	status, err := service.messageQueue.Snapshot(context.Background(), identity)
	require.NoError(t, err)
	require.Empty(t, status.Entries)
}

func TestLowDiskResumeQueueIdentityCASFailureRemovesQueuedEntry(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	record := waitingLowDiskResumeRecord()
	sending := recordForCAS(record, record.ResumeCount+1)
	setLowDiskResumeRecord(t, service, sending)
	identity, err := service.messageQueue.ResolveSessionIdentity(
		context.Background(), "task-low-disk", "session-low-disk",
	)
	require.NoError(t, err)
	queued, _, accepted, err := service.messageQueue.QueueLifecycleMessageWithCoalesceKeyForSession(
		context.Background(), identity, lowDiskResumePrompt, "", messagequeue.QueuedByServer,
		false, nil, map[string]interface{}{
			lowDiskResumeMetadataID: record.SubmissionID,
			"low_disk_resume_count": sending.ResumeCount,
		}, "low-disk-resume:"+record.SubmissionID, true,
	)
	require.NoError(t, err)
	require.True(t, accepted)
	require.NotNil(t, queued)

	service.clearLowDiskResumeRecord(context.Background(), identity.SessionID)
	sending.QueueMessageID = queued.ID
	require.False(t, service.persistLowDiskResumeQueueIdentity(
		context.Background(), identity.SessionID, record, sending, queued,
	))

	status, err := service.messageQueue.Snapshot(context.Background(), identity)
	require.NoError(t, err)
	require.Empty(t, status.Entries, "a failed metadata CAS must remove the orphaned queue entry")
}

func TestLowDiskResumeRestart(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	setLowDiskResumeRecord(t, service, waitingLowDiskResumeRecord())
	parent, cancelParent := context.WithCancel(context.Background())
	t.Cleanup(cancelParent)
	service.recoveryLifecycleCtx = parent
	started := make(chan struct{}, 1)
	service.lowDiskResumeWait = func(ctx context.Context, _ time.Duration) error {
		started <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}
	service.observeLowDiskResumeStorageChanged(context.Background(), "session-low-disk")
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("waiting resume was not scheduled after runtime restoration")
	}
	service.stopLowDiskResumeWorkers()
	cancelParent()
	require.NotNil(t, loadLowDiskResumeRecord(t, service))

	record := waitingLowDiskResumeRecord()
	record.DispatchState = models.LowDiskResumeSending
	record.ResumeCount = 1
	setLowDiskResumeRecord(t, service, record)
	service.resetLowDiskResumeWorkers()
	service.recoveryLifecycleCtx = context.Background()
	service.observeLowDiskResumeStorageChanged(context.Background(), "session-low-disk")
	service.lowDiskResumeMu.Lock()
	defer service.lowDiskResumeMu.Unlock()
	require.Empty(t, service.lowDiskResumeTimers, "an uncertain send must not replay after restart")
}

func TestLowDiskResumeEligibility(t *testing.T) {
	for _, tc := range []struct {
		reason string
		want   bool
	}{
		{models.AgentStorageReasonDiskSpaceLow, true},
		{models.AgentStorageReasonFilesystemFull, true},
		{models.AgentStorageReasonDiskQuotaExceeded, true},
		{models.AgentStorageReasonJournalLimitReached, false},
		{models.AgentStorageReasonStreamLimitReached, false},
		{models.AgentStorageReasonWriteFailed, false},
	} {
		data := watcher.AgentEventData{Storage: &models.AgentErrorStorage{Reason: tc.reason}}
		_, got := lowDiskStorageForEvent(data)
		require.Equalf(t, tc.want, got, "reason %q", tc.reason)
	}
	_, lowDisk := lowDiskStorageForEvent(watcher.AgentEventData{ErrorMessage: "no space left on device"})
	require.False(t, lowDisk, "error text without typed storage evidence must not opt into resume")
}

func TestLowDiskResumeAcceptsWritableCapacityWarning(t *testing.T) {
	service, manager := newLowDiskResumeFixture(t)
	manager.setObservation(agentruntime.RuntimeStorageObservation{
		ExecutionID: "execution-low-disk", TaskID: "task-low-disk", SessionID: "session-low-disk",
		State: "warning", ReceivedAt: time.Now().UTC(), PressureReceivedAt: time.Now().UTC(), AgeSeconds: 0,
	})

	_, healthy := service.lowDiskResumeStorageObservation("session-low-disk", time.Now().UTC())

	require.True(t, healthy, "an advisory warning does not mean storage is unwritable")
}

func TestLowDiskResumeRejectsStalePressureObservation(t *testing.T) {
	service, manager := newLowDiskResumeFixture(t)
	now := time.Now().UTC()
	manager.setObservation(agentruntime.RuntimeStorageObservation{
		ExecutionID: "execution-low-disk", TaskID: "task-low-disk", SessionID: "session-low-disk",
		State: "normal", ReceivedAt: now, PressureReceivedAt: now.Add(-lowDiskResumeObservationTTL - time.Second),
	})

	_, healthy := service.lowDiskResumeStorageObservation("session-low-disk", now)

	require.False(t, healthy, "fresh capacity does not refresh stale delivery-pressure evidence")
}

func TestLowDiskResumeRetriesUntilObservationFresh(t *testing.T) {
	service, manager := newLowDiskResumeFixture(t)
	setLowDiskResumeRecord(t, service, waitingLowDiskResumeRecord())
	stale := time.Now().UTC().Add(-lowDiskResumeObservationTTL - time.Second)
	manager.setObservation(agentruntime.RuntimeStorageObservation{
		ExecutionID: "execution-low-disk", TaskID: "task-low-disk", SessionID: "session-low-disk",
		State: "normal", ReceivedAt: stale, PressureReceivedAt: stale,
	})

	started := make(chan time.Duration, 2)
	releaseRetry := make(chan struct{})
	service.lowDiskResumeWait = func(ctx context.Context, delay time.Duration) error {
		started <- delay
		if delay == lowDiskResumeObservationRetry {
			select {
			case <-releaseRetry:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		<-ctx.Done()
		return ctx.Err()
	}
	service.mu.Lock()
	service.recoveryLifecycleCtx = context.Background()
	service.mu.Unlock()

	service.observeLowDiskResumeStorageChanged(context.Background(), "session-low-disk")
	select {
	case delay := <-started:
		require.Equal(t, lowDiskResumeObservationRetry, delay)
	case <-time.After(time.Second):
		t.Fatal("stale runtime observations did not schedule a refresh check")
	}
	manager.setObservation(agentruntime.RuntimeStorageObservation{
		ExecutionID: "execution-low-disk", TaskID: "task-low-disk", SessionID: "session-low-disk",
		State: "normal", ReceivedAt: time.Now().UTC(), PressureReceivedAt: time.Now().UTC(),
	})
	close(releaseRetry)
	select {
	case delay := <-started:
		require.Equal(t, lowDiskResumeHealthyWindow, delay)
	case <-time.After(time.Second):
		t.Fatal("fresh runtime observations did not start the healthy window")
	}
	service.stopLowDiskResumeWorkers()
}

func TestLowDiskStorageStopExcludesOtherSessionKinds(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	session, err := service.repo.GetTaskSession(context.Background(), "session-low-disk")
	require.NoError(t, err)
	base := watcher.AgentEventData{
		TaskID: "task-low-disk", SessionID: "session-low-disk", AgentExecutionID: "execution-low-disk",
		DeliveryIncarnationID: "incarnation-low-disk", DeliveryHarnessGeneration: 1,
		DeliveryStreamID: "stream-low-disk", DeliverySequence: 1,
		DeliverySubmissionID: "submission-low-disk", DeliveryOutcome: string(models.DeliverySubmissionCancelled),
		Storage: &models.AgentErrorStorage{Reason: models.AgentStorageReasonFilesystemFull},
	}

	for _, tc := range []struct {
		name    string
		mutate  func(*watcher.AgentEventData, *models.TaskSession)
		setTask func(*testing.T)
	}{
		{name: "dynamic route", mutate: func(data *watcher.AgentEventData, _ *models.TaskSession) { data.DynamicRouteAttempt = true }},
		{name: "passthrough", mutate: func(_ *watcher.AgentEventData, session *models.TaskSession) { session.IsPassthrough = true }},
		{name: "run owner", mutate: func(data *watcher.AgentEventData, _ *models.TaskSession) { data.OwnerKind = "run" }},
		{name: "missing durable cause identity", mutate: func(data *watcher.AgentEventData, _ *models.TaskSession) { data.DeliverySubmissionID = "" }},
		{name: "office task", setTask: func(t *testing.T) {
			t.Helper()
			task, getErr := service.repo.GetTask(context.Background(), "task-low-disk")
			require.NoError(t, getErr)
			task.ProjectID = "project-office"
			require.NoError(t, service.repo.UpdateTask(context.Background(), task))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dataCopy, sessionCopy := base, *session
			if tc.setTask != nil {
				tc.setTask(t)
				defer func() {
					task, getErr := service.repo.GetTask(context.Background(), "task-low-disk")
					require.NoError(t, getErr)
					task.ProjectID = ""
					require.NoError(t, service.repo.UpdateTask(context.Background(), task))
				}()
			}
			if tc.mutate != nil {
				tc.mutate(&dataCopy, &sessionCopy)
			}
			require.False(t, service.lowDiskStorageStopEligible(context.Background(), dataCopy, &sessionCopy))
		})
	}
}

func TestLowDiskStorageStopDoesNotConsumeCompletedTurn(t *testing.T) {
	service, _ := newLowDiskResumeFixture(t)
	session, err := service.repo.GetTaskSession(context.Background(), "session-low-disk")
	require.NoError(t, err)
	data := watcher.AgentEventData{
		TaskID: "task-low-disk", SessionID: "session-low-disk", AgentExecutionID: "execution-low-disk",
		DeliveryIncarnationID: "incarnation-low-disk", DeliveryHarnessGeneration: 1,
		DeliveryStreamID: "stream-low-disk", DeliverySequence: 1,
		DeliverySubmissionID: "submission-low-disk",
		DeliveryOutcome:      string(models.DeliverySubmissionCompleted),
		Storage:              &models.AgentErrorStorage{Reason: models.AgentStorageReasonFilesystemFull},
	}

	require.False(t, service.lowDiskStorageStopEligible(context.Background(), data, session))
}
