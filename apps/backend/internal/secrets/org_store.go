package secrets

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
)

// OrgSecretAccessPolicy controls use independently of value management.
type OrgSecretAccessPolicy string

const (
	AccessPolicyAdminsOnly         OrgSecretAccessPolicy = "admins_only"
	AccessPolicyOrg                OrgSecretAccessPolicy = "org"
	AccessPolicySelectedWorkspaces OrgSecretAccessPolicy = "selected_workspaces"
)

// OrgSecretStore deliberately excludes ordinary personal Get and Reveal.
// The update callback merges visible edits with the locked eligibility snapshot.
// Snapshot checks hold the secret lock and receive the guarded transaction's
// context so authority reads reuse its connection.
type OrgSecretStore interface {
	CreateOrg(context.Context, *SecretWithValue, ...func(context.Context) error) error
	GetOrg(context.Context, string, string, ...func(context.Context, *Secret) error) (*Secret, error)
	RevealOrg(context.Context, string, string) (string, error)
	RevealOrgSnapshot(context.Context, string, string, ...func(context.Context, *Secret) error) (*Secret, string, string, error)
	OrgSecretRevision(context.Context, string, string, ...func(context.Context, *Secret) error) (string, error)
	UpdateOrg(context.Context, string, string, *UpdateSecretRequest, func(context.Context, []string) ([]string, error), ...func(context.Context, *Secret) error) (*Secret, error)
	DeleteOrg(context.Context, string, string, ...func(context.Context, *Secret) error) error
	ListOrg(context.Context, string) ([]*SecretListItem, error)
	ListOrgUses(context.Context, string, string, int) ([]*SharedSecretUse, error)
	AssignOrgSecretsWithoutOrg(context.Context, string) (int64, error)
	DeleteOrgSecrets(context.Context, string) error
}

func (s *sqliteStore) initOrgSchema() error {
	m := db.NewRequiredMigrateLogger(s.db, nil)
	_ = m.Apply("secrets.org_id", `ALTER TABLE secrets ADD COLUMN org_id TEXT NOT NULL DEFAULT ''`)
	_ = m.Apply("secrets.access_policy", `ALTER TABLE secrets ADD COLUMN access_policy TEXT NOT NULL DEFAULT 'admins_only'`)
	if err := m.Err(); err != nil {
		return err
	}
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS org_secret_workspaces (secret_id TEXT NOT NULL, workspace_id TEXT NOT NULL, PRIMARY KEY (secret_id, workspace_id))`)
	if err != nil {
		return fmt.Errorf("org eligibility schema: %w", err)
	}
	_, err = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_org_secret_workspaces_workspace ON org_secret_workspaces (workspace_id)`)
	return err
}

func (s *sqliteStore) CreateOrg(ctx context.Context, v *SecretWithValue, validate ...func(context.Context) error) error {
	if v == nil || v.OwnerKind != OwnerKindOrg || v.Scope != ScopeGlobal || v.WorkspaceID != "" {
		return ErrSecretValidation
	}
	if !validOrgPolicy(v.AccessPolicy) {
		return ErrSecretValidation
	}
	if v.ID == "" {
		v.ID = "org-secret:" + uuid.NewString()
	}
	ciphertext, nonce, err := Encrypt([]byte(v.Value), s.crypto.Key())
	if err != nil {
		return err
	}
	tx, err := s.beginGuardedOrgTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = s.lockOrgTenant(ctx, tx, v.OrgID); err != nil {
		return err
	}
	if err = s.lockOrgWorkspaces(ctx, tx, v.AllowedWorkspaceIDs); err != nil {
		return err
	}
	if err = validateOrgCreation(s.authorityContext(ctx, tx), validate); err != nil {
		return err
	}

	now := time.Now().UTC()
	var createdAt, updatedAt time.Time
	query := `INSERT INTO secrets (id,name,user_id,scope,owner_kind,use_policy,workspace_id,org_id,access_policy,encrypted_value,nonce,created_at,updated_at)
		VALUES (?,?,?,'global','org','owner','',?,?,?,?,?,?) RETURNING created_at, updated_at`
	if err = tx.QueryRowContext(ctx, s.db.Rebind(query), v.ID, v.Name, scopeOwner(ctx), v.OrgID, v.AccessPolicy,
		ciphertext, nonce, now, now).Scan(&createdAt, &updatedAt); err != nil {
		return err
	}
	if err = s.replaceOrgEligibility(ctx, tx, v.ID, v.AllowedWorkspaceIDs); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	v.CreatedAt, v.UpdatedAt = createdAt, updatedAt
	return nil
}

const orgMetadataColumns = `id,name,scope,owner_kind,workspace_id,org_id,access_policy,created_at,updated_at`

func getOrgMetadata(ctx context.Context, q sqlx.QueryerContext, rebind func(string) string, id, orgID string) (*Secret, error) {
	var v Secret
	err := sqlx.GetContext(ctx, q, &v, rebind(`SELECT `+orgMetadataColumns+` FROM secrets WHERE id=? AND org_id=? AND owner_kind='org'`), id, orgID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	v.AllowedWorkspaceIDs = []string{}
	err = sqlx.SelectContext(ctx, q, &v.AllowedWorkspaceIDs, rebind(`SELECT workspace_id FROM org_secret_workspaces WHERE secret_id=? ORDER BY workspace_id`), id)
	return &v, err
}

// GetOrg reads metadata and, when checks are present, runs them inside the
// guarded snapshot without revealing a value.
func (s *sqliteStore) GetOrg(ctx context.Context, id, orgID string, checks ...func(context.Context, *Secret) error) (*Secret, error) {
	if len(checks) == 0 {
		return getOrgMetadata(ctx, s.ro, s.ro.Rebind, id, orgID)
	}
	v, _, _, err := s.readOrgSnapshot(ctx, id, orgID, false, checks)
	return v, err
}

func (s *sqliteStore) RevealOrg(ctx context.Context, id, orgID string) (string, error) {
	var ciphertext, nonce []byte
	err := s.ro.QueryRowContext(ctx, s.ro.Rebind(`SELECT encrypted_value,nonce FROM secrets WHERE id=? AND org_id=? AND owner_kind='org'`), id, orgID).Scan(&ciphertext, &nonce)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	value, err := Decrypt(ciphertext, nonce, s.crypto.Key())
	return string(value), err
}

func (s *sqliteStore) replaceOrgEligibility(ctx context.Context, tx *sqlx.Tx, id string, ids []string) error {
	if _, err := tx.ExecContext(ctx, s.db.Rebind(`DELETE FROM org_secret_workspaces WHERE secret_id=?`), id); err != nil {
		return err
	}
	for _, wid := range ids {
		if _, err := tx.ExecContext(ctx, s.db.Rebind(`INSERT INTO org_secret_workspaces (secret_id,workspace_id) VALUES (?,?) ON CONFLICT DO NOTHING`), id, wid); err != nil {
			return err
		}
	}
	return nil
}

func (s *sqliteStore) UpdateOrg(ctx context.Context, id, orgID string, req *UpdateSecretRequest, merge func(context.Context, []string) ([]string, error), checks ...func(context.Context, *Secret) error) (*Secret, error) {
	tx, err := s.beginGuardedOrgTx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err = s.lockOrgSecret(ctx, tx, id); err != nil {
		return nil, err
	}
	authorityCtx := s.authorityContext(ctx, tx)
	v, err := getOrgMetadata(ctx, tx, s.db.Rebind, id, orgID)
	if err != nil {
		return nil, err
	}
	ids, err := s.orgUpdateEligibility(ctx, tx, v, req, merge)
	if err != nil {
		return nil, err
	}
	v.AllowedWorkspaceIDs = ids
	if err = checkOrgSnapshot(authorityCtx, v, checks); err != nil {
		return nil, err
	}
	if err = s.writeOrgUpdate(ctx, tx, v, req); err != nil {
		return nil, err
	}

	if req.AllowedWorkspaceIDs != nil || req.AccessPolicy != nil || merge != nil {
		if err = s.replaceOrgEligibility(ctx, tx, id, ids); err != nil {
			return nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return v, nil
}

func (s *sqliteStore) DeleteOrg(ctx context.Context, id, orgID string, checks ...func(context.Context, *Secret) error) error {
	tx, err := s.beginGuardedOrgTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = s.lockOrgSecret(ctx, tx, id); err != nil {
		return err
	}
	authorityCtx := s.authorityContext(ctx, tx)
	v, err := getOrgMetadata(ctx, tx, s.db.Rebind, id, orgID)
	if err != nil {
		return err
	}
	if err = checkOrgSnapshot(authorityCtx, v, checks); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, s.db.Rebind(`DELETE FROM secrets WHERE id=? AND org_id=? AND owner_kind='org'`), id, orgID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	if _, err = tx.ExecContext(ctx, s.db.Rebind(`DELETE FROM org_secret_workspaces WHERE secret_id=?`), id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *sqliteStore) ListOrg(ctx context.Context, orgID string) ([]*SecretListItem, error) {
	var rows []*SecretListItem
	err := s.ro.SelectContext(ctx, &rows, s.ro.Rebind(`SELECT `+orgMetadataColumns+`,1 AS has_value FROM secrets WHERE owner_kind='org' AND org_id=? ORDER BY created_at DESC`), orgID)
	if err != nil {
		return nil, err
	}
	for _, v := range rows {
		if err = s.ro.SelectContext(ctx, &v.AllowedWorkspaceIDs, s.ro.Rebind(`SELECT workspace_id FROM org_secret_workspaces WHERE secret_id=? ORDER BY workspace_id`), v.ID); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

// AssignOrgSecretsWithoutOrg runs only after the org owner creates the default tenant.
// It includes retained exposure whose source was deleted, preserving assigned tenants,
// values and timestamps in the same transaction.
func (s *sqliteStore) AssignOrgSecretsWithoutOrg(ctx context.Context, orgID string) (int64, error) {
	if orgID == "" {
		return 0, ErrSecretValidation
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, s.db.Rebind(`UPDATE secrets SET org_id=? WHERE owner_kind='org' AND org_id=''`), orgID)
	if err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, s.db.Rebind(`UPDATE shared_secret_uses SET org_id=? WHERE owner_kind='org' AND org_id=''`), orgID); err != nil {
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *sqliteStore) DeleteOrgSecrets(ctx context.Context, orgID string) error {
	if orgID == "" {
		return ErrSecretValidation
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = s.lockOrgTenant(ctx, tx, orgID); err != nil {
		return err
	}
	for _, query := range []string{
		`DELETE FROM shared_secret_uses WHERE owner_kind='org' AND org_id=?`,
		`DELETE FROM org_secret_workspaces WHERE secret_id IN (SELECT id FROM secrets WHERE owner_kind='org' AND org_id=?)`,
		`DELETE FROM secrets WHERE owner_kind='org' AND org_id=?`,
	} {
		if _, err = tx.ExecContext(ctx, s.db.Rebind(query), orgID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RevealOrgSnapshot keeps policy stable while checking current authority.
func (s *sqliteStore) RevealOrgSnapshot(ctx context.Context, id, orgID string, checks ...func(context.Context, *Secret) error) (*Secret, string, string, error) {
	return s.readOrgSnapshot(ctx, id, orgID, true, checks)
}

// OrgSecretRevision returns the nonce-derived revision after current
// authority checks pass inside the guarded tenant snapshot. It never decrypts
// or returns the stored value.
func (s *sqliteStore) OrgSecretRevision(ctx context.Context, id, orgID string, checks ...func(context.Context, *Secret) error) (string, error) {
	tx, err := s.beginGuardedOrgTx(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	if err = s.lockOrgSecret(ctx, tx, id); err != nil {
		return "", err
	}
	authorityCtx := s.authorityContext(ctx, tx)
	v, err := getOrgMetadata(ctx, tx, s.db.Rebind, id, orgID)
	if err != nil {
		return "", err
	}
	if err = checkOrgSnapshot(authorityCtx, v, checks); err != nil {
		return "", err
	}
	var nonce []byte
	if err = tx.QueryRowContext(ctx, s.db.Rebind(`SELECT nonce FROM secrets WHERE id=? AND org_id=? AND owner_kind='org'`), id, orgID).Scan(&nonce); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	return valueRevisionFromNonce(nonce), nil
}

func (s *sqliteStore) readOrgSnapshot(ctx context.Context, id, orgID string, reveal bool, checks []func(context.Context, *Secret) error) (*Secret, string, string, error) {
	tx, err := s.beginGuardedOrgTx(ctx)
	if err != nil {
		return nil, "", "", err
	}
	defer func() { _ = tx.Rollback() }()
	if err = s.lockOrgSecret(ctx, tx, id); err != nil {
		return nil, "", "", err
	}
	authorityCtx := s.authorityContext(ctx, tx)
	v, err := getOrgMetadata(ctx, tx, s.db.Rebind, id, orgID)
	if err != nil {
		return nil, "", "", err
	}
	value, revision := "", ""
	if reveal {
		var ciphertext, nonce []byte
		if err = tx.QueryRowContext(ctx, s.db.Rebind(`SELECT encrypted_value,nonce FROM secrets WHERE id=? AND org_id=? AND owner_kind='org'`), id, orgID).Scan(&ciphertext, &nonce); err != nil {
			return nil, "", "", err
		}
		decrypted, e := Decrypt(ciphertext, nonce, s.crypto.Key())
		if e != nil {
			return nil, "", "", e
		}
		value = string(decrypted)
		revision = valueRevisionFromNonce(nonce)
	}
	if err = checkOrgSnapshot(authorityCtx, v, checks); err != nil {
		return nil, "", "", err
	}
	if err = tx.Commit(); err != nil {
		return nil, "", "", err
	}
	return v, value, revision, nil
}

func checkOrgSnapshot(ctx context.Context, v *Secret, checks []func(context.Context, *Secret) error) error {
	for _, check := range checks {
		if check != nil {
			if err := check(ctx, v); err != nil {
				return err
			}
		}
	}
	return nil
}

// beginGuardedOrgTx starts a transaction whose authority rechecks observe
// statements committed while the secret lock was queued. PostgreSQL must use
// READ COMMITTED explicitly so a role or database default cannot freeze the
// pre-wait snapshot; SQLite keeps its default transaction handling.
func (s *sqliteStore) beginGuardedOrgTx(ctx context.Context) (*sqlx.Tx, error) {
	var options *sql.TxOptions
	if dialect.IsPostgres(s.db.DriverName()) {
		options = &sql.TxOptions{Isolation: sql.LevelReadCommitted}
	}
	return s.db.BeginTxx(ctx, options)
}

// authorityContext binds the guarded transaction as the reader for authority
// lookups issued through callback contexts. PostgreSQL shares one pool between
// readers and writers, so those lookups must reuse this transaction's
// connection instead of waiting for a second one. SQLite keeps its separate
// writer and reader pools, so no binding is installed there.
func (s *sqliteStore) authorityContext(ctx context.Context, tx *sqlx.Tx) context.Context {
	if !dialect.IsPostgres(s.db.DriverName()) {
		return ctx
	}
	return db.WithAuthorityReader(ctx, s.db, tx)
}

// IsOrgSecretID classifies a missing org reference; it never grants authority.
func IsOrgSecretID(id string) bool { return strings.HasPrefix(id, "org-secret:") }

// ListOrgUses is tenant-scoped even when the caller does not supply a workspace.
func (s *sqliteStore) ListOrgUses(ctx context.Context, id, orgID string, limit int) ([]*SharedSecretUse, error) {
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	uses := []*SharedSecretUse{}
	err := s.ro.SelectContext(ctx, &uses, s.ro.Rebind(`SELECT u.id,u.secret_id,u.workspace_id,u.task_id,u.session_id,u.automation_run_id,u.actor_user_id,u.env_key,u.grant_authorized,u.owner_kind,u.org_id,u.used_at FROM shared_secret_uses u JOIN secrets s ON s.id=u.secret_id WHERE s.id=? AND s.org_id=? AND s.owner_kind='org' AND u.owner_kind='org' AND u.org_id=? ORDER BY u.used_at DESC LIMIT ?`), id, orgID, orgID, limit)
	return uses, err
}

func (s *sqliteStore) lockOrgSecret(ctx context.Context, tx *sqlx.Tx, id string) error {
	if !dialect.IsPostgres(s.db.DriverName()) {
		_, err := tx.ExecContext(ctx, `UPDATE secrets SET org_id=org_id WHERE 1=0`)
		return err
	}
	_, err := tx.ExecContext(ctx, s.db.Rebind(`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`), "org-secret:"+id)
	return err
}
func (s *sqliteStore) lockOrgWorkspaces(ctx context.Context, tx *sqlx.Tx, ids []string) error {
	if !dialect.IsPostgres(s.db.DriverName()) {
		return nil
	}
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	for _, id := range slices.Compact(sorted) {
		if _, err := tx.ExecContext(ctx, s.db.Rebind(`SELECT pg_advisory_xact_lock(?)`), WorkspaceLockKey(id)); err != nil {
			return err
		}
	}
	return nil
}

func (s *sqliteStore) orgUpdateEligibility(ctx context.Context, tx *sqlx.Tx, v *Secret, req *UpdateSecretRequest, merge func(context.Context, []string) ([]string, error)) ([]string, error) {
	var err error
	if err = applyOrgMetadataUpdate(v, req); err != nil {
		return nil, err
	}

	ids := v.AllowedWorkspaceIDs
	if req.AllowedWorkspaceIDs == nil && req.AccessPolicy == nil && merge == nil {
		return ids, nil
	}
	lockedIDs := slices.Clone(ids)
	if req.AllowedWorkspaceIDs != nil {
		lockedIDs = append(lockedIDs, (*req.AllowedWorkspaceIDs)...)
	}
	if err = s.lockOrgWorkspaces(ctx, tx, lockedIDs); err != nil {
		return nil, err
	}
	if err = sqlx.SelectContext(ctx, tx, &ids, s.db.Rebind(`SELECT workspace_id FROM org_secret_workspaces WHERE secret_id=? ORDER BY workspace_id`), v.ID); err != nil {
		return nil, err
	}
	if merge != nil {
		ids, err = merge(s.authorityContext(ctx, tx), ids)
		if err != nil {
			return nil, err
		}
	}
	if req.AccessPolicy != nil && v.AccessPolicy != AccessPolicySelectedWorkspaces {
		ids = nil
	}
	return ids, nil
}
func (s *sqliteStore) writeOrgUpdate(ctx context.Context, tx *sqlx.Tx, v *Secret, req *UpdateSecretRequest) error {
	query := `UPDATE secrets SET name=?,access_policy=?,updated_at=?`
	args := []any{v.Name, v.AccessPolicy, time.Now().UTC()}
	if req.Value != nil {
		ciphertext, nonce, err := Encrypt([]byte(*req.Value), s.crypto.Key())
		if err != nil {
			return err
		}
		query += `,encrypted_value=?,nonce=?`
		args = append(args, ciphertext, nonce)
	}
	query += ` WHERE id=? AND org_id=? AND owner_kind='org' RETURNING updated_at`
	args = append(args, v.ID, v.OrgID)
	err := tx.QueryRowContext(ctx, s.db.Rebind(query), args...).Scan(&v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func (s *sqliteStore) lockOrgTenant(ctx context.Context, tx *sqlx.Tx, orgID string) error {
	if dialect.IsPostgres(s.db.DriverName()) {
		_, err := tx.ExecContext(ctx, s.db.Rebind(`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`), "org-secret-tenant:"+orgID)
		return err
	}
	// Acquire the SQLite writer before rechecking account authority.
	_, err := tx.ExecContext(ctx, `UPDATE secrets SET org_id=org_id WHERE 1=0`)
	return err
}

func validateOrgCreation(ctx context.Context, checks []func(context.Context) error) error {
	for _, check := range checks {
		if check != nil {
			if err := check(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}

func applyOrgMetadataUpdate(v *Secret, req *UpdateSecretRequest) error {
	if req.Name != nil {
		v.Name = *req.Name
	}
	if req.AccessPolicy != nil {
		v.AccessPolicy = *req.AccessPolicy
	}
	if !validOrgPolicy(v.AccessPolicy) || (req.AllowedWorkspaceIDs != nil && v.AccessPolicy != AccessPolicySelectedWorkspaces) {
		return ErrSecretValidation
	}
	return nil
}
