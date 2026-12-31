package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const (
	deleteAnyTaskID    = "task-delete-any-state"
	deleteAnySessionID = "session-delete-any-state"
	deleteAnyExecution = "execution-delete-any-state"
	deleteAnyDeadline  = 10 * time.Second
)

func newDeleteAnyStateService(
	t *testing.T, state models.TaskSessionState, manager *mockAgentManager,
) (*Service, *sqliterepo.Repository) {
	t.Helper()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, deleteAnyTaskID, deleteAnySessionID, state)
	if manager.stopAgentWithReasonFunc == nil {
		manager.stopAgentWithReasonFunc = func(ctx context.Context, _, _ string, _ bool) error {
			return repo.DeleteExecutorRunningBySessionID(ctx, deleteAnySessionID)
		}
	}
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, deleteAnyTaskID, v1.TaskStateInProgress)
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, manager)
	svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))
	return svc, repo
}

func deleteAnyStateAsync(svc *Service) <-chan error {
	done := make(chan error, 1)
	go func() { done <- svc.DeleteSession(context.Background(), deleteAnySessionID) }()
	return done
}

func awaitDeleteAnyState(t *testing.T, done <-chan error, what string) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(deleteAnyDeadline):
		t.Fatalf("%s did not settle", what)
		return nil
	}
}

func (m *mockAgentManager) recordedStops() []stopAgentCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]stopAgentCall(nil), m.stopAgentWithReasonArgs...)
}

func requireDeleteAnyStateRemoved(t *testing.T, repo *sqliterepo.Repository) {
	t.Helper()
	_, err := repo.GetTaskSession(context.Background(), deleteAnySessionID)
	require.ErrorIs(t, err, models.ErrTaskSessionNotFound)
}

func setSessionShutdownBudget(t *testing.T, budget time.Duration) {
	t.Helper()
	previous := sessionShutdownOperationBudget
	sessionShutdownOperationBudget = budget
	t.Cleanup(func() { sessionShutdownOperationBudget = previous })
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.7
func TestSessionDeleteAnyStateStopsWorkingAgentOnce(t *testing.T) {
	for _, state := range []models.TaskSessionState{
		models.TaskSessionStateRunning, models.TaskSessionStateStarting,
	} {
		t.Run(string(state), func(t *testing.T) {
			manager := &mockAgentManager{}
			svc, repo := newDeleteAnyStateService(t, state, manager)
			seedSessionShutdownExecution(t, repo, deleteAnyTaskID, deleteAnySessionID, deleteAnyExecution, models.ExecutorRunningStatusRunning)

			require.NoError(t, awaitDeleteAnyState(t, deleteAnyStateAsync(svc), "deletion"))
			requireDeleteAnyStateRemoved(t, repo)
			require.Equal(t, []stopAgentCall{{
				ExecutionID: deleteAnyExecution, Reason: lifecycle.StopReasonSessionRemoved, Force: true,
			}}, manager.recordedStops())
		})
	}
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.3
// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.7
func TestSessionDeleteAnyStateCancelsResume(t *testing.T) {
	for _, honorsCancel := range []bool{true, false} {
		name := "startup honors cancellation"
		if !honorsCancel {
			name = "startup ends only when its execution stops"
		}
		t.Run(name, func(t *testing.T) {
			started := make(chan struct{})
			stopped := make(chan struct{})
			manager := &mockAgentManager{
				isAgentReadyFn: func(context.Context, string) bool { return false },
				startAgentProcessFunc: func(ctx context.Context, _ string) error {
					close(started)
					if honorsCancel {
						<-ctx.Done()
						return ctx.Err()
					}
					<-stopped
					return errors.New("agent stopped during startup")
				},
			}
			svc, repo := newDeleteAnyStateService(t, models.TaskSessionStateWaitingForInput, manager)
			manager.launchAgentFunc = func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
				return &executor.LaunchAgentResponse{AgentExecutionID: deleteAnyExecution}, nil
			}
			stopOnce := make(chan struct{}, 1)
			manager.stopAgentWithReasonFunc = func(ctx context.Context, _, _ string, _ bool) error {
				select {
				case stopOnce <- struct{}{}:
					close(stopped)
				default:
				}
				if err := repo.DeleteExecutorRunningBySessionID(ctx, deleteAnySessionID); err != nil &&
					!errors.Is(err, models.ErrExecutorRunningNotFound) {
					return err
				}
				return nil
			}
			session, err := repo.GetTaskSession(context.Background(), deleteAnySessionID)
			require.NoError(t, err)
			session.AgentProfileID = "profile1"
			require.NoError(t, repo.UpdateTaskSession(context.Background(), session))
			seedExecutorRunning(t, repo, deleteAnySessionID, deleteAnyTaskID, "execution-before-resume")

			resumed := make(chan error, 1)
			go func() {
				_, resumeErr := svc.ResumeTaskSession(context.Background(), deleteAnyTaskID, deleteAnySessionID)
				resumed <- resumeErr
			}()
			select {
			case <-started:
			case err := <-resumed:
				t.Fatalf("resume settled before startup: %v", err)
			case <-time.After(deleteAnyDeadline):
				t.Fatal("resume did not reach startup")
			}

			require.NoError(t, awaitDeleteAnyState(t, deleteAnyStateAsync(svc), "deletion during resume"))
			require.Error(t, awaitDeleteAnyState(t, resumed, "cancelled resume"))
			requireDeleteAnyStateRemoved(t, repo)
			require.NotEmpty(t, manager.recordedStops())
			_, err = svc.ResumeTaskSession(context.Background(), deleteAnyTaskID, deleteAnySessionID)
			require.Error(t, err, "a deleted session must not start again")
		})
	}
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.3
// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.7
func TestSessionDeleteAnyStateWaitsForStopInProgress(t *testing.T) {
	manager := &mockAgentManager{}
	svc, repo := newDeleteAnyStateService(t, models.TaskSessionStateRunning, manager)
	seedSessionShutdownExecution(t, repo, deleteAnyTaskID, deleteAnySessionID, deleteAnyExecution, models.ExecutorRunningStatusRunning)
	stopping, release := make(chan struct{}), make(chan struct{})
	manager.stopAgentWithReasonFunc = func(ctx context.Context, _, _ string, _ bool) error {
		close(stopping)
		<-release
		return repo.DeleteExecutorRunningBySessionID(ctx, deleteAnySessionID)
	}
	stopDone := make(chan error, 1)
	go func() {
		stopDone <- svc.StopSessionAndWaitWithIdentity(context.Background(), deleteAnySessionID, "user stop", false, nil)
	}()
	<-stopping

	deleted := deleteAnyStateAsync(svc)
	require.Eventually(t, func() bool { return svc.sessionAdmissions.isDeleting(deleteAnySessionID) }, deleteAnyDeadline, time.Millisecond)
	_, err := svc.LaunchSession(context.Background(), &LaunchSessionRequest{
		TaskID: deleteAnyTaskID, SessionID: deleteAnySessionID, Intent: IntentResume,
	})
	require.ErrorIs(t, err, ErrSessionOperationBusy)
	require.ErrorIs(t, svc.DeleteSession(context.Background(), deleteAnySessionID), ErrSessionOperationBusy)
	close(release)

	require.NoError(t, awaitDeleteAnyState(t, stopDone, "stop"))
	require.NoError(t, awaitDeleteAnyState(t, deleted, "deletion"))
	requireDeleteAnyStateRemoved(t, repo)
	require.Len(t, manager.recordedStops(), 1)
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
func TestSessionDeleteAnyStateRetainsUnconfirmedSessionForRetry(t *testing.T) {
	t.Run("failed stop", func(t *testing.T) {
		manager := &mockAgentManager{}
		svc, repo := newDeleteAnyStateService(t, models.TaskSessionStateRunning, manager)
		seedSessionShutdownExecution(t, repo, deleteAnyTaskID, deleteAnySessionID, deleteAnyExecution, models.ExecutorRunningStatusRunning)
		succeed := manager.stopAgentWithReasonFunc
		manager.stopAgentWithReasonFunc = func(context.Context, string, string, bool) error {
			return errors.New("runtime unreachable")
		}
		require.ErrorIs(t, svc.DeleteSession(context.Background(), deleteAnySessionID), ErrSessionShutdownUnconfirmed)
		_, err := repo.GetTaskSession(context.Background(), deleteAnySessionID)
		require.NoError(t, err)

		manager.stopAgentWithReasonFunc = succeed
		require.NoError(t, svc.DeleteSession(context.Background(), deleteAnySessionID))
		requireDeleteAnyStateRemoved(t, repo)
	})

	t.Run("launch outlasts the budget", func(t *testing.T) {
		setSessionShutdownBudget(t, 100*time.Millisecond)
		svc, repo := newDeleteAnyStateService(t, models.TaskSessionStateStarting, &mockAgentManager{})
		releaseLaunch, err := svc.sessionAdmissions.addLaunch(deleteAnySessionID)
		require.NoError(t, err)
		require.ErrorIs(t, svc.DeleteSession(context.Background(), deleteAnySessionID), ErrSessionShutdownUnconfirmed)
		require.False(t, svc.sessionAdmissions.isDeleting(deleteAnySessionID))
		_, err = repo.GetTaskSession(context.Background(), deleteAnySessionID)
		require.NoError(t, err)

		releaseLaunch()
		require.NoError(t, svc.DeleteSession(context.Background(), deleteAnySessionID))
		requireDeleteAnyStateRemoved(t, repo)
	})
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.8
func TestSessionDeleteAnyStateRefusesReplacedIncarnationBeforeStopping(t *testing.T) {
	manager := &mockAgentManager{}
	svc, repo := newDeleteAnyStateService(t, models.TaskSessionStateRunning, manager)
	session := seedSessionShutdownExecution(t, repo, deleteAnyTaskID, deleteAnySessionID, deleteAnyExecution, models.ExecutorRunningStatusRunning)

	err := svc.DeleteSessionWithIdentity(context.Background(), deleteAnySessionID,
		testSessionShutdownIdentity("replaced-incarnation", deleteAnyExecution))
	require.ErrorIs(t, err, ErrSessionTargetChanged)
	require.Empty(t, manager.recordedStops())

	require.NoError(t, svc.DeleteSessionWithIdentity(context.Background(), deleteAnySessionID,
		testSessionShutdownIdentity(session.QueueIncarnationID, "execution-before-resume")))
	requireDeleteAnyStateRemoved(t, repo)
}
