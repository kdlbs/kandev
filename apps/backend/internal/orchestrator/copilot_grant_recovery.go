package orchestrator

import (
	"context"
	"time"

	"go.uber.org/zap"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
)

// prepareCopilotGrantRecovery rejects the exact grant revision held by a
// managed Copilot execution after an authoritative authentication failure and
// schedules process retirement so the next prompt or Resume resolves a fresh
// revision. Legacy and executor-owned profiles have no binding and keep their
// existing retained-turn behavior.
func (s *Service) prepareCopilotGrantRecovery(
	ctx context.Context,
	data watcher.AgentEventData,
) bool {
	if data.AgentExecutionID == "" || !isAuthenticationRecoveryFailure(data) ||
		!s.executor.HasCopilotAppGrant(data.AgentExecutionID) {
		return false
	}
	if err := s.executor.RejectCopilotAppGrant(ctx, data.AgentExecutionID); err != nil {
		s.logger.Warn("failed to record Copilot App grant rejection",
			zap.String("execution_id", data.AgentExecutionID), zap.Error(err))
	}
	return true
}

func (s *Service) retireCopilotGrantProcess(executionID string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(context.Background()), 10*time.Second)
	defer cancel()
	if err := s.executor.StopExecution(ctx, executionID, agentruntime.StopReasonCopilotGrantRejected, true); err != nil {
		s.logger.Warn("failed to retire rejected Copilot App grant process",
			zap.String("execution_id", executionID), zap.Error(err))
	}
}
