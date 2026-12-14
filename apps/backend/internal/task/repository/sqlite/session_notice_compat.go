package sqlite

import (
	"context"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func (r *Repository) RecordTaskSessionCopilotManagedPluginsWarning(
	ctx context.Context,
	sessionID string,
	at time.Time,
) (time.Time, bool, error) {
	projection, err := r.recordLegacyManagedPluginsNotice(ctx, sessionID, at)
	return projection.Notice.FirstAt, projection.Changed, err
}

func managedPluginsNoticeProjection(result models.SessionNoticeProjection) models.CopilotManagedPluginsWarningProjection {
	if !result.Changed {
		return models.CopilotManagedPluginsWarningProjection{}
	}
	return models.CopilotManagedPluginsWarningProjection{
		FirstRecorded: true, CommittedAt: result.Notice.FirstAt,
	}
}
