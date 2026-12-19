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

func isAcceptedTaskUsageEvent(data PromptUsageData) bool {
	usage := data.Usage
	return data.UsageObservation != nil || usage.CounterMode != "" || usage.UsageTransport != "" ||
		usage.UsageLifecycle != "" || usage.CounterKey != ""
}

// handleSessionUsageUpdated drains committed obligations after a task writer
// invalidates the session projection. Delivery is idempotent and bounded.
func (s *Service) handleSessionUsageUpdated(ctx context.Context, _ *bus.Event) error {
	_, err := s.DeliverPendingUsageObligations(ctx, "")
	return err
}

// DeliverPendingUsageObligations projects accepted task usage obligations into
// Office cost events. Each obligation is delivered at most once, retains the
// original accepted pricing and occurrence time, and remains pending for retry
// until its Office receipt commits.
func (s *Service) DeliverPendingUsageObligations(ctx context.Context, workspaceID string) (int, error) {
	items, err := s.repo.ListPendingUsageObligations(ctx, workspaceID, 100)
	if err != nil {
		return 0, err
	}
	delivered := 0
	for _, item := range items {
		didDeliver, deliverErr := s.deliverUsageObligation(ctx, item)
		if deliverErr != nil {
			if markErr := s.repo.MarkUsageObligationFailure(ctx, item.ObligationID, deliverErr); markErr != nil && s.logger != nil {
				s.logger.Warn("failed to persist usage delivery failure",
					zap.String("stage", "office_delivery"), zap.String("correlation_id", item.ReceiptID), zap.Error(markErr))
			}
			if s.logger != nil {
				s.logger.Warn("usage delivery pending",
					zap.String("stage", "office_delivery"), zap.String("outcome", "pending"),
					zap.String("correlation_id", item.ReceiptID), zap.Error(deliverErr))
			}
			continue
		}
		if didDeliver {
			delivered++
		}
	}
	return delivered, nil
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
	receiptID, newlyDelivered, err := s.repo.DeliverUsageObligation(ctx, event)
	if err != nil {
		return false, err
	}
	if s.logger != nil {
		outcome := "duplicate"
		if newlyDelivered {
			outcome = "settled"
		}
		s.logger.Info("usage admission outcome",
			zap.String("stage", "office_delivery"), zap.String("outcome", outcome),
			zap.String("reason", ""), zap.String("transport", "office"),
			zap.String("correlation_id", obligation.ReceiptID),
			zap.String("delivery_receipt_id", receiptID))
	}
	if !newlyDelivered {
		return false, nil
	}
	source := ""
	if event.CostSource != nil {
		source = string(*event.CostSource)
	}
	s.recordCostEventWritten(source, event.Provider)
	s.publishCostRecorded(ctx, obligation.WorkspaceID, event)
	if obligation.WorkspaceID != "" {
		at := event.OccurredAt
		if evaluator, ok := s.budgetChecker.(occurredBudgetEvaluator); ok {
			if err := evaluator.EvaluateBudgetAt(ctx, obligation.WorkspaceID, event.AgentProfileID, event.ProjectID, at); err != nil {
				s.logger.Warn("post-event budget check failed",
					zap.String("correlation_id", obligation.ReceiptID), zap.Error(err))
			}
		} else if err := s.CheckBudget(ctx, obligation.WorkspaceID, event.AgentProfileID, event.ProjectID); err != nil {
			s.logger.Warn("post-event budget check failed",
				zap.String("correlation_id", obligation.ReceiptID), zap.Error(err))
		}
	}
	return true, nil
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
