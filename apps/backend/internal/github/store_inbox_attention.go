package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	"github.com/kandev/kandev/internal/db/dialect"
)

var errInboxCursor = errors.New("invalid PR attention cursor")

func decodeInboxCursor(raw, workspace string) (inboxAttentionCursor, error) {
	var cursor inboxAttentionCursor
	if raw == "" {
		return cursor, nil
	}
	if len(raw) > 4096 {
		return cursor, errInboxCursor
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || json.Unmarshal(data, &cursor) != nil || cursor.WorkspaceID != workspace || cursor.ID == "" || cursor.TaskID == "" {
		return cursor, errInboxCursor
	}
	return cursor, nil
}

func encodeInboxCursor(workspace string, pr *TaskPR) string {
	data, _ := json.Marshal(inboxAttentionCursor{workspace, pr.TaskID, pr.GitHubHost, pr.Owner, pr.Repo, pr.PRNumber, pr.ID})
	return base64.RawURLEncoding.EncodeToString(data)
}

// listInboxCandidates is an association-bounded local read; it never starts provider work.
func (s *Store) listInboxCandidates(ctx context.Context, workspace string, cursor inboxAttentionCursor, limit int) ([]*TaskPR, error) {
	return s.listInboxCandidatesFiltered(ctx, workspace, cursor, limit, nil, nil)
}

func (s *Store) listInboxCandidatesFiltered(
	ctx context.Context,
	workspace string,
	cursor inboxAttentionCursor,
	limit int,
	includeTaskIDs, excludeTaskIDs []string,
) ([]*TaskPR, error) {
	fields := []string{"task_id", "github_host", "owner", "repo", "pr_number", "id"}
	ordered := make([]string, len(fields))
	for i, field := range fields {
		ordered[i] = field
		if field != "pr_number" {
			ordered[i] = dialect.ByteOrderedText(s.ro.DriverName(), field)
		}
	}
	query := `SELECT ` + taskPRColumns + ` FROM github_task_prs WHERE workspace_id = ? AND detached_at IS NULL AND state = 'open'`
	args := []any{workspace}
	if len(includeTaskIDs) > 0 {
		query += ` AND task_id IN (` + inboxTaskIDPlaceholders(len(includeTaskIDs)) + `)`
		args = append(args, stringArgs(includeTaskIDs)...)
	}
	if len(excludeTaskIDs) > 0 {
		query += ` AND task_id NOT IN (` + inboxTaskIDPlaceholders(len(excludeTaskIDs)) + `)`
		args = append(args, stringArgs(excludeTaskIDs)...)
	}
	if cursor.ID != "" {
		query += ` AND (` + strings.Join(ordered, ",") + `) > (?, ?, ?, ?, ?, ?)`
		args = append(args, cursor.TaskID, cursor.Host, cursor.Owner, cursor.Repo, cursor.Number, cursor.ID)
	}
	query += ` ORDER BY ` + strings.Join(ordered, ",")
	if limit > 0 {
		query += ` LIMIT ?`
		args = append(args, limit)
	}
	var rows []*TaskPR
	if err := s.ro.SelectContext(ctx, &rows, s.ro.Rebind(query), args...); err != nil {
		return nil, err
	}
	for _, pr := range rows {
		if err := hydrateTaskPRMetadata(pr); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

func inboxTaskIDPlaceholders(count int) string {
	return strings.TrimSuffix(strings.Repeat("?,", count), ",")
}

func stringArgs(values []string) []any {
	args := make([]any, len(values))
	for i, value := range values {
		args[i] = value
	}
	return args
}
