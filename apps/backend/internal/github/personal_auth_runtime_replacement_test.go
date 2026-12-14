package github

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/common/githubhost"
	"github.com/kdlbs/kandev/apps/backend/internal/credentialrefresh"
)

func TestPersonalAuthRefreshAcrossAppRuntimeReplacement(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	store := newTestStore(t)
	connectionSecrets := newFakeConnectionSecrets()
	service := NewService(nil, AuthMethodNone, nil, store, nil, testLogger(t))
	service.SetConnectionSecretStore(connectionSecrets)
	coordinator := credentialrefresh.New(nil)
	service.SetCredentialRefreshCoordinator(coordinator)

	remote := &personalOAuthRemote{
		fakeGitHubAppOAuth: fakeGitHubAppOAuth{
			user: GitHubOAuthUser{ID: 11, Login: "octocat"}, canAccess: true,
		},
		refreshed: GitHubOAuthTokens{
			AccessToken: "rotated-access", RefreshToken: "rotated-refresh",
			AccessExpiresAt: now.Add(8 * time.Hour),
		},
		started: make(chan struct{}, 1), release: make(chan struct{}),
	}
	service.newPersonalOAuth = func(githubhost.Host, string, string) personalOAuth { return remote }

	repository := NewStorePersonalConnectionRepository(store, connectionSecrets)
	service.personalConnections = repository
	seedConnectionWorkspaces(t, store, "workspace-1")
	seedStoreAppRegistration(t, store)
	workspace := activeAppWorkspace("workspace-1", 42)
	workspace.AppRegistrationID = "registration-store-test"
	workspace.GitHubHost = defaultGitHubHost
	if err := store.UpsertWorkspaceConnection(context.Background(), workspace); err != nil {
		t.Fatal(err)
	}
	connection := &UserConnection{
		WorkspaceID: "workspace-1", UserID: "user-1", AppRegistrationID: "registration-store-test",
		GitHubUserID: 11, Login: "octocat", Status: ConnectionStatusActive,
		AccessExpiresAt: now.Add(time.Minute), CredentialGeneration: 1,
	}
	if err := repository.ReplacePersonalConnection(context.Background(), connection, GitHubOAuthTokens{
		AccessToken: "old-access", RefreshToken: "old-refresh", AccessExpiresAt: now.Add(time.Minute),
	}, 0); err != nil {
		t.Fatal(err)
	}

	resolved := testResolvedAppRegistration(t, "registration-store-test", 101, 1)
	if err := service.ApplyAppRegistrationRuntime(resolved); err != nil {
		t.Fatal(err)
	}
	first := service.currentAppRegistrationRuntime("registration-store-test")
	if first == nil || first.personalAuth == nil {
		t.Fatal("first App runtime did not build personal auth")
	}
	first.personalAuth.now = func() time.Time { return now }

	results := make(chan error, 2)
	resolveThrough := func(auth *PersonalAuthService) {
		token, _, err := auth.ResolvePersonalToken(context.Background(), "workspace-1", "user-1")
		if err == nil && token != "rotated-access" {
			err = &unexpectedTokenError{token: token}
		}
		results <- err
	}
	go resolveThrough(first.personalAuth)
	<-remote.started

	replacement := testResolvedAppRegistration(t, "registration-store-test", 101, 2)
	if err := service.ApplyAppRegistrationRuntime(replacement); err != nil {
		t.Fatal(err)
	}
	second := service.currentAppRegistrationRuntime("registration-store-test")
	if second == first || second.personalAuth == nil {
		t.Fatal("runtime replacement did not build a new personal auth service")
	}
	second.personalAuth.now = func() time.Time { return now }
	go resolveThrough(second.personalAuth)
	close(remote.release)

	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	if got := remote.refreshes.Load(); got != 1 {
		t.Fatalf("RefreshUserToken calls = %d, want 1 across both runtimes", got)
	}
}

type unexpectedTokenError struct{ token string }

func (e *unexpectedTokenError) Error() string { return "unexpected personal token " + e.token }

func TestPersonalAuthRefreshRedactsProviderDiagnostics(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	repo := expiringPersonalAuthRepository(now)
	remote := &personalOAuthRemote{refreshErr: errors.New("provider sentinel ghr_refresh")}
	service := NewPersonalAuthService(PersonalAuthConfig{RegistrationID: "registration-test"}, nil, repo, remote)
	service.now = func() time.Time { return now }
	_, _, err := service.ResolvePersonalToken(context.Background(), "workspace-1", "user-1")
	if err == nil {
		t.Fatal("expected refresh failure")
	}
	if strings.Contains(err.Error(), "sentinel") || strings.Contains(err.Error(), "ghr_") {
		t.Fatalf("error exposed provider diagnostics: %v", err)
	}
}

func TestPersonalAuthRetainedPairSurvivesAppRuntimeReplacement(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	store := newTestStore(t)
	connectionSecrets := newFakeConnectionSecrets()
	service := NewService(nil, AuthMethodNone, nil, store, nil, testLogger(t))
	service.SetConnectionSecretStore(connectionSecrets)
	service.SetCredentialRefreshCoordinator(credentialrefresh.New(nil))
	remote := &personalOAuthRemote{
		fakeGitHubAppOAuth: fakeGitHubAppOAuth{
			user: GitHubOAuthUser{ID: 11, Login: "octocat"}, canAccess: true,
		},
		refreshed: GitHubOAuthTokens{
			AccessToken: "rotated-access", RefreshToken: "rotated-refresh",
			AccessExpiresAt: now.Add(8 * time.Hour),
		},
	}
	service.newPersonalOAuth = func(githubhost.Host, string, string) personalOAuth { return remote }
	repository := NewStorePersonalConnectionRepository(store, connectionSecrets)
	service.personalConnections = repository
	seedConnectionWorkspaces(t, store, "workspace-1")
	seedStoreAppRegistration(t, store)
	workspace := activeAppWorkspace("workspace-1", 42)
	workspace.AppRegistrationID = "registration-store-test"
	workspace.GitHubHost = defaultGitHubHost
	if err := store.UpsertWorkspaceConnection(context.Background(), workspace); err != nil {
		t.Fatal(err)
	}
	connection := &UserConnection{
		WorkspaceID: "workspace-1", UserID: "user-1", AppRegistrationID: "registration-store-test",
		GitHubUserID: 11, Login: "octocat", Status: ConnectionStatusActive,
		AccessExpiresAt: now.Add(time.Minute), CredentialGeneration: 1,
	}
	if err := repository.ReplacePersonalConnection(context.Background(), connection, GitHubOAuthTokens{
		AccessToken: "old-access", RefreshToken: "old-refresh", AccessExpiresAt: now.Add(time.Minute),
	}, 0); err != nil {
		t.Fatal(err)
	}
	first := service.currentAppRegistrationRuntime("registration-store-test")
	if first == nil || first.personalAuth == nil {
		first = nil
	}
	resolved := testResolvedAppRegistration(t, "registration-store-test", 101, 1)
	if err := service.ApplyAppRegistrationRuntime(resolved); err != nil {
		t.Fatal(err)
	}
	first = service.currentAppRegistrationRuntime("registration-store-test")
	first.personalAuth.now = func() time.Time { return now }
	connectionSecrets.setErr = errors.New("temporary personal replacement failure")
	connectionSecrets.setErrKey = UserAccessTokenSecretKey("workspace-1", "user-1")
	if _, _, err := first.personalAuth.ResolvePersonalToken(context.Background(), "workspace-1", "user-1"); !errors.Is(err, ErrPersonalRefreshUnavailable) {
		t.Fatalf("failed commit error = %v, want unavailable", err)
	}
	replacement := testResolvedAppRegistration(t, "registration-store-test", 101, 2)
	if err := service.ApplyAppRegistrationRuntime(replacement); err != nil {
		t.Fatal(err)
	}
	second := service.currentAppRegistrationRuntime("registration-store-test")
	if second == first || second.personalAuth == nil {
		t.Fatal("runtime replacement did not build a new personal auth service")
	}
	connectionSecrets.setErr = nil
	second.personalAuth.now = func() time.Time { return now }
	token, refreshed, err := second.personalAuth.ResolvePersonalToken(context.Background(), "workspace-1", "user-1")
	if err != nil || token != "rotated-access" || refreshed.CredentialGeneration != 2 {
		t.Fatalf("retained pair after replacement = %q, %+v, %v", token, refreshed, err)
	}
	if got := remote.refreshes.Load(); got != 1 {
		t.Fatalf("token exchanges = %d, want the retained pair reused", got)
	}
}
