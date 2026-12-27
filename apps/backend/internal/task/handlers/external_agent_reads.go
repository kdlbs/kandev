package handlers

import (
	"errors"
	"math"
	"net/http"
	"sort"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth/authn"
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
func (h *TaskHandlers) ListWorkspaces(c *gin.Context, params apiv1.ListWorkspacesParams) {
	_, binding, ok := h.externalBinding(c)
	if !ok {
		return
	}
	if !binding.Extended {
		h.listLegacyExternalWorkspace(c, binding)
		return
	}
	limit := externalDefaultPageSize
	if params.Limit != nil {
		limit = *params.Limit
	}
	cursor := ""
	if params.Cursor != nil {
		cursor = *params.Cursor
	}
	if limit < 1 || limit > externalMaxPageSize || params.Cursor != nil && cursor == "" {
		writeExternalError(c, http.StatusBadRequest, "limit must be between 1 and 100 and cursor must not be empty")
		return
	}
	visible, err := h.externalVisibleWorkspaces(c, binding)
	if err != nil {
		h.writeExternalServiceError(c, err)
		return
	}
	start := workspaceCursorIndex(visible, cursor)
	end := min(start+limit, len(visible))
	page := make([]apiv1.Workspace, 0, end-start)
	for _, workspace := range visible[start:end] {
		operations, err := h.externalWorkspaceOperations(c, binding, workspace.ID)
		if err != nil {
			h.writeExternalServiceError(c, err)
			return
		}
		projected := externalWorkspace(workspace)
		projected.Operations = &operations
		page = append(page, projected)
	}
	response := apiv1.WorkspacesResponse{Workspaces: page}
	if end < len(visible) {
		cursor := visible[end-1].ID
		response.NextCursor = &cursor
	}
	c.JSON(http.StatusOK, response)
}

func (h *TaskHandlers) listLegacyExternalWorkspace(c *gin.Context, binding authn.ExternalAgentBinding) {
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

func (h *TaskHandlers) GetCapabilities(c *gin.Context) {
	identity, binding, ok := h.externalBinding(c)
	if !ok {
		return
	}
	visible, err := h.externalVisibleWorkspaces(c, binding)
	if err != nil {
		h.writeExternalServiceError(c, err)
		return
	}
	accessibleIDs := make([]string, 0, len(visible))
	readOperations := []string{"getCapabilities", "listWorkspaces"}
	writeOperations := []string{}
	for _, workspace := range visible {
		accessibleIDs = append(accessibleIDs, workspace.ID)
		operations, err := h.externalWorkspaceOperations(c, binding, workspace.ID)
		if err != nil {
			h.writeExternalServiceError(c, err)
			return
		}
		if len(operations.Read) > 0 {
			readOperations = append(readOperations, operations.Read...)
		}
		writeOperations = append(writeOperations, operations.Write...)
	}
	if binding.AllowsManagement("workspaces") &&
		binding.WorkspaceMode == authn.ExternalAgentWorkspaceModeAllAccessible {
		writeOperations = append(writeOperations, "createWorkspace")
	}
	organizationRead, organizationWrite := externalOrganizationProfileOperations(identity, binding)
	readOperations = uniqueSortedStrings(readOperations)
	writeOperations = uniqueSortedStrings(writeOperations)
	organizationRead = uniqueSortedStrings(organizationRead)
	organizationWrite = uniqueSortedStrings(organizationWrite)
	workspaceScope := apiv1.WorkspaceScope{Mode: apiv1.WorkspaceScopeMode(binding.WorkspaceMode)}
	if binding.WorkspaceMode == authn.ExternalAgentWorkspaceModeSelected {
		workspaceScope.WorkspaceIds = &accessibleIDs
	}
	managementGrants := make([]apiv1.CapabilitiesResponseManagementGrants, 0, len(binding.ManagementGrants))
	for _, grant := range binding.ManagementGrants {
		managementGrants = append(managementGrants, apiv1.CapabilitiesResponseManagementGrants(grant))
	}
	c.JSON(http.StatusOK, apiv1.CapabilitiesResponse{
		Access:                 apiv1.CapabilitiesResponseAccess(binding.Access),
		WorkspaceScope:         workspaceScope,
		ManagementGrants:       managementGrants,
		AccessibleWorkspaceIds: accessibleIDs,
		Operations: apiv1.ExternalOperations{
			Read: readOperations, Write: writeOperations,
			OrganizationRead: organizationRead, OrganizationWrite: organizationWrite,
		},
	})
}

func (h *TaskHandlers) externalVisibleWorkspaces(
	c *gin.Context, binding authn.ExternalAgentBinding,
) ([]*taskmodels.Workspace, error) {
	workspaces, err := h.service.ListWorkspacesWithAccessErrors(c.Request.Context())
	if err != nil {
		return nil, err
	}
	visible := make([]*taskmodels.Workspace, 0, len(workspaces))
	for _, workspace := range workspaces {
		if workspace != nil && binding.AllowsWorkspace(workspace.ID) {
			visible = append(visible, workspace)
		}
	}
	sort.Slice(visible, func(i, j int) bool { return visible[i].ID < visible[j].ID })
	return visible, nil
}

func workspaceCursorIndex(workspaces []*taskmodels.Workspace, cursor string) int {
	return sort.Search(len(workspaces), func(i int) bool { return workspaces[i].ID > cursor })
}

func (h *TaskHandlers) externalWorkspaceOperations(
	c *gin.Context, binding authn.ExternalAgentBinding, workspaceID string,
) (apiv1.WorkspaceOperations, error) {
	readable, err := h.externalScopeAvailable(c, workspaceID, authz.ScopeWorkspaceRead)
	if err != nil {
		return apiv1.WorkspaceOperations{}, err
	}
	operations := apiv1.WorkspaceOperations{Read: []string{}, Write: []string{}}
	if readable {
		operations.Read = []string{"getTaskOptions", "getTask", "listTasks"}
	}
	if !readable {
		return operations, nil
	}
	if binding.AllowsManagement("workspaces") {
		if err := h.appendExternalWorkspaceOperations(c, binding, workspaceID, &operations); err != nil {
			return apiv1.WorkspaceOperations{}, err
		}
	}
	if err := h.appendExternalSessionOperations(c, binding, workspaceID, &operations); err != nil {
		return apiv1.WorkspaceOperations{}, err
	}
	if err := h.appendExternalTaskOperations(c, binding, workspaceID, &operations); err != nil {
		return apiv1.WorkspaceOperations{}, err
	}
	if err := h.appendExternalProfileOperations(c, binding, workspaceID, &operations); err != nil {
		return apiv1.WorkspaceOperations{}, err
	}
	if err := h.appendExternalMCPOperations(c, binding, workspaceID, &operations); err != nil {
		return apiv1.WorkspaceOperations{}, err
	}
	operations.Write = uniqueSortedStrings(operations.Write)
	return operations, nil
}

func (h *TaskHandlers) appendExternalMCPOperations(
	c *gin.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	operations *apiv1.WorkspaceOperations,
) error {
	if h.externalMCP == nil ||
		!binding.AllowsManagement("workspaces", "configure_execution") {
		return nil
	}
	if h.externalMCP.CatalogAvailable() {
		operations.Read = append(operations.Read, "listMCPServers", "getMCPServer")
	}
	if h.externalMCP.SelectionsAvailable() &&
		binding.AllowsManagement("workspaces", "agent_profiles", "configure_execution") {
		operations.Read = append(operations.Read, "getAgentProfileMCPSelections")
	}
	canManage, err := h.externalScopeAvailable(c, workspaceID, authz.ScopeWorkspaceManage)
	if err != nil || !canManage {
		return err
	}
	if h.externalMCP.CatalogAvailable() {
		operations.Write = append(operations.Write, "createMCPServer", "updateMCPServer")
	}
	if h.externalMCP.SelectionsAvailable() &&
		binding.AllowsManagement("workspaces", "agent_profiles", "configure_execution") {
		operations.Write = append(operations.Write, "replaceAgentProfileMCPSelections")
	}
	return nil
}

func (h *TaskHandlers) appendExternalSessionOperations(
	c *gin.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	operations *apiv1.WorkspaceOperations,
) error {
	if !binding.AllowsManagement("sessions") {
		return nil
	}
	operations.Read = append(operations.Read, "listTaskSessions", "listQuestions")
	canPrompt, err := h.externalScopeAvailable(c, workspaceID, authz.ScopeSessionPrompt)
	if err != nil {
		return err
	}
	if canPrompt {
		operations.Read = append(operations.Read, "getTaskMessageReceipt")
		operations.Write = append(operations.Write,
			"startTaskSession", "resumeTaskSession", "sendTaskMessage", "respondQuestion")
	}
	canControl, err := h.externalScopeAvailable(c, workspaceID, authz.ScopeSessionControl)
	if err != nil {
		return err
	}
	if canControl {
		operations.Write = append(operations.Write, "stopTaskSession")
	}
	return nil
}

func (h *TaskHandlers) appendExternalTaskOperations(
	c *gin.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	operations *apiv1.WorkspaceOperations,
) error {
	canWrite, err := h.externalScopeAvailable(c, workspaceID, authz.ScopeTaskWrite)
	if err != nil || !canWrite {
		return err
	}
	if binding.CanCreate() {
		operations.Write = append(operations.Write, "submitTask")
	}
	if !binding.AllowsManagement(externalTaskManagementGrant) {
		return nil
	}
	operations.Write = append(operations.Write,
		"updateTask", "moveTask", "transferTask", "archiveTask", "unarchiveTask")
	if binding.AllowsManagement(externalTaskManagementGrant, "delete") {
		operations.Write = append(operations.Write, "preflightTaskDelete", "deleteTask")
	}
	return nil
}

func (h *TaskHandlers) appendExternalProfileOperations(
	c *gin.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	operations *apiv1.WorkspaceOperations,
) error {
	if !binding.AllowsManagement("agent_profiles") {
		return nil
	}
	workspace, err := h.service.GetWorkspace(c.Request.Context(), workspaceID)
	if err != nil {
		if errors.Is(err, repoerrors.ErrWorkspaceNotFound) || service.IsForbidden(err) {
			return nil
		}
		return err
	}
	if workspace == nil || workspace.OfficeWorkflowID == "" {
		return nil
	}
	canManage, err := h.externalScopeAvailable(c, workspaceID, authz.ScopeWorkspaceManage)
	if err != nil || !canManage {
		return err
	}
	operations.Read = append(operations.Read, "listOfficeAgentProfiles")
	operations.Write = append(operations.Write, "createOfficeAgentProfile", "updateOfficeAgentProfile")
	if binding.AllowsManagement("agent_profiles", "delete") {
		operations.Write = append(operations.Write, "deleteOfficeAgentProfile")
	}
	return nil
}

func externalOrganizationProfileOperations(
	identity authn.Identity,
	binding authn.ExternalAgentBinding,
) ([]string, []string) {
	if !binding.AllowsManagement("agent_profiles") || !identity.CanUseExternalAgentCredentials() {
		return []string{}, []string{}
	}
	subject := authz.Subject{
		UserID: identity.UserID, OrgID: identity.OrgID,
		OrgRole: authz.NormalizeOrgRole(string(identity.Role)),
	}
	if !authz.SubjectOrgScopes(subject).Has(authz.ScopeOrgConfigManage) {
		return []string{}, []string{}
	}
	read := []string{"listAgents", "listAgentProfiles"}
	write := []string{"createAgentProfile", "updateAgentProfile"}
	if binding.AllowsManagement("agent_profiles", "delete") {
		write = append(write, "deleteAgentProfile")
	}
	return read, write
}

func (h *TaskHandlers) appendExternalWorkspaceOperations(
	c *gin.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	operations *apiv1.WorkspaceOperations,
) error {
	operations.Read = append(operations.Read,
		"getWorkspace", "listWorkflows", "getWorkflow", "listWorkflowSteps", "getWorkflowStep")
	canCreateWorkflow, err := h.externalScopeAvailable(c, workspaceID, authz.ScopeWorkspaceConfigure)
	if err != nil {
		return err
	}
	if canCreateWorkflow {
		operations.Write = append(operations.Write, "createWorkflow")
	}
	canConfigureWorkspace, err := h.externalScopeAvailable(c, workspaceID, authz.ScopeWorkspaceConfigure)
	if err != nil || !canConfigureWorkspace {
		return err
	}
	operations.Write = append(operations.Write,
		"updateWorkspace", "updateWorkflow", "createWorkflowStep", "updateWorkflowStep")
	canManageWorkspace, err := h.externalScopeAvailable(c, workspaceID, authz.ScopeWorkspaceManage)
	if err != nil {
		return err
	}
	if canManageWorkspace && binding.AllowsManagement("workspaces", "delete") {
		operations.Write = append(operations.Write, "deleteWorkspace")
	}
	if binding.AllowsManagement("workspaces", "delete") {
		operations.Write = append(operations.Write, "deleteWorkflow", "deleteWorkflowStep")
	}
	if binding.AllowsManagement("workspaces", "configure_execution") {
		operations.Write = append(operations.Write, "reorderWorkflowSteps")
	}
	return nil
}

func uniqueSortedStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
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
	createTask := false
	if binding.CanCreate() {
		createTask, err = h.externalScopeAvailable(c, workspaceID, authz.ScopeTaskWrite)
		if err != nil {
			h.writeExternalServiceError(c, err)
			return
		}
	}
	startAgent := false
	if workspace.OfficeWorkflowID == "" && binding.CanStart() {
		startAgent, err = h.externalScopeAvailable(c, workspaceID, authz.ScopeSessionPrompt)
		if err != nil {
			h.writeExternalServiceError(c, err)
			return
		}
	}
	options := apiv1.TaskOptions{
		Workflows:    externalWorkflows(workflows),
		Repositories: externalRepositories(repositories),
		Agents:       agents,
		Projects:     projects,
		Capabilities: apiv1.Capabilities{
			CreateTask: createTask,
			StartAgent: startAgent,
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
	archive := apiv1.Active
	if params.Archive != nil {
		archive = *params.Archive
	}
	if !archive.Valid() {
		writeExternalError(c, http.StatusBadRequest, "archive must be active, archived, or all")
		return
	}
	if archive != apiv1.Active {
		if !binding.AllowsManagement(externalTaskManagementGrant) {
			writeExternalError(c, http.StatusForbidden, "archived task listing requires the tasks grant")
			return
		}
		if err := h.service.AuthorizeWorkspaceScope(c.Request.Context(), workspaceID, authz.ScopeTaskWrite); err != nil {
			h.writeExternalServiceError(c, err)
			return
		}
	}
	page, pageSize, ok := externalPagination(c, params)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	includeArchived := archive != apiv1.Active
	onlyArchived := archive == apiv1.Archived
	tasks, total, err := h.service.ListTasksByWorkspaceWithArchiveMode(
		ctx, workspaceID, "", "", "", page, pageSize, usermodels.TasksListSortDefault,
		includeArchived, false, false, true, onlyArchived,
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
