package lifecycle

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kdlbs/kandev/pluginsdk"
)

type pluginLaunchCapture struct {
	instanceRequest *agentctl.CreateInstanceRequest
}

func runPluginContinuityLaunch(
	t *testing.T,
	resource *pluginsdk.ExecutorResourceDescriptor,
	owner string,
) (*ExecutorInstance, *pluginLaunchCapture, *pluginExecutorOperationsFake, error) {
	t.Helper()
	provider := testPluginExecutorLaunchProvider()
	operations := &pluginExecutorOperationsFake{
		provisionResponse: &pluginsdk.ProvisionExecutorEnvironmentResponse{Resource: resource},
		connectionResponse: &pluginsdk.ResolveExecutorConnectionResponse{Lease: &pluginsdk.ExecutorConnectionLease{
			BaseUrl: "https://executor.example", ExpiresAt: time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano), Generation: "generation-1",
		}},
		destroyResponse: &pluginsdk.DestroyExecutorEnvironmentResponse{ConfirmedAbsent: true},
	}
	runtime := NewPluginRemoteExecutor(operations, newTestLogger())
	runtime.SetRecoveryDependencies(nil, &pluginExecutorInventoryStoreFake{})
	capture := &pluginLaunchCapture{}
	control := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/instances" {
			http.NotFound(w, r)
			return
		}
		var request agentctl.CreateInstanceRequest
		_ = json.NewDecoder(r.Body).Decode(&request)
		capture.instanceRequest = &request
		_ = json.NewEncoder(w).Encode(agentctl.CreateInstanceResponse{ID: request.ID, Port: testPluginExecutorInstancePort})
	}))
	t.Cleanup(control.Close)
	controlURL, _ := url.Parse(control.URL)
	controlPort, _ := strconv.Atoi(controlURL.Port())
	runtime.newAgentctlControlClient = func(ctx context.Context, resolver agentctl.ConnectionLeaseResolver, log *logger.Logger, _ string) (*agentctl.ControlClient, string, error) {
		if _, err := resolver(ctx); err != nil {
			return nil, "", err
		}
		return agentctl.NewControlClient(controlURL.Hostname(), controlPort, log), "agentctl-token", nil
	}
	runtime.ready = func(context.Context, *agentctl.Client) error { return nil }
	request := pluginExecutorLaunchRequest(provider)
	request.DurableJournalOwnerID = owner
	request.CheckpointRuntimeInventory = func(context.Context, map[string]interface{}) error { return nil }
	request.ReleaseRuntimeInventory = func(context.Context) error { return nil }
	instance, err := runtime.CreateInstance(context.Background(), request)
	return instance, capture, operations, err
}

func capablePluginResource(handle string) *pluginsdk.ExecutorResourceDescriptor {
	return &pluginsdk.ExecutorResourceDescriptor{
		ResourceHandle: handle, StateJson: `{"resource_id":"fixture-1"}`, Platform: "linux-amd64", StateVersion: 1,
		Capabilities: &pluginsdk.ExecutorProviderCapabilities{Terminal: true, Files: true, Git: true},
		JournalStorage: &pluginsdk.ExecutorJournalStorage{
			Version: 1, Root: "/var/lib/kandev/plugin-journals",
			ResourceIdentity: handle, Lifetime: "resource",
		},
	}
}

func testRemoteContinuityPluginRecovery(t *testing.T) {
	const owner = "session-plugin-owner"
	instance, capture, _, err := runPluginContinuityLaunch(t, capablePluginResource("opaque-resource"), owner)
	require.NoError(t, err)
	require.NotNil(t, capture.instanceRequest)
	expectedPath := "/var/lib/kandev/plugin-journals/" + owner + "/delivery.bbolt"
	require.Equal(t, expectedPath, capture.instanceRequest.DurableJournalPath)
	require.Equal(t, expectedPath, getMetadataString(instance.Metadata, MetadataKeyDurableJournalPath))
	require.Equal(t, owner, getMetadataString(instance.Metadata, MetadataKeyDurableJournalOwnerID))
	require.Equal(t, DeliveryRetentionJournaled, getMetadataString(instance.Metadata, MetadataKeyDeliveryRetention))

	// An older descriptor without the additive capability stays on limited recovery.
	legacyResource := &pluginsdk.ExecutorResourceDescriptor{
		ResourceHandle: "opaque-resource", StateJson: `{"resource_id":"fixture-1"}`, Platform: "linux-amd64", StateVersion: 1,
		Capabilities: &pluginsdk.ExecutorProviderCapabilities{Terminal: true, Files: true, Git: true},
	}
	legacyInstance, legacyCapture, _, err := runPluginContinuityLaunch(t, legacyResource, owner)
	require.NoError(t, err)
	require.Empty(t, legacyCapture.instanceRequest.DurableJournalPath)
	require.Empty(t, getMetadataString(legacyInstance.Metadata, MetadataKeyDurableJournalPath))
	require.Equal(t, DeliveryRetentionLimited, getMetadataString(legacyInstance.Metadata, MetadataKeyDeliveryRetention))

	// Recovery accepts the exact recorded matching resource and rejects a foreign one.
	metadata := map[string]interface{}{
		MetadataKeyDurableJournalPath:    expectedPath,
		MetadataKeyDurableJournalOwnerID: owner,
		MetadataKeyDeliveryRetention:     DeliveryRetentionJournaled,
	}
	require.NoError(t, validatePluginExecutorJournalBinding(metadata, capablePluginResource("opaque-resource")))
	require.Error(t, validatePluginExecutorJournalBinding(metadata, legacyResource),
		"a previously journaled plugin owner cannot reopen with a resource lacking the capability")
	conflicting := capablePluginResource("opaque-resource")
	conflicting.JournalStorage.Root = "/var/lib/kandev/other-journals"
	require.Error(t, validatePluginExecutorJournalBinding(metadata, conflicting),
		"a changed journal root must not reopen the old binding")
}

func testRemoteContinuityPluginFailure(t *testing.T) {
	t.Run("unsafe-descriptor", func(t *testing.T) {
		cases := map[string]func(*pluginsdk.ExecutorResourceDescriptor){
			"traversal root": func(resource *pluginsdk.ExecutorResourceDescriptor) {
				resource.JournalStorage.Root = "/var/lib/kandev/../escape"
			},
			"relative root": func(resource *pluginsdk.ExecutorResourceDescriptor) {
				resource.JournalStorage.Root = "relative/journal"
			},
			"workspace root": func(resource *pluginsdk.ExecutorResourceDescriptor) {
				resource.JournalStorage.Root = "/workspace/journals"
			},
			"conflicting resource identity": func(resource *pluginsdk.ExecutorResourceDescriptor) {
				resource.JournalStorage.ResourceIdentity = "foreign-resource"
			},
			"unsupported lifetime": func(resource *pluginsdk.ExecutorResourceDescriptor) {
				resource.JournalStorage.Lifetime = "forever"
			},
		}
		for name, mutate := range cases {
			t.Run(name, func(t *testing.T) {
				resource := capablePluginResource("opaque-resource")
				mutate(resource)
				_, capture, operations, err := runPluginContinuityLaunch(t, resource, "session-plugin-owner")
				require.Error(t, err)
				require.Nil(t, capture.instanceRequest, "an unsafe descriptor must be rejected before launch")
				require.NotNil(t, operations.destroyRequest)
				require.Equal(t, pluginExecutorCleanupReasonLaunch, operations.destroyRequest.GetCleanupReason())
			})
		}
	})
	t.Run("unknown-version-is-limited", func(t *testing.T) {
		resource := capablePluginResource("opaque-resource")
		resource.JournalStorage.Version = 2
		instance, capture, _, err := runPluginContinuityLaunch(t, resource, "session-plugin-owner")
		require.NoError(t, err)
		require.Empty(t, capture.instanceRequest.DurableJournalPath)
		require.Equal(t, DeliveryRetentionLimited, getMetadataString(instance.Metadata, MetadataKeyDeliveryRetention))
		require.Empty(t, getMetadataString(instance.Metadata, MetadataKeyDurableJournalPath))
	})
	t.Run("required-binding-absent-on-recovery", func(t *testing.T) {
		metadata := map[string]interface{}{
			MetadataKeyDurableJournalPath:    "/var/lib/kandev/plugin-journals/session-plugin-owner/delivery.bbolt",
			MetadataKeyDurableJournalOwnerID: "session-plugin-owner",
			MetadataKeyDeliveryRetention:     DeliveryRetentionJournaled,
		}
		legacy := &pluginsdk.ExecutorResourceDescriptor{
			ResourceHandle: "opaque-resource", StateJson: `{"resource_id":"fixture-1"}`, Platform: "linux-amd64", StateVersion: 1,
		}
		require.Error(t, validatePluginExecutorJournalBinding(metadata, legacy))
		missing := map[string]interface{}{
			MetadataKeyDurableJournalOwnerID: "session-plugin-owner",
			MetadataKeyDeliveryRetention:     DeliveryRetentionJournaled,
		}
		require.Error(t, validatePluginExecutorJournalBinding(missing, capablePluginResource("opaque-resource")))
	})
	t.Run("retained-attach-validation", func(t *testing.T) {
		provider := testPluginExecutorLaunchProvider()
		resource := capablePluginResource("resource-recovery")
		record := pluginExecutorRecoveryRecord(t, pluginExecutorPhaseReady, resource)
		record.Metadata[MetadataKeyDurableJournalPath] = "/var/lib/kandev/plugin-journals/session-plugin-recovery/delivery.bbolt"
		record.Metadata[MetadataKeyDurableJournalOwnerID] = "session-plugin-recovery"
		record.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionJournaled
		store := &pluginExecutorInventoryStoreFake{record: record}
		runtime := NewPluginRemoteExecutor(&pluginExecutorOperationsFake{}, newTestLogger())
		runtime.SetRecoveryDependencies(&pluginExecutorRecoveryProfileLoaderFake{
			profile: models.ExecutorProviderLaunchProfile{Provider: provider, ProfileID: "profile-plugin-recovery"},
		}, store)
		loaded, err := runtime.loadRetainedPluginExecutor(context.Background(), &ExecutorCreateRequest{
			InstanceID: "new-execution", TaskID: record.TaskID, SessionID: record.SessionID,
			TaskEnvironmentID: "environment-plugin-recovery", PreviousExecutionID: record.AgentExecutionID,
			AuthToken: record.TransientAuthToken,
		})
		require.NoError(t, err)
		require.Equal(t, record.Metadata[MetadataKeyDurableJournalPath],
			loaded.inventory.Resource.GetJournalStorage().GetRoot()+"/session-plugin-recovery/delivery.bbolt")
	})
}
