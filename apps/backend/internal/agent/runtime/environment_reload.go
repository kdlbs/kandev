package runtime

import "github.com/kandev/kandev/internal/agent/runtime/lifecycle"

// EnvironmentReloadEligibility reports whether a running session can reload
// its environment in place, or the reason it cannot.
type EnvironmentReloadEligibility = lifecycle.EnvironmentReloadEligibility

// Environment reload eligibility reasons.
const (
	EnvironmentReloadAvailable           = lifecycle.EnvironmentReloadAvailable
	EnvironmentReloadNotRunning          = lifecycle.EnvironmentReloadNotRunning
	EnvironmentReloadPassthrough         = lifecycle.EnvironmentReloadPassthrough
	EnvironmentReloadUnsupportedExecutor = lifecycle.EnvironmentReloadUnsupportedExecutor
	EnvironmentReloadCannotRestore       = lifecycle.EnvironmentReloadCannotRestore
	EnvironmentReloadMCPApplied          = lifecycle.EnvironmentReloadMCPApplied
)

// Environment reload failures. Each maps to one stable result code.
var (
	ErrEnvironmentReloadUnavailable   = lifecycle.ErrEnvironmentReloadUnavailable
	ErrEnvironmentReloadNotRecorded   = lifecycle.ErrEnvironmentReloadNotRecorded
	ErrAgentctlUpgradeRequired        = lifecycle.ErrAgentctlUpgradeRequired
	ErrEnvironmentReloadAuthChanged   = lifecycle.ErrEnvironmentReloadAuthChanged
	ErrEnvironmentReloadRestartFailed = lifecycle.ErrEnvironmentReloadRestartFailed
	ErrEnvironmentReloadRestoreFailed = lifecycle.ErrEnvironmentReloadRestoreFailed
	ErrEnvironmentReloadRecordFailed  = lifecycle.ErrEnvironmentReloadRecordFailed
	ErrProfileSecretUnavailable       = lifecycle.ErrProfileSecretUnavailable
)
