package lifecycle

import (
	"context"
	"errors"
	"fmt"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

func (m *Manager) settleRemoteRecoveryAbsence(
	ctx context.Context,
	entry *remoteRecoveryRetry,
	attemptRecord *models.ExecutorRunning,
	rowPresent bool,
	outcome RecoveryCandidateOutcome,
) (bool, error) {
	if !remoteRecoveryAbsenceEligible(entry, outcome) {
		return false, nil
	}
	if remoteRecoveryAbsenceNeedsStoppedAgentProof(entry.snapshot, outcome) {
		return false, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := validateRemoteRecoveryAbsenceAttempt(entry, attemptRecord); err != nil {
		return false, err
	}
	writer, absentWriter, err := remoteRecoveryAbsencePersistence(m.runningWriter)
	if err != nil {
		return false, err
	}
	if !m.remoteRecoveryAbsenceDispositionAllowed(ctx, entry) {
		return false, nil
	}
	ownerLocks := remoteRecoveryOwnerLockIDs(entry.snapshot)
	validateOwner := func(ownerCtx context.Context) error {
		if !m.remoteRecoveryAbsenceDispositionAllowed(ownerCtx, entry) {
			return errRemoteRecoveryFenced
		}
		return m.validateRemoteRecoveryAbsenceCurrentOwner(ownerCtx, entry, attemptRecord, rowPresent)
	}
	if rowPresent {
		if err := writer.RepairExecutorRunningDeadIfOwnerCurrent(
			ctx, entry.record.SessionID, attemptRecord.AgentExecutionID, attemptRecord.UpdatedAt,
			ownerLocks, validateOwner,
		); err != nil {
			return false, fmt.Errorf("repair confirmed absent remote executor row: %w", err)
		}
	} else if err := absentWriter.ConfirmExecutorRunningAbsentIfOwnerCurrent(
		ctx, entry.record.SessionID, ownerLocks, validateOwner,
	); err != nil {
		return false, fmt.Errorf("confirm absent remote executor row: %w", err)
	}

	if !m.remoteRecoveryAbsenceDispositionAllowed(ctx, entry) {
		return false, nil
	}
	if m.absentRemoteOwnerHandler != nil {
		if err := m.absentRemoteOwnerHandler(ctx, entry.record); err != nil {
			return false, fmt.Errorf("settle session after confirmed remote absence: %w", err)
		}
	}
	m.recordRemoteResourceAbsence(ctx, entry, outcome)
	return m.completeStoppedRemoteRecovery(entry, ctx), nil
}

type sessionMetadataKeyWriter interface {
	SetSessionMetadataKey(ctx context.Context, sessionID, key string, value interface{}) error
}

// recordRemoteResourceAbsence preserves the exact execution whose remote
// resource absence recovery confirmed. Projection layers can then distinguish
// confirmed loss from an offline status or a transport timeout.
func (m *Manager) recordRemoteResourceAbsence(
	ctx context.Context,
	entry *remoteRecoveryRetry,
	outcome RecoveryCandidateOutcome,
) {
	if m == nil || entry == nil || entry.record == nil || entry.record.SessionID == "" ||
		entry.record.AgentExecutionID == "" || ctx == nil {
		return
	}
	writer, ok := m.runningWriter.(sessionMetadataKeyWriter)
	if !ok {
		writer, ok = m.sessionSettingsSnapshotWriter.(sessionMetadataKeyWriter)
	}
	if !ok {
		return
	}
	marker := map[string]interface{}{
		"execution_id": entry.record.AgentExecutionID,
		"runtime":      string(entry.record.Runtime),
		"outcome":      string(outcome),
	}
	if err := writer.SetSessionMetadataKey(ctx, entry.record.SessionID,
		models.SessionMetaKeyRemoteResourceAbsent, marker); err != nil {
		m.logger.Warn("failed to record confirmed remote resource absence",
			zap.String("session_id", entry.record.SessionID),
			zap.String("execution_id", entry.record.AgentExecutionID),
			zap.Error(err))
	}
}

func remoteRecoveryAbsenceNeedsStoppedAgentProof(snapshot *RemoteRecoverySnapshot, outcome RecoveryCandidateOutcome) bool {
	if !remoteRecoveryNeedsStoppedAgentProof(snapshot) {
		return false
	}
	if snapshot.Runtime == string(agentruntime.RuntimePluginRemote) && outcome == RecoveryOutcomeAgentStopped {
		return false
	}
	return snapshot.Runtime != string(agentruntime.RuntimeRemoteDocker) || outcome != RecoveryOutcomeRecordedResourceAbsent
}

func remoteRecoveryAbsenceEligible(entry *remoteRecoveryRetry, outcome RecoveryCandidateOutcome) bool {
	if entry == nil || entry.record == nil || !remoteRecoveryOutcomeProvesAbsence(entry.record.Runtime, outcome) ||
		!remoteRecoveryOutcomeProvesStopped(entry.record.Runtime, outcome) || remoteRecoveryOwnerUnsupported(entry.record) {
		return false
	}
	if entry.record.Runtime == agentruntime.RuntimeKubernetes && outcome == RecoveryOutcomeAgentStopped {
		return entry.snapshot != nil && entry.snapshot.SessionState == models.TaskSessionStateWaitingForInput &&
			(!entry.snapshot.RecoverySourcePresent || entry.snapshot.RecoveryPhase == models.AgentDeliveryRecoverySettled)
	}
	if entry.record.Runtime == agentruntime.RuntimePluginRemote && outcome == RecoveryOutcomeAgentStopped {
		if entry.snapshot == nil || entry.snapshot.RecoverySourcePresent ||
			entry.snapshot.SessionState == models.TaskSessionStateRunning ||
			entry.snapshot.SessionState == models.TaskSessionStateStarting {
			return false
		}
	}
	if entry.record.Runtime == agentruntime.RuntimeRemoteDocker && outcome == RecoveryOutcomeRecordedResourceAbsent {
		_, containerID, ok := remoteDockerRecoveryRequest(entry.record)
		return ok && containerID != ""
	}
	return true
}

func remoteRecoveryOutcomeProvesAbsence(runtime agentruntime.Runtime, outcome RecoveryCandidateOutcome) bool {
	if outcome == RecoveryOutcomeNoMatchingInstance {
		return true
	}
	if outcome == RecoveryOutcomeAgentStopped {
		return runtime == agentruntime.RuntimePluginRemote || runtime == agentruntime.RuntimeKubernetes
	}
	return outcome == RecoveryOutcomeRecordedResourceAbsent &&
		(runtime == agentruntime.RuntimeRemoteDocker || runtime == agentruntime.RuntimeSSH)
}

// remoteRecoveryOutcomeProvesStopped reports whether outcome proves that no
// agent process for runtime can still be running: either the runtime's
// no-match result already proves it, the SSH launch receipt proved the
// controller and its session children gone, or the provider confirmed that
// the specific agent stopped while its workspace remains.
func remoteRecoveryOutcomeProvesStopped(runtime agentruntime.Runtime, outcome RecoveryCandidateOutcome) bool {
	if remoteRecoveryNoMatchProvesStopped(runtime) {
		return true
	}
	if runtime == agentruntime.RuntimeSSH && outcome == RecoveryOutcomeRecordedResourceAbsent {
		return true
	}
	return outcome == RecoveryOutcomeAgentStopped && remoteRecoveryOutcomeProvesAbsence(runtime, outcome)
}

func validateRemoteRecoveryAbsenceAttempt(entry *remoteRecoveryRetry, attemptRecord *models.ExecutorRunning) error {
	if !sameRemoteRecoveryRecordOwner(entry.record, attemptRecord) || attemptRecord.UpdatedAt.IsZero() {
		return errors.New("remote recovery attempt did not retain its observed runtime row")
	}
	// A deferred probe reads a refreshed row. Its absence evidence must
	// describe the launch that acquired the guard, even if the execution ID
	// and numeric PID were reused.
	if entry.record.Runtime == agentruntime.RuntimeSSH {
		original, originalOK := sshLaunchReceiptForRecord(entry.record)
		observed, observedOK := sshLaunchReceiptForRecord(attemptRecord)
		if !originalOK || !observedOK || original == nil || observed == nil || *observed != *original {
			return errors.New("remote recovery SSH launch receipt changed or is missing")
		}
	}
	return nil
}

func remoteRecoveryAbsencePersistence(writer ExecutorRunningWriter) (executorRunningOwnerCASWriter, executorRunningOwnerAbsentWriter, error) {
	casWriter, hasWriter := writer.(executorRunningOwnerCASWriter)
	absentWriter, hasAbsentWriter := writer.(executorRunningOwnerAbsentWriter)
	if !hasWriter || !hasAbsentWriter {
		return nil, nil, errors.New("remote recovery absence repair requires owner-locked runtime row compare-and-set support")
	}
	return casWriter, absentWriter, nil
}

func (m *Manager) validateRemoteRecoveryAbsenceCurrentOwner(
	ctx context.Context,
	entry *remoteRecoveryRetry,
	attemptRecord *models.ExecutorRunning,
	rowPresent bool,
) error {
	var owner *RemoteRecoverySnapshot
	var err error
	if rowPresent {
		owner, err = m.remoteRecoverySnapshot(ctx, entry.record.SessionID)
	} else {
		provider, ok := m.workspaceInfoProvider.(RemoteRecoveryAbsenceSnapshotProvider)
		if !ok || provider == nil {
			return errors.New("remote recovery absence owner snapshot provider is unavailable")
		}
		owner, err = provider.GetRemoteRecoveryAbsenceSnapshot(ctx, attemptRecord)
	}
	if err != nil {
		return fmt.Errorf("re-read remote recovery owner before absence repair: %w", err)
	}
	if !sameRemoteRecoveryOwner(entry.snapshot, owner, entry.record) {
		return errRemoteRecoveryFenced
	}
	if err := validateRemoteRecoverySnapshot(owner, entry.record); err != nil || remoteRecoverySnapshotFences(owner) {
		if err != nil {
			return fmt.Errorf("remote recovery owner is no longer eligible for absence repair: %w", err)
		}
		return errors.New("remote recovery owner is fenced from absence repair")
	}
	return nil
}

func remoteRecoveryOwnerLockIDs(snapshot *RemoteRecoverySnapshot) models.RemoteRecoveryOwnerLockIDs {
	if snapshot == nil {
		return models.RemoteRecoveryOwnerLockIDs{}
	}
	return models.RemoteRecoveryOwnerLockIDs{
		TaskID: snapshot.TaskID, SessionID: snapshot.SessionID, WorkspaceID: snapshot.TaskWorkspaceID,
		EnvironmentID: snapshot.TaskEnvironmentID, EnvironmentOwnerTaskID: snapshot.EnvironmentOwnerTaskID,
	}
}

func (m *Manager) completeStoppedRemoteRecovery(entry *remoteRecoveryRetry, ctx context.Context) bool {
	if entry == nil || entry.record == nil {
		return false
	}
	m.remoteRecoveryMu.Lock()
	if !m.completeRemoteRecoveryDispositionLocked(entry, ctx) {
		m.remoteRecoveryMu.Unlock()
		return false
	}
	delete(m.remoteRecoveryPending, entry.record.SessionID)
	m.recoveryGuard.Release(entry.record.SessionID)
	m.remoteRecoveryMu.Unlock()
	m.clearRemoteRecoveryProgress(entry.record.SessionID, entry.record.AgentExecutionID)
	return true
}

func (m *Manager) completeRemoteRecoveryDispositionLocked(entry *remoteRecoveryRetry, ctx context.Context) bool {
	if entry == nil || entry.record == nil || m.remoteRecoveryPending[entry.record.SessionID] != entry ||
		!entry.inProgress || entry.stopRequested || m.shuttingDown.Load() || ctx == nil || ctx.Err() != nil ||
		m.remoteRecoverySessionTracked(entry) {
		return false
	}
	select {
	case <-m.stopCh:
		return false
	default:
	}
	return true
}

func (m *Manager) remoteRecoveryAbsenceAttemptCurrent(entry *remoteRecoveryRetry) bool {
	if entry == nil || entry.record == nil {
		return false
	}
	m.remoteRecoveryMu.Lock()
	defer m.remoteRecoveryMu.Unlock()
	if m.remoteRecoveryPending[entry.record.SessionID] != entry || !entry.inProgress || entry.stopRequested || m.shuttingDown.Load() {
		return false
	}
	select {
	case <-m.stopCh:
		return false
	default:
		return true
	}
}

func (m *Manager) remoteRecoveryAbsenceDispositionAllowed(ctx context.Context, entry *remoteRecoveryRetry) bool {
	return ctx.Err() == nil && m.remoteRecoveryAbsenceAttemptCurrent(entry) && !m.remoteRecoverySessionTracked(entry)
}

func (m *Manager) remoteRecoverySessionTracked(entry *remoteRecoveryRetry) bool {
	if entry == nil || entry.record == nil {
		return false
	}
	_, tracked := m.executionStore.GetBySessionID(entry.record.SessionID)
	return tracked
}
