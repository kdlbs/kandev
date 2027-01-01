package lifecycle

import (
	"context"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

const spriteResumeAction = "resume"

type spriteFocusExecutionKey struct{}

// WithSpriteFocusExecution pins the authorized focus attempt to one retained
// execution. Ordinary background resume requests carry no focus grant.
func WithSpriteFocusExecution(ctx context.Context, executionID string) context.Context {
	return context.WithValue(ctx, spriteFocusExecutionKey{}, executionID)
}

// A verified native Resume can settle an idle owner's startup guard only after
// independent controller and journal checks. Keep the saved runtime row for
// normal reconnect admission; an absent listener is not a deleted workspace.
func (m *Manager) settleIdleSpriteControllerLoss(ctx context.Context, req *LaunchRequest) bool {
	if req.ExecutorType != string(agentruntime.RuntimeSprites) || !authorizedNativeSpriteResume(ctx, req) || !m.HasPendingRemoteRecovery(req.SessionID, req.PreviousExecutionID) {
		return false
	}
	entry := m.pendingRemoteRecoveryForSession(req.SessionID)
	if entry == nil {
		return false
	}
	ctx, cancel := m.remoteAttemptContext(ctx)
	defer cancel()
	// A user can press Resume while the first inventory probe still owns the entry.
	m.remoteRecoveryMu.Lock()
	done := entry.attemptDone
	m.remoteRecoveryMu.Unlock()
	if done != nil {
		select {
		case <-ctx.Done():
			return false
		case <-done:
		}
	}
	if !m.beginRemoteRecovery(entry) {
		return false
	}
	defer m.finishRemoteRecoveryAttempt(entry)
	return m.verifyIdleSpriteResume(ctx, req, entry)
}

func (m *Manager) verifyIdleSpriteResume(ctx context.Context, req *LaunchRequest, entry *remoteRecoveryRetry) bool {
	current, err := m.remoteRecoverySnapshot(ctx, req.SessionID)
	if err != nil || !sameStartingSpriteOwner(entry.snapshot, current, entry.record) || remoteRecoverySnapshotFences(current) ||
		!m.remoteRecoveryAbsenceDispositionAllowed(ctx, entry) {
		m.logger.Info("retained Sprite resume owner changed or unavailable")
		return false
	}
	if !idleSpriteResumeMatches(ctx, req, entry.record, entry.snapshot) {
		m.logger.Info("retained Sprite resume requires an idle native owner")
		return false
	}
	runtime, record, present, ok := m.prepareRemoteRecoveryAttempt(ctx, entry, current)
	sprites, valid := runtime.(*SpritesExecutor)
	if !ok || !present || !valid || !sprites.confirmIdleControllerLoss(ctx, record, req) {
		m.logger.Info("retained Sprite controller loss unconfirmed", zap.Bool("present", present), zap.Bool("valid", valid), zap.Bool("prepared", ok))
		return false
	}
	return m.finishIdleSpriteResume(ctx, entry, current, record)
}

func (m *Manager) finishIdleSpriteResume(ctx context.Context, entry *remoteRecoveryRetry, current *RemoteRecoverySnapshot, record *models.ExecutorRunning) bool {
	verified, err := m.remoteRecoverySnapshot(ctx, record.SessionID)
	if err != nil || !sameRemoteRecoveryOwner(current, verified, record) || validateRemoteRecoverySnapshot(verified, record) != nil {
		m.logger.Info("retained Sprite resume owner changed during verification")
		return false
	}
	latest, present, err := m.remoteRecoveryAttemptRecord(ctx, entry)
	if err != nil || !present || !latest.UpdatedAt.Equal(record.UpdatedAt) {
		return false
	}
	return m.completeStoppedRemoteRecovery(entry, ctx)
}

// The orchestrator claims STARTING before calling Launch. Only the state
// may differ from the idle owner pinned before that claim.
func sameStartingSpriteOwner(initial, current *RemoteRecoverySnapshot, record *models.ExecutorRunning) bool {
	if initial == nil || initial.SessionState != models.TaskSessionStateWaitingForInput ||
		current == nil || current.SessionState != models.TaskSessionStateStarting ||
		!remoteRecoverySnapshotMatchesRecord(current, record) {
		return false
	}
	expected := *initial
	expected.SessionState = models.TaskSessionStateStarting
	return sameRemoteRecoveryOwner(&expected, current, record)
}

func isFocusedSpriteExecution(ctx context.Context, executionID string) bool {
	focused, _ := ctx.Value(spriteFocusExecutionKey{}).(string)
	return executionID != "" && focused == executionID
}

func authorizedNativeSpriteResume(ctx context.Context, req *LaunchRequest) bool {
	authorized := req.RecoveryAction == spriteResumeAction || (req.RecoveryAction == "" && isFocusedSpriteExecution(ctx, req.PreviousExecutionID))
	return authorized && ResumeAttemptIDFromContext(ctx) != "" && ctx.Err() == nil &&
		req.StartAgent && req.ACPSessionID != "" && req.PreviousExecutionID != ""
}

func idleSpriteResumeMatches(ctx context.Context, req *LaunchRequest, record *models.ExecutorRunning, owner *RemoteRecoverySnapshot) bool {
	return authorizedNativeSpriteResume(ctx, req) &&
		req.TaskID == record.TaskID && req.SessionID == record.SessionID && req.PreviousExecutionID == record.AgentExecutionID &&
		record.Runtime == agentruntime.RuntimeSprites && req.TaskEnvironmentID == owner.TaskEnvironmentID &&
		owner.SessionState == models.TaskSessionStateWaitingForInput && !owner.RecoverableDeliveryPending &&
		!req.ForceContextContinuation && !req.ReplaceNativeConversation && req.TaskDescription == "" && req.InitialDeliverySubmissionID == ""
}

func (r *SpritesExecutor) confirmIdleControllerLoss(ctx context.Context, record *models.ExecutorRunning, req *LaunchRequest) bool {
	id, name, ok := spritesRecoveryIdentity(record)
	if !ok || name != getMetadataString(req.Metadata, MetadataKeySpriteName) || r.hasSpritesProxy(id) {
		r.logger.Info("retained Sprite identity unavailable or proxy active")
		return false
	}
	savedBackend := getMetadataString(record.Metadata, MetadataKeySpriteBackend)
	requestBackend := getMetadataString(req.Metadata, MetadataKeySpriteBackend)
	if savedBackend != "" && requestBackend != "" && savedBackend != requestBackend {
		r.logger.Info("retained Sprite metadata mismatch", zap.String("key", MetadataKeySpriteBackend))
		return false
	}
	for _, key := range []string{MetadataKeyDurableJournalOwnerID, MetadataKeyDurableJournalPath} {
		if value := getMetadataString(record.Metadata, key); value == "" || value != getMetadataString(req.Metadata, key) {
			r.logger.Info("retained Sprite metadata mismatch", zap.String("key", key))
			return false
		}
	}
	if _, managed := managedSpritesControllerStart(&ExecutorCreateRequest{Metadata: map[string]interface{}{MetadataKeySetupScript: req.SetupScript}}, r.agentctlPort); !managed {
		r.logger.Info("retained Sprite has a custom controller launch")
		return false
	}
	token := r.resolveTokenFromMetadata(ctx, &ExecutorInstance{InstanceID: id, Metadata: record.Metadata})
	if token == "" {
		return false
	}
	backend, ok := r.resolveIdleResumeBackend(ctx, token, name, savedBackend, requestBackend)
	if !ok {
		return false
	}
	sprite := r.recoveryClient(token).Sprite(name)
	state, err := r.probeSpriteController(ctx, token, sprite, backend)
	if err != nil || state != spriteControllerProbeAbsent {
		r.logger.Info("retained Sprite listener absence unconfirmed", zap.String("state", string(state)))
		return false
	}
	runner := spritesSpriteCommandRunner{runtime: r, token: token, sprite: sprite, backend: backend}
	return r.idleSpriteJournalAvailable(ctx, record, runner)
}

func (r *SpritesExecutor) resolveIdleResumeBackend(
	ctx context.Context,
	token string,
	name string,
	savedBackend string,
	requestBackend string,
) (spriteBackend, bool) {
	if savedBackend != "" && requestBackend != "" && savedBackend != requestBackend {
		return "", false
	}
	backend, err := r.readSpriteBackend(ctx, token, name)
	if err != nil || resolveSpriteBackendBinding(backend, savedBackend, true) != nil ||
		resolveSpriteBackendBinding(backend, requestBackend, true) != nil {
		return "", false
	}
	return backend, true
}

func (r *SpritesExecutor) idleSpriteJournalAvailable(ctx context.Context, record *models.ExecutorRunning, runner spriteJournalCommandRunner) bool {
	journalReq := &ExecutorCreateRequest{Metadata: cloneRemoteRecoveryRecord(record).Metadata, DurableJournalOwnerID: getMetadataString(record.Metadata, MetadataKeyDurableJournalOwnerID), PreviousExecutionID: record.AgentExecutionID}
	path, err := resolveSpriteDeliveryJournal(ctx, journalReq, runner, true)
	if err != nil || path == "" {
		r.logger.Info("retained Sprite journal path unconfirmed")
		return false
	}
	_, err = runner.RunCommandOutput(ctx, "sh", "-c", `exec 9< "$1" && flock -n 9`, "sh", path)
	if err != nil {
		r.logger.Info("retained Sprite journal lock unavailable")
	}
	return err == nil
}
