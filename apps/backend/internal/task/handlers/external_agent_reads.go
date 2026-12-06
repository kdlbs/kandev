package handlers

import (
	"errors"
	"math"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/externalagent/apiv1"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/task/service"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

const (
	externalDefaultPageSize = 50
	externalMaxPageSize     = 100
)

// ListWorkspaces implements GET /workspaces.
func (h *TaskHandlers) ListWorkspaces(c *gin.Context) {
	_, binding, ok := h.externalBinding(c)
	if !ok {
		return
	}
	workspaces := make([]apiv1.Workspace, 0, 1)
	workspace, err := h.service.GetWorkspace(c.Request.Context(), binding.WorkspaceID)
	if err != nil {
		if errors.Is(err, repoerrors.ErrWorkspaceNotFound) || service.IsForbidden(err) {
			c.JSON(http.StatusOK, apiv1.WorkspacesResponse{Workspaces: workspaces})
			return
		}
		h.writeExternalServiceError(c, err)
		return
	}
	if workspace != nil {
		workspaces = append(workspaces, externalWorkspace(workspace))
	}
	c.JSON(http.StatusOK, apiv1.WorkspacesResponse{Workspaces: workspaces})
}

// GetTaskOptions implements GET /workspaces/{workspace_id}/task-options.
func (h *TaskHandlers) GetTaskOptions(c *gin.Context, workspaceID string) {
	_, binding, ok := h.externalBinding(c)
	if !ok {
		return
	}
	if !h.requireExternalWorkspace(c, workspaceID, binding) {
		return
	}
	ctx := c.Request.Context()
	workflows, err := h.service.ListWorkflows(ctx, workspaceID, false)
	if err != nil {
		h.writeExternalServiceError(c, err)
		return
	}
	repositories, err := h.service.ListRepositories(ctx, workspaceID)
	if err != nil {
		h.writeExternalServiceError(c, err)
		return
	}
	workspace, err := h.service.GetWorkspace(ctx, workspaceID)
	if err != nil {
		h.writeExternalServiceError(c, err)
		return
	}
	agents, err := h.externalAgentCatalog(c)
	if err != nil {
		h.writeExternalServiceError(c, err)
		return
	}
	projects, err := h.externalOfficeProjects(c, workspace)
	if err != nil {
		h.writeExternalServiceError(c, err)
		return
	}
	options := apiv1.TaskOptions{
		Workflows:    externalWorkflows(workflows),
		Repositories: externalRepositories(repositories),
		Agents:       agents,
		Projects:     projects,
		Capabilities: apiv1.Capabilities{
			CreateTask: binding.CanCreate() && h.externalHoldsScope(c, workspaceID, authz.ScopeTaskWrite),
			// Explicit launch is a Kanban-only create option. Office tasks use
			// the workflow's configured runner and automation.
			StartAgent: workspace.OfficeWorkflowID == "" && binding.CanStart() &&
				h.externalHoldsScope(c, workspaceID, authz.ScopeSessionPrompt),
		},
	}
	c.JSON(http.StatusOK, options)
}

// ListTasks implements GET /workspaces/{workspace_id}/tasks.
func (h *TaskHandlers) ListTasks(c *gin.Context, workspaceID string, params apiv1.ListTasksParams) {
	_, binding, ok := h.externalBinding(c)
	if !ok {
		return
	}
	if !h.requireExternalWorkspace(c, workspaceID, binding) {
		return
	}
	page, pageSize, ok := externalPagination(c, params)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	tasks, total, err := h.service.ListTasksByWorkspaceWithArchiveMode(
		ctx, workspaceID, "", "", "", page, pageSize, usermodels.TasksListSortDefault,
		false, false, false, true, false,
	)
	if err != nil {
		h.writeExternalServiceError(c, err)
		return
	}
	primary, err := h.primarySessionIDs(c, taskIDsOf(tasks))
	if err != nil {
		h.writeExternalServiceError(c, err)
		return
	}
	summaries := make([]apiv1.Task, 0, len(tasks))
	for _, task := range tasks {
		if task == nil {
			continue
		}
		summaries = append(summaries, externalTask(task, primary[task.ID]))
	}
	c.JSON(http.StatusOK, apiv1.TaskList{Tasks: summaries, Total: total})
}

// GetTask implements GET /workspaces/{workspace_id}/tasks/{task_id}.
func (h *TaskHandlers) GetTask(c *gin.Context, workspaceID, taskID string) {
	_, binding, ok := h.externalBinding(c)
	if !ok {
		return
	}
	if !h.requireExternalWorkspace(c, workspaceID, binding) {
		return
	}
	task, err := h.service.GetTask(c.Request.Context(), taskID)
	if err != nil {
		h.writeExternalServiceError(c, err)
		return
	}
	if task == nil || task.WorkspaceID != workspaceID || !externalTaskVisible(task) {
		writeExternalError(c, http.StatusNotFound, "task not found")
		return
	}
	primary, err := h.primarySessionIDs(c, []string{task.ID})
	if err != nil {
		h.writeExternalServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, externalTask(task, primary[task.ID]))
}

func (h *TaskHandlers) externalAgentCatalog(c *gin.Context) ([]apiv1.Agent, error) {
	if h.externalAgents == nil {
		return []apiv1.Agent{}, nil
	}
	result, err := h.externalAgents.ListAgents(c.Request.Context())
	if err != nil {
		return nil, err
	}
	if result == nil {
		return []apiv1.Agent{}, nil
	}
	agents := make([]apiv1.Agent, 0, len(result.Agents))
	for _, agent := range result.Agents {
		if agent.WorkspaceID != nil && *agent.WorkspaceID != "" {
			continue
		}
		profiles := make([]apiv1.AgentProfile, 0, len(agent.Profiles))
		for _, profile := range agent.Profiles {
			if !profile.Enabled {
				continue
			}
			profiles = append(profiles, apiv1.AgentProfile{Id: profile.ID, Name: profile.Name})
		}
		agents = append(agents, apiv1.Agent{Id: agent.ID, Name: agent.Name, Profiles: profiles})
	}
	return agents, nil
}

func (h *TaskHandlers) externalOfficeProjects(c *gin.Context, workspace *taskmodels.Workspace) ([]apiv1.Project, error) {
	if h.externalProjects == nil || workspace == nil || workspace.OfficeWorkflowID == "" {
		return []apiv1.Project{}, nil
	}
	projects, err := h.externalProjects.ListProjectsForExternalAgent(c.Request.Context(), workspace.ID)
	if err != nil {
		return nil, err
	}
	result := make([]apiv1.Project, 0, len(projects))
	for _, project := range projects {
		result = append(result, apiv1.Project{Id: project.ID, Name: project.Name})
	}
	return result, nil
}

func (h *TaskHandlers) externalHoldsScope(c *gin.Context, workspaceID string, scope authz.Scope) bool {
	return h.service.AuthorizeWorkspaceScope(c.Request.Context(), workspaceID, scope) == nil
}

func (h *TaskHandlers) primarySessionIDs(c *gin.Context, taskIDs []string) (map[string]*string, error) {
	result := map[string]*string{}
	if len(taskIDs) == 0 {
		return result, nil
	}
	observations, err := h.service.BatchGetTaskSessionSummaryObservations(c.Request.Context(), taskIDs)
	if err != nil {
		return nil, err
	}
	for taskID, taskObservations := range observations {
		for _, observation := range taskObservations {
			if observation != nil && observation.IsPrimary && observation.ID != "" {
				id := observation.ID
				result[taskID] = &id
				break
			}
		}
	}
	return result, nil
}

func externalPagination(c *gin.Context, params apiv1.ListTasksParams) (int, int, bool) {
	page := 1
	if params.Page != nil {
		page = *params.Page
	}
	pageSize := externalDefaultPageSize
	if params.PageSize != nil {
		pageSize = *params.PageSize
	}
	if page < 1 || pageSize < 1 || pageSize > externalMaxPageSize ||
		page-1 > math.MaxInt/pageSize {
		writeExternalError(c, http.StatusBadRequest, "page must be at least 1 and page_size must be between 1 and 100")
		return 0, 0, false
	}
	return page, pageSize, true
}

func externalWorkspace(workspace *taskmodels.Workspace) apiv1.Workspace {
	mode := "kanban"
	if workspace.OfficeWorkflowID != "" {
		mode = "office"
	}
	return apiv1.Workspace{Id: workspace.ID, Name: workspace.Name, Mode: apiv1.WorkspaceMode(mode)}
}

func externalWorkflows(workflows []*taskmodels.Workflow) []apiv1.Workflow {
	result := make([]apiv1.Workflow, 0, len(workflows))
	for _, workflow := range workflows {
		if workflow == nil {
			continue
		}
		result = append(result, apiv1.Workflow{Id: workflow.ID, Name: workflow.Name})
	}
	return result
}

func externalRepositories(repositories []*taskmodels.Repository) []apiv1.Repository {
	result := make([]apiv1.Repository, 0, len(repositories))
	for _, repository := range repositories {
		if repository == nil {
			continue
		}
		entry := apiv1.Repository{Id: repository.ID, Name: repository.Name}
		if repository.DefaultBranch != "" {
			entry.DefaultBranch = &repository.DefaultBranch
		}
		result = append(result, entry)
	}
	return result
}

func externalTask(task *taskmodels.Task, primarySessionID *string) apiv1.Task {
	summary := apiv1.Task{
		Id:             task.ID,
		Title:          task.Title,
		State:          string(task.State),
		Priority:       task.Priority,
		WorkflowId:     task.WorkflowID,
		WorkflowStepId: task.WorkflowStepID,
		UpdatedAt:      task.UpdatedAt,
	}
	if task.ProjectID != "" {
		summary.ProjectId = &task.ProjectID
	}
	if task.QueuedForStepID != "" {
		summary.QueuedForStepId = &task.QueuedForStepID
	}
	if task.ExternalID != "" {
		summary.ExternalId = &task.ExternalID
	}
	summary.PrimarySessionId = primarySessionID
	return summary
}

func taskIDsOf(tasks []*taskmodels.Task) []string {
	ids := make([]string, 0, len(tasks))
	for _, task := range tasks {
		if task != nil {
			ids = append(ids, task.ID)
		}
	}
	return ids
}

func externalTaskVisible(task *taskmodels.Task) bool {
	return task != nil && !task.IsEphemeral && !isConfigTask(task)
}

func isConfigTask(task *taskmodels.Task) bool {
	if task == nil || task.Metadata == nil {
		return false
	}
	switch value := task.Metadata["config_mode"].(type) {
	case bool:
		return value
	case string:
		return value == queryValueTrue || value == "1"
	case float64:
		return value == 1
	default:
		return false
	}
}
