package auth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

// ErrOfflineRecoveryDenied is returned when the selected account does not
// satisfy the host-local recovery contract.
var ErrOfflineRecoveryDenied = errors.New("offline recovery denied")

type offlineRecoveryAccount struct {
	ID         string `db:"id"`
	OrgID      string `db:"org_id"`
	Role       string `db:"role"`
	Status     string `db:"status"`
	IsOperator bool   `db:"is_operator"`
}

type offlineRecoveryBinding struct {
	OrgID          string `db:"org_id"`
	ScopeKind      string `db:"scope_kind"`
	ClientSecret   string `db:"client_secret_ref"`
	ConfigDigest   string `db:"config_sha256"`
	ApprovedDigest string `db:"approved_digest"`
}

// OfflineRecoveryFeatures carries the config and environment precedence used
// to resolve persisted authentication and tenancy overrides without startup.
type OfflineRecoveryFeatures struct {
	AuthValue              bool
	OrganizationsValue     bool
	AuthEnvLocked          bool
	OrganizationsEnvLocked bool
}

// ResetLocalAccountCredentialInTransaction rotates an existing local
// credential and its account-owned credentials in the caller's fenced tx.
// The caller must establish the host ownership lock and database-wide writer
// exclusion before beginning this transaction.
func ResetLocalAccountCredentialInTransaction(
	ctx context.Context, tx *sqlx.Tx, userID, passwordHash, operationID string, features OfflineRecoveryFeatures,
) error {
	if tx == nil || userID == "" || passwordHash == "" || operationID == "" {
		return ErrOfflineRecoveryDenied
	}
	if err := store.LockAuthMutation(ctx, tx); err != nil {
		return err
	}
	candidate, err := inspectOfflineRecoveryTarget(ctx, tx, userID, features, true)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_identities SET password_hash = ?, updated_at = ?
		WHERE id = ? AND user_id = ? AND provider = ? AND password_hash <> ''`),
		passwordHash, time.Now().UTC(), candidate.identity.ID, userID, store.ProviderLocal)
	if err != nil {
		return err
	}
	if rows, err := result.RowsAffected(); err != nil || rows != 1 {
		return ErrOfflineRecoveryDenied
	}
	if err := store.DeleteAccountCredentialsInTransaction(ctx, tx, userID); err != nil {
		return err
	}
	// Local recovery has no binding or sequence. Use the audit columns shared
	// by every supported profile and leave prepared-only fields at their defaults.
	_, err = tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_sso_audit_events
		(id, operation_id, actor_user_id, kind, user_id, outcome, created_at)
		VALUES (?, ?, ?, 'offline_recovery', ?, 'success', ?)`),
		uuid.NewString(), operationID, userID, userID, time.Now().UTC())
	return err
}

// ValidateOfflineRecoveryTargetInTransaction performs a read-only eligibility
// check before the operator closes PostgreSQL database admission.
func ValidateOfflineRecoveryTargetInTransaction(
	ctx context.Context, tx *sqlx.Tx, userID string, features OfflineRecoveryFeatures,
) error {
	if tx == nil || userID == "" {
		return ErrOfflineRecoveryDenied
	}
	_, err := inspectOfflineRecoveryTarget(ctx, tx, userID, features, false)
	return err
}

type offlineRecoveryCandidate struct {
	identity *store.LoginIdentity
}

func inspectOfflineRecoveryTarget(
	ctx context.Context, tx *sqlx.Tx, userID string, features OfflineRecoveryFeatures, lockUser bool,
) (*offlineRecoveryCandidate, error) {
	authEnabled, organizationsEnabled, err := resolveOfflineRecoveryFeatures(ctx, tx, features)
	if err != nil || !authEnabled {
		return nil, ErrOfflineRecoveryDenied
	}
	account, err := getOfflineRecoveryAccount(ctx, tx, userID, lockUser)
	if err != nil || !offlineRecoveryAccountEligible(account, organizationsEnabled) {
		return nil, ErrOfflineRecoveryDenied
	}
	if organizationsEnabled && validateOfflineRecoveryHomeTenant(ctx, tx, account) != nil {
		return nil, ErrOfflineRecoveryDenied
	}
	identity, err := store.GetLocalIdentityInTransaction(ctx, tx, userID)
	if err != nil || identity.PasswordHash == "" {
		return nil, ErrOfflineRecoveryDenied
	}
	linked, err := store.HasAnySSOLinkInTransaction(ctx, tx, userID)
	if err != nil || linked {
		return nil, ErrOfflineRecoveryDenied
	}
	if err := validateOfflineRecoveryBindingAuthorities(ctx, tx, organizationsEnabled); err != nil {
		return nil, err
	}
	return &offlineRecoveryCandidate{identity: identity}, nil
}

func offlineRecoveryAccountEligible(account *offlineRecoveryAccount, organizationsEnabled bool) bool {
	if account == nil || account.Status != usermodels.StatusActive {
		return false
	}
	if organizationsEnabled {
		return account.IsOperator && account.OrgID != ""
	}
	return account.Role == usermodels.RoleAdmin
}

func validateOfflineRecoveryHomeTenant(ctx context.Context, tx *sqlx.Tx, account *offlineRecoveryAccount) error {
	if !account.IsOperator || account.OrgID == "" {
		return ErrOfflineRecoveryDenied
	}
	var homeTenant bool
	if err := tx.GetContext(ctx, &homeTenant, tx.Rebind(`SELECT EXISTS (
		SELECT 1 FROM orgs WHERE id = ? AND is_default <> 0 AND status = 'active'
	)`), account.OrgID); err != nil || !homeTenant {
		return ErrOfflineRecoveryDenied
	}
	return nil
}

func resolveOfflineRecoveryFeatures(
	ctx context.Context, tx *sqlx.Tx, features OfflineRecoveryFeatures,
) (bool, bool, error) {
	var rows []struct {
		Key   string `db:"key"`
		Value int    `db:"value"`
	}
	if err := tx.SelectContext(ctx, &rows, tx.Rebind(`SELECT key, value FROM runtime_flag_overrides
		WHERE key IN (?, ?)`), "features.auth", "features.multiTenancy"); err != nil {
		return false, false, err
	}
	authEnabled, organizationsEnabled := features.AuthValue, features.OrganizationsValue
	for _, row := range rows {
		if row.Key == "features.auth" && !features.AuthEnvLocked {
			authEnabled = row.Value != 0
		}
		if row.Key == "features.multiTenancy" && !features.OrganizationsEnvLocked {
			organizationsEnabled = row.Value != 0
		}
	}
	return authEnabled, organizationsEnabled, nil
}

func getOfflineRecoveryAccount(
	ctx context.Context, tx *sqlx.Tx, userID string, lock bool,
) (*offlineRecoveryAccount, error) {
	query := `SELECT id, org_id, role, status, is_operator FROM users WHERE id = ?`
	if lock && tx.DriverName() == "pgx" {
		query += ` FOR UPDATE`
	}
	var account offlineRecoveryAccount
	if err := tx.GetContext(ctx, &account, tx.Rebind(query), userID); err != nil {
		return nil, err
	}
	return &account, nil
}

func validateOfflineRecoveryBindingAuthorities(ctx context.Context, tx *sqlx.Tx, organizationsEnabled bool) error {
	var mode string
	if err := tx.GetContext(ctx, &mode, `SELECT mode FROM auth_sso_mode WHERE id = 1`); err != nil {
		return err
	}
	if mode != "legacy" && mode != ssoModeActiveValue {
		return ErrOfflineRecoveryDenied
	}
	bindings := make([]offlineRecoveryBinding, 0, 1)
	query := `SELECT b.org_id, b.scope_kind, b.client_secret_ref, r.config_sha256, r.approved_digest
		FROM auth_sso_bindings b LEFT JOIN auth_sso_binding_revisions r
		ON r.binding_id = b.id AND r.revision = b.revision WHERE b.enabled = TRUE`
	if err := tx.SelectContext(ctx, &bindings, query); err != nil {
		return err
	}
	if mode == ssoModeActiveValue && len(bindings) != 1 {
		return ErrOfflineRecoveryDenied
	}
	for _, binding := range bindings {
		if binding.ClientSecret == "" || binding.ConfigDigest == "" || binding.ApprovedDigest == "" {
			return ErrOfflineRecoveryDenied
		}
		if err := requireLocalRecoveryAuthorityInBinding(ctx, tx, binding, organizationsEnabled); err != nil {
			return err
		}
	}
	return nil
}

func requireLocalRecoveryAuthorityInBinding(
	ctx context.Context, tx *sqlx.Tx, binding offlineRecoveryBinding, organizationsEnabled bool,
) error {
	query := `SELECT EXISTS (
		SELECT 1 FROM users u JOIN auth_identities i ON i.user_id = u.id AND i.provider = ?
		WHERE u.status = ? AND i.password_hash <> ''
		AND NOT EXISTS (SELECT 1 FROM auth_sso_links l WHERE l.user_id = u.id)`
	args := []any{store.ProviderLocal, usermodels.StatusActive}
	switch {
	case organizationsEnabled && binding.ScopeKind == ssoScopeInstance:
		query += ` AND u.is_operator <> 0 AND EXISTS (
			SELECT 1 FROM orgs home WHERE home.id = u.org_id AND home.is_default <> 0 AND home.status = 'active'
		)`
	case organizationsEnabled:
		query += ` AND u.role = ? AND u.org_id = ? AND EXISTS (
			SELECT 1 FROM orgs bound WHERE bound.id = u.org_id AND bound.status = 'active'
		)`
		args = append(args, usermodels.RoleAdmin, binding.OrgID)
	case binding.ScopeKind != ssoScopeInstance:
		return ErrOfflineRecoveryDenied
	default:
		query += ` AND u.role = ?`
		args = append(args, usermodels.RoleAdmin)
	}
	query += `)`
	var exists bool
	if err := tx.GetContext(ctx, &exists, tx.Rebind(query), args...); err != nil {
		return err
	}
	if !exists {
		return ErrOfflineRecoveryDenied
	}
	return nil
}
