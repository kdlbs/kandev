package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"time"

	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
)

func resolveKubernetesSandboxPod(ctx context.Context, runtime *kubernetesRuntimeClient, metadata map[string]interface{}, identity kubeexecutor.ResourceIdentity) (*corev1.Pod, error) {
	snapshot, err := decodeKubernetesSandboxSnapshot(metadata)
	if err != nil {
		return nil, err
	}
	_, root, err := kubeexecutor.ReadSandboxRoot(ctx, runtime.sandboxes, metadata, identity)
	if err != nil {
		return nil, err
	}
	if err := verifyKubernetesSandboxRoot(root, snapshot.Root, types.UID(getMetadataString(metadata, MetadataKeyKubernetesSandboxRootUID)), identity); err != nil {
		return nil, err
	}
	sandbox, err := kubeexecutor.ReadBoundSandbox(ctx, runtime.sandboxes, root, metadata)
	if err != nil {
		return nil, err
	}
	if root.GetKind() == kubernetesSandboxClaimKind {
		if err := verifyKubernetesSandboxController(sandbox, root, root.GroupVersionKind()); err != nil {
			return nil, err
		}
	}
	pod, _, _, err := verifyKubernetesSandboxPod(ctx, runtime.resources, sandbox, snapshot, metadata)
	return pod, err
}

func pollKubernetesSandboxPod(ctx context.Context, runtime *kubernetesRuntimeClient, snapshot kubernetesSandboxSnapshot, metadata map[string]interface{}, identity kubeexecutor.ResourceIdentity) (*corev1.Pod, error) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	lastCondition := "Unreported"
	for {
		_, root, err := kubeexecutor.ReadSandboxRoot(ctx, runtime.sandboxes, metadata, identity)
		if err != nil {
			return nil, err
		}
		if err := verifyKubernetesSandboxRoot(root, snapshot.Root, types.UID(getMetadataString(metadata, MetadataKeyKubernetesSandboxRootUID)), identity); err != nil {
			return nil, err
		}
		sandbox, err := candidateKubernetesSandbox(ctx, runtime, root, metadata)
		if err != nil && !apierrors.IsNotFound(err) {
			return nil, err
		}
		pod, reason, err := reconcileSandboxPodReady(ctx, runtime.resources, root, sandbox, snapshot, metadata)
		if err != nil {
			return nil, err
		}
		if pod != nil {
			return pod, nil
		}
		if reason != "" {
			lastCondition = reason
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("kubernetes lifecycle: Sandbox reconciliation is unconfirmed (last Ready reason %q): %w", lastCondition, ctx.Err())
		case <-ticker.C:
		}
	}
}

func reconcileSandboxPodReady(ctx context.Context, resources kubernetesResourceClient, root, sandbox *unstructured.Unstructured, snapshot kubernetesSandboxSnapshot, metadata map[string]interface{}) (*corev1.Pod, string, error) {
	if sandbox == nil {
		_, reason := kubernetesSandboxReady(root)
		return nil, reason, nil
	}
	ready, reason := kubernetesSandboxBindingReady(root, sandbox)
	if root.GetKind() == kubernetesSandboxClaimKind && !ready {
		return nil, reason, nil
	}
	pod, workspace, inventory, err := verifyKubernetesSandboxPod(ctx, resources, sandbox, snapshot, metadata)
	if isPendingSandboxPod(err, metadata) {
		return nil, "PodOrStoragePending", nil
	}
	if err != nil {
		return nil, "", err
	}
	metadata[MetadataKeyKubernetesSandboxName] = sandbox.GetName()
	metadata[MetadataKeyKubernetesSandboxUID] = string(sandbox.GetUID())
	metadata[MetadataKeyKubernetesPVCName] = workspace.Name
	metadata[MetadataKeyKubernetesPVCUID] = string(workspace.UID)
	metadata[kubeexecutor.MetadataKeySandboxPVCInventory] = inventory
	return pod, "", nil
}

func candidateKubernetesSandbox(ctx context.Context, runtime *kubernetesRuntimeClient, root *unstructured.Unstructured, metadata map[string]interface{}) (*unstructured.Unstructured, error) {
	if root.GetKind() == kubernetesSandboxKind {
		return root, nil
	}
	name, _, err := unstructured.NestedString(root.Object, "status", "sandbox", "name")
	if err != nil || name == "" {
		return nil, err
	}
	sandbox, err := runtime.sandboxes.Resource(kubeexecutor.SandboxResource).Namespace(root.GetNamespace()).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	if sandbox.GetName() != name || sandbox.GroupVersionKind() != kubeexecutor.SandboxResource.GroupVersion().WithKind(kubernetesSandboxKind) {
		return nil, errors.New("kubernetes lifecycle: Sandbox binding has unexpected type or name")
	}
	if uid := getMetadataString(metadata, MetadataKeyKubernetesSandboxUID); uid != "" &&
		(string(sandbox.GetUID()) != uid || name != getMetadataString(metadata, MetadataKeyKubernetesSandboxName)) {
		return nil, errors.New("kubernetes lifecycle: Sandbox binding differs from recorded UID")
	}
	return sandbox, verifyKubernetesSandboxController(sandbox, root, root.GroupVersionKind())
}

func kubernetesSandboxBindingReady(root, sandbox *unstructured.Unstructured) (bool, string) {
	if root.GetKind() == kubernetesSandboxClaimKind {
		if ready, reason := kubernetesSandboxReady(root); !ready {
			return false, reason
		}
	}
	return kubernetesSandboxReady(sandbox)
}

func kubernetesSandboxReady(sandbox *unstructured.Unstructured) (bool, string) {
	conditions, _, _ := unstructured.NestedSlice(sandbox.Object, "status", "conditions")
	for _, item := range conditions {
		condition, ok := item.(map[string]interface{})
		if !ok || condition["type"] != "Ready" {
			continue
		}
		generation, found, _ := unstructured.NestedInt64(condition, "observedGeneration")
		reason, _, _ := unstructured.NestedString(condition, "reason")
		return condition["status"] == "True" && found && generation == sandbox.GetGeneration(), reason
	}
	return false, ""
}

var (
	errSandboxPodStarting          = errors.New("kubernetes lifecycle: Sandbox Pod has not started")
	errSandboxPodFailed            = errors.New("kubernetes lifecycle: Sandbox Pod startup failed")
	errSandboxPodTerminating       = errors.New("kubernetes lifecycle: Sandbox Pod is terminating")
	errSandboxPodReplaced          = errors.New("kubernetes lifecycle: Sandbox Pod UID differs from recorded inventory")
	errKubernetesControlPodMissing = errors.New("kubernetes lifecycle: control Pod is missing")
)

func isPendingSandboxPod(err error, metadata map[string]interface{}) bool {
	return getMetadataString(metadata, MetadataKeyKubernetesPodUID) == "" &&
		(apierrors.IsNotFound(err) || errors.Is(err, errSandboxPodStarting))
}

func verifyKubernetesSandboxPod(ctx context.Context, resources kubernetesResourceClient, sandbox *unstructured.Unstructured, snapshot kubernetesSandboxSnapshot, metadata map[string]interface{}) (*corev1.Pod, *corev1.PersistentVolumeClaim, string, error) {
	if sandbox.GetDeletionTimestamp() != nil {
		return nil, nil, "", errors.New("kubernetes lifecycle: Sandbox is being deleted")
	}
	mode, _, _ := unstructured.NestedString(sandbox.Object, "spec", "operatingMode")
	if mode != sandboxModeRunning && mode != "" {
		return nil, nil, "", errors.New("kubernetes lifecycle: Sandbox is not running")
	}
	if _, exists, _ := unstructured.NestedFieldNoCopy(sandbox.Object, "spec", "shutdownTime"); exists {
		return nil, nil, "", errors.New("kubernetes lifecycle: Sandbox acquired a shutdown timer")
	}
	pod, err := resources.GetPod(ctx, sandbox.GetNamespace(), sandbox.GetName())
	if err != nil {
		return nil, nil, "", kubernetesControlPodLookupError(err)
	}
	if pod == nil || pod.Name != sandbox.GetName() {
		return nil, nil, "", errors.New("kubernetes lifecycle: Sandbox Pod name is unexpected")
	}
	if err := verifyKubernetesSandboxController(pod, sandbox, sandbox.GroupVersionKind()); err != nil {
		return nil, nil, "", err
	}
	if uid := getMetadataString(metadata, MetadataKeyKubernetesPodUID); uid != "" && string(pod.UID) != uid {
		return nil, nil, "", errSandboxPodReplaced
	}
	if pod.DeletionTimestamp != nil {
		return nil, nil, "", errSandboxPodTerminating
	}
	expected := sandboxExpectedPod(snapshot, sandbox)
	main := getMetadataString(metadata, MetadataKeyKubernetesMainContainer)
	if err := validateKubernetesSandboxPod(pod, expected, main); err != nil {
		return nil, nil, "", err
	}
	if ready, err := kubernetesPodReady(pod, main); err != nil {
		return nil, nil, "", fmt.Errorf("%w: %w", errSandboxPodFailed, err)
	} else if !ready {
		return nil, nil, "", errSandboxPodStarting
	}
	workspace, inventory, err := verifyKubernetesSandboxPVCs(ctx, resources, sandbox, snapshot, expected, metadata)
	return pod, workspace, inventory, err
}

func sandboxExpectedPod(snapshot kubernetesSandboxSnapshot, sandbox *unstructured.Unstructured) *corev1.Pod {
	pod := snapshot.Pod.DeepCopy()
	pod.Name, pod.Namespace = sandbox.GetName(), sandbox.GetNamespace()
	for _, claim := range snapshot.Claims {
		src := corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: claim.Name + "-" + sandbox.GetName()}}
		patched := false
		for index := range pod.Spec.Volumes {
			if pod.Spec.Volumes[index].Name == claim.Name {
				pod.Spec.Volumes[index].VolumeSource = src
				patched = true
			}
		}
		if !patched {
			pod.Spec.Volumes = append(pod.Spec.Volumes, corev1.Volume{Name: claim.Name, VolumeSource: src})
		}
	}
	return pod
}

func validateKubernetesSandboxPod(actual, expected *corev1.Pod, main string) error {
	admitted := actual.DeepCopy()
	admitted.OwnerReferences = nil
	admitted.Spec.NodeName = expected.Spec.NodeName
	// The API defaults an unspecified service account to "default".
	const defaultServiceAccount = "default"
	if expected.Spec.ServiceAccountName == "" && admitted.Spec.ServiceAccountName == defaultServiceAccount {
		admitted.Spec.ServiceAccountName = ""
	}
	if !reflect.DeepEqual(admitted.Spec.RuntimeClassName, expected.Spec.RuntimeClassName) ||
		admitted.Spec.ServiceAccountName != expected.Spec.ServiceAccountName ||
		admitted.Spec.HostNetwork != expected.Spec.HostNetwork || admitted.Spec.HostIPC != expected.Spec.HostIPC ||
		admitted.Spec.HostPID != expected.Spec.HostPID || len(admitted.Spec.EphemeralContainers) != 0 ||
		!sameSandboxPodSecurityContext(admitted.Spec.SecurityContext, expected.Spec.SecurityContext) ||
		!reflect.DeepEqual(admitted.Spec.ShareProcessNamespace, expected.Spec.ShareProcessNamespace) {
		return errors.New("kubernetes lifecycle: Sandbox Pod security or runtime differs from the admitted snapshot")
	}
	for key, value := range expected.Labels {
		if admitted.Labels[key] != value {
			return errors.New("kubernetes lifecycle: Sandbox Pod labels differ from the admitted snapshot")
		}
	}
	if err := kubeexecutor.ValidateAdmittedPod(admitted, expected, main); err != nil {
		return err
	}
	return verifySandboxContainersAndVolumes(admitted, expected)
}

func verifySandboxContainersAndVolumes(admitted, expected *corev1.Pod) error {
	for _, pair := range [][2][]corev1.Container{{admitted.Spec.Containers, expected.Spec.Containers}, {admitted.Spec.InitContainers, expected.Spec.InitContainers}} {
		if len(pair[0]) != len(pair[1]) {
			return errors.New("kubernetes lifecycle: Sandbox Pod container set differs from snapshot")
		}
		for index, container := range pair[0] {
			if !sameSandboxContainer(container, pair[1][index]) {
				return errors.New("kubernetes lifecycle: Sandbox Pod container differs from snapshot")
			}
		}
	}
	if len(admitted.Spec.Volumes) != len(expected.Spec.Volumes) {
		return errors.New("kubernetes lifecycle: Sandbox Pod volume set differs from snapshot")
	}
	for _, volume := range expected.Spec.Volumes {
		index := slices.IndexFunc(admitted.Spec.Volumes, func(actual corev1.Volume) bool { return actual.Name == volume.Name })
		if index < 0 || !reflect.DeepEqual(admitted.Spec.Volumes[index], defaultSandboxVolume(volume)) {
			return errors.New("kubernetes lifecycle: Sandbox Pod volume differs from snapshot")
		}
	}

	return nil
}

func sameSandboxContainer(actual, expected corev1.Container) bool {
	return actual.Name == expected.Name && actual.Image == expected.Image &&
		reflect.DeepEqual(actual.SecurityContext, expected.SecurityContext) &&
		reflect.DeepEqual(actual.Command, expected.Command) && reflect.DeepEqual(actual.Args, expected.Args) &&
		slices.EqualFunc(actual.Env, expected.Env, sameSandboxEnvVar) && reflect.DeepEqual(actual.VolumeMounts, expected.VolumeMounts) &&
		reflect.DeepEqual(actual.VolumeDevices, expected.VolumeDevices)
}

func sameSandboxEnvVar(actual, expected corev1.EnvVar) bool {
	field := expected.ValueFrom
	if field != nil && field.FieldRef != nil && field.FieldRef.APIVersion == "" &&
		actual.ValueFrom != nil && actual.ValueFrom.FieldRef != nil && actual.ValueFrom.FieldRef.APIVersion == "v1" {
		expected = *expected.DeepCopy()
		expected.ValueFrom.FieldRef.APIVersion = "v1"
	}
	return reflect.DeepEqual(actual, expected)
}

type kubernetesSandboxPVCRef struct {
	UID             types.UID `json:"uid"`
	ControllerOwned bool      `json:"controller_owned"`
}

func verifyKubernetesSandboxPVCs(ctx context.Context, resources kubernetesResourceClient, sandbox *unstructured.Unstructured, snapshot kubernetesSandboxSnapshot, expected *corev1.Pod, metadata map[string]interface{}) (*corev1.PersistentVolumeClaim, string, error) {
	var recorded map[string]kubernetesSandboxPVCRef
	if raw := getMetadataString(metadata, kubeexecutor.MetadataKeySandboxPVCInventory); raw != "" {
		if err := json.Unmarshal([]byte(raw), &recorded); err != nil {
			return nil, "", errors.New("kubernetes lifecycle: recorded Sandbox PVC inventory is invalid")
		}
	}
	inventory := map[string]kubernetesSandboxPVCRef{}
	var workspace *corev1.PersistentVolumeClaim
	for _, volume := range expected.Spec.Volumes {
		if volume.PersistentVolumeClaim == nil {
			continue
		}
		lookup, err := getExistingKubernetesWorkspacePVC(ctx, resources, sandbox.GetNamespace(), volume.PersistentVolumeClaim.ClaimName)
		if err != nil {
			return nil, "", err
		}
		pvc := lookup.claim
		owned, err := verifySandboxVolumeOwnership(pvc, sandbox, snapshot.Claims, volume.Name, metadata)
		if err != nil {
			return nil, "", err
		}

		inventory[pvc.Name] = kubernetesSandboxPVCRef{UID: pvc.UID, ControllerOwned: owned}
		if volume.Name == kubeexecutor.WorkspaceVolumeName {
			workspace = pvc
		}
	}
	if workspace == nil {
		return nil, "", errors.New("kubernetes lifecycle: verified Sandbox workspace is missing")
	}
	if uid := getMetadataString(metadata, MetadataKeyKubernetesPVCUID); uid != "" && uid != string(workspace.UID) {
		return nil, "", errors.New("kubernetes lifecycle: Sandbox workspace PVC UID differs from inventory")
	}
	if recorded != nil && !reflect.DeepEqual(recorded, inventory) {
		return nil, "", errors.New("kubernetes lifecycle: Sandbox PVC inventory differs from the admitted snapshot")
	}
	raw, err := json.Marshal(inventory)
	return workspace, string(raw), err
}

func sameSandboxPodSecurityContext(actual, expected *corev1.PodSecurityContext) bool {
	if actual == nil {
		actual = &corev1.PodSecurityContext{}
	}
	if expected == nil {
		expected = &corev1.PodSecurityContext{}
	}
	return reflect.DeepEqual(actual, expected)
}

func defaultSandboxVolume(volume corev1.Volume) corev1.Volume {
	normalized := volume.DeepCopy()
	const defaultMode = 0o644
	switch {
	case normalized.ConfigMap != nil && normalized.ConfigMap.DefaultMode == nil:
		normalized.ConfigMap.DefaultMode = new(int32(defaultMode))
	case normalized.Secret != nil && normalized.Secret.DefaultMode == nil:
		normalized.Secret.DefaultMode = new(int32(defaultMode))
	case normalized.Projected != nil && normalized.Projected.DefaultMode == nil:
		normalized.Projected.DefaultMode = new(int32(defaultMode))
	case normalized.DownwardAPI != nil && normalized.DownwardAPI.DefaultMode == nil:
		normalized.DownwardAPI.DefaultMode = new(int32(defaultMode))
	}
	if normalized.DownwardAPI != nil {
		defaultSandboxDownwardAPIVersions(normalized.DownwardAPI.Items)
	}
	if normalized.Projected != nil {
		for _, source := range normalized.Projected.Sources {
			if source.DownwardAPI != nil {
				defaultSandboxDownwardAPIVersions(source.DownwardAPI.Items)
			}
		}
	}
	return *normalized
}

func defaultSandboxDownwardAPIVersions(items []corev1.DownwardAPIVolumeFile) {
	for _, item := range items {
		if item.FieldRef != nil && item.FieldRef.APIVersion == "" {
			item.FieldRef.APIVersion = "v1"
		}
	}
}

func verifySandboxVolumeOwnership(pvc *corev1.PersistentVolumeClaim, sandbox *unstructured.Unstructured, claims []kubeexecutor.SandboxVolumeClaimTemplate, volumeName string, metadata map[string]interface{}) (bool, error) {
	for _, claim := range claims {
		if claim.Name == volumeName {
			return true, verifySandboxControllerPVC(pvc, sandbox, claim)
		}
	}
	for _, owner := range pvc.OwnerReferences {
		if owner.UID == sandbox.GetUID() || string(owner.UID) == getMetadataString(metadata, MetadataKeyKubernetesSandboxRootUID) {
			return false, errors.New("kubernetes lifecycle: external Sandbox PVC is owned by the task compute")
		}
	}
	return false, nil
}

func verifySandboxControllerPVC(pvc *corev1.PersistentVolumeClaim, sandbox *unstructured.Unstructured, claim kubeexecutor.SandboxVolumeClaimTemplate) error {
	if err := verifyKubernetesSandboxController(pvc, sandbox, sandbox.GroupVersionKind()); err != nil {
		return err
	}
	desired := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: pvc.Name, Namespace: pvc.Namespace, Labels: claim.Labels, Annotations: claim.Annotations},
		Spec:       *claim.Spec.DeepCopy(),
	}
	if desired.Spec.VolumeMode == nil {
		desired.Spec.VolumeMode = new(corev1.PersistentVolumeFilesystem)
	}
	admitted := pvc.DeepCopy()
	admitted.OwnerReferences = nil
	return kubeexecutor.ValidateAdmittedPVC(admitted, desired)
}
