package service

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/statussummary"
)

// latestMessagesByTask holds the previewable agent messages of every session,
// keyed by task and session. Nil means previews are off or could not
// be read, so stored summaries stay as they are.
type latestMessagesByTask map[string]map[string]statussummary.SessionLatestMessages

type taskStatusSummaryLatestMessageReader interface {
	LoadTaskStatusSummaryLatestMessages(
		context.Context, []string,
	) (map[string]map[string]statussummary.SessionLatestMessages, error)
}

func (s *Service) loadSummaryLatestMessages(ctx context.Context, taskIDs []string) (latestMessagesByTask, error) {
	reader, ok := s.tasks.(taskStatusSummaryLatestMessageReader)
	if !ok {
		return nil, nil
	}
	return reader.LoadTaskStatusSummaryLatestMessages(ctx, taskIDs)
}

// observeSummaryLatestMessages is the batch read of a task-list load. A failed
// read only leaves the stored previews in place.
func (s *Service) observeSummaryLatestMessages(ctx context.Context, tasks []*models.Task) latestMessagesByTask {
	messages, err := s.loadSummaryLatestMessages(ctx, taskIDs(tasks))
	if err != nil {
		if s.logger != nil && !isRequestCancellationError(ctx, err) {
			s.logger.Warn("failed to load latest messages for status summary", zap.Error(err))
		}
		return nil
	}
	return messages
}

// reconcileSummaryLatestMessages repairs stored previews from the messages, so
// existing tasks show one right after the feature is turned on and an update
// that a restart interrupted is not lost.
func (s *Service) reconcileSummaryLatestMessages(
	ctx context.Context,
	tasks []*models.Task,
	pendingBySession map[string]models.TaskPendingAction,
	summaries map[string]*statussummary.TaskStatusSummary,
	messages latestMessagesByTask,
) {
	if messages == nil {
		return
	}
	pending := make(map[string]string, len(pendingBySession))
	for sessionID, action := range pendingBySession {
		pending[sessionID] = string(action)
	}
	for _, task := range tasks {
		if task == nil || summaries[task.ID] == nil {
			continue
		}
		repaired, err := s.reconcileSummaryLatestMessage(ctx, task, summaries[task.ID], pending, messages[task.ID])
		if err != nil {
			s.logSummaryRepairFailure(ctx, task.ID, "latest message", err)
		}
		if repaired != nil {
			summaries[task.ID] = repaired
		}
	}
}

// reconcileSummaryLatestMessage publishes a new revision for a changed preview.
// The batch read can predate a newer message, so the value is read again before
// it replaces a stored one.
func (s *Service) reconcileSummaryLatestMessage(
	ctx context.Context,
	task *models.Task,
	current *statussummary.TaskStatusSummary,
	pending map[string]string,
	bySession map[string]statussummary.SessionLatestMessages,
) (*statussummary.TaskStatusSummary, error) {
	for attempt := 0; attempt < maxSummaryReconcileAttempts && current != nil; attempt++ {
		if statussummary.EqualLatestMessage(current.LatestMessage, statussummary.SelectLatestMessage(bySession, pending)) {
			return current, nil
		}
		messages, err := s.loadSummaryLatestMessages(ctx, []string{task.ID})
		if err != nil || messages == nil {
			return current, err
		}
		bySession = messages[task.ID]
		pending, err = s.loadSummaryLatestMessagePendingActions(ctx, bySession)
		if err != nil {
			return current, err
		}
		next := *current
		next.LatestMessage = statussummary.SelectLatestMessage(bySession, pending)
		if statussummary.EqualLatestMessage(current.LatestMessage, next.LatestMessage) {
			return current, nil
		}
		next.Revision++
		next.UpdatedAt = advancedSummaryTime(current.UpdatedAt, time.Now().UTC())
		accepted, err := s.persistReconciledSummary(ctx, task, next)
		if err != nil {
			return current, err
		}
		if accepted {
			return &next, nil
		}
		rows, err := s.statusSummaries.LoadTaskStatusSummaries(ctx, []string{task.ID})
		if err != nil {
			return current, err
		}
		current = rows[task.ID]
	}
	if current == nil {
		return nil, nil
	}
	return current, fmt.Errorf("latest message summary update exceeded retry limit")
}

func (s *Service) loadSummaryLatestMessagePendingActions(
	ctx context.Context,
	bySession map[string]statussummary.SessionLatestMessages,
) (map[string]string, error) {
	sessionIDs := make([]string, 0, len(bySession))
	for sessionID := range bySession {
		sessionIDs = append(sessionIDs, sessionID)
	}
	if s.messages == nil {
		return nil, fmt.Errorf("message repository is unavailable")
	}
	actions, err := s.messages.GetPendingActionsBySessionIDs(ctx, sessionIDs)
	if err != nil {
		return nil, err
	}
	pending := make(map[string]string, len(actions))
	for sessionID, action := range actions {
		pending[sessionID] = string(action)
	}
	return pending, nil
}
