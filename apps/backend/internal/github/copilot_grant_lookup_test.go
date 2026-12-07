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
