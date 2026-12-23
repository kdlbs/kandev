package orchestrator

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

func fakeProcessGets(observer *fakeWorkflowProcessObserver) int {
	observer.mu.Lock()
	defer observer.mu.Unlock()
	return observer.gets
}

func seedProcessBurstWait(
	t *testing.T,
	observer *fakeWorkflowProcessObserver,
) (*profileSwitchFixture, *models.WorkflowWait, *Service) {
	t.Helper()
	ctx := context.Background()
	fixture, wait, service := seedWorkflowProcessWait(t, observer)
	now := time.Now().UTC()
	_, err := fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ? WHERE wait_id = ?`,
		now.Add(2*time.Minute), wait.WaitID)
	require.NoError(t, err)
	registration, acquired, exhausted, err := fixture.repo.ClaimWorkflowWaitRegistrationEvaluation(ctx, wait.WaitID, now)
	require.NoError(t, err)
	require.True(t, acquired)
	require.False(t, exhausted)
	require.NoError(t, fixture.repo.ReleaseWorkflowWaitEvaluation(ctx, registration.WaitID, registration.Version))
	return fixture, wait, service
}

func restartedWorkflowWaitService(fixture *profileSwitchFixture, queue *messagequeue.Service) *Service {
	return &Service{repo: fixture.repo, messageQueue: queue, logger: testLogger()}
}

func testWorkflowProcessHintBurstContinuous(t *testing.T) {
	for _, transient := range []bool{false, true} {
		t.Run(map[bool]string{true: "transient", false: "healthy"}[transient], func(t *testing.T) {
			ctx := context.Background()
			observer := &fakeWorkflowProcessObserver{}
			observer.set(runningProcessObservation())
			fixture, wait, service := seedProcessBurstWait(t, observer)
			if transient {
				observer.err = errors.New("temporary observer unavailable")
			}
			hint := processStatusBusEvent(wait.SessionID, wait.CandidateRef, "instance-a")
			for i := 0; i < 32; i++ {
				require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx, hint))
			}
			stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
			require.NoError(t, err)
			require.Equal(t, 1, fakeProcessGets(observer), "a replayed hint must cause one bounded precheck")
			require.Equal(t, 1, stored.Evaluations)
			require.Equal(t, 1, stored.HintAttempts)
			require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
			require.Empty(t, processWaitQueueEntries(t, fixture, wait))
			require.False(t, stored.NextAttemptAt.After(time.Now().UTC()), "coalesced hints preserve a pending refresh")

			observer.err = nil
			observer.set(exitedProcessObservation("instance-a", 0))
			require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx,
				processStatusBusEvent(wait.SessionID, wait.CandidateRef, "instance-a")))
			stored, err = fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
			require.NoError(t, err)
			require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
			require.Equal(t, "process:exited:0", stored.ResultRef)
			require.Equal(t, 2, stored.Evaluations)
			require.LessOrEqual(t, fakeProcessGets(observer), stored.EvaluationBudget())
			entries := processWaitQueueEntries(t, fixture, wait)
			require.Len(t, entries, 1)
			require.Contains(t, entries[0], "finished with result: exited (exit code 0)")
		})
	}
}

func testWorkflowProcessHintBurstConcurrent(t *testing.T) {
	ctx := context.Background()
	observer := &fakeWorkflowProcessObserver{}
	observer.set(runningProcessObservation())
	fixture, wait, service := seedProcessBurstWait(t, observer)
	hint := processStatusBusEvent(wait.SessionID, wait.CandidateRef, "instance-a")
	start := make(chan struct{})
	errs := make(chan error, 24)
	var workers sync.WaitGroup
	for i := 0; i < 24; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			errs <- service.handleWorkflowProcessStatusEvent(ctx, hint)
		}()
	}
	close(start)
	workers.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, 1, fakeProcessGets(observer), "concurrent replay must share one observation lease")
	require.Equal(t, 1, stored.Evaluations)
	require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
	require.Empty(t, processWaitQueueEntries(t, fixture, wait))

	observer.set(exitedProcessObservation("instance-a", 0))
	require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx,
		processStatusBusEvent(wait.SessionID, wait.CandidateRef, "instance-a")))
	stored, err = fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
	require.Equal(t, "process:exited:0", stored.ResultRef)
	require.LessOrEqual(t, fakeProcessGets(observer), stored.EvaluationBudget())
	require.Len(t, processWaitQueueEntries(t, fixture, wait), 1)
}

func testWorkflowProcessHintBurstRestarted(t *testing.T) {
	for _, transient := range []bool{false, true} {
		t.Run(map[bool]string{true: "transient", false: "healthy"}[transient], func(t *testing.T) {
			ctx := context.Background()
			observer := &fakeWorkflowProcessObserver{}
			observer.set(runningProcessObservation())
			fixture, wait, service := seedProcessBurstWait(t, observer)
			if transient {
				observer.err = errors.New("temporary observer unavailable")
			}
			hint := processStatusBusEvent(wait.SessionID, wait.CandidateRef, "instance-a")
			for i := 0; i < 16; i++ {
				require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx, hint))
			}
			restarted := restartedWorkflowWaitService(fixture, service.messageQueue)
			restarted.SetWorkflowProcessObserver(observer)
			for i := 0; i < 16; i++ {
				require.NoError(t, restarted.handleWorkflowProcessStatusEvent(ctx, hint))
			}
			stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
			require.NoError(t, err)
			require.Equal(t, 1, fakeProcessGets(observer), "durable hint replay must coalesce across restart")
			require.Equal(t, 1, stored.Evaluations)
			require.Equal(t, 1, stored.HintAttempts)
			require.Empty(t, processWaitQueueEntries(t, fixture, wait))

			observer.err = nil
			observer.set(exitedProcessObservation("instance-a", 0))
			require.NoError(t, restarted.handleWorkflowProcessStatusEvent(ctx,
				processStatusBusEvent(wait.SessionID, wait.CandidateRef, "instance-a")))
			stored, err = fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
			require.NoError(t, err)
			require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
			require.Equal(t, "process:exited:0", stored.ResultRef)
			require.Equal(t, 2, stored.Evaluations)
			require.LessOrEqual(t, fakeProcessGets(observer), stored.EvaluationBudget())
			require.Len(t, processWaitQueueEntries(t, fixture, wait), 1)
		})
	}
}

func testWorkflowProcessHintStableIdentityAndFreshFallback(t *testing.T) {
	t.Run("stable_event_id_distinguishes_genuine_change", func(t *testing.T) {
		ctx := context.Background()
		observer := &fakeWorkflowProcessObserver{}
		observer.set(runningProcessObservation())
		fixture, wait, service := seedProcessBurstWait(t, observer)
		for i := 0; i < 32; i++ {
			event := processStatusBusEvent(wait.SessionID, wait.CandidateRef, "instance-a")
			event.ID = "process-hint-stable-1"
			require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx, event))
		}
		stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, 1, fakeProcessGets(observer))
		require.Equal(t, 1, stored.Evaluations)
		require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
		require.Empty(t, processWaitQueueEntries(t, fixture, wait))

		observer.set(exitedProcessObservation("instance-a", 0))
		genuine := processStatusBusEvent(wait.SessionID, wait.CandidateRef, "instance-a")
		genuine.ID = "process-hint-stable-2"
		genuine.Timestamp = time.Now().UTC()
		require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx, genuine))
		stored, err = fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
		require.Equal(t, "process:exited:0", stored.ResultRef)
		require.Equal(t, 2, stored.Evaluations)
		require.LessOrEqual(t, fakeProcessGets(observer), stored.EvaluationBudget())
		require.Len(t, processWaitQueueEntries(t, fixture, wait), 1)
	})

	t.Run("unversioned_fresh_objects_use_bounded_fallback_then_recovery", func(t *testing.T) {
		ctx := context.Background()
		observer := &fakeWorkflowProcessObserver{}
		observer.set(runningProcessObservation())
		fixture, wait, service := seedProcessBurstWait(t, observer)
		for i := 0; i < 32; i++ {
			require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx,
				processStatusBusEvent(wait.SessionID, wait.CandidateRef, "instance-a")))
		}
		stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		budget := stored.EvaluationBudget()
		require.Equal(t, budget-1, fakeProcessGets(observer), "fresh unversioned fallback must not consume the whole budget")
		require.Equal(t, 1, stored.Evaluations)
		require.Equal(t, budget-1, stored.HintAttempts)
		require.Contains(t, stored.HintKey, "process:id:")
		require.NotContains(t, stored.HintKey, "0x")
		require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
		require.Empty(t, processWaitQueueEntries(t, fixture, wait))
		require.False(t, stored.NextAttemptAt.After(time.Now().UTC()), "fallback exhaustion preserves a pending refresh")

		observer.set(exitedProcessObservation("instance-a", 0))
		service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
		stored, err = fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
		require.Equal(t, "process:exited:0", stored.ResultRef)
		require.LessOrEqual(t, fakeProcessGets(observer), budget)
		require.Len(t, processWaitQueueEntries(t, fixture, wait), 1)
	})
}

type countingVerificationRepository struct {
	*sqliterepo.Repository
	mu    sync.Mutex
	calls int
	err   error
}

func (r *countingVerificationRepository) GetTaskCompletionGate(
	ctx context.Context,
	taskID string,
) (*models.TaskCompletionGateSnapshot, error) {
	r.mu.Lock()
	r.calls++
	err := r.err
	r.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return r.Repository.GetTaskCompletionGate(ctx, taskID)
}

func (r *countingVerificationRepository) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

func (r *countingVerificationRepository) setError(err error) {
	r.mu.Lock()
	r.err = err
	r.mu.Unlock()
}

func seedVerificationBurstWait(
	t *testing.T,
) (*verificationWaitFixture, *countingVerificationRepository) {
	t.Helper()
	ctx := context.Background()
	state := seedWorkflowVerificationWait(t)
	now := time.Now().UTC()
	_, err := state.fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET deadline = ? WHERE wait_id = ?`,
		now.Add(2*time.Minute), state.wait.WaitID)
	require.NoError(t, err)
	registration, acquired, exhausted, err := state.fixture.repo.ClaimWorkflowWaitRegistrationEvaluation(ctx,
		state.wait.WaitID, now)
	require.NoError(t, err)
	require.True(t, acquired)
	require.False(t, exhausted)
	require.NoError(t, state.fixture.repo.ReleaseWorkflowWaitEvaluation(ctx, registration.WaitID, registration.Version))
	counter := &countingVerificationRepository{Repository: state.fixture.repo}
	state.service.repo = counter
	return state, counter
}

func testWorkflowVerificationHintBurstContinuous(t *testing.T) {
	for _, transient := range []bool{false, true} {
		t.Run(map[bool]string{true: "transient", false: "healthy"}[transient], func(t *testing.T) {
			ctx := context.Background()
			state, counter := seedVerificationBurstWait(t)
			if transient {
				counter.setError(errors.New("temporary verification read failure"))
			}
			hint := &bus.Event{Data: map[string]string{"task_id": state.task.ID}}
			for i := 0; i < 32; i++ {
				require.NoError(t, state.service.handleWorkflowVerificationUpdated(ctx, hint))
			}
			stored, err := state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
			require.NoError(t, err)
			budget := stored.EvaluationBudget()
			require.LessOrEqual(t, counter.count(), budget)
			require.Equal(t, 1, stored.Evaluations)
			require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
			require.Empty(t, workflowVerificationQueueEntries(t, state.fixture, state.session.ID))
			require.False(t, stored.NextAttemptAt.After(time.Now().UTC()), "coalesced verification hints preserve a pending refresh")

			counter.setError(nil)
			state.verifyCriterion(t, "artifact-rev-1")
			state.service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, state.service))
			stored, err = state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
			require.NoError(t, err)
			require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
			require.Equal(t, models.WorkflowVerificationResultRef(state.criterion.ID), stored.ResultRef)
			require.Equal(t, 2, stored.Evaluations)
			require.LessOrEqual(t, counter.count(), budget+1)
			entries := workflowVerificationQueueEntries(t, state.fixture, state.session.ID)
			require.Len(t, entries, 1)
			require.Contains(t, entries[0], "submitted verification evidence")
		})
	}
}

func testWorkflowVerificationHintReplayWithRegistration(t *testing.T) {
	ctx := context.Background()
	state, counter := seedVerificationBurstWait(t)
	hint := &bus.Event{Data: map[string]string{"task_id": state.task.ID}}
	for i := 0; i < 2; i++ {
		require.NoError(t, state.service.handleWorkflowVerificationUpdated(ctx, hint))
	}
	stored, err := state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
	require.NoError(t, err)
	require.LessOrEqual(t, counter.count(), stored.EvaluationBudget())
	require.Equal(t, 1, stored.Evaluations)
	require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
	require.Empty(t, workflowVerificationQueueEntries(t, state.fixture, state.session.ID))

	state.verifyCriterion(t, "artifact-rev-1")
	require.NoError(t, state.service.handleWorkflowVerificationUpdated(ctx, hint))
	stored, err = state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
	require.Equal(t, models.WorkflowVerificationResultRef(state.criterion.ID), stored.ResultRef)
	require.Equal(t, 2, stored.Evaluations)
	require.LessOrEqual(t, counter.count(), stored.EvaluationBudget())
	entries := workflowVerificationQueueEntries(t, state.fixture, state.session.ID)
	require.Len(t, entries, 1)
	require.Contains(t, entries[0], "submitted verification evidence")
}

func testWorkflowVerificationHintBurstConcurrentAndRestarted(t *testing.T) {
	t.Run("concurrent", func(t *testing.T) {
		ctx := context.Background()
		state, counter := seedVerificationBurstWait(t)
		hint := &bus.Event{Data: map[string]string{"task_id": state.task.ID}}
		start := make(chan struct{})
		errs := make(chan error, 24)
		var workers sync.WaitGroup
		for i := 0; i < 24; i++ {
			workers.Add(1)
			go func() {
				defer workers.Done()
				<-start
				errs <- state.service.handleWorkflowVerificationUpdated(ctx, hint)
			}()
		}
		close(start)
		workers.Wait()
		close(errs)
		for err := range errs {
			require.NoError(t, err)
		}
		stored, err := state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
		require.NoError(t, err)
		require.LessOrEqual(t, counter.count(), stored.EvaluationBudget())
		require.Equal(t, 1, stored.Evaluations)
		require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
		require.Empty(t, workflowVerificationQueueEntries(t, state.fixture, state.session.ID))

		state.verifyCriterion(t, "artifact-rev-1")
		state.service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, state.service))
		stored, err = state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
		require.Equal(t, models.WorkflowVerificationResultRef(state.criterion.ID), stored.ResultRef)
		require.Len(t, workflowVerificationQueueEntries(t, state.fixture, state.session.ID), 1)
	})

	t.Run("restarted_transient", func(t *testing.T) {
		ctx := context.Background()
		state, counter := seedVerificationBurstWait(t)
		counter.setError(errors.New("temporary verification read failure"))
		hint := &bus.Event{Data: map[string]string{"task_id": state.task.ID}}
		for i := 0; i < 16; i++ {
			require.NoError(t, state.service.handleWorkflowVerificationUpdated(ctx, hint))
		}
		restarted := &Service{repo: counter, messageQueue: state.service.messageQueue, logger: testLogger()}
		for i := 0; i < 16; i++ {
			require.NoError(t, restarted.handleWorkflowVerificationUpdated(ctx, hint))
		}
		stored, err := state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
		require.NoError(t, err)
		budget := stored.EvaluationBudget()
		require.LessOrEqual(t, counter.count(), budget)
		require.Equal(t, 1, stored.Evaluations)
		require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
		require.Empty(t, workflowVerificationQueueEntries(t, state.fixture, state.session.ID))

		counter.setError(nil)
		state.verifyCriterion(t, "artifact-rev-1")
		restarted.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, restarted))
		stored, err = state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
		require.Equal(t, models.WorkflowVerificationResultRef(state.criterion.ID), stored.ResultRef)
		require.Len(t, workflowVerificationQueueEntries(t, state.fixture, state.session.ID), 1)
	})
}

func testWorkflowProcessChargedPendingRecovery(t *testing.T) {
	t.Run("after_actual_startup_replay_and_no_new_hint", func(t *testing.T) {
		for _, replay := range []bool{false, true} {
			t.Run(map[bool]string{true: "replayed_stable_hint", false: "no_new_hint"}[replay], func(t *testing.T) {
				ctx := context.Background()
				observer := &fakeWorkflowProcessObserver{}
				observer.set(runningProcessObservation())
				fixture, wait, service := seedProcessBurstWait(t, observer)
				store := mustWorkflowWaitStore(t, service)
				service.runWorkflowWaitStartupRecovery(ctx, store)
				require.Equal(t, 1, fakeProcessGets(observer), "actual startup performs one restart read")

				observer.err = errors.New("temporary observer unavailable")
				hint := processStatusBusEvent(wait.SessionID, wait.CandidateRef, "instance-a")
				hint.ID = "exit-stable-42"
				for i := 0; i < 32; i++ {
					require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx, hint))
				}
				stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
				require.NoError(t, err)
				budget := stored.EvaluationBudget()
				require.Equal(t, 2, fakeProcessGets(observer))
				require.Equal(t, 1, stored.Evaluations)
				require.Equal(t, 1, stored.RestartEvaluations)
				require.True(t, stored.PendingTerminalRefresh)
				require.False(t, stored.NextAttemptAt.After(time.Now().UTC()))
				require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)

				observer.err = nil
				observer.set(exitedProcessObservation("instance-a", 0))
				if replay {
					require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx, hint))
					require.Equal(t, 2, fakeProcessGets(observer), "same stable hint must coalesce after recovery")
				}
				service.runWorkflowWaitRecovery(ctx, store)
				service.runWorkflowWaitRecovery(ctx, store)
				stored, err = fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
				require.NoError(t, err)
				require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
				require.Equal(t, "process:exited:0", stored.ResultRef)
				require.Equal(t, 2, stored.Evaluations)
				require.Equal(t, 1, stored.RestartEvaluations)
				require.False(t, stored.PendingTerminalRefresh)
				require.LessOrEqual(t, fakeProcessGets(observer), budget)
				require.Len(t, processWaitQueueEntries(t, fixture, wait), 1)
				got, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
				require.NoError(t, err)
				service.reconcileDueWorkflowWaitsAt(ctx, store, got.Deadline.Add(time.Second))
				require.Len(t, processWaitQueueEntries(t, fixture, wait), 1, "settled wait must not also wake as timeout")
			})
		}
	})

	t.Run("registration_plus_running_probe", func(t *testing.T) {
		ctx := context.Background()
		observer := &fakeWorkflowProcessObserver{}
		observer.set(runningProcessObservation())
		fixture, wait, service := seedProcessBurstWait(t, observer)
		store := mustWorkflowWaitStore(t, service)
		require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx,
			processStatusHintEvent(wait.SessionID, wait.CandidateRef, "instance-a", "running")))
		require.Equal(t, 1, fakeProcessGets(observer))
		stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, 2, stored.Evaluations, "registration and running probe consume the nonterminal budget")

		observer.err = errors.New("temporary observer unavailable")
		hint := processStatusBusEvent(wait.SessionID, wait.CandidateRef, "instance-a")
		hint.ID = "exit-probe-42"
		for i := 0; i < 32; i++ {
			require.NoError(t, service.handleWorkflowProcessStatusEvent(ctx, hint))
		}
		stored, err = fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		budget := stored.EvaluationBudget()
		require.Equal(t, 2, fakeProcessGets(observer))
		require.True(t, stored.PendingTerminalRefresh)

		observer.err = nil
		observer.set(exitedProcessObservation("instance-a", 0))
		service.runWorkflowWaitRecovery(ctx, store)
		stored, err = fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
		require.Equal(t, "process:exited:0", stored.ResultRef)
		require.Equal(t, 3, stored.Evaluations)
		require.Zero(t, stored.RestartEvaluations)
		require.False(t, stored.PendingTerminalRefresh)
		require.LessOrEqual(t, fakeProcessGets(observer), budget)
		require.Len(t, processWaitQueueEntries(t, fixture, wait), 1)
	})

	t.Run("ordinary_fallback_does_not_spend_reserved_capacity", func(t *testing.T) {
		ctx := context.Background()
		observer := &fakeWorkflowProcessObserver{}
		observer.set(runningProcessObservation())
		fixture, wait, service := seedProcessBurstWait(t, observer)
		store := mustWorkflowWaitStore(t, service)
		service.runWorkflowWaitStartupRecovery(ctx, store)
		_, err := fixture.repo.DB().ExecContext(ctx,
			`UPDATE workflow_waits SET next_attempt_at = ? WHERE wait_id = ?`,
			time.Now().UTC().Add(-time.Second), wait.WaitID)
		require.NoError(t, err)
		observer.set(exitedProcessObservation("instance-a", 0))
		service.runWorkflowWaitRecovery(ctx, store)
		stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
		require.Equal(t, 1, fakeProcessGets(observer), "ordinary fallback must not use the reserved terminal read")
		require.Equal(t, 1, stored.Evaluations)
		require.Equal(t, 1, stored.RestartEvaluations)

		marked, err := store.MarkWorkflowWaitEventPending(ctx, wait.WaitID, time.Now().UTC())
		require.NoError(t, err)
		require.True(t, marked)
		service.runWorkflowWaitRecovery(ctx, store)
		stored, err = fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
		require.Equal(t, "process:exited:0", stored.ResultRef)
		require.Equal(t, 2, stored.Evaluations)
		require.Equal(t, 1, stored.RestartEvaluations)
		require.LessOrEqual(t, fakeProcessGets(observer), stored.EvaluationBudget())
		require.Len(t, processWaitQueueEntries(t, fixture, wait), 1)
	})
}

func testWorkflowVerificationChargedPendingRecovery(t *testing.T) {
	for _, replay := range []bool{false, true} {
		t.Run(map[bool]string{true: "replayed_stable_hint", false: "no_new_hint"}[replay], func(t *testing.T) {
			ctx := context.Background()
			state, counter := seedVerificationBurstWait(t)
			store := mustWorkflowWaitStore(t, state.service)
			state.service.runWorkflowWaitStartupRecovery(ctx, store)
			require.Equal(t, 1, counter.count(), "actual startup performs one verification restart read")
			state.verifyCriterion(t, "artifact-rev-1")

			counter.setError(errors.New("temporary verification read failure"))
			event := &bus.Event{
				ID: "v42",
				Data: map[string]string{
					"task_id":           state.task.ID,
					"criterion_cursors": `{"criterion-external":"new-cursor"}`,
				},
			}
			require.NoError(t, state.service.handleWorkflowVerificationUpdated(ctx, event))
			require.Equal(t, 2, counter.count())
			stored, err := state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
			require.NoError(t, err)
			budget := stored.EvaluationBudget()
			require.Equal(t, 1, stored.Evaluations)
			require.Equal(t, 1, stored.RestartEvaluations)
			require.True(t, stored.PendingTerminalRefresh)
			require.False(t, stored.NextAttemptAt.After(time.Now().UTC()))
			require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)

			counter.setError(nil)
			if replay {
				require.NoError(t, state.service.handleWorkflowVerificationUpdated(ctx, event))
				require.Equal(t, 2, counter.count(), "same stable verification hint must coalesce after recovery")
			}
			state.service.runWorkflowWaitRecovery(ctx, store)
			state.service.runWorkflowWaitRecovery(ctx, store)
			stored, err = state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
			require.NoError(t, err)
			require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
			require.Equal(t, models.WorkflowVerificationResultRef(state.criterion.ID), stored.ResultRef)
			require.Equal(t, 2, stored.Evaluations)
			require.Equal(t, 1, stored.RestartEvaluations)
			require.False(t, stored.PendingTerminalRefresh)
			require.LessOrEqual(t, counter.count(), budget)
			require.Len(t, workflowVerificationQueueEntries(t, state.fixture, state.session.ID), 1)
			got, err := state.fixture.repo.GetWorkflowWait(ctx, state.task.ID, state.wait.WaitID)
			require.NoError(t, err)
			state.service.reconcileDueWorkflowWaitsAt(ctx, store, got.Deadline.Add(time.Second))
			require.Len(t, workflowVerificationQueueEntries(t, state.fixture, state.session.ID), 1,
				"settled verification wait must not also wake as timeout")
		})
	}
}
