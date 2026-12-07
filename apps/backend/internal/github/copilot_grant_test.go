package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/credentialrefresh"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

func TestCopilotAppGrantAuthorization(t *testing.T) {
	service, _ := newCopilotGrantTestService(t)
	identityExpiry := time.Now().UTC().Add(8 * time.Hour)
	service.newCopilotGrantClient = func(clientID, clientSecret string) *GitHubOAuthClient {
		client := NewGitHubOAuthClient(clientID, clientSecret)
		client.httpClient.Transport = copilotGrantRoundTrip(func(req *http.Request) (*http.Response, error) {
			if req.Method != http.MethodPost || !strings.HasSuffix(req.URL.Path, "/applications/client-1/token") {
				t.Fatalf("unexpected verification request %s %s", req.Method, req.URL.Path)
			}
			return jsonResponse(http.StatusOK, map[string]any{
				"user":       map[string]any{"id": 11, "login": "octocat"},
				"app":        map[string]any{"client_id": "client-1", "id": 101},
				"expires_at": identityExpiry.Format(time.RFC3339),
			}), nil
		})
		return client
	}

	now := time.Now().UTC()
	info, err := service.ImportCopilotAppGrant(context.Background(), "user-1", CopilotAppGrantImportRequest{
		WorkspaceID: "ws-1", AppClientID: "client-1", AppClientSecret: "secret-1",
		AccessToken: "ghu_access", RefreshToken: "ghr_refresh",
		AccessExpiresAt: now.Add(8 * time.Hour), RefreshExpiresAt: now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("ImportCopilotAppGrant() error = %v", err)
	}
	if !strings.HasPrefix(info.ID, "cpg_") || info.Login != "octocat" || info.Revision != 1 {
		t.Fatalf("grant info = %+v", info)
	}
	if _, _, err := service.findCopilotGrantByID(context.Background(), info.ID); err != nil {
		t.Fatalf("stored grant missing: %v", err)
	}

	service.newCopilotGrantClient = func(clientID, clientSecret string) *GitHubOAuthClient {
		t.Fatal("a fresh grant must not exchange")
		return nil
	}
	service.credentialRefresh = credentialrefresh.New(nil)
	access, err := service.ResolveCopilotAppGrant(context.Background(), CopilotAppGrantResolveRequest{
		ActorUserID: "user-1", WorkspaceID: "ws-1", GrantID: info.ID, Purpose: "copilot",
	})
	if err != nil || access.AccessToken != "ghu_access" || access.Revision != 1 {
		t.Fatalf("ResolveCopilotAppGrant() = %+v, %v", access, err)
	}
	for _, request := range []CopilotAppGrantResolveRequest{
		{ActorUserID: "someone-else", WorkspaceID: "ws-1", GrantID: info.ID, Purpose: "copilot"},
		{ActorUserID: "user-1", WorkspaceID: "ws-2", GrantID: info.ID, Purpose: "copilot"},
		{ActorUserID: "user-1", WorkspaceID: "ws-1", GrantID: info.ID, Purpose: "git"},
	} {
		if _, err := service.ResolveCopilotAppGrant(context.Background(), request); !errors.Is(err, ErrCopilotAppGrantForbidden) &&
			!errors.Is(err, ErrCopilotAppGrantRequired) {
			t.Fatalf("ResolveCopilotAppGrant(%+v) error = %v, want denied", request, err)
		}
	}
}

func TestCopilotAppGrantRotation(t *testing.T) {
	service, _ := newCopilotGrantTestService(t)
	var refreshes atomic.Int32
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	service.newCopilotGrantClient = func(clientID, clientSecret string) *GitHubOAuthClient {
		client := NewGitHubOAuthClient(clientID, clientSecret)
		client.httpClient.Transport = copilotGrantRoundTrip(func(req *http.Request) (*http.Response, error) {
			switch {
			case strings.HasSuffix(req.URL.Path, "/applications/client-1/token"):
				return jsonResponse(http.StatusOK, map[string]any{
					"user":       map[string]any{"id": 11, "login": "octocat"},
					"app":        map[string]any{"client_id": "client-1", "id": 101},
					"expires_at": time.Now().UTC().Add(8 * time.Hour).Format(time.RFC3339),
				}), nil
			case strings.HasSuffix(req.URL.Path, "/login/oauth/access_token"):
				refreshes.Add(1)
				select {
				case started <- struct{}{}:
				default:
				}
				select {
				case <-release:
				case <-req.Context().Done():
					return nil, req.Context().Err()
				}
				return jsonResponse(http.StatusOK, map[string]any{
					"access_token": "ghu_rotated", "refresh_token": "ghr_rotated", "expires_in": 3600,
				}), nil
			case strings.HasSuffix(req.URL.Path, "/user"):
				return jsonResponse(http.StatusOK, map[string]any{"id": 11, "login": "octocat"}), nil
			default:
				t.Fatalf("unexpected rotation request %s %s", req.Method, req.URL.Path)
				return nil, nil
			}
		})
		return client
	}
	now := time.Now().UTC()
	info, err := service.ImportCopilotAppGrant(context.Background(), "user-1", CopilotAppGrantImportRequest{
		WorkspaceID: "ws-1", AppClientID: "client-1", AppClientSecret: "secret-1",
		AccessToken: "ghu_expired", RefreshToken: "ghr_refresh",
		AccessExpiresAt: now.Add(8 * time.Hour), RefreshExpiresAt: now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	expireCopilotGrant(t, service, info.ID)

	results := make(chan struct {
		access CopilotAppGrantAccess
		err    error
	}, 2)
	resolve := func() {
		access, err := service.ResolveCopilotAppGrant(context.Background(), CopilotAppGrantResolveRequest{
			ActorUserID: "user-1", WorkspaceID: "ws-1", GrantID: info.ID, Purpose: "copilot",
		})
		results <- struct {
			access CopilotAppGrantAccess
			err    error
		}{access, err}
	}
	go resolve()
	<-started
	go resolve()
	time.Sleep(20 * time.Millisecond)
	close(release)

	for range 2 {
		result := <-results
		if result.err != nil || result.access.AccessToken != "ghu_rotated" {
			t.Fatalf("ResolveCopilotAppGrant() = %+v, %v", result.access, result.err)
		}
	}
	if got := refreshes.Load(); got != 1 {
		t.Fatalf("token exchanges = %d, want 1", got)
	}
	bundle := loadCopilotGrantBundle(t, service, info.ID)
	if bundle.AccessToken != "ghu_rotated" || bundle.RefreshToken != "ghr_rotated" || bundle.Revision != 2 {
		t.Fatalf("committed grant = %+v", bundle)
	}
}

func newCopilotGrantTestService(t *testing.T) (*Service, ConnectionSecretStore) {
	t.Helper()
	store := newTestStore(t)
	secrets := newFakeConnectionSecrets()
	service := NewService(nil, AuthMethodNone, nil, store, nil, testLogger(t))
	service.SetConnectionSecretStore(secrets)
	service.credentialRefresh = credentialrefresh.New(nil)
	return service, secrets
}

func expireCopilotGrant(t *testing.T, service *Service, grantID string) {
	t.Helper()
	bundle := loadCopilotGrantBundle(t, service, grantID)
	bundle.AccessExpiresAt = time.Now().UTC().Add(-time.Minute)
	if err := service.writeCopilotGrant(
		context.Background(), service.copilotGrantKey(bundle), bundle,
	); err != nil {
		t.Fatal(err)
	}
}

func loadCopilotGrantBundle(t *testing.T, service *Service, grantID string) copilotGrantBundle {
	t.Helper()
	_, bundle, err := service.findCopilotGrantByID(context.Background(), grantID)
	if err != nil {
		t.Fatal(err)
	}
	return bundle
}

type copilotGrantRoundTrip func(*http.Request) (*http.Response, error)

func (f copilotGrantRoundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func jsonResponse(status int, body any) *http.Response {
	encoded, _ := json.Marshal(body)
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(bytes.NewReader(encoded)),
	}
}

func TestCopilotAppGrantWorkspaceCleanup(t *testing.T) {
	service, _ := newCopilotGrantTestService(t)
	service.newCopilotGrantClient = func(clientID, clientSecret string) *GitHubOAuthClient {
		client := NewGitHubOAuthClient(clientID, clientSecret)
		client.httpClient.Transport = copilotGrantRoundTrip(func(*http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusOK, map[string]any{
				"user":       map[string]any{"id": 11, "login": "octocat"},
				"app":        map[string]any{"client_id": "client-1", "id": 101},
				"expires_at": time.Now().UTC().Add(8 * time.Hour).Format(time.RFC3339),
			}), nil
		})
		return client
	}
	now := time.Now().UTC()
	info, err := service.ImportCopilotAppGrant(context.Background(), "user-1", CopilotAppGrantImportRequest{
		WorkspaceID: "ws-1", AppClientID: "client-1", AppClientSecret: "secret-1",
		AccessToken: "ghu_access", RefreshToken: "ghr_refresh",
		AccessExpiresAt: now.Add(8 * time.Hour), RefreshExpiresAt: now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteWorkspaceCopilotGrants(context.Background(), "ws-1"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.findCopilotGrantByID(context.Background(), info.ID); err == nil {
		t.Fatal("workspace cleanup left the grant record")
	}
}

func TestCopilotAppGrantRejectsBindingAliases(t *testing.T) {
	service, _ := newCopilotGrantTestService(t)
	service.newCopilotGrantClient = func(clientID, clientSecret string) *GitHubOAuthClient {
		client := NewGitHubOAuthClient(clientID, clientSecret)
		client.httpClient.Transport = copilotGrantRoundTrip(func(*http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusOK, map[string]any{
				"user":       map[string]any{"id": 11, "login": "octocat"},
				"app":        map[string]any{"client_id": "client-1", "id": 101},
				"expires_at": time.Now().UTC().Add(8 * time.Hour).Format(time.RFC3339),
			}), nil
		})
		return client
	}
	now := time.Now().UTC()
	request := CopilotAppGrantImportRequest{
		WorkspaceID: "ws-1", AppClientID: " client-1 ", AppClientSecret: "secret-1",
		AccessToken: "ghu_access", RefreshToken: "ghr_refresh",
		AccessExpiresAt: now.Add(8 * time.Hour), RefreshExpiresAt: now.Add(24 * time.Hour),
	}
	first, err := service.ImportCopilotAppGrant(context.Background(), "user-1", request)
	if err != nil {
		t.Fatal(err)
	}
	reimportRequest := request
	reimportRequest.AccessToken = "ghu_second"
	reimportRequest.RefreshToken = "ghr_second"
	reimport, err := service.ImportCopilotAppGrant(context.Background(), "user-1", reimportRequest)
	if err != nil {
		t.Fatal(err)
	}
	if reimport.ID != first.ID || reimport.Revision != first.Revision+1 {
		t.Fatalf("reimport = %+v, first = %+v", reimport, first)
	}

	idempotent, err := service.ImportCopilotAppGrant(context.Background(), "user-1", reimportRequest)
	if err != nil || idempotent.Revision != reimport.Revision {
		t.Fatalf("idempotent reimport = %+v, %v", idempotent, err)
	}
	consumed := reimportRequest
	consumed.AccessToken = "ghu_consumed_candidate"
	if _, err := service.ImportCopilotAppGrant(context.Background(), "user-1", consumed); !errors.Is(err, ErrCopilotAppGrantConflict) {
		t.Fatalf("same-refresh reimport error = %v, want conflict", err)
	}

	alias := request
	alias.WorkspaceID = "ws-2"
	alias.AccessToken = "ghu_alias"
	if _, err := service.ImportCopilotAppGrant(context.Background(), "user-2", alias); !errors.Is(err, ErrCopilotAppGrantForbidden) {
		t.Fatalf("alias import error = %v, want forbidden", err)
	}
}

func TestCopilotAppGrantImportFailsClosedOnLookupError(t *testing.T) {
	service, secrets := newCopilotGrantTestService(t)
	fake := secrets.(*fakeConnectionSecrets)
	fake.existsErr = errors.New("store unavailable")
	service.newCopilotGrantClient = func(clientID, clientSecret string) *GitHubOAuthClient {
		client := NewGitHubOAuthClient(clientID, clientSecret)
		client.httpClient.Transport = copilotGrantRoundTrip(func(*http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusOK, map[string]any{
				"user":       map[string]any{"id": 11, "login": "octocat"},
				"app":        map[string]any{"client_id": "client-1", "id": 101},
				"expires_at": time.Now().UTC().Add(8 * time.Hour).Format(time.RFC3339),
			}), nil
		})
		return client
	}
	now := time.Now().UTC()
	if _, err := service.ImportCopilotAppGrant(context.Background(), "user-1", CopilotAppGrantImportRequest{
		WorkspaceID: "ws-1", AppClientID: "client-1", AppClientSecret: "secret-1",
		AccessToken: "ghu_access", RefreshToken: "ghr_refresh",
		AccessExpiresAt: now.Add(8 * time.Hour), RefreshExpiresAt: now.Add(24 * time.Hour),
	}); !errors.Is(err, ErrCopilotAppGrantUnavailable) {
		t.Fatalf("import error = %v, want unavailable", err)
	}
}

func TestCopilotAppGrantLateFailureDoesNotOverwriteReimport(t *testing.T) {
	service, _ := newCopilotGrantTestService(t)
	var refreshes atomic.Int32
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	service.newCopilotGrantClient = func(clientID, clientSecret string) *GitHubOAuthClient {
		client := NewGitHubOAuthClient(clientID, clientSecret)
		client.httpClient.Transport = copilotGrantRoundTrip(func(req *http.Request) (*http.Response, error) {
			switch {
			case strings.HasSuffix(req.URL.Path, "/applications/client-1/token"):
				return jsonResponse(http.StatusOK, map[string]any{
					"user":       map[string]any{"id": 11, "login": "octocat"},
					"app":        map[string]any{"client_id": "client-1", "id": 101},
					"expires_at": time.Now().UTC().Add(8 * time.Hour).Format(time.RFC3339),
				}), nil
			case strings.HasSuffix(req.URL.Path, "/login/oauth/access_token"):
				refreshes.Add(1)
				select {
				case started <- struct{}{}:
				default:
				}
				select {
				case <-release:
				case <-req.Context().Done():
					return nil, req.Context().Err()
				}
				return jsonResponse(http.StatusBadRequest, map[string]any{
					"error": "invalid_grant", "error_description": "provider sentinel",
				}), nil
			default:
				return nil, nil
			}
		})
		return client
	}
	now := time.Now().UTC()
	request := CopilotAppGrantImportRequest{
		WorkspaceID: "ws-1", AppClientID: "client-1", AppClientSecret: "secret-1",
		AccessToken: "ghu_first", RefreshToken: "ghr_first",
		AccessExpiresAt: now.Add(8 * time.Hour), RefreshExpiresAt: now.Add(24 * time.Hour),
	}
	first, err := service.ImportCopilotAppGrant(context.Background(), "user-1", request)
	if err != nil {
		t.Fatal(err)
	}
	expireCopilotGrant(t, service, first.ID)

	result := make(chan error, 1)
	go func() {
		_, err := service.ResolveCopilotAppGrant(context.Background(), CopilotAppGrantResolveRequest{
			ActorUserID: "user-1", WorkspaceID: "ws-1", GrantID: first.ID, Purpose: "copilot",
		})
		result <- err
	}()
	<-started
	reimportRequest := request
	reimportRequest.AccessToken = "ghu_reimported"
	reimportRequest.RefreshToken = "ghr_reimported"
	reimported, err := service.ImportCopilotAppGrant(context.Background(), "user-1", reimportRequest)
	if err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-result; !errors.Is(err, ErrCopilotAppGrantRequired) &&
		!errors.Is(err, ErrCopilotAppGrantUnavailable) && !errors.Is(err, ErrCopilotAppGrantConflict) {
		t.Fatalf("late failure error = %v", err)
	}
	bundle := loadCopilotGrantBundle(t, service, first.ID)
	if bundle.Revision != reimported.Revision || bundle.AccessToken != "ghu_reimported" ||
		bundle.Status != copilotGrantStatusActive {
		t.Fatalf("reimport was overwritten: %+v", bundle)
	}
	if refreshes.Load() != 1 {
		t.Fatalf("refresh exchanges = %d, want 1", refreshes.Load())
	}
}

func TestCopilotAppGrantRejectedRevisionForcesRotation(t *testing.T) {
	service, _ := newCopilotGrantTestService(t)
	var refreshes atomic.Int32
	service.newCopilotGrantClient = func(clientID, clientSecret string) *GitHubOAuthClient {
		client := NewGitHubOAuthClient(clientID, clientSecret)
		client.httpClient.Transport = copilotGrantRoundTrip(func(req *http.Request) (*http.Response, error) {
			switch {
			case strings.HasSuffix(req.URL.Path, "/applications/client-1/token"):
				return jsonResponse(http.StatusOK, map[string]any{
					"user":       map[string]any{"id": 11, "login": "octocat"},
					"app":        map[string]any{"client_id": "client-1", "id": 101},
					"expires_at": time.Now().UTC().Add(8 * time.Hour).Format(time.RFC3339),
				}), nil
			case strings.HasSuffix(req.URL.Path, "/login/oauth/access_token"):
				refreshes.Add(1)
				return jsonResponse(http.StatusOK, map[string]any{
					"access_token": "ghu_resumed", "refresh_token": "ghr_resumed", "expires_in": 3600,
				}), nil
			case strings.HasSuffix(req.URL.Path, "/user"):
				return jsonResponse(http.StatusOK, map[string]any{"id": 11, "login": "octocat"}), nil
			default:
				return nil, nil
			}
		})
		return client
	}
	now := time.Now().UTC()
	info, err := service.ImportCopilotAppGrant(context.Background(), "user-1", CopilotAppGrantImportRequest{
		WorkspaceID: "ws-1", AppClientID: "client-1", AppClientSecret: "secret-1",
		AccessToken: "ghu_rejected", RefreshToken: "ghr_refresh",
		AccessExpiresAt: now.Add(8 * time.Hour), RefreshExpiresAt: now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	reject := CopilotAppGrantResolveRequest{
		ActorUserID: "user-1", WorkspaceID: "ws-1", GrantID: info.ID, Purpose: "copilot",
		RejectedRevision: info.Revision,
	}
	if err := service.RejectCopilotAppGrant(context.Background(), reject); err != nil {
		t.Fatal(err)
	}
	access, err := service.ResolveCopilotAppGrant(context.Background(), reject)
	if err != nil {
		t.Fatal(err)
	}
	if access.AccessToken != "ghu_resumed" || access.Revision != info.Revision+1 {
		t.Fatalf("resolved access = %+v", access)
	}
	if refreshes.Load() != 1 {
		t.Fatalf("refresh exchanges = %d, want 1", refreshes.Load())
	}
}

func TestCopilotAppGrantReleaseReturnsCurrentAuthorizedRevision(t *testing.T) {
	service, _ := newCopilotGrantTestService(t)
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	service.newCopilotGrantClient = func(clientID, clientSecret string) *GitHubOAuthClient {
		client := NewGitHubOAuthClient(clientID, clientSecret)
		client.httpClient.Transport = copilotGrantRoundTrip(func(req *http.Request) (*http.Response, error) {
			switch {
			case strings.HasSuffix(req.URL.Path, "/applications/client-1/token"):
				return jsonResponse(http.StatusOK, map[string]any{
					"user":       map[string]any{"id": 11, "login": "octocat"},
					"app":        map[string]any{"client_id": "client-1", "id": 101},
					"expires_at": time.Now().UTC().Add(8 * time.Hour).Format(time.RFC3339),
				}), nil
			case strings.HasSuffix(req.URL.Path, "/login/oauth/access_token"):
				select {
				case started <- struct{}{}:
				default:
				}
				select {
				case <-release:
				case <-req.Context().Done():
					return nil, req.Context().Err()
				}
				return jsonResponse(http.StatusOK, map[string]any{
					"access_token": "ghu_stale_candidate", "refresh_token": "ghr_stale", "expires_in": 3600,
				}), nil
			case strings.HasSuffix(req.URL.Path, "/user"):
				return jsonResponse(http.StatusOK, map[string]any{"id": 11, "login": "octocat"}), nil
			default:
				return nil, nil
			}
		})
		return client
	}
	now := time.Now().UTC()
	request := CopilotAppGrantImportRequest{
		WorkspaceID: "ws-1", AppClientID: "client-1", AppClientSecret: "secret-1",
		AccessToken: "ghu_expired", RefreshToken: "ghr_first",
		AccessExpiresAt: now.Add(8 * time.Hour), RefreshExpiresAt: now.Add(24 * time.Hour),
	}
	first, err := service.ImportCopilotAppGrant(context.Background(), "user-1", request)
	if err != nil {
		t.Fatal(err)
	}
	expireCopilotGrant(t, service, first.ID)
	results := make(chan CopilotAppGrantAccess, 1)
	go func() {
		access, _ := service.ResolveCopilotAppGrant(context.Background(), CopilotAppGrantResolveRequest{
			ActorUserID: "user-1", WorkspaceID: "ws-1", GrantID: first.ID, Purpose: "copilot",
		})
		results <- access
	}()
	<-started
	reimportRequest := request
	reimportRequest.AccessToken = "ghu_current"
	reimportRequest.RefreshToken = "ghr_current"
	reimported, err := service.ImportCopilotAppGrant(context.Background(), "user-1", reimportRequest)
	if err != nil {
		t.Fatal(err)
	}
	close(release)
	access := <-results
	if access.AccessToken != "ghu_current" || access.Revision != reimported.Revision {
		t.Fatalf("release access = %+v, want current reimport %+v", access, reimported)
	}
}

func TestCopilotAppGrantRotationCommitFailureReturnsNoCandidate(t *testing.T) {
	service, secrets := newCopilotGrantTestService(t)
	var refreshes atomic.Int64
	service.newCopilotGrantClient = func(clientID, clientSecret string) *GitHubOAuthClient {
		client := NewGitHubOAuthClient(clientID, clientSecret)
		client.httpClient.Transport = copilotGrantRoundTrip(func(req *http.Request) (*http.Response, error) {
			switch {
			case strings.HasSuffix(req.URL.Path, "/applications/client-1/token"):
				return jsonResponse(http.StatusOK, map[string]any{
					"user":       map[string]any{"id": 11, "login": "octocat"},
					"app":        map[string]any{"client_id": "client-1", "id": 101},
					"expires_at": time.Now().UTC().Add(8 * time.Hour).Format(time.RFC3339),
				}), nil
			case strings.HasSuffix(req.URL.Path, "/login/oauth/access_token"):
				refreshes.Add(1)
				return jsonResponse(http.StatusOK, map[string]any{
					"access_token": "ghu_candidate", "refresh_token": "ghr_candidate", "expires_in": 3600,
				}), nil
			default:
				return jsonResponse(http.StatusOK, map[string]any{"id": 11, "login": "octocat"}), nil
			}
		})
		return client
	}
	now := time.Now().UTC()
	info, err := service.ImportCopilotAppGrant(context.Background(), "user-1", CopilotAppGrantImportRequest{
		WorkspaceID: "ws-1", AppClientID: "client-1", AppClientSecret: "secret-1",
		AccessToken: "ghu_expired", RefreshToken: "ghr_refresh",
		AccessExpiresAt: now.Add(8 * time.Hour), RefreshExpiresAt: now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	expireCopilotGrant(t, service, info.ID)
	fake := secrets.(*fakeConnectionSecrets)
	fake.setErr = errors.New("store write failed")
	access, err := service.ResolveCopilotAppGrant(context.Background(), CopilotAppGrantResolveRequest{
		ActorUserID: "user-1", WorkspaceID: "ws-1", GrantID: info.ID, Purpose: "copilot",
	})
	if !errors.Is(err, ErrCopilotAppGrantUnavailable) || access.AccessToken != "" {
		t.Fatalf("commit failure = %+v, %v; want unavailable with no token", access, err)
	}
	fake.setErr = nil
	access, err = service.ResolveCopilotAppGrant(context.Background(), CopilotAppGrantResolveRequest{
		ActorUserID: "user-1", WorkspaceID: "ws-1", GrantID: info.ID, Purpose: "copilot",
	})
	if err != nil || access.AccessToken != "ghu_candidate" {
		t.Fatalf("retry after staging failure = %+v, %v", access, err)
	}
	if got := refreshes.Load(); got != 1 {
		t.Fatalf("token exchanges = %d, want the staged pair retried without a new exchange", got)
	}
}

func TestCopilotAppGrantErrorsDoNotExposeProviderDiagnostics(t *testing.T) {
	service, _ := newCopilotGrantTestService(t)
	const providerSentinel = "provider-secret-description"
	service.newCopilotGrantClient = func(clientID, clientSecret string) *GitHubOAuthClient {
		client := NewGitHubOAuthClient(clientID, clientSecret)
		client.httpClient.Transport = copilotGrantRoundTrip(func(req *http.Request) (*http.Response, error) {
			switch {
			case strings.HasSuffix(req.URL.Path, "/applications/client-1/token"):
				return jsonResponse(http.StatusOK, map[string]any{
					"user":       map[string]any{"id": 11, "login": "octocat"},
					"app":        map[string]any{"client_id": "client-1", "id": 101},
					"expires_at": time.Now().UTC().Add(8 * time.Hour).Format(time.RFC3339),
				}), nil
			case strings.HasSuffix(req.URL.Path, "/login/oauth/access_token"):
				return jsonResponse(http.StatusBadRequest, map[string]any{
					"error": "invalid_grant", "error_description": providerSentinel,
				}), nil
			default:
				return nil, nil
			}
		})
		return client
	}
	now := time.Now().UTC()
	info, err := service.ImportCopilotAppGrant(context.Background(), "user-1", CopilotAppGrantImportRequest{
		WorkspaceID: "ws-1", AppClientID: "client-1", AppClientSecret: "secret-1",
		AccessToken: "ghu_expired", RefreshToken: "ghr_refresh",
		AccessExpiresAt: now.Add(8 * time.Hour), RefreshExpiresAt: now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	expireCopilotGrant(t, service, info.ID)
	_, err = service.ResolveCopilotAppGrant(context.Background(), CopilotAppGrantResolveRequest{
		ActorUserID: "user-1", WorkspaceID: "ws-1", GrantID: info.ID, Purpose: "copilot",
	})
	if err == nil {
		t.Fatal("expected refresh rejection")
	}
	if strings.Contains(err.Error(), providerSentinel) || strings.Contains(err.Error(), "ghr_") ||
		strings.Contains(err.Error(), "ghu_") {
		t.Fatalf("error exposed provider diagnostics: %v", err)
	}
}

func TestCopilotGrantRecheckRejectsRecordedRevision(t *testing.T) {
	service, _ := newCopilotGrantTestService(t)
	service.newCopilotGrantClient = func(clientID, clientSecret string) *GitHubOAuthClient {
		client := NewGitHubOAuthClient(clientID, clientSecret)
		client.httpClient.Transport = copilotGrantRoundTrip(func(*http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusOK, map[string]any{
				"user":       map[string]any{"id": 11, "login": "octocat"},
				"app":        map[string]any{"client_id": "client-1", "id": 101},
				"expires_at": time.Now().UTC().Add(8 * time.Hour).Format(time.RFC3339),
			}), nil
		})
		return client
	}
	now := time.Now().UTC()
	info, err := service.ImportCopilotAppGrant(context.Background(), "user-1", CopilotAppGrantImportRequest{
		WorkspaceID: "ws-1", AppClientID: "client-1", AppClientSecret: "secret-1",
		AccessToken: "ghu_access", RefreshToken: "ghr_refresh",
		AccessExpiresAt: now.Add(8 * time.Hour), RefreshExpiresAt: now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	req := CopilotAppGrantResolveRequest{
		ActorUserID: "user-1", WorkspaceID: "ws-1", GrantID: info.ID, Purpose: "copilot",
	}
	if err := service.RejectCopilotAppGrant(context.Background(), CopilotAppGrantResolveRequest{
		ActorUserID: "user-1", WorkspaceID: "ws-1", GrantID: info.ID, Purpose: "copilot",
		RejectedRevision: info.Revision,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.recheckCopilotGrantRelease(context.Background(), req, CopilotAppGrantAccess{
		AccessToken: "ghu_access", Revision: info.Revision,
	}); !errors.Is(err, ErrCopilotAppGrantConflict) {
		t.Fatalf("recheck error = %v, want conflict", err)
	}
}

func TestCopilotGrantRotationRequiresCompleteExpiringPair(t *testing.T) {
	service, _ := newCopilotGrantTestService(t)
	service.newCopilotGrantClient = func(clientID, clientSecret string) *GitHubOAuthClient {
		client := NewGitHubOAuthClient(clientID, clientSecret)
		client.httpClient.Transport = copilotGrantRoundTrip(func(req *http.Request) (*http.Response, error) {
			switch {
			case strings.HasSuffix(req.URL.Path, "/applications/client-1/token"):
				return jsonResponse(http.StatusOK, map[string]any{
					"user":       map[string]any{"id": 11, "login": "octocat"},
					"app":        map[string]any{"client_id": "client-1", "id": 101},
					"expires_at": time.Now().UTC().Add(8 * time.Hour).Format(time.RFC3339),
				}), nil
			case strings.HasSuffix(req.URL.Path, "/login/oauth/access_token"):
				return jsonResponse(http.StatusOK, map[string]any{"access_token": "ghu_incomplete"}), nil
			default:
				return nil, nil
			}
		})
		return client
	}
	now := time.Now().UTC()
	info, err := service.ImportCopilotAppGrant(context.Background(), "user-1", CopilotAppGrantImportRequest{
		WorkspaceID: "ws-1", AppClientID: "client-1", AppClientSecret: "secret-1",
		AccessToken: "ghu_expired", RefreshToken: "ghr_refresh",
		AccessExpiresAt: now.Add(8 * time.Hour), RefreshExpiresAt: now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	expireCopilotGrant(t, service, info.ID)
	access, err := service.ResolveCopilotAppGrant(context.Background(), CopilotAppGrantResolveRequest{
		ActorUserID: "user-1", WorkspaceID: "ws-1", GrantID: info.ID, Purpose: "copilot",
	})
	if !errors.Is(err, ErrCopilotAppGrantRequired) || access.AccessToken != "" {
		t.Fatalf("incomplete rotation = %+v, %v; want reauthorization", access, err)
	}
}

func TestCopilotGrantRecoversExpiredPendingAccessToken(t *testing.T) {
	service, _ := newCopilotGrantTestService(t)
	var refreshes atomic.Int64
	service.newCopilotGrantClient = func(clientID, clientSecret string) *GitHubOAuthClient {
		client := NewGitHubOAuthClient(clientID, clientSecret)
		client.httpClient.Transport = copilotGrantRoundTrip(func(req *http.Request) (*http.Response, error) {
			switch {
			case strings.HasSuffix(req.URL.Path, "/login/oauth/access_token"):
				refreshes.Add(1)
				return jsonResponse(http.StatusOK, map[string]any{
					"access_token": "ghu_recovered", "refresh_token": "ghr_recovered", "expires_in": 3600,
				}), nil
			case strings.HasSuffix(req.URL.Path, "/user"):
				return jsonResponse(http.StatusOK, map[string]any{"id": 11, "login": "octocat"}), nil
			default:
				return jsonResponse(http.StatusOK, map[string]any{
					"user":       map[string]any{"id": 11, "login": "octocat"},
					"app":        map[string]any{"client_id": "client-1", "id": 101},
					"expires_at": time.Now().UTC().Add(8 * time.Hour).Format(time.RFC3339),
				}), nil
			}
		})
		return client
	}
	now := time.Now().UTC()
	info, err := service.ImportCopilotAppGrant(context.Background(), "user-1", CopilotAppGrantImportRequest{
		WorkspaceID: "ws-1", AppClientID: "client-1", AppClientSecret: "secret-1",
		AccessToken: "ghu_initial", RefreshToken: "ghr_initial",
		AccessExpiresAt: now.Add(8 * time.Hour), RefreshExpiresAt: now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	bundle := loadCopilotGrantBundle(t, service, info.ID)
	bundle.Status = copilotGrantStatusPending
	bundle.Pending = &copilotGrantTokens{
		AccessToken: "ghu_staged_expired", RefreshToken: "ghr_staged",
		AccessExpiresAt: now.Add(-time.Minute), RefreshExpiresAt: timePointer(now.Add(24 * time.Hour)),
	}
	bundle.Revision++
	if err := service.writeCopilotGrant(context.Background(), service.copilotGrantKey(bundle), bundle); err != nil {
		t.Fatal(err)
	}
	access, err := service.ResolveCopilotAppGrant(context.Background(), CopilotAppGrantResolveRequest{
		ActorUserID: "user-1", WorkspaceID: "ws-1", GrantID: info.ID, Purpose: "copilot",
	})
	if err != nil || access.AccessToken != "ghu_recovered" {
		t.Fatalf("recovered access = %+v, %v", access, err)
	}
	if got := refreshes.Load(); got != 1 {
		t.Fatalf("staged refresh exchanges = %d, want 1", got)
	}
	activated := loadCopilotGrantBundle(t, service, info.ID)
	if activated.Status != copilotGrantStatusActive || activated.AccessToken != "ghu_recovered" ||
		activated.RefreshToken != "ghr_recovered" || activated.Pending != nil {
		t.Fatalf("activated grant = %+v", activated)
	}
}

func TestCopilotGrantImportFencedByWorkspaceDeletion(t *testing.T) {
	service, secrets := newCopilotGrantTestService(t)
	service.newCopilotGrantClient = func(clientID, clientSecret string) *GitHubOAuthClient {
		client := NewGitHubOAuthClient(clientID, clientSecret)
		client.httpClient.Transport = copilotGrantRoundTrip(func(*http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusOK, map[string]any{
				"user":       map[string]any{"id": 11, "login": "octocat"},
				"app":        map[string]any{"client_id": "client-1", "id": 101},
				"expires_at": time.Now().UTC().Add(8 * time.Hour).Format(time.RFC3339),
			}), nil
		})
		return client
	}
	authorizations := 0
	service.workspaceAuthorizer = func(context.Context, string) error {
		authorizations++
		if authorizations > 1 {
			return repoerrors.ErrWorkspaceNotFound
		}
		return nil
	}
	now := time.Now().UTC()
	_, err := service.ImportCopilotAppGrant(context.Background(), "user-1", CopilotAppGrantImportRequest{
		WorkspaceID: "ws-1", AppClientID: "client-1", AppClientSecret: "secret-1",
		AccessToken: "ghu_access", RefreshToken: "ghr_refresh",
		AccessExpiresAt: now.Add(8 * time.Hour), RefreshExpiresAt: now.Add(24 * time.Hour),
	})
	if !errors.Is(err, repoerrors.ErrWorkspaceNotFound) {
		t.Fatalf("import error = %v, want workspace not found", err)
	}
	ids, listErr := secrets.ListIDs(context.Background())
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(ids) != 0 {
		t.Fatalf("import stored grants after workspace deletion: %v", ids)
	}
}

func TestDeleteWorkspaceGrantsContinuesAfterReadFailure(t *testing.T) {
	service, secrets := newCopilotGrantTestService(t)
	now := time.Now().UTC()
	bad := copilotGrantBundle{
		ID: "bad", WorkspaceID: "ws-1", UserID: "user-1", Host: "github.com",
		AppClientID: "client-1", AppClientSecret: "secret", GitHubUserID: 11, Login: "octocat",
		AccessToken: "ghu_bad", Status: copilotGrantStatusActive, Revision: 1,
		CreatedAt: now, UpdatedAt: now,
	}
	good := bad
	good.ID, good.GitHubUserID, good.AppClientID = "good", 12, "client-2"
	for _, bundle := range []copilotGrantBundle{bad, good} {
		if err := service.writeCopilotGrant(context.Background(), service.copilotGrantKey(bundle), bundle); err != nil {
			t.Fatal(err)
		}
	}
	fake := secrets.(*fakeConnectionSecrets)
	fake.revealErr = errors.New("secret read failed")
	fake.revealErrKey = service.copilotGrantKey(bad)
	err := service.DeleteWorkspaceCopilotGrants(context.Background(), "ws-1")
	if err == nil || !strings.Contains(err.Error(), "secret read failed") {
		t.Fatalf("cleanup error = %v, want the read failure", err)
	}
	fake.revealErr = nil
	if _, found, _ := service.readCopilotGrant(context.Background(), service.copilotGrantKey(good)); found {
		t.Fatal("cleanup stopped before deleting the healthy grant")
	}
	if _, found, _ := service.readCopilotGrant(context.Background(), service.copilotGrantKey(bad)); !found {
		t.Fatal("failed grant record was unexpectedly removed")
	}
}
