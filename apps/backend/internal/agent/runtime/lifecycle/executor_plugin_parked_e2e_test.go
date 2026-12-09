package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/startup"
	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestDeferredRecoverySettlesParkedPluginExecutorAndKeepsEnvironment(t *testing.T) {
	ctx := startup.WithReporter(context.Background(), startup.New(nil))
	repo, _ := runOwnerTestRepository(t)
	resource := &pluginsdk.ExecutorResourceDescriptor{
		ResourceHandle: "resource-parked", StateJson: `{"resource":"parked"}`, Platform: "linux-amd64", StateVersion: 1,
	}
	store := newInMemorySecretStore()
	row := seedParkedPluginExecutorRecord(t, repo, store, resource, "parked-agentctl-credential")
	before, err := decodePluginExecutorInventory(row.Metadata)
	require.NoError(t, err)

	parked := &pluginsdk.InspectExecutorEnvironmentResponse{State: "suspended", Reason: "parked", ExpiresAt: "2026-09-27T14:00:00Z"}
	operations := &pluginExecutorOperationsFake{
		inspectResponses: []*pluginsdk.InspectExecutorEnvironmentResponse{parked, parked, parked},
	}
	runtime := NewPluginRemoteExecutor(operations, newTestLogger())
	runtime.SetRecoveryDependencies(&pluginExecutorRecoveryProfileLoaderFake{profile: models.ExecutorProviderLaunchProfile{
		Provider: testPluginExecutorLaunchProvider(), ProfileID: "profile-plugin-recovery",
	}}, &pluginExecutorInventoryStoreFake{record: row})

	manager, _ := task08ManagerWithBackend(t, runtime)
	manager.SetExecutorRunningWriter(repo)
	manager.SetSecretStore(store)
	manager.workspaceInfoProvider = &task08RemoteSnapshotProvider{snapshots: map[string]*RemoteRecoverySnapshot{
		row.SessionID: task08RemoteSnapshot(row),
	}}
	manager.SetPassthroughLookup(alwaysNotPassthrough)
	manager.SetRecoveryDeadline(time.Second)
	t.Cleanup(func() { require.NoError(t, manager.Stop()) })

	require.NoError(t, manager.StartDeferredRemoteRecovery(ctx))
	manager.pollRemoteStatuses(ctx)

	require.NoError(t, manager.recoveryGuard.CheckLaunchAllowed(row.SessionID),
		"a parked plugin environment proves no agent runs, so its guard is released")
	_, tracked := manager.executionStore.GetBySessionID(row.SessionID)
	require.False(t, tracked, "a parked environment is not attached during recovery")
	require.Nil(t, operations.attachRequest, "recovery must not attach a parked environment")
	require.Nil(t, operations.destroyRequest, "recovery must not destroy a parked environment")

	assertParkedPluginEnvironmentKept(t, repo, row, before, resource)
}

func seedParkedPluginExecutorRecord(
	t *testing.T,
	repo *tasksqlite.Repository,
	store *inMemorySecretStore,
	resource *pluginsdk.ExecutorResourceDescriptor,
	authToken string,
) *models.ExecutorRunning {
	t.Helper()
	ctx := context.Background()
	record := pluginExecutorRecoveryRecord(t, "ready", resource)
	authTokenSecretID := runtimeSecretIDPrefix + record.AgentExecutionID + ":" + runtimeAuthKind
	require.NoError(t, store.Create(ctx, &secrets.SecretWithValue{Secret: secrets.Secret{ID: authTokenSecretID}, Value: authToken}))
	record.Metadata[MetadataKeyAuthTokenSecret] = authTokenSecretID
	workspaceID := "workspace-" + record.TaskID
	environmentID := "environment-" + record.TaskID
	require.Equal(t, agentruntime.RuntimePluginRemote, record.Runtime)
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: workspaceID, Name: "parked plugin"}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: record.TaskID, WorkspaceID: workspaceID, Title: "parked plugin"}))
	require.NoError(t, repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: environmentID, TaskID: record.TaskID, OwnershipGeneration: parkedPluginEnvironmentGeneration(t, record),
		ExecutorType: string(models.ExecutorTypePluginRemote),
		ExecutorID:   "executor-" + record.TaskID, WorkspacePath: "/workspace/parked", Status: models.TaskEnvironmentStatusReady,
	}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: record.SessionID, TaskID: record.TaskID, QueueIncarnationID: "incarnation-parked", TaskEnvironmentID: environmentID,
		State: models.TaskSessionStateWaitingForInput,
	}))
	require.NoError(t, repo.UpsertExecutorRunning(ctx, record))
	return record
}

// parkedPluginEnvironmentGeneration returns the ownership generation recorded in
// the plugin executor envelope, which the inventory checkpoint requires the
// environment row to match.
func parkedPluginEnvironmentGeneration(t *testing.T, record *models.ExecutorRunning) int64 {
	t.Helper()
	inventory, err := decodePluginExecutorInventory(record.Metadata)
	require.NoError(t, err)
	require.Positive(t, inventory.EnvironmentGeneration)
	return inventory.EnvironmentGeneration
}
