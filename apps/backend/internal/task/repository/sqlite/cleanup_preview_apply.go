package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
)

type CleanupApplyRequest struct {
	Category       string
	Scope          string
	Cutoff         time.Time
	Now            time.Time
	RuleSetVersion int
	Items          []CleanupCandidateItem
}

type CleanupApplyResult struct {
	Applied           int              `json:"applied"`
	Bytes             int64            `json:"bytes"`
	Skipped           map[string]int64 `json:"skipped,omitempty"`
	ChangedMessageIDs []string         `json:"changed_message_ids,omitempty"`
	HistoryCleanup    bool             `json:"history_cleanup,omitempty"`
}

type cleanupApplyState struct {
	applied           int
	bytes             int64
	skipped           map[string]int64
	eligibility       map[string]bool
	changedMessageIDs []string
	historyCleanup    bool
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
	return CleanupApplyResult{
		Applied: state.applied, Bytes: state.bytes, Skipped: state.skipped,
		ChangedMessageIDs: state.changedMessageIDs, HistoryCleanup: state.historyCleanup,
	}, nil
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
	ID            string `db:"id"`
	TaskID        string `db:"task_id"`
	Type          string `db:"type"`
	TaskState     string `db:"task_state"`
	Metadata      string `db:"metadata"`
	PayloadDigest string `db:"payload_digest"`
	StoredBytes   int64  `db:"stored_bytes"`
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
	reduced, err := models.ReduceToolPayloadWithStoredPayload(
		row.Type, []byte(row.Metadata), req.Now, models.ToolPayloadRuleSet(req.RuleSetVersion),
		models.StoredPayload(row.PayloadDigest, row.StoredBytes),
	)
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
	state.changedMessageIDs = append(state.changedMessageIDs, row.ID)
	state.applied++
	state.bytes += reduced.RemovedBytes
	return nil
}

func loadCleanupToolPayloadRow(ctx context.Context, tx *sqlx.Tx, messageID string) (*cleanupToolPayloadRow, bool, error) {
	var row cleanupToolPayloadRow
	err := tx.GetContext(ctx, &row, tx.Rebind(`
		SELECT m.id, COALESCE(m.task_id,'') AS task_id, m.type, COALESCE(t.state,'') AS task_state,
		       COALESCE(m.metadata,'') AS metadata,
		       COALESCE(m.payload_digest,'') AS payload_digest,
		       COALESCE(p.compressed_size,0) AS stored_bytes
		FROM task_session_messages m
		LEFT JOIN tasks t ON t.id = m.task_id
		LEFT JOIN task_message_payloads p ON p.digest = m.payload_digest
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
	if err := WriteReducedMessageMetadata(ctx, tx, row.ID, row.Metadata, metadata, row.PayloadDigest); err != nil {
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
	contentIDs, err := cleanupChangeSetContentIDs(ctx, tx, item.Key)
	if err != nil {
		return err
	}
	expired, err := expireTurnHistorySetWithBudget(ctx, tx, r.db, item.Key, req.Cutoff, scope, models.TurnChangeReasonExpiredAge, req.Now, cleanupEligibilityBudget)
	if err != nil {
		return err
	}
	if !expired {
		state.skip("protected_tasks")
		return nil
	}
	freed, err := deleteUnlinkedCleanupContents(ctx, tx, contentIDs)
	if err != nil {
		return err
	}
	state.historyCleanup = true
	state.applied++
	state.bytes += freed
	return nil
}

func cleanupChangeSetContentIDs(ctx context.Context, tx *sqlx.Tx, changeSetID string) ([]string, error) {
	rows, err := tx.QueryxContext(ctx, tx.Rebind(`
		SELECT DISTINCT l.content_id
		FROM turn_change_content_links l
		JOIN turn_file_changes f ON f.id = l.file_change_id
		JOIN turn_repository_changes rc ON rc.id = f.repository_change_id
		WHERE rc.change_set_id = ?`), changeSetID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func deleteUnlinkedCleanupContents(ctx context.Context, tx *sqlx.Tx, contentIDs []string) (int64, error) {
	var freed int64
	for _, id := range contentIDs {
		var size int64
		err := tx.GetContext(ctx, &size, tx.Rebind(`
			SELECT COALESCE(LENGTH(payload_bytes), 0) FROM turn_change_contents WHERE id = ?`), id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return freed, err
		}
		result, err := tx.ExecContext(ctx, tx.Rebind(`
			DELETE FROM turn_change_contents
			WHERE id = ? AND NOT EXISTS (
				SELECT 1 FROM turn_change_content_links WHERE content_id = turn_change_contents.id)`), id)
		if err != nil {
			return freed, err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return freed, err
		}
		if affected == 1 {
			freed += size
		}
	}
	return freed, nil
}

var cleanupJobEligibility = SucceededCleanupJobEligible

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
	eligible, err := cleanupJobEligibility(ctx, tx, r.db.DriverName(), item.Key, req.Cutoff)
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

type cleanupPlanApplyRow struct {
	TaskID         string    `db:"task_id"`
	RevisionNumber int64     `db:"revision_number"`
	Content        string    `db:"content"`
	ContentBytes   int64     `db:"content_bytes"`
	CreatedAt      time.Time `db:"created_at"`
}

func loadCleanupPlanApplyRow(ctx context.Context, tx *sqlx.Tx, id string) (*cleanupPlanApplyRow, bool, error) {
	var row cleanupPlanApplyRow
	err := tx.GetContext(ctx, &row, tx.Rebind(`
		SELECT task_id, revision_number, content, LENGTH(content) AS content_bytes, created_at
		FROM task_plan_revisions WHERE id = ?`), id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &row, true, nil
}

func cleanupPlanApplyMatches(row *cleanupPlanApplyRow, item CleanupCandidateItem, cutoff time.Time) bool {
	if (item.TaskID != "" && row.TaskID != item.TaskID) || row.CreatedAt.IsZero() || !row.CreatedAt.Before(cutoff) {
		return false
	}
	return cleanupPlanRevisionVersion(item.Key, row.RevisionNumber, row.ContentBytes, row.CreatedAt, row.Content) == item.Version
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
	row, found, err := loadCleanupPlanApplyRow(ctx, tx, item.Key)
	if err != nil {
		return err
	}
	if !found || !cleanupPlanApplyMatches(row, item, req.Cutoff) {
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
		WHERE id = ? AND task_id = ? AND revision_number = ? AND content = ?
		  AND revision_number < (SELECT MAX(revision_number) FROM task_plan_revisions WHERE task_id = ?)
		  AND NOT EXISTS (SELECT 1 FROM task_plan_revisions child
			WHERE child.task_id = task_plan_revisions.task_id AND child.revert_of_revision_id = task_plan_revisions.id)`),
		item.Key, row.TaskID, row.RevisionNumber, row.Content, row.TaskID)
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
	SessionID   string    `db:"session_id"`
	TaskID      string    `db:"task_id"`
	Environment string    `db:"task_environment_id"`
	Repository  string    `db:"repository_name"`
	Digest      string    `db:"content_digest"`
	Head        string    `db:"head_commit"`
	CreatedAt   time.Time `db:"created_at"`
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
	repositoryExpr := snapshotRepositoryExpr(tx.DriverName(), "s")
	query := fmt.Sprintf(`
		SELECT COALESCE(s.session_id,'') AS session_id, COALESCE(ts.task_id,'') AS task_id,
		       COALESCE(s.task_environment_id,'') AS task_environment_id, %s AS repository_name,
		       COALESCE(s.content_digest,'') AS content_digest, COALESCE(s.head_commit,'') AS head_commit, s.created_at
		FROM task_session_git_snapshots s LEFT JOIN task_sessions ts ON ts.id = s.session_id
		WHERE s.id = ?`, repositoryExpr)
	err := tx.GetContext(ctx, &row, tx.Rebind(query), id)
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
	repositoryExpr := snapshotRepositoryExpr(tx.DriverName(), "newer")
	query := fmt.Sprintf(`
		SELECT EXISTS(SELECT 1 FROM task_session_git_snapshots newer
		WHERE newer.session_id = ? AND COALESCE(newer.task_environment_id,'') = ?
		  AND newer.content_digest = ? AND %s = ?
		  AND (newer.created_at > ? OR (newer.created_at = ? AND newer.id > ?)))`, repositoryExpr)
	err := tx.GetContext(ctx, &hasSurvivor, tx.Rebind(query),
		row.SessionID, row.Environment, row.Digest, row.Repository, row.CreatedAt, row.CreatedAt, id)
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
