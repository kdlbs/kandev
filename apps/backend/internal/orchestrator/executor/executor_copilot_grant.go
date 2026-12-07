package executor

import (
	"context"

	"go.uber.org/zap"
)

// copilotGrantRejector is implemented by the lifecycle manager for executions
// launched with a managed Copilot App grant.
type copilotGrantRejector interface {
	RejectCopilotAppGrant(ctx context.Context, executionID string) error
}

// RejectCopilotAppGrant records an authoritative rejection of the exact grant
// revision bound to the failed execution. Legacy and executor-owned profiles
// have no binding and are ignored.
func (e *Executor) RejectCopilotAppGrant(ctx context.Context, executionID string) error {
	if e == nil || e.agentManager == nil || executionID == "" {
		return nil
	}
	rejector, ok := e.agentManager.(copilotGrantRejector)
	if !ok {
		return nil
	}
	if err := rejector.RejectCopilotAppGrant(ctx, executionID); err != nil {
		e.logger.Warn("failed to record Copilot App grant rejection",
			zap.String("execution_id", executionID), zap.Error(err))
		return err
	}
	return nil
}
