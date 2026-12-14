package runtime

import (
	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
)

// AgentCtlClient is the runtime-bound agentctl client used by approved
// low-level adapters such as authenticated reverse proxies.
type AgentCtlClient = agentctl.Client

type ShellTerminalStartError = agentctl.ShellTerminalStartError

// RuntimeOwner and AvailabilitySnapshot expose sanitized local runtime
// ownership and availability through the runtime package boundary.
type RuntimeOwner = agentctl.RuntimeOwner
type AvailabilitySnapshot = agentctl.AvailabilitySnapshot

const AvailabilityStatusAvailable = agentctl.AvailabilityStatusAvailable

type AgentctlEventPayload = lifecycle.AgentctlEventPayload

var (
	ErrCapabilityUnsupported = agentctl.ErrCapabilityUnsupported
	ErrRecoveryConflict      = agentctl.ErrRecoveryConflict
	ErrRecoveryNotRetryable  = agentctl.ErrRecoveryNotRetryable
	ErrRecoveryRequestID     = agentctl.ErrRecoveryRequestID
	ErrRuntimeOwnerStopped   = agentctl.ErrRuntimeOwnerStopped
	ErrRuntimeLeaseRetired   = agentctl.ErrRuntimeLeaseRetired
)
