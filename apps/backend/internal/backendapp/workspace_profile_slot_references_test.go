package backendapp

import (
	"context"
	"testing"

	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/stretchr/testify/require"
)

type slotReferenceFixture struct {
	*secretReferenceFixture
	bindings map[string][]models.ProfileSecretBinding
	parents  []*models.Executor
}

func (f slotReferenceFixture) ListExecutors(context.Context) ([]*models.Executor, error) {
	if f.parents != nil {
		return f.parents, nil
	}
	return []*models.Executor{{ID: ""}}, nil
}

func (f slotReferenceFixture) ListProfileSecretBindings(_ context.Context, workspaceID string) ([]models.ProfileSecretBinding, error) {
	return f.bindings[workspaceID], nil
}

func TestWorkspaceProfileSlotRoutingResolvesDistinctSameTenantWorkspaces(t *testing.T) {
	fixture := newSecretReferenceFixture()
	fixture.profiles = nil
	fixture.executors = []*models.ExecutorProfile{{
		ID: "executor-profile",
		EnvVars: []models.ProfileEnvVar{
			{Key: "FIRST_TOKEN", WorkspaceSecretSlotID: "slot-a"},
			{Key: "SECOND_TOKEN", WorkspaceSecretSlotID: "slot-b"},
			{Key: "STALE_TOKEN", WorkspaceSecretSlotID: "slot-stale"},
		},
	}}
	fixture.workspaces = []*models.Workspace{
		{ID: "ws-b", OrgID: "tenant"},
		{ID: "ws-a", OrgID: "tenant"},
		{ID: "ws-other-tenant", OrgID: "foreign"},
		{ID: "ws-unrelated", OrgID: "tenant"},
	}
	slotFixture := slotReferenceFixture{secretReferenceFixture: fixture, bindings: map[string][]models.ProfileSecretBinding{
		// Two active slots in one workspace still produce one notification.
		"ws-a": {
			{SlotID: "slot-a", ProfileKind: models.ProfileSecretKindExecutor, ProfileID: "executor-profile", SecretID: "secret"},
			{SlotID: "slot-b", ProfileKind: models.ProfileSecretKindExecutor, ProfileID: "executor-profile", SecretID: "secret"},
			{SlotID: "slot-stale", ProfileKind: models.ProfileSecretKindExecutor, ProfileID: "executor-profile", SecretID: "secret"},
		},
		"ws-b":            {{SlotID: "slot-a", ProfileKind: models.ProfileSecretKindExecutor, ProfileID: "executor-profile", SecretID: "secret"}},
		"ws-other-tenant": {{SlotID: "slot-a", ProfileKind: models.ProfileSecretKindExecutor, ProfileID: "executor-profile", SecretID: "secret"}},
		"ws-unrelated":    {{SlotID: "slot-a", ProfileKind: models.ProfileSecretKindExecutor, ProfileID: "executor-profile", SecretID: "other-secret"}},
	}}
	checker := secretReferenceChecker{agents: fixture, tasks: slotFixture, automations: fixture}
	workspaces, err := checker.workspacesReferencingProfileSlot(t.Context(), "secret", "tenant")
	require.NoError(t, err)
	require.Equal(t, []string{"ws-a", "ws-b"}, workspaces)

	slotFixture.bindings["ws-a"] = []models.ProfileSecretBinding{
		{SlotID: "slot-removed", ProfileKind: models.ProfileSecretKindExecutor, ProfileID: "executor-profile", SecretID: "secret"},
	}
	workspaces, err = checker.workspacesReferencingProfileSlot(t.Context(), "secret", "tenant")
	require.NoError(t, err)
	require.Equal(t, []string{"ws-b"}, workspaces, "inert bindings without an active declaration do not route")
}

func TestWorkspaceProfileSlotSecretReferences(t *testing.T) {
	fixture := newSecretReferenceFixture()
	fixture.profiles = []*settingsmodels.AgentProfile{{ID: "provider-profile", ProviderAPIKeyWorkspaceSlotID: "provider-slot"}}
	fixture.executors = []*models.ExecutorProfile{{ID: "executor-profile", EnvVars: []models.ProfileEnvVar{{Key: "TEAM_TOKEN", WorkspaceSecretSlotID: "active-slot"}}}}
	slotFixture := slotReferenceFixture{secretReferenceFixture: fixture, bindings: map[string][]models.ProfileSecretBinding{
		"visible": {{SlotID: "active-slot", ProfileKind: "executor", ProfileID: "executor-profile", SecretID: "slot-secret"}, {SlotID: "old-slot", ProfileKind: "executor", ProfileID: "executor-profile", SecretID: "slot-secret"}},
		"private": {{SlotID: "provider-slot", ProfileKind: "agent", ProfileID: "provider-profile", SecretID: "slot-secret"}},
	}}
	checker := secretReferenceChecker{agents: fixture, tasks: slotFixture, automations: fixture, authorizeWorkspace: func(_ context.Context, id string) error {
		if id == "private" {
			return repoerrors.ErrWorkspaceNotFound
		}
		return nil
	}}
	refs, err := checker.list(t.Context(), "slot-secret")
	require.NoError(t, err)
	require.Len(t, refs, 2, "active references only; inert row must not block deletion")
	require.Equal(t, "workspace_profile_slot", refs[0].Kind)
	require.Equal(t, "TEAM_TOKEN", refs[0].Key)
	require.Equal(t, secrets.Reference{Kind: "workspace_profile_slot"}, refs[1], "private metadata stays redacted")
	fixture.executors[0].EnvVars = nil
	fixture.profiles[0].ProviderAPIKeyWorkspaceSlotID = ""
	refs, err = checker.list(t.Context(), "slot-secret")
	require.NoError(t, err)
	require.Empty(t, refs, "removed declarations leave only inert references")
}

func TestWorkspaceProfileSlotDeletedExecutorReferences(t *testing.T) {
	base := newSecretReferenceFixture()
	base.profiles = nil
	base.executors = []*models.ExecutorProfile{{ID: "profile", ExecutorID: "parent", EnvVars: []models.ProfileEnvVar{{Key: "TOKEN", WorkspaceSecretSlotID: "slot"}}}}
	f := slotReferenceFixture{secretReferenceFixture: base, parents: []*models.Executor{{ID: "parent"}}, bindings: map[string][]models.ProfileSecretBinding{
		"visible": {{SlotID: "slot", ProfileKind: models.ProfileSecretKindExecutor, ProfileID: "profile", SecretID: "secret"}},
	}}
	checker := secretReferenceChecker{agents: base, tasks: f, automations: base, authorizeWorkspace: func(context.Context, string) error { return nil }}
	refs, err := checker.workspaceProfileSlotReferences(t.Context(), "secret")
	require.NoError(t, err)
	require.Len(t, refs, 1)
	f.parents = []*models.Executor{}
	checker.tasks = f
	refs, err = checker.workspaceProfileSlotReferences(t.Context(), "secret")
	require.NoError(t, err)
	require.Empty(t, refs, "a soft-deleted parent leaves retained profiles and bindings inert")
	require.Len(t, f.bindings["visible"], 1, "reference enumeration never deletes historical configuration")
}
