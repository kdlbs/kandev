package auth

import (
	"context"
	"errors"
	"net/mail"
	"slices"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/user/models"
)

// SelectApprovedSSOAdapter matches policy to the exact active adapter
// revision. A disabled policy still returns its fence for callback ordering.
func (s *Service) SelectApprovedSSOAdapter(ctx context.Context, plugin, provider, activeRevision string) (SSOAdapterPins, error) {
	policy, err := s.store.GetSSOProviderPolicy(ctx, store.SSOProviderKey{PluginID: plugin, ProviderID: provider})
	if errors.Is(err, store.ErrNotFound) {
		return SSOAdapterPins{}, SSOExpired
	}
	if err != nil {
		return SSOAdapterPins{}, err
	}
	if activeRevision == "" || activeRevision != policy.AdapterRevision {
		return SSOAdapterPins{}, SSOExpired
	}
	return policyPins(policy), nil
}

func policyPins(p store.SSOProviderPolicy) SSOAdapterPins {
	return SSOAdapterPins{
		Issuer: p.Issuer, Endpoint: p.Endpoint, AdapterRevision: p.AdapterRevision,
		Fence: uint64(p.Fence), Enabled: p.Enabled && !p.SetupDefaultOrg,
	}
}

// SSOTenantGuard reads and locks the configured organization's active state
// inside the credential transaction. The host supplies it when tenancy is on.
type SSOTenantGuard func(context.Context, *sqlx.Tx, string) (bool, error)

func (s *Service) PrepareApprovedSSOSignIn(ctx context.Context, in SSOAdapterRequest, assertion SSOAssertion, tenant SSOTenantGuard) (SSOAccountCommit, error) {
	policy, err := s.store.GetSSOProviderPolicy(ctx, store.SSOProviderKey{PluginID: in.PluginID, ProviderID: in.ProviderID})
	if errors.Is(err, store.ErrNotFound) {
		return SSOAccountCommit{}, SSOExpired
	}
	if err != nil {
		return SSOAccountCommit{}, err
	}
	current, expected := policyPins(policy), in.Pins
	current.Enabled = expected.Enabled
	if current != expected {
		return SSOAccountCommit{}, SSOExpired
	}
	if !policy.Enabled || policy.SetupDefaultOrg || (tenant == nil) != (policy.OrgID == "") {
		return SSOAccountCommit{}, SSONotAllowed
	}
	role, err := resolveApprovedSSORole(policy, assertion)
	if err != nil {
		return SSOAccountCommit{}, err
	}
	return s.PrepareSSOSignIn(ctx, in, assertion, SSOSignInTarget{
		OrgID: policy.OrgID, Role: role, SyncRole: policy.Admission.SyncRole,
		TrustUnverifiedEmail: policy.Admission.TrustUnverifiedEmail,
		Guard:                approvedSSOGuard(policy, tenant),
	})
}

func approvedSSOGuard(policy store.SSOProviderPolicy, tenant SSOTenantGuard) func(context.Context, *sqlx.Tx) error {
	return func(ctx context.Context, tx *sqlx.Tx) error {
		switch err := store.LockSSOProviderFence(ctx, tx, policy); {
		case errors.Is(err, store.ErrSSOPolicyFence):
			return SSOExpired
		case errors.Is(err, store.ErrSSOPolicyDisabled):
			return SSONotAllowed
		case err != nil:
			return err
		}
		if tenant == nil {
			return nil
		}
		active, err := tenant(ctx, tx, policy.OrgID)
		if err == nil && !active {
			return SSONotAllowed
		}
		return err
	}
}

func resolveApprovedSSORole(policy store.SSOProviderPolicy, assertion SSOAssertion) (string, error) {
	if !allowedSSOEmailDomain(policy.Admission.AllowedDomains, assertion.Email) {
		return "", SSONotAllowed
	}
	var role string
	for _, rule := range policy.Admission.RoleRules {
		if ssoRoleRank(rule.Role) > ssoRoleRank(role) && slices.Contains(assertion.Groups, rule.Group) {
			role = rule.Role
		}
	}
	if role == "" && policy.DefaultRole != models.RoleAdmin && ssoRoleRank(policy.DefaultRole) > 0 {
		role = policy.DefaultRole
	}
	if role == "" {
		return "", SSONotAllowed
	}
	return role, nil
}

func allowedSSOEmailDomain(allowed []string, email string) bool {
	if len(allowed) == 0 {
		return true
	}
	email = normalizeEmail(email)
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return false
	}
	at := strings.LastIndexByte(email, '@')
	return at >= 0 && slices.ContainsFunc(allowed, func(domain string) bool { return strings.EqualFold(domain, email[at+1:]) })
}

func ssoRoleRank(role string) int {
	switch role {
	case models.RoleAdmin:
		return 3
	case models.RoleMember:
		return 2
	case models.RoleGuest:
		return 1
	default:
		return 0
	}
}
