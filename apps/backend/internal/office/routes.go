package office

import (
	"github.com/gin-gonic/gin"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/office/agentchat"
	"github.com/kdlbs/kandev/apps/backend/internal/office/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/office/approvals"
	"github.com/kdlbs/kandev/apps/backend/internal/office/channels"
	"github.com/kdlbs/kandev/apps/backend/internal/office/config"
	"github.com/kdlbs/kandev/apps/backend/internal/office/configsync"
	"github.com/kdlbs/kandev/apps/backend/internal/office/costs"
	"github.com/kdlbs/kandev/apps/backend/internal/office/dashboard"
	"github.com/kdlbs/kandev/apps/backend/internal/office/labels"
	"github.com/kdlbs/kandev/apps/backend/internal/office/onboarding"
	"github.com/kdlbs/kandev/apps/backend/internal/office/pause"
	"github.com/kdlbs/kandev/apps/backend/internal/office/projects"
	"github.com/kdlbs/kandev/apps/backend/internal/office/routines"
	officeruntime "github.com/kdlbs/kandev/apps/backend/internal/office/runtime"
	"github.com/kdlbs/kandev/apps/backend/internal/office/skills"
	"github.com/kdlbs/kandev/apps/backend/internal/office/tree_controls"
	"github.com/kdlbs/kandev/apps/backend/internal/office/workspaces"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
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
) {
	agents.RegisterRoutes(router, svcs.Agents, log)
	agentchat.RegisterRoutes(router, svcs.Repo, svcs.Scheduler)
	// A typed-nil *HandoffService must not reach the TaskReadRelation
	// interface: the runtime's nil check would miss it and dereference it.
	var taskReads officeruntime.TaskReadRelation
	if handoff != nil {
		taskReads = handoff
	}
	officeruntime.RegisterRoutes(router, officeruntime.NewHandler(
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
	))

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
