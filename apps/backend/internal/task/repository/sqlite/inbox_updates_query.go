package sqlite

import (
	"context"
	"fmt"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
)

const inboxUpdateCandidateLimit = 10_000

func (r *Repository) ListInboxUpdateCandidates(
	ctx context.Context,
	options models.ListInboxUpdateCandidatesOptions,
) ([]models.InboxUpdateCandidate, bool, error) {
	if options.WorkspaceID == "" {
		return []models.InboxUpdateCandidate{}, false, nil
	}
	limit := options.Limit
	if limit <= 0 || limit > inboxUpdateCandidateLimit {
		limit = inboxUpdateCandidateLimit
	}
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(inboxUpdateCandidateQuery(r.ro.DriverName())),
		options.Since, options.WorkspaceID, limit+1)
	if err != nil {
		return nil, false, fmt.Errorf("list inbox update candidates: %w", err)
	}
	defer func() { _ = rows.Close() }()
	candidates := make([]models.InboxUpdateCandidate, 0, limit+1)
	for rows.Next() {
		var candidate models.InboxUpdateCandidate
		var rawCompletedAt interface{}
		if err := rows.Scan(&candidate.TaskID, &candidate.TaskTitle, &candidate.SessionID,
			&candidate.AgentName, &candidate.TurnID, &rawCompletedAt); err != nil {
			return nil, false, fmt.Errorf("scan inbox update candidate: %w", err)
		}
		candidate.CompletedAt, err = parseTaskActivityTime(rawCompletedAt)
		if err != nil {
			return nil, false, fmt.Errorf("parse inbox update completion for task %q: %w", candidate.TaskID, err)
		}
		candidates = append(candidates, candidate)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("read inbox update candidates: %w", err)
	}
	more := len(candidates) > limit
	if more {
		candidates = candidates[:limit]
	}
	return candidates, more, nil
}

func inboxUpdateCandidateQuery(driver string) string {
	agentName := dialect.JSONExtract(driver, "NULLIF(s.agent_profile_snapshot, '')", "name")
	return `
	SELECT t.id, t.title, s.id, COALESCE(` + agentName + `, ''), turn.id, turn.completed_at
	FROM tasks t
	JOIN task_sessions s ON s.task_id = t.id AND s.is_primary = 1
	JOIN task_session_turns turn ON turn.id = (
		SELECT latest.id
		FROM task_session_turns latest
		WHERE latest.task_session_id = s.id
		  AND latest.completed_at IS NOT NULL
		  AND latest.completed_at >= ?
		ORDER BY latest.completed_at DESC, latest.id DESC
		LIMIT 1
	)
	WHERE t.workspace_id = ?
	  AND t.archived_at IS NULL
	  AND t.is_ephemeral = 0
	  AND NOT EXISTS (
		SELECT 1 FROM task_sessions active
		WHERE active.task_id = t.id AND active.state IN ('STARTING', 'RUNNING')
	  )
	ORDER BY turn.completed_at DESC, turn.id DESC, t.id ASC
	LIMIT ?`
}
