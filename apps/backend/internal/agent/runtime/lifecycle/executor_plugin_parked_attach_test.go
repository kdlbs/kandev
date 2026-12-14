package lifecycle

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/pluginsdk"
)

func TestPluginExecutorRecoverInstancesDoesNotAttachParkedEnvironment(t *testing.T) {
	resource := &pluginsdk.ExecutorResourceDescriptor{
		ResourceHandle: "resource-parked", StateJson: `{"resource":"one"}`, Platform: "linux-amd64", StateVersion: 1,
	}
	operations := &pluginExecutorOperationsFake{
		inspectResponses: []*pluginsdk.InspectExecutorEnvironmentResponse{
			{State: "suspended", Reason: "parked", ExpiresAt: "2026-09-27T14:00:00Z"},
		},
		attachErr: errors.New("attach must not be called for a parked environment"),
	}
	loader := &pluginExecutorRecoveryProfileLoaderFake{profile: models.ExecutorProviderLaunchProfile{
		Provider: testPluginExecutorLaunchProvider(), ProfileID: "profile-plugin-recovery",
	}}
	store := &pluginExecutorInventoryStoreFake{record: pluginExecutorRecoveryRecord(t, "ready", resource)}
	runtime := NewPluginRemoteExecutor(operations, newTestLogger())
	runtime.SetRecoveryDependencies(loader, store)

	instances, err := runtime.RecoverInstances(context.Background(), []*models.ExecutorRunning{store.record})
	if err != nil {
		t.Fatalf("RecoverInstances(): %v", err)
	}
	if len(instances) != 0 {
		t.Fatalf("recovered instances = %#v, want none", instances)
	}
	if operations.attachRequest != nil {
		t.Fatalf("parked environment was attached during recovery: %#v", operations.attachRequest)
	}
}
