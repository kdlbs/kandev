// Package sqlite provides SQLite-based repository implementations.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
)

const subagentMessageColumns = `id, task_session_id, task_id, turn_id, author_type, author_id, content,
	requests_input, type, metadata, created_at, updated_at, payload_digest, payload_size`

// ListSubagentChildMessages returns one newest-first page of direct child
// messages whose metadata.parent_tool_call_id equals parentToolCallID inside
// sessionID. The boolean reports whether an older page remains.
func (r *Repository) ListSubagentChildMessages(
	ctx context.Context,
	sessionID, parentToolCallID, before string,
	limit int,
) ([]*models.Message, bool, error) {
	if sessionID == "" || parentToolCallID == "" {
		return nil, false, nil
	}
	drv := r.ro.DriverName()
	createdKey := dialect.NormalizedMicrosecond(drv, "created_at")
	query := subagentChildMessagesQuery(drv)
	args := []interface{}{sessionID, parentToolCallID}
	if before != "" {
		cursorKey, err := r.subagentChildCursorKey(ctx, sessionID, parentToolCallID, before)
		if err != nil {
			return nil, false, err
		}
		bound := "?"
		if dialect.IsPostgres(drv) {
			bound = "CAST(? AS timestamp)"
		}
		query += fmt.Sprintf(" AND (%s < %s OR (%s = %s AND id < ?))", createdKey, bound, createdKey, bound)
		args = append(args, cursorKey, cursorKey, before)
	}
	query += fmt.Sprintf(" ORDER BY %s DESC, id DESC", createdKey)
	if limit > 0 {
		query += sqlLimitClause
		args = append(args, limit+1)
	}
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(query), args...)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = rows.Close() }()
	return scanSubagentMessageRows(rows, limit)
}

// Naming the index predicate lets both engines prove the partial index applies.
func subagentChildMessagesQuery(drv string) string {
	parentExpr := dialect.JSONExtract(drv, "metadata", "parent_tool_call_id")
	return `SELECT ` + subagentMessageColumns + `
		FROM task_session_messages
		WHERE task_session_id = ? AND ` + parentExpr + ` = ? AND ` + parentExpr + ` IS NOT NULL`
}

// ListSubagentParentCallIDs returns the distinct launch call IDs that own at
// least one child message inside sessionID.
func (r *Repository) ListSubagentParentCallIDs(ctx context.Context, sessionID string) ([]string, error) {
	var callIDs []string
	err := r.ro.SelectContext(ctx, &callIDs, r.ro.Rebind(subagentParentCallIDsQuery(r.ro.DriverName())), sessionID)
	return callIDs, err
}

// The range comparison excludes missing and empty values and stays indexable.
func subagentParentCallIDsQuery(drv string) string {
	parentExpr := dialect.JSONExtract(drv, "metadata", "parent_tool_call_id")
	return `SELECT DISTINCT ` + parentExpr + ` FROM task_session_messages
		WHERE task_session_id = ? AND ` + parentExpr + ` > '' AND ` + parentExpr + ` IS NOT NULL`
}

// ListSubagentWaitingCallIDs returns the distinct call IDs that hold a request
// the user must answer inside sessionID: the launch that owns the asking agent,
// or the requested call itself, which for a launch approval is the launch.
func (r *Repository) ListSubagentWaitingCallIDs(ctx context.Context, sessionID string) ([]string, error) {
	var callIDs []string
	err := r.ro.SelectContext(ctx, &callIDs, r.ro.Rebind(subagentWaitingCallIDsQuery(r.ro.DriverName())), sessionID)
	return callIDs, err
}

func subagentWaitingCallIDsQuery(drv string) string {
	parentExpr := dialect.JSONExtract(drv, "metadata", "parent_tool_call_id")
	callExpr := dialect.JSONExtract(drv, "metadata", "tool_call_id")
	ownerExpr := "COALESCE(NULLIF(" + parentExpr + ", ''), " + callExpr + ")"
	statusExpr := dialect.JSONExtract(drv, "metadata", "status")
	presentationExpr := dialect.JSONExtract(drv, "metadata", models.PermissionPresentationMetadataKey)
	return `SELECT DISTINCT ` + ownerExpr + ` FROM task_session_messages
		WHERE task_session_id = ? AND type = 'permission_request'
		  AND COALESCE(` + ownerExpr + `, '') <> ''
		  AND COALESCE(` + statusExpr + `, '') IN ('', 'pending')
		  AND COALESCE(` + presentationExpr + `, '') NOT IN ('automatic', 'unavailable')`
}

func (r *Repository) subagentChildCursorKey(
	ctx context.Context,
	sessionID, parentToolCallID, before string,
) (string, error) {
	cursor, err := r.GetMessage(ctx, before)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("%w: %s", ErrMessageNotFound, before)
		}
		return "", err
	}
	parent, _ := cursor.Metadata["parent_tool_call_id"].(string)
	if cursor.TaskSessionID != sessionID || parent != parentToolCallID {
		return "", fmt.Errorf("%w: %s", ErrMessageNotFound, before)
	}
	return r.messageCursorKey(ctx, before)
}

func scanSubagentMessageRows(rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}, limit int) ([]*models.Message, bool, error) {
	var result []*models.Message
	for rows.Next() {
		message := &models.Message{}
		var requestsInput int
		var messageType string
		var metadataJSON string
		if err := rows.Scan(
			&message.ID, &message.TaskSessionID, &message.TaskID, &message.TurnID,
			&message.AuthorType, &message.AuthorID, &message.Content, &requestsInput,
			&messageType, &metadataJSON, &message.CreatedAt, &message.UpdatedAt,
			&message.PayloadDigest, &message.PayloadSize,
		); err != nil {
			return nil, false, err
		}
		message.RequestsInput = requestsInput == 1
		message.Type = models.MessageType(messageType)
		if metadataJSON != "" && metadataJSON != "{}" {
			if err := json.Unmarshal([]byte(metadataJSON), &message.Metadata); err != nil {
				return nil, false, fmt.Errorf("failed to deserialize message metadata: %w", err)
			}
		}
		result = append(result, message)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if limit > 0 && len(result) > limit {
		return result[:limit], true, nil
	}
	return result, false, nil
}
