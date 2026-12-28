package sqlite

import (
	"context"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/stretchr/testify/require"
	"testing"
)

// @covers AC-EXECUTORS-SSH-WORKSPACES-003.5
func TestSSHWorkspaceRemovalSchemaReplaysWithoutLosingRecords(t *testing.T) {
	r := newRepoForEntityTests(t)
	ctx := context.Background()
	_, err := r.db.ExecContext(ctx, `INSERT INTO ssh_workspace_removals
 (id, host_fingerprint, host, port, ssh_user, root, name, task_id, phase, created_at, updated_at)
 VALUES ('removal', 'pin', 'host', 22, 'user', '/root', 'task-owner', 'owner', 'checked', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)
	require.NoError(t, err)
	require.NoError(t, r.initSchema())
	var phase string
	require.NoError(t, r.ro.GetContext(ctx, &phase, `SELECT phase FROM ssh_workspace_removals WHERE id='removal'`))
	require.Equal(t, "checked", phase)
}

type removalRepository interface {
	CreateSSHWorkspaceRemoval(context.Context, *models.SSHWorkspaceRemoval) error
	ListSSHWorkspaceRemovals(context.Context, models.SSHWorkspaceRemovalHost) ([]*models.SSHWorkspaceRemoval, error)
	MarkSSHWorkspaceRemovalDeleting(context.Context, string) error
	DeleteSSHWorkspaceRemoval(context.Context, string) error
}

func TestSSHWorkspaceRemovalRecords(t *testing.T) {
	r := newRepoForEntityTests(t)
	checkSSHWorkspaceRemovalRecords(t, r)
}

func TestSSHWorkspaceRemovalRecordsPostgres(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	r, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	checkSSHWorkspaceRemovalRecords(t, r)
}

func checkSSHWorkspaceRemovalRecords(t *testing.T, r *Repository) {
	t.Helper()
	ctx := context.Background()
	storage, ok := any(r).(removalRepository)
	require.True(t, ok, "repository must persist and recover removal records")
	record := &models.SSHWorkspaceRemoval{ID: "record", HostFingerprint: "pin", Host: "host", Port: 22,
		SSHUser: "user", Root: "/root", Name: "task-owner", TaskID: "owner", Phase: "checked"}
	require.NoError(t, storage.CreateSSHWorkspaceRemoval(ctx, record))
	require.Error(t, storage.CreateSSHWorkspaceRemoval(ctx, record))
	require.NoError(t, r.Close())
	reopened, err := NewWithDB(r.db, r.ro, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = reopened.Close() })
	storage = any(reopened).(removalRepository)
	host := models.SSHWorkspaceRemovalHost{HostFingerprint: "pin", Host: "host", Port: 22, SSHUser: "user"}
	rows, err := storage.ListSSHWorkspaceRemovals(ctx, host)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, *record, *rows[0])
	for _, change := range []func(*models.SSHWorkspaceRemovalHost){
		func(h *models.SSHWorkspaceRemovalHost) { h.HostFingerprint = "other" },
		func(h *models.SSHWorkspaceRemovalHost) { h.Host = "other" },
		func(h *models.SSHWorkspaceRemovalHost) { h.Port = 2222 },
		func(h *models.SSHWorkspaceRemovalHost) { h.SSHUser = "other" },
	} {
		other := host
		change(&other)
		rows, err = storage.ListSSHWorkspaceRemovals(ctx, other)
		require.NoError(t, err)
		require.Empty(t, rows)
	}
	require.NoError(t, storage.MarkSSHWorkspaceRemovalDeleting(ctx, record.ID))
	rows, err = storage.ListSSHWorkspaceRemovals(ctx, host)
	require.NoError(t, err)
	require.Equal(t, "deleting", rows[0].Phase)
	require.NoError(t, storage.DeleteSSHWorkspaceRemoval(ctx, record.ID))
	rows, err = storage.ListSSHWorkspaceRemovals(ctx, host)
	require.NoError(t, err)
	require.Empty(t, rows)
}
