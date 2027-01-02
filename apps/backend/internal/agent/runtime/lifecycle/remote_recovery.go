package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/agentctl/tracing"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.uber.org/zap"
)

const (
	remoteRecoveryAttemptTimeout = 15 * time.Second
	remoteRecoveryReplayTimeout  = 2 * time.Minute
	remoteRecoveryBatchSize      = 4

	remoteRecoveryStageOwnerCheck          = "owner_check"
	remoteRecoveryStageRuntimeAdmission    = "runtime_admission"
	remoteRecoveryStageProviderUnavailable = "provider_unavailable"
	remoteRecoveryStageAttach              = "attach"
	remoteRecoveryStageProofOrRegistration = "proof_or_registration"
	remoteRecoveryStagePendingStop         = "pending_stop"

	// remoteRecoveryMaxFailures is the counted-failure threshold at which
	// remote recovery logs a single repeated-failure warning while keeping the
	// owner guard and pending stop handle intact.
	remoteRecoveryMaxFailures = 5
)

var errRemoteRecoveryFenced = errors.New("remote recovery candidate was fenced")

type remoteRecoveryRetry struct {
	record               *models.ExecutorRunning
	snapshot             *RemoteRecoverySnapshot
	inProgress           bool
	attemptDone          chan struct{}
	stopRequested        bool
	stopReason           string
	stopForce            bool
	stopRuntimeCompleted bool
	// failedStage names the latest failed attempt for this exact pending
	// owner. It is cleared with the entry and survives repeated retries.
	failedStage string
	// failures counts failed attempts that reached the owner's runtime.
	failures int
}

func isRemoteRecoveryRuntime(runtime agentruntime.Runtime) bool {
	switch runtime {
	case agentruntime.RuntimeSprites, agentruntime.RuntimeSSH, agentruntime.RuntimeRemoteDocker,
		agentruntime.RuntimeKubernetes, agentruntime.RuntimePluginRemote:
		return true
	default:
		return false
	}
}

func isRemoteRecoveryBackendShutdown(runtime executor.Name) bool {
	return isRemoteRecoveryRuntime(runtime)
}

func cloneRemoteRecoveryRecord(record *models.ExecutorRunning) *models.ExecutorRunning {
	if record == nil {
		return nil
	}
	copyRecord := *record
	if record.Metadata != nil {
		copyRecord.Metadata = make(map[string]interface{}, len(record.Metadata))
		for key, value := range record.Metadata {
			copyRecord.Metadata[key] = value
		}
	}
	if record.LastSeenAt != nil {
		lastSeen := *record.LastSeenAt
		copyRecord.LastSeenAt = &lastSeen
	}
	return &copyRecord
}

func (m *Manager) remoteRecoverySnapshot(ctx context.Context, sessionID string) (*RemoteRecoverySnapshot, error) {
	provider, ok := m.workspaceInfoProvider.(RemoteRecoverySnapshotProvider)
	if !ok || provider == nil {
		return nil, errors.New("read-only remote recovery snapshot provider is unavailable")
	}
	return provider.GetRemoteRecoverySnapshot(ctx, sessionID)
}

func remoteRecoveryOwnerUnsupported(record *models.ExecutorRunning) bool {
	if record == nil || record.Metadata == nil {
		return false
	}
	_, isRunOwned := record.Metadata[runExecutionOwnerMetadataKey]
	return isRunOwned
}

func (m *Manager) pendingRemoteRecoveryForSession(sessionID string) *remoteRecoveryRetry {
	if sessionID == "" {
		return nil
	}
	m.remoteRecoveryMu.Lock()
	defer m.remoteRecoveryMu.Unlock()
	return m.remoteRecoveryPending[sessionID]
}

// SessionRecoveryGuardReason maps the latest failed stage of the current
// pending owner to the retryable refusal reason. It returns an empty string
// before any attempt has failed.
func (m *Manager) SessionRecoveryGuardReason(sessionID string) string {
	if sessionID == "" {
		return ""
	}
	m.remoteRecoveryMu.Lock()
	defer m.remoteRecoveryMu.Unlock()
	entry := m.remoteRecoveryPending[sessionID]
	if entry == nil || entry.record == nil || entry.record.Runtime != agentruntime.RuntimePluginRemote ||
		entry.failedStage == "" {
		return ""
	}
	if entry.failedStage == remoteRecoveryStageProviderUnavailable {
		return agentruntime.RecoveryReasonExecutorPluginUnavailable
	}
	return agentruntime.RecoveryReasonRemoteRecoveryFailed
}

// recordRemoteRecoveryFailure records a failed attempt for the exact pending
// entry. A plugin entry keeps its latest failed stage; every counted stage moves
// the entry toward remoteRecoveryMaxFailures.
func (m *Manager) recordRemoteRecoveryFailure(entry *remoteRecoveryRetry, stage string, err error) {
	if entry == nil || entry.record == nil || stage == "" {
		return
	}
	if entry.record.Runtime == agentruntime.RuntimePluginRemote {
		m.recordRemoteRecoveryStage(entry, stage)
	}
	reason := classifyRemoteRecoveryReason(err, stage)
	if stage == remoteRecoveryStagePendingStop {
		reason = ""
	}
	if reason != "" || remoteRecoveryProgressStage(stage) != "" {
		m.recordRemoteRecoveryProgress(entry, remoteRecoveryProgressStage(stage), reason)
	}
	if remoteRecoveryStageCounts(stage) {
		m.noteRemoteRecoveryFailure(entry)
	}
}

// remoteRecoveryStageCounts reports whether a failed stage reached the owner's
// live runtime attach or proof path. Transient owner reads, unadmitted runtimes,
// unavailable plugin installations, and pending stops do not count.
func remoteRecoveryStageCounts(stage string) bool {
	switch stage {
	case remoteRecoveryStageAttach, remoteRecoveryStageProofOrRegistration:
		return true
	default:
		return false
	}
}

// recordRemoteRecoveryStage stores the latest failed stage for the exact pending
// plugin entry and warns when the stage first appears or changes. A result from
// a superseded owner never marks its successor.
func (m *Manager) recordRemoteRecoveryStage(entry *remoteRecoveryRetry, stage string) {
	m.remoteRecoveryMu.Lock()
	if m.remoteRecoveryPending[entry.record.SessionID] != entry {
		m.remoteRecoveryMu.Unlock()
		return
	}
	changed := entry.failedStage != stage
	entry.failedStage = stage
	m.remoteRecoveryMu.Unlock()
	if !changed {
		return
	}
	// The fixed stage keeps provider payloads and credentials out of the
	// default-level warning; the attempt's debug log carries the cause.
	m.logger.Warn("remote recovery attempt failed; preserving the owner guard",
		zap.String("session_id", entry.record.SessionID),
		zap.String("execution_id", entry.record.AgentExecutionID),
		zap.String("stage", stage))
}

// HasPendingRemoteRecovery reports whether the current exact remote execution
// remains behind its retryable recovery guard. A different execution for the
// same session, an unguarded entry, and an unstoppable guard are not pending
// retry candidates.
func (m *Manager) HasPendingRemoteRecovery(sessionID, executionID string) bool {
	if sessionID == "" || executionID == "" || m.recoveryGuard == nil {
		return false
	}
	m.remoteRecoveryMu.Lock()
	defer m.remoteRecoveryMu.Unlock()
	entry := m.remoteRecoveryPending[sessionID]
	if entry == nil || entry.record == nil || entry.record.SessionID != sessionID ||
		entry.record.AgentExecutionID != executionID || !isRemoteRecoveryRuntime(entry.record.Runtime) {
		return false
	}
	return errors.Is(m.recoveryGuard.CheckLaunchAllowed(sessionID), ErrSessionRecoveryGuarded)
}

func (m *Manager) remoteRecoveryForExecution(executionID string) *remoteRecoveryRetry {
	if executionID == "" {
		return nil
	}
	m.remoteRecoveryMu.Lock()
	defer m.remoteRecoveryMu.Unlock()
	for _, entry := range m.remoteRecoveryPending {
		if entry != nil && entry.record != nil && entry.record.AgentExecutionID == executionID {
			return entry
		}
	}
	return nil
}

func (m *Manager) removeRemoteRecovery(entry *remoteRecoveryRetry, releaseGuard bool) {
	if entry == nil || entry.record == nil {
		return
	}
	m.remoteRecoveryMu.Lock()
	if m.remoteRecoveryPending[entry.record.SessionID] != entry {
		m.remoteRecoveryMu.Unlock()
		return
	}
	delete(m.remoteRecoveryPending, entry.record.SessionID)
	if releaseGuard {
		m.recoveryGuard.Release(entry.record.SessionID)
	}
	m.remoteRecoveryMu.Unlock()
	m.clearRemoteRecoveryProgress(entry.record.SessionID, entry.record.AgentExecutionID)
}

// noteRemoteRecoveryFailure counts a failed attach/proof attempt for an entry
// that is still pending and emits a single warning once it reaches
// remoteRecoveryMaxFailures. The pending entry and owner guard remain intact so
// explicit Stop stays reachable, duplicate launches stay blocked, and recovery
// can still converge once the remote host or provider answers.
func (m *Manager) noteRemoteRecoveryFailure(entry *remoteRecoveryRetry) {
	if entry == nil || entry.record == nil {
		return
	}
	m.remoteRecoveryMu.Lock()
	if m.remoteRecoveryPending[entry.record.SessionID] != entry {
		m.remoteRecoveryMu.Unlock()
		return
	}
	entry.failures++
	failures := entry.failures
	warnNow := failures == remoteRecoveryMaxFailures
	m.remoteRecoveryMu.Unlock()
	if warnNow {
		m.logger.Warn("remote recovery still failing after repeated attempts; preserving owner guard",
			zap.String("session_id", entry.record.SessionID),
			zap.String("execution_id", entry.record.AgentExecutionID),
			zap.Int("attempts", failures))
	}
}

func (m *Manager) establishRemoteRecoveryCandidates(
	ctx context.Context,
	records []*models.ExecutorRunning,
) []*models.ExecutorRunning {
	eligible := make([]*models.ExecutorRunning, 0, len(records))
	for _, record := range records {
		if remoteRecoveryOwnerUnsupported(record) {
			m.logger.Debug("run-owned remote inventory remains on the run-owner recovery path",
				zap.String("session_id", record.SessionID), zap.String("execution_id", record.AgentExecutionID))
			continue
		}
		entry := m.queueRemoteRecovery(record, nil)
		if entry == nil {
			continue
		}
		attemptCtx, cancel := m.remoteAttemptContext(ctx)
		snapshot, err := m.remoteRecoverySnapshot(attemptCtx, record.SessionID)
		cancel()
		if err != nil {
			m.logger.Warn("remote recovery owner snapshot is unavailable; preserving the remote execution behind a retryable guard",
				zap.String("session_id", record.SessionID), zap.Error(err))
			continue
		}
		if !remoteRecoverySnapshotMatchesRecord(snapshot, record) || remoteRecoverySnapshotFences(snapshot) {
			m.removeRemoteRecovery(entry, true)
			continue
		}
		if !m.pinRemoteRecoverySnapshot(entry, snapshot) {
			continue
		}
		if err := validateRemoteRecoverySnapshot(snapshot, record); err != nil {
			m.logger.Warn("remote recovery owner snapshot is not eligible yet; preserving the remote execution",
				zap.String("session_id", record.SessionID), zap.Error(err))
			continue
		}
		if remoteRecoveryOwnerUnsupported(record) {
			m.logger.Warn("remote recovery for a run-owned execution is not supported by the task-session snapshot path; preserving its owner guard",
				zap.String("session_id", record.SessionID), zap.String("task_id", record.TaskID))
			continue
		}
		eligible = append(eligible, cloneRemoteRecoveryRecord(record))
	}
	return eligible
}

func (m *Manager) retryPendingRemoteRecoveries(ctx context.Context) {
	for _, entry := range m.pendingRemoteRecoveryBatch() {
		m.retryRemoteRecovery(ctx, entry)
	}
}

func (m *Manager) retryRemoteRecovery(parent context.Context, entry *remoteRecoveryRetry) (ran bool) {
	if entry == nil || entry.record == nil {
		m.finishRemoteRecoveryAttempt(entry)
		return false
	}
	if !m.beginRemoteRecovery(entry) {
		return false
	}
	ran = true
	defer m.finishRemoteRecoveryAttempt(entry)
	m.beginRemoteRecoveryPollProgress(entry)
	ctx, cancel := m.remoteAttemptContext(parent)
	defer cancel()
	if ctx.Err() != nil {
		return true
	}
	current, ready := m.currentRemoteRecoveryOwner(ctx, entry)
	if !ready {
		m.recordRemoteRecoveryFailure(entry, remoteRecoveryStageOwnerCheck, nil)
		return true
	}
	if m.retryPendingRemoteStop(ctx, entry) {
		return true
	}
	release, err := m.executionPolicy.Admit(recordedExecutorType(entry.record))
	if err != nil {
		m.recordRemoteRecoveryFailure(entry, remoteRecoveryStageRuntimeAdmission, err)
		return true
	}
	defer release()
	if ctx.Err() == nil {
		m.attachRemoteRecovery(parent, entry, current)
	}
	return true
}

func (m *Manager) currentRemoteRecoveryOwner(
	ctx context.Context,
	entry *remoteRecoveryRetry,
) (*RemoteRecoverySnapshot, bool) {
	current, err := m.remoteRecoverySnapshot(ctx, entry.record.SessionID)
	if err != nil {
		if remoteRecoveryNoMatchProvesStopped(entry.record.Runtime) && m.remoteRecoveryExecutorRowMissing(ctx, entry.record.SessionID) {
			if provider, ok := m.workspaceInfoProvider.(RemoteRecoveryAbsenceSnapshotProvider); ok && provider != nil {
				absentOwner, absenceErr := provider.GetRemoteRecoveryAbsenceSnapshot(ctx, entry.record)
				if absenceErr == nil && remoteRecoverySnapshotMatchesRecord(absentOwner, entry.record) &&
					!remoteRecoverySnapshotFences(absentOwner) && validateRemoteRecoverySnapshot(absentOwner, entry.record) == nil {
					if entry.snapshot == nil {
						if !m.pinRemoteRecoverySnapshot(entry, absentOwner) {
							return nil, false
						}
					} else if !sameRemoteRecoveryOwner(entry.snapshot, absentOwner, entry.record) {
						return nil, false
					}
					return absentOwner, true
				}
			}
		}
		m.logger.Warn("remote recovery owner snapshot retry failed", zap.String("session_id", entry.record.SessionID), zap.Error(err))
		return nil, false
	}
	if entry.snapshot == nil {
		if !remoteRecoverySnapshotMatchesRecord(current, entry.record) || remoteRecoverySnapshotFences(current) {
			m.removeRemoteRecovery(entry, true)
			return nil, false
		}
		if !m.pinRemoteRecoverySnapshot(entry, current) {
			return nil, false
		}
	}
	if !sameRemoteRecoveryOwner(entry.snapshot, current, entry.record) &&
		!m.adoptRemoteRecoveryProgress(entry, current) {
		m.removeRemoteRecovery(entry, true)
		return nil, false
	}
	return current, true
}

func (m *Manager) adoptRemoteRecoveryProgress(
	entry *remoteRecoveryRetry,
	current *RemoteRecoverySnapshot,
) bool {
	m.remoteRecoveryMu.Lock()
	defer m.remoteRecoveryMu.Unlock()
	if m.remoteRecoveryPending[entry.record.SessionID] != entry || !entry.inProgress {
		return false
	}
	// A prior attempt can commit replay before stream attachment fails.
	// The next attach must still prove the settled owner against its own descriptor.
	if !sshReplaySettledPinnedOwner(entry, current) &&
		(entry.stopRequested || !stoppedRemoteOwnerMatchesSavedInterruptionNotice(entry.snapshot, current, entry.record)) {
		return false
	}
	entry.snapshot = current
	return true
}

func (m *Manager) remoteRecoveryExecutorRowMissing(ctx context.Context, sessionID string) bool {
	reader, ok := m.runningWriter.(executorRunningReader)
	if !ok {
		return false
	}
	_, err := reader.GetExecutorRunningBySessionID(ctx, sessionID)
	return errors.Is(err, models.ErrExecutorRunningNotFound)
}

func (m *Manager) retryPendingRemoteStop(ctx context.Context, entry *remoteRecoveryRetry) bool {
	m.remoteRecoveryMu.Lock()
	stopRequested, reason, force := entry.stopRequested, entry.stopReason, entry.stopForce
	m.remoteRecoveryMu.Unlock()
	if !stopRequested {
		return false
	}
	if execution, exists := m.executionStore.GetBySessionID(entry.record.SessionID); exists && execution.ID == entry.record.AgentExecutionID {
		return true
	}
	stopWatch := newStopWaitWatch(30*time.Second, func(phase stopWaitPhase) {
		reportStopWaitDiagnostic(m.logger, entry.record.AgentExecutionID, phase)
	})
	defer stopWatch.finish()
	stopped, err := m.stopPendingRemoteRecovery(ctx, entry, reason, force, stopWatch)
	if err != nil {
		m.recordRemoteRecoveryFailure(entry, remoteRecoveryStagePendingStop, err)
		m.logger.Debug("pending remote stop remains retryable", zap.String("session_id", entry.record.SessionID), zap.Error(err))
	} else if stopped {
		m.completeRemoteRecovery(entry)
	}
	return true
}

func (m *Manager) attachRemoteRecovery(parent context.Context, entry *remoteRecoveryRetry, snapshot *RemoteRecoverySnapshot) {
	ctx, cancel := m.remoteAttemptContext(parent)
	defer cancel()
	backend, attemptRecord, rowPresent, ok := m.prepareRemoteRecoveryAttempt(ctx, entry, snapshot)
	if !ok {
		return
	}
	hydrated := m.revealRemoteRecoveryCredentials(ctx, attemptRecord)
	recovered, outcomes, err := m.recoverRemoteRecoveryInstances(
		ctx, entry, backend, hydrated,
	)
	if hydrated != nil {
		hydrated.TransientAuthToken = ""
		hydrated.TransientBootstrapNonce = ""
	}
	if err != nil {
		stage := remoteRecoveryStageAttach
		if pluginErr := pluginRemoteRecoveryFailureStage(err); pluginErr != "" {
			stage = pluginErr
		}
		m.recordRemoteRecoveryFailure(entry, stage, err)
		m.logger.Debug("remote recovery attach failed; preserving owner", zap.String("session_id", entry.record.SessionID), zap.Error(err))
		m.discardRemoteRecoveryInstances(recovered)
		return
	}
	// A retained journal can contain many pages even when the provider responds immediately.
	if len(recovered) > 0 && ctx.Err() == nil {
		replayCtx, cancelReplay := m.remoteRecoveryContext(parent, remoteRecoveryReplayTimeout)
		defer cancelReplay()
		m.processRemoteRecoveryInstances(replayCtx, entry, hydrated, rowPresent, outcomes, recovered)
		return
	}
	m.processRemoteRecoveryInstances(ctx, entry, hydrated, rowPresent, outcomes, recovered)
}

func (m *Manager) prepareRemoteRecoveryAttempt(
	ctx context.Context,
	entry *remoteRecoveryRetry,
	snapshot *RemoteRecoverySnapshot,
) (ExecutorBackend, *models.ExecutorRunning, bool, bool) {
	if err := validateRemoteRecoverySnapshot(snapshot, entry.record); err != nil {
		m.recordRemoteRecoveryFailure(entry, remoteRecoveryStageOwnerCheck, err)
		m.logger.Debug("remote recovery remains ineligible", zap.String("session_id", entry.record.SessionID), zap.Error(err))
		return nil, nil, false, false
	}
	m.advanceRemoteRecoveryProgress(entry, RemoteRecoveryStageAttaching)
	if remoteRecoveryOwnerUnsupported(entry.record) {
		m.recordRemoteRecoveryFailure(entry, remoteRecoveryStageOwnerCheck, nil)
		return nil, nil, false, false
	}
	if m.executorRegistry == nil {
		m.recordRemoteRecoveryFailure(entry, remoteRecoveryStageRuntimeAdmission, nil)
		return nil, nil, false, false
	}
	backend, err := m.executorRegistry.GetBackend(entry.record.Runtime)
	if err != nil {
		m.recordRemoteRecoveryFailure(entry, remoteRecoveryStageRuntimeAdmission, err)
		m.logger.Debug("remote recovery runtime is unavailable", zap.String("session_id", entry.record.SessionID), zap.Error(err))
		return nil, nil, false, false
	}
	attemptRecord, rowPresent, err := m.remoteRecoveryAttemptRecord(ctx, entry)
	if err != nil {
		m.recordRemoteRecoveryFailure(entry, remoteRecoveryStageOwnerCheck, err)
		m.logger.Warn("remote recovery inventory refresh failed; preserving owner",
			zap.String("session_id", entry.record.SessionID), zap.Error(err))
		return nil, nil, false, false
	}
	return backend, attemptRecord, rowPresent, true
}

func (m *Manager) recoverRemoteRecoveryInstances(
	ctx context.Context,
	entry *remoteRecoveryRetry,
	backend ExecutorBackend,
	record *models.ExecutorRunning,
) ([]*ExecutorInstance, map[string]RecoveryCandidateOutcome, error) {
	if pluginRuntime, ok := backend.(*PluginRemoteExecutor); ok {
		// The batch path logs per-record failures and returns no instance, so
		// the single-record routine is the only way to keep the cause.
		instance, err := pluginRuntime.RecoverInstanceForOwner(ctx, record)
		if errors.Is(err, errPluginExecutorAgentStopped) {
			return nil, map[string]RecoveryCandidateOutcome{record.SessionID: RecoveryOutcomeAgentStopped}, nil
		}
		if instance == nil {
			return nil, nil, err
		}
		return []*ExecutorInstance{instance}, nil, err
	}
	if detailed, ok := backend.(DetailedRecoveryBackend); ok {
		return detailed.RecoverInstancesDetailed(ctx, []*models.ExecutorRunning{record})
	}
	instances, err := backend.RecoverInstances(ctx, []*models.ExecutorRunning{record})
	return instances, nil, err
}

func (m *Manager) processRemoteRecoveryInstances(
	ctx context.Context,
	entry *remoteRecoveryRetry,
	attemptRecord *models.ExecutorRunning,
	rowPresent bool,
	outcomes map[string]RecoveryCandidateOutcome,
	recovered []*ExecutorInstance,
) {
	ri := exactRecoveredRemoteInstance(recovered, entry.record)
	for _, candidate := range recovered {
		if candidate != ri {
			m.discardRemoteRecoveryInstance(candidate)
		}
	}
	if !rowPresent && ri != nil {
		m.discardRemoteRecoveryInstance(ri)
		return
	}
	if ri == nil {
		settled, err := m.settleRemoteRecoveryAbsence(
			ctx, entry, attemptRecord, rowPresent, outcomes[entry.record.SessionID],
		)
		if err != nil {
			m.recordRemoteRecoveryFailure(entry, remoteRecoveryStageProofOrRegistration, err)
			m.logger.Debug("confirmed remote absence remains guarded until settlement succeeds",
				zap.String("session_id", entry.record.SessionID), zap.Error(err))
			return
		}
		if !settled {
			// A provider may report a non-attachable state without proving
			// absence. Keep the guard and report the attach stage so a stale
			// reason cannot outlive the attempt.
			m.recordRemoteRecoveryFailure(entry, remoteRecoveryStageAttach, nil)
			if entry.record.Runtime == agentruntime.RuntimePluginRemote {
				m.logger.Debug("plugin remote recovery returned no attachable instance; preserving owner",
					zap.String("session_id", entry.record.SessionID))
			}
		}
		return
	}
	if err := m.processRecoveredRemoteInstance(ctx, entry, ri); err != nil {
		m.recordRemoteRecoveryFailure(entry, remoteRecoveryStageProofOrRegistration, err)
		m.logger.Debug("remote recovery proof or registration failed; preserving owner",
			zap.String("session_id", entry.record.SessionID), zap.Error(err))
		m.discardRemoteRecoveryInstance(ri)
	}
}

// pluginRemoteRecoveryFailureStage classifies a single-record plugin recovery
// error. An unrelated error stays on the provider attach stage.
func pluginRemoteRecoveryFailureStage(err error) string {
	switch {
	case errors.Is(err, errPluginExecutorProviderUnavailable):
		return remoteRecoveryStageProviderUnavailable
	case errors.Is(err, errPluginExecutorRecoveryUnavailable):
		return remoteRecoveryStageRuntimeAdmission
	case errors.Is(err, errPluginExecutorProofOrRegistration):
		return remoteRecoveryStageProofOrRegistration
	default:
		return remoteRecoveryStageAttach
	}
}

func (m *Manager) prepareRecoveredRemoteExecution(
	ctx context.Context,
	record *models.ExecutorRunning,
	snapshot *RemoteRecoverySnapshot,
	ri *ExecutorInstance,
) (*AgentExecution, error) {
	return m.prepareRemoteExecution(ctx, record, snapshot, ri, false)
}

func (m *Manager) prepareStoppedRemoteExecution(
	ctx context.Context,
	record *models.ExecutorRunning,
	snapshot *RemoteRecoverySnapshot,
	ri *ExecutorInstance,
) (*AgentExecution, error) {
	return m.prepareRemoteExecution(ctx, record, snapshot, ri, true)
}

func (m *Manager) prepareRemoteExecution(
	ctx context.Context,
	record *models.ExecutorRunning,
	snapshot *RemoteRecoverySnapshot,
	ri *ExecutorInstance,
	stopped bool,
) (*AgentExecution, error) {
	if remoteRecoveryOwnerUnsupported(record) {
		return nil, errors.New("run-owned remote execution requires its owner admission path")
	}
	metadata := recoveredRemoteMetadata(record, ri)
	workspacePath := ri.WorkspacePath
	if workspacePath == "" {
		workspacePath = record.WorktreePath
	}
	originalWorkspacePath := getMetadataString(metadata, MetadataKeyOriginalWorkspacePath)
	if originalWorkspacePath == "" {
		originalWorkspacePath = workspacePath
	}
	profileID := strings.TrimSpace(record.ExecutionProfileID)
	if profileID == "" || ri.AgentProfileID != "" && ri.AgentProfileID != profileID {
		return nil, errors.New("remote recovery profile identity changed")
	}
	execution := &AgentExecution{
		ID:                    record.AgentExecutionID,
		TaskID:                record.TaskID,
		SessionID:             record.SessionID,
		WorkspaceID:           snapshot.TaskWorkspaceID,
		TaskEnvironmentID:     snapshot.TaskEnvironmentID,
		AgentProfileID:        profileID,
		IsPassthrough:         snapshot.IsPassthrough,
		ExecutorType:          getMetadataString(metadata, MetadataKeyExecutorType),
		ContainerID:           ri.ContainerID,
		ContainerIP:           ri.ContainerIP,
		WorkspacePath:         workspacePath,
		OriginalWorkspacePath: originalWorkspacePath,
		RuntimeName:           record.Runtime,
		McpProfile:            restoreMcpProfileContext(metadata),
		Status:                v1.AgentStatusRunning,
		StartedAt:             time.Now(),
		metadata:              metadata,
		agentctl:              ri.Client,
		promptDoneCh:          make(chan PromptCompletionSignal, 1),
		RunID:                 ri.Env["KANDEV_RUN_ID"],
		WorkspaceSourceRoots:  ri.WorkspaceSourceRoots,
		LLMProxy:              restoreLLMProxyIntent(metadata),
	}
	execution.setACPSessionID(ri.ProviderSessionID)
	if execution.TaskID == "" || execution.SessionID == "" || execution.ID == "" {
		return nil, errors.New("remote recovery execution identity is incomplete")
	}
	execution.restoreIdleActivity(record.Metadata)
	if snapshot.IsPassthrough && ri.remotePassthroughSnapshot != nil {
		m.adoptRemotePassthrough(execution, *ri.remotePassthroughSnapshot)
	}
	execution.setSessionInitialized(true)
	execution.setRuntimeEnvironment(ri.Env)
	execution.OfficeAgentProfileID = getMetadataString(metadata, MetadataKeyOfficeAgentProfileID)
	applyRemoteLegacySessionEvidence(execution, ri)
	m.populateLaunchTurnChangeCheckouts(ctx, execution)
	if err := m.reDeriveRecoveredAgentIdentity(ctx, execution); err != nil {
		return nil, err
	}
	if err := m.restoreRemoteExecutionDelivery(ctx, execution, snapshot, ri, stopped); err != nil {
		return nil, err
	}
	if err := m.restoreRecoveredSessionSettingsSource(ctx, execution); err != nil {
		return nil, err
	}
	return execution, nil
}

func (m *Manager) restoreRemoteExecutionDelivery(
	ctx context.Context,
	execution *AgentExecution,
	snapshot *RemoteRecoverySnapshot,
	ri *ExecutorInstance,
	stopped bool,
) error {
	if stopped {
		return m.restoreStoppedRemoteDelivery(ctx, execution, snapshot, ri)
	}
	return m.restoreRecoveredDelivery(ctx, execution, ri)
}

func recoveredRemoteMetadata(record *models.ExecutorRunning, ri *ExecutorInstance) map[string]interface{} {
	metadata := cloneRemoteRecoveryRecord(record).Metadata
	if ri.Metadata == nil {
		return metadata
	}
	metadata = make(map[string]interface{}, len(ri.Metadata))
	for key, value := range ri.Metadata {
		metadata[key] = value
	}
	return metadata
}

func applyRemoteLegacySessionEvidence(execution *AgentExecution, ri *ExecutorInstance) {
	if !ri.DeliveryLegacyEvidence || ri.agentSessionAssociation == nil {
		return
	}
	execution.DeliveryIncarnationID = ri.agentSessionAssociation.IncarnationID
	execution.DeliveryHarnessGeneration = ri.agentSessionAssociation.HarnessGeneration
	if ri.agentSessionAssociation.NativeSessionID != "" {
		execution.setACPSessionID(ri.agentSessionAssociation.NativeSessionID)
	}
}

func (m *Manager) trackRecoveredRemoteExecution(
	ctx context.Context,
	entry *remoteRecoveryRetry,
	execution *AgentExecution,
	ri *ExecutorInstance,
) error {
	if entry == nil || entry.record == nil || execution == nil || ri == nil {
		return errors.New("remote recovery tracking input is incomplete")
	}
	if err := m.validateCurrentRemoteRecoveryOwner(ctx, entry); err != nil {
		return err
	}
	execution.remoteInstanceLifecycleMu.Lock()
	locked := true
	defer func() {
		if locked {
			execution.remoteInstanceLifecycleMu.Unlock()
		}
	}()
	if err := m.registerRecoveredRemoteExecution(entry, execution); err != nil {
		return err
	}
	m.ensureWakeupHoldLoaded(execution)
	if execution.LLMProxy != nil {
		client, releaseClient := execution.AcquireAgentCtlClient()
		reconcileErr := m.reconcileLLMProxyBinding(ctx, execution, client)
		releaseClient()
		if reconcileErr != nil {
			m.removeFailedRemoteReplay(entry, execution)
			return reconcileErr
		}
	}
	endInitSpan := m.initializeTrackedRemoteExecution(execution)
	defer endInitSpan()
	availability, err := m.replayRecoveredRemoteExecution(ctx, entry, execution)
	if err != nil {
		return err
	}
	pinned, err := m.verifyReplayedSSHDelivery(ctx, entry, ri)
	if err != nil {
		m.removeFencedTrackedRemoteExecution(entry, execution)
		return err
	}
	if availability != nil {
		if m.streamManager == nil {
			m.removeFailedRemoteReplay(entry, execution)
			return errors.New("stream manager is unavailable for recovered remote availability")
		}
		if err := m.streamManager.connectAllAndRefreshMCPCatalog(ctx, execution); err != nil {
			m.removeFailedRemoteReplay(entry, execution)
			return fmt.Errorf("connect recovered remote updates stream: %w", err)
		}
	}
	if err := m.validatePinnedRemoteRecoveryDelivery(ctx, entry, pinned); err != nil {
		m.removeFencedTrackedRemoteExecution(entry, execution)
		return err
	}
	m.finishTrackedRemoteExecution(ctx, entry, execution, availability == nil)
	execution.remoteInstanceLifecycleMu.Unlock()
	locked = false
	m.publishRecoveredAvailabilityAfterTransfer(ctx, execution, availability)
	return nil
}

func (m *Manager) publishRecoveredAvailabilityAfterTransfer(
	ctx context.Context,
	execution *AgentExecution,
	payload *AgentEventPayload,
) {
	if payload == nil || m.recoveredAvailabilityPublicationStopped() {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	publishCtx, cancel := m.remoteAttemptContext(context.WithoutCancel(ctx))
	defer cancel()
	if publishCtx.Err() != nil || m.recoveredAvailabilityPublicationStopped() {
		return
	}
	m.publishRecoveredAvailabilityIfCurrent(publishCtx, execution, payload)
}

func (m *Manager) recoveredAvailabilityPublicationStopped() bool {
	return m.shuttingDown.Load() || m.stopContext != nil && m.stopContext.Err() != nil
}

func (m *Manager) validateCurrentRemoteRecoveryOwner(ctx context.Context, entry *remoteRecoveryRetry) error {
	// Read storage before taking the per-session admission lock. The pending
	// entry identity is the generation fence shared with explicit Stop.
	current, err := m.remoteRecoverySnapshot(ctx, entry.record.SessionID)
	if err != nil {
		return fmt.Errorf("re-read remote owner before tracking: %w", err)
	}
	if !sameRemoteRecoveryOwner(entry.snapshot, current, entry.record) {
		m.removeRemoteRecovery(entry, true)
		return errRemoteRecoveryFenced
	}
	return validateRemoteRecoverySnapshot(current, entry.record)
}

// Verify the replay cursor before a live update can advance it past the
// descriptor's high-water. Publication still requires a fresh owner check.
func (m *Manager) verifyReplayedSSHDelivery(ctx context.Context, entry *remoteRecoveryRetry, ri *ExecutorInstance) (*RemoteRecoverySnapshot, error) {
	if entry.record.Runtime != agentruntime.RuntimeSSH || !entry.snapshot.RecoverableDeliveryPending {
		return entry.snapshot, nil
	}
	current, err := m.remoteRecoverySnapshot(ctx, entry.record.SessionID)
	if err != nil {
		return nil, fmt.Errorf("re-read SSH owner after replay: %w", err)
	}
	if sameRemoteRecoveryPinnedOwnership(entry.snapshot, current, entry.record) {
		return current, validateRemoteRecoverySnapshot(current, entry.record)
	}
	if !sshReplaySettledPinnedOwner(entry, current) {
		m.removeRemoteRecovery(entry, true)
		return nil, errRemoteRecoveryFenced
	}
	if err := validateRemoteRecoverySnapshot(current, entry.record); err != nil {
		return nil, err
	}
	return current, m.settledRemoteOmissionAllowed(ctx, current, ri.DeliveryStatus, ri)
}

func (m *Manager) validatePinnedRemoteRecoveryDelivery(ctx context.Context, entry *remoteRecoveryRetry, pinned *RemoteRecoverySnapshot) error {
	current, err := m.remoteRecoverySnapshot(ctx, entry.record.SessionID)
	if err != nil {
		return fmt.Errorf("re-read remote owner before publishing attachment: %w", err)
	}
	if !sameRemoteRecoveryPinnedOwnership(pinned, current, entry.record) {
		if sshReplaySettledPinnedOwner(entry, current) {
			// A live settlement needs a fresh authenticated descriptor on retry.
			return errors.New("SSH delivery settled while connecting the updates stream")
		}
		m.removeRemoteRecovery(entry, true)
		return errRemoteRecoveryFenced
	}
	return validateRemoteRecoverySnapshot(current, entry.record)
}

func (m *Manager) registerRecoveredRemoteExecution(entry *remoteRecoveryRetry, execution *AgentExecution) error {
	m.remoteRecoveryMu.Lock()
	defer m.remoteRecoveryMu.Unlock()
	if m.remoteRecoveryPending[entry.record.SessionID] != entry || entry.stopRequested || m.shuttingDown.Load() {
		return errRemoteRecoveryFenced
	}
	select {
	case <-m.stopCh:
		return errRemoteRecoveryFenced
	default:
	}
	if _, exists := m.executionStore.GetBySessionID(entry.record.SessionID); exists {
		return errors.New("another execution is already tracked for the remote session")
	}
	if err := m.executionStore.Add(execution); err != nil {
		return fmt.Errorf("track recovered remote execution: %w", err)
	}
	if entry.record.Runtime == agentruntime.RuntimeSSH && m.streamManager != nil {
		// Failed replay cancels reconciliation for the previous attachment.
		m.streamManager.restoreDeliveryReconciliation(execution.ID)
	}
	// Keep the pending generation until replay and publication complete. Stop
	// can remove it while waiting on remoteInstanceLifecycleMu, which fences a
	// failed attempt from retrying after that explicit stop.
	return nil
}

func (m *Manager) initializeTrackedRemoteExecution(execution *AgentExecution) func() {
	if client, releaseClient := execution.AcquireAgentCtlClient(); client != nil {
		client.SetTraceContext(execution.SessionTraceContext())
		releaseClient()
	}
	m.setRuntimeInterest(execution.SessionID, true)
	m.markSessionRetracked(execution.SessionID)
	_, recoverySpan := tracing.TraceSessionRecovered(context.Background(), execution.TaskID, execution.SessionID, execution.ID)
	execution.SetSessionSpan(recoverySpan)
	_, initSpan := tracing.TraceSessionInit(execution.SessionTraceContext(), execution.TaskID, execution.SessionID, execution.ID)
	return func() { initSpan.End() }
}

func (m *Manager) replayRecoveredRemoteExecution(
	ctx context.Context,
	entry *remoteRecoveryRetry,
	execution *AgentExecution,
) (*AgentEventPayload, error) {
	m.advanceRemoteRecoveryProgress(entry, RemoteRecoveryStageReplaying)
	if execution.DeliveryMode != DurableDeliveryV1 {
		m.publishRecoveredExecutionRunning(ctx, execution)
		return nil, nil
	}
	if durableRecoveryHasPendingWork(execution) {
		m.publishRecoveredExecutionRunning(ctx, execution)
	}
	if err := m.streamManager.ReplayRecoveredDelivery(ctx, execution); err != nil {
		m.removeFailedRemoteReplay(entry, execution)
		return nil, fmt.Errorf("replay recovered remote delivery: %w", err)
	}
	if !durableRecoveryHasPendingWork(execution) {
		return m.prepareRecoveredAvailability(ctx, execution)
	}
	return nil, nil
}

// A failed host attachment does not end ownership of the retained remote runtime.
func (m *Manager) removeFailedRemoteReplay(entry *remoteRecoveryRetry, execution *AgentExecution) {
	if entry == nil || entry.record == nil || execution == nil {
		return
	}
	m.remoteRecoveryMu.Lock()
	if m.remoteRecoveryPending[entry.record.SessionID] != entry ||
		execution.ID != entry.record.AgentExecutionID || execution.SessionID != entry.record.SessionID ||
		execution.TaskID != entry.record.TaskID {
		m.remoteRecoveryMu.Unlock()
		return
	}
	tracked, exists := m.executionStore.Get(execution.ID)
	if !exists || tracked != execution {
		m.remoteRecoveryMu.Unlock()
		return
	}
	trackedSession, exists := m.executionStore.GetBySessionID(entry.record.SessionID)
	if !exists || trackedSession != execution {
		m.remoteRecoveryMu.Unlock()
		return
	}
	if m.streamManager != nil {
		m.streamManager.cancelDeliveryReconciliation(execution.ID)
	}
	m.releaseStartupModelNotices(execution)
	m.executionStore.Remove(execution.ID)
	m.remoteRecoveryMu.Unlock()
	m.releaseActivity(executionActivityKey(execution.ID))
	m.closeStreamCoalescer(execution)
	m.setRuntimeInterest(execution.SessionID, false)
}

// removeFencedTrackedRemoteExecution discards an execution registered by a
// stale recovery attempt even after its pending entry was already removed by
// a mismatched owner re-read. A successor execution is never removed.
func (m *Manager) removeFencedTrackedRemoteExecution(entry *remoteRecoveryRetry, execution *AgentExecution) {
	if entry == nil || entry.record == nil || execution == nil {
		return
	}
	if execution.ID != entry.record.AgentExecutionID || execution.SessionID != entry.record.SessionID ||
		execution.TaskID != entry.record.TaskID {
		return
	}
	m.remoteRecoveryMu.Lock()
	tracked, exists := m.executionStore.Get(execution.ID)
	if !exists || tracked != execution {
		m.remoteRecoveryMu.Unlock()
		return
	}
	trackedSession, exists := m.executionStore.GetBySessionID(entry.record.SessionID)
	if !exists || trackedSession != execution {
		m.remoteRecoveryMu.Unlock()
		return
	}
	if m.streamManager != nil {
		m.streamManager.cancelDeliveryReconciliation(execution.ID)
	}
	m.releaseStartupModelNotices(execution)
	m.executionStore.Remove(execution.ID)
	m.remoteRecoveryMu.Unlock()
	m.releaseActivity(executionActivityKey(execution.ID))
	m.closeStreamCoalescer(execution)
	m.setRuntimeInterest(execution.SessionID, false)
}

func (m *Manager) finishTrackedRemoteExecution(
	ctx context.Context,
	entry *remoteRecoveryRetry,
	execution *AgentExecution,
	reconnectStreams bool,
) {
	if client, releaseClient := execution.AcquireAgentCtlClient(); client != nil {
		m.pushTaskBaseBranches(ctx, execution.TaskID, execution.ID, client)
		m.pushTaskComparisonTargets(ctx, execution.TaskID, execution.ID, client)
		releaseClient()
	}
	m.completeRemoteRecovery(entry)
	if execution.IsPassthrough && isSSHPassthrough(execution) {
		m.connectPassthroughServices(ctx, execution)
		m.observeRemotePassthrough(execution)
		return
	}
	if reconnectStreams && m.streamManager != nil {
		go m.streamManager.ReconnectAll(execution)
	}
}

func exactRecoveredRemoteInstance(instances []*ExecutorInstance, record *models.ExecutorRunning) *ExecutorInstance {
	for _, instance := range instances {
		if instance != nil && record != nil && instance.SessionID == record.SessionID &&
			instance.InstanceID == record.AgentExecutionID && instance.RuntimeName == record.Runtime {
			return instance
		}
	}
	return nil
}

func (m *Manager) discardRemoteRecoveryInstances(instances []*ExecutorInstance) {
	for _, instance := range instances {
		m.discardRemoteRecoveryInstance(instance)
	}
}

func (m *Manager) discardRemoteRecoveryInstance(instance *ExecutorInstance) {
	if instance == nil {
		return
	}
	if instance.DiscardRecovery != nil {
		instance.DiscardRecovery()
		instance.DiscardRecovery = nil
	}
	if instance.Client != nil {
		instance.Client.Close()
		instance.Client = nil
	}
}

func (m *Manager) queueRemoteRecovery(record *models.ExecutorRunning, snapshot *RemoteRecoverySnapshot) *remoteRecoveryRetry {
	if record == nil || record.SessionID == "" || !isRemoteRecoveryRuntime(record.Runtime) {
		return nil
	}
	entry := &remoteRecoveryRetry{record: cloneRemoteRecoveryRecord(record), snapshot: snapshot}
	m.remoteRecoveryMu.Lock()
	if m.remoteRecoveryPending == nil {
		m.remoteRecoveryPending = make(map[string]*remoteRecoveryRetry)
	}
	if current := m.remoteRecoveryPending[record.SessionID]; current != nil &&
		current.record != nil && current.record.AgentExecutionID == record.AgentExecutionID {
		entry = current
	} else {
		m.remoteRecoveryPending[record.SessionID] = entry
	}
	m.recoveryGuard.RetainAsRemotePending(record.SessionID)
	m.remoteRecoveryMu.Unlock()
	return entry
}

func (m *Manager) beginRemoteRecovery(entry *remoteRecoveryRetry) bool {
	if entry == nil || entry.record == nil {
		return false
	}
	m.remoteRecoveryMu.Lock()
	defer m.remoteRecoveryMu.Unlock()
	if m.remoteRecoveryPending[entry.record.SessionID] != entry || entry.inProgress || m.shuttingDown.Load() {
		return false
	}
	select {
	case <-m.stopCh:
		return false
	default:
	}
	entry.inProgress = true
	entry.attemptDone = make(chan struct{})
	return true
}

func (m *Manager) finishRemoteRecoveryAttempt(entry *remoteRecoveryRetry) {
	if entry == nil || entry.record == nil {
		return
	}
	m.remoteRecoveryMu.Lock()
	entry.inProgress = false
	if entry.attemptDone != nil {
		close(entry.attemptDone)
		entry.attemptDone = nil
	}
	m.remoteRecoveryMu.Unlock()
}

func (m *Manager) completeRemoteRecovery(entry *remoteRecoveryRetry) bool {
	if entry == nil || entry.record == nil {
		return false
	}
	m.remoteRecoveryMu.Lock()
	if m.remoteRecoveryPending[entry.record.SessionID] != entry {
		m.remoteRecoveryMu.Unlock()
		return false
	}
	delete(m.remoteRecoveryPending, entry.record.SessionID)
	m.recoveryGuard.Release(entry.record.SessionID)
	m.remoteRecoveryMu.Unlock()
	m.clearRemoteRecoveryProgress(entry.record.SessionID, entry.record.AgentExecutionID)
	return true
}

func (m *Manager) pendingRemoteRecoveryBatch() []*remoteRecoveryRetry {
	m.remoteRecoveryMu.Lock()
	defer m.remoteRecoveryMu.Unlock()
	if len(m.remoteRecoveryPending) == 0 || m.shuttingDown.Load() {
		return nil
	}
	ids := make([]string, 0, len(m.remoteRecoveryPending))
	for sessionID, entry := range m.remoteRecoveryPending {
		if entry != nil && !entry.inProgress {
			ids = append(ids, sessionID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	sort.Strings(ids)
	start := sort.SearchStrings(ids, m.remoteRecoveryCursor)
	if start >= len(ids) {
		start = 0
	}
	count := len(ids)
	if count > remoteRecoveryBatchSize {
		count = remoteRecoveryBatchSize
	}
	batch := make([]*remoteRecoveryRetry, 0, count)
	for index := 0; index < count; index++ {
		sessionID := ids[(start+index)%len(ids)]
		entry := m.remoteRecoveryPending[sessionID]
		batch = append(batch, entry)
		m.remoteRecoveryCursor = sessionID + "\x00"
	}
	return batch
}

func (m *Manager) requestPendingRemoteRecoveryStop(executionID, reason string, force bool) (*remoteRecoveryRetry, <-chan struct{}) {
	if executionID == "" {
		return nil, nil
	}
	m.remoteRecoveryMu.Lock()
	defer m.remoteRecoveryMu.Unlock()
	for _, entry := range m.remoteRecoveryPending {
		if entry == nil || entry.record == nil || entry.record.AgentExecutionID != executionID {
			continue
		}
		entry.stopRequested = true
		entry.stopReason = reason
		entry.stopForce = force
		if entry.inProgress {
			return entry, entry.attemptDone
		}
		return entry, nil
	}
	return nil, nil
}

func (m *Manager) revealRemoteRecoveryCredentials(ctx context.Context, record *models.ExecutorRunning) *models.ExecutorRunning {
	copyRecord := cloneRemoteRecoveryRecord(record)
	if copyRecord == nil {
		return nil
	}
	copyRecord.TransientAuthToken = m.revealRuntimeSecret(ctx, copyRecord, MetadataKeyAuthTokenSecret)
	copyRecord.TransientBootstrapNonce = m.revealRuntimeSecret(ctx, copyRecord, MetadataKeyBootstrapNonceSecret)
	return copyRecord
}

func (m *Manager) remoteAttemptContext(parent context.Context) (context.Context, context.CancelFunc) {
	return m.remoteRecoveryContext(parent, remoteRecoveryAttemptTimeout)
}

func (m *Manager) remoteRecoveryContext(parent context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	stopCtx, stopCancel := context.WithCancel(ctx)
	managerStop := m.stopContext
	if managerStop == nil {
		managerStop = context.Background()
	}
	stop := context.AfterFunc(managerStop, stopCancel)
	return stopCtx, func() {
		stop()
		stopCancel()
		cancel()
	}
}
