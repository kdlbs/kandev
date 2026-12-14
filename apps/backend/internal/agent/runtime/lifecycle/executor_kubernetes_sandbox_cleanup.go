package lifecycle

import (
	"context"
	"encoding/json"
	"time"

	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/dynamic"
)

func deleteTaskSandbox(
	ctx context.Context, runtime *kubernetesRuntimeClient, metadata map[string]any, identity kubeexecutor.ResourceIdentity,
	checkpoint func(context.Context, map[string]any) error,
) error {
	var volumes map[string]kubernetesSandboxPVCRef
	if raw := getMetadataString(metadata, kubeexecutor.MetadataKeySandboxPVCInventory); raw != "" {
		if err := json.Unmarshal([]byte(raw), &volumes); err != nil {
			return err
		}
	}
	client, root, err := sandboxRootForCleanup(ctx, runtime, metadata, identity)
	if apierrors.IsNotFound(err) {
		return waitForSandboxVolumeCleanup(ctx, runtime.resources, getMetadataString(metadata, MetadataKeyKubernetesNamespace), volumes)
	}
	if err != nil {
		return err
	}
	provisional := getMetadataString(metadata, MetadataKeyKubernetesInventoryState) == kubernetesInventoryStateSandboxCreating
	if len(volumes) == 0 && !provisional {
		return models.ErrWorkspaceReuseUnsafe
	}
	if volumes == nil {
		volumes, err = recoverSandboxCleanupInventory(ctx, runtime, root, metadata, identity, checkpoint)
		if err != nil {
			return err
		}
	}
	if err := verifySandboxCleanupInventory(ctx, runtime, root, metadata, volumes); err != nil {
		return err
	}
	if err := deleteVerifiedSandboxRoot(ctx, client, root); err != nil {
		return err
	}
	return waitForSandboxVolumeCleanup(ctx, runtime.resources, root.GetNamespace(), volumes)
}

func sandboxRootForCleanup(ctx context.Context, runtime *kubernetesRuntimeClient, metadata map[string]any, identity kubeexecutor.ResourceIdentity) (dynamic.ResourceInterface, *unstructured.Unstructured, error) {
	if getMetadataString(metadata, kubeexecutor.MetadataKeySandboxRootUID) == "" {
		if err := reconcileUnrecordedKubernetesSandboxRoot(ctx, runtime, metadata, identity); err != nil {
			return nil, nil, err
		}
	}
	return kubeexecutor.ReadSandboxRoot(ctx, runtime.sandboxes, metadata, identity)
}

func verifySandboxCleanupInventory(ctx context.Context, runtime *kubernetesRuntimeClient, root *unstructured.Unstructured, metadata map[string]any, volumes map[string]kubernetesSandboxPVCRef) error {
	sandbox := getMetadataString(metadata, kubeexecutor.MetadataKeySandboxName)
	sandboxUID := types.UID(getMetadataString(metadata, kubeexecutor.MetadataKeySandboxUID))
	if err := checkSandboxVolumesForDeletion(ctx, runtime.resources, root.GetNamespace(), sandbox, sandboxUID, root.GetUID(), volumes); err != nil {
		return err
	}
	if sandboxUID != "" {
		bound, err := kubeexecutor.ReadBoundSandbox(ctx, runtime.sandboxes, root, metadata)
		if err != nil {
			return ignoreAbsentSandboxBinding(err, sandbox)
		}
		if getMetadataString(metadata, MetadataKeyKubernetesInventoryState) == kubernetesInventoryStateSandboxCreating {
			_, err = readSandboxWorkerForCleanup(ctx, runtime.resources, bound, metadata)
			return err
		}
	}
	return nil
}

func ignoreAbsentSandboxBinding(err error, name string) error {
	err = kubeexecutor.SandboxRootLookupError(err, name)
	if apierrors.IsNotFound(err) {
		return nil
	}
	return err
}

func deleteVerifiedSandboxRoot(ctx context.Context, client dynamic.ResourceInterface, root *unstructured.Unstructured) error {
	uid, rv := root.GetUID(), root.GetResourceVersion()
	if rv == "" {
		return models.ErrWorkspaceReuseUnsafe
	}
	foreground := metav1.DeletePropagationForeground
	err := client.Delete(ctx, root.GetName(), metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}, PropagationPolicy: &foreground})
	err = kubeexecutor.SandboxRootLookupError(err, root.GetName())
	if err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	return wait.PollUntilContextCancel(ctx, 250*time.Millisecond, true, func(ctx context.Context) (bool, error) {
		obj, err := client.Get(ctx, root.GetName(), metav1.GetOptions{})
		err = kubeexecutor.SandboxRootLookupError(err, root.GetName())
		if apierrors.IsNotFound(err) {
			return true, nil
		}
		if err != nil {
			return false, err
		}
		if obj.GetUID() != uid {
			return false, models.ErrWorkspaceReuseUnsafe
		}
		return false, nil
	})
}

func checkSandboxVolumesForDeletion(ctx context.Context, resources kubernetesResourceClient, ns, sandbox string, uid, rootUID types.UID, volumes map[string]kubernetesSandboxPVCRef) error {
	for name, ref := range volumes {
		pvc, err := resources.GetPersistentVolumeClaim(ctx, ns, name)
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return err
		}
		if ref.UID == "" || pvc == nil || pvc.UID != ref.UID || pvc.Name != name || pvc.Namespace != ns {
			return models.ErrWorkspaceReuseUnsafe
		}
		if !sandboxVolumeOwnerMatches(pvc, ref, sandbox, uid, rootUID) {
			return models.ErrWorkspaceReuseUnsafe
		}
	}
	return nil
}

func sandboxVolumeOwnerMatches(pvc *corev1.PersistentVolumeClaim, ref kubernetesSandboxPVCRef, sandbox string, uid, rootUID types.UID) bool {
	if ref.ControllerOwned {
		owner := metav1.GetControllerOf(pvc)
		return uid != "" && owner != nil && owner.Kind == kubeexecutor.SandboxKind &&
			owner.APIVersion == kubeexecutor.SandboxAPIVersion && owner.UID == uid && owner.Name == sandbox
	}
	for _, candidate := range pvc.OwnerReferences {
		if candidate.UID == uid || candidate.UID == rootUID {
			return false
		}
	}
	return true
}

func waitForSandboxVolumeCleanup(ctx context.Context, resources kubernetesResourceClient, ns string, volumes map[string]kubernetesSandboxPVCRef) error {
	for name, ref := range volumes {
		if !ref.ControllerOwned {
			continue
		}
		err := wait.PollUntilContextCancel(ctx, 250*time.Millisecond, true, func(ctx context.Context) (bool, error) {
			pvc, err := resources.GetPersistentVolumeClaim(ctx, ns, name)
			if apierrors.IsNotFound(err) {
				return true, nil
			}
			if err != nil {
				return false, err
			}
			if pvc == nil || pvc.UID != ref.UID {
				return false, models.ErrWorkspaceReuseUnsafe
			}
			return false, nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}
