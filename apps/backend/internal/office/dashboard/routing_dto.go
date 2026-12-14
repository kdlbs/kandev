package dashboard

import (
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
	"github.com/kdlbs/kandev/apps/backend/internal/office/routing"
)

// RoutingConfigResponse is the GET /workspaces/:wsId/routing payload.
// The known-provider list is returned alongside the config so the UI
// can render the catalogue without a second round-trip.
type RoutingConfigResponse struct {
	Config            *routing.WorkspaceConfig          `json:"config"`
	KnownProviders    []routing.ProviderID              `json:"known_providers"`
	ExecutionProfiles []routing.ExecutionProfileSummary `json:"execution_profiles"`
	// AuthorExclusionWarnings predicts which exclude_author_provider steps
	// will not be enforced or can park their reviews. Never null.
	AuthorExclusionWarnings []AuthorExclusionWarningDTO `json:"author_exclusion_warnings"`
	// AuthorExclusionSteps lists every ensure_participant_seat action in the
	// workspace with whether it keeps reviews off the author's provider. Never null.
	AuthorExclusionSteps []AuthorExclusionStepDTO `json:"author_exclusion_steps"`
}

// AuthorExclusionStepDTO is one seat step row on the routing settings page.
type AuthorExclusionStepDTO struct {
	WorkflowID   string `json:"workflow_id"`
	WorkflowName string `json:"workflow_name"`
	StepID       string `json:"step_id"`
	StepName     string `json:"step_name"`
	Role         string `json:"role"`
	Enabled      bool   `json:"enabled"`
}

// SeatAuthorExclusionResponse is the PUT /workspaces/:wsId/routing/author-exclusion
// payload: the seat steps and setup warnings after the write. The write has
// succeeded whenever this is returned; AuthorExclusionSteps is null when the
// steps could not be read back, and the client reloads them.
type SeatAuthorExclusionResponse struct {
	AuthorExclusionSteps    []AuthorExclusionStepDTO    `json:"author_exclusion_steps"`
	AuthorExclusionWarnings []AuthorExclusionWarningDTO `json:"author_exclusion_warnings"`
}

// RoutingUpdateResponse is the PUT /workspaces/:wsId/routing payload. The
// warnings are computed after the save; they never block it.
type RoutingUpdateResponse struct {
	OK                      bool                        `json:"ok"`
	AuthorExclusionWarnings []AuthorExclusionWarningDTO `json:"author_exclusion_warnings"`
}

// AuthorExclusionWarningDTO is one exclusion setup warning. Code is a closed
// set (routing.SetupWarningCode); the client localizes it and interpolates
// the names.
type AuthorExclusionWarningDTO struct {
	Code         string `json:"code"`
	WorkflowName string `json:"workflow_name,omitempty"`
	StepName     string `json:"step_name,omitempty"`
	Role         string `json:"role,omitempty"`
	ProviderID   string `json:"provider_id,omitempty"`
	AgentName    string `json:"agent_name,omitempty"`
}

// AuthorExclusionWarningDTOs converts setup warnings for the wire. A
// non-nil err becomes a single check_failed warning, so a failed check is
// visible without failing the request.
func AuthorExclusionWarningDTOs(warnings []routing.SetupWarning, err error) []AuthorExclusionWarningDTO {
	if err != nil {
		return []AuthorExclusionWarningDTO{{Code: string(routing.SetupWarningCheckFailed)}}
	}
	out := make([]AuthorExclusionWarningDTO, 0, len(warnings))
	for _, w := range warnings {
		out = append(out, AuthorExclusionWarningDTO{
			Code:         string(w.Code),
			WorkflowName: w.Declaration.WorkflowName,
			StepName:     w.Declaration.StepName,
			Role:         w.Declaration.Role,
			ProviderID:   string(w.ProviderID),
			AgentName:    w.AgentName,
		})
	}
	return out
}

// RoutingRetryResponse is the POST /workspaces/:wsId/routing/retry payload.
// Status is "probed" when a registered ProviderProber ran synchronously,
// or "retrying" when no prober is registered and the retry slot will be
// claimed by the next dispatch.
type RoutingRetryResponse struct {
	Status  string  `json:"status"`
	RetryAt *string `json:"retry_at,omitempty"`
}

// RoutingHealthResponse wraps the list of non-healthy provider rows.
type RoutingHealthResponse struct {
	Health []models.ProviderHealth `json:"health"`
}

// AgentRoutePreview is one row in the workspace routing preview table.
// TierSource names the precedence level that supplied EffectiveTier:
// one of "wake_reason", "override", "role", "workspace" (see
// routing.PreviewItem.TierSource / effectiveTier). Always computed
// with an empty run reason, so this never reports "wake_reason" even
// when the agent's own wake-reason policy would shadow it at runtime.
//
// PrimaryProviderID/PrimaryModel reflect the configured intent (first
// entry in the effective provider order). CurrentProviderID/
// CurrentModel reflect the candidate the next launch would actually
// pick; equal to primary when not degraded. Both Current fields are
// empty when every candidate is skipped.
type AgentRoutePreview struct {
	AgentID                   string              `json:"agent_id"`
	AgentName                 string              `json:"agent_name"`
	TierSource                string              `json:"tier_source"`
	EffectiveTier             string              `json:"effective_tier"`
	PrimaryProviderID         string              `json:"primary_provider_id,omitempty"`
	PrimaryExecutionProfileID string              `json:"primary_execution_profile_id,omitempty"`
	PrimaryModel              string              `json:"primary_model,omitempty"`
	CurrentProviderID         string              `json:"current_provider_id,omitempty"`
	CurrentExecutionProfileID string              `json:"current_execution_profile_id,omitempty"`
	CurrentModel              string              `json:"current_model,omitempty"`
	FallbackChain             []ProviderModelPair `json:"fallback_chain"`
	Missing                   []string            `json:"missing"`
	Degraded                  bool                `json:"degraded"`
}

// ProviderModelPair is one concrete execution-profile route, including
// its provider, model, and tier, used to render an agent's fallback chain.
type ProviderModelPair struct {
	ExecutionProfileID string `json:"execution_profile_id,omitempty"`
	ProviderID         string `json:"provider_id"`
	Model              string `json:"model"`
	Tier               string `json:"tier"`
}

// RoutingPreviewResponse wraps the workspace-level preview list.
type RoutingPreviewResponse struct {
	Agents []AgentRoutePreview `json:"agents"`
}

// RouteAttemptDTO mirrors models.RouteAttempt with stable JSON tags for
// the dashboard run-detail UI. Timestamps are formatted as RFC3339.
type RouteAttemptDTO struct {
	Seq                int    `json:"seq"`
	ExecutionProfileID string `json:"execution_profile_id,omitempty"`
	ProviderID         string `json:"provider_id"`
	Model              string `json:"model,omitempty"`
	Tier               string `json:"tier"`
	// TierSource names the precedence level that supplied Tier for this
	// attempt: one of "wake_reason", "override", "role", "workspace",
	// or "" for attempts recorded before this column existed or that
	// never resolved a tier (see models.RouteAttempt.TierSource).
	TierSource      string  `json:"tier_source,omitempty"`
	Outcome         string  `json:"outcome"`
	ErrorCode       string  `json:"error_code,omitempty"`
	ErrorConfidence string  `json:"error_confidence,omitempty"`
	AdapterPhase    string  `json:"adapter_phase,omitempty"`
	ClassifierRule  string  `json:"classifier_rule,omitempty"`
	ExitCode        *int    `json:"exit_code,omitempty"`
	RawExcerpt      string  `json:"raw_excerpt,omitempty"`
	ResetHint       *string `json:"reset_hint,omitempty"`
	StartedAt       string  `json:"started_at"`
	FinishedAt      *string `json:"finished_at,omitempty"`
}

// RunRouting is embedded on the run-detail response so the routing
// metadata travels alongside the existing run fields. Empty
// (zero-valued) when the run did not go through the routing path.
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

// RouteAttemptsResponse is the GET /runs/:id/attempts payload. The UI
// reads this when a WS route_attempt_appended event arrives.
type RouteAttemptsResponse struct {
	Attempts []RouteAttemptDTO `json:"attempts"`
}

// AgentRouteResponse is the GET /agents/:id/route payload. It mirrors
// AgentRoutePreview plus the persisted override blob (so the agent
// routing UI can hydrate from the response on first paint instead of
// defaulting every toggle to "inherit") and the last classifier verdict
// (if any) plus the run id of the most recent attempt the verdict came
// from.
type AgentRouteResponse struct {
	Preview         AgentRoutePreview      `json:"preview"`
	Overrides       routing.AgentOverrides `json:"overrides"`
	LastFailureCode string                 `json:"last_failure_code,omitempty"`
	LastFailureRun  string                 `json:"last_failure_run,omitempty"`
}

// routeAttemptToDTO converts the model into the JSON-shaped DTO.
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
