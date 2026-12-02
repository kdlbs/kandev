package lifecycle

import (
	"context"
	"testing"
	"time"

	kubeexecutor "github.com/kandev/kandev/internal/agent/kubernetes"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic/fake"
)

func TestKubernetesSandboxTransitionRejectsUnversionedResource(t *testing.T) {
	obj := &unstructured.Unstructured{}
	if _, err := sandboxModePatch(obj, "Suspended"); err == nil {
		t.Fatal("expected missing UID and version to block suspension")
	}
	obj.SetUID("first")
	obj.SetResourceVersion("19")
	data, err := sandboxModePatch(obj, "Running")
	if err != nil || string(data) != `{"metadata":{"resourceVersion":"19","uid":"first"},"spec":{"operatingMode":"Running"}}` {
		t.Fatalf("%s %v", data, err)
	}
}

func TestKubernetesSandboxCleanupBlocksReplacedVolume(t *testing.T) {
	resources := &fakeKubernetesResources{}
	refs := map[string]kubernetesSandboxPVCRef{"private": {UID: "old", ControllerOwned: true}}
	resources.pvc = &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "private", Namespace: "work", UID: "replacement"}}
	if err := checkSandboxVolumesForDeletion(context.Background(), resources, "work", "sandbox", "owner", "claim", refs); err == nil {
		t.Fatal("expected replacement PVC to block root deletion")
	}
}

func TestKubernetesSandboxCleanupRejectsExternalVolumeOwnedByClaim(t *testing.T) {
	refs := map[string]kubernetesSandboxPVCRef{"external": {UID: "volume"}}
	resources := &fakeKubernetesResources{pvc: &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: "external", Namespace: "work", UID: "volume",
			OwnerReferences: []metav1.OwnerReference{{UID: "claim"}}},
	}}
	require.Error(t, checkSandboxVolumesForDeletion(t.Context(), resources, "work", "sandbox", "owner", "claim", refs))
}

func TestKubernetesFinalStopSuspendsSandboxAndCanBeRetried(t *testing.T) {
	f := newTaskPodFixture(t)
	cluster := fake.NewSimpleDynamicClient(runtime.NewScheme())
	installSandboxLaunchController(t, f, cluster)
	factory := f.runtime.clientFactory
	f.runtime.clientFactory = func(config kubeexecutor.ExecutorConfig) (*kubernetesRuntimeClient, error) {
		client, err := factory(config)
		if client != nil {
			client.sandboxes = cluster
		}
		return client, err
	}
	start := func(n int) *ExecutorInstance {
		req := taskPodRequest(n)
		req.WorkspaceReuseRequired = false
		req.Metadata[MetadataKeyKubernetesWorkloadType] = "sandbox"
		req.Metadata[MetadataKeyKubernetesSandboxManifestYAML] = sandboxProvisionTestManifest
		inst, err := f.runtime.CreateInstance(t.Context(), req)
		require.NoError(t, err)
		return inst
	}
	first, second := start(1), start(2)
	root := cluster.Resource(kubeexecutor.SandboxResource).Namespace(getMetadataString(first.Metadata, MetadataKeyKubernetesNamespace))
	mode := func() string {
		obj, err := root.Get(t.Context(), getMetadataString(first.Metadata, MetadataKeyKubernetesSandboxRootName), metav1.GetOptions{})
		require.NoError(t, err)
		v, _, err := unstructured.NestedString(obj.Object, "spec", "operatingMode")
		require.NoError(t, err)
		return v
	}
	require.NoError(t, f.runtime.StopInstance(t.Context(), first, true))
	require.Equal(t, "Running", mode())
	second.StopReason = StopReasonBackendShutdown
	require.NoError(t, f.runtime.StopInstance(t.Context(), second, true))
	require.Equal(t, "Running", mode(), "backend shutdown must preserve compute")

	second = start(2)
	f.resources.mu.Lock()
	f.resources.pod = nil
	f.resources.mu.Unlock()
	require.NoError(t, f.runtime.StopInstance(t.Context(), second, true))
	require.Equal(t, "Suspended", mode(), "final Stop must suspend a Sandbox even when its Pod is gone")
	passive := taskPodRequest(2)
	passive.WorkspaceReuseRequired = false
	attachCtx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	_, err := f.runtime.CreateInstance(PassiveTerminalAttachment(attachCtx), passive)
	require.ErrorIs(t, err, ErrSandboxTerminalPaused)
	require.Equal(t, "Suspended", mode())
	require.NoError(t, f.runtime.StopInstance(t.Context(), second, true))
	retired := *first
	retired.Metadata = cloneKubernetesMetadata(first.Metadata)
	retired.Metadata[MetadataKeyKubernetesPodUID] = "earlier-pod"
	require.NoError(t, f.runtime.StopInstance(t.Context(), &retired, true))
	retired.Metadata[MetadataKeyKubernetesSandboxUID] = "foreign"
	require.Error(t, f.runtime.StopInstance(t.Context(), &retired, true))

	require.NoError(t, f.repo.DeleteTask(t.Context(), second.TaskID))
	require.Error(t, f.runtime.StopInstance(t.Context(), second, true))
	second.StopReason = StopReasonCascadeDelete
	require.NoError(t, f.runtime.StopInstance(t.Context(), second, true))
	record, err := f.repo.GetKubernetesEnvironment(t.Context(), getMetadataString(second.Metadata, MetadataKeyKubernetesResourceEnvironmentID))
	require.NoError(t, err)
	require.Empty(t, record.OperationID, "the task destroyer can claim inventory after session stop")
}
