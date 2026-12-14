package orchestrator

import (
	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
)

const detailsKeyKind = "kind"

// SessionRecoveryGuardError remains the orchestrator-facing name for the
// shared guard refusal. The definition lives in the agentruntime leaf package
// so the executor can classify it before terminal launch bookkeeping.
type SessionRecoveryGuardError = agentruntime.SessionRecoveryGuardError

func isRetryableSessionRecoveryGuardError(err error) bool {
	return agentruntime.IsRetryableSessionRecoveryGuardError(err)
}
