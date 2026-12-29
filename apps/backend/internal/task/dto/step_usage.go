package dto

import (
	"strconv"
	"time"

	"github.com/kandev/kandev/internal/task/stepusage"
)

// UsageDurationDTO is a time in milliseconds. It is omitted when unknown.
type UsageDurationDTO struct {
	Ms      int64 `json:"ms"`
	Partial bool  `json:"partial,omitempty"`
}

// UsageCostDTO is a cost in subcents. It is omitted when unknown.
type UsageCostDTO struct {
	Subcents string `json:"subcents"`
	Partial  bool   `json:"partial,omitempty"`
}

// UsageTokensDTO holds token categories as decimal strings.
type UsageTokensDTO struct {
	In          string `json:"in"`
	CachedRead  string `json:"cached_read"`
	CachedWrite string `json:"cached_write"`
	Out         string `json:"out"`
	Thought     string `json:"thought"`
	Total       string `json:"total"`
	// ReasoningIncluded is already counted in Out.
	ReasoningIncluded string `json:"reasoning_included"`
}

// UsageAmountsDTO is the accepted usage behind a measurement.
type UsageAmountsDTO struct {
	Tokens            UsageTokensDTO `json:"tokens"`
	TokensUnavailable bool           `json:"tokens_unavailable,omitempty"`
	TokensPartial     bool           `json:"tokens_partial,omitempty"`
	Cost              *UsageCostDTO  `json:"cost,omitempty"`
	Events            int            `json:"events"`
	UnpricedEvents    int            `json:"unpriced_events"`
	EstimatedEvents   int            `json:"estimated_events"`
	CostSources       map[string]int `json:"cost_sources,omitempty"`
}

// UsageMeasureDTO is one row's or visit's measurements.
type UsageMeasureDTO struct {
	// AgentTime is the time in which at least one agent ran.
	AgentTime     *UsageDurationDTO `json:"agent_time,omitempty"`
	Usage         UsageAmountsDTO   `json:"usage"`
	Turns         int               `json:"turns"`
	UnpricedTurns int               `json:"unpriced_turns"`
	CoveredTurns  int               `json:"covered_turns"`
}

// WorkflowUsageVisitDTO is one stay in a step.
type WorkflowUsageVisitDTO struct {
	ID string `json:"id"`
	// Number counts visits to the step from 1; above 1 is a return.
	Number    int              `json:"number"`
	EnteredAt time.Time        `json:"entered_at"`
	ExitedAt  *time.Time       `json:"exited_at,omitempty"`
	ClosedAt  *time.Time       `json:"closed_at,omitempty"`
	Current   bool             `json:"current,omitempty"`
	Measure   UsageMeasureDTO  `json:"measure"`
	Sessions  []string         `json:"session_ids"`
	Profiles  []string         `json:"agent_profile_ids"`
	Models    []string         `json:"models"`
	Child     *UsageAmountsDTO `json:"child,omitempty"`
}

// WorkflowUsageStepDTO is one step row.
type WorkflowUsageStepDTO struct {
	Key          string          `json:"key"`
	Name         string          `json:"name,omitempty"`
	Removed      bool            `json:"removed,omitempty"`
	Other        bool            `json:"other,omitempty"`
	WorkflowID   string          `json:"workflow_id,omitempty"`
	WorkflowName string          `json:"workflow_name,omitempty"`
	Measure      UsageMeasureDTO `json:"measure"`
	// VisitCount covers every visit, including those on other pages.
	VisitCount int                     `json:"visit_count"`
	Visits     []WorkflowUsageVisitDTO `json:"visits"`
	// Unresolved is the step's work that no visit can be named for. Measure
	// includes it.
	Unresolved *UsageMeasureDTO `json:"unresolved,omitempty"`
}

// TaskWorkflowUsageDTO is one task's usage by workflow step.
type TaskWorkflowUsageDTO struct {
	UsageSource  string    `json:"usage_source,omitempty"`
	UsagePending bool      `json:"usage_pending,omitempty"`
	TaskID       string    `json:"task_id"`
	AsOf         time.Time `json:"as_of"`
	// Activity is "running", "waiting_for_user" or absent.
	Activity     string                 `json:"activity,omitempty"`
	WorkflowName string                 `json:"workflow_name,omitempty"`
	SessionCount int                    `json:"session_count"`
	ClosedAt     *time.Time             `json:"closed_at,omitempty"`
	Totals       UsageMeasureDTO        `json:"totals"`
	Steps        []WorkflowUsageStepDTO `json:"steps"`
	Unattributed *UsageMeasureDTO       `json:"unattributed,omitempty"`
	VisitCount   int                    `json:"visit_count"`
	HiddenVisits int                    `json:"hidden_visits"`
	NextBefore   string                 `json:"next_before,omitempty"`
}

// ToTaskWorkflowUsageDTO renders a calculated breakdown.
func ToTaskWorkflowUsageDTO(taskID string, report *stepusage.Report) TaskWorkflowUsageDTO {
	out := TaskWorkflowUsageDTO{
		UsageSource: report.UsageSource, UsagePending: report.UsagePending,
		TaskID: taskID, AsOf: report.AsOf, Activity: string(report.Activity), WorkflowName: report.WorkflowName,
		SessionCount: report.SessionCount, ClosedAt: report.ClosedAt,
		Totals: ToUsageMeasureDTO(report.Totals), Steps: make([]WorkflowUsageStepDTO, 0, len(report.Steps)),
		VisitCount: report.VisitCount, HiddenVisits: report.HiddenVisits,
	}
	if report.NextBefore != 0 {
		out.NextBefore = strconv.FormatInt(report.NextBefore, 10)
	}
	if report.Unattributed != nil {
		measure := ToUsageMeasureDTO(*report.Unattributed)
		out.Unattributed = &measure
	}
	for _, row := range report.Steps {
		step := WorkflowUsageStepDTO{
			Key: row.Step.Key, Name: row.Step.Name, Removed: row.Step.Removed, Other: row.Step.Other,
			WorkflowID: row.Step.WorkflowID, WorkflowName: row.Step.WorkflowName,
			Measure: ToUsageMeasureDTO(row.Measure), VisitCount: row.VisitCount,
			Visits: make([]WorkflowUsageVisitDTO, 0, len(row.Visits)),
		}
		if u := row.Unresolved; u.Turns > 0 || u.Usage.Events > 0 {
			measure := ToUsageMeasureDTO(u)
			step.Unresolved = &measure
		}
		for _, visit := range row.Visits {
			step.Visits = append(step.Visits, toWorkflowUsageVisitDTO(visit))
		}
		out.Steps = append(out.Steps, step)
	}
	return out
}

func toWorkflowUsageVisitDTO(visit stepusage.Visit) WorkflowUsageVisitDTO {
	out := WorkflowUsageVisitDTO{
		ID: strconv.FormatInt(visit.ID, 10), Number: visit.Number,
		EnteredAt: visit.EnteredAt, ExitedAt: visit.ExitedAt, ClosedAt: visit.ClosedAt, Current: visit.Current,
		Measure:  ToUsageMeasureDTO(visit.Measure),
		Sessions: visit.Sessions, Profiles: visit.Profiles, Models: visit.Models,
	}
	if visit.Child.Events > 0 {
		child := toUsageAmountsDTO(visit.Child)
		out.Child = &child
	}
	return out
}

// ToUsageMeasureDTO renders one measurement. Unknown values are omitted.
func ToUsageMeasureDTO(measure stepusage.Measure) UsageMeasureDTO {
	return UsageMeasureDTO{
		AgentTime: toUsageDurationDTO(measure.AgentTime),
		Usage:     toUsageAmountsDTO(measure.Usage), Turns: measure.Turns,
		UnpricedTurns: measure.UnpricedTurns, CoveredTurns: measure.CoveredTurns,
	}
}

func toUsageDurationDTO(sum stepusage.Sum) *UsageDurationDTO {
	if !sum.Known {
		return nil
	}
	return &UsageDurationDTO{Ms: sum.Value, Partial: sum.IsPartial()}
}

func toUsageAmountsDTO(usage stepusage.Usage) UsageAmountsDTO {
	decimal := func(v int64) string { return strconv.FormatInt(v, 10) }
	out := UsageAmountsDTO{
		Tokens: UsageTokensDTO{
			In: decimal(usage.Tokens.In), CachedRead: decimal(usage.Tokens.CachedRead),
			CachedWrite: decimal(usage.Tokens.CachedWrite), Out: decimal(usage.Tokens.Out),
			Thought: decimal(usage.Tokens.Thought), Total: decimal(usage.Tokens.Total),
			ReasoningIncluded: decimal(usage.Tokens.Reasoning),
		},
		Events: usage.Events, UnpricedEvents: usage.Unpriced, EstimatedEvents: usage.Estimated,
		CostSources: usage.CostSources, TokensUnavailable: !usage.HasTokens(), TokensPartial: usage.TokenPartial,
	}
	if cost := usage.Cost(); cost.Known {
		out.Cost = &UsageCostDTO{Subcents: decimal(cost.Value), Partial: cost.IsPartial()}
	}
	return out
}
