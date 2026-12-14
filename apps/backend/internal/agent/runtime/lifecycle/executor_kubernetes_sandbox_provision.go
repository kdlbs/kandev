package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
)

const (
	kubernetesInventoryStateSandboxCreating      = "sandbox_creating"
	kubernetesInventoryStateSandboxBootstrapping = "sandbox_bootstrapping"
	kubernetesInventoryStateSandboxRecycling     = "sandbox_recycling"
)

func (l *kubernetesFreshLaunch) provisionSandbox(ctx context.Context) (*corev1.Pod, error) {
	if l.runtime.sandboxes == nil || !l.identity.TaskOwned || l.req.CheckpointRuntimeInventory == nil {
		return nil, errors.New("kubernetes lifecycle: Sandbox requires task-owned runtime inventory and a Sandbox client")
	}
	metadata, snapshot, err := l.sandboxCreationIntent(ctx)
	if err != nil {
		return nil, err
	}
	if err := l.ensureSandboxRoot(ctx, metadata, snapshot); err != nil {
		return nil, err
	}
	waitCtx, cancel := kubernetesRequestContext(ctx, l.executorConfig.RequestTimeoutSeconds)
	defer cancel()
	if err := l.recoverSandboxBootstrap(waitCtx, metadata); err != nil {
		return nil, err
	}
	pod, err := pollKubernetesSandboxPod(waitCtx, l.runtime, snapshot, metadata, l.identity)
	if err != nil {
		return nil, err
	}
	pvc, err := getExistingKubernetesWorkspacePVC(ctx, l.runtime.resources, pod.Namespace, getMetadataString(metadata, MetadataKeyKubernetesPVCName))
	if err != nil {
		return nil, err
	}
	if string(pvc.claim.UID) != getMetadataString(metadata, MetadataKeyKubernetesPVCUID) {
		return nil, errors.New("kubernetes lifecycle: Sandbox workspace changed after verification")
	}
	l.workspace = pvc
	l.sandboxMetadata = metadata
	if err := l.checkpoint(ctx, KubernetesInventoryStatePodAdmitted, pod, pvc.claim, false, 0); err != nil {
		return nil, err
	}
	if err := l.verifySandboxWarmSource(ctx, snapshot); err != nil {
		return nil, err
	}
	// Resolve the exact recorded chain after the checkpoint and before credentials.
	return resolveKubernetesSandboxPod(ctx, l.runtime, l.sandboxLaunchMetadata(pod), l.identity)
}

func (l *kubernetesFreshLaunch) sandboxCreationIntent(ctx context.Context) (map[string]interface{}, kubernetesSandboxSnapshot, error) {
	if getMetadataString(l.req.Metadata, MetadataKeyKubernetesSandboxRootKind) != "" {
		existing := cloneKubernetesMetadata(l.req.Metadata)
		snapshot, err := decodeKubernetesSandboxSnapshot(existing)
		if err != nil {
			return nil, snapshot, err
		}
		if snapshot.Root.GetNamespace() != l.executorConfig.Namespace || snapshot.Root.GetName() != l.podName {
			return nil, snapshot, fmt.Errorf("%w: retained Sandbox coordinates differ from the executor", models.ErrWorkspaceReuseUnsafe)
		}
		return existing, snapshot, nil
	}
	snapshot, err := l.resolveSandboxSnapshot(ctx)
	if err != nil {
		return nil, snapshot, err
	}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return nil, snapshot, err
	}
	metadata := kubernetesRuntimeMetadataAtState(l.executorConfig, l.profile, l.identity, nil, nil, false, 0, kubernetesInventoryStateSandboxCreating)
	metadata[MetadataKeyKubernetesSandboxRootKind] = snapshot.Root.GetKind()
	metadata[MetadataKeyKubernetesSandboxRootName] = snapshot.Root.GetName()
	metadata[MetadataKeyKubernetesSandboxCreateNonce] = snapshot.Root.GetAnnotations()[kubeexecutor.CreateNonceAnnotation]
	metadata[MetadataKeyKubernetesSandboxSnapshot] = string(raw)
	metadata[MetadataKeyKubernetesSandboxSourceUID] = snapshot.SourceUID
	metadata[kubeexecutor.MetadataKeySandboxSourceKind] = snapshot.SourceKind
	if l.profile.Workspace.Mode == kubeexecutor.WorkspaceModeExistingClaim {
		workspace, err := getExistingKubernetesWorkspacePVC(ctx, l.runtime.resources, l.executorConfig.Namespace, l.profile.Workspace.ClaimName)
		if err != nil {
			return nil, snapshot, err
		}
		metadata[MetadataKeyKubernetesPVCName] = workspace.claim.Name
		metadata[MetadataKeyKubernetesPVCUID] = string(workspace.claim.UID)
	}
	if err := checkpointKubernetesRuntimeInventory(ctx, l.req, metadata); err != nil {
		return nil, snapshot, err
	}
	return metadata, snapshot, nil
}

func (l *kubernetesFreshLaunch) ensureSandboxRoot(ctx context.Context, metadata map[string]interface{}, snapshot kubernetesSandboxSnapshot) error {
	if getMetadataString(metadata, MetadataKeyKubernetesSandboxRootUID) != "" {
		_, root, err := kubeexecutor.ReadSandboxRoot(ctx, l.runtime.sandboxes, metadata, l.identity)
		if err != nil {
			return err
		}
		return verifyKubernetesSandboxRoot(root, snapshot.Root, types.UID(getMetadataString(metadata, MetadataKeyKubernetesSandboxRootUID)), l.identity)
	}
	resource := kubeexecutor.SandboxResource
	if snapshot.Root.GetKind() == kubernetesSandboxClaimKind {
		resource = kubeexecutor.SandboxClaimResource
	}
	roots := l.runtime.sandboxes.Resource(resource).Namespace(snapshot.Root.GetNamespace())
	root, err := createKubernetesSandboxRoot(ctx, roots, snapshot.Root, l.identity)
	if root == nil {
		return err
	}
	recordSandboxRootUID(metadata, root)
	durableCtx, cancel := kubernetesDurableContext(ctx)
	defer cancel()
	return errors.Join(err, checkpointKubernetesRuntimeInventory(durableCtx, l.req, metadata))
}

func (l *kubernetesFreshLaunch) sandboxLaunchMetadata(pod *corev1.Pod) map[string]interface{} {
	metadata := cloneKubernetesMetadata(l.sandboxMetadata)
	metadata[MetadataKeyKubernetesPodName] = pod.Name
	metadata[MetadataKeyKubernetesPodUID] = string(pod.UID)
	return metadata
}

func (l *kubernetesFreshLaunch) applySandboxMetadata(metadata map[string]interface{}) {
	for _, key := range kubernetesSandboxMetadataKeys {
		if value, ok := l.sandboxMetadata[key]; ok {
			metadata[key] = value
		}
	}
}

var kubernetesSandboxMetadataKeys = []string{
	MetadataKeyKubernetesSandboxRootKind, MetadataKeyKubernetesSandboxRootName, MetadataKeyKubernetesSandboxRootUID,
	MetadataKeyKubernetesSandboxName, MetadataKeyKubernetesSandboxUID, MetadataKeyKubernetesSandboxCreateNonce,
	MetadataKeyKubernetesSandboxSnapshot, MetadataKeyKubernetesSandboxSourceUID, kubeexecutor.MetadataKeySandboxSourceKind,
	kubeexecutor.MetadataKeySandboxPVCInventory,
}

func hasProvisionalKubernetesSandbox(metadata map[string]interface{}) bool {
	return getMetadataString(metadata, MetadataKeyKubernetesSandboxRootKind) != "" &&
		getMetadataString(metadata, MetadataKeyKubernetesInventoryState) != KubernetesInventoryStateReady
}

func copyProvisionalKubernetesSandbox(req *ExecutorCreateRequest, recorded map[string]interface{}) error {
	executorID := getMetadataString(recorded, MetadataKeyKubernetesResourceExecutorID)
	requestedExecutorID := getMetadataString(req.Metadata, "executor_id")
	if executorID == "" || (requestedExecutorID != "" && requestedExecutorID != executorID) ||
		getMetadataString(req.Metadata, MetadataKeyExecutorProfileID) != getMetadataString(recorded, MetadataKeyKubernetesResourceProfileID) {
		return fmt.Errorf("%w: executor/profile differs from provisional Sandbox", models.ErrWorkspaceReuseUnsafe)
	}
	requestedConfig, err := kubernetesExecutorConfigFromMetadata(req.Metadata)
	if err != nil {
		return err
	}
	if getMetadataString(recorded, MetadataKeyKubernetesExecutorConfigHash) != kubernetesConfigHash(requestedConfig) {
		return fmt.Errorf("%w: executor connection differs from provisional Sandbox", models.ErrWorkspaceReuseUnsafe)
	}
	for key, value := range recorded {
		req.Metadata[key] = value
	}
	req.Metadata["executor_id"] = executorID
	return nil
}

func reconcileUnrecordedKubernetesSandboxRoot(ctx context.Context, runtime *kubernetesRuntimeClient, metadata map[string]interface{}, identity kubeexecutor.ResourceIdentity) error {
	snapshot, err := decodeKubernetesSandboxSnapshot(metadata)
	if err != nil {
		return err
	}
	resource := kubeexecutor.SandboxResource
	if snapshot.Root.GetKind() == kubernetesSandboxClaimKind {
		resource = kubeexecutor.SandboxClaimResource
	}
	if runtime.sandboxes == nil {
		return errors.New("kubernetes lifecycle: Sandbox client is unavailable")
	}
	root, err := runtime.sandboxes.Resource(resource).Namespace(snapshot.Root.GetNamespace()).Get(ctx, snapshot.Root.GetName(), metav1.GetOptions{})
	if err != nil {
		return kubeexecutor.SandboxRootLookupError(err, snapshot.Root.GetName())
	}
	if err := verifyKubernetesSandboxRootIdentity(root, snapshot.Root, "", identity); err != nil {
		return err
	}
	recordSandboxRootUID(metadata, root)
	return nil
}

func recordSandboxRootUID(metadata map[string]interface{}, root metav1.Object) {
	metadata[MetadataKeyKubernetesSandboxRootUID] = string(root.GetUID())
	if getMetadataString(metadata, MetadataKeyKubernetesSandboxRootKind) == kubernetesSandboxKind {
		metadata[MetadataKeyKubernetesSandboxName] = root.GetName()
		metadata[MetadataKeyKubernetesSandboxUID] = string(root.GetUID())
	}
}

// A bootstrap nonce can be consumed just before the backend loses its response.
// Recycle only provisional compute because its control token is not durable.
func (l *kubernetesFreshLaunch) recoverSandboxBootstrap(ctx context.Context, metadata map[string]interface{}) error {
	switch getMetadataString(metadata, MetadataKeyKubernetesInventoryState) {
	case kubernetesInventoryStateSandboxBootstrapping:
		if err := l.checkpointSandboxRecycle(ctx, metadata); err != nil {
			return err
		}
	case kubernetesInventoryStateSandboxRecycling:
	default:
		return nil
	}
	if err := setSandboxMode(ctx, l.runtime, metadata, l.identity, "Suspended"); err != nil {
		return err
	}
	if err := l.waitForSandboxBootstrapStop(ctx, metadata); err != nil {
		return err
	}
	if err := setSandboxMode(ctx, l.runtime, metadata, l.identity, sandboxModeRunning); err != nil {
		return err
	}
	delete(metadata, MetadataKeyKubernetesPodUID)
	return nil
}

func (l *kubernetesFreshLaunch) checkpointSandboxRecycle(ctx context.Context, metadata map[string]interface{}) error {
	if _, err := resolveKubernetesSandboxPod(ctx, l.runtime, metadata, l.identity); err != nil && !apierrors.IsNotFound(err) && !errors.Is(err, errSandboxPodStarting) && !errors.Is(err, errSandboxPodFailed) {
		return err
	}
	metadata[MetadataKeyKubernetesInventoryState] = kubernetesInventoryStateSandboxRecycling
	return checkpointKubernetesRuntimeInventory(ctx, l.req, metadata)
}

func (l *kubernetesFreshLaunch) waitForSandboxBootstrapStop(ctx context.Context, metadata map[string]interface{}) error {
	return wait.PollUntilContextCancel(ctx, 250*time.Millisecond, true, func(ctx context.Context) (bool, error) {
		_, root, err := kubeexecutor.ReadSandboxRoot(ctx, l.runtime.sandboxes, metadata, l.identity)
		if err != nil {
			return false, err
		}
		sandbox, err := kubeexecutor.ReadBoundSandbox(ctx, l.runtime.sandboxes, root, metadata)
		if err != nil {
			return false, err
		}
		if kubeexecutor.ObservedSandboxState(sandbox) != "paused" {
			return false, nil
		}
		_, err = l.runtime.resources.GetPod(ctx, sandbox.GetNamespace(), sandbox.GetName())
		if apierrors.IsNotFound(err) {
			return true, nil
		}
		return false, err
	})
}

func (l *kubernetesFreshLaunch) verifySandboxWarmSource(ctx context.Context, snapshot kubernetesSandboxSnapshot) error {
	if snapshot.SourceKind != kubeexecutor.SandboxWarmPoolKind {
		return nil
	}
	source, err := kubeexecutor.ResolveSandboxSource(ctx, l.runtime.sandboxes, snapshot.Root.GetNamespace(), l.profile)
	if err != nil {
		return fmt.Errorf("kubernetes lifecycle: revalidate pool after Sandbox binding: %w", err)
	}
	if snapshot.BlueprintHash == "" || source.BlueprintHash != snapshot.BlueprintHash || string(source.UID) != snapshot.SourceUID ||
		string(source.PoolTemplateUID) != snapshot.PoolTemplateUID {
		return errors.New("kubernetes lifecycle: Sandbox pool or template policy changed during provisioning")
	}
	return nil
}
