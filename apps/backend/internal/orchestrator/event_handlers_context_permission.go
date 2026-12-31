package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
)

// handleContextWindowUpdated handles context window updates and persists them to session metadata
func (s *Service) handleContextWindowUpdated(ctx context.Context, data watcher.ContextWindowData) {
	s.logger.Debug("handling context window update",
		zap.String("task_id", data.TaskID),
		zap.String("session_id", data.TaskSessionID),
		zap.Int64("size", data.ContextWindowSize),
		zap.Int64("used", data.ContextWindowUsed))

	if data.TaskSessionID == "" {
		s.logger.Debug("missing session_id for context window update",
			zap.String("task_id", data.TaskID))
		return
	}
	generation := s.captureContextWindowGeneration(data.TaskSessionID)

	size, remaining, efficiency, source, ok := s.resolveContextWindowValues(ctx, data)
	if !ok {
		return
	}

	contextWindowData := map[string]interface{}{
		"source":                        source,
		"compaction_inference_disabled": data.CompactionInferenceDisabled,
	}
	switch data.ContextWindowState {
	case streams.ContextWindowStateSizeUnknown:
		contextWindowData["state"] = streams.ContextWindowStateSizeUnknown
	case streams.ContextWindowStateUsedUnknown:
		contextWindowData["state"] = streams.ContextWindowStateUsedUnknown
		contextWindowData["size"] = size
	case streams.ContextWindowStateKnown:
		contextWindowData["state"] = streams.ContextWindowStateKnown
		contextWindowData["size"] = size
		contextWindowData["used"] = data.ContextWindowUsed
		contextWindowData["remaining"] = remaining
		contextWindowData["efficiency"] = efficiency
	default:
		contextWindowData["size"] = size
		contextWindowData["used"] = data.ContextWindowUsed
		contextWindowData["remaining"] = remaining
		contextWindowData["efficiency"] = efficiency
	}
	if data.PluginObservation {
		contextWindowData["plugin_observation"] = true
	}

	// Persist synchronously using json_set to atomically set one key without
	// clobbering other metadata keys (plan_mode, prepare_result). The watcher
	// delivers updates in arrival order; keeping persistence in this callback
	// preserves that order instead of letting independent goroutines reorder
	// samples and produce an incorrect compaction count.
	persisted, err := s.persistAndPublishContextWindowUpdate(
		context.Background(), data.TaskID, data.TaskSessionID, generation, contextWindowData,
		data.CompactionInferenceDisabled && !data.CopilotNativeSessionEvents,
	)
	switch {
	case err != nil:
		s.logger.Error("failed to update session with context window",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.TaskSessionID),
			zap.Error(err))
	case !persisted:
		s.logger.Debug("discarded stale context window update after reset",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.TaskSessionID))
	default:
		s.logger.Debug("persisted context window to session",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.TaskSessionID))
	}
}

// compactionAvailabilitySetter is implemented by the task repository that owns
// the native compaction reporting metadata. Kept optional so lightweight
// orchestrator test doubles do not need to implement it.
type compactionAvailabilitySetter interface {
	SetSessionCompactionAvailability(
		ctx context.Context,
		sessionID string,
		availability string,
		coverage string,
	) (*streams.ContextCompactionReporting, error)
}

func (s *Service) persistAndPublishContextWindowUpdate(
	ctx context.Context,
	taskID, sessionID string,
	generation uint64,
	contextWindowData map[string]interface{},
	nativeCountingUnavailable bool,
) (bool, error) {
	persisted, count, err := s.persistContextWindowUpdate(ctx, sessionID, generation, contextWindowData)
	if !persisted || err != nil || s.eventBus == nil {
		return persisted, err
	}
	if !s.contextWindowGenerationCurrent(sessionID, generation) {
		return false, nil
	}
	session, readErr := s.repo.GetTaskSession(ctx, sessionID)
	if readErr != nil || session == nil {
		s.logger.Warn("cannot publish context window metadata without the authoritative session",
			zap.String("session_id", sessionID),
			zap.Error(readErr))
		return true, readErr
	}
	metadata := map[string]interface{}{
		contextWindowMetadataKey:                    contextWindowData,
		models.SessionMetaKeyContextCompactionCount: count,
	}
	if reporting, ok := session.Metadata[models.SessionMetaKeyContextCompactionReporting]; ok {
		metadata[models.SessionMetaKeyContextCompactionReporting] = reporting
	}
	if nativeCountingUnavailable &&
		!compactionReportingUnavailablePartial(compactionReportingFromMetadata(session.Metadata)) {
		if setter, ok := s.repo.(compactionAvailabilitySetter); ok {
			reporting, reportErr := setter.SetSessionCompactionAvailability(
				ctx, sessionID,
				streams.ContextCompactionAvailabilityUnavailable,
				streams.ContextCompactionCoveragePartial,
			)
			if reportErr != nil {
				s.logger.Warn("failed to persist unavailable compaction reporting",
					zap.String("session_id", sessionID),
					zap.Error(reportErr))
			} else if reporting != nil {
				metadata[models.SessionMetaKeyContextCompactionReporting] = reporting
			}
		}
	}
	eventData := map[string]interface{}{
		"task_id":    taskID,
		"session_id": sessionID,
		"metadata":   metadata,
	}
	if !session.UpdatedAt.IsZero() {
		eventData["updated_at"] = session.UpdatedAt.Format(time.RFC3339Nano)
	}
	_ = s.eventBus.Publish(ctx, events.TaskSessionStateChanged, bus.NewEvent(
		events.TaskSessionStateChanged,
		"orchestrator",
		eventData,
	))
	return true, nil
}

func (s *Service) resolveContextWindowValues(ctx context.Context, data watcher.ContextWindowData) (int64, int64, float64, string, bool) {
	switch data.ContextWindowState {
	case streams.ContextWindowStateSizeUnknown:
		return 0, 0, 0, contextWindowSourceACP, true
	case streams.ContextWindowStateUsedUnknown, streams.ContextWindowStateKnown:
		if data.ContextWindowSize > 0 {
			return data.ContextWindowSize, data.ContextWindowRemaining, data.ContextEfficiency, contextWindowSourceACP, true
		}
		if data.ContextWindowState == streams.ContextWindowStateUsedUnknown {
			return data.ContextWindowSize, 0, 0, contextWindowSourceACP, true
		}
	}
	if data.ContextWindowSize > 0 {
		return data.ContextWindowSize, data.ContextWindowRemaining, data.ContextEfficiency, contextWindowSourceACP, true
	}
	lookup := s.currentModelInfoLookup()
	if lookup == nil {
		return 0, 0, 0, "", false
	}
	modelID := s.currentRuntimeModel(ctx, data.TaskSessionID)
	if modelID == "" {
		return 0, 0, 0, "", false
	}
	info, ok := lookup.LookupModelInfo(ctx, modelID)
	if !ok || info.ContextWindow <= 0 {
		return 0, 0, 0, "", false
	}
	remaining := info.ContextWindow - data.ContextWindowUsed
	if remaining < 0 {
		remaining = 0
	}
	efficiency := float64(data.ContextWindowUsed) / float64(info.ContextWindow) * 100
	return info.ContextWindow, remaining, efficiency, "api", true
}

const contextWindowSourceACP = "acp"

func (s *Service) currentRuntimeModel(ctx context.Context, sessionID string) string {
	if model, ok := s.runtimeModelBySession.Load(sessionID); ok {
		if modelID, _ := model.(string); modelID != "" {
			return modelID
		}
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return ""
	}
	if cfg, ok := models.LoadSessionRuntimeConfig(session.Metadata); ok && cfg.Model != "" {
		return cfg.Model
	}
	if session.AgentProfileSnapshot != nil {
		if model, ok := session.AgentProfileSnapshot["model"].(string); ok {
			return model
		}
	}
	return ""
}

// handlePermissionRequest handles permission request events and saves as message
func (s *Service) handlePermissionRequest(ctx context.Context, data watcher.PermissionRequestData) {
	s.logger.Debug("handling permission request",
		zap.String("task_id", data.TaskID),
		zap.String("pending_id", data.PendingID),
		zap.String("title", data.Title))

	defer s.refreshCommands(ctx, data.TaskSessionID, "input")
	if !permissionRequestCanBeHandled(data) {
		return
	}
	if data.TaskSessionID == "" {
		s.logger.Warn("missing session_id for permission_request",
			zap.String("task_id", data.TaskID),
			zap.String("pending_id", data.PendingID))
		return
	}
	s.processPermissionRequest(ctx, data)
}

func (s *Service) processPermissionRequest(ctx context.Context, data watcher.PermissionRequestData) {
	// New agentctl instances leave the request pending until the backend has
	// claimed its durable decision. Older instances can still send a record of
	// an approval they already delivered.
	autoCandidate := data.AutoApprovedOptionID != "" && data.AutoApprovalPending
	autoApproved := data.AutoApprovedOptionID != "" && !autoCandidate
	var decision *models.PermissionDecision
	if autoApproved {
		decision = permissionDecisionFromEvent(data)
	}
	if !autoApproved && !autoCandidate {
		s.setSessionWaitingForInput(ctx, data.TaskID, data.TaskSessionID)
	}

	presentation := models.PermissionPresentationInteractive
	if autoCandidate {
		presentation = models.PermissionPresentationAutomatic
	}
	turnID, permissionStored := s.persistPermissionRequestMessage(ctx, data, decision, presentation)
	if !permissionStored && (autoCandidate || autoApproved) {
		if autoCandidate {
			s.setSessionWaitingForInput(ctx, data.TaskID, data.TaskSessionID)
		}
		return
	}

	if s.resolveAutomaticPermissionRequest(ctx, data, autoCandidate, autoApproved) {
		return
	}

	if permissionStored && s.unattendedPermissionHandler != nil {
		s.unattendedPermissionHandler(ctx, data.TaskID, data.TaskSessionID, data.PendingID, turnID)
	}

	// Automation tasks are hidden from the kanban, so there is no UI for the
	// user to answer a permission prompt. Auto-reject and mark the run failed
	// so the failure shows up in the automation's Recent Runs.
	s.failAutomationRunOnPermission(ctx, data)
}

func (s *Service) resolveAutomaticPermissionRequest(
	ctx context.Context,
	data watcher.PermissionRequestData,
	autoCandidate, autoApproved bool,
) bool {
	if !autoCandidate {
		return autoApproved
	}
	if _, err := s.ResolveAgentPermission(ctx, ResolveAgentPermissionRequest{
		TaskID: data.TaskID, SessionID: data.TaskSessionID,
		RequestID: data.RequestID, PendingID: data.PendingID,
		OptionID: data.AutoApprovedOptionID, Source: models.PermissionSourceAutoApprove,
		AutomaticOnly: true,
	}); err != nil {
		s.handleAutomaticPermissionFailure(ctx, data, err)
	}
	return true
}

// persistPermissionRequestMessage writes the initial transcript row with its
// presentation intent before any resolution claim or provider delivery. The
// automatic candidate retries storage because the first row is the only place
// its non-interactive presentation can be observed before resolution. It
// returns the turn that owns the stored row.
func (s *Service) persistPermissionRequestMessage(
	ctx context.Context,
	data watcher.PermissionRequestData,
	decision *models.PermissionDecision,
	presentation models.PermissionPresentation,
) (string, bool) {
	options := models.PermissionRequestMessageOptions{
		Decision: decision, Presentation: presentation, ParentToolCallID: data.ParentToolCallID,
	}
	if s.messageCreator == nil {
		if presentation == models.PermissionPresentationAutomatic || decision != nil {
			s.logger.Error("cannot persist automatic permission decision without a message creator",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.TaskSessionID),
				zap.String("request_id", data.RequestID),
				zap.String("pending_id", data.PendingID))
		}
		return "", false
	}

	turnID, originErr := s.permissionRequestTurnID(ctx, data)
	if originErr != nil {
		s.logger.Error("failed to establish permission request turn origin",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.TaskSessionID),
			zap.String("pending_id", data.PendingID),
			zap.Error(originErr))
		return "", false
	}
	attempts := 0
	var err error
permissionWrite:
	for attempt := 1; attempt <= automaticPermissionMessageWriteMaxAttempts; attempt++ {
		attempts = attempt
		_, err = s.messageCreator.CreatePermissionRequestMessage(
			ctx,
			data.TaskID,
			data.TaskSessionID,
			data.RequestID,
			data.PendingID,
			data.ToolCallID,
			data.Title,
			turnID,
			data.Options,
			data.ActionType,
			data.ActionDetails,
			options,
		)
		if err == nil || (presentation != models.PermissionPresentationAutomatic && decision == nil) || attempts == automaticPermissionMessageWriteMaxAttempts {
			break
		}
		timer := time.NewTimer(100 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			err = ctx.Err()
			break permissionWrite
		case <-timer.C:
		}
	}
	if err != nil {
		message := "failed to create permission request message"
		fields := []zap.Field{
			zap.String("task_id", data.TaskID),
			zap.String("pending_id", data.PendingID),
			zap.Error(err),
		}
		if decision != nil {
			message = "failed to persist automatic permission decision"
			fields = append(fields,
				zap.Int("attempts", attempts),
				zap.String("option_id", decision.OptionID),
				zap.String("option_kind", decision.OptionKind),
				zap.String("source", decision.Source),
			)
		}
		s.logger.Error(message, fields...)
		return "", false
	}
	s.logger.Debug("created permission request message",
		zap.String("task_id", data.TaskID),
		zap.String("pending_id", data.PendingID))
	return turnID, true
}

type currentConversationTurnReader interface {
	CurrentClarificationTurnID(ctx context.Context, sessionID string) (string, error)
}

// permissionRequestTurnID selects the turn that owns a permission row. A
// background subagent can ask while the foreground is idle, when no idle
// boundary would settle a new turn. Its row joins the session's current turn,
// completed or not, which is where pending actions are read from.
func (s *Service) permissionRequestTurnID(ctx context.Context, data watcher.PermissionRequestData) (string, error) {
	if data.Background && !s.sessionHasForegroundTurn(ctx, data.TaskSessionID) {
		if turnID, err := s.currentConversationTurnID(ctx, data.TaskSessionID); err != nil || turnID != "" {
			return turnID, err
		}
	}
	return s.getActiveTurnIDForOrigin(ctx, data.TaskSessionID, data.DeliveryStreamID, data.DeliverySequence, data.EventTime)
}

func (s *Service) currentConversationTurnID(ctx context.Context, sessionID string) (string, error) {
	reader, ok := s.repo.(currentConversationTurnReader)
	if !ok {
		return "", nil
	}
	return reader.CurrentClarificationTurnID(ctx, sessionID)
}

// sessionHasForegroundTurn reports whether a turn is open or reserved. An
// unreadable turn counts as open so callers keep the foreground behavior.
func (s *Service) sessionHasForegroundTurn(ctx context.Context, sessionID string) bool {
	if s.turnService == nil || s.reservedPromptTurnID(sessionID) != "" {
		return true
	}
	turnID, err := s.peekActiveTurnID(ctx, sessionID)
	return err != nil || turnID != ""
}

// handleAutomaticPermissionFailure settles the presentation of a failed
// automatic decision. Only a verified live, unclaimed request becomes
// interactive; a dispatch claim or uncertain delivery keeps its replay barrier
// and shows non-actionable feedback instead of a second answer.
func (s *Service) handleAutomaticPermissionFailure(
	ctx context.Context,
	data watcher.PermissionRequestData,
	resolveErr error,
) {
	s.logger.Error("failed to resolve automatic permission decision",
		zap.String("task_id", data.TaskID),
		zap.String("pending_id", data.PendingID),
		zap.Error(resolveErr))

	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), automaticPermissionCleanupTimeout)
	defer cancel()

	switch {
	case errors.Is(resolveErr, ErrPermissionResolutionInProgress),
		errors.Is(resolveErr, ErrPermissionAlreadyResolved):
		// A competing resolver owns the outcome; do not reverse it.
		return
	case errors.Is(resolveErr, ErrPermissionDeliveryFailed),
		errors.Is(resolveErr, ErrPermissionFinalizationFailed):
		s.settleAutomaticPermissionUnavailable(cleanupCtx, data)
	case errors.Is(resolveErr, ErrPermissionNotFound),
		errors.Is(resolveErr, ErrPermissionStale),
		errors.Is(resolveErr, ErrPermissionTaskOrSessionNotFound):
		// The request was withdrawn or replaced. Keep it unanswerable, but do
		// not leave an automatic row hidden without an explanation.
		s.settleAutomaticPermissionUnavailable(cleanupCtx, data)
	default:
		if s.promoteAutomaticPermissionToInteractive(cleanupCtx, data) {
			s.setSessionWaitingForInput(cleanupCtx, data.TaskID, data.TaskSessionID)
			return
		}
		s.settleAutomaticPermissionUnavailable(cleanupCtx, data)
	}
	s.setSessionWaitingForInput(cleanupCtx, data.TaskID, data.TaskSessionID)
}

// promoteAutomaticPermissionToInteractive exposes an automatic candidate to a
// person only while the exact live request is still pending and its durable row
// still has no resolution claim. The identity-qualified update defeats a
// concurrent claim or replacement.
func (s *Service) promoteAutomaticPermissionToInteractive(
	ctx context.Context,
	data watcher.PermissionRequestData,
) bool {
	if !s.livePermissionStillPending(ctx, data) {
		return false
	}
	_, updated, err := s.updateAutomaticPermissionPresentation(
		ctx, data, models.PermissionPresentationInteractive, true,
	)
	return err == nil && updated
}

// settleAutomaticPermissionUnavailable closes a failed automatic attempt with
// non-actionable feedback. An active competing resolver or a terminal outcome
// keeps ownership. A claim written by this automatic attempt (for example when
// its post-claim read failed) does not reopen the request, but also must not
// leave the row hidden as automatic indefinitely.
func (s *Service) settleAutomaticPermissionUnavailable(
	ctx context.Context,
	data watcher.PermissionRequestData,
) {
	audit, err := s.automaticPermissionAudit(ctx, data)
	if err != nil {
		s.logger.Warn("failed to read permission resolution audit while settling failure",
			zap.String("task_id", data.TaskID), zap.String("pending_id", data.PendingID), zap.Error(err))
	}
	if automaticAttemptOwnedElsewhere(audit) {
		return
	}
	requireUnclaimed := audit == nil || audit.ClaimID == ""
	if _, updated, updateErr := s.updateAutomaticPermissionPresentation(
		ctx, data, models.PermissionPresentationUnavailable, requireUnclaimed,
	); updateErr == nil && updated {
		return
	}
	// A claim may have appeared between the audit read and the update. Re-read
	// once so our own automatic claim can still settle to unavailable, while a
	// competing resolver or terminal outcome keeps its result.
	audit, err = s.automaticPermissionAudit(ctx, data)
	if err != nil || automaticAttemptOwnedElsewhere(audit) {
		return
	}
	if audit != nil && audit.ClaimID != "" {
		_, _, _ = s.updateAutomaticPermissionPresentation(
			ctx, data, models.PermissionPresentationUnavailable, false,
		)
	}
}

func (s *Service) automaticPermissionAudit(
	ctx context.Context,
	data watcher.PermissionRequestData,
) (*models.PermissionResolutionAudit, error) {
	if s.messageCreator == nil {
		return nil, nil
	}
	return s.messageCreator.GetPermissionResolutionAudit(
		ctx, data.TaskID, data.TaskSessionID, data.RequestID, data.PendingID,
	)
}

// automaticAttemptOwnedElsewhere reports whether another resolver or a terminal
// decision already owns the request. A dispatching claim from this automatic
// attempt is not competing ownership.
func automaticAttemptOwnedElsewhere(audit *models.PermissionResolutionAudit) bool {
	if audit == nil {
		return false
	}
	if audit.Result == models.PermissionResolutionAccepted {
		return true
	}
	return audit.Result == models.PermissionResolutionDispatching &&
		audit.Source != models.PermissionSourceAutoApprove
}

func (s *Service) livePermissionStillPending(ctx context.Context, data watcher.PermissionRequestData) bool {
	permissions, err := s.ListPendingAgentPermissions(ctx, data.TaskID, data.TaskSessionID)
	if err != nil {
		return false
	}
	for _, permission := range permissions {
		if permission.RequestID == data.RequestID && permission.PendingID == data.PendingID {
			return true
		}
	}
	return false
}

func (s *Service) updateAutomaticPermissionPresentation(
	ctx context.Context,
	data watcher.PermissionRequestData,
	presentation models.PermissionPresentation,
	requireUnclaimed bool,
) (*models.Message, bool, error) {
	if s.messageCreator == nil {
		return nil, false, ErrPermissionAuditFailed
	}
	return s.messageCreator.UpdatePermissionPresentation(ctx, models.PermissionPresentationUpdate{
		TaskID:              data.TaskID,
		SessionID:           data.TaskSessionID,
		RequestID:           data.RequestID,
		PendingID:           data.PendingID,
		Presentation:        presentation,
		RequirePresentation: models.PermissionPresentationAutomatic,
		RequireUnclaimed:    requireUnclaimed,
	})
}

func permissionDecisionFromEvent(data watcher.PermissionRequestData) *models.PermissionDecision {
	kind := data.AutoApprovedOptionKind
	if kind == "" {
		for _, option := range data.Options {
			optionID, _ := option["option_id"].(string)
			optionKind, _ := option["kind"].(string)
			if optionID == data.AutoApprovedOptionID {
				kind = optionKind
				break
			}
		}
	}
	source := data.AutoApprovalSource
	if source == "" {
		source = streams.PermissionDecisionSourceAutoApprove
	}
	return &models.PermissionDecision{
		OptionID:   data.AutoApprovedOptionID,
		OptionKind: kind,
		Source:     source,
	}
}

// failAutomationRunOnPermission checks whether the permission request belongs
// to an automation task and, if so, rejects the prompt and marks the
// corresponding automation_run row as failed.
func (s *Service) failAutomationRunOnPermission(ctx context.Context, data watcher.PermissionRequestData) {
	if s.automationService == nil || data.TaskID == "" || data.HumanInput {
		return
	}
	task, err := s.repo.GetTask(ctx, data.TaskID)
	if err != nil || task == nil {
		return
	}
	// Keyed on origin alone — automation tasks are no longer ephemeral, and a
	// prompt nobody can answer would otherwise hang the run at task_created
	// forever, holding a max_concurrent_runs slot.
	if task.Origin != models.TaskOriginAutomationRun {
		return
	}

	// Use rejected=true so the backend persists "rejected" status. cancelled is
	// also true here because the session is going to be marked failed anyway.
	if err := s.cancelAgentPermission(ctx, ResolveAgentPermissionRequest{
		TaskID: data.TaskID, SessionID: data.TaskSessionID, RequestID: data.RequestID,
		PendingID: data.PendingID, Source: models.PermissionSourceAutomation,
	}); err != nil {
		s.logger.Warn("failed to auto-reject permission for automation run",
			zap.String("task_id", data.TaskID),
			zap.String("pending_id", data.PendingID),
			zap.Error(err))
	}

	errMsg := fmt.Sprintf("permission required: %s; automation runs cannot answer prompts", data.Title)
	s.markAutomationRunTerminal(ctx, data.TaskID, false, errMsg)
}
