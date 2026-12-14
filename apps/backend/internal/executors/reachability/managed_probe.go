package reachability

import (
	"context"
	agentruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

type ManagedProbe func(context.Context, string) agentruntime.SSHProbeOutcome

// SetManagedProbe is configured before Start and opens saved managed routes.
func (p *Poller) SetManagedProbe(probe ManagedProbe) {
	p.probe = func(ctx context.Context, executor *models.Executor) agentruntime.SSHProbeOutcome {
		if probe == nil {
			return agentruntime.SSHProbeOutcome{Reason: agentruntime.SSHReachabilityReasonConfig, Message: "managed SSH connections unavailable"}
		}
		return probe(ctx, executor.ID)
	}
}
