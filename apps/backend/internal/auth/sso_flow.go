package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/url"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/store"
)

type SSOOutcome string

const (
	SSOExpired          SSOOutcome = "expired"
	SSONotAllowed       SSOOutcome = "not_allowed"
	SSOEmailUnverified  SSOOutcome = "email_unverified"
	SSOUnavailable      SSOOutcome = "unavailable"
	SSOFailed           SSOOutcome = "failed"
	SSOIsolatedRecovery SSOOutcome = "isolated_recovery"
	SSOSessionLost      SSOOutcome = "session_lost"
)

func (o SSOOutcome) Error() string { return string(o) }

type SSOAdapterPins struct {
	Issuer          string
	Endpoint        string
	AdapterRevision string
	Fence           uint64
	Enabled         bool
	SetupEnabled    bool
}

type SSOAdapterRequest struct {
	PluginID, ProviderID string
	Binding, State       string
	RedirectURI, Query   string
	Pins                 SSOAdapterPins
	Callback             bool
	Setup                bool
}

type SSOAdapterResult struct {
	Location  string
	Assertion []byte
	Failure   SSOOutcome
}

type SSOAccountCommit struct {
	UserID string
	Apply  func(context.Context, *sqlx.Tx) error
}

// SSOAdapterAuthority supplies selected declarations and pins, performs RPC
// out of transaction, and rechecks authorization when applying account writes.
type SSOAdapterAuthority interface {
	Select(ctx context.Context, pluginID, providerID string) (SSOAdapterPins, error)
	Dispatch(ctx context.Context, in SSOAdapterRequest) (SSOAdapterResult, error)
	PrepareAccount(ctx context.Context, in SSOAdapterRequest, assertion SSOAssertion) (SSOAccountCommit, error)
}

type ssoCompletionAuthority interface {
	HoldSSOCompletion(context.Context, SSOAdapterRequest) (release func(), err error)
}

type SSOResponse struct {
	Outcome                SSOOutcome
	Location               string
	Cookie                 *http.Cookie
	PersistenceUnavailable bool
}

type SSOFlow struct {
	attempts *ssoAttempts
	browser  *BrowserDelivery
	adapters SSOAdapterAuthority
}

func NewSSOFlow(browser *BrowserDelivery, adapters SSOAdapterAuthority) *SSOFlow {
	return &SSOFlow{browser: browser, adapters: adapters, attempts: newSSOAttempts()}
}

// Start accepts only an already-classified canonical GET.
func (f *SSOFlow) Start(r *http.Request, plugin, provider, clientIP string) SSOResponse {
	return f.start(r, plugin, provider, clientIP, ssoLogin)
}

// StartLink accepts a same-origin browser POST and never provisions an account.
func (f *SSOFlow) StartLink(r *http.Request, plugin, provider, clientIP string) SSOResponse {
	return f.start(r, plugin, provider, clientIP, ssoLink)
}

func (f *SSOFlow) start(r *http.Request, plugin, provider, clientIP string, intent ssoIntent) SSOResponse {
	intent, err := f.browser.service.ssoStartIntent(r.Context(), intent)
	if err != nil {
		return navigationSSOFailure(err)
	}
	admission, err := f.browser.AdmitNavigation(r)
	if err != nil {
		return navigationSSOFailure(err)
	}
	pins, err := f.adapters.Select(r.Context(), plugin, provider)
	if err != nil {
		return SSOResponse{Outcome: ssoOutcomeFromError(err)}
	}
	if !pins.allows(intent == ssoSetup) || pins.Issuer == "" || pins.Endpoint == "" {
		return SSOResponse{Outcome: SSONotAllowed}
	}
	if intent == ssoLink {
		if !f.browser.isBoundSession(admission) {
			return SSOResponse{Outcome: SSOSessionLost}
		}
		if err := f.browser.service.validateSSOLinkTarget(r.Context(), plugin, provider, admission.Identity.OrgID); err != nil {
			return SSOResponse{Outcome: ssoOutcomeFromError(err)}
		}
	}
	entry, err := f.attempts.start(ssoAttemptInput{
		browser: sha256.Sum256([]byte(admission.owner)), provider: plugin + "/" + provider,
		clientIP: clientIP, fence: pins.Fence, intent: intent, predecessor: admission,
	})
	if err != nil {
		return SSOResponse{Outcome: ssoOutcomeFromError(err)}
	}
	input := f.dispatchInput(plugin, provider, pins, entry)
	result, err := f.adapters.Dispatch(r.Context(), input)
	if outcome := ssoDispatchFailure(result, err); outcome != "" {
		f.attempts.discard(entry)
		return SSOResponse{Outcome: outcome}
	}
	if len(result.Assertion) != 0 || ValidateSSOAuthorizeURL(result.Location, pins.Endpoint, input.State, input.RedirectURI) != nil {
		f.attempts.discard(entry)
		return SSOResponse{Outcome: SSOFailed}
	}
	return SSOResponse{Location: result.Location}
}

func (pins SSOAdapterPins) allows(setup bool) bool {
	if setup {
		return pins.SetupEnabled
	}
	return pins.Enabled
}

// Callback reserves once before dispatch and completes under the browser
// lock using the exact start snapshot, never a new credential admission.
func (f *SSOFlow) Callback(r *http.Request, plugin, provider string) SSOResponse {
	ctx := r.Context()
	mode, err := f.browser.service.ssoMode(ctx)
	if err != nil {
		return navigationSSOFailure(err)
	}
	if mode == ModeDisabled {
		return SSOResponse{Outcome: SSOExpired}
	}
	state := ssoCallbackState(r.URL.RawQuery)
	if state == "" {
		return SSOResponse{Outcome: SSOExpired}
	}
	admission, err := f.browser.AdmitNavigation(r)
	if err != nil {
		return navigationSSOFailure(err)
	}
	pins, err := f.adapters.Select(ctx, plugin, provider)
	if err != nil {
		return SSOResponse{Outcome: ssoOutcomeFromError(err)}
	}
	entry, err := f.attempts.reserve(sha256.Sum256([]byte(admission.owner)), plugin+"/"+provider, pins.Fence, state)
	if err != nil {
		return SSOResponse{Outcome: SSOExpired}
	}
	defer f.attempts.discard(entry)
	setup := entry.input.intent == ssoSetup && mode == ModeSetup
	if (mode == ModeSetup && !setup) || !pins.allows(setup) {
		return f.attemptFailure(r, entry, SSONotAllowed)
	}
	input := f.dispatchInput(plugin, provider, pins, entry)
	input.Callback, input.Query = true, r.URL.RawQuery
	input.Setup = setup
	result, err := f.adapters.Dispatch(ctx, input)
	if outcome := ssoDispatchFailure(result, err); outcome != "" {
		return f.attemptFailure(r, entry, outcome)
	}
	assertion, err := DecodeSSOAssertion(result.Assertion, provider, entry.binding, pins.Issuer)
	if err != nil || result.Location != "" {
		return f.attemptFailure(r, entry, SSOFailed)
	}
	return f.complete(r, input, entry, assertion)
}

func ssoCallbackState(rawQuery string) string {
	query, err := url.ParseQuery(rawQuery)
	if err != nil || len(query["state"]) != 1 {
		return ""
	}
	return query["state"][0]
}

func (f *SSOFlow) complete(r *http.Request, in SSOAdapterRequest, entry *ssoAttempt, assertion SSOAssertion) SSOResponse {
	if authority, ok := f.adapters.(ssoCompletionAuthority); ok {
		release, err := authority.HoldSSOCompletion(r.Context(), in)
		if err != nil {
			return f.attemptFailure(r, entry, ssoOutcomeFromError(err))
		}
		defer release()
	}
	if entry.input.intent == ssoLink {
		return f.completeLink(r, in, entry, assertion)
	}
	account, err := f.adapters.PrepareAccount(r.Context(), in, assertion)
	if err != nil {
		return SSOResponse{Outcome: ssoOutcomeFromError(err)}
	}
	if account.Apply == nil || account.UserID == "" {
		return SSOResponse{Outcome: SSOFailed}
	}
	var cookie *http.Cookie
	err = f.attempts.commit(entry, func(atStart ssoAttemptInput) error {
		mode := f.browser.service.Mode()
		if (in.Setup && (atStart.intent != ssoSetup || mode != ModeSetup)) ||
			(!in.Setup && mode != ModeEnabled) {
			return SSOExpired
		}
		var err error
		cookie, err = f.browser.Commit(r, atStart.predecessor, account.UserID, r.UserAgent(), atStart.clientIP, account.Apply)
		return err
	})
	if err != nil {
		return SSOResponse{Outcome: ssoOutcomeFromError(err)}
	}
	if in.Setup {
		f.browser.service.finishSetup(normalizeEmail(assertion.Email))
	}
	return SSOResponse{Location: "/", Cookie: cookie}
}

func (f *SSOFlow) dispatchInput(plugin, provider string, pins SSOAdapterPins, entry *ssoAttempt) SSOAdapterRequest {
	return SSOAdapterRequest{
		PluginID: plugin, ProviderID: provider, Pins: pins, State: entry.state, Binding: entry.binding,
		RedirectURI: f.browser.proof.origin + "/api/v1/auth/sso/callback/" + plugin + "/" + provider,
	}
}

func ssoDispatchFailure(result SSOAdapterResult, err error) SSOOutcome {
	if err != nil {
		if errors.Is(err, SSOExpired) || errors.Is(err, SSOUnavailable) {
			return ssoOutcomeFromError(err)
		}
		return SSOFailed
	}
	if result.Failure == "" {
		return ""
	}
	if result.Location == "" && len(result.Assertion) == 0 && (result.Failure == SSOExpired || result.Failure == SSOUnavailable) {
		return result.Failure
	}
	return SSOFailed
}

func navigationSSOFailure(err error) SSOResponse {
	if errors.Is(err, ErrCredentialLookupUnavailable) {
		return SSOResponse{PersistenceUnavailable: true}
	}
	return SSOResponse{Outcome: ssoOutcomeFromError(err)}
}

func ssoOutcomeFromError(err error) SSOOutcome {
	var outcome SSOOutcome
	if errors.As(err, &outcome) {
		return outcome
	}
	switch {
	case errors.Is(err, store.ErrBrowserSlotLimit):
		return SSOIsolatedRecovery
	case errors.Is(err, ErrSSOAttemptExpired), errors.Is(err, store.ErrBrowserPredecessorChanged),
		errors.Is(err, ErrBrowserBindingProof), errors.Is(err, ErrBrowserCredentialMissing), errors.Is(err, store.ErrBrowserLeaseRequired):
		return SSOExpired
	default:
		return SSOUnavailable
	}
}
