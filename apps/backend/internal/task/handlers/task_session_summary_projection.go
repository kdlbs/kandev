package handlers

import (
	"context"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/task/dto"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func (h *TaskHandlers) taskSessionSummariesWithPendingActions(
	ctx context.Context,
	sessions []*models.TaskSessionSummaryObservation,
) ([]dto.TaskSessionSummaryDTO, error) {
	sessionIDs := make([]string, 0, len(sessions))
	for _, session := range sessions {
		sessionIDs = append(sessionIDs, session.ID)
	}
	actions, revisions, err := h.service.GetPendingActionProjectionsForSessions(ctx, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("get task session pending actions: %w", err)
	}
	summaries := make([]dto.TaskSessionSummaryDTO, 0, len(sessions))
	for _, session := range sessions {
		summary := dto.FromTaskSessionSummaryObservation(session)
		dto.EnrichForegroundActivitySummary(&summary, h.foregroundActivity)
		dto.EnrichCancellationPendingSummary(&summary, h.cancellationPending)
		dto.EnrichParkedProjectionSummary(&summary, h.parkedProjection)
		if isInputCapableSessionState(session.State) {
			summary.PendingAction = pendingActionPtr(&session.ID, actions)
		}
		summary.PendingActionRevision = pendingActionRevisionPtr(session.ID, revisions)
		summaries = append(summaries, summary)
	}
	return summaries, nil
}
