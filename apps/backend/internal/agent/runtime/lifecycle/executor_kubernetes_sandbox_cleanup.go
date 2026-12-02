package lifecycle

import (
	"context"
	"encoding/json"
	"time"

	kubeexecutor "github.com/kandev/kandev/internal/agent/kubernetes"
	"github.com/kandev/kandev/internal/task/models"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/dynamic"
)

func deleteTaskSandbox(ctx context.Context, runtime *kubernetesRuntimeClient, metadata map[string]any, identity kubeexecutor.ResourceIdentity) error {
	var volumes map[string]kubernetesSandboxPVCRef
	if raw := getMetadataString(metadata, kubeexecutor.MetadataKeySandboxPVCInventory); raw != "" {
		if err := json.Unmarshal([]byte(raw), &volumes); err != nil {
			return err
		}
	}
	if getMetadataString(metadata, kubeexecutor.MetadataKeySandboxRootUID) == "" {
		err := reconcileUnrecordedKubernetesSandboxRoot(ctx, runtime, metadata, identity)
		if apierrors.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
	}
	ns := getMetadataString(metadata, MetadataKeyKubernetesNamespace)
	sandbox := getMetadataString(metadata, kubeexecutor.MetadataKeySandboxName)
	sandboxUID := types.UID(getMetadataString(metadata, kubeexecutor.MetadataKeySandboxUID))
	rootUID := types.UID(getMetadataString(metadata, kubeexecutor.MetadataKeySandboxRootUID))
	if err := checkSandboxVolumesForDeletion(ctx, runtime.resources, ns, sandbox, sandboxUID, rootUID, volumes); err != nil {
		return err
	}
	client, root, err := kubeexecutor.ReadSandboxRoot(ctx, runtime.sandboxes, metadata, identity)
	if apierrors.IsNotFound(err) {
		return waitForSandboxVolumeCleanup(ctx, runtime.resources, ns, volumes)
	}
	if err != nil {
		return err
	}
	if len(volumes) == 0 {
		return models.ErrWorkspaceReuseUnsafe
	}
	if getMetadataString(metadata, kubeexecutor.MetadataKeySandboxUID) != "" {
		_, err = kubeexecutor.ReadBoundSandbox(ctx, runtime.sandboxes, root, metadata)
		if err != nil && !apierrors.IsNotFound(err) {
			return err
		}
	}
	if err := deleteVerifiedSandboxRoot(ctx, client, root); err != nil {
		return err
	}
	return waitForSandboxVolumeCleanup(ctx, runtime.resources, ns, volumes)
}

func deleteVerifiedSandboxRoot(ctx context.Context, client dynamic.ResourceInterface, root *unstructured.Unstructured) error {
	uid, rv := root.GetUID(), root.GetResourceVersion()
	if rv == "" {
		return models.ErrWorkspaceReuseUnsafe
	}
	foreground := metav1.DeletePropagationForeground
	err := client.Delete(ctx, root.GetName(), metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid, ResourceVersion: &rv}, PropagationPolicy: &foreground})
	if err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	return wait.PollUntilContextCancel(ctx, 250*time.Millisecond, true, func(ctx context.Context) (bool, error) {
		obj, err := client.Get(ctx, root.GetName(), metav1.GetOptions{})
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
