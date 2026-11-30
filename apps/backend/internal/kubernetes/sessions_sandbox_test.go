package kubernetes

import (
	"context"
	"testing"
	"time"

	agentkubernetes "github.com/kandev/kandev/internal/agent/kubernetes"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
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
			require.True(t, cache.projectSandbox(context.Background(), run, &row))
			require.Equal(t, "sandbox", row.WorkloadType)
			require.Equal(t, tc.want, row.SandboxState)
		})
	}
}
