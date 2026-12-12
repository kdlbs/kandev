package office

import (
	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/office/agentchat"
	"github.com/kandev/kandev/internal/office/agents"
	"github.com/kandev/kandev/internal/office/approvals"
	"github.com/kandev/kandev/internal/office/channels"
	"github.com/kandev/kandev/internal/office/config"
	"github.com/kandev/kandev/internal/office/configsync"
	"github.com/kandev/kandev/internal/office/costs"
	"github.com/kandev/kandev/internal/office/dashboard"
	"github.com/kandev/kandev/internal/office/labels"
	"github.com/kandev/kandev/internal/office/onboarding"
	"github.com/kandev/kandev/internal/office/pause"
	"github.com/kandev/kandev/internal/office/projects"
	"github.com/kandev/kandev/internal/office/routines"
	officeruntime "github.com/kandev/kandev/internal/office/runtime"
	"github.com/kandev/kandev/internal/office/skills"
	"github.com/kandev/kandev/internal/office/tree_controls"
	"github.com/kandev/kandev/internal/office/workspaces"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

// RegisterAllRoutes delegates route registration to each feature package.
// handoff wires the guarded agent-caller comment-read branch of
// dashboard.listComments; it may be nil where no HandoffService is
// available, in which case an agent request to that route responds 503.
// handoffDeps backs the cross-workspace handoff runtime action
// (POST /runtime/handoffs); its zero value disables the action with a
// runtime-dependency-missing error rather than a nil-pointer panic.
func RegisterAllRoutes(
	router *gin.RouterGroup,
	svcs *Services,
	handoff *taskservice.HandoffService,
	handoffDeps officeruntime.HandoffDependencies,
	log *logger.Logger,
	crossWorkspace ...officeruntime.CrossWorkspaceGateway,
) {
	agents.RegisterRoutes(router, svcs.Agents, log)
	agentchat.RegisterRoutes(router, svcs.Repo, svcs.Scheduler)
	// A typed-nil *HandoffService must not reach the TaskReadRelation
	// interface: the runtime's nil check would miss it and dereference it.
	var taskReads officeruntime.TaskReadRelation
	if handoff != nil {
		taskReads = handoff
	}
	runtimeHandler := officeruntime.NewHandler(
		svcs.Agents,
		officeruntime.NewActions(officeruntime.ActionDependencies{
			Comments:   svcs.Dashboard,
			Tasks:      svcs.Workspaces,
			TaskStatus: svcs.Dashboard,
			TaskEditor: runtimeTaskEditor{
				project: svcs.Repo.EditableTaskProject,
				writer:  svcs.TaskWriter,
				publish: svcs.Dashboard.PublishTaskEdit,
			},
			Agents:        svcs.Agents,
			Projects:      svcs.Projects,
			Approvals:     svcs.Approvals,
			Runs:          svcs.Workspaces,
			AgentModifier: svcs.Agents,
			Skills:        svcs.Skills,
			Handoff:       handoffDeps,
			TaskReads:     taskReads,
			ChatProjects:  svcs.Repo,
		}),
		svcs.Skills,
		svcs.Workspaces,
		newRuntimeDecisionRecorder(svcs.Dashboard),
		log,
		svcs.Dashboard,
	)
	if len(crossWorkspace) > 0 {
		runtimeHandler.SetCrossWorkspace(crossWorkspace[0])
	}
	officeruntime.RegisterRoutes(router, runtimeHandler)

	skillsHandler := skills.NewHandler(svcs.Skills)
	skillsHandler.RegisterRoutes(router)

	projectsHandler := projects.NewHandler(svcs.Projects)
	projects.RegisterRoutes(router, projectsHandler)

	costsHandler := costs.NewHandler(svcs.Costs)
	costsHandler.RegisterRoutes(router)

	routinesHandler := routines.NewHandler(svcs.Routines)
	routines.RegisterRoutes(router, routinesHandler)

	approvals.RegisterRoutes(router, svcs.Approvals)

	channelsHandler := channels.NewHandler(svcs.Channels)
	channels.RegisterRoutes(router, channelsHandler)

	// A typed-nil *configsync.Service must not be assigned directly to the
	// ActiveSourceChecker interface parameter: that would produce a non-nil
	// interface wrapping a nil pointer, and Handler's `guard == nil` check
	// would then miss it, calling HasActiveSource on a nil receiver.
	var configSyncGuard config.ActiveSourceChecker
	if svcs.ConfigSync != nil {
		configSyncGuard = svcs.ConfigSync
	}
	configHandler := config.NewHandler(svcs.Config, configSyncGuard, log)
	config.RegisterRoutes(router, configHandler)

	if svcs.ConfigSync != nil {
		configSyncHandler := configsync.NewHandler(svcs.ConfigSync, log)
		configsync.RegisterRoutes(router, configSyncHandler)
	}

	var dashboardConfigSyncGuard dashboard.ActiveSourceChecker
	if svcs.ConfigSync != nil {
		dashboardConfigSyncGuard = svcs.ConfigSync
	}
	dashboard.RegisterRoutes(router, svcs.Dashboard, svcs.Repo, svcs.GitManager, handoff, dashboardConfigSyncGuard, log)

	if svcs.Documents != nil {
		docHandler := dashboard.NewDocumentHandler(svcs.Documents, svcs.KandevHome, log)
		dashboard.RegisterDocumentRoutes(router, docHandler)
	}

	onboarding.RegisterRoutes(router, svcs.Onboarding, log)

	labels.RegisterRoutes(router, svcs.Labels)

	tree_controls.RegisterRoutes(router, tree_controls.NewHandler(svcs.TreeControls))
	workspaces.RegisterRoutes(router, workspaces.NewHandler(svcs.Workspaces))

	pause.RegisterRoutes(router, pause.NewHandler(svcs.Pause))
}
