package orchestrator

import (
	"context"
	"errors"
	"net"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	backendexecutor "github.com/kandev/kandev/internal/agent/executor"
	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

type roundConflictManager struct {
	*mockAgentManager
	manager                           *lifecycle.Manager
	stopErr, bindErr                  error
	current                           string
	pending                           bool
	conditional, unconditional, binds atomic.Int32
	bound                             atomic.Value
	afterBind                         func()
}

func (m *roundConflictManager) ProbeAgentRunningForSession(ctx context.Context, id string) (bool, error) {
	if m.manager != nil {
		return m.manager.ProbeAgentRunningForSession(ctx, id)
	}
	return m.IsAgentRunningForSession(ctx, id), nil
}

func (m *roundConflictManager) CleanupStaleExecutionBySessionIDIfCurrentResult(ctx context.Context, sessionID, id string, updatedAt time.Time) (bool, error) {
	m.conditional.Add(1)
	if m.manager != nil {
		return m.manager.CleanupStaleExecutionBySessionIDIfCurrentResult(ctx, sessionID, id, updatedAt)
	}
	if m.pending || m.current != id {
		return false, nil
	}
	return m.stopErr == nil, m.stopErr
}

func (m *roundConflictManager) CleanupStaleExecutionBySessionID(context.Context, string) error {
	m.unconditional.Add(1)
	return m.stopErr
}

func (m *roundConflictManager) BindResumeAttempt(_ context.Context, _, id string) error {
	m.binds.Add(1)
	if m.bindErr != nil {
		return m.bindErr
	}
	m.bound.Store(id)
	if m.afterBind != nil {
		m.afterBind()
	}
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
			if retry {
				require.Zero(t, m.conditional.Load())
			} else {
				require.EqualValues(t, 1, m.conditional.Load())
			}
			if !retry {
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
	for _, exit := range []string{"cancel", "deadline", "binding refused"} {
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
			if exit == "binding refused" {
				m.bindErr = models.ErrExecutionRotated
				m.isAgentReadyFn = func(context.Context, string) bool { return true }
				settleConflict(t, f)
				require.Equal(t, "failed", f.phase(t))
				require.EqualValues(t, 1, m.binds.Load())
			} else if exit == "cancel" {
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
			if exit != "binding refused" {
				require.Zero(t, m.binds.Load())
			}
			require.Nil(t, m.bound.Load())
			require.Zero(t, m.unconditional.Load())
			require.Empty(t, m.stopAgentWithReasonArgs)
			require.Zero(t, f.launches.Load())
		})
	}
}

type closedDockerRuntime struct {
	lifecycle.ExecutorBackend
	stopped []string
}

func (*closedDockerRuntime) Name() backendexecutor.Name { return backendexecutor.NameDocker }
func (r *closedDockerRuntime) StopInstance(_ context.Context, instance *lifecycle.ExecutorInstance, _ bool) error {
	r.stopped = append(r.stopped, instance.InstanceID)
	return nil
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.4
func TestStartupRoundClosedEndpoint(t *testing.T) {
	f, m := newRoundConflict(t)
	log := newTestLogger()
	rt := &closedDockerRuntime{}
	registry := lifecycle.NewExecutorRegistry(log)
	registry.Register(rt)
	mgr := lifecycle.NewManager(nil, nil, registry, nil, nil, nil, lifecycle.ExecutorFallbackDeny, t.TempDir(), log)
	t.Cleanup(func() { require.NoError(t, mgr.Stop()) })
	mgr.SetExecutorRunningWriter(f.repo)
	server := httptest.NewServer(nil)
	client := agentctl.NewClient("127.0.0.1", server.Listener.Addr().(*net.TCPAddr).Port, log)
	server.Close()
	t.Cleanup(client.Close)
	execution := &lifecycle.AgentExecution{ID: m.current, SessionID: roundTestSession, TaskID: roundTestTask, RuntimeName: backendexecutor.NameDocker, Status: v1.AgentStatusFailed}
	execution.SetAgentCtlClientForTesting(client)
	require.NoError(t, mgr.ExecutionStoreForTesting().Add(execution))
	m.manager = mgr
	m.isAgentRunningFn = mgr.IsAgentRunningForSession
	launch := m.launchAgentFunc
	m.launchAgentFunc = func(ctx context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		if _, exists := mgr.GetExecutionBySessionID(roundTestSession); exists {
			return nil, lifecycle.ErrAgentAlreadyRunning
		}
		return launch(ctx, req)
	}
	settleConflict(t, f)
	require.Equal(t, []string{execution.ID}, rt.stopped)
	require.EqualValues(t, 1, m.conditional.Load())
	require.Zero(t, m.unconditional.Load())
	require.EqualValues(t, 1, f.launches.Load())
	require.Equal(t, roundTestNative, <-f.native)
	require.Equal(t, "restored", f.phase(t))
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.4
func TestStartupRoundTerminalResume(t *testing.T) {
	for _, state := range []models.TaskSessionState{models.TaskSessionStateFailed, models.TaskSessionStateCancelled} {
		t.Run(string(state), func(t *testing.T) {
			f, m := newRoundConflict(t)
			current := f.session(t)
			current.State = state
			require.NoError(t, f.repo.UpdateTaskSession(context.Background(), current))
			m.isAgentRunningFn = func(context.Context, string) bool { return m.unconditional.Load() == 0 }
			m.getACPSessionIDForSessionFunc = func(string) (string, bool) { return roundTestNative, true }
			settleConflict(t, f)
			require.EqualValues(t, 1, m.unconditional.Load())
			require.EqualValues(t, 1, f.launches.Load())
			require.Equal(t, roundTestNative, <-f.native)
			require.Equal(t, "restored", f.phase(t))
		})
	}
}

type cleanupTurnLookup struct {
	TurnService
	lookup func() error
}

func (l cleanupTurnLookup) GetActiveTurn(context.Context, string) (*models.Turn, error) {
	return nil, l.lookup()
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.2
func TestStartupRoundCleanupSnapshotLost(t *testing.T) {
	for _, mode := range []string{"turn lookup failed", "updated_at changed"} {
		t.Run(mode, func(t *testing.T) {
			f, m := newRoundConflict(t)
			m.current = "successor"
			m.isAgentRunningFn = func(context.Context, string) bool { return false }
			m.launchAgentFunc = func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
				return nil, lifecycle.ErrAgentAlreadyRunning
			}
			f.service.turnService = cleanupTurnLookup{TurnService: f.service.turnService, lookup: func() error {
				if mode == "turn lookup failed" {
					return errors.New("turn unavailable")
				}
				return f.repo.SetSessionMetadataKey(context.Background(), roundTestSession, "concurrent", "kept")
			}}
			settleConflict(t, f)
			require.Equal(t, "failed", f.phase(t))
			session := f.session(t)
			require.Equal(t, models.TaskSessionStateFailed, session.State)
			require.NotEmpty(t, session.ErrorMessage)
			if mode == "updated_at changed" {
				require.Equal(t, "kept", session.Metadata["concurrent"])
			}
		})
	}
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.5
func TestStartupRoundCancelledAfterJoin(t *testing.T) {
	for _, exit := range []string{"cancel", "deadline"} {
		t.Run(exit, func(t *testing.T) {
			f, m := newRoundConflict(t)
			m.isAgentRunningFn = func(context.Context, string) bool { return true }
			m.isAgentReadyFn = func(context.Context, string) bool { return true }
			m.getACPSessionIDForSessionFunc = func(string) (string, bool) { return roundTestNative, true }
			if exit == "cancel" {
				m.afterBind = func() {
					r := f.service.startupRound(roundTestSession)
					if r == nil || !f.service.CancelStartupRecovery(context.Background(), roundTestTask, roundTestSession, r.id) {
						t.Error("could not cancel joined round")
					}
				}
				settleConflict(t, f)
				require.Equal(t, "cancelled", f.phase(t))
			} else {
				round := &startupRecoveryRound{taskID: roundTestTask, sessionID: roundTestSession, nativeID: roundTestNative}
				round.ordinal.Add(1)
				ctx, cancel := context.WithTimeout(context.WithValue(context.Background(), startupRoundKey{}, round), 2*time.Second)
				defer cancel()
				m.afterBind = func() { <-ctx.Done() }
				_, err := f.service.ResumeTaskSessionWithOptions(ctx, roundTestTask, roundTestSession, executor.ResumeOptions{RequiredNativeConversationID: roundTestNative, NoInitialPrompt: true})
				require.Error(t, err)
				require.ErrorIs(t, ctx.Err(), context.DeadlineExceeded)
			}
			require.EqualValues(t, 1, m.binds.Load())
			require.Zero(t, f.launches.Load())
			require.Empty(t, m.stopAgentWithReasonArgs)
			require.True(t, f.service.resumeAttemptAllowsExecution(roundTestSession, m.current, m.bound.Load().(string)))
		})
	}
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.2
func TestStartupRoundCleanupFallbackPreservesSuccessor(t *testing.T) {
	for _, mode := range []string{"new round", "new attempt"} {
		t.Run(mode, func(t *testing.T) {
			f, _ := newRoundConflict(t)
			ctx := context.Background()
			round := &startupRecoveryRound{id: uuid.NewString(), taskID: roundTestTask, sessionID: roundTestSession}
			current := round
			if mode == "new round" {
				current = &startupRecoveryRound{id: uuid.NewString(), sessionID: roundTestSession}
			}
			f.service.startupRecoveryRounds = map[string]*startupRecoveryRound{roundTestSession: current}
			session := f.session(t)
			session.State = models.TaskSessionStateStarting
			require.NoError(t, f.repo.UpdateTaskSession(ctx, session))
			observed := f.session(t)
			if mode == "new attempt" {
				require.NoError(t, f.repo.SetSessionMetadataKey(ctx, roundTestSession, models.SessionMetaKeyAgentStartAttemptID, "successor"))
			}
			f.service.turnService = cleanupTurnLookup{lookup: func() error { return errors.New("unavailable") }}
			failure := &executor.ResumeCleanupFailure{ObservedSession: observed, BootstrapFailure: &agentruntime.BootstrapFailure{Operation: models.AgentErrorCauseOperationResume, Code: models.AgentErrorCauseCodeRuntimeCleanupFailed}}
			f.service.recordStartupFailure(context.WithValue(ctx, startupRoundKey{}, round), round, failure)
			require.Equal(t, models.TaskSessionStateStarting, f.session(t).State)
		})
	}
}
