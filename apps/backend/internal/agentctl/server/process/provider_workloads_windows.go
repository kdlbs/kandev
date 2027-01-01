package process

import (
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/process/probe"
)

func (m *Manager) ProviderBackgroundWorkloads(start time.Time) (probe.Result, error) {
	m.startMu.Lock()
	defer m.startMu.Unlock()
	m.processLifecycleMu.Lock()
	defer m.processLifecycleMu.Unlock()
	return probe.ProbeProviderJob(m.processLifecycle.job.RawHandle(), m.agentPID(), start)
}
