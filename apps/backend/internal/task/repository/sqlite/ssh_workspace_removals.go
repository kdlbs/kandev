package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

func (r *Repository) initSSHWorkspaceRemovalsSchema() error {
	_, err := r.db.ExecContext(r.migrationContext(), `CREATE TABLE IF NOT EXISTS ssh_workspace_removals (
 id TEXT PRIMARY KEY,
 host_fingerprint TEXT NOT NULL,
 host TEXT NOT NULL,
 port INTEGER NOT NULL,
 ssh_user TEXT NOT NULL,
 root TEXT NOT NULL,
 name TEXT NOT NULL,
 task_id TEXT NOT NULL,
 phase TEXT NOT NULL CHECK (phase IN ('checked', 'deleting')),
 created_at TIMESTAMP NOT NULL,
 updated_at TIMESTAMP NOT NULL
 )`)
	return err
}

const sshWorkspaceRemovalColumns = `id, host_fingerprint, host, port, ssh_user, root, name, task_id, phase, created_at, updated_at`

func (r *Repository) CreateSSHWorkspaceRemoval(ctx context.Context, record *models.SSHWorkspaceRemoval) error {
	if record == nil || record.ID == "" || record.HostFingerprint == "" || record.Root == "" || record.Name == "" || record.Phase != models.SSHWorkspaceRemovalChecked {
		return errors.New("invalid SSH workspace removal record")
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`INSERT INTO ssh_workspace_removals (`+sshWorkspaceRemovalColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		record.ID, record.HostFingerprint, record.Host, record.Port, record.SSHUser, record.Root, record.Name, record.TaskID, record.Phase, now, now)
	if err == nil {
		record.CreatedAt = now
		record.UpdatedAt = now
	}
	return err
}

func (r *Repository) ListSSHWorkspaceRemovals(ctx context.Context, host models.SSHWorkspaceRemovalHost) ([]*models.SSHWorkspaceRemoval, error) {
	records := make([]*models.SSHWorkspaceRemoval, 0)
	err := r.ro.SelectContext(ctx, &records, r.ro.Rebind(`SELECT `+sshWorkspaceRemovalColumns+` FROM ssh_workspace_removals
 WHERE host_fingerprint=? AND host=? AND port=? AND ssh_user=? ORDER BY created_at, id`),
		host.HostFingerprint, host.Host, host.Port, host.SSHUser)
	return records, err
}

func (r *Repository) MarkSSHWorkspaceRemovalDeleting(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`UPDATE ssh_workspace_removals SET phase=?, updated_at=? WHERE id=?`),
		models.SSHWorkspaceRemovalDeleting, time.Now().UTC(), id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != 1 {
		return sql.ErrNoRows
	}
	return err
}

func (r *Repository) DeleteSSHWorkspaceRemoval(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`DELETE FROM ssh_workspace_removals WHERE id=?`), id)
	return err
}
