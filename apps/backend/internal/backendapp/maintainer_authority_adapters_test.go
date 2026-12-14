package backendapp

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/common/config"
	"github.com/kdlbs/kandev/apps/backend/internal/settingscatalog"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
	"github.com/stretchr/testify/require"
)

func TestInstallationActorResolverUsesCurrentNativeAccount(t *testing.T) {
	_, err := githubInstallationActorContextFor(nil)(t.Context(), "user")
	require.ErrorIs(t, err, taskservice.ErrForbidden)
	disabled := newDisabledAuthService(t)
	ctx, err := githubInstallationActorContextFor(disabled)(t.Context(), "user")
	require.NoError(t, err)
	identity, ok := authn.IdentityFromContext(ctx)
	require.True(t, ok)
	require.True(t, identity.Synthetic)
	cfg := &config.Config{}
	cfg.Features.Auth = true
	enabled := newEnabledAuthService(t, cfg)
	account, err := enabled.AdminCreateUser(t.Context(), "initiator@example.test", "password12345", "Initiator", "member")
	require.NoError(t, err)
	resolve := githubInstallationActorContextFor(enabled)
	ctx, err = resolve(t.Context(), account.ID)
	require.NoError(t, err)
	identity, ok = authn.IdentityFromContext(ctx)
	require.True(t, ok)
	require.False(t, identity.Synthetic)
	require.Equal(t, account.ID, identity.UserID)
	_, err = resolve(t.Context(), "missing-account")
	require.ErrorIs(t, err, taskservice.ErrForbidden)
	_, err = enabled.AdminSetRoleStatus(t.Context(), account.ID, "", "disabled")
	require.NoError(t, err)
	_, err = resolve(t.Context(), account.ID)
	require.ErrorIs(t, err, taskservice.ErrForbidden)
}

type authorityJiraDependency struct{ settingsJiraService }

type authorityRecordingTasks struct {
	settingsTaskService
	workspace string
	scope     authz.Scope
}

func (r *authorityRecordingTasks) AuthorizeWorkspaceScope(_ context.Context, workspace string, scope authz.Scope) error {
	r.workspace = workspace
	r.scope = scope
	return nil
}

func TestMaintainerSettingsAuthorityBindings(t *testing.T) {
	for _, tc := range []struct {
		name  string
		scope authz.Scope
		known bool
	}{{"workspace.configure", authz.ScopeWorkspaceConfigure, true}, {"team.config.manage", authz.ScopeTeamConfigManage, true}, {"unknown.authority", "", false}} {
		actual, known := settingsAuthorityScope(tc.name)
		require.Equal(t, tc.known, known)
		require.Equal(t, tc.scope, actual)
	}
	registry, err := settingscatalog.DefaultRegistry()
	require.NoError(t, err)
	for _, tc := range []struct {
		resource, key string
		scope         authz.Scope
	}{{"workflow", "name", authz.ScopeWorkspaceConfigure}, {"jira_settings", "defaultProjectKey", authz.ScopeTeamConfigManage}} {
		t.Run(tc.resource, func(t *testing.T) {
			recorder := &authorityRecordingTasks{}
			operations := &settingsOperations{registry: registry, deps: settingsDomainDependencies{task: recorder, jira: &authorityJiraDependency{}}}
			workspace := "workspace"
			ctx := authn.WithIdentity(t.Context(), authn.Identity{UserID: "maintainer", Role: authn.RoleMember})
			err := operations.authorizeSettingsMutation(ctx, settingscatalog.ResourceTarget{ResourceType: tc.resource, WorkspaceID: &workspace}, map[string]json.RawMessage{tc.key: json.RawMessage(`"updated"`)})
			require.NoError(t, err)
			require.Equal(t, workspace, recorder.workspace)
			require.Equal(t, tc.scope, recorder.scope)
		})
	}
}
