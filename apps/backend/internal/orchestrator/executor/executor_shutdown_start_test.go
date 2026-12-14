package executor

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

type interruptedStartupStop struct {
	executionID string
	reason      string
	force       bool
}

type interruptedStartupRecorder struct {
	mu           sync.Mutex
	stops        []interruptedStartupStop
	transitions  int
	startFails   int
	processFails int
	claims       int
	claimResult  bool
}

func (r *interruptedStartupRecorder) recordStop(_ context.Context, executionID, reason string, force bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stops = append(r.stops, interruptedStartupStop{executionID: executionID, reason: reason, force: force})
	return nil
}

func (r *interruptedStartupRecorder) recordClaim(string, string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.claims++
	return r.claimResult
}

func (r *interruptedStartupRecorder) snapshotStops() []interruptedStartupStop {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]interruptedStartupStop(nil), r.stops...)
}

func (r *interruptedStartupRecorder) snapshotClaims() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.claims
}

func TestInterruptedStartupProjection(t *testing.T) {
	t.Run("shutdown cancellation leaves the session resumable and cleans the captured execution", func(t *testing.T) {
		repo := newInterruptedStartupRepository("exec-interrupted", "attempt-old", models.TaskSessionStateStarting)
		recorder := &interruptedStartupRecorder{}
		manager := &mockAgentManager{
			startAgentProcessFunc: func(context.Context, string) error {
				return fmt.Errorf("agentctl not ready: %w", errors.Join(
					lifecycle.ErrAgentStartupInterruptedByShutdown, context.Canceled,
				))
			},
			getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
				return "exec-interrupted", nil
			},
			stopAgentWithReasonFunc: recorder.recordStop,
		}
		exec := newTestExecutor(t, manager, repo)
		recorder.claimResult = true
		exec.SetOnExecutionCleanupClaim(recorder.recordClaim)
		exec.SetOnAgentStartFailed(func(context.Context, string, string, string, error, bool) bool {
			recorder.startFails++
			return false
		})
		exec.SetOnAgentProcessStartFailed(func(context.Context, string, string, string, error) {
			recorder.processFails++
		})
		exec.SetOnBootstrapFailureTransition(failingBootstrapTransition(recorder, repo))

		result := exec.runAgentProcessAsyncWithObservation(
			context.Background(), "task-interrupted", "session-interrupted", "exec-interrupted",
			"", func(context.Context) { t.Error("success callback ran for an interrupted startup") },
			true, false, "attempt-old",
		)
		startErr := <-result

		require.ErrorIs(t, startErr, context.Canceled)
		require.ErrorIs(t, startErr, lifecycle.ErrAgentStartupInterruptedByShutdown)
		require.Zero(t, recorder.startFails, "interrupted startup must not run recovery callbacks")
		require.Zero(t, recorder.processFails, "interrupted startup must not run failure callbacks")
		require.Zero(t, recorder.transitions, "interrupted startup must not project a failure")
		stops := recorder.snapshotStops()
		require.Len(t, stops, 1)
		require.Equal(t, 1, recorder.snapshotClaims())
		require.Equal(t, "exec-interrupted", stops[0].executionID)
		require.Equal(t, lifecycle.StopReasonAgentBootstrapFailed, stops[0].reason)
		require.True(t, stops[0].force)
		session, err := repo.GetTaskSession(context.Background(), "session-interrupted")
		require.NoError(t, err)
		require.Equal(t, models.TaskSessionStateStarting, session.State)
		_, found := models.LoadLastAgentError(session.Metadata)
		require.False(t, found, "interrupted startup must not add an agent error")
	})

	t.Run("real startup fault keeps failure projection and cleanup", func(t *testing.T) {
		repo := newInterruptedStartupRepository("exec-fault", "attempt-fault", models.TaskSessionStateStarting)
		recorder := &interruptedStartupRecorder{}
		manager := &mockAgentManager{
			startAgentProcessFunc: func(context.Context, string) error {
				return errors.New("agent command failed to launch")
			},
			getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
				return "exec-fault", nil
			},
			stopAgentWithReasonFunc: recorder.recordStop,
		}
		exec := newTestExecutor(t, manager, repo)
		exec.SetOnAgentStartFailed(func(context.Context, string, string, string, error, bool) bool {
			recorder.startFails++
			return false
		})
		exec.SetOnAgentProcessStartFailed(func(context.Context, string, string, string, error) {
			recorder.processFails++
		})
		exec.SetOnBootstrapFailureTransition(failingBootstrapTransition(recorder, repo))

		startErr := <-exec.runAgentProcessAsyncWithObservation(
			context.Background(), "task-interrupted", "session-interrupted", "exec-fault",
			"", func(context.Context) { t.Error("success callback ran for a startup fault") },
			true, false, "attempt-fault",
		)

		require.Error(t, startErr)
		require.NotErrorIs(t, startErr, lifecycle.ErrAgentStartupInterruptedByShutdown)
		require.Equal(t, 1, recorder.startFails)
		require.Equal(t, 1, recorder.processFails)
		require.Equal(t, 1, recorder.transitions)
		stops := recorder.snapshotStops()
		require.Len(t, stops, 1)
		require.Equal(t, "exec-fault", stops[0].executionID)
		session, err := repo.GetTaskSession(context.Background(), "session-interrupted")
		require.NoError(t, err)
		require.Equal(t, models.TaskSessionStateFailed, session.State)
		_, found := models.LoadLastAgentError(session.Metadata)
		require.True(t, found)
	})

	t.Run("same execution id with a new start attempt receives no cleanup", func(t *testing.T) {
		repo := newInterruptedStartupRepository("exec-shared", "attempt-new", models.TaskSessionStateStarting)
		recorder := &interruptedStartupRecorder{}
		manager := &mockAgentManager{
			startAgentProcessFunc: func(context.Context, string) error {
				return errors.Join(lifecycle.ErrAgentStartupInterruptedByShutdown, context.Canceled)
			},
			getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
				return "exec-shared", nil
			},
			stopAgentWithReasonFunc: recorder.recordStop,
		}
		exec := newTestExecutor(t, manager, repo)

		startErr := <-exec.runAgentProcessAsyncWithObservation(
			context.Background(), "task-interrupted", "session-interrupted", "exec-shared",
			"", func(context.Context) {}, true, false, "attempt-old",
		)

		require.ErrorIs(t, startErr, lifecycle.ErrAgentStartupInterruptedByShutdown)
		require.Empty(t, recorder.snapshotStops(),
			"a different attempt reusing the execution ID grants no cleanup authority")
		require.Zero(t, recorder.snapshotClaims(),
			"a different attempt must not claim cleanup")
		session, err := repo.GetTaskSession(context.Background(), "session-interrupted")
		require.NoError(t, err)
		require.Equal(t, models.TaskSessionStateStarting, session.State)
		_, found := models.LoadLastAgentError(session.Metadata)
		require.False(t, found)
	})

	t.Run("cancelled startup from a live manager keeps the ordinary failure policy", func(t *testing.T) {
		repo := newInterruptedStartupRepository("exec-cancelled", "attempt-cancelled", models.TaskSessionStateStarting)
		recorder := &interruptedStartupRecorder{}
		manager := &mockAgentManager{
			startAgentProcessFunc: func(context.Context, string) error {
				return context.Canceled
			},
			getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
				return "exec-cancelled", nil
			},
			stopAgentWithReasonFunc: recorder.recordStop,
		}
		exec := newTestExecutor(t, manager, repo)
		exec.SetOnAgentStartFailed(func(context.Context, string, string, string, error, bool) bool {
			recorder.startFails++
			return false
		})
		exec.SetOnBootstrapFailureTransition(failingBootstrapTransition(recorder, repo))

		startErr := <-exec.runAgentProcessAsyncWithObservation(
			context.Background(), "task-interrupted", "session-interrupted", "exec-cancelled",
			"", func(context.Context) {}, true, false, "attempt-cancelled",
		)

		require.ErrorIs(t, startErr, context.Canceled)
		require.NotErrorIs(t, startErr, lifecycle.ErrAgentStartupInterruptedByShutdown)
		require.Equal(t, 1, recorder.startFails)
		require.Equal(t, 1, recorder.transitions)
		session, err := repo.GetTaskSession(context.Background(), "session-interrupted")
		require.NoError(t, err)
		require.Equal(t, models.TaskSessionStateFailed, session.State,
			"without shutdown evidence cancellation keeps its failure handling")
	})

	for _, state := range []models.TaskSessionState{
		models.TaskSessionStateFailed,
		models.TaskSessionStateCompleted,
		models.TaskSessionStateCancelled,
	} {
		t.Run(fmt.Sprintf("terminal %s with a different start attempt is not claimed or stopped", state), func(t *testing.T) {
			repo := newInterruptedStartupRepository("exec-shared", "attempt-new", state)
			recorder := &interruptedStartupRecorder{claimResult: true}
			manager := &mockAgentManager{
				startAgentProcessFunc: func(context.Context, string) error {
					return errors.Join(lifecycle.ErrAgentStartupInterruptedByShutdown, context.Canceled)
				},
				getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
					return "exec-shared", nil
				},
				stopAgentWithReasonFunc: recorder.recordStop,
			}
			exec := newTestExecutor(t, manager, repo)
			exec.SetOnExecutionCleanupClaim(recorder.recordClaim)

			startErr := <-exec.runAgentProcessAsyncWithObservation(
				context.Background(), "task-interrupted", "session-interrupted", "exec-shared",
				"", func(context.Context) {}, true, false, "attempt-old",
			)

			require.ErrorIs(t, startErr, lifecycle.ErrAgentStartupInterruptedByShutdown)
			require.Zero(t, recorder.snapshotClaims(),
				"a different attempt reusing the execution ID must not claim cleanup")
			require.Empty(t, recorder.snapshotStops(),
				"a different attempt reusing the execution ID must not stop the successor")
			session, err := repo.GetTaskSession(context.Background(), "session-interrupted")
			require.NoError(t, err)
			require.Equal(t, state, session.State)
		})
	}

	t.Run("held cleanup claim blocks the forced stop", func(t *testing.T) {
		repo := newInterruptedStartupRepository("exec-claimed", "attempt-claimed", models.TaskSessionStateStarting)
		recorder := &interruptedStartupRecorder{}
		manager := &mockAgentManager{
			startAgentProcessFunc: func(context.Context, string) error {
				return errors.Join(lifecycle.ErrAgentStartupInterruptedByShutdown, context.Canceled)
			},
			getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
				return "exec-claimed", nil
			},
			stopAgentWithReasonFunc: recorder.recordStop,
		}
		exec := newTestExecutor(t, manager, repo)
		exec.SetOnExecutionCleanupClaim(recorder.recordClaim)

		startErr := <-exec.runAgentProcessAsyncWithObservation(
			context.Background(), "task-interrupted", "session-interrupted", "exec-claimed",
			"", func(context.Context) {}, true, false, "attempt-claimed",
		)

		require.ErrorIs(t, startErr, lifecycle.ErrAgentStartupInterruptedByShutdown)
		require.Equal(t, 1, recorder.snapshotClaims(), "cleanup must consult the exact-execution claim")
		require.Empty(t, recorder.snapshotStops(),
			"a cleanup claim held by another owner blocks the forced bootstrap stop")
		session, err := repo.GetTaskSession(context.Background(), "session-interrupted")
		require.NoError(t, err)
		require.Equal(t, models.TaskSessionStateStarting, session.State)
	})

	t.Run("ambiguous ownership grants no cleanup", func(t *testing.T) {
		repo := newInterruptedStartupRepository("exec-ambiguous", "attempt-ambiguous", models.TaskSessionStateStarting)
		repo.getTaskSessionFunc = func(context.Context, string) (*models.TaskSession, error) {
			return nil, errors.New("session read unavailable")
		}
		recorder := &interruptedStartupRecorder{claimResult: true}
		manager := &mockAgentManager{
			startAgentProcessFunc: func(context.Context, string) error {
				return errors.Join(lifecycle.ErrAgentStartupInterruptedByShutdown, context.Canceled)
			},
			getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
				return "exec-ambiguous", nil
			},
			stopAgentWithReasonFunc: recorder.recordStop,
		}
		exec := newTestExecutor(t, manager, repo)
		exec.SetOnExecutionCleanupClaim(recorder.recordClaim)

		startErr := <-exec.runAgentProcessAsyncWithObservation(
			context.Background(), "task-interrupted", "session-interrupted", "exec-ambiguous",
			"", func(context.Context) {}, true, false, "attempt-ambiguous",
		)

		require.ErrorIs(t, startErr, lifecycle.ErrAgentStartupInterruptedByShutdown)
		require.Zero(t, recorder.snapshotClaims(),
			"an ambiguous ownership read must not claim cleanup")
		require.Empty(t, recorder.snapshotStops(),
			"an ambiguous ownership read must not stop the captured execution")
	})
}

func newInterruptedStartupRepository(
	executionID, attemptID string,
	state models.TaskSessionState,
) *mockRepository {
	repo := newMockRepository()
	repo.sessions["session-interrupted"] = &models.TaskSession{
		ID: "session-interrupted", TaskID: "task-interrupted", State: state,
		AgentExecutionID: executionID,
		Metadata:         map[string]interface{}{models.SessionMetaKeyAgentStartAttemptID: attemptID},
	}
	return repo
}

func failingBootstrapTransition(
	recorder *interruptedStartupRecorder,
	repo *mockRepository,
) BootstrapFailureTransitionFunc {
	return func(
		_ context.Context,
		_ string, sessionID, executionID string,
		expectedState models.TaskSessionState,
		_ string,
		_ string,
		errorValue models.LastAgentError,
	) (bool, models.TaskSessionState, error) {
		recorder.mu.Lock()
		recorder.transitions++
		recorder.mu.Unlock()
		repo.mu.Lock()
		defer repo.mu.Unlock()
		session := repo.sessions[sessionID]
		if session == nil || session.State != expectedState {
			return false, expectedState, nil
		}
		if session.Metadata == nil {
			session.Metadata = make(map[string]interface{})
		}
		session.Metadata[models.SessionMetaKeyLastAgentError] = errorValue
		session.AgentExecutionID = executionID
		session.State = models.TaskSessionStateFailed
		return true, models.TaskSessionStateFailed, nil
	}
}
