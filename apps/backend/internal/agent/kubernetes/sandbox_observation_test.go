package kubernetes

import (
	"context"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic/fake"
	"testing"
)

func TestObservedSandboxState(t *testing.T) {
	for _, tc := range []struct {
		mode, condition string
		generation      int64
		want            string
	}{
		{"Suspended", "Ready", 2, "pausing"}, {"Suspended", "Suspended", 2, "paused"}, {"Running", "Ready", 1, "starting"}, {"Running", "Ready", 2, "running"}, {"Running", "Suspended", 2, "starting"},
	} {
		obj := &unstructured.Unstructured{Object: map[string]any{"metadata": map[string]any{"generation": int64(2)}, "spec": map[string]any{"operatingMode": tc.mode}, "status": map[string]any{"conditions": []any{map[string]any{"type": tc.condition, "status": "True", "observedGeneration": tc.generation}}}}}
		if got := ObservedSandboxState(obj); got != tc.want {
			t.Errorf("%v: got %s", tc, got)
		}
	}
}

func TestSandboxRootRejectsReplacement(t *testing.T) {
	obj := &unstructured.Unstructured{}
	obj.SetNamespace("ns")
	obj.SetName("task")
	obj.SetUID("other")
	ref := sandboxObjectRef{Namespace: "ns", Name: "task", UID: "expected"}
	if ref.matches(obj) {
		t.Fatal("accepted replacement")
	}
	obj.SetUID("expected")
	if !ref.matches(obj) {
		t.Fatal("rejected recorded UID")
	}
}

func TestReadBoundSandboxRejectsChangedClaimBinding(t *testing.T) {
	claim := &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"sandbox": map[string]any{"name": "new-binding"}}}}
	claim.SetKind(SandboxClaimKind)
	claim.SetName("claim")
	claim.SetNamespace("work")
	client := fake.NewSimpleDynamicClient(runtime.NewScheme())
	_, err := ReadBoundSandbox(context.Background(), client, claim, map[string]any{MetadataKeySandboxName: "old-binding", MetadataKeySandboxUID: "old-uid"})
	if err == nil || len(client.Actions()) != 0 {
		t.Fatalf("read obsolete binding: %v", err)
	}
}
