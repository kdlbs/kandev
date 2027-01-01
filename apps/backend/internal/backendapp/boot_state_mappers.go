package backendapp

import (
	"time"

	taskdto "github.com/kandev/kandev/internal/task/dto"
	userdto "github.com/kandev/kandev/internal/user/dto"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

// formatOptionalBootTime renders a *time.Time as an RFC3339 string, or nil
// (JSON null) when absent -- mirrors the list endpoint's own
// next_snooze_expiry encoding so the boot value and every later read agree on
// format (needs-you-inbox design-01#Data-and-contracts).
func formatOptionalBootTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

// mapUserSettingsState converts a user settings response to the SPA boot shape, preferring the given workspace id.
func mapUserSettingsState(response userdto.UserSettingsResponse, workspaceID string) map[string]any {
	settings := response.Settings
	effectiveWorkspaceID := nullString(settings.WorkspaceID)
	if workspaceID != "" {
		effectiveWorkspaceID = workspaceID
	}
	state := map[string]any{
		"revision":                        settings.Revision,
		"workspaceId":                     effectiveWorkspaceID,
		"kanbanViewMode":                  nullString(settings.KanbanViewMode),
		"startupPage":                     usermodels.NormalizeStartupPage(settings.StartupPage),
		"workflowId":                      nullString(settings.WorkflowFilterID),
		"workflowFilterIds":               stringSlice(settings.WorkflowFilterIDs),
		"selectionWorkspaceId":            nullString(settings.WorkspaceID),
		"repositoryIds":                   stringSlice(settings.RepositoryIDs),
		"tasksListSort":                   usermodels.NormalizeTasksListSort(settings.TasksListSort),
		"tasksListGroup":                  usermodels.NormalizeTasksListGroup(settings.TasksListGroup),
		"tasksListShowDetails":            settings.TasksListShowDetails,
		"preferredShell":                  nullString(settings.PreferredShell),
		"shellOptions":                    response.ShellOptions,
		"defaultEditorId":                 nullString(settings.DefaultEditorID),
		"enablePreviewOnClick":            settings.EnablePreviewOnClick,
		"escapeCancelsAgent":              settings.EscapeCancelsAgent,
		"chatSubmitKey":                   defaultString(settings.ChatSubmitKey, "cmd_enter"),
		"reviewAutoMarkOnScroll":          settings.ReviewAutoMarkOnScroll,
		"changesPanelShowIgnored":         settings.ChangesPanelShowIgnored,
		"filesPanelShowIgnored":           settings.FilesPanelShowIgnored,
		"confirmTaskArchive":              settings.ConfirmTaskArchive,
		"preventAutoStartAgentOnOpen":     settings.PreventAutoStartAgentOnOpen,
		"unreadDivider":                   settings.UnreadDivider,
		"unreadTaskDot":                   settings.UnreadTaskDot,
		"unreadTaskDotHideDelaySeconds":   settings.UnreadTaskDotHideDelaySeconds,
		"showMediumPriorityIcon":          settings.ShowMediumPriorityIcon,
		"agentGeneratedTaskTitles":        settings.AgentGeneratedTaskTitles,
		"promptSuggestions":               settings.PromptSuggestions,
		"autoFocusNewTasks":               settings.AutoFocusNewTasks,
		"mcpTaskAgentProfileDefault":      usermodels.NormalizeMCPTaskAgentProfileDefault(settings.MCPTaskAgentProfileDefault),
		"showAnchoredPromptBar":           settings.ShowAnchoredPromptBar,
		"showScrollToLastPrompt":          settings.ShowScrollToLastPrompt,
		"showScrollToStart":               settings.ShowScrollToStart,
		"showTranscriptAutoScrollControl": settings.ShowTranscriptAutoScrollControl,
		"showTurnChangedFiles":            settings.ShowTurnChangedFiles,
		"showTodoListPanel":               settings.ShowTodoListPanel,
	}
	mergeBootState(state, mapUserSettingsPreferenceState(settings))
	return state
}

// mapUserSettingsPreferenceState maps the later user settings preferences into the SPA boot shape.
func mapUserSettingsPreferenceState(settings userdto.UserSettingsDTO) map[string]any {
	return map[string]any{
		// Sub-option: only auto-pin when the agent's todo list is not empty.
		"showTodoListPanelOnlyWhenNotEmpty": settings.ShowTodoListPanelOnlyWhenNotEmpty,
		"showReleaseNotification":           settings.ShowReleaseNotification,
		"releaseNotesLastSeenVersion":       nullString(settings.ReleaseNotesLastSeenVersion),
		"lspAutoStartLanguages":             stringSlice(settings.LspAutoStartLanguages),
		"lspAutoInstallLanguages":           stringSlice(settings.LspAutoInstallLanguages),
		"lspServerConfigs":                  mapStringMap(settings.LspServerConfigs),
		"markdownPreviewByDefault":          settings.MarkdownPreviewByDefault,
		"markdownPreviewWidth":              usermodels.NormalizeMarkdownPreviewWidth(settings.MarkdownPreviewWidth),
		"lspStatusLocation":                 usermodels.NormalizeLspStatusLocation(settings.LspStatusLocation),
		"savedLayouts":                      settings.SavedLayouts,
		"sidebarViews":                      mapSidebarViews(settings.SidebarViews),
		"sidebarViewsByWorkspace":           settings.SidebarViewsByWorkspace,
		"sidebarLayoutsByWorkspace":         settings.SidebarLayoutsByWorkspace,
		"officeTaskFiltersByWorkspace":      settings.OfficeTaskFiltersByWorkspace,
		"sidebarActiveViewId":               nullString(settings.SidebarActiveViewID),
		"sidebarDraft":                      mapSidebarDraft(settings.SidebarDraft),
		"threadViews":                       mapThreadViews(settings.ThreadViews),
		"threadActiveViewId":                nullString(settings.ThreadActiveViewID),
		"threadViewDraft":                   mapThreadViewDraft(settings.ThreadViewDraft),
		"sidebarTaskPrefs":                  mapSidebarTaskPrefs(settings.SidebarTaskPrefs),
		"sidebarTaskColorAutomation":        settings.SidebarTaskColorAutomation,
		"sidebarTaskColors":                 settings.SidebarTaskColors,
		"taskCreateLastUsed":                mapTaskCreateLastUsed(settings.TaskCreateLastUsed),
		"quickChatLastUsedByWorkspace":      mapQuickChatLastUsedByWorkspace(settings.QuickChatLastUsedByWorkspace),
		"defaultUtilityAgentId":             nullString(settings.DefaultUtilityAgentID),
		"defaultUtilityAgentProfileId":      nullString(settings.DefaultUtilityAgentProfileID),
		"keyboardShortcuts":                 mapStringAny(settings.KeyboardShortcuts),
		"terminalLinkBehavior":              terminalLinkBehavior(settings.TerminalLinkBehavior),
		"terminalFontFamily":                nullString(settings.TerminalFontFamily),
		"terminalFontSize":                  nullInt(settings.TerminalFontSize),
		"changesPanelLayout":                changesPanelLayout(settings.ChangesPanelLayout),
		"lastSeenDisplay":                   lastSeenDisplay(settings.LastSeenDisplay),
		"messageTimeDisplay":                usermodels.NormalizeMessageTimeDisplay(settings.MessageTimeDisplay),
		"agentTabCloseBehavior":             usermodels.NormalizeAgentTabCloseBehavior(settings.AgentTabCloseBehavior),
		"systemMetricsDisplay": map[string]any{
			"showInTopbar":          settings.SystemMetricsDisplay.ShowInTopbar,
			"simplified":            settings.SystemMetricsDisplay.Simplified,
			"indicator":             settings.SystemMetricsDisplay.EffectiveIndicator(),
			"rings":                 settings.SystemMetricsDisplay.EffectiveRings(),
			"values":                settings.SystemMetricsDisplay.EffectiveValues(),
			"sessionDetailsTrigger": settings.SystemMetricsDisplay.EffectiveSessionDetailsTrigger(),
			"collectAllSessions":    settings.SystemMetricsDisplay.WantsAllSessionCollection(),
			"sessionVisibility":     sessionVisibility(settings.SystemMetricsDisplay.SessionVisibility),
			"labels":                settings.SystemMetricsDisplay.Labels,
		},
		"appStatusBarEnabled":               settings.AppStatusBarEnabled,
		"sidebarFastActionsEnabled":         settings.SidebarFastActionsEnabled,
		"sidebarNewTaskStyle":               settings.SidebarNewTaskStyle,
		"sidebarHoverEnabled":               settings.SidebarHoverEnabled,
		"sidebarHoverDelayMs":               settings.SidebarHoverDelayMs,
		"resolveSessionHostnames":           settings.ResolveSessionHostnames,
		"appStatusBarOrder":                 mapAppStatusBarOrder(settings.AppStatusBarOrder),
		"quickChatTabOrderByWorkspace":      settings.QuickChatTabOrderByWorkspace,
		"hiddenWorkflowStepIds":             stringSliceMap(settings.KanbanHiddenStepIDs),
		"workflowIdsWithAutoHideEmptySteps": stringSlice(settings.WorkflowIDsWithAutoHideEmptySteps),
		"repositoryPickerSort":              usermodels.NormalizeRepositoryPickerSort(settings.RepositoryPickerSort),
		"kanbanSort":                        usermodels.NormalizeKanbanSort(settings.KanbanSort),
		"kanbanPriorityFilterTokens":        stringSlice(settings.KanbanPriorityFilterTokens),
		"loaded":                            true,
	}
}

// mapUserSettingsStateWithWorkflow adds the resolved workflow id onto the settings boot shape.
func mapUserSettingsStateWithWorkflow(response userdto.UserSettingsResponse, workspaceID, workflowID string) map[string]any {
	state := mapUserSettingsState(response, workspaceID)
	state["workflowId"] = nullString(workflowID)
	return state
}

// mapWorkspaceItemState maps a workspace DTO to its SPA boot shape.
func mapWorkspaceItemState(workspace taskdto.WorkspaceDTO, workbenchEnabled bool) map[string]any {
	state := map[string]any{
		"id":                              workspace.ID,
		"name":                            workspace.Name,
		"description":                     workspace.Description,
		"owner_id":                        workspace.OwnerID,
		"unit_id":                         workspace.UnitID,
		"viewer_role":                     workspace.ViewerRole,
		"scopes":                          workspace.Scopes,
		"member_count":                    workspace.MemberCount,
		"default_executor_id":             workspace.DefaultExecutorID,
		"default_environment_id":          workspace.DefaultEnvironmentID,
		"default_agent_profile_id":        workspace.DefaultAgentProfileID,
		"default_config_agent_profile_id": workspace.DefaultConfigAgentProfileID,
		"acp_idle_suspension_enabled":     workspace.ACPIdleSuspensionEnabled,
		"acp_idle_timeout_minutes":        workspace.ACPIdleTimeoutMinutes,
		"office_workflow_id":              nullString(workspace.OfficeWorkflowID),
		"created_at":                      workspace.CreatedAt,
		"updated_at":                      workspace.UpdatedAt,
	}
	if workbenchEnabled {
		state["app_preferences"] = workspace.AppPreferences
	}
	return state
}

// mapWorkflowItemState maps a workflow DTO to its SPA boot shape. It must carry
// every field the workflow settings page saves: an omitted prompt reads there as
// a cleared value and the next step save persists it. This mirrors the web
// mapWorkflowItem in apps/web/lib/routing/route-bootstrap.ts.
func mapWorkflowItemState(workflow taskdto.WorkflowDTO) map[string]any {
	return map[string]any{
		"id":                   workflow.ID,
		"workspaceId":          workflow.WorkspaceID,
		"name":                 workflow.Name,
		"description":          workflow.Description,
		"prompt":               stringValue(workflow.Prompt),
		"sortOrder":            workflow.SortOrder,
		"agent_profile_id":     nullString(workflow.AgentProfileID),
		"auto_approve_fork_ci": workflow.AutoApproveForkCI,
		"hidden":               workflow.Hidden,
		"style":                workflow.Style,
	}
}

// mapKanbanStepState maps a workflow step DTO to the kanban step boot shape.
func mapKanbanStepState(step taskdto.WorkflowStepDTO) map[string]any {
	return map[string]any{
		"id":                           step.ID,
		"title":                        step.Name,
		"color":                        defaultString(step.Color, "bg-neutral-400"),
		"position":                     step.Position,
		"events":                       step.Events,
		"allow_manual_move":            step.AllowManualMove,
		"auto_advance_requires_signal": step.AutoAdvanceRequiresSignal,
		"prompt":                       step.Prompt,
		"is_start_step":                step.IsStartStep,
		"show_in_command_panel":        step.ShowInCommandPanel,
		"agent_profile_id":             nullString(step.AgentProfileID),
		"profile_session_start_policy": string(step.ProfileSessionStartPolicy),
		"profile_session_end_policy":   string(step.ProfileSessionEndPolicy),
		"session_target":               step.SessionTarget,
		"stage_type":                   nullString(step.StageType),
		"wip_limit":                    step.WIPLimit,
		"pull_from_step_id":            nullString(step.PullFromStepID),
		"order_revision":               step.OrderRevision,
		"completion_conditions":        step.CompletionConditions,
		"early_stop":                   step.EarlyStop,
	}
}

// mapKanbanTaskState maps a task DTO to the kanban task boot shape.
func mapKanbanTaskState(task taskdto.TaskDTO) map[string]any {
	repositories := make([]map[string]any, 0, len(task.Repositories))
	var primaryRepositoryID any
	for i, repo := range task.Repositories {
		if i == 0 {
			primaryRepositoryID = repo.RepositoryID
		}
		repositories = append(repositories, map[string]any{
			"id":              repo.ID,
			"repository_id":   repo.RepositoryID,
			"base_branch":     repo.BaseBranch,
			"checkout_branch": repo.CheckoutBranch,
			"position":        repo.Position,
		})
	}
	state := map[string]any{
		"id":                          task.ID,
		"workspaceId":                 task.WorkspaceID,
		"workflowId":                  task.WorkflowID,
		"origin":                      task.Origin,
		"metadata":                    task.Metadata,
		"isArchived":                  task.ArchivedAt != nil,
		"isFromOffice":                task.IsFromOffice,
		"primaryExecutorId":           task.PrimaryExecutorID,
		"primaryExecutorProfileId":    task.PrimaryExecutorProfileID,
		"primaryExecutorType":         task.PrimaryExecutorType,
		"primaryExecutorName":         task.PrimaryExecutorName,
		"isRemoteExecutor":            task.IsRemoteExecutor,
		"foregroundActivity":          task.ForegroundActivity,
		"workflowStepId":              task.WorkflowStepID,
		"workflowAgentOverrides":      task.WorkflowAgentOverrides,
		"workflowProfileSnapshot":     task.WorkflowProfileSnapshot,
		"identifier":                  nullString(task.Identifier),
		"title":                       task.Title,
		"description":                 task.Description,
		"flagNote":                    task.FlagNote,
		"position":                    task.Position,
		"state":                       task.State,
		"repositoryId":                primaryRepositoryID,
		"repositories":                repositories,
		"primarySessionId":            task.PrimarySessionID,
		"primarySessionState":         task.PrimarySessionState,
		"primarySessionPendingAction": task.PrimarySessionPendingAction,
		"taskPendingAction":           task.TaskPendingAction,
		"wipAdmitted":                 task.WIPAdmitted,
		"queuedForStepId":             nullString(task.QueuedForStepID),
		"queuedAt":                    task.QueuedAt,
		"interrupted":                 task.Interrupted,
		"autoStartFailed":             task.AutoStartFailed,
		"workspaceOrphaned":           task.WorkspaceOrphaned,
		"statusSummary":               task.StatusSummary,
		"sessionCount":                task.SessionCount,
		"reviewStatus":                nullString(string(task.ReviewStatus)),
		"parentTaskId":                nullString(task.ParentID),
		"priority":                    task.Priority,
		"updatedAt":                   task.UpdatedAt,
		"createdAt":                   task.CreatedAt,
		// Dependency projection. This mapper is a camelCase whitelist writing
		// straight into the frontend store shape, so a new DTO field is invisible
		// to the boot payload until it is listed here — the board badge and the
		// dependency chip both read these on first paint.
		"blocked":            task.Blocked,
		"blockedReason":      nullString(task.BlockedReason),
		"dependsOn":          dependencyRefStates(task.DependsOn),
		"blocks":             dependencyRefStates(task.Blocks),
		"related":            dependencyRefStates(task.Related),
		"startWhenUnblocked": task.StartWhenUnblocked,
		// Parked-on-background-work projection, stamped by
		// EnrichTaskParkedProjection before this mapper runs — omitting it here
		// leaves a task that is already parked at page-load time with no
		// affordance until the next live task.updated WS event.
		"parkedOnBackgroundWork": task.ParkedOnBackgroundWork,
		"parkedRevision":         task.ParkedRevision,
		"parkedEpoch":            task.ParkedEpoch,
		// Runner-mutability projection: this is a camelCase whitelist, so an
		// evaluated verdict is invisible on first paint until it is listed here.
		"runnerEditable":         task.RunnerEditable,
		"runnerIneligibleReason": task.RunnerIneligibleReason,
	}
	if task.Projection != "" {
		state["projection"] = task.Projection
	}
	if task.DescriptionTruncated {
		state["descriptionTruncated"] = true
	}
	return state
}

// dependencyRefStates maps dependency edge entries into the store shape. Returns
// an empty slice rather than nil so the client reads "no edges" instead of
// "unknown" and does not keep a stale badge.
func dependencyRefStates(refs []taskdto.TaskDependencyRefDTO) []map[string]any {
	out := make([]map[string]any, 0, len(refs))
	for _, ref := range refs {
		out = append(out, map[string]any{
			"id":      ref.ID,
			"title":   ref.Title,
			"state":   ref.State,
			statusKey: ref.Status,
		})
	}
	return out
}

// mapSidebarViews maps sidebar views to the SPA boot shape.
func mapSidebarViews(views []usermodels.SidebarView) []map[string]any {
	if len(views) == 0 {
		return []map[string]any{}
	}
	result := make([]map[string]any, 0, len(views))
	for _, view := range views {
		result = append(result, map[string]any{
			"id":              view.ID,
			"name":            view.Name,
			"filters":         view.Filters,
			"sort":            view.Sort,
			"group":           view.Group,
			"collapsedGroups": stringSlice(view.CollapsedGroups),
			"taskRow":         mapSidebarTaskRow(view.TaskRow),
		})
	}
	return result
}

// mapSidebarDraft maps the sidebar draft (nil-safe) to the boot shape.
func mapSidebarDraft(draft *usermodels.SidebarViewDraft) map[string]any {
	if draft == nil {
		return nil
	}
	return map[string]any{
		"baseViewId": draft.BaseViewID,
		"filters":    draft.Filters,
		"sort":       draft.Sort,
		"group":      draft.Group,
		"taskRow":    mapSidebarTaskRow(draft.TaskRow),
	}
}

func mapSidebarTaskRow(value *usermodels.SidebarTaskRowPresentation) map[string]any {
	if value == nil {
		return nil
	}
	return map[string]any{
		"detailsEnabled": value.DetailsEnabled,
		"detailOrder":    stringSlice(value.DetailOrder),
		"visibleDetails": stringSlice(value.VisibleDetails),
		"trailing":       value.Trailing,
	}
}

// mapSidebarTaskPrefs maps sidebar task prefs to the boot shape.
func mapSidebarTaskPrefs(prefs usermodels.SidebarTaskPrefs) map[string]any {
	return map[string]any{
		"pinnedTaskIds":          stringSlice(prefs.PinnedTaskIDs),
		"orderedTaskIds":         stringSlice(prefs.OrderedTaskIDs),
		"subtaskOrderByParentId": stringSliceMap(prefs.SubtaskOrderByParentID),
	}
}

// mapAppStatusBarOrder maps the status bar order to the boot shape.
func mapAppStatusBarOrder(order usermodels.AppStatusBarOrder) map[string]any {
	return map[string]any{
		"leftItemIds":  stringSlice(order.LeftItemIDs),
		"rightItemIds": stringSlice(order.RightItemIDs),
	}
}

// mapTaskCreateLastUsed maps the last task-creation choices to the boot shape.
func mapTaskCreateLastUsed(value usermodels.TaskCreateLastUsed) map[string]any {
	workflowIDsByWorkspace := value.WorkflowIDsByWorkspace
	if workflowIDsByWorkspace == nil {
		workflowIDsByWorkspace = map[string]string{}
	}
	workspaceSourcesByWorkspace := value.WorkspaceSourcesByWorkspace
	if workspaceSourcesByWorkspace == nil {
		workspaceSourcesByWorkspace = map[string][]usermodels.TaskCreateLastUsedSource{}
	}
	return map[string]any{
		"repositoryId":                nullString(value.RepositoryID),
		branchFieldKey:                nullString(value.Branch),
		"agentProfileId":              nullString(value.AgentProfileID),
		"executorProfileId":           nullString(value.ExecutorProfileID),
		"workflowIdsByWorkspace":      workflowIDsByWorkspace,
		"workspaceSourcesByWorkspace": workspaceSourcesByWorkspace,
		"synced": value.RepositoryID != "" || value.Branch != "" || value.AgentProfileID != "" ||
			value.ExecutorProfileID != "" || len(workflowIDsByWorkspace) > 0 || len(workspaceSourcesByWorkspace) > 0,
	}
}

func mapQuickChatLastUsedByWorkspace(values map[string]usermodels.QuickChatLastUsed) map[string]any {
	mapped := make(map[string]any, len(values))
	for workspaceID, value := range values {
		sources := value.WorkspaceSources
		if sources == nil {
			sources = []usermodels.TaskCreateLastUsedSource{}
		}
		mapped[workspaceID] = map[string]any{
			"agentProfileId":    nullString(value.AgentProfileID),
			"executorId":        nullString(value.ExecutorID),
			"executorProfileId": nullString(value.ExecutorProfileID),
			"workspaceSources":  sources,
		}
	}
	return mapped
}

func sessionVisibility(value string) string {
	if value == "" {
		return usermodels.SessionVisibilityActive
	}
	return value
}
