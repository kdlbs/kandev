package auth

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

const accountSecurityPath = "/settings/account/security"

func (f *SSOFlow) attemptFailure(r *http.Request, entry *ssoAttempt, outcome SSOOutcome) SSOResponse {
	if entry.input.intent != ssoLink {
		return SSOResponse{Outcome: outcome}
	}
	current, err := f.browser.AdmitNavigation(r)
	if errors.Is(err, ErrCredentialLookupUnavailable) {
		return navigationSSOFailure(err)
	}
	original := entry.input.predecessor
	if err != nil || !f.browser.isBoundSession(current) || current.owner != original.owner ||
		current.revision != original.revision || current.Identity.SessionID != original.Identity.SessionID {
		return SSOResponse{Outcome: SSOSessionLost}
	}
	return SSOResponse{Outcome: outcome, Location: accountSecurityPath}
}

func (s *Service) validateSSOLinkTarget(ctx context.Context, plugin, provider, orgID string) error {
	policy, err := s.store.GetSSOProviderPolicy(ctx, store.SSOProviderKey{PluginID: plugin, ProviderID: provider})
	if errors.Is(err, store.ErrNotFound) {
		return SSOExpired
	}
	if err != nil {
		return err
	}
	if !policy.Enabled || policy.SetupDefaultOrg || policy.OrgID != orgID {
		return SSONotAllowed
	}
	active, err := s.orgUsable(ctx, orgID)
	if err == nil && !active {
		return SSONotAllowed
	}
	return err
}

func (f *SSOFlow) completeLink(r *http.Request, in SSOAdapterRequest, entry *ssoAttempt, assertion SSOAssertion) SSOResponse {
	ctx := r.Context()
	svc := f.browser.service
	policy, err := svc.store.GetSSOProviderPolicy(ctx, store.SSOProviderKey{PluginID: in.PluginID, ProviderID: in.ProviderID})
	if errors.Is(err, store.ErrNotFound) {
		return f.attemptFailure(r, entry, SSOExpired)
	}
	if err != nil {
		return f.attemptFailure(r, entry, SSOUnavailable)
	}
	if err := validateSSOLinkPolicy(policy, in, assertion); err != nil {
		return f.attemptFailure(r, entry, ssoOutcomeFromError(err))
	}
	err = f.attempts.commit(entry, func(atStart ssoAttemptInput) error {
		if svc.Mode() != ModeEnabled {
			return SSOExpired
		}
		return f.browser.useBoundSession(r, atStart.predecessor, func(ctx context.Context, tx *sqlx.Tx, user *usermodels.User) error {
			return svc.commitSSOLink(ctx, tx, user, policy, assertion.Subject, f.browser.now().UTC())
		})
	})
	if errors.Is(err, store.ErrBrowserPredecessorChanged) || errors.Is(err, store.ErrBrowserLeaseRequired) {
		return SSOResponse{Outcome: SSOSessionLost}
	}
	if err != nil {
		return f.attemptFailure(r, entry, ssoOutcomeFromError(err))
	}
	return SSOResponse{Location: accountSecurityPath}
}

func validateSSOLinkPolicy(policy store.SSOProviderPolicy, in SSOAdapterRequest, assertion SSOAssertion) error {
	current := policyPins(policy)
	current.Enabled = in.Pins.Enabled
	if current != in.Pins {
		return SSOExpired
	}
	if !policy.Enabled || policy.SetupDefaultOrg {
		return SSONotAllowed
	}
	_, err := resolveApprovedSSORole(policy, assertion)
	return err
}

func (s *Service) commitSSOLink(ctx context.Context, tx *sqlx.Tx, user *usermodels.User, policy store.SSOProviderPolicy, subject string, now time.Time) error {
	if user.OrgID != policy.OrgID {
		return SSONotAllowed
	}
	if err := approvedSSOGuard(policy, s.tenantGuard)(ctx, tx); err != nil {
		return err
	}
	existing, err := store.GetSSOIdentity(ctx, tx, policy.PluginID, policy.ProviderID, subject)
	if err == nil {
		if existing.UserID != user.ID || existing.Issuer != policy.Issuer {
			return SSONotAllowed
		}
		return nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	if linked, err := store.HasSSOProviderIdentity(ctx, tx, user.ID, policy.SSOProviderKey); err != nil {
		return err
	} else if linked {
		return SSONotAllowed
	}
	newLink := store.SSOIdentity{
		UserID: user.ID, PluginID: policy.PluginID, ProviderID: policy.ProviderID,
		Issuer: policy.Issuer, Subject: subject, CreatedAt: now,
	}
	return newLink.Insert(ctx, tx)
}
