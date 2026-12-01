package store

import (
	"context"

	"github.com/jmoiron/sqlx"
)

// RecordSSOLogin records a successful credential issuance in its exact fence.
// A Connect callback is not evidence that a provider can issue a login.
func RecordSSOLogin(ctx context.Context, tx *sqlx.Tx, key SSOProviderKey, userID string, fence int64) error {
	result, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_sso_login_evidence (identity_id, fence)
		SELECT id, ? FROM auth_sso_identities WHERE user_id = ? AND plugin_id = ? AND provider_id = ?
		ON CONFLICT (identity_id) DO UPDATE SET fence = excluded.fence`), fence, userID, key.PluginID, key.ProviderID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != 1 {
		return ErrNotFound
	}
	return err
}

type SSORecoveryMethod struct {
	PluginID        string `db:"plugin_id"`
	ProviderID      string `db:"provider_id"`
	AdapterRevision string `db:"adapter_revision"`
}

// CurrentSSORecoveryMethods finds proved, currently enabled methods. The
// caller also checks live adapter admission and tenant status.
func CurrentSSORecoveryMethods(ctx context.Context, tx *sqlx.Tx, userID, orgID, excludeID string) ([]SSORecoveryMethod, error) {
	var methods []SSORecoveryMethod
	err := tx.SelectContext(ctx, &methods, tx.Rebind(`SELECT identity.plugin_id, identity.provider_id, policy.adapter_revision
		FROM auth_sso_identities AS identity
		JOIN auth_sso_login_evidence AS evidence ON evidence.identity_id = identity.id
		JOIN auth_sso_provider_policies AS policy ON policy.plugin_id = identity.plugin_id AND policy.provider_id = identity.provider_id
		WHERE identity.user_id = ? AND identity.id <> ? AND policy.org_id = ?
			AND policy.issuer = identity.issuer AND policy.fence = evidence.fence
			AND policy.enabled = TRUE AND policy.setup_default_org = FALSE`), userID, excludeID, orgID)
	return methods, err
}
