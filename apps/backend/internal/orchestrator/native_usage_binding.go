package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

// nativeUsageStreamData is the allow-listed subset of stream event data
// retained for native usage attribution and bounded pending recovery.
type nativeUsageStreamData struct {
	ACPSessionID     string                          `json:"acp_session_id,omitempty"`
	OperationID      string                          `json:"operation_id,omitempty"`
	TurnID           string                          `json:"turn_id,omitempty"`
	CurrentModelID   string                          `json:"current_model_id,omitempty"`
	ParentToolCallID string                          `json:"parent_tool_call_id,omitempty"`
	PromptGeneration uint64                          `json:"prompt_generation,omitempty"`
	Usage            *streams.PromptUsage            `json:"usage,omitempty"`
	UsageObservation *streams.NativeUsageObservation `json:"usage_observation,omitempty"`
}

type nativeUsageStreamFrame struct {
	TaskID      string
	SessionID   string
	ExecutionID string
	AgentID     string
	AgentType   string
	Data        *nativeUsageStreamData
}

const (
	nativeUsagePendingScopeLimit = 32
	nativeUsagePendingTotalLimit = 256
	nativeUsagePendingByteLimit  = 1 << 20
	nativeUsagePendingTTL        = 5 * time.Minute
)

type nativeUsageBindingStore interface {
	UpsertTaskUsageTurnBinding(ctx context.Context, binding *models.TaskUsageTurnBinding) error
	FindTaskUsageTurnBinding(ctx context.Context, taskID, sessionID, providerThreadID, providerTurnID string) (*models.TaskUsageTurnBinding, error)
}

type nativeUsagePendingStore interface {
	SaveTaskUsagePendingObservation(ctx context.Context, pendingID, scopeKey, taskID, sessionID string, payload []byte, expiresAt time.Time) error
	DeleteTaskUsagePendingObservation(ctx context.Context, pendingID string) error
	RecordTaskUsageGap(ctx context.Context, event *models.TaskUsageEvent, reason string) (*models.TaskUsageAcceptance, error)
}

type pendingNativeUsageObservation struct {
	ID        string
	ScopeKey  string
	TaskID    string
	SessionID string
	Payload   *nativeUsageStreamFrame
	Bytes     int
	CreatedAt time.Time
	ExpiresAt time.Time
}

func (s *Service) bindingStore() nativeUsageBindingStore {
	if s == nil || s.repo == nil {
		return nil
	}
	store, _ := s.repo.(nativeUsageBindingStore)
	return store
}

func (s *Service) pendingStore() nativeUsagePendingStore {
	if s == nil || s.repo == nil {
		return nil
	}
	store, _ := s.repo.(nativeUsagePendingStore)
	return store
}

// persistNativeUsageBinding records the immutable dispatch/start binding for a
// validated native provider turn. It never replaces an established binding.
//
//nolint:cyclop // Dispatch binding resolution validates ownership, turn, model, and workflow fields together.
func (s *Service) persistNativeUsageBindingFrame(ctx context.Context, payload *nativeUsageStreamFrame) {
	if payload == nil || payload.Data == nil || payload.SessionID == "" || payload.TaskID == "" {
		return
	}
	store := s.bindingStore()
	if store == nil {
		return
	}
	providerThreadID := payload.Data.ACPSessionID
	providerTurnID := payload.Data.OperationID
	if providerThreadID == "" || providerTurnID == "" {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, payload.SessionID)
	if err != nil || session == nil || session.TaskID != payload.TaskID {
		return
	}
	turnID := payload.Data.TurnID
	usageBindingID := ""
	if turnID != "" && s.turnService != nil {
		if turn, turnErr := s.turnService.GetTurn(ctx, turnID); turnErr == nil && turn != nil &&
			turn.TaskSessionID == session.ID && turn.TaskID == payload.TaskID {
			usageBindingID = turn.UsageBindingID
		} else {
			turnID = ""
		}
	}
	if turnID == "" && s.turnService != nil {
		if turn, turnErr := s.turnService.GetActiveTurn(ctx, session.ID); turnErr == nil && turn != nil && turn.TaskID == payload.TaskID {
			turnID = turn.ID
			usageBindingID = turn.UsageBindingID
		}
	}
	if turnID == "" {
		return
	}
	model := payload.Data.CurrentModelID
	if model == "" {
		model = sessionModelFromSnapshot(session)
	}
	workflowStepID := ""
	if task, taskErr := s.repo.GetTask(ctx, payload.TaskID); taskErr == nil && task != nil {
		workflowStepID = task.WorkflowStepID
	}
	binding := &models.TaskUsageTurnBinding{
		BindingID: usageBindingID, TaskID: payload.TaskID, SessionID: payload.SessionID,
		TurnID: turnID, UsageBindingID: usageBindingID, Provider: payload.AgentType,
		ProviderThreadID: providerThreadID, ProviderTurnID: providerTurnID, Model: model,
		PromptGeneration: payload.Data.PromptGeneration, Scope: "direct",
		WorkflowStepID: workflowStepID, AgentProfileID: session.AgentProfileID,
		ExecutionID: payload.ExecutionID, CreatedAt: time.Now().UTC(),
	}
	if err := store.UpsertTaskUsageTurnBinding(ctx, binding); err != nil {
		if !errors.Is(err, errUsageBindingConflict(s)) {
			s.logger.Warn("failed to persist native usage binding",
				zap.String("correlation_id", payload.ExecutionID), zap.Error(err))
		}
		return
	}
	s.retryPendingNativeUsageObservations(ctx)
}

// errUsageBindingConflict keeps the comparison local so orchestrator does not
// import repository implementation details.
func errUsageBindingConflict(_ *Service) error {
	return ErrNativeUsageBindingConflict
}

// ErrNativeUsageBindingConflict reports a repeated start that attempted to
// replace an established attribution for the same provider turn.
var ErrNativeUsageBindingConflict = errors.New("usage turn binding conflict")

func sessionModelFromSnapshot(session *models.TaskSession) string {
	if session == nil || session.AgentProfileSnapshot == nil {
		return ""
	}
	model, _ := session.AgentProfileSnapshot[sessionModelConfigKey].(string)
	return model
}

//nolint:cyclop // Binding lookup validates ownership, candidate turn, thread, and scope together.
func (s *Service) resolveNativeUsageBinding(
	ctx context.Context, payload *nativeUsageStreamFrame, session *models.TaskSession,
) (string, *models.TaskUsageTurnBinding, bool, error) {
	observation := payload.Data.UsageObservation
	store := s.bindingStore()
	if store == nil {
		return payload.Data.TurnID, nil, true, nil
	}
	if binding, err := store.FindTaskUsageTurnBinding(ctx, payload.TaskID, payload.SessionID, observation.ProviderThreadID, observation.ProviderTurnID); err != nil {
		return "", nil, false, err
	} else if binding != nil {
		if binding.TaskID != payload.TaskID || binding.SessionID != payload.SessionID || binding.TurnID == "" {
			return "", nil, false, nil
		}
		return binding.TurnID, binding, true, nil
	}
	candidate := payload.Data.TurnID
	if candidate == "" {
		// Never borrow an unrelated active turn for an unbound native frame.
		return "", nil, false, nil
	}
	if s.turnService == nil {
		return candidate, nil, true, nil
	}
	turn, err := s.turnService.GetTurn(ctx, candidate)
	if err != nil || turn == nil || turn.TaskSessionID != session.ID || turn.TaskID != payload.TaskID {
		return "", nil, false, nil
	}
	if payload.Data.ACPSessionID != "" && observation.Scope != "child" &&
		payload.Data.ACPSessionID != observation.ProviderThreadID {
		return "", nil, false, nil
	}
	binding := &models.TaskUsageTurnBinding{
		BindingID: turn.UsageBindingID, TaskID: payload.TaskID, SessionID: payload.SessionID,
		TurnID: candidate, UsageBindingID: turn.UsageBindingID, Provider: payload.AgentType,
		ProviderThreadID: observation.ProviderThreadID, ProviderTurnID: observation.ProviderTurnID,
		Model: observation.Model, PromptGeneration: payload.Data.PromptGeneration,
		Scope: observation.Scope, ParentToolCallID: payload.Data.ParentToolCallID,
		AgentProfileID: session.AgentProfileID, ExecutionID: payload.ExecutionID, CreatedAt: time.Now().UTC(),
	}
	if binding.Scope == "" {
		binding.Scope = "direct"
	}
	if err := store.UpsertTaskUsageTurnBinding(ctx, binding); err != nil {
		return "", nil, false, err
	}
	return candidate, binding, true, nil
}

func pendingObservationID(observation *streams.NativeUsageObservation, sessionID, turnID string) string {
	return sessionID + "\x00" + observation.ProviderThreadID + "\x00" + observation.ProviderTurnID + "\x00" + observation.Source + "\x00" + observation.ProviderResponseID + "\x00" + turnID
}

func (s *Service) queuePendingNativeUsageObservation(ctx context.Context, payload *nativeUsageStreamFrame) {
	if payload == nil || payload.Data == nil || payload.Data.UsageObservation == nil {
		return
	}
	observation := payload.Data.UsageObservation
	id := pendingObservationID(observation, payload.SessionID, payload.Data.TurnID)
	scopeKey := payload.TaskID + "\x00" + payload.SessionID
	now := time.Now().UTC()
	encoded, _ := json.Marshal(struct {
		Observation streams.NativeUsageObservation `json:"observation"`
		Usage       *streams.PromptUsage           `json:"usage"`
		Model       string                         `json:"model,omitempty"`
	}{Observation: *observation, Usage: payload.Data.Usage, Model: payload.Data.CurrentModelID})
	s.nativeUsagePendingMu.Lock()
	if s.nativeUsagePending == nil {
		s.nativeUsagePending = make(map[string]*pendingNativeUsageObservation)
	}
	s.prunePendingNativeUsageLocked(ctx, now)
	if _, exists := s.nativeUsagePending[id]; exists {
		s.nativeUsagePendingMu.Unlock()
		return
	}
	scopeCount, totalBytes := 0, 0
	for _, item := range s.nativeUsagePending {
		if item.ScopeKey == scopeKey {
			scopeCount++
		}
		totalBytes += item.Bytes
	}
	if scopeCount >= nativeUsagePendingScopeLimit || len(s.nativeUsagePending) >= nativeUsagePendingTotalLimit ||
		totalBytes+len(encoded) > nativeUsagePendingByteLimit {
		s.nativeUsagePendingMu.Unlock()
		s.recordNativeUsageGap(ctx, payload, "pending_overflow")
		return
	}
	s.nativeUsagePending[id] = &pendingNativeUsageObservation{
		ID: id, ScopeKey: scopeKey, TaskID: payload.TaskID, SessionID: payload.SessionID,
		Payload: cloneNativeUsageFrame(payload), Bytes: len(encoded), CreatedAt: now, ExpiresAt: now.Add(nativeUsagePendingTTL),
	}
	s.nativeUsagePendingMu.Unlock()
	if store := s.pendingStore(); store != nil {
		if err := store.SaveTaskUsagePendingObservation(ctx, id, scopeKey, payload.TaskID, payload.SessionID, encoded, now.Add(nativeUsagePendingTTL)); err != nil && s.logger != nil {
			s.logger.Warn("failed to persist pending native usage observation",
				zap.String("correlation_id", payload.ExecutionID), zap.Error(err))
		}
	}
}

func cloneNativeUsageFrame(payload *nativeUsageStreamFrame) *nativeUsageStreamFrame {
	clone := *payload
	if payload.Data != nil {
		data := *payload.Data
		if data.Usage != nil {
			usage := *data.Usage
			data.Usage = &usage
		}
		if data.UsageObservation != nil {
			observation := *data.UsageObservation
			data.UsageObservation = &observation
		}
		clone.Data = &data
	}
	return &clone
}

func (s *Service) prunePendingNativeUsageLocked(ctx context.Context, now time.Time) {
	for id, item := range s.nativeUsagePending {
		if now.Before(item.ExpiresAt) {
			continue
		}
		delete(s.nativeUsagePending, id)
		if store := s.pendingStore(); store != nil {
			_ = store.DeleteTaskUsagePendingObservation(ctx, id)
		}
		if item.Payload != nil {
			s.recordNativeUsageGap(ctx, item.Payload, "pending_expired")
		}
	}
}

func (s *Service) retryPendingNativeUsageObservations(ctx context.Context) {
	s.nativeUsagePendingMu.Lock()
	s.prunePendingNativeUsageLocked(ctx, time.Now().UTC())
	items := make([]*pendingNativeUsageObservation, 0, len(s.nativeUsagePending))
	for _, item := range s.nativeUsagePending {
		items = append(items, item)
	}
	s.nativeUsagePendingMu.Unlock()
	for _, item := range items {
		if !s.publishNativeUsageObservationResolvedFrame(ctx, item.Payload) {
			continue
		}
		s.nativeUsagePendingMu.Lock()
		delete(s.nativeUsagePending, item.ID)
		s.nativeUsagePendingMu.Unlock()
		if store := s.pendingStore(); store != nil {
			_ = store.DeleteTaskUsagePendingObservation(ctx, item.ID)
		}
	}
}

func (s *Service) recordNativeUsageGap(ctx context.Context, payload *nativeUsageStreamFrame, reason string) {
	store := s.pendingStore()
	if store == nil || payload == nil {
		return
	}
	event := &models.TaskUsageEvent{
		TaskID: payload.TaskID, SessionID: payload.SessionID, TurnID: payload.Data.TurnID,
		Transport: "codex_app_server", CorrelationID: payload.ExecutionID,
		OccurredAt: time.Now().UTC(),
	}
	if payload.Data.UsageObservation != nil {
		event.ProviderThreadID = payload.Data.UsageObservation.ProviderThreadID
		event.ProviderTurnID = payload.Data.UsageObservation.ProviderTurnID
		event.MeasurementSource = payload.Data.UsageObservation.Source
	}
	if _, err := store.RecordTaskUsageGap(ctx, event, reason); err != nil && s.logger != nil {
		s.logger.Warn("failed to record native usage gap",
			zap.String("stage", "binding"), zap.String("reason", reason),
			zap.String("correlation_id", payload.ExecutionID), zap.Error(err))
	}
}

func nativeUsageLifecycleLabels(frame *nativeUsageStreamFrame, session *models.TaskSession) (string, string) {
	model := ""
	if frame != nil && frame.Data != nil {
		model = frame.Data.CurrentModelID
	}
	agentType := ""
	if session != nil && session.AgentProfileSnapshot != nil {
		if model == "" {
			if m, ok := session.AgentProfileSnapshot[sessionModelConfigKey].(string); ok {
				model = m
			}
		}
		if t, ok := session.AgentProfileSnapshot["agent_name"].(string); ok {
			agentType = t
		}
	}
	return model, agentType
}

func (s *Service) publishNativeUsageObservationFrame(ctx context.Context, frame *nativeUsageStreamFrame) {
	if !nativeUsageObservationReadyFrame(s, frame) {
		return
	}
	if !s.publishNativeUsageObservationResolvedFrame(ctx, frame) {
		if frame.Data.TurnID == "" {
			s.queuePendingNativeUsageObservation(ctx, frame)
		} else {
			s.recordNativeUsageGap(ctx, frame, "binding_mismatch")
		}
	}
}

func nativeUsageObservationReadyFrame(s *Service, frame *nativeUsageStreamFrame) bool {
	return s != nil && s.eventBus != nil && frame != nil && frame.Data != nil &&
		frame.Data.UsageObservation != nil && frame.Data.Usage != nil && frame.SessionID != ""
}

func (s *Service) resolveNativeUsageObservationBindingFrame(
	ctx context.Context,
	payload *nativeUsageStreamFrame,
) (string, *models.TaskSession, string, *models.TaskUsageTurnBinding, bool) {
	observation := payload.Data.UsageObservation
	if observation.ProviderThreadID == "" || observation.ProviderTurnID == "" {
		return "", nil, "", nil, false
	}
	session, err := s.repo.GetTaskSession(ctx, payload.SessionID)
	if err != nil || session == nil || session.TaskID != payload.TaskID {
		s.logger.Warn("skipping native usage observation with unresolved session ownership",
			zap.String("stage", "binding"),
			zap.String("reason", "session_ownership"),
			zap.String("correlation_id", payload.ExecutionID),
			zap.Error(err))
		return "", nil, "", nil, false
	}
	_, agentType := nativeUsageLifecycleLabels(payload, session)
	turnID, binding, ok, resolveErr := s.resolveNativeUsageBinding(ctx, payload, session)
	if resolveErr != nil {
		s.logger.Warn("failed to resolve native usage binding",
			zap.String("stage", "binding"),
			zap.String("reason", "lookup_error"),
			zap.String("correlation_id", payload.ExecutionID), zap.Error(resolveErr))
		return "", nil, "", nil, false
	}
	if !ok || turnID == "" {
		s.logger.Info("native usage observation awaiting verified binding",
			zap.String("stage", "binding"),
			zap.String("reason", "unresolved"),
			zap.String("correlation_id", payload.ExecutionID))
		return "", nil, "", nil, false
	}
	if s.turnService != nil {
		if turn, turnErr := s.turnService.GetTurn(ctx, turnID); turnErr != nil || turn == nil ||
			turn.TaskSessionID != session.ID || turn.TaskID != payload.TaskID {
			return "", nil, "", nil, false
		}
	}
	return turnID, session, agentType, binding, true
}
