package github

import (
	"context"
	"testing"
	"time"
)

func TestCopilotGrantLookupReadsOnlyTheRequestedRecord(t *testing.T) {
	service, secrets := newCopilotGrantTestService(t)
	now := time.Now().UTC()
	makeBundle := func(id, clientID string, userID int64) copilotGrantBundle {
		return copilotGrantBundle{
			ID: id, WorkspaceID: "ws-1", UserID: "user-1", Host: "github.com",
			AppClientID: clientID, AppClientSecret: "secret", GitHubUserID: userID, Login: "octocat",
			AccessToken: "ghu_access", RefreshToken: "ghr_refresh", Status: copilotGrantStatusActive,
			AccessExpiresAt: now.Add(time.Hour), Revision: 1, CreatedAt: now, UpdatedAt: now,
		}
	}
	first := makeBundle("", "client-1", 11)
	first.ID = copilotGrantIDForKey(service.copilotGrantKey(first))
	second := makeBundle("", "client-2", 12)
	second.ID = copilotGrantIDForKey(service.copilotGrantKey(second))
	for _, bundle := range []copilotGrantBundle{first, second} {
		if err := service.writeCopilotGrant(context.Background(), service.copilotGrantKey(bundle), bundle); err != nil {
			t.Fatal(err)
		}
	}
	fake := secrets.(*fakeConnectionSecrets)
	fake.mu.Lock()
	fake.revealCalls = 0
	fake.mu.Unlock()
	foundKey, found, err := service.findCopilotGrantByID(context.Background(), second.ID)
	if err != nil || found.ID != second.ID || foundKey != service.copilotGrantKey(second) {
		t.Fatalf("lookup = %q, %+v, %v", foundKey, found, err)
	}
	fake.mu.Lock()
	calls := fake.revealCalls
	fake.mu.Unlock()
	if calls != 1 {
		t.Fatalf("lookup decrypted %d grants, want only the requested record", calls)
	}
}

func TestCopilotGrantRevokeDropsStagedRetry(t *testing.T) {
	service, _ := newCopilotGrantTestService(t)
	now := time.Now().UTC()
	bundle := copilotGrantBundle{
		WorkspaceID: "ws-1", UserID: "user-1", Host: "github.com",
		AppClientID: "client-1", AppClientSecret: "secret", GitHubUserID: 11, Login: "octocat",
		AccessToken: "ghu_access", RefreshToken: "ghr_refresh", Status: copilotGrantStatusActive,
		AccessExpiresAt: now.Add(time.Hour), Revision: 1, CreatedAt: now, UpdatedAt: now,
	}
	bundle.ID = copilotGrantIDForKey(service.copilotGrantKey(bundle))
	if err := service.writeCopilotGrant(context.Background(), service.copilotGrantKey(bundle), bundle); err != nil {
		t.Fatal(err)
	}
	service.rememberCopilotGrantRetry(bundle)
	if err := service.RevokeCopilotAppGrant(context.Background(), "user-1", bundle.ID); err != nil {
		t.Fatal(err)
	}
	service.copilotRetryMu.Lock()
	_, retained := service.copilotRetry[bundle.ID]
	service.copilotRetryMu.Unlock()
	if retained {
		t.Fatal("revoke retained a staged pair for the deleted grant")
	}
}

func TestWorkspaceGrantCleanupDropsStagedRetries(t *testing.T) {
	service, _ := newCopilotGrantTestService(t)
	now := time.Now().UTC()
	makeBundle := func(workspaceID, clientID string, userID int64) copilotGrantBundle {
		bundle := copilotGrantBundle{
			WorkspaceID: workspaceID, UserID: "user-1", Host: "github.com",
			AppClientID: clientID, AppClientSecret: "secret", GitHubUserID: userID, Login: "octocat",
			AccessToken: "ghu_access", RefreshToken: "ghr_refresh", Status: copilotGrantStatusActive,
			AccessExpiresAt: now.Add(time.Hour), Revision: 1, CreatedAt: now, UpdatedAt: now,
		}
		bundle.ID = copilotGrantIDForKey(service.copilotGrantKey(bundle))
		return bundle
	}
	removed := makeBundle("ws-1", "client-1", 11)
	retained := makeBundle("ws-2", "client-2", 12)
	for _, bundle := range []copilotGrantBundle{removed, retained} {
		if err := service.writeCopilotGrant(context.Background(), service.copilotGrantKey(bundle), bundle); err != nil {
			t.Fatal(err)
		}
		service.rememberCopilotGrantRetry(bundle)
	}
	if err := service.DeleteWorkspaceCopilotGrants(context.Background(), "ws-1"); err != nil {
		t.Fatal(err)
	}
	service.copilotRetryMu.Lock()
	defer service.copilotRetryMu.Unlock()
	if _, ok := service.copilotRetry[removed.ID]; ok {
		t.Fatal("workspace cleanup retained a staged pair for the deleted workspace")
	}
	if _, ok := service.copilotRetry[retained.ID]; !ok {
		t.Fatal("workspace cleanup dropped another workspace's staged pair")
	}
}
