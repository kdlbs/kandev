package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/stretchr/testify/require"
	"testing"
)

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.6
func TestExistingAppInstallationStartRejectsInvalidSelection(t *testing.T) {
	router, service, store := setupAppRegistrationController(t)
	seedConnectionWorkspaces(t, store, "workspace-1")
	seedStoreAppRegistration(t, store)
	service.appRegistrationRuntimes["registration-store-test"] = &githubAppRuntime{
		appInstallationAuth: NewAppInstallationService(AppInstallationConfig{
			RegistrationID: "registration-store-test", Slug: "kandev-app",
			CallbackURL: "https://kandev.example/api/v1/github/app/registrations/registration-store-test/install/callback",
		}, NewOAuthFlowManager(store), &serviceAppConnectionStore{service: service}, &fakeAppInstallationVerifier{}, &fakeGitHubAppOAuth{}),
	}
	legacy := serveRegistrationJSON(t, router, http.MethodPost, "/api/v1/github/app/install/start",
		`{"workspace_id":"workspace-1","app_registration_id":"registration-store-test"}`)
	if legacy.Code != http.StatusOK {
		t.Fatalf("legacy control = %d: %s", legacy.Code, legacy.Body)
	}
	invalid := serveRegistrationJSON(t, router, http.MethodPost, "/api/v1/github/app/install/start",
		`{"workspace_id":"workspace-1","app_registration_id":"registration-store-test","installation_id":0}`)
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("explicit zero installation = %d, want 400: %s", invalid.Code, invalid.Body)
	}
}

type existingInstallationFixture struct {
	service         *Service
	router          *gin.Engine
	server          *httptest.Server
	secrets         *fakeConnectionSecrets
	mu              sync.Mutex
	requests        []string
	responses       map[string]string
	failPath        string
	exchangeStarted chan struct{}
	releaseExchange chan struct{}
}

func newExistingInstallationFixture(t *testing.T) *existingInstallationFixture {
	t.Helper()
	service, secrets := newWorkspaceConnectionService(t, "alice")
	registration, err := service.store.GetAppRegistration(t.Context(), "registration-test")
	require.NoError(t, err)
	registration.Source = AppRegistrationSourceImported
	require.NoError(t, service.store.UpsertDeploymentAppRegistration(t.Context(), registration))
	f := &existingInstallationFixture{service: service, secrets: secrets, responses: map[string]string{
		"/user":                 `{"id":11,"login":"alice"}`,
		"/user/installations":   `{"total_count":2,"installations":[{"id":41},{"id":77}]}`,
		"/app/installations/77": `{"id":77,"account":{"id":7,"login":"acme","type":"Organization"},"permissions":{"contents":"write"}}`,
	}}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { f.provider(t, w, r) }))
	t.Cleanup(f.server.Close)
	f.rebuild(t)
	return f
}

func (f *existingInstallationFixture) rebuild(t *testing.T) {
	t.Helper()
	previous := f.service
	service := NewService(nil, AuthMethodNone, nil, previous.store, nil, testLogger(t))
	service.SetConnectionSecretStore(f.secrets)
	service.tokenClientFactory = previous.tokenClientFactory
	// Status readback is metadata acceptance; worker token delivery is separate.
	service.resolver = nil
	registration, err := service.store.GetAppRegistration(t.Context(), "registration-test")
	require.NoError(t, err)
	_, keyPEM := testAppPrivateKey(t)
	client, err := NewAppClient(101, keyPEM)
	require.NoError(t, err)
	client.baseURL = f.server.URL
	client.httpClient = f.server.Client()
	runtime, err := service.buildDeploymentAppRuntimeWithClient(ResolvedDeploymentAppConfig{
		Source: DeploymentAppSourceManaged, Registration: registration,
		Config: AppRegistrationRuntimeConfig{AppID: 101, ClientID: "fixture-client", ClientSecret: "fixture-secret", WebhookSecret: "fixture-webhook", Slug: "test-app", PublicBaseURL: "https://kandev.example"},
	}, client)
	require.NoError(t, err)
	oauth := runtime.appInstallationAuth.oauth.(*GitHubOAuthClient)
	oauth.webBaseURL = f.server.URL
	oauth.apiBaseURL = f.server.URL
	oauth.httpClient = f.server.Client()
	runtime.appInstallationAuth.installationAccessRetryDelays = nil
	service.appRegistrationRuntimes[registration.ID] = runtime
	f.service = service
	gin.SetMode(gin.TestMode)
	f.router = gin.New()
	NewController(service, testLogger(t)).RegisterHTTPRoutes(f.router)
}

func (f *existingInstallationFixture) provider(t *testing.T, w http.ResponseWriter, r *http.Request) {
	t.Helper()
	f.mu.Lock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	f.mu.Unlock()
	if r.URL.Path == f.failPath {
		http.Error(w, "fixture provider failure", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/login/oauth/access_token" {
		require.Equal(t, http.MethodPost, r.Method)
		require.NoError(t, r.ParseForm())
		flow, err := f.service.store.GetAuthFlow(r.Context(), stateDigest(r.Form.Get("code")))
		require.NoError(t, err)
		require.NotNil(t, flow)
		require.Equal(t, "fixture-client", r.Form.Get("client_id"))
		require.Equal(t, flow.RedirectURI, r.Form.Get("redirect_uri"))
		require.NotEmpty(t, flow.PKCEVerifier)
		require.Equal(t, flow.PKCEVerifier, r.Form.Get("code_verifier"))
		if f.exchangeStarted != nil {
			close(f.exchangeStarted)
			select {
			case <-f.releaseExchange:
			case <-r.Context().Done():
				return
			}
		}
		_, _ = w.Write([]byte(`{"access_token":"fixture-user-token","expires_in":28800}`))
		return
	}
	body, ok := f.responses[r.URL.Path]
	if !ok {
		t.Errorf("unexpected provider call: %s %s", r.Method, r.URL.Path)
		http.NotFound(w, r)
		return
	}
	require.Equal(t, http.MethodGet, r.Method)
	require.NotEmpty(t, r.Header.Get("Authorization"))
	_, _ = w.Write([]byte(body))
}

func (f *existingInstallationFixture) call(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if !strings.Contains(path, "/callback") {
		request = request.WithContext(authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice", Role: authn.RoleMember}))
	}
	response := httptest.NewRecorder()
	f.router.ServeHTTP(response, request)
	return response
}

func (f *existingInstallationFixture) start(t *testing.T, workspace string) AppInstallationStart {
	t.Helper()
	response := f.call(t, http.MethodPost, "/api/v1/github/app/install/start", fmt.Sprintf(`{"workspace_id":%q,"app_registration_id":"registration-test","installation_id":77}`, workspace))
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var start AppInstallationStart
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &start))
	entry, err := url.Parse(start.URL)
	require.NoError(t, err)
	require.Equal(t, "https://github.com/login/oauth/authorize", entry.Scheme+"://"+entry.Host+entry.Path)
	require.Equal(t, "fixture-client", entry.Query().Get("client_id"))
	require.Equal(t, "https://kandev.example/api/v1/github/app/registrations/registration-test/install/callback", entry.Query().Get("redirect_uri"))
	return start
}

func (f *existingInstallationFixture) callback(t *testing.T, start AppInstallationStart, extra string) *httptest.ResponseRecorder {
	t.Helper()
	path := "/api/v1/github/app/registrations/registration-test/install/callback?state=" + url.QueryEscape(start.State) + "&code=" + url.QueryEscape(start.State) + extra
	response := f.call(t, http.MethodGet, path, "")
	assertPrivateGitHubRedirect(t, response)
	return response
}

func (f *existingInstallationFixture) connection(t *testing.T, workspace string) *WorkspaceConnection {
	t.Helper()
	response := f.call(t, http.MethodGet, "/api/v1/github/connections?workspace_id="+workspace, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var status WorkspaceAuthStatus
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &status))
	if status.Automation == nil {
		return nil
	}
	return status.Automation.WorkspaceConnection
}

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.1, AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.2, AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.4, AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.5
func TestExistingAppInstallationHTTPJourney(t *testing.T) {
	f := newExistingInstallationFixture(t)
	seedConnectionWorkspaces(t, f.service.store, "ws-2")
	for _, workspace := range []string{"ws-1", "ws-2"} {
		require.NoError(t, f.service.store.UpsertWorkspaceSettings(t.Context(), &WorkspaceSettings{WorkspaceID: workspace, TaskGitCredentialsMode: TaskGitCredentialsModeExecutor, RepoScopeMode: RepoScopeModeSelected, RepoScopeOrgs: []string{workspace}}))
		start := f.start(t, workspace)
		require.Nil(t, f.connection(t, workspace))
		if workspace == "ws-1" {
			f.rebuild(t)
		}
		response := f.callback(t, start, "")
		require.Contains(t, response.Header().Get("Location"), "app_connected")
		connection := f.connection(t, workspace)
		require.NotNil(t, connection)
		require.Equal(t, int64(77), *connection.InstallationID)
		require.Equal(t, "registration-test", connection.AppRegistrationID)
		require.Equal(t, ConnectionStatusActive, connection.Status)
		stored, err := f.service.store.GetWorkspaceConnection(t.Context(), workspace)
		require.NoError(t, err)
		require.Equal(t, connection.CredentialGeneration, stored.CredentialGeneration)
		settings, err := f.service.store.GetWorkspaceSettings(t.Context(), workspace)
		require.NoError(t, err)
		require.Equal(t, TaskGitCredentialsModeExecutor, settings.TaskGitCredentialsMode)
		require.Equal(t, []string{workspace}, settings.RepoScopeOrgs)
	}
	second := f.connection(t, "ws-2")
	response := f.call(t, http.MethodDelete, "/api/v1/github/connections/ws-1", "")
	require.Equal(t, http.StatusOK, response.Code)
	require.Nil(t, f.connection(t, "ws-1"))
	require.Equal(t, second, f.connection(t, "ws-2"))
	f.mu.Lock()
	defer f.mu.Unlock()
	require.Equal(t, []string{"POST /login/oauth/access_token", "GET /user", "GET /user/installations", "GET /app/installations/77", "POST /login/oauth/access_token", "GET /user", "GET /user/installations", "GET /app/installations/77"}, f.requests)
}

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.2, AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.3, AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.7
func TestExistingAppInstallationHTTPRejections(t *testing.T) {
	for _, name := range []string{"access-absent", "provider-error", "wrong-app", "malformed-provider", "conflicting-target", "expired", "wrong-registration", "replay", "empty-installation", "provider-denial"} {
		t.Run(name, func(t *testing.T) {
			f := newExistingInstallationFixture(t)
			before, err := f.service.SetWorkspaceConnection(t.Context(), "ws-1", SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Token: "original-token"})
			require.NoError(t, err)
			start := f.start(t, "ws-1")
			extra := ""
			switch name {
			case "access-absent":
				f.responses["/user/installations"] = `{"total_count":1,"installations":[{"id":41}]}`
			case "provider-error":
				f.failPath = "/user/installations"
			case "wrong-app":
				f.failPath = "/app/installations/77"
			case "malformed-provider":
				f.responses["/user/installations"] = `{`
			case "conflicting-target":
				extra = "&installation_id=41"
			case "empty-installation":
				extra = "&installation_id="
			case "expired":
				_, err = f.service.store.db.Exec(f.service.store.db.Rebind(`UPDATE github_auth_flows SET expires_at=? WHERE state_hash=?`), time.Now().Add(-time.Hour), stateDigest(start.State))
				require.NoError(t, err)
			case "wrong-registration":
				runtime := *f.service.appRegistrationRuntimes["registration-test"]
				installation := *runtime.appInstallationAuth
				installation.config.RegistrationID = "other-registration"
				runtime.appInstallationAuth = &installation
				f.service.appRegistrationRuntimes["other-registration"] = &runtime
			case "replay":
				response := f.callback(t, start, "")
				require.Contains(t, response.Header().Get("Location"), "app_connected")
				before = f.connection(t, "ws-1")
			}
			var response *httptest.ResponseRecorder
			switch name {
			case "provider-denial":
				state := start.State
				response = f.call(t, http.MethodGet, "/api/v1/github/app/registrations/registration-test/install/callback?state="+url.QueryEscape(state)+"&error=access_denied", "")
				assertPrivateGitHubRedirect(t, response)
			case "wrong-registration":
				response = f.call(t, http.MethodGet, "/api/v1/github/app/registrations/other-registration/install/callback?state="+url.QueryEscape(start.State)+"&code="+url.QueryEscape(start.State), "")
				assertPrivateGitHubRedirect(t, response)
				require.Empty(t, f.requests)
				flow, err := f.service.store.GetAuthFlow(t.Context(), stateDigest(start.State))
				require.NoError(t, err)
				require.Nil(t, flow.ConsumedAt)
			default:
				response = f.callback(t, start, extra)
			}
			require.NotContains(t, response.Header().Get("Location"), "app_connected")
			after, err := f.service.store.GetWorkspaceConnection(t.Context(), "ws-1")
			require.NoError(t, err)
			require.Equal(t, before.CredentialGeneration, after.CredentialGeneration)
			require.Equal(t, before.Source, after.Source)
			if name != "replay" {
				token, err := f.secrets.Reveal(t.Context(), WorkspacePATSecretKey("ws-1"))
				require.NoError(t, err)
				require.Equal(t, "original-token", token)
			}
		})
	}
}

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.3
func TestExistingAppInstallationStaleAndRevoked(t *testing.T) {
	for _, mode := range []string{"replaced", "away-and-back", "revoked", "empty-delete", "delete-recreate"} {
		t.Run(mode, func(t *testing.T) {
			f := newExistingInstallationFixture(t)
			var allowed atomic.Bool
			allowed.Store(true)
			f.service.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
				role := authz.WorkspaceRoleMaintainer
				if !allowed.Load() {
					role = authz.WorkspaceRoleViewer
				}
				return authz.Decision{Role: role, Scopes: authz.WorkspaceScopes(role)}, nil
			})
			f.service.SetInstallationActorContext(func(ctx context.Context, user string) (context.Context, error) {
				return authn.WithIdentity(ctx, authn.Identity{UserID: user, Role: authn.RoleMember}), nil
			})
			var err error
			if mode != "empty-delete" {
				_, err = f.service.SetWorkspaceConnection(authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice", Role: authn.RoleMember}), "ws-1", SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Token: "original"})
				require.NoError(t, err)
			}
			start := f.start(t, "ws-1")
			f.exchangeStarted = make(chan struct{})
			f.releaseExchange = make(chan struct{})
			t.Cleanup(func() {
				select {
				case <-f.releaseExchange:
				default:
					close(f.releaseExchange)
				}
			})
			done := make(chan *httptest.ResponseRecorder, 1)
			go func() { done <- f.callback(t, start, "") }()
			select {
			case <-f.exchangeStarted:
			case <-time.After(10 * time.Second):
				t.Fatal("callback never reached provider")
			}
			switch mode {
			case "revoked":
				allowed.Store(false)
			case "delete-recreate":
				require.NoError(t, f.service.DeleteWorkspaceConnection(t.Context(), "ws-1"))
				_, err = f.service.SetWorkspaceConnection(t.Context(), "ws-1", SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Token: "original"})
				require.NoError(t, err)
			default:
				_, err = f.service.SetWorkspaceConnection(t.Context(), "ws-1", SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Token: "replacement"})
				require.NoError(t, err)
				if mode == "away-and-back" {
					_, err = f.service.SetWorkspaceConnection(t.Context(), "ws-1", SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Token: "original"})
					require.NoError(t, err)
				}
			}
			if mode == "empty-delete" {
				require.NoError(t, f.service.DeleteWorkspaceConnection(t.Context(), "ws-1"))
			}
			latest, err := f.service.store.GetWorkspaceConnection(t.Context(), "ws-1")
			require.NoError(t, err)
			close(f.releaseExchange)
			select {
			case response := <-done:
				location, err := url.Parse(response.Header().Get("Location"))
				require.NoError(t, err)
				wantResult := "github_connection_changed"
				if mode == "revoked" {
					wantResult = "github_management_forbidden"
				}
				require.Equal(t, wantResult, location.Query().Get("github_result"))
			case <-time.After(10 * time.Second):
				t.Fatal("callback did not finish")
			}
			actual, err := f.service.store.GetWorkspaceConnection(t.Context(), "ws-1")
			require.NoError(t, err)
			require.Equal(t, latest, actual)
		})
	}
}
