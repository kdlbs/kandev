package secrets

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/stretchr/testify/require"
)

func TestOrgSecretHTTPManagementAndWorkspacePicker(t *testing.T) {
	store := newTestSQLiteStore(t)
	svc := NewService(NewUserVisibleStore(store), testLogger(t))
	svc.SetAuthEnabled(func() bool { return true })
	svc.SetSharedSecretAuthority(sharedAuthorityForRoles(map[string]authz.WorkspaceRole{
		"admin": authz.WorkspaceRoleOwner, "manager": authz.WorkspaceRoleOwner,
		"member": authz.WorkspaceRoleCollaborator,
	}))
	svc.SetReferenceChecker(func(context.Context, string) ([]Reference, error) { return nil, nil })
	router := newSecretsHTTPRouter(t, svc)
	request := func(user string, role authn.Role, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(authn.WithIdentity(req.Context(), authn.Identity{UserID: user, Role: role}))
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		return response
	}
	created := request("admin", authn.RoleAdmin, http.MethodPost, "/api/v1/secrets", `{"name":"org-http-fixture","value":"synthetic-org-http-value","owner_kind":"org","access_policy":"org"}`)
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	var item SecretListItem
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &item))
	require.Equal(t, "org", string(item.OwnerKind))
	require.NotContains(t, created.Body.String(), "synthetic-org-http-value")
	// The same endpoint exposes only metadata eligible in the consuming workspace.
	listed := request("member", authn.RoleMember, http.MethodGet, "/api/v1/secrets?workspace_id=ws-1&include_org=true", "")
	require.Equal(t, http.StatusOK, listed.Code, listed.Body.String())
	require.Contains(t, listed.Body.String(), item.ID)
	require.NotContains(t, listed.Body.String(), "synthetic-org-http-value")
	managed := request("admin", authn.RoleAdmin, http.MethodGet, "/api/v1/secrets?owner_kind=org", "")
	require.Equal(t, http.StatusOK, managed.Code, managed.Body.String())
	require.Contains(t, managed.Body.String(), item.ID)
	denied := request("manager", authn.RoleMember, http.MethodPut, "/api/v1/secrets/"+item.ID, `{"value":"must-not-be-written","access_policy":"admins_only"}`)
	require.Equal(t, http.StatusForbidden, denied.Code, denied.Body.String())
	revealed := request("admin", authn.RoleAdmin, http.MethodPost, "/api/v1/secrets/"+item.ID+"/reveal", "")
	require.Equal(t, http.StatusOK, revealed.Code, revealed.Body.String())
	require.JSONEq(t, `{"value":"synthetic-org-http-value"}`, revealed.Body.String())
	require.Equal(t, 0, usageCount(t, store, item.ID))
}
