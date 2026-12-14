package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

// @covers AC-EXECUTORS-K8S-SANDBOX-001.3
func TestKubernetesSandboxCreateReconcilesExactIntent(t *testing.T) {
	ctx := context.Background()
	identity := kubeexecutor.ResourceIdentity{TaskOwned: true, ExecutorID: "executor", ProfileID: "profile", InstanceID: "env", TaskID: "task", SessionID: "session", EnvironmentID: "env"}
	labels, err := kubeexecutor.OwnershipLabels(identity)
	require.NoError(t, err)
	desired := &unstructured.Unstructured{Object: map[string]interface{}{"spec": map[string]interface{}{"warmPoolRef": map[string]interface{}{"name": "pool"}}}}
	desired.SetAPIVersion(kubeexecutor.SandboxClaimResource.GroupVersion().String())
	desired.SetKind("SandboxClaim")
	desired.SetName("root")
	desired.SetNamespace("work")
	desired.SetLabels(labels)
	require.NoError(t, kubeexecutor.StampCreateNonce(desired))
	existing := desired.DeepCopy()
	existing.SetUID("root-uid")
	require.NoError(t, unstructured.SetNestedMap(existing.Object, map[string]interface{}{}, "spec", "additionalPodMetadata"))
	client := fake.NewSimpleDynamicClient(runtime.NewScheme(), existing)
	roots := client.Resource(kubeexecutor.SandboxClaimResource).Namespace("work")
	got, err := createKubernetesSandboxRoot(ctx, roots, desired, identity)
	require.NoError(t, err)
	require.Equal(t, existing.GetUID(), got.GetUID())
	require.Error(t, verifyKubernetesSandboxRoot(got, desired, "previous-uid", identity))

	updated := existing.DeepCopy()
	require.NoError(t, unstructured.SetNestedField(updated.Object, "another-pool", "spec", "warmPoolRef", "name"))
	_, err = roots.Update(ctx, updated, metav1.UpdateOptions{})
	require.NoError(t, err)
	_, err = createKubernetesSandboxRoot(ctx, roots, desired, identity)
	require.ErrorContains(t, err, "spec")
}

func TestKubernetesSandboxClaimControllerReferenceRejectsStaleOrAmbiguousOwners(t *testing.T) {
	parent := &unstructured.Unstructured{}
	parent.SetAPIVersion("extensions.agents.x-k8s.io/v1beta1")
	parent.SetKind("SandboxClaim")
	parent.SetName("claim")
	parent.SetNamespace("work")
	parent.SetUID("claim-uid")
	require.NoError(t, unstructured.SetNestedField(parent.Object, "bound", "status", "sandbox", "name"))
	child := &unstructured.Unstructured{}
	child.SetKind(kubeexecutor.SandboxKind)
	child.SetAPIVersion(kubeexecutor.SandboxAPIVersion)
	child.SetName("bound")
	child.SetNamespace("work")
	child.SetUID("sandbox-uid")
	child.SetOwnerReferences([]metav1.OwnerReference{*metav1.NewControllerRef(parent, parent.GroupVersionKind())})
	cluster := fake.NewSimpleDynamicClient(runtime.NewScheme())
	require.NoError(t, cluster.Tracker().Create(kubeexecutor.SandboxResource, child, child.GetNamespace()))
	client := &kubernetesRuntimeClient{sandboxes: cluster}
	bound, err := candidateKubernetesSandbox(t.Context(), client, parent, nil)
	require.NoError(t, err)
	require.Equal(t, child.GetUID(), bound.GetUID())
	_, err = candidateKubernetesSandbox(t.Context(), client, parent, map[string]interface{}{
		MetadataKeyKubernetesSandboxName: child.GetName(), MetadataKeyKubernetesSandboxUID: "stale-binding-uid",
	})
	require.ErrorContains(t, err, "recorded UID")
	child.SetOwnerReferences(append(child.GetOwnerReferences(), *metav1.NewControllerRef(parent, parent.GroupVersionKind())))
	require.Error(t, verifyKubernetesSandboxController(child, parent, parent.GroupVersionKind()))
	stale := metav1.NewControllerRef(parent, parent.GroupVersionKind())
	stale.UID = "old-uid"
	child.SetOwnerReferences([]metav1.OwnerReference{*stale})
	require.Error(t, verifyKubernetesSandboxController(child, parent, parent.GroupVersionKind()))
}

func TestSandboxDownwardAPIVolumesAcceptDefaultedFieldRefVersion(t *testing.T) {
	items := []corev1.DownwardAPIVolumeFile{{Path: "pod", FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.name"}}}
	for _, volume := range []corev1.Volume{
		{VolumeSource: corev1.VolumeSource{DownwardAPI: &corev1.DownwardAPIVolumeSource{Items: items}}},
		{VolumeSource: corev1.VolumeSource{Projected: &corev1.ProjectedVolumeSource{Sources: []corev1.VolumeProjection{{DownwardAPI: &corev1.DownwardAPIProjection{Items: items}}}}}},
	} {
		expected := &corev1.Pod{Spec: corev1.PodSpec{Volumes: []corev1.Volume{volume}}}
		actual := expected.DeepCopy()
		admitted := &actual.Spec.Volumes[0]
		if admitted.DownwardAPI != nil {
			admitted.DownwardAPI.DefaultMode = new(int32(0o644))
			admitted.DownwardAPI.Items[0].FieldRef.APIVersion = "v1"
		} else {
			admitted.Projected.DefaultMode = new(int32(0o644))
			admitted.Projected.Sources[0].DownwardAPI.Items[0].FieldRef.APIVersion = "v1"
		}
		require.NoError(t, verifySandboxContainersAndVolumes(actual, expected))
	}
}

func TestKubernetesSandboxProvisionRetriesAfterCreateCheckpointWasLost(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	req := validKubernetesCreateRequest()
	req.Metadata[metadataKubernetesTaskOwned] = true
	req.Metadata[MetadataKeyKubernetesWorkloadType] = "sandbox"
	req.Metadata[MetadataKeyKubernetesSandboxManifestYAML] = sandboxProvisionTestManifest
	setManagedKubernetesWorkspace(req)
	req.Metadata[MetadataKeyKubernetesStorageLayout] = string(kubeexecutor.StorageLayoutSplitV1)
	profile, err := kubernetesProfileConfigFromMetadata(req.Metadata)
	require.NoError(t, err)
	config, err := kubernetesExecutorConfigFromMetadata(req.Metadata)
	require.NoError(t, err)
	resources := &fakeKubernetesResources{}
	dynamicClient := fake.NewSimpleDynamicClient(runtime.NewScheme())
	runtimeClient := &kubernetesRuntimeClient{sandboxes: dynamicClient, resources: resources}
	var checkpoint map[string]interface{}
	req.CheckpointRuntimeInventory = func(_ context.Context, metadata map[string]interface{}) error {
		checkpoint = cloneKubernetesMetadata(metadata)
		return nil
	}
	launch, err := newKubernetesFreshLaunch(nil, runtimeClient, req, config, profile)
	require.NoError(t, err)
	_, snapshot, err := launch.sandboxCreationIntent(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, getMetadataString(checkpoint, MetadataKeyKubernetesSandboxCreateNonce))
	require.Empty(t, getMetadataString(checkpoint, MetadataKeyKubernetesSandboxRootUID))
	root := snapshot.Root.DeepCopy()
	root.SetUID("sandbox-uid")
	root.SetGeneration(1)
	require.NoError(t, unstructured.SetNestedField(root.Object, "Retain", "spec", "failedPodPolicy"))
	require.NoError(t, unstructured.SetNestedField(root.Object, "Retain", "spec", "shutdownPolicy"))
	ready := []interface{}{map[string]interface{}{"type": "Ready", "status": "False", "reason": "PodNotReady", "observedGeneration": int64(1)}}
	require.NoError(t, unstructured.SetNestedSlice(root.Object, ready, "status", "conditions"))
	_, err = dynamicClient.Resource(kubeexecutor.SandboxResource).Namespace(config.Namespace).Create(ctx, root, metav1.CreateOptions{})
	require.NoError(t, err)
	resources.pod = sandboxExpectedPod(snapshot, root)
	require.Contains(t, resources.pod.Spec.Containers[0].VolumeMounts, corev1.VolumeMount{
		Name: kubeexecutor.WorkspaceVolumeName, MountPath: kubeexecutor.WorkspaceMountPath, SubPath: kubeexecutor.WorkspaceContentSubPath,
	})
	resources.pod.UID = "pod-uid"
	resources.pod.Status.Phase = corev1.PodRunning
	resources.pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: profile.MainContainer, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}
	owner := *metav1.NewControllerRef(root, root.GroupVersionKind())
	resources.pod.OwnerReferences = []metav1.OwnerReference{owner}
	vct := snapshot.Claims[0]
	resources.pvc = &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: vct.Name + "-" + root.GetName(), Namespace: config.Namespace, UID: "claim-uid", Labels: vct.Labels, OwnerReferences: []metav1.OwnerReference{owner}},
		Spec:       vct.Spec,
	}

	// Simulate restarting with only the intent, before the first create response
	// was written. A user-edited profile must not replace the admitted object.
	req.Metadata = checkpoint
	profile.SandboxManifestYAML = "invalid edited profile"
	runtimeClient.resources = &startingSandboxPod{kubernetesResourceClient: resources, pendingReads: 1}
	retry, err := newKubernetesFreshLaunch(nil, runtimeClient, req, config, profile)
	require.NoError(t, err)
	pod, err := retry.provisionSandbox(ctx)
	require.NoError(t, err)
	require.Equal(t, resources.pod.UID, pod.UID)
	require.Equal(t, string(root.GetUID()), getMetadataString(checkpoint, MetadataKeyKubernetesSandboxRootUID))
	require.Equal(t, string(resources.pvc.UID), getMetadataString(checkpoint, MetadataKeyKubernetesPVCUID))
	require.Empty(t, resources.createdPods)
	require.Empty(t, resources.createdPVCs)

	identity, err := kubernetesRecordedResourceIdentity(req, true)
	require.NoError(t, err)
	resources.pod.UID = "replacement-pod"
	_, err = resolveKubernetesSandboxPod(ctx, runtimeClient, checkpoint, identity)
	require.ErrorContains(t, err, "Pod UID")
	resources.pod.UID = "pod-uid"
	resources.pvc.UID = "replacement-pvc"
	_, err = resolveKubernetesSandboxPod(ctx, runtimeClient, checkpoint, identity)
	require.ErrorContains(t, err, "PVC UID")

	resources.pvc.UID = "claim-uid"
	req.Metadata = checkpoint
	req.Metadata[MetadataKeyKubernetesInventoryState] = "sandbox_bootstrapping"
	oldPod := resources.pod.DeepCopy()
	modes := installSandboxTestReconciliation(t, dynamicClient, resources, root, oldPod)

	retry, err = newKubernetesFreshLaunch(nil, runtimeClient, req, config, profile)
	require.NoError(t, err)
	pod, err = retry.provisionSandbox(ctx)
	require.NoError(t, err)
	require.Equal(t, []string{"Suspended", "Running"}, *modes)
	require.Equal(t, "new-pod", string(pod.UID))
	require.Equal(t, "claim-uid", getMetadataString(checkpoint, MetadataKeyKubernetesPVCUID))
}

const sandboxProvisionTestManifest = `apiVersion: agents.x-k8s.io/v1beta1
kind: Sandbox
spec:
  podTemplate:
    spec:
      containers:
        - name: kandev-agent
          image: ghcr.io/kdlbs/kandev-agent:latest
`

func installSandboxTestReconciliation(t *testing.T, dynamicClient *fake.FakeDynamicClient, resources *fakeKubernetesResources, root *unstructured.Unstructured, oldPod *corev1.Pod) *[]string {
	t.Helper()

	var modes []string
	dynamicClient.PrependReactor("patch", "sandboxes", func(action k8stesting.Action) (bool, runtime.Object, error) {
		var patch map[string]interface{}
		require.NoError(t, json.Unmarshal(action.(k8stesting.PatchAction).GetPatch(), &patch))
		mode, _, err := unstructured.NestedString(patch, "spec", "operatingMode")
		require.NoError(t, err)
		modes = append(modes, mode)
		require.NoError(t, unstructured.SetNestedField(root.Object, mode, "spec", "operatingMode"))
		condition := "Ready"
		if mode == "Suspended" {
			condition = "Suspended"
			resources.pod = nil
		} else {
			resources.pod = oldPod.DeepCopy()
			resources.pod.UID = "new-pod"
		}
		conditions := []interface{}{map[string]interface{}{"type": condition, "status": "True", "observedGeneration": int64(1)}}
		require.NoError(t, unstructured.SetNestedSlice(root.Object, conditions, "status", "conditions"))
		require.NoError(t, dynamicClient.Tracker().Update(kubeexecutor.SandboxResource, root, root.GetNamespace()))
		return true, root, nil
	})
	root.SetResourceVersion("1")
	require.NoError(t, dynamicClient.Tracker().Update(kubeexecutor.SandboxResource, root, root.GetNamespace()))
	return &modes
}

func TestKubernetesSandboxCredentialPersistenceKeepsFailedLaunchProvisional(t *testing.T) {
	ctx := t.Context()
	store := newInMemorySecretStore()
	r := &KubernetesExecutor{secretStore: &failNthCreateSecretStore{inMemorySecretStore: store, failAt: 2}}
	record := &models.KubernetesEnvironment{EnvironmentID: "env", Metadata: map[string]interface{}{
		MetadataKeyKubernetesSandboxRootKind: kubernetesSandboxKind,
		MetadataKeyKubernetesInventoryState:  kubernetesInventoryStateSandboxBootstrapping,
	}}
	instance := &ExecutorInstance{Metadata: map[string]interface{}{MetadataKeyKubernetesInventoryState: KubernetesInventoryStateReady}, AuthToken: "first-token", BootstrapNonce: "first-nonce"}
	require.Error(t, r.persistTaskKubernetesAttachment(ctx, record, instance))
	require.True(t, hasProvisionalKubernetesSandbox(record.Metadata))
	require.NotEmpty(t, record.ControlSecretID)
	instance.AuthToken, instance.BootstrapNonce = "replacement-token", "replacement-nonce"
	r.secretStore = store
	require.NoError(t, r.persistTaskKubernetesAttachment(ctx, record, instance))
	require.Equal(t, KubernetesInventoryStateReady, getMetadataString(record.Metadata, MetadataKeyKubernetesInventoryState))
	token, err := store.Reveal(ctx, record.ControlSecretID)
	require.NoError(t, err)
	require.Equal(t, instance.AuthToken, token)
}

func TestKubernetesSandboxConcurrentSessionsShareOneClaimedEnvironment(t *testing.T) {
	ctx := t.Context()
	fixture := newTaskPodFixture(t)
	cluster := fake.NewSimpleDynamicClient(runtime.NewScheme())
	installSandboxLaunchController(t, fixture, cluster)
	baseFactory := fixture.runtime.clientFactory
	fixture.runtime.clientFactory = func(config kubeexecutor.ExecutorConfig) (*kubernetesRuntimeClient, error) {
		client, err := baseFactory(config)
		if err == nil {
			client.sandboxes = cluster
		}
		return client, err
	}
	type launchResult struct {
		instance *ExecutorInstance
		err      error
	}
	results := make(chan launchResult, 2)
	for number := 1; number <= 2; number++ {
		request := taskPodRequest(number)
		request.WorkspaceReuseRequired = false
		request.Metadata[MetadataKeyKubernetesWorkloadType] = "sandbox"
		request.Metadata[MetadataKeyKubernetesSandboxManifestYAML] = sandboxProvisionTestManifest
		go func() {
			instance, err := fixture.runtime.CreateInstance(ctx, request)
			results <- launchResult{instance: instance, err: err}
		}()
	}
	instanceTokens := make([]string, 0, 2)
	for range 2 {
		result := <-results
		require.NoError(t, result.err)
		require.NotEmpty(t, result.instance.Client.AuthToken())
		require.NotEqual(t, result.instance.AuthToken, result.instance.Client.AuthToken())
		instanceTokens = append(instanceTokens, result.instance.Client.AuthToken())
	}
	require.NotEqual(t, instanceTokens[0], instanceTokens[1])
	created, active, handshakes := fixture.control.snapshot()
	require.Len(t, created, 2)
	require.Len(t, active, 2)
	require.Equal(t, 1, handshakes)
	kandevCreates := 0
	for _, action := range cluster.Actions() {
		if action.Matches("create", "sandboxes") {
			kandevCreates++
		}
	}
	require.Equal(t, 1, kandevCreates)
	require.Empty(t, fixture.resources.createdPods)
	require.Empty(t, fixture.resources.createdPVCs)
	require.NotEqual(t, active["instance-1"].Env["HOME"], active["instance-2"].Env["HOME"])
	require.Equal(t, "credential-1", active["instance-1"].Env["SESSION_CREDENTIAL"])
	require.True(t, active["instance-1"].ScopedInstanceAuth)
	require.True(t, active["instance-2"].ScopedInstanceAuth)
	require.Equal(t, "credential-2", active["instance-2"].Env["SESSION_CREDENTIAL"])
}

func installSandboxLaunchController(t *testing.T, fixture *taskPodFixture, cluster *fake.FakeDynamicClient) {
	t.Helper()
	cluster.PrependReactor("create", "sandboxes", func(action k8stesting.Action) (bool, runtime.Object, error) {
		root := action.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured).DeepCopy()
		root.SetUID("one-task-sandbox")
		root.SetGeneration(1)
		root.SetResourceVersion("1")
		record, err := fixture.repo.GetKubernetesEnvironment(t.Context(), "environment-1")
		if err != nil {
			return true, nil, err
		}
		snapshot, err := decodeKubernetesSandboxSnapshot(record.Metadata)
		if err != nil {
			return true, nil, err
		}
		condition := map[string]interface{}{"type": "Ready", "status": "True", "observedGeneration": int64(1)}
		if err := unstructured.SetNestedSlice(root.Object, []interface{}{condition}, "status", "conditions"); err != nil {
			return true, nil, err
		}
		expected := sandboxExpectedPod(snapshot, root)
		owner := *metav1.NewControllerRef(root, root.GroupVersionKind())
		expected.UID = "verified-task-pod"
		expected.OwnerReferences = []metav1.OwnerReference{owner}
		expected.Status.Phase = corev1.PodRunning
		expected.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "kandev-agent", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}
		vct := snapshot.Claims[0]
		fixture.resources.pod = expected
		fixture.resources.pvc = &corev1.PersistentVolumeClaim{
			ObjectMeta: metav1.ObjectMeta{Namespace: root.GetNamespace(), Name: vct.Name + "-" + root.GetName(), UID: "verified-workspace", Labels: vct.Labels, OwnerReferences: []metav1.OwnerReference{owner}},
			Spec:       vct.Spec,
		}
		return true, root, cluster.Tracker().Create(kubeexecutor.SandboxResource, root, root.GetNamespace())
	})
}

func TestKubernetesSandboxClaimWorkerRequiresNetworkPolicySelector(t *testing.T) {
	expected := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		Name: "bound", Namespace: "work", Labels: sandboxPoolPodLabels(map[string]string{"policy": "template"}, "my-template"),
	}, Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "agent"}}}}
	admitted := expected.DeepCopy()
	require.NoError(t, validateKubernetesSandboxPod(admitted, expected, "agent"))
	delete(admitted.Labels, "agents.x-k8s.io/sandbox-template-ref-hash")
	require.ErrorContains(t, validateKubernetesSandboxPod(admitted, expected, "agent"), "labels differ")
}

func TestKubernetesSandboxLaunchPropagatesTerminalControllerError(t *testing.T) {
	fixture := newTaskPodFixture(t)
	cluster := fake.NewSimpleDynamicClient(runtime.NewScheme())
	want := errors.New("injected controller failure")
	cluster.PrependReactor("create", "sandboxes", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, want
	})
	baseFactory := fixture.runtime.clientFactory
	fixture.runtime.clientFactory = func(config kubeexecutor.ExecutorConfig) (*kubernetesRuntimeClient, error) {
		client, err := baseFactory(config)
		if err == nil {
			client.sandboxes = cluster
		}
		return client, err
	}
	request := taskPodRequest(1)
	request.Metadata[MetadataKeyKubernetesWorkloadType] = "sandbox"
	request.Metadata[MetadataKeyKubernetesSandboxManifestYAML] = sandboxProvisionTestManifest
	instance, err := fixture.runtime.CreateInstance(t.Context(), request)
	require.ErrorIs(t, err, want)
	require.Nil(t, instance)
	require.Empty(t, fixture.execs.requests)
}

type startingSandboxPod struct {
	kubernetesResourceClient
	pendingReads int
}

func (r *startingSandboxPod) GetPod(ctx context.Context, namespace, name string) (*corev1.Pod, error) {
	if r.pendingReads > 0 {
		r.pendingReads--
		return nil, apierrors.NewNotFound(schema.GroupResource{Resource: "pods"}, name)
	}
	return r.kubernetesResourceClient.GetPod(ctx, namespace, name)
}

func TestSandboxContainerAcceptsDefaultedFieldRefVersion(t *testing.T) {
	expected := corev1.Container{Env: []corev1.EnvVar{{
		Name: "MY_POD", ValueFrom: &corev1.EnvVarSource{FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.name"}},
	}}}
	actual := expected.DeepCopy()
	actual.Env[0].ValueFrom.FieldRef.APIVersion = "v1"
	require.True(t, sameSandboxContainer(*actual, expected))
	actual.Env[0].ValueFrom.FieldRef.FieldPath = "metadata.namespace"
	require.False(t, sameSandboxContainer(*actual, expected))
	require.Empty(t, expected.Env[0].ValueFrom.FieldRef.APIVersion)
}
