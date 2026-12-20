package orchestrator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events/bus"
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
	OccurredAt  time.Time
	Data        *nativeUsageStreamData
}

const (
	nativeUsageScopeDirect       = "direct"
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
	ListTaskUsagePendingObservations(ctx context.Context, limit int) ([]*models.TaskUsagePendingObservation, error)
	MarkTaskUsagePendingAttempt(ctx context.Context, pendingID string) error
	DeleteTaskUsagePendingObservation(ctx context.Context, pendingID string) error
	RecordTaskUsageGap(ctx context.Context, event *models.TaskUsageEvent, reason string) (*models.TaskUsageAcceptance, error)
}

type taskUsageAcceptanceStore interface {
	AcceptTaskUsageEvent(ctx context.Context, event *models.TaskUsageEvent) (*models.TaskUsageAcceptance, error)
}

// SetUsageAdmission wires the in-process writer before usage subscriptions start.
func (s *Service) SetUsageAdmission(admit func(context.Context, *bus.Event) error) {
	s.usageAdmission = admit
}

//nolint:cyclop // Admission loss handles cumulative fencing plus gap recording in one decision.
func (s *Service) recordUsageAdmissionLoss(ctx context.Context, event *models.TaskUsageEvent, reason string) {
	if s == nil || s.repo == nil || event == nil || event.TaskID == "" {
		return
	}
	if event.CorrelationID == "" && event.UsageEventID != "" {
		sum := sha256.Sum256([]byte("usage-admission:" + event.UsageEventID))
		event.CorrelationID = "usage-" + hex.EncodeToString(sum[:8])
	}
	if event.OccurredAt.IsZero() {
		event.OccurredAt = time.Now().UTC()
	}
	if event.CounterMode == "cumulative" && event.CounterKey != "" && event.CumulativeCostCents != nil {
		event.CounterGapReason = "missing_counter_endpoint"
		if store, ok := s.repo.(taskUsageAcceptanceStore); ok {
			if _, err := store.AcceptTaskUsageEvent(ctx, event); err == nil {
				return
			}
		}
	}
	store, ok := s.repo.(nativeUsagePendingStore)
	if !ok {
		return
	}
	if _, err := store.RecordTaskUsageGap(ctx, event, reason); err != nil && s.logger != nil {
		s.logger.Warn("failed to persist usage admission gap",
			zap.String("stage", "admission"), zap.String("reason", reason),
			zap.String("correlation_id", event.CorrelationID), zap.Error(err))
	}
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
	if turnID == "" {
		// Never borrow an unrelated active turn for an unbound native frame.
		return
	}
	model := payload.Data.CurrentModelID
	if model == "" && payload.Data.ParentToolCallID == "" {
		model = sessionModelFromSnapshot(session)
	}
	workflowStepID := ""
	if task, taskErr := s.repo.GetTask(ctx, payload.TaskID); taskErr == nil && task != nil {
		workflowStepID = task.WorkflowStepID
	}
	scope := nativeUsageScopeDirect
	if payload.Data.ParentToolCallID != "" {
		scope = "child"
	}
	binding := &models.TaskUsageTurnBinding{
		BindingID: usageBindingID, TaskID: payload.TaskID, SessionID: payload.SessionID,
		TurnID: turnID, UsageBindingID: usageBindingID, Provider: payload.AgentType,
		ProviderThreadID: providerThreadID, ProviderTurnID: providerTurnID, Model: model,
		PromptGeneration: payload.Data.PromptGeneration, Scope: scope,
		ParentToolCallID: payload.Data.ParentToolCallID,
		WorkflowStepID:   workflowStepID, AgentProfileID: session.AgentProfileID,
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
		if !validNativeUsageBindingForObservation(payload, binding) {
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
	scope := observation.Scope
	if scope == "" {
		scope = nativeUsageScopeDirect
	}
	if payload.Data.ACPSessionID != "" && scope != "child" &&
		payload.Data.ACPSessionID != observation.ProviderThreadID {
		return "", nil, false, nil
	}
	if scope == "child" && payload.Data.ParentToolCallID == "" {
		return "", nil, false, nil
	}
	model := observation.Model
	if model == "" && scope != "child" {
		model = payload.Data.CurrentModelID
	}
	if model == "" && scope != "child" {
		model = sessionModelFromSnapshot(session)
	}
	workflowStepID := ""
	if task, taskErr := s.repo.GetTask(ctx, payload.TaskID); taskErr == nil && task != nil {
		workflowStepID = task.WorkflowStepID
	}
	binding := &models.TaskUsageTurnBinding{
		BindingID: turn.UsageBindingID, TaskID: payload.TaskID, SessionID: payload.SessionID,
		TurnID: candidate, UsageBindingID: turn.UsageBindingID, Provider: payload.AgentType,
		ProviderThreadID: observation.ProviderThreadID, ProviderTurnID: observation.ProviderTurnID,
		ProviderResponseID: observation.ProviderResponseID,
		Model:              model, PromptGeneration: payload.Data.PromptGeneration,
		Scope: scope, ParentToolCallID: payload.Data.ParentToolCallID,
		WorkflowStepID: workflowStepID, AgentProfileID: session.AgentProfileID,
		ExecutionID: payload.ExecutionID, CreatedAt: time.Now().UTC(),
	}
	if err := store.UpsertTaskUsageTurnBinding(ctx, binding); err != nil {
		return "", nil, false, err
	}
	if !validNativeUsageBindingForObservation(payload, binding) {
		return "", nil, false, nil
	}
	return candidate, binding, true, nil
}

//nolint:cyclop // Native binding validation checks independent child, model, generation, and scope fields.
func validNativeUsageBindingForObservation(payload *nativeUsageStreamFrame, binding *models.TaskUsageTurnBinding) bool {
	if binding == nil || payload == nil || payload.Data == nil || payload.Data.UsageObservation == nil {
		return false
	}
	observation := payload.Data.UsageObservation
	if binding.TaskID != payload.TaskID || binding.SessionID != payload.SessionID || binding.TurnID == "" {
		return false
	}
	if binding.ProviderThreadID != observation.ProviderThreadID || binding.ProviderTurnID != observation.ProviderTurnID {
		return false
	}
	scope := observation.Scope
	if scope == "" {
		scope = nativeUsageScopeDirect
	}
	bindingScope := binding.Scope
	if bindingScope == "" {
		bindingScope = nativeUsageScopeDirect
	}
	if bindingScope != scope {
		return false
	}
	if payload.Data.ACPSessionID != "" && scope != "child" &&
		payload.Data.ACPSessionID != observation.ProviderThreadID {
		return false
	}
	if scope == "child" {
		if payload.Data.ParentToolCallID != "" && binding.ParentToolCallID != "" &&
			payload.Data.ParentToolCallID != binding.ParentToolCallID {
			return false
		}
	}
	if observation.Model != "" && binding.Model != "" && observation.Model != binding.Model {
		return false
	}
	if payload.Data.PromptGeneration != 0 && binding.PromptGeneration != 0 &&
		payload.Data.PromptGeneration != binding.PromptGeneration {
		return false
	}
	return true
}

func pendingObservationID(observation *streams.NativeUsageObservation, sessionID, turnID string) string {
	raw := "pending-native:" + sessionID + "\x00" + observation.ProviderThreadID + "\x00" + observation.ProviderTurnID + "\x00" + observation.Source + "\x00" + observation.ProviderResponseID + "\x00" + turnID
	sum := sha256.Sum256([]byte(raw))
	return "pending-" + hex.EncodeToString(sum[:16])
}

type persistedPendingNativeUsage struct {
	TaskID      string                 `json:"task_id"`
	SessionID   string                 `json:"session_id"`
	ExecutionID string                 `json:"execution_id"`
	AgentID     string                 `json:"agent_id,omitempty"`
	AgentType   string                 `json:"agent_type,omitempty"`
	OccurredAt  time.Time              `json:"occurred_at,omitempty"`
	Data        *nativeUsageStreamData `json:"data"`
}

func (pending persistedPendingNativeUsage) frame(createdAt time.Time) *nativeUsageStreamFrame {
	occurredAt := pending.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = createdAt
	}
	return &nativeUsageStreamFrame{
		TaskID: pending.TaskID, SessionID: pending.SessionID, ExecutionID: pending.ExecutionID,
		AgentID: pending.AgentID, AgentType: pending.AgentType, OccurredAt: occurredAt, Data: pending.Data,
	}
}

func (s *Service) queuePendingNativeUsageObservation(ctx context.Context, payload *nativeUsageStreamFrame) {
	if payload == nil || payload.Data == nil || payload.Data.UsageObservation == nil {
		return
	}
	observation := payload.Data.UsageObservation
	id := pendingObservationID(observation, payload.SessionID, payload.Data.TurnID)
	scopeKey := payload.TaskID + "\x1f" + payload.SessionID
	now := time.Now().UTC()
	encoded, _ := json.Marshal(persistedPendingNativeUsage{
		TaskID: payload.TaskID, SessionID: payload.SessionID, ExecutionID: payload.ExecutionID,
		AgentID: payload.AgentID, AgentType: payload.AgentType, OccurredAt: payload.OccurredAt, Data: payload.Data,
	})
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
	expiresAt := now.Add(nativeUsagePendingTTL)
	if store := s.pendingStore(); store != nil {
		if err := store.SaveTaskUsagePendingObservation(ctx, id, scopeKey, payload.TaskID, payload.SessionID, encoded, expiresAt); err != nil {
			s.nativeUsagePendingMu.Unlock()
			if s.logger != nil {
				s.logger.Warn("failed to persist pending native usage observation",
					zap.String("stage", "binding"), zap.String("reason", "pending_store_failed"),
					zap.String("correlation_id", payload.ExecutionID), zap.Error(err))
			}
			s.recordNativeUsageGap(ctx, payload, "pending_store_failed")
			return
		}
	}
	s.nativeUsagePending[id] = &pendingNativeUsageObservation{
		ID: id, ScopeKey: scopeKey, TaskID: payload.TaskID, SessionID: payload.SessionID,
		Payload: cloneNativeUsageFrame(payload), Bytes: len(encoded), CreatedAt: now, ExpiresAt: expiresAt,
	}
	s.nativeUsagePendingMu.Unlock()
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
	if !s.nativeUsageDrainMu.TryLock() {
		return
	}
	defer s.nativeUsageDrainMu.Unlock()
	s.loadPersistedPendingNativeUsage(ctx)
	s.nativeUsagePendingMu.Lock()
	s.prunePendingNativeUsageLocked(ctx, time.Now().UTC())
	items := make([]*pendingNativeUsageObservation, 0, len(s.nativeUsagePending))
	for _, item := range s.nativeUsagePending {
		items = append(items, item)
	}
	s.nativeUsagePendingMu.Unlock()
	sort.Slice(items, func(i, j int) bool {
		if items[i].ExpiresAt.Equal(items[j].ExpiresAt) {
			return items[i].ID < items[j].ID
		}
		return items[i].ExpiresAt.Before(items[j].ExpiresAt)
	})
	for _, item := range items {
		if time.Now().UTC().After(item.ExpiresAt) {
			continue
		}
		if store := s.pendingStore(); store != nil {
			_ = store.MarkTaskUsagePendingAttempt(ctx, item.ID)
		}
		if accepted, _ := s.publishNativeUsageObservationResolvedFrame(ctx, item.Payload); !accepted {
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

func (s *Service) runNativeUsageRecovery(ctx context.Context) {
	defer s.nativeUsageRetryWG.Done()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.retryPendingNativeUsageObservations(ctx)
		}
	}
}

// recoverPendingNativeUsageObservations is the startup hook for durable
// pending native observations. It is bounded by the same caps and expiry as
// live admission.
func (s *Service) recoverPendingNativeUsageObservations(ctx context.Context) {
	s.retryPendingNativeUsageObservations(ctx)
}

//nolint:gocognit,cyclop // Durable pending recovery enforces scope, byte, count, and expiry caps in one bounded pass.
func (s *Service) loadPersistedPendingNativeUsage(ctx context.Context) {
	store := s.pendingStore()
	if store == nil {
		return
	}
	rows, err := store.ListTaskUsagePendingObservations(ctx, nativeUsagePendingTotalLimit)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to list persisted pending native usage observations",
				zap.String("stage", "binding"), zap.String("reason", "pending_load_failed"), zap.Error(err))
		}
		return
	}
	now := time.Now().UTC()
	s.nativeUsagePendingMu.Lock()
	if s.nativeUsagePending == nil {
		s.nativeUsagePending = make(map[string]*pendingNativeUsageObservation)
	}
	type expiredGap struct {
		payload *nativeUsageStreamFrame
		reason  string
	}
	var gaps []expiredGap
	for _, row := range rows {
		if row == nil || row.PendingID == "" {
			continue
		}
		if _, exists := s.nativeUsagePending[row.PendingID]; exists {
			continue
		}
		var persisted persistedPendingNativeUsage
		if err := json.Unmarshal([]byte(row.Payload), &persisted); err != nil || persisted.Data == nil ||
			persisted.Data.UsageObservation == nil || persisted.TaskID == "" || persisted.SessionID == "" {
			_ = store.DeleteTaskUsagePendingObservation(ctx, row.PendingID)
			_ = store.MarkTaskUsagePendingAttempt(ctx, row.PendingID)
			continue
		}
		frame := persisted.frame(row.CreatedAt)
		if !row.ExpiresAt.IsZero() && !now.Before(row.ExpiresAt) {
			_ = store.DeleteTaskUsagePendingObservation(ctx, row.PendingID)
			gaps = append(gaps, expiredGap{payload: frame, reason: "pending_expired"})
			continue
		}
		if len(s.nativeUsagePending) >= nativeUsagePendingTotalLimit || row.PayloadBytes > nativeUsagePendingByteLimit {
			_ = store.DeleteTaskUsagePendingObservation(ctx, row.PendingID)
			gaps = append(gaps, expiredGap{payload: frame, reason: "pending_overflow"})
			continue
		}
		scopeCount, totalBytes := 0, 0
		for _, item := range s.nativeUsagePending {
			if item.ScopeKey == row.ScopeKey {
				scopeCount++
			}
			totalBytes += item.Bytes
		}
		if scopeCount >= nativeUsagePendingScopeLimit || totalBytes+len(row.Payload) > nativeUsagePendingByteLimit {
			_ = store.DeleteTaskUsagePendingObservation(ctx, row.PendingID)
			gaps = append(gaps, expiredGap{payload: frame, reason: "pending_overflow"})
			continue
		}
		expiresAt := row.ExpiresAt
		if expiresAt.IsZero() {
			expiresAt = row.CreatedAt.Add(nativeUsagePendingTTL)
		}
		s.nativeUsagePending[row.PendingID] = &pendingNativeUsageObservation{
			ID: row.PendingID, ScopeKey: row.ScopeKey, TaskID: row.TaskID, SessionID: row.SessionID,
			Payload: frame, Bytes: len(row.Payload), CreatedAt: row.CreatedAt, ExpiresAt: expiresAt,
		}
	}
	s.nativeUsagePendingMu.Unlock()
	for _, gap := range gaps {
		s.recordNativeUsageGap(ctx, gap.payload, gap.reason)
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
	if frame.OccurredAt.IsZero() {
		frame.OccurredAt = time.Now().UTC()
	}
	if accepted, admissionErr := s.publishNativeUsageObservationResolvedFrame(ctx, frame); !accepted {
		if frame.Data.TurnID == "" || admissionErr != nil {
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
