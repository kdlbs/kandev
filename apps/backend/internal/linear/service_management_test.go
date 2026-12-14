package linear

import (
	"context"
	"errors"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/integrations/workspacescope"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestMaintainerIntegrationAuthorityBeforeEffects(t *testing.T) {
	f := newSvcFixture(t)
	ctx := t.Context()
	require.NoError(t, f.store.UpsertConfigForWorkspace(ctx, "protected", &LinearConfig{AuthMethod: AuthMethodAPIKey}))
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
	req := &SetConfigRequest{AuthMethod: AuthMethodAPIKey, Secret: "replacement"}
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

func TestNewConnectionCannotAdoptRetainedProtectedCredential(t *testing.T) {
	f := newSvcFixture(t)
	require.NoError(t, f.secrets.Set(t.Context(), SecretKeyForWorkspace("new"), "retained", "central-token"))
	f.svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	_, err := f.svc.SetConfigForWorkspace(t.Context(), "new", &SetConfigRequest{AuthMethod: AuthMethodAPIKey})
	require.ErrorIs(t, err, ErrInvalidConfig)
	cfg, err := f.store.GetConfigForWorkspace(t.Context(), "new")
	require.NoError(t, err)
	require.Nil(t, cfg)
	value, err := f.secrets.Reveal(t.Context(), SecretKeyForWorkspace("new"))
	require.NoError(t, err)
	require.Equal(t, "central-token", value)
	result, err := f.svc.TestConnectionForWorkspace(t.Context(), "new", &SetConfigRequest{AuthMethod: AuthMethodAPIKey})
	require.NoError(t, err)
	require.False(t, result.OK)
	require.Zero(t, f.factoryHit.Load())

	result, err = f.svc.TestConnectionForWorkspace(t.Context(), "new", &SetConfigRequest{AuthMethod: AuthMethodAPIKey, Secret: "own-token"})
	require.NoError(t, err)
	require.True(t, result.OK)
	require.EqualValues(t, 1, f.factoryHit.Load())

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
	req := &SetConfigRequest{AuthMethod: AuthMethodAPIKey, Secret: "replacement"}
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
 DROP TABLE linear_configs;
 CREATE TABLE linear_configs(id TEXT PRIMARY KEY, auth_method TEXT NOT NULL, default_team_key TEXT NOT NULL DEFAULT '', org_slug TEXT NOT NULL DEFAULT '', last_checked_at DATETIME, last_ok INTEGER NOT NULL DEFAULT 0, last_error TEXT NOT NULL DEFAULT '', created_at DATETIME NOT NULL, updated_at DATETIME NOT NULL);
 INSERT INTO linear_configs(id, auth_method, created_at, updated_at) VALUES ('singleton', 'api_key', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);`)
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
	request := &SetConfigRequest{AuthMethod: AuthMethodAPIKey}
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
