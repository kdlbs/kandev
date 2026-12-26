package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
)

func seedWorkflowCompletionEvaluation(t *testing.T, fixture *profileSwitchFixture, taskID, stepID string) {
	t.Helper()
	ctx := context.Background()
	task, err := fixture.repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	_, applied, err := fixture.repo.SaveWorkflowCompletionEvaluation(ctx, &models.WorkflowCompletionEvaluation{
		TaskID: taskID, WorkspaceID: task.WorkspaceID, WorkflowID: task.WorkflowID, StepID: stepID,
		State: models.WorkflowCompletionStateReady, EntryID: 1, PolicyUpdatedAt: time.Now().UTC(),
	}, 0)
	require.NoError(t, err)
	require.True(t, applied)
}

func requireWorkflowCompletionCorrected(t *testing.T, fixture *profileSwitchFixture, taskID string) {
	t.Helper()
	evaluation, err := fixture.repo.GetWorkflowCompletionEvaluation(context.Background(), taskID)
	require.NoError(t, err)
	require.NotNil(t, evaluation)
	require.Equal(t, models.WorkflowCompletionStateBlocked, evaluation.State)
	require.Equal(t, "new_input", evaluation.Reason)
	require.Equal(t, "review_input", evaluation.Action)
	require.Empty(t, evaluation.ProofID)
	require.Equal(t, int64(1), evaluation.CorrectionSequence)
}

func TestWorkflowInterrupt(t *testing.T) {
	t.Run("retain a reserved notice on a failed visit read", func(t *testing.T) {
		ctx := t.Context()
		fixture, wait, service, update := workflowWaitEventFixture(t)
		service.handleWorkflowWaitPRUpdate(ctx, update)
		identity, err := service.messageQueue.ResolveSessionIdentity(ctx, wait.TaskID, wait.SessionID)
		require.NoError(t, err)
		entry, exists, _, err := service.messageQueue.ReserveQueuedWithAutoRunForSession(ctx, identity)
		require.NoError(t, err)
		require.True(t, exists)
		service.repo = newRepoDouble(&taskLookupErrorRepo{Repository: fixture.repo, err: errors.New("temporary task read failure")})
		require.False(t, service.dispatchTakenQueuedMessageForSession(ctx, identity, entry, true))
		service.repo = fixture.repo
		entries, err := service.messageQueue.ListEntries(ctx, wait.SessionID)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		require.Equal(t, entry.ID, entries[0].ID)
	})
	t.Run("Send All leaves server notices separate", func(t *testing.T) {
		notice := messagequeue.QueuedMessage{ID: "wfwait_wake_wait_one", QueuedBy: messagequeue.QueuedByServer, Metadata: map[string]any{"workflow_wait_id": "wait_one"}}
		user := messagequeue.QueuedMessage{ID: "human"}
		status := &messagequeue.QueueStatus{Entries: []messagequeue.QueuedMessage{notice, user}}
		entries, ids, err := selectSendNowEntries(status, QueueSendNowScopeAll, "")
		require.NoError(t, err)
		require.Equal(t, []string{user.ID}, ids)
		require.Equal(t, []messagequeue.QueuedMessage{user}, entries)
	})

	// @covers AC-TASKS-STEP-AUTHORITY-006.4
	t.Run("a recorded wake is not a correction", func(t *testing.T) {
		ctx := t.Context()
		fixture, wait, service, update := workflowWaitEventFixture(t)
		seedWorkflowCompletionEvaluation(t, fixture, wait.TaskID, wait.StepID)
		task, err := fixture.repo.GetTask(ctx, wait.TaskID)
		require.NoError(t, err)
		session, err := fixture.repo.GetTaskSession(ctx, wait.SessionID)
		require.NoError(t, err)
		insertOrchestratorProcessWait(t, fixture, task, session, "sibling", "original", time.Now(), wait.Deadline)
		service.installWorkflowWaitInputObserver(service.messageQueue)
		service.activeTurns.Store(wait.SessionID, "turn-wait-budget")
		service.messageCreator = &repositoryBackedMessageCreator{mockMessageCreator: &mockMessageCreator{}, repo: fixture.repo}
		service.handleWorkflowWaitPRUpdate(ctx, update)
		entries, err := service.messageQueue.ListEntries(ctx, wait.SessionID)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		entry := entries[0]
		replay := entries[0]
		identity := messagequeue.QueueSessionIdentity{TaskID: wait.TaskID, SessionID: wait.SessionID, SessionIncarnationID: wait.SessionIncarnationID}
		replay.Metadata = map[string]any{"workflow_wait_id": wait.WaitID, "workflow_wait_settlement_id": "settle_other", MetaKeyTurnStartAlreadyProcessed: true}
		afterClaim := service.queuedMessageAfterClaim(ctx, identity, &replay, nil, false, nil, nil)
		require.ErrorContains(t, afterClaim(), "workflow wait delivery no longer current")
		replay = entry
		envelope, err := messagequeue.BuildSendNowEnvelope(entries)
		require.NoError(t, err)
		claim := &messagequeue.SendNowClaim{Sources: entries, Dispatch: *envelope, Identity: identity}
		require.NoError(t, service.sendNowAfterClaim(ctx, claim, nil, false)())
		require.Equal(t, queuedTranscriptMessageID(&entry, []string{entry.ID}), sendNowClaimTranscriptMessageID(claim))
		delete(replay.Metadata, metaKeyUserMessageRecorded)
		require.NoError(t, service.recordQueuedUserMessage(ctx, &replay, nil))
		messages, err := fixture.repo.ListMessages(ctx, wait.SessionID)
		require.NoError(t, err)
		require.Len(t, messages, 1)
		require.Equal(t, wait.WaitID, messages[0].Metadata["workflow_wait_id"])
		evaluation, err := fixture.repo.GetWorkflowCompletionEvaluation(ctx, wait.TaskID)
		require.NoError(t, err)
		require.Zero(t, evaluation.CorrectionSequence)
		sibling, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, "wait-sibling")
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateWaiting, sibling.State)

		require.NoError(t, fixture.repo.CreateMessage(ctx, &models.Message{
			TaskID: wait.TaskID, TaskSessionID: wait.SessionID, TurnID: "turn-wait-budget",
			Content: entry.Content, AuthorType: models.MessageAuthorUser, Metadata: messages[0].Metadata,
		}))
		messages, err = fixture.repo.ListMessages(ctx, wait.SessionID)
		require.NoError(t, err)
		require.Len(t, messages, 2)
		require.NotContains(t, messages[1].Metadata, "workflow_wait_id")
		requireWorkflowCompletionCorrected(t, fixture, wait.TaskID)
		stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateDelivered, stored.State)
		require.Equal(t, "ci:updated:success", stored.ResultRef)
	})

	t.Run("interrupt-1/correction_while_refresh_in_flight_supersedes_wait_once", func(t *testing.T) {
		ctx := context.Background()
		fixture, wait, service, update := workflowWaitEventFixture(t)
		seedWorkflowCompletionEvaluation(t, fixture, wait.TaskID, wait.StepID)

		// Hold the refresh evaluation lease to model a provider read in flight.
		claimed, acquired, exhausted, err := fixture.repo.ClaimWorkflowWaitEvaluation(ctx, wait.WaitID, time.Now().UTC(), true)
		require.NoError(t, err)
		require.True(t, acquired)
		require.False(t, exhausted)

		now := time.Now().UTC().Truncate(time.Microsecond)
		require.NoError(t, fixture.repo.CreateMessage(ctx, &models.Message{
			ID: "correction-interrupt", TaskID: wait.TaskID, TaskSessionID: wait.SessionID,
			TurnID: "turn-wait-budget", AuthorType: models.MessageAuthorUser,
			Content: "material correction", CreatedAt: now, UpdatedAt: now,
		}))

		stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateCancelled, stored.State)
		require.Equal(t, "superseded:new_input", stored.ResultRef)
		requireWorkflowCompletionCorrected(t, fixture, wait.TaskID)

		// The stale refresh result can no longer settle or wake the wait.
		_, changed, settleErr := mustWorkflowWaitStore(t, service).SettleWorkflowWait(ctx, wait.WaitID,
			claimed.Version, models.WorkflowWaitStateReady, "ci:updated", time.Now().UTC())
		require.NoError(t, settleErr)
		require.False(t, changed)
		service.handleWorkflowWaitPRUpdate(ctx, update)
		service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
		entries, err := service.messageQueue.ListEntries(ctx, wait.SessionID)
		require.NoError(t, err)
		require.Empty(t, entries, "a superseded wait must not emit a parallel synthetic wake")

		message, err := fixture.repo.GetMessage(ctx, "correction-interrupt")
		require.NoError(t, err)
		require.Equal(t, "material correction", message.Content)
		messages, err := fixture.repo.ListMessages(ctx, wait.SessionID)
		require.NoError(t, err)
		require.Len(t, messages, 1, "reconnect retains the correction even after stale wait callbacks")
	})

	t.Run("interrupt-1/ready_wait_superseded_before_dispatch_emits_no_wake", func(t *testing.T) {
		ctx := context.Background()
		fixture, wait, service, _ := workflowWaitEventFixture(t)
		serverWait, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		_, changed, err := fixture.repo.SettleWorkflowWait(ctx, wait.WaitID, serverWait.Version,
			models.WorkflowWaitStateReady, "ci:updated:success", time.Now().UTC())
		require.NoError(t, err)
		require.True(t, changed)

		now := time.Now().UTC().Truncate(time.Microsecond)
		require.NoError(t, fixture.repo.CreateMessage(ctx, &models.Message{
			ID: "correction-ready", TaskID: wait.TaskID, TaskSessionID: wait.SessionID,
			TurnID: "turn-wait-budget", AuthorType: models.MessageAuthorUser,
			Content: "new instruction", CreatedAt: now, UpdatedAt: now,
		}))
		stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateCancelled, stored.State)
		require.Equal(t, "superseded:new_input", stored.ResultRef)

		service.relayReadyWorkflowWaits(ctx, mustWorkflowWaitStore(t, service), wait.SessionID)
		entries, err := service.messageQueue.ListEntries(ctx, wait.SessionID)
		require.NoError(t, err)
		require.Empty(t, entries)
	})

	t.Run("interrupt-1/pending_question_survives_correction_and_blocks_wake", func(t *testing.T) {
		ctx := context.Background()
		fixture, wait, service, update := workflowWaitEventFixture(t)
		seedPendingClarificationMessage(t, fixture.repo, wait.TaskID, wait.SessionID)
		service.handleWorkflowWaitPRUpdate(ctx, update)
		now := time.Now().UTC().Truncate(time.Microsecond)
		require.NoError(t, fixture.repo.CreateMessage(ctx, &models.Message{
			ID: "correction-question", TaskID: wait.TaskID, TaskSessionID: wait.SessionID,
			TurnID: "turn-wait-budget", AuthorType: models.MessageAuthorUser,
			Content: "answer this when possible", CreatedAt: now, UpdatedAt: now,
		}))
		pending, err := fixture.repo.FindActiveClarificationMessagesBySessionID(ctx, wait.SessionID)
		require.NoError(t, err)
		require.Len(t, pending, 1, "the pending question barrier must survive")
		pending[0].Metadata["status"] = "answered"
		require.NoError(t, fixture.repo.UpdateMessage(ctx, pending[0]))
		service.RequestWorkflowWaitDispatch(ctx, wait.SessionID)
		service.handleWorkflowWaitPRUpdate(ctx, update)
		entries, err := service.messageQueue.ListEntries(ctx, wait.SessionID)
		require.NoError(t, err)
		require.Empty(t, entries, "answered question must not revive a superseded wait")
		stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateCancelled, stored.State)
	})

	t.Run("interrupt-1/cancellation_clears_wait_and_completion_proof", func(t *testing.T) {
		ctx := context.Background()
		fixture, wait, service, update := workflowWaitEventFixture(t)
		seedWorkflowCompletionEvaluation(t, fixture, wait.TaskID, wait.StepID)
		service.supersedeWorkflowWaitsForCancellation(ctx, wait.SessionID)
		stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateCancelled, stored.State)
		require.Equal(t, "cancelled", stored.ResultRef)
		requireWorkflowCompletionCorrected(t, fixture, wait.TaskID)
		service.handleWorkflowWaitPRUpdate(ctx, update)
		service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
		entries, err := service.messageQueue.ListEntries(ctx, wait.SessionID)
		require.NoError(t, err)
		require.Empty(t, entries)
	})

	t.Run("interrupt-1/automatic_move_wins_and_late_callback_cannot_wake_departed_step", func(t *testing.T) {
		ctx := context.Background()
		fixture, wait, service, update := workflowWaitEventFixture(t)
		service.supersedeWorkflowWaitsForDepartedStep(ctx, wait.TaskID, wait.StepID)
		stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateCancelled, stored.State)
		require.Equal(t, "moved", stored.ResultRef)
		service.handleWorkflowWaitPRUpdate(ctx, update)
		service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
		entries, err := service.messageQueue.ListEntries(ctx, wait.SessionID)
		require.NoError(t, err)
		require.Empty(t, entries)

		// Even a ready wait that raced the move is cancelled at relay time when
		// its captured visit no longer matches the task.
		fixture2, wait2, service2, update2 := workflowWaitEventFixture(t)
		serverWait, err := fixture2.repo.GetWorkflowWait(ctx, wait2.TaskID, wait2.WaitID)
		require.NoError(t, err)
		_, changed, err := fixture2.repo.SettleWorkflowWait(ctx, wait2.WaitID, serverWait.Version,
			models.WorkflowWaitStateReady, "ci:updated:success", time.Now().UTC())
		require.NoError(t, err)
		require.True(t, changed)
		task, err := fixture2.repo.GetTask(ctx, wait2.TaskID)
		require.NoError(t, err)
		task.WorkflowStepID = "step-review"
		require.NoError(t, fixture2.repo.UpdateTask(ctx, task))
		service2.relayReadyWorkflowWaits(ctx, mustWorkflowWaitStore(t, service2), wait2.SessionID)
		entries, err = service2.messageQueue.ListEntries(ctx, wait2.SessionID)
		require.NoError(t, err)
		require.Empty(t, entries)
		stored, err = fixture2.repo.GetWorkflowWait(ctx, wait2.TaskID, wait2.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateCancelled, stored.State)
		require.Equal(t, "moved", stored.ResultRef)
		service2.handleWorkflowWaitPRUpdate(ctx, update2)
		entries, err = service2.messageQueue.ListEntries(ctx, wait2.SessionID)
		require.NoError(t, err)
		require.Empty(t, entries)
	})

	t.Run("interrupt-1/queue_admission_notifies_supersession_without_content", func(t *testing.T) {
		ctx := context.Background()
		fixture, wait, service, _ := workflowWaitEventFixture(t)
		service.installWorkflowWaitInputObserver(fixture.svc.messageQueue)
		identity := messagequeue.QueueSessionIdentity{TaskID: wait.TaskID, SessionID: wait.SessionID, SessionIncarnationID: wait.SessionIncarnationID}
		queued, err := service.messageQueue.QueueMessageWithMetadataForSession(
			ctx, identity, "steer correction", "", "user", false, nil,
			map[string]interface{}{"sender_task_id": wait.TaskID},
		)
		require.NoError(t, err)
		require.NotEmpty(t, queued.ID)
		stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateCancelled, stored.State)
		require.Equal(t, "superseded:new_input", stored.ResultRef)
	})
}
