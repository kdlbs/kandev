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
)

func (o SSOOutcome) Error() string { return string(o) }

type SSOAdapterPins struct {
	Issuer          string
	Endpoint        string
	AdapterRevision string
	Fence           uint64
	Enabled         bool
}

type SSOAdapterRequest struct {
	PluginID, ProviderID string
	Binding, State       string
	RedirectURI, Query   string
	Pins                 SSOAdapterPins
	Callback             bool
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

type SSOResponse struct {
	Outcome  SSOOutcome
	Location string
	Cookie   *http.Cookie
}

type SSOFlow struct {
	attempts *ssoAttempts
	browser  *BrowserDelivery
	adapters SSOAdapterAuthority
}

func NewSSOFlow(browser *BrowserDelivery, adapters SSOAdapterAuthority) *SSOFlow {
	return &SSOFlow{browser: browser, adapters: adapters, attempts: newSSOAttempts()}
}

// Start accepts only an already-classified canonical GET. Setup and link
// need their own explicit intents; neither can be admitted as a login.
func (f *SSOFlow) Start(r *http.Request, plugin, provider, clientIP string) SSOResponse {
	if f.browser.service.Mode() != ModeEnabled {
		return SSOResponse{Outcome: SSONotAllowed}
	}
	pins, err := f.adapters.Select(r.Context(), plugin, provider)
	if err != nil {
		return SSOResponse{Outcome: ssoOutcomeFromError(err)}
	}
	if !pins.Enabled || pins.Issuer == "" || pins.Endpoint == "" {
		return SSOResponse{Outcome: SSONotAllowed}
	}
	admission, err := f.browser.AdmitNavigation(r)
	if err != nil {
		return SSOResponse{Outcome: ssoOutcomeFromError(err)}
	}
	entry, err := f.attempts.start(ssoAttemptInput{
		browser: sha256.Sum256([]byte(admission.owner)), provider: plugin + "/" + provider,
		clientIP: clientIP, fence: pins.Fence, intent: ssoLogin, predecessor: admission,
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

// Callback reserves once before dispatch and completes under the browser
// lock using the exact start snapshot, never a new credential admission.
func (f *SSOFlow) Callback(r *http.Request, plugin, provider string) SSOResponse {
	ctx := r.Context()
	if f.browser.service.Mode() != ModeEnabled {
		return SSOResponse{Outcome: SSOExpired}
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(query["state"]) != 1 || query["state"][0] == "" {
		return SSOResponse{Outcome: SSOExpired}
	}
	admission, err := f.browser.AdmitNavigation(r)
	if err != nil {
		return SSOResponse{Outcome: ssoOutcomeFromError(err)}
	}
	pins, err := f.adapters.Select(ctx, plugin, provider)
	if err != nil {
		return SSOResponse{Outcome: ssoOutcomeFromError(err)}
	}
	entry, err := f.attempts.reserve(sha256.Sum256([]byte(admission.owner)), plugin+"/"+provider, pins.Fence, query["state"][0])
	if err != nil {
		return SSOResponse{Outcome: SSOExpired}
	}
	defer f.attempts.discard(entry)
	if !pins.Enabled {
		return SSOResponse{Outcome: SSONotAllowed}
	}
	input := f.dispatchInput(plugin, provider, pins, entry)
	input.Callback, input.Query = true, r.URL.RawQuery
	result, err := f.adapters.Dispatch(ctx, input)
	if outcome := ssoDispatchFailure(result, err); outcome != "" {
		return SSOResponse{Outcome: outcome}
	}
	assertion, err := DecodeSSOAssertion(result.Assertion, provider, entry.binding, pins.Issuer)
	if err != nil || result.Location != "" {
		return SSOResponse{Outcome: SSOFailed}
	}
	return f.complete(r, input, entry, assertion)
}

func (f *SSOFlow) complete(r *http.Request, in SSOAdapterRequest, entry *ssoAttempt, assertion SSOAssertion) SSOResponse {
	account, err := f.adapters.PrepareAccount(r.Context(), in, assertion)
	if err != nil {
		return SSOResponse{Outcome: ssoOutcomeFromError(err)}
	}
	if account.Apply == nil || account.UserID == "" {
		return SSOResponse{Outcome: SSOFailed}
	}
	var cookie *http.Cookie
	err = f.attempts.commit(entry, func(atStart ssoAttemptInput) error {
		if atStart.intent != ssoLogin || f.browser.service.Mode() != ModeEnabled {
			return SSOExpired
		}
		var err error
		cookie, err = f.browser.Commit(r, atStart.predecessor, account.UserID, r.UserAgent(), atStart.clientIP, account.Apply)
		return err
	})
	if err != nil {
		return SSOResponse{Outcome: ssoOutcomeFromError(err)}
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

func ssoOutcomeFromError(err error) SSOOutcome {
	var outcome SSOOutcome
	if errors.As(err, &outcome) {
		return outcome
	}
	switch {
	case errors.Is(err, store.ErrBrowserSlotLimit):
		return SSOIsolatedRecovery
	case errors.Is(err, ErrSSOAttemptExpired), errors.Is(err, store.ErrBrowserPredecessorChanged),
		errors.Is(err, ErrBrowserBindingProof), errors.Is(err, ErrBrowserCredentialMissing):
		return SSOExpired
	default:
		return SSOUnavailable
	}
}
