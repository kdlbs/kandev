package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/service"
	"github.com/kandev/kandev/internal/task/stepusage"
)

type workflowUsageRepo struct {
	usageTotalsRepo
	evidence stepusage.Evidence
}

func (r *workflowUsageRepo) ReadTaskStepUsage(context.Context, string, string, time.Time) (*stepusage.Evidence, error) {
	evidence := r.evidence
	return &evidence, nil
}

func newWorkflowUsageHandlers(t *testing.T, evidence stepusage.Evidence) *TaskHandlers {
	t.Helper()
	log := newTestLogger(t)
	repo := &workflowUsageRepo{evidence: evidence}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo, Usage: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	return &TaskHandlers{service: svc, logger: log}
}

// workflowUsageEvidence alternates a task between two steps with one turn per
// visit. The last turn has no price.
func workflowUsageEvidence(visits int) stepusage.Evidence {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	evidence := stepusage.Evidence{Input: stepusage.Input{
		Now: start.Add(time.Duration(visits) * time.Hour), WorkspaceID: "ws-b",
		Steps: map[string]stepusage.LiveStep{
			"impl":   {Name: "Implement", WorkflowID: "wf", WorkspaceID: "ws-b"},
			"review": {Name: "Review", WorkflowID: "wf", WorkspaceID: "ws-b", Position: 1},
		},
	}}
	for i := range visits {
		id, step := int64(i+1), []string{"impl", "review"}[i%2]
		at := start.Add(time.Duration(i) * time.Hour)
		end := at.Add(time.Minute)
		turnID := "turn-" + time.Duration(i).String()
		evidence.Input.Transitions = append(evidence.Input.Transitions, stepusage.Transition{
			ID: id, WorkflowID: "wf", StepID: step, WorkspaceID: "ws-b", OccurredAt: at,
		})
		stamp := stepusage.Stamp{StepID: step, TransitionID: id}
		evidence.Input.Turns = append(evidence.Input.Turns, stepusage.Turn{
			ID: turnID, SessionID: "sess", Stamp: stamp, StartedAt: at, EndedAt: &end,
		})
		event := stepusage.Event{
			TurnID: turnID, SessionID: "sess", Stamp: stamp, Cost: 5, CostSource: "actual",
			Tokens: stepusage.Tokens{Total: 10},
		}
		if i == visits-1 {
			event.Cost, event.CostSource = 0, stepusage.CostSourceUnpriced
		}
		evidence.Input.Events = append(evidence.Input.Events, event)
	}
	evidence.Ledger = stepusage.Ledger{
		Tokens: int64(visits) * 10, CostSubcents: int64(visits-1) * 5, Events: int64(visits), Turns: visits,
	}
	return evidence
}

func requestWorkflowUsage(t *testing.T, h *TaskHandlers, userID, query string) (int, dto.TaskWorkflowUsageDTO) {
	t.Helper()
	c, rec := taskUsageRequestAs(t, "/api/v1/tasks/task-b/usage/workflow"+query, userID,
		gin.Params{{Key: "id", Value: "task-b"}})
	h.httpGetTaskWorkflowUsage(c)
	var body dto.TaskWorkflowUsageDTO
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
	}
	return rec.Code, body
}

func TestTaskWorkflowUsage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	evidence := workflowUsageEvidence(3)
	evidence.Input.WaitingForInput = true
	h := newWorkflowUsageHandlers(t, evidence)

	if code, _ := requestWorkflowUsage(t, h, "user-a", ""); code != http.StatusNotFound {
		t.Fatalf("forbidden status = %d, want 404", code)
	}
	code, body := requestWorkflowUsage(t, h, "user-b", "")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	totals := body.Totals
	if totals.Usage.Tokens.Total != "30" || totals.Turns != 3 || totals.Usage.Cost == nil ||
		totals.Usage.Cost.Subcents != "10" || !totals.Usage.Cost.Partial ||
		totals.AgentTime == nil || totals.AgentTime.Ms != 180_000 || body.Activity != "waiting_for_user" {
		t.Fatalf("totals = %+v cost=%+v", totals, totals.Usage.Cost)
	}
	if len(body.Steps) != 2 || body.Steps[0].Name != "Implement" || body.Steps[1].Name != "Review" {
		t.Fatalf("steps = %+v", body.Steps)
	}
	if got := body.Steps[0].Visits[1]; got.Number != 2 || got.Measure.Usage.Cost != nil {
		t.Fatalf("unpriced return visit = %+v, want unknown cost", got)
	}
}

func TestTaskWorkflowUsageMismatchFails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	evidence := workflowUsageEvidence(2)
	evidence.Ledger.Tokens++
	h := newWorkflowUsageHandlers(t, evidence)

	if code, _ := requestWorkflowUsage(t, h, "user-b", ""); code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", code)
	}
}

func TestTaskWorkflowUsagePages(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := newWorkflowUsageHandlers(t, workflowUsageEvidence(240))
	count := func(body dto.TaskWorkflowUsageDTO) (visits, all int) {
		for _, step := range body.Steps {
			visits += len(step.Visits)
			all += step.VisitCount
		}
		return visits, all
	}

	_, first := requestWorkflowUsage(t, h, "user-b", "")
	visits, all := count(first)
	if visits != 200 || all != 240 || first.HiddenVisits != 40 || first.NextBefore == "" ||
		first.Totals.Turns != 240 {
		t.Fatalf("first page: visits=%d all=%d hidden=%d next=%q turns=%d",
			visits, all, first.HiddenVisits, first.NextBefore, first.Totals.Turns)
	}
	_, older := requestWorkflowUsage(t, h, "user-b", "?before="+first.NextBefore)
	visits, all = count(older)
	if visits != 40 || all != 240 || older.NextBefore != "" || older.Totals.Turns != 240 {
		t.Fatalf("older page: visits=%d all=%d next=%q turns=%d", visits, all, older.NextBefore, older.Totals.Turns)
	}
	if code, _ := requestWorkflowUsage(t, h, "user-b", "?before=nope"); code != http.StatusBadRequest {
		t.Fatalf("bad cursor status = %d, want 400", code)
	}
}
