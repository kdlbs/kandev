package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

func (r *Repository) scanCleanupHistoricalDiffs(
	ctx context.Context,
	req CleanupPreviewRequest,
	upper CleanupUpper,
	cursor *CleanupPreviewCursor,
	state *cleanupPageState,
) (bool, error) {
	cutoff := req.Cutoffs[cleanupCategoryHistoricalDiffs]
	now := req.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	eligibleTasks := map[string]bool{}
	for {
		if state.halted() {
			return false, nil
		}
		limit := min(100, state.limit-len(state.items))
		rows, err := r.queryCleanupHistoryRows(ctx, upper, cursor, now, limit)
		if err != nil {
			return false, err
		}
		if len(rows) == 0 {
			return true, nil
		}
		for _, row := range rows {
			if state.halted() {
				return false, nil
			}
			stopped, processErr := r.processCleanupHistoryRow(ctx, req, cutoff, row, cursor, state, eligibleTasks)
			if processErr != nil {
				return false, processErr
			}
			if stopped {
				state.stopped = true
				return false, nil
			}
		}
		if len(rows) < limit {
			return true, nil
		}
	}
}

type cleanupHistoryRow struct {
	ID     string
	TaskID string
}

func (r *Repository) queryCleanupHistoryRows(
	ctx context.Context,
	upper CleanupUpper,
	cursor *CleanupPreviewCursor,
	now time.Time,
	limit int,
) ([]cleanupHistoryRow, error) {
	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(`
		SELECT cs.id, cs.task_id FROM turn_change_sets cs
		WHERE cs.terminal_at IS NOT NULL AND cs.availability <> 'expired'
		  AND (cs.task_id > ? OR (cs.task_id = ? AND cs.id > ?))
		  AND (cs.task_id < ? OR (cs.task_id = ? AND cs.id <= ?))
		  AND NOT EXISTS (
			SELECT 1 FROM turn_change_content_leases l
			WHERE l.change_set_id = cs.id AND l.expires_at > ?)
		  AND NOT EXISTS (
			SELECT 1 FROM turn_repository_changes pending
			WHERE pending.change_set_id = cs.id AND pending.preservation_state = 'pending')
		ORDER BY cs.task_id, cs.id LIMIT ?`),
		cursor.TaskID, cursor.TaskID, cursor.KeyAfter,
		upper.UpperHistoryTask, upper.UpperHistoryTask, upper.UpperHistoryChangeSet, now, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []cleanupHistoryRow
	for rows.Next() {
		var row cleanupHistoryRow
		if err := rows.Scan(&row.ID, &row.TaskID); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *Repository) processCleanupHistoryRow(
	ctx context.Context,
	req CleanupPreviewRequest,
	cutoff time.Time,
	row cleanupHistoryRow,
	cursor *CleanupPreviewCursor,
	state *cleanupPageState,
	eligibleTasks map[string]bool,
) (bool, error) {
	eligible, checked := eligibleTasks[row.TaskID]
	if !checked {
		var err error
		eligible, err = cleanupPreviewTaskEligible(ctx, r.ro, r.ro.DriverName(), req.Scope, row.TaskID, cutoff)
		if isCleanupEligibilityBudget(err) {
			state.skip("eligibility_budget")
			cursor.TaskID, cursor.KeyAfter = row.TaskID, row.ID
			return false, nil
		}
		if err != nil {
			return false, err
		}
		eligibleTasks[row.TaskID] = eligible
	}
	if !eligible {
		state.skip("protected_tasks")
		cursor.TaskID, cursor.KeyAfter = row.TaskID, row.ID
		return false, nil
	}
	candidate, err := r.loadTurnHistoryRetentionCandidate(ctx, row.ID)
	if errors.Is(err, sql.ErrNoRows) {
		state.skip(cleanupSkipChanged)
		cursor.TaskID, cursor.KeyAfter = row.TaskID, row.ID
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if candidate.LegacySQLBytes <= 0 && candidate.PreservationBytes <= 0 && len(candidate.Repositories) == 0 {
		state.skip("no_payload")
		cursor.TaskID, cursor.KeyAfter = row.TaskID, row.ID
		return false, nil
	}
	stop, oversized := state.budgetStop(candidate.LegacySQLBytes)
	if oversized {
		state.skip("oversize")
		cursor.TaskID, cursor.KeyAfter = row.TaskID, row.ID
		return false, nil
	}
	if stop {
		return true, nil
	}
	refOID := ""
	if len(candidate.Repositories) > 0 {
		refOID = candidate.Repositories[0].EndCommitOID
	}
	state.accept(CleanupCandidateItem{
		Category: cleanupCategoryHistoricalDiffs, Key: candidate.ChangeSetID, TaskID: candidate.TaskID,
		Owner: "history", Version: cleanupHistoryCandidateVersion(candidate),
		Bytes: candidate.LegacySQLBytes, ExternalBytes: candidate.PreservationBytes, RefOID: refOID,
	})
	cursor.TaskID, cursor.KeyAfter = row.TaskID, row.ID
	return false, nil
}

func cleanupHistoryCandidateVersion(candidate *models.TurnHistoryRetentionCandidate) string {
	parts := []string{cleanupSHA(candidate.ChangeSetID, candidate.TaskID, cleanupInt(candidate.LegacySQLBytes), cleanupInt(candidate.PreservationBytes))}
	if candidate.TerminalAt != nil {
		parts = append(parts, cleanupTime(*candidate.TerminalAt))
	}
	for _, repository := range candidate.Repositories {
		parts = append(parts, cleanupSHA(repository.ID, repository.EndCommitOID, repository.EndTreeOID,
			string(repository.PreservationState), cleanupInt(repository.PreservationBytes),
			repository.PreservationReceipt, string(repository.Availability)))
	}
	return cleanupSHA(parts...)
}

func (r *Repository) scanCleanupJobs(
	ctx context.Context,
	req CleanupPreviewRequest,
	upper CleanupUpper,
	cursor *CleanupPreviewCursor,
	state *cleanupPageState,
) (bool, error) {
	cutoff := req.Cutoffs[cleanupCategoryCleanupJobs]
	for {
		if state.halted() {
			return false, nil
		}
		limit := min(100, state.limit-len(state.items))
		type jobRow struct {
			ID     string `db:"id"`
			TaskID string `db:"task_id"`
		}
		var rows []jobRow
		err := r.ro.SelectContext(ctx, &rows, r.ro.Rebind(`
			SELECT id, task_id FROM task_resource_cleanup_jobs
			WHERE state = ? AND id > ? AND id <= ?
			ORDER BY id LIMIT ?`), models.TaskResourceCleanupStateSucceeded, cursor.KeyAfter, upper.UpperJob, limit)
		if err != nil {
			return false, err
		}
		if len(rows) == 0 {
			return true, nil
		}
		for _, row := range rows {
			if state.halted() {
				return false, nil
			}
			stopped, processErr := r.processCleanupJob(ctx, req, cutoff, row.ID, row.TaskID, cursor, state)
			if processErr != nil {
				return false, processErr
			}
			if stopped {
				state.stopped = true
				return false, nil
			}
		}
		if len(rows) < limit {
			return true, nil
		}
	}
}

func (r *Repository) processCleanupJob(
	ctx context.Context,
	req CleanupPreviewRequest,
	cutoff time.Time,
	id, taskID string,
	cursor *CleanupPreviewCursor,
	state *cleanupPageState,
) (bool, error) {
	item, skipReason, err := r.inspectCleanupJob(ctx, req, cutoff, id, taskID, state.byteLimit)
	if err != nil {
		return false, err
	}
	if skipReason != "" {
		state.skip(skipReason)
		cursor.KeyAfter = id
		return false, nil
	}
	stop, oversized := state.budgetStop(item.Bytes)
	if oversized {
		state.skip("oversize")
		cursor.KeyAfter = id
		return false, nil
	}
	if stop {
		return true, nil
	}
	state.accept(*item)
	cursor.KeyAfter = id
	return false, nil
}

func (r *Repository) inspectCleanupJob(
	ctx context.Context,
	req CleanupPreviewRequest,
	cutoff time.Time,
	id, taskID string,
	byteLimit int64,
) (*CleanupCandidateItem, string, error) {
	eligible, err := SucceededCleanupJobEligible(ctx, r.ro, r.ro.DriverName(), id, cutoff)
	if errors.Is(err, ErrCleanupSnapshotEligibilityBudget) {
		return nil, "eligibility_budget", nil
	}
	if err != nil {
		return nil, "", err
	}
	if !eligible {
		return nil, "protected_tasks", nil
	}
	size, err := CleanupJobSnapshotBytes(ctx, r.ro, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, cleanupSkipChanged, nil
	}
	if err != nil {
		return nil, "", err
	}
	if size > models.ToolPayloadMaxBytes || size > byteLimit {
		return nil, "oversize", nil
	}
	snapshot, err := CleanupJobSnapshotBody(ctx, r.ro, id, size)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, cleanupSkipChanged, nil
	}
	if err != nil {
		return nil, "", err
	}
	startedAt := req.StartedAt
	if startedAt.IsZero() {
		startedAt = req.Now
	}
	reduced, err := models.ReduceCleanupSnapshot(snapshot, id, startedAt)
	if err != nil {
		return nil, "reduce_failed", nil
	}
	if reduced.Reason != "" {
		return nil, reduced.Reason, nil
	}
	if reduced.RemovedBytes <= 0 {
		return nil, "no_payload", nil
	}
	return &CleanupCandidateItem{
		Category: cleanupCategoryCleanupJobs, Key: id, TaskID: taskID, Owner: cleanupCategoryCleanupJobs,
		Version: cleanupSHA(snapshot), Bytes: reduced.RemovedBytes,
	}, "", nil
}

func (r *Repository) scanCleanupPlanRevisions(
	ctx context.Context,
	req CleanupPreviewRequest,
	upper CleanupUpper,
	cursor *CleanupPreviewCursor,
	state *cleanupPageState,
) (bool, error) {
	cutoff := req.Cutoffs[cleanupCategoryPlanRevisions]
	for {
		if state.halted() {
			return false, nil
		}
		if cursor.TaskID == "" {
			done, err := r.advanceCleanupPlanTask(ctx, upper, cursor)
			if err != nil || done {
				return done, err
			}
		}
		if cursor.KeyAfter == "" && cursor.MessageRow == 0 {
			eligible, budget, err := r.cleanupPlanTaskEligible(ctx, req.Scope, cutoff, cursor.TaskID)
			if err != nil {
				return false, err
			}
			if budget {
				state.skip("eligibility_budget")
				finishCleanupPlanTask(cursor)
				continue
			}
			if !eligible {
				state.skip("protected_tasks")
				finishCleanupPlanTask(cursor)
				continue
			}
			cursor.MessageRow = -1
		}
		done, err := r.scanCleanupPlanTaskRows(ctx, cutoff, cursor, state)
		if err != nil || done {
			return done, err
		}
	}
}

func (r *Repository) advanceCleanupPlanTask(ctx context.Context, upper CleanupUpper, cursor *CleanupPreviewCursor) (bool, error) {
	var taskID string
	err := r.ro.GetContext(ctx, &taskID, r.ro.Rebind(`
		SELECT DISTINCT task_id FROM task_plan_revisions
		WHERE task_id > ? AND task_id <= ? ORDER BY task_id LIMIT 1`), cursor.TaskAfter, upper.UpperPlanTask)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	cursor.TaskID = taskID
	cursor.MessageRow = 0
	cursor.KeyAfter = ""
	return false, nil
}

func (r *Repository) cleanupPlanTaskEligible(ctx context.Context, scope string, cutoff time.Time, taskID string) (bool, bool, error) {
	eligible, err := cleanupPreviewTaskEligible(ctx, r.ro, r.ro.DriverName(), scope, taskID, cutoff)
	if isCleanupEligibilityBudget(err) {
		return false, true, nil
	}
	if err != nil {
		return false, false, err
	}
	return eligible, false, nil
}

func finishCleanupPlanTask(cursor *CleanupPreviewCursor) {
	cursor.TaskAfter = cursor.TaskID
	cursor.TaskID = ""
	cursor.MessageRow = 0
	cursor.KeyAfter = ""
}

func (r *Repository) scanCleanupPlanTaskRows(
	ctx context.Context,
	cutoff time.Time,
	cursor *CleanupPreviewCursor,
	state *cleanupPageState,
) (bool, error) {
	limit := min(100, state.limit-len(state.items))
	if limit <= 0 {
		return false, nil
	}
	rows, err := r.loadCleanupPlanScanRows(ctx, cursor, limit)
	if err != nil {
		return false, err
	}
	for index, row := range rows {
		if cleanupPlanScanShouldHalt(state, index) {
			return false, nil
		}
		if processCleanupPlanScanRow(row, cutoff, cursor, state) {
			return false, nil
		}
	}
	if cleanupPlanScanFinished(state, len(rows), limit) {
		finishCleanupPlanTask(cursor)
	}
	return false, nil
}

func cleanupPlanScanShouldHalt(state *cleanupPageState, index int) bool {
	return state.full() || state.stopped || (state.timedOut() && (index > 0 || len(state.items) > 0))
}

func cleanupPlanScanFinished(state *cleanupPageState, rowCount, limit int) bool {
	return rowCount == 0 || (!state.full() && !state.stopped && !state.timedOut() && rowCount < limit)
}

func (r *Repository) loadCleanupPlanScanRows(
	ctx context.Context,
	cursor *CleanupPreviewCursor,
	limit int,
) ([]cleanupPlanScanRow, error) {
	var rows []cleanupPlanScanRow
	err := r.ro.SelectContext(ctx, &rows, r.ro.Rebind(`
		SELECT rev.id, rev.task_id, rev.revision_number, rev.content, LENGTH(rev.content) AS content_bytes, rev.created_at
		FROM task_plan_revisions rev
		WHERE rev.task_id = ? AND rev.revision_number > ?
		  AND rev.revision_number < (SELECT MAX(revision_number) FROM task_plan_revisions WHERE task_id = rev.task_id)
		  AND NOT EXISTS (
			SELECT 1 FROM task_plan_revisions child
			WHERE child.task_id = rev.task_id AND child.revert_of_revision_id = rev.id)
		ORDER BY rev.revision_number LIMIT ?`), cursor.TaskID, cursor.MessageRow, limit)
	return rows, err
}

type cleanupPlanScanRow struct {
	ID             string    `db:"id"`
	TaskID         string    `db:"task_id"`
	RevisionNumber int       `db:"revision_number"`
	Content        string    `db:"content"`
	ContentBytes   int64     `db:"content_bytes"`
	CreatedAt      time.Time `db:"created_at"`
}

func processCleanupPlanScanRow(
	row cleanupPlanScanRow,
	cutoff time.Time,
	cursor *CleanupPreviewCursor,
	state *cleanupPageState,
) bool {
	if row.CreatedAt.IsZero() || !row.CreatedAt.Before(cutoff) {
		state.skip("not_aged")
		cursor.MessageRow = int64(row.RevisionNumber)
		cursor.KeyAfter = row.ID
		return false
	}
	stop, oversized := state.budgetStop(row.ContentBytes)
	if oversized {
		state.skip("oversize")
		cursor.MessageRow = int64(row.RevisionNumber)
		cursor.KeyAfter = row.ID
		return false
	}
	if stop {
		state.stopped = true
		return true
	}
	state.accept(CleanupCandidateItem{
		Category: cleanupCategoryPlanRevisions, Key: row.ID, TaskID: cursor.TaskID, Owner: "plans",
		Version: cleanupPlanRevisionVersion(row.ID, int64(row.RevisionNumber), row.ContentBytes, row.CreatedAt, row.Content),
		Bytes:   row.ContentBytes,
	})
	cursor.MessageRow = int64(row.RevisionNumber)
	cursor.KeyAfter = row.ID
	return false
}

func cleanupPlanRevisionVersion(id string, revision, contentBytes int64, createdAt time.Time, content string) string {
	return cleanupSHA(id, cleanupInt(revision), cleanupInt(contentBytes), cleanupTime(createdAt), cleanupSHA(content))
}

func (r *Repository) scanCleanupDuplicateSnapshots(
	ctx context.Context,
	req CleanupPreviewRequest,
	upper CleanupUpper,
	cursor *CleanupPreviewCursor,
	state *cleanupPageState,
) (bool, error) {
	cutoff := req.Cutoffs[cleanupCategoryDuplicateSnapshots]
	for {
		if state.halted() {
			return false, nil
		}
		limit := min(100, state.limit-len(state.items))
		type snapshotRow struct {
			ID          string    `db:"id"`
			SessionID   string    `db:"session_id"`
			TaskID      string    `db:"task_id"`
			Environment string    `db:"task_environment_id"`
			Repository  string    `db:"repository_name"`
			Digest      string    `db:"content_digest"`
			HeadCommit  string    `db:"head_commit"`
			Bytes       int64     `db:"bytes"`
			CreatedAt   time.Time `db:"created_at"`
		}
		var rows []snapshotRow
		repositoryExpr := snapshotRepositoryExpr(r.ro.DriverName(), "s")
		newerRepositoryExpr := snapshotRepositoryExpr(r.ro.DriverName(), "newer")
		query := fmt.Sprintf(`
			SELECT s.id, COALESCE(s.session_id,'') AS session_id, COALESCE(ts.task_id,'') AS task_id,
			       COALESCE(s.task_environment_id,'') AS task_environment_id, %s AS repository_name,
			       COALESCE(s.content_digest,'') AS content_digest, COALESCE(s.head_commit,'') AS head_commit,
			       (COALESCE(LENGTH(s.files),0)+COALESCE(LENGTH(s.metadata),0)+COALESCE(LENGTH(s.branch),0)+
			        COALESCE(LENGTH(s.remote_branch),0)+COALESCE(LENGTH(s.head_commit),0)+COALESCE(LENGTH(s.base_commit),0)+
			        COALESCE(LENGTH(s.triggered_by),0)+96) AS bytes, s.created_at
			FROM task_session_git_snapshots s
			LEFT JOIN task_sessions ts ON ts.id = s.session_id
			WHERE s.id > ? AND (? = '' OR s.id <= ?)
			  AND s.content_digest <> '' AND s.snapshot_type <> 'archive' AND s.triggered_by <> 'agent_completed'
			  AND EXISTS (
				SELECT 1 FROM task_session_git_snapshots newer
				WHERE newer.session_id = s.session_id
				  AND COALESCE(newer.task_environment_id,'') = COALESCE(s.task_environment_id,'')
				  AND %s = %s AND newer.content_digest = s.content_digest
				  AND (newer.created_at > s.created_at OR (newer.created_at = s.created_at AND newer.id > s.id)))
			ORDER BY s.id LIMIT ?`, repositoryExpr, newerRepositoryExpr, repositoryExpr)
		err := r.ro.SelectContext(ctx, &rows, r.ro.Rebind(query), cursor.KeyAfter, upper.UpperSnapshotID, upper.UpperSnapshotID, limit)
		if err != nil {
			return false, err
		}
		if len(rows) == 0 {
			return true, nil
		}
		for _, row := range rows {
			if state.halted() {
				return false, nil
			}
			stopped, processErr := r.processCleanupSnapshotRow(ctx, req.Scope, cutoff, row.ID, row.SessionID, row.TaskID,
				row.Environment, row.Repository, row.Digest, row.HeadCommit, row.Bytes, row.CreatedAt, cursor, state)
			if processErr != nil {
				return false, processErr
			}
			if stopped {
				state.stopped = true
				return false, nil
			}
		}
		if len(rows) < limit {
			return true, nil
		}
	}
}

func (r *Repository) processCleanupSnapshotRow(
	ctx context.Context,
	scope string,
	cutoff time.Time,
	id, sessionID, taskID, environmentID, repository, digest, headCommit string,
	size int64,
	createdAt time.Time,
	cursor *CleanupPreviewCursor,
	state *cleanupPageState,
) (bool, error) {
	if taskID == "" || sessionID == "" {
		state.skip("protected_tasks")
		cursor.KeyAfter = id
		return false, nil
	}
	if !createdAt.IsZero() && !createdAt.Before(cutoff) {
		state.skip("not_aged")
		cursor.KeyAfter = id
		return false, nil
	}
	eligible, err := cleanupPreviewTaskEligible(ctx, r.ro, r.ro.DriverName(), scope, taskID, cutoff)
	if isCleanupEligibilityBudget(err) {
		state.skip("eligibility_budget")
		cursor.KeyAfter = id
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !eligible {
		state.skip("protected_tasks")
		cursor.KeyAfter = id
		return false, nil
	}
	stop, oversized := state.budgetStop(size)
	if oversized {
		state.skip("oversize")
		cursor.KeyAfter = id
		return false, nil
	}
	if stop {
		return true, nil
	}
	state.accept(CleanupCandidateItem{
		Category: cleanupCategoryDuplicateSnapshots, Key: id, TaskID: taskID, Owner: "snapshots",
		Version: cleanupSHA(digest, headCommit, cleanupTime(createdAt)), Bytes: size, RefOID: headCommit,
	})
	cursor.KeyAfter = id
	return false, nil
}

func (r *Repository) scanCleanupOrphanPayloads(
	ctx context.Context,
	_ CleanupPreviewRequest,
	upper CleanupUpper,
	cursor *CleanupPreviewCursor,
	state *cleanupPageState,
) (bool, error) {
	for {
		if state.halted() {
			return false, nil
		}
		limit := min(100, state.limit-len(state.items))
		type payloadRow struct {
			Digest         string `db:"digest"`
			CompressedSize int64  `db:"compressed_size"`
		}
		var rows []payloadRow
		err := r.ro.SelectContext(ctx, &rows, r.ro.Rebind(`
			SELECT p.digest, p.compressed_size FROM task_message_payloads p
			WHERE p.digest > ? AND p.digest <= ?
			  AND NOT EXISTS (SELECT 1 FROM task_session_messages m WHERE m.payload_digest = p.digest)
			ORDER BY p.digest LIMIT ?`), cursor.KeyAfter, upper.UpperPayloadDigest, limit)
		if err != nil {
			return false, err
		}
		if len(rows) == 0 {
			return true, nil
		}
		for _, row := range rows {
			if state.halted() {
				return false, nil
			}
			stop, oversized := state.budgetStop(row.CompressedSize)
			if oversized {
				state.skip("oversize")
				cursor.KeyAfter = row.Digest
				continue
			}
			if stop {
				state.stopped = true
				return false, nil
			}
			state.accept(CleanupCandidateItem{
				Category: cleanupCategoryOrphanPayloads, Key: row.Digest, Owner: "payloads",
				Version: row.Digest, Bytes: row.CompressedSize,
			})
			cursor.KeyAfter = row.Digest
		}
		if len(rows) < limit {
			return true, nil
		}
	}
}
