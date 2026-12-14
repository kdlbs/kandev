package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

const profileSecretBindingColumns = `workspace_id, slot_id, profile_kind, profile_id, secret_id, revision, created_at, updated_at`

func (r *Repository) initProfileSecretBindingsSchema() error {
	if err := r.migrate.Apply("workspace_profile_secret_bindings.table", `CREATE TABLE IF NOT EXISTS workspace_profile_secret_bindings (
 workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
 slot_id TEXT NOT NULL,
 profile_kind TEXT NOT NULL CHECK (profile_kind IN ('agent', 'executor')),
 profile_id TEXT NOT NULL,
 secret_id TEXT NOT NULL DEFAULT '',
 revision BIGINT NOT NULL CHECK (revision > 0),
 created_at TIMESTAMP NOT NULL,
 updated_at TIMESTAMP NOT NULL,
 PRIMARY KEY (workspace_id, slot_id)
 )`); err != nil {
		return err
	}
	return r.migrate.Apply("workspace_profile_secret_bindings.owner", `CREATE INDEX IF NOT EXISTS idx_workspace_profile_secret_bindings_owner ON workspace_profile_secret_bindings(profile_kind, profile_id)`)
}

// ListProfileSecretBindings includes retained unbound tombstones.
func (r *Repository) ListProfileSecretBindings(ctx context.Context, workspaceID string) ([]models.ProfileSecretBinding, error) {
	rows := make([]models.ProfileSecretBinding, 0)
	err := r.ro.SelectContext(ctx, &rows, r.ro.Rebind(`SELECT `+profileSecretBindingColumns+` FROM workspace_profile_secret_bindings WHERE workspace_id = ? ORDER BY slot_id`), workspaceID)
	return rows, err
}

// GetProfileSecretBinding returns nil for a slot that has never been bound.
func (r *Repository) GetProfileSecretBinding(ctx context.Context, workspaceID, slotID string) (*models.ProfileSecretBinding, error) {
	return getProfileSecretBinding(ctx, r.ro, workspaceID, slotID)
}

type profileSecretBindingReader interface {
	GetContext(context.Context, any, string, ...any) error
	Rebind(string) string
}

func getProfileSecretBinding(ctx context.Context, reader profileSecretBindingReader, workspaceID, slotID string) (*models.ProfileSecretBinding, error) {
	row := &models.ProfileSecretBinding{}
	err := reader.GetContext(ctx, row, reader.Rebind(`SELECT `+profileSecretBindingColumns+` FROM workspace_profile_secret_bindings WHERE workspace_id = ? AND slot_id = ?`), workspaceID, slotID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return row, err
}

// DeleteProfileSecretBindingsByProfile removes configuration owned by a hard-deleted profile.
func (r *Repository) DeleteProfileSecretBindingsByProfile(ctx context.Context, kind, profileID string) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`DELETE FROM workspace_profile_secret_bindings WHERE profile_kind = ? AND profile_id = ?`), kind, profileID)
	return err
}

func deleteExecutorProfileSecretBindings(ctx context.Context, tx *sqlx.Tx, profileID string) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM workspace_profile_secret_bindings WHERE profile_kind = 'executor' AND profile_id = ?`), profileID)
	return err
}
