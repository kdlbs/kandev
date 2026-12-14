package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/startup"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

// The first-pass Start() path (not deferred) enumerates plugin rows itself, so it
// must settle a parked environment the same way the deferred poll does, and count
// it under its own summary outcome rather than as unknown.
func TestStartSettlesParkedPluginExecutorAndKeepsEnvironment(t *testing.T) {
	ctx := startup.WithReporter(context.Background(), startup.New(nil))
	repo, _ := runOwnerTestRepository(t)
	resource := &pluginsdk.ExecutorResourceDescriptor{
		ResourceHandle: "resource-parked-start", StateJson: `{"resource":"parked-start"}`, Platform: "linux-amd64", StateVersion: 1,
	}
	store := newInMemorySecretStore()
	row := seedParkedPluginExecutorRecord(t, repo, store, resource, "parked-start-agentctl-credential")
	before, err := decodePluginExecutorInventory(row.Metadata)
	require.NoError(t, err)

	stopped := &pluginsdk.InspectExecutorEnvironmentResponse{State: "Suspended", Reason: "Stopped"}
	operations := &pluginExecutorOperationsFake{
		inspectResponses: []*pluginsdk.InspectExecutorEnvironmentResponse{stopped, stopped, stopped},
	}
	log, logs := newObservedRecoveryManagerLogger(t)
	runtime := NewPluginRemoteExecutor(operations, newTestLogger())
	runtime.SetRecoveryDependencies(&pluginExecutorRecoveryProfileLoaderFake{profile: models.ExecutorProviderLaunchProfile{
		Provider: testPluginExecutorLaunchProvider(), ProfileID: "profile-plugin-recovery",
	}}, repo)

	registry := NewExecutorRegistry(log)
	registry.Register(runtime)
	manager := NewManager(newTestRegistry(), &MockEventBus{}, registry, &MockCredentialsManager{}, &MockProfileResolver{}, nil,
		ExecutorFallbackWarn, "", log)
	cleanupManagerStopCh(t, manager)
	manager.SetExecutorRunningWriter(repo)
	manager.SetSecretStore(store)
	manager.workspaceInfoProvider = &task08RemoteSnapshotProvider{snapshots: map[string]*RemoteRecoverySnapshot{
		row.SessionID: parkedPluginRemoteSnapshot(t, row),
	}}
	manager.SetPassthroughLookup(alwaysNotPassthrough)
	manager.SetRecoveryDeadline(time.Second)
	t.Cleanup(func() { require.NoError(t, manager.Stop()) })

	require.NoError(t, manager.Start(ctx))

	require.NoError(t, manager.recoveryGuard.CheckLaunchAllowed(row.SessionID),
		"the first pass releases a parked plugin environment's guard")
	_, tracked := manager.executionStore.GetBySessionID(row.SessionID)
	require.False(t, tracked)
	require.Nil(t, operations.attachRequest, "the first pass must not attach a parked environment")
	require.Nil(t, operations.destroyRequest, "the first pass must not destroy a parked environment")
	assertParkedPluginEnvironmentKept(t, repo, row, before, resource)

	fields := recoveryOutcomeFields(t, logs)
	assertRecoveryCount(t, fields, "not_retracked_agent_stopped", 1)
	assertRecoveryCount(t, fields, "not_retracked_unknown", 0)
}
