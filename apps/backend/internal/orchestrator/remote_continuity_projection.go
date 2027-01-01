package orchestrator

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	runtimekind "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/offlinebudget"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	taskdto "github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/models"
)

type remoteContinuitySessionState struct {
	summary            taskdto.RecoverySummaryDTO
	fingerprint        string
	publishingRevision uint64
	publishedRevision  uint64
}

type remoteContinuityProjectionState struct {
	mu         sync.Mutex
	generation uint64
	sessions   map[string]*remoteContinuitySessionState
}

var remoteContinuityGeneration atomic.Uint64

func nextRemoteContinuityGeneration() uint64 {
	for {
		now := uint64(time.Now().UnixMilli())
		if now == 0 {
			now = 1
		}
		previous := remoteContinuityGeneration.Load()
		next := now
		if next <= previous {
			next = previous + 1
		}
		if remoteContinuityGeneration.CompareAndSwap(previous, next) {
			return next
		}
	}
}

func (s *Service) initializeRecoverySummaryState(ctx context.Context) bool {
	state := &s.remoteContinuity
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.generation != 0 {
		return true
	}
	generation := nextRemoteContinuityGeneration()
	if allocator, ok := s.repo.(interface {
		ReserveRemoteRecoveryGeneration(context.Context, uint64) (uint64, error)
	}); ok {
		var err error
		generation, err = allocator.ReserveRemoteRecoveryGeneration(ctx, generation)
		if err != nil {
			if s.logger != nil {
				s.logger.Warn("failed to reserve remote recovery generation", zap.Error(err))
			}
			return false
		}
	}
	state.generation = generation
	state.sessions = make(map[string]*remoteContinuitySessionState)
	return true
}

// RecoverySummary projects the persisted execution, receipt and storage facts
// for one session. The returned revision advances within this backend owner;
// a restart receives a greater generation that supersedes older revisions.
func (s *Service) RecoverySummary(ctx context.Context, sessionID string) *taskdto.RecoverySummaryDTO {
	if s == nil || s.repo == nil || sessionID == "" {
		return nil
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.ID != sessionID {
		return nil
	}
	running, runningErr := s.repo.GetExecutorRunningBySessionID(ctx, sessionID)
	runningLookupKnown := runningErr == nil || errors.Is(runningErr, models.ErrExecutorRunningNotFound)
	if runningErr != nil {
		running = nil
	}
	if !s.sessionHasRemoteRecoveryContext(ctx, session, running) || !s.initializeRecoverySummaryState(ctx) {
		return nil
	}
	summary, baseRevision := s.buildRecoverySummary(ctx, session, running, runningLookupKnown)
	return s.applyRecoverySummaryRevision(sessionID, summary, baseRevision)
}

func (s *Service) sessionHasRemoteRecoveryContext(
	ctx context.Context,
	session *models.TaskSession,
	running *models.ExecutorRunning,
) bool {
	if running != nil {
		return isRemoteRecoveryRuntime(running.Runtime)
	}
	if session == nil {
		return false
	}
	executorID := session.ExecutorID
	if profileID := session.ExecutorProfileID; profileID != "" {
		if reader, ok := s.repo.(interface {
			GetExecutorProfile(context.Context, string) (*models.ExecutorProfile, error)
		}); ok {
			profile, err := reader.GetExecutorProfile(ctx, profileID)
			if err == nil && profile != nil && profile.ExecutorID != "" {
				executorID = profile.ExecutorID
			}
		}
	}
	if executorID == "" {
		return false
	}
	executor, err := s.repo.GetExecutor(ctx, executorID)
	if err != nil || executor == nil {
		return false
	}
	return isRemoteRecoveryExecutorType(executor.Type)
}

func isRemoteRecoveryRuntime(runtime runtimekind.Runtime) bool {
	switch runtime {
	case runtimekind.RuntimeSprites, runtimekind.RuntimeSSH, runtimekind.RuntimeRemoteDocker,
		runtimekind.RuntimeKubernetes, runtimekind.RuntimePluginRemote:
		return true
	default:
		return false
	}
}

func isRemoteRecoveryExecutorType(executorType models.ExecutorType) bool {
	switch executorType {
	case models.ExecutorTypeSprites, models.ExecutorTypeSSH, models.ExecutorTypeRemoteDocker,
		models.ExecutorTypeKubernetes, models.ExecutorTypePluginRemote:
		return true
	default:
		return false
	}
}

func (s *Service) buildRecoverySummary(
	ctx context.Context,
	session *models.TaskSession,
	running *models.ExecutorRunning,
	runningLookupKnown bool,
) (taskdto.RecoverySummaryDTO, uint64) {
	recovery, hasRecovery := models.LoadAgentDeliveryRecovery(session.Metadata)
	estimate := s.recoveryEstimateForSession(ctx, session, running)
	metadata := runningMetadata(running)
	runtimeName := sessionRuntime(running)
	executionID := recoveryExecutionIdentity(session, running)
	cursor, cursorMatches, cursorLookupKnown := s.matchingRecoveryCursor(ctx, session, running, recovery)
	absent, absentRuntime := confirmedRemoteResourceAbsent(session)
	workspaceLost := absent && absentRuntime == string(runtimekind.RuntimeSprites)
	storageHealth := s.RuntimeStorageHealth(session.ID)
	storageBlocked := recoveryStorageBlocked(session, storageHealth)
	output := recoveryOutputRecovery(running, metadata, estimate)
	if storageBlocked {
		output = taskdto.OutputRecoveryUnavailable
	}
	budget := recoveryOfflineBudget(metadata, estimate)
	cancellation := recoveryOfflineCancellation(output, metadata, running)
	pendingRemote := s.hasPendingRemoteRecovery(session.ID, executionID)
	connection := projectRecoveryConnection(session, running, recovery, cursor, cursorMatches,
		pendingRemote, hasRecovery, runningLookupKnown, cursorLookupKnown)
	freshPreAttachmentFailure := isFreshPreAttachmentFailure(
		session, running, recovery, hasRecovery, cursor, cursorMatches, cursorLookupKnown,
	)
	historyIntegrity := recoveryHistoryIntegrity(session, recovery, output, cursor, cursorMatches)
	if freshPreAttachmentFailure {
		historyIntegrity = taskdto.RecoveryHistoryUnknown
	}
	summary := taskdto.RecoverySummaryDTO{
		TaskID:               session.TaskID,
		SessionID:            session.ID,
		LaunchAttemptID:      recoveryMetadataString(session.Metadata, models.SessionMetaKeyAgentStartAttemptID),
		WorkspaceLifetime:    recoveryWorkspaceLifetime(runtimeName, metadata, estimate, running),
		OutputRecovery:       output,
		OfflineBudgetMinutes: budget,
		OfflineCancellation:  cancellation,
		Connection:           connection,
		LastConfirmedSyncAt:  lastConfirmedSync(cursor, cursorMatches),
		HistoryIntegrity:     historyIntegrity,
		TurnDisposition:      projectRecoveryTurn(session, recovery),
		WorkspaceLost:        workspaceLost,
		SendBlocked:          storageBlocked || workspaceLost,
	}
	projectForegroundRecoveryProgress(s, &summary, session.ID, executionID, pendingRemote, connection)
	summary.SafeAction = recoverySafeAction(summary, connection)
	if freshPreAttachmentFailure {
		summary.SafeAction = taskdto.RecoveryActionNone
	}
	return summary, recoveryBaseRevision(cursor, cursorMatches, recovery)
}

type remoteRecoveryProgressReader interface {
	RemoteRecoveryProgress(sessionID, executionID string) *agentruntime.RemoteRecoveryProgress
}

func recoveryExecutionIdentity(session *models.TaskSession, running *models.ExecutorRunning) string {
	if running != nil && running.AgentExecutionID != "" {
		if session == nil || session.AgentExecutionID == "" || session.AgentExecutionID == running.AgentExecutionID {
			return running.AgentExecutionID
		}
	}
	if session != nil {
		return session.AgentExecutionID
	}
	return ""
}

func projectForegroundRecoveryProgress(
	s *Service,
	summary *taskdto.RecoverySummaryDTO,
	sessionID, executionID string,
	pendingRemote bool,
	connection string,
) {
	if s == nil || s.agentManager == nil || !pendingRemote || executionID == "" {
		return
	}
	reader, ok := s.agentManager.(remoteRecoveryProgressReader)
	if !ok || reader == nil {
		return
	}
	progress := reader.RemoteRecoveryProgress(sessionID, executionID)
	if progress == nil {
		return
	}
	if remoteRecoveryStageAllowed(progress.Stage) {
		summary.Stage = progress.Stage
	}
	if remoteRecoveryReasonAllowed(progress.Reason) {
		summary.Reason = progress.Reason
	}
	if !progress.LastProgressAt.IsZero() {
		at := progress.LastProgressAt.UTC()
		summary.LastProgressAt = &at
	}
	summary.RecheckAllowed = progress.RecheckAllowed &&
		connection == taskdto.RecoveryConnectionReconnecting &&
		!summary.WorkspaceLost && !summary.SendBlocked
}

func remoteRecoveryStageAllowed(stage string) bool {
	switch stage {
	case taskdto.RecoveryStageChecking, taskdto.RecoveryStageWaking,
		taskdto.RecoveryStageAttaching, taskdto.RecoveryStageVerifying,
		taskdto.RecoveryStageReplaying:
		return true
	default:
		return false
	}
}

func remoteRecoveryReasonAllowed(reason string) bool {
	switch reason {
	case taskdto.RecoveryReasonProviderAsleep, taskdto.RecoveryReasonProviderMissing,
		taskdto.RecoveryReasonControllerUnavailable, taskdto.RecoveryReasonProviderTimeout,
		taskdto.RecoveryReasonProviderAuth, taskdto.RecoveryReasonOwnerMismatch,
		taskdto.RecoveryReasonMissingSubmission, taskdto.RecoveryReasonReplayGap,
		taskdto.RecoveryReasonProviderUnavailable, taskdto.RecoveryReasonRecoveryBlocked:
		return true
	default:
		return false
	}
}

func runningMetadata(running *models.ExecutorRunning) map[string]interface{} {
	if running == nil {
		return nil
	}
	return running.Metadata
}

func sessionRuntime(running *models.ExecutorRunning) runtimekind.Runtime {
	if running == nil {
		return ""
	}
	return running.Runtime
}

func recoveryMetadataString(metadata map[string]interface{}, key string) string {
	if metadata == nil {
		return ""
	}
	value, ok := metadata[key]
	if !ok || value == nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case float64:
		if typed == float64(int64(typed)) {
			return strconv.FormatInt(int64(typed), 10)
		}
	}
	return ""
}

type recoveryCursorReader interface {
	GetAgentDeliveryCursor(ctx context.Context, streamID string) (*models.AgentDeliveryCursor, error)
}

func (s *Service) matchingRecoveryCursor(
	ctx context.Context,
	session *models.TaskSession,
	running *models.ExecutorRunning,
	recovery models.AgentDeliveryRecovery,
) (*models.AgentDeliveryCursor, bool, bool) {
	streamID := recoveryMetadataString(runningMetadata(running), agentruntime.MetadataKeyDeliveryStreamID)
	if streamID == "" {
		streamID = strings.TrimSpace(recovery.StreamID)
	}
	if streamID == "" {
		return nil, false, true
	}
	reader, ok := s.repo.(recoveryCursorReader)
	if !ok {
		return nil, false, false
	}
	cursor, err := reader.GetAgentDeliveryCursor(ctx, streamID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && cursor == nil {
		return nil, false, true
	}
	if err != nil {
		return nil, false, false
	}
	if cursor.SessionID != session.ID || cursor.StreamID != streamID {
		return cursor, false, true
	}
	if session.QueueIncarnationID != "" && cursor.IncarnationID != "" &&
		cursor.IncarnationID != session.QueueIncarnationID {
		return cursor, false, true
	}
	if generation := recoveryMetadataString(runningMetadata(running), agentruntime.MetadataKeyDeliveryHarnessGeneration); generation != "" &&
		generation != strconv.FormatInt(cursor.HarnessGeneration, 10) {
		return cursor, false, true
	}
	return cursor, true, true
}

func (s *Service) recoveryEstimateForSession(
	ctx context.Context,
	session *models.TaskSession,
	running *models.ExecutorRunning,
) *taskdto.RecoveryEstimateDTO {
	profileID := session.ExecutorProfileID
	if profileID == "" && running != nil {
		profileID = running.ExecutionProfileID
	}
	executorID := session.ExecutorID
	if executorID == "" && running != nil {
		executorID = running.ExecutorID
	}
	var profile *models.ExecutorProfile
	if reader, ok := s.repo.(interface {
		GetExecutorProfile(context.Context, string) (*models.ExecutorProfile, error)
	}); ok && profileID != "" {
		profile, _ = reader.GetExecutorProfile(ctx, profileID)
	}
	var executor *models.Executor
	if executorID != "" {
		executor, _ = s.repo.GetExecutor(ctx, executorID)
	}
	if profile == nil && executor == nil {
		return nil
	}
	if profile == nil {
		profile = &models.ExecutorProfile{ExecutorID: executorID}
	}
	return taskdto.RecoveryEstimateFor(profile, executor)
}

func recoveryWorkspaceLifetime(
	runtimeName runtimekind.Runtime,
	metadata map[string]interface{},
	estimate *taskdto.RecoveryEstimateDTO,
	running *models.ExecutorRunning,
) string {
	switch runtimeName {
	case runtimekind.RuntimeSprites, runtimekind.RuntimeRemoteDocker, runtimekind.RuntimeDocker:
		return taskdto.WorkspaceLifetimeResource
	case runtimekind.RuntimeSSH:
		return taskdto.WorkspaceLifetimePersistentVolume
	case runtimekind.RuntimeKubernetes:
		mode := recoveryMetadataString(metadata, agentruntime.MetadataKeyKubernetesRuntimeWorkspaceMode)
		if mode == "" {
			mode = recoveryMetadataString(metadata, agentruntime.MetadataKeyKubernetesWorkspaceMode)
		}
		switch mode {
		case "managed_pvc", "existing_claim":
			return taskdto.WorkspaceLifetimePersistentVolume
		case "empty_dir":
			return taskdto.WorkspaceLifetimeEphemeral
		}
	case runtimekind.RuntimePluginRemote:
		switch pluginRetention(metadata) {
		case "persistent":
			return taskdto.WorkspaceLifetimePersistentVolume
		case "ephemeral":
			return taskdto.WorkspaceLifetimeEphemeral
		case "bounded":
			return taskdto.WorkspaceLifetimeResource
		}
	}
	if estimate != nil && estimate.WorkspaceLifetime != "" {
		return estimate.WorkspaceLifetime
	}
	if running == nil && estimate == nil {
		return taskdto.WorkspaceLifetimeUnknown
	}
	return taskdto.WorkspaceLifetimeUnknown
}

func pluginRetention(metadata map[string]interface{}) string {
	if metadata == nil {
		return ""
	}
	raw, ok := metadata[agentruntime.MetadataKeyPluginExecutor]
	if !ok || raw == nil {
		return ""
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return ""
	}
	var inventory struct {
		Capabilities struct {
			Retention string `json:"retention"`
		} `json:"capabilities"`
		Resource struct {
			Retention string `json:"retention"`
		} `json:"resource"`
	}
	if err := json.Unmarshal(encoded, &inventory); err != nil {
		return ""
	}
	retention := strings.ToLower(strings.TrimSpace(inventory.Capabilities.Retention))
	if retention == "" {
		retention = strings.ToLower(strings.TrimSpace(inventory.Resource.Retention))
	}
	return retention
}

func recoveryOutputRecovery(
	running *models.ExecutorRunning,
	metadata map[string]interface{},
	estimate *taskdto.RecoveryEstimateDTO,
) string {
	if running != nil {
		switch strings.ToLower(recoveryMetadataString(metadata, agentruntime.MetadataKeyDeliveryRetention)) {
		case agentruntime.DeliveryRetentionJournaled:
			return taskdto.OutputRecoveryJournaled
		case agentruntime.DeliveryRetentionLimited:
			return taskdto.OutputRecoveryLimited
		case agentruntime.DeliveryRetentionUnknown:
			return taskdto.OutputRecoveryUnknown
		default:
			return taskdto.OutputRecoveryLimited
		}
	}
	if estimate != nil && estimate.OutputRecovery != "" {
		return estimate.OutputRecovery
	}
	return taskdto.OutputRecoveryUnknown
}

func recoveryOfflineBudget(
	metadata map[string]interface{},
	estimate *taskdto.RecoveryEstimateDTO,
) *int {
	if raw := recoveryMetadataString(metadata, agentruntime.MetadataKeyOfflineBudgetMinutes); raw != "" {
		if minutes, err := offlinebudget.Parse(raw); err == nil {
			return &minutes
		}
	}
	if estimate != nil {
		return estimate.OfflineBudgetMinutes
	}
	return nil
}

func recoveryOfflineCancellation(
	output string,
	metadata map[string]interface{},
	running *models.ExecutorRunning,
) string {
	switch output {
	case taskdto.OutputRecoveryJournaled:
		if running == nil {
			return taskdto.OfflineCancellationUnknown
		}
		if agentruntime.OfflineCancellationSupported(metadata) {
			return taskdto.OfflineCancellationSupported
		}
		return taskdto.OfflineCancellationUnsupported
	case taskdto.OutputRecoveryLimited, taskdto.OutputRecoveryUnavailable:
		return taskdto.OfflineCancellationUnsupported
	default:
		return taskdto.OfflineCancellationUnknown
	}
}

func projectRecoveryConnection(
	session *models.TaskSession,
	running *models.ExecutorRunning,
	recovery models.AgentDeliveryRecovery,
	cursor *models.AgentDeliveryCursor,
	cursorMatches bool,
	pending bool,
	hasRecovery bool,
	runningLookupKnown bool,
	cursorLookupKnown bool,
) string {
	if pending || recovery.Phase == models.AgentDeliveryRecoveryReconnecting {
		return taskdto.RecoveryConnectionReconnecting
	}
	if session != nil && session.State == models.TaskSessionStateCreated && running == nil &&
		activePreparationMarker(session) {
		if !runningLookupKnown || !cursorLookupKnown {
			return taskdto.RecoveryConnectionUnknown
		}
		if isFreshRemotePreparation(session, running, recovery, cursor, cursorMatches, hasRecovery) {
			return taskdto.RecoveryConnectionPreparing
		}
	}
	if session != nil && session.State == models.TaskSessionStateStarting &&
		recoveryMetadataString(session.Metadata, models.SessionMetaKeyAgentStartAttemptID) != "" {
		if !runningLookupKnown || !cursorLookupKnown {
			return taskdto.RecoveryConnectionUnknown
		}
		if isFreshRemoteLaunch(session, running, recovery, cursor, cursorMatches, hasRecovery) {
			return taskdto.RecoveryConnectionPreparing
		}
	}
	if running != nil && runningStatusActive(running.Status) {
		if cursorMatches && cursor.RemoteHighWater > cursor.ProjectedSequence {
			return taskdto.RecoveryConnectionCatchingUp
		}
		return taskdto.RecoveryConnectionConnected
	}
	if running != nil {
		return taskdto.RecoveryConnectionStopped
	}
	if !runningLookupKnown {
		return taskdto.RecoveryConnectionUnknown
	}
	switch session.State {
	case models.TaskSessionStateCompleted, models.TaskSessionStateFailed,
		models.TaskSessionStateCancelled, models.TaskSessionStateIdle,
		models.TaskSessionStateWaitingForInput:
		return taskdto.RecoveryConnectionStopped
	default:
		return taskdto.RecoveryConnectionDisconnected
	}
}

func isFreshRemoteLaunch(
	session *models.TaskSession,
	running *models.ExecutorRunning,
	recovery models.AgentDeliveryRecovery,
	cursor *models.AgentDeliveryCursor,
	cursorMatches bool,
	hasRecovery bool,
) bool {
	if session == nil || session.State != models.TaskSessionStateStarting ||
		recoveryMetadataString(session.Metadata, models.SessionMetaKeyAgentStartAttemptID) == "" {
		return false
	}
	return isFreshRemotePreparation(session, running, recovery, cursor, cursorMatches, hasRecovery)
}

func isFreshRemotePreparation(
	session *models.TaskSession,
	running *models.ExecutorRunning,
	recovery models.AgentDeliveryRecovery,
	cursor *models.AgentDeliveryCursor,
	cursorMatches bool,
	hasRecovery bool,
) bool {
	if session == nil {
		return false
	}
	if hasRecovery || recovery.Revision > 0 || recovery.StreamID != "" || recovery.HistoryGap != nil ||
		cursor != nil || cursorMatches || sessionHistoryGapRecords(session) ||
		session.ErrorMessage != "" || running != nil && running.ErrorMessage != "" {
		return false
	}
	if absent, _ := confirmedRemoteResourceAbsent(session); absent {
		return false
	}
	return true
}

func activePreparationMarker(session *models.TaskSession) bool {
	if session == nil || session.Metadata == nil {
		return false
	}
	marker := preparationMarkerFromValue(session.Metadata["prepare_attempt"])
	if marker.Finished || marker.PreparationID == "" || marker.PreparationStartedAt == "" {
		return false
	}
	if _, err := time.Parse(time.RFC3339Nano, marker.PreparationStartedAt); err != nil {
		return false
	}
	rawResult, hasResult := session.Metadata["prepare_result"]
	if !hasResult || rawResult == nil {
		return true
	}
	completed := preparationMarkerFromValue(rawResult)
	if completed.PreparationID == "" || completed.PreparationStartedAt == "" {
		return false
	}
	return marker.PreparationID != completed.PreparationID && !preparationAttemptIsOlder(
		marker.PreparationStartedAt,
		marker.PreparationID,
		completed.PreparationStartedAt,
		completed.PreparationID,
	)
}

func runningStatusActive(status string) bool {
	switch status {
	case models.ExecutorRunningStatusStarting, models.ExecutorRunningStatusRunning,
		models.ExecutorRunningStatusReady:
		return true
	default:
		return false
	}
}

func lastConfirmedSync(cursor *models.AgentDeliveryCursor, matches bool) *time.Time {
	if !matches || cursor == nil || cursor.ReceivedSequence <= 0 && cursor.ProjectedSequence <= 0 {
		return nil
	}
	updated := cursor.UpdatedAt.UTC()
	if updated.IsZero() {
		return nil
	}
	return &updated
}

func recoveryHistoryIntegrity(
	session *models.TaskSession,
	recovery models.AgentDeliveryRecovery,
	output string,
	cursor *models.AgentDeliveryCursor,
	cursorMatches bool,
) string {
	if recovery.HistoryGap != nil || sessionHistoryGapRecords(session) {
		return taskdto.RecoveryHistoryIncomplete
	}
	if output == taskdto.OutputRecoveryJournaled {
		if cursorMatches && cursor != nil {
			return taskdto.RecoveryHistoryVerified
		}
		return taskdto.RecoveryHistoryUnverified
	}
	if output == taskdto.OutputRecoveryUnknown {
		return taskdto.RecoveryHistoryUnknown
	}
	return taskdto.RecoveryHistoryUnverified
}

func sessionHistoryGapRecords(session *models.TaskSession) bool {
	if session == nil || session.Metadata == nil {
		return false
	}
	raw, ok := session.Metadata[models.SessionMetaKeyAgentDeliveryHistoryGaps]
	if !ok || raw == nil {
		return false
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return false
	}
	var records map[string]models.AgentDeliveryHistoryGapRecord
	if err := json.Unmarshal(encoded, &records); err != nil {
		return false
	}
	return len(records) > 0
}

func projectRecoveryTurn(
	session *models.TaskSession,
	recovery models.AgentDeliveryRecovery,
) string {
	if recovery.Phase == models.AgentDeliveryRecoveryReconnecting ||
		recovery.Phase == models.AgentDeliveryRecoveryUncertain {
		return taskdto.RecoveryTurnUnknown
	}
	switch session.State {
	case models.TaskSessionStateCreated, models.TaskSessionStateStarting,
		models.TaskSessionStateRunning:
		return taskdto.RecoveryTurnRunning
	case models.TaskSessionStateFailed:
		return taskdto.RecoveryTurnFailed
	case models.TaskSessionStateCancelled:
		return taskdto.RecoveryTurnStopped
	}
	if _, paused := models.LoadOfflineBudgetPause(session.Metadata); paused {
		return taskdto.RecoveryTurnPaused
	}
	switch session.State {
	case models.TaskSessionStateWaitingForInput, models.TaskSessionStateIdle,
		models.TaskSessionStateCompleted:
		return taskdto.RecoveryTurnCompleted
	default:
		return taskdto.RecoveryTurnUnknown
	}
}

func isFreshPreAttachmentFailure(
	session *models.TaskSession,
	running *models.ExecutorRunning,
	recovery models.AgentDeliveryRecovery,
	hasRecovery bool,
	cursor *models.AgentDeliveryCursor,
	cursorMatches bool,
	cursorLookupKnown bool,
) bool {
	if !freshFailureSessionEligible(session, running) {
		return false
	}
	if !freshFailureDeliveryAbsent(recovery, hasRecovery, cursor, cursorMatches, cursorLookupKnown) {
		return false
	}
	if sessionHistoryGapRecords(session) {
		return false
	}
	lastError, hasLastError := models.LoadLastAgentError(session.Metadata)
	if hasLastError && hasNonFreshBootstrapRecoveryCause(lastError.Causes) {
		return false
	}
	if running == nil && session.AgentExecutionID == "" {
		return true
	}
	return freshInitialBootstrapError(lastError, hasLastError)
}

func freshFailureSessionEligible(session *models.TaskSession, running *models.ExecutorRunning) bool {
	if session == nil || session.State != models.TaskSessionStateFailed {
		return false
	}
	if running != nil && (runningStatusActive(running.Status) || strings.TrimSpace(running.ResumeToken) != "") {
		return false
	}
	return !sessionHasProviderSessionToken(session)
}

func freshFailureDeliveryAbsent(
	recovery models.AgentDeliveryRecovery,
	hasRecovery bool,
	cursor *models.AgentDeliveryCursor,
	cursorMatches bool,
	cursorLookupKnown bool,
) bool {
	if !cursorLookupKnown || cursor != nil || cursorMatches || hasRecovery {
		return false
	}
	return recovery.Revision == 0 && recovery.StreamID == "" && recovery.HistoryGap == nil
}

func freshInitialBootstrapError(lastError models.LastAgentError, hasLastError bool) bool {
	if !hasLastError || lastError.Phase != models.LaunchErrorPhaseBootstrap {
		return false
	}
	if lastError.Scope != "" && lastError.Scope != models.ErrorScopeSession {
		return false
	}
	for _, cause := range lastError.Causes {
		if cause.Operation == models.AgentErrorCauseOperationStart {
			return true
		}
	}
	return false
}

func hasNonFreshBootstrapRecoveryCause(causes []models.AgentErrorCause) bool {
	for _, cause := range causes {
		if cause.Operation == models.AgentErrorCauseOperationResume ||
			cause.Operation == models.AgentErrorCauseOperationRestoreWorkspace {
			return true
		}
	}
	return false
}

func recoverySafeAction(
	summary taskdto.RecoverySummaryDTO,
	connection string,
) string {
	if summary.WorkspaceLost {
		if connection == taskdto.RecoveryConnectionReconnecting {
			return taskdto.RecoveryActionNone
		}
		return taskdto.RecoveryActionStartFresh
	}
	if summary.SendBlocked {
		return taskdto.RecoveryActionStorage
	}
	if connection != taskdto.RecoveryConnectionStopped &&
		connection != taskdto.RecoveryConnectionDisconnected {
		return taskdto.RecoveryActionNone
	}
	if connection == taskdto.RecoveryConnectionStopped {
		return taskdto.RecoveryActionResume
	}
	return taskdto.RecoveryActionNone
}

func recoveryStorageBlocked(
	session *models.TaskSession,
	health *taskdto.RuntimeStorageHealthDTO,
) bool {
	// Capacity can be unknown after reconnect even while delivery writes succeed.
	if health != nil && (health.WritePressure || health.FailureStorage != nil) {
		return true
	}
	if session == nil {
		return false
	}
	lastError, ok := models.LoadLastAgentError(session.Metadata)
	if !ok || lastError.IsDismissed() {
		return false
	}
	for _, cause := range lastError.Causes {
		if cause.Operation == models.AgentErrorCauseOperationDelivery &&
			cause.Code == models.AgentErrorCauseCodeDeliveryStorage {
			return true
		}
	}
	return false
}

func confirmedRemoteResourceAbsent(session *models.TaskSession) (bool, string) {
	if session == nil || session.Metadata == nil {
		return false, ""
	}
	raw, ok := session.Metadata[models.SessionMetaKeyRemoteResourceAbsent]
	if !ok || raw == nil {
		return false, ""
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return false, ""
	}
	var marker struct {
		ExecutionID string `json:"execution_id"`
		Runtime     string `json:"runtime"`
	}
	if err := json.Unmarshal(encoded, &marker); err != nil {
		return false, ""
	}
	if marker.ExecutionID == "" || marker.ExecutionID != session.AgentExecutionID {
		return false, ""
	}
	return true, marker.Runtime
}

func recoveryBaseRevision(
	cursor *models.AgentDeliveryCursor,
	cursorMatches bool,
	recovery models.AgentDeliveryRecovery,
) uint64 {
	var base uint64 = 1
	if cursorMatches && cursor != nil {
		if cursor.ReceivedSequence > 0 {
			base = max(base, uint64(cursor.ReceivedSequence))
		}
		if cursor.ProjectedSequence > 0 {
			base = max(base, uint64(cursor.ProjectedSequence))
		}
	}
	if recovery.Revision > 0 {
		base = max(base, uint64(recovery.Revision))
	}
	return base
}

func recoverySummaryFingerprint(summary taskdto.RecoverySummaryDTO) string {
	copySummary := summary
	copySummary.Generation = 0
	copySummary.Revision = 0
	encoded, err := json.Marshal(copySummary)
	if err != nil {
		return fmt.Sprintf("%+v", copySummary)
	}
	return string(encoded)
}

func cloneRecoverySummary(summary taskdto.RecoverySummaryDTO) *taskdto.RecoverySummaryDTO {
	copySummary := summary
	if summary.LastConfirmedSyncAt != nil {
		at := *summary.LastConfirmedSyncAt
		copySummary.LastConfirmedSyncAt = &at
	}
	if summary.OfflineBudgetMinutes != nil {
		minutes := *summary.OfflineBudgetMinutes
		copySummary.OfflineBudgetMinutes = &minutes
	}
	if summary.LastProgressAt != nil {
		at := *summary.LastProgressAt
		copySummary.LastProgressAt = &at
	}
	return &copySummary
}

// RefreshRecoverySummary publishes one ordered update after a meaningful
// lifecycle progress transition. It is safe to call without an active request.
func (s *Service) RefreshRecoverySummary(sessionID string) {
	if s == nil || sessionID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s.publishRecoverySummary(ctx, sessionID)
}

func (s *Service) applyRecoverySummaryRevision(
	sessionID string,
	summary taskdto.RecoverySummaryDTO,
	baseRevision uint64,
) *taskdto.RecoverySummaryDTO {
	state := &s.remoteContinuity
	fingerprint := recoverySummaryFingerprint(summary)
	state.mu.Lock()
	defer state.mu.Unlock()
	summary.Generation = state.generation
	existing := state.sessions[sessionID]
	if existing == nil {
		summary.Revision = max(baseRevision, 1)
		state.sessions[sessionID] = &remoteContinuitySessionState{
			summary: summary, fingerprint: fingerprint,
		}
		return cloneRecoverySummary(summary)
	}
	if existing.fingerprint == fingerprint {
		summary.Revision = max(existing.summary.Revision, baseRevision)
		existing.summary = summary
		return cloneRecoverySummary(summary)
	}
	revision := existing.summary.Revision + 1
	if baseRevision > revision {
		revision = baseRevision
	}
	summary.Revision = revision
	existing.summary = summary
	existing.fingerprint = fingerprint
	return cloneRecoverySummary(summary)
}

// publishRecoverySummary emits one revisioned update after facts change. The
// gateway routes it only to subscribers of the authorized session.
func (s *Service) publishRecoverySummary(ctx context.Context, sessionID string) {
	if s == nil || s.eventBus == nil || s.repo == nil || sessionID == "" {
		return
	}
	if s.RecoverySummary(ctx, sessionID) == nil {
		return
	}
	state := &s.remoteContinuity
	state.mu.Lock()
	entry := state.sessions[sessionID]
	if entry == nil || entry.summary.Revision <= max(entry.publishingRevision, entry.publishedRevision) {
		state.mu.Unlock()
		return
	}
	payload := *cloneRecoverySummary(entry.summary)
	entry.publishingRevision = payload.Revision
	state.mu.Unlock()

	subject := events.BuildSessionRecoverySummarySubject(sessionID)
	err := s.eventBus.Publish(ctx, subject, bus.NewEvent(
		events.TaskSessionRecoverySummaryChanged, "orchestrator", payload,
	))
	state.mu.Lock()
	if entry.publishingRevision == payload.Revision {
		entry.publishingRevision = 0
	}
	if err == nil {
		entry.publishedRevision = max(entry.publishedRevision, payload.Revision)
	}
	state.mu.Unlock()
	if err != nil && s.logger != nil {
		s.logger.Warn("failed to publish session recovery summary",
			zap.String("session_id", sessionID), zap.Error(err))
	}
}
