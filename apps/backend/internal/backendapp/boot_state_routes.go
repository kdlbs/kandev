package backendapp

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/httpcookie"
	taskdto "github.com/kandev/kandev/internal/task/dto"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

func listingWorkspaceQuery(req *http.Request, acceptWorkspaceAlias bool) string {
	id := queryValue(req, "workspaceId")
	if id == "" && acceptWorkspaceAlias {
		return queryValue(req, "workspace")
	}
	return id
}

// Task creation uses workflow metadata independently of board snapshot completeness.
func (b bootStateBuilder) addTaskCreationSteps(ctx context.Context, state map[string]any, workspaceID string, workflows []*taskmodels.Workflow) {
	if b.p.services == nil || b.p.services.Workflow == nil {
		return
	}
	steps, err := b.p.services.Workflow.ListStepsByWorkspaceID(ctx, workspaceID)
	if err != nil {
		b.logBootError("list task creation workflow steps", err)
		return
	}
	allowed := make(map[string]bool, len(workflows))
	for _, workflow := range workflows {
		allowed[workflow.ID] = true
	}
	items := make([]map[string]any, 0, len(steps))
	for _, step := range steps {
		if step == nil || !allowed[step.WorkflowID] {
			continue
		}
		item := map[string]any{
			"id": step.ID, "workflow_id": step.WorkflowID, "name": step.Name, "position": step.Position,
		}
		if events := taskdto.FromWorkflowStepWithTimestamps(step).Events; events != nil {
			item["events"] = events
		}
		items = append(items, item)
	}
	state["creationSteps"] = map[string]any{"workspaceId": workspaceID, "items": items}
}

// tasksPageBootData builds the tasks page boot payload: workspaces, repositories, workflows, steps, tasks, and the user's settings.
func (b bootStateBuilder) tasksPageBootData(ctx context.Context, req *http.Request) (map[string]any, map[string]any) {
	if b.p.taskSvc == nil {
		return nil, nil
	}
	workspaces, err := b.p.taskSvc.ListWorkspaces(ctx)
	if err != nil {
		b.logBootError("list tasks page workspaces", err)
		return nil, nil
	}
	settings, hasSettings := b.userSettings(ctx)
	settingsWorkspaceID := ""
	var settingsRepositoryIDs []string
	storedWorkspaceID := ""
	settingsTasksListSort := ""
	settingsTasksListGroup := ""
	if hasSettings {
		settingsWorkspaceID = settings.Settings.WorkspaceID
		settingsTasksListSort = settings.Settings.TasksListSort
		settingsTasksListGroup = settings.Settings.TasksListGroup
		settingsRepositoryIDs = settings.Settings.RepositoryIDs
		storedWorkspaceID = settings.Settings.WorkspaceID
	}
	tasksListSort := tasksListSortForRoute(queryValue(req, "sort"), settingsTasksListSort)
	tasksListGroup := tasksListGroupForRoute(queryValue(req, "group"), settingsTasksListGroup)
	workspaceIDs := workspaceIDSet(workspaces)
	requestedWorkspaceID := ""
	var activeWorkspaceID string
	if b.p.features.Workbench {
		requestedWorkspaceID = listingWorkspaceQuery(req, true)
		activeWorkspaceID = firstValidID(
			workspaceIDs,
			requestedWorkspaceID,
			readActiveWorkspaceCookie(req),
			settingsWorkspaceID,
			firstWorkspaceID(workspaces),
		)
	} else {
		activeWorkspaceID = firstValidID(
			workspaceIDs,
			queryValue(req, "workspaceId"),
			queryValue(req, "workspace"),
			readActiveWorkspaceCookie(req),
			settingsWorkspaceID,
			firstWorkspaceID(workspaces),
		)
	}
	state := map[string]any{
		"workspaces": map[string]any{
			"items":    b.workspaceItemStates(ctx, workspaces),
			"activeId": nullString(activeWorkspaceID),
		},
	}
	if hasSettings {
		state["userSettings"] = mapUserSettingsState(settings, activeWorkspaceID)
	}
	if b.p.features.Workbench && requestedWorkspaceID != "" && activeWorkspaceID != requestedWorkspaceID {
		return state, nil
	}
	if activeWorkspaceID == "" {
		return state, map[string]any{"activeWorkspaceId": nil, "workflows": []any{}, "steps": []any{}, "repositories": []any{}, "repositorySets": []any{}, "repositoryBranchPolicies": []any{}, "tasks": []any{}, "total": 0, "tasksListSort": tasksListSort, "tasksListGroup": tasksListGroup}
	}
	workflows, err := b.p.taskSvc.ListWorkflows(ctx, activeWorkspaceID, true)
	if err != nil {
		b.logBootError("list tasks page workflows", err)
		return state, nil
	}
	activeWorkflowID := validWorkflowOrEmpty(workflows, resolvedSoleWorkflowID(settings, hasSettings, activeWorkspaceID, workflows))
	workflowItems := workflowItemStates(workflows)
	state["workflows"] = map[string]any{
		"items":                     workflowItems,
		"activeId":                  nullString(activeWorkflowID),
		"hiddenLoadedByWorkspaceId": map[string]any{activeWorkspaceID: true},
	}
	if hasSettings {
		state["userSettings"] = mapUserSettingsStateWithWorkflow(settings, activeWorkspaceID, activeWorkflowID)
	}
	repositories := b.repositoriesForState(ctx, activeWorkspaceID, state)
	if _, repositoriesLoaded := state["repositories"]; !repositoriesLoaded {
		// Without the repository list a saved repository filter cannot be verified,
		// and the picker would be empty. No route data makes the client bootstrap
		// the route, which retries the read and reports the failure.
		return state, nil
	}
	repositorySets := b.repositorySetsForState(ctx, activeWorkspaceID, state)
	repositoryBranchPolicies := b.repositoryBranchPoliciesForState(ctx, activeWorkspaceID, state)
	if b.p.features.Workbench && workspaceKanbanOff(workspaces, activeWorkspaceID, b.p.features.Office) {
		return state, nil
	}
	steps := b.workflowStepsForWorkspace(ctx, activeWorkspaceID)
	workflowSelection, repositorySelection := settings.Settings.WorkflowFilterIDs, settingsRepositoryIDs
	if !hasSettings || (storedWorkspaceID != "" && storedWorkspaceID != activeWorkspaceID) {
		workflowSelection, repositorySelection = nil, nil
	}
	var tasks []taskdto.TaskDTO
	total := 0
	if selectionPresent(workflows, workflowSelection, repositories, repositorySelection) {
		tasks, total = b.tasksForWorkspace(ctx, activeWorkspaceID, workflowSelection, repositorySelection, usermodels.TasksListApiSort(tasksListSort))
	} else {
		tasks = []taskdto.TaskDTO{}
	}
	routeData := map[string]any{
		"activeWorkspaceId":        activeWorkspaceID,
		"workflows":                workflowsToDTOs(workflows),
		"steps":                    steps,
		"repositories":             repositories,
		"repositorySets":           repositorySets,
		"repositoryBranchPolicies": repositoryBranchPolicies,
		"tasks":                    tasks,
		"total":                    total,
		"tasksListSort":            tasksListSort,
		"tasksListGroup":           tasksListGroup,
	}
	return state, routeData
}

// routeContextBootData builds the workspace/route context boot payload (workspaces, active workspace, workflows).
func (b bootStateBuilder) routeContextBootData(ctx context.Context, req *http.Request) (map[string]any, map[string]any) {
	if b.p.taskSvc == nil {
		return nil, nil
	}
	workspaces, err := b.p.taskSvc.ListWorkspaces(ctx)
	if err != nil {
		b.logBootError("list route context workspaces", err)
		return nil, nil
	}
	settings, hasSettings := b.userSettings(ctx)
	settingsWorkspaceID := ""
	if hasSettings {
		settingsWorkspaceID = settings.Settings.WorkspaceID
	}
	activeWorkspaceID := firstValidID(
		workspaceIDSet(workspaces),
		queryValue(req, "workspaceId"),
		queryValue(req, "workspace"),
		readActiveWorkspaceCookie(req),
		settingsWorkspaceID,
		firstWorkspaceID(workspaces),
	)
	state := map[string]any{
		"workspaces": map[string]any{
			"items":    b.workspaceItemStates(ctx, workspaces),
			"activeId": nullString(activeWorkspaceID),
		},
	}
	if hasSettings {
		state["userSettings"] = mapUserSettingsState(settings, activeWorkspaceID)
	}
	if activeWorkspaceID == "" {
		return state, map[string]any{"activeWorkspaceId": nil, "workflows": []any{}, "steps": []any{}, "repositories": []any{}, "repositorySets": []any{}, "repositoryBranchPolicies": []any{}}
	}
	workflows, err := b.p.taskSvc.ListWorkflows(ctx, activeWorkspaceID, false)
	if err != nil {
		b.logBootError("list route context workflows", err)
		return state, nil
	}
	activeWorkflowID := validWorkflowOrEmpty(workflows, resolvedSoleWorkflowID(settings, hasSettings, activeWorkspaceID, workflows))
	state["workflows"] = map[string]any{
		"items":    workflowItemStates(workflows),
		"activeId": nullString(activeWorkflowID),
	}
	if hasSettings {
		state["userSettings"] = mapUserSettingsStateWithWorkflow(settings, activeWorkspaceID, activeWorkflowID)
	}
	repositories := b.repositoriesForState(ctx, activeWorkspaceID, state)
	repositorySets := b.repositorySetsForState(ctx, activeWorkspaceID, state)
	repositoryBranchPolicies := b.repositoryBranchPoliciesForState(ctx, activeWorkspaceID, state)
	steps := b.workflowStepsForWorkspace(ctx, activeWorkspaceID)
	return state, map[string]any{
		"activeWorkspaceId":        activeWorkspaceID,
		"workflows":                workflowsToDTOs(workflows),
		"steps":                    steps,
		"repositories":             repositories,
		"repositorySets":           repositorySets,
		"repositoryBranchPolicies": repositoryBranchPolicies,
	}
}

// workspaceIDSet collects the ids of all workspaces into a set.
func workspaceIDSet(workspaces []*taskmodels.Workspace) map[string]bool {
	result := make(map[string]bool, len(workspaces))
	for _, workspace := range workspaces {
		if workspace != nil {
			result[workspace.ID] = true
		}
	}
	return result
}

// workspaceItemStates maps each workspace to its boot state shape.
// workspaceItemStates maps each workspace to its boot state shape, including
// the caller's resolved role and scopes.
//
// The projection is threaded through here rather than left to the HTTP list
// endpoint: this is a second, independent serialization path into the same
// store, and a field added only to the DTO silently never reaches a
// first-paint render.
func (b bootStateBuilder) workspaceItemStates(ctx context.Context, workspaces []*taskmodels.Workspace) []map[string]any {
	access := b.p.taskSvc.ProjectWorkspaceAccess(ctx, workspaces)
	items := make([]map[string]any, 0, len(workspaces))
	for _, workspace := range workspaces {
		if workspace != nil {
			items = append(items, mapWorkspaceItemState(
				taskdto.FromWorkspaceWithAccess(workspace, access.Decision(workspace.ID), access.MemberCounts[workspace.ID]),
				b.p.features.Workbench,
			))
		}
	}
	return items
}

// resolveHomeWorkflowID picks the home workflow: the query param, else the saved settings workflow, else the first valid one.
func resolveHomeWorkflowID(
	workflows []*taskmodels.Workflow,
	queryWorkflowID string,
	settingsWorkflowID string,
	hasSettings bool,
) string {
	if activeWorkflowID := validWorkflowOrEmpty(workflows, queryWorkflowID); activeWorkflowID != "" {
		return activeWorkflowID
	}
	if hasSettings {
		return validWorkflowOrEmpty(workflows, settingsWorkflowID)
	}
	return firstWorkflowID(workflows)
}

// validWorkflowOrEmpty returns the workflow id when it exists in the list, otherwise empty.
func validWorkflowOrEmpty(workflows []*taskmodels.Workflow, workflowID string) string {
	for _, workflow := range workflows {
		if workflow != nil && workflow.ID == workflowID {
			return workflowID
		}
	}
	return ""
}

// repositoriesForState loads the workspace repositories for the boot payload, logging and returning empty on failure.
func (b bootStateBuilder) repositoriesForState(ctx context.Context, workspaceID string, state map[string]any) []taskdto.RepositoryDTO {
	repositories, err := b.p.taskSvc.ListRepositories(ctx, workspaceID)
	if err != nil {
		b.logBootError("list tasks page repositories", err)
		return []taskdto.RepositoryDTO{}
	}
	items := repositoriesToDTOs(repositories)
	state["repositories"] = map[string]any{
		"itemsByWorkspaceId":   map[string]any{workspaceID: items},
		"loadingByWorkspaceId": map[string]any{workspaceID: false},
		"loadedByWorkspaceId":  map[string]any{workspaceID: true},
	}
	return items
}

// repositorySetsForState loads the workspace's repository sets for the boot
// payload, logging and returning empty on failure. The task-create picker offers
// sets on first paint from this, so the hook does not have to fetch.
func (b bootStateBuilder) repositorySetsForState(
	ctx context.Context,
	workspaceID string,
	state map[string]any,
) []taskdto.RepositorySetDTO {
	items := repositorySetsToDTOs(nil)
	loaded := false
	sets, err := b.p.taskSvc.ListRepositorySets(ctx, workspaceID)
	if err != nil {
		// Non-fatal, like every neighbour here: boot succeeds with an empty list
		// and the client fetches instead. Leaving `loaded` false is what makes
		// that fetch happen; marking a failed load as loaded would hide the
		// workspace's real sets until an explicit refresh.
		b.logBootError("list repository sets", err)
	} else {
		items = repositorySetsToDTOs(sets)
		loaded = true
	}
	state["repositorySets"] = repositorySetsState(workspaceID, items, loaded)
	return items
}

// repositoryBranchPoliciesForState hydrates the repository-keyed policy slice
// used by repository settings and the task-create picker.
func (b bootStateBuilder) repositoryBranchPoliciesForState(
	ctx context.Context,
	workspaceID string,
	state map[string]any,
) []taskdto.RepositoryBranchPolicyDTO {
	itemsByRepositoryID := map[string]any{}
	loadingByRepositoryID := map[string]any{}
	loadedByRepositoryID := map[string]any{}
	items := make([]taskdto.RepositoryBranchPolicyDTO, 0)
	repositories, err := b.p.taskSvc.ListRepositories(ctx, workspaceID)
	if err != nil {
		b.logBootError("list repositories for branch policies", err)
		state["repositoryBranchPolicies"] = map[string]any{
			"itemsByRepositoryId":   itemsByRepositoryID,
			"loadingByRepositoryId": loadingByRepositoryID,
			"loadedByRepositoryId":  loadedByRepositoryID,
		}
		return items
	}
	policies, err := b.p.taskSvc.ListRepositoryBranchPoliciesForWorkspace(ctx, workspaceID)
	if err != nil {
		b.logBootError("list repository branch policies", err)
		for _, repository := range repositories {
			if repository == nil {
				continue
			}
			itemsByRepositoryID[repository.ID] = []taskdto.RepositoryBranchPolicyDTO{}
			loadedByRepositoryID[repository.ID] = false
			loadingByRepositoryID[repository.ID] = false
		}
	} else {
		policiesByRepositoryID := make(map[string][]*taskmodels.RepositoryBranchPolicy)
		for _, policy := range policies {
			if policy != nil {
				policiesByRepositoryID[policy.RepositoryID] = append(policiesByRepositoryID[policy.RepositoryID], policy)
			}
		}
		for _, repository := range repositories {
			if repository == nil {
				continue
			}
			dtos := repositoryBranchPoliciesToDTOs(policiesByRepositoryID[repository.ID])
			itemsByRepositoryID[repository.ID] = dtos
			loadedByRepositoryID[repository.ID] = true
			loadingByRepositoryID[repository.ID] = false
			items = append(items, dtos...)
		}
	}
	state["repositoryBranchPolicies"] = map[string]any{
		"itemsByRepositoryId":   itemsByRepositoryID,
		"loadingByRepositoryId": loadingByRepositoryID,
		"loadedByRepositoryId":  loadedByRepositoryID,
	}
	return items
}

// repositorySetsState is the workspace-keyed slice shape the web store expects.
// An empty workspace still keys an entry: an absent key reads as "not loaded" to
// the client hook, which then refetches on every dialog open.
func repositorySetsState(
	workspaceID string,
	items []taskdto.RepositorySetDTO,
	loaded bool,
) map[string]any {
	return map[string]any{
		"itemsByWorkspaceId":   map[string]any{workspaceID: items},
		"loadingByWorkspaceId": map[string]any{workspaceID: false},
		"loadedByWorkspaceId":  map[string]any{workspaceID: loaded},
	}
}

// repositorySetsToDTOs maps repository set models to DTOs, always as an array.
func repositorySetsToDTOs(sets []*taskmodels.RepositorySet) []taskdto.RepositorySetDTO {
	items := make([]taskdto.RepositorySetDTO, 0, len(sets))
	for _, set := range sets {
		if set != nil {
			items = append(items, taskdto.FromRepositorySet(set))
		}
	}
	return items
}

func repositoryBranchPoliciesToDTOs(policies []*taskmodels.RepositoryBranchPolicy) []taskdto.RepositoryBranchPolicyDTO {
	items := make([]taskdto.RepositoryBranchPolicyDTO, 0, len(policies))
	for _, policy := range policies {
		if policy != nil {
			items = append(items, taskdto.FromRepositoryBranchPolicy(policy))
		}
	}
	return items
}

// repositoriesToDTOs maps repository models to DTOs.
func repositoriesToDTOs(repositories []*taskmodels.Repository) []taskdto.RepositoryDTO {
	items := make([]taskdto.RepositoryDTO, 0, len(repositories))
	for _, repository := range repositories {
		if repository != nil {
			items = append(items, taskdto.FromRepository(repository))
		}
	}
	return items
}

// workflowsToDTOs maps workflow models to DTOs.
func workflowsToDTOs(workflows []*taskmodels.Workflow) []taskdto.WorkflowDTO {
	items := make([]taskdto.WorkflowDTO, 0, len(workflows))
	for _, workflow := range workflows {
		if workflow != nil {
			items = append(items, taskdto.FromWorkflow(workflow))
		}
	}
	return items
}

// workflowStepsForWorkspace loads the workflow steps for a workspace, returning empty when the service is unavailable.
func (b bootStateBuilder) workflowStepsForWorkspace(ctx context.Context, workspaceID string) []taskdto.WorkflowStepDTO {
	if b.p.services == nil || b.p.services.Workflow == nil {
		return []taskdto.WorkflowStepDTO{}
	}
	steps, err := b.p.services.Workflow.ListStepsByWorkspaceID(ctx, workspaceID)
	if err != nil {
		b.logBootError("list tasks page workflow steps", err)
		return []taskdto.WorkflowStepDTO{}
	}
	items := make([]taskdto.WorkflowStepDTO, 0, len(steps))
	for _, step := range steps {
		if step != nil {
			items = append(items, taskdto.FromWorkflowStepWithTimestamps(step))
		}
	}
	return items
}

// selectionPresent reports whether every selected workflow and repository exists
// in the workspace. Boot rows are served only for a selection that is proven.
func selectionPresent(workflows []*taskmodels.Workflow, workflowIDs []string, repositories []taskdto.RepositoryDTO, repositoryIDs []string) bool {
	for _, id := range workflowIDs {
		if validWorkflowOrEmpty(workflows, id) == "" {
			return false
		}
	}
	if len(repositoryIDs) == 0 {
		return true
	}
	known := make(map[string]struct{}, len(repositories))
	for _, repo := range repositories {
		known[repo.ID] = struct{}{}
	}
	for _, id := range repositoryIDs {
		if _, ok := known[id]; !ok {
			return false
		}
	}
	return true
}

// tasksForWorkspace loads the task page's task list for a workspace/workflow, returning empty on failure.
func (b bootStateBuilder) tasksForWorkspace(ctx context.Context, workspaceID string, workflowIDs, repositoryIDs []string, sort string) ([]taskdto.TaskDTO, int) {
	tasks, total, err := b.p.taskSvc.ListTasksByWorkspaceScoped(ctx, taskmodels.TaskListParams{
		WorkspaceID: workspaceID, WorkflowIDs: workflowIDs, RepositoryIDs: repositoryIDs,
		Page: 1, PageSize: 25, Sort: sort,
	})
	if err != nil {
		b.logBootError("list tasks page tasks", err)
		return []taskdto.TaskDTO{}, 0
	}
	dtos := b.taskDTOsWithSessionInfo(ctx, tasks)
	if b.taskSummary {
		dtos = taskdto.ProjectTaskListSummaries(dtos)
	}
	return dtos, total
}

// mergeBootState overlays src key/value pairs onto dst.
func mergeBootState(dst map[string]any, src map[string]any) {
	for key, value := range src {
		dst[key] = value
	}
}

// addPromptsState merges the prompts listing into the boot state when available.
func (b bootStateBuilder) addPromptsState(ctx context.Context, state map[string]any) {
	if b.p.promptCtrl == nil {
		return
	}
	response, err := b.p.promptCtrl.ListPrompts(ctx)
	if err != nil {
		b.logBootError("list prompts", err)
		return
	}
	state["prompts"] = map[string]any{
		"items":   response.Prompts,
		"loaded":  true,
		"loading": false,
	}
}

// addEditorsState merges the editors listing into the boot state when available.
func (b bootStateBuilder) addEditorsState(ctx context.Context, state map[string]any) {
	if b.p.editorCtrl == nil {
		return
	}
	response, err := b.p.editorCtrl.ListEditors(ctx)
	if err != nil {
		b.logBootError("list editors", err)
		return
	}
	state["editors"] = map[string]any{
		"folderOpeningAvailable": response.FolderOpeningAvailable,
		"items":                  response.Editors,
		"loaded":                 true,
		"loading":                false,
	}
}

// resolveActiveOfficeWorkspaceID returns the first candidate — general cookie,
// office cookie, settings — that names a valid office workspace, otherwise the
// first office workspace id.
func resolveActiveOfficeWorkspaceID(
	workspaces []taskdto.WorkspaceDTO,
	generalCookieID string,
	officeCookieID string,
	settingsID string,
) string {
	for _, candidate := range []string{generalCookieID, officeCookieID, settingsID} {
		for _, workspace := range workspaces {
			if workspace.ID == candidate {
				return workspace.ID
			}
		}
	}
	if len(workspaces) > 0 {
		return workspaces[0].ID
	}
	return ""
}

// firstValidID returns the first non-empty candidate present in the valid set.
func firstValidID(valid map[string]bool, candidates ...string) string {
	for _, candidate := range candidates {
		value := strings.TrimSpace(candidate)
		if value != "" && valid[value] {
			return value
		}
	}
	return ""
}

// firstWorkspaceID returns the first workspace id in the list.
func firstWorkspaceID(workspaces []*taskmodels.Workspace) string {
	for _, workspace := range workspaces {
		if workspace != nil && workspace.ID != "" {
			return workspace.ID
		}
	}
	return ""
}

// firstWorkflowID returns the first workflow id in the list.
func firstWorkflowID(workflows []*taskmodels.Workflow) string {
	for _, workflow := range workflows {
		if workflow != nil && workflow.ID != "" {
			return workflow.ID
		}
	}
	return ""
}

// queryValue reads a trimmed query parameter, returning empty when absent.
func queryValue(req *http.Request, name string) string {
	if req == nil || req.URL == nil {
		return ""
	}
	if value := strings.TrimSpace(req.URL.Query().Get(name)); value != "" {
		return value
	}
	routePath := strings.TrimSpace(req.URL.Query().Get("path"))
	if routePath == "" {
		return ""
	}
	parsed, err := url.Parse(routePath)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(parsed.Query().Get(name))
}

// tasksListSortForRoute prefers a valid query sort, falling back to the saved settings value.
func tasksListSortForRoute(queryValue, settingsValue string) string {
	if usermodels.IsValidTasksListSort(queryValue) {
		return strings.TrimSpace(queryValue)
	}
	return usermodels.NormalizeTasksListSort(settingsValue)
}

// tasksListGroupForRoute prefers a valid query group, falling back to the saved settings value.
func tasksListGroupForRoute(queryValue, settingsValue string) string {
	if usermodels.IsValidTasksListGroup(queryValue) {
		return strings.TrimSpace(queryValue)
	}
	return usermodels.NormalizeTasksListGroup(settingsValue)
}

// readActiveWorkspaceCookie reads the active workspace id from the GENERAL
// cookie family only: the port-scoped name first, then the legacy unprefixed
// name as a read-only fallback (a pre-upgrade selection survives). The
// office-family cookies are deliberately not consulted — generic boot paths
// resolve settings/first when only an office cookie exists (parity with the
// frontend generic reader). The suffix derives from the request host
// (X-Forwarded-Host precedence), the same port the SPA derives from the API
// base URL.
func readActiveWorkspaceCookie(req *http.Request) string {
	if req == nil {
		return ""
	}
	// On a default-port host the scoped name IS the legacy name; reading the
	// same cookie twice is a no-op, so only probe the legacy name when the
	// port actually scopes it.
	names := []string{httpcookie.ScopedName(req, activeWorkspaceCookie)}
	if scoped := names[0]; scoped != activeWorkspaceCookie {
		names = append(names, activeWorkspaceCookie)
	}
	for _, name := range names {
		cookie, err := req.Cookie(name)
		if err == nil {
			if value := strings.TrimSpace(cookie.Value); value != "" {
				return value
			}
		}
	}
	return ""
}

// readOfficeWorkspaceCookie reads the active workspace id from the OFFICE
// cookie family only: the port-scoped name first, then the legacy unprefixed
// name as a read-only fallback. The general cookie is never consulted here.
func readOfficeWorkspaceCookie(req *http.Request) string {
	if req == nil {
		return ""
	}
	// Same default-port dedupe as readActiveWorkspaceCookie: the scoped name
	// equals the legacy name when the Host carries no (non-default) port.
	names := []string{httpcookie.ScopedName(req, legacyOfficeWorkspaceCookie)}
	if scoped := names[0]; scoped != legacyOfficeWorkspaceCookie {
		names = append(names, legacyOfficeWorkspaceCookie)
	}
	for _, name := range names {
		cookie, err := req.Cookie(name)
		if err == nil {
			if value := strings.TrimSpace(cookie.Value); value != "" {
				return value
			}
		}
	}
	return ""
}

// nullString returns nil for an empty string (JSON null).
func nullString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

// nullInt returns nil for a zero int (JSON null).
func nullInt(value int) any {
	if value == 0 {
		return nil
	}
	return value
}

// stringSlice returns an empty slice instead of nil.
func stringSlice(value []string) []string {
	if value == nil {
		return []string{}
	}
	return value
}

// stringSliceMap returns an empty map instead of nil.
func stringSliceMap(value map[string][]string) map[string][]string {
	if value == nil {
		return map[string][]string{}
	}
	return value
}

// mapStringAny returns an empty map instead of nil.
func mapStringAny(value map[string]any) map[string]any {
	if value == nil {
		return map[string]any{}
	}
	return value
}

// mapStringMap returns an empty map instead of nil.
func mapStringMap(value map[string]map[string]any) map[string]map[string]any {
	if value == nil {
		return map[string]map[string]any{}
	}
	return value
}

// defaultString returns the fallback when the value is empty.
func defaultString(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// terminalLinkBehavior normalizes the terminal link behavior to new_tab or browser_panel.
func terminalLinkBehavior(value string) string {
	if value == "browser_panel" {
		return "browser_panel"
	}
	return "new_tab"
}

// changesPanelLayout normalizes the changes panel layout to flat or tree.
func changesPanelLayout(value string) string {
	if value == "flat" {
		return "flat"
	}
	return "tree"
}

// lastSeenDisplay normalizes the last-seen display to absolute or relative.
func lastSeenDisplay(value string) string {
	return usermodels.NormalizeLastSeenDisplay(value)
}

// logBootError logs a debug entry when optional boot data failed to load.
func (b bootStateBuilder) logBootError(operation string, err error) {
	if err == nil || b.p.log == nil {
		return
	}
	b.p.log.Debug("SPA boot state skipped optional data", zap.String("operation", operation), zap.Error(err))
}

// soleWorkflowFilterID returns the only selected workflow ID, or "" for an
// empty or multi-workflow selection.
func soleWorkflowFilterID(ids []string) string {
	if len(ids) == 1 {
		return ids[0]
	}
	return ""
}

func workspaceKanbanOff(workspaces []*taskmodels.Workspace, workspaceID string, officeEnabled bool) bool {
	for _, workspace := range workspaces {
		if workspace != nil && workspace.ID == workspaceID {
			return workspace.KanbanOff(officeEnabled)
		}
	}
	return false
}
