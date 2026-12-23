package auth

import (
	"context"
	"encoding/base64"
	"errors"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/httpmw"
	"github.com/kandev/kandev/internal/org"
	"github.com/kandev/kandev/internal/orgunit"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

const (
	ssoScopeInstance     = "instance"
	ssoScopeOrganization = "organization"
)

var (
	ErrSSOAttemptInvalid = errors.New("invalid SSO attempt")
	ErrSSODenied         = errors.New("SSO admission denied")
	ErrSSOAdapterBusy    = errors.New("SSO provider unavailable")
)

type SSOV2BindingSnapshot struct {
	PluginID          string
	PackageDigest     string
	ConfigSHA256      string
	ApprovedDigest    string
	RuntimeGeneration uint64
	BindingID         string
	Revision          int64
	Issuer            string
	Endpoint          string
	ClientID          string
	RedirectURI       string
	GroupClaim        string
}

type SSOV2Assertion struct {
	Issuer        string
	Subject       string
	Email         string
	EmailVerified bool
	DisplayName   string
	Groups        []string
}

// SSOV2Adapter connects auth lifecycle logic to the private typed plugin RPC.
// Pin holds the plugin dispatch read fence only across the database commit.
type SSOV2Adapter interface {
	Resolve(context.Context, store.SSOProviderBinding, string) (SSOV2BindingSnapshot, error)
	Start(context.Context, SSOV2BindingSnapshot, string, string, string) (string, error)
	Finish(context.Context, SSOV2BindingSnapshot, string, string, string, string) (SSOV2Assertion, error)
	Pin(context.Context, SSOV2BindingSnapshot) (func(), error)
}

// SSOV2BindingCurrent is the plugin approval callback. It rereads the durable
// revision on both sides of each adapter RPC and during the commit fence.
func (s *Service) SSOV2BindingCurrent(ctx context.Context, snapshot SSOV2BindingSnapshot) bool {
	if s.SSOMode() != store.SSOModeActive || s.Mode() != ModeEnabled {
		return false
	}
	binding, err := s.store.GetSSOProviderBinding(ctx, snapshot.BindingID)
	if err != nil || !binding.Enabled || binding.Suspended {
		return false
	}
	if !ssov2SnapshotMatches(snapshot, binding, ssoRedirectURI(binding.CanonicalOrigin, binding.ID)) {
		return false
	}
	return s.ssov2LiveApproval(ctx, binding)
}

func (s *Service) SSOBindingOrigin(ctx context.Context, bindingID string) (string, error) {
	binding, err := s.ssoBinding(ctx, bindingID)
	if err != nil {
		return "", err
	}
	return binding.CanonicalOrigin, nil
}

func (s *Service) SSOProvidersForLogin(ctx context.Context) []SSOProvider {
	if s.SSOMode() != store.SSOModeActive || s.Mode() != ModeEnabled || s.ssoAdapter == nil {
		return nil
	}
	bindings, err := s.store.ListSSOProviderBindings(ctx, true)
	if err != nil {
		return nil
	}
	providers := make([]SSOProvider, 0, len(bindings))
	for _, binding := range bindings {
		if err := s.validateSSOBindingScope(ctx, binding); err != nil {
			continue
		}
		redirect := ssoRedirectURI(binding.CanonicalOrigin, binding.ID)
		snapshot, err := s.ssoAdapter.Resolve(ctx, binding, redirect)
		if err != nil || !ssov2SnapshotMatches(snapshot, binding, redirect) || !s.ssov2LiveApproval(ctx, binding) {
			continue
		}
		providers = append(providers, SSOProvider{
			ID: binding.ProviderID, DisplayName: binding.ProviderID,
			InitiateURL: "/api/v1/sso/" + url.PathEscape(binding.ID) + "/start",
		})
	}
	return providers
}

type SSOV2StartResult struct {
	AuthorizationURL string
	BrowserSecret    string
}

type SSOV2FinishResult struct {
	User              *usermodels.User
	SessionToken      string
	SessionGeneration int64
	Connected         bool
}

func validSSOBrowserSecret(secret string) bool {
	if len(secret) != 43 {
		return false
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(secret)
	return err == nil && len(decoded) == tokenSecretBytes && base64.RawURLEncoding.EncodeToString(decoded) == secret
}

// StartSSOV2 begins an anonymous or already-authenticated sign-in attempt.
// Connect attempts use StartSSOV2Connect so they can require local proof.
func (s *Service) StartSSOV2(ctx context.Context, bindingID, browserSecret string, predecessor authn.Identity) (SSOV2StartResult, error) {
	return s.startSSOV2(ctx, bindingID, browserSecret, store.SSOAttemptSignIn, predecessor, "")
}

// StartSSOV2Connect requires an active local member session and fresh local
// password proof before the browser is sent to the provider.
func (s *Service) StartSSOV2Connect(
	ctx context.Context, bindingID, browserSecret, password string, predecessor authn.Identity,
) (SSOV2StartResult, error) {
	if !s.ssoConnectIdentityAllowed(predecessor) || password == "" {
		return SSOV2StartResult{}, ErrSSODenied
	}
	identity, err := s.store.GetLocalIdentity(ctx, predecessor.UserID)
	if errors.Is(err, store.ErrNotFound) {
		return SSOV2StartResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return SSOV2StartResult{}, s.lookupUnavailable("local_password", "sso_connect_credential", err)
	}
	if VerifyPassword(password, identity.PasswordHash) != nil {
		return SSOV2StartResult{}, ErrInvalidCredentials
	}
	linked, err := s.store.HasLiveSSOLink(ctx, predecessor.UserID)
	if err != nil {
		return SSOV2StartResult{}, err
	}
	if linked {
		return SSOV2StartResult{}, ErrSSODenied
	}
	return s.startSSOV2(ctx, bindingID, browserSecret, store.SSOAttemptConnect, predecessor, identity.UpdatedAt.UTC().Format(time.RFC3339Nano))
}

func (s *Service) startSSOV2(
	ctx context.Context, bindingID, browserSecret string, intent store.SSOAttemptIntent,
	predecessor authn.Identity, credentialRevision string,
) (SSOV2StartResult, error) {
	if s.SSOMode() != store.SSOModeActive || s.Mode() != ModeEnabled || s.ssoAdapter == nil {
		return SSOV2StartResult{}, ErrSSOAdapterBusy
	}
	// Allocate ordering before any adapter I/O so a concurrent Finish or
	// revocation always observes a strictly newer start sequence.
	sequence, err := s.store.AllocateSSOSequence(ctx)
	if err != nil {
		return SSOV2StartResult{}, err
	}
	binding, snapshot, _, err := s.resolveSSOV2Binding(ctx, bindingID)
	if err != nil {
		return SSOV2StartResult{}, err
	}
	if browserSecret == "" {
		browserSecret, err = randomToken(tokenSecretBytes)
		if err != nil {
			return SSOV2StartResult{}, err
		}
	} else if !validSSOBrowserSecret(browserSecret) {
		return SSOV2StartResult{}, ErrSSOAttemptInvalid
	}
	browserHash := HashToken(browserSecret)
	generation, err := s.store.CurrentSSOBrowserGeneration(ctx, browserHash)
	if err != nil {
		return SSOV2StartResult{}, err
	}
	attemptID, state, nonce, err := newSSOV2ExchangeValues()
	if err != nil {
		return SSOV2StartResult{}, err
	}
	location, err := s.ssoAdapter.Start(ctx, snapshot, attemptID, state, nonce)
	if err != nil {
		return SSOV2StartResult{}, err
	}
	now := s.nowTime()
	attempt := &store.SSOAttempt{
		ID: attemptID, BindingID: binding.ID, StateSHA256: HashToken(state), BrowserSHA256: browserHash,
		Intent: intent, BindingRevision: binding.Revision, PackageDigest: snapshot.PackageDigest,
		RuntimeGeneration: snapshot.RuntimeGeneration, Nonce: nonce, ExpiresAt: now.Add(5 * time.Minute),
		BrowserGeneration: generation, PredecessorSessionID: predecessor.SessionID,
		PredecessorUserID: predecessor.UserID, CredentialRevision: credentialRevision,
		AnonymousMarker: browserHash, StartSequence: sequence,
	}
	if err := s.store.CreateSSOAttempt(ctx, attempt, now); err != nil {
		return SSOV2StartResult{}, err
	}
	return SSOV2StartResult{AuthorizationURL: location, BrowserSecret: browserSecret}, nil
}

func (s *Service) resolveSSOV2Binding(
	ctx context.Context, bindingID string,
) (store.SSOProviderBinding, SSOV2BindingSnapshot, string, error) {
	if s.SSOMode() != store.SSOModeActive || s.Mode() != ModeEnabled || s.ssoAdapter == nil {
		return store.SSOProviderBinding{}, SSOV2BindingSnapshot{}, "", ErrSSOAdapterBusy
	}
	binding, err := s.ssoBinding(ctx, bindingID)
	if err != nil {
		return store.SSOProviderBinding{}, SSOV2BindingSnapshot{}, "", err
	}
	if err := s.validateSSOBindingScope(ctx, binding); err != nil {
		return store.SSOProviderBinding{}, SSOV2BindingSnapshot{}, "", err
	}
	redirectURI := ssoRedirectURI(binding.CanonicalOrigin, binding.ID)
	snapshot, err := s.ssoAdapter.Resolve(ctx, binding, redirectURI)
	if err != nil {
		return store.SSOProviderBinding{}, SSOV2BindingSnapshot{}, "", err
	}
	if !ssov2SnapshotMatches(snapshot, binding, redirectURI) || !s.ssov2LiveApproval(ctx, binding) {
		return store.SSOProviderBinding{}, SSOV2BindingSnapshot{}, "", ErrSSOAdapterBusy
	}
	return binding, snapshot, redirectURI, nil
}

func newSSOV2ExchangeValues() (string, string, string, error) {
	attemptID, err := randomToken(tokenSecretBytes)
	if err != nil {
		return "", "", "", err
	}
	state, err := randomToken(tokenSecretBytes)
	if err != nil {
		return "", "", "", err
	}
	nonce, err := randomToken(tokenSecretBytes)
	return attemptID, state, nonce, err
}

// FinishSSOV2 claims a callback by its secret state and browser owner, then
// performs the host account transaction using only the verified RPC result.
func (s *Service) FinishSSOV2(
	ctx context.Context, bindingID, state, code, browserSecret, userAgent, ip string, current authn.Identity,
) (result SSOV2FinishResult, err error) {
	binding, attempt, err := s.reserveSSOV2Callback(ctx, bindingID, state, code, browserSecret)
	if err != nil {
		if binding.ID != "" && ssoAuditableAttemptError(err) {
			s.recordSSOFailureAudit(context.WithoutCancel(ctx), binding, attempt, err, "attempt_invalid", nil)
		}
		return SSOV2FinishResult{}, err
	}
	committed := false
	var verifiedAssertion *SSOV2Assertion
	defer func() {
		if committed {
			return
		}
		cleanupCtx := context.WithoutCancel(ctx)
		_ = s.store.ExpireSSOAttempt(cleanupCtx, attempt.ID)
		s.recordSSOFailureAudit(cleanupCtx, binding, attempt, err, "", verifiedAssertion)
	}()
	if !s.predecessorMatches(attempt, current) {
		err = ErrSSODenied
		return SSOV2FinishResult{}, err
	}
	redirectURI := ssoRedirectURI(binding.CanonicalOrigin, binding.ID)
	snapshot, assertion, err := s.finishSSOV2Assertion(ctx, binding, attempt, redirectURI, state, code)
	if err != nil {
		return SSOV2FinishResult{}, err
	}
	verifiedAssertion = &assertion
	verifiedAt := s.nowTime()
	release, err := s.ssoAdapter.Pin(ctx, snapshot)
	if err != nil {
		return SSOV2FinishResult{}, err
	}
	defer release()
	if !s.SSOV2BindingCurrent(ctx, snapshot) {
		err = ErrSSOAdapterBusy
		return SSOV2FinishResult{}, err
	}
	result, err = s.commitSSOV2(ctx, binding, attempt, assertion, current, userAgent, ip, verifiedAt)
	if err != nil {
		return SSOV2FinishResult{}, err
	}
	committed = true
	return result, nil
}

func ssoAuditableAttemptError(err error) bool {
	return errors.Is(err, ErrSSOAttemptInvalid) || errors.Is(err, store.ErrSSOAttemptExpired) ||
		errors.Is(err, store.ErrSSOProviderBindingChanged) || errors.Is(err, ErrSSODenied)
}

// recordSSOFailureAudit records a separate redacted denial or failure outcome.
// It runs after the attempt transaction has ended and never masks the original
// error or carries claims, group names, codes or secret values.
func (s *Service) recordSSOFailureAudit(
	ctx context.Context, binding store.SSOProviderBinding, attempt store.SSOAttempt, failure error,
	reasonOverride string, assertion *SSOV2Assertion,
) {
	if binding.ID == "" || failure == nil {
		return
	}
	outcome, reason := ssoFailureAuditClassification(failure)
	if reasonOverride != "" {
		reason = reasonOverride
	}
	kind := "signin"
	if attempt.Intent == store.SSOAttemptConnect {
		kind = "connect"
	}
	operation := store.NewAuditOperationID()
	if attempt.ID != "" {
		operation = "failure:" + attempt.ID
	}
	userID := attempt.PredecessorUserID
	if userID == "" && assertion != nil {
		if link, lookupErr := s.store.LookupSSOLink(ctx, binding.ID, assertion.Issuer, assertion.Subject); lookupErr == nil {
			userID = link.UserID
		}
	}
	event := &store.SSOAuditEvent{
		OperationID: operation, Kind: kind, BindingID: binding.ID, UserID: userID,
		Outcome: outcome, CreatedAt: s.nowTime(), BindingRevision: binding.Revision,
		Sequence: attempt.StartSequence, TenantID: binding.OrgID, ReasonCode: reason,
		SourceIDsJSON: "[]", RoleChangesJSON: "{}",
	}
	_ = s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		return store.InsertSSOAuditEventInTransaction(ctx, tx, event)
	})
}

func ssoFailureAuditClassification(failure error) (outcome, reason string) {
	switch {
	case errors.Is(failure, ErrSSODenied), errors.Is(failure, ErrInvalidCredentials):
		return "denied", "admission_denied"
	case errors.Is(failure, ErrSSOAttemptInvalid), errors.Is(failure, store.ErrSSOAttemptExpired),
		errors.Is(failure, store.ErrSSOProviderBindingChanged), errors.Is(failure, store.ErrSSOModeUnavailable):
		return "denied", "stale_attempt"
	case errors.Is(failure, ErrSSOAdapterBusy), errors.Is(failure, context.Canceled), errors.Is(failure, context.DeadlineExceeded):
		return "failure", "provider_unavailable"
	default:
		return "failure", "write_failed"
	}
}

func (s *Service) reserveSSOV2Callback(
	ctx context.Context, bindingID, state, code, browserSecret string,
) (store.SSOProviderBinding, store.SSOAttempt, error) {
	if s.SSOMode() != store.SSOModeActive || s.Mode() != ModeEnabled || s.ssoAdapter == nil ||
		!validSSOBrowserSecret(browserSecret) || !validSSOOpaque(state, 256) || !validSSOOpaque(code, 4096) {
		return store.SSOProviderBinding{}, store.SSOAttempt{}, ErrSSOAttemptInvalid
	}
	binding, err := s.ssoBinding(ctx, bindingID)
	if err != nil {
		return store.SSOProviderBinding{}, store.SSOAttempt{}, err
	}
	if err := s.validateSSOBindingScope(ctx, binding); err != nil {
		return store.SSOProviderBinding{}, store.SSOAttempt{}, err
	}
	stateHash, browserHash := HashToken(state), HashToken(browserSecret)
	attempt, err := s.store.ReserveSSOAttemptByState(ctx, stateHash, browserHash, bindingID, binding.Revision, s.nowTime())
	if errors.Is(err, store.ErrSSOAttemptExpired) || errors.Is(err, store.ErrSSOProviderBindingChanged) {
		err = errors.Join(ErrSSOAttemptInvalid, err)
	}
	return binding, attempt, err
}

func (s *Service) finishSSOV2Assertion(
	ctx context.Context, binding store.SSOProviderBinding, attempt store.SSOAttempt,
	redirectURI, state, code string,
) (SSOV2BindingSnapshot, SSOV2Assertion, error) {
	snapshot, err := s.ssoAdapter.Resolve(ctx, binding, redirectURI)
	if err != nil {
		return SSOV2BindingSnapshot{}, SSOV2Assertion{}, err
	}
	if !ssov2SnapshotMatches(snapshot, binding, redirectURI) || snapshot.PackageDigest != attempt.PackageDigest ||
		snapshot.RuntimeGeneration != attempt.RuntimeGeneration {
		return SSOV2BindingSnapshot{}, SSOV2Assertion{}, ErrSSOAdapterBusy
	}
	assertion, err := s.ssoAdapter.Finish(ctx, snapshot, attempt.ID, state, attempt.Nonce, code)
	if err != nil {
		return SSOV2BindingSnapshot{}, SSOV2Assertion{}, err
	}
	if assertion.Issuer != binding.Issuer || !assertion.EmailVerified || !admittedSSOAssertion(binding, assertion) {
		return SSOV2BindingSnapshot{}, SSOV2Assertion{}, ErrSSODenied
	}
	if !s.ssov2LiveApproval(ctx, binding) {
		return SSOV2BindingSnapshot{}, SSOV2Assertion{}, ErrSSOAdapterBusy
	}
	return snapshot, assertion, nil
}

func (s *Service) commitSSOV2(
	ctx context.Context, binding store.SSOProviderBinding, attempt store.SSOAttempt, assertion SSOV2Assertion,
	current authn.Identity, userAgent, ip string, verifiedAt time.Time,
) (SSOV2FinishResult, error) {
	if attempt.Intent == store.SSOAttemptConnect && !s.ssoConnectIdentityAllowed(current) {
		return SSOV2FinishResult{}, ErrSSODenied
	}
	var token, tokenHash string
	if attempt.Intent == store.SSOAttemptSignIn {
		var err error
		token, tokenHash, err = GenerateSessionToken()
		if err != nil {
			return SSOV2FinishResult{}, err
		}
	}
	now := s.nowTime()
	var result SSOV2FinishResult
	operation := attempt.ID
	err := s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		return s.commitSSOV2InTransaction(ctx, tx, binding, attempt, assertion, current, tokenHash,
			userAgent, ip, now, verifiedAt, operation, token, &result)
	})
	if err != nil {
		if success, lookupErr := s.store.SSOSuccessOperationExists(ctx, operation); lookupErr == nil && success {
			return result, nil
		}
		return SSOV2FinishResult{}, err
	}
	return result, nil
}

func (s *Service) commitSSOV2InTransaction(
	ctx context.Context, tx *sqlx.Tx, binding store.SSOProviderBinding, attempt store.SSOAttempt,
	assertion SSOV2Assertion, current authn.Identity, tokenHash, userAgent, ip string,
	now, verifiedAt time.Time, operation, token string, result *SSOV2FinishResult,
) error {
	var mode store.SSOMode
	if err := tx.GetContext(ctx, &mode, `SELECT mode FROM auth_sso_mode WHERE id = 1`); err != nil {
		return err
	}
	if mode != store.SSOModeActive {
		return store.ErrSSOModeUnavailable
	}
	if err := store.LockSSOProviderBinding(ctx, tx, binding); err != nil {
		return err
	}
	if err := s.validateSSOBindingScopeInTransaction(ctx, tx, binding); err != nil {
		return err
	}
	if err := s.checkTenantDeletionFenceInTransaction(ctx, tx, binding.OrgID); err != nil {
		return err
	}
	if err := validateSSOBindingRuleTargetsInTransaction(ctx, tx, binding); err != nil {
		return err
	}
	if err := store.ConsumeSSOAttempt(ctx, tx, attempt, now); err != nil {
		return err
	}
	if !s.predecessorMatches(attempt, current) {
		return ErrSSODenied
	}
	if err := store.ValidateSSOPredecessorSessionInTransaction(ctx, tx, attempt, now); err != nil {
		return err
	}
	if attempt.Intent == store.SSOAttemptConnect {
		return s.commitSSOConnect(ctx, tx, binding, attempt, assertion, current, now, operation, result)
	}
	return s.commitSSOSignIn(ctx, tx, binding, attempt, assertion, tokenHash, userAgent, ip, now, verifiedAt, operation, token, result)
}

func hasNormalizedEmailCollisionInTransaction(ctx context.Context, tx *sqlx.Tx, email string) (bool, error) {
	rows, err := tx.QueryxContext(ctx, `SELECT email FROM users`)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var storedEmail string
		if err := rows.Scan(&storedEmail); err != nil {
			return false, err
		}
		if normalizeEmail(storedEmail) == email {
			return true, nil
		}
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	return false, nil
}

func (s *Service) commitSSOConnect(
	ctx context.Context, tx *sqlx.Tx, binding store.SSOProviderBinding, attempt store.SSOAttempt,
	assertion SSOV2Assertion, current authn.Identity, now time.Time, operation string, result *SSOV2FinishResult,
) error {
	user, err := s.lockSSOConnectTarget(ctx, tx, binding, attempt, assertion, current)
	if err != nil {
		return err
	}
	retired, err := store.SSOSubjectRetiredInTransaction(ctx, tx, binding.ID, assertion.Issuer, assertion.Subject)
	if err != nil {
		return err
	}
	if retired {
		return ErrSSODenied
	}
	sequence := attempt.StartSequence
	if sequence <= 0 {
		sequence, err = store.AllocateSSOSequenceInTransaction(ctx, tx)
		if err != nil {
			return err
		}
	}
	link := &store.SSOLink{
		BindingID: binding.ID, Issuer: assertion.Issuer, Subject: assertion.Subject, UserID: user.ID,
		MappedOrgAdmin:       false,
		CredentialProvenance: store.CredentialProvenanceLocalPassword, CreatedAt: now,
		LastSequence: sequence,
	}
	if err := store.InsertSSOLinkInTransaction(ctx, tx, link); err != nil {
		return err
	}
	if err := store.ExpireOtherSSOAttemptsInTransaction(ctx, tx, attempt.BrowserSHA256, attempt.ID); err != nil {
		return err
	}
	if err := store.UpdateSessionGenerationInTransaction(ctx, tx, attempt.PredecessorSessionID,
		attempt.PredecessorUserID, attempt.BrowserSHA256, attempt.BrowserGeneration); err != nil {
		return err
	}
	if err := store.InsertSSOAuditEventInTransaction(ctx, tx, &store.SSOAuditEvent{
		OperationID: operation, ActorUserID: user.ID, Kind: "connect", BindingID: binding.ID,
		UserID: user.ID, Outcome: "success", CreatedAt: now, BindingRevision: binding.Revision,
		Sequence: sequence, TenantID: binding.OrgID,
	}); err != nil {
		return err
	}
	*result = SSOV2FinishResult{User: user, Connected: true}
	return nil
}

func (s *Service) lockSSOConnectTarget(
	ctx context.Context, tx *sqlx.Tx, binding store.SSOProviderBinding, attempt store.SSOAttempt,
	assertion SSOV2Assertion, current authn.Identity,
) (*usermodels.User, error) {
	user, err := userstore.LockUserInAuthTransaction(ctx, tx, current.UserID)
	if err != nil || user.Status != usermodels.StatusActive || user.Role != usermodels.RoleMember || user.IsOperator ||
		!ssoUserInBindingScope(user, binding) || normalizeEmail(user.Email) != normalizeEmail(assertion.Email) {
		return nil, ErrSSODenied
	}
	identity, err := store.GetLocalIdentityInTransaction(ctx, tx, user.ID)
	if err != nil || identity.UpdatedAt.UTC().Format(time.RFC3339Nano) != attempt.CredentialRevision ||
		current.CredentialProvenance != store.CredentialProvenanceLocalPassword {
		return nil, ErrSSODenied
	}
	linked, err := store.HasAnySSOLinkInTransaction(ctx, tx, user.ID)
	if err != nil {
		return nil, err
	}
	if linked {
		return nil, ErrSSODenied
	}
	if _, err := store.LookupSSOLinkBySubjectInTransaction(ctx, tx, binding.ID, assertion.Issuer, assertion.Subject); !errors.Is(err, store.ErrNotFound) {
		if err != nil {
			return nil, err
		}
		return nil, ErrSSODenied
	}
	return user, nil
}

func (s *Service) ssoBinding(ctx context.Context, id string) (store.SSOProviderBinding, error) {
	binding, err := s.store.GetSSOProviderBinding(ctx, id)
	if err != nil || !binding.Enabled || binding.Suspended || binding.ID != id || binding.Revision <= 0 || binding.ClientSecretRef == "" {
		if err != nil {
			return store.SSOProviderBinding{}, err
		}
		return store.SSOProviderBinding{}, ErrSSODenied
	}
	return binding, nil
}

func (s *Service) validateSSOBindingScope(ctx context.Context, binding store.SSOProviderBinding) error {
	if err := validateSSOBindingAdmissionPolicy(binding); err != nil {
		return err
	}
	switch binding.ScopeKind {
	case ssoScopeInstance:
		if s.tenancyEnabled() || binding.OrgID != "" {
			return ErrSSODenied
		}
	case ssoScopeOrganization:
		if !s.tenancyEnabled() || binding.OrgID == "" || s.ssoTenantGuard == nil {
			return ErrSSODenied
		}
		active, err := s.orgStatusForSSO(ctx, binding.OrgID)
		if err != nil {
			return err
		}
		if !active {
			return ErrSSODenied
		}
		deleting, err := s.tenantDeletionInProgress(ctx, binding.OrgID)
		if err != nil || deleting {
			return ErrSSODenied
		}
	default:
		return ErrSSODenied
	}
	return nil
}

func (s *Service) validateSSOBindingScopeInTransaction(ctx context.Context, tx *sqlx.Tx, binding store.SSOProviderBinding) error {
	if err := validateSSOBindingAdmissionPolicy(binding); err != nil {
		return err
	}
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
		if err != nil {
			return err
		}
		if !active {
			return org.ErrOrgNotFound
		}
		return nil
	default:
		return ErrSSODenied
	}
}

func validateSSOBindingAdmissionPolicy(binding store.SSOProviderBinding) error {
	if !validSSOBindingAdmissionShape(binding) {
		return ErrSSODenied
	}
	seenGroups := make(map[string]struct{}, len(binding.RoleRules))
	seenIDs := make(map[string]struct{}, len(binding.RoleRules))
	for _, rule := range binding.RoleRules {
		if !validSSORoleRule(binding, rule) {
			return ErrSSODenied
		}
		if isSSOUnitGrantRole(rule.Role) {
			if _, exists := seenIDs[rule.ID]; exists {
				return ErrSSODenied
			}
			seenIDs[rule.ID] = struct{}{}
			continue
		}
		if _, exists := seenGroups[rule.Group]; exists {
			return ErrSSODenied
		}
		seenGroups[rule.Group] = struct{}{}
	}
	return nil
}

func validSSOBindingAdmissionShape(binding store.SSOProviderBinding) bool {
	return validCanonicalSSOOrigin(binding.CanonicalOrigin) &&
		len(binding.AdmissionDomains)+len(binding.AdmissionGroups) > 0 &&
		(len(binding.AdmissionDomains) > 0 || !adminRuleMatchesAdmissionGroup(binding.AdmissionGroups, binding.RoleRules)) &&
		len(binding.AdmissionDomains) <= 256 && len(binding.AdmissionGroups) <= 256 && len(binding.RoleRules) <= 256 &&
		binding.DefaultRole == usermodels.RoleMember && !binding.TrustUnverifiedEmail && !binding.SyncRole &&
		validSSOOpaque(binding.GroupClaim, 256)
}

func validSSORoleRule(binding store.SSOProviderBinding, rule store.SSORoleRule) bool {
	if !validSSOOpaque(rule.Group, 256) {
		return false
	}
	switch rule.Role {
	case string(usermodels.RoleMember), string(usermodels.RoleAdmin):
		if rule.UnitID != "" {
			return false
		}
		return rule.Role != string(usermodels.RoleAdmin) || binding.ScopeKind == ssoScopeOrganization
	case string(authz.WorkspaceRoleViewer), string(authz.WorkspaceRoleCollaborator), string(authz.WorkspaceRoleMaintainer):
		return validSSOUnitRuleID(rule) && rule.UnitID != ""
	default:
		return false
	}
}

func validSSOUnitRuleID(rule store.SSORoleRule) bool {
	return validSSOOpaque(rule.ID, 128) && !strings.ContainsAny(rule.ID, "\r\n")
}

func (s *Service) orgStatusForSSO(ctx context.Context, orgID string) (bool, error) {
	if s.orgStatus == nil {
		return false, ErrSSODenied
	}
	return s.orgStatus(ctx, orgID)
}

func (s *Service) ssoConnectIdentityAllowed(identity authn.Identity) bool {
	return identity.UserID != "" && identity.SessionID != "" && identity.TokenID == "" && !identity.Synthetic &&
		!identity.Instance && identity.Role == authn.RoleMember &&
		identity.CredentialProvenance == store.CredentialProvenanceLocalPassword
}

func (s *Service) predecessorMatches(attempt store.SSOAttempt, current authn.Identity) bool {
	if attempt.Intent == store.SSOAttemptConnect {
		return s.ssoConnectIdentityAllowed(current) && current.SessionID == attempt.PredecessorSessionID &&
			current.UserID == attempt.PredecessorUserID
	}
	if attempt.PredecessorSessionID == "" {
		return current.UserID == "" || current.Synthetic
	}
	return current.SessionID == attempt.PredecessorSessionID && current.UserID == attempt.PredecessorUserID && !current.Synthetic
}

func ssoUserInBindingScope(user *usermodels.User, binding store.SSOProviderBinding) bool {
	if user == nil || user.Status != usermodels.StatusActive {
		return false
	}
	if binding.ScopeKind == ssoScopeOrganization {
		return user.OrgID == binding.OrgID
	}
	return binding.ScopeKind == ssoScopeInstance
}

func admittedSSOAssertion(binding store.SSOProviderBinding, assertion SSOV2Assertion) bool {
	if !assertion.EmailVerified || !validSSOOpaque(assertion.Subject, 4096) || !validSSOEmail(assertion.Email) {
		return false
	}
	email := normalizeEmail(assertion.Email)
	domain := email[strings.LastIndexByte(email, '@')+1:]
	domainAllowed := len(binding.AdmissionDomains) == 0
	for _, allowed := range binding.AdmissionDomains {
		if strings.EqualFold(strings.TrimSpace(allowed), domain) {
			domainAllowed = true
			break
		}
	}
	groupAllowed := len(binding.AdmissionGroups) == 0
	for _, group := range assertion.Groups {
		for _, allowed := range binding.AdmissionGroups {
			if group == allowed {
				groupAllowed = true
				break
			}
		}
		if groupAllowed {
			break
		}
	}
	return domainAllowed && groupAllowed
}

func mappedSSOAdmin(binding store.SSOProviderBinding, groups []string) bool {
	if binding.ScopeKind != ssoScopeOrganization {
		return false
	}
	for _, rule := range binding.RoleRules {
		if rule.Role != string(usermodels.RoleAdmin) {
			continue
		}
		for _, group := range groups {
			if group == rule.Group {
				return true
			}
		}
	}
	return false
}

func validSSOEmail(email string) bool {
	email = normalizeEmail(email)
	if email == "" || strings.ContainsAny(email, " \t\r\n<>") {
		return false
	}
	address, err := mail.ParseAddress(email)
	return err == nil && address.Address == email && address.Name == "" && strings.Count(email, "@") == 1
}

func validSSOOpaque(value string, max int) bool {
	return value != "" && len(value) <= max && strings.TrimSpace(value) == value && !strings.ContainsRune(value, 0)
}

func validCanonicalSSOOrigin(origin string) bool {
	if strings.TrimSpace(origin) == "" {
		return false
	}
	normalized, err := httpmw.NormalizePreviewOrigin(origin)
	return err == nil && normalized == origin
}

func ssoRedirectURI(origin, bindingID string) string {
	return strings.TrimRight(origin, "/") + "/api/v1/sso/" + url.PathEscape(bindingID) + "/callback"
}

func ssov2SnapshotMatches(snapshot SSOV2BindingSnapshot, binding store.SSOProviderBinding, redirectURI string) bool {
	return snapshot.PluginID == binding.PluginID && snapshot.PackageDigest == binding.PackageDigest &&
		snapshot.ConfigSHA256 == binding.ConfigSHA256 && snapshot.ApprovedDigest == binding.ApprovedDigest &&
		snapshot.RuntimeGeneration > 0 && snapshot.BindingID == binding.ID && snapshot.Revision == binding.Revision &&
		snapshot.Issuer == binding.Issuer && snapshot.Endpoint == binding.AuthorizationEndpoint &&
		snapshot.ClientID == binding.ClientID && snapshot.RedirectURI == redirectURI && snapshot.GroupClaim == binding.GroupClaim
}

func validateSSOBindingRuleTargetsInTransaction(
	ctx context.Context, tx *sqlx.Tx, binding store.SSOProviderBinding,
) error {
	expected := map[string]string{}
	for _, rule := range binding.RoleRules {
		if !isSSOUnitGrantRole(rule.Role) {
			continue
		}
		if rule.ID == "" || rule.UnitID == "" {
			return ErrSSODenied
		}
		expected[rule.ID] = rule.UnitID
	}
	if err := orgunit.ValidateBindingRuleTargetsInTransaction(ctx, tx, binding.ID,
		binding.ScopeKind, binding.OrgID, binding.Revision, expected); err != nil {
		return ErrSSODenied
	}
	return nil
}
