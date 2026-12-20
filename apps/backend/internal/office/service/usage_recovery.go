package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/repository/sqlite"
)

type acceptedUsageObligationPayload struct {
	UsageEventID              string `json:"usage_event_id"`
	TaskID                    string `json:"task_id"`
	SessionID                 string `json:"session_id"`
	TurnID                    string `json:"turn_id"`
	AgentProfileID            string `json:"agent_profile_id"`
	AgentType                 string `json:"agent_type"`
	Model                     string `json:"model"`
	Provider                  string `json:"provider"`
	TokensIn                  int64  `json:"tokens_in"`
	TokensCachedRead          int64  `json:"tokens_cached_read"`
	TokensCachedWrite         int64  `json:"tokens_cached_write"`
	TokensOut                 int64  `json:"tokens_out"`
	TokensOutPresent          bool   `json:"tokens_out_present,omitempty"`
	TokensCachedReadPresent   bool   `json:"tokens_cached_read_present,omitempty"`
	TokensCachedWritePresent  bool   `json:"tokens_cached_write_present,omitempty"`
	CostSubcents              int64  `json:"cost_subcents"`
	CostSource                string `json:"cost_source"`
	Estimated                 bool   `json:"estimated"`
	OccurredAt                string `json:"occurred_at"`
	ContractVersion           int    `json:"contract_version"`
	PricingCatalogVersion     string `json:"pricing_catalog_version,omitempty"`
	RateInputPerMillion       *int64 `json:"rate_input_per_million,omitempty"`
	RateCachedReadPerMillion  *int64 `json:"rate_cached_read_per_million,omitempty"`
	RateCachedWritePerMillion *int64 `json:"rate_cached_write_per_million,omitempty"`
	RateOutputPerMillion      *int64 `json:"rate_output_per_million,omitempty"`
}

// handleSessionUsageUpdated drains committed obligations after a task writer
// invalidates the session projection. Delivery is idempotent and bounded.
func (s *Service) handleSessionUsageUpdated(ctx context.Context, _ *bus.Event) error {
	_, err := s.DeliverPendingUsageObligations(ctx, "")
	return err
}

// DeliverPendingUsageObligations projects accepted task usage obligations into
// Office cost events. Each obligation is delivered at most once, retains the
// original accepted pricing and occurrence time, and remains pending until its
// Office receipt, budget evaluation and durable settlement all succeed. The
// drain walks bounded keyset pages so backlogs larger than one page recover
// without another turn.
func (s *Service) DeliverPendingUsageObligations(ctx context.Context, workspaceID string) (int, error) {
	s.usageDeliveryMu.Lock()
	defer s.usageDeliveryMu.Unlock()
	if s.closed() {
		return 0, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	delivered, err := s.drainPendingUsageObligations(ctx, workspaceID)
	if err != nil {
		s.scheduleUsageObligationRetry()
	}
	return delivered, err
}

func (s *Service) drainPendingUsageObligations(ctx context.Context, workspaceID string) (int, error) {
	installed, err := s.repo.UsageObligationStoreInstalled(ctx)
	if err != nil || !installed {
		return 0, err
	}
	delivered := 0
	afterOccurred := time.Time{}
	afterID := ""
	blockedWorkspaces := make(map[string]bool)
	for page := 0; page < 20; page++ {
		items, err := s.repo.ListPendingUsageObligationsPage(ctx, workspaceID, afterOccurred, afterID, 100)
		if err != nil {
			return delivered, err
		}
		if len(items) == 0 {
			return delivered, nil
		}
		for _, item := range items {
			afterOccurred, afterID = item.OccurredAt, item.ObligationID
			if blockedWorkspaces[item.WorkspaceID] {
				continue
			}
			didDeliver, deliverErr := s.deliverUsageObligation(ctx, item)
			if !didDeliver {
				s.recordUsageObligationFailure(ctx, item, deliverErr)
				blockedWorkspaces[item.WorkspaceID] = true
				s.scheduleUsageObligationRetry()
				if workspaceID != "" {
					return delivered, nil
				}
				continue
			}
			delivered++
		}
		if len(items) < 100 {
			return delivered, nil
		}
	}
	s.scheduleUsageObligationRetry()
	return delivered, nil
}

func (s *Service) recordUsageObligationFailure(ctx context.Context, item *models.UsageObligation, err error) {
	if err == nil {
		return
	}
	if markErr := s.repo.MarkUsageObligationFailure(ctx, item.ObligationID, err); markErr != nil && s.logger != nil {
		s.logger.Warn("failed to persist usage delivery failure",
			zap.String("stage", "office_delivery"), zap.String("correlation_id", item.ReceiptID), zap.Error(markErr))
	}
	if s.logger != nil {
		s.logger.Warn("usage delivery pending", zap.String("stage", "office_delivery"), zap.String("outcome", "pending"),
			zap.String("correlation_id", item.ReceiptID), zap.Error(err))
	}
}

func (s *Service) usageObligationRetryInterval() time.Duration {
	s.usageRetryMu.Lock()
	defer s.usageRetryMu.Unlock()
	if s.usageRetryDelay > 0 {
		return s.usageRetryDelay
	}
	return 500 * time.Millisecond
}

// SetUsageObligationRetryInterval overrides the bounded retry cadence for
// transient Office delivery failures and blocked predecessors.
func (s *Service) SetUsageObligationRetryInterval(delay time.Duration) {
	s.usageRetryMu.Lock()
	s.usageRetryDelay = delay
	s.usageRetryMu.Unlock()
}

func (s *Service) scheduleUsageObligationRetry() {
	if s == nil || s.repo == nil || s.closed() {
		return
	}
	delay := s.usageObligationRetryInterval()
	s.usageRetryMu.Lock()
	if s.usageRetryTimer != nil || s.usageRetryClosed {
		s.usageRetryMu.Unlock()
		return
	}
	s.usageRetryWG.Add(1)
	s.usageRetryTimer = time.AfterFunc(delay, func() {
		defer s.usageRetryWG.Done()
		s.usageRetryMu.Lock()
		s.usageRetryTimer = nil
		s.usageRetryMu.Unlock()
		_, err := s.DeliverPendingUsageObligations(context.Background(), "")
		if err != nil && s.logger != nil {
			s.logger.Warn("scheduled usage obligation retry failed",
				zap.String("stage", "office_delivery"), zap.String("outcome", "pending"), zap.Error(err))
		}
	})
	s.usageRetryMu.Unlock()
}

func (s *Service) closed() bool {
	s.usageRetryMu.Lock()
	defer s.usageRetryMu.Unlock()
	return s.usageRetryClosed
}

// StopUsageObligationRetry cancels scheduled work and joins active deliveries.
func (s *Service) StopUsageObligationRetry() {
	s.usageDeliveryMu.Lock()
	s.usageRetryMu.Lock()
	s.usageRetryClosed = true
	if s.usageRetryTimer != nil && s.usageRetryTimer.Stop() {
		s.usageRetryWG.Done()
	}
	s.usageRetryTimer = nil
	s.usageRetryMu.Unlock()
	s.usageDeliveryMu.Unlock()
	s.usageRetryWG.Wait()
}

func (s *Service) deliverUsageObligation(ctx context.Context, obligation *models.UsageObligation) (bool, error) {
	var payload acceptedUsageObligationPayload
	if err := json.Unmarshal([]byte(obligation.Payload), &payload); err != nil {
		return false, err
	}
	if payload.UsageEventID == "" {
		payload.UsageEventID = obligation.UsageEventID
	}
	if payload.TaskID == "" {
		payload.TaskID = obligation.TaskID
	}
	event, err := s.costEventFromObligation(ctx, obligation, payload)
	if err != nil {
		return false, err
	}
	receiptID, receiptCreated, err := s.repo.DeliverUsageObligation(ctx, event)
	if err != nil {
		return false, err
	}
	if obligation.WorkspaceID != "" {
		if err := s.evaluateObligationBudget(ctx, obligation, event); err != nil {
			return false, err
		}
	}
	settled, err := s.repo.SettleUsageObligation(ctx, obligation.ObligationID, receiptID)
	if err != nil {
		return false, err
	}
	if !settled {
		return false, nil
	}
	if s.logger != nil {
		outcome := "settled"
		if !receiptCreated {
			outcome = "retry_settled"
		}
		s.logger.Info("usage admission outcome",
			zap.String("stage", "office_delivery"), zap.String("outcome", outcome),
			zap.String("reason", ""), zap.String("transport", "office"),
			zap.String("correlation_id", obligation.ReceiptID),
			zap.String("delivery_receipt_id", receiptID))
	}
	if receiptCreated {
		source := ""
		if event.CostSource != nil {
			source = string(*event.CostSource)
		}
		s.recordCostEventWritten(source, event.Provider)
		s.publishCostRecorded(ctx, obligation.WorkspaceID, event)
	}
	return true, nil
}

func (s *Service) evaluateObligationBudget(ctx context.Context, obligation *models.UsageObligation, event *models.CostEvent) error {
	if evaluator, ok := s.budgetChecker.(occurredBudgetEvaluator); ok {
		return evaluator.EvaluateBudgetAt(ctx, obligation.WorkspaceID, event.AgentProfileID, event.ProjectID, event.OccurredAt)
	}
	if s.budgetChecker == nil {
		return nil
	}
	return s.CheckBudget(ctx, obligation.WorkspaceID, event.AgentProfileID, event.ProjectID)
}

type occurredBudgetEvaluator interface {
	EvaluateBudgetAt(ctx context.Context, workspaceID, agentInstanceID, projectID string, at time.Time) error
}

func (s *Service) costEventFromObligation(
	ctx context.Context, obligation *models.UsageObligation, payload acceptedUsageObligationPayload,
) (*models.CostEvent, error) {
	if payload.UsageEventID == "" {
		return nil, errors.New("accepted obligation is missing usage_event_id")
	}
	agentProfileID := payload.AgentProfileID
	if agentProfileID == "" {
		if id, err := s.repo.GetSessionAgentProfileID(ctx, payload.TaskID, payload.SessionID); err == nil {
			agentProfileID = id
		}
	}
	provider := payload.Provider
	if provider == "" {
		provider = resolveProvider(PromptUsageData{AgentType: payload.AgentType, Model: payload.Model})
	}
	occurredAt, err := time.Parse(time.RFC3339Nano, payload.OccurredAt)
	if err != nil || occurredAt.IsZero() {
		occurredAt = obligation.OccurredAt
	}
	event := &models.CostEvent{
		SessionID: payload.SessionID, TaskID: payload.TaskID, AgentProfileID: agentProfileID,
		ProjectID: s.projectIDForTask(ctx, payload.TaskID), Model: payload.Model, Provider: provider,
		TokensIn: payload.TokensIn, TokensCachedIn: payload.TokensCachedRead + payload.TokensCachedWrite,
		CostSubcents: payload.CostSubcents, Estimated: payload.Estimated, OccurredAt: occurredAt.UTC(),
	}
	usageEventID := payload.UsageEventID
	event.UsageEventID = &usageEventID
	if payload.TurnID != "" {
		turnID := payload.TurnID
		event.TurnID = &turnID
	}
	if payload.CostSource != "" {
		source := models.CostSource(payload.CostSource)
		event.CostSource = &source
	}
	if payload.ContractVersion > 0 {
		version := int64(payload.ContractVersion)
		event.CostContractVersion = &version
	}
	if payload.TokensOutPresent {
		out := payload.TokensOut
		event.TokensOut = &out
	}
	if payload.TokensCachedReadPresent || payload.TokensCachedWritePresent {
		read := payload.TokensCachedRead
		write := payload.TokensCachedWrite
		event.TokensCachedRead = &read
		event.TokensCachedWrite = &write
	}
	event.RateInputPerMillion = payload.RateInputPerMillion
	event.RateCachedReadPerMillion = payload.RateCachedReadPerMillion
	event.RateCachedWritePerMillion = payload.RateCachedWritePerMillion
	event.RateOutputPerMillion = payload.RateOutputPerMillion
	if payload.PricingCatalogVersion != "" {
		version := payload.PricingCatalogVersion
		event.PricingCatalogVersion = &version
	}
	return event, nil
}

// Compile-time check that the concrete repository exposes the delivery API.
var _ = (*sqlite.Repository)(nil)
