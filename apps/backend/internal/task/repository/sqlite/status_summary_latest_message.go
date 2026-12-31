package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/statussummary"
)

const (
	// latestMessageTailLimit is the first batched read's per-session row limit.
	// The newest candidate nearly always has text; only a session whose newest
	// rows are all rejected continues with the paged walk. The limit leaves room
	// for a bundle of questions and the text that is stored after it.
	latestMessageTailLimit = 8
	latestMessageWalkLimit = 64
	// latestMessageTailParams is the bind parameters one session adds to a tail
	// query: session id, three walk bounds, and the row limit.
	latestMessageTailParams = 5
)

// SetLatestMessageEnabled turns latest-message previews on. It is configured
// before serving requests. While it is off no preview is read from messages,
// and one that an earlier run stored is not returned.
func (r *Repository) SetLatestMessageEnabled(enabled bool) {
	r.latestMessageEnabled = enabled
}

// LatestMessageEnabled reports whether latest-message previews are on.
func (r *Repository) LatestMessageEnabled() bool { return r.latestMessageEnabled }

// LoadTaskStatusSummaryLatestMessages returns, per task, the newest previewable
// agent message of each of its sessions, and the newest question among the rows
// read for it. A session without a message is absent. The
// result is nil while previews are off, which callers read as unobserved.
func (r *Repository) LoadTaskStatusSummaryLatestMessages(
	ctx context.Context,
	taskIDs []string,
) (map[string]map[string]statussummary.SessionLatestMessages, error) {
	if !r.latestMessageEnabled {
		return nil, nil
	}
	result := make(map[string]map[string]statussummary.SessionLatestMessages, len(taskIDs))
	taskBySession, err := r.loadSessionTaskIDs(ctx, taskIDs)
	if err != nil {
		return nil, err
	}
	positions := make(map[string]unreadPosition, len(taskBySession))
	for sessionID := range taskBySession {
		positions[sessionID] = unreadPosition{}
	}
	for limit := latestMessageTailLimit; len(positions) > 0; limit = latestMessageWalkLimit {
		found, next, err := r.loadLatestMessagePage(ctx, positions, limit)
		if err != nil {
			return nil, err
		}
		for sessionID, messages := range found {
			taskID := taskBySession[sessionID]
			if result[taskID] == nil {
				result[taskID] = make(map[string]statussummary.SessionLatestMessages)
			}
			result[taskID][sessionID] = messages
		}
		positions = next
	}
	if err := r.loadPendingLatestQuestions(ctx, taskIDs, taskBySession, result); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *Repository) loadPendingLatestQuestions(
	ctx context.Context,
	taskIDs []string,
	taskBySession map[string]string,
	result map[string]map[string]statussummary.SessionLatestMessages,
) error {
	for _, taskID := range taskIDs {
		for sessionID, messages := range result[taskID] {
			messages.Question = statussummary.LatestMessageSummary{}
			result[taskID][sessionID] = messages
		}
	}
	filter := models.PendingInteractionFilter{Kinds: []string{string(models.InteractionKindClarification)}}
	for _, chunk := range chunkIDs(taskIDs, sqliteMaxHostParams) {
		filter.TaskIDs = chunk
		questions, err := r.ListPendingInteractions(ctx, filter)
		if err != nil {
			return fmt.Errorf("load pending latest-message questions: %w", err)
		}
		for _, question := range questions {
			if question == nil {
				continue
			}
			preview := statussummary.LatestMessageFromSourceWithUpdatedAt(
				question.TaskSessionID, question.ID, string(question.AuthorType), string(question.Type),
				question.Content, question.Metadata, question.CreatedAt, question.UpdatedAt)
			if preview == nil {
				continue
			}
			taskID := taskBySession[question.TaskSessionID]
			if taskID == "" {
				continue
			}
			if result[taskID] == nil {
				result[taskID] = make(map[string]statussummary.SessionLatestMessages)
			}
			messages := result[taskID][question.TaskSessionID]
			messages.Question = *preview
			result[taskID][question.TaskSessionID] = messages
		}
	}
	return nil
}

func (r *Repository) loadSessionTaskIDs(ctx context.Context, taskIDs []string) (map[string]string, error) {
	taskBySession := make(map[string]string)
	for _, chunk := range chunkIDs(taskIDs, sqliteMaxHostParams) {
		if err := r.loadSessionTaskIDChunk(ctx, chunk, taskBySession); err != nil {
			return nil, err
		}
	}
	return taskBySession, nil
}

func (r *Repository) loadSessionTaskIDChunk(ctx context.Context, taskIDs []string, taskBySession map[string]string) error {
	placeholders, args := buildInPlaceholders(taskIDs)
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(
		`SELECT id, task_id FROM task_sessions WHERE task_id IN (`+placeholders+`)`), args...)
	if err != nil {
		return fmt.Errorf("load sessions for latest messages: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var sessionID, taskID string
		if err := rows.Scan(&sessionID, &taskID); err != nil {
			return fmt.Errorf("scan session for latest messages: %w", err)
		}
		taskBySession[sessionID] = taskID
	}
	return rows.Err()
}

// loadLatestMessagePage reads up to limit candidate rows per session, newest
// first and strictly before the given position. It returns the previewable
// messages of each session, and the position to continue from for
// each session whose full page had none.
func (r *Repository) loadLatestMessagePage(
	ctx context.Context,
	positions map[string]unreadPosition,
	limit int,
) (map[string]statussummary.SessionLatestMessages, map[string]unreadPosition, error) {
	sessionIDs := make([]string, 0, len(positions))
	for sessionID := range positions {
		sessionIDs = append(sessionIDs, sessionID)
	}
	found := make(map[string]statussummary.SessionLatestMessages, len(positions))
	next := make(map[string]unreadPosition)
	for _, chunk := range chunkIDs(sessionIDs, sqliteMaxHostParams/latestMessageTailParams) {
		if err := r.loadLatestMessageChunk(ctx, chunk, positions, limit, found, next); err != nil {
			return nil, nil, err
		}
	}
	return found, next, nil
}

func (r *Repository) loadLatestMessageChunk(
	ctx context.Context,
	sessionIDs []string,
	positions map[string]unreadPosition,
	limit int,
	found map[string]statussummary.SessionLatestMessages,
	next map[string]unreadPosition,
) error {
	query, args := r.latestMessageQuery(sessionIDs, positions, limit)
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(query), args...)
	if err != nil {
		return fmt.Errorf("load latest messages: %w", err)
	}
	defer func() { _ = rows.Close() }()
	rowCount := make(map[string]int, len(sessionIDs))
	for rows.Next() {
		row, err := scanLatestMessageRow(rows.Scan)
		if err != nil {
			return err
		}
		rowCount[row.sessionID]++
		if row.message != nil {
			found[row.sessionID] = found[row.sessionID].Observe(*row.message, row.messageType)
			continue
		}
		if _, done := found[row.sessionID]; !done && rowCount[row.sessionID] == limit {
			next[row.sessionID] = row.position
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read latest messages: %w", err)
	}
	return nil
}

// latestMessageQuery gives each session its own LIMIT-bounded subquery, so the
// database seeks its newest agent rows in the prompt-order index instead
// of scanning the session. Only the prefix a preview can use is read.
func (r *Repository) latestMessageQuery(
	sessionIDs []string,
	positions map[string]unreadPosition,
	limit int,
) (string, []interface{}) {
	key := dialect.NormalizedMicrosecond(r.ro.DriverName(), "m.created_at")
	content := "substr(m.content, 1, " + fmt.Sprint(statussummary.LatestMessageSourceBytes) + ")"
	if r.ro.DriverName() == dialect.SQLite3 {
		content = "CAST(substr(CAST(m.content AS BLOB), 1, " +
			fmt.Sprint(statussummary.LatestMessageSourceBytes) + ") AS TEXT)"
	}
	parts := make([]string, 0, len(sessionIDs))
	args := make([]interface{}, 0, latestMessageTailParams*len(sessionIDs))
	for _, sessionID := range sessionIDs {
		args = append(args, sessionID)
		bound := ""
		if position := positions[sessionID]; position.id != "" {
			bound = `
				  AND ` + key + ` <= ?
				  AND (` + key + ` < ? OR m.id < ?)`
			args = append(args, position.key, position.key, position.id)
		}
		args = append(args, limit)
		parts = append(parts, `SELECT * FROM (
				SELECT m.task_session_id, m.id, m.author_type, m.type,
				       `+content+` AS content,
				       m.metadata, m.created_at, m.updated_at, `+key+` AS msg_key
				FROM task_session_messages m
				WHERE m.task_session_id = ?`+latestMessageCandidateFilter+bound+`
				ORDER BY `+key+` DESC, m.id DESC
				LIMIT ?
			) t`)
	}
	return `SELECT * FROM (` + strings.Join(parts, " UNION ALL ") + `) tails
			ORDER BY task_session_id, msg_key DESC, id DESC`, args
}

// latestMessageCandidateFilter excludes rows that can never supply a preview.
// It is a necessary condition of statussummary.LatestMessageFromSource, and
// its values are compile-time constants.
var latestMessageCandidateFilter = func() string {
	types := statussummary.LatestMessageCandidateTypes()
	quoted := make([]string, 0, len(types))
	for _, messageType := range types {
		quoted = append(quoted, "'"+strings.ReplaceAll(string(messageType), "'", "''")+"'")
	}
	return `
				  AND m.author_type = '` + string(models.MessageAuthorAgent) + `'
				  AND m.type IN (` + strings.Join(quoted, ", ") + `)`
}()

type latestMessageRow struct {
	sessionID   string
	messageType string
	position    unreadPosition
	message     *statussummary.LatestMessageSummary
}

func scanLatestMessageRow(scan func(...interface{}) error) (latestMessageRow, error) {
	var sessionID, id, authorType, messageType, content, metadataJSON string
	var rawCreatedAt, rawUpdatedAt, key interface{}
	if err := scan(&sessionID, &id, &authorType, &messageType, &content, &metadataJSON, &rawCreatedAt, &rawUpdatedAt, &key); err != nil {
		return latestMessageRow{}, fmt.Errorf("scan latest message: %w", err)
	}
	createdAt, err := parseTaskActivityTime(rawCreatedAt)
	if err != nil {
		return latestMessageRow{}, fmt.Errorf("parse latest message time for message %q: %w", id, err)
	}
	updatedAt, err := parseTaskActivityTime(rawUpdatedAt)
	if err != nil {
		return latestMessageRow{}, fmt.Errorf("parse latest message update time for message %q: %w", id, err)
	}
	var metadata map[string]interface{}
	if metadataJSON != "" && metadataJSON != "{}" {
		if err := json.Unmarshal([]byte(metadataJSON), &metadata); err != nil {
			return latestMessageRow{}, fmt.Errorf("decode latest message metadata for message %q: %w", id, err)
		}
	}
	return latestMessageRow{
		sessionID:   sessionID,
		messageType: messageType,
		position:    unreadPosition{key: key, id: id},
		message: statussummary.LatestMessageFromSourceWithUpdatedAt(
			sessionID, id, authorType, messageType, content, metadata, createdAt, updatedAt),
	}, nil
}
