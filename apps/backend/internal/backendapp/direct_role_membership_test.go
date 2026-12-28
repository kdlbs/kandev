package backendapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/config"
	taskhandlers "github.com/kandev/kandev/internal/task/handlers"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

const directRoleOrg = "org-default"

// directRoleIdentity is the identity an authenticated request carries.
func directRoleIdentity(userID string, role authn.Role) authn.Identity {
	return authn.Identity{UserID: userID, OrgID: directRoleOrg, Role: role}
}

// @covers AC-WORKSPACES-ORG-UNITS-004.6 AC-WORKSPACES-ORG-UNITS-004.7
//
// The services come from provideServices with authentication on and
// multi-tenancy off, over accounts and workspaces that carry an organization id.
func TestDirectRoleMembershipWithMultiTenancyOff(t *testing.T) {
	services, _, repos := provideTestServices(t, "test-direct-role", func(cfg *config.Config) {
		cfg.Features.Auth = true
	})
	taskservice.SetTenancyEnforced(false)
	ctx := context.Background()

	for _, user := range []struct{ id, role, status, org string }{
		{"owner", "member", "active", directRoleOrg},
		{"guest-viewer", "guest", "active", directRoleOrg},
		{"guest-collaborator", "guest", "active", directRoleOrg},
		{"member-maintainer", "member", "active", directRoleOrg},
		{"disabled", "member", "disabled", directRoleOrg},
		{"disabled-other-org", "member", "disabled", "org-other"},
		{"disabled-no-org", "member", "disabled", ""},
		{"other-org", "member", "active", "org-other"},
		{"no-org", "member", "active", ""},
	} {
		require.NoError(t, repos.UserAccounts.CreateUser(ctx, &usermodels.User{
			ID: user.id, Email: user.id + "@example.test", DisplayName: user.id,
			Role: user.role, Status: user.status, OrgID: user.org,
		}))
	}

	ownerCtx := authn.WithIdentity(ctx, directRoleIdentity("owner", authn.RoleMember))
	shared, err := services.Task.CreateWorkspace(ownerCtx, &taskservice.CreateWorkspaceRequest{Name: "shared"})
	require.NoError(t, err)
	private, err := services.Task.CreateWorkspace(ownerCtx, &taskservice.CreateWorkspaceRequest{Name: "private"})
	require.NoError(t, err)
	require.Equal(t, directRoleOrg, shared.OrgID)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(authn.WithIdentity(
			c.Request.Context(), directRoleIdentity("owner", authn.RoleMember)))
	})
	taskhandlers.RegisterMemberRoutes(router, services.Task, newTestLogger())
	send := func(method, path, body string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(method, path, strings.NewReader(body)))
		return response
	}
	membersPath := "/api/v1/workspaces/" + shared.ID + "/members/"

	for _, grant := range []struct {
		userID, role string
		orgRole      authn.Role
	}{
		{"guest-viewer", "viewer", authn.Role("guest")},
		{"guest-collaborator", "collaborator", authn.Role("guest")},
		{"member-maintainer", "maintainer", authn.RoleMember},
	} {
		t.Run("adds "+grant.userID, func(t *testing.T) {
			memberCtx := authn.WithIdentity(ctx, directRoleIdentity(grant.userID, grant.orgRole))
			_, err := services.Task.GetWorkspace(memberCtx, shared.ID)
			require.Error(t, err, "no access before the direct role")

			response := send(http.MethodPut, membersPath+grant.userID, `{"role":"`+grant.role+`"}`)
			require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			member, err := repos.Task.GetWorkspaceMember(ctx, shared.ID, grant.userID)
			require.NoError(t, err)
			require.NotNil(t, member)
			assert.Equal(t, grant.role, member.Role)

			_, err = services.Task.GetWorkspace(memberCtx, shared.ID)
			assert.NoError(t, err)
			_, err = services.Task.GetWorkspace(memberCtx, private.ID)
			assert.Error(t, err, "a direct role must not reach another workspace")
		})
	}

	for _, refusal := range []struct{ userID, body string }{
		{"unknown", `{"error":"user not found"}`},
		{"other-org", `{"error":"user not found"}`},
		{"no-org", `{"error":"user not found"}`},
		{"disabled", `{"error":"user account is disabled"}`},
		{"disabled-other-org", `{"error":"user not found"}`},
		{"disabled-no-org", `{"error":"user not found"}`},
	} {
		t.Run("refuses "+refusal.userID, func(t *testing.T) {
			response := send(http.MethodPut, membersPath+refusal.userID, `{"role":"viewer"}`)
			assert.Equal(t, http.StatusBadRequest, response.Code)
			assert.JSONEq(t, refusal.body, response.Body.String())
			member, err := repos.Task.GetWorkspaceMember(ctx, shared.ID, refusal.userID)
			require.NoError(t, err)
			assert.Nil(t, member)
		})
	}

	t.Run("transfers ownership", func(t *testing.T) {
		response := send(http.MethodPost, "/api/v1/workspaces/"+shared.ID+"/transfer-ownership",
			`{"user_id":"member-maintainer"}`)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		workspace, err := repos.Task.GetWorkspace(ctx, shared.ID)
		require.NoError(t, err)
		assert.Equal(t, "member-maintainer", workspace.OwnerID)
	})

	t.Run("names an executor owner", func(t *testing.T) {
		_, err := services.Task.CreateExecutor(ownerCtx, &taskservice.CreateExecutorRequest{
			Name: "owned", Type: models.ExecutorTypeLocal,
			Status: models.ExecutorStatusActive, OwnerUserID: "owner",
		})
		assert.NoError(t, err)
	})
}
