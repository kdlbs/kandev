package lifecycle

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

type sessionNoticeProjector interface {
	ProjectSessionNoticeEvent(context.Context, *models.AgentDeliveryEvent, *models.AgentDeliveryEffect) (models.SessionNoticeProjection, error)
}

type sessionNoticeVisibilityProjector interface {
	ProjectSessionNoticeEventWithVisibility(
		context.Context,
		*models.AgentDeliveryEvent,
		*models.AgentDeliveryEffect,
		models.SessionNoticeVisibilityDecision,
	) (models.SessionNoticeProjection, error)
}

type sessionNoticeAttemptResolver interface {
	ResolveSessionNoticeAttempt(
		context.Context,
		string,
		string,
		string,
		string,
	) ([]models.SessionNotice, error)
}

// A provider may stop emitting its text fallback once notice support is
// advertised. Require the journal and the committed session projection.
func (m *Manager) sessionNoticeLaunchAllowed(streamID string) bool {
	if streamID == "" || m == nil || m.streamManager == nil {
		return false
	}
	_, ready := m.streamManager.deliveryRepository().(sessionNoticeProjector)
	return ready
}

func (sm *StreamManager) processSessionNotice(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctl.Client,
	projector sessionNoticeProjector,
	prepared preparedAgentEvent,
) error {
	decision := models.SessionNoticeVisibilityDecision{}
	if prepared.event.SessionNotice != nil && prepared.event.ParentToolCallID == "" {
		decision = execution.admitStartupModelNotice(
			prepared.event.SessionNotice.StartupModel,
			durableSessionNoticeAttemptID(prepared.durableEvent),
			prepared.event.OperationID,
			prepared.event.Recovered,
		)
	}
	projection, err := projectSessionNotice(ctx, projector, prepared, decision)
	if decision.Pending {
		settlement, ready := execution.finishStartupModelNoticeProjection(
			decision.Token, decision.AttemptKey, err == nil,
		)
		if ready {
			sm.resolveStartupModelNoticesWithRetry(ctx, execution, settlement)
		}
	}
	if err != nil {
		return fmt.Errorf("project session notice: %w", err)
	}
	if projection.Changed && sm.callbacks.OnSessionNotice != nil {
		sm.callbacks.OnSessionNotice(ctx, execution, projection.Notice)
	}
	if !prepared.skipAcknowledgement {
		sm.scheduleDurableDeliveryAck(execution, client, prepared.event)
	}
	return nil
}

func projectSessionNotice(
	ctx context.Context,
	projector sessionNoticeProjector,
	prepared preparedAgentEvent,
	decision models.SessionNoticeVisibilityDecision,
) (models.SessionNoticeProjection, error) {
	if (decision.Pending || decision.Suppress) && decision.AttemptKey != "" {
		if visibility, ok := projector.(sessionNoticeVisibilityProjector); ok {
			return visibility.ProjectSessionNoticeEventWithVisibility(
				ctx, prepared.durableEvent, prepared.deliveryEffect, decision,
			)
		}
	}
	return projector.ProjectSessionNoticeEvent(ctx, prepared.durableEvent, prepared.deliveryEffect)
}

// durableSessionNoticeAttemptID returns the lifecycle attempt that produced a
// durable notice. Live events may not carry it; replayed rows do.
func durableSessionNoticeAttemptID(event *models.AgentDeliveryEvent) string {
	if event == nil || len(event.Payload) == 0 {
		return ""
	}
	var payload agentctl.AgentEvent
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return ""
	}
	return payload.AttemptID
}

func firstNonEmptyModel(candidates ...string) string {
	for _, model := range candidates {
		if strings.TrimSpace(model) != "" {
			return strings.TrimSpace(model)
		}
	}
	return ""
}

// startupNoticeRequestedModel reduces the model-selection decision to the
// model this attempt actually requested. A fallback, variation, provider
// default or unsupported selection cannot prove a restored model.
func startupNoticeRequestedModel(initial string, decision ModelSelectionDecision) string {
	if !decision.SetModelCalled {
		return initial
	}
	if decision.Outcome == ModelSelectionOutcomeApplied {
		return decision.EffectiveModel
	}
	return ""
}

// startupModelProofFromState accepts only authoritative, non-display model
// observations. It rejects optimistic writes, catalogs, old snapshots and
// states that predate the applied selection.
func startupModelProofFromState(state *CachedModelState, minGeneration uint64) startupModelProof {
	if state == nil || state.ConfigOptionsDisplayOnly {
		return startupModelProof{}
	}
	model := strings.TrimSpace(state.CurrentModelID)
	if model == "" {
		return startupModelProof{}
	}
	switch state.ConfigSource {
	case streams.ConfigOptionsSourceProviderResponse, streams.ConfigOptionsSourceProviderUpdate:
	default:
		return startupModelProof{}
	}
	if state.SessionSettingsGeneration != 0 && minGeneration != 0 &&
		state.SessionSettingsGeneration < minGeneration {
		return startupModelProof{}
	}
	return startupModelProof{model: model, generation: state.SessionSettingsGeneration, valid: true}
}

func startupModelProofFromSelection(selection startupModelSelection) startupModelProof {
	if !selection.configuration.Confirmed {
		return startupModelProof{}
	}
	model := strings.TrimSpace(selection.configuration.Effective)
	if model == "" {
		return startupModelProof{}
	}
	generation := uint64(0)
	if state := selection.configuration.ModelState; state != nil {
		if state.ConfigOptionsDisplayOnly {
			return startupModelProof{}
		}
		generation = state.SessionSettingsGeneration
	}
	return startupModelProof{model: model, generation: generation, valid: true}
}

// startupNoticeProof merges the correlated setter response with a later
// settled snapshot. A newer conflicting snapshot invalidates the proof; a
// stale or display-only snapshot is ignored.
func startupNoticeProof(
	selection startupModelSelection,
	settled *CachedModelState,
	settledAuthoritative bool,
) startupModelProof {
	earlier := startupModelProofFromSelection(selection)
	later := startupModelProof{}
	if settledAuthoritative {
		later = startupModelProofFromState(settled, selection.previousGeneration)
	}
	return mergeStartupModelProofs(earlier, later)
}

func mergeStartupModelProofs(earlier, later startupModelProof) startupModelProof {
	switch {
	case earlier.valid && later.valid:
		if earlier.model != later.model {
			if earlier.generation != 0 && later.generation != 0 &&
				later.generation < earlier.generation {
				return earlier
			}
			return startupModelProof{}
		}
		if later.generation != 0 &&
			(earlier.generation == 0 || later.generation >= earlier.generation) {
			return later
		}
		return earlier
	case later.valid:
		return later
	default:
		return earlier
	}
}

func startupNoticeOperationContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
}

func (sm *SessionManager) settleStartupModelNotices(
	ctx context.Context,
	execution *AgentExecution,
	token uint64,
	proof startupModelProof,
) {
	if sm == nil || sm.streamManager == nil || execution == nil {
		return
	}
	settlement, ready := execution.settleStartupModelNoticeWindow(token, proof)
	if !ready {
		return
	}
	sm.streamManager.resolveStartupModelNoticesWithRetry(ctx, execution, settlement)
}

func (sm *SessionManager) closeStartupModelNotices(
	ctx context.Context,
	execution *AgentExecution,
	token uint64,
) {
	if sm == nil || sm.streamManager == nil || execution == nil {
		return
	}
	settlement, ready := execution.closeStartupModelNoticeWindow(token)
	if !ready {
		return
	}
	sm.streamManager.resolveStartupModelNoticesWithRetry(ctx, execution, settlement)
}

// settleStartupModelNotices applies the deferred configuration settlement
// observed by the lifecycle event path.
func (m *Manager) settleStartupModelNotices(execution *AgentExecution, proof startupModelProof) {
	if m == nil || m.sessionManager == nil || execution == nil {
		return
	}
	m.sessionManager.settleStartupModelNotices(
		context.Background(), execution, execution.currentStartupNoticeToken(), proof,
	)
}

// releaseStartupModelNotices exposes accepted pending warnings when an
// execution is removed before its normal close boundary.
func (m *Manager) releaseStartupModelNotices(execution *AgentExecution) {
	if m == nil || m.sessionManager == nil || execution == nil {
		return
	}
	ctx, cancel := startupNoticeOperationContext(context.Background())
	defer cancel()
	m.sessionManager.closeStartupModelNotices(ctx, execution, execution.currentStartupNoticeToken())
}

// resolveStartupModelNoticesWithRetry resolves committed pending rows and
// keeps retrying with an independent context when the write fails. The retry
// protects notices whose last projection or close raced a transient failure.
func (sm *StreamManager) resolveStartupModelNoticesWithRetry(
	ctx context.Context,
	execution *AgentExecution,
	settlement startupModelNoticeSettlement,
) {
	if sm == nil || execution == nil || settlement.attemptKey == "" {
		return
	}
	if !settlement.hasPending {
		execution.markStartupModelNoticeResolved(settlement)
		return
	}
	resolveCtx, cancel := startupNoticeOperationContext(ctx)
	err := sm.resolveStartupModelNoticeAttempt(resolveCtx, execution, settlement)
	cancel()
	if err == nil {
		return
	}
	sm.scheduleStartupNoticeRetry(execution, settlement)
}

func (sm *StreamManager) scheduleStartupNoticeRetry(
	execution *AgentExecution,
	settlement startupModelNoticeSettlement,
) {
	key := fmt.Sprintf("%s|%d|%s", execution.SessionID, settlement.token, settlement.attemptKey)
	sm.startupNoticeRetryMu.Lock()
	if sm.startupNoticeRetries == nil {
		sm.startupNoticeRetries = make(map[string]struct{})
	}
	if _, running := sm.startupNoticeRetries[key]; running {
		sm.startupNoticeRetryMu.Unlock()
		return
	}
	sm.startupNoticeRetries[key] = struct{}{}
	delays := sm.startupNoticeRetryDelays
	if len(delays) == 0 {
		delays = defaultStartupNoticeRetryDelays
	}
	sm.startupNoticeRetryMu.Unlock()
	sm.logger.Warn("failed to resolve startup model notice; retrying",
		zap.String("session_id", execution.SessionID))
	started := sm.start(func() {
		sm.runStartupNoticeRetry(execution, settlement, key, delays)
	})
	if !started {
		sm.startupNoticeRetryMu.Lock()
		delete(sm.startupNoticeRetries, key)
		sm.startupNoticeRetryMu.Unlock()
	}
}

func (sm *StreamManager) runStartupNoticeRetry(
	execution *AgentExecution,
	settlement startupModelNoticeSettlement,
	key string,
	delays []time.Duration,
) {
	defer func() {
		sm.startupNoticeRetryMu.Lock()
		delete(sm.startupNoticeRetries, key)
		sm.startupNoticeRetryMu.Unlock()
	}()
	for _, delay := range delays {
		if !sm.sleepOrStop(delay) {
			return
		}
		if sm.retryStartupModelNoticeResolution(execution, settlement) {
			return
		}
	}
	interval := sm.startupNoticeRetryInterval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	sm.logger.Warn("startup model notice retries exhausted; continuing periodic recovery",
		zap.String("session_id", execution.SessionID),
		zap.Duration("interval", interval))
	for {
		if !sm.sleepOrStop(interval) {
			return
		}
		if sm.retryStartupModelNoticeResolution(execution, settlement) {
			return
		}
	}
}

func (sm *StreamManager) retryStartupModelNoticeResolution(
	execution *AgentExecution,
	settlement startupModelNoticeSettlement,
) bool {
	retryCtx, cancel := startupNoticeOperationContext(context.Background())
	err := sm.resolveStartupModelNoticeAttempt(retryCtx, execution, settlement)
	cancel()
	return err == nil
}

var defaultStartupNoticeRetryDelays = []time.Duration{
	100 * time.Millisecond,
	250 * time.Millisecond,
	500 * time.Millisecond,
	time.Second,
	2 * time.Second,
}

// resolveStartupModelNoticeAttempt resolves every pending row for one attempt
// and publishes the occurrences that became visible. Suppressed rows stay
// absent; the update itself is idempotent.
func (sm *StreamManager) resolveStartupModelNoticeAttempt(
	ctx context.Context,
	execution *AgentExecution,
	settlement startupModelNoticeSettlement,
) error {
	if sm == nil || execution == nil || settlement.attemptKey == "" {
		return nil
	}
	resolver, ok := sm.deliveryRepository().(sessionNoticeAttemptResolver)
	if !ok {
		execution.markStartupModelNoticeResolved(settlement)
		return nil
	}
	notices, err := resolver.ResolveSessionNoticeAttempt(
		ctx, execution.SessionID, settlement.attemptKey,
		settlement.requestedModel, settlement.confirmedModel,
	)
	if err != nil {
		return fmt.Errorf("resolve startup model notice: %w", err)
	}
	execution.markStartupModelNoticeResolved(settlement)
	for index := range notices {
		notices[index].StartupModel = nil
		if sm.callbacks.OnSessionNotice != nil {
			sm.callbacks.OnSessionNotice(ctx, execution, notices[index])
		}
	}
	return nil
}

func (m *Manager) publishSessionNotice(ctx context.Context, execution *AgentExecution, notice models.SessionNotice) {
	if m.eventBus == nil || execution.TaskID == "" || execution.SessionID == "" {
		return
	}
	// Startup-model evidence is internal lifecycle input and never part of the
	// browser-facing presentation.
	notice.StartupModel = nil
	payload := map[string]any{
		"task_id": execution.TaskID, "session_id": execution.SessionID, "notice": notice,
	}
	subject := events.BuildSessionNoticeSubject(execution.SessionID)
	if err := m.eventBus.Publish(ctx, subject, bus.NewEvent(events.SessionNoticeChanged, "agent-lifecycle", payload)); err != nil {
		m.logger.Warn("failed to publish session notice", zap.String("session_id", execution.SessionID), zap.Error(err))
	}
}
