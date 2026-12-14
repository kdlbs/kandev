package backendapp

import (
	"errors"
	replaywire "github.com/kdlbs/kandev/apps/backend/internal/coordinator/replay/wire"
	"github.com/kdlbs/kandev/apps/backend/internal/sshconnections"
	taskusage "github.com/kdlbs/kandev/apps/backend/internal/task/usage"

	brokerllm "github.com/kdlbs/kandev/apps/backend/internal/agent/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/managedruntime"
	agentruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime"
	dynamicruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/dynamic"
	settingsstore "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/store"
	analyticsrepository "github.com/kdlbs/kandev/apps/backend/internal/analytics/repository"
	authservice "github.com/kdlbs/kandev/apps/backend/internal/auth"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/hostnames"
	authstore "github.com/kdlbs/kandev/apps/backend/internal/auth/store"
	"github.com/kdlbs/kandev/apps/backend/internal/automation"
	canvasservice "github.com/kdlbs/kandev/apps/backend/internal/canvas"
	"github.com/kdlbs/kandev/apps/backend/internal/coordinator"
	"github.com/kdlbs/kandev/apps/backend/internal/credentialrefresh"
	editorservice "github.com/kdlbs/kandev/apps/backend/internal/editors/service"
	editorstore "github.com/kdlbs/kandev/apps/backend/internal/editors/store"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/policy"
	"github.com/kdlbs/kandev/apps/backend/internal/gitcredentials"
	"github.com/kdlbs/kandev/apps/backend/internal/github"
	"github.com/kdlbs/kandev/apps/backend/internal/gitlab"
	"github.com/kdlbs/kandev/apps/backend/internal/jira"
	"github.com/kdlbs/kandev/apps/backend/internal/linear"
	notificationservice "github.com/kdlbs/kandev/apps/backend/internal/notifications/service"
	notificationstore "github.com/kdlbs/kandev/apps/backend/internal/notifications/store"
	office "github.com/kdlbs/kandev/apps/backend/internal/office"
	officesqlite "github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/office/retention"
	officeservice "github.com/kdlbs/kandev/apps/backend/internal/office/service"
	"github.com/kdlbs/kandev/apps/backend/internal/org"
	"github.com/kdlbs/kandev/apps/backend/internal/orgunit"
	"github.com/kdlbs/kandev/apps/backend/internal/persistence/requiredstores"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins"
	promptservice "github.com/kdlbs/kandev/apps/backend/internal/prompts/service"
	promptstore "github.com/kdlbs/kandev/apps/backend/internal/prompts/store"
	"github.com/kdlbs/kandev/apps/backend/internal/promptsync"
	quickterminalrepository "github.com/kdlbs/kandev/apps/backend/internal/quickterminal/repository"
	"github.com/kdlbs/kandev/apps/backend/internal/runtimeflags"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/sentry"
	systemsettings "github.com/kdlbs/kandev/apps/backend/internal/system/settings"
	taskchanges "github.com/kdlbs/kandev/apps/backend/internal/task/changes"
	"github.com/kdlbs/kandev/apps/backend/internal/task/deliveryretention"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
	"github.com/kdlbs/kandev/apps/backend/internal/task/share"
	terminalrepo "github.com/kdlbs/kandev/apps/backend/internal/terminal/repository"
	terminalservice "github.com/kdlbs/kandev/apps/backend/internal/terminal/service"
	userservice "github.com/kdlbs/kandev/apps/backend/internal/user/service"
	userstore "github.com/kdlbs/kandev/apps/backend/internal/user/store"
	utilityservice "github.com/kdlbs/kandev/apps/backend/internal/utility/service"
	utilitystore "github.com/kdlbs/kandev/apps/backend/internal/utility/store"
	workflowrepository "github.com/kdlbs/kandev/apps/backend/internal/workflow/repository"
	workflowservice "github.com/kdlbs/kandev/apps/backend/internal/workflow/service"
	"github.com/kdlbs/kandev/apps/backend/internal/workflowsync"
	"github.com/kdlbs/kandev/apps/backend/internal/worktree"
)

type Repositories struct {
	gitCredentialReissueSigner       *gitcredentials.ReissueCapabilitySigner
	gitCredentialReissueSignerSource string
	RequiredStores                   *requiredstores.Tracker
	Task                             *sqliterepo.Repository
	Analytics                        analyticsrepository.Repository
	UsageHistoryStop                 func() error
	usageHistoryControl              *usageHistoryProjectionControl
	AgentSettings                    settingsstore.Repository
	User                             userstore.Repository
	SSHConnections                   *sshconnections.Store
	SSHIdentityVault                 *secrets.SSHIdentityVault
	// UserAccounts is the account-management view of the same user store
	// (list/create/role/status), consumed by the auth service.
	UserAccounts  userstore.AccountRepository
	Notification  notificationstore.Repository
	Editor        editorstore.Repository
	Prompts       promptstore.Repository
	Utility       utilitystore.Repository
	Workflow      *workflowrepository.Repository
	Secrets       secrets.SecretStore
	Office        *officesqlite.Repository
	Terminal      *terminalrepo.Repository
	QuickTerminal *quickterminalrepository.Repository
	RuntimeFlags  *runtimeflags.SQLiteStore
	// Auth persists login identities, sessions, PATs, and invites.
	Auth           *authstore.Store
	HostnameCache  *hostnames.Store
	SystemSettings *systemsettings.Store
}

type Services struct {
	LLMProxyBroker           *brokerllm.Broker
	CredentialRefresh        *credentialrefresh.Coordinator
	ExecutionPolicy          *policy.Policy
	capacityRetryClock       *e2eCapacityRetryClock
	TurnHistoryStore         *taskchanges.GitHistoryStore
	TurnHistory              *taskchanges.HistoryService
	DeliveryRetention        *deliveryretention.Worker
	SSHConnections           *sshconnections.Service
	ManagedRuntimeSelections managedruntime.SelectionStore
	DynamicProfileResolver   *agentruntime.ProfileExecutionResolver
	DynamicBindingResolver   *dynamicruntime.CredentialBindingResolver
	Task                     *taskservice.Service
	// Org owns organizations. Always non-nil; Enabled() reports whether the
	// multi-tenancy feature is on.
	Org           *org.Service
	OrgUnits      *orgunit.Service
	User          *userservice.Service
	Editor        *editorservice.Service
	Notification  *notificationservice.Service
	Prompts       *promptservice.Service
	Utility       *utilityservice.Service
	Workflow      *workflowservice.Service
	GitHub        *github.Service
	GitLab        *gitlab.Service
	GitLabCleanup func() error
	Jira          *jira.Service
	Linear        *linear.Service
	Sentry        *sentry.Service
	// WorkflowSync keeps workspace workflows in sync with definition files
	// in a configured GitHub repository. Nil when GitHub is unavailable.
	WorkflowSync *workflowsync.Service
	// PromptSync keeps install-wide saved prompts in sync with Markdown files
	// in one repository directory.
	PromptSync *promptsync.Service
	Share      *share.HTTPHandlers
	Office     *officeservice.Service
	OfficeSvcs *office.Services
	// OrchScheduler is the office SchedulerIntegration constructed by
	// startSchedulingRuntime. Exposed here so registerRoutes can
	// wire SetTaskContextProvider after the HandoffService is built.
	OrchScheduler *officeservice.SchedulerIntegration
	// WorktreeMgr is the worktree manager. Exposed here so the install-wide
	// storage-maintenance composition can reach it for workspace cleanup.
	WorktreeMgr *worktree.Manager
	// Retention owns the office_routine_runs/runs history sweep scheduler,
	// its HTTP surface, and its health checker. Kept regardless of the
	// Office feature flag, matching every other required-schema owner: rows
	// written while Office was enabled still need bounding after it is
	// turned off.
	Retention *retention.Runtime
	// Terminal is the first-class user-terminal service (rename, park, etc.).
	// Wired into the gateway once lifecycle.Manager is up so the PTY backend
	// is available.
	Terminal     *terminalservice.Service
	RuntimeFlags *runtimeflags.Service
	// Automation is the trigger-based automation subsystem (cron, GitHub PR
	// events, webhooks). Independent of Office — has its own scheduler and
	// creates tasks via the task service.
	Automation *automation.Components
	// Plugins is the extensible plugin system service (registration
	// registry, event delivery, health monitoring). Always constructed
	// (non-nil) when initialization succeeds.
	Plugins *plugins.Service
	// PluginToolCatalog fans lifecycle catalog changes out to agentctl
	// executions and in-process MCP servers. Nil until main starts plugins.
	PluginToolCatalog *pluginToolCatalogFanout
	// AgentConversations is the managed workspace agent conversation
	// service behind the agent_conversation Host capability. Nil when the
	// plugins service itself is unavailable.
	AgentConversations *taskservice.AgentConversationService
	PluginsCleanup     func() error
	// Canvas is the gated lifecycle service for agent-authored plugin web
	// applications. It is nil while features.canvases is disabled.
	Canvas *canvasservice.Service
	// CanvasDistribution owns bounded, user-bound export and installation
	// preparations. It is nil while features.canvases is disabled.
	CanvasDistribution *canvasservice.DistributionService
	// GitCredentials is the shared provider-neutral lease broker used by the
	// GitHub HTTP endpoint and task executor helper leases.
	GitCredentials *gitcredentials.Broker
	// Mentions owns the provider registry shared by # search and submission authorization.
	Mentions *MentionComponents
	// Auth is the opt-in authentication service (mode state machine, sessions,
	// PATs, invites). Always non-nil; in disabled mode it only answers
	// Mode() == ModeDisabled and the middleware injects the synthetic identity.
	Auth                    *authservice.Service
	SessionHostnameResolver *hostnames.Resolver
	// Coordinator is the workspace-coordinator service (CRUD, proposals-read,
	// stalls-read). Nil while features.coordinator is disabled; the backing
	// store is still always constructed (requiredstores catalog entry).
	Coordinator *coordinator.Service
	// UsageWriter is the task usage ledger writer; the coordinator registers
	// its post-commit spend observer on it. Nil until the writer starts.
	UsageWriter *taskusage.Writer
	// Pricing is the model price lookup the replay harness prices a dream's
	// replays with. Nil until the lookup is constructed.
	Pricing replaywire.PriceSource
}

type schedulerStopper interface {
	Stop() error
}

// schedulingRuntime owns the backend-wide queue and cron loops. Keeping the
// handles together gives startup-failure cleanup and signal-driven shutdown
// the same idempotent stop path.
type schedulingRuntime struct {
	runs schedulerStopper
	cron schedulerStopper
}

func (s *schedulingRuntime) Stop() error {
	if s == nil {
		return nil
	}
	var errs []error
	if s.cron != nil {
		if err := s.cron.Stop(); err != nil {
			errs = append(errs, err)
		}
	}
	if s.runs != nil {
		if err := s.runs.Stop(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
