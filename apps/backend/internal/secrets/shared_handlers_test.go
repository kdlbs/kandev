package secrets

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/authz"
)

func TestSharedSecretReferencesForbiddenForNonManager(t *testing.T) {
	roles := map[string]authz.WorkspaceRole{
		"owner": authz.WorkspaceRoleOwner, "collab": authz.WorkspaceRoleCollaborator,
	}
	store := newTestSQLiteStore(t)
	svc := NewService(NewUserVisibleStore(store), testLogger(t))
	svc.SetAuthEnabled(func() bool { return true })
	svc.SetSharedSecretAuthority(sharedAuthorityForRoles(roles))
	item := createSharedSecret(t, svc, sharedTestContext("owner"), "ws-1", "TEAM_KEY", "value", "")
	router := newSecretsHTTPRouter(t, svc)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/secrets/"+item.ID+"/references?workspace_id=ws-1", nil)
	req = req.WithContext(sharedTestContext("collab"))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
}

func TestListSharedSecretUses(t *testing.T) {
	roles := map[string]authz.WorkspaceRole{
		"owner": authz.WorkspaceRoleOwner, "collab": authz.WorkspaceRoleCollaborator,
	}
	store := newTestSQLiteStore(t)
	svc := NewService(NewUserVisibleStore(store), testLogger(t))
	svc.SetAuthEnabled(func() bool { return true })
	svc.SetSharedSecretAuthority(sharedAuthorityForRoles(roles))
	item := createSharedSecret(t, svc, sharedTestContext("owner"), "ws-1", "TEAM_KEY", "value", "")
	if err := store.InsertSharedSecretUse(context.Background(), &SharedSecretUse{
		SecretID: item.ID, WorkspaceID: "ws-1", TaskID: "task-1", ActorUserID: "collab", EnvKey: "TEAM_KEY",
	}); err != nil {
		t.Fatalf("insert use: %v", err)
	}
	svc.SetSharedSecretUsageEnrichers(
		func(context.Context, string) (string, error) { return "Bruno Lima", nil },
		func(context.Context, string) (string, error) { return "Nightly triage", nil },
	)
	router := newSecretsHTTPRouter(t, svc)

	for _, tc := range []struct {
		user string
		want int
	}{{"owner", http.StatusOK}, {"collab", http.StatusForbidden}} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/secrets/"+item.ID+"/uses?workspace_id=ws-1", nil)
		req = req.WithContext(sharedTestContext(tc.user))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("%s status = %d, want %d: %s", tc.user, rec.Code, tc.want, rec.Body.String())
		}
		if tc.want != http.StatusOK {
			continue
		}
		var uses []*SharedSecretUse
		if err := json.Unmarshal(rec.Body.Bytes(), &uses); err != nil {
			t.Fatalf("decode uses: %v", err)
		}
		if len(uses) != 1 || uses[0].ActorName != "Bruno Lima" || uses[0].TaskTitle != "Nightly triage" {
			t.Fatalf("uses = %+v", uses)
		}
	}
}
