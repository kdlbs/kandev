package linear

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	executoridentity "github.com/kdlbs/kandev/apps/backend/internal/executors/identity"
	"time"

	"github.com/google/uuid"
)

// issueWatchRow mirrors IssueWatch but stores the filter as a raw JSON string
// the way SQLite holds it. The store marshals/unmarshals at this boundary so
// service callers see a typed SearchFilter and never have to think about JSON.
type issueWatchRow struct {
	CreatedByUserID     string        `db:"created_by_user_id"`
	ID                  string        `db:"id"`
	WorkspaceID         string        `db:"workspace_id"`
	WorkflowID          string        `db:"workflow_id"`
	WorkflowStepID      string        `db:"workflow_step_id"`
	RepositoryID        string        `db:"repository_id"`
	BaseBranch          string        `db:"base_branch"`
	FilterJSON          string        `db:"filter_json"`
	AgentProfileID      string        `db:"agent_profile_id"`
	ExecutorProfileID   string        `db:"executor_profile_id"`
	Prompt              string        `db:"prompt"`
	Enabled             bool          `db:"enabled"`
	PollIntervalSeconds int           `db:"poll_interval_seconds"`
	MaxInflightTasks    sql.NullInt64 `db:"max_inflight_tasks"`
	SortBy              string        `db:"sort_by"`
	LastPolledAt        *time.Time    `db:"last_polled_at"`
	LastError           string        `db:"last_error"`
	LastErrorAt         *time.Time    `db:"last_error_at"`
	CreatedAt           time.Time     `db:"created_at"`
	UpdatedAt           time.Time     `db:"updated_at"`
}

func (r *issueWatchRow) toIssueWatch() (*IssueWatch, error) {
	var filter SearchFilter
	if r.FilterJSON != "" {
		if err := json.Unmarshal([]byte(r.FilterJSON), &filter); err != nil {
			return nil, fmt.Errorf("decode filter: %w", err)
		}
	}
	var maxInflight *int
	if r.MaxInflightTasks.Valid {
		v := int(r.MaxInflightTasks.Int64)
		maxInflight = &v
	}
	return &IssueWatch{
		CreatedByUserID:     r.CreatedByUserID,
		ID:                  r.ID,
		WorkspaceID:         r.WorkspaceID,
		WorkflowID:          r.WorkflowID,
		WorkflowStepID:      r.WorkflowStepID,
		RepositoryID:        r.RepositoryID,
		BaseBranch:          r.BaseBranch,
		Filter:              filter,
		AgentProfileID:      r.AgentProfileID,
		ExecutorProfileID:   r.ExecutorProfileID,
		Prompt:              r.Prompt,
		Enabled:             r.Enabled,
		PollIntervalSeconds: r.PollIntervalSeconds,
		MaxInflightTasks:    maxInflight,
		SortBy:              IssueSortBy(r.SortBy),
		LastPolledAt:        r.LastPolledAt,
		LastError:           r.LastError,
		LastErrorAt:         r.LastErrorAt,
		CreatedAt:           r.CreatedAt,
		UpdatedAt:           r.UpdatedAt,
	}, nil
}

func encodeFilter(f SearchFilter) (string, error) {
	b, err := json.Marshal(f)
	if err != nil {
		return "", fmt.Errorf("encode filter: %w", err)
	}
	return string(b), nil
}

// issueWatchInsertColumns lists the writable column names in row-insert order.
// SELECTs use issueWatchSelectColumns which wraps the nullable last_error in
// COALESCE so older databases (pre-self-heal migration) read back as empty
// strings rather than NULL.
const issueWatchInsertColumns = `created_by_user_id, id, workspace_id, workflow_id, workflow_step_id,
	repository_id, base_branch, filter_json,
	agent_profile_id, executor_profile_id, prompt, enabled,
	poll_interval_seconds, max_inflight_tasks, sort_by, last_polled_at,
	last_error, last_error_at,
	created_at, updated_at`

const issueWatchSelectColumns = `created_by_user_id, id, workspace_id, workflow_id, workflow_step_id,
	COALESCE(repository_id, '') AS repository_id, COALESCE(base_branch, '') AS base_branch, filter_json,
	agent_profile_id, executor_profile_id, prompt, enabled,
	poll_interval_seconds, max_inflight_tasks, sort_by, last_polled_at,
	COALESCE(last_error, '') AS last_error, last_error_at,
	created_at, updated_at`

// CreateIssueWatch persists a new issue watch row. ID and timestamps are
// assigned here so callers can pass a partially-populated struct.
func (s *Store) CreateIssueWatch(ctx context.Context, w *IssueWatch) error {
	w.CreatedByUserID = executoridentity.CreatorUserID(ctx)
	if w.ID == "" {
		w.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	w.CreatedAt = now
	w.UpdatedAt = now
	if w.PollIntervalSeconds <= 0 {
		w.PollIntervalSeconds = DefaultIssueWatchPollInterval
	}
	filterJSON, err := encodeFilter(w.Filter)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, s.db.Rebind(`
		INSERT INTO linear_issue_watches (`+issueWatchInsertColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`), w.CreatedByUserID,
		w.ID, w.WorkspaceID, w.WorkflowID, w.WorkflowStepID,
		w.RepositoryID, w.BaseBranch, filterJSON,
		w.AgentProfileID, w.ExecutorProfileID, w.Prompt, w.Enabled,
		w.PollIntervalSeconds, nullableInt(w.MaxInflightTasks), string(w.SortBy), w.LastPolledAt,
		w.LastError, w.LastErrorAt,
		w.CreatedAt, w.UpdatedAt)
	return err
}

// nullableInt converts a *int into a value suitable for a nullable SQL column.
// A nil pointer becomes a SQL NULL; a non-nil pointer becomes the underlying
// int. Used for max_inflight_tasks where NULL means "uncapped".
func nullableInt(v *int) interface{} {
	if v == nil {
		return nil
	}
	return *v
}

// GetIssueWatch returns a single watch by ID, or nil when no row matches.
func (s *Store) GetIssueWatch(ctx context.Context, id string) (*IssueWatch, error) {
	var row issueWatchRow
	err := s.ro.GetContext(ctx, &row, s.ro.Rebind(
		`SELECT `+issueWatchSelectColumns+` FROM linear_issue_watches WHERE id = ?`), id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return row.toIssueWatch()
}

// ListIssueWatches returns all watches configured for a workspace.
func (s *Store) ListIssueWatches(ctx context.Context, workspaceID string) ([]*IssueWatch, error) {
	var rows []issueWatchRow
	err := s.ro.SelectContext(ctx, &rows, s.ro.Rebind(
		`SELECT `+issueWatchSelectColumns+` FROM linear_issue_watches
		 WHERE workspace_id = ? ORDER BY created_at`), workspaceID)
	if err != nil {
		return nil, err
	}
	return materializeWatches(rows)
}

// ListAllIssueWatches returns every watch across all workspaces.
func (s *Store) ListAllIssueWatches(ctx context.Context) ([]*IssueWatch, error) {
	var rows []issueWatchRow
	err := s.ro.SelectContext(ctx, &rows, s.ro.Rebind(
		`SELECT `+issueWatchSelectColumns+` FROM linear_issue_watches ORDER BY workspace_id, created_at`))
	if err != nil {
		return nil, err
	}
	return materializeWatches(rows)
}

// ListEnabledIssueWatches returns every enabled watch across all workspaces,
// used by the poller to decide what to query each tick.
func (s *Store) ListEnabledIssueWatches(ctx context.Context) ([]*IssueWatch, error) {
	var rows []issueWatchRow
	err := s.ro.SelectContext(ctx, &rows, s.ro.Rebind(
		`SELECT `+issueWatchSelectColumns+` FROM linear_issue_watches
		 WHERE enabled = TRUE ORDER BY created_at`))
	if err != nil {
		return nil, err
	}
	return materializeWatches(rows)
}

func materializeWatches(rows []issueWatchRow) ([]*IssueWatch, error) {
	out := make([]*IssueWatch, 0, len(rows))
	for i := range rows {
		w, err := rows[i].toIssueWatch()
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, nil
}

// UpdateIssueWatch overwrites the mutable fields of an existing watch row.
// updated_at is bumped automatically; last_polled_at is preserved unless the
// caller explicitly sets it.
func (s *Store) UpdateIssueWatch(ctx context.Context, w *IssueWatch) error {
	w.UpdatedAt = time.Now().UTC()
	if w.PollIntervalSeconds <= 0 {
		w.PollIntervalSeconds = DefaultIssueWatchPollInterval
	}
	filterJSON, err := encodeFilter(w.Filter)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, s.db.Rebind(`
		UPDATE linear_issue_watches SET workflow_id = ?, workflow_step_id = ?,
			repository_id = ?, base_branch = ?, filter_json = ?,
			agent_profile_id = ?, executor_profile_id = ?, prompt = ?,
			enabled = ?, poll_interval_seconds = ?, max_inflight_tasks = ?,
			sort_by = ?, last_polled_at = ?, updated_at = ?, poll_revision = poll_revision + 1
		WHERE id = ?`),
		w.WorkflowID, w.WorkflowStepID,
		w.RepositoryID, w.BaseBranch, filterJSON,
		w.AgentProfileID, w.ExecutorProfileID, w.Prompt,
		w.Enabled, w.PollIntervalSeconds, nullableInt(w.MaxInflightTasks),
		string(w.SortBy), w.LastPolledAt, w.UpdatedAt, w.ID)
	return err
}

// UpdateIssueWatchLastPolled stamps the last-polled timestamp without touching
// the rest of the row.
func (s *Store) UpdateIssueWatchLastPolled(ctx context.Context, id string, t time.Time) error {
	return s.updateIssueWatchLastPolled(ctx, id, t, 0)
}

func (s *Store) updateIssueWatchLastPolled(ctx context.Context, id string, t time.Time, revision int64) error {
	query := `UPDATE linear_issue_watches SET last_polled_at = ?, updated_at = ? WHERE id = ?`
	args := []any{t, time.Now().UTC(), id}
	if revision != 0 {
		query += ` AND poll_revision = ?`
		args = append(args, revision)
	}
	_, err := s.db.ExecContext(ctx, s.db.Rebind(query), args...)
	return err
}

// DisableIssueWatchWithError is the self-heal write: it disables the watch
// and stamps a human-readable cause + timestamp so the settings UI can show
// a "disabled because ..." banner. Called by the orchestrator dispatch
// pipeline when the watcher's bound agent profile is detected as
// soft-deleted (see internal/agent/runtime/lifecycle/profile_resolver.go).
func (s *Store) DisableIssueWatchWithError(ctx context.Context, id, cause string) error {
	now := time.Now().UTC()
	_, err := s.db.ExecContext(ctx, s.db.Rebind(
		`UPDATE linear_issue_watches
		   SET enabled = FALSE, last_error = ?, last_error_at = ?, updated_at = ?, poll_revision = poll_revision + 1
		 WHERE id = ?`),
		cause, now, now, id)
	return err
}

// DeleteIssueWatch removes a watch and its dedup rows in a single transaction.
// The explicit child DELETE guards older databases where foreign_keys may not
// have been enabled at attach time.
func (s *Store) DeleteIssueWatch(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// Lock the parent before child rows, as pending poll commits and resets do.
	if _, err := tx.ExecContext(ctx, s.db.Rebind(`DELETE FROM linear_issue_watches WHERE id = ?`), id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.db.Rebind(`DELETE FROM linear_issue_watch_tasks WHERE issue_watch_id = ?`), id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.db.Rebind(`DELETE FROM linear_issue_watch_pending_issues WHERE issue_watch_id = ?`), id); err != nil {
		return err
	}
	return tx.Commit()
}

// ReserveIssueWatchTask atomically claims a slot for a (watch, issue) pair via
// INSERT OR IGNORE. Returns true when this caller won the race and should
// proceed to create the task.
func (s *Store) ReserveIssueWatchTask(ctx context.Context, watchID, identifier, issueURL string) (bool, error) {
	res, err := s.db.ExecContext(ctx, s.db.Rebind(`
		INSERT INTO linear_issue_watch_tasks (id, issue_watch_id, issue_identifier, issue_url, task_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(issue_watch_id, issue_identifier) DO NOTHING`),
		uuid.New().String(), watchID, identifier, issueURL, "", time.Now().UTC())
	if err != nil {
		return false, err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return rows == 1, nil
}

// AssignIssueWatchTaskID stamps the created task ID onto a previously-reserved
// dedup row.
func (s *Store) AssignIssueWatchTaskID(ctx context.Context, watchID, identifier, taskID string) error {
	res, err := s.db.ExecContext(ctx, s.db.Rebind(`
		UPDATE linear_issue_watch_tasks SET task_id = ?
		WHERE issue_watch_id = ? AND issue_identifier = ?`),
		taskID, watchID, identifier)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("assign task ID: reservation row not found for watch=%s issue=%s", watchID, identifier)
	}
	return nil
}

// ReleaseIssueWatchTask drops a reservation so the next poll can retry. Used
// when task creation fails after a successful reserve.
func (s *Store) ReleaseIssueWatchTask(ctx context.Context, watchID, identifier string) error {
	_, err := s.db.ExecContext(ctx, s.db.Rebind(
		`DELETE FROM linear_issue_watch_tasks WHERE issue_watch_id = ? AND issue_identifier = ?`),
		watchID, identifier)
	return err
}

// listIssueWatchReservations maps every reserved identifier to whether its task ID is recorded.
func (s *Store) listIssueWatchReservations(ctx context.Context, watchID string) (map[string]bool, error) {
	var rows []struct {
		Identifier string `db:"issue_identifier"`
		TaskID     string `db:"task_id"`
	}
	err := s.ro.SelectContext(ctx, &rows, s.ro.Rebind(
		`SELECT issue_identifier, task_id FROM linear_issue_watch_tasks WHERE issue_watch_id = ?`), watchID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(rows))
	for _, row := range rows {
		out[row.Identifier] = row.TaskID != ""
	}
	return out, nil
}

// ListIssueWatchTaskIDs returns every task_id recorded against a watch,
// including the empty-string sentinel reservations that never completed.
// Used by the reset flow to enumerate the tasks to cascade-delete.
func (s *Store) ListIssueWatchTaskIDs(ctx context.Context, watchID string) ([]string, error) {
	var ids []string
	err := s.ro.SelectContext(ctx, &ids, s.ro.Rebind(
		`SELECT task_id FROM linear_issue_watch_tasks WHERE issue_watch_id = ?`), watchID)
	return ids, err
}

// ResetIssueWatchState wipes the watch's dedup rows and nulls its
// last_polled_at in one transaction. Used by the reset flow after the
// cascade-delete loop so the next poll re-imports every currently-matching
// issue as if the watch were freshly created.
func (s *Store) ResetIssueWatchState(ctx context.Context, watchID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, s.db.Rebind(
		`UPDATE linear_issue_watches
		SET last_polled_at = NULL, updated_at = ?, poll_revision = poll_revision + 1
		WHERE id = ?`), time.Now().UTC(), watchID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.db.Rebind(
		`DELETE FROM linear_issue_watch_tasks WHERE issue_watch_id = ?`), watchID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.db.Rebind(
		`DELETE FROM linear_issue_watch_pending_issues WHERE issue_watch_id = ?`), watchID); err != nil {
		return err
	}
	return tx.Commit()
}

// ListPendingIssueIDs returns the Linear issue IDs a blocker-aware watch has
// matched but not yet started.
func (s *Store) ListPendingIssueIDs(ctx context.Context, watchID string) ([]string, error) {
	var ids []string
	err := s.ro.SelectContext(ctx, &ids, s.ro.Rebind(
		`SELECT issue_id FROM linear_issue_watch_pending_issues WHERE issue_watch_id = ? ORDER BY issue_id`), watchID)
	return ids, err
}

func (s *Store) issueWatchPollRevision(ctx context.Context, watchID string) (int64, error) {
	var revision int64
	err := s.ro.GetContext(ctx, &revision, s.ro.Rebind(
		`SELECT poll_revision FROM linear_issue_watches WHERE id = ?`), watchID)
	return revision, err
}

// replacePendingIssueIDs commits a poll only if its watch revision is still current.
func (s *Store) replacePendingIssueIDs(ctx context.Context, watchID string, revision int64, ids []string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, s.db.Rebind(`
		UPDATE linear_issue_watches SET poll_revision = poll_revision + 1
		WHERE id = ? AND poll_revision = ?`), watchID, revision)
	if err != nil {
		return false, err
	}
	updated, err := result.RowsAffected()
	if err != nil || updated == 0 {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, s.db.Rebind(
		`DELETE FROM linear_issue_watch_pending_issues WHERE issue_watch_id = ?`), watchID); err != nil {
		return false, err
	}
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, s.db.Rebind(`
			INSERT INTO linear_issue_watch_pending_issues (issue_watch_id, issue_id) VALUES (?, ?)
			ON CONFLICT(issue_watch_id, issue_id) DO NOTHING`), watchID, id); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
