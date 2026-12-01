package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/store"
)

func TestSSOFlowFixtureConsumesOnlyCurrentAttempt(t *testing.T) {
	const (
		origin   = "https://kandev.example.test"
		plugin   = "fixture"
		provider = "oidc"
	)
	f := newServiceFixture(t, true)
	u, _, err := f.svc.Setup(t.Context(), "operator@example.test", "operatorPassword123", "Operator", "", "")
	require.NoError(t, err)
	delivery, err := NewBrowserDelivery(f.svc, []byte(strings.Repeat("k", 32)), origin)
	require.NoError(t, err)
	secret := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("b", 32)))
	binding, err := delivery.BeginBinding(httptest.NewRequest(http.MethodPost, origin, nil), secret)
	require.NoError(t, err)
	request := func(path string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, origin+path, nil)
		r.AddCookie(binding)
		return r
	}
	_, err = delivery.AdmitReadback(request("/"), secret)
	require.NoError(t, err)
	adapter := &fixtureSSOAdapter{t: t, service: f.svc, pins: SSOAdapterPins{
		Issuer: "https://idp.example.test", Endpoint: "https://idp.example.test/authorize", Fence: 1, Enabled: true,
	}}
	flow := NewSSOFlow(delivery, adapter)
	start := request("/api/v1/auth/sso/start/fixture/oidc")
	first := flow.Start(start, plugin, provider, "192.0.2.1")
	require.Empty(t, first.Outcome)
	second := flow.Start(start, plugin, provider, "192.0.2.1")
	require.Empty(t, second.Outcome)
	callback := func(location string) *http.Request {
		target, err := url.Parse(location)
		require.NoError(t, err)
		return request("/api/v1/auth/sso/callback/fixture/oidc?state=" + target.Query().Get("state"))
	}
	stale := flow.Callback(callback(first.Location), plugin, provider)
	require.Equal(t, SSOExpired, stale.Outcome)
	require.Zero(t, adapter.callbacks)
	current := callback(second.Location)
	completed := flow.Callback(current, plugin, provider)
	require.Empty(t, completed.Outcome)
	require.NotNil(t, completed.Cookie)
	require.Equal(t, "/", completed.Location)
	require.Equal(t, 1, adapter.callbacks)
	current.AddCookie(completed.Cookie)
	verified, err := delivery.AdmitReadback(current, secret)
	require.NoError(t, err)
	require.NotEqual(t, u.ID, verified.Identity.UserID)
	require.Equal(t, "member", string(verified.Identity.Role))
	link, err := f.svc.store.LookupSSOIdentity(t.Context(), plugin, provider, "fixture-subject")
	require.NoError(t, err)
	require.Equal(t, link.UserID, verified.Identity.UserID)
	stale = flow.Callback(current, plugin, provider)
	require.Equal(t, SSOExpired, stale.Outcome)
	require.Nil(t, stale.Cookie)
	require.Equal(t, 1, adapter.callbacks)
}

func TestSSOFlowFailureDoesNotWriteIdentityOrCredential(t *testing.T) {
	const origin = "https://kandev.example.test"
	f := newServiceFixture(t, true)
	_, _, err := f.svc.Setup(t.Context(), "operator@example.test", "operatorPassword123", "Operator", "", "")
	require.NoError(t, err)
	delivery, err := NewBrowserDelivery(f.svc, []byte(strings.Repeat("k", 32)), origin)
	require.NoError(t, err)
	secret := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("b", 32)))
	binding, err := delivery.BeginBinding(httptest.NewRequest(http.MethodPost, origin, nil), secret)
	require.NoError(t, err)
	request := httptest.NewRequest(http.MethodGet, origin, nil)
	request.AddCookie(binding)
	_, err = delivery.AdmitReadback(request, secret)
	require.NoError(t, err)
	adapter := &fixtureSSOAdapter{t: t, service: f.svc, pins: SSOAdapterPins{
		Issuer: "https://idp.example.test", Endpoint: "https://idp.example.test/authorize", Fence: 1, Enabled: true,
	}}
	flow := NewSSOFlow(delivery, adapter)
	callback := func(attempt SSOResponse) *http.Request {
		t.Helper()
		u, err := url.Parse(attempt.Location)
		require.NoError(t, err)
		r := httptest.NewRequest(http.MethodGet, origin+"?"+u.RawQuery, nil)
		r.AddCookie(binding)
		return r
	}
	stale := callback(flow.Start(request, "fixture", "oidc", "192.0.2.1"))
	adapter.pins.Fence++
	require.Equal(t, SSOExpired, flow.Callback(stale, "fixture", "oidc").Outcome)
	require.Equal(t, SSOExpired, NewSSOFlow(delivery, adapter).Callback(stale, "fixture", "oidc").Outcome)
	require.Zero(t, adapter.callbacks)

	adapter.guardError = errors.New("injected policy persistence outage")
	current := callback(flow.Start(request, "fixture", "oidc", "192.0.2.1"))
	failed := flow.Callback(current, "fixture", "oidc")
	require.Equal(t, SSOUnavailable, failed.Outcome)
	require.Nil(t, failed.Cookie)
	_, err = f.svc.store.LookupSSOIdentity(t.Context(), "fixture", "oidc", "fixture-subject")
	require.ErrorIs(t, err, store.ErrNotFound)
	verified, err := delivery.AdmitReadback(request, secret)
	require.NoError(t, err)
	require.Empty(t, verified.Identity.SessionID)

	adapter.guardError = nil
	current = callback(flow.Start(request, "fixture", "oidc", "192.0.2.1"))
	require.NotNil(t, flow.Callback(current, "fixture", "oidc").Cookie)
}

func TestSSODisabledModeNeverDispatches(t *testing.T) {
	const origin = "https://kandev.example.test"
	f := newServiceFixture(t, false)
	delivery, err := NewBrowserDelivery(f.svc, make([]byte, 32), origin)
	require.NoError(t, err)
	adapter := &fixtureSSOAdapter{t: t, service: f.svc, pins: SSOAdapterPins{
		Issuer: "https://idp.example.test", Endpoint: "https://idp.example.test/authorize", Fence: 1, Enabled: true,
	}}
	flow := NewSSOFlow(delivery, adapter)
	request := httptest.NewRequest(http.MethodGet, origin+"?state=staged", nil)
	start := flow.Start(request, "fixture", "oidc", "192.0.2.1")
	require.Equal(t, SSONotAllowed, start.Outcome)
	require.Nil(t, start.Cookie)
	callback := flow.Callback(request, "fixture", "oidc")
	require.Equal(t, SSOExpired, callback.Outcome)
	require.Nil(t, callback.Cookie)
	require.Empty(t, adapter.bindings)
	require.Zero(t, adapter.callbacks)
}

type fixtureSSOAdapter struct {
	t          *testing.T
	service    *Service
	pins       SSOAdapterPins
	bindings   map[string]string
	callbacks  int
	guardError error
}

func (a *fixtureSSOAdapter) Select(_ context.Context, _, _ string) (SSOAdapterPins, error) {
	return a.pins, nil
}

func (a *fixtureSSOAdapter) Dispatch(_ context.Context, in SSOAdapterRequest) (SSOAdapterResult, error) {
	if !in.Callback {
		if a.bindings == nil {
			a.bindings = make(map[string]string)
		}
		a.bindings[in.State] = in.Binding
		query := url.Values{"state": {in.State}, "redirect_uri": {in.RedirectURI}, "response_type": {"code"}}
		return SSOAdapterResult{Location: in.Pins.Endpoint + "?" + query.Encode()}, nil
	}
	a.callbacks++
	value := a.bindings[in.State]
	delete(a.bindings, in.State)
	raw, err := json.Marshal(SSOAssertion{
		Version: 2, AuthProvider: in.ProviderID, Issuer: in.Pins.Issuer, Subject: "fixture-subject", Binding: value,
		Email: "fixture-member@example.test", EmailVerified: true,
	})
	require.NoError(a.t, err)
	return SSOAdapterResult{Assertion: raw}, nil
}

func (a *fixtureSSOAdapter) PrepareAccount(ctx context.Context, in SSOAdapterRequest, assertion SSOAssertion) (SSOAccountCommit, error) {
	return a.service.PrepareSSOSignIn(ctx, in, assertion, SSOSignInTarget{Guard: func(context.Context, *sqlx.Tx) error {
		if a.pins.Fence != in.Pins.Fence || !a.pins.Enabled {
			return SSOExpired
		}
		return a.guardError
	}})
}
