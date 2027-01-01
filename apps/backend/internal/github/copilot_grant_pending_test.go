package github

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCopilotGrantPendingRecoveryCoalescesAcrossCallers(t *testing.T) {
	service, _ := newCopilotGrantTestService(t)
	var refreshes atomic.Int32
	refreshStarted := make(chan struct{}, 1)
	release := make(chan struct{})
	service.newCopilotGrantClient = func(clientID, clientSecret string) *GitHubOAuthClient {
		client := NewGitHubOAuthClient(clientID, clientSecret)
		client.httpClient.Transport = copilotGrantRoundTrip(func(req *http.Request) (*http.Response, error) {
			switch {
			case strings.HasSuffix(req.URL.Path, "/login/oauth/access_token"):
				if refreshes.Add(1) > 1 {
					return jsonResponse(http.StatusBadRequest, map[string]any{"error": "invalid_grant"}), nil
				}
				select {
				case refreshStarted <- struct{}{}:
				default:
				}
				select {
				case <-release:
				case <-req.Context().Done():
					return nil, req.Context().Err()
				}
				return jsonResponse(http.StatusOK, map[string]any{
					"access_token": "ghu_pending_recovered", "refresh_token": "ghr_pending_recovered",
					"expires_in": 3600,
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
		RefreshExpiresAt: now.Add(24 * time.Hour),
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
	results := make(chan error, 2)
	resolve := func() {
		access, err := service.ResolveCopilotAppGrant(context.Background(), CopilotAppGrantResolveRequest{
			ActorUserID: "user-1", WorkspaceID: "ws-1", GrantID: info.ID, Purpose: "copilot",
		})
		if err == nil && access.AccessToken != "ghu_pending_recovered" {
			err = errors.New("unexpected pending access token")
		}
		results <- err
	}
	go resolve()
	<-refreshStarted
	go resolve()
	time.Sleep(20 * time.Millisecond)
	close(release)
	for range 2 {
		if err := <-results; err != nil {
			t.Fatalf("pending recovery = %v", err)
		}
	}
	if got := refreshes.Load(); got != 1 {
		t.Fatalf("pending refresh exchanges = %d, want 1", got)
	}
}
