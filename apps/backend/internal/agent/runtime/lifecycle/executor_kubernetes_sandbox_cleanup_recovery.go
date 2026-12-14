package lifecycle

import (
	"context"
	"encoding/json"

	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func recoverSandboxCleanupInventory(
	ctx context.Context, runtime *kubernetesRuntimeClient, root *unstructured.Unstructured, metadata map[string]any,
	identity kubeexecutor.ResourceIdentity, checkpoint func(context.Context, map[string]any) error,
) (map[string]kubernetesSandboxPVCRef, error) {
	snapshot, err := decodeKubernetesSandboxSnapshot(metadata)
	if err != nil {
		return nil, err
	}
	if err := verifyKubernetesSandboxRoot(root, snapshot.Root, root.GetUID(), identity); err != nil {
		return nil, err
	}
	sandbox, err := candidateKubernetesSandbox(ctx, runtime, root, metadata)
	if err != nil {
		return nil, err
	}
	volumes := map[string]kubernetesSandboxPVCRef{}
	if sandbox != nil {
		if err := recoverSandboxCleanupChildren(ctx, runtime.resources, sandbox, snapshot, metadata, volumes); err != nil {
			return nil, err
		}
	}
	raw, err := json.Marshal(volumes)
	if err != nil {
		return nil, err
	}
	metadata[kubeexecutor.MetadataKeySandboxPVCInventory] = string(raw)
	if err := checkpoint(ctx, metadata); err != nil {
		return nil, err
	}
	return volumes, nil
}

func recoverSandboxCleanupChildren(
	ctx context.Context, resources kubernetesResourceClient, sandbox *unstructured.Unstructured,
	snapshot kubernetesSandboxSnapshot, metadata map[string]any, volumes map[string]kubernetesSandboxPVCRef,
) error {
	pod, err := readSandboxWorkerForCleanup(ctx, resources, sandbox, metadata)
	if err != nil {
		return err
	}
	expected := sandboxExpectedPod(snapshot, sandbox)
	if pod != nil {
		if err := validateKubernetesSandboxPod(pod, expected, getMetadataString(metadata, MetadataKeyKubernetesMainContainer)); err != nil {
			return err
		}
		metadata[MetadataKeyKubernetesPodName] = pod.Name
		metadata[MetadataKeyKubernetesPodUID] = string(pod.UID)
	}
	for _, volume := range expected.Spec.Volumes {
		if volume.PersistentVolumeClaim != nil {
			if err := recoverSandboxCleanupVolume(ctx, resources, sandbox, snapshot, metadata, volume, volumes); err != nil {
				return err
			}
		}
	}
	metadata[MetadataKeyKubernetesSandboxName] = sandbox.GetName()
	metadata[MetadataKeyKubernetesSandboxUID] = string(sandbox.GetUID())
	return nil
}

func readSandboxWorkerForCleanup(ctx context.Context, resources kubernetesResourceClient, sandbox *unstructured.Unstructured, metadata map[string]any) (*corev1.Pod, error) {
	pod, err := resources.GetPod(ctx, sandbox.GetNamespace(), sandbox.GetName())
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if pod == nil || pod.Name != sandbox.GetName() || (getMetadataString(metadata, MetadataKeyKubernetesPodUID) != "" &&
		getMetadataString(metadata, MetadataKeyKubernetesPodUID) != string(pod.UID)) {
		return nil, models.ErrWorkspaceReuseUnsafe
	}
	return pod, verifyKubernetesSandboxController(pod, sandbox, sandbox.GroupVersionKind())
}

func recoverSandboxCleanupVolume(
	ctx context.Context, resources kubernetesResourceClient, sandbox *unstructured.Unstructured,
	snapshot kubernetesSandboxSnapshot, metadata map[string]any, volume corev1.Volume, volumes map[string]kubernetesSandboxPVCRef,
) error {
	lookup, err := getExistingKubernetesWorkspacePVC(ctx, resources, sandbox.GetNamespace(), volume.PersistentVolumeClaim.ClaimName)
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	pvc := lookup.claim
	owned, err := verifySandboxVolumeOwnership(pvc, sandbox, snapshot.Claims, volume.Name, metadata)
	if err != nil {
		return err
	}
	volumes[pvc.Name] = kubernetesSandboxPVCRef{UID: pvc.UID, ControllerOwned: owned}
	return nil
}
