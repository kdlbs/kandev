package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/startup"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	tasksqlite "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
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
	}}, repo)

	manager, _ := task08ManagerWithBackend(t, runtime)
	manager.SetExecutorRunningWriter(repo)
	manager.SetSecretStore(store)
	manager.workspaceInfoProvider = &task08RemoteSnapshotProvider{snapshots: map[string]*RemoteRecoverySnapshot{
		row.SessionID: parkedPluginRemoteSnapshot(t, row),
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

func TestPendingStopSettlesParkedPluginExecutorWithoutWaking(t *testing.T) {
	for _, tc := range []struct {
		name        string
		reason      string
		wantDestroy bool
	}{
		{name: "ordinary stop keeps parked environment", reason: "user requested", wantDestroy: false},
		{name: "cleanup stop destroys parked environment", reason: StopReasonTaskArchived, wantDestroy: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := startup.WithReporter(context.Background(), startup.New(nil))
			repo, _ := runOwnerTestRepository(t)
			resource := &pluginsdk.ExecutorResourceDescriptor{
				ResourceHandle: "resource-parked-stop", StateJson: `{"resource":"parked"}`, Platform: "linux-amd64", StateVersion: 1,
			}
			store := newInMemorySecretStore()
			row := seedParkedPluginExecutorRecord(t, repo, store, resource, "parked-stop-agentctl-credential")
			parked := &pluginsdk.InspectExecutorEnvironmentResponse{State: "suspended", Reason: "parked", ExpiresAt: "2026-09-27T14:00:00Z"}
			operations := &pluginExecutorOperationsFake{
				inspectResponses: []*pluginsdk.InspectExecutorEnvironmentResponse{parked, parked},
				destroyResponse:  &pluginsdk.DestroyExecutorEnvironmentResponse{ConfirmedAbsent: true},
			}
			runtime := NewPluginRemoteExecutor(operations, newTestLogger())
			runtime.SetRecoveryDependencies(&pluginExecutorRecoveryProfileLoaderFake{profile: models.ExecutorProviderLaunchProfile{
				Provider: testPluginExecutorLaunchProvider(), ProfileID: "profile-plugin-recovery",
			}}, repo)

			manager, _ := task08ManagerWithBackend(t, runtime)
			manager.SetExecutorRunningWriter(repo)
			manager.SetSecretStore(store)
			manager.workspaceInfoProvider = &task08RemoteSnapshotProvider{snapshots: map[string]*RemoteRecoverySnapshot{
				row.SessionID: parkedPluginRemoteSnapshot(t, row),
			}}
			manager.SetPassthroughLookup(alwaysNotPassthrough)
			manager.SetRecoveryDeadline(time.Second)
			t.Cleanup(func() { require.NoError(t, manager.Stop()) })

			require.NoError(t, manager.StartDeferredRemoteRecovery(ctx))
			require.NoError(t, manager.StopAgentWithReason(ctx, row.AgentExecutionID, tc.reason, false))
			require.NoError(t, manager.recoveryGuard.CheckLaunchAllowed(row.SessionID))
			require.Nil(t, manager.pendingRemoteRecoveryForSession(row.SessionID))
			require.Nil(t, operations.attachRequest, "stopping a parked plugin environment must not wake it")
			if tc.wantDestroy {
				require.NotNil(t, operations.destroyRequest, "cleanup stop must destroy the exact parked resource")
			} else {
				require.Nil(t, operations.destroyRequest, "ordinary stop must preserve the parked resource")
			}
		})
	}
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
	inventory, err := decodePluginExecutorInventory(record.Metadata)
	require.NoError(t, err)
	require.NotEmpty(t, inventory.EnvironmentID)
	require.Positive(t, inventory.EnvironmentGeneration)
	environmentID := inventory.EnvironmentID
	require.Equal(t, agentruntime.RuntimePluginRemote, record.Runtime)
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: workspaceID, Name: "parked plugin"}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: record.TaskID, WorkspaceID: workspaceID, Title: "parked plugin"}))
	require.NoError(t, repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: environmentID, TaskID: record.TaskID, OwnershipGeneration: inventory.EnvironmentGeneration,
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

func parkedPluginRemoteSnapshot(t *testing.T, record *models.ExecutorRunning) *RemoteRecoverySnapshot {
	t.Helper()
	inventory, err := decodePluginExecutorInventory(record.Metadata)
	require.NoError(t, err)
	snapshot := task08RemoteSnapshot(record)
	snapshot.TaskEnvironmentID = inventory.EnvironmentID
	snapshot.EnvironmentOwnershipGen = inventory.EnvironmentGeneration
	return snapshot
}
