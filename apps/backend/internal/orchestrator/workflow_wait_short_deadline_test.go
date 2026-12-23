package orchestrator

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
)

func testWorkflowProcessTimeoutWakeMessage(t *testing.T) {
	ctx := context.Background()
	observer := &fakeWorkflowProcessObserver{}
	observer.set(runningProcessObservation())
	fixture, wait, service := seedWorkflowProcessWait(t, observer)
	now := time.Now().UTC()
	_, err := fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ?, next_attempt_at = ? WHERE wait_id = ?`,
		now.Add(-time.Second), now.Add(-time.Second), wait.WaitID)
	require.NoError(t, err)

	service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))

	stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
	require.Equal(t, "timeout", stored.ResultRef)
	entries := processWaitQueueEntries(t, fixture, wait)
	require.Len(t, entries, 1)
	require.NotContains(t, entries[0], "finished with result")
	require.NotContains(t, entries[0], "log reference")
	require.Contains(t, entries[0], "did not finish before its deadline")
	require.Contains(t, entries[0], "may still be running")
	require.Contains(t, entries[0], "does not complete the workflow step")
}

func testWorkflowProcessShortDeadline(t *testing.T) {
	ctx := context.Background()
	observer := &fakeWorkflowProcessObserver{}
	observer.set(runningProcessObservation())
	fixture, wait, service := seedWorkflowProcessWait(t, observer)
	deadline := time.Now().UTC().Add(2 * time.Minute)
	_, err := fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ? WHERE wait_id = ?`, deadline, wait.WaitID)
	require.NoError(t, err)

	service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
	stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
	require.True(t, stored.LastEventAt.IsZero(), "scheduled recovery must not consume the event-refresh slot")
	require.Zero(t, stored.Evaluations)
	require.Empty(t, processWaitQueueEntries(t, fixture, wait))

	observer.set(exitedProcessObservation("instance-a", 0))
	for i := 0; i < 2; i++ {
		require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx,
			&bus.Event{Data: processStatusBusEventData(wait.SessionID, wait.CandidateRef, "instance-a")}))
	}
	stored, err = fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
	require.Equal(t, "process:exited:0", stored.ResultRef)
	require.Equal(t, 1, stored.Evaluations)
	entries := processWaitQueueEntries(t, fixture, wait)
	require.Len(t, entries, 1)
	require.Contains(t, entries[0], "finished with result: exited (exit code 0)")
	require.NotContains(t, entries[0], "timeout")

	_, err = fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ? WHERE wait_id = ?`,
		time.Now().UTC().Add(-time.Second), wait.WaitID)
	require.NoError(t, err)
	service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
	require.Len(t, processWaitQueueEntries(t, fixture, wait), 1)
	stored, err = fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, "process:exited:0", stored.ResultRef)
}

func testWorkflowProcessInFlightCollision(t *testing.T) {
	ctx := context.Background()
	observer := &fakeWorkflowProcessObserver{}
	observer.set(runningProcessObservation())
	fixture, wait, service := seedWorkflowProcessWait(t, observer)
	now := time.Now().UTC()
	_, err := fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ?, next_attempt_at = ? WHERE wait_id = ?`,
		now.Add(2*time.Minute), now.Add(-time.Second), wait.WaitID)
	require.NoError(t, err)

	entered := make(chan struct{})
	release := make(chan struct{})
	observer.setGet(func(context.Context, string, string) (models.WorkflowProcessObservation, error) {
		close(entered)
		<-release
		return exitedProcessObservation("instance-a", 0), nil
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
	}()
	<-entered
	require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx,
		&bus.Event{Data: processStatusBusEventData(wait.SessionID, wait.CandidateRef, "instance-a")}))
	require.Empty(t, processWaitQueueEntries(t, fixture, wait), "an in-flight evaluation must not duplicate the wake")
	close(release)
	<-done

	stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
	require.Equal(t, "process:exited:0", stored.ResultRef)
	require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx,
		&bus.Event{Data: processStatusBusEventData(wait.SessionID, wait.CandidateRef, "instance-a")}))
	service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
	entries := processWaitQueueEntries(t, fixture, wait)
	require.Len(t, entries, 1)
	require.Contains(t, entries[0], "finished with result: exited (exit code 0)")
}

func testWorkflowVerificationTimeoutWakeMessage(t *testing.T) {
	ctx := context.Background()
	state := seedWorkflowVerificationWait(t)
	now := time.Now().UTC()
	_, err := state.fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ?, next_attempt_at = ? WHERE wait_id = ?`,
		now.Add(-time.Second), now.Add(-time.Second), state.wait.WaitID)
	require.NoError(t, err)

	state.service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, state.service))

	stored, err := state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
	require.Equal(t, "timeout", stored.ResultRef)
	entries := workflowVerificationQueueEntries(t, state.fixture, state.session.ID)
	require.Len(t, entries, 1)
	require.NotContains(t, entries[0], "submitted verification evidence")
	require.Contains(t, entries[0], "deadline")
	require.Contains(t, entries[0], "does not complete the workflow step")
}

func testWorkflowVerificationShortDeadline(t *testing.T) {
	ctx := context.Background()
	state := seedWorkflowVerificationWait(t)
	deadline := time.Now().UTC().Add(2 * time.Minute)
	_, err := state.fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ? WHERE wait_id = ?`, deadline, state.wait.WaitID)
	require.NoError(t, err)

	state.service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, state.service))
	stored, err := state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
	require.True(t, stored.LastEventAt.IsZero(), "scheduled recovery must not consume the event-refresh slot")
	require.Zero(t, stored.Evaluations)
	require.Empty(t, workflowVerificationQueueEntries(t, state.fixture, state.session.ID))

	state.verifyCriterion(t, "artifact-rev-1")
	for i := 0; i < 2; i++ {
		require.NoError(t, state.service.handleWorkflowVerificationUpdated(ctx,
			&bus.Event{Data: map[string]string{"task_id": state.task.ID}}))
	}
	stored, err = state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
	require.Equal(t, models.WorkflowVerificationResultRef(state.criterion.ID), stored.ResultRef)
	require.Equal(t, 1, stored.Evaluations)
	entries := workflowVerificationQueueEntries(t, state.fixture, state.session.ID)
	require.Len(t, entries, 1)
	require.Contains(t, entries[0], "submitted verification evidence")
	require.NotContains(t, entries[0], "deadline")
}

func testWorkflowProcessStartupShortDeadline(t *testing.T) {
	ctx := context.Background()
	observer := &fakeWorkflowProcessObserver{}
	observer.set(runningProcessObservation())
	fixture, wait, service := seedWorkflowProcessWait(t, observer)
	deadline := time.Now().UTC().Add(2 * time.Minute)
	_, err := fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ? WHERE wait_id = ?`, deadline, wait.WaitID)
	require.NoError(t, err)

	service.runWorkflowWaitStartupRecovery(ctx, mustWorkflowWaitStore(t, service))
	stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
	require.True(t, stored.LastEventAt.IsZero(), "restart reconciliation must reserve the event-refresh slot")
	require.Zero(t, stored.Evaluations)
	require.Equal(t, 1, stored.RestartEvaluations)
	require.Empty(t, processWaitQueueEntries(t, fixture, wait))

	observer.set(exitedProcessObservation("instance-a", 0))
	for i := 0; i < 2; i++ {
		require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx,
			&bus.Event{Data: processStatusBusEventData(wait.SessionID, wait.CandidateRef, "instance-a")}))
	}
	stored, err = fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
	require.Equal(t, "process:exited:0", stored.ResultRef)
	require.Equal(t, 1, stored.Evaluations)
	require.Equal(t, 1, stored.RestartEvaluations)
	entries := processWaitQueueEntries(t, fixture, wait)
	require.Len(t, entries, 1)
	require.Contains(t, entries[0], "finished with result: exited (exit code 0)")
	require.NotContains(t, entries[0], "timeout")

	_, err = fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ? WHERE wait_id = ?`,
		time.Now().UTC().Add(-time.Second), wait.WaitID)
	require.NoError(t, err)
	service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
	require.Len(t, processWaitQueueEntries(t, fixture, wait), 1)
	stored, err = fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, "process:exited:0", stored.ResultRef)
}

func testWorkflowProcessStaleScheduledCollision(t *testing.T) {
	ctx := context.Background()
	observer := &fakeWorkflowProcessObserver{}
	observer.set(runningProcessObservation())
	fixture, wait, service := seedWorkflowProcessWait(t, observer)
	now := time.Now().UTC()
	_, err := fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ?, next_attempt_at = ? WHERE wait_id = ?`,
		now.Add(2*time.Minute), now.Add(-time.Second), wait.WaitID)
	require.NoError(t, err)

	entered := make(chan struct{})
	release := make(chan struct{})
	calls := 0
	observer.setGet(func(context.Context, string, string) (models.WorkflowProcessObservation, error) {
		calls++
		if calls == 1 {
			close(entered)
			<-release
			return runningProcessObservation(), nil
		}
		return exitedProcessObservation("instance-a", 0), nil
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
	}()
	<-entered
	for i := 0; i < 2; i++ {
		require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx,
			&bus.Event{Data: processStatusBusEventData(wait.SessionID, wait.CandidateRef, "instance-a")}))
	}
	require.Empty(t, processWaitQueueEntries(t, fixture, wait), "the pending hint must not duplicate the wake")
	close(release)
	<-done

	stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
	require.Equal(t, "process:exited:0", stored.ResultRef)
	require.Equal(t, 2, stored.Evaluations)
	require.False(t, stored.LastEventAt.IsZero(), "the reserved event refresh must be consumed by the recheck")
	require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx,
		&bus.Event{Data: processStatusBusEventData(wait.SessionID, wait.CandidateRef, "instance-a")}))
	service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
	entries := processWaitQueueEntries(t, fixture, wait)
	require.Len(t, entries, 1)
	require.Contains(t, entries[0], "finished with result: exited (exit code 0)")
}

func testWorkflowVerificationStartupShortDeadline(t *testing.T) {
	ctx := context.Background()
	state := seedWorkflowVerificationWait(t)
	deadline := time.Now().UTC().Add(2 * time.Minute)
	_, err := state.fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ? WHERE wait_id = ?`, deadline, state.wait.WaitID)
	require.NoError(t, err)

	state.service.runWorkflowWaitStartupRecovery(ctx, mustWorkflowWaitStore(t, state.service))
	stored, err := state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
	require.True(t, stored.LastEventAt.IsZero(), "restart reconciliation must reserve the event-refresh slot")
	require.Zero(t, stored.Evaluations)
	require.Equal(t, 1, stored.RestartEvaluations)
	require.Empty(t, workflowVerificationQueueEntries(t, state.fixture, state.session.ID))

	state.verifyCriterion(t, "artifact-rev-1")
	for i := 0; i < 2; i++ {
		require.NoError(t, state.service.handleWorkflowVerificationUpdated(ctx,
			&bus.Event{Data: map[string]string{"task_id": state.task.ID}}))
	}
	stored, err = state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
	require.Equal(t, models.WorkflowVerificationResultRef(state.criterion.ID), stored.ResultRef)
	require.Equal(t, 1, stored.Evaluations)
	require.Equal(t, 1, stored.RestartEvaluations)
	entries := workflowVerificationQueueEntries(t, state.fixture, state.session.ID)
	require.Len(t, entries, 1)
	require.Contains(t, entries[0], "submitted verification evidence")
	require.NotContains(t, entries[0], "deadline")
}

func processStatusHintEvent(sessionID, processID, instanceID, status string) *bus.Event {
	return &bus.Event{Data: map[string]any{
		"session_id": sessionID, "process_id": processID, "instance_id": instanceID, "status": status,
	}}
}

func testWorkflowProcessHintFiltering(t *testing.T) {
	ctx := context.Background()
	observer := &fakeWorkflowProcessObserver{}
	observer.set(runningProcessObservation())
	fixture, wait, service := seedWorkflowProcessWait(t, observer)
	_, err := fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ? WHERE wait_id = ?`,
		time.Now().UTC().Add(2*time.Minute), wait.WaitID)
	require.NoError(t, err)

	require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx,
		processStatusHintEvent(wait.SessionID, wait.CandidateRef, "instance-stale", "exited")))
	stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
	require.NoError(t, err)
	require.Zero(t, stored.Evaluations)
	require.True(t, stored.LastEventAt.IsZero())

	require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx,
		processStatusHintEvent(wait.SessionID, wait.CandidateRef, "instance-a", "running")))
	require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx,
		processStatusHintEvent(wait.SessionID, wait.CandidateRef, "instance-a", "running")))
	stored, err = fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
	require.Equal(t, 1, stored.Evaluations, "repeated running hints share one probe interval")
	require.True(t, stored.LastEventAt.IsZero(), "running hints must not consume the terminal slot")

	require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx,
		processStatusHintEvent(wait.SessionID, wait.CandidateRef, "instance-a", "exited")))
	stored, err = fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
	require.Equal(t, 1, stored.Evaluations, "a replayed terminal hint coalesces with the durable running observation")
	require.True(t, stored.LastEventAt.IsZero())

	observer.set(exitedProcessObservation("instance-a", 0))
	for i := 0; i < 2; i++ {
		require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx,
			processStatusBusEvent(wait.SessionID, wait.CandidateRef, "instance-a")))
	}
	stored, err = fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
	require.Equal(t, "process:exited:0", stored.ResultRef)
	require.False(t, stored.LastEventAt.IsZero())
	entries := processWaitQueueEntries(t, fixture, wait)
	require.Len(t, entries, 1)
	require.Contains(t, entries[0], "finished with result: exited (exit code 0)")
}

func testWorkflowProcessStartupWithRegistrationCapacity(t *testing.T) {
	ctx := context.Background()
	observer := &fakeWorkflowProcessObserver{}
	observer.set(runningProcessObservation())
	fixture, wait, service := seedWorkflowProcessWait(t, observer)
	deadline := time.Now().UTC().Add(2 * time.Minute)
	_, err := fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ? WHERE wait_id = ?`, deadline, wait.WaitID)
	require.NoError(t, err)
	now := time.Now().UTC()
	registration, acquired, exhausted, err := fixture.repo.ClaimWorkflowWaitRegistrationEvaluation(ctx, wait.WaitID, now)
	require.NoError(t, err)
	require.True(t, acquired)
	require.False(t, exhausted)
	require.NoError(t, fixture.repo.ReleaseWorkflowWaitEvaluation(ctx, registration.WaitID, registration.Version))

	store := mustWorkflowWaitStore(t, service)
	service.runWorkflowWaitStartupRecovery(ctx, store)
	service.runWorkflowWaitStartupRecovery(ctx, store)
	stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
	require.Equal(t, 1, stored.Evaluations, "registration read was charged")
	require.Equal(t, 1, stored.RestartEvaluations, "repeated startup reads coalesce inside the interval")
	require.True(t, stored.LastEventAt.IsZero())
	require.Empty(t, processWaitQueueEntries(t, fixture, wait))

	observer.set(exitedProcessObservation("instance-a", 0))
	for i := 0; i < 2; i++ {
		require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx,
			processStatusBusEvent(wait.SessionID, wait.CandidateRef, "instance-a")))
	}
	stored, err = fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
	require.Equal(t, "process:exited:0", stored.ResultRef)
	require.Equal(t, 2, stored.Evaluations)
	require.Equal(t, 1, stored.RestartEvaluations)
	entries := processWaitQueueEntries(t, fixture, wait)
	require.Len(t, entries, 1)
	require.Contains(t, entries[0], "finished with result: exited (exit code 0)")
}

func testWorkflowProcessRegistrationLeasePending(t *testing.T) {
	ctx := context.Background()
	observer := &fakeWorkflowProcessObserver{}
	observer.set(runningProcessObservation())
	fixture, wait, service := seedWorkflowProcessWait(t, observer)
	_, err := fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ? WHERE wait_id = ?`,
		time.Now().UTC().Add(2*time.Minute), wait.WaitID)
	require.NoError(t, err)
	lease, acquired, exhausted, err := fixture.repo.ClaimWorkflowWaitRegistrationEvaluation(ctx,
		wait.WaitID, time.Now().UTC())
	require.NoError(t, err)
	require.True(t, acquired)
	require.False(t, exhausted)

	observer.set(exitedProcessObservation("instance-a", 0))
	for i := 0; i < 2; i++ {
		require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx,
			processStatusBusEvent(wait.SessionID, wait.CandidateRef, "instance-a")))
	}
	require.NoError(t, fixture.repo.ReleaseWorkflowWaitEvaluation(ctx, lease.WaitID, lease.Version))
	service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))

	stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
	require.Equal(t, "process:exited:0", stored.ResultRef)
	require.Equal(t, 2, stored.Evaluations)
	entries := processWaitQueueEntries(t, fixture, wait)
	require.Len(t, entries, 1)
	require.Contains(t, entries[0], "finished with result: exited (exit code 0)")
}

func testWorkflowVerificationUnchangedEventReplay(t *testing.T) {
	for _, restarts := range []bool{false, true} {
		t.Run(map[bool]string{true: "restart", false: "continuous"}[restarts], func(t *testing.T) {
			ctx := context.Background()
			state := seedWorkflowVerificationWait(t)
			_, err := state.fixture.repo.DB().ExecContext(ctx,
				`UPDATE workflow_waits SET deadline = ? WHERE wait_id = ?`,
				time.Now().UTC().Add(2*time.Minute), state.wait.WaitID)
			require.NoError(t, err)
			now := time.Now().UTC()
			registration, acquired, exhausted, err := state.fixture.repo.ClaimWorkflowWaitRegistrationEvaluation(ctx,
				state.wait.WaitID, now)
			require.NoError(t, err)
			require.True(t, acquired)
			require.False(t, exhausted)
			require.NoError(t, state.fixture.repo.ReleaseWorkflowWaitEvaluation(ctx, registration.WaitID, registration.Version))
			if restarts {
				state.service.runWorkflowWaitStartupRecovery(ctx, mustWorkflowWaitStore(t, state.service))
			}

			hint := &bus.Event{Data: map[string]string{"task_id": state.task.ID}}
			for i := 0; i < 2; i++ {
				require.NoError(t, state.service.handleWorkflowVerificationUpdated(ctx, hint))
			}
			stored, err := state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
			require.NoError(t, err)
			require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
			require.Equal(t, 1, stored.Evaluations, "duplicate unchanged hints must not spend evaluation capacity")
			if restarts {
				require.Equal(t, 1, stored.RestartEvaluations)
			} else {
				require.Zero(t, stored.RestartEvaluations)
			}
			require.True(t, stored.LastEventAt.IsZero(), "duplicate unchanged hints release the terminal slot")
			require.Empty(t, workflowVerificationQueueEntries(t, state.fixture, state.session.ID))

			state.verifyCriterion(t, "artifact-rev-1")
			for i := 0; i < 2; i++ {
				require.NoError(t, state.service.handleWorkflowVerificationUpdated(ctx, hint))
			}
			stored, err = state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
			require.NoError(t, err)
			require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
			require.Equal(t, models.WorkflowVerificationResultRef(state.criterion.ID), stored.ResultRef)
			require.Equal(t, 2, stored.Evaluations)
			if restarts {
				require.Equal(t, 1, stored.RestartEvaluations)
			} else {
				require.Zero(t, stored.RestartEvaluations)
			}
			entries := workflowVerificationQueueEntries(t, state.fixture, state.session.ID)
			require.Len(t, entries, 1)
			require.Contains(t, entries[0], "submitted verification evidence")
			require.NotContains(t, entries[0], "bounded read budget")
		})
	}
}

func testWorkflowVerificationVersionedDuplicateBurst(t *testing.T) {
	ctx := context.Background()
	state := seedWorkflowVerificationWait(t)
	_, err := state.fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ? WHERE wait_id = ?`,
		time.Now().UTC().Add(2*time.Minute), state.wait.WaitID)
	require.NoError(t, err)
	encodedCursors, err := json.Marshal(map[string]string{state.criterion.ID: state.wait.SourceCursor})
	require.NoError(t, err)
	staleHint := &bus.Event{Data: map[string]string{
		"task_id": state.task.ID, "criterion_cursors": string(encodedCursors),
	}}
	for i := 0; i < 5; i++ {
		require.NoError(t, state.service.handleWorkflowVerificationUpdated(ctx, staleHint))
	}
	stored, err := state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
	require.Zero(t, stored.Evaluations)
	require.Empty(t, workflowVerificationQueueEntries(t, state.fixture, state.session.ID))

	state.verifyCriterion(t, "artifact-rev-1")
	require.NoError(t, state.service.handleWorkflowVerificationUpdated(ctx, staleHint))
	stored, err = state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
	require.Empty(t, workflowVerificationQueueEntries(t, state.fixture, state.session.ID))

	gate, err := state.fixture.repo.GetTaskCompletionGate(ctx, state.task.ID)
	require.NoError(t, err)
	currentCursors, err := json.Marshal(models.WorkflowVerificationCursors(gate))
	require.NoError(t, err)
	currentHint := &bus.Event{Data: map[string]string{
		"task_id": state.task.ID, "criterion_cursors": string(currentCursors),
	}}
	require.NoError(t, state.service.handleWorkflowVerificationUpdated(ctx, currentHint))
	stored, err = state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
	require.Equal(t, models.WorkflowVerificationResultRef(state.criterion.ID), stored.ResultRef)
	entries := workflowVerificationQueueEntries(t, state.fixture, state.session.ID)
	require.Len(t, entries, 1)
	require.Contains(t, entries[0], "submitted verification evidence")
}

func testWorkflowProcessReplayWithRegistrationAndRestart(t *testing.T) {
	for _, restarts := range []bool{false, true} {
		t.Run(map[bool]string{true: "restart", false: "continuous"}[restarts], func(t *testing.T) {
			ctx := context.Background()
			observer := &fakeWorkflowProcessObserver{}
			observer.set(runningProcessObservation())
			fixture, wait, service := seedWorkflowProcessWait(t, observer)
			_, err := fixture.repo.DB().ExecContext(ctx,
				`UPDATE workflow_waits SET deadline = ? WHERE wait_id = ?`,
				time.Now().UTC().Add(2*time.Minute), wait.WaitID)
			require.NoError(t, err)
			registration, acquired, exhausted, err := fixture.repo.ClaimWorkflowWaitRegistrationEvaluation(ctx,
				wait.WaitID, time.Now().UTC())
			require.NoError(t, err)
			require.True(t, acquired)
			require.False(t, exhausted)
			require.NoError(t, fixture.repo.ReleaseWorkflowWaitEvaluation(ctx, registration.WaitID, registration.Version))
			if restarts {
				service.runWorkflowWaitStartupRecovery(ctx, mustWorkflowWaitStore(t, service))
			}

			runningHint := processStatusHintEvent(wait.SessionID, wait.CandidateRef, "instance-a", "running")
			for i := 0; i < 2; i++ {
				require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx, runningHint))
			}
			staleTerminalHint := processStatusHintEvent(wait.SessionID, wait.CandidateRef, "instance-a", "exited")
			for i := 0; i < 2; i++ {
				require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx, staleTerminalHint))
			}
			stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
			require.NoError(t, err)
			require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
			if restarts {
				require.Equal(t, 1, stored.Evaluations)
				require.Equal(t, 1, stored.RestartEvaluations)
			} else {
				require.Equal(t, 2, stored.Evaluations)
				require.Zero(t, stored.RestartEvaluations)
			}
			require.True(t, stored.LastEventAt.IsZero())
			require.Empty(t, processWaitQueueEntries(t, fixture, wait))

			observer.set(exitedProcessObservation("instance-a", 0))
			for i := 0; i < 2; i++ {
				require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx,
					processStatusBusEvent(wait.SessionID, wait.CandidateRef, "instance-a")))
			}
			stored, err = fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
			require.NoError(t, err)
			require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
			require.Equal(t, "process:exited:0", stored.ResultRef)
			if restarts {
				require.Equal(t, 2, stored.Evaluations)
				require.Equal(t, 1, stored.RestartEvaluations)
			} else {
				require.Equal(t, 3, stored.Evaluations)
				require.Zero(t, stored.RestartEvaluations)
			}
			require.False(t, stored.LastEventAt.IsZero())
			require.LessOrEqual(t, fakeProcessGets(observer), stored.EvaluationBudget())
			entries := processWaitQueueEntries(t, fixture, wait)
			require.Len(t, entries, 1)
			require.Contains(t, entries[0], "finished with result: exited (exit code 0)")
			require.NotContains(t, entries[0], "bounded read budget")
		})
	}
}

func testWorkflowVerificationStartupWithRegistrationCapacity(t *testing.T) {
	ctx := context.Background()
	state := seedWorkflowVerificationWait(t)
	deadline := time.Now().UTC().Add(2 * time.Minute)
	_, err := state.fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ? WHERE wait_id = ?`, deadline, state.wait.WaitID)
	require.NoError(t, err)
	now := time.Now().UTC()
	registration, acquired, exhausted, err := state.fixture.repo.ClaimWorkflowWaitRegistrationEvaluation(ctx,
		state.wait.WaitID, now)
	require.NoError(t, err)
	require.True(t, acquired)
	require.False(t, exhausted)
	require.NoError(t, state.fixture.repo.ReleaseWorkflowWaitEvaluation(ctx,
		registration.WaitID, registration.Version))

	store := mustWorkflowWaitStore(t, state.service)
	state.service.runWorkflowWaitStartupRecovery(ctx, store)
	state.service.runWorkflowWaitStartupRecovery(ctx, store)
	stored, err := state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
	require.Equal(t, 1, stored.Evaluations, "registration read was charged")
	require.Equal(t, 1, stored.RestartEvaluations, "repeated startup reads coalesce inside the interval")
	require.True(t, stored.LastEventAt.IsZero())
	require.Empty(t, workflowVerificationQueueEntries(t, state.fixture, state.session.ID))

	state.verifyCriterion(t, "artifact-rev-1")
	for i := 0; i < 2; i++ {
		require.NoError(t, state.service.handleWorkflowVerificationUpdated(ctx,
			&bus.Event{Data: map[string]string{"task_id": state.task.ID}}))
	}
	stored, err = state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
	require.Equal(t, models.WorkflowVerificationResultRef(state.criterion.ID), stored.ResultRef)
	require.Equal(t, 2, stored.Evaluations)
	require.Equal(t, 1, stored.RestartEvaluations)
	entries := workflowVerificationQueueEntries(t, state.fixture, state.session.ID)
	require.Len(t, entries, 1)
	require.Contains(t, entries[0], "submitted verification evidence")
}

func testWorkflowVerificationRegistrationLeasePending(t *testing.T) {
	ctx := context.Background()
	state := seedWorkflowVerificationWait(t)
	_, err := state.fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ? WHERE wait_id = ?`,
		time.Now().UTC().Add(2*time.Minute), state.wait.WaitID)
	require.NoError(t, err)
	lease, acquired, exhausted, err := state.fixture.repo.ClaimWorkflowWaitRegistrationEvaluation(ctx,
		state.wait.WaitID, time.Now().UTC())
	require.NoError(t, err)
	require.True(t, acquired)
	require.False(t, exhausted)

	state.verifyCriterion(t, "artifact-rev-1")
	for i := 0; i < 2; i++ {
		require.NoError(t, state.service.handleWorkflowVerificationUpdated(ctx,
			&bus.Event{Data: map[string]string{"task_id": state.task.ID}}))
	}
	require.NoError(t, state.fixture.repo.ReleaseWorkflowWaitEvaluation(ctx, lease.WaitID, lease.Version))
	state.service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, state.service))

	stored, err := state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
	require.Equal(t, models.WorkflowVerificationResultRef(state.criterion.ID), stored.ResultRef)
	require.Equal(t, 2, stored.Evaluations)
	entries := workflowVerificationQueueEntries(t, state.fixture, state.session.ID)
	require.Len(t, entries, 1)
	require.Contains(t, entries[0], "submitted verification evidence")
}

type releaseLeaseBeforePendingStore struct {
	workflowWaitRecoveryStore
	lease    *models.WorkflowWait
	released bool
}

func (s *releaseLeaseBeforePendingStore) ClaimWorkflowWaitEvaluation(
	ctx context.Context,
	waitID string,
	now time.Time,
	event bool,
) (*models.WorkflowWait, bool, bool, error) {
	claimed, acquired, exhausted, err := s.workflowWaitRecoveryStore.ClaimWorkflowWaitEvaluation(ctx, waitID, now, event)
	if event && !acquired && !exhausted && !s.released {
		s.released = true
		_ = s.ReleaseWorkflowWaitEvaluation(ctx, s.lease.WaitID, s.lease.Version)
	}
	return claimed, acquired, exhausted, err
}

func testWorkflowProcessPendingHintAfterLeaseRelease(t *testing.T) {
	ctx := context.Background()
	observer := &fakeWorkflowProcessObserver{}
	observer.set(runningProcessObservation())
	fixture, wait, service := seedWorkflowProcessWait(t, observer)
	_, err := fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ? WHERE wait_id = ?`,
		time.Now().UTC().Add(2*time.Minute), wait.WaitID)
	require.NoError(t, err)
	lease, acquired, exhausted, err := fixture.repo.ClaimWorkflowWaitRegistrationEvaluation(ctx, wait.WaitID, time.Now().UTC())
	require.NoError(t, err)
	require.True(t, acquired)
	require.False(t, exhausted)

	observer.set(exitedProcessObservation("instance-a", 0))
	store := &releaseLeaseBeforePendingStore{
		workflowWaitRecoveryStore: mustWorkflowWaitStore(t, service),
		lease:                     lease,
	}
	settled := service.reconcileWorkflowProcessWait(ctx, store, wait, workflowWaitClaimEvent)
	require.NotNil(t, settled, "terminal hint must recheck after the competing lease releases")
	service.relayWorkflowWait(ctx, store, settled)

	stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
	require.Equal(t, "process:exited:0", stored.ResultRef)
	require.Equal(t, 2, stored.Evaluations)
	entries := processWaitQueueEntries(t, fixture, wait)
	require.Len(t, entries, 1)
	require.Contains(t, entries[0], "finished with result: exited (exit code 0)")
}

func testWorkflowVerificationPendingHintAfterLeaseRelease(t *testing.T) {
	ctx := context.Background()
	state := seedWorkflowVerificationWait(t)
	_, err := state.fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ? WHERE wait_id = ?`,
		time.Now().UTC().Add(2*time.Minute), state.wait.WaitID)
	require.NoError(t, err)
	lease, acquired, exhausted, err := state.fixture.repo.ClaimWorkflowWaitRegistrationEvaluation(ctx,
		state.wait.WaitID, time.Now().UTC())
	require.NoError(t, err)
	require.True(t, acquired)
	require.False(t, exhausted)

	state.verifyCriterion(t, "artifact-rev-1")
	store := &releaseLeaseBeforePendingStore{
		workflowWaitRecoveryStore: mustWorkflowWaitStore(t, state.service),
		lease:                     lease,
	}
	settled := state.service.reconcileWorkflowVerificationWait(ctx, store, state.wait, workflowWaitClaimEvent)
	require.NotNil(t, settled, "terminal verification hint must recheck after the competing lease releases")
	state.service.relayWorkflowWait(ctx, store, settled)

	stored, err := state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
	require.Equal(t, models.WorkflowVerificationResultRef(state.criterion.ID), stored.ResultRef)
	require.Equal(t, 2, stored.Evaluations)
	entries := workflowVerificationQueueEntries(t, state.fixture, state.session.ID)
	require.Len(t, entries, 1)
	require.Contains(t, entries[0], "submitted verification evidence")
}
