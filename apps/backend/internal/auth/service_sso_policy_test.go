package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/user/models"
)

const policyFixtureRevision = "fixture-source-revision"

type ssoPolicyTestAuthority struct {
	svc   *Service
	mu    sync.Mutex
	start map[string]string
	enter chan SSOAdapterRequest
	leave chan struct{}
}

func (a *ssoPolicyTestAuthority) Select(ctx context.Context, plugin, provider string) (SSOAdapterPins, error) {
	return a.svc.SelectApprovedSSOAdapter(ctx, plugin, provider, policyFixtureRevision)
}

func (a *ssoPolicyTestAuthority) Dispatch(ctx context.Context, in SSOAdapterRequest) (SSOAdapterResult, error) {
	if !in.Callback {
		a.mu.Lock()
		a.start[in.State] = in.Binding
		a.mu.Unlock()
		q := url.Values{"state": {in.State}, "redirect_uri": {in.RedirectURI}, "response_type": {"code"}}
		return SSOAdapterResult{Location: in.Pins.Endpoint + "?" + q.Encode()}, nil
	}
	a.mu.Lock()
	binding := a.start[in.State]
	delete(a.start, in.State)
	a.mu.Unlock()
	if a.enter != nil {
		select {
		case a.enter <- in:
		case <-ctx.Done():
			return SSOAdapterResult{}, ctx.Err()
		}
		select {
		case <-a.leave:
		case <-ctx.Done():
			return SSOAdapterResult{}, ctx.Err()
		}
	}
	raw, err := json.Marshal(SSOAssertion{
		Version: 2, AuthProvider: in.ProviderID, Issuer: in.Pins.Issuer, Binding: binding,
		Subject: "account", Email: in.PluginID + "-" + in.ProviderID + "@example.test", EmailVerified: true,
		Groups: []string{"Operators", "collaborators"},
	})
	return SSOAdapterResult{Assertion: raw}, err
}

func (a *ssoPolicyTestAuthority) PrepareAccount(ctx context.Context, req SSOAdapterRequest, assertion SSOAssertion) (SSOAccountCommit, error) {
	return a.svc.PrepareApprovedSSOSignIn(ctx, req, assertion, nil)
}

func TestSSOApprovedPins(t *testing.T) {
	t.Run("EndpointRepinFencesReservedCallback", testSSOPolicyRepinFencesReserved)
	t.Run("StartAndCallbackUseApprovedPair", testSSOPolicyUsesReplacement)
}

func newPolicyTestFlow(t *testing.T) (*store.Store, *BrowserDelivery, *ssoPolicyTestAuthority) {
	t.Helper()
	f := newServiceFixture(t, true)
	setupEnabled(t, f)
	delivery, err := NewBrowserDelivery(f.svc, make([]byte, 32), "https://policy.example.test")
	require.NoError(t, err)
	a := &ssoPolicyTestAuthority{svc: f.svc, start: make(map[string]string)}
	return f.svc.store, delivery, a
}

func policyTestRow(t *testing.T, st *store.Store, plugin, provider string) store.SSOProviderPolicy {
	t.Helper()
	policy, err := st.SaveSSOProviderPolicy(t.Context(), store.SSOProviderPolicy{
		SSOProviderKey:  store.SSOProviderKey{PluginID: plugin, ProviderID: provider},
		SSOProviderPins: store.SSOProviderPins{Issuer: "https://issuer.example.test", Endpoint: "https://issuer.example.test/old"},
		Enabled:         true, DefaultRole: models.RoleGuest, AdapterRevision: policyFixtureRevision,
		Admission: store.SSOAdmissionRules{AllowedDomains: []string{"example.test"}, RoleRules: []store.SSORoleRule{
			{Group: "operators", Role: models.RoleAdmin}, {Group: "collaborators", Role: models.RoleMember},
		}},
	})
	require.NoError(t, err)
	return policy
}

func policyTestCallback(t *testing.T, flow *SSOFlow, browser *BrowserDelivery, policy store.SSOProviderPolicy, seed string) (*http.Request, string, string) {
	t.Helper()
	const origin = "https://policy.example.test"
	secret := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat(seed, 32)))
	binding, err := browser.BeginBinding(httptest.NewRequest(http.MethodPost, origin, nil), secret)
	require.NoError(t, err)
	start := httptest.NewRequest(http.MethodGet, origin, nil).WithContext(t.Context())
	start.AddCookie(binding)
	_, err = browser.AdmitReadback(start, secret)
	require.NoError(t, err)
	start.Header.Set("x-kandev-login-issuer", "https://wrong.example.test")
	first := flow.Start(start, policy.PluginID, policy.ProviderID, "192.0.2.1")
	require.Empty(t, first.Outcome)
	location, err := url.Parse(first.Location)
	require.NoError(t, err)
	callback := httptest.NewRequest(http.MethodGet, origin+"?"+location.RawQuery, nil).WithContext(t.Context())
	callback.AddCookie(binding)
	callback.Header.Set("x-kandev-login-authorization-endpoint", "https://wrong.example.test")
	return callback, secret, first.Location
}

func testSSOPolicyRepinFencesReserved(t *testing.T) {
	st, browser, adapter := newPolicyTestFlow(t)
	adapter.enter, adapter.leave = make(chan SSOAdapterRequest, 3), make(chan struct{})
	rows := []store.SSOProviderPolicy{
		policyTestRow(t, st, "fixture-a", "oidc"), policyTestRow(t, st, "fixture-a", "other"), policyTestRow(t, st, "fixture-b", "oidc"),
	}
	flow := NewSSOFlow(browser, adapter)
	results := make([]chan SSOResponse, len(rows))
	requests := make([]*http.Request, len(rows))
	secrets := make([]string, len(rows))
	for i, row := range rows {
		requests[i], secrets[i], _ = policyTestCallback(t, flow, browser, row, string(rune('a'+i)))
		results[i] = make(chan SSOResponse, 1)
		go func() { results[i] <- flow.Callback(requests[i], row.PluginID, row.ProviderID) }()
		awaitPolicyDispatch(t, adapter, results[i])
	}
	replacement := rows[0].SSOProviderPins
	replacement.Endpoint = "https://issuer.example.test/replacement"
	_, err := st.RepinSSOProvider(t.Context(), rows[0].SSOProviderKey, rows[0].Revision, replacement, true)
	close(adapter.leave)
	require.NoError(t, err)
	outcome := <-results[0]
	require.Equal(t, SSOExpired, outcome.Outcome)
	require.Nil(t, outcome.Cookie)
	_, err = st.LookupSSOIdentity(t.Context(), rows[0].PluginID, rows[0].ProviderID, "account")
	require.ErrorIs(t, err, store.ErrNotFound)
	for i := 1; i < len(rows); i++ {
		outcome := <-results[i]
		require.Empty(t, outcome.Outcome)
		require.NotNil(t, outcome.Cookie)
		requests[i].AddCookie(outcome.Cookie)
		verified, err := browser.AdmitReadback(requests[i], secrets[i])
		require.NoError(t, err)
		require.Equal(t, models.RoleMember, string(verified.Identity.Role))
	}
}

func testSSOPolicyUsesReplacement(t *testing.T) {
	st, browser, adapter := newPolicyTestFlow(t)
	row := policyTestRow(t, st, "fixture", "oidc")
	flow := NewSSOFlow(browser, adapter)
	old, _, _ := policyTestCallback(t, flow, browser, row, "a")
	replacement := row.SSOProviderPins
	replacement.Endpoint = "https://issuer.example.test/replacement"
	updated, err := st.RepinSSOProvider(t.Context(), row.SSOProviderKey, row.Revision, replacement, true)
	require.NoError(t, err)
	require.Equal(t, SSOExpired, flow.Callback(old, row.PluginID, row.ProviderID).Outcome)
	callback, _, location := policyTestCallback(t, flow, browser, updated, "b")
	require.True(t, strings.HasPrefix(location, replacement.Endpoint+"?"))
	adapter.enter, adapter.leave = make(chan SSOAdapterRequest, 1), make(chan struct{})
	result := make(chan SSOResponse, 1)
	go func() { result <- flow.Callback(callback, row.PluginID, row.ProviderID) }()
	dispatched := awaitPolicyDispatch(t, adapter, result)
	close(adapter.leave)
	require.Equal(t, replacement.Endpoint, dispatched.Pins.Endpoint)
	require.Equal(t, replacement.Issuer, dispatched.Pins.Issuer)
	require.NotNil(t, (<-result).Cookie)
}

func awaitPolicyDispatch(t *testing.T, adapter *ssoPolicyTestAuthority, result <-chan SSOResponse) SSOAdapterRequest {
	t.Helper()
	select {
	case dispatched := <-adapter.enter:
		return dispatched
	case rejected := <-result:
		t.Fatalf("callback finished before dispatch: %s", rejected.Outcome)
		return SSOAdapterRequest{}
	}
}
