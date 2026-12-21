package backendapp

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/discovery"
	"github.com/kandev/kandev/internal/agent/hostutility"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	"github.com/kandev/kandev/internal/agent/registry"
	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	agentsettingscontroller "github.com/kandev/kandev/internal/agent/settings/controller"
	agentsettingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	analyticsservice "github.com/kandev/kandev/internal/analytics/service"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/automation"
	canvasservice "github.com/kandev/kandev/internal/canvas"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/githubhost"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/coordinator"
	"github.com/kandev/kandev/internal/credentialrefresh"
	"github.com/kandev/kandev/internal/db"
	editorservice "github.com/kandev/kandev/internal/editors/service"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/gitcredentials"
	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/gitlab"
	"github.com/kandev/kandev/internal/gitsync"
	"github.com/kandev/kandev/internal/integrations/secretadapter"
	"github.com/kandev/kandev/internal/jira"
	"github.com/kandev/kandev/internal/linear"
	"github.com/kandev/kandev/internal/mcp/canvasskill"
	"github.com/kandev/kandev/internal/mentions"
	officeconfigsync "github.com/kandev/kandev/internal/office/configsync"
	"github.com/kandev/kandev/internal/org"
	"github.com/kandev/kandev/internal/orgunit"
	"github.com/kandev/kandev/internal/persistence/requiredstores"
	"github.com/kandev/kandev/internal/plugins"
	promptservice "github.com/kandev/kandev/internal/prompts/service"
	"github.com/kandev/kandev/internal/promptsync"
	"github.com/kandev/kandev/internal/repoclone"
	"github.com/kandev/kandev/internal/reposync"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/sentry"
	"github.com/kandev/kandev/internal/sshconnections"
	"github.com/kandev/kandev/internal/steptelemetry"
	systemsettings "github.com/kandev/kandev/internal/system/settings"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/kandev/kandev/internal/task/share"
	userservice "github.com/kandev/kandev/internal/user/service"
	"github.com/kandev/kandev/internal/utility/profilebinding"
	utilityservice "github.com/kandev/kandev/internal/utility/service"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowservice "github.com/kandev/kandev/internal/workflow/service"
	"github.com/kandev/kandev/internal/workflowsync"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/kdlbs/kandev/pluginsdk"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	canonicalKandevOwner = "kdlbs"
	canonicalKandevName  = "kandev"
)

func provideServices(ctx context.Context, cfg *config.Config, log *logger.Logger, repos *Repositories, dbPool *db.Pool, eventBus bus.EventBus, agentRegistry *registry.Registry, version string) (*Services, *agentsettingscontroller.Controller, error) {
	if repos == nil || repos.RequiredStores == nil {
		return nil, nil, errors.New("required-store tracker is unavailable")
	}
	if err := migrateDynamicProfileTierActivations(ctx, cfg, repos, log); err != nil {
		return nil, nil, fmt.Errorf("migrate dynamic profile tier activations: %w", err)
	}
	storeTracker := repos.RequiredStores
	if cfg.Features.Canvases {
		if err := canvasskill.EnsureMaterialized(cfg.ResolvedHomeDir()); err != nil {
			return nil, nil, fmt.Errorf("materialize canvas authoring skill: %w", err)
		}
	}
	// Load custom TUI agents from DB into registry before discovery
	loadCustomTUIAgents(context.Background(), repos, agentRegistry, log)

	managedRuntimeSelections, discoveryRegistry, err := initManagedRuntimeAndDiscovery(context.Background(), repos, agentRegistry, log)
	if err != nil {
		return nil, nil, err
	}
	userSecretStore := secrets.NewUserVisibleStore(repos.Secrets)
	agentSettingsController := agentsettingscontroller.NewController(repos.AgentSettings, discoveryRegistry, agentRegistry, repos.Task, log)
	agentSettingsController.SetDynamicAgentRoutingEnabled(cfg.Features.DynamicAgentRouting)
	agentSettingsController.SetSecretStore(userSecretStore)
	agentSettingsController.SetManagedRuntimeSelectionStore(managedRuntimeSelections)
	agentSettingsController.SetRuntimeAutoUpdateStore(managedruntime.NewAutoUpdateStore(repos.SystemSettings))

	core, err := initCoreTaskServices(ctx, cfg, repos, dbPool, eventBus, agentRegistry, storeTracker, log)
	if err != nil {
		return nil, nil, err
	}
	taskSvc, workflowSvc, promptSvc := core.taskSvc, core.workflowSvc, core.promptSvc
	taskSvc.SetWorkspaceCollaboration(&workspaceCollaborationBoundary{
		enabled: cfg.Features.WorkspaceCollaboration, store: repos.Task,
	}, repos.Task)

	wireTaskWorkflowCrossReferences(taskSvc, workflowSvc, core.editorSvc, userSecretStore, repos, log)

	providers, err := initThirdPartyProviders(ctx, cfg, dbPool, eventBus, repos, storeTracker, taskSvc, promptSvc, workflowSvc, log)
	if err != nil {
		return nil, nil, err
	}
	credentialRefresh := credentialrefresh.New(nil)
	if providers.github != nil {
		providers.github.SetCredentialRefreshCoordinator(credentialRefresh)
	}
	if providers.jira != nil {
		providers.jira.SetCredentialRefreshCoordinator(credentialRefresh)
	}
	if providers.github != nil {
		agentSettingsController.SetCopilotGrantProbeResolver(copilotGrantProbeAdapter{github: providers.github})
	}
	agentSettingsController.SetWorkspaceAuthorizer(core.taskSvc.AuthorizeWorkspaceAccess)
	credentialCopier, _ := repos.Secrets.(secrets.CredentialCopier)
	taskSvc.SetWorkspaceCloner(&workspaceClonePersistence{
		writer: dbPool.Writer(), tasks: repos.Task, workflows: repos.Workflow,
		github: providers.github, secrets: credentialCopier,
		validateProfile: taskSvc.ValidateWorkspaceCloneProfile,
	})
	integrations, err := initIntegrationWiring(
		ctx, cfg, dbPool, eventBus, repos, storeTracker, taskSvc, workflowSvc, agentSettingsController, providers.github, providers.gitlab, agentRegistry, version, log,
	)
	if err != nil {
		return nil, nil, err
	}
	pluginsSvc := integrations.pluginsSvc
	if pluginsSvc != nil {
		boundary := &workspaceCollaborationBoundary{enabled: cfg.Features.WorkspaceCollaboration, store: repos.Task}
		pluginsSvc.SetHostCallContextPolicy(boundary.enabled, boundary.validatePluginCall)
		taskSvc.SetSidebarGroupingResolver(pluginsSvc)
	}
	taskSvc.SetRepositorySelectionResolver(repositorySelectionResolver{
		github: providers.github, gitlab: providers.gitlab,
		plugins: pluginsSvc,
	})

	services := assembleServices(managedRuntimeSelections, core, providers, integrations, credentialRefresh)
	if services.Plugins != nil {
		services.Plugins.SetSourceIssueController(pluginSourceIssueController{
			tasks: services.Task, jira: services.Jira, linear: services.Linear,
			links: services.Plugins, provider: services.Plugins,
		})
	}
	services.SSHConnections = newSSHConnections(cfg, repos)
	repos.Task.SetExecutorBindingGuard(sshconnections.NewService(cfg.Features.SSHConnectionManager, repos.SSHConnections, repos.SSHIdentityVault))
	if services.SSHConnections != nil {
		if err := services.SSHConnections.RecoverEnrollments(ctx); err != nil {
			return nil, nil, fmt.Errorf("recover SSH enrollment: %w", err)
		}
	}
	mentionProviders := builtinMentionProviders(services, repos.Task)
	reserveBuiltinMentionIdentities(pluginsSvc, mentionProviders)
	mentionComponents, err := newMentionComponents(
		log,
		taskSvc,
		taskSvc,
		mentionProviders...,
	)
	if err != nil {
		return nil, nil, err
	}
	services.Mentions = mentionComponents
	return services, agentSettingsController, nil
}

// assembleServices collects the outputs of the earlier init* wiring steps
// into the Services struct returned to the caller.
func assembleServices(
	managedRuntimeSelections *managedruntime.Store,
	core *coreTaskServices,
	providers *thirdPartyProviders,
	integrations *integrationWiring,
	credentialRefresh *credentialrefresh.Coordinator,
) *Services {
	return &Services{
		ManagedRuntimeSelections: managedRuntimeSelections,
		CredentialRefresh:        credentialRefresh,
		DynamicProfileResolver:   core.dynamicResolver,
		DynamicBindingResolver:   core.dynamicBindingResolver,
		Task:                     core.taskSvc,
		Org:                      core.orgSvc,
		OrgUnits:                 core.unitSvc,
		User:                     core.userSvc,
		Editor:                   core.editorSvc,
		Prompts:                  core.promptSvc,
		Utility:                  core.utilitySvc,
		Workflow:                 core.workflowSvc,
		GitHub:                   providers.github,
		GitLab:                   providers.gitlab,
		GitLabCleanup:            providers.gitlabCleanup,
		Jira:                     providers.jira,
		Linear:                   providers.linear,
		Sentry:                   providers.sentry,
		WorkflowSync:             providers.workflowSync,
		PromptSync:               providers.promptSync,
		Share:                    integrations.shareHTTP,
		Automation:               integrations.automationComponents,
		Plugins:                  integrations.pluginsSvc,
		AgentConversations:       integrations.agentConversationsSvc,
		PluginsCleanup:           integrations.pluginsCleanup,
		Canvas:                   integrations.canvasSvc,
		CanvasDistribution:       integrations.canvasDistributionSvc,
		GitCredentials:           integrations.gitCredentialBroker,
		Coordinator:              integrations.coordinatorSvc,
		// Office is constructed later in initOfficeServices once all
		// of its dependencies (config loader, task integrations, etc.) are available.
		Office: nil,
		// Notification service is initialized after gateway is available.
		Notification: nil,
	}
}

// coreTaskServices bundles the task-service dependency graph
// initCoreTaskServices constructs: the smaller services the task service
// depends on, the task service itself, and the org/unit services whose
// tenancy migration must run against an already-constructed task service.
type coreTaskServices struct {
	userSvc                *userservice.Service
	editorSvc              *editorservice.Service
	promptSvc              *promptservice.Service
	utilitySvc             *utilityservice.Service
	dynamicResolver        *agentruntime.ProfileExecutionResolver
	dynamicBindingResolver *dynamicruntime.CredentialBindingResolver
	workflowSvc            *workflowservice.Service
	taskSvc                *taskservice.Service
	orgSvc                 *org.Service
	unitSvc                *orgunit.Service
}

func initCoreTaskServices(
	ctx context.Context,
	cfg *config.Config,
	repos *Repositories,
	dbPool *db.Pool,
	eventBus bus.EventBus,
	agentRegistry *registry.Registry,
	storeTracker *requiredstores.Tracker,
	log *logger.Logger,
) (*coreTaskServices, error) {
	userSvc := userservice.NewService(repos.User, eventBus, log)
	editorSvc := editorservice.NewService(repos.Editor, repos.Task, userSvc)
	promptSvc := promptservice.NewService(repos.Prompts)
	promptSvc.SetEventBus(eventBus, log)
	utilitySvc := utilityservice.NewService(repos.Utility)
	utilitySvc.SetProfileResolver(profilebinding.New(repos.AgentSettings, func(agentID string) bool {
		if agentID == agents.DynamicAgentID {
			return cfg.Features.DynamicAgentRouting
		}
		_, ok := agentRegistry.GetInferenceAgent(agentID)
		return ok
	}))
	dynamicResolver, dynamicBindingResolver, err := initDynamicRuntimeResolver(ctx, repos, cfg, log)
	if err != nil {
		return nil, err
	}
	utilitySvc.SetExecutionProfileResolver(dynamicResolver)
	workflowSvc := workflowservice.NewService(repos.Workflow, log)
	pendingActionProjectionEpoch, err := repos.Task.NextPendingActionProjectionEpoch(ctx)
	if err != nil {
		return nil, fmt.Errorf("allocate pending-action projection epoch: %w", err)
	}
	taskSvc := taskservice.NewService(
		taskservice.Repos{
			Workspaces:         repos.Task,
			Tasks:              repos.Task,
			TaskRepos:          repos.Task,
			WorkspaceFolders:   repos.Task,
			Workflows:          repos.Task,
			Messages:           repos.Task,
			Attachments:        repos.Task,
			Turns:              repos.Task,
			TurnChanges:        repos.Task,
			Sessions:           repos.Task,
			GitSnapshots:       repos.Task,
			RepoEntities:       repos.Task,
			DiscoveryRoots:     repos.Task,
			RepositorySets:     repos.Task,
			BranchPolicies:     repos.Task,
			RepositoryCleanup:  repos.Task,
			Executors:          repos.Task,
			Environments:       repos.Task,
			TaskEnvironments:   repos.Task,
			Reviews:            repos.Task,
			ResourceCleanups:   repos.Task,
			StatusSummaries:    repos.Task,
			TaskActivity:       repos.Task,
			SubagentContexts:   repos.Task,
			Usage:              repos.Task,
			BackgroundWork:     repos.Task,
			RecoveryOperations: repos.Task,
			AgentProfiles:      repos.AgentSettings,
			AgentProfileExecutorValidator: &taskAgentExecutorCompatibilityValidator{
				profiles:        repos.AgentSettings,
				agentRegistry:   agentRegistry,
				dynamicResolver: dynamicResolver,
				secrets:         secrets.NewUserVisibleStore(repos.Secrets),
			},
		},
		eventBus,
		log,
		taskservice.RepositoryDiscoveryConfig{
			Roots:             cfg.RepositoryDiscovery.Roots,
			MaxDepth:          cfg.RepositoryDiscovery.MaxDepth,
			TaskWorktreeRoots: []string{filepath.Join(cfg.ResolvedHomeDir(), "tasks")},
			DesktopRuntime:    strings.EqualFold(strings.TrimSpace(os.Getenv("KANDEV_DESKTOP_RUNTIME")), "true"),
		},
	)
	if err := taskSvc.ReconcileWorkspaceRecoveryOperations(ctx); err != nil {
		return nil, fmt.Errorf("reconcile managed workspace recovery operations: %w", err)
	}
	wireSidebarWorkspaceAccess(userSvc, taskSvc)
	taskSvc.SetPendingActionProjectionEpoch(pendingActionProjectionEpoch)
	// Workspace membership needs to resolve colleague names and reject
	// disabled or unknown accounts before writing a row.
	taskSvc.SetUserDirectory(newUserDirectoryAdapter(repos.UserAccounts))
	orgSvc, unitSvc, err := initOrgAndUnitServices(ctx, cfg, dbPool, repos, storeTracker, taskSvc, log)
	if err != nil {
		return nil, err
	}
	return &coreTaskServices{
		userSvc: userSvc, editorSvc: editorSvc, promptSvc: promptSvc, utilitySvc: utilitySvc,
		dynamicResolver: dynamicResolver, dynamicBindingResolver: dynamicBindingResolver,
		workflowSvc: workflowSvc, taskSvc: taskSvc, orgSvc: orgSvc, unitSvc: unitSvc,
	}, nil
}

func wireSidebarWorkspaceAccess(userSvc *userservice.Service, taskSvc *taskservice.Service) {
	taskSvc.SetWorkspaceRepositoryRecentUseDeleter(userSvc)
	userSvc.SetSidebarWorkspaceAccess(func(ctx context.Context) ([]string, error) {
		workspaces, err := taskSvc.ListWorkspaces(ctx)
		if err != nil {
			return nil, err
		}
		ids := make([]string, 0, len(workspaces))
		for _, workspace := range workspaces {
			ids = append(ids, workspace.ID)
		}
		return ids, nil
	})
}

// initManagedRuntimeAndDiscovery loads the managed-runtime default
// selections and reconciles them against the agent registry, then loads the
// discovery registry that depends on the reconciled defaults.
func initManagedRuntimeAndDiscovery(
	ctx context.Context,
	repos *Repositories,
	agentRegistry *registry.Registry,
	log *logger.Logger,
) (*managedruntime.Store, *discovery.Registry, error) {
	managedRuntimeSettings := repos.SystemSettings
	if managedRuntimeSettings == nil {
		return nil, nil, fmt.Errorf("initialize managed runtime settings: required store is unavailable")
	}
	managedRuntimeSelections := managedruntime.NewStore(managedRuntimeSettings)
	if err := bootstrapOpenCodeSelection(ctx, managedRuntimeSelections, repos, agentRegistry, log); err != nil {
		return nil, nil, fmt.Errorf("OpenCode runtime selection bootstrap: %w", err)
	}
	agentRegistry.SetManagedRuntimeSelectionStore(managedRuntimeSelections)
	if err := reconcileManagedRuntimeDefaults(ctx, managedRuntimeSelections, agentRegistry, log); err != nil {
		return nil, nil, fmt.Errorf("reconcile managed runtime defaults: %w", err)
	}
	discoveryRegistry, err := discovery.LoadRegistry(ctx, agentRegistry, log)
	if err != nil {
		return nil, nil, err
	}
	return managedRuntimeSelections, discoveryRegistry, nil
}

// initDynamicRuntimeResolver builds the dynamic-agent-routing circuit
// registry, engine, and credential binding resolver, and returns the
// execution-profile resolver that wraps them.
func initDynamicRuntimeResolver(
	ctx context.Context,
	repos *Repositories,
	cfg *config.Config,
	log *logger.Logger,
) (*agentruntime.ProfileExecutionResolver, *dynamicruntime.CredentialBindingResolver, error) {
	dynamicCircuits := dynamicruntime.NewCircuitRegistry(
		dynamicruntime.WithCircuitPersistence(repos.Task),
		dynamicruntime.WithCircuitLogger(log.Zap()),
	)
	if err := dynamicCircuits.Restore(ctx); err != nil {
		return nil, nil, fmt.Errorf("restore dynamic routing health: %w", err)
	}
	dynamicEngine := dynamicruntime.NewEngine(
		dynamicruntime.WithPersistence(repos.Task),
		dynamicruntime.WithStateLoader(repos.Task),
		dynamicruntime.WithCircuitRegistry(dynamicCircuits),
		dynamicruntime.WithEngineLogger(log.Zap()),
	)
	dynamicBindingResolver, err := dynamicruntime.NewPersistentCredentialBindingResolver(ctx, repos.Task)
	if err != nil {
		return nil, nil, fmt.Errorf("initialize dynamic routing installation key: %w", err)
	}
	dynamicResolver := agentruntime.NewProfileExecutionResolver(
		repos.AgentSettings,
		dynamicEngine,
		cfg.Features.DynamicAgentRouting,
	)
	dynamicResolver.SetCredentialBindingResolver(dynamicBindingResolver)
	return dynamicResolver, dynamicBindingResolver, nil
}

// initOrgAndUnitServices builds the organization and organization-unit
// services, runs the one-time tenancy migration that creates the default
// organization, and wires the unit tree back into the task and org services.
func initOrgAndUnitServices(
	ctx context.Context,
	cfg *config.Config,
	dbPool *db.Pool,
	repos *Repositories,
	storeTracker *requiredstores.Tracker,
	taskSvc *taskservice.Service,
	log *logger.Logger,
) (*org.Service, *orgunit.Service, error) {
	// The default organization is named generically: an instance has no
	// company name to borrow, and an operator renames it in one click.
	const defaultOrgName = "Default organization"
	orgSvc, orgErr := buildOrgService(cfg, dbPool, repos, taskSvc, log)
	if recordErr := recordRequiredStore(ctx, storeTracker, "organizations", orgErr); recordErr != nil {
		return nil, nil, fmt.Errorf("initialize organizations: %w", recordErr)
	}
	// The tenancy migration runs once at boot: it creates the default
	// organization and puts every pre-tenancy user and workspace into it.
	if _, err := orgSvc.EnsureDefaultOrg(ctx, defaultOrgName); err != nil {
		return nil, nil, fmt.Errorf("organization migration: %w", err)
	}
	// The unit tree is built after the tenancy migration, which is what stamps
	// organization ids: placing a workspace before it knows its organization
	// would put it under the wrong root.
	unitSvc, unitErr := buildOrgUnitService(dbPool, repos.Task, repos.UserAccounts, log)
	if recordErr := recordRequiredStore(ctx, storeTracker, "organization-units", unitErr); recordErr != nil {
		return nil, nil, fmt.Errorf("initialize organization units: %w", recordErr)
	}
	taskSvc.SetUnitPlacer(unitSvc)
	taskSvc.SetUnitReach(unitSvc)
	// Deleting an organization must take its unit tree with it.
	orgSvc.SetUnitDeleter(unitSvc)
	return orgSvc, unitSvc, nil
}

// integrationWiring bundles the plugins, canvas, git-credential/share, and
// automation stacks initIntegrationWiring constructs together, so
// provideServices makes one call and one error check instead of four.
type integrationWiring struct {
	pluginsSvc            *plugins.Service
	pluginsCleanup        func() error
	agentConversationsSvc *taskservice.AgentConversationService
	canvasSvc             *canvasservice.Service
	canvasDistributionSvc *canvasservice.DistributionService
	gitCredentialBroker   *gitcredentials.Broker
	shareHTTP             *share.HTTPHandlers
	automationComponents  *automation.Components
	coordinatorSvc        *coordinator.Service
}

func initIntegrationWiring(
	ctx context.Context,
	cfg *config.Config,
	dbPool *db.Pool,
	eventBus bus.EventBus,
	repos *Repositories,
	storeTracker *requiredstores.Tracker,
	taskSvc *taskservice.Service,
	workflowSvc *workflowservice.Service,
	agentSettingsController *agentsettingscontroller.Controller,
	githubSvc *github.Service,
	gitlabSvc *gitlab.Service,
	agentRegistry *registry.Registry,
	version string,
	log *logger.Logger,
) (*integrationWiring, error) {
	pluginsSvc, pluginsCleanup, agentConversationsSvc, err := initPluginsWiring(
		ctx, cfg, dbPool, eventBus, repos, storeTracker, taskSvc, workflowSvc, agentSettingsController, githubSvc, agentRegistry, version, log,
	)
	if err != nil {
		return nil, err
	}
	cleanupTransferred := false
	defer func() {
		if !cleanupTransferred && pluginsCleanup != nil {
			_ = pluginsCleanup()
		}
	}()
	canvasSvc, canvasDistributionSvc, err := initCanvasWiring(ctx, cfg, dbPool, eventBus, storeTracker, taskSvc, pluginsSvc, version, log)
	if err != nil {
		return nil, err
	}
	gitCredentialBroker, shareHTTP, err := initGitCredentialAndRemoteWiring(
		ctx, cfg, dbPool, repos, storeTracker, taskSvc, githubSvc, gitlabSvc, pluginsSvc, version, log,
	)
	if err != nil {
		return nil, err
	}
	automationComponents, err := initAutomationWiring(ctx, dbPool, eventBus, githubSvc, storeTracker, taskSvc, workflowSvc, repos, log)
	if err != nil {
		return nil, err
	}
	if pluginsSvc != nil && automationComponents != nil {
		automationComponents.Service.SetManagedConversationDestinationResolver(pluginsSvc)
		automationComponents.Service.SetManagedConversationAutomationDelivery(managedConversationAutomationDeliveryAdapter{plugins: pluginsSvc})
		pluginsSvc.SetManagedConversationSchedules(managedConversationScheduleAdapter{service: automationComponents.Service})
		pluginsSvc.SetAutomationHistoryDataSource(automationHistoryAdapter{service: automationComponents.Service})
	}
	coordinatorSvc, err := initCoordinatorWiring(ctx, dbPool, storeTracker, taskSvc, workflowSvc, repos.AgentSettings, cfg.Features.Coordinator, cfg.Features.CoordinatorPhase2, cfg.Features.CoordinatorPhase3, cfg.Features.CoordinatorPhase31, log)
	if err != nil {
		return nil, err
	}
	if coordinatorSvc != nil && pluginsSvc != nil {
		coordinatorSvc.SetPluginBindingSource(pluginsSvc)
	}
	wiring := &integrationWiring{
		pluginsSvc: pluginsSvc, pluginsCleanup: pluginsCleanup, agentConversationsSvc: agentConversationsSvc,
		canvasSvc: canvasSvc, canvasDistributionSvc: canvasDistributionSvc,
		gitCredentialBroker: gitCredentialBroker, shareHTTP: shareHTTP,
		automationComponents: automationComponents,
		coordinatorSvc:       coordinatorSvc,
	}
	cleanupTransferred = true
	return wiring, nil
}

// wireTaskWorkflowCrossReferences wires the task, workflow, and editor
// services at their shared authorization and lifecycle boundaries.
func wireTaskWorkflowCrossReferences(
	taskSvc *taskservice.Service,
	workflowSvc *workflowservice.Service,
	editorSvc *editorservice.Service,
	userSecretStore secrets.SecretStore,
	repos *Repositories,
	log *logger.Logger,
) {
	taskSvc.SetSecretStore(userSecretStore)
	if deleter, ok := userSecretStore.(taskservice.WorkspaceSecretDeleter); ok {
		taskSvc.SetWorkspaceSecretDeleter(deleter)
	}

	// Wire workflow step creator to task service for board creation
	taskSvc.SetWorkflowStepCreator(workflowSvc)
	// Standard Kanban workspace creation is coordinated by the task SQLite
	// repository so workspace, workflow, and steps share one transaction.
	taskSvc.SetWorkspaceBootstrapper(repos.Task)

	// Wire workflow step getter to task service for MoveTask
	taskSvc.SetWorkflowStepGetter(&workflowStepGetterAdapter{svc: workflowSvc})

	// Wire start step resolver to task service for CreateTask
	taskSvc.SetStartStepResolver(&startStepResolverAdapter{svc: workflowSvc})

	// Session history is owned by workflow service, but access is owned by the
	// task service. Keep the authorization check at the service boundary.
	workflowSvc.SetSessionAccessChecker(taskSvc.AuthorizeSessionAccess)
	editorSvc.SetSessionAccessChecker(func(ctx context.Context, sessionID string) error {
		session, err := repos.Task.GetTaskSession(ctx, sessionID)
		if err != nil || session == nil {
			return editorservice.ErrWorkspaceNotFound
		}
		// Editor launches run on the backend host, not through the session's
		// executor. Check task reach and session.exec without executor admission:
		// historical sessions can outlive their executor configuration.
		err = taskSvc.AuthorizeTaskScope(ctx, session.TaskID, authz.ScopeSessionExec)
		if taskservice.IsForbidden(err) {
			return editorservice.ErrSessionForbidden
		}
		if err != nil {
			return editorservice.ErrWorkspaceNotFound
		}
		return nil
	})
	// Same split for the rest of the workflow-step surface: the workflow
	// package owns steps, templates and export/import, but a workflow's owner
	// is its workspace's owner, which only the task service can resolve.
	workflowSvc.SetWorkflowAccessChecker(taskSvc.AuthorizeWorkflowAccess)
	workflowSvc.SetWorkflowAuthorizationRequiredChecker(taskSvc.WorkflowAuthorizationRequired)
	workflowSvc.SetWorkflowMutationReadOnlyChecker(taskSvc.WorkflowMutationReadOnly)
	workflowSvc.SetWorkspaceMutationReadOnlyChecker(taskSvc.WorkspaceWorkflowMutationReadOnly)
	workflowSvc.SetExecutorMutationChecker(taskSvc.AuthorizeWorkflowExecutorMutation)
	workflowSvc.SetWorkspaceAccessChecker(taskSvc.AuthorizeWorkspaceAccess)
	// A step's queue_run action names the task it starts work on, so the
	// step-write API accepts task IDs as well.
	workflowSvc.SetTaskAccessChecker(taskSvc.AuthorizeTaskAccess)

	// Wire the ADR 0015 audit-trail writer for manual step transitions.
	// workflowSvc.CreateStepTransition already matches
	// taskservice.StepHistoryRecorder structurally, so no adapter is needed.
	taskSvc.SetStepHistoryRecorder(workflowSvc)

	// Wire workflow provider to workflow service for export/import
	workflowSvc.SetWorkflowProvider(&workflowProviderAdapter{svc: taskSvc})
	// Wire workspace provider for the read-only guard (Improve Kandev workspace)
	workflowSvc.SetWorkspaceProvider(&workflowProviderAdapter{svc: taskSvc})

	// Wire agent profile resolver/matcher for workflow export/import
	workflowSvc.SetAgentProfileFuncs(
		buildAgentProfileResolver(repos),
		buildAgentProfileMatcher(repos, log),
	)
	workflowSvc.SetAgentProfileLookup(buildAgentProfileLookup(repos))
	workflowSvc.SetImportProfileCatalog(newWorkflowImportProfileCatalog(repos))
}

// thirdPartyProviders holds the code-host and issue-tracker integrations
// initThirdPartyProviders constructs, so provideServices can wire them
// without repeating each one's init-and-record boilerplate inline.
type thirdPartyProviders struct {
	github        *github.Service
	gitlab        *gitlab.Service
	gitlabCleanup func() error
	jira          *jira.Service
	linear        *linear.Service
	sentry        *sentry.Service
	workflowSync  *workflowsync.Service
	promptSync    *promptsync.Service
}

func initThirdPartyProviders(
	ctx context.Context,
	cfg *config.Config,
	dbPool *db.Pool,
	eventBus bus.EventBus,
	repos *Repositories,
	storeTracker *requiredstores.Tracker,
	taskSvc *taskservice.Service,
	promptSvc *promptservice.Service,
	workflowSvc *workflowservice.Service,
	log *logger.Logger,
) (*thirdPartyProviders, error) {
	githubSvc, _, githubErr := initGitHubServiceRequired(cfg, dbPool, eventBus, repos.Secrets, log)
	if recordErr := recordRequiredStore(ctx, storeTracker, "github", githubErr); recordErr != nil {
		return nil, fmt.Errorf("initialize github: %w", recordErr)
	}
	if githubSvc != nil {
		taskSvc.SetGitHubRepositoryOriginVerifier(gitHubRepositoryOriginVerifier{connections: githubSvc})
		taskSvc.SetTaskStatusSummaryPRReader(&githubTaskStatusSummaryPRReader{gh: githubSvc})
		githubSvc.SetComparisonTargetObserver(taskSvc)
		githubSvc.SetPromptResolver(promptSvc)
		taskSvc.SetContributionDestinationPreparer(&githubContributionDestinationPreparer{service: githubSvc, taskSvc: taskSvc})
		if brokerErr := githubSvc.ConfigureCredentialBroker(&githubBrokerScopeAuthorizer{repo: repos.Task, provider: githubSvc}); brokerErr != nil {
			log.Warn("GitHub credential broker initialization failed", zap.Error(brokerErr))
		}
	}
	gitlabSvc, gitlabCleanup, gitlabErr := initGitLabServiceRequiredWithSettings(repos.SystemSettings, dbPool, eventBus, repos.Secrets, log)
	if recordErr := recordRequiredStore(ctx, storeTracker, "gitlab", gitlabErr); recordErr != nil {
		return nil, fmt.Errorf("initialize gitlab: %w", recordErr)
	}
	if gitlabSvc != nil {
		taskSvc.SetGitLabRepositoryOriginVerifier(gitLabRepositoryOriginVerifier{connections: gitlabSvc})
		gitlabSvc.SetPromptResolver(promptSvc)
		gitlabSvc.SetComparisonTargetObserver(taskSvc)
	}
	jiraSvc, _, jiraErr := initJiraServiceRequired(dbPool, eventBus, repos.Secrets, log)
	if recordErr := recordRequiredStore(ctx, storeTracker, "jira", jiraErr); recordErr != nil {
		return nil, fmt.Errorf("initialize jira: %w", recordErr)
	}
	linearSvc, _, linearErr := initLinearServiceRequired(dbPool, eventBus, repos.Secrets, log)
	if recordErr := recordRequiredStore(ctx, storeTracker, "linear", linearErr); recordErr != nil {
		return nil, fmt.Errorf("initialize linear: %w", recordErr)
	}
	sentrySvc, _, sentryErr := initSentryServiceRequired(dbPool, eventBus, repos.Secrets, log)
	if recordErr := recordRequiredStore(ctx, storeTracker, "sentry", sentryErr); recordErr != nil {
		return nil, fmt.Errorf("initialize sentry: %w", recordErr)
	}
	// The generic git source client is shared by both sync features: one
	// fetch cache keyed by repo URL, and one credential lookup that reveals
	// the secret from the namespace of the feature owning the source. A nil
	// cfg or secret store skips the wiring: git-configured sources then fail
	// as not-configured at sync time instead of booting without the source.
	var gitClient *gitsync.Client
	if cfg != nil && repos.Secrets != nil {
		gitClient = newGitSyncClient(cfg, repos.Secrets, log)
	}
	workflowSyncSvc, _, workflowSyncErr := initWorkflowSyncServiceRequired(dbPool, gitClient, repos.Secrets, githubSvc, gitlabSvc, workflowSvc, taskSvc, log)
	if recordErr := recordRequiredStore(ctx, storeTracker, "workflow-sync", workflowSyncErr); recordErr != nil {
		return nil, fmt.Errorf("initialize workflow sync: %w", recordErr)
	}
	if workflowSyncSvc != nil && promptSvc != nil {
		workflowSyncSvc.SetPromptReferenceChecker(promptSvc)
	}
	promptSyncSvc, _, promptSyncErr := initPromptSyncServiceRequired(dbPool, gitClient, repos.Secrets, githubSvc, gitlabSvc, promptSvc, repos, taskSvc, log)
	if recordErr := recordRequiredStore(ctx, storeTracker, "prompt-sync", promptSyncErr); recordErr != nil {
		return nil, fmt.Errorf("initialize prompt sync: %w", recordErr)
	}
	return &thirdPartyProviders{
		github: githubSvc, gitlab: gitlabSvc, gitlabCleanup: gitlabCleanup,
		jira: jiraSvc, linear: linearSvc,
		sentry: sentrySvc, workflowSync: workflowSyncSvc, promptSync: promptSyncSvc,
	}, nil
}

// initPluginsWiring constructs the plugins service and the agent-conversation
// service that rides alongside it, and wires the two-way references between
// plugins and the task service.
func initPluginsWiring(
	ctx context.Context,
	cfg *config.Config,
	dbPool *db.Pool,
	eventBus bus.EventBus,
	repos *Repositories,
	storeTracker *requiredstores.Tracker,
	taskSvc *taskservice.Service,
	workflowSvc *workflowservice.Service,
	agentSettingsController *agentsettingscontroller.Controller,
	githubSvc *github.Service,
	agentRegistry *registry.Registry,
	version string,
	log *logger.Logger,
) (*plugins.Service, func() error, *taskservice.AgentConversationService, error) {
	pluginsSvc, pluginsCleanup, pluginStoreErrors := initPluginsServiceRequired(ctx, cfg, dbPool, eventBus, repos.Secrets, log)
	if recordErr := recordPluginStores(ctx, storeTracker, pluginStoreErrors); recordErr != nil {
		if pluginsCleanup != nil {
			_ = pluginsCleanup()
		}
		return nil, nil, nil, fmt.Errorf("initialize plugins: %w", recordErr)
	}
	var agentConversationsSvc *taskservice.AgentConversationService
	if pluginsSvc != nil {
		// The ldflags-injected build version, so Install can enforce a
		// package's manifest.min_kandev_version. This is the only production
		// caller; without it the check stays a no-op. An un-stamped local
		// build passes "dev", which the service treats as "don't enforce".
		pluginsSvc.SetKandevVersion(version)
		analyticsSvc := analyticsservice.New(repos.Analytics)
		taskSvc.SetExecutorProviderCatalog(pluginsSvc)
		pluginsSvc.SetDataSources(taskSvc, taskSvc, workflowSvc, agentSettingsController, analyticsSvc, taskSvc, taskSvc, pluginsTaskWriterAdapter{svc: taskSvc, allowsInsecureHTTPFor: pluginsSvc.AllowsInsecureHTTPForProvider})
		pluginsSvc.SetWorkspaceAdminWriter(pluginsWorkspaceAdminAdapter{tasks: taskSvc, workflows: workflowSvc, agents: agentSettingsController})
		if cfg.Features.UsageHistory {
			pluginsSvc.SetUsageSource(analyticsSvc)
		} else {
			pluginsSvc.SetLiveUsageSource(analyticsSvc)
		}
		// Wire the managed agent conversation service for the agent_conversation
		// Host capability. Wired here (not at boot time in main.go) because the
		// task service, shared repository, agent settings repository, and
		// plugin state store are all available at this point. Its runtime
		// dispatcher is wired later, once the orchestrator exists — see
		// SetAgentConversationsDispatcher in main.go.
		agentConversationsSvc = NewAgentConversationService(repos.Task, repos.AgentSettings, agentRegistry, pluginsSvc.StateStore(), eventBus)
		agentConversationsSvc.SetTaskDeleter(taskSvc)
		pluginsSvc.SetAgentConversations(agentConversationsSvc)
		pluginsSvc.SetManagedAgentConversations(agentConversationsSvc)
		// Separate from SetDataSources: githubSvc is optional (nil when github
		// is unconfigured), and a nil source leaves tasks with no PullRequests
		// rather than failing every task read.
		if githubSvc != nil {
			pluginsSvc.SetTaskPRSource(githubSvc)
		}
		taskSvc.SetPluginInsecureHTTPPolicy(pluginsSvc.AllowsInsecureHTTPForProvider)
	}
	return pluginsSvc, pluginsCleanup, agentConversationsSvc, nil
}

// initCanvasWiring constructs the canvas service and, when the canvases
// feature is enabled, the canvas distribution service that depends on it.
func initCanvasWiring(
	ctx context.Context,
	cfg *config.Config,
	dbPool *db.Pool,
	eventBus bus.EventBus,
	storeTracker *requiredstores.Tracker,
	taskSvc *taskservice.Service,
	pluginsSvc *plugins.Service,
	version string,
	log *logger.Logger,
) (*canvasservice.Service, *canvasservice.DistributionService, error) {
	canvasRepo, canvasErr := canvasservice.NewRepository(dbPool)
	if recordErr := recordRequiredStore(ctx, storeTracker, "canvas", canvasErr); recordErr != nil {
		return nil, nil, fmt.Errorf("initialize canvas: %w", recordErr)
	}
	canvasSvc, err := initCanvasServiceWithRepository(cfg.Features.Canvases, canvasRepo, eventBus, pluginsSvc, taskSvc, log)
	if err != nil {
		return nil, nil, fmt.Errorf("initialize canvas service: %w", err)
	}
	var canvasDistributionSvc *canvasservice.DistributionService
	if cfg.Features.Canvases {
		preparations, prepErr := canvasservice.NewPreparationStore(filepath.Join(cfg.ResolvedHomeDir(), "canvas-preparations"))
		if prepErr != nil {
			return nil, nil, fmt.Errorf("initialize canvas preparations: %w", prepErr)
		}
		canvasDistributionSvc = canvasservice.NewDistributionService(
			canvasSvc,
			pluginsSvc.Instances(),
			pluginsSvc.WebArtifacts(),
			taskSvc.AuthorizeWorkspaceAccess,
			preparations,
		)
		canvasDistributionSvc.SetKandevVersion(version)
		canvasDistributionSvc.SetInstallReceiptStore(canvasRepo)
		canvasDistributionSvc.SetArtifactQuota(pluginsSvc.Instances())
		if pluginsSvc != nil {
			canvasDistributionSvc.SetCatalogResolver(pluginsSvc.Marketplace())
		}
	}
	return canvasSvc, canvasDistributionSvc, nil
}

// initAutomationWiring constructs the automation service stack and wires its
// cross-service lookups back into the task and workflow services.
func initAutomationWiring(
	ctx context.Context,
	dbPool *db.Pool,
	eventBus bus.EventBus,
	githubSvc *github.Service,
	storeTracker *requiredstores.Tracker,
	taskSvc *taskservice.Service,
	workflowSvc *workflowservice.Service,
	repos *Repositories,
	log *logger.Logger,
) (*automation.Components, error) {
	automationComponents, automationErr := automation.Provide(dbPool.Writer(), dbPool.Reader(), eventBus, githubSvc, log)
	if recordErr := recordRequiredStore(ctx, storeTracker, "automation", automationErr); recordErr != nil {
		return nil, fmt.Errorf("initialize automation: %w", recordErr)
	}
	if automationComponents == nil {
		return nil, nil
	}
	automationComponents.Service.SetTaskDeleter(&automationTaskDeleterAdapter{svc: taskSvc})
	// Per-user workspace scoping for the automation HTTP/WS surface.
	automationComponents.Service.SetWorkspaceAuthorizer(taskSvc.AuthorizeWorkspaceAccess)
	taskSvc.SetAutomationCredentialRunAccessChecker(automationComponents.Service.ProtectedAutomationRunAccessForTask)
	taskSvc.SetAutomationCredentialRunUseChecker(automationComponents.Service.ProtectedAutomationRunUseAccessForTask)
	taskSvc.SetAutomationCredentialRunCreatorLookup(automationComponents.Service.ProtectedCreatorForRun)
	// A UI filter is not an authorization boundary: reject a workflow owned
	// by another workspace even when a request names it directly.
	automationWorkflowLocator := &automationWorkflowLocatorAdapter{svc: taskSvc, workflows: workflowSvc}
	automationComponents.Service.SetWorkflowLocator(automationWorkflowLocator)
	automationComponents.Service.SetWorkflowStepLocator(automationWorkflowLocator)
	automationComponents.Service.SetTaskOriginLookup(&automationTaskOriginLookupAdapter{svc: taskSvc, log: log})
	// Profile deletion disables the automations bound to a profile before
	// the row goes, but nothing ever checked that the binding pointed at a
	// real profile in the first place — so a create or rebind naming an id
	// that never existed produced the same orphan without any delete
	// involved.
	automationComponents.Service.SetAgentProfileLookup(&automationAgentProfileLookupAdapter{store: repos.AgentSettings})
	// YAML export descriptor resolution (AC-29): each Set* below is
	// satisfied directly by an existing repository's Tx-accepting method,
	// so the export's single read transaction can pass straight through
	// without an adapter shim.
	automationComponents.Service.SetExportAgentProfileLookup(repos.AgentSettings)
	automationComponents.Service.SetExportExecutorProfileLookup(repos.Task)
	automationComponents.Service.SetExportWorkflowLookup(repos.Task)
	automationComponents.Service.SetExportWorkflowStepLookup(repos.Workflow)
	automationComponents.Service.SetExportRepositoryLookup(repos.Task)
	automationComponents.Service.SetExportWorkspaceLookup(&automationExportWorkspaceLookupAdapter{svc: taskSvc})
	return automationComponents, nil
}

// initGitCredentialAndRemoteWiring builds the shared git-credential broker
// and task-share HTTP handlers, then wires code-host branch listing, PR
// resolution, and fresh-workspace defaults into the task service.
func initGitCredentialAndRemoteWiring(
	ctx context.Context,
	cfg *config.Config,
	dbPool *db.Pool,
	repos *Repositories,
	storeTracker *requiredstores.Tracker,
	taskSvc *taskservice.Service,
	githubSvc *github.Service,
	gitlabSvc *gitlab.Service,
	pluginsSvc *plugins.Service,
	version string,
	log *logger.Logger,
) (*gitcredentials.Broker, *share.HTTPHandlers, error) {
	gitCredentialBroker := newGitCredentialBroker(githubSvc, pluginsSvc, repos.Task, repos.gitCredentialReissueSigner)
	if pluginsSvc != nil {
		pluginsSvc.SetGitCredentialLeaseRevoker(gitCredentialBroker.RevokeProvider)
		pluginsSvc.SetGitCredentialLeaseSchemeRevoker(gitCredentialBroker.RevokeProviderScheme)
	}
	if githubSvc != nil {
		githubSvc.SetCredentialBroker(github.NewCredentialBrokerFromBroker(gitCredentialBroker))
	}
	shareHTTP, _, shareErr := initShareHandlersRequired(dbPool, repos.Task, taskSvc, githubSvc, log, version)
	if recordErr := recordRequiredStore(ctx, storeTracker, "task-share", shareErr); recordErr != nil {
		return nil, nil, fmt.Errorf("initialize task share: %w", recordErr)
	}
	_, officeConfigErr := officeconfigsync.NewStore(dbPool.Writer(), dbPool.Reader())
	if recordErr := recordRequiredStore(ctx, storeTracker, "office-config-sync", officeConfigErr); recordErr != nil {
		return nil, nil, fmt.Errorf("initialize office config sync: %w", recordErr)
	}

	// Plumb code-host branch listing into the task service so provider-backed
	// ("Remote") repos serve branches from their owning provider rather than relying
	// on a local clone that may not exist yet (or ever - some executors clone
	// inside their own container).
	if githubSvc != nil || gitlabSvc != nil || pluginsSvc != nil {
		taskSvc.SetRemoteBranchLister(codeHostBranchListerAdapter{github: githubSvc, gitlab: gitlabSvc, plugins: pluginsSvc})
	}
	if githubSvc != nil {
		taskSvc.SetPRTaskResolver(githubSvc)
		githubSvc.SetWorkspaceAuthorizer(taskSvc.AuthorizeWorkspaceAccess)
		taskSvc.SetWorkspaceDefaultsInitializer(githubSvc)
		startupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := githubSvc.InitializeFreshWorkspaceDefaults(startupCtx)
		cancel()
		if err != nil {
			log.Warn("GitHub fresh workspace defaults initialization failed", zap.Error(err))
		}
	}
	return gitCredentialBroker, shareHTTP, nil
}

func initCanvasService(enabled bool, dbPool *db.Pool, eventBus bus.EventBus, pluginsSvc *plugins.Service, taskSvc *taskservice.Service, log *logger.Logger) (*canvasservice.Service, error) {
	if !enabled || pluginsSvc == nil {
		if enabled && pluginsSvc == nil {
			return nil, errors.New("canvas: plugin service is required")
		}
		return nil, nil
	}
	canvasRepo, err := canvasservice.NewRepository(dbPool)
	if err != nil {
		return nil, fmt.Errorf("canvas repository: %w", err)
	}
	return initCanvasServiceWithRepository(enabled, canvasRepo, eventBus, pluginsSvc, taskSvc, log)
}

func initCanvasServiceWithRepository(
	enabled bool,
	canvasRepo *canvasservice.Repository,
	eventBus bus.EventBus,
	pluginsSvc *plugins.Service,
	taskSvc *taskservice.Service,
	log *logger.Logger,
) (*canvasservice.Service, error) {
	if !enabled || pluginsSvc == nil {
		if enabled && pluginsSvc == nil {
			return nil, errors.New("canvas: plugin service is required")
		}
		return nil, nil
	}
	if taskSvc == nil {
		return nil, errors.New("canvas: task service is required")
	}
	if canvasRepo == nil {
		return nil, errors.New("canvas: repository is required")
	}
	canvasSvc := canvasservice.NewService(canvasRepo, pluginsSvc.Instances())
	canvasSvc.SetInstanceStateCleanup(func(ctx context.Context, instanceID string) error {
		instanceState := pluginsSvc.InstanceState()
		if instanceState == nil {
			return nil
		}
		return instanceState.DeleteInstance(ctx, instanceID)
	})
	if err := canvasSvc.Reconcile(context.Background()); err != nil {
		return nil, fmt.Errorf("reconcile canvas lifecycle: %w", err)
	}
	canvasSvc.SetEventPublisher(func(ctx context.Context, event canvasservice.LifecycleEvent) {
		if eventBus == nil || event.Type == "" {
			return
		}
		if err := eventBus.Publish(ctx, event.Type, bus.NewEvent(event.Type, "canvas", event)); err != nil {
			log.Warn("failed to publish canvas lifecycle event", zap.String("event", event.Type), zap.Error(err))
		}
	})
	taskSvc.SetCanvasCleanup(canvasSvc)
	return canvasSvc, nil
}

func reserveBuiltinMentionIdentities(
	pluginService *plugins.Service, providers []mentions.MentionProvider,
) {
	if pluginService == nil {
		return
	}
	identities := make([]plugins.ReferenceIdentity, 0, len(providers))
	for _, provider := range providers {
		if provider == nil {
			continue
		}
		if _, dynamic := provider.(mentions.SourceRegistrar); dynamic {
			continue
		}
		descriptor := provider.Descriptor()
		identities = append(identities, plugins.ReferenceIdentity{
			Source: descriptor.Source, Provider: descriptor.Provider, Kind: descriptor.Kind,
		})
	}
	pluginService.SetReservedReferenceIdentities(identities)
}

type githubContributionDestinationResolver interface {
	DescribeTaskGitCredentialPolicy(context.Context, string) (github.TaskGitCredentialPolicy, error)
	ResolveContributionForkForWorkspace(
		context.Context, string, string, string, bool,
	) (github.ContributionForkResolution, error)
}

type githubContributionDestinationPreparer struct {
	service githubContributionDestinationResolver
	taskSvc *taskservice.Service
}

func (p *githubContributionDestinationPreparer) PrepareContributionDestination(
	ctx context.Context,
	req *taskservice.CreateTaskRequest,
	workflow *taskmodels.Workflow,
	repositories []*taskmodels.Repository,
) error {
	if p == nil || p.service == nil || req == nil || workflow == nil ||
		workflow.WorkflowTemplateID == nil || *workflow.WorkflowTemplateID != "improve-kandev" {
		return nil
	}
	policy, err := p.service.DescribeTaskGitCredentialPolicy(ctx, req.WorkspaceID)
	if err != nil {
		return fmt.Errorf("resolve Improve Kandev GitHub credential policy: %w", err)
	}
	if policy.Mode != github.TaskGitCredentialsModeManaged {
		return nil
	}
	for index := range req.Repositories {
		if err := p.prepareRepository(ctx, req, repositories, index); err != nil {
			return err
		}
	}
	return nil
}

func (p *githubContributionDestinationPreparer) prepareRepository(
	ctx context.Context,
	req *taskservice.CreateTaskRequest,
	repositories []*taskmodels.Repository,
	index int,
) error {
	input := &req.Repositories[index]
	if input.RemoteContribution != nil || input.ContributionDestination != nil ||
		!isCanonicalKandevRepositoryInput(input, repositoryAt(repositories, index)) {
		return nil
	}
	resolution, err := p.service.ResolveContributionForkForWorkspace(
		ctx, req.WorkspaceID, canonicalKandevOwner, canonicalKandevName, true,
	)
	if err != nil {
		return fmt.Errorf("prepare Improve Kandev contribution destination: %w", err)
	}
	if resolution.Repository == nil || resolution.Repository.ID <= 0 {
		return fmt.Errorf("prepare Improve Kandev contribution destination: verified repository provider ID is missing")
	}
	destination := resolution.Destination
	if resolution.Status == github.ContributionForkStatusReady && destination == nil {
		return fmt.Errorf("prepare Improve Kandev contribution destination: ready fork identity is missing")
	}
	providerRepoID := strconv.FormatInt(resolution.Repository.ID, 10)
	if destination != nil {
		if resolution.Status != github.ContributionForkStatusReady ||
			!isCanonicalKandevContributionDestination(destination) ||
			!strings.EqualFold(destination.TargetRepository.ProviderID, providerRepoID) {
			return fmt.Errorf("prepare Improve Kandev contribution destination: verified repository identity is inconsistent")
		}
		providerRepoID = strings.TrimSpace(destination.SourceRepository.ProviderID)
	}
	if err := p.reconcileProviderRepoID(ctx, repositoryAt(repositories, index), providerRepoID); err != nil {
		return err
	}
	input.ProviderRepoID = providerRepoID
	input.ContributionDestination = destination
	return nil
}

func (p *githubContributionDestinationPreparer) reconcileProviderRepoID(
	ctx context.Context,
	repository *taskmodels.Repository,
	providerRepoID string,
) error {
	if repository == nil {
		return nil
	}
	if repository.ProviderRepoID != "" && !strings.EqualFold(repository.ProviderRepoID, providerRepoID) {
		return fmt.Errorf("prepare Improve Kandev contribution destination: canonical provider ID changed")
	}
	if repository.ProviderRepoID == "" && p.taskSvc != nil {
		if _, err := p.taskSvc.UpdateRepository(ctx, repository.ID, &taskservice.UpdateRepositoryRequest{ProviderRepoID: &providerRepoID}); err != nil {
			return fmt.Errorf("backfill Improve Kandev canonical provider ID: %w", err)
		}
		repository.ProviderRepoID = providerRepoID
	}
	return nil
}

func repositoryAt(repositories []*taskmodels.Repository, index int) *taskmodels.Repository {
	if index < 0 || index >= len(repositories) {
		return nil
	}
	return repositories[index]
}

func isCanonicalKandevRepositoryInput(
	input *taskservice.TaskRepositoryInput,
	repository *taskmodels.Repository,
) bool {
	if repository != nil {
		return repository.Provider == gitCredentialGitHubProviderID &&
			isPublicGitHubProviderHost(repository.ProviderHost) &&
			repository.ProviderOwner == canonicalKandevOwner && repository.ProviderName == canonicalKandevName
	}
	return input != nil && input.Provider == gitCredentialGitHubProviderID &&
		isPublicGitHubProviderHost(input.ProviderHost) &&
		input.ProviderOwner == canonicalKandevOwner && input.ProviderName == canonicalKandevName
}

func isCanonicalKandevContributionDestination(destination *taskmodels.ContributionDestination) bool {
	if destination == nil || destination.Validate() != nil ||
		!strings.EqualFold(destination.SourceRepository.Path, canonicalKandevOwner+"/"+canonicalKandevName) {
		return false
	}
	sourceHost, err := githubhost.Parse(destination.SourceRepository.Host)
	if err != nil || !sourceHost.IsPublic() {
		return false
	}
	targetHost, err := githubhost.Parse(destination.TargetRepository.Host)
	return err == nil && targetHost.IsPublic() && sourceHost == targetHost
}

func isPublicGitHubProviderHost(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User != nil || parsed.Hostname() == "" {
		return false
	}
	return strings.EqualFold(parsed.Hostname(), "github.com") && parsed.Port() == "" &&
		(parsed.Path == "" || parsed.Path == "/") && parsed.RawQuery == "" && parsed.Fragment == ""
}

type githubBrokerScopeAuthorizer struct {
	repo interface {
		GetTask(context.Context, string) (*taskmodels.Task, error)
		GetTaskSession(context.Context, string) (*taskmodels.TaskSession, error)
		GetRepository(context.Context, string) (*taskmodels.Repository, error)
		ListTaskRepositories(context.Context, string) ([]*taskmodels.TaskRepository, error)
	}
	provider interface {
		VerifyContributionDestinationForWorkspace(
			context.Context, string, string, string, string, string, string, string,
		) error
	}
	// pluginInsecureHTTPPolicy is the live plugin-service authority used to
	// resolve a plugin repository's exact scheme. nil means HTTPS-only.
	pluginInsecureHTTPPolicy func(string) bool
}

func (a *githubBrokerScopeAuthorizer) allowsInsecureHTTPForProvider(providerID string) bool {
	return a != nil && a.pluginInsecureHTTPPolicy != nil && a.pluginInsecureHTTPPolicy(providerID)
}

func (a *githubBrokerScopeAuthorizer) AuthorizeGitHubRepository(
	ctx context.Context,
	workspaceID, taskID, sessionID, repositoryID, owner, repoName string,
) error {
	return a.authorizeGitHubRepository(ctx, workspaceID, taskID, sessionID, repositoryID, owner, repoName, "", "", false)
}

func (a *githubBrokerScopeAuthorizer) AuthorizeGitHubRepositoryWithIdentity(
	ctx context.Context,
	workspaceID, taskID, sessionID, repositoryID, owner, repoName, providerID, parentProviderID string,
) error {
	return a.authorizeGitHubRepository(
		ctx, workspaceID, taskID, sessionID, repositoryID, owner, repoName, providerID, parentProviderID, true,
	)
}

func (a *githubBrokerScopeAuthorizer) authorizeGitHubRepository(
	ctx context.Context,
	workspaceID, taskID, sessionID, repositoryID, owner, repoName, providerID, parentProviderID string,
	strictIdentity bool,
) error {
	if a == nil || a.repo == nil {
		return fmt.Errorf("task repository is unavailable")
	}
	if err := a.authorizeTaskSession(ctx, workspaceID, taskID, sessionID); err != nil {
		return err
	}
	link, err := a.authorizeTaskRepository(ctx, taskID, repositoryID)
	if err != nil {
		return err
	}
	repository, err := a.repo.GetRepository(ctx, repositoryID)
	if err != nil {
		return err
	}
	if repository == nil || repository.WorkspaceID != workspaceID ||
		!strings.EqualFold(repository.Provider, "github") || !isValidGitHubProviderHost(repository.ProviderHost) {
		return fmt.Errorf("repository identity does not match lease scope")
	}
	if strings.EqualFold(repository.ProviderOwner, owner) && strings.EqualFold(repository.ProviderName, repoName) {
		return authorizeCanonicalGitHubRepository(repository, providerID, parentProviderID)
	}
	if link == nil {
		return fmt.Errorf("repository identity does not match lease scope")
	}
	binding, found, err := taskmodels.LoadRemoteContribution(link.Metadata)
	if err != nil {
		return fmt.Errorf("validate remote contribution scope: %w", err)
	}
	if handled, destinationErr := a.authorizeContributionDestination(
		ctx, workspaceID, repository, link, owner, repoName, providerID, parentProviderID, strictIdentity,
	); handled {
		return destinationErr
	}
	host, _ := githubhost.Parse(repository.ProviderHost)
	if found && (!strings.EqualFold(binding.SourceRepository.Host, host.String())) {
		return fmt.Errorf("contribution host does not match repository")
	}
	return authorizeRemoteContribution(binding, found, owner, repoName, providerID, strictIdentity)
}

func authorizeCanonicalGitHubRepository(
	repository *taskmodels.Repository,
	providerID, parentProviderID string,
) error {
	if providerID != "" && !strings.EqualFold(repository.ProviderRepoID, providerID) {
		return fmt.Errorf("repository provider identity does not match lease scope")
	}
	if parentProviderID != "" {
		return fmt.Errorf("repository parent identity does not match lease scope")
	}
	return nil
}

func (a *githubBrokerScopeAuthorizer) authorizeContributionDestination(
	ctx context.Context,
	workspaceID string,
	repository *taskmodels.Repository,
	link *taskmodels.TaskRepository,
	owner, repoName, providerID, parentProviderID string,
	strictIdentity bool,
) (bool, error) {
	destination, found, err := taskmodels.LoadContributionDestination(link.Metadata)
	if err != nil {
		return true, fmt.Errorf("validate contribution destination scope: %w", err)
	}
	if !found || destination.Provider != taskmodels.ContributionDestinationProviderGitHub {
		return false, nil
	}
	if !contributionDestinationScopeMatches(
		destination, repository, owner, repoName, providerID, parentProviderID, strictIdentity,
	) {
		return false, nil
	}
	if !strictIdentity {
		return true, nil
	}
	return true, a.verifyContributionDestination(
		ctx, workspaceID, destination, owner, repoName,
	)
}

func contributionDestinationScopeMatches(
	destination taskmodels.ContributionDestination,
	repository *taskmodels.Repository,
	owner, repoName, providerID, parentProviderID string,
	strictIdentity bool,
) bool {
	host, err := githubhost.Parse(repository.ProviderHost)
	if err != nil || !strings.EqualFold(destination.SourceRepository.Host, host.String()) || !strings.EqualFold(destination.TargetRepository.Host, host.String()) {
		return false
	}
	parts := strings.Split(destination.TargetRepository.Path, "/")
	canonical := strings.TrimSpace(repository.ProviderOwner) + "/" + strings.TrimSpace(repository.ProviderName)
	if len(parts) != 2 || !strings.EqualFold(parts[0], owner) || !strings.EqualFold(parts[1], repoName) ||
		!strings.EqualFold(destination.SourceRepository.Path, canonical) {
		return false
	}
	if repository.ProviderRepoID != "" &&
		!strings.EqualFold(destination.SourceRepository.ProviderID, repository.ProviderRepoID) {
		return false
	}
	if !strictIdentity {
		return true
	}
	return providerID != "" && parentProviderID != "" &&
		strings.EqualFold(destination.TargetRepository.ProviderID, providerID) &&
		strings.EqualFold(destination.SourceRepository.ProviderID, parentProviderID) &&
		strings.TrimSpace(repository.ProviderRepoID) != "" &&
		strings.EqualFold(destination.SourceRepository.ProviderID, repository.ProviderRepoID)
}

func (a *githubBrokerScopeAuthorizer) verifyContributionDestination(
	ctx context.Context,
	workspaceID string,
	destination taskmodels.ContributionDestination,
	owner, repoName string,
) error {
	if a.provider == nil {
		return fmt.Errorf("contribution destination provider verifier is unavailable")
	}
	sourceParts := strings.Split(destination.SourceRepository.Path, "/")
	if len(sourceParts) != 2 {
		return fmt.Errorf("contribution destination provider identity does not match lease scope")
	}
	if err := a.provider.VerifyContributionDestinationForWorkspace(
		ctx, workspaceID, sourceParts[0], sourceParts[1], destination.SourceRepository.ProviderID,
		owner, repoName, destination.TargetRepository.ProviderID,
	); err != nil {
		return fmt.Errorf("contribution destination provider identity does not match lease scope")
	}
	return nil
}

func authorizeRemoteContribution(
	binding taskmodels.RemoteContribution,
	found bool,
	owner, repoName, providerID string,
	strictIdentity bool,
) error {
	if !found || binding.Provider != taskmodels.RemoteContributionProviderGitHub ||
		!binding.CollaborationAllowed {
		return fmt.Errorf("repository identity does not match lease scope")
	}
	parts := strings.Split(binding.SourceRepository.Path, "/")
	if len(parts) != 2 || !strings.EqualFold(parts[0], owner) || !strings.EqualFold(parts[1], repoName) {
		return fmt.Errorf("repository identity does not match lease scope")
	}
	if strictIdentity && binding.SourceRepository.ProviderID != "" &&
		!strings.EqualFold(binding.SourceRepository.ProviderID, providerID) {
		return fmt.Errorf("repository provider identity does not match lease scope")
	}
	return nil
}

func (a *githubBrokerScopeAuthorizer) authorizeTaskSession(
	ctx context.Context,
	workspaceID, taskID, sessionID string,
) error {
	task, err := a.repo.GetTask(ctx, taskID)
	if err != nil {
		return err
	}
	if task == nil || task.WorkspaceID != workspaceID {
		return fmt.Errorf("task does not belong to workspace")
	}
	if task.ArchivedAt != nil {
		return fmt.Errorf("task is archived")
	}
	session, err := a.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return err
	}
	if session == nil || session.TaskID != taskID {
		return fmt.Errorf("session does not belong to task")
	}
	switch session.State {
	case taskmodels.TaskSessionStateCompleted,
		taskmodels.TaskSessionStateFailed,
		taskmodels.TaskSessionStateCancelled:
		return fmt.Errorf("session is terminal")
	}
	return nil
}

func (a *githubBrokerScopeAuthorizer) authorizeTaskRepository(
	ctx context.Context,
	taskID, repositoryID string,
) (*taskmodels.TaskRepository, error) {
	links, err := a.repo.ListTaskRepositories(ctx, taskID)
	if err != nil {
		return nil, err
	}
	for _, link := range links {
		if link != nil && link.RepositoryID == repositoryID {
			return link, nil
		}
	}
	return nil, fmt.Errorf("repository is not linked to task")
}

// loadCustomTUIAgents loads user-defined TUI agents from the database into the registry.
// Non-fatal: logs warnings but continues if any individual agent fails.
func loadCustomTUIAgents(ctx context.Context, repos *Repositories, agentRegistry *registry.Registry, log *logger.Logger) {
	tuiAgents, err := repos.AgentSettings.ListTUIAgents(ctx)
	if err != nil {
		log.Warn("failed to load custom TUI agents from database", zap.Error(err))
		return
	}
	for _, agent := range tuiAgents {
		if agent.TUIConfig == nil {
			continue
		}
		spec := agentsettingscontroller.CustomAgentSpecFromStored(agent.Name, agent.TUIConfig)
		if regErr := agentRegistry.RegisterCustomTUIAgent(spec); regErr != nil {
			log.Warn("failed to register custom TUI agent",
				zap.String("name", agent.Name), zap.Error(regErr))
		}
	}
}

// workflowStepGetterAdapter adapts workflow service to task service's WorkflowStepGetter interface.
// Since task service now uses wfmodels.WorkflowStep directly, the adapter simply delegates to the service.
type workflowStepGetterAdapter struct {
	svc *workflowservice.Service
}

// GetStep implements taskservice.WorkflowStepGetter.
func (a *workflowStepGetterAdapter) GetStep(ctx context.Context, stepID string) (*wfmodels.WorkflowStep, error) {
	return a.svc.GetStep(ctx, stepID)
}

// GetNextStepByPosition implements taskservice.WorkflowStepGetter.
func (a *workflowStepGetterAdapter) GetNextStepByPosition(ctx context.Context, boardID string, currentPosition int) (*wfmodels.WorkflowStep, error) {
	return a.svc.GetNextStepByPosition(ctx, boardID, currentPosition)
}

// ListStepsByWorkflow lets task admission find WIP-limited steps that pull
// newly-created work from a feeder step.
func (a *workflowStepGetterAdapter) ListStepsByWorkflow(ctx context.Context, workflowID string) ([]*wfmodels.WorkflowStep, error) {
	return a.svc.ListStepsByWorkflow(ctx, workflowID)
}

// startStepResolverAdapter adapts workflow service to task service's StartStepResolver interface.
type startStepResolverAdapter struct {
	svc *workflowservice.Service
}

// ResolveStartStep implements taskservice.StartStepResolver.
func (a *startStepResolverAdapter) ResolveStartStep(ctx context.Context, workflowID string) (string, error) {
	step, err := a.svc.ResolveStartStep(ctx, workflowID)
	if err != nil {
		return "", err
	}
	return step.ID, nil
}

// ResolveFirstStep implements taskservice.StartStepResolver.
func (a *startStepResolverAdapter) ResolveFirstStep(ctx context.Context, workflowID string) (string, error) {
	step, err := a.svc.ResolveFirstStep(ctx, workflowID)
	if err != nil {
		return "", err
	}
	return step.ID, nil
}

// ResolveAutoStartStep implements taskservice.StartStepResolver.
func (a *startStepResolverAdapter) ResolveAutoStartStep(ctx context.Context, workflowID string) (string, error) {
	step, err := a.svc.ResolveAutoStartStep(ctx, workflowID)
	if err != nil {
		return "", err
	}
	return step.ID, nil
}

// githubSecretAdapter adapts secrets.SecretStore to github.SecretProvider and github.SecretManager.
type githubSecretAdapter struct {
	store secrets.SecretStore
}

func (a *githubSecretAdapter) List(ctx context.Context) ([]*github.SecretListItem, error) {
	items, err := a.store.List(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]*github.SecretListItem, len(items))
	for i, item := range items {
		result[i] = &github.SecretListItem{
			ID:        item.ID,
			Name:      item.Name,
			HasValue:  item.HasValue,
			UpdatedAt: item.UpdatedAt,
		}
	}
	return result, nil
}

func (a *githubSecretAdapter) Reveal(ctx context.Context, id string) (string, error) {
	return a.store.Reveal(ctx, id)
}

// Create creates a new secret with the given name and value.
func (a *githubSecretAdapter) Create(ctx context.Context, name, value string) (string, error) {
	secret := &secrets.SecretWithValue{
		Secret: secrets.Secret{Name: name},
		Value:  value,
	}
	if err := a.store.Create(ctx, secret); err != nil {
		return "", err
	}
	return secret.ID, nil
}

// Update updates an existing secret's value.
func (a *githubSecretAdapter) Update(ctx context.Context, id, value string) error {
	return a.store.Update(ctx, id, &secrets.UpdateSecretRequest{Value: &value})
}

// Delete removes a secret by ID.
func (a *githubSecretAdapter) Delete(ctx context.Context, id string) error {
	return a.store.Delete(ctx, id)
}

// initGitHubService wires up the GitHub integration. Failures are non-fatal:
// the rest of the backend still boots without GitHub configured.
func initGitHubService(
	cfg *config.Config,
	dbPool *db.Pool,
	eventBus bus.EventBus,
	secretsStore secrets.SecretStore,
	log *logger.Logger,
) *github.Service {
	svc, _, err := initGitHubServiceRequired(cfg, dbPool, eventBus, secretsStore, log)
	if err != nil {
		log.Warn("GitHub service initialization failed (non-fatal)", zap.Error(err))
	}
	return svc
}

func initGitHubServiceRequired(
	cfg *config.Config,
	dbPool *db.Pool,
	eventBus bus.EventBus,
	secretsStore secrets.SecretStore,
	log *logger.Logger,
) (*github.Service, func() error, error) {
	adapter := &githubSecretAdapter{store: secretsStore}
	svc, cleanup, err := github.Provide(dbPool.Writer(), dbPool.Reader(), adapter, eventBus, log)
	if err != nil {
		return nil, nil, fmt.Errorf("github store: %w", err)
	}
	if svc != nil {
		// GitHub takes both a SecretProvider (read-only) and a SecretManager
		// (mutating) — same adapter satisfies both interfaces, but the
		// service needs the mutating one wired explicitly.
		svc.SetSecretManager(adapter)
		svc.SetConnectionSecretStore(secretadapter.New(secretsStore))
		if authErr := svc.InitializeAppRegistrationLifecycle(); authErr != nil {
			log.Warn("GitHub App registration lifecycle failed to initialize", zap.Error(authErr))
		}
		if authErr := svc.InitializeAppRegistrationRuntimes(context.Background()); authErr != nil {
			log.Warn("one or more GitHub App registrations failed to initialize", zap.Error(authErr))
		}
	}
	return svc, cleanup, nil
}

// gitlabSecretAdapter adapts secrets.SecretStore to the GitLab integration's
// SecretProvider and SecretManager interfaces. Mirrors githubSecretAdapter
// — kept separate so the two packages can evolve independently.
type gitlabSecretAdapter struct {
	store secrets.SecretStore
}

func (a *gitlabSecretAdapter) List(ctx context.Context) ([]*gitlab.SecretListItem, error) {
	items, err := a.store.List(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]*gitlab.SecretListItem, len(items))
	for i, item := range items {
		result[i] = &gitlab.SecretListItem{
			ID:       item.ID,
			Name:     item.Name,
			HasValue: item.HasValue,
		}
	}
	return result, nil
}

func (a *gitlabSecretAdapter) Reveal(ctx context.Context, id string) (string, error) {
	return a.store.Reveal(ctx, id)
}

func (a *gitlabSecretAdapter) Create(ctx context.Context, name, value string) (string, error) {
	secret := &secrets.SecretWithValue{
		Secret: secrets.Secret{Name: name},
		Value:  value,
	}
	if err := a.store.Create(ctx, secret); err != nil {
		return "", err
	}
	return secret.ID, nil
}

func (a *gitlabSecretAdapter) Update(ctx context.Context, id, value string) error {
	return a.store.Update(ctx, id, &secrets.UpdateSecretRequest{Value: &value})
}

func (a *gitlabSecretAdapter) Delete(ctx context.Context, id string) error {
	return a.store.Delete(ctx, id)
}

const gitlabHostSettingKey = "gitlab_host"

type gitlabHostStore struct {
	settings *systemsettings.Store
}

func newGitLabHostStore(settingsStore *systemsettings.Store) (gitlab.HostStore, error) {
	if settingsStore == nil {
		return nil, errors.New("system settings store is required")
	}
	return &gitlabHostStore{settings: settingsStore}, nil
}

func (s *gitlabHostStore) GetHost(ctx context.Context) (string, error) {
	raw, found, err := s.settings.Get(ctx, gitlabHostSettingKey)
	if err != nil || !found {
		return "", err
	}
	return string(raw), nil
}

func (s *gitlabHostStore) SetHost(ctx context.Context, host string) error {
	return s.settings.Save(ctx, gitlabHostSettingKey, []byte(host))
}

// initGitLabService keeps the package-level test seam that owns its settings
// store. Production startup uses initGitLabServiceWithSettings so the
// required store is initialized exactly once during repository bootstrap.
func initGitLabService(
	dbPool *db.Pool,
	eventBus bus.EventBus,
	secretsStore secrets.SecretStore,
	log *logger.Logger,
) (*gitlab.Service, func() error) {
	settingsStore, err := systemsettings.NewStore(dbPool)
	if err != nil {
		log.Warn("GitLab host store unavailable (non-fatal)", zap.Error(err))
		return nil, nil
	}
	return initGitLabServiceWithSettings(settingsStore, dbPool, eventBus, secretsStore, log)
}

// initGitLabServiceWithSettings is the compatibility seam used by tests and
// callers that already have a settings store. Required production startup
// uses initGitLabServiceRequiredWithSettings so local schema errors reach the
// bootstrap tracker.
func initGitLabServiceWithSettings(
	settingsStore *systemsettings.Store,
	dbPool *db.Pool,
	eventBus bus.EventBus,
	secretsStore secrets.SecretStore,
	log *logger.Logger,
) (*gitlab.Service, func() error) {
	svc, cleanup, err := initGitLabServiceRequiredWithSettings(settingsStore, dbPool, eventBus, secretsStore, log)
	if err != nil {
		log.Warn("GitLab service initialization failed (non-fatal)", zap.Error(err))
		return nil, nil
	}
	return svc, cleanup
}

func initGitLabServiceRequiredWithSettings(
	settingsStore *systemsettings.Store,
	dbPool *db.Pool,
	eventBus bus.EventBus,
	secretsStore secrets.SecretStore,
	log *logger.Logger,
) (*gitlab.Service, func() error, error) {
	if settingsStore == nil {
		return nil, nil, errors.New("GitLab host store requires system settings")
	}
	adapter := &gitlabSecretAdapter{store: secretsStore}
	hostStore, err := newGitLabHostStore(settingsStore)
	if err != nil {
		return nil, nil, fmt.Errorf("gitlab host store: %w", err)
	}
	store, err := gitlab.NewStore(dbPool.Writer(), dbPool.Reader())
	if err != nil {
		return nil, nil, fmt.Errorf("gitlab store: %w", err)
	}
	svc, cleanup, err := gitlab.Provide(context.Background(), adapter, hostStore, log)
	if err != nil {
		return nil, nil, fmt.Errorf("gitlab service: %w", err)
	}
	if svc != nil {
		svc.SetSecretManager(adapter)
		svc.SetWorkspaceSecretStore(secretadapter.New(secretsStore))
		svc.SetEventBus(eventBus)
		svc.SetStore(store)
		if migrationErr := gitlab.MigrateLegacyConnection(
			context.Background(), store, secretadapter.New(secretsStore), adapter, adapter, hostStore, log,
		); migrationErr != nil {
			log.Warn("GitLab legacy connection migration failed (non-fatal)", zap.Error(migrationErr))
		}
	}
	return svc, cleanup, nil
}

// initJiraService wires up the Jira integration. Failures are non-fatal.
func initJiraService(dbPool *db.Pool, eventBus bus.EventBus, secretsStore secrets.SecretStore, log *logger.Logger) *jira.Service {
	svc, _, err := initJiraServiceRequired(dbPool, eventBus, secretsStore, log)
	if err != nil {
		log.Warn("JIRA service initialization failed (non-fatal)", zap.Error(err))
	}
	return svc
}

func initJiraServiceRequired(dbPool *db.Pool, eventBus bus.EventBus, secretsStore secrets.SecretStore, log *logger.Logger) (*jira.Service, func() error, error) {
	svc, cleanup, err := jira.Provide(dbPool.Writer(), dbPool.Reader(), secretadapter.New(secretsStore), eventBus, log)
	if err != nil {
		return nil, nil, fmt.Errorf("jira store: %w", err)
	}
	return svc, cleanup, nil
}

// initWorkflowSyncService wires the workflow-sync service. Either integration
// may be nil; a workspace configured for the unavailable one gets an
// actionable failure at sync time rather than the service failing to boot.
// Failures are non-fatal; the service is nil only if the store itself fails.
// This wrapper carries no git client or secret store, so the generic git
// source stays unwired here; production wiring goes through
// initThirdPartyProviders.
func initWorkflowSyncService(
	dbPool *db.Pool, githubSvc *github.Service, gitlabSvc *gitlab.Service,
	workflowSvc *workflowservice.Service, taskSvc *taskservice.Service, log *logger.Logger,
) *workflowsync.Service {
	if githubSvc == nil && gitlabSvc == nil {
		log.Warn("workflow sync disabled: no GitHub or GitLab service available")
	}
	svc, _, err := initWorkflowSyncServiceRequired(dbPool, nil, nil, githubSvc, gitlabSvc, workflowSvc, taskSvc, log)
	if err != nil {
		log.Warn("workflow sync service initialization failed (non-fatal)", zap.Error(err))
		return nil
	}
	return svc
}

// initWorkflowSyncServiceRequired wires the workflow-sync service around a
// shared generic-git client. A nil gitClient skips the generic git wiring:
// git-configured workspaces then fail as not-configured at sync time instead
// of booting without the source.
func initWorkflowSyncServiceRequired(
	dbPool *db.Pool, gitClient *gitsync.Client, secretsStore secrets.SecretStore,
	githubSvc *github.Service, gitlabSvc *gitlab.Service,
	workflowSvc *workflowservice.Service, taskSvc *taskservice.Service, log *logger.Logger,
) (*workflowsync.Service, func() error, error) {
	workflowSvc.SetSyncWorkflowOps(taskSvc)
	var githubClients workflowsync.GitHubClientProvider
	if githubSvc != nil {
		githubClients = githubSvc
	}
	var gitlabClients workflowsync.GitLabClientProvider
	if gitlabSvc != nil {
		gitlabClients = gitlabSvc
	}
	var gitProvider workflowsync.GitSourceProvider
	if gitClient != nil {
		gitProvider = gitClient
	}
	svc, cleanup, err := workflowsync.Provide(
		dbPool.Writer(), dbPool.Reader(), githubClients, gitlabClients, gitProvider, workflowSvc, log)
	if err != nil {
		return nil, nil, fmt.Errorf("workflow-sync store: %w", err)
	}
	if gitClient != nil {
		svc.SetGitCredentialStore(secretadapter.New(secretsStore))
		svc.SetGitCacheRemover(gitClient)
	}
	svc.SetWorkspaceAuthorizer(taskSvc.AuthorizeWorkspaceAccess)
	if workflowSvc != nil {
		svc.SetBlockerResolver(workflowSvc)
	}
	return svc, cleanup, nil
}

// gitSyncCredentialValue is the JSON shape of the stored git credential
// secret, matching workflowsync's write-only git_username/git_token pair.
// gitsync.Credential carries no JSON tags, so the value marshals through
// this local tagged struct.
type gitSyncCredentialValue struct {
	Username string `json:"username"`
	Token    string `json:"token"`
}

// newGitSyncClient builds the generic git source client shared by every
// workspace: fetch caches live under the data directory keyed by repo URL,
// and the credential lookup reveals the workspace's encrypted git credential
// per fetch. A missing or unreadable secret, or malformed JSON, reads as "no
// credential" (the fetch then runs unauthenticated; SSH still uses the host
// identities). Returns nil when the cache root cannot be created, which
// degrades generic git sync to a not-configured failure.
func newGitSyncClient(cfg *config.Config, secretsStore secrets.SecretStore, log *logger.Logger) *gitsync.Client {
	cacheRoot := filepath.Join(cfg.ResolvedDataDir(), "git-sync")
	if err := os.MkdirAll(cacheRoot, 0o700); err != nil {
		log.Warn("git sync cache root unavailable; generic git sync disabled", zap.Error(err))
		return nil
	}
	client := gitsync.NewClient(cacheRoot)
	client.SetCredentialLookup(func(ctx context.Context, src reposync.Source) (gitsync.Credential, bool) {
		value, err := secretsStore.Reveal(ctx, gitCredentialSecretID(src))
		if err != nil || value == "" {
			return gitsync.Credential{}, false
		}
		var cred gitSyncCredentialValue
		if err := json.Unmarshal([]byte(value), &cred); err != nil {
			return gitsync.Credential{}, false
		}
		return gitsync.Credential{Username: cred.Username, Token: cred.Token}, true
	})
	return client
}

// gitCredentialSecretID picks the secret namespace of the sync feature that
// owns the source's git credential. The shared gitsync client serves both
// features, so the lookup must reveal the secret from the requesting
// feature's namespace; an unset namespace keeps the workflow-sync default.
func gitCredentialSecretID(src reposync.Source) string {
	switch src.CredentialIntegration {
	case reposync.CredentialIntegrationPromptSync:
		return promptsync.GitCredentialSecretID(src.WorkspaceID)
	default:
		return workflowsync.GitCredentialSecretID(src.WorkspaceID)
	}
}

// initLinearService wires up the Linear integration. Failures are non-fatal.
func initLinearService(dbPool *db.Pool, eventBus bus.EventBus, secretsStore secrets.SecretStore, log *logger.Logger) *linear.Service {
	svc, _, err := initLinearServiceRequired(dbPool, eventBus, secretsStore, log)
	if err != nil {
		log.Warn("Linear service initialization failed (non-fatal)", zap.Error(err))
	}
	return svc
}

func initLinearServiceRequired(dbPool *db.Pool, eventBus bus.EventBus, secretsStore secrets.SecretStore, log *logger.Logger) (*linear.Service, func() error, error) {
	svc, cleanup, err := linear.Provide(dbPool.Writer(), dbPool.Reader(), secretadapter.New(secretsStore), eventBus, log)
	if err != nil {
		return nil, nil, fmt.Errorf("linear store: %w", err)
	}
	return svc, cleanup, nil
}

// initSentryService wires up the Sentry integration. Failures are non-fatal.
func initSentryService(dbPool *db.Pool, eventBus bus.EventBus, secretsStore secrets.SecretStore, log *logger.Logger) *sentry.Service {
	svc, _, err := initSentryServiceRequired(dbPool, eventBus, secretsStore, log)
	if err != nil {
		log.Warn("Sentry service initialization failed (non-fatal)", zap.Error(err))
	}
	return svc
}

func initSentryServiceRequired(dbPool *db.Pool, eventBus bus.EventBus, secretsStore secrets.SecretStore, log *logger.Logger) (*sentry.Service, func() error, error) {
	svc, cleanup, err := sentry.Provide(dbPool.Writer(), dbPool.Reader(), secretadapter.New(secretsStore), eventBus, log)
	if err != nil {
		return nil, nil, fmt.Errorf("sentry store: %w", err)
	}
	return svc, cleanup, nil
}

// initShareHandlers wires up the public-share-links HTTP surface. Failures
// are non-fatal: the rest of the backend boots without the share endpoints.
// GitHub access resolves from the owning task workspace on every operation.
func initShareHandlers(
	dbPool *db.Pool,
	taskRepo share.TaskReader,
	authorizer share.TaskAccessAuthorizer,
	githubSvc *github.Service,
	log *logger.Logger,
	version string,
) *share.HTTPHandlers {
	h, _, err := initShareHandlersRequired(dbPool, taskRepo, authorizer, githubSvc, log, version)
	if err != nil {
		log.Warn("Share handlers initialization failed (non-fatal)", zap.Error(err))
		return nil
	}
	return h
}

func initShareHandlersRequired(
	dbPool *db.Pool,
	taskRepo share.TaskReader,
	authorizer share.TaskAccessAuthorizer,
	githubSvc *github.Service,
	log *logger.Logger,
	version string,
) (*share.HTTPHandlers, func() error, error) {
	h, cleanup, err := share.Provide(
		dbPool.Writer(), dbPool.Reader(), taskRepo, authorizer, githubSvc, log,
		share.Config{KandevVersion: version},
	)
	if err != nil {
		return nil, nil, fmt.Errorf("task-share store: %w", err)
	}
	return h, cleanup, nil
}

// portsBackendDefault is the default backend HTTP port. We don't import
// internal/common/ports here to avoid pulling its transitive deps into
// services.go's import graph; the value is a fallback for when
// cfg.Server.Port is left at zero (which shouldn't happen in practice).
const portsBackendDefault = 38429

// initPluginsService wires up the plugin system's core Service
// (registration registry, config, plugin_state store). Failures are
// non-fatal: the rest of the backend still boots without plugins.
//
// This only constructs the Service — event delivery (delivery.Deliverer)
// and health monitoring (plugins.HealthMonitor) are wired separately by
// startPluginsSubsystems (plugins.go), once addCleanup and ctx are
// available, mirroring how the Jira/Linear/Sentry pollers are started in
// startAgentInfrastructure rather than inside their init*Service functions.
func initPluginsService(
	cfg *config.Config,
	dbPool *db.Pool,
	eventBus bus.EventBus,
	secretsStore secrets.SecretStore,
	log *logger.Logger,
) *plugins.Service {
	svc, _, storeErrors := initPluginsServiceRequired(context.Background(), cfg, dbPool, eventBus, secretsStore, log)
	if err := storeErrors.CombinedError(); err != nil && log != nil {
		log.Warn("Plugin SQL store initialization failed", zap.Error(err))
		return nil
	}
	return svc
}

type pluginHostUtilityManager interface {
	ExecuteProfilePrompt(ctx context.Context, profileID, prompt string) (*hostutility.PromptResult, error)
}

func initPluginsServiceRequired(
	ctx context.Context,
	cfg *config.Config,
	dbPool *db.Pool,
	eventBus bus.EventBus,
	secretsStore secrets.SecretStore,
	log *logger.Logger,
) (*plugins.Service, func() error, plugins.StoreInitErrors) {
	return plugins.ProvideWithStoreErrors(cfg, dbPool, secretadapter.New(secretsStore), eventBus, log)
}

func recordPluginStores(ctx context.Context, tracker *requiredstores.Tracker, initErrors plugins.StoreInitErrors) error {
	var failures []error
	for _, id := range []string{
		"plugin-instances",
		"plugin-marketplace",
		"plugin-settings",
		"plugin-state",
		"plugin-instance-state",
		"plugin-user-state",
		"plugin-command-receipts",
		"plugin-source-issue-links",
	} {
		if err := recordRequiredStore(ctx, tracker, id, initErrors[id]); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

type pluginsHostUtilityAdapter struct {
	mgr pluginHostUtilityManager
}

func (a pluginsHostUtilityAdapter) ExecuteProfilePrompt(ctx context.Context, profileID, prompt string) (string, error) {
	res, err := a.mgr.ExecuteProfilePrompt(ctx, profileID, prompt)
	if errors.Is(err, profilebinding.ErrProfileNotFound) {
		return "", plugins.ErrAgentProfileNotFound
	}
	if errors.Is(err, profilebinding.ErrProfileIneligible) {
		return "", plugins.ErrAgentProfileIneligible
	}
	if err != nil {
		return "", err
	}
	return res.Response, nil
}

type pluginsDefaultUtilityProfileSource interface {
	GetDefaultUtilityAgentProfileID(ctx context.Context) (string, error)
}

type pluginsDefaultUtilityProfileAdapter struct {
	source pluginsDefaultUtilityProfileSource
}

func (a pluginsDefaultUtilityProfileAdapter) GetDefaultUtilityAgentProfileID(ctx context.Context) (string, error) {
	return a.source.GetDefaultUtilityAgentProfileID(ctx)
}

type pluginAgentProfileResolver interface {
	Resolve(ctx context.Context, id string) (*agentsettingsmodels.AgentProfile, error)
}

// pluginsAgentProfileAdapter keeps agent-settings storage errors at the
// backend boundary. The plugins package only receives the narrow execution
// eligibility record and its typed missing-profile sentinel.
type pluginsAgentProfileAdapter struct {
	resolver pluginAgentProfileResolver
}

func (a pluginsAgentProfileAdapter) GetProfileByID(ctx context.Context, id string) (*plugins.AgentProfile, error) {
	profile, err := a.resolver.Resolve(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, profilebinding.ErrProfileNotFound) {
		return nil, plugins.ErrAgentProfileNotFound
	}
	if errors.Is(err, profilebinding.ErrProfileIneligible) {
		return nil, plugins.ErrAgentProfileIneligible
	}
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, plugins.ErrAgentProfileNotFound
	}
	return &plugins.AgentProfile{
		Enabled:          profile.Enabled,
		CLIPassthrough:   profile.CLIPassthrough,
		WorkspaceID:      profile.WorkspaceID,
		InferenceCapable: true,
	}, nil
}

// pluginsTaskWriterAdapter adapts the task service to the plugins package's
// taskWriter interface (Host data API CreateTask/UpdateTask write RPCs, ADR
// 0043 phase 2). It translates the plugins-local TaskCreateInput/TaskUpdateInput
// — which internal/plugins can't express as service.CreateTaskRequest without
// an import cycle — into the real service requests, so writes route through the
// same task.*-event-publishing service methods the REST/MCP API uses. The
// plugin's provenance is stamped into task metadata (`source`), since the Task
// model has no dedicated source column.
// pluginTaskWriteService is the narrow slice of the task service the write
// adapter needs, so the adapter's field mapping + state validation are
// unit-testable with a fake. *taskservice.Service satisfies it.
type pluginTaskWriteService interface {
	CreateTask(ctx context.Context, req *taskservice.CreateTaskRequest) (taskservice.CreateTaskResult, error)
	UpdateTask(ctx context.Context, id string, req *taskservice.UpdateTaskRequest) (*taskmodels.Task, error)
	DeleteTask(ctx context.Context, id string) error
	GetTask(ctx context.Context, id string) (*taskmodels.Task, error)
	FindTaskByExternalIDForCreate(ctx context.Context, workspaceID, externalID string) (*taskmodels.Task, bool, error)
	UpdateTaskExact(ctx context.Context, id string, req taskservice.ExactTaskUpdateRequest) (*taskservice.ExactTaskUpdateResult, error)
	MoveTaskWithOptions(ctx context.Context, id, workflowID, workflowStepID string, position int, opts taskservice.MoveTaskOptions) (*taskservice.MoveTaskResult, error)
}

type pluginsTaskWriterAdapter struct {
	svc                   pluginTaskWriteService
	allowsInsecureHTTPFor func(string) bool
}

func (a pluginsTaskWriterAdapter) CreateTask(ctx context.Context, in plugins.TaskCreateInput) (*taskmodels.Task, error) {
	created, _, err := a.createTask(ctx, in, "")
	return created, err
}

func (a pluginsTaskWriterAdapter) FindTaskByExternalID(ctx context.Context, workspaceID, rawExternalID string) (*taskmodels.Task, bool, error) {
	task, found, err := a.svc.FindTaskByExternalIDForCreate(ctx, workspaceID, rawExternalID)
	if errors.Is(err, taskservice.ErrExternalIDInvalid) {
		return nil, false, status.Error(codes.InvalidArgument, "external_id is required and must be valid")
	}
	if err != nil {
		return nil, false, err
	}
	return task, found, nil
}

func (a pluginsTaskWriterAdapter) CreateTaskExact(ctx context.Context, in plugins.ExactTaskCreateInput) (*taskmodels.Task, bool, error) {
	externalID, err := taskservice.NormalizeExternalID(in.ExternalID)
	if err != nil || externalID == "" {
		return nil, false, status.Error(codes.InvalidArgument, "external_id is required and must be valid")
	}
	created, alreadyApplied, err := a.createTask(ctx, in.Task, externalID)
	if err != nil || alreadyApplied {
		return created, alreadyApplied, err
	}
	settler, ok := a.svc.(interface {
		SettleExternalID(context.Context, string, string) (bool, *taskmodels.Task, error)
	})
	if !ok {
		return nil, false, errors.New("task source identity settlement is unavailable")
	}
	settled, _, err := settler.SettleExternalID(ctx, created.ID, externalID)
	if err != nil {
		return nil, false, fmt.Errorf("settle task source identity: %w", err)
	}
	if !settled {
		return nil, false, errors.New("task source identity was lost before settlement")
	}
	return created, false, nil
}

func (a pluginsTaskWriterAdapter) createTask(ctx context.Context, in plugins.TaskCreateInput, externalID string) (*taskmodels.Task, bool, error) {
	metadata, err := pluginTaskMetadata(in)
	if err != nil {
		return nil, false, err
	}
	repositories, err := pluginTaskRepositoryInputs(in.Repositories, a.allowsInsecureHTTPFor)
	if err != nil {
		return nil, false, err
	}
	result, err := a.svc.CreateTask(ctx, &taskservice.CreateTaskRequest{
		WorkspaceID:                       in.WorkspaceID,
		WorkflowID:                        in.WorkflowID,
		WorkflowStepID:                    in.WorkflowStepID,
		Title:                             in.Title,
		Description:                       in.Description,
		ProjectID:                         in.ProjectID,
		RequireProjectWorkspaceValidation: in.ProjectID != "",
		ParentID:                          in.ParentID,
		Metadata:                          metadata,
		Repositories:                      repositories,
		PlanMode:                          in.PlanMode,
		Priority:                          in.Priority,
		StartAgent:                        in.StartAgent,
		ExternalID:                        externalID,
	})
	if err != nil {
		return nil, false, pluginTaskCreateError(err)
	}
	return result.Task, result.Outcome != taskservice.CreateTaskOutcomeCreated, nil
}

func pluginTaskCreateError(err error) error {
	switch {
	case errors.Is(err, taskservice.ErrProjectNotFound), errors.Is(err, taskservice.ErrProjectWorkspaceMismatch):
		return status.Error(codes.InvalidArgument, "project_id must identify a project in the task workspace")
	case errors.Is(err, taskservice.ErrProjectWorkspaceReaderUnavailable), errors.Is(err, taskservice.ErrProjectWorkspaceLookupUnavailable):
		return status.Error(codes.Unavailable, "project workspace lookup is unavailable")
	case errors.Is(err, repoerrors.ErrProjectMembershipChanged):
		return status.Error(codes.Aborted, "project workspace membership changed during task creation")
	default:
		return err
	}
}

func (a pluginsTaskWriterAdapter) DeleteTask(ctx context.Context, id string) error {
	if lifecycle, ok := a.svc.(interface {
		DeleteTaskWithLifecycle(context.Context, string) error
	}); ok {
		return lifecycle.DeleteTaskWithLifecycle(ctx, id)
	}
	return a.svc.DeleteTask(ctx, id)
}

// pluginTaskMetadata builds a plugin-created task's metadata. The launch
// profiles are stored under the same keys native issue watchers use, so a task
// that a workflow step starts later launches with the profiles the plugin chose.
func pluginTaskMetadata(in plugins.TaskCreateInput) (map[string]interface{}, error) {
	agentProfileID, executorProfileID := in.Launch.AgentProfileID, in.Launch.ExecutorProfileID
	if in.Metadata == nil && in.Source == "" && agentProfileID == "" && executorProfileID == "" {
		return nil, nil
	}
	metadata := make(map[string]interface{}, len(in.Metadata)+3)
	for key, value := range in.Metadata {
		metadata[key] = value
	}
	if agentProfileID != "" {
		metadata[taskmodels.MetaKeyAgentProfileID] = agentProfileID
	}
	if executorProfileID != "" {
		metadata[taskmodels.MetaKeyExecutorProfileID] = executorProfileID
	}
	if in.Source == "" {
		return metadata, nil
	}
	if source, found := metadata["source"]; found && source != in.Source {
		return nil, fmt.Errorf("plugin task metadata source does not match host provenance")
	}
	metadata["source"] = in.Source
	return metadata, nil
}

func pluginTaskRepositoryInputs(
	repositories []pluginsdk.PluginTaskRepository, allowsInsecureHTTPFor func(string) bool,
) ([]taskservice.TaskRepositoryInput, error) {
	if len(repositories) == 0 {
		return nil, nil
	}
	inputs := make([]taskservice.TaskRepositoryInput, len(repositories))
	for index, repository := range repositories {
		input, err := pluginTaskRepositoryInput(repository, allowsInsecureHTTPFor)
		if err != nil {
			return nil, err
		}
		inputs[index] = input
	}
	return inputs, nil
}

func pluginTaskRepositoryInput(
	repository pluginsdk.PluginTaskRepository, allowsInsecureHTTPFor func(string) bool,
) (taskservice.TaskRepositoryInput, error) {
	if repository.Remote == nil {
		return taskservice.TaskRepositoryInput{
			RepositoryID:   repository.RepositoryID,
			BaseBranch:     stringValue(repository.BaseBranch),
			CheckoutBranch: stringValue(repository.CheckoutBranch),
			PRNumber:       pluginPRNumber(repository.PullRequestNumber),
		}, nil
	}
	remote := repository.Remote
	allowInsecureHTTP := allowsInsecureHTTPFor != nil && allowsInsecureHTTPFor(remote.ProviderID)
	if err := repoclone.ValidateCloneOrigin(remote.CloneURL, remote.ProviderHost, allowInsecureHTTP); err != nil {
		return taskservice.TaskRepositoryInput{}, fmt.Errorf("plugin repository descriptor: %w", err)
	}
	return taskservice.TaskRepositoryInput{
		RepositoryID:              repository.RepositoryID,
		BaseBranch:                firstStringValue(repository.BaseBranch, remote.BaseBranch),
		CheckoutBranch:            firstStringValue(repository.CheckoutBranch, remote.HeadBranch),
		PRNumber:                  firstPluginPRNumber(repository.PullRequestNumber, remote.PullRequestNumber),
		RemoteURL:                 remote.CloneURL,
		Provider:                  remote.ProviderID,
		ProviderHost:              remote.ProviderHost,
		ProviderScope:             remote.ProviderScope,
		ProviderRepoID:            remote.ProviderRepositoryID,
		ProviderOwner:             remote.OwnerOrProject,
		ProviderName:              remote.Name,
		DefaultBranch:             stringValue(remote.DefaultBranch),
		TrustedProviderDescriptor: true,
	}, nil
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func firstStringValue(values ...*string) string {
	for _, value := range values {
		if value != nil {
			return *value
		}
	}
	return ""
}

func pluginPRNumber(value *int64) int {
	if value == nil || *value < 1 || *value > int64(^uint(0)>>1) {
		return 0
	}
	return int(*value)
}

func firstPluginPRNumber(values ...*int64) int {
	for _, value := range values {
		if number := pluginPRNumber(value); number > 0 {
			return number
		}
	}
	return 0
}

func (a pluginsTaskWriterAdapter) UpdateTask(ctx context.Context, in plugins.TaskUpdateInput) (*taskmodels.Task, error) {
	// workflow_step_id is rejected on this path regardless of value (including
	// a present but empty string) — Update never calls publishTaskMovedEvent,
	// so writing the column directly would move the card without firing
	// on_enter actions like auto-start. Use Move instead, which routes through
	// MoveTaskWithOptions. Checked before the state validation below so a
	// request that also carries an invalid state is still named as a
	// rejected move, not a state error.
	if in.WorkflowStepID != nil {
		return nil, status.Error(codes.InvalidArgument,
			"workflow_step_id cannot be set via UpdateTask: use MoveTask to transition a task between workflow steps")
	}
	req := &taskservice.UpdateTaskRequest{
		Title:       in.Title,
		Description: in.Description,
		Priority:    in.Priority,
	}
	if in.State != nil {
		// v1.TaskState is a string type, so the cast can't fail — validate the
		// value against the known enum here (the REST/MCP path validates state
		// at its HTTP handler) so a plugin typo can't forward a bogus state to
		// the service and risk persisting it.
		state := v1.TaskState(*in.State)
		if !validPluginTaskState(state) {
			return nil, status.Errorf(codes.InvalidArgument, "invalid task state %q", *in.State)
		}
		req.State = &state
	}
	identity, err := a.taskMutationIdentity(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	claimFence, err := a.legacyTaskManagementFence(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	operationID, payloadDigest, err := pluginLegacyCommandIdentity("task-update", in)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid task update")
	}
	updated, err := a.svc.UpdateTaskExact(ctx, in.ID, taskservice.ExactTaskUpdateRequest{
		WorkspaceID: identity.WorkspaceID, ExpectedResourceVersion: identity.ResourceVersion,
		OperationID: operationID, PayloadDigest: payloadDigest,
		ClaimFence: claimFence,
		Title:      req.Title, Description: req.Description, State: req.State, Priority: req.Priority,
	})
	if err != nil {
		return nil, err
	}
	return updated.Task, nil
}

func (a pluginsTaskWriterAdapter) UpdateTaskExact(ctx context.Context, in plugins.ExactTaskUpdateInput) (*taskmodels.Task, bool, error) {
	if in.Title != nil {
		if err := taskservice.ValidateTaskTitle(*in.Title); err != nil {
			return nil, false, status.Error(codes.InvalidArgument, "invalid task title")
		}
	}
	if in.Priority != nil {
		if err := taskservice.ValidateTaskPriority(*in.Priority); err != nil {
			return nil, false, status.Error(codes.InvalidArgument, "invalid task priority")
		}
	}
	exactService, ok := a.svc.(interface {
		UpdateTaskExact(context.Context, string, taskservice.ExactTaskUpdateRequest) (*taskservice.ExactTaskUpdateResult, error)
	})
	if !ok {
		return nil, false, errors.New("exact task update service is unavailable")
	}
	request := taskservice.ExactTaskUpdateRequest{
		WorkspaceID:             in.WorkspaceID,
		ExpectedResourceVersion: in.ExpectedResourceVersion,
		OperationID:             in.OperationID,
		PayloadDigest:           in.PayloadDigest,
		Title:                   in.Title,
		Description:             in.Description,
		Priority:                in.Priority,
		Labels:                  in.Labels,
		AssigneeUserID:          in.AssigneeUserID,
		ClaimFence:              in.ClaimFence,
	}
	if in.State != nil {
		state := v1.TaskState(*in.State)
		if !validPluginTaskState(state) {
			return nil, false, status.Errorf(codes.InvalidArgument, "invalid task state %q", *in.State)
		}
		request.State = &state
	}
	result, err := exactService.UpdateTaskExact(ctx, in.TaskID, request)
	if err != nil {
		return nil, false, err
	}
	return result.Task, result.AlreadyApplied, nil
}

func (a pluginsTaskWriterAdapter) MoveTask(ctx context.Context, in plugins.TaskMoveInput) (*plugins.TaskMoveResult, error) {
	workflowID, err := a.resolvePluginMoveWorkflowID(ctx, in)
	if err != nil {
		return nil, err
	}
	identity, err := a.taskMutationIdentity(ctx, in.TaskID)
	if err != nil {
		return nil, classifyPluginMoveError(err)
	}
	claimFence, err := a.legacyTaskManagementFence(ctx, in.TaskID)
	if err != nil {
		return nil, err
	}
	operationID, payloadDigest, err := pluginLegacyCommandIdentity("task-move", in)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid move_task request")
	}

	opts := taskservice.MoveTaskOptions{
		StepHistoryTrigger: wfmodels.StepTransitionTriggerPluginMove,
		StepHistoryActor:   wfmodels.StepTransitionActorSystem,
		ExactOperation: &taskservice.ExactTaskMoveOperation{
			WorkspaceID: identity.WorkspaceID, ExpectedResourceVersion: identity.ResourceVersion,
			OperationID: operationID, PayloadDigest: payloadDigest, ClaimFence: claimFence,
		},
	}
	if in.WorkflowID == nil {
		// workflowID above was inherited from a separate mutation identity read
		// (resolvePluginMoveWorkflowID), not named explicitly by the plugin.
		// Guard against a concurrent reassignment landing between that read
		// and the write below: MoveTaskWithOptions re-checks this against the
		// task's WorkflowID from its own fresh task read and fails the move
		// instead of silently reverting the concurrent change.
		opts.ExpectedWorkflowID = &workflowID
	}

	// Attach attribution before calling MoveTaskWithOptions: that method only
	// falls back to its own default attribution when none is already present
	// on the context (steptelemetry.HasTrigger), so setting it here — exactly
	// like BulkMoveTasks does — survives untouched into the recorded ledger row.
	ctx = steptelemetry.WithAttribution(ctx, steptelemetry.Attribution{
		Trigger:   steptelemetry.TriggerPluginMove,
		ActorKind: steptelemetry.ActorIntegration,
		ActorID:   in.Source,
	})

	result, err := a.svc.MoveTaskWithOptions(ctx, in.TaskID, workflowID, in.WorkflowStepID, int(in.Position), opts)
	if err != nil {
		return nil, classifyPluginMoveError(err)
	}
	return &plugins.TaskMoveResult{
		Task:         result.Task,
		Transitioned: result.Transitioned,
		FromStepID:   result.FromStepID,
	}, nil
}

func (a pluginsTaskWriterAdapter) legacyTaskManagementFence(ctx context.Context, taskID string) (taskmodels.TaskManagementClaimFence, error) {
	reader, ok := a.svc.(interface {
		GetTaskManagementClaim(context.Context, string) (*taskmodels.TaskManagementClaim, error)
	})
	if !ok {
		return taskmodels.TaskManagementClaimFence{}, status.Error(codes.Unavailable, "task management claim state is unavailable")
	}
	readClaim := reader.GetTaskManagementClaim
	if mutationReader, ok := a.svc.(interface {
		GetTaskManagementClaimForMutation(context.Context, string) (*taskmodels.TaskManagementClaim, error)
	}); ok {
		readClaim = mutationReader.GetTaskManagementClaimForMutation
	}
	claim, err := readClaim(ctx, taskID)
	if err != nil {
		return taskmodels.TaskManagementClaimFence{}, status.Error(codes.Unavailable, "task management claim state is unavailable")
	}
	if claim == nil {
		return taskmodels.TaskManagementClaimFence{}, nil
	}
	if claim.OwnerKind != "" {
		return taskmodels.TaskManagementClaimFence{}, status.Error(codes.Aborted, "task is managed by another owner")
	}
	return taskmodels.TaskManagementClaimFence{Generation: claim.Generation}, nil
}

func pluginLegacyCommandIdentity(method string, input any) (string, string, error) {
	payload, err := json.Marshal(input)
	if err != nil {
		return "", "", err
	}
	return uuid.NewString(), plugins.CanonicalApprovalDigest("legacy-plugin-command", method, string(payload)), nil
}

func (a pluginsTaskWriterAdapter) MoveTaskExact(ctx context.Context, in plugins.ExactTaskMoveInput) (*taskmodels.Task, bool, error) {
	workflowID, err := a.resolvePluginMoveWorkflowID(ctx, in.Move)
	if err != nil {
		return nil, false, err
	}
	opts := taskservice.MoveTaskOptions{
		StepHistoryTrigger: wfmodels.StepTransitionTriggerPluginMove,
		StepHistoryActor:   wfmodels.StepTransitionActorSystem,
		ExactOperation: &taskservice.ExactTaskMoveOperation{
			WorkspaceID: in.WorkspaceID, ExpectedResourceVersion: in.ExpectedResourceVersion,
			OperationID: in.OperationID, PayloadDigest: in.PayloadDigest, ClaimFence: in.ClaimFence,
		},
	}
	if in.Move.WorkflowID == nil {
		opts.ExpectedWorkflowID = &workflowID
	}
	alreadyApplied := false
	opts.AlreadyApplied = &alreadyApplied
	ctx = steptelemetry.WithAttribution(ctx, steptelemetry.Attribution{
		Trigger: steptelemetry.TriggerPluginMove, ActorKind: steptelemetry.ActorIntegration,
		ActorID: in.Move.Source,
	})
	result, err := a.svc.MoveTaskWithOptions(ctx, in.Move.TaskID, workflowID, in.Move.WorkflowStepID, int(in.Move.Position), opts)
	if err != nil {
		return nil, false, classifyPluginMoveError(err)
	}
	return result.Task, result.AlreadyApplied, nil
}

func (a pluginsTaskWriterAdapter) ArchiveTaskExact(ctx context.Context, in plugins.ExactTaskArchiveInput) (*taskmodels.Task, bool, error) {
	exactService, ok := a.svc.(interface {
		ArchiveTaskExact(context.Context, string, taskservice.ExactTaskArchiveRequest) (*taskservice.ExactTaskArchiveResult, error)
	})
	if !ok {
		return nil, false, errors.New("exact task archive service is unavailable")
	}
	result, err := exactService.ArchiveTaskExact(ctx, in.TaskID, taskservice.ExactTaskArchiveRequest{
		WorkspaceID: in.WorkspaceID, ExpectedResourceVersion: in.ExpectedResourceVersion,
		OperationID: in.OperationID, PayloadDigest: in.PayloadDigest,
		ClaimFence: in.ClaimFence,
	})
	if err != nil {
		return nil, false, err
	}
	return result.Task, result.AlreadyApplied, nil
}

func (a pluginsTaskWriterAdapter) ChangeTaskManagementClaim(
	ctx context.Context,
	taskID string,
	change taskmodels.TaskManagementClaimChange,
) (*taskmodels.TaskManagementClaim, error) {
	claimService, ok := a.svc.(interface {
		ChangeTaskManagementClaim(context.Context, string, taskmodels.TaskManagementClaimChange) (*taskmodels.TaskManagementClaim, error)
	})
	if !ok {
		return nil, errors.New("task management claim service is unavailable")
	}
	return claimService.ChangeTaskManagementClaim(ctx, taskID, change)
}

func (a pluginsTaskWriterAdapter) SetTaskCompletionCriteriaExact(ctx context.Context, in plugins.ExactTaskCompletionCriteriaInput) (*taskmodels.TaskCompletionGateSnapshot, bool, error) {
	exactService, ok := a.svc.(interface {
		SetTaskCompletionCriteriaExact(context.Context, string, taskservice.ExactTaskCompletionCriteriaRequest) (*taskservice.ExactTaskCompletionGateResult, error)
	})
	if !ok {
		return nil, false, errors.New("exact task completion criteria service is unavailable")
	}
	result, err := exactService.SetTaskCompletionCriteriaExact(ctx, in.TaskID, taskservice.ExactTaskCompletionCriteriaRequest{
		WorkspaceID: in.WorkspaceID, ExpectedTaskResourceVersion: in.ExpectedTaskResourceVersion,
		ExpectedRevision: in.ExpectedRevision, OperationID: in.OperationID, PayloadDigest: in.PayloadDigest,
		ClaimFence: in.ClaimFence, ActorID: "plugin:" + in.ClaimFence.InstallationID, Criteria: in.Criteria,
	})
	if err != nil {
		return nil, false, err
	}
	return result.Snapshot, result.AlreadyApplied, nil
}

func (a pluginsTaskWriterAdapter) VerifyTaskCompletionCriterionExact(ctx context.Context, in plugins.ExactTaskCompletionEvidenceInput) (*taskmodels.TaskCompletionGateSnapshot, bool, error) {
	exactService, ok := a.svc.(interface {
		VerifyTaskCompletionCriterionExact(context.Context, string, taskservice.ExactTaskCompletionEvidenceRequest) (*taskservice.ExactTaskCompletionGateResult, error)
	})
	if !ok {
		return nil, false, errors.New("exact task completion evidence service is unavailable")
	}
	result, err := exactService.VerifyTaskCompletionCriterionExact(ctx, in.TaskID, taskservice.ExactTaskCompletionEvidenceRequest{
		WorkspaceID: in.WorkspaceID, ExpectedTaskResourceVersion: in.ExpectedTaskResourceVersion,
		ExpectedRevision: in.ExpectedRevision, OperationID: in.OperationID, PayloadDigest: in.PayloadDigest,
		ClaimFence: in.ClaimFence, ActorID: "plugin:" + in.ClaimFence.InstallationID,
		CriterionID: in.CriterionID, Evidence: in.Evidence,
	})
	if err != nil {
		return nil, false, err
	}
	return result.Snapshot, result.AlreadyApplied, nil
}

func (a pluginsTaskWriterAdapter) AddTaskRelationExact(ctx context.Context, in plugins.ExactTaskRelationInput) (bool, error) {
	exactService, ok := a.svc.(interface {
		AddTaskRelationExact(context.Context, taskservice.ExactTaskRelationRequest) (bool, error)
	})
	if !ok {
		return false, errors.New("exact task relation service is unavailable")
	}
	return exactService.AddTaskRelationExact(ctx, taskservice.ExactTaskRelationRequest{
		WorkspaceID: in.WorkspaceID, TaskID: in.TaskID, RelatedTaskID: in.RelatedTaskID,
		ExpectedTaskResourceVersion:    in.ExpectedTaskResourceVersion,
		ExpectedRelatedResourceVersion: in.ExpectedRelatedResourceVersion,
		ClaimFence:                     in.ClaimFence,
	})
}

func (a pluginsTaskWriterAdapter) RemoveTaskRelationExact(ctx context.Context, in plugins.ExactTaskRelationInput) (bool, error) {
	exactService, ok := a.svc.(interface {
		RemoveTaskRelationExact(context.Context, taskservice.ExactTaskRelationRequest) (bool, error)
	})
	if !ok {
		return false, errors.New("exact task relation service is unavailable")
	}
	return exactService.RemoveTaskRelationExact(ctx, taskservice.ExactTaskRelationRequest{
		WorkspaceID: in.WorkspaceID, TaskID: in.TaskID, RelatedTaskID: in.RelatedTaskID,
		ExpectedTaskResourceVersion:    in.ExpectedTaskResourceVersion,
		ExpectedRelatedResourceVersion: in.ExpectedRelatedResourceVersion,
		ClaimFence:                     in.ClaimFence,
	})
}

// resolvePluginMoveWorkflowID resolves the effective workflow id for a plugin
// move: an explicit WorkflowID is used as-is; a nil WorkflowID inherits the
// task's current workflow, requiring a lookup MoveTaskWithOptions doesn't do
// on its own (it takes a plain workflow id with no "inherit current" case).
//
// A task with no current workflow resolves to "", passed through rather than
// rejected here (AC-005.11 still ends in InvalidArgument, just not from this
// function) — the binding precedence ladder requires the task's own state
// (archived/active-session, AC-001.7/001.8) to be checked before its
// destination (AC-001.6/005.11) is judged. Those state checks live inside
// MoveTaskWithOptions' validateTaskMove, called after this function returns,
// so failing fast here on an empty workflow id would answer InvalidArgument
// for an archived task instead of FailedPrecondition. Passing "" through
// instead lets validateTaskMove's GetWorkflow("") fail naturally — after the
// state gates — with a "workflow not found" error classifyPluginMoveError
// already maps to InvalidArgument.
func (a pluginsTaskWriterAdapter) resolvePluginMoveWorkflowID(ctx context.Context, in plugins.TaskMoveInput) (string, error) {
	if in.WorkflowID != nil {
		return *in.WorkflowID, nil
	}
	identity, err := a.taskMutationIdentity(ctx, in.TaskID)
	if err != nil {
		if errors.Is(err, repoerrors.ErrTaskNotFound) {
			// classifyPluginMoveError's fixed "task not found" message, not a
			// %q-interpolated one: MoveTask returns this error directly to the
			// plugin without routing it through that classifier (see the
			// caller), so building the status here has to match its no-leaked-
			// identifiers convention itself rather than relying on a wrapper
			// that never runs for this branch.
			return "", classifyPluginMoveError(err)
		}
		// Do not forward repository or driver details across the plugin gRPC
		// boundary. The classifier preserves cancellation codes and maps every
		// other unexpected lookup failure to a fixed Internal status.
		return "", classifyPluginMoveError(err)
	}
	return identity.WorkflowID, nil
}

// classifyPluginMoveError maps MoveTaskWithOptions' bare validation errors to
// the plugin MoveTask RPC's binding error-mapping table. It intentionally does
// NOT reuse mcp/handlers.classifyMoveTaskError: that classifier lowercases and
// buckets archived/active-session/different-workspace/step-not-in-workflow
// into a single Conflict code, but this table requires FailedPrecondition for
// the first two and InvalidArgument for the latter two.
//
// Every branch returns a fixed, generic message rather than the underlying
// err.Error() text: validateTaskMove's messages are meant for trusted
// board/MCP callers and can name internal identifiers, so forwarding them
// verbatim to a plugin (an external, less-trusted caller) over the gRPC
// status would leak implementation detail the plugin has no legitimate need
// for. This mirrors classifyMoveTaskError's own fixed-message convention.
func classifyPluginMoveError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) {
		return status.Error(codes.Canceled, "move task canceled")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return status.Error(codes.DeadlineExceeded, "move task deadline exceeded")
	}
	if errors.Is(err, repoerrors.ErrTaskNotFound) {
		return status.Error(codes.NotFound, "task not found")
	}
	if errors.Is(err, taskservice.ErrWorkflowResolutionConflict) {
		return status.Error(codes.Aborted, "task workflow changed concurrently, retry the move")
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "archived tasks cannot be moved"):
		return status.Error(codes.FailedPrecondition, "task is archived and cannot be moved")
	case strings.Contains(msg, "task has an active session"):
		return status.Error(codes.FailedPrecondition, "task has an active session and cannot be moved")
	case strings.Contains(msg, "workflow not found"),
		strings.Contains(msg, "workflow step not found"),
		strings.Contains(msg, "target workflow is in a different workspace"),
		strings.Contains(msg, "target workflow step does not belong to target workflow"):
		return status.Error(codes.InvalidArgument, "invalid move_task request: unknown or mismatched workflow, step, or workspace")
	default:
		return status.Error(codes.Internal, "failed to move task")
	}
}

// validPluginTaskState reports whether state is a state a plugin may set via
// UpdateTask. SCHEDULING is intentionally excluded — it is an orchestrator-owned
// transient state, not a value a plugin should assign directly.
func validPluginTaskState(state v1.TaskState) bool {
	switch state {
	case v1.TaskStateTODO, v1.TaskStateCreated, v1.TaskStateInProgress,
		v1.TaskStateReview, v1.TaskStateBlocked, v1.TaskStateWaitingForInput,
		v1.TaskStateCompleted, v1.TaskStateFailed, v1.TaskStateCancelled:
		return true
	default:
		return false
	}
}

// workflowProviderAdapter adapts task service to workflow service's WorkflowProvider interface.
type workflowProviderAdapter struct {
	svc *taskservice.Service
}

// ListWorkflows implements workflowservice.WorkflowProvider.
func (a *workflowProviderAdapter) ListWorkflows(ctx context.Context, workspaceID string, includeHidden bool) ([]*taskmodels.Workflow, error) {
	return a.svc.ListWorkflows(ctx, workspaceID, includeHidden)
}

// GetWorkflow implements workflowservice.WorkflowProvider.
func (a *workflowProviderAdapter) GetWorkflow(ctx context.Context, id string) (*taskmodels.Workflow, error) {
	return a.svc.GetWorkflow(ctx, id)
}

// GetWorkspace implements workflowservice.WorkspaceProvider.
func (a *workflowProviderAdapter) GetWorkspace(ctx context.Context, id string) (*taskmodels.Workspace, error) {
	return a.svc.GetWorkspace(ctx, id)
}

// CreateWorkflow implements workflowservice.WorkflowProvider.
func (a *workflowProviderAdapter) CreateWorkflow(ctx context.Context, workspaceID, name, description string) (*taskmodels.Workflow, error) {
	return a.svc.CreateWorkflow(ctx, &taskservice.CreateWorkflowRequest{
		WorkspaceID: workspaceID,
		Name:        name,
		Description: description,
	})
}

// UpdateWorkflow implements workflowservice.WorkflowProvider.
func (a *workflowProviderAdapter) UpdateWorkflow(ctx context.Context, workflow *taskmodels.Workflow) error {
	prompt := workflow.Prompt
	_, err := a.svc.UpdateWorkflow(ctx, workflow.ID, &taskservice.UpdateWorkflowRequest{
		Name:           &workflow.Name,
		Description:    &workflow.Description,
		Prompt:         &prompt,
		AgentProfileID: &workflow.AgentProfileID,
	})
	return err
}

// DeleteWorkflow implements the compensating cleanup used by workflow imports.
func (a *workflowProviderAdapter) DeleteWorkflow(ctx context.Context, id string) error {
	return a.svc.DeleteWorkflow(ctx, id)
}

// buildAgentProfileResolver creates a resolver that converts profile IDs to portable form for export.
func buildAgentProfileResolver(repos *Repositories) wfmodels.AgentProfileResolver {
	return func(profileID string) *wfmodels.AgentProfilePortable {
		if profileID == "" {
			return nil
		}
		profile, err := repos.AgentSettings.GetAgentProfile(context.Background(), profileID)
		if err != nil || profile == nil {
			return nil
		}
		options := maps.Clone(profile.ConfigOptions)
		if options == nil {
			options = map[string]string{}
		}
		return &wfmodels.AgentProfilePortable{
			AgentName:     profile.AgentDisplayName,
			ProfileName:   profile.Name,
			Model:         profile.Model,
			Mode:          profile.Mode,
			ConfigOptions: &options,
		}
	}
}

// agentProfileStillMatches reports whether the profile with id still has the
// exact (agent_display_name, model, mode) triple, ignoring Enabled and
// WorkspaceID - those only gate candidate *selection*, not a binding that
// already exists.
func agentProfileStillMatches(repos *Repositories, id, agentName, model, mode string) bool {
	p, err := repos.AgentSettings.GetAgentProfile(context.Background(), id)
	if err != nil || p == nil {
		return false
	}
	return p.AgentDisplayName == agentName && p.Model == model && p.Mode == mode
}

// buildAgentProfileMatcher creates a matcher that finds profiles by agent
// name, model, and mode for import.
//
// The (agent_display_name, model, mode) triple is not unique: duplicating a
// profile through the UI produces a byte-identical triple for the copy.
// Candidates are filtered to enabled, global (non-workspace-scoped) profiles,
// and ties are broken by oldest CreatedAt (then ID for a total order). Oldest
// wins so that duplicating a profile can never steal an existing synced
// workflow step's binding - a copy is always newer than its source.
//
// currentID, when non-empty, is checked first: if that profile still has the
// exact descriptor, it's kept as-is without re-running candidate selection -
// even when it's disabled or workspace-scoped. Reconciliation must not treat
// "profile got disabled" as "profile needs a new binding" (profile-disable.md
// promises existing bindings survive disabling); candidate selection only
// applies when picking a profile for new work.
func buildAgentProfileMatcher(repos *Repositories, log *logger.Logger) wfmodels.AgentProfileMatcher {
	return func(agentName, model, mode, currentID string) string {
		if currentID != "" && agentProfileStillMatches(repos, currentID, agentName, model, mode) {
			return currentID
		}
		return selectAgentProfileCandidate(repos, log, agentName, model, mode)
	}
}

// selectAgentProfileCandidate scans enabled, global profiles for an exact
// (agent_display_name, model, mode) match and returns the oldest one (see
// buildAgentProfileMatcher), logging when the triple was ambiguous.
func selectAgentProfileCandidate(repos *Repositories, log *logger.Logger, agentName, model, mode string) string {
	agents, err := repos.AgentSettings.ListAgents(context.Background())
	if err != nil {
		return ""
	}
	var best *agentsettingsmodels.AgentProfile
	matches := 0
	for _, agent := range agents {
		profiles, pErr := repos.AgentSettings.ListAgentProfiles(context.Background(), agent.ID)
		if pErr != nil {
			continue
		}
		for _, p := range profiles {
			if p.AgentDisplayName != agentName || p.Model != model || p.Mode != mode {
				continue
			}
			if !p.Enabled || p.WorkspaceID != "" {
				continue
			}
			matches++
			if best == nil || isOlderAgentProfileMatch(p, best) {
				best = p
			}
		}
	}
	if best == nil {
		return ""
	}
	if matches > 1 {
		log.Debug("agent profile matcher: multiple candidates for workflow step sync",
			zap.String("agent_display_name", agentName),
			zap.String("model", model),
			zap.String("mode", mode),
			zap.Int("candidates", matches),
			zap.String("selected_profile_id", best.ID))
	}
	return best.ID
}

// isOlderAgentProfileMatch reports whether candidate should replace current
// as the matcher's selection: earlier CreatedAt wins, ties broken by ID so
// the result is stable across repeated calls.
func isOlderAgentProfileMatch(candidate, current *agentsettingsmodels.AgentProfile) bool {
	if !candidate.CreatedAt.Equal(current.CreatedAt) {
		return candidate.CreatedAt.Before(current.CreatedAt)
	}
	return candidate.ID < current.ID
}

// codeHostBranchListerAdapter routes first-party GitHub and GitLab repositories directly
// and manifest-owned providers through their standardized branch action. It maps
// provider responses into the task
// service's Branch shape with Type="remote" so the dialog renders branches
// the same way URL-mode does - bare names without an "origin/" prefix, since
// there is no checked-out clone whose tracking config could disambiguate.
type codeHostBranchListerAdapter struct {
	github  *github.Service
	gitlab  *gitlab.Service
	plugins *plugins.Service
}

const codeHostRemoteBranchType = "remote"

func toRemoteBranches[T any](items []T, getName func(T) string) []taskservice.Branch {
	out := make([]taskservice.Branch, 0, len(items))
	for _, item := range items {
		out = append(out, taskservice.Branch{Name: getName(item), Type: codeHostRemoteBranchType})
	}
	return out
}

func (a codeHostBranchListerAdapter) ListRepoBranches(
	ctx context.Context, source taskservice.RemoteBranchSource,
) ([]taskservice.Branch, error) {
	if strings.EqualFold(source.Provider, "github") {
		return a.listGitHubRepoBranches(ctx, source)
	}
	if strings.EqualFold(source.Provider, "gitlab") {
		if a.gitlab == nil {
			return nil, fmt.Errorf("GitLab branch provider is unavailable")
		}
		if strings.TrimSpace(source.ProviderHost) == "" {
			return nil, gitlab.ErrWorkspaceHostMismatch
		}
		client, err := a.gitlab.ClientForWorkspaceHost(ctx, source.WorkspaceID, source.ProviderHost)
		if err != nil {
			return nil, err
		}
		remote, err := client.ListProjectBranches(ctx, source.Owner+"/"+source.Name)
		if err != nil {
			return nil, err
		}
		return toRemoteBranches(remote, func(b gitlab.RepoBranch) string { return b.Name }), nil
	}
	if a.plugins == nil {
		return nil, fmt.Errorf("plugin repository branch provider is unavailable")
	}
	remote, err := a.plugins.ListRepositoryProviderBranches(ctx, source.WorkspaceID, plugins.RepositoryProviderSource{
		Provider:             source.Provider,
		ProviderHost:         source.ProviderHost,
		ProviderScope:        source.ProviderScope,
		ProviderRepositoryID: source.ProviderRepositoryID,
		OwnerOrProject:       source.Owner,
		Name:                 source.Name,
		CloneURL:             source.RemoteURL,
		DefaultBranch:        source.DefaultBranch,
	})
	if err != nil {
		return nil, err
	}
	return toRemoteBranches(remote, func(b plugins.RepositoryProviderBranch) string { return b.Name }), nil
}
