package lifecycle

import (
	"context"
	"errors"
	"fmt"

	"github.com/containerd/errdefs"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/policy"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

const stopReasonExecutorPolicy = "executor policy"

func launchPolicyType(req *LaunchRequest) string {
	if req.UseWorktree && executor.ExecutorTypeToBackend(models.ExecutorType(req.ExecutorType)) == executor.NameStandalone {
		return string(models.ExecutorTypeWorktree)
	}
	if req.UseWorktree && req.ExecutorType == "" {
		return string(models.ExecutorTypeWorktree)
	}
	return req.ExecutorType
}

func executionPolicyType(execution *AgentExecution) string {
	metadata := execution.MetadataSnapshot()
	kind := attachedExecutorType(execution.RuntimeName, execution.ExecutorType, getMetadataString(metadata, MetadataKeyWorktreeID))
	if kind == string(models.ExecutorTypePluginRemote) {
		return recordedProviderPolicyKey(metadata, getMetadataString(metadata, "executor_id"))
	}
	return kind
}

func recordedExecutorType(record *models.ExecutorRunning) string {
	kind := attachedExecutorType(record.Runtime, getMetadataString(record.Metadata, MetadataKeyExecutorType), record.WorktreeID)
	if kind == string(models.ExecutorTypePluginRemote) {
		return recordedProviderPolicyKey(record.Metadata, record.ExecutorID)
	}
	return kind
}

func recordedProviderPolicyKey(metadata map[string]interface{}, executorID string) string {
	// Inventory belongs to the allocated worker, even if the session now selects a different profile.
	var identity string
	switch inventory := metadata[MetadataKeyPluginExecutor].(type) {
	case pluginExecutorInventory:
		identity = inventory.ProviderIdentity
	case map[string]interface{}:
		identity = getMetadataString(inventory, "provider_identity")
	}
	if identity != "" {
		return models.ExecutorProviderExecutorID(identity)
	}
	if policy.IsProviderID(executorID) {
		return executorID
	}
	return models.ExecutorProviderIDPrefix
}

func (m *Manager) admitExecutorCreation(ctx context.Context, kind, profileID string) (func(), error) {
	if m.executionPolicy == nil || kind != string(models.ExecutorTypePluginRemote) {
		return m.executionPolicy.Admit(kind)
	}
	if err := m.CheckExecutionPolicy(kind); err != nil {
		return nil, err
	}
	if m.executorProfileReader == nil {
		return nil, errors.New("plugin executor profile reader is unavailable")
	}
	profile, err := m.executorProfileReader.GetExecutorProfile(ctx, profileID)
	if err != nil {
		return nil, fmt.Errorf("read plugin executor profile: %w", err)
	}
	if profile == nil || !policy.IsProviderID(profile.ExecutorID) {
		return nil, errors.New("plugin executor profile has no provider identity")
	}
	return m.executionPolicy.Admit(profile.ExecutorID)
}

func attachedExecutorType(runtime executor.Name, selection, worktreeID string) string {
	switch runtime {
	case executor.NameDocker:
		return string(models.ExecutorTypeLocalDocker)
	case executor.NameStandalone:
		if worktreeID != "" || selection == string(models.ExecutorTypeWorktree) {
			return string(models.ExecutorTypeWorktree)
		}
		return string(models.ExecutorTypeLocal)
	case executor.NameUnknown:
		return selection
	default:
		return string(runtime)
	}
}

// Only force runtimes whose policy stop preserves the workspace.
func forceExecutorPolicyStop(runtime executor.Name) bool {
	switch runtime {
	case executor.NameStandalone, executor.NameDocker, executor.NameRemoteDocker, executor.NameSSH:
		return true
	default:
		return false
	}
}

// DrainExecutionPolicy stops exact owned runtimes using the current policy.
func (m *Manager) DrainExecutionPolicy(ctx context.Context) error {
	var errs []error
	for _, execution := range m.executionStore.List() {
		if m.CheckExecutionPolicy(executionPolicyType(execution)) != nil {
			errs = append(errs, m.StopAgentWithReason(ctx, execution.ID, stopReasonExecutorPolicy, forceExecutorPolicyStop(execution.RuntimeName)))
		}
	}
	return errors.Join(append(errs, m.drainPolicyInventory(ctx))...)
}

func (m *Manager) drainPolicyInventory(ctx context.Context) error {
	store, ok := m.runningWriter.(executorRunningInventoryLister)
	if !ok {
		return errors.New("executor runtime inventory is unavailable")
	}
	rows, err := store.ListExecutorsRunning(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, record := range rows {
		if record == nil || record.Runtime == executor.NameDocker ||
			isTerminalExecutorRunningStatus(record.Status) || m.CheckExecutionPolicy(recordedExecutorType(record)) == nil {
			continue
		}
		if !remoteRecoveryOwnerUnsupported(record) {
			m.queueRemoteRecovery(record, nil)
		}
		force := forceExecutorPolicyStop(record.Runtime)
		if err := m.StopAgentWithReason(ctx, record.AgentExecutionID, stopReasonExecutorPolicy, force); err != nil {
			errs = append(errs, fmt.Errorf("stop executor %s: %w", record.AgentExecutionID, err))
		}
	}
	if m.CheckExecutionPolicy("local") != nil {
		errs = append(errs, m.drainStandalonePolicyInstances(ctx))
	}
	if m.CheckExecutionPolicy("local_docker") != nil {
		errs = append(errs, m.drainPolicyDockerInventory(ctx))
	}
	return errors.Join(errs...)
}

func (m *Manager) drainStandalonePolicyInstances(ctx context.Context) error {
	backend, err := m.executorRegistry.GetBackend(executor.NameStandalone)
	if err != nil {
		return err
	}
	standalone, ok := backend.(*StandaloneExecutor)
	if !ok {
		return errors.New("standalone inventory is unavailable")
	}
	control, controlCtx, release, _, err := standalone.acquireControl(ctx)
	if err != nil {
		return err
	}
	defer release()
	instances, err := control.ListInstances(controlCtx)
	if err != nil {
		return err
	}
	for _, instance := range instances {
		if err := control.DeleteInstance(controlCtx, instance.ID); err != nil {
			return fmt.Errorf("stop host instance %s: %w", instance.ID, err)
		}
	}
	remaining, err := control.ListInstances(controlCtx)
	if err != nil {
		return err
	}
	if len(remaining) > 0 {
		return errors.New("host instances remain after cleanup")
	}
	return nil
}

func (m *Manager) drainPolicyDockerInventory(ctx context.Context) error {
	store, ok := m.runningWriter.(executorRunningInventoryLister)
	if !ok {
		return errors.New("docker runtime inventory is unavailable")
	}
	rows, err := store.ListExecutorsRunning(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, row := range rows {
		if row == nil || row.Runtime != executor.NameDocker || isTerminalExecutorRunningStatus(row.Status) {
			continue
		}
		if err := m.stopPolicyDockerRecord(ctx, row); err != nil {
			errs = append(errs, fmt.Errorf("stop Docker executor %s: %w", row.AgentExecutionID, err))
		}
	}
	return errors.Join(errs...)
}

func (m *Manager) stopPolicyDockerRecord(ctx context.Context, row *models.ExecutorRunning) error {
	if row.ContainerID == "" || row.TaskID == "" {
		return errors.New("docker runtime inventory lacks container or task identity")
	}
	backend, err := m.executorRegistry.GetBackend(executor.NameDocker)
	if err != nil {
		return err
	}
	docker, ok := backend.(*DockerExecutor)
	if !ok {
		return errors.New("docker executor is unavailable")
	}
	client, _, err := docker.ensureClient()
	if err != nil {
		return err
	}
	container, err := client.GetContainerInfo(ctx, row.ContainerID)
	if err != nil {
		if errdefs.IsNotFound(err) {
			return nil
		}
		return err
	}
	if container.Labels["kandev.managed"] != boolStringTrue ||
		container.Labels["kandev.task_id"] != row.TaskID ||
		container.Labels["kandev.instance_id"] == "" {
		return errors.New("docker container ownership could not be confirmed")
	}
	return client.StopContainer(ctx, row.ContainerID, dockerStopContainerTimeout)
}
