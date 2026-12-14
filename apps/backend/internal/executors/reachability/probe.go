package reachability

import (
	"context"

	agentruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func defaultProbe(context.Context, *models.Executor) agentruntime.SSHProbeOutcome {
	return agentruntime.SSHProbeOutcome{Reason: agentruntime.SSHReachabilityReasonConfig, Message: "managed SSH connections unavailable"}
}
