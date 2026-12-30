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
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

type roundConflictManager struct {
	*mockAgentManager
	probeErr, stopErr                 error
	current                           string
	pending                           bool
	conditional, unconditional, binds atomic.Int32
}

func (m *roundConflictManager) ProbeAgentRunningForSession(ctx context.Context, id string) (bool, error) {
	return m.IsAgentRunningForSession(ctx, id), m.probeErr
}

func (m *roundConflictManager) CleanupStaleExecutionBySessionIDIfCurrentResult(_ context.Context, _ string, id string, _ time.Time) (bool, error) {
	m.conditional.Add(1)
	if m.pending || m.current != id {
		return false, nil
	}
	return m.stopErr == nil, m.stopErr
}

func (m *roundConflictManager) CleanupStaleExecutionBySessionID(context.Context, string) error {
	m.unconditional.Add(1)
	return m.stopErr
}

func (m *roundConflictManager) BindResumeAttempt(context.Context, string, string) error {
	m.binds.Add(1)
	return nil
}

func newRoundConflict(t *testing.T) (*startupRoundFixture, *roundConflictManager) {
	t.Helper()
	f := newStartupRoundFixture(t, 0)
	m := &roundConflictManager{mockAgentManager: f.manager, current: "round-old-execution"}
	f.service.agentManager = m
	f.service.executor = withTestCapabilities(executor.NewExecutor(m, f.repo, testLogger(), executor.ExecutorConfig{}))
	f.service.executor.SetOnSessionStateTransition(f.service.transitionTaskSessionState)
	return f, m
}

func settleConflict(t *testing.T, f *startupRoundFixture) {
	t.Helper()
	f.open(t, uuid.NewString())
	if r := f.service.startupRound(roundTestSession); r != nil {
		f.awaitDone(t, r)
	}
	require.False(t, f.service.resumeAttemptInFlight(roundTestSession))
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.2
// @covers AC-PLATFORM-BACKLOG-RESUME-002.4
func TestStartupRoundCleanupFailure(t *testing.T) {
	for _, tc := range []struct {
		name      string
		retry     bool
		configure func(*roundConflictManager)
	}{
		{"replaced", false, func(m *roundConflictManager) { m.current = "successor" }},
		{"gone", false, func(m *roundConflictManager) { m.current = "" }},
		{"pending remote recovery", false, func(m *roundConflictManager) { m.pending = true }},
		{"stop refused", false, func(m *roundConflictManager) { m.stopErr = errors.New("stop refused") }},
		{"probe failed", false, func(m *roundConflictManager) { m.probeErr = errors.New("unreachable") }},
		{"probe before second launch", true, func(m *roundConflictManager) { m.probeErr = errors.New("unreachable") }},
		{"cleanup before second launch", true, func(m *roundConflictManager) { m.stopErr = errors.New("stop failed") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, m := newRoundConflict(t)
			tc.configure(m)
			retry := tc.retry
			f.manager.isAgentRunningFn = func(context.Context, string) bool { return false }
			f.manager.launchAgentFunc = func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
				f.launches.Add(1)
				if retry {
					return nil, context.DeadlineExceeded
				}
				return nil, lifecycle.ErrAgentAlreadyRunning
			}
			f.clock.release <- struct{}{}
			f.clock.release <- struct{}{}
			settleConflict(t, f)
			require.EqualValues(t, 1, f.launches.Load())
			if retry || m.probeErr != nil {
				require.Zero(t, m.conditional.Load())
			} else {
				require.EqualValues(t, 1, m.conditional.Load())
			}
			if !retry || m.probeErr != nil {
				require.Zero(t, m.unconditional.Load())
			}
			require.Equal(t, "failed", f.phase(t))
			session := f.session(t)
			require.Equal(t, models.TaskSessionStateFailed, session.State)
			require.NotEmpty(t, session.ErrorMessage)
			last, ok := models.LoadLastAgentError(session.Metadata)
			require.True(t, ok)
			require.Equal(t, session.ErrorMessage, last.Message)
			require.Len(t, last.Causes, 1)
			require.Equal(t, models.AgentErrorCauseCodeRuntimeCleanupFailed, last.Causes[0].Code)
		})
	}
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.5
func TestStartupRoundLeaveLiveExecution(t *testing.T) {
	for _, exit := range []string{"cancel", "deadline"} {
		t.Run(exit, func(t *testing.T) {
			f, m := newRoundConflict(t)
			svc := f.service
			prior, owner := svc.resumeAttemptStore().begin(context.Background(), roundTestTask, roundTestSession)
			require.True(t, owner)
			prior.setExecutionID(m.current)
			prior.finish(svc.resumeAttemptStore())
			m.isAgentRunningFn = func(context.Context, string) bool { return true }
			m.getACPSessionIDForSessionFunc = func(string) (string, bool) { return roundTestNative, true }
			waiting := make(chan struct{}, 1)
			m.isAgentReadyFn = func(context.Context, string) bool {
				select {
				case waiting <- struct{}{}:
				default:
				}
				return false
			}
			if exit == "cancel" {
				f.open(t, uuid.NewString())
				select {
				case <-waiting:
				case <-time.After(5 * time.Second):
					t.Fatal("no readiness check")
				}
				require.True(t, svc.resumeAttemptAllowsExecution(roundTestSession, m.current, prior.identity()))
				r := svc.startupRound(roundTestSession)
				require.NotNil(t, r)
				require.True(t, svc.CancelStartupRecovery(context.Background(), roundTestTask, roundTestSession, r.id))
				f.awaitDone(t, r)
				require.Equal(t, "cancelled", f.phase(t))
			} else {
				round := &startupRecoveryRound{taskID: roundTestTask, sessionID: roundTestSession, nativeID: roundTestNative}
				round.ordinal.Add(1)
				ctx, cancel := context.WithTimeout(context.WithValue(context.Background(), startupRoundKey{}, round), time.Second)
				defer cancel()
				_, err := svc.ResumeTaskSessionWithOptions(ctx, roundTestTask, roundTestSession, executor.ResumeOptions{RequiredNativeConversationID: roundTestNative, NoInitialPrompt: true})
				require.Error(t, err)
				require.ErrorIs(t, ctx.Err(), context.DeadlineExceeded)
			}
			require.True(t, svc.resumeAttemptAllowsExecution(roundTestSession, m.current, prior.identity()))
			require.Zero(t, m.binds.Load())
			require.Zero(t, m.unconditional.Load())
			require.Empty(t, m.stopAgentWithReasonArgs)
			require.Zero(t, f.launches.Load())
		})
	}
}
