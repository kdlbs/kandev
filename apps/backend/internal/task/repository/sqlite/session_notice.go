package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

const (
	sessionNoticeColumns           = "notice_key, agent_type, condition, severity, title, description, first_at, revision"
	sessionNoticeInternalColumns   = "visibility, pending_attempt, pending_recorded_model"
	sessionNoticeSkippedKey        = "skipped"
	sessionNoticeVisibilityVisible = "visible"
	sessionNoticeVisibilityPending = "pending"
	sessionNoticeSuppressed        = "suppressed"
	copilotManagedPluginsNoticeKey = "condition:" + streams.SessionNoticeCopilotAgent + ":" + streams.SessionNoticeManagedPlugins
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
			visibility TEXT NOT NULL DEFAULT '`+sessionNoticeVisibilityVisible+`',
			pending_attempt TEXT NOT NULL DEFAULT '',
			pending_recorded_model TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (session_id, notice_key)
		);
		CREATE INDEX IF NOT EXISTS idx_task_session_notices_time
			ON task_session_notices(session_id, first_at, notice_key)
	`); err != nil {
		return fmt.Errorf("create session notice table: %w", err)
	}
	for _, column := range []struct {
		name string
		sql  string
	}{
		{"visibility", `ALTER TABLE task_session_notices ADD COLUMN visibility TEXT NOT NULL DEFAULT '` + sessionNoticeVisibilityVisible + `'`},
		{"pending_attempt", `ALTER TABLE task_session_notices ADD COLUMN pending_attempt TEXT NOT NULL DEFAULT ''`},
		{"pending_recorded_model", `ALTER TABLE task_session_notices ADD COLUMN pending_recorded_model TEXT NOT NULL DEFAULT ''`},
	} {
		exists, err := db.ColumnExistsContext(r.migrationContext(), r.db, "task_session_notices", column.name)
		if err != nil {
			return fmt.Errorf("inspect session notice column %s: %w", column.name, err)
		}
		if !exists {
			if err := r.migrate.Apply("task_session_notices."+column.name, column.sql); err != nil {
				return fmt.Errorf("add session notice column %s: %w", column.name, err)
			}
		}
	}
	if err := r.migrate.Apply("task_session_notices.backfill_copilot", `
		INSERT INTO task_session_notices(session_id, `+sessionNoticeColumns+`)
		SELECT id, '`+copilotManagedPluginsNoticeKey+`',
		       '`+streams.SessionNoticeCopilotAgent+`', '`+streams.SessionNoticeManagedPlugins+`',
		       'warning', '', '', copilot_managed_plugins_warning_at, 0
		FROM task_sessions WHERE copilot_managed_plugins_warning_at IS NOT NULL
		ON CONFLICT (session_id, notice_key) DO NOTHING
	`); err != nil {
		return fmt.Errorf("backfill managed plugin notices: %w", err)
	}
	// A pending row belongs to the startup attempt that wrote it. After a
	// backend restart no live attempt can resolve it, so expose it once for the
	// surviving session before any hydration read.
	if err := r.recoverPendingSessionNotices(); err != nil {
		return err
	}
	return nil
}

func (r *Repository) recoverPendingSessionNotices() error {
	if err := r.migrate.Apply("task_session_notices.recover_pending", `
		UPDATE task_session_notices
		SET visibility = '`+sessionNoticeVisibilityVisible+`', pending_attempt = ''
		WHERE visibility = '`+sessionNoticeVisibilityPending+`'
	`); err != nil {
		return fmt.Errorf("recover pending session notices: %w", err)
	}
	return nil
}

func (r *Repository) ListTaskSessionNotices(ctx context.Context, sessionID string) ([]models.SessionNotice, error) {
	var notices []models.SessionNotice
	err := r.ro.SelectContext(ctx, &notices, r.ro.Rebind(`
		SELECT `+sessionNoticeColumns+` FROM task_session_notices
		WHERE session_id = ? AND visibility = '`+sessionNoticeVisibilityVisible+`'
		ORDER BY first_at, notice_key`), sessionID)
	return notices, err
}

func (r *Repository) ListTaskSessionNoticesBySession(ctx context.Context, sessionIDs []string) (map[string][]models.SessionNotice, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	query, args, err := sqlx.In(`SELECT session_id, `+sessionNoticeColumns+` FROM task_session_notices
		WHERE session_id IN (?) AND visibility = '`+sessionNoticeVisibilityVisible+`'
		ORDER BY session_id, first_at, notice_key`, sessionIDs)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		SessionID string `db:"session_id"`
		models.SessionNotice
	}
	if err := r.ro.SelectContext(ctx, &rows, r.ro.Rebind(query), args...); err != nil {
		return nil, err
	}
	notices := make(map[string][]models.SessionNotice)
	for _, row := range rows {
		notices[row.SessionID] = append(notices[row.SessionID], row.SessionNotice)
	}
	return notices, nil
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
	if event.SessionNotice == nil {
		return streams.SessionNotice{}, nil
	}
	return *event.SessionNotice, nil
}

func (r *Repository) projectSessionNoticeTx(
	ctx context.Context,
	tx *sqlx.Tx,
	stored models.AgentDeliveryEvent,
	decision models.SessionNoticeVisibilityDecision,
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
		result, err = r.putSessionNoticeTx(ctx, tx, stored.SessionID, proofKey, notice, stored.ReceivedAt, decision)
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
		return "condition:" + notice.AgentType + ":" + notice.Condition
	}
	return fmt.Sprintf("receipt:%s:%019d", streamID, sequence)
}

func (r *Repository) putSessionNoticeTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID, key string,
	notice streams.SessionNotice,
	at time.Time,
	decision models.SessionNoticeVisibilityDecision,
) (models.SessionNoticeProjection, error) {
	var projection models.SessionNoticeProjection
	visibility, attemptKey, recordedModel := sessionNoticeVisibilityFor(decision)
	var row struct {
		models.SessionNotice
		Visibility string `db:"visibility"`
	}
	err := tx.GetContext(ctx, &row, r.db.Rebind(`
		INSERT INTO task_session_notices (session_id, `+sessionNoticeColumns+`, `+sessionNoticeInternalColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?)
		ON CONFLICT (session_id, notice_key) DO UPDATE SET
		    severity = EXCLUDED.severity, title = EXCLUDED.title,
		    description = EXCLUDED.description, revision = task_session_notices.revision + 1
		WHERE task_session_notices.condition = '`+streams.SessionNoticeSkillBudget+`'
		  AND task_session_notices.description <> EXCLUDED.description
		RETURNING `+sessionNoticeColumns+`, visibility`),
		sessionID, key, notice.AgentType, notice.Condition, notice.Severity,
		notice.Title, notice.Description, at.UTC(), visibility, attemptKey, recordedModel)
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.GetContext(ctx, &row, r.db.Rebind(`
			SELECT `+sessionNoticeColumns+`, visibility FROM task_session_notices
			WHERE session_id = ? AND notice_key = ?`), sessionID, key)
		projection.Notice = row.SessionNotice
		return projection, err
	}
	if err != nil {
		return projection, err
	}
	projection.Notice = row.SessionNotice
	projection.Changed = row.Visibility == sessionNoticeVisibilityVisible
	projection.Withheld = !projection.Changed
	if notice.Condition == streams.SessionNoticeManagedPlugins {
		_, err = tx.ExecContext(ctx, r.db.Rebind(`
			UPDATE task_sessions SET copilot_managed_plugins_warning_at = ? WHERE id = ?`),
			projection.Notice.FirstAt, sessionID)
	}
	return projection, err
}

func sessionNoticeVisibilityFor(decision models.SessionNoticeVisibilityDecision) (visibility, attemptKey, recordedModel string) {
	switch {
	case decision.Suppress:
		return sessionNoticeSuppressed, decision.AttemptKey, decision.RecordedModel
	case decision.Pending:
		return sessionNoticeVisibilityPending, decision.AttemptKey, decision.RecordedModel
	default:
		return sessionNoticeVisibilityVisible, "", ""
	}
}

// ResolveSessionNoticeAttempt makes every pending notice for one startup
// attempt visible unless the provider recorded the confirmed model. The update
// is idempotent and keeps the original receipt text and timestamp.
func (r *Repository) ResolveSessionNoticeAttempt(
	ctx context.Context,
	sessionID, attemptKey, requestedModel, confirmedModel string,
) ([]models.SessionNotice, error) {
	if sessionID == "" || attemptKey == "" {
		return nil, nil
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), sessionID); err != nil {
		return nil, err
	}
	hideModel := ""
	if requestedModel != "" && requestedModel == confirmedModel {
		hideModel = confirmedModel
	}
	rows, err := tx.QueryxContext(ctx, r.db.Rebind(`
		UPDATE task_session_notices
		SET visibility = CASE
		        WHEN ? <> '' AND pending_recorded_model = ? THEN '`+sessionNoticeSuppressed+`'
		        ELSE '`+sessionNoticeVisibilityVisible+`'
		    END,
		    pending_attempt = ''
		WHERE session_id = ? AND visibility = '`+sessionNoticeVisibilityPending+`' AND pending_attempt = ?
		RETURNING `+sessionNoticeColumns+`, visibility`),
		hideModel, hideModel, sessionID, attemptKey)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	exposed := make([]models.SessionNotice, 0)
	for rows.Next() {
		var notice models.SessionNotice
		var visibility string
		if err := rows.Scan(&notice.Key, &notice.AgentType, &notice.Condition, &notice.Severity,
			&notice.Title, &notice.Description, &notice.FirstAt, &notice.Revision, &visibility); err != nil {
			return nil, err
		}
		if visibility == sessionNoticeVisibilityVisible {
			exposed = append(exposed, notice)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return exposed, nil
}

func (r *Repository) recordLegacyManagedPluginsNotice(
	ctx context.Context,
	sessionID string,
	at time.Time,
) (models.SessionNoticeProjection, error) {
	var result models.SessionNoticeProjection
	if sessionID == "" {
		return result, fmt.Errorf("%w: empty session id", models.ErrTaskSessionNotFound)
	}
	if at.IsZero() {
		return result, fmt.Errorf("invalid session notice receipt time")
	}
	notice := streams.SessionNotice{
		AgentType: streams.SessionNoticeCopilotAgent,
		Condition: streams.SessionNoticeManagedPlugins,
		Severity:  streams.SessionNoticeWarning,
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
	result, err = r.putSessionNoticeTx(ctx, tx, sessionID, copilotManagedPluginsNoticeKey, notice, at,
		models.SessionNoticeVisibilityDecision{})
	if err != nil {
		return models.SessionNoticeProjection{}, err
	}
	if err := tx.Commit(); err != nil {
		return models.SessionNoticeProjection{}, err
	}
	return result, nil
}
