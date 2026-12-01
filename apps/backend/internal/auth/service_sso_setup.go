package auth

import (
	"context"
	"errors"
	"net/mail"
	"slices"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

// ssoMode respects a setup that committed through another writer even if the
// local rendering hint has not yet been advanced.
func (s *Service) ssoMode(ctx context.Context) (Mode, error) {
	mode := s.Mode()
	if mode != ModeSetup {
		return mode, nil
	}
	completed, err := s.store.SetupCompleted(ctx)
	if err != nil {
		return mode, s.lookupUnavailable("session", "setup_mode", err)
	}
	if completed {
		s.mode.Store(ModeEnabled)
		return ModeEnabled, nil
	}
	return ModeSetup, nil
}

func (s *Service) ssoStartIntent(ctx context.Context, requested ssoIntent) (ssoIntent, error) {
	mode, err := s.ssoMode(ctx)
	if err != nil {
		return 0, err
	}
	if mode == ModeDisabled || (mode == ModeSetup && requested == ssoLink) {
		return 0, SSONotAllowed
	}
	if mode == ModeSetup {
		return ssoSetup, nil
	}
	return requested, nil
}

// SetSSOSetupDefaultOrganization installs the startup-resolved organization
// reader. The placement callback must still verify the default in the write.
func (s *Service) SetSSOSetupDefaultOrganization(resolve func(context.Context) (string, error)) {
	s.ssoSetupDefaultOrganization = resolve
}

func (s *Service) setupSSOTarget(ctx context.Context, policy store.SSOProviderPolicy) (string, error) {
	if !policy.Enabled || !slices.ContainsFunc(policy.Admission.RoleRules, func(rule store.SSORoleRule) bool {
		return rule.Group != "" && rule.Role == usermodels.RoleAdmin
	}) {
		return "", SSONotAllowed
	}
	if !s.cfg.Features.MultiTenancy {
		if policy.OrgID != "" || policy.SetupDefaultOrg {
			return "", SSONotAllowed
		}
		return "", nil
	}
	if s.ssoSetupDefaultOrganization == nil {
		return "", SSONotAllowed
	}
	defaultOrg, err := s.ssoSetupDefaultOrganization(ctx)
	if err != nil {
		return "", err
	}
	if defaultOrg == "" || (!policy.SetupDefaultOrg && policy.OrgID != defaultOrg) || (policy.SetupDefaultOrg && policy.OrgID != "") {
		return "", SSONotAllowed
	}
	return defaultOrg, nil
}

type preparedSSOSetup struct {
	policy                                store.SSOProviderPolicy
	tenantID, subject, email, displayName string
}

func (s *Service) prepareApprovedSSOSetup(ctx context.Context, in SSOAdapterRequest, assertion SSOAssertion, policy store.SSOProviderPolicy) (SSOAccountCommit, error) {
	if s.Mode() != ModeSetup {
		return SSOAccountCommit{}, SSOExpired
	}
	tenantID, err := s.setupSSOTarget(ctx, policy)
	if err != nil {
		return SSOAccountCommit{}, err
	}
	role, err := resolveApprovedSSORole(policy, assertion)
	if err != nil || role != usermodels.RoleAdmin {
		return SSOAccountCommit{}, SSONotAllowed
	}
	if !assertion.EmailVerified && !policy.Admission.TrustUnverifiedEmail {
		return SSOAccountCommit{}, SSOEmailUnverified
	}
	email := normalizeEmail(assertion.Email)
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return SSOAccountCommit{}, SSONotAllowed
	}
	if assertion.Version != ssoAssertionVersion || assertion.AuthProvider != in.ProviderID || assertion.Issuer != policy.Issuer || assertion.Subject == "" {
		return SSOAccountCommit{}, SSOFailed
	}
	setup := preparedSSOSetup{policy: policy, tenantID: tenantID, subject: assertion.Subject, email: email, displayName: assertion.DisplayName}
	return SSOAccountCommit{UserID: userstore.DefaultUserID, Apply: func(ctx context.Context, tx *sqlx.Tx) error {
		return s.writeSSOSetup(ctx, tx, setup)
	}}, nil
}

func (s *Service) writeSSOSetup(ctx context.Context, tx *sqlx.Tx, setup preparedSSOSetup) error {
	const id = userstore.DefaultUserID
	if err := approvedSSOGuard(setup.policy, nil)(ctx, tx); err != nil {
		return err
	}
	if err := s.guardCredentialTenant(ctx, tx, setup.tenantID); err != nil {
		if errors.Is(err, ErrOrgUnavailable) {
			return SSONotAllowed
		}
		return err
	}
	if err := s.claimSetupAccount(ctx, tx, id); err != nil {
		if errors.Is(err, ErrSetupNotAvailable) {
			return SSOExpired
		}
		return err
	}
	account, err := userstore.PromoteSetupUser(ctx, tx, id, setup.email, setup.displayName)
	if err != nil {
		return err
	}
	if account.OrgID != setup.tenantID || (s.cfg.Features.MultiTenancy && !account.IsOperator) {
		return SSONotAllowed
	}
	fence := setup.policy.Fence
	if setup.policy.SetupDefaultOrg {
		fence, err = store.BindSSOSetupProvider(ctx, tx, setup.policy, setup.tenantID)
		if err != nil {
			return err
		}
	}
	identity := store.SSOIdentity{
		UserID: account.ID, PluginID: setup.policy.PluginID, ProviderID: setup.policy.ProviderID,
		Issuer: setup.policy.Issuer, Subject: setup.subject, CreatedAt: time.Now().UTC(),
	}
	if err := identity.Insert(ctx, tx); err != nil {
		return err
	}
	return store.RecordSSOLogin(ctx, tx, setup.policy.SSOProviderKey, account.ID, fence)
}
