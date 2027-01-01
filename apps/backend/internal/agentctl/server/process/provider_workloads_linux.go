package process

import (
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/process/probe"
)

func (m *Manager) ProviderBackgroundWorkloads(start time.Time) (probe.Result, error) {
	m.startMu.Lock()
	defer m.startMu.Unlock()
	if m.cfg.AgentType == ompACPAgentType {
		return probe.ProbeOMPWorkloads(m.agentPID(), start, m.ProcessManagerID())
	}
	if m.cfg.AgentType == cursorProjectAgent {
		return probe.ProbeCursorWorkloads(m.cmd, start, m.ProcessManagerID())
	}
	return probe.ProbeProviderBackgroundWorkloads(m.agentPID(), start, m.ProcessManagerID())
}
