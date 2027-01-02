package backendapp

import (
	"context"
	"net/http"
	"time"

	"github.com/kandev/kandev/internal/clarification"
	workspaceinbox "github.com/kandev/kandev/internal/inbox"
	officedashboard "github.com/kandev/kandev/internal/office/dashboard"
	taskdto "github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/webapp"
)

// addOfficeRouteState merges office route state into the boot state when the office feature is enabled.
func (b bootStateBuilder) addOfficeRouteState(ctx context.Context, req *http.Request, state map[string]any) {
	if !b.p.features.Office || b.p.services == nil || b.p.services.OfficeSvcs == nil {
		return
	}
	officeSvcs := b.p.services.OfficeSvcs
	if officeSvcs.Onboarding != nil {
		onboarding, err := officeSvcs.Onboarding.GetOnboardingState(ctx)
		if err != nil {
			b.logBootError("get office onboarding", err)
			return
		}
		if onboarding != nil && !onboarding.Completed {
			return
		}
	}

	workspaces, activeID, err := b.officeWorkspaces(ctx, req)
	if err != nil {
		b.logBootError("list office workspaces", err)
		return
	}
	if !b.p.features.Workbench {
		for i := range workspaces {
			workspaces[i].AppPreferences = nil
		}
	}
	state["workspaces"] = map[string]any{
		"items":    workspaces,
		"activeId": activeID,
	}
	b.addUserSettingsState(ctx, state, activeID)
	if b.p.features.Workbench && officeWorkspaceIsOff(workspaces, activeID) {
		return
	}
	state["office"] = b.officeState(ctx, activeID)
}

// officeWorkspaceIsOff reports whether the resolved active Office workspace
// switched Office off. Boot must not read Office collections for it.
func officeWorkspaceIsOff(workspaces []taskdto.WorkspaceDTO, activeID string) bool {
	if activeID == "" {
		return false
	}
	for _, workspace := range workspaces {
		if workspace.ID == activeID && workspace.OfficeWorkflowID != "" {
			return workspace.AppPreferences.OfficeApp().Off
		}
	}
	return false
}

// officeWorkspaces resolves the office workspaces and the active workspace id
// from the request, cookies and user settings. Candidates, each validated
// against the office workspace set: explicit workspaceId (when it names an
// office workspace) → general cookie → office cookie → settings → first office
// workspace.
func (b bootStateBuilder) officeWorkspaces(ctx context.Context, req *http.Request) ([]taskdto.WorkspaceDTO, string, error) {
	if b.p.taskSvc == nil {
		return nil, "", nil
	}
	workspaces, err := b.p.taskSvc.ListWorkspaces(ctx)
	if err != nil {
		return nil, "", err
	}
	items := make([]taskdto.WorkspaceDTO, 0, len(workspaces))
	officeItems := make([]taskdto.WorkspaceDTO, 0, len(workspaces))
	for _, workspace := range workspaces {
		if workspace == nil {
			continue
		}
		item := taskdto.FromWorkspace(workspace)
		items = append(items, item)
		if item.OfficeWorkflowID != "" {
			officeItems = append(officeItems, item)
		}
	}
	settingsWorkspaceID := ""
	if settings, ok := b.userSettings(ctx); ok {
		settingsWorkspaceID = settings.Settings.WorkspaceID
	}
	activeID := resolveActiveOfficeWorkspaceID(
		officeItems,
		readActiveWorkspaceCookie(req),
		readOfficeWorkspaceCookie(req),
		settingsWorkspaceID,
	)
	if routeWorkspaceID := queryValue(req, "workspaceId"); b.p.features.Workbench && routeWorkspaceID != "" {
		for _, workspace := range officeItems {
			if workspace.ID == routeWorkspaceID {
				activeID = routeWorkspaceID
				break
			}
		}
	}
	return items, activeID, nil
}

// officeState assembles the office boot state (agents, projects, inbox, dashboard) for the active workspace.
func (b bootStateBuilder) officeState(ctx context.Context, activeID string) map[string]any {
	agents := b.officeAgents(ctx, activeID)
	projects := b.officeProjects(ctx, activeID)
	inboxItems, inboxCount := b.officeInbox(ctx, activeID)
	dashboard := b.officeDashboard(ctx, activeID)
	// Workspace-scoped collections ship keyed by workspace id, matching the
	// store shape in lib/state/slices/office/types.ts. An empty activeID means
	// no office workspace resolved, so every map stays empty rather than
	// keying data under "".
	byActive := func(value any) map[string]any {
		if activeID == "" {
			return map[string]any{}
		}
		return map[string]any{activeID: value}
	}
	return map[string]any{
		"agentProfilesByWorkspaceId": byActive(agents),
		"skills":                     []any{},
		"projectsByWorkspaceId":      byActive(projects),
		"approvals":                  []any{},
		"activity":                   []any{},
		"costSummary":                nil,
		"budgetPolicies":             []any{},
		"routines":                   []any{},
		"inboxItemsByWorkspaceId":    byActive(inboxItems),
		"inboxCountByWorkspaceId":    byActive(inboxCount),
		"runs":                       []any{},
		"dashboardByWorkspaceId":     byActive(dashboard),
		"tasks": map[string]any{
			"items":          []any{},
			"filters":        map[string]any{"statuses": []any{}, "priorities": []any{}, "assigneeIds": []any{}, "projectIds": []any{}, "search": ""},
			"viewMode":       "list",
			"sortField":      "updated",
			"sortDir":        "desc",
			"groupBy":        "none",
			"nestingEnabled": true,
			"isLoading":      false,
		},
		"meta":           officedashboard.BuildMetaResponse(),
		"isLoading":      false,
		"refetchTrigger": nil,
		"routing":        map[string]any{"byWorkspace": map[string]any{}, "knownProviders": []any{}, "preview": map[string]any{"byWorkspace": map[string]any{}}},
		"providerHealth": map[string]any{"byWorkspace": map[string]any{}},
		"runAttempts":    map[string]any{"byRunId": map[string]any{}},
		"agentRouting":   map[string]any{"byAgentId": map[string]any{}},
	}
}

// officeAgents loads the office agent list for a workspace, returning empty when unavailable.
func (b bootStateBuilder) officeAgents(ctx context.Context, activeID string) any {
	if activeID == "" || b.p.services.OfficeSvcs.Agents == nil {
		return []any{}
	}
	result, err := b.p.services.OfficeSvcs.Agents.ListAgentsFromConfig(ctx, activeID)
	if err != nil {
		b.logBootError("list office agents", err)
		return []any{}
	}
	return result
}

// officeProjects loads the office project list with counts, returning empty when unavailable.
func (b bootStateBuilder) officeProjects(ctx context.Context, activeID string) any {
	if activeID == "" || b.p.services.OfficeSvcs.Projects == nil {
		return []any{}
	}
	result, err := b.p.services.OfficeSvcs.Projects.ListProjectsWithCountsFromConfig(ctx, activeID)
	if err != nil {
		b.logBootError("list office projects", err)
		return []any{}
	}
	return result
}

// officeInbox loads the office inbox items and count, returning empty when unavailable.
func (b bootStateBuilder) officeInbox(ctx context.Context, activeID string) (any, int) {
	if activeID == "" || b.p.services.OfficeSvcs.Dashboard == nil {
		return []any{}, 0
	}
	result, err := b.p.services.OfficeSvcs.Dashboard.GetInboxItems(ctx, activeID)
	if err != nil {
		b.logBootError("get office inbox", err)
		return []any{}, 0
	}
	return result, len(result)
}

// officeDashboard loads the office dashboard data, returning nil when unavailable.
func (b bootStateBuilder) officeDashboard(ctx context.Context, activeID string) any {
	if activeID == "" || b.p.services.OfficeSvcs.Dashboard == nil {
		return nil
	}
	data, err := b.p.services.OfficeSvcs.Dashboard.GetDashboardData(ctx, activeID)
	if err != nil {
		b.logBootError("get office dashboard", err)
		return nil
	}
	summaries, err := b.p.services.OfficeSvcs.Dashboard.GetAgentSummaries(ctx, activeID)
	if err != nil {
		b.logBootError("get office agent summaries", err)
		summaries = []officedashboard.AgentSummary{}
	}
	return officedashboard.NewDashboardResponse(data, summaries)
}

// addNeedsYouInboxState adds the Needs-you Inbox boot-hydration producer: the
// second of the count's two allowed producers (needs-you-inbox
// design-01#Data-and-contracts), run at the same default limit and
// workspace/sidecar scope as the list endpoint, for the same active workspace
// quick chat already resolves for this route. Absent when the flag is off or
// no active workspace resolves, so the client can tell "not seeded" from "zero".
func (b bootStateBuilder) addNeedsYouInboxState(
	ctx context.Context,
	req *http.Request,
	state map[string]any,
	route webapp.RouteClassification,
) {
	if !b.p.features.NeedsYouInbox || b.p.taskRepo == nil {
		return
	}
	workspaceID := b.resolveQuickChatWorkspaceID(ctx, req, state, route)
	if workspaceID == "" {
		return
	}
	inboxReader := inboxReaderAdapter{tasks: b.p.taskSvc, repo: b.p.taskRepo}
	read := workspaceinbox.NewService(inboxReader, inboxReader).List(
		ctx, workspaceID, clarification.InboxUserID(ctx),
	)
	readHasMore := false
	for _, source := range read.Sources {
		readHasMore = readHasMore || source.HasMore || source.Status != "ok"
	}
	state["inboxBoot"] = map[string]any{
		bootStateKeyWorkspaceID: workspaceID,
		"count":                 len(read.Items),
		"hasMore":               readHasMore,
	}
	count, hasMore, nextSnoozeExpiry, err := clarification.InboxBootSummary(
		ctx, b.p.taskRepo, workspaceID, clarification.InboxUserID(ctx), time.Now().UTC(),
	)
	if err != nil {
		b.logBootError("get needs-you inbox boot summary", err)
		return
	}
	state["needsYouInboxBoot"] = map[string]any{
		bootStateKeyWorkspaceID: workspaceID,
		"count":                 count,
		"hasMore":               hasMore,
		"nextSnoozeExpiry":      formatOptionalBootTime(nextSnoozeExpiry),
	}
}
