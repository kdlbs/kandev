package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"slices"

	"github.com/jmoiron/sqlx"
)

var (
	ErrSSOPinnedPair         = errors.New("auth: changes to approved SSO pins require re-pin")
	ErrSSORepinConfirmation  = errors.New("auth: re-pin requires confirmation to remove provider links")
	ErrSSOPolicyRevision     = errors.New("auth: SSO policy revision changed")
	ErrSSOPolicyFence        = errors.New("auth: SSO provider approval changed")
	ErrSSOPolicyDisabled     = errors.New("auth: SSO provider is disabled")
	ErrSSOPolicyLinkedTenant = errors.New("auth: an SSO provider with linked accounts cannot change tenant")
)

type SSOProviderKey struct {
	PluginID   string `db:"plugin_id"`
	ProviderID string `db:"provider_id"`
}

type SSOProviderPins struct {
	Issuer   string `db:"issuer"`
	Endpoint string `db:"authorization_endpoint"`
}

type SSORoleRule struct {
	Group string `json:"group"`
	Role  string `json:"role"`
}

type SSOAdmissionRules struct {
	AllowedDomains       []string      `json:"allowed_domains,omitempty"`
	RoleRules            []SSORoleRule `json:"role_rules,omitempty"`
	SyncRole             bool          `json:"sync_role"`
	TrustUnverifiedEmail bool          `json:"trust_unverified_email"`
}

type SSOProviderPolicy struct {
	SSOProviderKey
	SSOProviderPins
	Label           string            `db:"label"`
	OrgID           string            `db:"org_id"`
	SetupDefaultOrg bool              `db:"setup_default_org"`
	Enabled         bool              `db:"enabled"`
	AdapterRevision string            `db:"adapter_revision"`
	DefaultRole     string            `db:"default_role"`
	Admission       SSOAdmissionRules `db:"-"`
	Revision        int64             `db:"revision"`
	Fence           int64             `db:"fence"`
}

type ssoPolicyRow struct {
	SSOProviderPolicy
	RulesJSON string `db:"admission_rules"`
}

func (s *Store) GetSSOProviderPolicy(ctx context.Context, key SSOProviderKey) (SSOProviderPolicy, error) {
	return getSSOProviderPolicy(ctx, s.ro, key)
}

func getSSOProviderPolicy(ctx context.Context, db sqlx.ExtContext, key SSOProviderKey) (SSOProviderPolicy, error) {
	var row ssoPolicyRow
	err := sqlx.GetContext(ctx, db, &row, db.Rebind(`SELECT plugin_id, provider_id, issuer, authorization_endpoint,
		label, org_id, setup_default_org, enabled, adapter_revision, default_role, admission_rules, revision, fence
		FROM auth_sso_provider_policies WHERE plugin_id = ? AND provider_id = ?`), key.PluginID, key.ProviderID)
	if errors.Is(err, sql.ErrNoRows) {
		return SSOProviderPolicy{}, ErrNotFound
	}
	if err != nil {
		return SSOProviderPolicy{}, err
	}
	if err := json.Unmarshal([]byte(row.RulesJSON), &row.Admission); err != nil {
		return SSOProviderPolicy{}, err
	}
	return row.SSOProviderPolicy, nil
}

// SaveSSOProviderPolicy accepts validated policy values. A first approval has
// revision zero. Every later save supplies the revision the operator reviewed.
func (s *Store) SaveSSOProviderPolicy(ctx context.Context, next SSOProviderPolicy) (SSOProviderPolicy, error) {
	return s.writeSSOProviderPolicy(ctx, func(tx *sqlx.Tx) (SSOProviderPolicy, error) {
		return SaveSSOProviderPolicyTx(ctx, tx, next)
	})
}

func SaveSSOProviderPolicyTx(ctx context.Context, tx *sqlx.Tx, next SSOProviderPolicy) (SSOProviderPolicy, error) {
	if next.Issuer == "" || next.Endpoint == "" {
		return SSOProviderPolicy{}, ErrSSOPinnedPair
	}
	return saveSSOProviderPolicy(ctx, tx, next)
}

func saveSSOProviderPolicy(ctx context.Context, tx *sqlx.Tx, next SSOProviderPolicy) (SSOProviderPolicy, error) {
	prev, err := lockSSOProviderPolicy(ctx, tx, next.SSOProviderKey)
	if errors.Is(err, ErrNotFound) {
		return insertSSOProviderPolicy(ctx, tx, next)
	}
	if err != nil {
		return SSOProviderPolicy{}, err
	}
	if prev.SSOProviderPins != next.SSOProviderPins {
		return SSOProviderPolicy{}, ErrSSOPinnedPair
	}
	if next.Revision != prev.Revision || next.Revision == math.MaxInt64 || prev.Fence == math.MaxInt64 {
		return SSOProviderPolicy{}, ErrSSOPolicyRevision
	}
	if prev.OrgID != next.OrgID || prev.SetupDefaultOrg != next.SetupDefaultOrg {
		if err := requireUnlinkedSSOPolicy(ctx, tx, next.SSOProviderKey); err != nil {
			return SSOProviderPolicy{}, err
		}
	}
	next.Fence = prev.Fence
	if ssoPolicyChangesAdmission(prev, next) {
		next.Fence++
	}
	next.Revision++
	return next, updateSSOProviderPolicy(ctx, tx, next)
}

func requireUnlinkedSSOPolicy(ctx context.Context, tx *sqlx.Tx, key SSOProviderKey) error {
	var linked bool
	if err := tx.GetContext(ctx, &linked, tx.Rebind(`SELECT EXISTS (SELECT 1 FROM auth_sso_identities
		WHERE plugin_id = ? AND provider_id = ?)`), key.PluginID, key.ProviderID); err != nil {
		return err
	}
	if linked {
		return ErrSSOPolicyLinkedTenant
	}
	return nil
}

func ssoPolicyChangesAdmission(prev, next SSOProviderPolicy) bool {
	return !prev.Enabled && next.Enabled || prev.AdapterRevision != next.AdapterRevision ||
		prev.OrgID != next.OrgID || prev.SetupDefaultOrg != next.SetupDefaultOrg || prev.DefaultRole != next.DefaultRole ||
		prev.Admission.SyncRole != next.Admission.SyncRole || prev.Admission.TrustUnverifiedEmail != next.Admission.TrustUnverifiedEmail ||
		!slices.Equal(prev.Admission.AllowedDomains, next.Admission.AllowedDomains) || !slices.Equal(prev.Admission.RoleRules, next.Admission.RoleRules)
}

func (s *Store) RepinSSOProvider(ctx context.Context, key SSOProviderKey, expected int64, pins SSOProviderPins, confirmed bool) (SSOProviderPolicy, error) {
	return s.writeSSOProviderPolicy(ctx, func(tx *sqlx.Tx) (SSOProviderPolicy, error) {
		return RepinSSOProviderTx(ctx, tx, key, expected, pins, confirmed)
	})
}

func RepinSSOProviderTx(ctx context.Context, tx *sqlx.Tx, key SSOProviderKey, expected int64, pins SSOProviderPins, confirmed bool) (SSOProviderPolicy, error) {
	if !confirmed {
		return SSOProviderPolicy{}, ErrSSORepinConfirmation
	}
	if pins.Issuer == "" || pins.Endpoint == "" {
		return SSOProviderPolicy{}, ErrSSOPinnedPair
	}
	return repinSSOProvider(ctx, tx, key, expected, pins)
}

func repinSSOProvider(ctx context.Context, tx *sqlx.Tx, key SSOProviderKey, expected int64, pins SSOProviderPins) (SSOProviderPolicy, error) {
	row, err := lockSSOProviderPolicy(ctx, tx, key)
	if err != nil {
		return SSOProviderPolicy{}, err
	}
	if row.Revision != expected || row.Revision == math.MaxInt64 || row.Fence == math.MaxInt64 {
		return SSOProviderPolicy{}, ErrSSOPolicyRevision
	}
	if pins == row.SSOProviderPins {
		return row, nil
	}
	if err := DeleteSSOProviderIdentities(ctx, tx, key.PluginID, key.ProviderID); err != nil {
		return SSOProviderPolicy{}, err
	}
	row.SSOProviderPins = pins
	row.Revision++
	row.Fence++
	return row, updateSSOProviderPolicy(ctx, tx, row)
}

// LockSSOProviderFence holds the approval through the caller's account commit.
// A disable-only edit preserves the fence but rejects sign-in independently.
func LockSSOProviderFence(ctx context.Context, tx *sqlx.Tx, expected SSOProviderPolicy) error {
	current, err := lockSSOProviderPolicy(ctx, tx, expected.SSOProviderKey)
	if errors.Is(err, ErrNotFound) {
		return ErrSSOPolicyFence
	}
	if err != nil {
		return err
	}
	if current.Fence != expected.Fence || current.SSOProviderPins != expected.SSOProviderPins ||
		current.OrgID != expected.OrgID || current.AdapterRevision != expected.AdapterRevision {
		return ErrSSOPolicyFence
	}
	if !current.Enabled {
		return ErrSSOPolicyDisabled
	}
	return nil
}

// BindSSOSetupProvider turns only the winning staging approval into a regular
// tenant policy. The caller has already locked this exact approval fence.
func BindSSOSetupProvider(ctx context.Context, tx *sqlx.Tx, policy SSOProviderPolicy, orgID string) (int64, error) {
	if !policy.SetupDefaultOrg || orgID == "" || policy.Fence == math.MaxInt64 {
		return 0, ErrSSOPolicyFence
	}
	result, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_provider_policies
		SET org_id = ?, setup_default_org = FALSE, revision = revision + 1, fence = fence + 1
		WHERE plugin_id = ? AND provider_id = ? AND fence = ?
			AND setup_default_org = TRUE AND revision < 9223372036854775807`),
		orgID, policy.PluginID, policy.ProviderID, policy.Fence)
	if err != nil {
		return 0, err
	}
	count, err := result.RowsAffected()
	if err == nil && count != 1 {
		return 0, ErrSSOPolicyFence
	}
	return policy.Fence + 1, err
}

func lockSSOProviderPolicy(ctx context.Context, tx *sqlx.Tx, key SSOProviderKey) (SSOProviderPolicy, error) {
	// The no-op write locks the selected row on PostgreSQL and acquires the
	// writer on SQLite before any read that might otherwise need upgrading.
	if _, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_provider_policies SET revision = revision
		WHERE plugin_id = ? AND provider_id = ?`), key.PluginID, key.ProviderID); err != nil {
		return SSOProviderPolicy{}, err
	}
	return getSSOProviderPolicy(ctx, tx, key)
}

func (s *Store) writeSSOProviderPolicy(ctx context.Context, mutate func(*sqlx.Tx) (SSOProviderPolicy, error)) (SSOProviderPolicy, error) {
	var result SSOProviderPolicy
	err := s.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		var err error
		result, err = mutate(tx)
		return err
	})
	if err != nil {
		return SSOProviderPolicy{}, err
	}
	return result, nil
}

func insertSSOProviderPolicy(ctx context.Context, tx *sqlx.Tx, p SSOProviderPolicy) (SSOProviderPolicy, error) {
	if p.Revision != 0 {
		return SSOProviderPolicy{}, ErrSSOPolicyRevision
	}
	rules, err := json.Marshal(p.Admission)
	if err != nil {
		return SSOProviderPolicy{}, err
	}
	result, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_sso_provider_policies
		(plugin_id, provider_id, issuer, authorization_endpoint, label, org_id, setup_default_org, enabled, adapter_revision,
		 default_role, admission_rules, revision, fence) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, 1)
		 ON CONFLICT (plugin_id, provider_id) DO NOTHING`), p.PluginID, p.ProviderID, p.Issuer, p.Endpoint, p.Label,
		p.OrgID, p.SetupDefaultOrg, p.Enabled, p.AdapterRevision, p.DefaultRole, string(rules))
	if err != nil {
		return SSOProviderPolicy{}, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return SSOProviderPolicy{}, err
	}
	if count != 1 {
		return SSOProviderPolicy{}, ErrSSOPolicyRevision
	}
	p.Revision, p.Fence = 1, 1
	return p, nil
}

func updateSSOProviderPolicy(ctx context.Context, tx *sqlx.Tx, p SSOProviderPolicy) error {
	rules, err := json.Marshal(p.Admission)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_provider_policies SET issuer = ?, authorization_endpoint = ?,
		label = ?, org_id = ?, setup_default_org = ?, enabled = ?, adapter_revision = ?, default_role = ?, admission_rules = ?,
		revision = ?, fence = ? WHERE plugin_id = ? AND provider_id = ?`), p.Issuer, p.Endpoint, p.Label, p.OrgID,
		p.SetupDefaultOrg, p.Enabled, p.AdapterRevision, p.DefaultRole, string(rules), p.Revision, p.Fence, p.PluginID, p.ProviderID)
	return err
}
