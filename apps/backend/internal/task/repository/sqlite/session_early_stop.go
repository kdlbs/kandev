package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
)

// CompareAndSwapWorkflowEarlyStop replaces the current early-stop record while
// preserving unrelated session metadata. A nil expected value means the key
// must not exist yet.
func (r *Repository) CompareAndSwapWorkflowEarlyStop(
	ctx context.Context,
	sessionID string,
	expected, next *models.WorkflowEarlyStopRecord,
) (bool, error) {
	if next == nil {
		return false, fmt.Errorf("next early-stop record is required")
	}
	if expected == nil {
		return r.SetSessionMetadataKeyIfAbsent(ctx, sessionID, models.SessionMetaKeyWorkflowEarlyStop, next)
	}
	return r.SetSessionMetadataKeyIfJSONValue(
		ctx, sessionID, models.SessionMetaKeyWorkflowEarlyStop, expected, next,
	)
}

// ListWorkflowEarlyStopRecipients returns sessions messaged by senderSessionID
// during the exact turn interval. The sender identity is carried in message
// metadata so completed and still-queued peer deliveries share one read path.
func (r *Repository) ListWorkflowEarlyStopRecipients(
	ctx context.Context,
	senderSessionID string,
	startedAt, completedAt time.Time,
) ([]models.WorkflowEarlyStopRecipient, error) {
	if senderSessionID == "" || startedAt.IsZero() || completedAt.IsZero() || completedAt.Before(startedAt) {
		return nil, nil
	}
	metadataSender := `json_extract(CASE WHEN m.metadata IS NULL OR m.metadata = 'null' OR m.metadata = '' THEN '{}' ELSE m.metadata END, '$.sender_session_id')`
	if dialect.IsPostgres(r.db.DriverName()) {
		metadataSender = `jsonb_extract_path_text(CASE WHEN m.metadata IS NULL OR m.metadata = 'null' OR m.metadata = '' THEN '{}'::jsonb ELSE m.metadata::jsonb END, 'sender_session_id')`
	}
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT DISTINCT COALESCE(NULLIF(m.task_id, ''), s.task_id), m.task_session_id
		FROM task_session_messages m
		LEFT JOIN task_sessions s ON s.id = m.task_session_id
		WHERE m.author_type = ? AND m.created_at >= ? AND m.created_at <= ?
		  AND `+metadataSender+` = ?
	`), models.MessageAuthorUser, startedAt, completedAt, senderSessionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var recipients []models.WorkflowEarlyStopRecipient
	for rows.Next() {
		var recipient models.WorkflowEarlyStopRecipient
		if err := rows.Scan(&recipient.TaskID, &recipient.SessionID); err != nil {
			return nil, err
		}
		recipients = append(recipients, recipient)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return recipients, nil
}

// HasDirectUserMessageAfter reports whether the session received a direct user
// prompt after the stopped turn. Peer messages are excluded by their sender
// session metadata.
func (r *Repository) HasDirectUserMessageAfter(
	ctx context.Context,
	sessionID string,
	completedAt time.Time,
) (bool, error) {
	if sessionID == "" || completedAt.IsZero() {
		return false, nil
	}
	directUserInput := `json_extract(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, '$.` + models.MessageMetaKeyDirectUserInput + `') = 1`
	if dialect.IsPostgres(r.db.DriverName()) {
		directUserInput = `jsonb_extract_path_text(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, '` + models.MessageMetaKeyDirectUserInput + `') = 'true'`
	}
	var found bool
	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT EXISTS (
			SELECT 1 FROM task_session_messages
			WHERE task_session_id = ? AND author_type = ? AND created_at > ?
			  AND `+directUserInput+`
		)
	`), sessionID, models.MessageAuthorUser, completedAt).Scan(&found)
	return found, err
}

// WorkflowEarlyStopTurnInterval reads the immutable timing used to associate
// outbound messages with their stopped source turn.
func (r *Repository) WorkflowEarlyStopTurnInterval(
	ctx context.Context,
	turnID string,
) (startedAt time.Time, completedAt time.Time, found bool, err error) {
	var completed sql.NullTime
	err = r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT started_at, completed_at FROM task_session_turns WHERE id = ?
	`), turnID).Scan(&startedAt, &completed)
	if err == sql.ErrNoRows {
		return time.Time{}, time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, time.Time{}, false, err
	}
	if !completed.Valid {
		return startedAt, time.Time{}, false, nil
	}
	return startedAt, completed.Time, true, nil
}
