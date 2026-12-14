package office

import (
	"github.com/kdlbs/kandev/apps/backend/internal/office/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/office/approvals"
	"github.com/kdlbs/kandev/apps/backend/internal/office/channels"
	"github.com/kdlbs/kandev/apps/backend/internal/office/config"
	"github.com/kdlbs/kandev/apps/backend/internal/office/configloader"
	"github.com/kdlbs/kandev/apps/backend/internal/office/configsync"
	"github.com/kdlbs/kandev/apps/backend/internal/office/costs"
	"github.com/kdlbs/kandev/apps/backend/internal/office/dashboard"
	"github.com/kdlbs/kandev/apps/backend/internal/office/infra"
	"github.com/kdlbs/kandev/apps/backend/internal/office/labels"
	"github.com/kdlbs/kandev/apps/backend/internal/office/onboarding"
	"github.com/kdlbs/kandev/apps/backend/internal/office/pause"
	"github.com/kdlbs/kandev/apps/backend/internal/office/projects"
	"github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/office/routines"
	"github.com/kdlbs/kandev/apps/backend/internal/office/scheduler"
	officeservice "github.com/kdlbs/kandev/apps/backend/internal/office/service"
	"github.com/kdlbs/kandev/apps/backend/internal/office/skills"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

// Services holds references to all feature services in the office domain.
// It is the central wiring point for HTTP handlers and background jobs.
type Services struct {
	Agents       *agents.AgentService
	Skills       *skills.SkillService
	Projects     *projects.ProjectService
	Costs        *costs.CostService
	Routines     *routines.RoutineService
	Approvals    *approvals.ApprovalService
	Channels     *channels.ChannelService
	Config       *config.ConfigService
	ConfigSync   *configsync.Service
	Dashboard    *dashboard.DashboardService
	Labels       *labels.LabelService
	Onboarding   *onboarding.OnboardingService
	Pause        *pause.Service
	Scheduler    *scheduler.SchedulerService
	TreeControls *officeservice.Service
	Workspaces   *officeservice.Service
	TaskWriter   taskWriter
	Documents    *taskservice.DocumentService
	Reconciler   *infra.Reconciler
	Repo         *sqlite.Repository
	GitManager   *configloader.GitManager
	// KandevHome is the base storage directory for attachment files.
	KandevHome string
}
