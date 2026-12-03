package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	kubeexecutor "github.com/kandev/kandev/internal/agent/kubernetes"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
)

const (
	sandboxModeRunning   = "Running"
	sandboxModeSuspended = "Suspended"
)

func readRecordedSandbox(ctx context.Context, runtime *kubernetesRuntimeClient, metadata map[string]any, identity kubeexecutor.ResourceIdentity) (*unstructured.Unstructured, error) {
	_, root, err := kubeexecutor.ReadSandboxRoot(ctx, runtime.sandboxes, metadata, identity)
	if err != nil {
		return nil, err
	}
	return kubeexecutor.ReadBoundSandbox(ctx, runtime.sandboxes, root, metadata)
}

func isSandboxEnvironment(metadata map[string]any) bool {
	return getMetadataString(metadata, kubeexecutor.MetadataKeySandboxRootKind) != ""
}

func sandboxModePatch(obj *unstructured.Unstructured, mode string) ([]byte, error) {
	if obj.GetResourceVersion() == "" || obj.GetUID() == "" {
		return nil, errors.New("incomplete Sandbox identity")
	}
	return json.Marshal(map[string]any{"metadata": map[string]string{"uid": string(obj.GetUID()), "resourceVersion": obj.GetResourceVersion()}, "spec": map[string]string{"operatingMode": mode}})
}

func setSandboxMode(ctx context.Context, runtime *kubernetesRuntimeClient, metadata map[string]any, identity kubeexecutor.ResourceIdentity, mode string) error {
	sandbox, err := readRecordedSandbox(ctx, runtime, metadata, identity)
	if err != nil {
		return err
	}
	current, _, err := unstructured.NestedString(sandbox.Object, "spec", "operatingMode")
	if err != nil {
		return err
	}
	if current == mode || mode == sandboxModeRunning && current == "" {
		return nil
	}
	// The environment lock orders this check with final Stop.
	if mode == sandboxModeRunning && agentruntime.IsPassiveSandboxAccess(ctx) {
		return ErrSandboxPaused
	}
	patch, err := sandboxModePatch(sandbox, mode)
	if err != nil {
		return err
	}
	_, err = runtime.sandboxes.Resource(kubeexecutor.SandboxResource).Namespace(sandbox.GetNamespace()).Patch(ctx, sandbox.GetName(), types.MergePatchType, patch, metav1.PatchOptions{})
	return err
}

func (r *KubernetesExecutor) resumeSandboxPod(ctx context.Context, runtime *kubernetesRuntimeClient, req *ExecutorCreateRequest, recorded kubernetesRecordedState, identity kubeexecutor.ResourceIdentity) (*corev1.Pod, error) {
	if err := setSandboxMode(ctx, runtime, req.Metadata, identity, sandboxModeRunning); err != nil {
		return nil, err
	}
	var pod *corev1.Pod
	err := wait.PollUntilContextCancel(ctx, 250*time.Millisecond, true, func(ctx context.Context) (bool, error) {
		sandbox, err := readRecordedSandbox(ctx, runtime, req.Metadata, identity)
		if err != nil {
			return false, err
		}
		if getMetadataString(req.Metadata, MetadataKeyKubernetesSandboxRootKind) == kubernetesSandboxClaimKind &&
			kubeexecutor.ObservedSandboxState(sandbox) != kubernetesStatusRunning {
			return false, nil
		}
		candidate := cloneKubernetesMetadata(req.Metadata)
		delete(candidate, MetadataKeyKubernetesPodUID)
		pod, err = resolveKubernetesSandboxPod(ctx, runtime, candidate, identity)
		if errors.Is(err, errKubernetesControlPodMissing) || errors.Is(err, errSandboxPodStarting) || errors.Is(err, errSandboxPodTerminating) {
			return false, nil
		}
		return err == nil, err
	})
	if err != nil {
		return nil, err
	}
	if pod.UID != recorded.podUID {
		profile, err := kubernetesProfileFromRecordedSnapshot(req.Metadata)
		if err != nil {
			return nil, err
		}
		binary, err := r.resolveBinary(ctx, req, profile.Platform)
		if err != nil {
			return nil, err
		}
		if err := r.bootstrapPod(ctx, runtime, req, pod, profile, req.BootstrapNonce, binary); err != nil {
			return nil, err
		}
		req.Metadata[MetadataKeyKubernetesPodUID] = string(pod.UID)
		req.Metadata[MetadataKeyKubernetesPodName] = pod.Name
	}
	return pod, nil
}

func currentKubernetesControlPod(ctx context.Context, runtime *kubernetesRuntimeClient, metadata map[string]any, recorded kubernetesRecordedState, identity kubeexecutor.ResourceIdentity) (*corev1.Pod, error) {
	if isSandboxEnvironment(metadata) {
		pod, err := resolveKubernetesSandboxPod(ctx, runtime, metadata, identity)
		if err != nil {
			return nil, err
		}
		if pod.UID != recorded.podUID || pod.Name != recorded.podName {
			return nil, models.ErrWorkspaceReuseUnsafe
		}
		return pod, nil
	}
	pod, err := runtime.resources.GetPod(ctx, recorded.namespace, recorded.podName)
	if err != nil {
		return nil, kubernetesControlPodLookupError(err)
	}
	return pod, verifyRecordedPod(pod, recorded.namespace, recorded.podName, recorded.podUID, identity)
}

func kubernetesControlPodLookupError(err error) error {
	if apierrors.IsNotFound(err) {
		return fmt.Errorf("%w: %w", errKubernetesControlPodMissing, err)
	}
	return err
}
