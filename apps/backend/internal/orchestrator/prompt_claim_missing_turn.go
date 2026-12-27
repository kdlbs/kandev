package orchestrator

import (
	"context"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
)

// promptClaimEvidence identifies the exact session revision that a prompt claim
// produced. Any later session write invalidates it.
type promptClaimEvidence struct {
	identity    messagequeue.QueueSessionIdentity
	executionID string
	updatedAt   time.Time
}

type promptClaimRestorer interface {
	UpdateTaskSessionIfCurrentSnapshot(
		context.Context, *models.TaskSession, models.TaskSessionState, time.Time, map[string]interface{},
	) (bool, error)
}

// capturePromptClaimEvidence derives the revision from the claim's own writes,
// never from a later session read that can include another writer. Creating a
// turn advances the session revision to the turn's own timestamp.
func (s *Service) capturePromptClaimEvidence(
	ctx context.Context,
	session *models.TaskSession,
	turnID string,
	createdTurn bool,
) promptClaimEvidence {
	evidence := promptClaimEvidence{
		identity: messagequeue.QueueSessionIdentity{
			TaskID: session.TaskID, SessionID: session.ID, SessionIncarnationID: session.QueueIncarnationID,
		},
		executionID: session.AgentExecutionID,
		updatedAt:   session.UpdatedAt,
	}
	if !createdTurn || s.turnService == nil {
		return evidence
	}
	turn, err := s.turnService.GetTurn(ctx, turnID)
	if err != nil || turn == nil {
		return promptClaimEvidence{}
	}
	evidence.updatedAt = turn.UpdatedAt
	return evidence
}

// restoreMissingTurnClaim returns an unaccepted claim to its previous state when
// its turn no longer exists. The caller must hold the dispatch guard and must
// have confirmed that the session has no active turn.
func (s *Service) restoreMissingTurnClaim(
	ctx context.Context,
	taskID, sessionID string,
	rollback promptClaimRollback,
) {
	restorer, ok := s.repo.(promptClaimRestorer)
	if !ok || rollback.dispatchAccepted || rollback.reservedTurnAccepted ||
		rollback.previousSessionState == models.TaskSessionStateRunning ||
		s.isSessionResetInProgress(sessionID) {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || !rollback.evidence.owns(session) {
		s.logger.Warn("keeping prompt claim because its session ownership cannot be confirmed",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("turn_id", rollback.turnID),
			zap.Error(err))
		return
	}
	session.State = rollback.previousSessionState
	session.ErrorMessage = ""
	if rollback.previousSessionState == models.TaskSessionStateCompleted {
		completedAt := time.Now().UTC()
		session.CompletedAt = &completedAt
	}
	restored, err := restorer.UpdateTaskSessionIfCurrentSnapshot(
		ctx, session, models.TaskSessionStateRunning, rollback.evidence.updatedAt, session.Metadata,
	)
	if err != nil || !restored {
		s.logger.Warn("keeping prompt claim because its session revision changed",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("turn_id", rollback.turnID),
			zap.Error(err))
		return
	}
	s.activeTurns.CompareAndDelete(sessionID, rollback.turnID)
	s.publishTaskSessionStateChanged(
		ctx, taskID, sessionID, models.TaskSessionStateRunning, rollback.previousSessionState,
		"", &session.UpdatedAt, session,
	)
	s.republishTaskActivityOnSettle(ctx, taskID, models.TaskSessionStateRunning, rollback.previousSessionState)
	if rollback.taskStateClaimed {
		s.restoreLifecycleTaskState(ctx, taskID, rollback.previousTaskState)
	}
}

func (e promptClaimEvidence) owns(session *models.TaskSession) bool {
	return session != nil && !e.updatedAt.IsZero() &&
		session.State == models.TaskSessionStateRunning &&
		session.TaskID == e.identity.TaskID &&
		session.ID == e.identity.SessionID &&
		session.QueueIncarnationID == e.identity.SessionIncarnationID &&
		session.AgentExecutionID == e.executionID
}
