package workflowsync

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

// denyingAuthorizer asserts the exact workspace ID reaches the authorizer,
// then denies access — simulating a caller who does not own the workspace.
func denyingAuthorizer(t *testing.T, wantWorkspaceID string) func(context.Context, string) error {
	t.Helper()
	return func(_ context.Context, workspaceID string) error {
		if workspaceID != wantWorkspaceID {
			t.Fatalf("authorizer workspace = %q, want %q", workspaceID, wantWorkspaceID)
		}
		return repoerrors.ErrWorkspaceNotFound
	}
}

func TestGetConfigForWorkspace_DeniesForeignWorkspace(t *testing.T) {
	svc, _ := setupTestService(t, github.NewMockClient())
	configureWorkspace(t, svc, "victim")
	svc.SetWorkspaceAuthorizer(denyingAuthorizer(t, "victim"))

	cfg, err := svc.GetConfigForWorkspace(context.Background(), "victim")
	assert.ErrorIs(t, err, repoerrors.ErrWorkspaceNotFound)
	assert.Nil(t, cfg)
}

func TestSetConfigForWorkspace_DeniesForeignWorkspaceAndLeavesConfigUnchanged(t *testing.T) {
	svc, _ := setupTestService(t, github.NewMockClient())
	configureWorkspace(t, svc, "victim")
	before, err := svc.store.GetConfigForWorkspace(context.Background(), "victim")
	require.NoError(t, err)
	require.NotNil(t, before)

	svc.SetWorkspaceAuthorizer(denyingAuthorizer(t, "victim"))
	_, err = svc.SetConfigForWorkspace(context.Background(), "victim", &SetConfigRequest{
		RepoOwner: "attacker",
		RepoName:  "evil",
	})
	assert.ErrorIs(t, err, repoerrors.ErrWorkspaceNotFound)

	after, err := svc.store.GetConfigForWorkspace(context.Background(), "victim")
	require.NoError(t, err)
	require.NotNil(t, after)
	assert.Equal(t, before.RepoOwner, after.RepoOwner)
	assert.Equal(t, before.RepoName, after.RepoName)
}

func TestDeleteConfigForWorkspace_DeniesForeignWorkspaceAndLeavesConfigInPlace(t *testing.T) {
	svc, applier := setupTestService(t, github.NewMockClient())
	configureWorkspace(t, svc, "victim")

	svc.SetWorkspaceAuthorizer(denyingAuthorizer(t, "victim"))
	err := svc.DeleteConfigForWorkspace(context.Background(), "victim")
	assert.ErrorIs(t, err, repoerrors.ErrWorkspaceNotFound)

	cfg, err := svc.store.GetConfigForWorkspace(context.Background(), "victim")
	require.NoError(t, err)
	assert.NotNil(t, cfg)
	assert.Empty(t, applier.released, "denied delete must not release synced workflows")
}

func TestSyncWorkspace_DeniesForeignWorkspaceAndNeverApplies(t *testing.T) {
	svc, applier := setupTestService(t, seededMockClient())
	configureWorkspace(t, svc, "victim")

	svc.SetWorkspaceAuthorizer(denyingAuthorizer(t, "victim"))
	_, err := svc.SyncWorkspace(context.Background(), "victim")
	assert.ErrorIs(t, err, repoerrors.ErrWorkspaceNotFound)
	assert.Zero(t, applier.callCount(), "denied sync must never reach the applier")
}

// The internal periodic poller (SyncDueConfigs) and any caller that never
// wires an authorizer must keep working exactly as before this feature —
// authorization is opt-in scoping, not a default-deny gate.
func TestServiceMethods_SucceedWhenNoAuthorizerWired(t *testing.T) {
	svc, _ := setupTestService(t, seededMockClient())
	configureWorkspace(t, svc, "ws-1")

	cfg, err := svc.GetConfigForWorkspace(context.Background(), "ws-1")
	require.NoError(t, err)
	assert.NotNil(t, cfg)

	_, err = svc.SyncWorkspace(context.Background(), "ws-1")
	require.NoError(t, err)

	err = svc.DeleteConfigForWorkspace(context.Background(), "ws-1")
	require.NoError(t, err)
}

func TestServiceMethods_SucceedWhenAuthorizerAllows(t *testing.T) {
	svc, _ := setupTestService(t, seededMockClient())
	configureWorkspace(t, svc, "ws-1")
	svc.SetWorkspaceAuthorizer(func(context.Context, string) error { return nil })

	cfg, err := svc.GetConfigForWorkspace(context.Background(), "ws-1")
	require.NoError(t, err)
	assert.NotNil(t, cfg)

	_, err = svc.SetConfigForWorkspace(context.Background(), "ws-1", &SetConfigRequest{
		RepoOwner: "acme", RepoName: "flows",
	})
	require.NoError(t, err)

	_, err = svc.SyncWorkspace(context.Background(), "ws-1")
	require.NoError(t, err)

	require.NoError(t, svc.DeleteConfigForWorkspace(context.Background(), "ws-1"))
}

func TestWorkflowSyncAuthorizationRequiresWorkspaceConfigureScope(t *testing.T) {
	svc, applier := setupTestService(t, seededMockClient())
	configureWorkspace(t, svc, "ws-configure")
	before, err := svc.store.GetConfigForWorkspace(context.Background(), "ws-configure")
	require.NoError(t, err)
	require.NotNil(t, before)
	svc.SetWorkspaceAuthorizer(func(context.Context, string) error { return nil })
	svc.SetWorkspaceScopeAuthorizer(func(_ context.Context, workspaceID string, scope authz.Scope) error {
		assert.Equal(t, "ws-configure", workspaceID)
		assert.Equal(t, authz.ScopeWorkspaceConfigure, scope)
		return taskservice.ErrForbidden
	})

	checks := []struct {
		name string
		call func() error
	}{
		{"save", func() error {
			_, err := svc.SetConfigForWorkspace(context.Background(), "ws-configure", &SetConfigRequest{
				RepoOwner: "attacker", RepoName: "changed",
			})
			return err
		}},
		{"delete", func() error { return svc.DeleteConfigForWorkspace(context.Background(), "ws-configure") }},
		{"manual sync", func() error { _, err := svc.SyncWorkspace(context.Background(), "ws-configure"); return err }},
	}
	for _, check := range checks {
		t.Run(check.name, func(t *testing.T) {
			assert.ErrorIs(t, check.call(), taskservice.ErrForbidden)
		})
	}

	after, err := svc.store.GetConfigForWorkspace(context.Background(), "ws-configure")
	require.NoError(t, err)
	require.NotNil(t, after)
	assert.Equal(t, before.RepoOwner, after.RepoOwner)
	assert.Equal(t, before.RepoName, after.RepoName)
	assert.Zero(t, applier.callCount(), "denied manual sync must not reach the applier")

	readable, err := svc.GetConfigForWorkspace(context.Background(), "ws-configure")
	require.NoError(t, err)
	require.NotNil(t, readable, "read access remains available")

	if _, err := svc.syncWorkspaceWithAutomaticState(context.Background(), "ws-configure", syncAutomatic, true, nil); err != nil {
		t.Fatalf("background sync without a user identity should remain available: %v", err)
	}
	assert.Equal(t, 1, applier.callCount(), "trusted background sync should apply")
}
