package orchestrator

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
)

type fakeWorkflowProcessObserver struct {
	mu           sync.Mutex
	observations map[string]models.WorkflowProcessObservation
	get          func(context.Context, string, string) (models.WorkflowProcessObservation, error)
	err          error
	gets         int
}

func (f *fakeWorkflowProcessObserver) ListWorkflowProcesses(context.Context, string) ([]models.WorkflowProcessObservation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	out := make([]models.WorkflowProcessObservation, 0, len(f.observations))
	for _, observation := range f.observations {
		out = append(out, observation)
	}
	return out, nil
}

func (f *fakeWorkflowProcessObserver) GetWorkflowProcess(ctx context.Context, sessionID, processID string) (models.WorkflowProcessObservation, error) {
	f.mu.Lock()
	f.gets++
	override := f.get
	err := f.err
	observation, ok := f.observations[processID]
	f.mu.Unlock()
	if override != nil {
		return override(ctx, sessionID, processID)
	}
	if err != nil {
		return models.WorkflowProcessObservation{}, err
	}
	if !ok || observation.SessionID != sessionID {
		return models.WorkflowProcessObservation{}, models.ErrWorkflowProcessLost
	}
	return observation, nil
}

func (f *fakeWorkflowProcessObserver) setGet(hook func(context.Context, string, string) (models.WorkflowProcessObservation, error)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.get = hook
}

func (f *fakeWorkflowProcessObserver) set(observation models.WorkflowProcessObservation) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.observations == nil {
		f.observations = make(map[string]models.WorkflowProcessObservation)
	}
	f.observations[observation.ProcessID] = observation
}

func runningProcessObservation() models.WorkflowProcessObservation {
	return models.WorkflowProcessObservation{
		ProcessID: "proc-1", SessionID: "session-a", InstanceID: "instance-a",
		Kind: "custom", ScriptName: "harmless-test", Status: "running", Cursor: "running",
		LogRef: "process:proc-1",
	}
}

func exitedProcessObservation(instanceID string, exitCode int) models.WorkflowProcessObservation {
	observation := runningProcessObservation()
	observation.InstanceID = instanceID
	status := "exited"
	if exitCode != 0 {
		status = "failed"
	}
	observation.Status = status
	observation.ExitCode = &exitCode
	observation.Cursor = models.WorkflowProcessCursor(status, &exitCode)
	observation.ResultRef = models.WorkflowProcessResultRef(observation)
	return observation
}

func seedWorkflowProcessWait(
	t *testing.T,
	observer WorkflowProcessObserver,
) (*profileSwitchFixture, *models.WorkflowWait, *Service) {
	t.Helper()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	ctx := context.Background()
	task, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	session, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	require.NoError(t, err)
	entry := workflowOwnerEntry(t, fixture.repo, task.ID)
	require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, task.ID, models.MetaKeyWorkflowSessionRoute,
		workflowOwnerRoute(task.ID, task.WorkflowStepID, session.ID, entry, 1)))
	now := time.Now().UTC().Truncate(time.Microsecond)
	turn := &models.Turn{ID: "turn-process-wait", TaskID: task.ID, TaskSessionID: session.ID, StartedAt: now}
	_, err = fixture.repo.CreateTurnWithStepStamp(ctx, turn)
	require.NoError(t, err)
	source, err := fixture.repo.UpsertWorkflowWaitSource(ctx, &models.WorkflowWaitSource{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
		SessionIncarnationID: session.QueueIncarnationID, Kind: "process", CandidateRef: "proc-1",
		SourceGeneration: "instance-a", Label: "Managed process harmless-test",
		Cursor: "running", ExpiresAt: now.Add(time.Hour),
	}, now)
	require.NoError(t, err)
	wait := &models.WorkflowWait{
		WaitID: "wait-process-1", TaskID: task.ID, WorkspaceID: task.WorkspaceID,
		SessionID: session.ID, SessionIncarnationID: session.QueueIncarnationID,
		WorkflowID: task.WorkflowID, StepID: task.WorkflowStepID, EntryID: entry, OwnerEpoch: 1,
		CandidateRef: "proc-1", Kind: "process", SourceRef: source.SourceRef, SourceLabel: source.Label,
		SourceGeneration: "instance-a", SourceCursor: "running",
		OperationID: "register-process-wait", PayloadDigest: "payload-process-wait", YieldTurnID: turn.ID,
		State: models.WorkflowWaitStateRegistered, Deadline: now.Add(time.Hour),
		NextAttemptAt: now.Add(models.WorkflowWaitObservationInterval), CreatedAt: now, UpdatedAt: now,
	}
	_, inserted, err := fixture.repo.RegisterWorkflowWait(ctx, wait)
	require.NoError(t, err)
	require.True(t, inserted)
	queueRepository, err := messagequeue.NewSQLiteRepository(fixture.repo.DBX(), fixture.repo.DBX())
	require.NoError(t, err)
	fixture.svc.messageQueue = messagequeue.NewService(queueRepository, messagequeue.DefaultMaxPerSession, testLogger())
	fixture.svc.SetWorkflowProcessObserver(observer)
	return fixture, wait, fixture.svc
}

func processWaitQueueEntries(t *testing.T, fixture *profileSwitchFixture, wait *models.WorkflowWait) []string {
	t.Helper()
	entries, err := fixture.svc.messageQueue.ListEntries(context.Background(), wait.SessionID)
	require.NoError(t, err)
	contents := make([]string, 0, len(entries))
	for _, entry := range entries {
		contents = append(contents, entry.Content)
	}
	return contents
}

func TestWorkflowProcess(t *testing.T) {
	t.Run("process-1/observes_early_exit_after_restart_once_with_bounded_result", func(t *testing.T) {
		ctx := context.Background()
		observer := &fakeWorkflowProcessObserver{}
		observer.set(runningProcessObservation())
		fixture, wait, service := seedWorkflowProcessWait(t, observer)

		service.reconcileActiveWorkflowProcessWaits(ctx, mustWorkflowWaitStore(t, service))
		stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
		require.Empty(t, processWaitQueueEntries(t, fixture, wait))

		observer.set(exitedProcessObservation("instance-a", 0))
		// A later restart outside the event coalescing window re-reads the exact instance.
		_, err = fixture.repo.DB().ExecContext(ctx,
			`UPDATE workflow_waits SET last_event_at = ?, next_attempt_at = ? WHERE wait_id = ?`,
			nowBeforeEventWindow(), nowBeforeEventWindow(), wait.WaitID)
		require.NoError(t, err)
		service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
		stored, err = fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
		require.Equal(t, "process:exited:0", stored.ResultRef)

		entries := processWaitQueueEntries(t, fixture, wait)
		require.Len(t, entries, 1)
		require.Contains(t, entries[0], "exited (exit code 0)")
		require.Contains(t, entries[0], "log reference process:proc-1")
		require.Contains(t, entries[0], "does not complete the workflow step")

		receipt, receiptErr := fixture.svc.messageQueue.LookupQueueAdmissionReceipt(ctx, messagequeue.QueueSessionIdentity{
			TaskID: stored.TaskID, SessionID: stored.SessionID, SessionIncarnationID: stored.SessionIncarnationID,
		}, stored.QueueMessageID)
		require.NoError(t, receiptErr)
		require.NotNil(t, receipt)
		require.Equal(t, stored.QueueMessageID, receipt.AcceptedQueueID)

		// Duplicate exit events and callbacks cannot produce a second wake.
		require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx, processStatusBusEvent("session-a", "proc-1", "instance-a")))
		require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx, processStatusBusEvent("session-a", "proc-1", "instance-a")))
		service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
		require.Len(t, processWaitQueueEntries(t, fixture, wait), 1)
		require.Equal(t, 1, countQueueMessageID(t, fixture, stored.QueueMessageID))
	})

	t.Run("process-1/recycled_pid_and_recycled_instance_do_not_satisfy_wait", func(t *testing.T) {
		ctx := context.Background()
		observer := &fakeWorkflowProcessObserver{}
		observer.set(runningProcessObservation())
		fixture, wait, service := seedWorkflowProcessWait(t, observer)

		observer.set(exitedProcessObservation("instance-b", 0))
		service.reconcileActiveWorkflowProcessWaits(ctx, mustWorkflowWaitStore(t, service))
		stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
		require.Equal(t, "process:lost", stored.ResultRef)
		entries := processWaitQueueEntries(t, fixture, wait)
		require.Len(t, entries, 1)
		require.Contains(t, entries[0], "can no longer be observed on its exact execution instance")
		require.NotContains(t, entries[0], "finished with result")
		require.Contains(t, entries[0], "nothing was relaunched")
	})

	t.Run("process-1/unsupported_and_lost_observations_give_recovery_choice_without_orphan_wait", func(t *testing.T) {
		ctx := context.Background()
		for _, test := range []struct {
			name       string
			err        error
			wantState  string
			wantResult string
			wantText   string
		}{
			{
				name: "unsupported", err: models.ErrWorkflowProcessUnsupported,
				wantState: models.WorkflowWaitStateDispatched, wantResult: "process:unsupported",
				wantText: "does not support process observation",
			},
			{
				name: "lost", err: models.ErrWorkflowProcessLost,
				wantState: models.WorkflowWaitStateDispatched, wantResult: "process:lost",
				wantText: "can no longer be observed on its exact execution instance",
			},
		} {
			t.Run(test.name, func(t *testing.T) {
				observer := &fakeWorkflowProcessObserver{}
				observer.set(runningProcessObservation())
				observer.err = test.err
				fixture, wait, service := seedWorkflowProcessWait(t, observer)
				service.reconcileActiveWorkflowProcessWaits(ctx, mustWorkflowWaitStore(t, service))
				stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
				require.NoError(t, err)
				require.Equal(t, test.wantState, stored.State)
				require.Equal(t, test.wantResult, stored.ResultRef)
				entries := processWaitQueueEntries(t, fixture, wait)
				require.Len(t, entries, 1)
				require.Contains(t, entries[0], test.wantText)
				require.Contains(t, entries[0], "does not complete the workflow step")
			})
		}
	})

	t.Run("process-1/expired_wait_reports_deadline_not_process_exit", testWorkflowProcessTimeoutWakeMessage)

	t.Run("process-1/scheduled_recovery_preserves_event_slot_until_exit", testWorkflowProcessShortDeadline)

	t.Run("process-1/in_flight_scheduled_read_observes_terminal_exit_once", testWorkflowProcessInFlightCollision)

	t.Run("process-1/startup_preserves_event_slot_until_exit", testWorkflowProcessStartupShortDeadline)

	t.Run("process-1/stale_scheduled_read_rechecks_after_terminal_hint", testWorkflowProcessStaleScheduledCollision)

	t.Run("process-1/running_hint_and_stale_instance_preserve_terminal_slot", testWorkflowProcessHintFiltering)

	t.Run("process-1/registration_charged_repeated_restarts_keep_terminal_capacity", testWorkflowProcessStartupWithRegistrationCapacity)

	t.Run("process-1/registration_lease_release_rechecks_pending_exit", testWorkflowProcessRegistrationLeasePending)

	t.Run("process-1/pending_terminal_hint_survives_competing_lease_release", testWorkflowProcessPendingHintAfterLeaseRelease)

	t.Run("process-1/registration_charged_replay_burst_and_real_exit_yield_actual_result", testWorkflowProcessReplayWithRegistrationAndRestart)

	t.Run("process-1/hint_burst_continuous_bounded_precheck", testWorkflowProcessHintBurstContinuous)

	t.Run("process-1/hint_burst_concurrent_one_lease", testWorkflowProcessHintBurstConcurrent)

	t.Run("process-1/hint_burst_restarted_durable", testWorkflowProcessHintBurstRestarted)

	t.Run("process-1/hint_stable_identity_and_fresh_fallback", testWorkflowProcessHintStableIdentityAndFreshFallback)

	t.Run("process-1/interleaved_duplicate_tick_preserves_fresh_exit", testWorkflowProcessInterleavedDuplicateTick)

	t.Run("process-1/prechecked_result_survives_exhausted_budget", testWorkflowProcessPrecheckedResultWhenBudgetExhausted)

	t.Run("process-1/charged_pending_recovery_spends_reserved_terminal_read", testWorkflowProcessChargedPendingRecovery)

	t.Run("process-1/http_events_use_real_bus_and_cas_dispatch_once", func(t *testing.T) {
		ctx := context.Background()
		observer := &fakeWorkflowProcessObserver{}
		observer.set(runningProcessObservation())
		fixture, wait, service := seedWorkflowProcessWait(t, observer)
		eventBus := bus.NewMemoryEventBus(testLogger())
		service.eventBus = eventBus
		service.subscribeWorkflowProcessEvents()
		observer.set(exitedProcessObservation("instance-a", 3))
		require.NoError(t, eventBus.Publish(ctx, events.BuildProcessStatusSubject("session-a"),
			bus.NewEvent(events.ProcessStatus, "test", processStatusBusEventData("session-a", "proc-1", "instance-a"))))
		require.Eventually(t, func() bool {
			stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
			return err == nil && stored.State == models.WorkflowWaitStateDispatched
		}, 5*time.Second, 10*time.Millisecond)
		stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, "process:failed:3", stored.ResultRef)
		entries := processWaitQueueEntries(t, fixture, wait)
		require.Len(t, entries, 1)
		require.Contains(t, entries[0], "failed (exit code 3)")
	})

	t.Run("process-1/observer_errors_are_bounded_and_duplicate_reads_do_not_wake", func(t *testing.T) {
		ctx := context.Background()
		observer := &fakeWorkflowProcessObserver{}
		observer.set(runningProcessObservation())
		_, wait, service := seedWorkflowProcessWait(t, observer)
		observer.err = errors.New("temporary read failure")
		service.reconcileActiveWorkflowProcessWaits(ctx, mustWorkflowWaitStore(t, service))
		stored, err := mustWorkflowWaitStore(t, service).GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
	})
}

func processStatusBusEvent(sessionID, processID, instanceID string) *bus.Event {
	return &bus.Event{Data: processStatusBusEventData(sessionID, processID, instanceID)}
}

func processStatusBusEventData(sessionID, processID, instanceID string) map[string]any {
	return map[string]any{
		"session_id": sessionID, "process_id": processID, "instance_id": instanceID,
		"status": "exited", "exit_code": 0,
	}
}

func countQueueMessageID(t *testing.T, fixture *profileSwitchFixture, queueID string) int {
	t.Helper()
	entries, err := fixture.svc.messageQueue.ListEntries(context.Background(), "session-a")
	require.NoError(t, err)
	count := 0
	for _, entry := range entries {
		if entry.ID == queueID {
			count++
		}
	}
	return count
}

func nowBeforeEventWindow() time.Time {
	return time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Microsecond)
}

func mustWorkflowWaitStore(t *testing.T, service *Service) workflowWaitRecoveryStore {
	t.Helper()
	store, ok := service.workflowWaitStore()
	require.True(t, ok, "workflow wait store is unavailable")
	return store
}
