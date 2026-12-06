package client

import (
	"strings"

	acptransport "github.com/kandev/kandev/internal/agentctl/server/adapter/transport/acp"
)

// ErrTurnCancelNotAcknowledged means the agent did not end the in-flight prompt
// after a cancel request within the join window.
var ErrTurnCancelNotAcknowledged = acptransport.ErrTurnCancelNotAcknowledged

// configureWhileRunningMessage is the text agentctl returns when a configure
// request reaches an instance whose agent process is still alive. The response
// carries no structured code, so the message is the only stable signal.
const configureWhileRunningMessage = "cannot configure while agent is running"

// IsConfigureWhileRunning reports whether err is agentctl refusing to
// reconfigure an instance because an agent process is still running in it.
func IsConfigureWhileRunning(err error) bool {
	return err != nil && strings.Contains(err.Error(), configureWhileRunningMessage)
}
