package lifecycle

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	kubeexecutor "github.com/kandev/kandev/internal/agent/kubernetes"
	"github.com/kandev/kandev/internal/common/offlinebudget"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kdlbs/kandev/pluginsdk"
)

func TestOfflineBudgetFromMetadataAlwaysSendsAValue(t *testing.T) {
	cases := map[string]int{"": 15, "30": 30, "1440": 1440}
	cases["\t45\n"] = 45 // surrounding whitespace is ignored
	for in, want := range cases {
		md := map[string]interface{}{MetadataKeyOfflineBudgetMinutes: in}
		if got := offlineBudgetFromMetadata(md); got == nil || *got != want {
			t.Errorf("budget(%q) = %v, want %d", in, got, want)
		}
	}
	if got := offlineBudgetFromMetadata(nil); got == nil || *got != offlinebudget.DefaultMinutes {
		t.Errorf("budget(nil) = %v, want default", got)
	}
}

func TestValidateOfflineBudgetMetadataRejectsInvalid(t *testing.T) {
	for _, bad := range []string{"0", "1441", "-1", "1.5", "15m"} {
		err := validateOfflineBudgetMetadata(map[string]interface{}{MetadataKeyOfflineBudgetMinutes: bad})
		if !errors.Is(err, offlinebudget.ErrInvalid) {
			t.Errorf("validate(%q) = %v, want ErrInvalid", bad, err)
		}
	}
	if err := validateOfflineBudgetMetadata(nil); err != nil {
		t.Errorf("validate(nil) = %v", err)
	}
}

func TestRemoteContinuityBudgetAdapters(t *testing.T) {
	t.Run("default and custom budget with adapter journal identity", func(t *testing.T) {
		for _, budget := range []struct {
			value string
			want  int
		}{{"", 15}, {"1", 1}, {"30", 30}} {
			t.Run("budget-"+budget.value, func(t *testing.T) {
				metaBudget := func() map[string]interface{} {
					if budget.value == "" {
						return map[string]interface{}{}
					}
					return map[string]interface{}{MetadataKeyOfflineBudgetMinutes: budget.value}
				}
				withBudget := func(extra map[string]interface{}) map[string]interface{} {
					metadata := metaBudget()
					for key, value := range extra {
						metadata[key] = value
					}
					return metadata
				}
				assertBudget := func(got *int) {
					if got == nil || *got != budget.want {
						t.Fatalf("offline budget = %v, want %d", got, budget.want)
					}
				}

				t.Run("sprites", func(t *testing.T) {
					path := "/root/.kandev/agentctl-journals/owner-sprites/delivery.bbolt"
					req := &ExecutorCreateRequest{
						InstanceID: "execution-sprites", TaskID: "task", SessionID: "session-sprites",
						DurableJournalOwnerID: "owner-sprites",
						Metadata: withBudget(map[string]interface{}{
							MetadataKeyDurableJournalPath: path, MetadataKeyDurableJournalOwnerID: "owner-sprites",
							MetadataKeyDeliveryRetention: DeliveryRetentionJournaled,
						}),
					}
					request, err := spritesAgentctlCreateRequest(req)
					require.NoError(t, err)
					assertBudget(request.OfflineBudgetMinutes)
					require.Equal(t, path, request.DurableJournalPath)
					require.True(t, OfflineCancellationSupported(req.Metadata))
				})
				t.Run("ssh", func(t *testing.T) {
					req := &ExecutorCreateRequest{
						InstanceID: "execution-ssh", TaskID: "task", SessionID: "session-ssh",
						DurableJournalOwnerID: "owner-ssh", Metadata: metaBudget(),
					}
					setSSHJournalMetadata(req, "/remote/task/.kandev/agentctl-journals/owner-ssh/delivery.bbolt", "owner-ssh")
					request := buildSSHCreateInstanceRequest(req, "/remote/task", "/remote/agentctl")
					assertBudget(request.OfflineBudgetMinutes)
					require.Equal(t, "/remote/task/.kandev/agentctl-journals/owner-ssh/delivery.bbolt", request.DurableJournalPath)
					require.True(t, OfflineCancellationSupported(req.Metadata))
				})
				t.Run("remote docker", func(t *testing.T) {
					req := &ExecutorCreateRequest{
						InstanceID: "execution-docker", TaskID: "task", SessionID: "session-docker",
						TaskEnvironmentID: "environment-docker", DurableJournalOwnerID: "owner-docker",
						DurableJournalHostRoot: t.TempDir(), Metadata: metaBudget(),
					}
					config, err := buildDockerContainerConfig(req, string(models.ExecutorTypeRemoteDocker))
					require.NoError(t, err)
					recordDockerJournalMetadata(req, config)
					request := buildContainerCreateInstanceRequest(config, "", false, false, false, false, nil)
					assertBudget(request.OfflineBudgetMinutes)
					require.NotEmpty(t, config.JournalVolume)
					require.Equal(t, config.DurableJournalContainerPath, request.DurableJournalPath)
					require.True(t, OfflineCancellationSupported(req.Metadata))
				})
				for _, layout := range []struct {
					name   string
					mode   kubeexecutor.WorkspaceMode
					layout kubeexecutor.StorageLayout
					path   string
				}{
					{
						name: "kubernetes managed pvc split", mode: kubeexecutor.WorkspaceModeManagedPVC,
						layout: kubeexecutor.StorageLayoutSplitV1,
						path:   "/var/lib/kandev/agentctl-journals/owner-k8s/delivery.bbolt",
					},
					{
						name: "kubernetes managed pvc legacy", mode: kubeexecutor.WorkspaceModeManagedPVC,
						layout: kubeexecutor.StorageLayoutLegacy,
						path:   "/workspace/.kandev/agentctl-journals/owner-k8s/delivery.bbolt",
					},
					{
						name: "kubernetes existing claim", mode: kubeexecutor.WorkspaceModeExistingClaim,
						layout: kubeexecutor.StorageLayoutLegacy,
						path:   "/workspace/.kandev/agentctl-journals/owner-k8s/delivery.bbolt",
					},
				} {
					t.Run(layout.name, func(t *testing.T) {
						req := &ExecutorCreateRequest{
							InstanceID: "execution-k8s", TaskID: "task", SessionID: "session-k8s",
							TaskEnvironmentID: "environment-k8s", DurableJournalOwnerID: "owner-k8s",
							Metadata: withBudget(map[string]interface{}{
								MetadataKeyKubernetesWorkspaceMode: string(layout.mode),
								MetadataKeyKubernetesStorageLayout: string(layout.layout),
							}),
						}
						metadata := map[string]interface{}{
							MetadataKeyKubernetesRuntimeWorkspaceMode: string(layout.mode),
						}
						applyKubernetesJournalMetadata(metadata, req, layout.layout)
						require.Equal(t, DeliveryRetentionJournaled, metadata[MetadataKeyDeliveryRetention])
						require.Equal(t, layout.path, metadata[MetadataKeyDurableJournalPath])
						request := buildReconnectCreateInstanceRequest(req, "execution-k8s")
						applyKubernetesDurableJournalPath(request, req)
						assertBudget(request.OfflineBudgetMinutes)
						require.Equal(t, layout.path, request.DurableJournalPath)
						require.True(t, OfflineCancellationSupported(req.Metadata))
					})
				}
				t.Run("plugin opted-in", func(t *testing.T) {
					req := &ExecutorCreateRequest{
						InstanceID: "execution-plugin", TaskID: "task", SessionID: "session-plugin",
						TaskEnvironmentID: "environment-plugin", DurableJournalOwnerID: "owner-plugin",
						Metadata: metaBudget(),
					}
					resource := capablePluginResource("plugin-resource")
					binding, err := resolvePluginJournalBinding(req, resource)
					require.NoError(t, err)
					applyPluginJournalMetadata(req, binding)
					request, err := pluginAgentctlCreateRequest(req, pluginExecutorWorkspacePath)
					require.NoError(t, err)
					assertBudget(request.OfflineBudgetMinutes)
					require.Equal(t, "/var/lib/kandev/plugin-journals/owner-plugin/delivery.bbolt", request.DurableJournalPath)
					require.True(t, OfflineCancellationSupported(req.Metadata))
				})
				t.Run("limited controls", func(t *testing.T) {
					ephemeral := &ExecutorCreateRequest{
						InstanceID: "execution-ephemeral", TaskID: "task", SessionID: "session-ephemeral",
						DurableJournalOwnerID: "owner-ephemeral",
						Metadata: withBudget(map[string]interface{}{
							MetadataKeyKubernetesWorkspaceMode: string(kubeexecutor.WorkspaceModeEmptyDir),
							MetadataKeyKubernetesStorageLayout: string(kubeexecutor.StorageLayoutLegacy),
						}),
					}
					metadata := map[string]interface{}{
						MetadataKeyKubernetesRuntimeWorkspaceMode: string(kubeexecutor.WorkspaceModeEmptyDir),
					}
					applyKubernetesJournalMetadata(metadata, ephemeral, kubeexecutor.StorageLayoutLegacy)
					require.Equal(t, DeliveryRetentionLimited, metadata[MetadataKeyDeliveryRetention])
					request := buildReconnectCreateInstanceRequest(ephemeral, "execution-ephemeral")
					applyKubernetesDurableJournalPath(request, ephemeral)
					assertBudget(request.OfflineBudgetMinutes)
					require.Empty(t, request.DurableJournalPath)
					require.False(t, OfflineCancellationSupported(metadata))

					legacyPlugin := &ExecutorCreateRequest{
						InstanceID: "execution-plugin-old", TaskID: "task", SessionID: "session-plugin-old",
						TaskEnvironmentID: "environment-plugin-old", DurableJournalOwnerID: "owner-plugin-old",
						Metadata: metaBudget(),
					}
					legacyResource := &pluginsdk.ExecutorResourceDescriptor{ResourceHandle: "old-resource"}
					binding, err := resolvePluginJournalBinding(legacyPlugin, legacyResource)
					require.NoError(t, err)
					applyPluginJournalMetadata(legacyPlugin, binding)
					pluginRequest, err := pluginAgentctlCreateRequest(legacyPlugin, pluginExecutorWorkspacePath)
					require.NoError(t, err)
					assertBudget(pluginRequest.OfflineBudgetMinutes)
					require.Empty(t, pluginRequest.DurableJournalPath)
					require.Equal(t, DeliveryRetentionLimited,
						getMetadataString(legacyPlugin.Metadata, MetadataKeyDeliveryRetention))
					require.False(t, OfflineCancellationSupported(legacyPlugin.Metadata))
				})
			})
		}
	})
}
