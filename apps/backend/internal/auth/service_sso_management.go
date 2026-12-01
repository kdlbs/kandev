package auth

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

var ErrSSOAuthority = errors.New("single sign-on settings require SSO authority")

// ReadSSOApproval returns the stored approval, not a discovery-based offer.
func (s *Service) ReadSSOApproval(ctx context.Context, key store.SSOProviderKey) (store.SSOProviderPolicy, error) {
	if err := s.AuthorizeSSOApproval(ctx); err != nil {
		return store.SSOProviderPolicy{}, err
	}
	return s.store.GetSSOProviderPolicy(ctx, key)
}

func (s *Service) AuthorizeSSOApproval(ctx context.Context) error {
	actor, ok := authn.IdentityFromContext(ctx)
	if !ok || !s.isSSOAuthority(actor) {
		return ErrSSOAuthority
	}
	return nil
}

// SaveSSOApproval saves policy for a host-selected adapter revision. Callers
// must supply the tenant guard when organizations are enabled.
func (s *Service) SaveSSOApproval(ctx context.Context, next store.SSOProviderPolicy, tenant SSOTenantGuard, confirmed bool) (store.SSOProviderPolicy, error) {
	return s.mutateSSOApproval(ctx, func(tx *sqlx.Tx) (store.SSOProviderPolicy, error) {
		if err := validateSSOApproval(&next); err != nil {
			return store.SSOProviderPolicy{}, err
		}
		if err := s.validateSSOTenantTarget(ctx, tx, next, tenant); err != nil {
			return store.SSOProviderPolicy{}, err
		}
		if err := s.guardApprovalReplacement(ctx, tx, next, confirmed); err != nil {
			return store.SSOProviderPolicy{}, err
		}
		return store.SaveSSOProviderPolicyTx(ctx, tx, next)
	})
}

func (s *Service) guardApprovalReplacement(ctx context.Context, tx *sqlx.Tx, next store.SSOProviderPolicy, confirmed bool) error {
	prev, err := store.GetSSOProviderPolicy(ctx, tx, next.SSOProviderKey)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if (prev.Enabled && !next.Enabled) || prev.AdapterRevision != next.AdapterRevision {
		return s.guardSSOProviderLoss(ctx, tx, next.SSOProviderKey, confirmed)
	}
	return nil
}

func (s *Service) ReplaceSSOPins(ctx context.Context, key store.SSOProviderKey, revision int64, pins store.SSOProviderPins, confirmed bool) (store.SSOProviderPolicy, error) {
	return s.mutateSSOApproval(ctx, func(tx *sqlx.Tx) (store.SSOProviderPolicy, error) {
		if !validSSOPins(pins) {
			return store.SSOProviderPolicy{}, store.ErrSSOPinnedPair
		}
		if err := s.guardSSOProviderLoss(ctx, tx, key, confirmed); err != nil {
			return store.SSOProviderPolicy{}, err
		}
		return store.RepinSSOProviderTx(ctx, tx, key, revision, pins, confirmed)
	})
}

func (s *Service) mutateSSOApproval(ctx context.Context, mutate func(*sqlx.Tx) (store.SSOProviderPolicy, error)) (store.SSOProviderPolicy, error) {
	var policy store.SSOProviderPolicy
	err := s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		if err := s.lockSSOAuthority(ctx, tx); err != nil {
			return err
		}
		var err error
		policy, err = mutate(tx)
		if err != nil {
			return err
		}
		return s.RequireSSORecovery(ctx, tx)
	})
	if err != nil {
		return store.SSOProviderPolicy{}, err
	}
	return policy, nil
}

func (s *Service) isSSOAuthority(actor authn.Identity) bool {
	return authz.HasSSOAuthority(actor, s.Mode() != ModeDisabled, s.cfg.Features.MultiTenancy)
}

func (s *Service) lockSSOAuthority(ctx context.Context, tx *sqlx.Tx) error {
	actor, ok := authn.IdentityFromContext(ctx)
	if !ok || !s.isSSOAuthority(actor) {
		return ErrSSOAuthority
	}
	if actor.Synthetic {
		return nil
	}
	account, err := userstore.LockUserInAuthTransaction(ctx, tx, actor.UserID)
	if err != nil {
		return err
	}
	if account.Status != models.StatusActive || !s.isSSOAuthority(authn.Identity{
		UserID: account.ID, OrgID: account.OrgID, Role: authn.Role(account.Role), Instance: account.IsOperator,
	}) {
		return ErrSSOAuthority
	}
	return nil
}

func (s *Service) validateSSOTenantTarget(ctx context.Context, tx *sqlx.Tx, policy store.SSOProviderPolicy, tenant SSOTenantGuard) error {
	if policy.SetupDefaultOrg {
		if s.cfg.Features.Auth || s.cfg.Features.MultiTenancy || policy.OrgID != "" {
			return ErrValidation
		}
		complete, err := store.SetupCompletedInTransaction(ctx, tx)
		if err != nil {
			return err
		}
		if complete {
			return ErrValidation
		}
		return nil
	}
	if !s.cfg.Features.MultiTenancy {
		if policy.OrgID != "" {
			return ErrValidation
		}
		return nil
	}
	if policy.OrgID == "" || tenant == nil {
		return ErrValidation
	}
	active, err := tenant(ctx, tx, policy.OrgID)
	if err == nil && !active {
		return ErrOrgUnavailable
	}
	return err
}

func validSSOPins(pins store.SSOProviderPins) bool {
	issuer, _, err := ssoAuthorizationURL(pins.Issuer)
	if err != nil || issuer.ForceQuery || issuer.RawQuery != "" {
		return false
	}
	endpoint, _, err := ssoAuthorizationURL(pins.Endpoint)
	if err != nil {
		return false
	}
	query, err := url.ParseQuery(endpoint.RawQuery)
	return err == nil && !query.Has("state") && !query.Has("redirect_uri")
}

func validateSSOApproval(policy *store.SSOProviderPolicy) error {
	if !validSSOPins(policy.SSOProviderPins) {
		return store.ErrSSOPinnedPair
	}
	if policy.AdapterRevision == "" || policy.PluginID == "" || policy.ProviderID == "" || len(policy.Label) > 256 ||
		len(policy.Admission.AllowedDomains) > 256 || len(policy.Admission.RoleRules) > 256 {
		return ErrValidation
	}
	switch policy.DefaultRole {
	case "":
		policy.DefaultRole = models.RoleMember
	case models.RoleMember, models.RoleGuest, "deny":
	default:
		return ErrValidation
	}
	if err := normalizeSSOApprovalDomains(policy); err != nil {
		return err
	}
	return validateSSORoleRules(policy.Admission.RoleRules)
}

func validateSSORoleRules(rules []store.SSORoleRule) error {
	for _, rule := range rules {
		if rule.Group == "" || len(rule.Group) > 256 || ssoRoleRank(rule.Role) == 0 {
			return ErrValidation
		}
	}
	return nil
}

func normalizeSSOApprovalDomains(policy *store.SSOProviderPolicy) error {
	domains := slices.Clone(policy.Admission.AllowedDomains)
	for i, domain := range domains {
		domain = strings.ToLower(strings.TrimSpace(domain))
		if domain == "" || !allowedSSOEmailDomain([]string{domain}, "test@"+domain) || strings.ContainsAny(domain, "@/?*:") {
			return ErrValidation
		}
		domains[i] = domain
	}
	slices.Sort(domains)
	policy.Admission.AllowedDomains = slices.Compact(domains)
	return nil
}
