package sqlite

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

func TestCleanupEligibilityBudgetSupportsLargeTasks(t *testing.T) {
	d := payloadScanFixture(t)
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	cutoff := old.AddDate(0, 0, 1)
	_, err := d.Exec(`ALTER TABLE tasks ADD COLUMN archived_at TIMESTAMP`)
	require.NoError(t, err)

	_, err = payloadTaskEligibleWithin(context.Background(), d, "task", cutoff, 0)
	require.ErrorIs(t, err, ErrPayloadEligibilityBudget)

	eligible, err := cleanupPreviewTaskEligible(context.Background(), d, "sqlite3", "finished_or_archived", "task", cutoff)
	require.NoError(t, err)
	require.True(t, eligible)

	_, err = d.Exec(`UPDATE tasks SET state='TODO', archived_at=? WHERE id='task'`, old.Format(time.RFC3339Nano))
	require.NoError(t, err)
	archived, err := cleanupPreviewTaskEligible(context.Background(), d, "sqlite3", "finished_or_archived", "task", cutoff)
	require.NoError(t, err)
	require.True(t, archived, "archived tasks exercise the extended eligibility path")
}

func TestApplyCleanupJobSkipsEligibilityBudgetTimeout(t *testing.T) {
	d, err := sqlx.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, d.Close()) })
	_, err = d.Exec(`CREATE TABLE task_resource_cleanup_jobs(
		id TEXT PRIMARY KEY,
		resource_snapshot TEXT NOT NULL,
		task_id TEXT NOT NULL DEFAULT '',
		state TEXT NOT NULL DEFAULT '',
		completed_at TIMESTAMP,
		workspace_protection TEXT NOT NULL DEFAULT 'cleanup')`)
	require.NoError(t, err)
	snapshot := `{"workspace_id":"ws-1","debug":"payload"}`
	_, err = d.Exec(`INSERT INTO task_resource_cleanup_jobs(id, resource_snapshot) VALUES('job-1', ?)`, snapshot)
	require.NoError(t, err)

	previous := cleanupJobEligibility
	t.Cleanup(func() { cleanupJobEligibility = previous })
	cleanupJobEligibility = func(context.Context, archivedRetentionQueryer, string, string, time.Time) (bool, error) {
		return false, fmt.Errorf("%w: %w", ErrCleanupSnapshotEligibilityBudget, context.DeadlineExceeded)
	}

	tx, err := d.BeginTxx(context.Background(), nil)
	require.NoError(t, err)
	repo := &Repository{db: d}
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	result, err := repo.ApplyCleanupPage(context.Background(), tx, CleanupApplyRequest{
		Category: cleanupCategoryCleanupJobs,
		Scope:    "finished_or_archived",
		Cutoff:   now.AddDate(0, 0, -30),
		Now:      now,
		Items: []CleanupCandidateItem{{
			Category: cleanupCategoryCleanupJobs,
			Owner:    cleanupCategoryCleanupJobs,
			Key:      "job-1",
			Version:  cleanupSHA(snapshot),
		}},
	})
	require.NoError(t, err)
	require.Zero(t, result.Applied)
	require.Equal(t, int64(1), result.Skipped["eligibility_budget"])
	require.NoError(t, tx.Commit())
	var stored string
	require.NoError(t, d.Get(&stored, `SELECT resource_snapshot FROM task_resource_cleanup_jobs WHERE id='job-1'`))
	require.Equal(t, snapshot, stored)
}

func TestDuplicateSnapshotScannerHonorsEmptyUpperBound(t *testing.T) {
	d := payloadScanFixture(t)
	_, err := d.Exec(`CREATE TABLE task_session_git_snapshots(
		id TEXT PRIMARY KEY, session_id TEXT, task_environment_id TEXT, metadata TEXT,
		content_digest TEXT, head_commit TEXT, files TEXT, files_packed BLOB, branch TEXT, remote_branch TEXT,
		base_commit TEXT, triggered_by TEXT, snapshot_type TEXT, created_at TIMESTAMP)`)
	require.NoError(t, err)
	insert := `INSERT INTO task_session_git_snapshots
		(id, session_id, task_environment_id, metadata, content_digest, head_commit, files,
		 branch, remote_branch, base_commit, triggered_by, snapshot_type, created_at)
		VALUES (?, 'session', '', '{}', 'digest', ?, '', '', '', '', 'manual', 'snapshot', ?)`
	_, err = d.Exec(insert, "old", "head", "2020-01-01")
	require.NoError(t, err)
	_, err = d.Exec(insert, "new", "head", "2020-01-02")
	require.NoError(t, err)

	repo := &Repository{ro: d}
	state := &cleanupPageState{
		skipped: map[string]int64{}, limit: 10, byteLimit: 1 << 20,
		deadline: time.Now().Add(time.Minute),
	}
	cursor := &CleanupPreviewCursor{Category: cleanupCategoryDuplicateSnapshots}
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	done, err := repo.scanCleanupDuplicateSnapshots(context.Background(), CleanupPreviewRequest{
		Scope:   "finished_or_archived",
		Now:     now,
		Cutoffs: map[string]time.Time{cleanupCategoryDuplicateSnapshots: now.AddDate(0, 0, -30)},
	}, CleanupUpper{}, cursor, state)
	require.NoError(t, err)
	require.True(t, done)
	require.Empty(t, state.items)
	require.Empty(t, state.skipped)
}
