package executor

import (
	"context"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
)

// WaitingFreshStart identifies a recovery whose caller owns startup failure
// settlement. Initial prompt replay retains its dispatch callbacks.
func (o ResumeOptions) WaitingFreshStart(state models.TaskSessionState) bool {
	return o.RecoveryAction == RecoveryActionFreshStart && state == models.TaskSessionStateWaitingForInput &&
		o.InitialPromptSubmission == nil && o.InitialPromptOverride == nil && o.RequiredNativeConversationID == ""
}

// Authentication and routing failures own their recovery. Other errors use
// attempt-fenced rollback, even when execution cleanup cannot be authorized.
func (e *Executor) routeFreshStartFailure(
	ctx context.Context, execution *TaskExecution, attemptID string, err error,
) (handled, cleanupSafe bool) {
	taskID, sessionID, id := execution.TaskID, execution.SessionID, execution.AgentExecutionID
	owned, safe, lookupErr := e.bootstrapFailureOwnsSession(ctx, sessionID, id, attemptID)
	if lookupErr != nil {
		e.logger.Warn("failed to verify fresh start execution", zap.String("session_id", sessionID), zap.Error(lookupErr))
	}
	if !owned {
		return false, safe
	}
	handled = e.onAgentStartFailed != nil && e.onAgentStartFailed(ctx, taskID, sessionID, id, err, true)
	if e.onAgentProcessStartFailed != nil {
		e.onAgentProcessStartFailed(ctx, taskID, sessionID, id, err)
	}
	return handled, true
}
