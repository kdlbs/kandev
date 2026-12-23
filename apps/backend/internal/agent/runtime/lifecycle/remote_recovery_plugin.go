package lifecycle

import (
	"context"
	"errors"
	"fmt"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
)

func (m *Manager) remoteRecoveryAttemptRecord(ctx context.Context, entry *remoteRecoveryRetry) (*models.ExecutorRunning, bool, error) {
	if entry == nil || entry.record == nil {
		return nil, false, errors.New("remote recovery attempt record is unavailable")
	}
	record := cloneRemoteRecoveryRecord(entry.record)
	if record.Runtime == agentruntime.RuntimePluginRemote {
		current, err := m.currentPluginRemoteRecoveryAttemptRecord(ctx, record)
		return current, err == nil, err
	}
	reader, ok := m.runningWriter.(executorRunningReader)
	if !ok {
		return record, true, nil
	}
	current, err := reader.GetExecutorRunningBySessionID(ctx, record.SessionID)
	if err != nil {
		if errors.Is(err, models.ErrExecutorRunningNotFound) {
			return record, false, nil
		}
		return nil, false, fmt.Errorf("read current remote recovery inventory: %w", err)
	}
	if !sameRemoteRecoveryRecordOwner(record, current) {
		return nil, false, errors.New("remote recovery inventory owner changed")
	}
	return cloneRemoteRecoveryRecord(current), true, nil
}

func sameRemoteRecoveryRecordOwner(expected, current *models.ExecutorRunning) bool {
	return expected != nil && current != nil && expected.SessionID == current.SessionID &&
		expected.TaskID == current.TaskID && expected.AgentExecutionID == current.AgentExecutionID &&
		expected.Runtime == current.Runtime
}

func (m *Manager) currentPluginRemoteRecoveryAttemptRecord(
	ctx context.Context,
	record *models.ExecutorRunning,
) (*models.ExecutorRunning, error) {
	reader, ok := m.runningWriter.(pluginExecutorInventoryReader)
	if !ok {
		return nil, errors.New("plugin remote recovery inventory reader is unavailable")
	}
	current, err := reader.GetExecutorRunningBySessionID(ctx, record.SessionID)
	if err != nil {
		return nil, fmt.Errorf("read current plugin remote recovery inventory: %w", err)
	}
	if !samePluginRecoveryRecordOwner(record, current) {
		return nil, errors.New("plugin remote recovery inventory owner changed")
	}
	if err := validatePluginRecoveryCheckpoint(record, current); err != nil {
		return nil, err
	}
	fresh := cloneRemoteRecoveryRecord(record)
	if fresh.Metadata == nil {
		fresh.Metadata = make(map[string]interface{})
	}
	fresh.Metadata[MetadataKeyPluginExecutor] = current.Metadata[MetadataKeyPluginExecutor]
	fresh.UpdatedAt = current.UpdatedAt
	fresh.Status = current.Status
	fresh.LocalPID = current.LocalPID
	return fresh, nil
}

func samePluginRecoveryRecordOwner(record, current *models.ExecutorRunning) bool {
	return current != nil && current.SessionID == record.SessionID && current.TaskID == record.TaskID &&
		current.AgentExecutionID == record.AgentExecutionID && current.Runtime == record.Runtime
}

func validatePluginRecoveryCheckpoint(record, current *models.ExecutorRunning) error {
	initialInventory, err := decodePluginExecutorInventory(record.Metadata)
	if err != nil {
		return fmt.Errorf("decode pinned plugin recovery inventory: %w", err)
	}
	currentInventory, err := decodePluginExecutorInventory(current.Metadata)
	if err != nil {
		return fmt.Errorf("decode current plugin recovery inventory: %w", err)
	}
	if !samePluginRecoveryCheckpointOwner(initialInventory, currentInventory) ||
		currentInventory.Revision < initialInventory.Revision {
		return errors.New("plugin remote recovery checkpoint identity changed")
	}
	return nil
}

func samePluginRecoveryCheckpointOwner(initial, current pluginExecutorInventory) bool {
	if !samePluginRecoveryCheckpointBase(initial, current) {
		return false
	}
	return samePluginRecoveryRuntimeIdentity(initial, current) && samePluginRecoveryResource(initial, current)
}

func samePluginRecoveryCheckpointBase(initial, current pluginExecutorInventory) bool {
	return initial.PluginID == current.PluginID && initial.InstallationID == current.InstallationID &&
		initial.ProviderKey == current.ProviderKey && initial.ProviderIdentity == current.ProviderIdentity &&
		initial.EnvironmentID == current.EnvironmentID && initial.EnvironmentGeneration == current.EnvironmentGeneration &&
		initial.ContractVersion == current.ContractVersion && initial.ProfileID == current.ProfileID &&
		initial.OperationID == current.OperationID && initial.InputDigest == current.InputDigest
}

func samePluginRecoveryRuntimeIdentity(initial, current pluginExecutorInventory) bool {
	return initial.RuntimeIdentity == "" || current.RuntimeIdentity == initial.RuntimeIdentity
}

func samePluginRecoveryResource(initial, current pluginExecutorInventory) bool {
	if initial.Resource == nil {
		return true
	}
	return current.Resource != nil && current.Resource.GetResourceHandle() == initial.Resource.GetResourceHandle()
}

// pluginStopDefersToEnvironmentCleanup reports whether a stop of a plugin
// executor that agentctl could not be attached to is complete. A stop that ends
// the environment has nothing left to stop through agentctl: the task
// environment cleanup is the single authority that drains, quarantines and
// destroys, and it fails closed from the stored record (an unreadable credential
// that was recorded drains as unreachable). The stop therefore leaves the stored
// record for that cleanup and does not wait for an agentctl that may never
// answer. Stops that keep the environment stay retryable.
func pluginStopDefersToEnvironmentCleanup(runtime agentruntime.Runtime, reason string) bool {
	return runtime == agentruntime.RuntimePluginRemote && shouldRunExecutorCleanup(reason) &&
		reason != StopReasonLaunchRollback
}
