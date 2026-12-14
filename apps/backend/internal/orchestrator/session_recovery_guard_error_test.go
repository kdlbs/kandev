package orchestrator

import (
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"

	"github.com/stretchr/testify/require"
)

func TestSessionRecoveryGuardErrorRetryablePreservesTypedCauseAndDetails(t *testing.T) {
	cause := errors.New("session is guarded pending recovery")
	err := &SessionRecoveryGuardError{Cause: cause, SessionID: "session-1", Retryable: true}

	require.ErrorIs(t, error(err), cause)
	require.Equal(t, map[string]interface{}{
		"kind":       "session_recovery_in_progress",
		"retryable":  true,
		"session_id": "session-1",
	}, err.Details())
	require.Contains(t, err.Error(), "try again shortly")
}

func TestSessionRecoveryGuardErrorNonRetryablePreservesTypedCauseAndDetails(t *testing.T) {
	cause := errors.New("session has an unstoppable agent from a prior launch")
	err := &SessionRecoveryGuardError{Cause: cause, SessionID: "session-2", Retryable: false}

	require.ErrorIs(t, error(err), cause)
	require.Equal(t, map[string]interface{}{
		"kind":       "session_recovery_unstoppable",
		"retryable":  false,
		"session_id": "session-2",
	}, err.Details())
	require.Contains(t, err.Error(), "requires another restart")
}

func TestSessionRecoveryGuardErrorNilReceiverIsSafe(t *testing.T) {
	var err *SessionRecoveryGuardError

	require.Nil(t, err.Unwrap())
	require.Nil(t, err.Details())
	require.Contains(t, err.Error(), "blocked by the recovery guard")
}

func TestSessionRecoveryGuardErrorUsesSafeReasonMessages(t *testing.T) {
	cause := errors.New("session is guarded pending recovery")
	tests := []struct {
		name   string
		reason string
		want   string
	}{
		{
			name: "pre-attempt fallback",
			want: "the session is still being reconciled after a backend restart; try again shortly",
		},
		{
			name:   "executor plugin unavailable",
			reason: agentruntime.RecoveryReasonExecutorPluginUnavailable,
			want:   "the executor plugin was unavailable during recovery; Kandev will retry",
		},
		{
			name:   "remote recovery failed",
			reason: agentruntime.RecoveryReasonRemoteRecoveryFailed,
			want:   "the last recovery attempt failed; Kandev will retry",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := &SessionRecoveryGuardError{
				Cause: cause, SessionID: "session-1", Retryable: true, Reason: tt.reason,
			}
			require.ErrorIs(t, err, cause)
			require.Equal(t, tt.want, err.Error())
			require.Equal(t, "session_recovery_in_progress", err.Details()["kind"])
		})
	}
}
