package sqlite

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
)

func cleanupJobScanFixture(t *testing.T) *sqlx.DB {
	t.Helper()
	d, err := sqlx.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, d.Close()) })
	d.SetMaxOpenConns(1)
	_, err = d.Exec(`
	CREATE TABLE task_resource_cleanup_jobs(id TEXT PRIMARY KEY,task_id TEXT NOT NULL,state TEXT NOT NULL,
	 completed_at TIMESTAMP,resource_snapshot TEXT NOT NULL DEFAULT '{}',workspace_protection TEXT NOT NULL DEFAULT 'unclassified',
	 created_at TIMESTAMP NOT NULL DEFAULT '2020-01-01T00:00:00Z');
	INSERT INTO task_resource_cleanup_jobs(id,task_id,state,completed_at,resource_snapshot,workspace_protection)
	 VALUES('job','task','succeeded','2020-01-01','{"progress":"x"}','');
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
		{"impossible calendar date", `UPDATE task_resource_cleanup_jobs SET completed_at='2020-02-30T00:00:00Z'`, false},
		{"not succeeded", `UPDATE task_resource_cleanup_jobs SET state='failed'`, false},
		{"retained workspace", `UPDATE task_resource_cleanup_jobs SET workspace_protection='retain'`, false},
		{"unknown protection", `UPDATE task_resource_cleanup_jobs SET workspace_protection='unknown'`, false},
		{"unclassified protection", `UPDATE task_resource_cleanup_jobs SET workspace_protection='unclassified'`, false},
		{"finished cleanup protection", `UPDATE task_resource_cleanup_jobs SET workspace_protection='cleanup'`, true},
		{"sibling retains workspace", `INSERT INTO task_resource_cleanup_jobs(id,task_id,state,completed_at,resource_snapshot,workspace_protection) VALUES('other','task','succeeded','2020-01-01','{}','retain')`, false},
		{"sibling cleanup unfinished", `INSERT INTO task_resource_cleanup_jobs(id,task_id,state,completed_at,resource_snapshot,workspace_protection) VALUES('other','task','running',NULL,'{}','cleanup')`, false},
		{"sibling cleanup finished", `INSERT INTO task_resource_cleanup_jobs(id,task_id,state,completed_at,resource_snapshot,workspace_protection) VALUES('other','task','cancelled',NULL,'{}','cleanup')`, true},
		{"other task retains", `INSERT INTO task_resource_cleanup_jobs(id,task_id,state,completed_at,resource_snapshot,workspace_protection) VALUES('other','task-2','succeeded','2020-01-01','{}','retain')`, true},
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

func TestTaskResourceCleanupStateIDIndexSupportsRetentionCursor(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			repo := newRetentionTestRepo(t, engine)
			const indexName = "idx_task_resource_cleanup_jobs_state_id"
			if _, err := repo.db.Exec(`DROP INDEX IF EXISTS ` + indexName); err != nil {
				t.Fatalf("drop retention cursor index: %v", err)
			}
			if err := repo.initTaskResourceCleanupSchema(); err != nil {
				t.Fatalf("replay cleanup schema: %v", err)
			}
			assertCleanupStateIDIndex(t, repo, indexName)
			if err := repo.initTaskResourceCleanupSchema(); err != nil {
				t.Fatalf("replay cleanup schema again: %v", err)
			}
			assertCleanupStateIDIndex(t, repo, indexName)

			if engine == "SQLite" {
				rows, err := repo.db.Queryx(`EXPLAIN QUERY PLAN SELECT id FROM task_resource_cleanup_jobs
					WHERE state=? AND id>? AND id<=? AND completed_at IS NOT NULL
					AND julianday(completed_at)<=julianday(?) ORDER BY id LIMIT 1`, "succeeded", "", "z", "2026-01-01")
				require.NoError(t, err)
				defer func() { require.NoError(t, rows.Close()) }()
				var details []string
				for rows.Next() {
					var id, parent, notUsed int
					var detail string
					require.NoError(t, rows.Scan(&id, &parent, &notUsed, &detail))
					details = append(details, detail)
				}
				require.NoError(t, rows.Err())
				require.Contains(t, strings.Join(details, "\n"), indexName)
			}
		})
	}
}

func assertCleanupStateIDIndex(t *testing.T, repo *Repository, indexName string) {
	t.Helper()
	var exists bool
	var err error
	if dialect.IsPostgres(repo.db.DriverName()) {
		err = repo.db.Get(&exists, `SELECT EXISTS (SELECT 1 FROM pg_indexes
			WHERE schemaname=current_schema() AND tablename='task_resource_cleanup_jobs' AND indexname=$1)`, indexName)
	} else {
		err = repo.db.Get(&exists, `SELECT EXISTS (SELECT 1 FROM sqlite_master
			WHERE type='index' AND name=?)`, indexName)
	}
	require.NoError(t, err)
	require.True(t, exists, "missing index %s", indexName)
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
	_, err := d.Exec(`INSERT INTO task_resource_cleanup_jobs(id,task_id,state,completed_at,resource_snapshot,workspace_protection)
	 VALUES('job2','task','succeeded','2020-02-30T00:00:00Z','{}','cleanup'),
	 ('job3','task','succeeded','2020-01-01','{}','cleanup')`)
	require.NoError(t, err)
	cutoff := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	upper, err := SucceededCleanupUpperJobID(ctx, d)
	require.NoError(t, err)
	require.Equal(t, "job3", upper)
	id, err := NextSucceededCleanupJobID(ctx, d, "job", upper, cutoff, cutoff.Add(24*time.Hour))
	require.NoError(t, err)
	require.Equal(t, "job3", id, "job2 has an impossible completion date and is skipped")
	_, err = NextSucceededCleanupJobID(ctx, d, "job", "job2", cutoff, cutoff.Add(24*time.Hour))
	require.ErrorIs(t, err, sql.ErrNoRows)
}

func TestNextSucceededCleanupJobIDExcludesJobsCreatedAfterSnapshot(t *testing.T) {
	ctx := context.Background()
	d := cleanupJobScanFixture(t)
	snapshotAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	_, err := d.Exec(`INSERT INTO task_resource_cleanup_jobs(id,task_id,state,completed_at,resource_snapshot,workspace_protection,created_at)
	 VALUES('job3','task','succeeded','2020-01-01','{}','cleanup','2020-01-01T00:00:00Z')`)
	require.NoError(t, err)
	upper, err := SucceededCleanupUpperJobID(ctx, d)
	require.NoError(t, err)
	require.Equal(t, "job3", upper)
	_, err = d.Exec(`DELETE FROM task_resource_cleanup_jobs WHERE id='job3'`)
	require.NoError(t, err)
	_, err = d.Exec(`INSERT INTO task_resource_cleanup_jobs(id,task_id,state,completed_at,resource_snapshot,workspace_protection,created_at)
	 VALUES('job2','task','succeeded','2020-01-01','{}','cleanup','2026-01-01T00:00:01Z')`)
	require.NoError(t, err)

	_, err = NextSucceededCleanupJobID(ctx, d, "job", upper, snapshotAt, snapshotAt)
	require.ErrorIs(t, err, sql.ErrNoRows)
}
