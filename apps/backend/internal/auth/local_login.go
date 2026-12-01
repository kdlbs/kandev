package auth

import (
	"context"
	"errors"
	"slices"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

var (
	ErrLocalLoginDisabled = errors.New("local password sign-in is disabled for this account")
	ErrLocalLoginForced   = errors.New("local sign-in policy is controlled by the environment")
	ErrLocalLoginEvidence = errors.New("current SSO sign-in and an active recovery authority with a password are required")
	ErrLastSSORecovery    = errors.New("cannot remove the last SSO recovery authority")
)

type LocalLoginMode string

const (
	LocalLoginAll    LocalLoginMode = "all"
	LocalLoginAdmins LocalLoginMode = "admins"
	LocalLoginNone   LocalLoginMode = "none"
)

type LocalLoginSettings struct {
	Value     LocalLoginMode `json:"value"`
	Effective LocalLoginMode `json:"effective"`
	EnvForced bool           `json:"envForced"`
}

// SetSSOAdapterAvailability installs the in-process admission check before serving.
// It must not perform remote I/O or acquire a dispatch lease.
func (s *Service) SetSSOAdapterAvailability(available SSOAdapterAvailability) {
	s.ssoAdapterActive = available
}

func (s *Service) localLoginSettings(stored string) LocalLoginSettings {
	settings := LocalLoginSettings{Value: LocalLoginMode(stored), Effective: LocalLoginMode(stored)}
	if forced := s.cfg.Auth.LocalLoginOverride; forced != "" {
		settings.Effective, settings.EnvForced = LocalLoginMode(forced), true
	}
	return settings
}

func (s *Service) LocalLogin(ctx context.Context) (LocalLoginSettings, error) {
	stored, err := s.store.LocalLogin(ctx)
	if err != nil {
		return LocalLoginSettings{}, err
	}
	settings := s.localLoginSettings(stored)
	if settings.Effective != LocalLoginNone {
		return settings, nil
	}
	providers, err := s.store.SSOLoginProviders(ctx)
	if err != nil {
		return LocalLoginSettings{}, err
	}
	offered, err := s.hasLocalLoginOffer(ctx, providers, s.orgUsable)
	if err == nil && !offered {
		settings.Effective = LocalLoginAdmins
	}
	return settings, err
}

func (s *Service) hasLocalLoginOffer(ctx context.Context, providers []store.SSOLoginProvider, active func(context.Context, string) (bool, error)) (bool, error) {
	for _, p := range providers {
		if s.cfg.Features.MultiTenancy != (p.OrgID != "") || !s.isSSOAdapterActive(p.SSOProviderKey, p.Revision) {
			continue
		}
		if ok, err := active(ctx, p.OrgID); ok || err != nil {
			return ok, err
		}
	}
	return false, nil
}

func (s *Service) isSSOAdapterActive(key store.SSOProviderKey, revision string) bool {
	return s.ssoAdapterActive != nil && s.ssoAdapterActive(key, revision)
}

func (s *Service) guardLocalLogin(ctx context.Context, tx *sqlx.Tx, role string, operator bool) error {
	stored, err := store.ReadLocalLogin(ctx, tx)
	if err != nil {
		return err
	}
	mode := s.localLoginSettings(stored).Effective
	if mode == LocalLoginNone {
		providers, err := store.ListSSOLoginProviders(ctx, tx)
		if err != nil {
			return err
		}
		offered, err := s.hasLocalLoginOffer(ctx, providers, func(ctx context.Context, orgID string) (bool, error) {
			return s.recoveryTenantActive(ctx, tx, orgID)
		})
		if err != nil {
			return err
		}
		if !offered {
			mode = LocalLoginAdmins
		}
	}
	if !mode.permits(role, operator) {
		return ErrLocalLoginDisabled
	}
	return nil
}

func (m LocalLoginMode) permits(role string, operator bool) bool {
	return m == LocalLoginAll || (m == LocalLoginAdmins && (operator || role == usermodels.RoleAdmin))
}

func (s *Service) SaveLocalLogin(ctx context.Context, value LocalLoginMode) error {
	if value != LocalLoginAll && value != LocalLoginAdmins && value != LocalLoginNone {
		return ErrValidation
	}
	return s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		actor, err := s.localLoginAuthority(ctx, tx)
		if err != nil {
			return err
		}
		if s.cfg.Auth.LocalLoginOverride != "" {
			return ErrLocalLoginForced
		}
		if value != LocalLoginAll {
			if err := s.checkRestrictionEvidence(ctx, tx, actor); err != nil {
				return err
			}
		}
		return store.SaveLocalLogin(ctx, tx, string(value))
	})
}

func (s *Service) localLoginAuthority(ctx context.Context, tx *sqlx.Tx) (*usermodels.User, error) {
	id, ok := authn.IdentityFromContext(ctx)
	if s.Mode() != ModeEnabled || !ok || id.Synthetic {
		return nil, ErrUserScope
	}
	actor, err := userstore.LockUserInAuthTransaction(ctx, tx, id.UserID)
	if err != nil {
		return nil, err
	}
	current := authn.Identity{UserID: actor.ID, OrgID: actor.OrgID, Role: authn.Role(actor.Role), Instance: actor.IsOperator}
	if actor.Status != usermodels.StatusActive || actor.OrgID != id.OrgID || !s.isSSOAuthority(current) {
		return nil, ErrUserScope
	}
	active, err := s.recoveryTenantActive(ctx, tx, actor.OrgID)
	if err == nil && !active {
		return nil, ErrUserScope
	}
	return actor, err
}

func (s *Service) recoveryTenantActive(ctx context.Context, tx *sqlx.Tx, orgID string) (bool, error) {
	if !s.cfg.Features.MultiTenancy {
		return orgID == "", nil
	}
	if orgID == "" || s.tenantGuard == nil {
		return false, nil
	}
	return s.tenantGuard(ctx, tx, orgID)
}

func (s *Service) checkRestrictionEvidence(ctx context.Context, tx *sqlx.Tx, actor *usermodels.User) error {
	if actor != nil {
		methods, err := store.CurrentSSORecoveryMethods(ctx, tx, actor.ID, actor.OrgID, "")
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(methods, func(m store.SSORecoveryMethod) bool {
			return s.isSSOAdapterActive(store.SSOProviderKey{PluginID: m.PluginID, ProviderID: m.ProviderID}, m.AdapterRevision)
		}) {
			return ErrLocalLoginEvidence
		}
	}
	ok, err := s.hasRecoveryAuthority(ctx, tx, "", true)
	if err == nil && !ok {
		return ErrLocalLoginEvidence
	}
	return err
}

// ValidateLocalLoginOverride checks restrictive overrides after plugin startup and before serving.
func (s *Service) ValidateLocalLoginOverride(ctx context.Context, startAdapters func()) error {
	forced := LocalLoginMode(s.cfg.Auth.LocalLoginOverride)
	if s.Mode() == ModeDisabled || forced == "" || forced == LocalLoginAll {
		return nil
	}
	stored, err := s.store.LocalLogin(ctx)
	if err != nil {
		return err
	}
	if LocalLoginMode(stored) == LocalLoginNone || LocalLoginMode(stored) == forced {
		return nil
	}
	if startAdapters != nil {
		startAdapters()
	}
	return s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		return s.checkRestrictionEvidence(ctx, tx, nil)
	})
}

func (s *Service) preservesRecoveryOnRoleSync(ctx context.Context, tx *sqlx.Tx, user *usermodels.User, role string) (bool, error) {
	if s.cfg.Features.MultiTenancy || user.Role != usermodels.RoleAdmin || role == usermodels.RoleAdmin {
		return true, nil
	}
	stored, err := store.ReadLocalLogin(ctx, tx)
	if err != nil {
		return false, err
	}
	if s.localLoginSettings(stored).Effective == LocalLoginAll {
		return true, nil
	}
	return s.hasRecoveryAuthority(ctx, tx, user.ID, false)
}

func (s *Service) hasRecoveryAuthority(ctx context.Context, tx *sqlx.Tx, excludeUser string, live bool) (bool, error) {
	candidates, err := store.SSORecoveryCandidates(ctx, tx, s.cfg.Features.MultiTenancy)
	if err != nil {
		return false, err
	}
	for _, candidate := range candidates {
		if candidate.UserID == excludeUser || (live && !s.isSSOAdapterActive(candidate.SSOProviderKey, candidate.Revision)) {
			continue
		}
		if active, err := s.recoveryTenantActive(ctx, tx, candidate.OrgID); err != nil || active {
			return active, err
		}
	}
	return false, nil
}

// RequireSSORecovery protects the recorded recovery authority even during an adapter outage.
func (s *Service) RequireSSORecovery(ctx context.Context, tx *sqlx.Tx) error {
	if s.Mode() != ModeEnabled {
		return nil
	}
	stored, err := store.ReadLocalLogin(ctx, tx)
	if err != nil {
		return err
	}
	if s.localLoginSettings(stored).Effective == LocalLoginAll {
		return s.requireActiveOperator(ctx, tx)
	}
	ok, err := s.hasRecoveryAuthority(ctx, tx, "", false)
	if err == nil && !ok {
		return ErrLastSSORecovery
	}
	return err
}

func (s *Service) requireActiveOperator(ctx context.Context, tx *sqlx.Tx) error {
	if !s.cfg.Features.MultiTenancy {
		return nil
	}
	var tenants []string
	if err := tx.SelectContext(ctx, &tenants, `SELECT DISTINCT org_id FROM users WHERE is_operator = 1 AND status = 'active'`); err != nil {
		return err
	}
	for _, tenant := range tenants {
		active, err := s.recoveryTenantActive(ctx, tx, tenant)
		if err != nil || active {
			return err
		}
	}
	return ErrLastSSORecovery
}
