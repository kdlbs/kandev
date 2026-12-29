package process

import (
	"runtime"

	"github.com/kandev/kandev/internal/common/processidentity"
)

// Windows has a birth token for resource sampling but no POSIX group.
func (m *Manager) recordAgentProcessIdentity(pid int) {
	identity, err := processidentity.Capture(pid)
	if err != nil || identity.Validate() != nil || (runtime.GOOS != checkpointWindowsOS && identity.GroupID != identity.PID) {
		m.agentProcessIdentity.Store(nil)
		return
	}
	m.agentProcessIdentity.Store(&identity)
}

// clearAgentProcessIdentity forgets the identity of an exited child.
func (m *Manager) clearAgentProcessIdentity(pid int) {
	if current := m.agentProcessIdentity.Load(); current != nil && current.PID == pid {
		m.agentProcessIdentity.CompareAndSwap(current, nil)
	}
}

// AgentProcessIdentity returns the running agent child's process-group
// identity, or nil when no verifiable child is running.
func (m *Manager) AgentProcessIdentity() *processidentity.Identity {
	current := m.agentProcessIdentity.Load()
	// The Windows birth token names no process group, so group callers skip it.
	if current != nil && (runtime.GOOS != checkpointWindowsOS || current.GroupID == current.PID) {
		identity := *current
		return &identity
	}
	return nil
}
