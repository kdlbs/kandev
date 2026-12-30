package orchestrator

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

const (
	roundTestTask    = "round-task"
	roundTestSession = "round-session"
	roundTestNative  = "round-native"
)

// gatedStartupClock holds every backoff until the test releases it.
type gatedStartupClock struct {
	waiting chan struct{}
	release chan struct{}
}

func (gatedStartupClock) Now() time.Time { return time.Now() }
func (c gatedStartupClock) WaitUntil(ctx context.Context, _ time.Time) bool {
	select {
	case c.waiting <- struct{}{}:
	default:
	}
	select {
	case <-ctx.Done():
		return false
	case <-c.release:
		return ctx.Err() == nil
	}
}

type startupRoundFixture struct {
	service  *Service
	repo     *sqliterepo.Repository
	manager  *mockAgentManager
	clock    gatedStartupClock
	launches atomic.Int32
	native   chan string
}

type startupProbeManager struct{ *mockAgentManager }

func (m startupProbeManager) ProbeAgentRunningForSession(ctx context.Context, id string) (bool, error) {
	return m.IsAgentRunningForSession(ctx, id), nil
}

// newStartupRoundFixture runs rounds through the real executor. The first
// failures launches expire, later ones reach readiness.
func newStartupRoundFixture(t *testing.T, failures int32) *startupRoundFixture {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, roundTestTask, roundTestSession, models.TaskSessionStateWaitingForInput)
	session, err := repo.GetTaskSession(ctx, roundTestSession)
	require.NoError(t, err)
	session.AgentProfileID = "profile1"
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	seedExecutorRunning(t, repo, roundTestSession, roundTestTask, "round-old-execution")
	running, err := repo.GetExecutorRunningBySessionID(ctx, roundTestSession)
	require.NoError(t, err)
	running.ResumeToken, running.Resumable = roundTestNative, true
	require.NoError(t, repo.UpsertExecutorRunning(ctx, running))
	require.NoError(t, repo.CreateHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
		SessionID: roundTestSession, IncarnationID: session.QueueIncarnationID,
		Generation: 1, NativeSessionID: roundTestNative, CreationReason: "test",
	}))

	f := &startupRoundFixture{
		repo: repo, native: make(chan string, 8),
		clock: gatedStartupClock{waiting: make(chan struct{}, 8), release: make(chan struct{}, 8)},
	}
	f.manager = &mockAgentManager{
		repoForExecutionLookup: repo,
		isAgentReadyFn:         func(context.Context, string) bool { return f.launches.Load() > failures },
		launchAgentFunc: func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			f.native <- req.ACPSessionID
			if f.launches.Add(1) <= failures {
				return nil, context.DeadlineExceeded
			}
			return &executor.LaunchAgentResponse{AgentExecutionID: "round-restored-execution"}, nil
		},
		startAgentProcessFunc: func(context.Context, string) error {
			current, err := repo.GetTaskSession(context.Background(), roundTestSession)
			if err != nil {
				return err
			}
			current.State, current.UpdatedAt = models.TaskSessionStateWaitingForInput, time.Now().UTC()
			return repo.UpdateTaskSession(context.Background(), current)
		},
	}
	tasks := newMockTaskRepo()
	tasks.tasks[roundTestTask] = &v1.Task{ID: roundTestTask, State: v1.TaskStateInProgress}
	f.service = createTestServiceWithAgent(repo, newMockStepGetter(), tasks, f.manager)
	f.service.executor = withTestCapabilities(executor.NewExecutor(startupProbeManager{f.manager}, repo, testLogger(), executor.ExecutorConfig{}))
	f.service.config.RetryClock = f.clock
	t.Cleanup(f.service.stopTransientLaunchRetries)
	return f
}

func (f *startupRoundFixture) open(t *testing.T, intent string) *LaunchSessionResponse {
	t.Helper()
	response, err := f.service.LaunchSession(context.Background(), &LaunchSessionRequest{
		TaskID: roundTestTask, SessionID: roundTestSession, Intent: IntentResume,
		ActivationSource: LaunchActivationSourceSessionOpen, StartupOpenIntent: intent,
	})
	require.NoError(t, err)
	return response
}

func (f *startupRoundFixture) awaitBackoff(t *testing.T) *startupRecoveryRound {
	t.Helper()
	select {
	case <-f.clock.waiting:
	case <-time.After(10 * time.Second):
		t.Fatalf("round never reached backoff: phase %q", f.phase(t))
	}
	round := f.service.startupRound(roundTestSession)
	require.NotNil(t, round)
	return round
}

func (f *startupRoundFixture) awaitDone(t *testing.T, round *startupRecoveryRound) {
	t.Helper()
	select {
	case <-round.done:
	case <-time.After(10 * time.Second):
		t.Fatal("round did not settle")
	}
}

func (f *startupRoundFixture) session(t *testing.T) *models.TaskSession {
	t.Helper()
	session, err := f.repo.GetTaskSession(context.Background(), roundTestSession)
	require.NoError(t, err)
	return session
}

func (f *startupRoundFixture) phase(t *testing.T) string {
	t.Helper()
	marker, _ := f.session(t).Metadata[startupRecoveryMetadata].(map[string]any)
	phase, _ := marker["phase"].(string)
	return phase
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.1
// @covers AC-PLATFORM-BACKLOG-RESUME-002.4
func TestStartupRetryRelaunchesSameConversation(t *testing.T) {
	f := newStartupRoundFixture(t, 1)
	require.True(t, f.open(t, uuid.NewString()).InProgress)
	round := f.awaitBackoff(t)
	require.Equal(t, "retrying", f.phase(t))
	require.NotEqual(t, models.TaskSessionStateFailed, f.session(t).State)

	f.open(t, uuid.NewString())
	require.Same(t, round, f.service.startupRound(roundTestSession), "a second view must join the round")

	f.clock.release <- struct{}{}
	f.awaitDone(t, round)
	require.Equal(t, "restored", f.phase(t))
	require.Equal(t, models.TaskSessionStateWaitingForInput, f.session(t).State)
	require.EqualValues(t, 2, f.launches.Load())
	require.Equal(t, roundTestNative, <-f.native)
	require.Equal(t, roundTestNative, <-f.native)
	require.Empty(t, f.manager.capturedPromptCalls)
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.4
// @covers AC-PLATFORM-BACKLOG-RESUME-002.5
func TestStartupRetryHoldsOtherWork(t *testing.T) {
	ctx := context.Background()
	f := newStartupRoundFixture(t, 1)
	f.open(t, uuid.NewString())
	round := f.awaitBackoff(t)
	current := f.session(t)
	current.State = models.TaskSessionStateWaitingForInput
	require.NoError(t, f.repo.UpdateTaskSession(ctx, current))
	_, err := f.service.messageQueue.QueueMessage(ctx, roundTestSession, roundTestTask, "queued", "", messagequeue.QueuedByUser, false, nil)
	require.NoError(t, err)

	require.False(t, f.service.drainQueuedMessageForPromptableSession(ctx, roundTestSession))
	require.Equal(t, 1, f.service.messageQueue.GetStatus(ctx, roundTestSession).Count)

	_, err = f.service.PromptTask(ctx, roundTestTask, roundTestSession, "direct", "", false, nil, false)
	require.True(t, isSessionBusyError(err), "prompt during a round = %v", err)
	_, err = f.service.ResumeTaskSession(ctx, roundTestTask, roundTestSession)
	require.True(t, isSessionBusyError(err), "resume during a round = %v", err)
	require.EqualValues(t, 1, f.launches.Load(), "only the round may launch")

	f.clock.release <- struct{}{}
	f.awaitDone(t, round)
	require.Equal(t, "restored", f.phase(t))
	require.Eventually(t, func() bool {
		return f.service.messageQueue.GetStatus(ctx, roundTestSession).Count == 0
	}, 5*time.Second, 10*time.Millisecond, "queued work must continue once the session is ready")
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.5
func TestStartupRetryStop(t *testing.T) {
	stops := map[string]func(*Service) error{
		"composer cancel": func(s *Service) error { return s.CancelAgent(context.Background(), roundTestSession) },
		"stop": func(s *Service) error {
			return s.StopSession(context.Background(), roundTestSession, "stopped by user", false)
		},
		"stop and wait": func(s *Service) error {
			return s.StopSessionAndWait(context.Background(), roundTestSession, "stopped by user", false)
		},
		"task cleanup": func(s *Service) error {
			return s.CancelTaskExecutionSynchronously(context.Background(), roundTestTask, "archived", true)
		},
	}
	for name, stop := range stops {
		t.Run(name, func(t *testing.T) {
			f := newStartupRoundFixture(t, 3)
			f.open(t, uuid.NewString())
			round := f.awaitBackoff(t)
			if err := stop(f.service); err != nil {
				t.Logf("stop without a live execution: %v", err)
			}
			f.awaitDone(t, round)
			require.Equal(t, "cancelled", f.phase(t))
			require.NotContains(t, []models.TaskSessionState{
				models.TaskSessionStateFailed, models.TaskSessionStateStarting,
			}, f.session(t).State)
			require.EqualValues(t, 1, f.launches.Load())
		})
	}
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.5
func TestStartupRetrySupersededAttemptIsNotAFailure(t *testing.T) {
	for _, refusal := range []error{ErrResumeAttemptCancelled, executor.ErrTaskArchived} {
		t.Run(refusal.Error(), func(t *testing.T) {
			f := newStartupRoundFixture(t, 0)
			_, err := f.service.startRecoveryRound(context.Background(), roundTestTask, roundTestSession, "", true,
				func(context.Context) (*LaunchSessionResponse, error) { return nil, refusal })
			require.NoError(t, err)
			require.Eventually(t, func() bool { return f.service.startupRound(roundTestSession) == nil }, 5*time.Second, time.Millisecond)
			require.Equal(t, "superseded", f.phase(t))
			require.Equal(t, models.TaskSessionStateWaitingForInput, f.session(t).State)
		})
	}
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.5
// @covers AC-PLATFORM-BACKLOG-RESUME-002.7
func TestStartupRetryMarkerEndsWithOtherRecovery(t *testing.T) {
	ctx := context.Background()
	f := newStartupRoundFixture(t, 1)
	f.open(t, uuid.NewString())
	round := f.awaitBackoff(t)
	require.True(t, f.service.CancelStartupRecovery(ctx, roundTestTask, roundTestSession, round.id))
	f.awaitDone(t, round)
	require.Equal(t, "cancelled", f.phase(t))
	require.Equal(t, "suppressed", f.open(t, uuid.NewString()).ActivationDisposition, "opening a view must respect Cancel")

	_, err := f.service.ResumeTaskSession(ctx, roundTestTask, roundTestSession)
	require.NoError(t, err)
	require.Equal(t, "superseded", f.phase(t), "a ready session must not keep the cancelled row")
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.5
func TestStartupRetryYieldsToExplicitRecovery(t *testing.T) {
	ctx := context.Background()
	f := newStartupRoundFixture(t, 3)
	f.open(t, uuid.NewString())
	round := f.awaitBackoff(t)
	require.NoError(t, f.service.retireStartupRecovery(ctx, roundTestTask, roundTestSession))
	select {
	case <-round.done:
	default:
		t.Fatal("explicit recovery continued while the round was still active")
	}
	require.Equal(t, "superseded", f.phase(t))
	require.EqualValues(t, 1, f.launches.Load())
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.3
func TestStartupRetryRestartReleasesInterruptedRow(t *testing.T) {
	ctx := context.Background()
	f := newStartupRoundFixture(t, 0)
	require.NoError(t, f.repo.SetSessionMetadataKey(ctx, roundTestSession, startupRecoveryMetadata, startupRecoveryStatus{
		ID: "previous-backend", Phase: "retrying", Try: 2, Total: 3,
	}))
	status, err := f.service.GetTaskSessionStatus(ctx, roundTestTask, roundTestSession)
	require.NoError(t, err)
	require.NotNil(t, status.StartupRecoveryActive)
	require.False(t, *status.StartupRecoveryActive)
	require.Equal(t, "interrupted", f.phase(t))
	require.True(t, hasInterruptedStartupRound(f.session(t)), "boot recovery must still recognize the interruption")
	require.Zero(t, f.launches.Load())
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.2
func TestStartupRetryExhaustionRecordsOneFailure(t *testing.T) {
	f := newStartupRoundFixture(t, 3)
	f.open(t, uuid.NewString())
	round := f.awaitBackoff(t)
	f.clock.release <- struct{}{}
	f.clock.release <- struct{}{}
	f.awaitDone(t, round)
	require.Equal(t, "exhausted", f.phase(t))
	require.Equal(t, models.TaskSessionStateFailed, f.session(t).State)
	require.EqualValues(t, 3, f.launches.Load())
	lastError, ok := models.LoadLastAgentError(f.session(t).Metadata)
	require.True(t, ok)
	require.NotEmpty(t, lastError.Causes)
	require.Equal(t, models.AgentErrorCauseCodeTimeout, lastError.Causes[0].Code)
	marker, _ := f.session(t).Metadata[startupRecoveryMetadata].(map[string]any)
	require.Equal(t, models.AgentErrorCauseCodeTimeout, marker["cause"])
	require.Equal(t, true, marker["retained"])
}

type stoppingWorkspaceManager struct {
	startupProbeManager
	pending atomic.Int32
}

func (m *stoppingWorkspaceManager) CleanupStaleExecutionBySessionID(context.Context, string) error {
	if m.pending.Add(-1) >= 0 {
		return lifecycle.ErrResumeWorkspaceStopping
	}
	return nil
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.1
// @covers AC-PLATFORM-BACKLOG-RESUME-002.4
func TestStartupRetryWaitsForPreviousWorkspace(t *testing.T) {
	for _, test := range []struct {
		name         string
		pending      int32
		wantPhase    string
		wantLaunches int32
	}{
		{"stopped between tries", 1, "restored", 1},
		{"never confirmed", 3, "exhausted", 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newStartupRoundFixture(t, 0)
			current := f.session(t)
			current.State = models.TaskSessionStateFailed
			require.NoError(t, f.repo.UpdateTaskSession(context.Background(), current))
			manager := &stoppingWorkspaceManager{startupProbeManager: startupProbeManager{f.manager}}
			manager.pending.Store(test.pending)
			f.service.agentManager = manager
			f.service.executor = withTestCapabilities(executor.NewExecutor(manager, f.repo, testLogger(), executor.ExecutorConfig{}))
			f.clock.release <- struct{}{}
			f.clock.release <- struct{}{}
			f.open(t, uuid.NewString())
			round := f.service.startupRound(roundTestSession)
			if round != nil {
				f.awaitDone(t, round)
			}
			require.Equal(t, test.wantPhase, f.phase(t))
			require.Equal(t, test.wantLaunches, f.launches.Load())
			if test.wantPhase == "exhausted" {
				lastError, ok := models.LoadLastAgentError(f.session(t).Metadata)
				require.True(t, ok)
				require.Equal(t, models.AgentErrorCauseCodeRuntimeCleanupFailed, lastError.Causes[0].Code)
			}
		})
	}
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.7
func TestManualResumeReturnsPermanentStartupFailure(t *testing.T) {
	f := newStartupRoundFixture(t, 0)
	refused := errors.New("the saved branch is gone")
	f.manager.launchAgentFunc = func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		return nil, refused
	}

	_, err := f.service.RecoverSessionWithOptions(context.Background(), roundTestTask, roundTestSession,
		recoveryActionResume, RecoverSessionOptions{ManualAttempt: true})

	require.Error(t, err, "the caller needs the failure to offer the matching recovery")
}

// A settled delivery recovery is closed and does not exclude automatic retry.
func TestStartupRetryAfterSettledDeliveryRecovery(t *testing.T) {
	f := newStartupRoundFixture(t, 1)
	require.NoError(t, f.repo.SetSessionMetadataKey(context.Background(), roundTestSession,
		models.SessionMetaKeyAgentDeliveryRecovery,
		models.AgentDeliveryRecovery{
			SubmissionID: "submission-settled", Phase: models.AgentDeliveryRecoverySettled, HarnessGeneration: 1, Revision: 2,
		}))

	require.True(t, f.open(t, uuid.NewString()).InProgress)
	round := f.awaitBackoff(t)
	f.clock.release <- struct{}{}
	f.awaitDone(t, round)
	require.Equal(t, "restored", f.phase(t))
}

func TestStartupRetryCancelNeedsSessionControl(t *testing.T) {
	ctx := context.Background()
	f := newStartupRoundFixture(t, 1)
	f.open(t, uuid.NewString())
	round := f.awaitBackoff(t)
	f.service.SetSessionAccessChecker(func(context.Context, string) error { return nil })
	f.service.SetSessionControlChecker(func(context.Context, string) error { return errors.New("denied") })
	require.False(t, f.service.CancelStartupRecovery(ctx, roundTestTask, roundTestSession, round.id))
	f.service.SetSessionControlChecker(func(context.Context, string) error { return nil })
	require.True(t, f.service.CancelStartupRecovery(ctx, roundTestTask, roundTestSession, round.id))
}
