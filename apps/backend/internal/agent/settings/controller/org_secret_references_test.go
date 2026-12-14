package controller

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/dto"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/stretchr/testify/require"
)

type orgProfileAuthority struct {
	denied   bool
	revealed bool
}

func (a *orgProfileAuthority) ValidateOrgProfileReference(context.Context, string) error {
	if a.denied {
		return secrets.ErrForbidden
	}
	return nil
}
func (a *orgProfileAuthority) ResolveOrgValue(context.Context, secrets.WorkspaceSecretUse, string, string) (string, error) {
	a.revealed = true
	return "", errors.New("workspace context is required")
}

func TestOrgSecretProfileConfigurationDoesNotRequireRuntimeWorkspace(t *testing.T) {
	authority := &orgProfileAuthority{}
	c := &Controller{secretStore: &profileSecretStore{}}
	c.SetOrgSecretAuthority(authority)
	refs := []dto.ProfileEnvVarDTO{{Key: "TEAM_TOKEN", SecretID: "org-secret:profile-fixture"}}
	require.NoError(t, c.validateGlobalSecretRefs(context.Background(), refs))
	require.False(t, authority.revealed, "saving a reference must not reveal the org value")
	authority.denied = true
	require.Error(t, c.validateGlobalSecretRefs(context.Background(), refs))
}

func TestOrgSecretProfileUpdatePreservesUnavailableReferences(t *testing.T) {
	c, repo, ctx, agentID, _ := newProviderTestController(t)
	c.secretStore = &profileSecretStore{}
	authority := &orgProfileAuthority{}
	c.SetOrgSecretAuthority(authority)
	profile, err := c.CreateProfile(ctx, CreateProfileRequest{AgentID: agentID, Name: "central", Model: "code", ProviderKind: models.ProviderKindOpenAICompatible, ProviderBaseURL: "https://provider.example/v1", ProviderAPIKeySecretID: "org-secret:provider", EnvVars: []dto.ProfileEnvVarDTO{{Key: "TOKEN", SecretID: "org-secret:env"}}})
	require.NoError(t, err)
	authority.denied = true
	name := "renamed"
	env := []dto.ProfileEnvVarDTO{{Key: "TOKEN", SecretID: "org-secret:env"}}
	kind, url, key := models.ProviderKindOpenAICompatible, "https://provider.example/v1", "org-secret:provider"
	_, err = c.UpdateProfile(ctx, UpdateProfileRequest{ID: profile.ID, Name: &name, EnvVars: &env, ProviderKind: &kind, ProviderBaseURL: &url, ProviderAPIKeySecretID: &key})
	require.NoError(t, err)
	saved, err := repo.GetAgentProfile(ctx, profile.ID)
	require.NoError(t, err)
	require.Equal(t, name, saved.Name)
	require.Equal(t, key, saved.ProviderAPIKeySecretID)
	require.Equal(t, "org-secret:env", saved.EnvVars[0].SecretID)
	env[0].SecretID = "org-secret:unavailable-new"
	_, err = c.UpdateProfile(ctx, UpdateProfileRequest{ID: profile.ID, EnvVars: &env})
	require.Error(t, err)
	key = "org-secret:unavailable-key"
	_, err = c.UpdateProfile(ctx, UpdateProfileRequest{ID: profile.ID, ProviderAPIKeySecretID: &key})
	require.Error(t, err)
}
