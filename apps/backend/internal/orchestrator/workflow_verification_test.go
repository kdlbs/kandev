package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
)

type verificationWaitFixture struct {
	fixture   *profileSwitchFixture
	task      *models.Task
	session   *models.TaskSession
	wait      *models.WorkflowWait
	criterion models.TaskCompletionCriterion
	service   *Service
}

func seedWorkflowVerificationWait(t *testing.T) *verificationWaitFixture {
	t.Helper()
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	task, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	session, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	require.NoError(t, err)
	entry := workflowOwnerEntry(t, fixture.repo, task.ID)
	require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, task.ID, models.MetaKeyWorkflowSessionRoute,
		workflowOwnerRoute(task.ID, task.WorkflowStepID, session.ID, entry, 1)))
	now := time.Now().UTC().Truncate(time.Microsecond)
	turn := &models.Turn{ID: "turn-verification-wait", TaskID: task.ID, TaskSessionID: session.ID, StartedAt: now}
	_, err = fixture.repo.CreateTurnWithStepStamp(ctx, turn)
	require.NoError(t, err)

	snapshot, err := fixture.repo.SetTaskCompletionCriteria(ctx, models.TaskCompletionCriteriaChange{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, ExpectedRevision: 0,
		ActorKind: "system", ActorID: "system",
		Criteria: []models.TaskCompletionCriterion{{
			ID:              "criterion-external",
			Description:     "External artifact verified",
			EvidenceSubject: models.TaskCompletionEvidenceSubject{Kind: models.TaskCompletionEvidenceArtifact, ID: "artifact-1"},
		}},
	})
	require.NoError(t, err)
	require.Len(t, snapshot.Criteria, 1)
	criterion := snapshot.Criteria[0]
	source, err := fixture.repo.UpsertWorkflowWaitSource(ctx, &models.WorkflowWaitSource{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
		SessionIncarnationID: session.QueueIncarnationID, Kind: models.WorkflowWaitKindVerification,
		CandidateRef:     criterion.ID,
		SourceGeneration: models.WorkflowVerificationSourceGeneration(task.ID, criterion),
		Label:            models.WorkflowVerificationSourceLabel(criterion),
		Cursor:           models.WorkflowVerificationWaitCursor(snapshot.Revision, criterion),
		ExpiresAt:        now.Add(time.Hour),
	}, now)
	require.NoError(t, err)
	wait := &models.WorkflowWait{
		WaitID: uuid.NewString(), TaskID: task.ID, WorkspaceID: task.WorkspaceID,
		SessionID: session.ID, SessionIncarnationID: session.QueueIncarnationID,
		WorkflowID: task.WorkflowID, StepID: task.WorkflowStepID, EntryID: entry, OwnerEpoch: 1,
		CandidateRef: criterion.ID, Kind: models.WorkflowWaitKindVerification,
		SourceRef: source.SourceRef, SourceLabel: source.Label,
		SourceGeneration: source.SourceGeneration, SourceCursor: source.Cursor,
		OperationID: uuid.NewString(), PayloadDigest: "verification-wait-digest", YieldTurnID: turn.ID,
		State: models.WorkflowWaitStateRegistered, Deadline: now.Add(time.Hour),
		NextAttemptAt: now.Add(models.WorkflowWaitObservationInterval), CreatedAt: now, UpdatedAt: now,
	}
	_, inserted, err := fixture.repo.RegisterWorkflowWait(ctx, wait)
	require.NoError(t, err)
	require.True(t, inserted)
	queueRepository, err := messagequeue.NewSQLiteRepository(fixture.repo.DBX(), fixture.repo.DBX())
	require.NoError(t, err)
	fixture.svc.messageQueue = messagequeue.NewService(queueRepository, messagequeue.DefaultMaxPerSession, testLogger())
	return &verificationWaitFixture{
		fixture: fixture, task: task, session: session, wait: wait,
		criterion: criterion, service: fixture.svc,
	}
}

func (f *verificationWaitFixture) verifyCriterion(t *testing.T, revision string) {
	t.Helper()
	snapshot, err := f.fixture.repo.GetTaskCompletionGate(context.Background(), f.task.ID)
	require.NoError(t, err)
	_, err = f.fixture.repo.VerifyTaskCompletionCriterion(context.Background(), models.TaskCompletionEvidenceChange{
		TaskID: f.task.ID, WorkspaceID: f.task.WorkspaceID, ExpectedRevision: snapshot.Revision,
		CriterionID: f.criterion.ID, ActorKind: "plugin", ActorID: "external-verifier",
		Evidence: models.TaskCompletionEvidence{
			Subject: models.TaskCompletionEvidenceSubject{
				Kind: models.TaskCompletionEvidenceArtifact, ID: "artifact-1", Revision: revision,
			},
			Summary: "External verifier passed", Reference: "artifact://verification/1",
		},
	})
	require.NoError(t, err)
}

func workflowVerificationQueueEntries(t *testing.T, fixture *profileSwitchFixture, sessionID string) []string {
	t.Helper()
	entries, err := fixture.svc.messageQueue.ListEntries(context.Background(), sessionID)
	require.NoError(t, err)
	contents := make([]string, 0, len(entries))
	for _, entry := range entries {
		contents = append(contents, entry.Content)
	}
	return contents
}

func TestWorkflowVerificationWait(t *testing.T) {
	ctx := context.Background()

	t.Run("verification-1/expired_wait_reports_deadline_not_verification_evidence", testWorkflowVerificationTimeoutWakeMessage)

	t.Run("verification-1/scheduled_recovery_preserves_event_slot_until_verified", testWorkflowVerificationShortDeadline)

	t.Run("verification-1/startup_preserves_event_slot_until_verified", testWorkflowVerificationStartupShortDeadline)

	t.Run("verification-1/unchanged_event_replay_preserves_terminal_slot", testWorkflowVerificationUnchangedEventReplay)

	t.Run("verification-1/versioned_duplicate_burst_coalesces_before_capacity", testWorkflowVerificationVersionedDuplicateBurst)

	t.Run("verification-1/hint_burst_continuous_bounded_precheck", testWorkflowVerificationHintBurstContinuous)

	t.Run("verification-1/hint_replay_with_registration", testWorkflowVerificationHintReplayWithRegistration)

	t.Run("verification-1/hint_burst_concurrent_and_restarted", testWorkflowVerificationHintBurstConcurrentAndRestarted)

	t.Run("verification-1/interleaved_duplicate_tick_preserves_fresh_verification", testWorkflowVerificationInterleavedDuplicateTick)

	t.Run("verification-1/prechecked_result_survives_exhausted_budget", testWorkflowVerificationPrecheckedResultWhenBudgetExhausted)

	t.Run("verification-1/charged_pending_recovery_spends_reserved_terminal_read", testWorkflowVerificationChargedPendingRecovery)

	t.Run("verification-1/registration_charged_repeated_restarts_keep_terminal_capacity", testWorkflowVerificationStartupWithRegistrationCapacity)

	t.Run("verification-1/registration_lease_release_rechecks_pending_verification", testWorkflowVerificationRegistrationLeasePending)

	t.Run("verification-1/pending_terminal_hint_survives_competing_lease_release", testWorkflowVerificationPendingHintAfterLeaseRelease)

	t.Run("verification-1/trusted_evidence_wakes_once_without_completing_step", func(t *testing.T) {
		state := seedWorkflowVerificationWait(t)
		state.service.reconcileActiveWorkflowVerificationWaits(ctx, mustWorkflowWaitStore(t, state.service))
		require.Empty(t, workflowVerificationQueueEntries(t, state.fixture, state.session.ID))
		stored, err := state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
		// Simulate the provider event arriving outside the burst coalescing
		// window measured from the unchanged recovery observation.
		_, err = state.fixture.repo.DB().ExecContext(ctx,
			`UPDATE workflow_waits SET last_event_at = ?, next_attempt_at = ? WHERE wait_id = ?`,
			time.Now().UTC().Add(-10*time.Minute), time.Now().UTC().Add(-time.Second), state.wait.WaitID)
		require.NoError(t, err)

		state.verifyCriterion(t, "artifact-rev-1")
		require.NoError(t, state.service.handleWorkflowVerificationUpdated(ctx, &bus.Event{
			Data: map[string]string{"task_id": state.task.ID},
		}))
		stored, err = state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
		require.Equal(t, models.WorkflowVerificationResultRef(state.criterion.ID), stored.ResultRef)
		entries := workflowVerificationQueueEntries(t, state.fixture, state.session.ID)
		require.Len(t, entries, 1)
		require.Contains(t, entries[0], "Verification for External artifact verified")
		require.Contains(t, entries[0], "submitted verification evidence")
		require.Contains(t, entries[0], "does not complete the workflow step")

		// Repeated provider hints and recovery passes cannot duplicate the wake.
		require.NoError(t, state.service.handleWorkflowVerificationUpdated(ctx, &bus.Event{
			Data: map[string]string{"task_id": state.task.ID},
		}))
		state.service.reconcileActiveWorkflowVerificationWaits(ctx, mustWorkflowWaitStore(t, state.service))
		require.Len(t, workflowVerificationQueueEntries(t, state.fixture, state.session.ID), 1)
		currentTask, err := state.fixture.repo.GetTask(ctx, state.task.ID)
		require.NoError(t, err)
		require.Equal(t, state.task.WorkflowStepID, currentTask.WorkflowStepID, "verification evidence must never complete the step")
	})

	t.Run("verification-1/missed_event_recovers_after_restart_without_direct_source_refs", func(t *testing.T) {
		state := seedWorkflowVerificationWait(t)
		state.verifyCriterion(t, "artifact-rev-2")
		restarted := &Service{
			repo: state.fixture.repo, messageQueue: state.service.messageQueue, logger: testLogger(),
		}
		restarted.reconcileActiveWorkflowVerificationWaits(ctx, mustWorkflowWaitStore(t, restarted))
		stored, err := state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
		require.Equal(t, models.WorkflowVerificationResultRef(state.criterion.ID), stored.ResultRef)
		require.Len(t, workflowVerificationQueueEntries(t, state.fixture, state.session.ID), 1)
	})

	t.Run("verification-1/criteria_change_supersedes_stale_source", func(t *testing.T) {
		state := seedWorkflowVerificationWait(t)
		snapshot, err := state.fixture.repo.GetTaskCompletionGate(ctx, state.task.ID)
		require.NoError(t, err)
		_, err = state.fixture.repo.SetTaskCompletionCriteria(ctx, models.TaskCompletionCriteriaChange{
			TaskID: state.task.ID, WorkspaceID: state.task.WorkspaceID, ExpectedRevision: snapshot.Revision,
			ActorKind: "human", ActorID: "user-1",
			HumanConfirmationRevision: snapshot.Revision, HumanConfirmationReason: "replace verification subject",
			Criteria: []models.TaskCompletionCriterion{{
				ID:              state.criterion.ID,
				Description:     "Different artifact verified",
				EvidenceSubject: models.TaskCompletionEvidenceSubject{Kind: models.TaskCompletionEvidenceArtifact, ID: "artifact-2"},
			}},
		})
		require.NoError(t, err)
		state.service.reconcileActiveWorkflowVerificationWaits(ctx, mustWorkflowWaitStore(t, state.service))
		stored, err := state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
		require.Equal(t, "verification:source_changed", stored.ResultRef)
		entries := workflowVerificationQueueEntries(t, state.fixture, state.session.ID)
		require.Len(t, entries, 1)
		require.Contains(t, entries[0], "changed")
		require.Contains(t, entries[0], "does not complete the workflow step")
	})
}
