package dto

import (
	"sort"
	"strconv"
	"time"

	"github.com/kandev/kandev/internal/analytics/models"
	taskdto "github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/stepusage"
)

// WorkflowUsageStepDTO is one step row across tasks.
type WorkflowUsageStepDTO struct {
	Key          string                  `json:"key"`
	Name         string                  `json:"name,omitempty"`
	Removed      bool                    `json:"removed,omitempty"`
	Other        bool                    `json:"other,omitempty"`
	WorkflowID   string                  `json:"workflow_id,omitempty"`
	WorkflowName string                  `json:"workflow_name,omitempty"`
	Measure      taskdto.UsageMeasureDTO `json:"measure"`
	Tasks        int                     `json:"tasks"`
	Visits       int                     `json:"visits"`
	// MedianMs and P90Ms are omitted with no sample.
	MedianMs *int64 `json:"median_ms,omitempty"`
	P90Ms    *int64 `json:"p90_ms,omitempty"`
	Samples  int    `json:"samples"`
	// ModelCost is cost in subcents by model.
	ModelCost map[string]string `json:"model_cost,omitempty"`
}

// WorkflowUsageCompletionDTO is the lifetime usage of completed tasks.
type WorkflowUsageCompletionDTO struct {
	Start *time.Time              `json:"start,omitempty"`
	Tasks int                     `json:"tasks"`
	Usage taskdto.UsageAmountsDTO `json:"usage"`
}

// WorkflowUsageSummaryDTO is the report over all rows.
type WorkflowUsageSummaryDTO struct {
	Measure     taskdto.UsageMeasureDTO    `json:"measure"`
	Tasks       int                        `json:"tasks"`
	ReturnTasks int                        `json:"return_tasks"`
	Repeat      taskdto.UsageAmountsDTO    `json:"repeat"`
	Completed   WorkflowUsageCompletionDTO `json:"completed"`
	// ExcludedCompleted counts completed tasks with no completion time.
	ExcludedCompleted int `json:"excluded_completed"`
	UnreconciledTasks int `json:"unreconciled_tasks,omitempty"`
}

// WorkflowUsageOptionDTO is one selectable filter value.
type WorkflowUsageOptionDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// WorkflowUsageOptionsDTO holds the filter choices. Models are ordered by cost
// without the profile and model filters, so colors stay stable.
type WorkflowUsageOptionsDTO struct {
	Workflows     []WorkflowUsageOptionDTO `json:"workflows"`
	Repositories  []WorkflowUsageOptionDTO `json:"repositories"`
	AgentProfiles []string                 `json:"agent_profile_ids"`
	Models        []string                 `json:"models"`
}

// WorkflowUsageReportDTO is one workspace's step statistics.
type WorkflowUsageReportDTO struct {
	AsOf time.Time `json:"as_of"`
	// Filtered is true under an agent or model filter, where elapsed, waiting
	// and percentiles are unavailable.
	Filtered     bool                         `json:"filtered"`
	Summary      WorkflowUsageSummaryDTO      `json:"summary"`
	Steps        []WorkflowUsageStepDTO       `json:"steps"`
	Unattributed *WorkflowUsageStepDTO        `json:"unattributed,omitempty"`
	Trend        []WorkflowUsageCompletionDTO `json:"trend"`
	Options      WorkflowUsageOptionsDTO      `json:"options"`
}

// WorkflowUsageTaskDTO is one task's contribution to a step row.
type WorkflowUsageTaskDTO struct {
	TaskID  string                  `json:"task_id"`
	Title   string                  `json:"title"`
	Measure taskdto.UsageMeasureDTO `json:"measure"`
	Visits  int                     `json:"visits"`
}

// WorkflowUsageTaskPageDTO is one page of contributing tasks.
type WorkflowUsageTaskPageDTO struct {
	Tasks      []WorkflowUsageTaskDTO `json:"tasks"`
	Total      int                    `json:"total"`
	NextOffset *int                   `json:"next_offset,omitempty"`
}

func toWorkflowUsageStepDTO(stats stepusage.StepStats) WorkflowUsageStepDTO {
	out := WorkflowUsageStepDTO{
		Key: stats.Step.Key, Name: stats.Step.Name, Removed: stats.Step.Removed, Other: stats.Step.Other,
		WorkflowID: stats.Step.WorkflowID, WorkflowName: stats.Step.WorkflowName,
		Measure: taskdto.ToUsageMeasureDTO(stats.Measure), Tasks: stats.Tasks, Visits: stats.Visits,
		MedianMs: stats.Median, P90Ms: stats.P90, Samples: stats.Samples,
	}
	for model, cost := range stats.Measure.Usage.ModelCost {
		if out.ModelCost == nil {
			out.ModelCost = map[string]string{}
		}
		out.ModelCost[model] = strconv.FormatInt(cost, 10)
	}
	return out
}

func usageAmounts(usage stepusage.Usage) taskdto.UsageAmountsDTO {
	return taskdto.ToUsageMeasureDTO(stepusage.Measure{Usage: usage}).Usage
}

// ToWorkflowUsageReportDTO renders a calculated workspace report.
func ToWorkflowUsageReportDTO(report *models.WorkflowUsage, filtered bool) WorkflowUsageReportDTO {
	aggregate := report.Aggregate
	out := WorkflowUsageReportDTO{
		AsOf: report.AsOf, Filtered: filtered,
		Summary: WorkflowUsageSummaryDTO{
			Measure: taskdto.ToUsageMeasureDTO(aggregate.Totals), Tasks: aggregate.Tasks,
			ReturnTasks: aggregate.ReturnTasks, Repeat: usageAmounts(aggregate.Repeat),
			Completed: WorkflowUsageCompletionDTO{
				Tasks: aggregate.CompletedTasks, Usage: usageAmounts(aggregate.Completed),
			},
			ExcludedCompleted: report.ExcludedCompleted,
			UnreconciledTasks: report.UnreconciledTasks,
		},
		Steps:   make([]WorkflowUsageStepDTO, 0, len(aggregate.Steps)),
		Trend:   make([]WorkflowUsageCompletionDTO, 0, len(aggregate.Trend)),
		Options: toWorkflowUsageOptionsDTO(report),
	}
	for _, stats := range aggregate.Steps {
		out.Steps = append(out.Steps, toWorkflowUsageStepDTO(stats))
	}
	if aggregate.Unattributed != nil {
		row := toWorkflowUsageStepDTO(*aggregate.Unattributed)
		out.Unattributed = &row
	}
	for _, point := range aggregate.Trend {
		start := point.Start
		out.Trend = append(out.Trend, WorkflowUsageCompletionDTO{
			Start: &start, Tasks: point.Tasks, Usage: usageAmounts(point.Usage),
		})
	}
	return out
}

func toWorkflowUsageOptionsDTO(report *models.WorkflowUsage) WorkflowUsageOptionsDTO {
	aggregate := report.Aggregate
	out := WorkflowUsageOptionsDTO{
		Workflows:     make([]WorkflowUsageOptionDTO, 0, len(aggregate.Workflows)),
		Repositories:  make([]WorkflowUsageOptionDTO, 0, len(report.Repositories)),
		AgentProfiles: make([]string, 0, len(aggregate.Profiles)),
		Models:        make([]string, 0, len(aggregate.ModelCost)),
	}
	for id, name := range aggregate.Workflows {
		out.Workflows = append(out.Workflows, WorkflowUsageOptionDTO{ID: id, Name: name})
	}
	sort.Slice(out.Workflows, func(i, j int) bool {
		a, z := out.Workflows[i], out.Workflows[j]
		if a.Name != z.Name {
			return a.Name < z.Name
		}
		return a.ID < z.ID
	})
	for _, repository := range report.Repositories {
		out.Repositories = append(out.Repositories, WorkflowUsageOptionDTO(repository))
	}
	for id := range aggregate.Profiles {
		out.AgentProfiles = append(out.AgentProfiles, id)
	}
	sort.Strings(out.AgentProfiles)
	for model := range aggregate.ModelCost {
		if model != "" {
			out.Models = append(out.Models, model)
		}
	}
	sort.Slice(out.Models, func(i, j int) bool {
		a, z := out.Models[i], out.Models[j]
		if aggregate.ModelCost[a] != aggregate.ModelCost[z] {
			return aggregate.ModelCost[a] > aggregate.ModelCost[z]
		}
		return a < z
	})
	return out
}

// ToWorkflowUsageTaskPageDTO slices the contributing tasks of one row.
func ToWorkflowUsageTaskPageDTO(rows []stepusage.TaskContribution, limit, offset int) WorkflowUsageTaskPageDTO {
	out := WorkflowUsageTaskPageDTO{Tasks: []WorkflowUsageTaskDTO{}, Total: len(rows)}
	if offset >= len(rows) {
		return out
	}
	end := min(offset+limit, len(rows))
	for _, row := range rows[offset:end] {
		out.Tasks = append(out.Tasks, WorkflowUsageTaskDTO{
			TaskID: row.ID, Title: row.Title,
			Measure: taskdto.ToUsageMeasureDTO(row.Measure), Visits: row.Visits,
		})
	}
	if end < len(rows) {
		out.NextOffset = &end
	}
	return out
}
