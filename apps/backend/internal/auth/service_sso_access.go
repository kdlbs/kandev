package auth

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/orgunit"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

// SSOCapabilities is the auth-owned UI capability snapshot. It is computed
// from persisted authority, never from a client-provided hint.
type SSOCapabilities struct {
	Admin bool   `json:"admin"`
	Mode  string `json:"mode,omitempty"`
}

// SSOAdminCapability reports whether the authenticated caller satisfies the
// independent local operator predicate for SSO policy and approval, including
// legacy mode where a draft can be prepared without enabling v2 sign-in.
func (s *Service) SSOAdminCapability(ctx context.Context, actor authn.Identity) bool {
	if s.store.SSOSchemaVersion() != 3 || s.Mode() != ModeEnabled || actor.UserID == "" || actor.Synthetic {
		return false
	}
	mode := s.SSOMode()
	if mode != store.SSOModeLegacy && mode != store.SSOModeActive {
		return false
	}
	allowed := false
	err := s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		if err := s.checkSSOControlAuthority(ctx, tx, actor, "", false); err != nil {
			return err
		}
		allowed = true
		return nil
	})
	return err == nil && allowed
}

// SSODraftInput is the nonsecret binding shape accepted for operator draft
// creation. The canonical origin is derived from the trusted request host by
// the HTTP boundary.
type SSODraftInput struct {
	PluginID              string
	ProviderID            string
	Issuer                string
	AuthorizationEndpoint string
	CanonicalOrigin       string
	ClientID              string
	GroupClaim            string
	ClientSecretRef       string
	ScopeKind             string
	OrgID                 string
	AdmissionDomains      []string
	AdmissionGroups       []string
	RoleRules             []store.SSORoleRule
}

func validSSOHTTPSURL(value string, allowQuery bool) bool {
	if value == "" || len(value) > 2048 || strings.TrimSpace(value) != value || strings.ContainsAny(value, "\r\n") {
		return false
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" {
		return false
	}
	if !allowQuery && parsed.RawQuery != "" {
		return false
	}
	return true
}

func validateSSODraftInput(input SSODraftInput) (SSODraftInput, error) {
	input.PluginID = strings.TrimSpace(input.PluginID)
	input.ProviderID = strings.TrimSpace(input.ProviderID)
	input.Issuer = strings.TrimSpace(input.Issuer)
	input.AuthorizationEndpoint = strings.TrimSpace(input.AuthorizationEndpoint)
	input.ClientID = strings.TrimSpace(input.ClientID)
	input.GroupClaim = strings.TrimSpace(input.GroupClaim)
	input.ClientSecretRef = strings.TrimSpace(input.ClientSecretRef)
	input.ScopeKind = strings.TrimSpace(input.ScopeKind)
	input.OrgID = strings.TrimSpace(input.OrgID)
	if !validSSOOpaque(input.PluginID, 256) || !validSSOOpaque(input.ProviderID, 256) ||
		!validSSOOpaque(input.ClientID, 256) || !validSSOOpaque(input.GroupClaim, 256) ||
		!validSSOOpaque(input.ClientSecretRef, 512) ||
		!validSSOHTTPSURL(input.Issuer, false) || !validSSOHTTPSURL(input.AuthorizationEndpoint, true) ||
		!validCanonicalSSOOrigin(input.CanonicalOrigin) || !strings.HasPrefix(input.CanonicalOrigin, "https://") {
		return SSODraftInput{}, ErrSSOPolicyInvalid
	}
	if input.ScopeKind != ssoScopeInstance && input.ScopeKind != ssoScopeOrganization {
		return SSODraftInput{}, ErrSSOPolicyInvalid
	}
	binding := store.SSOProviderBinding{
		DefaultRole: string(usermodels.RoleMember), ScopeKind: input.ScopeKind,
		AdmissionDomains: input.AdmissionDomains, AdmissionGroups: input.AdmissionGroups,
		RoleRules: input.RoleRules,
	}
	update, err := validateSSOPolicyUpdate(binding, SSOPolicyUpdate{
		AdmissionDomains: input.AdmissionDomains, AdmissionGroups: input.AdmissionGroups,
		RoleRules: input.RoleRules, Enabled: true,
	})
	if err != nil {
		return SSODraftInput{}, err
	}
	input.AdmissionDomains = update.AdmissionDomains
	input.AdmissionGroups = update.AdmissionGroups
	input.RoleRules = update.RoleRules
	return input, nil
}

// CreateSSODraft creates one disabled, unapproved draft binding after fresh
// local proof and live installed adapter validation.
func (s *Service) CreateSSODraft(
	ctx context.Context, actor authn.Identity, freshPassword string, input SSODraftInput,
) (SSOControlBinding, error) {
	if s.store.SSOSchemaVersion() != 3 {
		return SSOControlBinding{}, ErrSSODenied
	}
	canonical, err := validateSSODraftInput(input)
	if err != nil || freshPassword == "" {
		return SSOControlBinding{}, ErrSSOPolicyInvalid
	}
	if s.ssoLiveConfig == nil {
		return SSOControlBinding{}, ErrSSODenied
	}
	binding := draftBindingFromInput(canonical)
	configDigest, slotRevision, packageDigest, err := s.draftLiveConfig(ctx, binding)
	if err != nil {
		return SSOControlBinding{}, err
	}
	binding.PackageDigest = packageDigest
	var created store.SSOProviderBinding
	err = s.withSSOBindingConfigFence(ctx, binding.PluginID, func() error {
		return s.WithSSOControlMutation(ctx, actor, freshPassword, func(tx *sqlx.Tx) error {
			if err := s.validateSSOBindingForControl(ctx, tx, binding, actor); err != nil {
				return err
			}
			if err := validateDraftRuleTargetsInTransaction(ctx, tx, binding); err != nil {
				return err
			}
			now := s.nowTime()
			if err := store.InsertSSODraftInTransaction(ctx, tx, &binding, configDigest, packageDigest,
				slotRevision, now); err != nil {
				if strings.Contains(strings.ToLower(err.Error()), "unique") {
					return ErrSSOControlConflict
				}
				return err
			}
			if err := s.recordDraftAuditInTransaction(ctx, tx, actor, binding, now); err != nil {
				return err
			}
			created, err = store.GetSSOProviderBindingInTransaction(ctx, tx, binding.ID)
			return err
		})
	})
	if err != nil {
		return SSOControlBinding{}, err
	}
	return s.ssoControlBindingResponse(ctx, created), nil
}

func draftBindingFromInput(canonical SSODraftInput) store.SSOProviderBinding {
	return store.SSOProviderBinding{
		ID: uuid.NewString(), PluginID: canonical.PluginID, ProviderID: canonical.ProviderID,
		Issuer: canonical.Issuer, AuthorizationEndpoint: canonical.AuthorizationEndpoint,
		CanonicalOrigin: canonical.CanonicalOrigin, ClientID: canonical.ClientID,
		GroupClaim: canonical.GroupClaim, DefaultRole: string(usermodels.RoleMember),
		AdmissionDomains: canonical.AdmissionDomains, AdmissionGroups: canonical.AdmissionGroups,
		RoleRules: canonical.RoleRules, ClientSecretRef: canonical.ClientSecretRef,
		OrgID: canonical.OrgID, ScopeKind: canonical.ScopeKind,
	}
}

func (s *Service) draftLiveConfig(
	ctx context.Context, binding store.SSOProviderBinding,
) (string, string, string, error) {
	configDigest, slotRevision, packageDigest, err := s.ssoLiveConfig(ctx, binding)
	if err != nil {
		return "", "", "", err
	}
	if configDigest == "" || slotRevision == "" || packageDigest == "" {
		return "", "", "", ErrSSODenied
	}
	return configDigest, slotRevision, packageDigest, nil
}

func validateDraftRuleTargetsInTransaction(ctx context.Context, tx *sqlx.Tx, binding store.SSOProviderBinding) error {
	targets := make([]orgunit.UnitRuleTarget, 0, len(binding.RoleRules))
	for _, rule := range binding.RoleRules {
		if isSSOUnitGrantRole(rule.Role) {
			targets = append(targets, orgunit.UnitRuleTarget{RuleID: rule.ID, UnitID: rule.UnitID})
		}
	}
	if err := orgunit.ValidateScopeRuleTargetsInTransaction(ctx, tx, binding.ScopeKind,
		binding.OrgID, targets); err != nil {
		return ErrSSOPolicyInvalid
	}
	return nil
}

func (s *Service) recordDraftAuditInTransaction(
	ctx context.Context, tx *sqlx.Tx, actor authn.Identity, binding store.SSOProviderBinding, now time.Time,
) error {
	sequence, err := store.AllocateSSOSequenceInTransaction(ctx, tx)
	if err != nil {
		return err
	}
	return store.InsertSSOAuditEventInTransaction(ctx, tx, &store.SSOAuditEvent{
		OperationID: store.NewAuditOperationID(), ActorUserID: actor.UserID, Kind: "binding_draft",
		BindingID: binding.ID, Outcome: "success", CreatedAt: now,
		BindingRevision: binding.Revision, Sequence: sequence, TenantID: binding.OrgID,
	})
}

// SSORecoveryStatus is the operator-visible local recovery readiness result.
type SSORecoveryStatus struct {
	Ready     bool   `json:"ready"`
	ScopeKind string `json:"scope_kind"`
	OrgID     string `json:"org_id,omitempty"`
}

// CheckSSORecovery verifies that the binding still has an independent local
// recovery authority under fresh operator proof and current tenant scope.
func (s *Service) CheckSSORecovery(
	ctx context.Context, actor authn.Identity, freshPassword, bindingID string,
) (SSORecoveryStatus, error) {
	var status SSORecoveryStatus
	err := s.WithSSOControlMutation(ctx, actor, freshPassword, func(tx *sqlx.Tx) error {
		binding, err := store.GetSSOProviderBindingInTransaction(ctx, tx, bindingID)
		if err != nil {
			return err
		}
		if err := s.validateSSOBindingForControl(ctx, tx, binding, actor); err != nil {
			return err
		}
		if binding.Enabled {
			if err := validateSSOBindingRuleTargetsInTransaction(ctx, tx, binding); err != nil {
				return ErrSSODenied
			}
		} else if err := validateDraftRuleTargetsInTransaction(ctx, tx, binding); err != nil {
			return ErrSSODenied
		}
		if err := s.requireBindingRecoveryAuthority(ctx, tx, binding); err != nil {
			return ErrSSODenied
		}
		status = SSORecoveryStatus{Ready: true, ScopeKind: binding.ScopeKind, OrgID: binding.OrgID}
		return nil
	})
	if err != nil {
		return SSORecoveryStatus{}, err
	}
	return status, nil
}

// SSOAccountStatus is the member's own connection state. It never exposes
// other accounts, provider secrets or private callback parameters.
type SSOAccountStatus struct {
	Available       bool   `json:"available"`
	Eligible        bool   `json:"eligible"`
	Connected       bool   `json:"connected"`
	Cancellable     bool   `json:"cancellable"`
	BindingID       string `json:"binding_id,omitempty"`
	ProviderID      string `json:"provider_id,omitempty"`
	ConnectPath     string `json:"connect_path,omitempty"`
	CancelPath      string `json:"cancel_path,omitempty"`
	CancelAttemptID string `json:"cancel_attempt_id,omitempty"`
	Status          string `json:"status"`
}

// SSOAccountStatusFor computes the signed-in member's own connection status.
func (s *Service) SSOAccountStatusFor(
	ctx context.Context, actor authn.Identity, browserSecret string,
) (SSOAccountStatus, error) {
	status := SSOAccountStatus{Status: "unavailable"}
	if s.SSOMode() != store.SSOModeActive || s.Mode() != ModeEnabled || actor.UserID == "" ||
		actor.Synthetic || actor.TokenID != "" {
		return status, nil
	}
	user, err := s.users.GetUser(ctx, actor.UserID)
	if err != nil || user == nil || user.Status != usermodels.StatusActive {
		return status, nil
	}
	bindings, err := s.store.ListSSOProviderBindings(ctx, true)
	if err != nil {
		return SSOAccountStatus{}, err
	}
	context, err := s.ssoAccountContext(ctx, actor)
	if err != nil {
		return SSOAccountStatus{}, err
	}
	for _, binding := range bindings {
		candidate, found, err := s.ssoAccountCandidate(ctx, user, binding, context, browserSecret)
		if err != nil {
			return SSOAccountStatus{}, err
		}
		if found {
			return candidate, nil
		}
	}
	return status, nil
}

type ssoAccountContext struct {
	identity         authn.Identity
	eligibleIdentity bool
	hasPassword      bool
	linkedAny        bool
	now              time.Time
}

func (s *Service) ssoAccountContext(ctx context.Context, actor authn.Identity) (ssoAccountContext, error) {
	localIdentity, localErr := s.store.GetLocalIdentity(ctx, actor.UserID)
	linkedAny, err := s.store.HasAnySSOLink(ctx, actor.UserID)
	if err != nil {
		return ssoAccountContext{}, err
	}
	return ssoAccountContext{
		identity:         actor,
		eligibleIdentity: s.ssoConnectIdentityAllowed(actor),
		hasPassword:      localErr == nil && localIdentity.PasswordHash != "",
		linkedAny:        linkedAny,
		now:              s.nowTime(),
	}, nil
}

func (s *Service) ssoAccountCandidate(
	ctx context.Context, user *usermodels.User, binding store.SSOProviderBinding,
	account ssoAccountContext, browserSecret string,
) (SSOAccountStatus, bool, error) {
	if !s.ssoAccountBindingUsable(ctx, user, binding) {
		return SSOAccountStatus{}, false, nil
	}
	connected, err := s.ssoAccountConnected(ctx, binding.ID, user.ID)
	if err != nil {
		return SSOAccountStatus{}, false, err
	}
	eligible := ssoAccountEligible(account, user, connected)
	if !connected && !eligible {
		return SSOAccountStatus{}, false, nil
	}
	status := SSOAccountStatus{
		Available: true, Connected: connected, Eligible: eligible,
		BindingID: binding.ID, ProviderID: binding.ProviderID,
		ConnectPath: "/api/v1/sso/" + url.PathEscape(binding.ID) + "/connect",
		CancelPath:  "/api/v1/sso/" + url.PathEscape(binding.ID) + "/cancel",
		Status:      "eligible",
	}
	if connected {
		status.Status = "connected"
	}
	if err := s.ssoAccountPending(ctx, binding.ID, browserSecret, account, &status); err != nil {
		return SSOAccountStatus{}, false, err
	}
	return status, true, nil
}

func (s *Service) ssoAccountBindingUsable(
	ctx context.Context, user *usermodels.User, binding store.SSOProviderBinding,
) bool {
	return ssoUserInBindingScope(user, binding) && s.validateSSOBindingScope(ctx, binding) == nil &&
		s.ssov2LiveApproval(ctx, binding)
}

func (s *Service) ssoAccountConnected(ctx context.Context, bindingID, userID string) (bool, error) {
	_, linkErr := s.store.LookupUserSSOLink(ctx, bindingID, userID)
	if linkErr != nil && !errors.Is(linkErr, store.ErrNotFound) {
		return false, linkErr
	}
	return linkErr == nil, nil
}

func ssoAccountEligible(account ssoAccountContext, user *usermodels.User, connected bool) bool {
	if account.eligibleIdentity && account.hasPassword && !account.linkedAny && !connected {
		return user.Role == usermodels.RoleMember && !user.IsOperator
	}
	return false
}

func (s *Service) ssoAccountPending(
	ctx context.Context, bindingID, browserSecret string, account ssoAccountContext, status *SSOAccountStatus,
) error {
	if browserSecret == "" || !validSSOBrowserSecret(browserSecret) {
		return nil
	}
	attempt, err := s.store.PendingSSOAttemptForBrowser(ctx, bindingID, HashToken(browserSecret), account.now)
	if err != nil {
		return err
	}
	if attempt.Intent == store.SSOAttemptConnect && s.predecessorMatches(attempt, account.identity) {
		status.Cancellable = true
		status.CancelAttemptID = attempt.ID
	}
	return nil
}

// CancelSSOV2 consumes the browser's current owned attempt after binding it
// to the current session. A stale or foreign check never consumes a newer one.
func (s *Service) CancelSSOV2(
	ctx context.Context, bindingID, browserSecret, attemptID string, current authn.Identity,
) (store.SSOAttemptIntent, bool, error) {
	if s.SSOMode() != store.SSOModeActive || s.Mode() != ModeEnabled ||
		!validSSOBrowserSecret(browserSecret) || !validSSOOpaque(attemptID, 128) {
		return "", false, ErrSSOAttemptInvalid
	}
	binding, err := s.ssoBinding(ctx, bindingID)
	if err != nil {
		return "", false, err
	}
	browserHash := HashToken(browserSecret)
	var intent store.SSOAttemptIntent
	canceled := false
	now := s.nowTime()
	err = s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		attempt, found, err := store.LatestSSOAttemptForBrowser(ctx, tx, binding.ID, browserHash, now)
		if err != nil || !found {
			return err
		}
		if attempt.ID != attemptID || attempt.Intent != store.SSOAttemptConnect || !s.predecessorMatches(attempt, current) {
			return nil
		}
		intent = attempt.Intent
		canceled, err = store.CancelSSOAttemptInTransaction(ctx, tx, attempt.ID, now)
		return err
	})
	if err != nil {
		return "", false, err
	}
	return intent, canceled, nil
}

// CancelSSOV2ByProviderDenial consumes one valid callback denial for the
// browser-owned attempt without issuing credentials or mutating links.
func (s *Service) CancelSSOV2ByProviderDenial(
	ctx context.Context, bindingID, state, browserSecret string, current authn.Identity,
) (store.SSOAttemptIntent, bool, error) {
	if s.SSOMode() != store.SSOModeActive || s.Mode() != ModeEnabled ||
		!validSSOBrowserSecret(browserSecret) || !validSSOOpaque(state, 256) {
		return "", false, ErrSSOAttemptInvalid
	}
	binding, err := s.ssoBinding(ctx, bindingID)
	if err != nil {
		return "", false, err
	}
	var intent store.SSOAttemptIntent
	canceled := false
	err = s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		attempt, found, err := store.LookupSSOAttemptByState(ctx, tx, binding.ID, HashToken(state), HashToken(browserSecret))
		if err != nil || !found {
			return err
		}
		intent = attempt.Intent
		if !s.predecessorMatches(attempt, current) {
			return nil
		}
		canceled, err = store.CancelSSOAttemptByStateInTransaction(ctx, tx, attempt, binding.Revision, s.nowTime())
		return err
	})
	if err != nil {
		return "", false, err
	}
	return intent, canceled, nil
}

// validateSSOBindingForControl enforces the deployment's fixed tenancy shape
// and the actor's tenant scope at every control/approval boundary.
func (s *Service) validateSSOBindingForControl(
	ctx context.Context, tx *sqlx.Tx, binding store.SSOProviderBinding, actor authn.Identity,
) error {
	if !validCanonicalSSOOrigin(binding.CanonicalOrigin) || !strings.HasPrefix(binding.CanonicalOrigin, "https://") {
		return ErrSSODenied
	}
	if s.tenancyEnabled() {
		if binding.ScopeKind != ssoScopeOrganization || binding.OrgID == "" {
			return ErrSSODenied
		}
	} else if binding.ScopeKind != ssoScopeInstance || binding.OrgID != "" {
		return ErrSSODenied
	}
	if tx != nil {
		if err := s.validateSSOBindingScopeForControlInTransaction(ctx, tx, binding); err != nil {
			return ErrSSODenied
		}
		if err := s.checkTenantDeletionFenceInTransaction(ctx, tx, binding.OrgID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) validateSSOBindingScopeForControlInTransaction(
	ctx context.Context, tx *sqlx.Tx, binding store.SSOProviderBinding,
) error {
	switch binding.ScopeKind {
	case ssoScopeInstance:
		if s.tenancyEnabled() || binding.OrgID != "" {
			return ErrSSODenied
		}
		return nil
	case ssoScopeOrganization:
		if !s.tenancyEnabled() || binding.OrgID == "" || s.ssoTenantGuard == nil {
			return ErrSSODenied
		}
		active, err := s.ssoTenantGuard(ctx, tx, binding.OrgID)
		if err != nil || !active {
			return ErrSSODenied
		}
		return nil
	default:
		return ErrSSODenied
	}
}

func (s *Service) ssoControlBindingInTransaction(
	ctx context.Context, tx *sqlx.Tx, binding store.SSOProviderBinding,
) SSOControlBinding {
	out := redactSSOControlBinding(binding, s.SSOMode())
	if err := s.requireBindingRecoveryAuthority(ctx, tx, binding); err == nil {
		out.RecoveryReady = true
	}
	return out
}

func (s *Service) ssoControlBindingResponse(ctx context.Context, binding store.SSOProviderBinding) SSOControlBinding {
	out := redactSSOControlBinding(binding, s.SSOMode())
	if err := s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		return s.requireBindingRecoveryAuthority(ctx, tx, binding)
	}); err == nil {
		out.RecoveryReady = true
	}
	return out
}

// SSOControlBindingByID returns one redacted control readback for mutation
// responses while preserving the local operator predicate.
func (s *Service) SSOControlBindingByID(
	ctx context.Context, actor authn.Identity, bindingID string,
) (SSOControlBinding, error) {
	var out SSOControlBinding
	err := s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		if err := s.checkSSOControlAuthority(ctx, tx, actor, "", false); err != nil {
			return err
		}
		binding, err := store.GetSSOProviderBindingInTransaction(ctx, tx, bindingID)
		if err != nil {
			return err
		}
		out = s.ssoControlBindingInTransaction(ctx, tx, binding)
		return nil
	})
	return out, err
}
