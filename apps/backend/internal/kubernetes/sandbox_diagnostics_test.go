package kubernetes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery/fake"
	kubernetesfake "k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/rest"
	k8stesting "k8s.io/client-go/testing"

	agentkubernetes "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
)

// @covers AC-EXECUTORS-K8S-SANDBOX-001.2
func TestSandboxConnectionDiscoveryAndRBAC(t *testing.T) {
	for _, test := range []struct {
		name, expected        string
		discovered, forbidden bool
	}{
		{name: "missing", expected: "not installed"},
		{name: "forbidden", forbidden: true, expected: "discovery is forbidden"},
		{name: "denied verb", discovered: true, expected: "required Kubernetes permissions are denied"},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := kubernetesfake.NewSimpleClientset()
			if test.forbidden {
				client.PrependReactor("get", "resource", func(k8stesting.Action) (bool, runtime.Object, error) {
					return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "discovery"}, "", nil)
				})
			}
			if test.discovered {
				installSandboxDiscovery(client)
			}
			client.PrependReactor("create", "selfsubjectaccessreviews", func(action k8stesting.Action) (bool, runtime.Object, error) {
				_, object, err := allowAccessReview(action)
				review := object.(*authorizationv1.SelfSubjectAccessReview)
				attr := review.Spec.ResourceAttributes
				require.Equal(t, "tasks", attr.Namespace)
				if attr.Resource == "sandboxes" && attr.Verb == "patch" {
					require.Equal(t, "agents.x-k8s.io", attr.Group)
					review.Status.Allowed = false
				}
				return true, review, err
			})
			handler := NewHandler(nil, nil, func(agentkubernetes.ExecutorConfig) (*agentkubernetes.Client, error) {
				return &agentkubernetes.Client{Clientset: client}, nil
			})
			result := handler.testConnection(context.Background(), sandboxDiagnosticRequest())
			require.False(t, result.Success)
			require.Contains(t, result.Error, test.expected)
		})
	}
}

func TestSandboxConnectionReportsUnconfirmedControllerAndCleansProbe(t *testing.T) {
	for _, test := range []struct {
		name, condition string
		reported        bool
	}{
		{name: "no controller response", condition: "none reported"},
		{name: "last condition", condition: "False (DependenciesNotReady)", reported: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := kubernetesfake.NewSimpleClientset()
			installSandboxDiscovery(client)
			client.PrependReactor("create", "selfsubjectaccessreviews", allowAccessReview)
			deleted := make(chan metav1.DeleteOptions, 1)
			probe := &sandboxProbeAPIFixture{deleted: deleted, reported: test.reported}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				probe.serve(t, w, r)
			}))
			defer server.Close()
			handler := NewHandler(nil, nil, func(agentkubernetes.ExecutorConfig) (*agentkubernetes.Client, error) {
				return &agentkubernetes.Client{Clientset: client, RESTConfig: &rest.Config{Host: server.URL}}, nil
			})
			result := handler.testConnection(context.Background(), sandboxDiagnosticRequest())
			require.False(t, result.Success)
			require.Contains(t, result.Error, "controller health is unconfirmed after reconciliation timed out")
			require.Contains(t, result.Error, "last Ready condition "+test.condition)
			select {
			case opts := <-deleted:
				require.EqualValues(t, "probe-uid", *opts.Preconditions.UID)
			default:
				t.Fatal("unreconciled probe was not deleted")
			}
		})
	}
}

func TestSandboxConnectionStreamsOnlyToVerifiedProbePod(t *testing.T) {
	for _, test := range []struct {
		name, transport, expectedError string
		foreign, replaced              bool
	}{
		{name: "port forward", transport: string(agentkubernetes.StreamTransportPortForward)},
		{name: "exec", transport: string(agentkubernetes.StreamTransportExec)},
		{name: "foreign owner", foreign: true, expectedError: "Pod ownership could not be verified"},
		{name: "replaced Pod", transport: string(agentkubernetes.StreamTransportExec), replaced: true, expectedError: "Pod changed before verification"},
	} {
		t.Run(test.name, func(t *testing.T) {
			verifySandboxDiagnosticTransport(t, test.transport, test.expectedError, test.foreign, test.replaced)
		})
	}
}

func TestSandboxProbeRejectsAnAliasForTheExistingWorkspaceClaim(t *testing.T) {
	profile := agentkubernetes.ProfileConfig{
		WorkloadType:  agentkubernetes.WorkloadTypeSandbox,
		Platform:      "linux/amd64",
		MainContainer: "kandev-agent",
		Workspace: agentkubernetes.WorkspaceConfig{
			Mode: agentkubernetes.WorkspaceModeExistingClaim, ClaimName: "workspace",
		},
	}
	source := &agentkubernetes.ResolvedSandboxSource{
		PodTemplate: &corev1.PodTemplate{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
			Containers:  []corev1.Container{{Name: "kandev-agent", Image: "example.test/worker"}},
			HostNetwork: true,
		}}},
	}
	result := &TestResult{}
	_, pod, err := buildSandboxControllerProbe("tasks", "probe", profile, source, result)
	require.NoError(t, err)
	require.Contains(t, result.Warnings, agentkubernetes.Warning{
		Path: "config.pod_template_yaml.template.spec.hostNetwork", Message: "host networking is enabled",
	})
	for _, volume := range pod.Spec.Volumes {
		require.Nil(t, volume.PersistentVolumeClaim, "the probe must not mount the workspace claim")
	}
	source.PodTemplate.Template.Spec.Volumes = []corev1.Volume{{
		Name: "workspace-alias", VolumeSource: corev1.VolumeSource{
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "workspace"},
		},
	}}
	_, _, err = buildSandboxControllerProbe("tasks", "probe", profile, source, result)
	require.ErrorContains(t, err, "workspace claim must only be referenced by the owned workspace volume")
}

func verifySandboxDiagnosticTransport(t *testing.T, transport, expectedError string, foreign, replaced bool) {
	t.Helper()
	client := kubernetesfake.NewSimpleClientset()
	installSandboxDiscovery(client)
	client.PrependReactor("create", "selfsubjectaccessreviews", allowAccessReview)
	probe := &sandboxProbeAPIFixture{deleted: make(chan metav1.DeleteOptions, 1), ready: true}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		probe.serve(t, w, r)
	}))
	t.Cleanup(server.Close)
	podReads := 0
	client.PrependReactor("get", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
		pod := probe.workerPod(t, action.(k8stesting.GetAction).GetName())
		podReads++
		if foreign {
			pod.OwnerReferences[0].UID = "foreign-sandbox-uid"
		}
		if replaced && podReads > 1 {
			pod.UID = "replaced-uid"
		}
		return true, pod, nil
	})
	handler := NewHandler(nil, nil, func(agentkubernetes.ExecutorConfig) (*agentkubernetes.Client, error) {
		return &agentkubernetes.Client{Clientset: client, RESTConfig: &rest.Config{Host: server.URL}}, nil
	})
	var probedTransport string
	recordProbe := func(selected string) StreamingProbe {
		return func(_ context.Context, _ *agentkubernetes.Client, namespace, name, container string) error {
			require.Equal(t, "tasks", namespace)
			require.Contains(t, name, "kandev-sandbox-probe-")
			require.Equal(t, "kandev-agent", container)
			probedTransport = selected
			return nil
		}
	}
	handler.probeStreaming = recordProbe(string(agentkubernetes.StreamTransportPortForward))
	handler.probeExecStreaming = recordProbe(string(agentkubernetes.StreamTransportExec))
	request := sandboxDiagnosticRequest()
	request.Config["transport"] = transport
	result := handler.testConnection(t.Context(), request)
	require.Equal(t, expectedError == "", result.Success, result.Error)
	if expectedError != "" {
		require.Empty(t, probedTransport)
		require.Contains(t, result.Error, expectedError)
	} else {
		require.Empty(t, probedTransport)
		require.Contains(t, result.Warnings[len(result.Warnings)-1].Message, "transport is unconfirmed")
	}
	permissions := accessReviewPermissions(client.Actions())
	require.Contains(t, permissions, "create pods/exec")
	if transport == string(agentkubernetes.StreamTransportExec) {
		require.NotContains(t, permissions, "get pods/portforward")
		require.NotContains(t, permissions, "create pods/portforward")
	} else {
		require.Contains(t, permissions, "get pods/portforward")
		require.Contains(t, permissions, "create pods/portforward")
	}
}

func (p *sandboxProbeAPIFixture) workerPod(t *testing.T, name string) *corev1.Pod {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	templateObject := p.object["spec"].(map[string]any)["podTemplate"].(map[string]any)
	var template corev1.PodTemplateSpec
	require.NoError(t, runtime.DefaultUnstructuredConverter.FromUnstructured(templateObject, &template))
	pod := &corev1.Pod{ObjectMeta: template.ObjectMeta, Spec: template.Spec}
	pod.Name, pod.Namespace, pod.UID = name, "tasks", "probe-pod-uid"
	controller := true
	pod.OwnerReferences = []metav1.OwnerReference{{
		APIVersion: agentkubernetes.SandboxAPIVersion, Kind: agentkubernetes.SandboxKind,
		Name: name, UID: "probe-uid", Controller: &controller,
	}}
	pod.Status = corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{
		Name: "kandev-agent", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
	}}}
	return pod
}

type sandboxProbeAPIFixture struct {
	mu       sync.Mutex
	object   map[string]any
	deleted  chan metav1.DeleteOptions
	ready    bool
	reported bool
}

func (p *sandboxProbeAPIFixture) serve(t *testing.T, w http.ResponseWriter, r *http.Request) {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch r.Method {
	case http.MethodPost:
		if err := json.NewDecoder(r.Body).Decode(&p.object); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		metadata := p.object["metadata"].(map[string]any)
		metadata["uid"] = "probe-uid"
		metadata["generation"] = 1
		status, reason := "False", "DependenciesNotReady"
		if p.ready {
			status, reason = "True", "Ready"
		}
		if p.ready || p.reported {
			p.object["status"] = map[string]any{"conditions": []map[string]any{{
				"type": "Ready", "status": status, "reason": reason, "observedGeneration": 1,
			}}}
		}
	case http.MethodDelete:
		var opts metav1.DeleteOptions
		if err := json.NewDecoder(r.Body).Decode(&opts); err != nil {
			t.Error(err)
		}
		p.deleted <- opts
		p.object = nil
		w.WriteHeader(http.StatusNoContent)
		return
	case http.MethodGet:
	default:
		t.Errorf("unexpected request %s", r.Method)
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if p.object == nil {
		w.WriteHeader(http.StatusNotFound)
		status := &metav1.Status{
			TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Status"},
			Status:   metav1.StatusFailure, Reason: metav1.StatusReasonNotFound, Code: http.StatusNotFound,
			Details: &metav1.StatusDetails{Name: path.Base(r.URL.Path)},
		}
		if err := json.NewEncoder(w).Encode(status); err != nil {
			t.Error(err)
		}
		return
	}
	if err := json.NewEncoder(w).Encode(p.object); err != nil {
		t.Error(err)
	}
}

func installSandboxDiscovery(client *kubernetesfake.Clientset) {
	client.Discovery().(*fake.FakeDiscovery).Resources = []*metav1.APIResourceList{{
		GroupVersion: "agents.x-k8s.io/v1beta1",
		APIResources: []metav1.APIResource{{Name: "sandboxes", Namespaced: true}},
	}}
}

func sandboxDiagnosticRequest() TestRequest {
	return TestRequest{
		Config: map[string]string{
			"auth_mode": "in_cluster", "namespace": "tasks", "request_timeout_seconds": "1",
		},
		ProfileConfig: map[string]string{
			"platform": "linux/amd64", "workload_type": "sandbox", "workspace_mode": "managed_pvc",
			"workspace_size": "1Gi", "sandbox_manifest_yaml": `apiVersion: agents.x-k8s.io/v1beta1
kind: Sandbox
spec:
  podTemplate:
    spec:
      containers:
      - name: kandev-agent
        image: busybox
`,
		},
	}
}
