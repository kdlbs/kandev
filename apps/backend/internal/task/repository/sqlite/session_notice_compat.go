package sqlite

import (
	"context"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

func (r *Repository) RecordTaskSessionCopilotManagedPluginsWarning(
	ctx context.Context,
	sessionID string,
	at time.Time,
) (time.Time, bool, error) {
	projection, err := r.recordLegacyCopilotNotice(ctx, sessionID, streams.SessionNoticeManagedPlugins, "", at)
	return projection.Notice.FirstAt, projection.Changed, err
}

func (r *Repository) RecordTaskSessionCopilotSkillBudgetWarning(
	ctx context.Context,
	sessionID string,
	at time.Time,
	text string,
) (models.CopilotSkillBudgetWarningProjection, error) {
	projection, err := r.recordLegacyCopilotNotice(ctx, sessionID, streams.SessionNoticeSkillBudget, text, at)
	return skillBudgetNoticeProjection(projection), err
}

func managedPluginsNoticeProjection(result models.SessionNoticeProjection) models.CopilotManagedPluginsWarningProjection {
	if !result.Changed {
		return models.CopilotManagedPluginsWarningProjection{}
	}
	return models.CopilotManagedPluginsWarningProjection{
		FirstRecorded: true, CommittedAt: result.Notice.FirstAt,
	}
}

func skillBudgetNoticeProjection(result models.SessionNoticeProjection) models.CopilotSkillBudgetWarningProjection {
	return models.CopilotSkillBudgetWarningProjection{
		Changed:     result.Changed,
		Skipped:     result.Skipped,
		CommittedAt: result.Notice.FirstAt,
		Text:        result.Notice.Description,
		Revision:    result.Notice.Revision,
	}
}
