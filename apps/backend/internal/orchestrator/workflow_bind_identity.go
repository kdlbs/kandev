package orchestrator

import (
	"context"
	"fmt"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
)

// bindWorkflowInvocationCommittingIdentity binds the turn's endpoint. A bind
// may replace a native conversation that was never prompted, so the permission
// is granted only with a verified identity, and any replacement is committed
// before the caller can send the prompt.
func (s *Service) bindWorkflowInvocationCommittingIdentity(
	ctx context.Context, session *models.TaskSession, turn *models.Turn,
) error {
	if !models.WorkflowTurnRequiresInvocationBinding(turn) {
		return executor.BindWorkflowInvocationForTurn(ctx, s.agentManager, session.AgentExecutionID, turn)
	}
	previous := s.currentACPSessionID(session.ID)
	var identity *resetNativeIdentity
	verified := false
	if previous != "" {
		var err error
		identity, err = s.captureResetNativeIdentity(
			ctx, session.TaskID, session, session.AgentExecutionID, previous,
		)
		if verified = err == nil; !verified {
			s.logger.Debug("binding without conversation replacement: native identity is unverified",
				zap.String("session_id", session.ID), zap.Error(err))
		}
	}
	bindCtx := ctx
	if verified {
		bindCtx = runtime.WithUnpromptedConversationReplacement(ctx)
	}
	bindErr := executor.BindWorkflowInvocationForTurn(bindCtx, s.agentManager, session.AgentExecutionID, turn)
	current := s.currentACPSessionID(session.ID)
	if !verified || current == "" || current == previous {
		return bindErr
	}
	// The provider already moved, so a cancelled prompt must not lose the commit.
	if err := s.replaceResetResumeToken(
		context.WithoutCancel(ctx), session.TaskID, session, session.AgentExecutionID, identity,
	); err != nil {
		s.setSessionResetInProgress(session.ID, true)
		return fmt.Errorf("commit replaced native conversation: %w", err)
	}
	return bindErr
}
