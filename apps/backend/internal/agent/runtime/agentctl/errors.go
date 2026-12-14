package client

import (
	"errors"
	"strings"

	acptransport "github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/adapter/transport/acp"
)

// ErrTurnCancelNotAcknowledged means the agent did not end the in-flight prompt
// after a cancel request within the join window.
var ErrTurnCancelNotAcknowledged = acptransport.ErrTurnCancelNotAcknowledged

// ErrConfigureWhileRunning reports agentctl refusing configuration while an
// agent process is still running.
var ErrConfigureWhileRunning = errors.New("cannot configure while agent is running")

// configureWhileRunningMessage supports agentctl versions that predate the
// structured configure error code.
const configureWhileRunningMessage = "cannot configure while agent is running"

// IsConfigureWhileRunning reports whether err is agentctl refusing to
// reconfigure an instance because an agent process is still running in it.
func IsConfigureWhileRunning(err error) bool {
	return errors.Is(err, ErrConfigureWhileRunning) ||
		(err != nil && strings.Contains(err.Error(), configureWhileRunningMessage))
}
