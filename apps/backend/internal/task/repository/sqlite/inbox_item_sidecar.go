package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

const inboxItemSidecarSchemaDDL = `
	CREATE TABLE IF NOT EXISTS inbox_item_sidecar (
		user_id TEXT NOT NULL,
		workspace_id TEXT NOT NULL,
		item_kind TEXT NOT NULL,
		item_key TEXT NOT NULL,
		revision TEXT NOT NULL DEFAULT '',
		state TEXT NOT NULL CHECK (state IN ('snoozed', 'dismissed')),
		snooze_until TIMESTAMP,
		updated_at TIMESTAMP NOT NULL,
		PRIMARY KEY (user_id, item_kind, item_key),
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);
	CREATE INDEX IF NOT EXISTS idx_inbox_item_sidecar_scope
		ON inbox_item_sidecar (user_id, workspace_id, state, snooze_until);
`

func (r *Repository) initInboxItemSidecarSchema() error {
	_, err := r.db.ExecContext(r.migrationContext(), inboxItemSidecarSchemaDDL)
	return err
}

func (r *Repository) UpsertInboxItemSidecar(
	ctx context.Context,
	entry models.InboxItemSidecar,
	now time.Time,
) error {
	if entry.UserID == "" || entry.WorkspaceID == "" || entry.Kind == "" || entry.Key == "" {
		return fmt.Errorf("UpsertInboxItemSidecar: user, workspace, kind, and key are required")
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, tx.Rebind(`
		DELETE FROM inbox_item_sidecar
		WHERE user_id = ? AND state = ? AND snooze_until <= ?
	`), entry.UserID, string(models.InboxItemSidecarSnoozed), now); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`
		INSERT INTO inbox_item_sidecar
			(user_id, workspace_id, item_kind, item_key, revision, state, snooze_until, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, item_kind, item_key) DO UPDATE SET
			workspace_id = excluded.workspace_id,
			revision = excluded.revision,
			state = excluded.state,
			snooze_until = excluded.snooze_until,
			updated_at = excluded.updated_at
	`), entry.UserID, entry.WorkspaceID, string(entry.Kind), entry.Key, entry.Revision,
		string(entry.State), entry.SnoozeUntil, entry.UpdatedAt)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) DeleteInboxItemSidecar(
	ctx context.Context,
	userID, workspaceID string,
	kind models.InboxItemKind,
	key string,
) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM inbox_item_sidecar
		WHERE user_id = ? AND workspace_id = ? AND item_kind = ? AND item_key = ?
	`), userID, workspaceID, string(kind), key)
	return err
}

func (r *Repository) ListInboxItemSidecars(
	ctx context.Context,
	userID, workspaceID string,
	now time.Time,
) ([]models.InboxItemSidecar, error) {
	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(`
		SELECT user_id, workspace_id, item_kind, item_key, revision, state, snooze_until, updated_at
		FROM inbox_item_sidecar
		WHERE user_id = ? AND workspace_id = ?
		  AND (state = ? OR (state = ? AND snooze_until > ?))
		ORDER BY updated_at ASC, item_kind ASC, item_key ASC
	`), userID, workspaceID, string(models.InboxItemSidecarDismissed), string(models.InboxItemSidecarSnoozed), now)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var entries []models.InboxItemSidecar
	for rows.Next() {
		var entry models.InboxItemSidecar
		var until sql.NullTime
		if err := rows.Scan(&entry.UserID, &entry.WorkspaceID, &entry.Kind, &entry.Key,
			&entry.Revision, &entry.State, &until, &entry.UpdatedAt); err != nil {
			return nil, err
		}
		if until.Valid {
			entry.SnoozeUntil = &until.Time
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}
