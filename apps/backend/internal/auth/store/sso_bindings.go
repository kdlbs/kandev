package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/jmoiron/sqlx"
)

type ssoBindingRow struct {
	SSOProviderBinding
	AdmissionDomainsJSON string `db:"admission_domains_json"`
	AdmissionGroupsJSON  string `db:"admission_groups_json"`
	RoleRulesJSON        string `db:"role_rules_json"`
}

func (s *Store) GetSSOProviderBinding(ctx context.Context, id string) (SSOProviderBinding, error) {
	return getSSOProviderBinding(ctx, s.ro, `b.id = ?`, id)
}

func GetSSOProviderBindingInTransaction(ctx context.Context, tx *sqlx.Tx, id string) (SSOProviderBinding, error) {
	return getSSOProviderBinding(ctx, tx, `b.id = ?`, id)
}

func (s *Store) GetSSOProviderBindingByPluginProvider(ctx context.Context, pluginID, providerID string) (SSOProviderBinding, error) {
	return getSSOProviderBinding(ctx, s.ro, `b.plugin_id = ? AND b.provider_id = ?`, pluginID, providerID)
}

func (s *Store) ListSSOProviderBindings(ctx context.Context, enabledOnly bool) ([]SSOProviderBinding, error) {
	return listSSOProviderBindings(ctx, s.ro, enabledOnly)
}

func ListSSOProviderBindingsInTransaction(ctx context.Context, tx *sqlx.Tx, enabledOnly bool) ([]SSOProviderBinding, error) {
	return listSSOProviderBindings(ctx, tx, enabledOnly)
}

func listSSOProviderBindings(ctx context.Context, db sqlx.ExtContext, enabledOnly bool) ([]SSOProviderBinding, error) {
	query := `SELECT id FROM auth_sso_bindings`
	if enabledOnly {
		query += ` WHERE enabled = TRUE`
	}
	query += ` ORDER BY id`
	var ids []string
	if err := sqlx.SelectContext(ctx, db, &ids, db.Rebind(query)); err != nil {
		return nil, err
	}
	bindings := make([]SSOProviderBinding, 0, len(ids))
	for _, id := range ids {
		binding, err := getSSOProviderBinding(ctx, db, `b.id = ?`, id)
		if err != nil {
			return nil, err
		}
		bindings = append(bindings, binding)
	}
	return bindings, nil
}

// InsertSSODraftInTransaction creates the initial disabled and unapproved
// binding revision. Provider credentials and policy targets are validated by
// the auth service before this write.
func InsertSSODraftInTransaction(
	ctx context.Context, tx *sqlx.Tx, binding *SSOProviderBinding,
	configSHA256, approvedDigest, slotRevision string, now time.Time,
) error {
	if binding == nil {
		return ErrSSOProviderBindingChanged
	}
	required := []string{
		configSHA256, approvedDigest, slotRevision, binding.ID, binding.PluginID, binding.ProviderID,
		binding.Issuer, binding.AuthorizationEndpoint, binding.CanonicalOrigin, binding.ClientID,
		binding.GroupClaim, binding.ClientSecretRef, binding.PackageDigest,
	}
	for _, value := range required {
		if value == "" {
			return ErrSSOProviderBindingChanged
		}
	}
	domains := nonNilSSOStrings(binding.AdmissionDomains)
	groups := nonNilSSOStrings(binding.AdmissionGroups)
	rules := nonNilSSORoleRules(binding.RoleRules)
	domainJSON, groupJSON, ruleJSON, err := marshalSSOPolicy(domains, groups, rules)
	if err != nil {
		return err
	}
	binding.Revision = 1
	binding.Enabled = false
	binding.Suspended = false
	binding.CoverageSHA256 = ""
	binding.ConfigSHA256 = configSHA256
	binding.ApprovedDigest = approvedDigest
	binding.SlotRevision = slotRevision
	binding.AdmissionDomains = domains
	binding.AdmissionGroups = groups
	binding.RoleRules = rules
	if _, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_sso_bindings
		(id, plugin_id, provider_id, issuer, authorization_endpoint, canonical_origin, client_id,
		 group_claim, default_role, admission_domains_json, admission_groups_json, role_rules_json,
		 trust_unverified_email, sync_role, client_secret_ref, org_id, scope_kind, package_digest,
		 revision, enabled, suspended, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		binding.ID, binding.PluginID, binding.ProviderID, binding.Issuer, binding.AuthorizationEndpoint,
		binding.CanonicalOrigin, binding.ClientID, binding.GroupClaim, binding.DefaultRole,
		string(domainJSON), string(groupJSON), string(ruleJSON), binding.TrustUnverifiedEmail,
		binding.SyncRole, binding.ClientSecretRef, binding.OrgID, binding.ScopeKind, binding.PackageDigest,
		binding.Revision, false, false, now.UTC(), now.UTC()); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_sso_binding_revisions
		(binding_id, revision, config_sha256, approved_digest, slot_revision, coverage_sha256, created_at)
		VALUES (?, ?, ?, ?, ?, '', ?)`), binding.ID, binding.Revision, configSHA256, approvedDigest,
		slotRevision, now.UTC())
	return err
}

// UpdateSSOProviderBindingPolicyInTransaction changes only admission policy
// and enabled state, retaining the native provider pins and secret reference.
func UpdateSSOProviderBindingPolicyInTransaction(
	ctx context.Context, tx *sqlx.Tx, id string, expectedRevision int64,
	domains, groups []string, rules []SSORoleRule, enabled bool,
) (SSOProviderBinding, error) {
	if _, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_bindings SET revision = revision WHERE id = ?`), id); err != nil {
		return SSOProviderBinding{}, err
	}
	current, err := GetSSOProviderBindingInTransaction(ctx, tx, id)
	if err != nil {
		return SSOProviderBinding{}, err
	}
	if current.Revision != expectedRevision || current.Revision <= 0 || current.Revision == math.MaxInt64 ||
		current.ConfigSHA256 == "" || current.ApprovedDigest == "" {
		return SSOProviderBinding{}, ErrSSOProviderBindingChanged
	}
	domains = nonNilSSOStrings(domains)
	groups = nonNilSSOStrings(groups)
	rules = nonNilSSORoleRules(rules)
	if enabled == current.Enabled && slices.Equal(domains, current.AdmissionDomains) &&
		slices.Equal(groups, current.AdmissionGroups) && slices.Equal(rules, current.RoleRules) {
		return current, nil
	}
	oldCoverage := SSOCoverageSHA256(current.AdmissionGroups, current.RoleRules)
	newCoverage := SSOCoverageSHA256(groups, rules)
	coverageChanged := oldCoverage != newCoverage
	nextCoverage := current.CoverageSHA256
	if coverageChanged || nextCoverage != oldCoverage {
		nextCoverage = ""
	}
	nextSuspended := current.Suspended
	if coverageChanged && (current.Enabled || current.CoverageSHA256 != "") {
		nextSuspended = true
	}
	if enabled && nextCoverage != newCoverage {
		nextSuspended = true
	}
	domainJSON, groupJSON, ruleJSON, err := marshalSSOPolicy(domains, groups, rules)
	if err != nil {
		return SSOProviderBinding{}, err
	}
	nextRevision := current.Revision + 1
	now := time.Now().UTC()
	if err := persistSSOPolicyRevision(ctx, tx, id, nextRevision, string(domainJSON), string(groupJSON),
		string(ruleJSON), enabled, nextCoverage, nextSuspended, current, now); err != nil {
		return SSOProviderBinding{}, err
	}
	return GetSSOProviderBindingInTransaction(ctx, tx, id)
}

func marshalSSOPolicy(domains, groups []string, rules []SSORoleRule) ([]byte, []byte, []byte, error) {
	domainJSON, err := json.Marshal(domains)
	if err != nil {
		return nil, nil, nil, err
	}
	groupJSON, err := json.Marshal(groups)
	if err != nil {
		return nil, nil, nil, err
	}
	ruleJSON, err := json.Marshal(rules)
	return domainJSON, groupJSON, ruleJSON, err
}

func persistSSOPolicyRevision(
	ctx context.Context, tx *sqlx.Tx, id string, revision int64,
	domainJSON, groupJSON, ruleJSON string, enabled bool, coverageSHA256 string, suspended bool,
	current SSOProviderBinding, now time.Time,
) error {
	if _, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_bindings SET admission_domains_json = ?,
		admission_groups_json = ?, role_rules_json = ?, enabled = ?, suspended = ?, revision = ?, updated_at = ?
		WHERE id = ?`),
		domainJSON, groupJSON, ruleJSON, enabled, suspended, revision, now, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_sso_binding_revisions
		(binding_id, revision, config_sha256, approved_digest, slot_revision, coverage_sha256, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`),
		id, revision, current.ConfigSHA256, current.ApprovedDigest, current.SlotRevision,
		coverageSHA256, now); err != nil {
		return err
	}
	return nil
}

func getSSOProviderBinding(ctx context.Context, db sqlx.ExtContext, where string, args ...any) (SSOProviderBinding, error) {
	query := `SELECT b.id, b.plugin_id, b.provider_id, b.issuer, b.authorization_endpoint, b.canonical_origin,
		b.client_id, b.group_claim, b.default_role, b.admission_domains_json, b.admission_groups_json, b.role_rules_json,
		b.trust_unverified_email, b.sync_role, b.client_secret_ref, b.org_id, b.scope_kind,
		b.package_digest, b.revision, b.enabled, b.suspended, b.pending_write_id, b.pending_write_revision,
		r.config_sha256, r.approved_digest, r.slot_revision, r.coverage_sha256
		FROM auth_sso_bindings b
		LEFT JOIN auth_sso_binding_revisions r ON r.binding_id = b.id AND r.revision = b.revision
		WHERE ` + where
	var row ssoBindingRow
	if err := sqlx.GetContext(ctx, db, &row, db.Rebind(query), args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SSOProviderBinding{}, ErrNotFound
		}
		return SSOProviderBinding{}, err
	}
	if row.AdmissionDomainsJSON != "" {
		if err := json.Unmarshal([]byte(row.AdmissionDomainsJSON), &row.AdmissionDomains); err != nil {
			return SSOProviderBinding{}, fmt.Errorf("decode SSO admission domains: %w", err)
		}
	}
	if row.AdmissionGroupsJSON != "" {
		if err := json.Unmarshal([]byte(row.AdmissionGroupsJSON), &row.AdmissionGroups); err != nil {
			return SSOProviderBinding{}, fmt.Errorf("decode SSO admission groups: %w", err)
		}
	}
	if row.RoleRulesJSON != "" {
		if err := json.Unmarshal([]byte(row.RoleRulesJSON), &row.RoleRules); err != nil {
			return SSOProviderBinding{}, fmt.Errorf("decode SSO role rules: %w", err)
		}
	}
	return row.SSOProviderBinding, nil
}

// LockSSOProviderBinding checks the exact pinned binding in the caller's write
// transaction before any account credential can commit.
func LockSSOProviderBinding(ctx context.Context, tx *sqlx.Tx, expected SSOProviderBinding) error {
	current, err := loadLockedSSOProviderBinding(ctx, tx, expected.ID)
	if err != nil {
		return err
	}
	policyMatches, err := ssoBindingPolicyMatches(current, expected)
	if err != nil {
		return err
	}
	if !ssoBindingMetadataMatches(current.SSOProviderBinding, expected) || !policyMatches {
		return ErrSSOProviderBindingChanged
	}
	return validateSSOBindingRevision(ctx, tx, expected)
}

func loadLockedSSOProviderBinding(ctx context.Context, tx *sqlx.Tx, id string) (ssoBindingRow, error) {
	query := `SELECT id, plugin_id, provider_id, issuer, authorization_endpoint, canonical_origin,
		client_id, group_claim, default_role, admission_domains_json, admission_groups_json, role_rules_json,
		trust_unverified_email, sync_role, client_secret_ref, org_id, scope_kind,
		package_digest, revision, enabled, suspended, pending_write_id, pending_write_revision
		FROM auth_sso_bindings WHERE id = ?`
	if tx.DriverName() == "pgx" {
		query += forUpdateClause
	}
	var current ssoBindingRow
	if err := tx.GetContext(ctx, &current, tx.Rebind(query), id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ssoBindingRow{}, ErrSSOProviderBindingChanged
		}
		return ssoBindingRow{}, err
	}
	return current, nil
}

func ssoBindingMetadataMatches(current, expected SSOProviderBinding) bool {
	return ssoBindingIdentityMatches(current, expected) &&
		current.DefaultRole == expected.DefaultRole && current.TrustUnverifiedEmail == expected.TrustUnverifiedEmail &&
		current.SyncRole == expected.SyncRole
}

func ssoBindingIdentityMatches(current, expected SSOProviderBinding) bool {
	return current.ID == expected.ID && current.PluginID == expected.PluginID && current.ProviderID == expected.ProviderID &&
		current.Issuer == expected.Issuer && current.AuthorizationEndpoint == expected.AuthorizationEndpoint &&
		current.CanonicalOrigin == expected.CanonicalOrigin && current.ClientID == expected.ClientID &&
		current.GroupClaim == expected.GroupClaim && current.ClientSecretRef == expected.ClientSecretRef &&
		current.OrgID == expected.OrgID && current.ScopeKind == expected.ScopeKind &&
		current.PackageDigest == expected.PackageDigest && current.Revision == expected.Revision && current.Enabled &&
		!current.Suspended && current.Suspended == expected.Suspended
}

func ssoBindingPolicyMatches(current ssoBindingRow, expected SSOProviderBinding) (bool, error) {
	wantDomains, err := json.Marshal(nonNilSSOStrings(expected.AdmissionDomains))
	if err != nil {
		return false, err
	}
	wantGroups, err := json.Marshal(nonNilSSOStrings(expected.AdmissionGroups))
	if err != nil {
		return false, err
	}
	wantRules, err := json.Marshal(nonNilSSORoleRules(expected.RoleRules))
	if err != nil {
		return false, err
	}
	return current.AdmissionDomainsJSON == string(wantDomains) && current.AdmissionGroupsJSON == string(wantGroups) &&
		current.RoleRulesJSON == string(wantRules), nil
}

func validateSSOBindingRevision(ctx context.Context, tx *sqlx.Tx, expected SSOProviderBinding) error {
	var configDigest, approvedDigest, coverage string
	if err := tx.QueryRowContext(ctx, tx.Rebind(`SELECT config_sha256, approved_digest, coverage_sha256
		FROM auth_sso_binding_revisions
		WHERE binding_id = ? AND revision = ?`), expected.ID, expected.Revision).Scan(
		&configDigest, &approvedDigest, &coverage); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrSSOProviderBindingChanged
		}
		return err
	}
	if configDigest != expected.ConfigSHA256 || approvedDigest != expected.ApprovedDigest {
		return ErrSSOProviderBindingChanged
	}
	if coverage == "" || coverage != SSOCoverageSHA256(expected.AdmissionGroups, expected.RoleRules) {
		return ErrSSOProviderBindingChanged
	}
	return nil
}

func nonNilSSOStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func nonNilSSORoleRules(values []SSORoleRule) []SSORoleRule {
	if values == nil {
		return []SSORoleRule{}
	}
	return values
}
