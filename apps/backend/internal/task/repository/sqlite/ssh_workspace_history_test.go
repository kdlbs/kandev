package sqlite

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestSSHWorkspaceCleanupHistory(t *testing.T) {
	checkSSHWorkspaceCleanupHistory(t, newRepoForEntityTests(t))
}

func TestSSHWorkspaceCleanupHistoryPostgres(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	checkSSHWorkspaceCleanupHistory(t, repo)
}

func checkSSHWorkspaceCleanupHistory(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := t.Context()
	baseline := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	for i, id := range []string{"old", "new"} {
		_, err := repo.db.ExecContext(ctx, repo.db.Rebind(`INSERT INTO task_resource_cleanup_jobs
   (id,operation_id,task_id,trigger,state,resource_snapshot,created_at,updated_at)
   VALUES (?,?,?,'delete','completed',?,?,?)`), id, "operation-"+id, "deleted-task", `{"ssh_task_dirs":[{"task_dir":"/work/tasks/kept"}]}`, baseline, baseline.Add(time.Duration(i)*time.Minute))
		require.NoError(t, err)
	}
	jobs, err := repo.ListSSHWorkspaceCleanupJobs(ctx)
	require.NoError(t, err)
	require.Len(t, jobs, 2)
	require.Equal(t, "new", jobs[0].ID)
	require.Equal(t, "deleted-task", jobs[0].TaskID)
	require.Contains(t, jobs[0].ResourceSnapshot, "/work/tasks/kept")
	require.Equal(t, "old", jobs[1].ID)
}
