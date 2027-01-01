package kubernetes

import "k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

// ObservedSandboxState projects controller acknowledgement of the current generation.
func ObservedSandboxState(obj *unstructured.Unstructured) string {
	if obj.GetDeletionTimestamp() != nil {
		return "terminating"
	}
	mode, _, _ := unstructured.NestedString(obj.Object, "spec", "operatingMode")
	target, pending, done := "Ready", "starting", "running"
	if mode == "Suspended" {
		target, pending, done = "Suspended", "pausing", "paused"
	} else if mode != "" && mode != "Running" {
		return "unknown"
	}
	conditions, _, _ := unstructured.NestedSlice(obj.Object, "status", "conditions")
	for _, v := range conditions {
		condition, ok := v.(map[string]any)
		if !ok {
			continue
		}
		generation, found, _ := unstructured.NestedInt64(condition, "observedGeneration")
		if condition["type"] == target && condition["status"] == "True" && found && generation == obj.GetGeneration() {
			return done
		}
	}
	return pending
}
