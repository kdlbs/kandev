package secrets

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
)

// LLMProxySecretHandleStore is the protected-handle storage surface. It is
// separate from SecretStore so ordinary secret callers and test doubles never
// gain access to handle values.
type LLMProxySecretHandleStore interface {
	CreateLLMProxyHandle(ctx context.Context, handle *LLMProxySecretHandle, value string) error
	GetLLMProxyHandle(ctx context.Context, id string) (*LLMProxySecretHandle, error)
	GetLLMProxyHandleForWorkspace(ctx context.Context, id, workspaceID string) (*LLMProxySecretHandle, error)
	ListLLMProxyHandles(ctx context.Context, workspaceID string) ([]*LLMProxySecretHandle, error)
	RevealLLMProxyHandle(ctx context.Context, id, workspaceID string) (string, error)
	DeleteLLMProxyHandle(ctx context.Context, id, workspaceID string) error
}

// LLMProxyHandleMetadataReader is the metadata-only surface used by admission
// checks. It never decrypts a handle value.
type LLMProxyHandleMetadataReader interface {
	GetLLMProxyHandleForWorkspace(ctx context.Context, id, workspaceID string) (*LLMProxySecretHandle, error)
}

func (s *sqliteStore) initLLMProxyHandleSchema() error {
	binaryType := dialect.BlobType(s.db.DriverName())
	schema := fmt.Sprintf(`
	CREATE TABLE IF NOT EXISTS llm_proxy_secret_handles (
		id                  TEXT PRIMARY KEY,
		workspace_id        TEXT NOT NULL,
		name                TEXT NOT NULL,
		route_id            TEXT NOT NULL,
		auth_kind           TEXT NOT NULL,
		created_by_user_id  TEXT NOT NULL DEFAULT '',
		encrypted_value     %s NOT NULL,
		nonce               %s NOT NULL,
		created_at          TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at          TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	`, binaryType, binaryType)
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}
	_, err := s.db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_llm_proxy_handles_workspace
		ON llm_proxy_secret_handles (workspace_id, created_at DESC)`)
	return err
}

func (s *sqliteStore) CreateLLMProxyHandle(ctx context.Context, handle *LLMProxySecretHandle, value string) error {
	if handle == nil {
		return fmt.Errorf("handle is required")
	}
	if strings.TrimSpace(handle.WorkspaceID) == "" {
		return fmt.Errorf("workspace is required")
	}
	if handle.ID == "" {
		handle.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	handle.CreatedAt = now
	handle.UpdatedAt = now
	ciphertext, nonce, err := Encrypt([]byte(value), s.crypto.Key())
	if err != nil {
		return fmt.Errorf("encrypt llm proxy handle: %w", err)
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin llm proxy handle create: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if dialect.IsPostgres(s.db.DriverName()) {
		if _, err := tx.ExecContext(ctx, s.db.Rebind("SELECT pg_advisory_xact_lock(?)"),
			WorkspaceLockKey(handle.WorkspaceID)); err != nil {
			return fmt.Errorf("acquire workspace lock: %w", err)
		}
	}
	var workspaceExists int
	if err := tx.GetContext(ctx, &workspaceExists,
		s.db.Rebind("SELECT 1 FROM workspaces WHERE id = ?"), handle.WorkspaceID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrWorkspaceAccessDenied
		}
		return fmt.Errorf("verify workspace ownership: %w", err)
	}
	if _, err := tx.ExecContext(ctx, s.db.Rebind(`
		INSERT INTO llm_proxy_secret_handles
			(id, workspace_id, name, route_id, auth_kind, created_by_user_id, encrypted_value, nonce, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		handle.ID, handle.WorkspaceID, handle.Name, handle.RouteID, handle.AuthKind,
		handle.CreatedBy, ciphertext, nonce, now, now); err != nil {
		return fmt.Errorf("insert llm proxy handle: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit llm proxy handle create: %w", err)
	}
	return nil
}

func (s *sqliteStore) GetLLMProxyHandle(ctx context.Context, id string) (*LLMProxySecretHandle, error) {
	return s.getLLMProxyHandle(ctx, id, "")
}

// GetLLMProxyHandleForWorkspace returns metadata only when the handle belongs
// to workspaceID. Callers still apply live account entitlement separately.
func (s *sqliteStore) GetLLMProxyHandleForWorkspace(
	ctx context.Context,
	id, workspaceID string,
) (*LLMProxySecretHandle, error) {
	return s.getLLMProxyHandle(ctx, id, workspaceID)
}

func (s *sqliteStore) getLLMProxyHandle(ctx context.Context, id, workspaceID string) (*LLMProxySecretHandle, error) {
	if strings.TrimSpace(id) == "" {
		return nil, ErrNotFound
	}
	query := `
		SELECT id, workspace_id, name, route_id, auth_kind, created_by_user_id, created_at, updated_at
		FROM llm_proxy_secret_handles WHERE id = ?`
	args := []interface{}{id}
	if workspaceID != "" {
		query += " AND workspace_id = ?"
		args = append(args, workspaceID)
	}
	var handle LLMProxySecretHandle
	if err := s.db.GetContext(ctx, &handle, s.db.Rebind(query), args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("read llm proxy handle: %w", err)
	}
	return &handle, nil
}

func (s *sqliteStore) ListLLMProxyHandles(ctx context.Context, workspaceID string) ([]*LLMProxySecretHandle, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return nil, fmt.Errorf("workspace is required")
	}
	var handles []*LLMProxySecretHandle
	if err := s.db.SelectContext(ctx, &handles, s.db.Rebind(`
		SELECT id, workspace_id, name, route_id, auth_kind, created_by_user_id, created_at, updated_at
		FROM llm_proxy_secret_handles
		WHERE workspace_id = ?
		ORDER BY created_at DESC, id ASC`), workspaceID); err != nil {
		return nil, fmt.Errorf("list llm proxy handles: %w", err)
	}
	return handles, nil
}

func (s *sqliteStore) RevealLLMProxyHandle(ctx context.Context, id, workspaceID string) (string, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return "", ErrNotFound
	}
	var ciphertext, nonce []byte
	if err := s.db.QueryRowxContext(ctx, s.db.Rebind(`
		SELECT encrypted_value, nonce FROM llm_proxy_secret_handles
		WHERE id = ? AND workspace_id = ?`), id, workspaceID).Scan(&ciphertext, &nonce); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("read llm proxy handle value: %w", err)
	}
	plaintext, err := Decrypt(ciphertext, nonce, s.crypto.Key())
	if err != nil {
		return "", fmt.Errorf("decrypt llm proxy handle: %w", err)
	}
	return string(plaintext), nil
}

func (s *sqliteStore) DeleteLLMProxyHandle(ctx context.Context, id, workspaceID string) error {
	result, err := s.db.ExecContext(ctx, s.db.Rebind(`
		DELETE FROM llm_proxy_secret_handles WHERE id = ? AND workspace_id = ?`), id, workspaceID)
	if err != nil {
		return fmt.Errorf("delete llm proxy handle: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete llm proxy handle: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *sqliteStore) deleteWorkspaceLLMProxyHandles(ctx context.Context, exec sqlx.ExtContext, workspaceID string) error {
	_, err := exec.ExecContext(ctx, s.db.Rebind(`
		DELETE FROM llm_proxy_secret_handles WHERE workspace_id = ?`), workspaceID)
	if err != nil {
		return fmt.Errorf("delete workspace llm proxy handles: %w", err)
	}
	return nil
}
