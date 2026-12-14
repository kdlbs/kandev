package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/retention"
	"k8s.io/apimachinery/pkg/util/wait"
)

// DestroyKubernetesEnvironment is called only by task resource teardown after
// session termination and the task cleanup barrier have excluded new launches.
func (m *Manager) DestroyKubernetesEnvironment(ctx context.Context, env *models.TaskEnvironment) error {
	if env == nil {
		return nil
	}
	ctx, releaseRetention, retentionErr := retention.AcquireMutation(ctx)
	if retentionErr != nil {
		return retentionErr
	}
	defer releaseRetention()
	if err := m.checkRetainedWorkspaceResource(ctx, env.TaskID, env.ID); err != nil {
		return err
	}

	if m.executorRegistry == nil {
		return errors.New("kubernetes runtime registry is unavailable")
	}
	backend, err := m.executorRegistry.GetBackend(executor.NameKubernetes)
	if err != nil {
		return err
	}
	runtime, ok := backend.(*KubernetesExecutor)
	if !ok {
		return errors.New("kubernetes runtime is unavailable")
	}
	return runtime.destroyTaskEnvironment(ctx, env)
}

func (r *KubernetesExecutor) destroyTaskEnvironment(ctx context.Context, env *models.TaskEnvironment) (returnedErr error) {
	if r.environmentStore == nil {
		return errors.New("kubernetes environment inventory is unavailable")
	}
	unlock := r.lockInstance("environment:" + env.ID)
	defer unlock()
	if _, err := r.environmentStore.GetKubernetesEnvironment(ctx, env.ID); errors.Is(err, models.ErrKubernetesEnvironmentNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	if err := r.ensureKubernetesEnvironmentStopped(ctx, env); err != nil {
		return err
	}
	record, err := r.environmentStore.ClaimKubernetesEnvironmentCleanup(ctx, env.ID, env.TaskID, env.OwnershipGeneration, uuid.NewString())
	if err != nil {
		return err
	}
	defer func() {
		if returnedErr != nil {
			persistCtx, cancel := kubernetesDurableContext(ctx)
			defer cancel()
			returnedErr = errors.Join(returnedErr, r.environmentStore.SaveKubernetesEnvironment(persistCtx, record, true))
		}
	}()
	control, controlErr := kubernetesEnvironmentSecret(record, MetadataKeyAuthTokenSecret)
	bootstrap, bootstrapErr := kubernetesEnvironmentSecret(record, MetadataKeyBootstrapNonceSecret)
	if err := errors.Join(controlErr, bootstrapErr); err != nil {
		return err
	}
	if err := r.deleteTaskKubernetesResources(ctx, record); err != nil {
		return err
	}
	for _, ref := range []runtimeSecretRef{control, bootstrap, control.recovery()} {
		if err := ref.erase(ctx, r.secretStore); err != nil {
			return err
		}
	}
	return r.environmentStore.DeleteKubernetesEnvironment(ctx, record)
}

func (r *KubernetesExecutor) ensureKubernetesEnvironmentStopped(ctx context.Context, env *models.TaskEnvironment) error {
	if r.hasAttachedSandboxSession(env.ID) {
		return models.ErrWorkspaceReuseUnsafe
	}
	rows, err := r.environmentStore.ListExecutorsRunningByTaskID(ctx, env.TaskID)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row == nil || getMetadataString(row.Metadata, MetadataKeyKubernetesResourceEnvironmentID) != env.ID {
			continue
		}
		switch row.Status {
		case models.ExecutorRunningStatusStopped, models.ExecutorRunningStatusFailed, models.ExecutorRunningStatusComplete:
		default:
			return models.ErrWorkspaceReuseUnsafe
		}
	}
	return nil
}

func (r *KubernetesExecutor) deleteTaskKubernetesResources(ctx context.Context, record *models.KubernetesEnvironment) error {
	if len(record.Metadata) == 0 {
		return nil
	}
	current, err := r.environmentStore.GetExecutor(ctx, getMetadataString(record.Metadata, MetadataKeyKubernetesResourceExecutorID))
	if err != nil {
		return err
	}
	if current == nil || current.Type != models.ExecutorTypeKubernetes {
		return models.ErrWorkspaceReuseUnsafe
	}
	config, err := kubeexecutor.ParseExecutorConfig(current.Config)
	if err != nil {
		return err
	}
	metadata := overlayCurrentKubernetesConnectionMetadata(record.Metadata, current.Config, config)
	instance := &ExecutorInstance{TaskID: record.TaskID, SessionID: getMetadataString(metadata, MetadataKeyKubernetesResourceSessionID), Metadata: metadata, StopReason: StopReasonTaskDeleted}
	runtime, err := r.kubernetesCleanupRuntime(instance, nil)
	if err != nil {
		return err
	}
	if isSandboxEnvironment(metadata) {
		identity, err := kubernetesRecordedResourceIdentity(&ExecutorCreateRequest{TaskID: record.TaskID, TaskEnvironmentID: record.EnvironmentID, Metadata: metadata}, false)
		if err != nil {
			return err
		}
		r.runLiveSandboxTerminalCleanupScript(ctx, instance, runtime, identity)
		deleteCtx, cancel := kubernetesRequestContext(ctx, config.RequestTimeoutSeconds)
		defer cancel()
		return deleteTaskSandbox(deleteCtx, runtime, metadata, identity, func(ctx context.Context, recovered map[string]any) error {
			return r.checkpointSandboxCleanup(ctx, record, recovered)
		})
	}
	recorded, identity, err := kubernetesCleanupInventory(instance)
	if err != nil {
		return err
	}
	if err := verifyKubernetesCleanupTargets(ctx, runtime.resources, recorded, identity); err != nil {
		return err
	}
	r.runKubernetesTerminalCleanupScript(ctx, runtime.streams, instance, recorded)
	if err := deleteKubernetesResources(ctx, runtime.resources, recorded, identity); err != nil {
		return fmt.Errorf("delete task Kubernetes resources: %w", err)
	}
	return nil
}

func (r *KubernetesExecutor) runLiveSandboxTerminalCleanupScript(ctx context.Context, instance *ExecutorInstance, runtime *kubernetesRuntimeClient, identity kubeexecutor.ResourceIdentity) {
	if strings.TrimSpace(getMetadataString(instance.Metadata, MetadataKeyCleanupScript)) == "" {
		return
	}
	recorded := decodeKubernetesRecordedStateBase(instance.Metadata)
	if !recorded.podAdmissionVerified() || recorded.podUID == "" {
		return
	}
	if _, err := currentKubernetesControlPod(ctx, runtime, instance.Metadata, recorded, identity); err == nil {
		r.runKubernetesTerminalCleanupScript(ctx, runtime.streams, instance, recorded)
	}
}

func (r *KubernetesExecutor) checkpointSandboxCleanup(ctx context.Context, record *models.KubernetesEnvironment, metadata map[string]any) error {
	for _, key := range []string{
		MetadataKeyKubernetesSandboxRootUID, MetadataKeyKubernetesSandboxName, MetadataKeyKubernetesSandboxUID,
		MetadataKeyKubernetesPodName, MetadataKeyKubernetesPodUID, kubeexecutor.MetadataKeySandboxPVCInventory,
	} {
		if value, ok := metadata[key]; ok {
			record.Metadata[key] = value
		}
	}
	return r.environmentStore.SaveKubernetesEnvironment(ctx, record, false)
}

// ResetKubernetesSandbox releases compute under the task reset barrier. The next
// launch bootstraps the replacement Pod on the recorded workspace.
func (m *Manager) ResetKubernetesSandbox(ctx context.Context, env *models.TaskEnvironment) (result error) {
	if env == nil || m.executorRegistry == nil {
		return models.ErrWorkspaceReuseUnsafe
	}
	if err := m.checkRetainedWorkspaceResource(ctx, env.TaskID, env.ID); err != nil {
		return err
	}
	backend, err := m.executorRegistry.GetBackend(executor.NameKubernetes)
	if err != nil {
		return err
	}
	r, ok := backend.(*KubernetesExecutor)
	if !ok || r.environmentStore == nil {
		return models.ErrWorkspaceReuseUnsafe
	}
	unlock := r.lockInstance("environment:" + env.ID)
	defer unlock()
	if err := r.ensureKubernetesEnvironmentStopped(ctx, env); err != nil {
		return err
	}
	record, err := r.environmentStore.ClaimKubernetesEnvironment(ctx, env.ID, env.TaskID, env.OwnershipGeneration, uuid.NewString())
	if err != nil {
		return err
	}
	defer func() {
		saveCtx, cancel := kubernetesDurableContext(ctx)
		defer cancel()
		result = errors.Join(result, r.environmentStore.SaveKubernetesEnvironment(saveCtx, record, true))
	}()
	if getMetadataString(record.Metadata, MetadataKeyKubernetesInventoryState) != KubernetesInventoryStateReady {
		return fmt.Errorf("%w: Sandbox must finish initial startup before reset", models.ErrWorkspaceReuseUnsafe)
	}
	return r.resetRecordedSandbox(ctx, record)
}

func (r *KubernetesExecutor) resetRecordedSandbox(ctx context.Context, record *models.KubernetesEnvironment) error {
	instance, err := r.taskKubernetesStopInstance(ctx, &ExecutorInstance{TaskID: record.TaskID, Metadata: record.Metadata}, record)
	if err != nil {
		return err
	}
	runtime, err := r.kubernetesCleanupRuntime(instance, nil)
	if err != nil {
		return err
	}
	identity, err := kubernetesRecordedResourceIdentity(&ExecutorCreateRequest{TaskID: record.TaskID, TaskEnvironmentID: record.EnvironmentID, Metadata: record.Metadata}, false)
	if err != nil {
		return err
	}
	if err := setSandboxMode(ctx, runtime, record.Metadata, identity, sandboxModeSuspended); err != nil {
		return err
	}
	config, err := kubernetesExecutorConfigFromMetadata(instance.Metadata)
	if err != nil {
		return err
	}
	waitCtx, cancel := kubernetesRequestContext(ctx, config.RequestTimeoutSeconds)
	defer cancel()
	return wait.PollUntilContextCancel(waitCtx, 250*time.Millisecond, true, func(ctx context.Context) (bool, error) {
		sandbox, err := readRecordedSandbox(ctx, runtime, record.Metadata, identity)
		if err != nil {
			return false, err
		}
		return kubeexecutor.ObservedSandboxState(sandbox) == "paused", nil
	})
}
