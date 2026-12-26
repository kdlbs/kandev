package lifecycle

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	agentruntime "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
)

// SetRemoteRecoveryProgressListener installs a notification for meaningful
// stage or blocker transitions. The callback must not block the lifecycle
// manager; backend wiring publishes one ordered recovery summary.
func (m *Manager) SetRemoteRecoveryProgressListener(listener func(sessionID string)) {
	if m == nil {
		return
	}
	m.remoteRecoveryProgressMu.Lock()
	m.remoteRecoveryListener = listener
	m.remoteRecoveryProgressMu.Unlock()
}

// RemoteRecoveryProgress returns the current sanitized progress for the exact
// pending retained owner, or nil when none is active.
func (m *Manager) RemoteRecoveryProgress(sessionID, executionID string) *RemoteRecoveryProgress {
	if m == nil || sessionID == "" || executionID == "" {
		return nil
	}
	if !m.HasPendingRemoteRecovery(sessionID, executionID) {
		return nil
	}
	m.remoteRecoveryProgressMu.Lock()
	defer m.remoteRecoveryProgressMu.Unlock()
	progress, ok := m.remoteRecoveryProgress[sessionID]
	if !ok || progress.ExecutionID != executionID {
		return nil
	}
	copyProgress := progress
	return &copyProgress
}

func (m *Manager) recordRemoteRecoveryProgress(
	entry *remoteRecoveryRetry,
	stage, reason string,
) {
	if m == nil || !m.remoteRecoveryWakeEntryCurrent(entry) || entry.record.SessionID == "" {
		return
	}
	if stage == "" {
		stage = RemoteRecoveryStageChecking
	}
	sessionID := entry.record.SessionID
	executionID := entry.record.AgentExecutionID
	now := time.Now().UTC()
	m.remoteRecoveryProgressMu.Lock()
	if m.remoteRecoveryProgress == nil {
		m.remoteRecoveryProgress = make(map[string]RemoteRecoveryProgress)
	}
	previous, existed := m.remoteRecoveryProgress[sessionID]
	if existed && previous.ExecutionID == executionID &&
		previous.Stage == stage && previous.Reason == reason {
		m.remoteRecoveryProgressMu.Unlock()
		return
	}
	progress := RemoteRecoveryProgress{
		SessionID: sessionID, ExecutionID: executionID,
		Stage: stage, Reason: reason, LastProgressAt: now,
		RecheckAllowed: remoteRecoveryRecheckAllowed(entry.record.Runtime, reason),
	}
	m.remoteRecoveryProgress[sessionID] = progress
	listener := m.remoteRecoveryListener
	m.remoteRecoveryProgressMu.Unlock()
	elapsed := time.Duration(0)
	if existed && !previous.LastProgressAt.IsZero() {
		elapsed = now.Sub(previous.LastProgressAt)
	}
	if m.logger != nil {
		m.logger.Info("remote recovery stage changed",
			zap.String("session_id", sessionID),
			zap.String("execution_id", executionID),
			zap.String("stage", stage),
			zap.String("reason", reason),
			zap.Duration("elapsed", elapsed))
	}
	if listener != nil {
		listener(sessionID)
	}
}

func remoteRecoveryReasonBlocksProgress(reason string) bool {
	switch reason {
	case RemoteRecoveryReasonProviderAuth, RemoteRecoveryReasonOwnerMismatch,
		RemoteRecoveryReasonProviderMissing, RemoteRecoveryReasonMissingSubmission,
		RemoteRecoveryReasonReplayGap, RemoteRecoveryReasonRecoveryBlocked:
		return true
	default:
		return false
	}
}

// beginRemoteRecoveryPollProgress initializes progress for a passive attempt
// without clearing an existing blocker, failing stage or anchor timestamp.
func (m *Manager) beginRemoteRecoveryPollProgress(entry *remoteRecoveryRetry) {
	if m == nil || entry == nil || entry.record == nil || entry.record.SessionID == "" {
		return
	}
	if m.RemoteRecoveryProgress(entry.record.SessionID, entry.record.AgentExecutionID) != nil {
		return
	}
	m.recordRemoteRecoveryProgress(entry, RemoteRecoveryStageChecking, "")
}

// advanceRemoteRecoveryProgress records confirmed forward movement. Transient
// transport or timeout reasons yield to a confirmed next stage, while real
// owner, authorization, data and resource fences keep their blocker.
func (m *Manager) advanceRemoteRecoveryProgress(entry *remoteRecoveryRetry, stage string) {
	if m == nil || entry == nil || entry.record == nil || entry.record.SessionID == "" {
		return
	}
	current := m.RemoteRecoveryProgress(entry.record.SessionID, entry.record.AgentExecutionID)
	if current == nil {
		m.recordRemoteRecoveryProgress(entry, stage, "")
		return
	}
	if remoteRecoveryReasonBlocksProgress(current.Reason) {
		return
	}
	if current.Stage == stage && current.Reason == "" {
		return
	}
	m.recordRemoteRecoveryProgress(entry, stage, "")
}

func remoteRecoveryProgressStage(stage string) string {
	switch stage {
	case remoteRecoveryStageAttach:
		return RemoteRecoveryStageAttaching
	case remoteRecoveryStageProofOrRegistration:
		return RemoteRecoveryStageVerifying
	case remoteRecoveryStageRuntimeAdmission, remoteRecoveryStageProviderUnavailable,
		remoteRecoveryStageOwnerCheck, remoteRecoveryStagePendingStop:
		return RemoteRecoveryStageChecking
	default:
		return RemoteRecoveryStageChecking
	}
}

func remoteRecoveryRecheckAllowed(runtimeName agentruntime.Runtime, reason string) bool {
	switch reason {
	case RemoteRecoveryReasonProviderAuth, RemoteRecoveryReasonOwnerMismatch:
		return false
	}
	return isRemoteRecoveryRuntime(runtimeName)
}

func (m *Manager) clearRemoteRecoveryProgress(sessionID, executionID string) {
	if m == nil || sessionID == "" {
		return
	}
	m.remoteRecoveryProgressMu.Lock()
	progress, exists := m.remoteRecoveryProgress[sessionID]
	if !exists || (executionID != "" && progress.ExecutionID != executionID) {
		m.remoteRecoveryProgressMu.Unlock()
		return
	}
	delete(m.remoteRecoveryProgress, sessionID)
	listener := m.remoteRecoveryListener
	m.remoteRecoveryProgressMu.Unlock()
	if listener != nil {
		listener(sessionID)
	}
}

func isRemoteProviderAuthMessage(message string) bool {
	return strings.Contains(message, "unauthorized") || strings.Contains(message, "forbidden") ||
		strings.Contains(message, "401") || strings.Contains(message, "403") || strings.Contains(message, "authentication")
}

func remoteRecoveryMessageReason(message string) string {
	switch {
	case strings.Contains(message, "omits the pinned") || strings.Contains(message, "missing submission"):
		return RemoteRecoveryReasonMissingSubmission
	case strings.Contains(message, "history gap") || strings.Contains(message, "gap after sequence"):
		return RemoteRecoveryReasonReplayGap
	case isRemoteProviderAuthMessage(message):
		return RemoteRecoveryReasonProviderAuth
	case strings.Contains(message, "connection refused") || strings.Contains(message, "controller"):
		return RemoteRecoveryReasonControllerUnavailable
	case strings.Contains(message, "identity changed") || strings.Contains(message, "mismatch"):
		return RemoteRecoveryReasonOwnerMismatch
	}
	return ""
}

func remoteRecoveryErrorReason(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, context.DeadlineExceeded):
		return RemoteRecoveryReasonProviderTimeout
	case errors.Is(err, ErrAgentDeliveryHistoryGap):
		return RemoteRecoveryReasonReplayGap
	case errors.Is(err, ErrDurableAdoptionIdentityMismatch):
		return RemoteRecoveryReasonOwnerMismatch
	case errors.Is(err, ErrDurableAdoptionEvidenceUnavailable):
		return RemoteRecoveryReasonControllerUnavailable
	default:
		return remoteRecoveryMessageReason(strings.ToLower(err.Error()))
	}
}

func classifyRemoteRecoveryReason(err error, stage string) string {
	if reason := remoteRecoveryErrorReason(err); reason != "" {
		return reason
	}
	switch stage {
	case remoteRecoveryStageProviderUnavailable:
		return RemoteRecoveryReasonProviderUnavailable
	case remoteRecoveryStageOwnerCheck:
		return RemoteRecoveryReasonOwnerMismatch
	case remoteRecoveryStageRuntimeAdmission:
		return RemoteRecoveryReasonProviderUnavailable
	case remoteRecoveryStageProofOrRegistration:
		return RemoteRecoveryReasonRecoveryBlocked
	case remoteRecoveryStageAttach:
		return RemoteRecoveryReasonControllerUnavailable
	default:
		return ""
	}
}

// RequestForegroundRemoteRecovery evaluates one authorized conversation
// activation or explicit recheck. Only a confirmed cold Sprites resource
// triggers a coalesced wake command; every provider remains read-only and
// no prompt is dispatched from this path.
func (m *Manager) RequestForegroundRemoteRecovery(
	ctx context.Context,
	sessionID string,
) (RemoteRecoveryForegroundResult, error) {
	if m == nil || sessionID == "" {
		return RemoteRecoveryForegroundResult{}, nil
	}
	entry := m.pendingRemoteRecoveryForSession(sessionID)
	if entry == nil || entry.record == nil {
		return RemoteRecoveryForegroundResult{}, nil
	}
	result := RemoteRecoveryForegroundResult{Checked: true}
	snapshot, err := m.pinForegroundRemoteRecoveryOwner(ctx, entry)
	if err != nil {
		result.Reason = classifyRemoteRecoveryReason(err, remoteRecoveryStageOwnerCheck)
		m.recordRemoteRecoveryProgress(entry, RemoteRecoveryStageChecking, result.Reason)
		return result, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if entry.record.Runtime != agentruntime.RuntimeSprites {
		return m.requestForegroundImmediateRetry(ctx, entry, snapshot, result)
	}
	probe, err := m.probeSpritesForeground(ctx, entry, snapshot)
	if err != nil {
		result.Reason = classifyRemoteRecoveryReason(err, remoteRecoveryStageAttach)
		if result.Reason == "" {
			result.Reason = RemoteRecoveryReasonProviderUnavailable
		}
		m.recordRemoteRecoveryProgress(entry, RemoteRecoveryStageChecking, result.Reason)
		return result, nil
	}
	return m.requestForegroundSpriteRecovery(ctx, entry, snapshot, probe, result)
}

func (m *Manager) pinForegroundRemoteRecoveryOwner(
	ctx context.Context,
	entry *remoteRecoveryRetry,
) (*RemoteRecoverySnapshot, error) {
	m.remoteRecoveryMu.Lock()
	pinned := &remoteRecoveryRetry{record: entry.record, snapshot: entry.snapshot}
	m.remoteRecoveryMu.Unlock()
	attemptCtx, cancel := m.remoteAttemptContext(ctx)
	defer cancel()
	current, err := m.remoteRecoverySnapshot(attemptCtx, entry.record.SessionID)
	if err != nil {
		return nil, err
	}
	if !remoteRecoverySnapshotMatchesRecord(current, entry.record) || remoteRecoverySnapshotFences(current) {
		m.removeRemoteRecovery(entry, true)
		return nil, errRemoteRecoveryFenced
	}
	if pinned.snapshot == nil {
		if !m.pinRemoteRecoverySnapshot(entry, current) {
			return nil, errRemoteRecoveryFenced
		}
	} else if !sameRemoteRecoveryOwner(pinned.snapshot, current, entry.record) && !sshReplaySettledPinnedOwner(pinned, current) {
		m.removeRemoteRecovery(entry, true)
		return nil, errRemoteRecoveryFenced
	}
	if err := validateRemoteRecoverySnapshot(current, entry.record); err != nil {
		return nil, err
	}
	return current, nil
}

func (m *Manager) requestForegroundImmediateRetry(
	ctx context.Context,
	entry *remoteRecoveryRetry,
	_ *RemoteRecoverySnapshot,
	result RemoteRecoveryForegroundResult,
) (RemoteRecoveryForegroundResult, error) {
	m.advanceRemoteRecoveryProgress(entry, RemoteRecoveryStageChecking)
	if err := m.joinAndRetryRemoteRecovery(ctx, entry); err != nil {
		result.Reason = classifyRemoteRecoveryReason(err, remoteRecoveryStageAttach)
		return result, err
	}
	result.Attached, result.Reason = m.foregroundResultAfterCheck(entry)
	return result, nil
}

func (m *Manager) foregroundResultAfterCheck(entry *remoteRecoveryRetry) (bool, string) {
	if entry == nil || entry.record == nil {
		return false, ""
	}
	if _, tracked := m.executionStore.GetBySessionID(entry.record.SessionID); tracked {
		return true, ""
	}
	if m.pendingRemoteRecoveryForSession(entry.record.SessionID) == nil {
		return false, ""
	}
	if progress := m.RemoteRecoveryProgress(entry.record.SessionID, entry.record.AgentExecutionID); progress != nil {
		return false, progress.Reason
	}
	return false, RemoteRecoveryReasonRecoveryBlocked
}

func (m *Manager) joinAndRetryRemoteRecovery(ctx context.Context, entry *remoteRecoveryRetry) error {
	if entry == nil || entry.record == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if m.pendingRemoteRecoveryForSession(entry.record.SessionID) != entry {
			return nil
		}
		m.remoteRecoveryMu.Lock()
		inProgress := entry.inProgress
		done := entry.attemptDone
		m.remoteRecoveryMu.Unlock()
		if inProgress {
			if done == nil {
				continue
			}
			select {
			case <-done:
			case <-ctx.Done():
				return ctx.Err()
			}
			continue
		}
		if m.retryRemoteRecovery(ctx, entry) {
			return nil
		}
		if m.pendingRemoteRecoveryForSession(entry.record.SessionID) != entry {
			return nil
		}
		m.remoteRecoveryMu.Lock()
		stillInProgress := entry.inProgress
		m.remoteRecoveryMu.Unlock()
		if !stillInProgress {
			return nil
		}
	}
}

func (m *Manager) probeSpritesForeground(
	ctx context.Context,
	entry *remoteRecoveryRetry,
	snapshot *RemoteRecoverySnapshot,
) (foregroundRecoveryProbe, error) {
	if m.executorRegistry == nil {
		return foregroundRecoveryProbe{}, errors.New("remote runtime registry is unavailable")
	}
	backend, err := m.executorRegistry.GetBackend(entry.record.Runtime)
	if err != nil {
		return foregroundRecoveryProbe{}, err
	}
	prober, ok := backend.(foregroundRemoteRecoveryProber)
	if !ok {
		return foregroundRecoveryProbe{}, errors.New("foreground recovery probe is unavailable")
	}
	hydrated := m.revealRemoteRecoveryCredentials(ctx, entry.record)
	if hydrated == nil {
		hydrated = entry.record
	}
	probe, err := prober.ProbeForegroundRecovery(ctx, hydrated)
	if err != nil {
		return probe, err
	}
	if probe.Key == "" {
		probe.Key = remoteRecoveryWakeKey(snapshot, entry.record)
	}
	return probe, nil
}

func remoteRecoveryWakeKey(snapshot *RemoteRecoverySnapshot, record *models.ExecutorRunning) string {
	if record == nil {
		return ""
	}
	environmentID := ""
	var generation int64
	if snapshot != nil {
		environmentID = snapshot.TaskEnvironmentID
		generation = snapshot.EnvironmentOwnershipGen
	}
	return strings.Join([]string{
		string(record.Runtime), record.ExecutorID,
		getMetadataString(record.Metadata, MetadataKeySpriteName),
		getMetadataString(record.Metadata, MetadataKeySpriteBackend),
		getMetadataString(record.Metadata, "env_secret_id_SPRITES_API_TOKEN"),
		environmentID, strconv.FormatInt(generation, 10),
	}, "|")
}
