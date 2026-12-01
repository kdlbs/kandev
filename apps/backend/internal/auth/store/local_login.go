package store

import (
	"context"

	"github.com/jmoiron/sqlx"
)

func (s *Store) LocalLogin(ctx context.Context) (string, error) {
	return ReadLocalLogin(ctx, s.ro)
}

func ReadLocalLogin(ctx context.Context, db sqlx.ExtContext) (string, error) {
	var mode string
	err := sqlx.GetContext(ctx, db, &mode, `SELECT local_login FROM auth_login_settings WHERE id = 1`)
	return mode, err
}

func SSOProviderHasLinks(ctx context.Context, tx *sqlx.Tx, key SSOProviderKey) (bool, error) {
	var linked bool
	err := tx.GetContext(ctx, &linked, tx.Rebind(`SELECT EXISTS (
		SELECT 1 FROM auth_sso_identities WHERE plugin_id = ? AND (? = '' OR provider_id = ?)
	)`), key.PluginID, key.ProviderID, key.ProviderID)
	return linked, err
}

func DisableSSOPoliciesForPlugin(ctx context.Context, tx *sqlx.Tx, plugin string) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_provider_policies
		SET enabled = FALSE, revision = revision + 1 WHERE plugin_id = ? AND enabled = TRUE`), plugin)
	return err
}
func SaveLocalLogin(ctx context.Context, tx *sqlx.Tx, mode string) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_login_settings SET local_login = ? WHERE id = 1`), mode)
	return err
}

type SSOLoginProvider struct {
	SSOProviderKey
	OrgID    string `db:"org_id"`
	Revision string `db:"adapter_revision"`
}

func (s *Store) SSOLoginProviders(ctx context.Context) ([]SSOLoginProvider, error) {
	return ListSSOLoginProviders(ctx, s.ro)
}

func ListSSOLoginProviders(ctx context.Context, db sqlx.ExtContext) ([]SSOLoginProvider, error) {
	var policies []SSOLoginProvider
	err := sqlx.SelectContext(ctx, db, &policies, `SELECT plugin_id, provider_id, org_id, adapter_revision
		FROM auth_sso_provider_policies WHERE enabled = TRUE AND setup_default_org = FALSE
		AND issuer <> '' AND authorization_endpoint <> ''`)
	return policies, err
}

type SSORecoveryCandidate struct {
	SSOLoginProvider
	UserID string `db:"user_id"`
}

// SSORecoveryCandidates lists password-bearing accounts with successful login at the current fence.
func SSORecoveryCandidates(ctx context.Context, tx *sqlx.Tx, organizations bool) ([]SSORecoveryCandidate, error) {
	var candidates []SSORecoveryCandidate
	err := tx.SelectContext(ctx, &candidates, tx.Rebind(`SELECT identity.user_id, identity.plugin_id,
		identity.provider_id, policy.org_id, policy.adapter_revision
		FROM auth_sso_login_evidence evidence
		JOIN auth_sso_identities identity ON identity.id = evidence.identity_id
		JOIN auth_sso_provider_policies policy ON policy.plugin_id = identity.plugin_id
			AND policy.provider_id = identity.provider_id AND policy.issuer = identity.issuer AND policy.fence = evidence.fence
		JOIN users account ON account.id = identity.user_id AND account.org_id = policy.org_id
		JOIN auth_identities local ON local.user_id = account.id AND local.provider = 'local' AND local.password_hash <> ''
		WHERE account.status = 'active' AND policy.enabled = TRUE AND policy.setup_default_org = FALSE
		AND ((? = TRUE AND account.is_operator = 1 AND account.org_id <> '') OR
			(? = FALSE AND account.role = 'admin' AND account.org_id = ''))`), organizations, organizations)
	return candidates, err
}
