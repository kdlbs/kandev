package agentruntime

import "errors"

const (
	recoveryGuardKindKey      = "kind"
	recoveryGuardSessionIDKey = "session_id"
)

// Retryable guard refusal reasons shared with the WebSocket client. The empty
// reason reports recovery in progress before any attempt has failed.
const (
	RecoveryReasonExecutorPluginUnavailable = "executor_plugin_unavailable"
	RecoveryReasonRemoteRecoveryFailed      = "remote_recovery_failed"
)

// SessionRecoveryGuardError identifies a session launch refused by the
// startup recovery guard. It wraps the original sentinel error so callers
// can still use errors.Is/errors.As.
//
// This type lives in a leaf package so both the orchestrator and its executor
// can classify a retryable refusal before terminal launch bookkeeping.
type SessionRecoveryGuardError struct {
	Cause     error
	SessionID string
	Retryable bool
	// Reason optionally names the latest failed retry stage for a retryable
	// refusal. It stays empty while recovery has not failed yet.
	Reason string
}

func (e *SessionRecoveryGuardError) Error() string {
	if e == nil {
		return "session launch is blocked by the recovery guard"
	}
	if e.Retryable {
		switch e.Reason {
		case RecoveryReasonExecutorPluginUnavailable:
			return "the executor plugin was unavailable during recovery; Kandev will retry"
		case RecoveryReasonRemoteRecoveryFailed:
			return "the last recovery attempt failed; Kandev will retry"
		default:
			return "the session is still being reconciled after a backend restart; try again shortly"
		}
	}
	return "the session's agent could not be stopped after a backend restart and requires another restart before it can be launched"
}

func (e *SessionRecoveryGuardError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// IsRetryableSessionRecoveryGuardError reports whether err carries a recovery
// guard refusal that may succeed once reconciliation finishes.
func IsRetryableSessionRecoveryGuardError(err error) bool {
	var guardErr *SessionRecoveryGuardError
	return errors.As(err, &guardErr) && guardErr.Retryable
}

// Details returns the stable WebSocket recovery contract for this error.
func (e *SessionRecoveryGuardError) Details() map[string]interface{} {
	if e == nil {
		return nil
	}
	kind := "session_recovery_unstoppable"
	if e.Retryable {
		kind = "session_recovery_in_progress"
	}
	details := map[string]interface{}{
		recoveryGuardKindKey:      kind,
		"retryable":               e.Retryable,
		recoveryGuardSessionIDKey: e.SessionID,
	}
	if e.Reason != "" {
		details["reason"] = e.Reason
	}
	return details
}
