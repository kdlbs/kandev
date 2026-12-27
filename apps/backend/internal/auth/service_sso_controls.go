package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/orgunit"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

const ssoModeActiveValue = "active"

var (
	ErrSSOControlConflict = errors.New("SSO control revision changed")
	ErrSSOPolicyInvalid   = errors.New("SSO admission policy is invalid")
)

type SSOPolicyUpdate struct {
	AdmissionDomains []string
	AdmissionGroups  []string
	RoleRules        []store.SSORoleRule
	Enabled          bool
}

type SSOControlBinding struct {
	ID                    string              `json:"id"`
	PluginID              string              `json:"plugin_id"`
	ProviderID            string              `json:"provider_id"`
	Issuer                string              `json:"issuer"`
	AuthorizationEndpoint string              `json:"authorization_endpoint"`
	CanonicalOrigin       string              `json:"canonical_origin"`
	CallbackURL           string              `json:"callback_url"`
	ClientID              string              `json:"client_id"`
	GroupClaim            string              `json:"group_claim"`
	DefaultRole           string              `json:"default_role"`
	AdmissionDomains      []string            `json:"admission_domains"`
	AdmissionGroups       []string            `json:"admission_groups"`
	RoleRules             []store.SSORoleRule `json:"role_rules"`
	RequiredGroups        []string            `json:"required_groups"`
	RequiredGroupsSHA256  string              `json:"required_groups_sha256"`
	TrustUnverifiedEmail  bool                `json:"trust_unverified_email"`
	SyncRole              bool                `json:"sync_role"`
	OrgID                 string              `json:"org_id"`
	ScopeKind             string              `json:"scope_kind"`
	PackageDigest         string              `json:"package_digest"`
	Revision              int64               `json:"revision"`
	Enabled               bool                `json:"enabled"`
	Suspended             bool                `json:"suspended"`
	ConfigSHA256          string              `json:"config_sha256"`
	ApprovedDigest        string              `json:"approved_digest"`
	CoverageSHA256        string              `json:"coverage_sha256"`
	CoverageApproved      bool                `json:"coverage_approved"`
	Status                string              `json:"status"`
	RecoveryReady         bool                `json:"recovery_ready"`
	PendingWrite          bool                `json:"pending_write"`
}

// SSOControlLink is the redacted link readback exposed to local operators.
type SSOControlLink struct {
	ID             string `json:"id"`
	BindingID      string `json:"binding_id"`
	UserID         string `json:"user_id"`
	LinkGeneration int64  `json:"link_generation"`
	MappedOrgAdmin bool   `json:"mapped_org_admin"`
	ManagedGrants  int    `json:"managed_grants"`
}

// SSOControlBindings returns only the redacted configuration visible to an
// independent local password authority.
func (s *Service) SSOControlBindings(ctx context.Context, actor authn.Identity) ([]SSOControlBinding, error) {
	if s.store.SSOSchemaVersion() != 3 {
		return nil, ErrSSODenied
	}
	bindings := make([]SSOControlBinding, 0)
	err := s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		if err := s.checkSSOControlAuthority(ctx, tx, actor, "", false); err != nil {
			return err
		}
		stored, err := store.ListSSOProviderBindingsInTransaction(ctx, tx, false)
		if err != nil {
			return err
		}
		for _, binding := range stored {
			bindings = append(bindings, s.ssoControlBindingInTransaction(ctx, tx, binding))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return bindings, nil
}

// SSOControlLinks returns redacted link and managed-grant readback for one
// binding after the same local authority check as binding listing.
func (s *Service) SSOControlLinks(
	ctx context.Context, actor authn.Identity, bindingID string,
) ([]SSOControlLink, error) {
	if s.store.SSOSchemaVersion() != 3 {
		return nil, ErrSSODenied
	}
	links := make([]SSOControlLink, 0)
	err := s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		if err := s.checkSSOControlAuthority(ctx, tx, actor, "", false); err != nil {
			return err
		}
		if _, err := store.GetSSOProviderBindingInTransaction(ctx, tx, bindingID); err != nil {
			return err
		}
		var stored []store.SSOLink
		if err := tx.SelectContext(ctx, &stored, tx.Rebind(`SELECT id, binding_id, issuer, subject, user_id,
			mapped_org_admin, credential_provenance, created_at, link_generation, last_sequence
			FROM auth_sso_links WHERE binding_id = ? ORDER BY id`), bindingID); err != nil {
			return err
		}
		ready, err := unitAuthorityTablesReady(ctx, tx)
		if err != nil {
			return err
		}
		for _, link := range stored {
			count := 0
			if ready {
				if err := tx.GetContext(ctx, &count, tx.Rebind(`SELECT COUNT(*) FROM sso_unit_grants WHERE link_id = ?`), link.ID); err != nil {
					return err
				}
			}
			links = append(links, SSOControlLink{
				ID: link.ID, BindingID: link.BindingID, UserID: link.UserID,
				LinkGeneration: link.LinkGeneration, MappedOrgAdmin: link.MappedOrgAdmin,
				ManagedGrants: count,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return links, nil
}

// WithSSOControlMutation runs one control write under the shared account
// writer after a fresh password proof and a durable authority recheck.
func (s *Service) WithSSOControlMutation(
	ctx context.Context, actor authn.Identity, freshPassword string, apply func(*sqlx.Tx) error,
) error {
	if s.store.SSOSchemaVersion() != 3 || freshPassword == "" || apply == nil {
		return ErrSSODenied
	}
	return s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		if err := s.checkSSOControlAuthority(ctx, tx, actor, freshPassword, true); err != nil {
			return err
		}
		return apply(tx)
	})
}

// SSOControlAuthority checks the persisted local authority predicate without
// requiring a fresh password proof. Shared host controls call this at their
// service boundary; direct SSO policy writes still require WithSSOControlMutation.
func (s *Service) SSOControlAuthority(ctx context.Context, actor authn.Identity) (bool, bool, error) {
	if s.store.SSOSchemaVersion() != 3 {
		return false, false, nil
	}
	if s.SSOMode() != store.SSOModeActive {
		return false, false, nil
	}
	allowed := false
	err := s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		return s.checkActiveSSOControlAuthority(ctx, tx, actor, &allowed)
	})
	if errors.Is(err, ErrSSODenied) {
		return true, false, nil
	}
	if err != nil {
		return true, false, err
	}
	return true, allowed, nil
}

// SSOControlAuthorityInTransaction verifies the persisted local authority
// predicate inside an already-open writer transaction so shared host controls
// can authorize and commit atomically under the same auth mutation lock.
func (s *Service) SSOControlAuthorityInTransaction(
	ctx context.Context, tx *sqlx.Tx, actor authn.Identity,
) (bool, bool, error) {
	if s.store.SSOSchemaVersion() != 3 {
		return false, false, nil
	}
	if s.SSOMode() != store.SSOModeActive {
		return false, false, nil
	}
	if err := store.LockAuthMutation(ctx, tx); err != nil {
		return true, false, err
	}
	allowed := false
	err := s.checkActiveSSOControlAuthority(ctx, tx, actor, &allowed)
	if errors.Is(err, ErrSSODenied) {
		return true, false, nil
	}
	if err != nil {
		return true, false, err
	}
	return true, allowed, nil
}

func (s *Service) checkActiveSSOControlAuthority(
	ctx context.Context, tx *sqlx.Tx, actor authn.Identity, allowed *bool,
) error {
	var mode store.SSOMode
	if err := tx.GetContext(ctx, &mode, `SELECT mode FROM auth_sso_mode WHERE id = 1`); err != nil {
		return err
	}
	if mode != store.SSOModeActive {
		return ErrSSODenied
	}
	if err := s.checkSSOControlAuthority(ctx, tx, actor, "", false); err != nil {
		return err
	}
	*allowed = true
	return nil
}

// UpdateSSOPolicy changes the admission policy under the local authority
// transaction and keeps the approved adapter identity pinned.
func (s *Service) UpdateSSOPolicy(
	ctx context.Context, actor authn.Identity, freshPassword, bindingID string,
	expectedRevision int64, update SSOPolicyUpdate,
) (SSOControlBinding, error) {
	if bindingID == "" || expectedRevision <= 0 {
		return SSOControlBinding{}, ErrSSOPolicyInvalid
	}
	var updated store.SSOProviderBinding
	var affectedUsers []string
	err := s.WithSSOControlMutation(ctx, actor, freshPassword, func(tx *sqlx.Tx) error {
		current, err := store.GetSSOProviderBindingInTransaction(ctx, tx, bindingID)
		if errors.Is(err, store.ErrNotFound) {
			return store.ErrNotFound
		}
		if err != nil {
			return err
		}
		if current.Revision != expectedRevision || current.Revision == math.MaxInt64 {
			return ErrSSOControlConflict
		}
		if err := s.validateSSOBindingForControl(ctx, tx, current, actor); err != nil {
			return err
		}
		canonical, err := validateSSOPolicyUpdate(current, update)
		if err != nil {
			return err
		}
		if err := s.checkTenantDeletionFenceInTransaction(ctx, tx, current.OrgID); err != nil {
			return err
		}
		if canonical.Enabled {
			if err := s.requireBindingRecoveryAuthority(ctx, tx, current); err != nil {
				return err
			}
		}
		if err := validateSSOPolicyTargetsInTransaction(ctx, tx, current.ID, canonical.RoleRules); err != nil {
			return err
		}
		updated, err = store.UpdateSSOProviderBindingPolicyInTransaction(ctx, tx, bindingID,
			expectedRevision, canonical.AdmissionDomains, canonical.AdmissionGroups,
			canonical.RoleRules, canonical.Enabled)
		if errors.Is(err, store.ErrSSOProviderBindingChanged) {
			return ErrSSOControlConflict
		}
		if err != nil || updated.Revision == current.Revision {
			return err
		}
		removedRules, err := s.syncRuleTargetsInTransaction(ctx, tx, updated, canonical.RoleRules)
		if err != nil {
			return err
		}
		if err := store.ExpireSSOAttemptsForBindingInTransaction(ctx, tx, bindingID); err != nil {
			return err
		}
		sequence, err := store.AllocateSSOSequenceInTransaction(ctx, tx)
		if err != nil {
			return err
		}
		affectedUsers, err = linkedUserIDsInTransaction(ctx, tx, bindingID)
		if err != nil {
			return err
		}
		sourceJSON, err := json.Marshal(removedRules)
		if err != nil {
			return err
		}
		return store.InsertSSOAuditEventInTransaction(ctx, tx, &store.SSOAuditEvent{
			OperationID: uuid.NewString(), ActorUserID: actor.UserID, Kind: "policy_update",
			BindingID: bindingID, Outcome: "success", CreatedAt: s.nowTime(),
			BindingRevision: updated.Revision, Sequence: sequence, TenantID: updated.OrgID,
			SourceIDsJSON: string(sourceJSON),
		})
	})
	if err != nil {
		return SSOControlBinding{}, err
	}
	if s.SSOMode() == store.SSOModeActive {
		s.notifyRevocation(ctx, affectedUsers...)
	}
	return s.ssoControlBindingResponse(ctx, updated), nil
}

func (s *Service) syncRuleTargetsInTransaction(
	ctx context.Context, tx *sqlx.Tx, binding store.SSOProviderBinding, rules []store.SSORoleRule,
) ([]string, error) {
	targets := make([]orgunit.UnitRuleTarget, 0)
	for _, rule := range rules {
		if !isSSOUnitGrantRole(rule.Role) {
			continue
		}
		targets = append(targets, orgunit.UnitRuleTarget{RuleID: rule.ID, UnitID: rule.UnitID})
	}
	ready, err := db.TableExistsContext(ctx, tx, "sso_unit_rule_targets")
	if err != nil {
		return nil, err
	}
	if !ready {
		if len(targets) > 0 {
			return nil, ErrSSOPolicyInvalid
		}
		return nil, nil
	}
	if !binding.Enabled {
		if len(targets) > 0 {
			if err := orgunit.ValidateRuleTargetsInTransaction(ctx, tx, binding.ID, targets); err != nil {
				return nil, ErrSSOPolicyInvalid
			}
		}
		if err := orgunit.DeleteRuleTargetsForBindingInTransaction(ctx, tx, binding.ID); err != nil {
			return nil, err
		}
		return orgunit.DeleteStaleBindingGrantsInTransaction(ctx, tx, binding.ID, targets)
	}
	if err := orgunit.ReplaceRuleTargetsInTransaction(ctx, tx, binding.ID, targets); err != nil {
		return nil, ErrSSOPolicyInvalid
	}
	return orgunit.DeleteStaleBindingGrantsInTransaction(ctx, tx, binding.ID, targets)
}

func validateSSOPolicyTargetsInTransaction(
	ctx context.Context, tx *sqlx.Tx, bindingID string, rules []store.SSORoleRule,
) error {
	targets := make([]orgunit.UnitRuleTarget, 0)
	for _, rule := range rules {
		if !isSSOUnitGrantRole(rule.Role) {
			continue
		}
		targets = append(targets, orgunit.UnitRuleTarget{RuleID: rule.ID, UnitID: rule.UnitID})
	}
	ready, err := db.TableExistsContext(ctx, tx, "sso_unit_rule_targets")
	if err != nil {
		return err
	}
	if !ready {
		if len(targets) > 0 {
			return ErrSSOPolicyInvalid
		}
		return nil
	}
	if err := orgunit.ValidateRuleTargetsInTransaction(ctx, tx, bindingID, targets); err != nil {
		return ErrSSOPolicyInvalid
	}
	return nil
}

func linkedUserIDsInTransaction(ctx context.Context, tx *sqlx.Tx, bindingID string) ([]string, error) {
	var users []string
	err := tx.SelectContext(ctx, &users, tx.Rebind(`SELECT DISTINCT user_id FROM auth_sso_links
		WHERE binding_id = ? ORDER BY user_id`), bindingID)
	return users, err
}

func (s *Service) checkSSOControlAuthority(
	ctx context.Context, tx *sqlx.Tx, actor authn.Identity, password string, requireProof bool,
) error {
	if s.store.SSOSchemaVersion() != 3 || s.Mode() != ModeEnabled || !ssoControlActorAllowed(actor) {
		return ErrSSODenied
	}
	if err := validateSSOControlMode(ctx, tx); err != nil {
		return err
	}
	if err := store.ValidateSSOControlSessionInTransaction(ctx, tx, actor.SessionID, actor.UserID, time.Now().UTC()); err != nil {
		if errors.Is(err, store.ErrSSOControlSessionInvalid) {
			return ErrSSODenied
		}
		return err
	}
	user, err := lockSSOControlUser(ctx, tx, actor.UserID)
	if err != nil {
		return err
	}
	if user.Status != usermodels.StatusActive || user.OrgID != actor.OrgID || !ssoControlRoleAllowed(user, s.tenancyEnabled()) {
		return ErrSSODenied
	}
	if err := s.validateSSOControlTenant(ctx, tx, user.OrgID); err != nil {
		return err
	}
	return s.validateSSOControlCredential(ctx, tx, user.ID, password, requireProof)
}

func ssoControlActorAllowed(actor authn.Identity) bool {
	return actor.UserID != "" && actor.SessionID != "" && actor.TokenID == "" && !actor.Synthetic &&
		!actor.MappedOrgAdmin && actor.CredentialProvenance == store.CredentialProvenanceLocalPassword
}

func validateSSOControlMode(ctx context.Context, tx *sqlx.Tx) error {
	var mode store.SSOMode
	if err := tx.GetContext(ctx, &mode, `SELECT mode FROM auth_sso_mode WHERE id = 1`); err != nil {
		return err
	}
	if mode != store.SSOModeLegacy && mode != store.SSOModeActive {
		return ErrSSODenied
	}
	return nil
}

func lockSSOControlUser(ctx context.Context, tx *sqlx.Tx, userID string) (*usermodels.User, error) {
	user, err := userstore.LockUserInAuthTransaction(ctx, tx, userID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && user == nil) {
		return nil, ErrSSODenied
	}
	return user, err
}

func (s *Service) validateSSOControlTenant(ctx context.Context, tx *sqlx.Tx, orgID string) error {
	if !s.tenancyEnabled() {
		return nil
	}
	if s.ssoTenantGuard == nil {
		return ErrSSODenied
	}
	active, err := s.ssoTenantGuard(ctx, tx, orgID)
	if err != nil {
		return err
	}
	if !active {
		return ErrSSODenied
	}
	return nil
}

func (s *Service) validateSSOControlCredential(
	ctx context.Context, tx *sqlx.Tx, userID, password string, requireProof bool,
) error {
	linked, err := store.HasLiveSSOLinkInTransaction(ctx, tx, userID)
	if err != nil {
		return err
	}
	if linked {
		return ErrSSODenied
	}
	identity, err := store.GetLocalIdentityInTransaction(ctx, tx, userID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && identity.PasswordHash == "") {
		return ErrSSODenied
	}
	if err != nil {
		return err
	}
	if requireProof && VerifyPassword(password, identity.PasswordHash) != nil {
		return ErrSSODenied
	}
	return nil
}

func ssoControlRoleAllowed(user *usermodels.User, tenancyEnabled bool) bool {
	if tenancyEnabled {
		return user.IsOperator && user.OrgID != ""
	}
	return user.Role == usermodels.RoleAdmin
}

func validateSSOPolicyUpdate(binding store.SSOProviderBinding, update SSOPolicyUpdate) (SSOPolicyUpdate, error) {
	if binding.DefaultRole != string(usermodels.RoleMember) || binding.TrustUnverifiedEmail || binding.SyncRole ||
		len(update.AdmissionDomains)+len(update.AdmissionGroups) == 0 ||
		len(update.AdmissionDomains) > 256 || len(update.AdmissionGroups) > 256 || len(update.RoleRules) > 256 {
		return SSOPolicyUpdate{}, ErrSSOPolicyInvalid
	}
	update.AdmissionDomains = canonicalSSODomains(update.AdmissionDomains)
	if update.AdmissionDomains == nil {
		return SSOPolicyUpdate{}, ErrSSOPolicyInvalid
	}
	if !validSSOGroupIDs(update.AdmissionGroups) || !validSSORoleRules(binding, update) {
		return SSOPolicyUpdate{}, ErrSSOPolicyInvalid
	}
	return update, nil
}

func canonicalSSODomains(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		domain := strings.ToLower(strings.TrimSpace(value))
		if domain == "" || !validSSOEmail("policy-check@"+domain) {
			return nil
		}
		if _, ok := seen[domain]; ok {
			return nil
		}
		seen[domain] = struct{}{}
		out = append(out, domain)
	}
	sort.Strings(out)
	return out
}

func validSSOGroupIDs(groups []string) bool {
	seen := make(map[string]struct{}, len(groups))
	for _, group := range groups {
		if !validSSOOpaque(group, 256) || strings.ContainsAny(group, "\r\n") {
			return false
		}
		if _, ok := seen[group]; ok {
			return false
		}
		seen[group] = struct{}{}
	}
	return true
}

func validSSORoleRules(binding store.SSOProviderBinding, update SSOPolicyUpdate) bool {
	seenGroups := make(map[string]struct{}, len(update.RoleRules))
	seenIDs := make(map[string]struct{}, len(update.RoleRules))
	for _, rule := range update.RoleRules {
		if !validSSOOpaque(rule.Group, 256) || strings.ContainsAny(rule.Group, "\r\n") {
			return false
		}
		switch rule.Role {
		case string(usermodels.RoleMember), string(usermodels.RoleAdmin):
			if rule.UnitID != "" || (rule.Role == string(usermodels.RoleAdmin) && binding.ScopeKind != ssoScopeOrganization) {
				return false
			}
			if _, ok := seenGroups[rule.Group]; ok {
				return false
			}
			seenGroups[rule.Group] = struct{}{}
		case string(authz.WorkspaceRoleViewer), string(authz.WorkspaceRoleCollaborator), string(authz.WorkspaceRoleMaintainer):
			if !validSSOUnitRuleID(rule) || rule.UnitID == "" {
				return false
			}
			if _, ok := seenIDs[rule.ID]; ok {
				return false
			}
			seenIDs[rule.ID] = struct{}{}
		default:
			return false
		}
	}
	if len(update.AdmissionDomains) == 0 && adminRuleMatchesAdmissionGroup(update.AdmissionGroups, update.RoleRules) {
		return false
	}
	sort.Slice(update.RoleRules, func(i, j int) bool {
		if update.RoleRules[i].ID != "" || update.RoleRules[j].ID != "" {
			return update.RoleRules[i].ID < update.RoleRules[j].ID
		}
		return update.RoleRules[i].Group < update.RoleRules[j].Group
	})
	return true
}

func adminRuleMatchesAdmissionGroup(groups []string, rules []store.SSORoleRule) bool {
	adminGroups := make(map[string]struct{}, len(rules))
	for _, rule := range rules {
		if rule.Role == string(usermodels.RoleAdmin) {
			adminGroups[rule.Group] = struct{}{}
		}
	}
	for _, group := range groups {
		if _, ok := adminGroups[group]; ok {
			return true
		}
	}
	return false
}

func redactSSOControlBinding(binding store.SSOProviderBinding, mode store.SSOMode) SSOControlBinding {
	required := store.SSORequiredGroups(binding.AdmissionGroups, binding.RoleRules)
	requiredDigest := store.SSOCoverageSHA256(binding.AdmissionGroups, binding.RoleRules)
	approved := binding.CoverageSHA256 != "" && binding.CoverageSHA256 == requiredDigest
	status := ssoBindingStatus(binding, approved, mode)
	return SSOControlBinding{
		ID: binding.ID, PluginID: binding.PluginID, ProviderID: binding.ProviderID,
		Issuer: binding.Issuer, AuthorizationEndpoint: binding.AuthorizationEndpoint,
		CanonicalOrigin: binding.CanonicalOrigin, CallbackURL: ssoCallbackURL(binding.CanonicalOrigin, binding.ID),
		ClientID: binding.ClientID, GroupClaim: binding.GroupClaim,
		DefaultRole: binding.DefaultRole, AdmissionDomains: binding.AdmissionDomains,
		AdmissionGroups: binding.AdmissionGroups, RoleRules: binding.RoleRules,
		RequiredGroups: required, RequiredGroupsSHA256: requiredDigest,
		TrustUnverifiedEmail: binding.TrustUnverifiedEmail, SyncRole: binding.SyncRole,
		OrgID: binding.OrgID, ScopeKind: binding.ScopeKind, PackageDigest: binding.PackageDigest,
		Revision: binding.Revision, Enabled: binding.Enabled, Suspended: binding.Suspended,
		ConfigSHA256: binding.ConfigSHA256, ApprovedDigest: binding.ApprovedDigest,
		CoverageSHA256: binding.CoverageSHA256, CoverageApproved: approved, Status: status,
		PendingWrite: binding.PendingWriteID != "",
	}
}

func ssoCallbackURL(origin, bindingID string) string {
	return ssoRedirectURI(origin, bindingID)
}

func ssoBindingStatus(binding store.SSOProviderBinding, approved bool, mode store.SSOMode) string {
	if binding.Suspended || (binding.Enabled && !approved) {
		return "suspended"
	}
	if !binding.Enabled {
		if approved {
			return "inactive"
		}
		if binding.Revision > 1 {
			return "disabled"
		}
		return "draft"
	}
	if mode == store.SSOModeActive {
		return ssoModeActiveValue
	}
	return "ready_for_cutover"
}
