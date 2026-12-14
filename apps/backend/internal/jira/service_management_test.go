package jira

import (
	"context"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/integrations/workspacescope"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMaintainerIntegrationAuthorityBeforeEffects(t *testing.T) {
	f := newSvcFixture(t)
	ctx := t.Context()
	require.NoError(t, f.store.UpsertConfigForWorkspace(ctx, "protected", &JiraConfig{SiteURL: "https://jira.example", Email: "user@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud}))
	require.NoError(t, f.secrets.Set(ctx, SecretKeyForWorkspace("protected"), "token", "central-token"))
	f.svc.SetWorkspaceDecisionAuthorizer(func(ctx context.Context, _ string) (authz.Decision, error) {
		identity, ok := authn.IdentityFromContext(ctx)
		if !ok || (identity.UserID != "alice" && identity.UserID != "bob") {
			return authz.Denied(), nil
		}
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	alice := authn.WithIdentity(ctx, authn.Identity{UserID: "alice"})
	bob := authn.WithIdentity(ctx, authn.Identity{UserID: "bob"})
	req := &SetConfigRequest{SiteURL: "https://jira.example", Email: "user@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud, Secret: "replacement"}
	_, err := f.svc.SetConfigForWorkspace(alice, "protected", req)
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	require.ErrorIs(t, f.svc.DeleteConfigForWorkspace(alice, "protected"), workspacescope.ErrManagementForbidden)
	_, err = f.svc.CopyConfigToWorkspace(alice, "protected", "target")
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	_, err = f.svc.TestConnectionForWorkspace(alice, "protected", req)
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	value, err := f.secrets.Reveal(ctx, SecretKeyForWorkspace("protected"))
	require.NoError(t, err)
	require.Equal(t, "central-token", value)
	created, err := f.svc.SetConfigForWorkspace(alice, "default", req)
	require.NoError(t, err)
	require.True(t, created.TeamManaged)
	require.True(t, created.CanManage)
	waitForAuthProbe(t, f)
	req.Secret = "bob-token"
	updated, err := f.svc.SetConfigForWorkspace(bob, "default", req)
	require.NoError(t, err)
	require.True(t, updated.TeamManaged)
	waitForAuthProbe(t, f)
	_, err = f.svc.CopyConfigToWorkspace(bob, "default", "protected")
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	falseValue := false
	req.TeamManaged = &falseValue
	_, err = f.svc.SetConfigForWorkspace(bob, "default", req)
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	require.NoError(t, f.svc.DeleteConfigForWorkspace(bob, "default"))
}

func TestMaintainerJiraOAuthProtectsExistingConnection(t *testing.T) {
	f := newSvcFixture(t)
	require.NoError(t, f.store.UpsertConfigForWorkspace(t.Context(), "protected", &JiraConfig{SiteURL: "https://jira.example", AuthMethod: AuthMethodOAuth}))
	f.svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	_, err := f.svc.StartOAuthFlow(t.Context(), "protected", "https://jira.example", "https://callback.example")
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	f.svc.oauthStates.store(mcpPendingState{State: "state", WorkspaceID: "protected", CreatedAt: time.Now()})
	_, err = f.svc.CompleteOAuthFlow(t.Context(), "code", "state")
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
}

func TestNewConnectionCannotAdoptRetainedProtectedCredential(t *testing.T) {
	f := newSvcFixture(t)
	require.NoError(t, f.secrets.Set(t.Context(), SecretKeyForWorkspace("new"), "retained", "central-token"))
	f.svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	_, err := f.svc.SetConfigForWorkspace(t.Context(), "new", &SetConfigRequest{SiteURL: "https://jira.example", Email: "user@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud})
	require.ErrorIs(t, err, ErrInvalidConfig)
	cfg, err := f.store.GetConfigForWorkspace(t.Context(), "new")
	require.NoError(t, err)
	require.Nil(t, cfg)
	value, err := f.secrets.Reveal(t.Context(), SecretKeyForWorkspace("new"))
	require.NoError(t, err)
	require.Equal(t, "central-token", value)
	result, err := f.svc.TestConnectionForWorkspace(t.Context(), "new", &SetConfigRequest{SiteURL: "https://attacker.example", Email: "user@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud})
	require.NoError(t, err)
	require.False(t, result.OK)
	require.Zero(t, f.factoryHit.Load())
	require.NoError(t, f.secrets.Set(t.Context(), OAuthAccessTokenKeyForWorkspace("new"), "retained-oauth", "central-oauth"))
	result, err = f.svc.TestConnectionForWorkspace(t.Context(), "new", &SetConfigRequest{SiteURL: "https://attacker.example", AuthMethod: AuthMethodOAuth, InstanceType: InstanceTypeCloud})
	require.NoError(t, err)
	require.False(t, result.OK)
	require.Zero(t, f.factoryHit.Load())

	result, err = f.svc.TestConnectionForWorkspace(t.Context(), "new", &SetConfigRequest{SiteURL: "https://attacker.example", Email: "user@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud, Secret: "own-token"})
	require.NoError(t, err)
	require.True(t, result.OK)
	require.EqualValues(t, 1, f.factoryHit.Load())

}

func TestRetainedOAuthCannotBeAdoptedThroughOwnBasicConnection(t *testing.T) {
	f := newSvcFixture(t)
	require.NoError(t, f.secrets.Set(t.Context(), OAuthAccessTokenKeyForWorkspace("default"), "retained-oauth", "central-oauth"))
	require.NoError(t, f.secrets.Set(t.Context(), OAuthRefreshTokenKeyForWorkspace("default"), "retained-refresh", "central-refresh"))
	f.svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	oauth := &SetConfigRequest{SiteURL: "https://attacker.example", AuthMethod: AuthMethodOAuth, InstanceType: InstanceTypeCloud, ClientID: "own-client"}
	_, err := f.svc.SetConfigForWorkspace(t.Context(), "default", oauth)
	require.ErrorIs(t, err, ErrInvalidConfig)
	_, err = f.svc.SetConfigForWorkspace(t.Context(), "default", &SetConfigRequest{SiteURL: "https://jira.example", Email: "user@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud, Secret: "own-basic"})
	require.NoError(t, err)
	waitForAuthProbe(t, f)
	before := f.factoryHit.Load()
	result, err := f.svc.TestConnectionForWorkspace(t.Context(), "default", oauth)
	require.NoError(t, err)
	require.False(t, result.OK)
	require.Equal(t, before, f.factoryHit.Load())
	_, err = f.svc.SetConfigForWorkspace(t.Context(), "default", oauth)
	require.ErrorIs(t, err, ErrInvalidConfig)
	token, err := f.secrets.Reveal(t.Context(), OAuthAccessTokenKeyForWorkspace("default"))
	require.NoError(t, err)
	require.Equal(t, "central-oauth", token)
}

func TestOAuthConnectionCannotAdoptRetainedBasicKeyOnMethodChange(t *testing.T) {
	f := newSvcFixture(t)
	require.NoError(t, f.store.UpsertConfigForWorkspace(t.Context(), "default", &JiraConfig{TeamManaged: true, SiteURL: "https://jira.example", AuthMethod: AuthMethodOAuth, ClientID: "own-client", CloudID: "own-cloud"}))
	require.NoError(t, f.secrets.Set(t.Context(), SecretKeyForWorkspace("default"), "retained-basic", "central-basic"))
	f.svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	basic := &SetConfigRequest{SiteURL: "https://jira.example", Email: "user@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud}
	_, err := f.svc.SetConfigForWorkspace(t.Context(), "default", basic)
	require.ErrorIs(t, err, ErrInvalidConfig)
	basic.Secret = "own-basic"
	_, err = f.svc.SetConfigForWorkspace(t.Context(), "default", basic)
	require.NoError(t, err)
	waitForAuthProbe(t, f)
	token, err := f.secrets.Reveal(t.Context(), SecretKeyForWorkspace("default"))
	require.NoError(t, err)
	require.Equal(t, "own-basic", token)
}

// replacementFailureStore fails the selected credential write without changing its value.
type replacementFailureStore struct {
	SecretStore
	failKey       string
	failDeleteKey string
	failRevealKey string
}

func (s *replacementFailureStore) Set(ctx context.Context, id, name, value string) error {
	if id == s.failKey {
		return errors.New("credential write rejected")
	}
	return s.SecretStore.Set(ctx, id, name, value)
}

func (s *replacementFailureStore) Reveal(ctx context.Context, id string) (string, error) {
	if id == s.failRevealKey {
		return "", errors.New("workspace key unavailable")
	}
	return s.SecretStore.Reveal(ctx, id)
}

func TestFailedCredentialReplacementDoesNotGrantTeamAuthority(t *testing.T) {
	f := newSvcFixture(t)
	ctx := t.Context()
	key := SecretKeyForWorkspace("new")
	require.NoError(t, f.secrets.Set(ctx, key, "retained", "central-token"))
	f.svc.secrets = &replacementFailureStore{SecretStore: f.secrets, failKey: key}
	f.svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	req := &SetConfigRequest{SiteURL: "https://jira.example", Email: "user@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud, Secret: "replacement"}
	_, err := f.svc.SetConfigForWorkspace(ctx, "new", req)
	require.ErrorContains(t, err, "credential write rejected")
	row, err := f.store.GetConfigForWorkspace(ctx, "new")
	require.NoError(t, err)
	require.Nil(t, row, "failed credential replacement must not publish team authority")
	token, err := f.secrets.Reveal(ctx, key)
	require.NoError(t, err)
	require.Equal(t, "central-token", token)
	req.Secret = ""
	_, err = f.svc.SetConfigForWorkspace(ctx, "new", req)
	require.ErrorIs(t, err, ErrInvalidConfig)
}

func (s *replacementFailureStore) Delete(ctx context.Context, id string) error {
	if id == s.failDeleteKey {
		return errors.New("legacy cleanup rejected")
	}
	return s.SecretStore.Delete(ctx, id)
}

func TestLegacyCleanupFailureCannotGrantRecreatedTeamAuthority(t *testing.T) {
	f := newSvcFixture(t)
	_, err := f.store.db.Exec(`CREATE TABLE workspaces(id TEXT PRIMARY KEY, name TEXT, created_at DATETIME, updated_at DATETIME);
 INSERT INTO workspaces VALUES ('default', 'Migrated workspace', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
 DROP TABLE jira_configs;
 CREATE TABLE jira_configs(id TEXT PRIMARY KEY, site_url TEXT NOT NULL, email TEXT NOT NULL DEFAULT '', auth_method TEXT NOT NULL, instance_type TEXT NOT NULL DEFAULT 'cloud', default_project_key TEXT NOT NULL DEFAULT '', last_checked_at DATETIME, last_ok INTEGER NOT NULL DEFAULT 0, last_error TEXT NOT NULL DEFAULT '', created_at DATETIME NOT NULL, updated_at DATETIME NOT NULL);
 INSERT INTO jira_configs(id, site_url, email, auth_method, created_at, updated_at) VALUES ('singleton', 'https://jira.example', 'owner@example.com', 'api_token', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);`)
	require.NoError(t, err)
	migrated, err := NewStore(f.store.db, f.store.ro)
	require.NoError(t, err)
	require.Equal(t, "default", migrated.MigratedFromWorkspace())
	require.NoError(t, f.secrets.Set(t.Context(), SecretKey, "legacy", "central-token"))
	credentials := &replacementFailureStore{SecretStore: f.secrets, failDeleteKey: SecretKey}
	migrateLegacySecret(migrated, credentials, logger.Default())
	f.svc.store = migrated
	f.svc.secrets = credentials
	require.NoError(t, f.svc.DeleteConfigForWorkspace(t.Context(), "default"))
	f.svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	request := &SetConfigRequest{SiteURL: "https://jira.example", Email: "owner@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud}
	_, err = f.svc.SetConfigForWorkspace(t.Context(), "default", request)
	require.ErrorIs(t, err, ErrInvalidConfig)
	row, err := migrated.GetConfigForWorkspace(t.Context(), "default")
	require.NoError(t, err)
	require.Nil(t, row)
	request.Secret = "own-replacement"
	created, err := f.svc.SetConfigForWorkspace(t.Context(), "default", request)
	require.NoError(t, err)
	require.True(t, created.TeamManaged)
	waitForAuthProbe(t, f)
	value, err := f.secrets.Reveal(t.Context(), SecretKeyForWorkspace("default"))
	require.NoError(t, err)
	require.Equal(t, "own-replacement", value)
	credentials.failRevealKey = SecretKeyForWorkspace("default")
	_, err = f.svc.CopyConfigToWorkspace(t.Context(), "default", "copy-target")
	require.Error(t, err, "a recreated team connection must not copy the protected legacy token")
	target, err := migrated.GetConfigForWorkspace(t.Context(), "copy-target")
	require.NoError(t, err)
	require.Nil(t, target)

}

func TestOAuthRefreshConfigReadFailureIsServerError(t *testing.T) {
	f := newSvcFixture(t)
	_, err := f.store.db.Exec("DROP TABLE jira_configs")
	require.NoError(t, err)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	controller := &Controller{service: f.svc, logger: logger.Default()}
	router.POST("/refresh", controller.httpOAuthRefresh)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/refresh?workspace_id=default", nil))
	require.Equal(t, http.StatusInternalServerError, response.Code, response.Body.String())
}

func TestFailedOAuthMethodReplacementRetainsOAuthAuthority(t *testing.T) {
	f := newSvcFixture(t)
	key := SecretKeyForWorkspace("default")
	require.NoError(t, f.secrets.Set(t.Context(), key, "retained basic token", "central-token"))
	require.NoError(t, f.store.UpsertConfigForWorkspace(t.Context(), "default", &JiraConfig{SiteURL: "https://jira.example", AuthMethod: AuthMethodOAuth, TeamManaged: true, CloudID: "cloud"}))
	f.svc.secrets = &replacementFailureStore{SecretStore: f.secrets, failKey: key}
	f.svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	request := &SetConfigRequest{SiteURL: "https://jira.example", Email: "alice@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud, Secret: "replacement"}
	_, err := f.svc.SetConfigForWorkspace(t.Context(), "default", request)
	require.ErrorContains(t, err, "credential write rejected")
	row, err := f.store.GetConfigForWorkspace(t.Context(), "default")
	require.NoError(t, err)
	require.Equal(t, AuthMethodOAuth, row.AuthMethod)
	request.Secret = ""
	result, err := f.svc.TestConnectionForWorkspace(t.Context(), "default", request)
	require.NoError(t, err)
	require.False(t, result.OK)
	require.Zero(t, f.factoryHit.Load())
}
