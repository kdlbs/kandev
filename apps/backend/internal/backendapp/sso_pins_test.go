package backendapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth"
	authhttpapi "github.com/kandev/kandev/internal/auth/httpapi"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/user/models"
)

const policyFixtureRevision = "fixture-source-revision"

type ssoPolicyTestAuthority struct {
	svc   *auth.Service
	mu    sync.Mutex
	start map[string]string
	enter chan auth.SSOAdapterRequest
	leave chan struct{}
}

func (a *ssoPolicyTestAuthority) Select(ctx context.Context, plugin, provider string) (auth.SSOAdapterPins, error) {
	return a.svc.SelectApprovedSSOAdapter(ctx, plugin, provider, policyFixtureRevision)
}

func (a *ssoPolicyTestAuthority) Dispatch(ctx context.Context, in auth.SSOAdapterRequest) (auth.SSOAdapterResult, error) {
	if !in.Callback {
		a.mu.Lock()
		a.start[in.State] = in.Binding
		a.mu.Unlock()
		q := url.Values{"state": {in.State}, "redirect_uri": {in.RedirectURI}, "response_type": {"code"}}
		return auth.SSOAdapterResult{Location: in.Pins.Endpoint + "?" + q.Encode()}, nil
	}
	a.mu.Lock()
	binding := a.start[in.State]
	delete(a.start, in.State)
	a.mu.Unlock()
	if a.enter != nil {
		select {
		case a.enter <- in:
		case <-ctx.Done():
			return auth.SSOAdapterResult{}, ctx.Err()
		}
		select {
		case <-a.leave:
		case <-ctx.Done():
			return auth.SSOAdapterResult{}, ctx.Err()
		}
	}
	raw, err := json.Marshal(auth.SSOAssertion{
		Version: 2, AuthProvider: in.ProviderID, Issuer: in.Pins.Issuer, Binding: binding,
		Subject: "account", Email: in.PluginID + "-" + in.ProviderID + "@example.test", EmailVerified: true,
		Groups: []string{"Operators", "collaborators"},
	})
	return auth.SSOAdapterResult{Assertion: raw}, err
}

func (a *ssoPolicyTestAuthority) PrepareAccount(ctx context.Context, req auth.SSOAdapterRequest, assertion auth.SSOAssertion) (auth.SSOAccountCommit, error) {
	return a.svc.PrepareApprovedSSOSignIn(ctx, req, assertion, nil)
}

func TestSSOApprovedPins(t *testing.T) {
	t.Run("OrdinarySaveRejectsPinChanges", testSSOPolicyRejectsOrdinaryChange)
	t.Run("EndpointRepinReplacesPair", testSSOPolicyRepinAPI)
	t.Run("EndpointRepinFencesReservedCallback", testSSOPolicyRepinFencesReserved)
	t.Run("StartAndCallbackUseApprovedPair", testSSOPolicyUsesReplacement)
}

func newPolicyTestFlow(t *testing.T) (*store.Store, *auth.BrowserDelivery, *ssoPolicyTestAuthority) {
	t.Helper()
	f := newSSOCredentialFixture(t, "")
	delivery, err := auth.NewBrowserDelivery(f.svc, make([]byte, 32), "https://policy.example.test")
	require.NoError(t, err)
	a := &ssoPolicyTestAuthority{svc: f.svc, start: make(map[string]string)}
	return f.store, delivery, a
}

const ssoApprovalTestPath = "/api/v1/auth/sso/providers/fixture/oidc"

func newSSOPolicyAPI(t *testing.T) (ssoCredentialFixture, store.SSOProviderPolicy) {
	t.Helper()
	f := newSSOCredentialFixture(t, "")
	catalog := func() []authhttpapi.SSODeclaration {
		return []authhttpapi.SSODeclaration{{
			SSOProviderKey: store.SSOProviderKey{PluginID: "fixture", ProviderID: "oidc"},
			Label:          "Fixture OIDC", Revision: policyFixtureRevision,
		}}
	}
	authhttpapi.RegisterSSOApprovalRoutes(f.router, f.svc, catalog, testSSOOrigin, nil)
	body := map[string]any{
		"issuer": "https://issuer.example.test", "authorization_endpoint": "https://issuer.example.test/old",
		"display_name": "Company sign-in", "enabled": true,
	}
	rec := ssoPolicyAPIRequest(t, f, http.MethodPut, ssoApprovalTestPath, body)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), testSSOOrigin+"/api/v1/auth/sso/callback/fixture/oidc")
	row, err := f.store.GetSSOProviderPolicy(t.Context(), store.SSOProviderKey{PluginID: "fixture", ProviderID: "oidc"})
	require.NoError(t, err)
	return f, row
}

func ssoPolicyAPIRequest(t *testing.T, f ssoCredentialFixture, method, path string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	require.NoError(t, err)
	r := httptest.NewRequest(method, testSSOOrigin+path, bytes.NewReader(data))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: f.svc.CookieNameForRequest(r), Value: f.token})
	return serveSSOBrowserTest(f.router, r)
}

func testSSOPolicyRejectsOrdinaryChange(t *testing.T) {
	f, row := newSSOPolicyAPI(t)
	assertPolicyUnchanged := func() {
		t.Helper()
		existing, err := f.store.GetSSOProviderPolicy(t.Context(), row.SSOProviderKey)
		require.NoError(t, err)
		require.Equal(t, row, existing)
	}
	for _, pins := range []store.SSOProviderPins{
		{Issuer: row.Issuer, Endpoint: "https://issuer.example.test/new"},
		{Issuer: "https://new-issuer.example.test", Endpoint: row.Endpoint},
		{Issuer: "", Endpoint: row.Endpoint},
		{Issuer: row.Issuer},
	} {
		rec := ssoPolicyAPIRequest(t, f, http.MethodPut, ssoApprovalTestPath, map[string]any{
			"revision": row.Revision, "issuer": pins.Issuer, "authorization_endpoint": pins.Endpoint, "enabled": row.Enabled,
		})
		require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
		assertPolicyUnchanged()
	}
}

func testSSOPolicyRepinAPI(t *testing.T) {
	f, row := newSSOPolicyAPI(t)
	keys := []store.SSOProviderKey{row.SSOProviderKey, {PluginID: row.PluginID, ProviderID: "other"}, {PluginID: "other", ProviderID: row.ProviderID}}
	for _, key := range keys {
		link := &store.SSOIdentity{UserID: key.PluginID + "/" + key.ProviderID, PluginID: key.PluginID, ProviderID: key.ProviderID,
			Subject: "bound-subject", Issuer: row.Issuer, CreatedAt: time.Now().UTC()}
		require.NoError(t, link.Insert(t.Context(), f.conn))
	}
	v1 := &store.LoginIdentity{UserID: "legacy", Provider: "fixture/oidc", Subject: "bound-subject"}
	require.NoError(t, f.store.CreateIdentity(t.Context(), v1))
	const next = "https://issuer.example.test/replacement"
	for _, values := range []struct {
		confirm bool
		version int64
		want    int
	}{{false, row.Revision, http.StatusConflict}, {true, row.Revision + 1, http.StatusConflict}, {true, row.Revision, http.StatusOK}} {
		rec := ssoPolicyAPIRequest(t, f, http.MethodPost, ssoApprovalTestPath+"/repin", map[string]any{
			"revision": values.version, "issuer": row.Issuer, "authorization_endpoint": next, "confirm_link_removal": values.confirm,
		})
		require.Equal(t, values.want, rec.Code, rec.Body.String())
		current, err := f.store.GetSSOProviderPolicy(t.Context(), row.SSOProviderKey)
		require.NoError(t, err)
		_, linkErr := f.store.LookupSSOIdentity(t.Context(), row.PluginID, row.ProviderID, "bound-subject")
		if values.want != http.StatusOK {
			require.Equal(t, row, current)
			require.NoError(t, linkErr)
			continue
		}
		require.Equal(t, next, current.Endpoint)
		require.Equal(t, row.Issuer, current.Issuer)
		require.Equal(t, row.Fence+1, current.Fence)
		require.Equal(t, row.Revision+1, current.Revision)
		require.ErrorIs(t, linkErr, store.ErrNotFound)
	}
	for _, neighbor := range keys[1:] {
		_, err := f.store.LookupSSOIdentity(t.Context(), neighbor.PluginID, neighbor.ProviderID, "bound-subject")
		require.NoError(t, err)
	}
	legacy, err := f.store.GetIdentityByProviderSubject(t.Context(), v1.Provider, v1.Subject)
	require.NoError(t, err)
	require.Equal(t, v1.ID, legacy.ID)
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

func policyTestCallback(t *testing.T, flow *auth.SSOFlow, browser *auth.BrowserDelivery, policy store.SSOProviderPolicy, seed string) (*http.Request, string, string) {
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
	adapter.enter, adapter.leave = make(chan auth.SSOAdapterRequest, 3), make(chan struct{})
	rows := []store.SSOProviderPolicy{
		policyTestRow(t, st, "fixture-a", "oidc"), policyTestRow(t, st, "fixture-a", "other"), policyTestRow(t, st, "fixture-b", "oidc"),
	}
	flow := auth.NewSSOFlow(browser, adapter)
	results := make([]chan auth.SSOResponse, len(rows))
	requests := make([]*http.Request, len(rows))
	secrets := make([]string, len(rows))
	for i, row := range rows {
		requests[i], secrets[i], _ = policyTestCallback(t, flow, browser, row, string(rune('a'+i)))
		results[i] = make(chan auth.SSOResponse, 1)
		go func() { results[i] <- flow.Callback(requests[i], row.PluginID, row.ProviderID) }()
		awaitPolicyDispatch(t, adapter, results[i])
	}
	replacement := rows[0].SSOProviderPins
	replacement.Endpoint = "https://issuer.example.test/replacement"
	_, err := st.RepinSSOProvider(t.Context(), rows[0].SSOProviderKey, rows[0].Revision, replacement, true)
	close(adapter.leave)
	require.NoError(t, err)
	outcome := <-results[0]
	require.Equal(t, auth.SSOExpired, outcome.Outcome)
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
	flow := auth.NewSSOFlow(browser, adapter)
	old, _, _ := policyTestCallback(t, flow, browser, row, "a")
	replacement := row.SSOProviderPins
	replacement.Endpoint = "https://issuer.example.test/replacement"
	updated, err := st.RepinSSOProvider(t.Context(), row.SSOProviderKey, row.Revision, replacement, true)
	require.NoError(t, err)
	require.Equal(t, auth.SSOExpired, flow.Callback(old, row.PluginID, row.ProviderID).Outcome)
	callback, _, location := policyTestCallback(t, flow, browser, updated, "b")
	require.True(t, strings.HasPrefix(location, replacement.Endpoint+"?"))
	adapter.enter, adapter.leave = make(chan auth.SSOAdapterRequest, 1), make(chan struct{})
	result := make(chan auth.SSOResponse, 1)
	go func() { result <- flow.Callback(callback, row.PluginID, row.ProviderID) }()
	dispatched := awaitPolicyDispatch(t, adapter, result)
	close(adapter.leave)
	require.Equal(t, replacement.Endpoint, dispatched.Pins.Endpoint)
	require.Equal(t, replacement.Issuer, dispatched.Pins.Issuer)
	require.NotNil(t, (<-result).Cookie)
}

func awaitPolicyDispatch(t *testing.T, adapter *ssoPolicyTestAuthority, result <-chan auth.SSOResponse) auth.SSOAdapterRequest {
	t.Helper()
	select {
	case dispatched := <-adapter.enter:
		return dispatched
	case rejected := <-result:
		t.Fatalf("callback finished before dispatch: %s", rejected.Outcome)
		return auth.SSOAdapterRequest{}
	}
}
