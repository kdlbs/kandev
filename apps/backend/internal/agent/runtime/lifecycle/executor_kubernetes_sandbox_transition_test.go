package lifecycle

import (
	"context"
	"errors"
	"testing"
	"time"

	kubeexecutor "github.com/kandev/kandev/internal/agent/kubernetes"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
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

func newSandboxTaskPodFixture(t *testing.T) (*taskPodFixture, *fake.FakeDynamicClient) {
	t.Helper()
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
	return f, cluster
}

func startSandboxTaskPod(t *testing.T, f *taskPodFixture, n int) *ExecutorInstance {
	t.Helper()
	inst, err := f.runtime.CreateInstance(t.Context(), sandboxTaskPodRequest(n))
	require.NoError(t, err)
	return inst
}

func sandboxTaskPodRequest(n int) *ExecutorCreateRequest {
	req := taskPodRequest(n)
	req.WorkspaceReuseRequired = false
	req.Metadata[MetadataKeyKubernetesWorkloadType] = string(kubeexecutor.WorkloadTypeSandbox)
	req.Metadata[MetadataKeyKubernetesSandboxManifestYAML] = sandboxProvisionTestManifest
	return req
}

func TestKubernetesFinalStopSuspendsSandboxAndCanBeRetried(t *testing.T) {
	f, cluster := newSandboxTaskPodFixture(t)
	start := func(n int) *ExecutorInstance { return startSandboxTaskPod(t, f, n) }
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
	retiredActive := *second
	retiredActive.Metadata = cloneKubernetesMetadata(second.Metadata)
	retiredActive.Metadata[MetadataKeyKubernetesPodUID] = "earlier-pod"
	require.NoError(t, f.runtime.StopInstance(t.Context(), &retiredActive, true))
	require.NotNil(t, f.runtime.currentKubernetesSession(second.InstanceID))
	f.resources.mu.Lock()
	f.resources.pod = nil
	f.resources.mu.Unlock()
	require.NoError(t, f.runtime.StopInstance(t.Context(), second, true))
	require.Equal(t, "Suspended", mode())
	require.Equal(t, "Suspended", mode(), "final Stop must suspend a Sandbox even when its Pod is gone")
	passive := taskPodRequest(2)
	passive.WorkspaceReuseRequired = false
	attachCtx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	_, err := f.runtime.CreateInstance(agentruntime.WithPassiveSandboxAccess(attachCtx), passive)
	require.ErrorIs(t, err, ErrSandboxPaused)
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

func TestKubernetesSandboxResumeRotatesControlTokenForReplacementPod(t *testing.T) {
	ctx := t.Context()
	f, cluster := newSandboxTaskPodFixture(t)
	first := startSandboxTaskPod(t, f, 1)
	sibling := startSandboxTaskPod(t, f, 2)
	root, err := cluster.Resource(kubeexecutor.SandboxResource).Namespace(f.resources.pod.Namespace).
		Get(ctx, getMetadataString(first.Metadata, MetadataKeyKubernetesSandboxRootName), metav1.GetOptions{})
	require.NoError(t, err)
	installSandboxTestReconciliation(t, cluster, f.resources, root, f.resources.pod.DeepCopy())
	require.NoError(t, f.runtime.StopInstance(ctx, first, true))
	require.NoError(t, f.runtime.StopInstance(ctx, sibling, true))
	require.Nil(t, f.resources.pod)
	f.control.reboot()

	req := sandboxTaskPodRequest(1)
	req.InstanceID = "resumed-execution"
	req.PreviousExecutionID = first.InstanceID
	for key, value := range first.Metadata {
		req.Metadata[key] = value
	}
	resumed, err := f.runtime.CreateInstance(ctx, req)
	require.NoError(t, err)
	require.NotEqual(t, first.Metadata[MetadataKeyKubernetesPodUID], resumed.Metadata[MetadataKeyKubernetesPodUID])
	require.NotEqual(t, first.AuthToken, resumed.AuthToken)
	require.True(t, resumed.ProvisionedEnvironment, "a replacement Pod keeps nothing from the earlier launch")

	record, err := f.repo.GetKubernetesEnvironment(ctx, req.TaskEnvironmentID)
	require.NoError(t, err)
	require.Equal(t, resumed.Metadata[MetadataKeyKubernetesPodUID], record.Metadata[MetadataKeyKubernetesPodUID])
	require.Equal(t, first.Metadata[MetadataKeyAuthTokenSecret], record.ControlSecretID)
	token, err := f.secretStore.Reveal(ctx, record.ControlSecretID)
	require.NoError(t, err)
	require.Equal(t, resumed.AuthToken, token)

	t.Run("sibling resumes on the replacement Pod", func(t *testing.T) {
		ctx := t.Context()
		old := &models.ExecutorRunning{
			TaskID: sibling.TaskID, SessionID: sibling.SessionID, AgentExecutionID: sibling.InstanceID,
			Runtime: sibling.RuntimeName, Metadata: sibling.Metadata,
		}
		require.NoError(t, f.repo.UpsertExecutorRunning(ctx, old))
		_, err := f.manager.runtimeInventorySecret(ctx, old, MetadataKeyAuthTokenSecret)
		require.ErrorIs(t, err, errRuntimeSecretOwner)

		request := sandboxTaskPodRequest(2)
		request.InstanceID = "resumed-sibling"
		request.PreviousExecutionID = sibling.InstanceID
		for key, value := range sibling.Metadata {
			request.Metadata[key] = value
		}
		credentials, err := f.manager.resolveLaunchRuntimeSecrets(ctx, runtimeLaunchBinding{
			taskID: old.TaskID, sessionID: old.SessionID, environmentID: request.TaskEnvironmentID,
			previousID: old.AgentExecutionID, executorType: string(models.ExecutorTypeKubernetes),
		}, request.Metadata)
		require.NoError(t, err)
		require.Empty(t, credentials)
		require.NotContains(t, request.Metadata, MetadataKeyAuthTokenSecret)
		attached, err := f.runtime.CreateInstance(ctx, request)
		require.NoError(t, err)
		require.Equal(t, token, attached.AuthToken)
		require.Equal(t, resumed.Metadata[MetadataKeyKubernetesPodUID], attached.Metadata[MetadataKeyKubernetesPodUID])
		require.False(t, attached.ProvisionedEnvironment, "the Pod already served another launch")
	})
}

func TestKubernetesSandboxUnavailableWorkerDoesNotBlockFinalStop(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*corev1.Pod)
	}{
		{name: "failed", mutate: func(pod *corev1.Pod) { pod.Status.Phase = corev1.PodFailed }},
		{name: "terminating", mutate: func(pod *corev1.Pod) { pod.DeletionTimestamp = new(metav1.Now()) }},
		{name: "replaced", mutate: func(pod *corev1.Pod) { pod.UID = "replacement" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			f, cluster := newSandboxTaskPodFixture(t)
			instance := startSandboxTaskPod(t, f, 1)
			test.mutate(f.resources.pod)
			require.NoError(t, f.runtime.StopInstance(t.Context(), instance, true))
			ns := getMetadataString(instance.Metadata, MetadataKeyKubernetesNamespace)
			name := getMetadataString(instance.Metadata, MetadataKeyKubernetesSandboxRootName)
			root, err := cluster.Resource(kubeexecutor.SandboxResource).Namespace(ns).Get(t.Context(), name, metav1.GetOptions{})
			require.NoError(t, err)
			mode, _, err := unstructured.NestedString(root.Object, "spec", "operatingMode")
			require.NoError(t, err)
			require.Equal(t, sandboxModeSuspended, mode)
			_, remote, _ := f.control.snapshot()
			require.Contains(t, remote, instance.InstanceID, "unavailable workers must not receive control requests")
		})
	}
}

func TestKubernetesSandboxRefreshReportsMissingPVC(t *testing.T) {
	f, _ := newSandboxTaskPodFixture(t)
	instance := startSandboxTaskPod(t, f, 1)
	current := f.runtime.currentKubernetesSession(instance.InstanceID)
	f.resources.pvc = nil
	_, _, err := f.runtime.inspectKubernetesRefresh(t.Context(), instance, current, current.runtime)
	require.True(t, apierrors.IsNotFound(err))
	require.ErrorContains(t, err, "workspace PVC")
}

func TestKubernetesSandboxRefreshRequiresRecordedWorker(t *testing.T) {
	f, _ := newSandboxTaskPodFixture(t)
	instance := startSandboxTaskPod(t, f, 1)
	current := f.runtime.currentKubernetesSession(instance.InstanceID)
	executor, err := f.repo.GetExecutor(t.Context(), getMetadataString(instance.Metadata, MetadataKeyKubernetesResourceExecutorID))
	require.NoError(t, err)
	config, err := kubeexecutor.ParseExecutorConfig(executor.Config)
	require.NoError(t, err)
	instance.Metadata = overlayCurrentKubernetesConnectionMetadata(instance.Metadata, executor.Config, config)
	f.resources.pod.UID = "replacement"
	refresh, err := f.runtime.RefreshRemoteInstance(t.Context(), instance)
	require.ErrorIs(t, err, errSandboxPodReplaced)
	require.Nil(t, refresh)
	require.Same(t, current, f.runtime.currentKubernetesSession(instance.InstanceID))
}

func TestKubernetesSandboxResetRejectsIncompleteInitialLaunch(t *testing.T) {
	f, cluster := newSandboxTaskPodFixture(t)
	want := errors.New("worker binary unavailable")
	f.runtime.resolveBinary = func(context.Context, *ExecutorCreateRequest, kubeexecutor.Platform) ([]byte, error) {
		return nil, want
	}
	req := sandboxTaskPodRequest(1)
	_, err := f.runtime.CreateInstance(t.Context(), req)
	require.ErrorIs(t, err, want)
	env, err := f.repo.GetTaskEnvironment(t.Context(), req.TaskEnvironmentID)
	require.NoError(t, err)
	require.ErrorContains(t, f.manager.ResetKubernetesSandbox(t.Context(), env), "Sandbox must finish initial startup before reset")
	for _, action := range cluster.Actions() {
		require.False(t, action.Matches("patch", "sandboxes"))
	}
}

func TestKubernetesSandboxCleanupScriptRequiresLiveWorker(t *testing.T) {
	f, _ := newSandboxTaskPodFixture(t)
	instance := startSandboxTaskPod(t, f, 1)
	current := f.runtime.currentKubernetesSession(instance.InstanceID)
	_, identity, err := kubernetesCleanupInventory(instance)
	require.NoError(t, err)
	instance.Metadata[MetadataKeyCleanupScript] = "echo cleanup-marker"
	instance.StopReason = StopReasonTaskDeleted
	before := len(f.execs.requests)
	f.runtime.runLiveSandboxTerminalCleanupScript(t.Context(), instance, current.runtime, identity)
	require.Len(t, f.execs.requests, before+1)
	require.Equal(t, []string{"sh", "-c", "echo cleanup-marker"}, f.execs.requests[before].request.Command)
	require.NoError(t, setSandboxMode(t.Context(), current.runtime, instance.Metadata, identity, sandboxModeSuspended))
	f.runtime.runLiveSandboxTerminalCleanupScript(t.Context(), instance, current.runtime, identity)
	require.Len(t, f.execs.requests, before+1)
}
