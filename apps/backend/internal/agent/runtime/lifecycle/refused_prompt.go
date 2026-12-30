package lifecycle

import (
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.uber.org/zap"
)

// endPromptHandoff closes the dispatch window of generation. A generation the
// provider never acknowledged must not outlive an idle report that arrived in
// the window, and one that was never sent must not hold the execution at all.
func (m *Manager) endPromptHandoff(execution *AgentExecution, generation uint64, unsent bool) {
	execution.promptLifecycleMu.Lock()
	defer execution.promptLifecycleMu.Unlock()
	if generation == 0 || execution.promptHandoffGeneration != generation {
		return
	}

	var idle *agentctl.AgentEvent
	err := m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
		if current != execution {
			return
		}
		held := current.deferredIdle
		current.deferredIdle = nil
		current.promptHandoffGeneration = 0
		if current.promptGeneration != generation ||
			current.dispatchedPromptGeneration == generation || current.promptCompletionGeneration == generation {
			return
		}
		idle = held
		if unsent {
			retireUnsentPromptLocked(current, generation)
		}
	})
	if err != nil || idle == nil || m.IsShuttingDown() {
		return
	}
	// Replayed off this goroutine: the caller can hold the orchestrator's
	// session guard, which the ready subscriber also takes.
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		m.replayDeferredIdle(execution, generation, *idle)
	}()
}

// replayDeferredIdle applies a held idle report for the prompt generation and
// startup attempt that received it. A successor of either owns its own reports.
func (m *Manager) replayDeferredIdle(execution *AgentExecution, generation uint64, event agentctl.AgentEvent) {
	if m.beforeIdleReplay != nil {
		m.beforeIdleReplay()
	}
	event.ReplayPromptGeneration = generation
	execution.withStartupAttempt(event.SessionSettingsSourceGeneration, func(attemptID string) {
		m.handleAgentEventWithAttempt(execution, event, attemptID)
	})
}

// retireUnsentPromptLocked releases a generation without a terminal event.
// The caller holds promptLifecycleMu and the execution store lock.
func retireUnsentPromptLocked(execution *AgentExecution, generation uint64) {
	execution.promptCompletionGeneration = generation
	_, observed, _ := execution.promptActivitySnapshot()
	if execution.promptAdmittedFromReady && !observed && execution.Status == v1.AgentStatusRunning {
		execution.Status = v1.AgentStatusReady
	}
}

func isSuccessfulIdleReport(event *agentctl.AgentEvent, isError bool) bool {
	return !isError && event != nil && event.PromptGeneration == 0 &&
		event.DeliverySubmissionID == "" && streams.IsSyntheticAsyncTurnIdle(event.Data)
}

// rejectIdleReportLocked records why a provider idle report was not applied and
// keeps it while a prompt handoff can still resolve against it. The caller holds
// promptLifecycleMu and the execution store lock.
func (m *Manager) rejectIdleReportLocked(execution *AgentExecution, event *agentctl.AgentEvent, isError bool) {
	if !isSuccessfulIdleReport(event, isError) {
		return
	}
	if execution.promptHandoffGeneration != 0 && execution.promptHandoffGeneration == execution.promptGeneration {
		saved := *event
		execution.deferredIdle = &saved
	}
	m.logger.Info("provider idle report not applied",
		zap.String("execution_id", execution.ID),
		zap.String("session_id", execution.SessionID),
		zap.Uint64("current_generation", execution.promptGeneration),
		zap.Uint64("dispatched_generation", execution.dispatchedPromptGeneration),
		zap.Uint64("completed_generation", execution.promptCompletionGeneration))
}
