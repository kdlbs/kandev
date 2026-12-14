package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

type runtimeLaunchBinding struct {
	taskID, sessionID, environmentID, previousID, executorType string
	generation                                                 int64
	reuse                                                      bool
}

type runtimeLaunchSecrets struct {
	authToken, bootstrapNonce string
}

func (m *Manager) resolveLaunchRuntimeSecrets(
	ctx context.Context,
	binding runtimeLaunchBinding,
	metadata map[string]interface{},
) (runtimeLaunchSecrets, error) {
	for key := range metadata {
		if IsRuntimeSecretMetadataKey(key) {
			delete(metadata, key)
		}
	}
	running, err := m.previousRuntimeSecretInventory(ctx, binding)
	if err != nil {
		return runtimeLaunchSecrets{}, err
	}
	if running != nil && running.Runtime == agentruntime.RuntimeKubernetes && getMetadataBool(running.Metadata, metadataKubernetesTaskOwned) {
		// The Kubernetes executor resolves shared credentials after claiming the environment.
		return runtimeLaunchSecrets{}, nil
	}
	var auth, nonce runtimeSecretRef
	if isDockerExecutorType(binding.executorType) {
		auth, nonce, err = m.dockerLaunchSecretRefs(ctx, binding, metadata, running)
	} else {
		auth, err = m.runtimeInventorySecret(ctx, running, MetadataKeyAuthTokenSecret)
		if err == nil {
			nonce, err = m.runtimeInventorySecret(ctx, running, MetadataKeyBootstrapNonceSecret)
		}
		setRuntimeSecretMetadata(metadata, MetadataKeyAuthTokenSecret, auth)
	}
	if err != nil {
		return runtimeLaunchSecrets{}, err
	}
	setRuntimeSecretMetadata(metadata, MetadataKeyBootstrapNonceSecret, nonce)
	token, err := auth.reveal(ctx, m.secretStore)
	if err != nil {
		return runtimeLaunchSecrets{}, fmt.Errorf("resolve runtime auth token: %w", err)
	}
	if token == "" && getMetadataString(metadata, MetadataKeyContainerControlAuthSecret) != "" {
		return runtimeLaunchSecrets{}, errors.New("container control token is empty")
	}
	bootstrap, err := nonce.reveal(ctx, m.secretStore)
	if err != nil {
		return runtimeLaunchSecrets{}, fmt.Errorf("resolve runtime bootstrap nonce: %w", err)
	}
	return runtimeLaunchSecrets{authToken: token, bootstrapNonce: bootstrap}, nil
}

func setRuntimeSecretMetadata(metadata map[string]interface{}, key string, ref runtimeSecretRef) {
	if ref.id != "" {
		metadata[key] = ref.id
	}
}

func (m *Manager) previousRuntimeSecretInventory(ctx context.Context, binding runtimeLaunchBinding) (*models.ExecutorRunning, error) {
	reader, ok := m.runningWriter.(executorRunningReader)
	if !ok || binding.previousID == "" || binding.sessionID == "" || binding.taskID == "" {
		return nil, nil
	}
	record, err := reader.GetExecutorRunningBySessionID(ctx, binding.sessionID)
	if errors.Is(err, models.ErrExecutorRunningNotFound) {
		return nil, nil
	}
	if err != nil || record == nil {
		return nil, err
	}
	if !getMetadataBool(record.Metadata, metadataKubernetesTaskOwned) &&
		getMetadataString(record.Metadata, MetadataKeyAuthTokenSecret) == "" &&
		getMetadataString(record.Metadata, MetadataKeyBootstrapNonceSecret) == "" {
		return nil, nil
	}
	if !binding.matchesRuntimeInventory(record) {
		return nil, errRuntimeSecretOwner
	}
	return record, nil
}

func (binding runtimeLaunchBinding) matchesRuntimeInventory(record *models.ExecutorRunning) bool {
	runtime, known := normalizeExecutorSelection(binding.executorType)
	recordedEnvironment := getMetadataString(record.Metadata, MetadataKeyTaskEnvironmentID)
	return known && runtime == record.Runtime && record.TaskID == binding.taskID && record.SessionID == binding.sessionID &&
		record.AgentExecutionID == binding.previousID && (recordedEnvironment == "" || recordedEnvironment == binding.environmentID)
}

func (m *Manager) dockerLaunchSecretRefs(
	ctx context.Context,
	binding runtimeLaunchBinding,
	metadata map[string]interface{},
	running *models.ExecutorRunning,
) (runtimeSecretRef, runtimeSecretRef, error) {
	environment, err := m.dockerCredentialEnvironment(ctx, binding, getMetadataString(metadata, MetadataKeyContainerID))
	if err != nil || environment == nil {
		return runtimeSecretRef{}, runtimeSecretRef{}, err
	}
	metadata[MetadataKeyContainerID] = environment.ContainerID
	auth, err := m.dockerEnvironmentSecret(ctx, environment, MetadataKeyContainerControlAuthSecret)
	if err != nil {
		return runtimeSecretRef{}, runtimeSecretRef{}, err
	}
	nonce, err := m.dockerEnvironmentSecret(ctx, environment, MetadataKeyBootstrapNonceSecret)
	if err != nil {
		return runtimeSecretRef{}, runtimeSecretRef{}, err
	}
	setRuntimeSecretMetadata(metadata, MetadataKeyContainerControlAuthSecret, auth)
	if auth.id == "" && binding.reuse && running != nil && running.ContainerID == environment.ContainerID {
		auth, err = sessionRuntimeSecret(running, MetadataKeyAuthTokenSecret)
		setRuntimeSecretMetadata(metadata, MetadataKeyAuthTokenSecret, auth)
	}
	return auth, nonce, err
}

func (m *Manager) dockerCredentialEnvironment(ctx context.Context, binding runtimeLaunchBinding, containerID string) (*models.TaskEnvironment, error) {
	if binding.environmentID == "" || m.executorProfileReader == nil || (containerID == "" && !binding.reuse) {
		return nil, nil
	}
	environment, err := m.executorProfileReader.GetTaskEnvironment(ctx, binding.environmentID)
	if errors.Is(err, repoerrors.ErrTaskEnvironmentNotFound) {
		return nil, nil
	}
	if err != nil || environment == nil || environment.ContainerID == "" {
		return nil, err
	}
	if !binding.matchesDockerEnvironment(environment, containerID) {
		return nil, errRuntimeSecretOwner
	}
	if environment.TaskID != binding.taskID {
		if m.taskEnvironmentAccessCheck == nil {
			return nil, errRuntimeSecretOwner
		}
		if err := m.CheckTaskEnvironmentAccess(ctx, binding.taskID, environment.ID); err != nil {
			return nil, err
		}
	}
	return environment, nil
}

func (binding runtimeLaunchBinding) matchesDockerEnvironment(environment *models.TaskEnvironment, containerID string) bool {
	return environment.ID == binding.environmentID && !environment.IsRetired() && environment.ExecutorType == binding.executorType &&
		(containerID == "" || containerID == environment.ContainerID) &&
		(binding.generation == 0 || environment.OwnershipGeneration == binding.generation)
}

type dockerRuntimeSecretInventory interface {
	ListExecutorsRunningByTaskID(context.Context, string) ([]*models.ExecutorRunning, error)
}

func (m *Manager) dockerInventorySecret(ctx context.Context, record *models.ExecutorRunning, key string) (runtimeSecretRef, error) {
	executorType := models.ExecutorTypeLocalDocker
	if record.Runtime == models.ExecutorTypeRemoteDocker.Runtime() {
		executorType = models.ExecutorTypeRemoteDocker
	}
	environment, err := m.dockerCredentialEnvironment(ctx, runtimeLaunchBinding{
		taskID: record.TaskID, environmentID: getMetadataString(record.Metadata, MetadataKeyTaskEnvironmentID),
		executorType: string(executorType),
	}, record.ContainerID)
	if err != nil {
		return runtimeSecretRef{}, err
	}
	if environment != nil {
		envKey := key
		if key == MetadataKeyAuthTokenSecret {
			envKey = MetadataKeyContainerControlAuthSecret
		}
		ref, err := m.dockerEnvironmentSecret(ctx, environment, envKey)
		if err != nil || ref.id != "" {
			return ref, err
		}
	}
	if key == MetadataKeyBootstrapNonceSecret {
		id := getMetadataString(record.Metadata, key)
		if ref, err := ownedRuntimeSecret(id, record.ContainerID, runtimeBootstrapKind); err == nil {
			return ref, nil
		}
	}
	return sessionRuntimeSecret(record, key)
}

func (m *Manager) dockerEnvironmentSecret(ctx context.Context, environment *models.TaskEnvironment, key string) (runtimeSecretRef, error) {
	id := environment.ContainerControlAuthTokenSecretID
	if key == MetadataKeyBootstrapNonceSecret {
		id = environment.ContainerBootstrapNonceSecretID
	}
	kind := runtimeSecretKind(key)
	if ref, err := ownedRuntimeSecret(id, environment.ContainerID, kind); err == nil {
		return ref, nil
	}
	publisher, legacyDeterministic := dockerSecretPublisherID(id, kind)
	if !legacyDeterministic {
		return recordedRuntimeSecret(id, environment.ContainerID, kind)
	}
	reader, ok := m.runningWriter.(dockerRuntimeSecretInventory)
	if !ok {
		return runtimeSecretRef{id: id}, nil
	}
	rows, err := reader.ListExecutorsRunningByTaskID(ctx, environment.TaskID)
	if err != nil {
		return runtimeSecretRef{}, err
	}
	for _, row := range rows {
		if row == nil || row.AgentExecutionID != publisher {
			continue
		}
		if !dockerPublisherMatchesEnvironment(row, environment, key, id) {
			return runtimeSecretRef{}, errRuntimeSecretOwner
		}
		return ownedRuntimeSecret(id, row.AgentExecutionID, kind)
	}
	return runtimeSecretRef{id: id}, nil
}

func dockerPublisherMatchesEnvironment(row *models.ExecutorRunning, environment *models.TaskEnvironment, key, id string) bool {
	return row.TaskID == environment.TaskID && row.Runtime == models.ExecutorType(environment.ExecutorType).Runtime() &&
		(environment.ExecutorID == "" || row.ExecutorID == environment.ExecutorID) &&
		row.ContainerID == environment.ContainerID && getMetadataString(row.Metadata, MetadataKeyTaskEnvironmentID) == environment.ID &&
		getMetadataString(row.Metadata, key) == id
}

func dockerSecretPublisherID(id, kind string) (string, bool) {
	suffix := ":" + kind
	rest, prefixOK := strings.CutPrefix(id, runtimeSecretIDPrefix)
	publisher, suffixOK := strings.CutSuffix(rest, suffix)
	return publisher, prefixOK && suffixOK && publisher != "" && !strings.Contains(publisher, ":")
}
