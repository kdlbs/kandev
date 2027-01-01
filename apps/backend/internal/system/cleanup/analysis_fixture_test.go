package cleanup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
)

type repoPreviewAdapter struct {
	repo *tasksqlite.Repository
}

func (a repoPreviewAdapter) Capabilities(context.Context) []CategoryCapability {
	capabilities := AllCategoryCapabilities()
	for index := range capabilities {
		if capabilities[index].ID == CategoryDeliveryData {
			capabilities[index].Available = false
			capabilities[index].Reason = "safe_identity_unavailable"
		}
	}
	return capabilities
}

func (a repoPreviewAdapter) PreviewPage(
	ctx context.Context,
	selection NormalizedSelection,
	cursor Cursor,
	upper UpperBounds,
	limits PageLimits,
) (CandidatePage, error) {
	cutoffs := map[string]time.Time{}
	var categories []string
	for _, category := range selection.Categories {
		if category.Enabled {
			cutoffs[category.ID] = category.Cutoff
			categories = append(categories, category.ID)
		}
	}
	result, err := a.repo.PreviewCleanupPage(ctx, tasksqlite.CleanupPreviewRequest{
		Scope: string(selection.Scope), Categories: categories, Cutoffs: cutoffs,
		Cursor: convertCursorToRepo(cursor), Upper: convertUpperToRepo(upper),
		Limit: limits.MaxRows, ByteLimit: limits.MaxBytes,
		Now: time.Now().UTC(), RuleSetVersion: selection.RuleSetVersion,
	})
	if err != nil {
		if errors.Is(err, tasksqlite.ErrCleanupDatabaseChanged) {
			return CandidatePage{}, errors.New("database_changed")
		}
		return CandidatePage{}, err
	}
	page := CandidatePage{
		Next: convertCursorFromRepo(result.Next), Done: result.Done, Partial: result.Partial,
		LimitReached: result.Partial, Skipped: result.Skipped,
		Upper: convertUpperFromRepo(result.Upper), UnavailableCategories: result.Unavailable,
	}
	for _, item := range result.Items {
		page.Items = append(page.Items, CandidateItem{
			Category: item.Category, Key: item.Key, TaskID: item.TaskID, Owner: item.Owner,
			Version: item.Version, Bytes: item.Bytes, AllocatedBytes: item.AllocatedBytes,
			ExternalBytes: item.ExternalBytes, RefOID: item.RefOID,
		})
	}
	return page, nil
}

func (a repoPreviewAdapter) ApplyPage(ctx context.Context, tx *sqlx.Tx, approved ApprovedPage) (ApplyResult, error) {
	items := make([]tasksqlite.CleanupCandidateItem, 0, len(approved.Items))
	for _, item := range approved.Items {
		items = append(items, tasksqlite.CleanupCandidateItem{
			Category: item.Category, Key: item.Key, TaskID: item.TaskID, Owner: item.Owner,
			Version: item.Version, Bytes: item.Bytes, AllocatedBytes: item.AllocatedBytes,
			ExternalBytes: item.ExternalBytes, RefOID: item.RefOID,
		})
	}
	result, err := a.repo.ApplyCleanupPage(ctx, tx, tasksqlite.CleanupApplyRequest{
		Category: approved.Category, Scope: string(approved.Scope), Cutoff: approved.Cutoff,
		Now: approved.Now, RuleSetVersion: approved.RuleSetVersion, Items: items,
	})
	if err != nil {
		return ApplyResult{}, err
	}
	return ApplyResult{Applied: result.Applied, Bytes: result.Bytes, Skipped: result.Skipped, ChangedMessageIDs: result.ChangedMessageIDs, HistoryCleanup: result.HistoryCleanup}, nil
}

func convertCursorToRepo(cursor Cursor) tasksqlite.CleanupPreviewCursor {
	return tasksqlite.CleanupPreviewCursor{
		Category: cursor.Category, TaskAfter: cursor.TaskAfter, TaskID: cursor.TaskID,
		SessionAfter: cursor.SessionAfter, SessionID: cursor.SessionID,
		KeyAfter: cursor.KeyAfter, MessageRow: cursor.MessageRow,
	}
}

func convertCursorFromRepo(cursor tasksqlite.CleanupPreviewCursor) Cursor {
	return Cursor{
		Category: cursor.Category, TaskAfter: cursor.TaskAfter, TaskID: cursor.TaskID,
		SessionAfter: cursor.SessionAfter, SessionID: cursor.SessionID,
		KeyAfter: cursor.KeyAfter, MessageRow: cursor.MessageRow,
	}
}

func convertUpperToRepo(upper UpperBounds) tasksqlite.CleanupUpper {
	return tasksqlite.CleanupUpper{
		SchemaVersion: upper.SchemaVersion, UpperTask: upper.UpperTask,
		UpperMessageRow: upper.UpperMessageRow, UpperMessageID: upper.UpperMessageID,
		UpperJob: upper.UpperJob, UpperHistoryTask: upper.UpperHistoryTask,
		UpperHistoryChangeSet: upper.UpperHistoryChangeSet,
		UpperPlanTask:         upper.UpperPlanTask, UpperSnapshotID: upper.UpperSnapshotID,
		UpperPayloadDigest: upper.UpperPayloadDigest,
	}
}

func convertUpperFromRepo(upper tasksqlite.CleanupUpper) UpperBounds {
	return UpperBounds{
		SchemaVersion: upper.SchemaVersion, UpperTask: upper.UpperTask,
		UpperMessageRow: upper.UpperMessageRow, UpperMessageID: upper.UpperMessageID,
		UpperJob: upper.UpperJob, UpperHistoryTask: upper.UpperHistoryTask,
		UpperHistoryChangeSet: upper.UpperHistoryChangeSet,
		UpperPlanTask:         upper.UpperPlanTask, UpperSnapshotID: upper.UpperSnapshotID,
		UpperPayloadDigest: upper.UpperPayloadDigest,
	}
}

func (f *cleanupFixture) setTaskTimes(taskID, sessionID, turnID string, at time.Time) {
	f.t.Helper()
	writer := f.pool.Writer()
	_, err := writer.Exec(writer.Rebind(`
		UPDATE tasks SET created_at=?, updated_at=?,
			archived_at=CASE WHEN archived_at IS NULL THEN NULL ELSE ? END
		WHERE id=?`), at, at, at, taskID)
	require.NoError(f.t, err)
	_, err = writer.Exec(writer.Rebind(`
		UPDATE task_sessions SET started_at=?, completed_at=?, updated_at=? WHERE id=?`), at, at, at, sessionID)
	require.NoError(f.t, err)
	_, err = writer.Exec(writer.Rebind(`
		UPDATE task_session_turns SET started_at=?, completed_at=?, created_at=?, updated_at=?, metadata='{}' WHERE id=?`),
		at, at, at, at, turnID)
	require.NoError(f.t, err)
	_, err = writer.Exec(writer.Rebind(`
		UPDATE task_session_messages SET created_at=?, updated_at=? WHERE task_session_id=?`), at, at, sessionID)
	require.NoError(f.t, err)
	_, err = writer.Exec(writer.Rebind(`
		UPDATE task_resource_cleanup_jobs SET completed_at=?, created_at=?, updated_at=? WHERE task_id=?`), at, at, at, taskID)
	require.NoError(f.t, err)
	_, err = writer.Exec(writer.Rebind(`
		UPDATE turn_change_sets SET terminal_at=?, created_at=?, updated_at=? WHERE task_id=?`), at, at, at, taskID)
	require.NoError(f.t, err)
	_, err = writer.Exec(writer.Rebind(`
		UPDATE task_plan_revisions SET created_at=?, updated_at=? WHERE task_id=?`), at, at, taskID)
	require.NoError(f.t, err)
	_, err = writer.Exec(writer.Rebind(`
		UPDATE task_session_git_snapshots SET created_at=? WHERE session_id=?`), at, sessionID)
	require.NoError(f.t, err)
}

func (f *cleanupFixture) seedHistoryCandidate(
	changeSetID, taskID, sessionID, turnID string,
	legacyBytes, externalBytes int64,
	at time.Time,
) {
	f.t.Helper()
	writer := f.pool.Writer()
	_, err := writer.Exec(writer.Rebind(`
		INSERT INTO turn_change_sets
		(id, task_id, session_id, turn_id, task_environment_id, availability, terminal_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, '', 'ready', ?, ?, ?)`),
		changeSetID, taskID, sessionID, turnID, at, at, at)
	require.NoError(f.t, err)
	repoChangeID := "repo-" + changeSetID
	_, err = writer.Exec(writer.Rebind(`
		INSERT INTO turn_repository_changes
		(id, change_set_id, checkout_id, repository_id, end_commit_oid, availability, content_source,
		 preservation_state, preservation_bytes, created_at, updated_at)
		VALUES (?, ?, ?, 'repo-1', ?, 'ready', 'history_sql', '', ?, ?, ?)`),
		repoChangeID, changeSetID, "checkout-"+changeSetID, "end-"+changeSetID, externalBytes, at, at)
	require.NoError(f.t, err)
	if legacyBytes <= 0 {
		return
	}
	contentID := "content-" + changeSetID
	payload := make([]byte, legacyBytes)
	sum := sha256.Sum256(payload)
	_, err = writer.Exec(writer.Rebind(`
		INSERT INTO turn_change_contents(id, digest, codec, uncompressed_bytes, payload_bytes, created_at)
		VALUES (?, ?, 'none', ?, ?, ?)`), contentID, hex.EncodeToString(sum[:]), legacyBytes, payload, at)
	require.NoError(f.t, err)
	fileChangeID := "file-" + changeSetID
	_, err = writer.Exec(writer.Rebind(`
		INSERT INTO turn_file_changes(id, repository_change_id, checkout_id, path, path_bytes, kind, created_at)
		VALUES (?, ?, ?, 'src/app.go', ?, 'modified', ?)`),
		fileChangeID, repoChangeID, "checkout-"+changeSetID, []byte("src/app.go"), at)
	require.NoError(f.t, err)
	_, err = writer.Exec(writer.Rebind(`
		INSERT INTO turn_change_content_links(file_change_id, variant, content_id, created_at)
		VALUES (?, 'canonical_patch', ?, ?)`), fileChangeID, contentID, at)
	require.NoError(f.t, err)
}

func (f *cleanupFixture) seedStorageFiles(t *testing.T) {
	t.Helper()
	parent := filepath.Dir(f.path)
	backups := filepath.Join(parent, "backups")
	require.NoError(t, os.MkdirAll(backups, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(backups, "backup-a.db"), make([]byte, 4096), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(backups, "backup-b.db"), make([]byte, 2048), 0o644))
	require.NoError(t, os.WriteFile(f.path+".pre-compact-20261217T010203.000000000Z.bak", make([]byte, 512), 0o644))
	recoveryDir := filepath.Join(parent, "recovery", "kandev-recovery-20261217")
	require.NoError(t, os.MkdirAll(recoveryDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(recoveryDir, "kandev-before-offline-repair.db"), make([]byte, 256), 0o644))
}
