package secrets

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kandev/kandev/internal/db"
)

// SharedSecretStore is the store surface for workspace-owned secrets and their
// usage records. The service calls it only after checking the shared-secret
// authority.
type SharedSecretStore interface {
	CreateShared(ctx context.Context, secret *SecretWithValue) error
	GetShared(ctx context.Context, id, workspaceID string) (*Secret, error)
	RevealShared(ctx context.Context, id, workspaceID string) (string, error)
	RevealSharedSnapshot(ctx context.Context, id, workspaceID string) (*Secret, string, string, error)
	SharedSecretRevision(ctx context.Context, id, workspaceID string) (string, error)
	UpdateShared(ctx context.Context, id, workspaceID string, req *UpdateSecretRequest) error
	DeleteShared(ctx context.Context, id, workspaceID string) error
	ListShared(ctx context.Context, workspaceID string) ([]*SecretListItem, error)

	InsertSharedSecretUse(ctx context.Context, use *SharedSecretUse) error
	ListSharedSecretUses(ctx context.Context, secretID, workspaceID string, limit int) ([]*SharedSecretUse, error)
	SharedSecretIDsForTask(ctx context.Context, taskID string) ([]string, error)
	SharedSecretUsesForTask(ctx context.Context, taskID string) ([]*SharedSecretUse, error)
	SharedSecretWorkspaceIDForTaskSecret(ctx context.Context, secretID string) (string, error)
}

var _ SharedSecretStore = (*sqliteStore)(nil)

// initSharedSchema creates the shared-secret usage table and its indexes.
func (s *sqliteStore) initSharedSchema() error {
	schema := `
	CREATE TABLE IF NOT EXISTS shared_secret_uses (
		id                TEXT PRIMARY KEY,
		secret_id         TEXT NOT NULL,
		workspace_id      TEXT NOT NULL,
		task_id           TEXT NOT NULL DEFAULT '',
		session_id        TEXT NOT NULL DEFAULT '',
		automation_run_id TEXT NOT NULL DEFAULT '',
		actor_user_id     TEXT NOT NULL DEFAULT '',
		env_key           TEXT NOT NULL DEFAULT '',
		grant_authorized  BOOLEAN NOT NULL DEFAULT FALSE,
		used_at           TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	);`
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("shared secret uses schema init: %w", err)
	}
	migrate := db.NewRequiredMigrateLogger(s.db, nil)
	_ = migrate.Apply("shared_secret_uses.org_id", "ALTER TABLE shared_secret_uses ADD COLUMN org_id TEXT NOT NULL DEFAULT ''")
	_ = migrate.Apply("shared_secret_uses.owner_kind", "ALTER TABLE shared_secret_uses ADD COLUMN owner_kind TEXT NOT NULL DEFAULT 'workspace'")
	_ = migrate.Apply("shared_secret_uses.grant_authorized",
		"ALTER TABLE shared_secret_uses ADD COLUMN grant_authorized BOOLEAN NOT NULL DEFAULT FALSE")
	if err := migrate.Err(); err != nil {
		return fmt.Errorf("required shared secret uses migration: %w", err)
	}
	indexes := []string{
		`CREATE INDEX IF NOT EXISTS idx_shared_secret_uses_secret_time ON shared_secret_uses (secret_id, used_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_shared_secret_uses_task ON shared_secret_uses (task_id)`,
	}
	for _, index := range indexes {
		if _, err := s.db.Exec(index); err != nil {
			return fmt.Errorf("shared secret uses index init: %w", err)
		}
	}
	return nil
}

// CreateShared inserts a workspace-owned secret. The creator is recorded for
// diagnostics only and never grants authority.
func (s *sqliteStore) CreateShared(ctx context.Context, secret *SecretWithValue) error {
	if secret == nil {
		return fmt.Errorf("secret is required")
	}
	if secret.Scope != ScopeWorkspace || strings.TrimSpace(secret.WorkspaceID) == "" {
		return fmt.Errorf("workspace-owned secrets require the workspace scope")
	}
	if secret.ID == "" {
		secret.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	secret.OwnerKind = OwnerKindWorkspace
	secret.UsePolicy = normalizeUsePolicy(secret.UsePolicy)
	secret.CreatedAt = now
	secret.UpdatedAt = now

	ciphertext, nonce, err := Encrypt([]byte(secret.Value), s.crypto.Key())
	if err != nil {
		return fmt.Errorf("encrypt secret: %w", err)
	}
	_, err = s.db.ExecContext(ctx, s.db.Rebind(`
		INSERT INTO secrets (id, name, user_id, scope, owner_kind, use_policy, team_managed, workspace_id, encrypted_value, nonce, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		secret.ID, secret.Name, scopeOwner(ctx), ScopeWorkspace, OwnerKindWorkspace, secret.UsePolicy, secret.TeamManaged,
		secret.WorkspaceID, ciphertext, nonce, now, now,
	)
	if err != nil {
		return fmt.Errorf("insert shared secret: %w", err)
	}
	return nil
}

// GetShared returns a workspace-owned secret's metadata in the given workspace.
func (s *sqliteStore) GetShared(ctx context.Context, id, workspaceID string) (*Secret, error) {
	var row secretRow
	err := s.ro.GetContext(ctx, &row, s.ro.Rebind(`
		SELECT id, name, user_id, scope, owner_kind, use_policy, team_managed, workspace_id, created_at, updated_at
		FROM secrets WHERE id = ? AND owner_kind = ? AND workspace_id = ?`),
		id, OwnerKindWorkspace, workspaceID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
		}
		return nil, fmt.Errorf("get shared secret: %w", err)
	}
	return row.toSecret(), nil
}

// RevealShared decrypts a workspace-owned secret in the given workspace.
func (s *sqliteStore) RevealShared(ctx context.Context, id, workspaceID string) (string, error) {
	if _, err := s.GetShared(ctx, id, workspaceID); err != nil {
		return "", err
	}
	var ciphertext, nonce []byte
	err := s.ro.QueryRowContext(ctx, s.ro.Rebind(`
		SELECT encrypted_value, nonce FROM secrets
		WHERE id = ? AND owner_kind = ? AND workspace_id = ?`),
		id, OwnerKindWorkspace, workspaceID).Scan(&ciphertext, &nonce)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("%w: %s", ErrNotFound, id)
		}
		return "", fmt.Errorf("reveal shared secret: %w", err)
	}
	plaintext, err := Decrypt(ciphertext, nonce, s.crypto.Key())
	if err != nil {
		return "", fmt.Errorf("decrypt shared secret: %w", err)
	}
	return string(plaintext), nil
}

// RevealSharedSnapshot returns metadata, the decrypted value and the
// nonce-derived revision from one read, so policy and value come from the same
// committed row.
func (s *sqliteStore) RevealSharedSnapshot(ctx context.Context, id, workspaceID string) (*Secret, string, string, error) {
	var row struct {
		TeamManaged bool                  `db:"team_managed"`
		ID          string                `db:"id"`
		Name        string                `db:"name"`
		OwnerUserID string                `db:"user_id"`
		Scope       SecretScope           `db:"scope"`
		OwnerKind   SecretOwnerKind       `db:"owner_kind"`
		UsePolicy   SharedSecretUsePolicy `db:"use_policy"`
		WorkspaceID string                `db:"workspace_id"`
		CreatedAt   time.Time             `db:"created_at"`
		UpdatedAt   time.Time             `db:"updated_at"`
		Ciphertext  []byte                `db:"encrypted_value"`
		Nonce       []byte                `db:"nonce"`
	}
	err := s.ro.GetContext(ctx, &row, s.ro.Rebind(`
		SELECT id, name, user_id, scope, owner_kind, use_policy, team_managed, workspace_id,
			encrypted_value, nonce, created_at, updated_at
		FROM secrets WHERE id = ? AND owner_kind = ? AND workspace_id = ?`),
		id, OwnerKindWorkspace, workspaceID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, "", "", fmt.Errorf("%w: %s", ErrNotFound, id)
		}
		return nil, "", "", fmt.Errorf("get shared secret snapshot: %w", err)
	}
	plaintext, err := Decrypt(row.Ciphertext, row.Nonce, s.crypto.Key())
	if err != nil {
		return nil, "", "", fmt.Errorf("decrypt shared secret: %w", err)
	}
	secret := &Secret{
		ID: row.ID, OwnerUserID: row.OwnerUserID, Name: row.Name,
		Scope: normalizeStoredScope(row.Scope), OwnerKind: normalizeOwnerKind(row.OwnerKind),
		UsePolicy: normalizeUsePolicy(row.UsePolicy), TeamManaged: row.TeamManaged, WorkspaceID: row.WorkspaceID,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	return secret, string(plaintext), valueRevisionFromNonce(row.Nonce), nil
}

// SharedSecretRevision returns only the nonce-derived revision of one
// workspace-owned secret without decrypting or exposing its value.
func (s *sqliteStore) SharedSecretRevision(ctx context.Context, id, workspaceID string) (string, error) {
	var nonce []byte
	err := s.ro.QueryRowContext(ctx, s.ro.Rebind(`
		SELECT nonce FROM secrets WHERE id = ? AND owner_kind = ? AND workspace_id = ?`),
		id, OwnerKindWorkspace, workspaceID).Scan(&nonce)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("%w: %s", ErrNotFound, id)
		}
		return "", fmt.Errorf("read shared secret revision: %w", err)
	}
	return valueRevisionFromNonce(nonce), nil
}

// UpdateShared applies a name, value, and use-policy change to a workspace-owned
// secret. A nil UsePolicy keeps the stored policy.
func (s *sqliteStore) UpdateShared(ctx context.Context, id, workspaceID string, req *UpdateSecretRequest) error {
	if _, err := s.GetShared(ctx, id, workspaceID); err != nil {
		return err
	}
	var name any
	var usePolicy any
	if req.Name != nil {
		name = *req.Name
	}
	if req.UsePolicy != nil {
		usePolicy = normalizeUsePolicy(*req.UsePolicy)
	}
	now := time.Now().UTC()
	if req.Value != nil {
		ciphertext, nonce, err := Encrypt([]byte(*req.Value), s.crypto.Key())
		if err != nil {
			return fmt.Errorf("encrypt secret: %w", err)
		}
		_, err = s.db.ExecContext(ctx, s.db.Rebind(`
			UPDATE secrets SET name = COALESCE(?, name), use_policy = COALESCE(?, use_policy),
				encrypted_value = ?, nonce = ?, updated_at = ?
			WHERE id = ? AND owner_kind = ? AND workspace_id = ?`),
			name, usePolicy, ciphertext, nonce, now, id, OwnerKindWorkspace, workspaceID)
		if err != nil {
			return fmt.Errorf("update shared secret: %w", err)
		}
		return nil
	}
	_, err := s.db.ExecContext(ctx, s.db.Rebind(`
		UPDATE secrets SET name = COALESCE(?, name), use_policy = COALESCE(?, use_policy), updated_at = ?
		WHERE id = ? AND owner_kind = ? AND workspace_id = ?`),
		name, usePolicy, now, id, OwnerKindWorkspace, workspaceID)
	if err != nil {
		return fmt.Errorf("update shared secret: %w", err)
	}
	return nil
}

// DeleteShared removes a workspace-owned secret. Its usage rows stay so prompt
// and shell admission remains restricted for tasks that already received the
// value; workspace deletion removes them together with the workspace.
func (s *sqliteStore) DeleteShared(ctx context.Context, id, workspaceID string) error {
	result, err := s.db.ExecContext(ctx, s.db.Rebind(`
		DELETE FROM secrets WHERE id = ? AND owner_kind = ? AND workspace_id = ?`),
		id, OwnerKindWorkspace, workspaceID)
	if err != nil {
		return fmt.Errorf("delete shared secret: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return nil
}

// ListShared returns every workspace-owned secret in the workspace.
func (s *sqliteStore) ListShared(ctx context.Context, workspaceID string) ([]*SecretListItem, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return nil, fmt.Errorf("workspace id is required")
	}
	var rows []secretListRow
	err := s.ro.SelectContext(ctx, &rows, s.ro.Rebind(`
		SELECT id, name, scope, owner_kind, use_policy, team_managed, workspace_id, 1 as has_value, created_at, updated_at
		FROM secrets WHERE owner_kind = ? AND workspace_id = ?
		ORDER BY created_at DESC`), OwnerKindWorkspace, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list shared secrets: %w", err)
	}
	return toSecretListItems(rows), nil
}

// InsertSharedSecretUse records one release of a shared secret value.
func (s *sqliteStore) InsertSharedSecretUse(ctx context.Context, use *SharedSecretUse) error {
	if use == nil {
		return fmt.Errorf("shared secret use is required")
	}
	if use.ID == "" {
		use.ID = uuid.New().String()
	}
	if use.UsedAt.IsZero() {
		use.UsedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, s.db.Rebind(`
		INSERT INTO shared_secret_uses
			(id, secret_id, workspace_id, task_id, session_id, automation_run_id, actor_user_id, env_key, grant_authorized, owner_kind, org_id, used_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		use.ID, use.SecretID, use.WorkspaceID, use.TaskID, use.SessionID,
		use.AutomationRunID, use.ActorUserID, use.EnvKey, use.GrantAuthorized, sharedUseOwnerKind(use.OwnerKind), use.OrgID, use.UsedAt)
	if err != nil {
		return fmt.Errorf("insert shared secret use: %w", err)
	}
	return nil
}

// ListSharedSecretUses returns the newest uses of one shared secret, up to limit.
func (s *sqliteStore) ListSharedSecretUses(ctx context.Context, secretID, workspaceID string, limit int) ([]*SharedSecretUse, error) {
	if limit <= 0 {
		limit = 50
	}
	var uses []*SharedSecretUse
	err := s.ro.SelectContext(ctx, &uses, s.ro.Rebind(`
		SELECT id, secret_id, workspace_id, task_id, session_id, automation_run_id, actor_user_id, env_key, grant_authorized, owner_kind, org_id, used_at
		FROM shared_secret_uses
		WHERE secret_id = ? AND workspace_id = ?
		ORDER BY used_at DESC
		LIMIT ?`), secretID, workspaceID, limit)
	if err != nil {
		return nil, fmt.Errorf("list shared secret uses: %w", err)
	}
	return uses, nil
}

// SharedSecretIDsForTask returns the distinct shared secrets released into a
// task environment.
func (s *sqliteStore) SharedSecretIDsForTask(ctx context.Context, taskID string) ([]string, error) {
	if strings.TrimSpace(taskID) == "" {
		return nil, nil
	}
	var ids []string
	err := s.ro.SelectContext(ctx, &ids, s.ro.Rebind(`
		SELECT DISTINCT secret_id FROM shared_secret_uses WHERE task_id = ?`), taskID)
	if err != nil {
		return nil, fmt.Errorf("list task shared secret uses: %w", err)
	}
	return ids, nil
}

// SharedSecretUsesForTask returns every shared-secret use recorded for a task.
func (s *sqliteStore) SharedSecretUsesForTask(ctx context.Context, taskID string) ([]*SharedSecretUse, error) {
	if strings.TrimSpace(taskID) == "" {
		return nil, nil
	}
	var uses []*SharedSecretUse
	err := s.ro.SelectContext(ctx, &uses, s.ro.Rebind(`
		SELECT id, secret_id, workspace_id, task_id, session_id, automation_run_id, actor_user_id, env_key, grant_authorized, owner_kind, org_id, used_at
		FROM shared_secret_uses WHERE task_id = ?
		ORDER BY used_at ASC`), taskID)
	if err != nil {
		return nil, fmt.Errorf("list task shared secret uses: %w", err)
	}
	return uses, nil
}

// SharedSecretWorkspaceIDForTaskSecret returns the workspace recorded for the
// newest use of a secret, or an empty string when no use exists.
func (s *sqliteStore) SharedSecretWorkspaceIDForTaskSecret(ctx context.Context, secretID string) (string, error) {
	var workspaceID string
	err := s.ro.QueryRowContext(ctx, s.ro.Rebind(`
		SELECT workspace_id FROM shared_secret_uses WHERE secret_id = ?
		ORDER BY used_at DESC LIMIT 1`), secretID).Scan(&workspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("find shared secret workspace: %w", err)
	}
	return workspaceID, nil
}

func sharedUseOwnerKind(kind SecretOwnerKind) SecretOwnerKind {
	if kind == "" {
		return OwnerKindWorkspace
	}
	return kind
}
