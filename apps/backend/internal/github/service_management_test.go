package github

import (
	"context"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/common/githubhost"
	"github.com/kdlbs/kandev/apps/backend/internal/integrations/workspacescope"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMaintainerGitHubConnectionAuthority(t *testing.T) {
	svc, secrets := newWorkspaceConnectionService(t, "octocat")
	central, err := svc.SetWorkspaceConnection(t.Context(), "ws-1", SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Token: "central-token"})
	require.NoError(t, err)
	require.False(t, central.TeamManaged)
	svc.SetWorkspaceDecisionAuthorizer(func(ctx context.Context, _ string) (authz.Decision, error) {
		identity, _ := authn.IdentityFromContext(ctx)
		if identity.UserID != "alice" && identity.UserID != "bob" {
			return authz.Denied(), nil
		}
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	alice := authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice"})
	bob := authn.WithIdentity(t.Context(), authn.Identity{UserID: "bob"})
	_, err = svc.SetWorkspaceConnection(alice, "ws-1", SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Token: "replacement"})
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	require.ErrorIs(t, svc.DeleteWorkspaceConnection(alice, "ws-1"), workspacescope.ErrManagementForbidden)
	require.ErrorIs(t, svc.CopyWorkspaceConnectionToWorkspace(alice, "ws-1", "target"), workspacescope.ErrManagementForbidden)
	_, err = svc.StartAppInstallation(alice, "ws-1", "alice", "unknown")
	// The missing deployment App is reported without starting a flow; direct adapter rejects replacement independently.
	require.ErrorIs(t, err, ErrGitHubNotConfigured)
	err = (&serviceAppConnectionStore{service: svc}).ReplaceWorkspaceConnection(alice, &WorkspaceConnection{WorkspaceID: "ws-1", CredentialGeneration: central.CredentialGeneration + 1}, workspaceConnectionExpectation(central))
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	require.Equal(t, "central-token", secrets.values[WorkspacePATSecretKeyForHost("ws-1", central.GitHubHost)])
	require.NoError(t, func() error { _, err := svc.store.db.Exec(`INSERT INTO workspaces (id) VALUES ('team')`); return err }())
	team, err := svc.SetWorkspaceConnection(alice, "team", SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Token: "team-token"})
	require.NoError(t, err)
	require.True(t, team.TeamManaged)
	require.True(t, team.CanManage)
	_, err = svc.SetWorkspaceConnection(bob, "team", SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Token: "bob-token"})
	require.NoError(t, err)
	require.NoError(t, svc.DeleteWorkspaceConnection(bob, "team"))
}

func TestMaintainerGitHubOAuthCallbackRechecksAuthorityBeforeExchange(t *testing.T) {
	svc, _ := newWorkspaceConnectionService(t, "octocat")
	actor := authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice"})
	_, err := svc.SetWorkspaceConnection(actor, "ws-1", SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Token: "central-token"})
	require.NoError(t, err)
	oauth := &fakeGitHubAppOAuth{}
	installation := NewAppInstallationService(AppInstallationConfig{RegistrationID: "registration-test", Slug: "test-app", CallbackURL: "https://callback.example"}, NewOAuthFlowManager(svc.store), &serviceAppConnectionStore{service: svc}, &fakeAppInstallationVerifier{}, oauth)
	start, err := installation.Start(actor, "ws-1", "alice")
	require.NoError(t, err)
	svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	_, err = installation.Complete(actor, AppInstallationCallback{WorkspaceID: "ws-1", UserID: "alice", State: start.State, Code: "code", InstallationID: 1})
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	require.Empty(t, oauth.exchangeCode)
}

func TestMaintainerCannotCopyTeamGitHubCLICredentials(t *testing.T) {
	svc, _ := newWorkspaceConnectionService(t, "octocat")
	require.NoError(t, svc.store.UpsertWorkspaceConnection(t.Context(), &WorkspaceConnection{WorkspaceID: "ws-1", TeamManaged: true, Source: ConnectionSourceGHCLI, Login: "operator", GitHubHost: defaultGitHubHost, Status: ConnectionStatusActive}))
	seedConnectionWorkspaces(t, svc.store, "target")
	svc.SetWorkspaceDecisionAuthorizer(func(ctx context.Context, _ string) (authz.Decision, error) {
		identity, _ := authn.IdentityFromContext(ctx)
		role := authz.WorkspaceRoleMaintainer
		if identity.Role == authn.RoleAdmin {
			role = authz.WorkspaceRoleOwner
		}
		return authz.Decision{Scopes: authz.WorkspaceScopes(role)}, nil
	})
	member := authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice", Role: authn.RoleMember})
	require.ErrorIs(t, svc.CopyWorkspaceConnectionToWorkspace(member, "ws-1", "target"), ErrGHCLIOperatorRequired)
	target, err := svc.store.GetWorkspaceConnection(t.Context(), "target")
	require.NoError(t, err)
	require.Nil(t, target)
	admin := authn.WithIdentity(t.Context(), authn.Identity{UserID: "owner", Role: authn.RoleAdmin})
	require.NoError(t, svc.CopyWorkspaceConnectionToWorkspace(admin, "ws-1", "target"))
}

func TestTaskGitCredentialModeUsesPersistedConnectionAuthority(t *testing.T) {
	svc, _ := newWorkspaceConnectionService(t, "octocat")
	seedConnectionWorkspaces(t, svc.store, "team")
	for _, ws := range []string{"ws-1", "team"} {
		team := ws == "team"
		_, err := svc.SetWorkspaceConnection(t.Context(), ws, SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Token: "token", TeamManaged: &team})
		require.NoError(t, err)
		mode := TaskGitCredentialsModeExecutor
		_, err = svc.UpdateWorkspaceSettings(t.Context(), &UpdateWorkspaceSettingsRequest{WorkspaceID: ws, TaskGitCredentialsMode: &mode})
		require.NoError(t, err)
	}
	svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	mode := TaskGitCredentialsModeManaged
	_, err := svc.UpdateWorkspaceSettings(t.Context(), &UpdateWorkspaceSettingsRequest{WorkspaceID: "ws-1", TaskGitCredentialsMode: &mode})
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	stored, err := svc.store.GetWorkspaceSettings(t.Context(), "ws-1")
	require.NoError(t, err)
	require.Equal(t, TaskGitCredentialsModeExecutor, stored.TaskGitCredentialsMode)
	unchanged := TaskGitCredentialsModeExecutor
	_, err = svc.UpdateWorkspaceSettings(t.Context(), &UpdateWorkspaceSettingsRequest{WorkspaceID: "ws-1", TaskGitCredentialsMode: &unchanged})
	require.NoError(t, err)
	_, err = svc.UpdateWorkspaceSettings(t.Context(), &UpdateWorkspaceSettingsRequest{WorkspaceID: "team", TaskGitCredentialsMode: &mode})
	require.NoError(t, err)
}

func TestPublicInstallationCallbackReauthorizesStoredInitiator(t *testing.T) {
	for _, when := range []string{"before-exchange", "during-exchange", "account-before-exchange", "account-during-exchange", "allowed"} {
		t.Run(when, func(t *testing.T) {
			svc, _ := newWorkspaceConnectionService(t, "octocat")
			var role atomic.Value
			var active atomic.Bool
			active.Store(true)
			role.Store(authz.WorkspaceRoleMaintainer)
			svc.SetWorkspaceDecisionAuthorizer(func(ctx context.Context, _ string) (authz.Decision, error) {
				identity, ok := authn.IdentityFromContext(ctx)
				current := authz.WorkspaceRoleOwner
				if ok && identity.UserID == "alice" {
					current = role.Load().(authz.WorkspaceRole)
				}
				return authz.Decision{Role: current, Scopes: authz.WorkspaceScopes(current)}, nil
			})
			svc.SetInstallationActorContext(func(ctx context.Context, userID string) (context.Context, error) {
				if userID != "alice" || !active.Load() {
					return nil, errors.New("unknown initiator")
				}
				return authn.WithIdentity(ctx, authn.Identity{UserID: userID, Role: authn.RoleMember}), nil
			})
			oauth := &fakeGitHubAppOAuth{tokens: GitHubOAuthTokens{AccessToken: "provider-token"}, user: GitHubOAuthUser{ID: 11, Login: "alice"}, canAccess: true}
			if strings.HasSuffix(when, "during-exchange") {
				oauth.exchangeStarted = make(chan struct{}, 1)
				oauth.releaseExchange = make(chan struct{})
			}
			installation := NewAppInstallationService(AppInstallationConfig{RegistrationID: "registration-test", Slug: "test-app", CallbackURL: "https://callback.example"}, NewOAuthFlowManager(svc.store), &serviceAppConnectionStore{service: svc}, &fakeAppInstallationVerifier{installation: AppInstallation{ID: 42, AccountID: 7, AccountLogin: "team", AccountType: "Organization", Permissions: InstallationPermissions{"contents": PermissionWrite}}}, oauth)
			svc.appRegistrationRuntimes = map[string]*githubAppRuntime{"registration-test": {appInstallationAuth: installation}}
			require.NoError(t, svc.store.UpsertDeploymentAppRegistration(t.Context(), newAppRegistration("registration-test", 101, "Test App", time.Now().UTC())))
			start, err := installation.Start(authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice"}), "ws-1", "alice")
			require.NoError(t, err)
			if strings.HasSuffix(when, "before-exchange") {
				role.Store(authz.WorkspaceRoleViewer)
				if strings.HasPrefix(when, "account-") {
					active.Store(false)
				}
			}
			gin.SetMode(gin.TestMode)
			router := gin.New()
			controller := &Controller{service: svc, logger: testLogger(t)}
			router.GET("/registrations/:registrationId/install/callback", controller.httpCompleteAppInstallation)
			response := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/registrations/registration-test/install/callback?state="+start.State+"&code=code&installation_id=42", nil)
			finished := make(chan struct{})
			go func() { defer close(finished); router.ServeHTTP(response, request) }()
			if strings.HasSuffix(when, "during-exchange") {
				select {
				case <-oauth.exchangeStarted:
				case <-finished:
					t.Fatalf("callback ended before exchange: %s", response.Header().Get("Location"))
				}
				role.Store(authz.WorkspaceRoleViewer)
				if strings.HasPrefix(when, "account-") {
					active.Store(false)
				}
				close(oauth.releaseExchange)
			}
			<-finished
			stored, err := svc.store.GetWorkspaceConnection(t.Context(), "ws-1")
			require.NoError(t, err)
			if when == "allowed" {
				require.NotNil(t, stored, response.Header().Get("Location"))
				require.True(t, stored.TeamManaged)
				require.Contains(t, response.Header().Get("Location"), "app_connected")
			} else {
				require.Nil(t, stored, "a public callback must not inherit anonymous owner authority")
				require.False(t, strings.Contains(response.Header().Get("Location"), "app_connected"))
				if strings.HasSuffix(when, "before-exchange") {
					require.Empty(t, oauth.exchangeCode)
				}
			}
		})
	}
}

func TestWorkspaceSettingsHTTPManagementDenial(t *testing.T) {
	svc, _ := newWorkspaceConnectionService(t, "octocat")
	_, err := svc.SetWorkspaceConnection(t.Context(), "ws-1", SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Token: "protected"})
	require.NoError(t, err)
	mode := TaskGitCredentialsModeExecutor
	_, err = svc.UpdateWorkspaceSettings(t.Context(), &UpdateWorkspaceSettingsRequest{WorkspaceID: "ws-1", TaskGitCredentialsMode: &mode})
	require.NoError(t, err)
	svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	router := gin.New()
	controller := &Controller{service: svc, logger: testLogger(t)}
	router.PUT("/api/v1/github/workspace-settings", controller.httpUpdateWorkspaceSettings)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPut, "/api/v1/github/workspace-settings", strings.NewReader(`{"workspace_id":"ws-1","task_git_credentials_mode":"managed"}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())
	router.POST("/api/v1/github/token", controller.httpConfigureToken)
	response = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/api/v1/github/token?workspace_id=ws-1", strings.NewReader(`{"token":"replacement"}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())
	require.Contains(t, response.Body.String(), "github_management_forbidden")
}

func TestFailedPATCopyCannotAdoptObsoleteProtectedCredential(t *testing.T) {
	svc, credentials := newWorkspaceConnectionService(t, "owner")
	seedConnectionWorkspaces(t, svc.store, "source")
	_, err := svc.SetWorkspaceConnection(t.Context(), "ws-1", SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Token: "protected-public-token"})
	require.NoError(t, err)
	oldKey := WorkspacePATSecretKey("ws-1")
	credentials.deleteErr = errors.New("obsolete cleanup rejected")
	credentials.deleteErrKey = oldKey
	svc.hostTokenClientFactory = func(string, githubhost.Host) Client {
		client := NewMockClient()
		client.SetUser("owner")
		return client
	}
	_, err = svc.SetWorkspaceConnection(t.Context(), "ws-1", SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Host: "git.example.com", Token: "enterprise-token"})
	require.NoError(t, err)
	require.NoError(t, svc.DeleteWorkspaceConnection(t.Context(), "ws-1"))
	retained, err := credentials.Reveal(t.Context(), oldKey)
	require.NoError(t, err)
	require.Equal(t, "protected-public-token", retained)
	team := true
	_, err = svc.SetWorkspaceConnection(t.Context(), "source", SetWorkspaceConnectionRequest{Source: ConnectionSourcePAT, Token: "source-team-token", TeamManaged: &team})
	require.NoError(t, err)
	svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	credentials.setErr = errors.New("copy write rejected")
	credentials.setErrKey = oldKey
	err = svc.CopyWorkspaceConnectionToWorkspace(t.Context(), "source", "ws-1")
	require.ErrorContains(t, err, "copy write rejected")
	stored, err := svc.store.GetWorkspaceConnection(t.Context(), "ws-1")
	require.NoError(t, err)
	require.Nil(t, stored, "failed copy must not publish authority over the obsolete protected token")
	retained, err = credentials.Reveal(t.Context(), oldKey)
	require.NoError(t, err)
	require.Equal(t, "protected-public-token", retained)
}
