package sqlite

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

func cleanupJobScanFixture(t *testing.T) *sqlx.DB {
	t.Helper()
	d, err := sqlx.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, d.Close()) })
	d.SetMaxOpenConns(1)
	_, err = d.Exec(`
	CREATE TABLE task_resource_cleanup_jobs(id TEXT PRIMARY KEY,task_id TEXT NOT NULL,state TEXT NOT NULL,
	 completed_at TIMESTAMP,resource_snapshot TEXT NOT NULL DEFAULT '{}',workspace_protection TEXT NOT NULL DEFAULT 'unclassified');
	INSERT INTO task_resource_cleanup_jobs VALUES('job','task','succeeded','2020-01-01','{"progress":"x"}','');
	`)
	require.NoError(t, err)
	return d
}

// A succeeded job is reduced only while no row of its task is still read by the
// workspace protection inventory (retention.LoadForTask).
func TestSucceededCleanupJobEligibleKeepsProtectedTasks(t *testing.T) {
	cutoff := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name, mutation string
		want           bool
	}{
		{"ordinary succeeded job", "", true},
		{"completed at cutoff", `UPDATE task_resource_cleanup_jobs SET completed_at='2026-01-01T00:00:00Z'`, true},
		{"recent completion", `UPDATE task_resource_cleanup_jobs SET completed_at='2026-06-01'`, false},
		{"unreadable completion", `UPDATE task_resource_cleanup_jobs SET completed_at='invalid'`, false},
		{"not succeeded", `UPDATE task_resource_cleanup_jobs SET state='failed'`, false},
		{"retained workspace", `UPDATE task_resource_cleanup_jobs SET workspace_protection='retain'`, false},
		{"unknown protection", `UPDATE task_resource_cleanup_jobs SET workspace_protection='unknown'`, false},
		{"unclassified protection", `UPDATE task_resource_cleanup_jobs SET workspace_protection='unclassified'`, false},
		{"finished cleanup protection", `UPDATE task_resource_cleanup_jobs SET workspace_protection='cleanup'`, true},
		{"sibling retains workspace", `INSERT INTO task_resource_cleanup_jobs VALUES('other','task','succeeded','2020-01-01','{}','retain')`, false},
		{"sibling cleanup unfinished", `INSERT INTO task_resource_cleanup_jobs VALUES('other','task','running',NULL,'{}','cleanup')`, false},
		{"sibling cleanup finished", `INSERT INTO task_resource_cleanup_jobs VALUES('other','task','cancelled',NULL,'{}','cleanup')`, true},
		{"other task retains", `INSERT INTO task_resource_cleanup_jobs VALUES('other','task-2','succeeded','2020-01-01','{}','retain')`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := cleanupJobScanFixture(t)
			if tt.mutation != "" {
				_, err := d.Exec(tt.mutation)
				require.NoError(t, err)
			}
			got, err := SucceededCleanupJobEligible(context.Background(), d, "sqlite3", "job", cutoff)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestSucceededCleanupJobEligibleRejectsOtherDrivers(t *testing.T) {
	d := cleanupJobScanFixture(t)
	_, err := SucceededCleanupJobEligible(context.Background(), d, "postgres", "job", time.Now())
	require.Error(t, err)
}

// A body is loaded only while it still has the measured size, so a read outside
// the writer never pulls more than the bytes the batch admitted.
func TestCleanupSnapshotBodyRequiresMeasuredSize(t *testing.T) {
	ctx := context.Background()
	d := cleanupJobScanFixture(t)
	size, err := CleanupJobSnapshotBytes(ctx, d, "job")
	require.NoError(t, err)
	body, err := CleanupJobSnapshotBody(ctx, d, "job", size)
	require.NoError(t, err)
	require.Equal(t, `{"progress":"x"}`, body)
	_, err = CleanupJobSnapshotBody(ctx, d, "job", size-1)
	require.ErrorIs(t, err, sql.ErrNoRows)
}

// The rewrite only applies to the value the reduction was computed from, and
// only while the job is still succeeded.
func TestWriteReducedCleanupSnapshotIsCompareAndSwap(t *testing.T) {
	ctx := context.Background()
	d := cleanupJobScanFixture(t)
	tx, err := d.Beginx()
	require.NoError(t, err)
	require.Error(t, WriteReducedCleanupSnapshot(ctx, tx, "job", `{"progress":"other"}`, `{}`))
	require.NoError(t, WriteReducedCleanupSnapshot(ctx, tx, "job", `{"progress":"x"}`, `{}`))
	require.NoError(t, tx.Commit())

	_, err = d.Exec(`UPDATE task_resource_cleanup_jobs SET state='failed',resource_snapshot='{"a":1}'`)
	require.NoError(t, err)
	tx, err = d.Beginx()
	require.NoError(t, err)
	require.Error(t, WriteReducedCleanupSnapshot(ctx, tx, "job", `{"a":1}`, `{}`))
	require.NoError(t, tx.Rollback())
}

func TestNextSucceededCleanupJobIDHonorsWindowAndUpper(t *testing.T) {
	ctx := context.Background()
	d := cleanupJobScanFixture(t)
	_, err := d.Exec(`INSERT INTO task_resource_cleanup_jobs VALUES('job2','task','succeeded','2026-06-01','{}','cleanup'),
	 ('job3','task','succeeded','2020-01-01','{}','cleanup')`)
	require.NoError(t, err)
	cutoff := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	upper, err := SucceededCleanupUpperJobID(ctx, d)
	require.NoError(t, err)
	require.Equal(t, "job3", upper)
	id, err := NextSucceededCleanupJobID(ctx, d, "job", upper, cutoff)
	require.NoError(t, err)
	require.Equal(t, "job3", id, "job2 is inside the window and is skipped by the cursor")
	_, err = NextSucceededCleanupJobID(ctx, d, "job", "job2", cutoff)
	require.ErrorIs(t, err, sql.ErrNoRows)
}
