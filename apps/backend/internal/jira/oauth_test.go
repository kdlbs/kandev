package jira

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/integrations/workspacescope"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

type oauthRoundTripFunc func(*http.Request) (*http.Response, error)

func (f oauthRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func oauthResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func withDefaultOAuthTransport(t *testing.T, transport http.RoundTripper) {
	t.Helper()
	previous := http.DefaultTransport
	http.DefaultTransport = transport
	t.Cleanup(func() { http.DefaultTransport = previous })
}

type contextAwareSecretStore struct {
	*fakeSecretStore
}

func (s *contextAwareSecretStore) Set(ctx context.Context, id, name, value string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.fakeSecretStore.Set(ctx, id, name, value)
}

func TestGeneratePKCEPairUsesS256(t *testing.T) {
	verifier, challenge, err := generatePKCEPair()
	if err != nil {
		t.Fatalf("generate pair: %v", err)
	}
	wantHash := sha256.Sum256([]byte(verifier))
	want := base64.RawURLEncoding.EncodeToString(wantHash[:])
	if challenge != want {
		t.Fatalf("challenge = %q, want %q", challenge, want)
	}
}

func TestMCPStateIsSingleUseAndExpires(t *testing.T) {
	states := newMCPStateManager()
	states.store(mcpPendingState{State: "fresh", CreatedAt: time.Now()})
	if _, ok := states.loadAndDelete("fresh"); !ok {
		t.Fatal("fresh state was not found")
	}
	if _, ok := states.loadAndDelete("fresh"); ok {
		t.Fatal("state was reusable")
	}

	states.store(mcpPendingState{State: "expired", CreatedAt: time.Now().Add(-mcpStateTTL - time.Second)})
	if _, ok := states.loadAndDelete("expired"); ok {
		t.Fatal("expired state remained available")
	}
}

func TestMCPScopesCoverEveryUsedTool(t *testing.T) {
	requested := make(map[string]bool)
	for _, scope := range strings.Fields(mcpScopes) {
		requested[scope] = true
	}
	for _, required := range []string{"offline_access", "read:me", "read:account", "read:jira-work", "write:jira-work", "search:jira-work"} {
		if !requested[required] {
			t.Errorf("required scope %q is not requested", required)
		}
	}
}

func TestStartOAuthFlowAuthorizesBeforeNetwork(t *testing.T) {
	f := newSvcFixture(t)
	f.svc.SetWorkspaceAuthorizer(denyOnly("ws-foreign"))
	called := false
	withDefaultOAuthTransport(t, oauthRoundTripFunc(func(*http.Request) (*http.Response, error) {
		called = true
		return nil, errors.New("network must not be called")
	}))

	_, err := f.svc.StartOAuthFlow(context.Background(), "ws-foreign", "https://x.atlassian.net", "http://localhost/callback")
	if !errors.Is(err, repoerrors.ErrWorkspaceNotFound) {
		t.Fatalf("expected workspace denial, got %v", err)
	}
	if called {
		t.Fatal("OAuth registration ran before authorization")
	}
}

func TestStartOAuthFlowPropagatesCancellation(t *testing.T) {
	f := newSvcFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	withDefaultOAuthTransport(t, oauthRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		if err := req.Context().Err(); err != nil {
			return nil, err
		}
		return oauthResponse(http.StatusCreated, `{"client_id":"client-1"}`), nil
	}))

	_, err := f.svc.StartOAuthFlow(ctx, "ws-1", "https://x.atlassian.net", "http://localhost/callback")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", err)
	}
}

func TestStartOAuthFlowDiscoversAuthorizationServer(t *testing.T) {
	f := newSvcFixture(t)
	var paths []string
	withDefaultOAuthTransport(t, oauthRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		paths = append(paths, req.URL.Path)
		switch req.URL.Path {
		case "/.well-known/oauth-protected-resource":
			return oauthResponse(http.StatusOK, `{"authorization_servers":["https://auth.example"]}`), nil
		case "/.well-known/openid-configuration":
			return oauthResponse(http.StatusOK, `{"issuer":"https://auth.example","authorization_endpoint":"https://auth.example/authorize","token_endpoint":"https://auth.example/token","registration_endpoint":"https://auth.example/register","response_types_supported":["code"]}`), nil
		case "/register":
			return oauthResponse(http.StatusCreated, `{"client_id":"client-1"}`), nil
		default:
			return oauthResponse(http.StatusNotFound, "not found"), nil
		}
	}))

	authURL, err := f.svc.StartOAuthFlow(context.Background(), "ws-1", "https://x.atlassian.net", "http://localhost/callback")
	if err != nil {
		t.Fatalf("start OAuth: %v (paths=%v)", err, paths)
	}
	if !strings.HasPrefix(authURL, "https://auth.example/authorize?") {
		t.Fatalf("authorization URL = %q", authURL)
	}
}

func TestRefreshOAuthTokenAuthorizesBeforeReadingSecrets(t *testing.T) {
	f := newSvcFixture(t)
	f.svc.SetWorkspaceAuthorizer(denyOnly("ws-foreign"))
	err := f.svc.RefreshOAuthToken(context.Background(), "ws-foreign", "stale")
	if !errors.Is(err, repoerrors.ErrWorkspaceNotFound) {
		t.Fatalf("expected workspace denial, got %v", err)
	}
}

func TestPersistRefreshedOAuthTokenOutlivesCanceledRequest(t *testing.T) {
	f := newSvcFixture(t)
	f.svc.secrets = &contextAwareSecretStore{fakeSecretStore: f.secrets}
	if err := f.store.UpsertConfigForWorkspace(context.Background(), "ws-1", &JiraConfig{
		WorkspaceID: "ws-1",
		SiteURL:     "https://x.atlassian.net",
		AuthMethod:  AuthMethodOAuth,
		ClientID:    "client-1",
		CloudID:     "cloud-1",
	}); err != nil {
		t.Fatalf("seed config: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := f.secrets.Set(context.Background(), OAuthRefreshTokenKeyForWorkspace("ws-1"), "oauth_refresh_token", "old-refresh"); err != nil {
		t.Fatalf("seed refresh token: %v", err)
	}
	state, err := f.svc.persistRefreshedOAuthToken(ctx, "ws-1", "old-refresh", "client-1", &mcpTokenResponse{
		AccessToken:  "new-access",
		RefreshToken: "new-refresh",
		ExpiresIn:    300,
	})
	if err != nil {
		t.Fatalf("persist refreshed token: %v", err)
	}
	if state != jiraOAuthCommitCommitted {
		t.Fatal("persist refreshed token did not commit")
	}
	if got, _ := f.secrets.Reveal(context.Background(), OAuthRefreshTokenKeyForWorkspace("ws-1")); got != "new-refresh" {
		t.Fatalf("refresh token = %q, want new-refresh", got)
	}
	if got, _ := f.secrets.Reveal(context.Background(), OAuthAccessTokenKeyForWorkspace("ws-1")); got != "new-access" {
		t.Fatalf("access token = %q, want new-access", got)
	}
	cfg, err := f.store.GetConfigForWorkspace(context.Background(), "ws-1")
	if err != nil {
		t.Fatalf("read persisted config: %v", err)
	}
	if cfg.TokenExpiresAt == nil {
		t.Fatal("token expiry was not persisted")
	}
}

func TestPersistRefreshedOAuthTokenRejectsReplacedGrant(t *testing.T) {
	f := newSvcFixture(t)
	if err := f.store.UpsertConfigForWorkspace(context.Background(), "ws-1", &JiraConfig{
		WorkspaceID: "ws-1", SiteURL: "https://x.atlassian.net",
		AuthMethod: AuthMethodOAuth, ClientID: "client-1", CloudID: "cloud-1",
	}); err != nil {
		t.Fatalf("seed config: %v", err)
	}
	if err := f.secrets.Set(context.Background(), OAuthRefreshTokenKeyForWorkspace("ws-1"), "oauth_refresh_token", "reconnected-refresh"); err != nil {
		t.Fatalf("seed refresh token: %v", err)
	}
	state, err := f.svc.persistRefreshedOAuthToken(
		context.Background(), "ws-1", "old-refresh", "client-1",
		&mcpTokenResponse{AccessToken: "late-access", RefreshToken: "late-refresh", ExpiresIn: 300},
	)
	if err != nil || state != jiraOAuthCommitReplaced {
		t.Fatalf("persist late refresh = %v, %v; want replaced", state, err)
	}
	if got, _ := f.secrets.Reveal(context.Background(), OAuthRefreshTokenKeyForWorkspace("ws-1")); got != "reconnected-refresh" {
		t.Fatalf("refresh token = %q, want reconnected-refresh", got)
	}
}

type failSetSecretStore struct {
	*fakeSecretStore
	mu       sync.Mutex
	failKey  string
	failures int
}

func (s *failSetSecretStore) Set(ctx context.Context, id, name, value string) error {
	s.mu.Lock()
	if id == s.failKey && s.failures > 0 {
		s.failures--
		s.mu.Unlock()
		return errors.New("temporary secret store failure")
	}
	s.mu.Unlock()
	return s.fakeSecretStore.Set(ctx, id, name, value)
}

func TestRotateOAuthTokenRetainsPairUntilCommitSucceeds(t *testing.T) {
	f := newSvcFixture(t)
	if err := f.store.UpsertConfigForWorkspace(context.Background(), "ws-1", &JiraConfig{
		WorkspaceID: "ws-1", SiteURL: "https://x.atlassian.net",
		AuthMethod: AuthMethodOAuth, ClientID: "client-1", CloudID: "cloud-1",
	}); err != nil {
		t.Fatalf("seed config: %v", err)
	}
	if err := f.secrets.Set(context.Background(), OAuthRefreshTokenKeyForWorkspace("ws-1"), "oauth_refresh_token", "old-refresh"); err != nil {
		t.Fatalf("seed refresh: %v", err)
	}
	failing := &failSetSecretStore{
		fakeSecretStore: f.secrets,
		failKey:         OAuthAccessTokenKeyForWorkspace("ws-1"),
		failures:        2,
	}
	f.svc.secrets = failing
	var exchanges int
	withDefaultOAuthTransport(t, oauthRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/.well-known/oauth-protected-resource":
			return oauthResponse(http.StatusOK, `{"authorization_servers":["https://auth.example"]}`), nil
		case "/.well-known/openid-configuration":
			return oauthResponse(http.StatusOK, `{"issuer":"https://auth.example","authorization_endpoint":"https://auth.example/authorize","token_endpoint":"https://auth.example/token","registration_endpoint":"https://auth.example/register","response_types_supported":["code"]}`), nil
		case "/token":
			exchanges++
			return oauthResponse(http.StatusOK, `{"access_token":"new-access","refresh_token":"new-refresh","expires_in":300}`), nil
		default:
			return oauthResponse(http.StatusNotFound, "not found"), nil
		}
	}))

	if _, err := f.svc.rotateOAuthToken(context.Background(), "ws-1", "", "", false); !errors.Is(err, ErrJiraOAuthRefreshUnavailable) {
		t.Fatalf("first commit error = %v, want unavailable", err)
	}
	if pending, ok := f.svc.pendingOAuth("ws-1"); !ok || pending.token.AccessToken != "new-access" {
		t.Fatalf("pending pair = %+v, present=%v", pending.token, ok)
	}
	if got, _ := f.secrets.Reveal(context.Background(), OAuthRefreshTokenKeyForWorkspace("ws-1")); got != "new-refresh" {
		t.Fatalf("refresh token after failed commit = %q, want new-refresh", got)
	}

	outcome, err := f.svc.rotateOAuthToken(context.Background(), "ws-1", "", "", false)
	if err != nil || !outcome.rotated {
		t.Fatalf("retried commit = %+v, %v; want rotated", outcome, err)
	}
	if exchanges != 1 {
		t.Fatalf("token exchanges = %d, want the retained pair committed without another exchange", exchanges)
	}
	if _, ok := f.svc.pendingOAuth("ws-1"); ok {
		t.Fatal("committed pending pair was not cleared")
	}
	if got, _ := f.secrets.Reveal(context.Background(), OAuthAccessTokenKeyForWorkspace("ws-1")); got != "new-access" {
		t.Fatalf("access token = %q, want new-access", got)
	}
}

func TestOAuthCompletionRetainsCurrentAuthorityAfterCallerCancellation(t *testing.T) {
	for _, revoked := range []bool{false, true} {
		name := "authorized"
		if revoked {
			name = "revoked"
		}
		t.Run(name, func(t *testing.T) {
			f := newSvcFixture(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			f.svc.secrets = &contextAwareSecretStore{fakeSecretStore: f.secrets}
			calls := 0
			f.svc.SetWorkspaceDecisionAuthorizer(func(check context.Context, _ string) (authz.Decision, error) {
				calls++
				if calls == 2 {
					cancel()
				}
				if err := check.Err(); err != nil {
					return authz.Denied(), err
				}
				role := authz.WorkspaceRoleMaintainer
				if revoked && calls >= 2 {
					role = authz.WorkspaceRoleViewer
				}
				return authz.Decision{Role: role, Scopes: authz.WorkspaceScopes(role)}, nil
			})
			f.svc.oauthStates.store(mcpPendingState{State: "completed-state", WorkspaceID: "default", SiteURL: "https://jira.example", ClientID: "client", TokenEndpoint: "https://auth.example/token", CreatedAt: time.Now(), TeamManaged: true})
			withDefaultOAuthTransport(t, oauthRoundTripFunc(func(request *http.Request) (*http.Response, error) {
				if request.URL.Host == "auth.example" {
					return oauthResponse(http.StatusOK, `{"access_token":"new-access","refresh_token":"new-refresh","expires_in":3600}`), nil
				}
				var rpc struct {
					Method string          `json:"method"`
					ID     json.RawMessage `json:"id"`
				}
				if err := json.NewDecoder(request.Body).Decode(&rpc); err != nil {
					return nil, err
				}
				if rpc.Method == "notifications/initialized" {
					return oauthResponse(http.StatusAccepted, ""), nil
				}
				var result any = map[string]any{"content": []map[string]string{{"type": "text", "text": `[{"id":"cloud","url":"https://jira.example"}]`}}}
				if rpc.Method == "initialize" {
					result = map[string]any{"protocolVersion": mcpProtocol, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "test", "version": "1"}}
				}
				response, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": rpc.ID, "result": result})
				if err != nil {
					return nil, err
				}
				return mcpHTTPResponse(http.StatusOK, "application/json", string(response)), nil
			}))
			cfg, err := f.svc.CompleteOAuthFlow(ctx, "code", "completed-state")
			if revoked {
				if !errors.Is(err, workspacescope.ErrManagementForbidden) || cfg != nil {
					t.Fatalf("revoked completion cfg=%+v err=%v", cfg, err)
				}
				persisted, readErr := f.store.GetConfigForWorkspace(t.Context(), "default")
				if readErr != nil || persisted != nil {
					t.Fatalf("revoked persistence=%+v error=%v", persisted, readErr)
				}
				if exists, _ := f.secrets.Exists(t.Context(), OAuthRefreshTokenKeyForWorkspace("default")); exists {
					t.Fatal("revoked flow stored credentials")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !cfg.CanManage || !cfg.TeamManaged || cfg.CloudID != "cloud" {
				t.Fatalf("completion=%+v", cfg)
			}
			if value, _ := f.secrets.Reveal(t.Context(), OAuthRefreshTokenKeyForWorkspace("default")); value != "new-refresh" {
				t.Fatalf("refresh=%q", value)
			}
		})
	}
}
