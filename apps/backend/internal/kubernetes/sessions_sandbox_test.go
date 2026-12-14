package kubernetes

import (
	"context"
	"testing"
	"time"

	agentkubernetes "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	kubernetesfake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func TestKubernetesSandboxProjectionDistinguishesMissingAndUnverifiedRoot(t *testing.T) {
	run := kubernetesRunningRow("environment-1", "session-1", "task-1", "worker", "pod-uid", time.Now())
	md := run.Metadata
	md[agentkubernetes.MetadataKeySandboxRootKind] = "Sandbox"
	md[agentkubernetes.MetadataKeySandboxRootName] = "worker"
	md[agentkubernetes.MetadataKeySandboxRootUID] = "root-uid"
	md[agentkubernetes.MetadataKeySandboxName] = "worker"
	md[agentkubernetes.MetadataKeySandboxUID] = "root-uid"
	md[agentkubernetes.MetadataKeySandboxCreateNonce] = "nonce"
	obj := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"operatingMode": "Suspended"}, "status": map[string]any{"conditions": []any{map[string]any{"type": "Suspended", "observedGeneration": int64(2), "status": "True"}}}}}
	obj.SetAPIVersion(agentkubernetes.SandboxAPIVersion)
	obj.SetKind("Sandbox")
	obj.SetGeneration(2)
	obj.SetName("worker")
	obj.SetNamespace(metadataString(md, metadataNamespace))
	obj.SetUID("root-uid")
	identity, ok := recordedResourceIdentity(md)
	require.True(t, ok)
	labels, err := agentkubernetes.OwnershipLabels(identity)
	require.NoError(t, err)
	obj.SetLabels(labels)
	obj.SetAnnotations(map[string]string{agentkubernetes.CreateNonceAnnotation: "nonce"})
	for _, tc := range []struct {
		name, want string
		objs       []runtime.Object
	}{{"suspended", "paused", []runtime.Object{obj}}, {"deleted", "missing", nil}, {"missing API", "unknown", nil}, {"replaced", "unknown", []runtime.Object{obj}}} {
		t.Run(tc.name, func(t *testing.T) {
			cache := newSessionStatusCache(nil)
			if tc.name == "replaced" {
				replacement := obj.DeepCopy()
				replacement.SetUID("another-uid")
				tc.objs = []runtime.Object{replacement}
			}
			client := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
			for _, object := range tc.objs {
				require.NoError(t, client.Tracker().Create(agentkubernetes.SandboxResource, object, metadataString(md, metadataNamespace)))
			}
			if tc.name == "missing API" {
				client.PrependReactor("get", "*", func(k8stesting.Action) (bool, runtime.Object, error) {
					return true, nil, &apierrors.StatusError{ErrStatus: metav1.Status{Code: 404, Reason: metav1.StatusReasonNotFound}}
				})
			}
			cache.sandboxes = client
			row := newInventorySessionRow(run)
			require.True(t, cache.projectSandbox(context.Background(), run, &row, models.TaskSessionStateRunning))
			require.Equal(t, "sandbox", row.WorkloadType)
			require.Equal(t, tc.want, row.SandboxState)
		})
	}
}

func TestKubernetesRunningSandboxProjectsVerifiedPodDiagnostics(t *testing.T) {
	run := kubernetesRunningRow("environment-1", "session-1", "task-1", "worker", "pod-uid", time.Now())
	run.Metadata[agentkubernetes.MetadataKeySandboxRootKind] = agentkubernetes.SandboxKind
	owner := &unstructured.Unstructured{}
	owner.SetAPIVersion(agentkubernetes.SandboxAPIVersion)
	owner.SetKind(agentkubernetes.SandboxKind)
	owner.SetName("worker")
	owner.SetNamespace(metadataString(run.Metadata, metadataNamespace))
	owner.SetUID("sandbox-uid")
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: owner.GetName(), Namespace: owner.GetNamespace(), UID: "pod-uid", OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(owner, owner.GroupVersionKind())}},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: metadataString(run.Metadata, metadataMainContainer), Resources: corev1.ResourceRequirements{
			Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("250m")},
		}}}},
		Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{
			Name: metadataString(run.Metadata, metadataMainContainer), State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}, RestartCount: 2,
		}}},
	}
	cache := newSessionStatusCache(kubernetesfake.NewSimpleClientset(pod))
	cache.sandboxStatus[metadataString(run.Metadata, metadataResourceEnv)] = sandboxStatusResult{state: kubernetesStateRunning, owner: owner}
	row := newInventorySessionRow(run)
	require.True(t, cache.projectSandbox(t.Context(), run, &row, models.TaskSessionStateRunning))
	require.Equal(t, kubernetesStateRunning, row.SandboxState)
	require.Equal(t, "Running", row.PodPhase)
	require.Equal(t, int32(2), row.Restarts)
	require.Equal(t, "250m", row.MainContainerRequests.CPU)
}
