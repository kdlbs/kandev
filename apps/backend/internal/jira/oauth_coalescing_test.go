package jira

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestJiraOAuthRefreshCoalescesCallers(t *testing.T) {
	f := newSvcFixture(t)
	if err := f.store.UpsertConfigForWorkspace(context.Background(), "ws-1", &JiraConfig{
		WorkspaceID: "ws-1", SiteURL: "https://x.atlassian.net",
		AuthMethod: AuthMethodOAuth, ClientID: "client-1", CloudID: "cloud-1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.secrets.Set(context.Background(), OAuthAccessTokenKeyForWorkspace("ws-1"), "oauth_access_token", "stale-access"); err != nil {
		t.Fatal(err)
	}
	if err := f.secrets.Set(context.Background(), OAuthRefreshTokenKeyForWorkspace("ws-1"), "oauth_refresh_token", "old-refresh"); err != nil {
		t.Fatal(err)
	}

	var exchanges atomic.Int32
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	metadata := `{"issuer":"https://auth.example","authorization_endpoint":"https://auth.example/authorize","token_endpoint":"https://auth.example/token","registration_endpoint":"https://auth.example/register","response_types_supported":["code"]}`
	withDefaultOAuthTransport(t, oauthRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch {
		case req.URL.Path == "/.well-known/oauth-protected-resource":
			return oauthResponse(http.StatusOK, `{"authorization_servers":["https://auth.example"]}`), nil
		case req.URL.Path == "/.well-known/openid-configuration" ||
			req.URL.Path == "/.well-known/oauth-authorization-server":
			return oauthResponse(http.StatusOK, metadata), nil
		case req.URL.Host == "auth.example" && req.URL.Path == "/token":
			exchanges.Add(1)
			select {
			case started <- struct{}{}:
			default:
			}
			select {
			case <-release:
			case <-req.Context().Done():
				return nil, req.Context().Err()
			}
			return oauthResponse(http.StatusOK, `{"access_token":"new-access","refresh_token":"new-refresh","expires_in":3600}`), nil
		default:
			return oauthResponse(http.StatusNotFound, "not found"), nil
		}
	}))

	type result struct {
		err error
	}
	results := make(chan result, 2)
	refresh := func() {
		results <- result{err: f.svc.RefreshOAuthToken(context.Background(), "ws-1", "stale-access")}
	}
	go refresh()
	<-started
	go refresh()
	time.Sleep(20 * time.Millisecond)
	close(release)

	for range 2 {
		if got := <-results; got.err != nil {
			t.Fatalf("RefreshOAuthToken() error = %v", got.err)
		}
	}
	if got := exchanges.Load(); got != 1 {
		t.Fatalf("token exchanges = %d, want 1", got)
	}
	if got, _ := f.secrets.Reveal(context.Background(), OAuthAccessTokenKeyForWorkspace("ws-1")); got != "new-access" {
		t.Fatalf("access token = %q, want new-access", got)
	}
	if got, _ := f.secrets.Reveal(context.Background(), OAuthRefreshTokenKeyForWorkspace("ws-1")); got != "new-refresh" {
		t.Fatalf("refresh token = %q, want new-refresh", got)
	}
}

func TestJiraOAuthManualRefreshRotatesWhenFlightDidNoWork(t *testing.T) {
	f := newSvcFixture(t)
	if err := f.store.UpsertConfigForWorkspace(context.Background(), "ws-1", &JiraConfig{
		WorkspaceID: "ws-1", SiteURL: "https://x.atlassian.net",
		AuthMethod: AuthMethodOAuth, ClientID: "client-1", CloudID: "cloud-1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.secrets.Set(context.Background(), OAuthAccessTokenKeyForWorkspace("ws-1"), "oauth_access_token", "fresh-access"); err != nil {
		t.Fatal(err)
	}
	if err := f.secrets.Set(context.Background(), OAuthRefreshTokenKeyForWorkspace("ws-1"), "oauth_refresh_token", "refresh-1"); err != nil {
		t.Fatal(err)
	}

	var exchanges atomic.Int32
	var mu sync.Mutex
	metadata := `{"issuer":"https://auth.example","authorization_endpoint":"https://auth.example/authorize","token_endpoint":"https://auth.example/token","registration_endpoint":"https://auth.example/register","response_types_supported":["code"]}`
	withDefaultOAuthTransport(t, oauthRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch {
		case req.URL.Path == "/.well-known/oauth-protected-resource":
			return oauthResponse(http.StatusOK, `{"authorization_servers":["https://auth.example"]}`), nil
		case req.URL.Path == "/.well-known/openid-configuration" ||
			req.URL.Path == "/.well-known/oauth-authorization-server":
			return oauthResponse(http.StatusOK, metadata), nil
		case req.URL.Host == "auth.example" && req.URL.Path == "/token":
			call := exchanges.Add(1)
			token := "rotated-access"
			if call > 1 {
				token = "rotated-again"
			}
			mu.Lock()
			defer mu.Unlock()
			return oauthResponse(http.StatusOK, `{"access_token":"`+token+`","refresh_token":"refresh-`+token+`","expires_in":3600}`), nil
		default:
			return oauthResponse(http.StatusNotFound, "not found"), nil
		}
	}))

	if err := f.svc.RefreshOAuthToken(context.Background(), "ws-1", ""); err != nil {
		t.Fatalf("manual refresh error = %v", err)
	}
	if got := exchanges.Load(); got != 1 {
		t.Fatalf("manual refresh exchanges = %d, want 1", got)
	}
	if got, _ := f.secrets.Reveal(context.Background(), OAuthAccessTokenKeyForWorkspace("ws-1")); got != "rotated-access" {
		t.Fatalf("access token = %q, want rotated-access", got)
	}
}

func TestJiraOAuthRefreshDoesNotReportSuccessAfterDisconnect(t *testing.T) {
	f := newSvcFixture(t)
	if err := f.store.UpsertConfigForWorkspace(context.Background(), "ws-1", &JiraConfig{
		WorkspaceID: "ws-1", SiteURL: "https://x.atlassian.net",
		AuthMethod: AuthMethodOAuth, ClientID: "client-1", CloudID: "cloud-1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.secrets.Set(context.Background(), OAuthAccessTokenKeyForWorkspace("ws-1"), "oauth_access_token", "stale-access"); err != nil {
		t.Fatal(err)
	}
	if err := f.secrets.Set(context.Background(), OAuthRefreshTokenKeyForWorkspace("ws-1"), "oauth_refresh_token", "refresh-1"); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	metadata := `{"issuer":"https://auth.example","authorization_endpoint":"https://auth.example/authorize","token_endpoint":"https://auth.example/token","registration_endpoint":"https://auth.example/register","response_types_supported":["code"]}`
	withDefaultOAuthTransport(t, oauthRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch {
		case req.URL.Path == "/.well-known/oauth-protected-resource":
			return oauthResponse(http.StatusOK, `{"authorization_servers":["https://auth.example"]}`), nil
		case req.URL.Path == "/.well-known/openid-configuration" || req.URL.Path == "/.well-known/oauth-authorization-server":
			return oauthResponse(http.StatusOK, metadata), nil
		case req.URL.Host == "auth.example" && req.URL.Path == "/token":
			select {
			case started <- struct{}{}:
			default:
			}
			select {
			case <-release:
			case <-req.Context().Done():
				return nil, req.Context().Err()
			}
			return oauthResponse(http.StatusOK, `{"access_token":"late-access","refresh_token":"late-refresh","expires_in":3600}`), nil
		default:
			return oauthResponse(http.StatusNotFound, "not found"), nil
		}
	}))

	done := make(chan error, 1)
	go func() {
		done <- f.svc.RefreshOAuthToken(context.Background(), "ws-1", "")
	}()
	<-started
	if err := f.svc.DeleteConfigForWorkspace(context.Background(), "ws-1"); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; !errors.Is(err, ErrJiraOAuthReauthorizationRequired) {
		t.Fatalf("refresh after disconnect error = %v, want reauthorization", err)
	}
	if got := f.svc.currentOAuthAccessToken(context.Background(), "ws-1"); got != "" {
		t.Fatalf("disconnected workspace retained access token %q", got)
	}
}

func TestJiraOAuthRefreshDoesNotOverwriteReplacedConfig(t *testing.T) {
	f := newSvcFixture(t)
	if err := f.store.UpsertConfigForWorkspace(context.Background(), "ws-1", &JiraConfig{
		WorkspaceID: "ws-1", SiteURL: "https://x.atlassian.net",
		AuthMethod: AuthMethodOAuth, ClientID: "client-1", CloudID: "cloud-1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.secrets.Set(context.Background(), OAuthAccessTokenKeyForWorkspace("ws-1"), "oauth_access_token", "stale-access"); err != nil {
		t.Fatal(err)
	}
	if err := f.secrets.Set(context.Background(), OAuthRefreshTokenKeyForWorkspace("ws-1"), "oauth_refresh_token", "refresh-1"); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	metadata := `{"issuer":"https://auth.example","authorization_endpoint":"https://auth.example/authorize","token_endpoint":"https://auth.example/token","registration_endpoint":"https://auth.example/register","response_types_supported":["code"]}`
	withDefaultOAuthTransport(t, oauthRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch {
		case req.URL.Path == "/.well-known/oauth-protected-resource":
			return oauthResponse(http.StatusOK, `{"authorization_servers":["https://auth.example"]}`), nil
		case req.URL.Path == "/.well-known/openid-configuration" || req.URL.Path == "/.well-known/oauth-authorization-server":
			return oauthResponse(http.StatusOK, metadata), nil
		case req.URL.Host == "auth.example" && req.URL.Path == "/token":
			select {
			case started <- struct{}{}:
			default:
			}
			select {
			case <-release:
			case <-req.Context().Done():
				return nil, req.Context().Err()
			}
			return oauthResponse(http.StatusOK, `{"access_token":"late-access","refresh_token":"late-refresh","expires_in":3600}`), nil
		default:
			return oauthResponse(http.StatusNotFound, "not found"), nil
		}
	}))

	done := make(chan error, 1)
	go func() {
		done <- f.svc.RefreshOAuthToken(context.Background(), "ws-1", "")
	}()
	<-started
	if _, err := f.svc.SetConfigForWorkspace(context.Background(), "ws-1", &SetConfigRequest{
		SiteURL: "https://x.atlassian.net", AuthMethod: AuthMethodOAuth,
		InstanceType: InstanceTypeCloud, ClientID: "client-2",
	}); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; !errors.Is(err, ErrJiraOAuthReauthorizationRequired) {
		t.Fatalf("refresh after config replacement error = %v, want reauthorization", err)
	}
	if got, _ := f.secrets.Reveal(context.Background(), OAuthRefreshTokenKeyForWorkspace("ws-1")); got != "refresh-1" {
		t.Fatalf("refresh token overwritten by late response: %q", got)
	}
}
