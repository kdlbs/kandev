package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
)

func (m *Manager) stopPendingRemoteRecovery(
	ctx context.Context,
	entry *remoteRecoveryRetry,
	reason string,
	force bool,
	stopWatch *stopWaitWatch,
) (bool, error) {
	if entry == nil || entry.record == nil || entry.record.AgentExecutionID == "" || entry.record.SessionID == "" {
		return false, errors.New("pending remote recovery identity is incomplete")
	}
	if reason == StopReasonBackendShutdown || reason == StopReasonRecoverableAgentFailure {
		return false, nil
	}
	if entry.stopRuntimeCompleted {
		return m.settlePendingRemoteStop(ctx, entry, reason, force, stopWatch)
	}
	if handled, err := m.stopPersistedPendingRemoteOwner(ctx, entry, reason, force, stopWatch); handled || err != nil {
		return handled, err
	}
	if m.executorRegistry == nil {
		return false, errors.New("remote runtime registry is unavailable")
	}
	if err := m.validatePendingRemoteStopOwner(ctx, entry); err != nil {
		return false, err
	}
	backend, err := m.executorRegistry.GetBackend(entry.record.Runtime)
	if err != nil {
		return false, fmt.Errorf("get persisted remote runtime %s: %w", entry.record.Runtime, err)
	}
	stopWatch.advance(stopWaitRemoteRecovery)
	ri, outcome, err := m.recoverPendingRemoteStopInstance(ctx, backend, entry)
	if err != nil {
		return false, fmt.Errorf("attach exact remote execution for stop: %w", err)
	}
	// A parked environment is proven stopped and takes the absent-owner path,
	// which destroys it.
	if ri == nil && !remoteRecoveryOutcomeProvesStopped(entry.record.Runtime, outcome) &&
		pluginStopDefersToEnvironmentCleanup(entry.record.Runtime, reason) {
		return true, nil
	}
	if ri == nil {
		return m.stopAbsentRemoteOwner(ctx, backend, entry, reason, force, outcome, stopWatch)
	}
	return m.stopAttachedRemoteOwner(ctx, backend, entry, ri, reason, force, stopWatch)
}

func (m *Manager) recoverPendingRemoteStopInstance(
	ctx context.Context,
	backend ExecutorBackend,
	entry *remoteRecoveryRetry,
) (*ExecutorInstance, RecoveryCandidateOutcome, error) {
	attemptRecord, _, err := m.remoteRecoveryAttemptRecord(ctx, entry)
	if err != nil {
		return nil, "", err
	}
	record := m.revealRemoteRecoveryCredentials(ctx, attemptRecord)
	var recovered []*ExecutorInstance
	var outcomes map[string]RecoveryCandidateOutcome
	if detailed, ok := backend.(DetailedRecoveryBackend); ok {
		recovered, outcomes, err = detailed.RecoverInstancesDetailed(ctx, []*models.ExecutorRunning{record})
	} else {
		recovered, err = backend.RecoverInstances(ctx, []*models.ExecutorRunning{record})
	}
	if err != nil {
		m.discardRemoteRecoveryInstances(recovered)
		return nil, "", err
	}
	ri := exactRecoveredRemoteInstance(recovered, entry.record)
	for _, candidate := range recovered {
		if candidate != ri {
			m.discardRemoteRecoveryInstance(candidate)
		}
	}
	return ri, outcomes[entry.record.SessionID], nil
}

func (m *Manager) stopAbsentRemoteOwner(
	ctx context.Context,
	backend ExecutorBackend,
	entry *remoteRecoveryRetry,
	reason string,
	force bool,
	outcome RecoveryCandidateOutcome,
	stopWatch *stopWaitWatch,
) (bool, error) {
	if !remoteRecoveryOutcomeProvesAbsence(entry.record.Runtime, outcome) {
		return false, fmt.Errorf("remote stop could not prove the persisted agent instance is absent: %s", outcome)
	}
	if err := m.validatePendingRemoteStopOwner(ctx, entry); err != nil {
		return false, err
	}
	if !remoteRecoveryOutcomeProvesStopped(entry.record.Runtime, outcome) {
		return false, errors.New("runtime did not prove the exact agent process or resource is absent")
	}
	if force || shouldRunExecutorCleanup(reason) {
		instance := persistedRemoteStopInstance(ctx, m, entry.record, reason)
		instance.AgentStopFailed = true
		instance.EnvironmentAtRest = outcome == RecoveryOutcomeAgentStopped
		stopWatch.advance(stopWaitRuntime)
		if err := m.stopWorkspaceRuntime(ctx, backend, instance, force); err != nil {
			return false, fmt.Errorf("clean up exact absent remote agent resource: %w", err)
		}
	}
	entry.stopRuntimeCompleted = true
	return m.settlePendingRemoteStop(ctx, entry, reason, force, stopWatch)
}

func (m *Manager) stopAttachedRemoteOwner(
	ctx context.Context,
	backend ExecutorBackend,
	entry *remoteRecoveryRetry,
	ri *ExecutorInstance,
	reason string,
	force bool,
	stopWatch *stopWaitWatch,
) (bool, error) {
	if ri.RuntimeName != entry.record.Runtime || ri.SessionID != entry.record.SessionID ||
		ri.InstanceID != entry.record.AgentExecutionID || ri.TaskID != entry.record.TaskID || ri.Client == nil {
		m.discardRemoteRecoveryInstance(ri)
		return false, errors.New("runtime returned a different or unauthenticated remote execution")
	}
	if err := captureAuthenticatedRemoteAssociation(ctx, ri); err != nil {
		m.discardRemoteRecoveryInstance(ri)
		return false, fmt.Errorf("prove authenticated remote owner before stop: %w", err)
	}
	if err := validateRemoteStopAssociation(entry, ri); err != nil {
		m.discardRemoteRecoveryInstance(ri)
		return false, err
	}
	if err := m.validatePendingRemoteStopOwner(ctx, entry); err != nil {
		m.discardRemoteRecoveryInstance(ri)
		return false, err
	}
	ri.StopReason = reason
	stopWatch.advance(stopWaitAgentctl)
	stopErr := ri.Client.Stop(ctx)
	if stopErr != nil {
		if !shouldRunExecutorCleanup(reason) && !remoteRuntimeForceStopsAgent(entry.record.Runtime, force) {
			m.discardRemoteRecoveryInstance(ri)
			return false, fmt.Errorf("stop authenticated remote agent process: %w", stopErr)
		}
		ri.AgentStopFailed = true
	}
	ri.Client.Close()
	ri.Client = nil
	if ri.RuntimeName == agentruntime.RuntimeKubernetes {
		metadata, metadataErr := m.currentKubernetesConnectionMetadata(ctx, ri.Metadata)
		if metadataErr != nil {
			m.discardRemoteRecoveryInstance(ri)
			return false, fmt.Errorf("resolve current Kubernetes cleanup connection: %w", metadataErr)
		}
		ri.Metadata = metadata
	}
	stopWatch.advance(stopWaitRuntime)
	if err := m.stopWorkspaceRuntime(ctx, backend, ri, force); err != nil {
		m.discardRemoteRecoveryInstance(ri)
		return false, fmt.Errorf("stop exact remote runtime execution %q: %w", entry.record.AgentExecutionID, err)
	}
	// StopInstance owns runtime-specific session disposal. The authenticated
	// client was already closed after agentctl accepted the exact stop.
	ri.DiscardRecovery = nil
	entry.stopRuntimeCompleted = true
	return m.settlePendingRemoteStop(ctx, entry, reason, force, stopWatch)
}

// Stop needs an authenticated process identity. Journal availability controls
// adoption and replay but cannot prevent termination of that process.
func validateRemoteStopAssociation(entry *remoteRecoveryRetry, instance *ExecutorInstance) error {
	association := instance.agentSessionAssociation
	record := entry.record
	incarnation := getMetadataString(record.Metadata, MetadataKeyDeliveryIncarnationID)
	generation := getMetadataString(record.Metadata, MetadataKeyDeliveryHarnessGeneration)
	if snapshot := entry.snapshot; snapshot != nil && snapshot.RecoverySourcePresent {
		incarnation = snapshot.RecoveryIncarnationID
		generation = strconv.FormatInt(snapshot.RecoveryHarnessGeneration, 10)
	}
	if association == nil || association.SessionID != record.SessionID ||
		(incarnation != "" && incarnation != association.IncarnationID) ||
		(generation != "" && generation != strconv.FormatUint(association.HarnessGeneration, 10)) {
		return fmt.Errorf("%w: authenticated stop does not match the recorded harness", ErrDurableAdoptionIdentityMismatch)
	}
	return nil
}

func (m *Manager) stopPersistedPendingRemoteOwner(
	ctx context.Context,
	entry *remoteRecoveryRetry,
	reason string,
	force bool,
	stopWatch *stopWaitWatch,
) (bool, error) {
	var handled bool
	var err error
	switch entry.record.Runtime {
	case agentruntime.RuntimeSSH:
		handled, err = m.stopPersistedRemoteOwnerForRuntime(
			ctx, entry, reason, force, stopWatch, m.stopPersistedSSHExecution, m.stopPersistedSSHRecord,
		)
	case agentruntime.RuntimeKubernetes:
		handled, err = m.stopPersistedRemoteOwnerForRuntime(
			ctx, entry, reason, force, stopWatch, m.stopPersistedKubernetesExecution, m.stopPersistedKubernetesRecord,
		)
	default:
		return false, nil
	}
	if err != nil || !handled {
		return handled, err
	}
	entry.stopRuntimeCompleted = true
	stopWatch.advance(stopWaitPersistence)
	m.deleteExecutorRunning(ctx, entry.record.SessionID, entry.record.AgentExecutionID)
	return true, nil
}

func (m *Manager) stopPersistedRemoteOwnerForRuntime(
	ctx context.Context,
	entry *remoteRecoveryRetry,
	reason string,
	force bool,
	stopWatch *stopWaitWatch,
	stopExecution func(context.Context, string, string, bool, *stopWaitWatch) (bool, error),
	stopRecord func(context.Context, *models.ExecutorRunning, string, bool, *stopWaitWatch) (bool, error),
) (bool, error) {
	// An SSH cleanup can change the owning session's state (archive marks it
	// cancelled) after the recovery snapshot was pinned. Only that exact
	// terminal delta, under the running cleanup claim and an otherwise
	// unchanged snapshot, may use the persisted exact owner. Check it before
	// the generic owner validation: that validator removes the pending entry
	// on a snapshot fence, and a failed teardown must stay retryable.
	if entry.record.Runtime == agentruntime.RuntimeSSH && stopReasonIssuesExternalCleanup(reason) {
		current, snapshotErr := m.remoteRecoverySnapshot(ctx, entry.record.SessionID)
		if snapshotErr == nil && archiveStopSnapshotDeltaOnly(entry.snapshot, current) {
			if persisted, loadErr := m.loadPersistedRemoteStopOwner(ctx, entry); loadErr == nil {
				return stopRecord(ctx, persisted, reason, force, stopWatch)
			}
		}
	}
	err := m.validatePendingRemoteStopOwner(ctx, entry)
	if err == nil {
		return stopExecution(ctx, entry.record.AgentExecutionID, reason, force, stopWatch)
	}
	if reason != StopReasonTaskDeleted || !errors.Is(err, models.ErrTaskSessionNotFound) {
		return false, err
	}
	persisted, loadErr := m.loadPersistedRemoteStopOwner(ctx, entry)
	if loadErr != nil {
		return true, loadErr
	}
	return stopRecord(ctx, persisted, reason, force, stopWatch)
}

// stopReasonIssuesExternalCleanup reports whether a stop reason is an explicit
// teardown.
func stopReasonIssuesExternalCleanup(reason string) bool {
	return shouldRunExecutorCleanup(reason)
}

// archiveStopSnapshotDeltaOnly reports whether the only difference between the
// pinned recovery snapshot and the current snapshot is the authorized archive
// transition: the same owner, workspace, environment, route, and delivery,
// with the session cancelled under a running task cleanup claim. Every other
// ownership fact must remain identical.
func archiveStopSnapshotDeltaOnly(initial, current *RemoteRecoverySnapshot) bool {
	if !sameArchiveStopOwner(initial, current) {
		return false
	}
	return current.TaskArchived && current.TaskResourceCleanupRunning &&
		current.SessionState == models.TaskSessionStateCancelled
}

// sameArchiveStopOwner compares every ownership fact outside the authorized
// archive transition. A nil snapshot, a successor execution, or any workspace,
// environment, route, or delivery change fails it.
func sameArchiveStopOwner(initial, current *RemoteRecoverySnapshot) bool {
	return initial != nil && current != nil &&
		initial.TaskID == current.TaskID && initial.SessionID == current.SessionID &&
		initial.AgentExecutionID == current.AgentExecutionID && initial.Runtime == current.Runtime &&
		sameRemoteRecoveryWorkspace(initial, current) &&
		sameRemoteRecoveryEnvironment(initial, current) &&
		sameRemoteRecoveryRoute(initial, current) &&
		sameRemoteRecoveryDelivery(initial, current)
}

func (m *Manager) loadPersistedRemoteStopOwner(
	ctx context.Context,
	entry *remoteRecoveryRetry,
) (*models.ExecutorRunning, error) {
	store, ok := m.runningWriter.(persistedSSHCleanupStore)
	if !ok {
		return nil, errors.New("persisted remote runtime inventory is unavailable")
	}
	rows, err := store.ListExecutorsRunning(ctx)
	if err != nil {
		return nil, fmt.Errorf("load persisted remote runtime inventory: %w", err)
	}
	var found *models.ExecutorRunning
	for _, row := range rows {
		if row == nil || row.AgentExecutionID != entry.record.AgentExecutionID {
			continue
		}
		if found != nil {
			return nil, fmt.Errorf("multiple persisted runtime rows match execution %q", entry.record.AgentExecutionID)
		}
		found = row
	}
	if !samePersistedRemoteStopOwnerForRuntime(entry.record, found) {
		return nil, fmt.Errorf("persisted remote runtime owner changed before task-deletion stop: %w", errRemoteRecoveryFenced)
	}
	return cloneRemoteRecoveryRecord(found), nil
}

func samePersistedRemoteStopOwnerForRuntime(expected, current *models.ExecutorRunning) bool {
	if expected != nil && expected.Runtime == agentruntime.RuntimeSSH {
		return samePersistedSSHStopOwner(expected, current)
	}
	return samePersistedRemoteStopOwner(expected, current)
}

func samePersistedRemoteStopOwner(expected, current *models.ExecutorRunning) bool {
	return expected != nil && current != nil &&
		expected.AgentExecutionID == current.AgentExecutionID &&
		expected.TaskID == current.TaskID &&
		expected.SessionID == current.SessionID &&
		expected.ExecutorID == current.ExecutorID &&
		expected.Runtime == current.Runtime &&
		reflect.DeepEqual(expected.Metadata, current.Metadata)
}

// sshStopOwnerMetadataKeys are the metadata values that identify the SSH
// controller a stop is authorized to tear down. Volatile runtime metadata
// (idle activity, prepare results, rewritten status markers) is deliberately
// excluded: the runtime may rewrite it between two reads of the same owner,
// and treating that as a successor would strand a live controller forever.
var sshStopOwnerMetadataKeys = []string{
	MetadataKeySSHAgentctlInstanceID,
	MetadataKeySSHRemoteAgentctlPID,
	MetadataKeySSHRemoteSessionDir,
	MetadataKeySSHRemoteTaskDir,
	MetadataKeySSHHost,
	MetadataKeySSHPort,
	MetadataKeySSHUser,
	MetadataKeySSHHostFingerprint,
	MetadataKeySSHConnectionID,
	MetadataKeySSHRouteStamp,
	MetadataKeySSHIdentityGeneration,
	MetadataKeySSHBastionIdentityGeneration,
	MetadataKeySSHHostAlias,
	MetadataKeySSHIdentitySource,
	MetadataKeySSHIdentityFile,
	MetadataKeySSHIdentityAgent,
	MetadataKeySSHProxyJump,
	MetadataKeySSHLaunchReceipt,
}

// samePersistedSSHStopOwner compares the identity that authorizes an SSH
// runtime stop. A successor execution, replaced controller, changed launch
// receipt, changed target, or changed session path all fail it.
func samePersistedSSHStopOwner(expected, current *models.ExecutorRunning) bool {
	if expected == nil || current == nil ||
		expected.AgentExecutionID != current.AgentExecutionID ||
		expected.TaskID != current.TaskID ||
		expected.SessionID != current.SessionID ||
		expected.ExecutorID != current.ExecutorID ||
		expected.Runtime != current.Runtime || current.Runtime != agentruntime.RuntimeSSH {
		return false
	}
	for _, key := range sshStopOwnerMetadataKeys {
		if !reflect.DeepEqual(expected.Metadata[key], current.Metadata[key]) {
			return false
		}
	}
	return true
}

func (m *Manager) settlePendingRemoteStop(
	ctx context.Context,
	entry *remoteRecoveryRetry,
	reason string,
	force bool,
	stopWatch *stopWaitWatch,
) (bool, error) {
	if entry.record.Runtime == agentruntime.RuntimeKubernetes && (force || shouldRunExecutorCleanup(reason)) {
		stopWatch.advance(stopWaitRuntimeCleanup)
		metadata, err := m.currentKubernetesConnectionMetadata(ctx, entry.record.Metadata)
		if err != nil {
			return false, fmt.Errorf("resolve current Kubernetes cleanup connection: %w", err)
		}
		cleanupCtx, cancel := kubernetesDurableContext(ctx)
		cleanupRecord := *entry.record
		cleanupRecord.Metadata = metadata
		cleanupErr := m.deleteKubernetesRuntimeSecrets(cleanupCtx, &cleanupRecord)
		cancel()
		if cleanupErr != nil {
			return false, fmt.Errorf("delete Kubernetes runtime secrets: %w", cleanupErr)
		}
	}
	stopWatch.advance(stopWaitPersistence)
	m.deleteExecutorRunning(ctx, entry.record.SessionID, entry.record.AgentExecutionID)
	return true, nil
}

func (m *Manager) validatePendingRemoteStopOwner(ctx context.Context, entry *remoteRecoveryRetry) error {
	current, err := m.remoteRecoverySnapshot(ctx, entry.record.SessionID)
	if err != nil {
		return fmt.Errorf("read remote owner before explicit stop: %w", err)
	}
	if entry.snapshot == nil {
		if !remoteRecoverySnapshotMatchesRecord(current, entry.record) {
			return errRemoteRecoveryFenced
		}
		if !m.pinRemoteRecoverySnapshot(entry, current) {
			return errRemoteRecoveryFenced
		}
	}
	if !sameRemoteRecoveryOwner(entry.snapshot, current, entry.record) {
		m.removeRemoteRecovery(entry, true)
		return errRemoteRecoveryFenced
	}
	return nil
}

func remoteRecoveryNoMatchProvesStopped(runtime agentruntime.Runtime) bool {
	switch runtime {
	case agentruntime.RuntimeRemoteDocker, agentruntime.RuntimeSprites:
		return true
	default:
		return false
	}
}

func remoteRuntimeForceStopsAgent(runtime agentruntime.Runtime, force bool) bool {
	if !force {
		return false
	}
	switch runtime {
	case agentruntime.RuntimeSSH, agentruntime.RuntimeRemoteDocker, agentruntime.RuntimeKubernetes:
		return true
	default:
		return false
	}
}

func persistedRemoteStopInstance(
	ctx context.Context,
	manager *Manager,
	record *models.ExecutorRunning,
	reason string,
) *ExecutorInstance {
	instance := &ExecutorInstance{
		InstanceID:     record.AgentExecutionID,
		TaskID:         record.TaskID,
		SessionID:      record.SessionID,
		RuntimeName:    record.Runtime,
		ContainerID:    record.ContainerID,
		WorkspacePath:  record.WorktreePath,
		Metadata:       record.Metadata,
		StopReason:     reason,
		AuthToken:      manager.revealRuntimeSecret(ctx, record, MetadataKeyAuthTokenSecret),
		BootstrapNonce: manager.revealRuntimeSecret(ctx, record, MetadataKeyBootstrapNonceSecret),
	}
	return instance
}
