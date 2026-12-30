package orchestrator

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-PLATFORM-BACKLOG-RESUME-002.4
func TestStartupRoundPinnedJoin(t *testing.T) {
	for _, tc := range []struct {
		name, initial, final string
		waitErr, want        error
	}{
		{"wrong at admission", "other", roundTestNative, nil, executor.ErrExecutionAlreadyRunning},
		{"changed during wait", roundTestNative, "other", nil, executor.ErrExecutionAlreadyRunning},
		{"unready", roundTestNative, roundTestNative, ErrAgentNotReadyForPrompt, ErrAgentNotReadyForPrompt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, m := newRoundConflict(t)
			m.isAgentRunningFn = func(context.Context, string) bool { return true }
			native := tc.initial
			m.getACPSessionIDForSessionFunc = func(string) (string, bool) { return native, true }
			waited := false
			wait := func(context.Context, string) (*models.TaskSession, error) {
				waited = true
				native = tc.final
				return f.session(t), tc.waitErr
			}
			execution, ready, err := f.service.recoverAlreadyRunningResume(context.Background(), roundTestTask, roundTestSession, executor.ResumeOptions{RequiredNativeConversationID: roundTestNative}, wait)
			require.ErrorIs(t, err, tc.want)
			require.Equal(t, tc.initial == roundTestNative, waited)
			require.Nil(t, execution)
			require.Nil(t, ready)
			require.Empty(t, m.stopAgentWithReasonArgs)
			require.Zero(t, m.binds.Load())
			require.Zero(t, m.unconditional.Load())
			require.Zero(t, f.launches.Load())
		})
	}
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.4
func TestStartupRoundUnverifiedOwnerSurvivesManualResume(t *testing.T) {
	for _, native := range []string{"other", ""} {
		t.Run("native="+native, func(t *testing.T) {
			f, m := newRoundConflict(t)
			m.isAgentRunningFn = func(context.Context, string) bool { return true }
			m.getACPSessionIDForSessionFunc = func(string) (string, bool) { return native, native != "" }
			settleConflict(t, f)
			require.Equal(t, "failed", f.phase(t))
			require.Equal(t, models.TaskSessionStateWaitingForInput, f.session(t).State)
			_, err := f.service.RecoverSessionWithOptions(context.Background(), roundTestTask, roundTestSession, recoveryActionResume, RecoverSessionOptions{ManualAttempt: true})
			require.ErrorIs(t, err, executor.ErrExecutionAlreadyRunning)
			if r := f.service.startupRound(roundTestSession); r != nil {
				f.awaitDone(t, r)
			}
			require.Equal(t, "failed", f.phase(t))
			require.Equal(t, models.TaskSessionStateWaitingForInput, f.session(t).State)
			require.Zero(t, m.binds.Load())
			require.Zero(t, m.unconditional.Load())
			require.Zero(t, m.conditional.Load())
			require.Zero(t, f.launches.Load())
		})
	}
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.2
func TestStartupRoundJoinedFailureIsNotAdmission(t *testing.T) {
	f, m := newRoundConflict(t)
	m.isAgentRunningFn = func(context.Context, string) bool { return false }
	rollback := errors.New("rollback refused")
	m.launchAgentFunc = func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		return nil, errors.Join(executor.ErrExecutionAlreadyRunning, rollback)
	}
	round := &startupRecoveryRound{id: uuid.NewString(), taskID: roundTestTask, sessionID: roundTestSession, nativeID: roundTestNative}
	round.ordinal.Add(1)
	ctx := context.WithValue(context.Background(), startupRoundKey{}, round)
	_, err := f.service.ResumeTaskSessionWithOptions(ctx, roundTestTask, roundTestSession, executor.ResumeOptions{RequiredNativeConversationID: roundTestNative, NoInitialPrompt: true})
	require.ErrorIs(t, err, rollback)
}

// @covers AC-PLATFORM-BACKLOG-RESUME-002.4
func TestStartupRoundJoinAfterFailedAttempt(t *testing.T) {
	f, m := newRoundConflict(t)
	registry := f.service.resumeAttemptStore()
	owner, ok := registry.begin(context.Background(), roundTestTask, roundTestSession)
	require.True(t, ok)
	owner.setExecutionID(m.current)
	owner.finish(registry)
	m.bound.Store(owner.identity())
	failed, ok := registry.begin(context.Background(), roundTestTask, roundTestSession)
	require.True(t, ok)
	failed.finish(registry)
	accepts := func(identity string) bool {
		return f.service.resumeAttemptAllowsExecution(roundTestSession, m.current, identity)
	}
	require.False(t, accepts(owner.identity()))
	m.isAgentRunningFn = func(context.Context, string) bool { return true }
	m.isAgentReadyFn = func(context.Context, string) bool { return true }
	m.getACPSessionIDForSessionFunc = func(string) (string, bool) { return roundTestNative, true }
	settleConflict(t, f)
	require.Equal(t, "restored", f.phase(t))
	require.True(t, accepts(m.bound.Load().(string)))
	require.False(t, accepts(owner.identity()))
	require.EqualValues(t, 1, m.binds.Load())
	require.Zero(t, f.launches.Load())
}
