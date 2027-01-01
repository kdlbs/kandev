package lifecycle

import (
	"context"
	"errors"
	"time"

	"github.com/kandev/kandev/internal/agentruntime"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const streamCheckInterval = 30 * time.Second

var errStreamCheckMissing = errors.New("agent updates stream missing during check")

// startStreamCheckLoop starts the single manager-owned missing-stream check.
// The loop ends with the manager's stop channel or context.
func (m *Manager) startStreamCheckLoop(ctx context.Context) {
	if m == nil {
		return
	}
	m.streamCheckOnce.Do(func() {
		if ctx == nil {
			ctx = m.stopContext
		}
		if ctx == nil {
			ctx = context.Background()
		}
		m.wg.Add(1)
		go m.streamCheckLoop(ctx)
	})
}

func (m *Manager) streamCheckLoop(ctx context.Context) {
	defer m.wg.Done()
	ticks := m.streamCheckTicks
	stopTicker := func() {}
	if ticks == nil {
		ticker := time.NewTicker(streamCheckInterval)
		ticks = ticker.C
		stopTicker = ticker.Stop
	}
	defer stopTicker()
	for {
		select {
		case <-ctx.Done():
			return
		case <-m.stopCh:
			return
		case <-ticks:
			m.checkMissingAgentStreams(ctx)
		}
	}
}

// checkMissingAgentStreams re-attaches eligible executions through the same
// single-worker re-attach path used by stream drops.
func (m *Manager) checkMissingAgentStreams(ctx context.Context) {
	if m == nil || m.executionStore == nil || m.streamManager == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	for _, execution := range m.executionStore.List() {
		if ctx.Err() != nil {
			return
		}
		if !m.streamCheckEligible(execution) {
			continue
		}
		m.streamManager.scheduleStreamReattach(
			execution, errStreamCheckMissing, execution.startupAttemptSnapshot(), streamRecoveryStarterCheck,
		)
	}
}

func (m *Manager) streamCheckEligible(execution *AgentExecution) bool {
	if execution == nil || m.streamManager == nil || m.IsShuttingDown() || m.managerStopped() {
		return false
	}
	state, ok := m.streamManager.executionEligibilitySnapshot(execution)
	if !ok || !streamCheckStateEligible(state) {
		return false
	}
	return m.streamCheckExecutionEligible(execution, state)
}

func streamCheckStateEligible(state streamExecutionEligibility) bool {
	return state.deliveryMode == DurableDeliveryV1 &&
		!state.passthrough && !state.workspaceRebinding && !state.suspended &&
		(state.status == v1.AgentStatusReady || state.status == v1.AgentStatusRunning)
}

func (m *Manager) streamCheckExecutionEligible(execution *AgentExecution, state streamExecutionEligibility) bool {
	if !execution.isSessionInitialized() || execution.startupRecoveryIsCancelled() {
		return false
	}
	startupGeneration := execution.startupAttemptSnapshot()
	if execution.streamReattachBusy() || execution.streamRecoveryBlockedForStartup(startupGeneration) ||
		m.streamManager.streamConnectionActive(execution) {
		return false
	}
	if m.streamManager.isExecutionCurrent != nil {
		if !m.streamManager.isExecutionCurrent(execution) {
			return false
		}
	} else if !m.runtimeExecutionCurrent(execution) {
		return false
	}
	return m.streamCheckTransportEligible(execution, state)
}

func (m *Manager) streamCheckTransportEligible(execution *AgentExecution, state streamExecutionEligibility) bool {
	if m.streamManager.deliveryReconciliationActive(execution.ID) ||
		streamCheckTransportOwned(execution, state.runtimeName) {
		return false
	}
	client, release := execution.AcquireAgentCtlClient()
	if client == nil {
		release()
		return false
	}
	busy := client.HasAgentStream() || client.HasPendingUpdatesStreamDial()
	release()
	if busy {
		return false
	}
	if !execution.remoteInstanceLifecycleMu.TryLock() {
		return false
	}
	execution.remoteInstanceLifecycleMu.Unlock()
	return true
}

func (m *Manager) streamExecutionEligibility(execution *AgentExecution) (streamExecutionEligibility, bool) {
	var state streamExecutionEligibility
	found := false
	err := m.executionStore.WithRLock(execution.ID, func(current *AgentExecution) {
		if current != execution {
			return
		}
		state = streamExecutionEligibilityFor(current)
		found = true
	})
	return state, err == nil && found
}

func streamCheckTransportOwned(execution *AgentExecution, runtimeName agentruntime.Runtime) bool {
	switch runtimeName {
	case agentruntime.RuntimeSSH, agentruntime.RuntimeRemoteDocker:
		return execution.deliverySubmissionIDSnapshot() != ""
	default:
		return false
	}
}

func (e *AgentExecution) startupRecoveryIsCancelled() bool {
	if e == nil {
		return false
	}
	e.startupLifecycleMu.Lock()
	defer e.startupLifecycleMu.Unlock()
	return e.startupRecoveryCancelled
}

func (sm *StreamManager) deliveryReconciliationActive(executionID string) bool {
	if sm == nil || executionID == "" {
		return false
	}
	sm.reconciliationMu.Lock()
	defer sm.reconciliationMu.Unlock()
	return sm.deliveryReconciliations[executionID] != nil
}
