//go:build !windows && !linux

package process

import (
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/process/probe"
)

func (m *Manager) ProviderBackgroundWorkloads(turnStart time.Time) (probe.Result, error) {
	if m.cfg.AgentType == ompACPAgentType {
		return probe.ProbeOMPWorkloads(m.AgentPID(), turnStart, m.ProcessManagerID())
	}
	return probe.ProbeProviderBackgroundWorkloads(m.AgentPID(), turnStart, m.ProcessManagerID())
}
