package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/kandev/kandev/internal/office/models"
	runsmodels "github.com/kandev/kandev/internal/runs/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

const runEventAuthorExclusion = "routing.author_exclusion"

const authorExclusionReasonNoAuthor = "no_author_provider"

type authorExclusion struct {
	Applies        bool
	AuthorProvider string
}

// resolveAuthorExclusion evaluates the seat-step author-provider exclusion
// from the run's queued task and step. It runs for every launch so retries and
// park lifts re-read the latest work-stage author.
func (si *SchedulerIntegration) resolveAuthorExclusion(
	ctx context.Context, run *runsmodels.Run, agent *models.AgentInstance,
) (authorExclusion, error) {
	taskID, stepID := runTaskAndStep(run.Payload)
	if taskID == "" || stepID == "" || run == nil || agent == nil {
		return authorExclusion{}, nil
	}
	events, err := si.svc.repo.GetWorkflowStepEvents(ctx, stepID)
	if err != nil {
		return authorExclusion{}, err
	}
	roles := wfmodels.AuthorProviderExclusionRoles(events)
	if len(roles) == 0 {
		return authorExclusion{}, nil
	}
	seated, err := si.agentHoldsSeatInRoles(ctx, taskID, stepID, agent.ID, roles)
	if err != nil || !seated {
		return authorExclusion{}, err
	}
	author, err := si.svc.repo.GetTaskAuthorProvider(ctx, taskID)
	if err != nil {
		return authorExclusion{}, err
	}
	return authorExclusion{Applies: true, AuthorProvider: author}, nil
}

func (si *SchedulerIntegration) agentHoldsSeatInRoles(
	ctx context.Context, taskID, stepID, agentID string, roles map[string]bool,
) (bool, error) {
	seats, err := si.svc.repo.ListTaskParticipantsAtStep(ctx, taskID, stepID, "")
	if err != nil {
		return false, fmt.Errorf("list seats: %w", err)
	}
	for _, seat := range seats {
		if seat.AgentProfileID == agentID && roles[seat.Role] {
			return true, nil
		}
	}
	return false, nil
}

func (si *SchedulerIntegration) recordAuthorExclusion(
	ctx context.Context, runID string, excl authorExclusion,
) {
	payload := map[string]interface{}{"applied": false}
	if excl.AuthorProvider == "" {
		payload["reason"] = authorExclusionReasonNoAuthor
	} else {
		payload["applied"] = true
		payload["author_provider_id"] = excl.AuthorProvider
	}
	si.svc.AppendRunEvent(ctx, runID, runEventAuthorExclusion, "info", payload)
}

func runTaskAndStep(payload string) (string, string) {
	if payload == "" {
		return "", ""
	}
	var p struct {
		TaskID         string `json:"task_id"`
		WorkflowStepID string `json:"workflow_step_id"`
	}
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return "", ""
	}
	return p.TaskID, p.WorkflowStepID
}
