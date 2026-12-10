package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	sessionNoticeColumns         = "notice_key, agent_type, condition, severity, title, description, first_at, revision"
	sessionNoticeSkippedKey      = "skipped"
	copilotNoticeConditionPrefix = "condition:" + streams.SessionNoticeCopilotAgent + ":"
)

func (r *Repository) initSessionNoticeSchema() error {
	if err := r.migrate.Apply("task_session_notices.table", `
		CREATE TABLE IF NOT EXISTS task_session_notices (
			session_id TEXT NOT NULL REFERENCES task_sessions(id) ON DELETE CASCADE,
			notice_key TEXT NOT NULL,
			agent_type TEXT NOT NULL,
			condition TEXT NOT NULL,
			severity TEXT NOT NULL,
			title TEXT NOT NULL,
			description TEXT NOT NULL,
			first_at TIMESTAMP NOT NULL,
			revision BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY (session_id, notice_key)
		);
		CREATE INDEX IF NOT EXISTS idx_task_session_notices_time
			ON task_session_notices(session_id, first_at, notice_key)
	`); err != nil {
		return fmt.Errorf("create session notice table: %w", err)
	}
	return r.migrate.Apply("task_session_notices.backfill_copilot", `
		INSERT INTO task_session_notices(session_id, `+sessionNoticeColumns+`)
		SELECT id, '`+copilotNoticeConditionPrefix+streams.SessionNoticeManagedPlugins+`',
		       '`+streams.SessionNoticeCopilotAgent+`', '`+streams.SessionNoticeManagedPlugins+`',
		       'warning', '', '', copilot_managed_plugins_warning_at, 0
		FROM task_sessions WHERE copilot_managed_plugins_warning_at IS NOT NULL
		ON CONFLICT (session_id, notice_key) DO NOTHING;
		INSERT INTO task_session_notices(session_id, `+sessionNoticeColumns+`)
		SELECT id, '`+copilotNoticeConditionPrefix+streams.SessionNoticeSkillBudget+`',
		       '`+streams.SessionNoticeCopilotAgent+`', '`+streams.SessionNoticeSkillBudget+`',
		       'warning', '', copilot_skill_budget_warning_text, copilot_skill_budget_warning_at,
		       copilot_skill_budget_warning_revision
		FROM task_sessions
		WHERE copilot_skill_budget_warning_at IS NOT NULL
		  AND COALESCE(copilot_skill_budget_warning_text, '') <> ''
		ON CONFLICT (session_id, notice_key) DO NOTHING
	`)
}

func (r *Repository) ListTaskSessionNotices(ctx context.Context, sessionID string) ([]models.SessionNotice, error) {
	var notices []models.SessionNotice
	err := r.ro.SelectContext(ctx, &notices, r.ro.Rebind(`
		SELECT `+sessionNoticeColumns+` FROM task_session_notices
		WHERE session_id = ? ORDER BY first_at, notice_key`), sessionID)
	return notices, err
}

func readDeliverySessionNotice(stored models.AgentDeliveryEvent) (streams.SessionNotice, error) {
	if stored.EventType == streams.EventTypeCopilotManagedPluginsWarning {
		return streams.SessionNotice{
			AgentType: streams.SessionNoticeCopilotAgent, Condition: streams.SessionNoticeManagedPlugins,
		}, nil
	}
	var event streams.AgentEvent
	if err := json.Unmarshal(stored.Payload, &event); err != nil {
		return streams.SessionNotice{}, fmt.Errorf("decode session notice: %w", err)
	}
	if stored.EventType == streams.EventTypeCopilotSkillBudgetWarning {
		text, _ := event.Data[streams.AgentEventDataCopilotSkillBudgetWarningText].(string)
		return streams.SessionNotice{
			AgentType: streams.SessionNoticeCopilotAgent, Condition: streams.SessionNoticeSkillBudget,
			Description: text,
		}, nil
	}
	if event.SessionNotice == nil {
		return streams.SessionNotice{}, nil
	}
	return *event.SessionNotice, nil
}

func (r *Repository) projectSessionNoticeTx(
	ctx context.Context,
	tx *sqlx.Tx,
	stored models.AgentDeliveryEvent,
) (models.SessionNoticeProjection, error) {
	var result models.SessionNoticeProjection
	notice, err := readDeliverySessionNotice(stored)
	if err != nil {
		return result, err
	}
	notice, valid := streams.NormalizeSessionNotice(notice)
	current, err := r.sessionNoticeOwnerCurrentTx(ctx, tx, &stored)
	if err != nil {
		return result, err
	}
	proofKey := sessionNoticeSkippedKey
	if current && valid {
		proofKey = sessionNoticeKey(notice, stored.StreamID, stored.Sequence)
		result, err = r.putSessionNoticeTx(ctx, tx, stored.SessionID, proofKey, notice, stored.ReceivedAt)
		if err != nil {
			return result, err
		}
	} else {
		result.Skipped = true
	}
	_, err = tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE agent_delivery_inbox SET session_notice_key = ?
		WHERE stream_id = ? AND sequence = ?`), proofKey, stored.StreamID, stored.Sequence)
	if err == nil && r.agentDeliveryWarningProjectionFailpoint != nil {
		err = r.agentDeliveryWarningProjectionFailpoint("after_session_notice")
	}
	return result, err
}

func sessionNoticeKey(notice streams.SessionNotice, streamID string, sequence int64) string {
	if notice.Condition != "" {
		return copilotNoticeConditionPrefix + notice.Condition
	}
	return "receipt:" + streamID + ":" + strconv.FormatInt(sequence, 10)
}

func (r *Repository) putSessionNoticeTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID, key string,
	notice streams.SessionNotice,
	at time.Time,
) (models.SessionNoticeProjection, error) {
	var projection models.SessionNoticeProjection
	err := tx.GetContext(ctx, &projection.Notice, r.db.Rebind(`
		INSERT INTO task_session_notices (session_id, `+sessionNoticeColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0)
		ON CONFLICT (session_id, notice_key) DO UPDATE SET
		    severity = EXCLUDED.severity, title = EXCLUDED.title,
		    description = EXCLUDED.description, revision = task_session_notices.revision + 1
		WHERE task_session_notices.condition = '`+streams.SessionNoticeSkillBudget+`'
		  AND task_session_notices.description <> EXCLUDED.description
		RETURNING `+sessionNoticeColumns),
		sessionID, key, notice.AgentType, notice.Condition, notice.Severity,
		notice.Title, notice.Description, at.UTC())
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.GetContext(ctx, &projection.Notice, r.db.Rebind(`
			SELECT `+sessionNoticeColumns+` FROM task_session_notices
			WHERE session_id = ? AND notice_key = ?`), sessionID, key)
		return projection, err
	}
	if err != nil {
		return projection, err
	}
	projection.Changed = true
	return projection, r.mirrorLegacyCopilotNoticeTx(ctx, tx, sessionID, projection.Notice)
}

// The legacy session fields remain readable during mixed-version upgrades.
// Only the common projector writes new values.
func (r *Repository) mirrorLegacyCopilotNoticeTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID string,
	notice models.SessionNotice,
) error {
	switch notice.Condition {
	case streams.SessionNoticeManagedPlugins:
		_, err := tx.ExecContext(ctx, r.db.Rebind(`
			UPDATE task_sessions SET copilot_managed_plugins_warning_at = ? WHERE id = ?`),
			notice.FirstAt, sessionID)
		return err
	case streams.SessionNoticeSkillBudget:
		_, err := tx.ExecContext(ctx, r.db.Rebind(`
			UPDATE task_sessions SET copilot_skill_budget_warning_at = ?,
			    copilot_skill_budget_warning_text = ?, copilot_skill_budget_warning_revision = ?
			WHERE id = ?`), notice.FirstAt, notice.Description, notice.Revision, sessionID)
		return err
	default:
		return nil
	}
}

func (r *Repository) recordLegacyCopilotNotice(
	ctx context.Context,
	sessionID, condition, description string,
	at time.Time,
) (models.SessionNoticeProjection, error) {
	var result models.SessionNoticeProjection
	if sessionID == "" {
		return result, fmt.Errorf("%w: empty session id", models.ErrTaskSessionNotFound)
	}
	notice, valid := streams.NormalizeSessionNotice(streams.SessionNotice{
		AgentType: streams.SessionNoticeCopilotAgent, Condition: condition, Description: description,
	})
	if !valid || at.IsZero() {
		return result, fmt.Errorf("invalid session notice or receipt time")
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), sessionID); err != nil {
		return result, err
	}
	var found string
	if err := tx.QueryRowxContext(ctx, r.db.Rebind(`SELECT id FROM task_sessions WHERE id = ?`), sessionID).Scan(&found); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return result, fmt.Errorf("%w: %s", models.ErrTaskSessionNotFound, sessionID)
		}
		return result, err
	}
	result, err = r.putSessionNoticeTx(ctx, tx, sessionID, sessionNoticeKey(notice, "", 0), notice, at)
	if err != nil {
		return models.SessionNoticeProjection{}, err
	}
	if err := tx.Commit(); err != nil {
		return models.SessionNoticeProjection{}, err
	}
	return result, nil
}
