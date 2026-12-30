package backendapp

import (
	"context"

	"github.com/kandev/kandev/internal/system/metrics"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

type resourceSessionStore interface {
	GetTaskSession(ctx context.Context, id string) (*taskmodels.TaskSession, error)
	GetTask(ctx context.Context, id string) (*taskmodels.Task, error)
}

// resourceSessionLister builds authorized running-session pages from the live
// execution list and stored task/session projections without reading processes.
type resourceSessionLister struct {
	runningSessions func() []string
	sessions        resourceSessionStore
	authorize       func(ctx context.Context, sessionID string) error
}

func (l resourceSessionLister) ListResourceSessions(
	ctx context.Context,
	cursor string,
	limit int,
) (metrics.ResourceSessionPage, error) {
	if limit <= 0 || limit > metrics.MaxResourceListPageSize {
		limit = metrics.MaxResourceListPageSize
	}
	if l.runningSessions == nil || l.sessions == nil {
		return metrics.ResourceSessionPage{Sessions: []metrics.ResourceSessionRow{}}, nil
	}
	rows := make([]metrics.ResourceSessionRow, 0, limit)
	nextCursor := ""
	for _, sessionID := range uniqueSortedStrings(l.runningSessions()) {
		if cursor != "" && sessionID <= cursor {
			continue
		}
		if l.authorize != nil && l.authorize(ctx, sessionID) != nil {
			continue
		}
		row, ok := l.row(ctx, sessionID)
		if !ok {
			continue
		}
		if len(rows) == limit {
			nextCursor = rows[limit-1].SessionID
			break
		}
		rows = append(rows, row)
	}
	return metrics.ResourceSessionPage{Sessions: rows, NextCursor: nextCursor}, nil
}

func (l resourceSessionLister) row(
	ctx context.Context,
	sessionID string,
) (metrics.ResourceSessionRow, bool) {
	session, err := l.sessions.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return metrics.ResourceSessionRow{}, false
	}
	task, err := l.sessions.GetTask(ctx, session.TaskID)
	if err != nil || task == nil {
		return metrics.ResourceSessionRow{}, false
	}
	executorType, _ := session.ExecutorSnapshot["executor_type"].(string)
	return metrics.ResourceSessionRow{
		SessionID:     session.ID,
		TaskID:        task.ID,
		TaskTitle:     task.Title,
		SessionName:   session.Name,
		ExecutorLabel: resourceExecutorLabel(session.ExecutorSnapshot, executorType),
		ExecutorType:  executorType,
		ExecutionID:   session.AgentExecutionID,
	}, true
}

func resourceExecutorLabel(snapshot map[string]interface{}, fallback string) string {
	for _, key := range []string{"executor_profile_name", "executor_name", "executor_type"} {
		if value, ok := snapshot[key].(string); ok && value != "" {
			return value
		}
	}
	return fallback
}
