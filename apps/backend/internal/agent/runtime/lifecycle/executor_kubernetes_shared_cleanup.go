package lifecycle

import (
	"context"
	"errors"

	"github.com/google/uuid"
	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func (r *KubernetesExecutor) stopSharedKubernetesInstance(ctx context.Context, instance *ExecutorInstance) (returnedErr error) {
	if isSandboxEnvironment(instance.Metadata) {
		unlockEnv := r.lockInstance("environment:" + getMetadataString(instance.Metadata, MetadataKeyKubernetesResourceEnvironmentID))
		defer unlockEnv()
	}
	unlock := r.lockInstance(instance.InstanceID)
	defer unlock()
	ctx, cancel := kubernetesDurableContext(ctx)
	defer cancel()
	if r.environmentStore == nil || r.secretStore == nil {
		return errors.New("kubernetes task environment store is unavailable")
	}
	environmentID := getMetadataString(instance.Metadata, MetadataKeyKubernetesResourceEnvironmentID)
	record, err := r.environmentStore.GetKubernetesEnvironment(ctx, environmentID)
	if errors.Is(err, models.ErrKubernetesEnvironmentNotFound) {
		r.closeSharedKubernetesSessions(instance)
		return nil
	}
	if err != nil {
		return err
	}
	if record.TaskID != instance.TaskID {
		return models.ErrWorkspaceReuseUnsafe
	}

	if isSandboxEnvironment(record.Metadata) {
		retired, err := retiredSandboxAttachment(instance.Metadata, record.Metadata)
		if err != nil || retired {
			return err
		}
		record, err = r.claimSandboxSessionStop(ctx, record, instance.StopReason)
		if err != nil {
			return err
		}
		defer func() {
			saveCtx, cancel := kubernetesDurableContext(ctx)
			defer cancel()
			returnedErr = errors.Join(returnedErr, r.environmentStore.SaveKubernetesEnvironment(saveCtx, record, true))
		}()
	}
	session := r.closeSharedKubernetesSessions(instance)
	return r.stopRecordedKubernetesSession(ctx, instance, record, session)
}

// Task deletion cascades the owner rows before the durable cleanup worker
// stops sessions. Only that path may claim the retained resource inventory.
func (r *KubernetesExecutor) claimSandboxSessionStop(ctx context.Context, record *models.KubernetesEnvironment, reason string) (*models.KubernetesEnvironment, error) {
	operationID := uuid.NewString()
	switch reason {
	case StopReasonTaskDeleted, StopReasonCascadeDelete, StopReasonTaskTreeDeleted:
		return r.environmentStore.ClaimKubernetesEnvironmentCleanup(ctx, record.EnvironmentID, record.TaskID, record.OwnershipGeneration, operationID)
	default:
		return r.environmentStore.ClaimKubernetesEnvironment(ctx, record.EnvironmentID, record.TaskID, record.OwnershipGeneration, operationID)
	}
}

// A verified replacement Pod occupies the same Kubernetes name. An attachment
// recorded for its predecessor has no remaining remote instance to stop.
func retiredSandboxAttachment(attached, current map[string]any) (bool, error) {
	for _, key := range []string{
		MetadataKeyKubernetesSandboxRootKind, MetadataKeyKubernetesSandboxRootName, MetadataKeyKubernetesSandboxRootUID,
		MetadataKeyKubernetesSandboxName, MetadataKeyKubernetesSandboxUID, MetadataKeyKubernetesNamespace,
		MetadataKeyKubernetesPodName, MetadataKeyKubernetesResourceExecutorID, MetadataKeyKubernetesResourceEnvironmentID,
	} {
		if identity := getMetadataString(current, key); identity == "" || identity != getMetadataString(attached, key) {
			return false, models.ErrWorkspaceReuseUnsafe
		}
	}
	previous, active := getMetadataString(attached, MetadataKeyKubernetesPodUID), getMetadataString(current, MetadataKeyKubernetesPodUID)
	if previous == "" || active == "" {
		return false, models.ErrWorkspaceReuseUnsafe
	}
	return previous != active, nil
}

func (r *KubernetesExecutor) stopRecordedKubernetesSession(ctx context.Context, instance *ExecutorInstance, record *models.KubernetesEnvironment, session *kubernetesSession) error {
	instance, err := r.taskKubernetesStopInstance(ctx, instance, record)
	if err != nil {
		return err
	}
	runtime, err := r.kubernetesCleanupRuntime(instance, session)
	if err != nil {
		return err
	}
	recorded, identity, err := kubernetesCleanupInventory(instance)
	if err != nil {
		return err
	}
	suspend := isSandboxEnvironment(record.Metadata) && instance.StopReason != StopReasonBackendShutdown
	if isSandboxEnvironment(record.Metadata) {
		suspended, err := sandboxSuspensionRequested(ctx, runtime, record.Metadata, identity)
		if apierrors.IsNotFound(err) {
			return nil
		}
		if err != nil || suspended {
			return err
		}
	}
	pod, err := currentKubernetesControlPod(ctx, runtime, instance.Metadata, recorded, identity)
	if errors.Is(err, errKubernetesControlPodMissing) || (suspend && sandboxPodUnavailableForControl(err)) {
		if !suspend {
			return nil
		}
		return r.suspendSandboxWithoutControlPod(ctx, runtime, instance, identity)
	}
	if err != nil {
		return err
	}

	ref, err := kubernetesEnvironmentSecret(record, MetadataKeyAuthTokenSecret)
	if err != nil {
		return err
	}
	return r.stopRecordedKubernetesControl(ctx, runtime, pod, instance, ref, identity, suspend)
}

func sandboxPodUnavailableForControl(err error) bool {
	return errors.Is(err, errSandboxPodFailed) || errors.Is(err, errSandboxPodStarting) ||
		errors.Is(err, errSandboxPodTerminating) || errors.Is(err, errSandboxPodReplaced)
}

func (r *KubernetesExecutor) stopRecordedKubernetesControl(
	ctx context.Context,
	runtime *kubernetesRuntimeClient,
	pod *corev1.Pod,
	instance *ExecutorInstance,
	ref runtimeSecretRef,
	identity kubeexecutor.ResourceIdentity,
	suspend bool,
) error {
	if ref.id == "" {
		return errRuntimeSecretOwner
	}
	token, err := ref.reveal(ctx, r.secretStore)
	if err != nil {
		return err
	}
	forward, control, err := r.connectHealthyKubernetesControl(ctx, runtime, pod)
	if err != nil {
		return err
	}
	defer func() { _ = forward.Close() }()
	control.SetAuthToken(token)
	if err := control.DeleteInstance(ctx, getMetadataString(instance.Metadata, MetadataKeyKubernetesAgentctlInstanceID)); err != nil {
		return err
	}
	if !suspend {
		return nil
	}
	remaining, err := control.ListInstances(ctx)
	if err != nil || len(remaining) > 0 {
		return err
	}
	return suspendRecordedSandbox(ctx, runtime, instance.Metadata, identity)
}

func (r *KubernetesExecutor) suspendSandboxWithoutControlPod(ctx context.Context, runtime *kubernetesRuntimeClient, instance *ExecutorInstance, identity kubeexecutor.ResourceIdentity) error {
	if r.hasAttachedSandboxSession(identity.EnvironmentID) {
		return nil
	}
	rows, err := r.environmentStore.ListExecutorsRunningByTaskID(ctx, instance.TaskID)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row == nil || row.SessionID == instance.SessionID || getMetadataString(row.Metadata, MetadataKeyKubernetesResourceEnvironmentID) != identity.EnvironmentID {
			continue
		}
		switch row.Status {
		case models.ExecutorRunningStatusStopped, models.ExecutorRunningStatusFailed, models.ExecutorRunningStatusComplete:
		default:
			return nil
		}
	}
	return suspendRecordedSandbox(ctx, runtime, instance.Metadata, identity)
}

func (r *KubernetesExecutor) hasAttachedSandboxSession(environmentID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, session := range r.sessions {
		if session.request != nil && session.request.TaskEnvironmentID == environmentID {
			return true
		}
	}
	return false
}

func suspendRecordedSandbox(ctx context.Context, runtime *kubernetesRuntimeClient, metadata map[string]any, identity kubeexecutor.ResourceIdentity) error {
	err := setSandboxMode(ctx, runtime, metadata, identity, sandboxModeSuspended)
	if apierrors.IsNotFound(err) {
		return nil
	}
	return err
}

func sandboxSuspensionRequested(ctx context.Context, runtime *kubernetesRuntimeClient, metadata map[string]any, identity kubeexecutor.ResourceIdentity) (bool, error) {
	sandbox, err := readRecordedSandbox(ctx, runtime, metadata, identity)
	if err != nil {
		return false, err
	}
	mode, _, err := unstructured.NestedString(sandbox.Object, "spec", "operatingMode")
	return mode == sandboxModeSuspended, err
}

// Rollback owns only the newly attached agent, even if credential persistence failed.
func (r *KubernetesExecutor) rollbackTaskKubernetesAttachment(ctx context.Context, instance *ExecutorInstance) error {
	session := r.closeKubernetesSession(instance.InstanceID)
	runtime, err := r.kubernetesCleanupRuntime(instance, session)
	if err != nil {
		return err
	}
	recorded, identity, err := kubernetesCleanupInventory(instance)
	if err != nil {
		return err
	}
	pod, err := currentKubernetesControlPod(ctx, runtime, instance.Metadata, recorded, identity)
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	forward, control, err := r.connectHealthyKubernetesControl(ctx, runtime, pod)
	if err != nil {
		return err
	}
	defer func() { _ = forward.Close() }()
	control.SetAuthToken(instance.AuthToken)
	return control.DeleteInstance(ctx, getMetadataString(instance.Metadata, MetadataKeyKubernetesAgentctlInstanceID))
}

func (r *KubernetesExecutor) resolveTaskKubernetesStopOwnership(ctx context.Context, instance *ExecutorInstance) error {
	if getMetadataBool(instance.Metadata, metadataKubernetesTaskOwned) || r.environmentStore == nil {
		return nil
	}
	envID := getMetadataString(instance.Metadata, MetadataKeyKubernetesResourceEnvironmentID)
	if envID == "" {
		return nil
	}
	record, err := r.environmentStore.GetKubernetesEnvironment(ctx, envID)
	if errors.Is(err, models.ErrKubernetesEnvironmentNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if record.TaskID != instance.TaskID || getMetadataString(record.Metadata, MetadataKeyKubernetesPodUID) != getMetadataString(instance.Metadata, MetadataKeyKubernetesPodUID) {
		return models.ErrWorkspaceReuseUnsafe
	}
	instance.Metadata[metadataKubernetesTaskOwned] = true
	return nil
}

func (r *KubernetesExecutor) taskKubernetesStopInstance(ctx context.Context, instance *ExecutorInstance, record *models.KubernetesEnvironment) (*ExecutorInstance, error) {
	current, err := r.environmentStore.GetExecutor(ctx, getMetadataString(record.Metadata, MetadataKeyKubernetesResourceExecutorID))
	if err != nil {
		return nil, err
	}
	if current == nil || current.Type != models.ExecutorTypeKubernetes {
		return nil, models.ErrWorkspaceReuseUnsafe
	}
	config, err := kubeexecutor.ParseExecutorConfig(current.Config)
	if err != nil {
		return nil, err
	}
	remoteID := getMetadataString(instance.Metadata, MetadataKeyKubernetesAgentctlInstanceID)
	copyInstance := *instance
	copyInstance.Metadata = overlayCurrentKubernetesConnectionMetadata(record.Metadata, current.Config, config)
	copyInstance.Metadata[MetadataKeyKubernetesAgentctlInstanceID] = remoteID
	return &copyInstance, nil
}

// A resumed execution can have a new local ID while agentctl retains the remote
// session ID. Release every local connection for that exact remote session.
func (r *KubernetesExecutor) closeSharedKubernetesSessions(instance *ExecutorInstance) *kubernetesSession {
	r.mu.Lock()
	var closing []*kubernetesSession
	for id, session := range r.sessions {
		if id == instance.InstanceID || matchesSharedKubernetesSession(session, instance) {
			delete(r.sessions, id)
			closing = append(closing, session)
		}
	}
	r.mu.Unlock()
	for _, session := range closing {
		_ = closeKubernetesSessionResources(session)
	}
	if len(closing) == 0 {
		return nil
	}
	// Every matching connection uses the same pod and executor configuration;
	// any one supplies the fallback runtime client after its forward is closed.
	return closing[0]
}

func matchesSharedKubernetesSession(session *kubernetesSession, instance *ExecutorInstance) bool {
	if session == nil || session.request == nil {
		return false
	}
	req := session.request
	remoteID := getMetadataString(req.Metadata, MetadataKeyKubernetesAgentctlInstanceID)
	if remoteID == "" {
		remoteID = req.InstanceID
	}
	return req.TaskID == instance.TaskID && req.SessionID == instance.SessionID &&
		req.TaskEnvironmentID == getMetadataString(instance.Metadata, MetadataKeyKubernetesResourceEnvironmentID) &&
		remoteID == getMetadataString(instance.Metadata, MetadataKeyKubernetesAgentctlInstanceID)
}
