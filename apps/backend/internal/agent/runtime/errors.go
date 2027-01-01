package runtime

import "github.com/kandev/kandev/internal/agent/runtime/lifecycle"

// ErrSessionRecoveryGuarded reports a retryable launch refusal while a
// retained remote owner remains guarded. Callers match this sentinel through
// the runtime seam without importing the lifecycle implementation.
var ErrSessionRecoveryGuarded = lifecycle.ErrSessionRecoveryGuarded

// ErrResumeWorkspaceStopping reports that the previous workspace of a resumed
// session has not confirmed its stop yet.
var ErrResumeWorkspaceStopping = lifecycle.ErrResumeWorkspaceStopping

// RestoreRequiredError is the runtime-boundary form of a native restore
// failure that requires recovery policy from its caller.
type RestoreRequiredError = lifecycle.RestoreRequiredError

// RestoreReasonTransport identifies a restore failure that is safe for a
// bounded transport retry.
const RestoreReasonTransport = lifecycle.RestoreReasonTransport

// BootstrapFailure is the safe, operation-boundary error produced when an
// agent execution fails before it becomes ready.
type BootstrapFailure = lifecycle.BootstrapFailure

// ClassifyUnknownBootstrapError maps a failure without an allowlisted cause
// code to its bounded bootstrap class.
func ClassifyUnknownBootstrapError(err error) string {
	return lifecycle.ClassifyUnknownBootstrapError(err)
}

// RepositoryPreparationError identifies the repository whose preparation
// prevented a multi-repository launch.
type RepositoryPreparationError = lifecycle.RepositoryPreparationError

// ErrCancelEscalated reports that cancellation released local admission after
// the provider failed to acknowledge the cancellation within its bound.
var ErrCancelEscalated = lifecycle.ErrCancelEscalated

// ErrPromptActivityNotOwned reports that a cancellation snapshot no longer
// belongs to the execution's current prompt.
var ErrPromptActivityNotOwned = lifecycle.ErrPromptActivityNotOwned

// ErrExecutionAbsenceUnconfirmed reports that a missing registry entry could
// not be proven absent from persisted runtime inventory.
var ErrExecutionAbsenceUnconfirmed = lifecycle.ErrExecutionAbsenceUnconfirmed

// ErrVirtualProfile marks a logical routing profile that has no concrete execution profile.
var ErrVirtualProfile = lifecycle.ErrVirtualProfile

// PromptAdmissionPersistenceError identifies durable admission failures before provider dispatch.
type PromptAdmissionPersistenceError = lifecycle.PromptAdmissionPersistenceError
