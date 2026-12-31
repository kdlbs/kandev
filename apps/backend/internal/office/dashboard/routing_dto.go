package dashboard

import (
	"time"

	"github.com/kandev/kandev/internal/office/models"
)

// RouteAttemptDTO mirrors the legacy route-attempt shape retained for run
// detail JSON compatibility. New runs never write legacy route attempts.
type RouteAttemptDTO struct {
	Seq                int     `json:"seq"`
	ExecutionProfileID string  `json:"execution_profile_id,omitempty"`
	ProviderID         string  `json:"provider_id"`
	Model              string  `json:"model,omitempty"`
	Tier               string  `json:"tier"`
	TierSource         string  `json:"tier_source,omitempty"`
	Outcome            string  `json:"outcome"`
	ErrorCode          string  `json:"error_code,omitempty"`
	ErrorConfidence    string  `json:"error_confidence,omitempty"`
	AdapterPhase       string  `json:"adapter_phase,omitempty"`
	ClassifierRule     string  `json:"classifier_rule,omitempty"`
	ExitCode           *int    `json:"exit_code,omitempty"`
	RawExcerpt         string  `json:"raw_excerpt,omitempty"`
	ResetHint          *string `json:"reset_hint,omitempty"`
	StartedAt          string  `json:"started_at"`
	FinishedAt         *string `json:"finished_at,omitempty"`
}

// RunRouting is embedded on the run-detail response so run-level routing
// metadata travels alongside the existing run fields.
type RunRouting struct {
	LogicalProviderOrder       []string          `json:"logical_provider_order"`
	RequestedTier              string            `json:"requested_tier,omitempty"`
	ResolvedExecutionProfileID string            `json:"resolved_execution_profile_id,omitempty"`
	ResolvedProviderID         string            `json:"resolved_provider_id,omitempty"`
	ResolvedModel              string            `json:"resolved_model,omitempty"`
	BlockedStatus              string            `json:"blocked_status,omitempty"`
	SessionRecoveryBlockID     string            `json:"session_recovery_block_id,omitempty"`
	SessionRecoveryReason      string            `json:"session_recovery_reason,omitempty"`
	EarliestRetryAt            *string           `json:"earliest_retry_at,omitempty"`
	Attempts                   []RouteAttemptDTO `json:"attempts"`
}

// routeAttemptToDTO converts a model row into its JSON shape.
func routeAttemptToDTO(a models.RouteAttempt) RouteAttemptDTO {
	dto := RouteAttemptDTO{
		Seq:                a.Seq,
		ExecutionProfileID: a.ExecutionProfileID,
		ProviderID:         a.ProviderID,
		Model:              a.Model,
		Tier:               a.Tier,
		TierSource:         a.TierSource,
		Outcome:            string(a.Outcome),
		ErrorCode:          a.ErrorCode,
		ErrorConfidence:    string(a.ErrorConfidence),
		AdapterPhase:       string(a.AdapterPhase),
		ClassifierRule:     a.ClassifierRule,
		ExitCode:           a.ExitCode,
		RawExcerpt:         a.RawExcerpt,
		StartedAt:          a.StartedAt.UTC().Format(time.RFC3339),
	}
	if a.FinishedAt != nil && !a.FinishedAt.IsZero() {
		s := a.FinishedAt.UTC().Format(time.RFC3339)
		dto.FinishedAt = &s
	}
	if a.ResetHint != nil && !a.ResetHint.IsZero() {
		s := a.ResetHint.UTC().Format(time.RFC3339)
		dto.ResetHint = &s
	}
	return dto
}
