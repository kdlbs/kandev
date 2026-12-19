package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
)

type CleanupApplyRequest struct {
	Category string
	Scope    string
	Cutoff   time.Time
	Now      time.Time
	Items    []CleanupCandidateItem
}

type CleanupApplyResult struct {
	Applied int              `json:"applied"`
	Bytes   int64            `json:"bytes"`
	Skipped map[string]int64 `json:"skipped,omitempty"`
}

type cleanupApplyState struct {
	applied     int
	bytes       int64
	skipped     map[string]int64
	eligibility map[string]bool
}

func (s *cleanupApplyState) skip(reason string) { s.skipped[reason]++ }

func (r *Repository) cleanupApplyTaskEligible(
	ctx context.Context,
	tx *sqlx.Tx,
	req CleanupApplyRequest,
	taskID string,
	state *cleanupApplyState,
) (bool, bool, error) {
	if eligible, cached := state.eligibility[taskID]; cached {
		return eligible, false, nil
	}
	eligible, err := cleanupPreviewTaskEligible(ctx, tx, r.db.DriverName(), req.Scope, taskID, req.Cutoff)
	if err != nil {
		if isCleanupEligibilityBudget(err) {
			return false, true, nil
		}
		return false, false, err
	}
	if state.eligibility == nil {
		state.eligibility = map[string]bool{}
	}
	state.eligibility[taskID] = eligible
	return eligible, false, nil
}

// ApplyCleanupPage applies exactly the approved page identities inside the
// caller's transaction, revalidating each owner predicate before mutation.
func (r *Repository) ApplyCleanupPage(ctx context.Context, tx *sqlx.Tx, req CleanupApplyRequest) (CleanupApplyResult, error) {
	state := &cleanupApplyState{skipped: map[string]int64{}}
	if tx == nil {
		return CleanupApplyResult{}, errors.New("cleanup apply requires a transaction")
	}
	if req.Scope != "finished_or_archived" && req.Scope != "inactive" {
		return CleanupApplyResult{}, errors.New("invalid_scope")
	}
	if req.Now.IsZero() {
		req.Now = time.Now().UTC()
	}
	for _, item := range req.Items {
		if err := r.applyCleanupPageItem(ctx, tx, req, item, state); err != nil {
			return CleanupApplyResult{}, err
		}
	}
	return CleanupApplyResult{Applied: state.applied, Bytes: state.bytes, Skipped: state.skipped}, nil
}

func (r *Repository) applyCleanupPageItem(
	ctx context.Context,
	tx *sqlx.Tx,
	req CleanupApplyRequest,
	item CleanupCandidateItem,
	state *cleanupApplyState,
) error {
	if req.Category == "" || item.Category != req.Category {
		state.skip("invalid_candidate")
		return nil
	}
	if req.Category != cleanupCategoryOrphanPayloads && req.Cutoff.IsZero() {
		state.skip("invalid_candidate")
		return nil
	}
	return r.dispatchCleanupApply(ctx, tx, req, item, state)
}

func (r *Repository) dispatchCleanupApply(
	ctx context.Context,
	tx *sqlx.Tx,
	req CleanupApplyRequest,
	item CleanupCandidateItem,
	state *cleanupApplyState,
) error {
	switch req.Category {
	case cleanupCategoryToolPayloads:
		return r.applyCleanupToolPayload(ctx, tx, req, item, state)
	case cleanupCategoryHistoricalDiffs:
		return r.applyCleanupHistory(ctx, tx, req, item, state)
	case cleanupCategoryCleanupJobs:
		return r.applyCleanupJob(ctx, tx, req, item, state)
	case cleanupCategoryPlanRevisions:
		return r.applyCleanupPlan(ctx, tx, req, item, state)
	case cleanupCategoryDuplicateSnapshots:
		return r.applyCleanupSnapshot(ctx, tx, req, item, state)
	case cleanupCategoryOrphanPayloads:
		return r.applyCleanupOrphanPayload(ctx, tx, item, state)
	default:
		state.skip("unsupported_category")
		return nil
	}
}

type cleanupToolPayloadRow struct {
	ID        string `db:"id"`
	TaskID    string `db:"task_id"`
	Type      string `db:"type"`
	TaskState string `db:"task_state"`
	Metadata  string `db:"metadata"`
}

func (r *Repository) applyCleanupToolPayload(
	ctx context.Context,
	tx *sqlx.Tx,
	req CleanupApplyRequest,
	item CleanupCandidateItem,
	state *cleanupApplyState,
) error {
	if item.Category != cleanupCategoryToolPayloads || item.Owner != "messages" {
		state.skip("invalid_candidate")
		return nil
	}
	row, found, err := loadCleanupToolPayloadRow(ctx, tx, item.Key)
	if err != nil {
		return err
	}
	if !found {
		state.skip(cleanupSkipChanged)
		return nil
	}
	if cleanupToolPayloadChanged(row, item) {
		state.skip(cleanupSkipChanged)
		return nil
	}
	eligible, budget, err := r.cleanupApplyTaskEligible(ctx, tx, req, row.TaskID, state)
	if budget {
		state.skip("eligibility_budget")
		return nil
	}
	if err != nil {
		return err
	}
	if !eligible {
		state.skip("protected_tasks")
		return nil
	}
	reduced, err := models.ReduceToolPayload(row.Type, []byte(row.Metadata), req.Now)
	if err != nil {
		state.skip("reduce_failed")
		return nil
	}
	if reduced.Reason != "" {
		state.skip(reduced.Reason)
		return nil
	}
	updated, err := writeReducedToolPayload(ctx, tx, row, string(reduced.Metadata), state)
	if err != nil || !updated {
		return err
	}
	state.applied++
	state.bytes += reduced.RemovedBytes
	return nil
}

func loadCleanupToolPayloadRow(ctx context.Context, tx *sqlx.Tx, messageID string) (*cleanupToolPayloadRow, bool, error) {
	var row cleanupToolPayloadRow
	err := tx.GetContext(ctx, &row, tx.Rebind(`
		SELECT m.id, COALESCE(m.task_id,'') AS task_id, m.type, COALESCE(t.state,'') AS task_state,
		       COALESCE(m.metadata,'') AS metadata
		FROM task_session_messages m LEFT JOIN tasks t ON t.id = m.task_id
		WHERE m.id = ?`), messageID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &row, true, nil
}

func cleanupToolPayloadChanged(row *cleanupToolPayloadRow, item CleanupCandidateItem) bool {
	return (item.TaskID != "" && row.TaskID != item.TaskID) || cleanupSHA(row.Metadata) != item.Version
}

func writeReducedToolPayload(
	ctx context.Context,
	tx *sqlx.Tx,
	row *cleanupToolPayloadRow,
	metadata string,
	state *cleanupApplyState,
) (bool, error) {
	if err := WriteReducedMessageMetadata(ctx, tx, row.ID, row.Metadata, metadata); err != nil {
		if err.Error() == "message_conflict" {
			state.skip(cleanupSkipChanged)
			return false, nil
		}
		return false, err
	}
	if err := removeIncrementalShellOutputForCleanup(ctx, tx, row.ID, row.Metadata); err != nil {
		return false, err
	}
	return true, nil
}

func removeIncrementalShellOutputForCleanup(ctx context.Context, tx *sqlx.Tx, messageID, raw string) error {
	var metadata map[string]any
	if json.Unmarshal([]byte(raw), &metadata) != nil || !models.HasIncrementalShellOutput(metadata) {
		return nil
	}
	return RemoveMessageShellOutputTx(ctx, tx, messageID)
}

func (r *Repository) applyCleanupHistory(
	ctx context.Context,
	tx *sqlx.Tx,
	req CleanupApplyRequest,
	item CleanupCandidateItem,
	state *cleanupApplyState,
) error {
	if item.Category != cleanupCategoryHistoricalDiffs || item.Owner != "history" {
		state.skip("invalid_candidate")
		return nil
	}
	candidate, err := r.loadTurnHistoryRetentionCandidateQ(ctx, tx, item.Key)
	if errors.Is(err, sql.ErrNoRows) {
		state.skip(cleanupSkipChanged)
		return nil
	}
	if err != nil {
		return err
	}
	if item.TaskID != "" && candidate.TaskID != item.TaskID {
		state.skip(cleanupSkipChanged)
		return nil
	}
	if cleanupHistoryCandidateVersion(candidate) != item.Version {
		state.skip(cleanupSkipChanged)
		return nil
	}
	scope := models.TurnHistoryScope(req.Scope)
	if !scope.Valid() {
		state.skip("invalid_candidate")
		return nil
	}
	expired, err := expireTurnHistorySetWithBudget(ctx, tx, r.db, item.Key, req.Cutoff, scope, models.TurnChangeReasonExpiredAge, req.Now, cleanupEligibilityBudget)
	if err != nil {
		return err
	}
	if !expired {
		state.skip("protected_tasks")
		return nil
	}
	state.applied++
	state.bytes += item.Bytes
	return nil
}

func (r *Repository) applyCleanupJob(
	ctx context.Context,
	tx *sqlx.Tx,
	req CleanupApplyRequest,
	item CleanupCandidateItem,
	state *cleanupApplyState,
) error {
	if item.Category != cleanupCategoryCleanupJobs || item.Owner != cleanupCategoryCleanupJobs {
		state.skip("invalid_candidate")
		return nil
	}
	var snapshot string
	err := tx.GetContext(ctx, &snapshot, tx.Rebind(`
		SELECT resource_snapshot FROM task_resource_cleanup_jobs WHERE id = ?`), item.Key)
	if errors.Is(err, sql.ErrNoRows) {
		state.skip(cleanupSkipChanged)
		return nil
	}
	if err != nil {
		return err
	}
	if cleanupSHA(snapshot) != item.Version {
		state.skip(cleanupSkipChanged)
		return nil
	}
	eligible, err := SucceededCleanupJobEligible(ctx, tx, r.db.DriverName(), item.Key, req.Cutoff)
	if isCleanupEligibilityBudget(err) {
		state.skip("eligibility_budget")
		return nil
	}
	if err != nil {
		return err
	}
	if !eligible {
		state.skip("protected_tasks")
		return nil
	}
	reduced, err := models.ReduceCleanupSnapshot(snapshot, item.Key, req.Now)
	if err != nil {
		state.skip("reduce_failed")
		return nil
	}
	if reduced.Reason != "" {
		state.skip(reduced.Reason)
		return nil
	}
	if err := WriteReducedCleanupSnapshot(ctx, tx, item.Key, snapshot, reduced.Snapshot); err != nil {
		if err.Error() == "cleanup_snapshot_conflict" {
			state.skip(cleanupSkipChanged)
			return nil
		}
		return err
	}
	state.applied++
	state.bytes += reduced.RemovedBytes
	return nil
}

func (r *Repository) applyCleanupPlan(
	ctx context.Context,
	tx *sqlx.Tx,
	req CleanupApplyRequest,
	item CleanupCandidateItem,
	state *cleanupApplyState,
) error {
	if item.Category != cleanupCategoryPlanRevisions || item.Owner != "plans" {
		state.skip("invalid_candidate")
		return nil
	}
	var row struct {
		TaskID         string    `db:"task_id"`
		RevisionNumber int64     `db:"revision_number"`
		CreatedAt      time.Time `db:"created_at"`
	}
	err := tx.GetContext(ctx, &row, tx.Rebind(`
		SELECT task_id, revision_number, created_at FROM task_plan_revisions WHERE id = ?`), item.Key)
	if errors.Is(err, sql.ErrNoRows) {
		state.skip(cleanupSkipChanged)
		return nil
	}
	if err != nil {
		return err
	}
	if (item.TaskID != "" && row.TaskID != item.TaskID) || row.CreatedAt.IsZero() || !row.CreatedAt.Before(req.Cutoff) {
		state.skip(cleanupSkipChanged)
		return nil
	}
	eligible, budget, err := r.cleanupApplyTaskEligible(ctx, tx, req, row.TaskID, state)
	if budget {
		state.skip("eligibility_budget")
		return nil
	}
	if err != nil {
		return err
	}
	if !eligible {
		state.skip("protected_tasks")
		return nil
	}
	result, err := tx.ExecContext(ctx, tx.Rebind(`
		DELETE FROM task_plan_revisions
		WHERE id = ? AND task_id = ? AND revision_number = ?
		  AND revision_number < (SELECT MAX(revision_number) FROM task_plan_revisions WHERE task_id = ?)
		  AND NOT EXISTS (SELECT 1 FROM task_plan_revisions child
			WHERE child.task_id = task_plan_revisions.task_id AND child.revert_of_revision_id = task_plan_revisions.id)`),
		item.Key, row.TaskID, row.RevisionNumber, row.TaskID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		state.skip("protected_tasks")
		return nil
	}
	state.applied++
	state.bytes += item.Bytes
	return nil
}

type cleanupSnapshotRow struct {
	SessionID string    `db:"session_id"`
	TaskID    string    `db:"task_id"`
	Digest    string    `db:"content_digest"`
	Head      string    `db:"head_commit"`
	CreatedAt time.Time `db:"created_at"`
}

func (r *Repository) applyCleanupSnapshot(
	ctx context.Context,
	tx *sqlx.Tx,
	req CleanupApplyRequest,
	item CleanupCandidateItem,
	state *cleanupApplyState,
) error {
	if item.Category != cleanupCategoryDuplicateSnapshots || item.Owner != "snapshots" {
		state.skip("invalid_candidate")
		return nil
	}
	row, found, err := loadCleanupSnapshotRow(ctx, tx, item.Key)
	if err != nil {
		return err
	}
	if !found || cleanupSnapshotChanged(row, item) {
		state.skip(cleanupSkipChanged)
		return nil
	}
	eligible, budget, err := r.cleanupApplyTaskEligible(ctx, tx, req, row.TaskID, state)
	if budget {
		state.skip("eligibility_budget")
		return nil
	}
	if err != nil {
		return err
	}
	if !eligible {
		state.skip("protected_tasks")
		return nil
	}
	hasSurvivor, err := cleanupSnapshotHasSurvivor(ctx, tx, row, item.Key)
	if err != nil {
		return err
	}
	if !hasSurvivor {
		state.skip("protected_tasks")
		return nil
	}
	affected, err := deleteCleanupSnapshot(ctx, tx, item.Key, row)
	if err != nil {
		return err
	}
	if affected != 1 {
		state.skip(cleanupSkipChanged)
		return nil
	}
	state.applied++
	state.bytes += item.Bytes
	return nil
}

func loadCleanupSnapshotRow(ctx context.Context, tx *sqlx.Tx, id string) (*cleanupSnapshotRow, bool, error) {
	var row cleanupSnapshotRow
	err := tx.GetContext(ctx, &row, tx.Rebind(`
		SELECT COALESCE(s.session_id,'') AS session_id, COALESCE(ts.task_id,'') AS task_id,
		       COALESCE(s.content_digest,'') AS content_digest, COALESCE(s.head_commit,'') AS head_commit, s.created_at
		FROM task_session_git_snapshots s LEFT JOIN task_sessions ts ON ts.id = s.session_id
		WHERE s.id = ?`), id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &row, true, nil
}

func cleanupSnapshotChanged(row *cleanupSnapshotRow, item CleanupCandidateItem) bool {
	return (item.TaskID != "" && row.TaskID != item.TaskID) ||
		cleanupSHA(row.Digest, row.Head, cleanupTime(row.CreatedAt)) != item.Version
}

func cleanupSnapshotHasSurvivor(
	ctx context.Context,
	tx *sqlx.Tx,
	row *cleanupSnapshotRow,
	id string,
) (bool, error) {
	var hasSurvivor bool
	err := tx.GetContext(ctx, &hasSurvivor, tx.Rebind(`
		SELECT EXISTS(SELECT 1 FROM task_session_git_snapshots newer
		WHERE newer.session_id = ? AND newer.content_digest = ?
		  AND (newer.created_at > ? OR (newer.created_at = ? AND newer.id > ?)))`),
		row.SessionID, row.Digest, row.CreatedAt, row.CreatedAt, id)
	return hasSurvivor, err
}

func deleteCleanupSnapshot(ctx context.Context, tx *sqlx.Tx, id string, row *cleanupSnapshotRow) (int64, error) {
	result, err := tx.ExecContext(ctx, tx.Rebind(`
		DELETE FROM task_session_git_snapshots WHERE id = ? AND content_digest = ? AND head_commit = ?`),
		id, row.Digest, row.Head)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (r *Repository) applyCleanupOrphanPayload(
	ctx context.Context,
	tx *sqlx.Tx,
	item CleanupCandidateItem,
	state *cleanupApplyState,
) error {
	if item.Category != cleanupCategoryOrphanPayloads || item.Owner != "payloads" {
		state.skip("invalid_candidate")
		return nil
	}
	result, err := tx.ExecContext(ctx, tx.Rebind(`
		DELETE FROM task_message_payloads
		WHERE digest = ? AND NOT EXISTS (
			SELECT 1 FROM task_session_messages m WHERE m.payload_digest = task_message_payloads.digest)`), item.Key)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		state.skip("protected_tasks")
		return nil
	}
	state.applied++
	state.bytes += item.Bytes
	return nil
}
