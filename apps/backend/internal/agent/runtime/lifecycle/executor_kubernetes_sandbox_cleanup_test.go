package lifecycle

import (
	"context"
	"testing"

	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

func TestKubernetesSandboxCleanupRecoversFailedLaunchInventory(t *testing.T) {
	for _, test := range []struct {
		name                    string
		worker, volume, foreign bool
	}{
		{name: "owned pending worker and volume", worker: true, volume: true},
		{name: "owned volume before worker", volume: true},
		{name: "no worker or volume"},
		{name: "foreign volume at expected name", worker: true, volume: true, foreign: true},
	} {
		t.Run(test.name, func(t *testing.T) { testProvisionalSandboxCleanup(t, test.worker, test.volume, test.foreign) })
	}
}

func testProvisionalSandboxCleanup(t *testing.T, worker, volume, foreign bool) {
	t.Helper()
	ctx := t.Context()
	req := validKubernetesCreateRequest()
	req.Metadata[metadataKubernetesTaskOwned] = true
	req.Metadata[MetadataKeyKubernetesWorkloadType] = "sandbox"
	req.Metadata[MetadataKeyKubernetesSandboxManifestYAML] = sandboxProvisionTestManifest
	setManagedKubernetesWorkspace(req)
	profile, err := kubernetesProfileConfigFromMetadata(req.Metadata)
	require.NoError(t, err)
	config, err := kubernetesExecutorConfigFromMetadata(req.Metadata)
	require.NoError(t, err)
	resources := &fakeKubernetesResources{}
	cluster := fake.NewSimpleDynamicClient(runtime.NewScheme())
	runtimeClient := &kubernetesRuntimeClient{sandboxes: cluster, resources: resources}
	req.CheckpointRuntimeInventory = func(context.Context, map[string]interface{}) error { return nil }
	launch, err := newKubernetesFreshLaunch(nil, runtimeClient, req, config, profile)
	require.NoError(t, err)
	metadata, snapshot, err := launch.sandboxCreationIntent(ctx)
	require.NoError(t, err)
	root := snapshot.Root.DeepCopy()
	root.SetUID("sandbox-uid")
	root.SetResourceVersion("1")
	recordSandboxRootUID(metadata, root)
	require.NoError(t, cluster.Tracker().Create(kubeexecutor.SandboxResource, root, root.GetNamespace()))
	owner := *metav1.NewControllerRef(root, root.GroupVersionKind())
	if worker {
		resources.pod = sandboxExpectedPod(snapshot, root)
		resources.pod.UID = "pending-pod"
		resources.pod.Status.Phase = corev1.PodPending
		resources.pod.OwnerReferences = []metav1.OwnerReference{owner}
	}
	if volume {
		claim := snapshot.Claims[0]
		resources.pvc = &corev1.PersistentVolumeClaim{
			ObjectMeta: metav1.ObjectMeta{Name: claim.Name + "-" + root.GetName(), Namespace: root.GetNamespace(), UID: "workspace-uid", Labels: claim.Labels},
			Spec:       claim.Spec,
		}
		if !foreign {
			resources.pvc.OwnerReferences = []metav1.OwnerReference{owner}
		}
	}
	var saved map[string]any
	cluster.PrependReactor("delete", "sandboxes", func(k8stesting.Action) (bool, runtime.Object, error) {
		require.NotEmpty(t, saved, "inventory must be recorded before deleting the root")
		resources.pod, resources.pvc = nil, nil
		return false, nil, nil
	})
	err = deleteTaskSandbox(ctx, runtimeClient, metadata, launch.identity, func(_ context.Context, metadata map[string]any) error {
		saved = cloneKubernetesMetadata(metadata)
		return nil
	})
	if foreign {
		require.Error(t, err)
		require.NotNil(t, resources.pvc)
		require.Nil(t, saved)
		return
	}
	require.NoError(t, err)
	if worker {
		require.Equal(t, "pending-pod", getMetadataString(saved, MetadataKeyKubernetesPodUID))
	}
	if volume {
		require.Contains(t, getMetadataString(saved, kubeexecutor.MetadataKeySandboxPVCInventory), "workspace-uid")
	} else {
		require.Equal(t, "{}", getMetadataString(saved, kubeexecutor.MetadataKeySandboxPVCInventory))
	}
	_, err = cluster.Tracker().Get(kubeexecutor.SandboxResource, root.GetNamespace(), root.GetName())
	require.Error(t, err, "verified root should be deleted")
}
