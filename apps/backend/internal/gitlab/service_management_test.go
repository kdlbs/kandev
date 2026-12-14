package gitlab

import (
	"context"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/integrations/workspacescope"
	"github.com/stretchr/testify/require"
)

func TestMaintainerGitLabConfigAuthority(t *testing.T) {
	store := newTestStore(t)
	for _, id := range []string{"protected", "team", "target"} {
		seedWorkspace(t, store, id)
	}
	secrets := &configTestSecrets{values: make(map[string]string)}
	svc := newWorkspaceConfigService(t, store, secrets)
	require.NoError(t, store.UpsertConfigForWorkspace(t.Context(), "protected", &GitLabConfig{Host: "https://gitlab.example", AuthMethod: AuthMethodPAT}))
	secrets.values[SecretKeyForWorkspace("protected")] = "central-token"
	svc.SetWorkspaceDecisionAuthorizer(func(ctx context.Context, _ string) (authz.Decision, error) {
		identity, _ := authn.IdentityFromContext(ctx)
		if identity.UserID != "alice" && identity.UserID != "bob" {
			return authz.Denied(), nil
		}
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	alice := authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice"})
	bob := authn.WithIdentity(t.Context(), authn.Identity{UserID: "bob"})
	req := &SetConfigRequest{Host: "https://gitlab.example", AuthMethod: AuthMethodPAT, Token: "team-token"}
	_, err := svc.SetConfigForWorkspace(alice, "protected", req)
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	require.ErrorIs(t, svc.DeleteConfigForWorkspace(alice, "protected"), workspacescope.ErrManagementForbidden)
	_, err = svc.CopyConfigToWorkspace(alice, "protected", "target")
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	svc.workspaceClientFn = func(_ context.Context, cfg *GitLabConfig, _ string) (Client, error) {
		client := NewMockClient(cfg.Host)
		client.SetUser("team")
		return client, nil
	}
	team, err := svc.SetConfigForWorkspace(alice, "team", req)
	require.NoError(t, err)
	require.True(t, team.TeamManaged)
	require.True(t, team.CanManage)
	req.Token = "bob-token"
	_, err = svc.SetConfigForWorkspace(bob, "team", req)
	require.NoError(t, err)
	_, err = svc.CopyConfigToWorkspace(bob, "team", "protected")
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	require.Equal(t, "central-token", secrets.values[SecretKeyForWorkspace("protected")])
	secrets.values[SecretKeyForWorkspace("target")] = "retained-central"
	_, err = svc.SetConfigForWorkspace(alice, "target", &SetConfigRequest{Host: DefaultHost, AuthMethod: AuthMethodPAT})
	require.ErrorIs(t, err, ErrInvalidConfig)
	require.Equal(t, "retained-central", secrets.values[SecretKeyForWorkspace("target")])
	require.NoError(t, svc.DeleteConfigForWorkspace(bob, "team"))
}

func TestMaintainerGitLabAmbientCredentialsDeniedBeforeClient(t *testing.T) {
	store := newTestStore(t)
	seedWorkspace(t, store, "target")
	seedWorkspace(t, store, "source")
	svc := newWorkspaceConfigService(t, store, &configTestSecrets{values: make(map[string]string)})
	svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	alice := t.Context()
	clientCalls := 0
	svc.workspaceClientFn = func(_ context.Context, cfg *GitLabConfig, _ string) (Client, error) {
		clientCalls++
		client := NewMockClient(cfg.Host)
		client.SetUser("team")
		return client, nil
	}
	_, err := svc.SetConfigForWorkspace(alice, "target", &SetConfigRequest{Host: DefaultHost, AuthMethod: AuthMethodPAT, Token: "own-token"})
	require.NoError(t, err)
	beforeAmbient := clientCalls
	require.Positive(t, beforeAmbient)

	router := gin.New()
	NewController(svc, newTestLogger(t)).RegisterHTTPRoutes(router)
	response := watchScopeRequest(t, router, http.MethodPost, "/api/v1/gitlab/config/test?workspace_id=target",
		map[string]string{"host": DefaultHost, "auth_method": AuthMethodEnvironment})
	require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())

	for _, method := range []string{AuthMethodEnvironment, AuthMethodGLab, " environment ", " " + AuthMethodGLab + " "} {
		_, err = svc.SetConfigForWorkspace(alice, "target", &SetConfigRequest{Host: DefaultHost, AuthMethod: method})
		require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
		_, err = svc.TestConfigForWorkspace(alice, "target", &SetConfigRequest{Host: DefaultHost, AuthMethod: method})
		require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	}
	for _, method := range []string{AuthMethodEnvironment, AuthMethodGLab} {
		require.NoError(t, store.UpsertConfigForWorkspace(t.Context(), "source", &GitLabConfig{TeamManaged: true, Host: DefaultHost, AuthMethod: method}))
		_, err = svc.CopyConfigToWorkspace(alice, "source", "target")
		require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
		require.NoError(t, store.UpsertConfigForWorkspace(t.Context(), "target", &GitLabConfig{TeamManaged: true, Host: DefaultHost, AuthMethod: method}))
		_, err = svc.SetConfigForWorkspace(alice, "target", &SetConfigRequest{})
		require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
		_, err = svc.TestConfigForWorkspace(alice, "target", &SetConfigRequest{})
		require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	}
	require.Equal(t, beforeAmbient, clientCalls)
	require.NoError(t, store.DeleteConfigForWorkspace(t.Context(), "target"))
}
