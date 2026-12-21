// Package usagecorrection holds the append-only correction entry shape
// shared by the reconciliation coordinator and the effective-read overlays.
package usagecorrection

import (
	"encoding/json"
	"time"
)

// Values is one component snapshot for a usage contribution.
type Values struct {
	TokensIn          int64 `json:"tokens_in"`
	TokensCachedRead  int64 `json:"tokens_cached_read"`
	TokensCachedWrite int64 `json:"tokens_cached_write"`
	TokensOut         int64 `json:"tokens_out"`
	TokensTotal       int64 `json:"tokens_total"`
	CostSubcents      int64 `json:"cost_subcents"`
}

// Entry is one immutable adjustment or added contribution stored inside a
// correction receipt. Raw ledger rows are never edited.
type Entry struct {
	TargetEventID         string    `json:"target_event_id"`
	Kind                  string    `json:"kind"`
	TaskID                string    `json:"task_id"`
	SessionID             string    `json:"session_id"`
	SourceTaskID          string    `json:"source_task_id,omitempty"`
	SourceSessionID       string    `json:"source_session_id,omitempty"`
	SourceTurnID          string    `json:"source_turn_id,omitempty"`
	TurnID                string    `json:"turn_id,omitempty"`
	AgentProfileID        string    `json:"agent_profile_id,omitempty"`
	AgentType             string    `json:"agent_type,omitempty"`
	Provider              string    `json:"provider,omitempty"`
	UsageBindingID        string    `json:"usage_binding_id,omitempty"`
	Model                 string    `json:"model,omitempty"`
	ProviderThreadID      string    `json:"provider_thread_id,omitempty"`
	ProviderTurnID        string    `json:"provider_turn_id,omitempty"`
	ProviderResponseID    string    `json:"provider_response_id,omitempty"`
	NativeScope           string    `json:"native_scope,omitempty"`
	MeasurementSource     string    `json:"measurement_source,omitempty"`
	UsageCompleteness     string    `json:"usage_completeness,omitempty"`
	CostSource            string    `json:"cost_source,omitempty"`
	PricingCatalogVersion string    `json:"pricing_catalog_version,omitempty"`
	Before                Values    `json:"before"`
	After                 Values    `json:"after"`
	OccurredAt            time.Time `json:"occurred_at"`
	Reason                string    `json:"reason,omitempty"`
	EvidenceRef           string    `json:"evidence_ref,omitempty"`
}

// AdditionTurnKey identifies the coverage a proved addition reserves.
func (e Entry) AdditionTurnKey() string {
	var parts []string
	if e.ProviderTurnID != "" {
		parts = []string{"native", e.Provider, e.ProviderThreadID, e.ProviderTurnID}
	} else {
		parts = []string{"local", e.SessionID, e.TurnID}
	}
	raw, _ := json.Marshal(parts)
	return string(raw)
}

// AdmissionLockKey serializes live admission and correction within a workspace.
func AdmissionLockKey(workspaceID string) string {
	return "usage-repair-admission:" + workspaceID
}

// Delta returns the effective component change contributed by e.
func (e Entry) Delta() Values {
	if e.Kind == "add" {
		return e.After
	}
	return Values{
		TokensIn:          e.After.TokensIn - e.Before.TokensIn,
		TokensCachedRead:  e.After.TokensCachedRead - e.Before.TokensCachedRead,
		TokensCachedWrite: e.After.TokensCachedWrite - e.Before.TokensCachedWrite,
		TokensOut:         e.After.TokensOut - e.Before.TokensOut,
		TokensTotal:       e.After.TokensTotal - e.Before.TokensTotal,
		CostSubcents:      e.After.CostSubcents - e.Before.CostSubcents,
	}
}

// Inverse returns the reviewed reversal entry for undo.
func (e Entry) Inverse() Entry {
	inverse := e
	inverse.Before, inverse.After = e.After, e.Before
	switch e.Kind {
	case "add":
		inverse.Kind = "adjust"
		inverse.Before = e.After
		inverse.After = Values{}
	case "move":
		// Reverse attribution moves back to the recorded source owner.
		inverse.TaskID, inverse.SourceTaskID = e.SourceTaskID, e.TaskID
		inverse.SessionID, inverse.SourceSessionID = e.SourceSessionID, e.SessionID
		inverse.TurnID, inverse.SourceTurnID = e.SourceTurnID, e.TurnID
	}
	return inverse
}
