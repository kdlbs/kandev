package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"maps"

	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation"
)

type kubernetesSandboxSnapshot struct {
	Root            *unstructured.Unstructured                `json:"root"`
	Pod             *corev1.Pod                               `json:"pod"`
	Claims          []kubeexecutor.SandboxVolumeClaimTemplate `json:"claims,omitempty"`
	SourceKind      string                                    `json:"source_kind"`
	SourceUID       string                                    `json:"source_uid,omitempty"`
	BlueprintHash   string                                    `json:"blueprint_hash"`
	PoolTemplateUID string                                    `json:"pool_template_uid,omitempty"`
}

func (l *kubernetesFreshLaunch) resolveSandboxSnapshot(ctx context.Context) (kubernetesSandboxSnapshot, error) {
	profile, namespace := l.profile, l.executorConfig.Namespace
	source, err := kubeexecutor.ResolveSandboxSource(ctx, l.runtime.sandboxes, namespace, profile)
	if err != nil {
		return kubernetesSandboxSnapshot{}, err
	}
	claims := source.VolumeClaimTemplates
	var generated *kubeexecutor.SandboxVolumeClaimTemplate
	if profile.Workspace.Mode == kubeexecutor.WorkspaceModeManagedPVC && (source.Kind != kubeexecutor.SandboxWarmPoolKind || source.ClaimVolumeTemplates) {
		pvc, err := kubeexecutor.BuildPersistentVolumeClaim(profile.Workspace, kubeexecutor.PVCOptions{
			Name: kubeexecutor.WorkspaceVolumeName, Namespace: namespace, Identity: l.identity,
		})
		if err != nil {
			return kubernetesSandboxSnapshot{}, err
		}
		generated = &kubeexecutor.SandboxVolumeClaimTemplate{
			SandboxClaimMetadata: kubeexecutor.SandboxClaimMetadata{Name: pvc.Name, Labels: pvc.Labels}, Spec: pvc.Spec,
		}
		claims = append(claims, *generated)
	}
	root, pod, err := l.buildSandboxBlueprint(source, claims, generated)
	if err != nil {
		return kubernetesSandboxSnapshot{}, err
	}
	return kubernetesSandboxSnapshot{
		Root: root, Pod: pod, Claims: claims, SourceKind: source.Kind, SourceUID: string(source.UID), PoolTemplateUID: string(source.PoolTemplateUID), BlueprintHash: source.BlueprintHash,
	}, nil
}

func (l *kubernetesFreshLaunch) buildSandboxBlueprint(source *kubeexecutor.ResolvedSandboxSource, claims []kubeexecutor.SandboxVolumeClaimTemplate, generated *kubeexecutor.SandboxVolumeClaimTemplate) (*unstructured.Unstructured, *corev1.Pod, error) {
	namespace := l.executorConfig.Namespace
	labels, err := kubeexecutor.OwnershipLabels(l.identity)
	if err != nil {
		return nil, nil, err
	}
	root := &unstructured.Unstructured{}
	root.SetName(l.podName)
	root.SetNamespace(namespace)
	root.SetLabels(labels)
	root.SetAPIVersion(kubeexecutor.SandboxAPIVersion)
	root.SetKind(kubernetesSandboxKind)
	if err := kubeexecutor.StampCreateNonce(root); err != nil {
		return nil, nil, err
	}

	if source.Kind == kubeexecutor.SandboxWarmPoolKind {
		return buildSandboxPoolClaim(root, source, generated)
	}
	pod, _, err := kubeexecutor.ComposePod(source.PodTemplate, l.profile, kubeexecutor.PodOptions{
		Name: l.podName, Namespace: namespace, Identity: l.identity,
		Command: []string{"sh", "-c"}, Args: []string{kubernetesBootstrapCommand()},
		WorkingDir: kubernetesWorkspacePath, AgentctlPort: kubeexecutor.DefaultAgentctlPort, ManagedPVCName: l.pvcName,
		StorageLayout: l.storageLayout,
	})
	if err != nil {
		return nil, nil, err
	}
	podTemplate := corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: pod.Labels, Annotations: pod.Annotations}, Spec: pod.Spec}
	embedded, err := runtime.DefaultUnstructuredConverter.ToUnstructured(&podTemplate)
	if err != nil {
		return nil, nil, err
	}
	delete(embedded["metadata"].(map[string]interface{}), "creationTimestamp")
	spec := map[string]interface{}{"operatingMode": sandboxModeRunning, "podTemplate": embedded}
	if source.FailedPodPolicy != "" {
		spec["failedPodPolicy"] = source.FailedPodPolicy
	}
	root.Object["spec"] = spec
	if err := setSandboxClaimTemplates(root, claims); err != nil {
		return nil, nil, err
	}
	return root, pod, nil
}

func buildSandboxPoolClaim(root *unstructured.Unstructured, source *kubeexecutor.ResolvedSandboxSource, generated *kubeexecutor.SandboxVolumeClaimTemplate) (*unstructured.Unstructured, *corev1.Pod, error) {
	root.SetAPIVersion(kubeexecutor.SandboxExtensionsAPIVersion)
	root.SetKind(kubernetesSandboxClaimKind)
	pod := &corev1.Pod{ObjectMeta: *source.PodTemplate.Template.ObjectMeta.DeepCopy(), Spec: *source.PodTemplate.Template.Spec.DeepCopy()}
	pod.Labels = sandboxPoolPodLabels(pod.Labels, source.PoolTemplateName)
	if pod.Spec.RestartPolicy == "" {
		pod.Spec.RestartPolicy = corev1.RestartPolicyAlways
	}
	if pod.Spec.AutomountServiceAccountToken == nil {
		pod.Spec.AutomountServiceAccountToken = new(bool)
	}
	root.Object["spec"] = map[string]interface{}{"warmPoolRef": map[string]interface{}{"name": source.Name}}
	if generated != nil {
		if err := setSandboxClaimTemplates(root, []kubeexecutor.SandboxVolumeClaimTemplate{*generated}); err != nil {
			return nil, nil, err
		}
	}
	return root, pod, nil
}

func setSandboxClaimTemplates(root *unstructured.Unstructured, claims []kubeexecutor.SandboxVolumeClaimTemplate) error {
	if len(claims) == 0 {
		return nil
	}
	items := make([]interface{}, 0, len(claims))
	for _, claim := range claims {
		object, err := runtime.DefaultUnstructuredConverter.ToUnstructured(&claim)
		if err != nil {
			return err
		}
		items = append(items, object)
	}
	return unstructured.SetNestedSlice(root.Object, items, "spec", "volumeClaimTemplates")
}

func decodeKubernetesSandboxSnapshot(metadata map[string]interface{}) (kubernetesSandboxSnapshot, error) {
	var state kubernetesSandboxSnapshot
	if err := json.Unmarshal([]byte(getMetadataString(metadata, MetadataKeyKubernetesSandboxSnapshot)), &state); err != nil {
		return state, errors.New("kubernetes lifecycle: recorded Sandbox snapshot is invalid")
	}
	if state.Root == nil || state.Pod == nil || state.Root.GetName() != getMetadataString(metadata, MetadataKeyKubernetesSandboxRootName) ||
		state.Root.GetKind() != getMetadataString(metadata, MetadataKeyKubernetesSandboxRootKind) ||
		state.Root.GetNamespace() != getMetadataString(metadata, MetadataKeyKubernetesNamespace) ||
		state.Root.GetAnnotations()[kubeexecutor.CreateNonceAnnotation] != getMetadataString(metadata, MetadataKeyKubernetesSandboxCreateNonce) ||
		len(validation.IsDNS1123Subdomain(state.Root.GetName())) != 0 {
		return state, fmt.Errorf("kubernetes lifecycle: recorded Sandbox snapshot does not match inventory")
	}
	switch state.Root.GroupVersionKind() {
	case kubeexecutor.SandboxResource.GroupVersion().WithKind(kubernetesSandboxKind),
		kubeexecutor.SandboxClaimResource.GroupVersion().WithKind(kubernetesSandboxClaimKind):
		return state, nil
	default:
		return state, errors.New("kubernetes lifecycle: recorded Sandbox root kind is invalid")
	}
}

// The extension controller uses the template name fingerprint as its
// NetworkPolicy selector for both warm and cold SandboxClaim allocation.
func sandboxPoolPodLabels(labels map[string]string, templateName string) map[string]string {
	result := make(map[string]string, len(labels)+1)
	maps.Copy(result, labels)
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(templateName))
	result["agents.x-k8s.io/sandbox-template-ref-hash"] = fmt.Sprintf("%08x", hash.Sum32())
	return result
}
