package secrets

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/stretchr/testify/require"
)

func TestSharedSecretMaintainerHTTPContract(t *testing.T) {
	svc, store := newSharedTestService(t, map[string]authz.WorkspaceRole{
		"owner": authz.WorkspaceRoleOwner, "first": authz.WorkspaceRoleMaintainer, "second": authz.WorkspaceRoleMaintainer,
	})
	svc.SetWorkspaceAuthorizer(func(context.Context, string) error { return ErrForbidden })
	router := newSecretsHTTPRouter(t, svc)
	request := func(user, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body)).WithContext(sharedTestContext(user))
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		return response
	}
	created := request("first", http.MethodPost, "/api/v1/secrets", `{"name":"team","value":"synthetic","owner_kind":"workspace","scope":"workspace","workspace_id":"ws","use_policy":"collaborators","team_managed":false}`)
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	var team SecretListItem
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &team))
	require.True(t, team.TeamManaged)
	require.True(t, team.CanManage)
	protected := createSharedSecret(t, svc, sharedTestContext("owner"), "ws", "central", "central-value", UsePolicyOwner)
	changed := request("second", http.MethodPut, "/api/v1/secrets/"+team.ID+"?workspace_id=ws", `{"name":"edited","team_managed":false}`)
	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	denied := request("second", http.MethodPut, "/api/v1/secrets/"+protected.ID+"?workspace_id=ws", `{"name":"attack","team_managed":true}`)
	require.Equal(t, http.StatusForbidden, denied.Code, denied.Body.String())
	listed := request("second", http.MethodGet, "/api/v1/secrets?scope=workspace&workspace_id=ws", "")
	require.Equal(t, http.StatusOK, listed.Code, listed.Body.String())
	require.NotContains(t, listed.Body.String(), "central-value")
	var items []*SecretListItem
	require.NoError(t, json.Unmarshal(listed.Body.Bytes(), &items))
	require.Len(t, items, 2)
	for _, item := range items {
		require.Equal(t, item.TeamManaged, item.CanManage)
	}
	stored, err := store.GetShared(context.Background(), team.ID, "ws")
	require.NoError(t, err)
	require.True(t, stored.TeamManaged)
	require.Equal(t, "edited", stored.Name)
}
