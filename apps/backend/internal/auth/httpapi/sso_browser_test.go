package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/kandev/kandev/internal/auth"
	authhttpmw "github.com/kandev/kandev/internal/auth/httpmw"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	userstore "github.com/kandev/kandev/internal/user/store"
)

type browserSSOAdapter struct {
	states     []string
	assertions map[string]auth.SSOV2Assertion
}

func (a *browserSSOAdapter) Resolve(_ context.Context, binding authstore.SSOProviderBinding, redirect string) (auth.SSOV2BindingSnapshot, error) {
	return auth.SSOV2BindingSnapshot{
		PluginID: binding.PluginID, PackageDigest: binding.PackageDigest,
		ConfigSHA256: binding.ConfigSHA256, ApprovedDigest: binding.ApprovedDigest,
		RuntimeGeneration: 1, BindingID: binding.ID, Revision: binding.Revision,
		Issuer: binding.Issuer, Endpoint: binding.AuthorizationEndpoint,
		ClientID: binding.ClientID, RedirectURI: redirect, GroupClaim: binding.GroupClaim,
	}, nil
}

func (a *browserSSOAdapter) Start(_ context.Context, _ auth.SSOV2BindingSnapshot, _, state, _ string) (string, error) {
	a.states = append(a.states, state)
	return "https://idp.example/authorize", nil
}

func (a *browserSSOAdapter) Finish(_ context.Context, _ auth.SSOV2BindingSnapshot, _, _, _, code string) (auth.SSOV2Assertion, error) {
	assertion, ok := a.assertions[code]
	if !ok {
		return auth.SSOV2Assertion{}, fmt.Errorf("unexpected provider code")
	}
	return assertion, nil
}

func (*browserSSOAdapter) Pin(context.Context, auth.SSOV2BindingSnapshot) (func(), error) {
	return func() {}, nil
}

func TestSSOBrowserRoutesPreserveAttemptAndCookieOwnership(t *testing.T) {
	router, db, adapter := newSSOBrowserFixture(t, browserAssertions())
	setupOn(t, &apiClient{t: t, router: router}, "kandev.example")
	server := newSSOBrowserTLSServer(t, router, nil)
	client := newSSOBrowserClient(server)

	badStart := browserRequest(t, client, server.URL, http.MethodGet, ssoStartPath(), nil, map[string]string{
		"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "document",
		"Referer": "https://evil.example/",
	})
	if badStart.Code != http.StatusForbidden || len(badStart.Result().Cookies()) != 0 || len(adapter.states) != 0 {
		t.Fatalf("cross-site start = %d, cookies=%v starts=%d; want denial without side effects", badStart.Code, badStart.Result().Cookies(), len(adapter.states))
	}

	started := browserRequest(t, client, server.URL, http.MethodGet, ssoStartPath(), nil, sameOriginNavigationHeaders())
	if started.Code != http.StatusFound || started.Header().Get("Location") != "https://idp.example/authorize" {
		t.Fatalf("same-origin start = %d location=%q, want provider redirect", started.Code, started.Header().Get("Location"))
	}
	assertSSOResponseHeaders(t, started)
	browser := cookieNamed(t, started, "kandev_sso_browser")
	assertSSOCookieFlags(t, browser)
	assertNoSessionCookie(t, started)
	state := adapter.states[0]

	wrongOrigin := browserRequest(t, client, server.URL, http.MethodGet, callbackPath("https://attacker.example", state, "first"), []*http.Cookie{browser}, nil)
	if wrongOrigin.Code != http.StatusBadRequest {
		t.Fatalf("wrong-origin callback = %d, want 400", wrongOrigin.Code)
	}
	assertNoSessionCookie(t, wrongOrigin)
	duplicate := browserRequest(t, client, server.URL, http.MethodGet, duplicateCallbackPath(state), []*http.Cookie{browser}, nil)
	if duplicate.Code != http.StatusBadRequest {
		t.Fatalf("ambiguous callback query = %d, want 400", duplicate.Code)
	}
	assertNoSessionCookie(t, duplicate)
	assertSSOAttemptStatus(t, db, state, "pending")

	completed := browserRequest(t, client, server.URL, http.MethodGet, callbackPath("https://kandev.example", state, "first"), []*http.Cookie{browser}, nil)
	if completed.Code != http.StatusSeeOther || completed.Header().Get("Location") != "/" {
		t.Fatalf("valid callback = %d location=%q, want 303 to fixed home", completed.Code, completed.Header().Get("Location"))
	}
	assertSSOResponseHeaders(t, completed)
	session := cookieNamed(t, completed, "kandev_session_g1")
	assertSSOCookieFlags(t, session)
	assertSSOAttemptStatus(t, db, state, "consumed")
}

func TestActiveModeLoginAndLogoutRetireBaseAndSupersededGenerationCookies(t *testing.T) {
	router, db, adapter := newSSOBrowserFixture(t, browserAssertions())
	api := &apiClient{t: t, router: router}
	// Setup runs before active-mode logins and issues the base session cookie
	// (generation 0), mirroring a browser carrying a pre-active session cookie.
	setupRes := api.do(http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"email": "admin@x.dev", "password": "password123", "display_name": "Admin",
	})
	if setupRes.Code != http.StatusOK {
		t.Fatalf("setup = %d body=%s", setupRes.Code, setupRes.Body.String())
	}
	baseCookie := cookieNamed(t, setupRes, "kandev_session")
	if baseCookie.Value == "" {
		t.Fatal("setup did not issue base session cookie")
	}

	server := newSSOBrowserTLSServer(t, router, nil)
	client := newSSOBrowserClient(server)

	// Active-mode local login with the pre-existing base cookie must revoke and
	// clear the base cookie while issuing generation 1.
	loginReq1 := newSSOBrowserRequest(t, server.URL, http.MethodPost, "https://kandev.example/api/v1/auth/login",
		[]*http.Cookie{baseCookie}, map[string]string{"Content-Type": "application/json"})
	loginReq1.Body = io.NopCloser(strings.NewReader(`{"email":"admin@x.dev","password":"password123"}`))
	loginResp1, err := client.Do(loginReq1)
	if err != nil {
		t.Fatalf("first active login: %v", err)
	}
	loginRec1 := responseRecorder(t, loginResp1)
	_ = loginResp1.Body.Close()
	if loginRec1.Code != http.StatusOK {
		t.Fatalf("first active login = %d body=%s", loginRec1.Code, loginRec1.Body.String())
	}
	browserCookie := cookieNamed(t, loginRec1, "kandev_sso_browser")
	gen1Cookie := cookieNamed(t, loginRec1, "kandev_session_g1")
	clearedBase := cookieNamed(t, loginRec1, "kandev_session")
	if clearedBase.MaxAge >= 0 || clearedBase.Value != "" {
		t.Fatalf("base cookie not cleared on active login: %+v", clearedBase)
	}

	// Second active-mode login carrying g1 must clear superseded g1 and issue g2.
	loginReq2 := newSSOBrowserRequest(t, server.URL, http.MethodPost, "https://kandev.example/api/v1/auth/login",
		[]*http.Cookie{browserCookie, gen1Cookie}, map[string]string{"Content-Type": "application/json"})
	loginReq2.Body = io.NopCloser(strings.NewReader(`{"email":"admin@x.dev","password":"password123"}`))
	loginResp2, err := client.Do(loginReq2)
	if err != nil {
		t.Fatalf("second active login: %v", err)
	}
	loginRec2 := responseRecorder(t, loginResp2)
	_ = loginResp2.Body.Close()
	if loginRec2.Code != http.StatusOK {
		t.Fatalf("second active login = %d body=%s", loginRec2.Code, loginRec2.Body.String())
	}
	gen2Cookie := cookieNamed(t, loginRec2, "kandev_session_g2")
	clearedGen1 := cookieNamed(t, loginRec2, "kandev_session_g1")
	if clearedGen1.MaxAge >= 0 || clearedGen1.Value != "" {
		t.Fatalf("superseded generation cookie not cleared on relogin: %+v", clearedGen1)
	}

	// Logout carrying g2 + stale base cookie must clear g2, base, and browser
	// cookies, and retrying /me with the old base cookie must not re-authenticate.
	logoutRec := browserRequest(t, client, server.URL, http.MethodPost, "https://kandev.example/api/v1/auth/logout",
		[]*http.Cookie{browserCookie, gen2Cookie, baseCookie}, nil)
	if logoutRec.Code != http.StatusNoContent {
		t.Fatalf("logout = %d body=%s", logoutRec.Code, logoutRec.Body.String())
	}
	for _, name := range []string{"kandev_session", "kandev_session_g2", "kandev_sso_browser"} {
		cleared := cookieNamed(t, logoutRec, name)
		if cleared.MaxAge >= 0 || cleared.Value != "" {
			t.Fatalf("cookie %s not cleared on logout: %+v", name, cleared)
		}
	}
	meAfterLogout := browserRequest(t, client, server.URL, http.MethodGet, "https://kandev.example/api/v1/auth/me",
		[]*http.Cookie{baseCookie}, nil)
	var state struct {
		Authenticated bool `json:"authenticated"`
	}
	if err := json.Unmarshal(meAfterLogout.Body.Bytes(), &state); err != nil {
		t.Fatalf("decode /me: %v", err)
	}
	if state.Authenticated {
		t.Fatal("stale base session cookie re-authenticated after active-mode logout")
	}

	// Logout when authenticated without a browser session ID (for example via
	// PAT, leaving identity.SessionID == "") while an SSO attempt is in flight
	// must still advance the browser generation so the stale callback fails.
	reloginReq := newSSOBrowserRequest(t, server.URL, http.MethodPost, "https://kandev.example/api/v1/auth/login",
		nil, map[string]string{"Content-Type": "application/json"})
	reloginReq.Body = io.NopCloser(strings.NewReader(`{"email":"admin@x.dev","password":"password123"}`))
	reloginResp, err := client.Do(reloginReq)
	if err != nil {
		t.Fatalf("relogin for PAT mint: %v", err)
	}
	reloginRec := responseRecorder(t, reloginResp)
	_ = reloginResp.Body.Close()
	patBrowser := cookieNamed(t, reloginRec, "kandev_sso_browser")
	patSession := cookieNamed(t, reloginRec, "kandev_session_g1")
	mintReq := newSSOBrowserRequest(t, server.URL, http.MethodPost, "https://kandev.example/api/v1/auth/tokens",
		[]*http.Cookie{patBrowser, patSession}, map[string]string{"Content-Type": "application/json"})
	mintReq.Body = io.NopCloser(strings.NewReader(`{"name":"logout-test"}`))
	mintResp, err := client.Do(mintReq)
	if err != nil {
		t.Fatalf("mint PAT: %v", err)
	}
	mintRec := responseRecorder(t, mintResp)
	_ = mintResp.Body.Close()
	if mintRec.Code != http.StatusCreated {
		t.Fatalf("mint PAT = %d body=%s", mintRec.Code, mintRec.Body.String())
	}
	var minted struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(mintRec.Body.Bytes(), &minted); err != nil || minted.Token == "" {
		t.Fatalf("decode PAT: %v body=%s", err, mintRec.Body.String())
	}
	anonStart := browserRequest(t, client, server.URL, http.MethodGet, ssoStartPath(), nil, sameOriginNavigationHeaders())
	if anonStart.Code != http.StatusFound {
		t.Fatalf("anonymous SSO start = %d", anonStart.Code)
	}
	anonBrowser := cookieNamed(t, anonStart, "kandev_sso_browser")
	anonState := adapter.states[len(adapter.states)-1]
	patLogout := browserRequest(t, client, server.URL, http.MethodPost, "https://kandev.example/api/v1/auth/logout",
		[]*http.Cookie{anonBrowser}, map[string]string{"Authorization": "Bearer " + minted.Token})
	if patLogout.Code != http.StatusNoContent {
		t.Fatalf("PAT logout without session ID = %d", patLogout.Code)
	}
	assertBrowserGeneration(t, db, anonBrowser, 1)
	staleCallback := browserRequest(t, client, server.URL, http.MethodGet, callbackPath("https://kandev.example", anonState, "first"),
		[]*http.Cookie{anonBrowser}, nil)
	if staleCallback.Code != http.StatusBadRequest {
		t.Fatalf("callback after sessionless logout = %d, want 400", staleCallback.Code)
	}
	assertNoSessionCookie(t, staleCallback)
}

func TestSSOBrowserCallbackDeliveryUsesNewestGeneration(t *testing.T) {
	router, db, adapter := newSSOBrowserFixture(t, browserAssertions())
	setupOn(t, &apiClient{t: t, router: router}, "kandev.example")
	entered, release := make(chan struct{}), make(chan struct{})
	server := newSSOBrowserTLSServer(t, router, &responseGate{state: "first", entered: entered, release: release})
	client := newSSOBrowserClient(server)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create browser cookie jar: %v", err)
	}
	client.Jar = jar
	firstStart := browserRequest(t, client, server.URL, http.MethodGet, ssoStartPath(), nil, sameOriginNavigationHeaders())
	browser := cookieNamed(t, firstStart, "kandev_sso_browser")
	firstState := adapter.states[0]

	var releaseOnce sync.Once
	resume := func() { releaseOnce.Do(func() { close(release) }) }
	defer resume()
	firstRequest := newSSOBrowserRequest(t, server.URL, http.MethodGet,
		callbackPath("https://kandev.example", firstState, "first"), nil, nil)
	type callbackResult struct {
		response *http.Response
		err      error
	}
	firstResult := make(chan callbackResult, 1)
	go func() {
		response, err := client.Do(firstRequest)
		firstResult <- callbackResult{response: response, err: err}
	}()
	select {
	case <-entered:
	case result := <-firstResult:
		if result.response != nil {
			_ = result.response.Body.Close()
		}
		t.Fatalf("first callback request returned before the delivery barrier: %v", result.err)
	case <-time.After(5 * time.Second):
		t.Fatal("first callback did not reach response delivery after commit")
	}
	assertBrowserGeneration(t, db, browser, 1)

	secondStart := browserRequest(t, client, server.URL, http.MethodGet, ssoStartPath(), nil, sameOriginNavigationHeaders())
	if secondStart.Code != http.StatusFound {
		t.Fatalf("second start = %d, want 302", secondStart.Code)
	}
	secondState := adapter.states[1]
	second := browserRequest(t, client, server.URL, http.MethodGet, callbackPath("https://kandev.example", secondState, "second"), nil, nil)
	if second.Code != http.StatusSeeOther {
		t.Fatalf("second callback = %d body=%s, want 303", second.Code, second.Body.String())
	}
	secondSession := cookieNamed(t, second, "kandev_session_g2")
	assertBrowserGeneration(t, db, browser, 2)
	resume()
	first := <-firstResult
	if first.err != nil {
		t.Fatalf("first callback request: %v", first.err)
	}
	lateFirst := first.response
	defer func() { _ = lateFirst.Body.Close() }()
	firstResponse := responseRecorder(t, lateFirst)
	firstSession := cookieNamed(t, firstResponse, "kandev_session_g1")

	me := browserRequest(t, client, server.URL, http.MethodGet, "https://kandev.example/api/v1/auth/me", nil, nil)
	if me.Code != http.StatusOK {
		t.Fatalf("auth/me after reordered callback responses = %d body=%s, want 200", me.Code, me.Body.String())
	}
	var body struct {
		User struct {
			Email string `json:"email"`
		} `json:"user"`
	}
	if err := json.Unmarshal(me.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode current browser identity: %v", err)
	}
	if body.User.Email != "second@example.com" {
		t.Fatalf("late first response replaced the newer identity: got %q", body.User.Email)
	}
	jarNames := map[string]bool{}
	browserOrigin, err := url.Parse("https://kandev.example")
	if err != nil {
		t.Fatalf("parse browser origin: %v", err)
	}
	for _, cookie := range jar.Cookies(browserOrigin) {
		jarNames[cookie.Name] = true
	}
	for _, name := range []string{browser.Name, firstSession.Name, secondSession.Name} {
		if !jarNames[name] {
			t.Errorf("browser cookie jar lost %q after out-of-order callback responses", name)
		}
	}
}

func newSSOBrowserFixture(t *testing.T, assertions map[string]auth.SSOV2Assertion) (*gin.Engine, *sqlx.DB, *browserSSOAdapter) {
	t.Helper()
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open auth database: %v", err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	users, cleanup, err := userstore.Provide(conn, conn)
	if err != nil {
		t.Fatalf("create user store: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })
	store, err := authstore.NewWithLatestSSOSchema(conn, conn)
	if err != nil {
		t.Fatalf("create auth store: %v", err)
	}
	seedSSOControlBinding(t, conn)
	if _, err := conn.Exec(`UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
		t.Fatalf("seed active SSO fixture: %v", err)
	}
	cfg := &config.Config{}
	cfg.Features.Auth = true
	cfg.Auth.SessionTTLHours = 720
	svc, err := auth.NewService(context.Background(), auth.Deps{Cfg: cfg, Store: store, Users: users})
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	adapter := &browserSSOAdapter{assertions: assertions}
	svc.SetSSOV2Adapter(adapter)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	if err := router.SetTrustedProxies(nil); err != nil {
		t.Fatalf("clear trusted proxy defaults: %v", err)
	}
	router.Use(authhttpmw.Middleware(svc))
	RegisterRoutes(router, svc, nil, nil)
	return router, conn, adapter
}

func browserAssertions() map[string]auth.SSOV2Assertion {
	return map[string]auth.SSOV2Assertion{
		"first":  {Issuer: "https://idp.example", Subject: "first-subject", Email: "first@example.com", EmailVerified: true},
		"second": {Issuer: "https://idp.example", Subject: "second-subject", Email: "second@example.com", EmailVerified: true},
	}
}

func newSSOBrowserTLSServer(t *testing.T, handler http.Handler, gate *responseGate) *httptest.Server {
	t.Helper()
	if gate != nil {
		handler = &responseGateHandler{next: handler, gate: gate}
	}
	server := httptest.NewUnstartedServer(handler)
	server.StartTLS()
	t.Cleanup(server.Close)
	return server
}

func newSSOBrowserClient(server *httptest.Server) *http.Client {
	client := server.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return client
}

func browserRequest(t *testing.T, client *http.Client, serverURL, method, target string, cookies []*http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	request := newSSOBrowserRequest(t, serverURL, method, target, cookies, headers)
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("SSO request %s %s: %v", method, target, err)
	}
	defer func() { _ = response.Body.Close() }()
	return responseRecorder(t, response)
}

func newSSOBrowserRequest(t *testing.T, serverURL, method, target string, cookies []*http.Cookie, headers map[string]string) *http.Request {
	t.Helper()
	targetURL, err := url.Parse(target)
	if err != nil || targetURL.Host == "" {
		t.Fatalf("parse SSO target %q: %v", target, err)
	}
	request, err := http.NewRequest(method, serverURL+targetURL.RequestURI(), nil)
	if err != nil {
		t.Fatalf("build SSO request %s: %v", target, err)
	}
	request.Host = targetURL.Host
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	return request
}

func responseRecorder(t *testing.T, response *http.Response) *httptest.ResponseRecorder {
	t.Helper()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read SSO response: %v", err)
	}
	recorder := httptest.NewRecorder()
	recorder.Code = response.StatusCode
	for name, values := range response.Header {
		recorder.Header()[name] = append([]string(nil), values...)
	}
	recorder.Body.Write(body)
	return recorder
}

func sameOriginNavigationHeaders() map[string]string {
	return map[string]string{
		"Sec-Fetch-Site": "same-origin", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "document",
		"Referer": "https://kandev.example/",
	}
}

func ssoStartPath() string { return "https://kandev.example/api/v1/sso/binding-1/start" }

func callbackPath(origin, state, code string) string {
	return origin + "/api/v1/sso/binding-1/callback?state=" + url.QueryEscape(state) + "&code=" + url.QueryEscape(code)
}

func duplicateCallbackPath(state string) string {
	return "https://kandev.example/api/v1/sso/binding-1/callback?state=" + url.QueryEscape(state) +
		"&state=" + url.QueryEscape(state) + "&code=first"
}

func cookieNamed(t *testing.T, response *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	t.Fatalf("response did not set cookie %q: %v", name, response.Result().Cookies())
	return nil
}

func assertSSOCookieFlags(t *testing.T, cookie *http.Cookie) {
	t.Helper()
	if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" {
		t.Fatalf("SSO cookie flags = %+v, want Secure, HttpOnly, SameSite=Lax, path=/", cookie)
	}
}

func assertSSOResponseHeaders(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	for name, want := range map[string]string{
		"Cache-Control": "no-store", "Pragma": "no-cache", "Referrer-Policy": "no-referrer",
	} {
		if got := response.Header().Get(name); got != want {
			t.Errorf("SSO response %s = %q, want %q", name, got, want)
		}
	}
}

func assertNoSessionCookie(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	for _, cookie := range response.Result().Cookies() {
		if strings.HasPrefix(cookie.Name, "kandev_session") {
			t.Errorf("denied SSO response emitted session cookie %q", cookie.Name)
		}
	}
}

func assertSSOAttemptStatus(t *testing.T, db *sqlx.DB, state, want string) {
	t.Helper()
	var got string
	if err := db.Get(&got, `SELECT status FROM auth_sso_attempts WHERE state_sha256 = ?`, auth.HashToken(state)); err != nil {
		t.Fatalf("read SSO attempt state: %v", err)
	}
	if got != want {
		t.Fatalf("SSO attempt state = %q, want %q", got, want)
	}
}

func assertBrowserGeneration(t *testing.T, db *sqlx.DB, browser *http.Cookie, want int64) {
	t.Helper()
	var got int64
	if err := db.Get(&got, `SELECT generation FROM auth_sso_browser_generations WHERE browser_id = ?`, auth.HashToken(browser.Value)); err != nil {
		t.Fatalf("read SSO browser generation: %v", err)
	}
	if got != want {
		t.Fatalf("persisted browser generation = %d, want %d", got, want)
	}
}

type responseGate struct {
	state   string
	entered chan struct{}
	release <-chan struct{}
}

type responseGateHandler struct {
	next http.Handler
	gate *responseGate
}

func (h *responseGateHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("code") == h.gate.state {
		w = &responseGateWriter{ResponseWriter: w, gate: h.gate}
	}
	h.next.ServeHTTP(w, r)
}

type responseGateWriter struct {
	http.ResponseWriter
	gate *responseGate
	once sync.Once
}

func (w *responseGateWriter) WriteHeader(status int) {
	w.once.Do(func() {
		close(w.gate.entered)
		<-w.gate.release
	})
	w.ResponseWriter.WriteHeader(status)
}

func TestCallbackQueryAcceptsStandardProviderDenialFields(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet,
		"/api/v1/sso/binding-1/callback?state=state-1&error=access_denied"+
			"&error_description=User+cancelled&error_uri=https%3A%2F%2Fidp.example%2Ferrors%2Faccess_denied", nil)
	state, code, denial, ok := ssoCallbackQuery(request)
	if !ok || state != "state-1" || code != "" || denial != "access_denied" {
		t.Fatalf("standard denial query = state=%q code=%q denial=%q ok=%v", state, code, denial, ok)
	}
	invalid := map[string]string{
		"duplicate state":             "state=one&state=two&error=access_denied",
		"duplicate error":             "state=one&error=access_denied&error=access_denied",
		"duplicate error_description": "state=one&error=access_denied&error_description=one&error_description=two",
		"duplicate error_uri":         "state=one&error=access_denied&error_uri=https%3A%2F%2Fa&error_uri=https%3A%2F%2Fb",
		"mixed code and error":        "state=one&code=code-1&error=access_denied",
		"unknown denial field":        "state=one&error=access_denied&prompt=none",
		"code with optional fields":   "state=one&code=code-1&error_description=ignored",
	}
	for name, rawQuery := range invalid {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/sso/binding-1/callback?"+rawQuery, nil)
		if _, _, _, ok := ssoCallbackQuery(req); ok {
			t.Fatalf("%s query was accepted: %s", name, rawQuery)
		}
	}
}

func TestSSOCallbackConsumesProviderDenialWithOptionalFields(t *testing.T) {
	router, db, adapter := newSSOBrowserFixture(t, browserAssertions())
	setupOn(t, &apiClient{t: t, router: router}, "kandev.example")
	server := newSSOBrowserTLSServer(t, router, nil)
	client := newSSOBrowserClient(server)
	started := browserRequest(t, client, server.URL, http.MethodGet, ssoStartPath(), nil, sameOriginNavigationHeaders())
	if started.Code != http.StatusFound {
		t.Fatalf("start = %d, want 302", started.Code)
	}
	browser := cookieNamed(t, started, "kandev_sso_browser")
	state := adapter.states[0]
	query := url.Values{
		"state":             {state},
		"error":             {"access_denied"},
		"error_description": {"User cancelled"},
		"error_uri":         {"https://idp.example/errors/access_denied"},
	}
	denial := browserRequest(t, client, server.URL, http.MethodGet,
		"https://kandev.example/api/v1/sso/binding-1/callback?"+query.Encode(),
		[]*http.Cookie{browser}, map[string]string{"Accept": "text/html", "Sec-Fetch-Mode": "navigate"})
	if denial.Code != http.StatusSeeOther || denial.Header().Get("Location") != "/login?sso=cancelled" {
		t.Fatalf("provider denial callback = %d location=%q body=%s", denial.Code,
			denial.Header().Get("Location"), denial.Body.String())
	}
	assertSSOAttemptStatus(t, db, state, "expired")
}
