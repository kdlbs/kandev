package secrets

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
)

func TestDeleteOrgSecretRoutesTenantWhenVisibilityLookupFails(t *testing.T) {
	svc, _ := orgTestService(t)
	failVisibility := false
	svc.SetSharedSecretAuthority(func(_ context.Context, workspaceID, _ string) (authz.Decision, error) {
		if failVisibility && workspaceID == "flaky" {
			return authz.Denied(), errors.New("workspace authority unavailable")
		}
		return authz.Decision{Role: authz.WorkspaceRoleOwner, Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleOwner)}, nil
	})
	adminCtx := orgContext(authn.RoleAdmin, "tenant")
	item, err := svc.Create(adminCtx, &CreateSecretRequest{
		Name: "CENTRAL", Value: "synthetic", OwnerKind: OwnerKindOrg,
		AccessPolicy: AccessPolicySelectedWorkspaces, AllowedWorkspaceIDs: []string{"flaky"},
	})
	require.NoError(t, err)

	failVisibility = true
	recorder := &changeRecorder{}
	svc.SetChangePublisher(recorder.publish)
	var routedSecret, routedOrg string
	svc.SetWorkspaceProfileSlotRouter(func(_ context.Context, secretID, orgID string) ([]string, error) {
		routedSecret, routedOrg = secretID, orgID
		if orgID == "" {
			return nil, nil
		}
		return []string{"ws-affected"}, nil
	})
	router := newSecretsHTTPRouter(t, svc)
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/secrets/"+item.ID+"?force=true", nil).WithContext(adminCtx)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	require.Equal(t, item.ID, routedSecret)
	require.Equal(t, "tenant", routedOrg)
	require.Equal(t, []ChangeEvent{
		{ActorUserID: "admin"},
		{WorkspaceID: "ws-affected"},
	}, recorder.take())
}
