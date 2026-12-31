package plugins

import (
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// Open task list for the tasks recipe. It is one bounded read with no cursor:
// the client raises the limit to see more.

const (
	openTasksDefaultLimit = 50
	openTasksMaxLimit     = 200
	openTasksTitleRunes   = 200

	openActivityWorking    = "working"
	openActivityBackground = "background"
	openActivityWaiting    = "waiting"
)

type dataOpenTask struct {
	dataTask
	State     string `json:"state"`
	StepName  string `json:"stepName"`
	StepOrder int    `json:"stepOrder"`
	Activity  string `json:"activity"`
}

type dataOpenStep struct {
	Name  string `json:"name"`
	Order int    `json:"order"`
}

type dataOpenTasks struct {
	Items []dataOpenTask `json:"items"`
	Total int            `json:"total"`
	Steps []dataOpenStep `json:"steps"`
}

type openStepMeta struct {
	name  string
	order int
}

func openTasksLimit(raw string) int {
	limit, err := strconv.Atoi(raw)
	if err != nil || limit < openTasksDefaultLimit {
		return openTasksDefaultLimit
	}
	if limit > openTasksMaxLimit {
		return openTasksMaxLimit
	}
	return limit
}

func openTasksVisible(workflows []*models.Workflow) map[string]bool {
	visible := make(map[string]bool, len(workflows))
	for _, workflow := range workflows {
		if workflow != nil {
			visible[workflow.ID] = true
		}
	}
	return visible
}

func openTaskKept(task *models.Task, workspaceID string, visible map[string]bool) bool {
	if task == nil || task.WorkspaceID != workspaceID || task.IsEphemeral || task.ArchivedAt != nil {
		return false
	}
	if configMode, _ := task.Metadata["config_mode"].(bool); configMode {
		return false
	}
	if !visible[task.WorkflowID] {
		return false
	}
	return task.State != v1.TaskStateCompleted && task.State != v1.TaskStateCancelled
}

func openTasksCutTitle(title string) string {
	runes := []rune(title)
	if len(runes) <= openTasksTitleRunes {
		return title
	}
	return string(runes[:openTasksTitleRunes])
}

func openTaskActivity(aggregate v1.ForegroundActivity, sessions []*models.TaskSession) string {
	if aggregate == v1.ForegroundActivityBackground {
		return openActivityBackground
	}
	waiting := false
	for _, session := range sessions {
		if session == nil {
			continue
		}
		if session.State == models.TaskSessionStateRunning || session.State == models.TaskSessionStateStarting {
			return openActivityWorking
		}
		if session.State == models.TaskSessionStateWaitingForInput {
			waiting = true
		}
	}
	if waiting {
		return openActivityWaiting
	}
	return ""
}

func (c *Controller) dataOpenTasks(ctx *gin.Context) {
	request, ok := c.authorizeData(ctx, dataResourceTasks, dataResourceSessions)
	if !ok {
		return
	}
	body := ctx.Request.Context()
	workflows, err := request.source.ListWorkflows(body, request.workspaceID, false)
	if err != nil {
		dataSourceFail(ctx, err)
		return
	}
	tasks, err := request.workflowTasks(body, "")
	if err != nil {
		dataSourceFail(ctx, err)
		return
	}
	visible := openTasksVisible(workflows)
	kept := make([]*models.Task, 0, len(tasks))
	for _, task := range tasks {
		if openTaskKept(task, request.workspaceID, visible) {
			kept = append(kept, task)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool {
		if !kept[i].UpdatedAt.Equal(kept[j].UpdatedAt) {
			return kept[i].UpdatedAt.After(kept[j].UpdatedAt)
		}
		return kept[i].ID < kept[j].ID
	})
	total := len(kept)
	steps, ok := c.openTaskSteps(ctx, request, workflows, kept)
	if !ok {
		return
	}
	limit := openTasksLimit(ctx.Query("limit"))
	if len(kept) > limit {
		kept = kept[:limit]
	}
	items := make([]dataOpenTask, 0, len(kept))
	ids := make([]string, 0, len(kept))
	stepIDs := make([]string, 0, len(kept))
	seenStep := map[string]bool{}
	for _, task := range kept {
		items = append(items, dataOpenTask{
			dataTask: dataTask{
				ID: task.ID, Title: openTasksCutTitle(task.Title), WorkflowID: task.WorkflowID,
				StepID: task.WorkflowStepID, Version: task.UpdatedAt.UTC().Format(time.RFC3339Nano),
			},
			State: string(task.State),
		})
		ids = append(ids, task.ID)
		if task.WorkflowStepID != "" && !seenStep[task.WorkflowStepID] {
			seenStep[task.WorkflowStepID] = true
			stepIDs = append(stepIDs, task.WorkflowStepID)
		}
	}
	stepMeta, ok := c.openTaskStepMeta(ctx, request, stepIDs)
	if !ok {
		return
	}
	sessions, err := request.source.BatchGetSessionsForTasks(body, ids)
	if err != nil {
		dataSourceFail(ctx, err)
		return
	}
	for i := range items {
		step := stepMeta[items[i].StepID]
		items[i].StepName, items[i].StepOrder = step.name, step.order
		taskSessions := sessions[items[i].ID]
		items[i].Activity = openTaskActivity(
			request.source.TaskForegroundActivityForSessions(taskSessions), taskSessions,
		)
	}
	dataValue(ctx, dataOpenTasks{Items: items, Total: total, Steps: steps})
}

func (c *Controller) openTaskSteps(
	ctx *gin.Context,
	request dataRequest,
	workflows []*models.Workflow,
	kept []*models.Task,
) ([]dataOpenStep, bool) {
	active := make(map[string]bool, len(kept))
	for _, task := range kept {
		active[task.WorkflowID] = true
	}
	steps := make([]dataOpenStep, 0)
	for _, workflow := range workflows {
		if workflow == nil || !active[workflow.ID] {
			continue
		}
		summaries, err := request.source.ListWorkflowStepSummaries(ctx.Request.Context(), workflow.ID)
		if err != nil {
			dataSourceFail(ctx, err)
			return nil, false
		}
		for _, step := range summaries {
			steps = append(steps, dataOpenStep{Name: step.Name, Order: step.Order})
		}
	}
	return steps, true
}

func (c *Controller) openTaskStepMeta(
	ctx *gin.Context, request dataRequest, stepIDs []string,
) (map[string]openStepMeta, bool) {
	steps := make(map[string]openStepMeta, len(stepIDs))
	for _, stepID := range stepIDs {
		name, order, err := request.source.GetWorkflowStepSummary(ctx.Request.Context(), stepID)
		if err != nil {
			dataSourceFail(ctx, err)
			return nil, false
		}
		steps[stepID] = openStepMeta{name: name, order: order}
	}
	return steps, true
}

func dataSourceFail(ctx *gin.Context, err error) {
	if dataAbsent(err) {
		dataFail(ctx, http.StatusForbidden, dataCodeDenied)
		return
	}
	dataFail(ctx, http.StatusServiceUnavailable, dataCodeUnavailable)
}
