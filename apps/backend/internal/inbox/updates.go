package inbox

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/statussummary"
)

const (
	updateWindow       = 14 * 24 * time.Hour
	updateItemLimit    = 50
	updateCandidateCap = 10_000
	sourceUnavailable  = "unavailable"
)

var ErrInvalidUpdatesRead = errors.New("invalid inbox updates read")

type UpdateItem struct {
	TaskID    string    `json:"task_id"`
	TaskTitle string    `json:"task_title"`
	SessionID string    `json:"session_id"`
	MessageID string    `json:"message_id"`
	AgentName string    `json:"agent_name,omitempty"`
	Since     time.Time `json:"since"`
}

type UpdatesResult struct {
	View    string       `json:"view"`
	Items   []UpdateItem `json:"items"`
	Count   int          `json:"count"`
	HasMore bool         `json:"has_more"`
}

type UpdateRead struct {
	SessionID string `json:"session_id"`
	MessageID string `json:"message_id"`
}

type SessionReadMarker interface {
	GetTaskSession(context.Context, string) (*models.TaskSession, error)
	MarkSessionRead(context.Context, string, string) (*models.TaskSession, error)
}

type updatesReader interface {
	ListInboxUpdateCandidates(context.Context, models.ListInboxUpdateCandidatesOptions) ([]models.InboxUpdateCandidate, bool, error)
	ListSessionUnreadState(context.Context, []string) (map[string]statussummary.SessionUnreadState, error)
}

func (s *Service) SetSessionReadMarker(marker SessionReadMarker) {
	s.readMarker = marker
}

func (s *Service) ListUpdates(ctx context.Context, workspaceID, userID string) (UpdatesResult, error) {
	result := UpdatesResult{View: "updates", Items: []UpdateItem{}}
	if workspaceID == "" {
		return result, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	reader, ok := s.reader.(updatesReader)
	if !ok {
		return result, errors.New("inbox updates reader is unavailable")
	}
	blockedTasks, err := s.visibleNeedsYouTaskIDs(ctx, workspaceID, userID, updateCandidateCap)
	if err != nil {
		return result, fmt.Errorf("load needs-you items for inbox updates: %w", err)
	}
	candidates, candidatesMore, err := reader.ListInboxUpdateCandidates(ctx, models.ListInboxUpdateCandidatesOptions{
		WorkspaceID: workspaceID,
		Since:       time.Now().UTC().Add(-updateWindow),
		Limit:       updateCandidateCap,
	})
	if err != nil {
		return result, err
	}
	if len(candidates) == 0 {
		result.HasMore = candidatesMore
		return result, nil
	}
	sessionIDs := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		sessionIDs = append(sessionIDs, candidate.SessionID)
	}
	unread, err := reader.ListSessionUnreadState(ctx, sessionIDs)
	if err != nil {
		return result, fmt.Errorf("load unread state for inbox updates: %w", err)
	}
	items, err := s.withoutVisiblePullRequests(ctx, workspaceID, userID, unreadUpdateItems(candidates, unread, blockedTasks))
	if err != nil {
		return result, fmt.Errorf("load pull request items for inbox updates: %w", err)
	}
	result.HasMore = candidatesMore || len(items) > updateItemLimit
	if len(items) > updateItemLimit {
		items = items[:updateItemLimit]
	}
	result.Items = items
	result.Count = len(items)
	return result, nil
}

func unreadUpdateItems(
	candidates []models.InboxUpdateCandidate,
	unread map[string]statussummary.SessionUnreadState,
	blockedTasks map[string]struct{},
) []UpdateItem {
	items := make([]UpdateItem, 0, len(candidates))
	for _, candidate := range candidates {
		state, ok := unread[candidate.SessionID]
		if !ok || !state.Unread() || state.Newest.ID == "" {
			continue
		}
		if _, blocked := blockedTasks[candidate.TaskID]; blocked {
			continue
		}
		items = append(items, UpdateItem{
			TaskID: candidate.TaskID, TaskTitle: candidate.TaskTitle,
			SessionID: candidate.SessionID, MessageID: state.Newest.ID,
			AgentName: candidate.AgentName, Since: candidate.CompletedAt,
		})
	}
	return items
}

func (s *Service) withoutVisiblePullRequests(
	ctx context.Context, workspaceID, userID string, items []UpdateItem,
) ([]UpdateItem, error) {
	if s.prResolver == nil || len(items) == 0 {
		return items, nil
	}
	taskIDs := make([]string, 0, len(items))
	for _, item := range items {
		taskIDs = append(taskIDs, item.TaskID)
	}
	visible, err := s.prResolver.ListVisibleInboxAttentionTaskIDs(ctx, workspaceID, userID, taskIDs)
	if err != nil {
		return nil, err
	}
	kept := make([]UpdateItem, 0, len(items))
	for _, item := range items {
		if _, ok := visible[item.TaskID]; !ok {
			kept = append(kept, item)
		}
	}
	return kept, nil
}

func (s *Service) MarkUpdatesRead(ctx context.Context, workspaceID string, updates []UpdateRead) error {
	if workspaceID == "" || len(updates) > updateItemLimit {
		return ErrInvalidUpdatesRead
	}
	if len(updates) == 0 {
		return nil
	}
	if s.readMarker == nil {
		return errors.New("inbox updates read marker is unavailable")
	}
	sessions, taskIDs, err := collectUpdateReadSessions(ctx, s.readMarker, updates)
	if err != nil {
		return err
	}
	if err := s.validateUpdateReadWorkspace(ctx, workspaceID, sessions, taskIDs); err != nil {
		return err
	}
	for _, update := range updates {
		if _, err := s.readMarker.MarkSessionRead(ctx, update.SessionID, update.MessageID); err != nil {
			return fmt.Errorf("mark inbox update read: %w", err)
		}
	}
	return nil
}

func collectUpdateReadSessions(
	ctx context.Context,
	marker SessionReadMarker,
	updates []UpdateRead,
) ([]*models.TaskSession, []string, error) {
	sessions := make([]*models.TaskSession, 0, len(updates))
	taskIDs := make([]string, 0, len(updates))
	seenSessions := make(map[string]struct{}, len(updates))
	for _, update := range updates {
		if update.SessionID == "" || update.MessageID == "" {
			return nil, nil, ErrInvalidUpdatesRead
		}
		if _, exists := seenSessions[update.SessionID]; exists {
			return nil, nil, ErrInvalidUpdatesRead
		}
		seenSessions[update.SessionID] = struct{}{}
		session, err := marker.GetTaskSession(ctx, update.SessionID)
		if errors.Is(err, models.ErrTaskSessionNotFound) || (err == nil && session == nil) {
			return nil, nil, ErrInvalidUpdatesRead
		}
		if err != nil {
			return nil, nil, fmt.Errorf("validate inbox update session: %w", err)
		}
		sessions = append(sessions, session)
		taskIDs = append(taskIDs, session.TaskID)
	}
	return sessions, taskIDs, nil
}

func (s *Service) validateUpdateReadWorkspace(
	ctx context.Context,
	workspaceID string,
	sessions []*models.TaskSession,
	taskIDs []string,
) error {
	tasks, err := s.reader.GetTasksByIDs(ctx, taskIDs)
	if err != nil {
		return fmt.Errorf("validate inbox update workspace: %w", err)
	}
	workspaceTasks := make(map[string]struct{}, len(tasks))
	for _, task := range tasks {
		if task != nil && task.WorkspaceID == workspaceID {
			workspaceTasks[task.ID] = struct{}{}
		}
	}
	for _, session := range sessions {
		if _, exists := workspaceTasks[session.TaskID]; !exists {
			return ErrInvalidUpdatesRead
		}
	}
	return nil
}
