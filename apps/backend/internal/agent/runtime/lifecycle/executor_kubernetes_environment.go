package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/executor"
	kubeexecutor "github.com/kandev/kandev/internal/agent/kubernetes"
	p "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/internal/task/models"
)

const metadataKubernetesTaskOwned = kubeexecutor.MetadataKeyTaskOwned

// KubernetesEnvironmentStore separates physical inventory from session execution rows.
type KubernetesEnvironmentStore interface {
	GetExecutor(context.Context, string) (*models.Executor, error)
	GetTaskEnvironment(context.Context, string) (*models.TaskEnvironment, error)
	GetKubernetesEnvironment(context.Context, string) (*models.KubernetesEnvironment, error)
	ClaimKubernetesEnvironment(context.Context, string, string, int64, string) (*models.KubernetesEnvironment, error)
	ClaimKubernetesEnvironmentCleanup(context.Context, string, string, int64, string) (*models.KubernetesEnvironment, error)
	SaveKubernetesEnvironment(context.Context, *models.KubernetesEnvironment, bool) error
	DeleteKubernetesEnvironment(context.Context, *models.KubernetesEnvironment) error
	ListExecutorsRunningByTaskID(context.Context, string) ([]*models.ExecutorRunning, error)
}

func (m *Manager) wireKubernetesEnvironmentStore() {
	if m.executorRegistry == nil {
		return
	}
	backend, err := m.executorRegistry.GetBackend(executor.NameKubernetes)
	if err != nil {
		return
	}
	runtime, ok := backend.(*KubernetesExecutor)
	if !ok {
		return
	}
	runtime.environmentStore, _ = m.runningWriter.(KubernetesEnvironmentStore)
	runtime.secretStore = m.secretStore
	runtime.resolveRecoverySecret = m.resolveKubernetesRecoverySecret
	runtime.restoreWorkspaceSlots = m.restoreKubernetesWorkspaceSlots
	runtime.recoveryAgent = m.kubernetesRecoveryAgent
}

func (r *KubernetesExecutor) createTaskInstance(ctx context.Context, original *ExecutorCreateRequest) (_ *ExecutorInstance, returnedErr error) {
	unlock := r.lockInstance("environment:" + original.TaskEnvironmentID)
	defer unlock()
	legacy, err := r.isUnadoptedKubernetesResume(ctx, original)
	if err != nil {
		return nil, err
	}
	if legacy {
		return r.createSessionInstance(ctx, original)
	}
	record, err := r.claimTaskKubernetesEnvironment(ctx, original)
	if err != nil {
		return nil, err
	}
	defer func() {
		if record.OperationID != "" {
			persistCtx, cancel := kubernetesDurableContext(ctx)
			defer cancel()
			returnedErr = errors.Join(returnedErr, r.environmentStore.SaveKubernetesEnvironment(persistCtx, record, true))
		}
	}()
	req, err := r.taskKubernetesCreateRequest(ctx, original, record)
	if err != nil {
		return nil, err
	}
	instance, err := r.createSessionInstance(ctx, req)
	if err != nil {
		return nil, err
	}
	defer func() {
		if returnedErr != nil {
			rollbackCtx, cancel := kubernetesDurableContext(ctx)
			defer cancel()
			returnedErr = errors.Join(returnedErr, r.rollbackTaskKubernetesAttachment(rollbackCtx, instance))
		}
	}()
	instance.Metadata[metadataKubernetesTaskOwned] = true
	if record.StorageLayout != "" {
		instance.Metadata[MetadataKeyKubernetesStorageLayout] = record.StorageLayout
	}
	for _, key := range []string{
		MetadataKeyKubernetesAgentStatePolicy,
		MetadataKeyKubernetesAgentStateHome,
	} {
		if value, ok := req.Metadata[key]; ok {
			instance.Metadata[key] = value
		}
	}
	instance.Metadata[MetadataKeyCleanupScript] = getMetadataString(req.Metadata, MetadataKeyCleanupScript)
	if err := r.persistTaskKubernetesAttachment(ctx, record, instance); err != nil {
		return nil, err
	}
	if err := r.environmentStore.SaveKubernetesEnvironment(ctx, record, true); err != nil {
		return nil, err
	}
	return instance, nil
}

func (r *KubernetesExecutor) adoptKubernetesEnvironment(ctx context.Context, req *ExecutorCreateRequest, record *models.KubernetesEnvironment) error {
	rows, err := r.environmentStore.ListExecutorsRunningByTaskID(ctx, req.TaskID)
	if err != nil {
		return err
	}
	var candidate *models.ExecutorRunning
	for _, row := range rows {
		if row == nil || row.Runtime != executor.NameKubernetes {
			continue
		}
		if isSandboxEnvironment(row.Metadata) {
			return fmt.Errorf("%w: Sandbox runtime requires canonical task inventory", models.ErrWorkspaceReuseUnsafe)
		}
		if getMetadataString(row.Metadata, MetadataKeyKubernetesResourceEnvironmentID) != req.TaskEnvironmentID {
			return fmt.Errorf("%w: legacy Kubernetes runtime belongs to a different task environment", models.ErrWorkspaceReuseUnsafe)
		}
		if getMetadataString(row.Metadata, MetadataKeyKubernetesPodUID) == "" {
			return fmt.Errorf("%w: legacy Kubernetes runtime has no recorded Pod identity", models.ErrWorkspaceReuseUnsafe)
		}
		if candidate != nil && !kubernetesLegacyInventoriesAgree(candidate.Metadata, row.Metadata) {
			return fmt.Errorf("%w: legacy Kubernetes runtime inventories disagree", models.ErrWorkspaceReuseUnsafe)
		}
		candidate = row
	}
	if candidate == nil {
		return nil
	}
	record.Metadata = kubernetesEnvironmentInventoryMetadata(candidate.Metadata)
	record.ControlSecretID = getMetadataString(record.Metadata, MetadataKeyAuthTokenSecret)
	record.BootstrapSecretID = getMetadataString(record.Metadata, MetadataKeyBootstrapNonceSecret)
	return nil
}

func kubernetesEnvironmentInventoryMetadata(metadata map[string]interface{}) map[string]interface{} {
	inventory := cloneKubernetesMetadata(metadata)
	delete(inventory, p.BuiltinBindingMetadataKey)
	// Agent state location is session-scoped. The environment record is shared
	// by every attached session and must not replay one session's home.
	delete(inventory, MetadataKeyKubernetesAgentStatePolicy)
	delete(inventory, MetadataKeyKubernetesAgentStateHome)
	delete(inventory, MetadataKeyDurableJournalPath)
	delete(inventory, MetadataKeyDurableJournalOwnerID)
	delete(inventory, MetadataKeyDeliveryRetention)
	return inventory
}

func (r *KubernetesExecutor) attachKubernetesEnvironmentRequest(ctx context.Context, req *ExecutorCreateRequest, record *models.KubernetesEnvironment) error {
	retainedExecutorID := strings.TrimSpace(getMetadataString(record.Metadata, MetadataKeyKubernetesResourceExecutorID))
	retainedProfileID := strings.TrimSpace(getMetadataString(record.Metadata, MetadataKeyKubernetesResourceProfileID))
	requestedExecutorID := strings.TrimSpace(getMetadataString(req.Metadata, "executor_id"))
	requestedProfileID := strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyExecutorProfileID))
	if retainedExecutorID == "" || retainedProfileID == "" {
		return fmt.Errorf("%w: retained Kubernetes runtime identity is incomplete", models.ErrWorkspaceReuseUnsafe)
	}
	if (requestedExecutorID != "" && requestedExecutorID != retainedExecutorID) || requestedProfileID != retainedProfileID {
		return fmt.Errorf("%w: executor/profile identity differs from the retained Kubernetes runtime", models.ErrWorkspaceReuseUnsafe)
	}
	if req.Metadata == nil {
		req.Metadata = make(map[string]interface{})
	}
	// executor_id is deliberately excluded from persisted session metadata. Restore it
	// from the identity pinned to this task environment before creating a reconnect.
	req.Metadata["executor_id"] = retainedExecutorID
	if record.ControlSecretID == "" || record.BootstrapSecretID == "" {
		return fmt.Errorf("%w: retained Kubernetes control credentials are missing", models.ErrWorkspaceReuseUnsafe)
	}
	control, err := kubernetesEnvironmentSecret(record, MetadataKeyAuthTokenSecret)
	if err != nil {
		return err
	}
	bootstrap, err := kubernetesEnvironmentSecret(record, MetadataKeyBootstrapNonceSecret)
	if err != nil {
		return err
	}
	token, err := control.reveal(ctx, r.secretStore)
	if err != nil {
		return err
	}
	nonce, err := bootstrap.reveal(ctx, r.secretStore)
	if err != nil {
		return err
	}
	if strings.TrimSpace(token) == "" || strings.TrimSpace(nonce) == "" {
		return fmt.Errorf("%w: retained Kubernetes control credentials are empty", models.ErrWorkspaceReuseUnsafe)
	}
	remoteID := req.InstanceID
	if req.PreviousExecutionID != "" {
		if previousID := getMetadataString(req.Metadata, MetadataKeyKubernetesAgentctlInstanceID); previousID != "" {
			remoteID = previousID
		}
	}
	// Filter older shared records on read as well as on write.
	for key, value := range kubernetesEnvironmentInventoryMetadata(record.Metadata) {
		req.Metadata[key] = value
	}
	req.Metadata[MetadataKeyAuthTokenSecret] = control.id
	req.Metadata[MetadataKeyBootstrapNonceSecret] = bootstrap.id
	req.Metadata[metadataKubernetesTaskOwned] = true
	// A resumed session retains its own instance independently of sibling inventory.
	req.Metadata[MetadataKeyKubernetesAgentctlInstanceID] = remoteID
	req.AuthToken = token
	req.BootstrapNonce = nonce
	return nil
}

func (r *KubernetesExecutor) persistTaskKubernetesAttachment(ctx context.Context, record *models.KubernetesEnvironment, instance *ExecutorInstance) error {
	provisional := record.Metadata
	replaceCredentials := hasProvisionalKubernetesSandbox(provisional)
	record.Metadata = kubernetesEnvironmentInventoryMetadata(instance.Metadata)
	if err := r.persistKubernetesEnvironmentSecrets(ctx, record, instance, replaceCredentials); err != nil {
		record.Metadata = provisional
		return err
	}
	return nil
}

func (r *KubernetesExecutor) persistKubernetesEnvironmentSecrets(ctx context.Context, record *models.KubernetesEnvironment, instance *ExecutorInstance, replaceCredentials bool) error {
	refs := []struct {
		target           *string
		name, value, key string
	}{
		{&record.ControlSecretID, runtimeAuthKind, instance.AuthToken, MetadataKeyAuthTokenSecret},
		{&record.BootstrapSecretID, runtimeBootstrapKind, instance.BootstrapNonce, MetadataKeyBootstrapNonceSecret},
	}
	for _, item := range refs {
		if item.value == "" {
			return errors.New("kubernetes environment control credential is empty")
		}
		id := *item.target
		if id == "" || replaceCredentials {
			id = kubernetesRuntimeSecretID(record.EnvironmentID, item.name)
		}
		*item.target = id
		ref, err := kubernetesEnvironmentSecret(record, item.key)
		if err != nil {
			return err
		}
		name := item.name + "-" + record.EnvironmentID
		if _, err := storeRuntimeSecret(ctx, r.secretStore, ref, name, item.value, replaceCredentials); err != nil {
			return err
		}
		instance.Metadata[item.key] = *item.target
		record.Metadata[item.key] = *item.target
	}
	return nil
}

func kubernetesLegacyInventoriesAgree(first, second map[string]interface{}) bool {
	keys := []string{
		MetadataKeyKubernetesPodUID, MetadataKeyKubernetesPodName, MetadataKeyKubernetesNamespace,
		MetadataKeyKubernetesPVCUID, MetadataKeyKubernetesPVCName, MetadataKeyKubernetesResourceExecutorID,
		MetadataKeyKubernetesResourceProfileID, MetadataKeyKubernetesResourceInstanceID,
		MetadataKeyKubernetesResourceTaskID, MetadataKeyKubernetesResourceSessionID,
		MetadataKeyKubernetesResourceEnvironmentID, MetadataKeyKubernetesProfileSnapshot,
		MetadataKeyKubernetesStorageLayout,
		MetadataKeyKubernetesInventoryState, MetadataKeyAuthTokenSecret, MetadataKeyBootstrapNonceSecret,
	}
	for _, key := range keys {
		if getMetadataString(first, key) != getMetadataString(second, key) {
			return false
		}
	}
	return getMetadataBool(first, MetadataKeyKubernetesPVCCreated) == getMetadataBool(second, MetadataKeyKubernetesPVCCreated)
}

func (r *KubernetesExecutor) claimTaskKubernetesEnvironment(ctx context.Context, original *ExecutorCreateRequest) (*models.KubernetesEnvironment, error) {
	env, err := r.environmentStore.GetTaskEnvironment(ctx, original.TaskEnvironmentID)
	if err != nil {
		return nil, fmt.Errorf("load Kubernetes task environment: %w", err)
	}
	if env == nil || env.TaskID != original.TaskID || env.ExecutorType != string(executor.NameKubernetes) {
		return nil, fmt.Errorf("%w: task environment does not match the requested Kubernetes task", models.ErrWorkspaceReuseUnsafe)
	}
	if original.WorkspaceReuseRequired && env.Status != models.TaskEnvironmentStatusReady {
		if env.Status == models.TaskEnvironmentStatusCreating {
			return nil, models.ErrWorkspacePreparing
		}
		return nil, fmt.Errorf("%w: Kubernetes task environment status %q is not attachable", models.ErrWorkspaceReuseUnsafe, env.Status)
	}
	if r.secretStore == nil {
		return nil, errors.New("kubernetes environment secret store is unavailable")
	}
	record, err := r.environmentStore.ClaimKubernetesEnvironment(ctx, env.ID, env.TaskID, env.OwnershipGeneration, uuid.NewString())
	if err != nil {
		return nil, fmt.Errorf("%w: claim Kubernetes runtime: %w", models.ErrWorkspaceReuseUnsafe, err)
	}
	return record, nil
}

func (r *KubernetesExecutor) taskKubernetesCreateRequest(ctx context.Context, original *ExecutorCreateRequest, record *models.KubernetesEnvironment) (*ExecutorCreateRequest, error) {
	req := cloneKubernetesCreateRequest(original)
	req.Metadata[metadataKubernetesTaskOwned] = true
	if len(record.Metadata) == 0 {
		if err := r.adoptKubernetesEnvironment(ctx, req, record); err != nil {
			return nil, err
		}
	}
	switch {
	case hasProvisionalKubernetesSandbox(record.Metadata):
		if err := copyProvisionalKubernetesSandbox(req, record.Metadata); err != nil {
			return nil, err
		}
	case len(record.Metadata) > 0:
		if err := r.attachKubernetesEnvironmentRequest(ctx, req, record); err != nil {
			return nil, err
		}
	case req.WorkspaceReuseRequired || isSandboxEnvironment(req.Metadata):
		return nil, fmt.Errorf("%w: retained Kubernetes runtime inventory is missing", models.ErrWorkspaceReuseUnsafe)
	}
	r.installProvisionalEnvironmentInventoryRelease(req, record)
	layout, err := kubernetesTaskStorageLayout(req, record)
	if err != nil {
		return nil, err
	}
	record.StorageLayout = string(layout)
	req.Metadata[MetadataKeyKubernetesStorageLayout] = string(layout)
	statePlan, durableState, err := kubernetesResolveSessionAgentState(req)
	if err != nil {
		return nil, err
	}
	statePolicy := agents.StatePolicyEphemeralHomeOnly
	stateHome := ""
	stateLayout := models.TaskSessionStateLayoutEphemeralHomeOnly
	if durableState {
		statePolicy = agents.StatePolicyDurableStateRoot
		stateHome = statePlan.Dir
		stateLayout = models.TaskSessionStateLayoutDurableStateV1
	} else if req.PreviousExecutionID != "" {
		stateLayout = models.TaskSessionStateLayoutLegacyHome
	}
	req.Metadata[MetadataKeyKubernetesAgentStatePolicy] = string(statePolicy)
	req.Metadata[MetadataKeyKubernetesAgentStateHome] = stateHome
	if !req.StateLayoutKnown || req.StateLayout == "" {
		if req.PersistStateLayout != nil {
			if err := req.PersistStateLayout(ctx, string(stateLayout)); err != nil {
				return nil, err
			}
		}
		req.StateLayout = string(stateLayout)
		req.StateLayoutKnown = true
	}
	req.Env = kubernetesSessionEnvironment(req)
	previousCheckpoint := req.CheckpointRuntimeInventory
	req.CheckpointRuntimeInventory = func(checkpointCtx context.Context, metadata map[string]interface{}) error {
		metadata[metadataKubernetesTaskOwned] = true
		metadata[MetadataKeyCleanupScript] = getMetadataString(req.Metadata, MetadataKeyCleanupScript)
		metadata[MetadataKeyKubernetesStorageLayout] = record.StorageLayout
		record.Metadata = kubernetesEnvironmentInventoryMetadata(metadata)
		if err := r.environmentStore.SaveKubernetesEnvironment(checkpointCtx, record, false); err != nil {
			return err
		}
		if previousCheckpoint != nil {
			return previousCheckpoint(checkpointCtx, metadata)
		}
		return nil
	}
	return req, nil
}

func (r *KubernetesExecutor) installProvisionalEnvironmentInventoryRelease(
	req *ExecutorCreateRequest,
	record *models.KubernetesEnvironment,
) {
	if len(record.Metadata) != 0 || record.ControlSecretID != "" || record.BootstrapSecretID != "" ||
		req.PreviousExecutionID != "" || getMetadataString(req.Metadata, MetadataKeyKubernetesPodName) != "" ||
		isSandboxEnvironment(req.Metadata) ||
		getMetadataString(req.Metadata, MetadataKeyKubernetesWorkspaceMode) == string(kubeexecutor.WorkspaceModeExistingClaim) {
		return
	}
	originalMetadata := cloneKubernetesMetadata(record.Metadata)
	originalControlSecretID := record.ControlSecretID
	originalBootstrapSecretID := record.BootstrapSecretID
	req.ReleaseKubernetesEnvironmentInventory = func(ctx context.Context) error {
		cleared := *record
		cleared.Metadata = cloneKubernetesMetadata(originalMetadata)
		cleared.ControlSecretID = originalControlSecretID
		cleared.BootstrapSecretID = originalBootstrapSecretID
		if err := r.environmentStore.SaveKubernetesEnvironment(ctx, &cleared, false); err != nil {
			return err
		}
		record.Metadata = cleared.Metadata
		record.ControlSecretID = cleared.ControlSecretID
		record.BootstrapSecretID = cleared.BootstrapSecretID
		record.Revision = cleared.Revision
		return nil
	}
}

// kubernetesTaskStorageLayout pins the layout for the task environment. New
// managed claims use split-v1; retained records, adopted legacy runtime rows,
// existing claims, and emptyDir environments keep the legacy geometry.
func kubernetesTaskStorageLayout(
	req *ExecutorCreateRequest,
	record *models.KubernetesEnvironment,
) (kubeexecutor.StorageLayout, error) {
	if record.StorageLayout != "" {
		return kubeexecutor.ParseStorageLayout(record.StorageLayout)
	}
	if layout := getMetadataString(record.Metadata, MetadataKeyKubernetesStorageLayout); layout != "" {
		return kubeexecutor.ParseStorageLayout(layout)
	}
	if len(record.Metadata) > 0 {
		return kubeexecutor.StorageLayoutLegacy, nil
	}
	// An existing pool template owns its workspace mount geometry.
	if getMetadataString(req.Metadata, MetadataKeyKubernetesSandboxWarmPoolName) != "" {
		return kubeexecutor.StorageLayoutLegacy, nil
	}
	if getMetadataString(req.Metadata, MetadataKeyKubernetesWorkspaceMode) == string(kubeexecutor.WorkspaceModeManagedPVC) {
		return kubeexecutor.StorageLayoutSplitV1, nil
	}
	return kubeexecutor.StorageLayoutLegacy, nil
}

func (r *KubernetesExecutor) isUnadoptedKubernetesResume(ctx context.Context, req *ExecutorCreateRequest) (bool, error) {
	if isSandboxEnvironment(req.Metadata) || req.PreviousExecutionID == "" || getMetadataBool(req.Metadata, metadataKubernetesTaskOwned) || getMetadataString(req.Metadata, MetadataKeyKubernetesPodUID) == "" {
		return false, nil
	}
	_, err := r.environmentStore.GetKubernetesEnvironment(ctx, req.TaskEnvironmentID)
	if !errors.Is(err, models.ErrKubernetesEnvironmentNotFound) {
		return false, err
	}
	env, err := r.environmentStore.GetTaskEnvironment(ctx, req.TaskEnvironmentID)
	if err != nil {
		return false, err
	}
	if env == nil || env.TaskID != req.TaskID || env.ExecutorType != string(executor.NameKubernetes) {
		return false, fmt.Errorf("%w: task environment does not match the requested Kubernetes task", models.ErrWorkspaceReuseUnsafe)
	}
	return true, nil
}
