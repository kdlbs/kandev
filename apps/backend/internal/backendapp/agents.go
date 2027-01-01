package backendapp

import (
	"context"
	"errors"
	"fmt"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	mcpserver "github.com/kandev/kandev/internal/mcp/server"
	"os"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/credentials"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/kandev/kandev/internal/agent/registry"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	settingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/secrets"
	systemtaskmemory "github.com/kandev/kandev/internal/system/taskmemory"
	"github.com/kandev/kandev/internal/task/models"
)

func provideLifecycleManager(
	ctx context.Context,
	cfg *config.Config,
	runtimeOwner *agentctl.RuntimeOwner,
	log *logger.Logger,
	eventBus bus.EventBus,
	agentSettingsRepo settingsstore.Repository,
	legacyWorkspaceSource legacyMCPWorkspaceSource,
	agentRegistry *registry.Registry,
	rawSecretStore secrets.SecretStore,
	baseBranchProvider lifecycle.BaseBranchProvider,
	comparisonTargetProvider lifecycle.ComparisonTargetProvider,
	managedRuntimeSelections managedruntime.SelectionReader,
	mcpIdentityScoper lifecycle.MCPIdentityScoper,
	mcpPrincipalScoper lifecycle.MCPPrincipalScoper,
	recoveryDeadlineStart time.Time,
	inheritedRecordScope lifecycle.InheritedRecordScope,
	peerCapabilities []string,
	workspaceInfoProvider lifecycle.WorkspaceInfoProvider,
	workspaceRecoveryErrorReporter lifecycle.WorkspaceRecoveryErrorReporter,
	passthroughSessionProvider lifecycle.PassthroughSessionProvider,
	runningWriter lifecycle.ExecutorRunningWriter,
	startupRecoveryGuard *lifecycle.RecoveryGuard,
	managedSSH lifecycle.ManagedSSHConnections,
	authSvc *auth.Service,
	taskMemory *systemtaskmemory.Service,
) (*lifecycle.Manager, error) {
	log.Info("Initializing Agent Manager...")
	secretStores := newLifecycleSecretStores(rawSecretStore)
	agentctlResolver := lifecycle.NewAgentctlResolverWithOptions(log, lifecycle.AgentctlResolverOptions{
		Version:   Version,
		Commit:    Commit,
		BundleDir: os.Getenv("KANDEV_BUNDLE_DIR"),
		HomeDir:   cfg.ResolvedHomeDir(),
	})

	// Create runtime registry to manage multiple runtimes
	executorRegistry := lifecycle.NewExecutorRegistry(log)

	// Standalone runtime is always available (agentctl is a core service)
	standaloneExec := lifecycle.NewStandaloneExecutor(nil, "", 0, log)
	standaloneExec.SetRuntimeOwner(runtimeOwner)
	if len(peerCapabilities) > 0 {
		standaloneExec.SetPeerCapabilities(peerCapabilities)
	}

	// Create InteractiveRunner for passthrough mode (no WorkspaceTracker, uses callbacks)
	interactiveRunner := process.NewInteractiveRunner(nil, log, 2*1024*1024) // 2MB buffer
	if taskMemory != nil {
		interactiveRunner.SetProcessStartHook(taskMemory.AttachProcess)
	}
	standaloneExec.SetInteractiveRunner(interactiveRunner)

	executorRegistry.Register(standaloneExec)
	log.Info("Standalone runtime registered with passthrough support")

	// Keep cache cleanup on the shared resolver so SSH, Sprites, Kubernetes, and
	// Desktop helper use can trigger it after a complete Docker mount inventory.
	dockerExec := lifecycle.NewDockerExecutor(cfg.Docker, cfg.ResolvedHomeDir(), log, agentctlResolver)
	agentctlResolver.SetCacheMountInventory(dockerExec.RemoteHelperCacheMounts)

	// Register Docker runtime if enabled (client is created lazily on first use).
	// The inventory callback remains available to non-Docker helper resolutions.
	if cfg.Docker.Enabled {
		executorRegistry.Register(dockerExec)
		log.Info("Docker runtime registered (lazy initialization)")
	}

	// Register Remote Docker runtime (always available, instances are created lazily per host)
	remoteDockerExec := lifecycle.NewRemoteDockerExecutor(log, agentctlResolver)
	executorRegistry.Register(remoteDockerExec)
	log.Info("Remote Docker runtime registered")

	// Register Sprites runtime (remote sandboxes via Sprites.dev)
	spritesExec := lifecycle.NewSpritesExecutor(secretStores.credentials, agentRegistry, agentctlResolver, 8765, log)
	if os.Getenv(lifecycle.E2EMockEnvVar) == lifecycle.E2EMockEnabledValue {
		if continuityDir := strings.TrimSpace(os.Getenv(lifecycle.E2EContinuityProviderDirEnv)); continuityDir != "" {
			if err := spritesExec.SetE2EContinuityProvider(continuityDir); err != nil {
				return nil, fmt.Errorf("configure E2E Sprite continuity provider: %w", err)
			}
		}
	}
	executorRegistry.Register(spritesExec)
	log.Info("Sprites runtime registered")

	// Register SSH runtime (run an agent on any Linux box reachable over SSH).
	sshExec := lifecycle.NewSSHExecutor(secretStores.credentials, agentRegistry, agentctlResolver, log)
	sshExec.SetManagedConnections(managedSSH)
	executorRegistry.Register(sshExec)
	log.Info("SSH runtime registered")
	registerKubernetesBackend(executorRegistry, agentctlResolver, log)

	credsMgr := credentials.NewManager(log)
	if secretStores.credentials != nil {
		credsMgr.AddProvider(secrets.NewSecretStoreProvider(secretStores.credentials))
	}
	credsMgr.AddProvider(credentials.NewEnvProvider("KANDEV_"))
	credsMgr.AddProvider(credentials.NewAugmentSessionProvider())
	if credsFile := credentialFilePath(cfg); credsFile != "" {
		credsMgr.AddProvider(credentials.NewFileProvider(credsFile))
	}

	profileResolver := lifecycle.NewStoreProfileResolver(agentSettingsRepo, agentRegistry)
	mcpService := mcpconfig.NewService(agentSettingsRepo)

	lifecycleMgr := lifecycle.NewManager(
		agentRegistry,
		eventBus,
		executorRegistry,
		credsMgr,
		profileResolver,
		mcpService,
		lifecycle.ExecutorFallbackDeny,
		cfg.ResolvedHomeDir(),
		log,
	)
	configureMCPResolver(lifecycleMgr, agentSettingsRepo, mcpService, secretStores.runtime)
	if stateRepo, ok := agentSettingsRepo.(mcpconfig.SessionMCPSelectionStateRepository); ok {
		lifecycleMgr.SetMCPSelectionStateRepository(stateRepo)
	}
	importLegacyMCPProfiles(ctx, log, agentSettingsRepo, legacyWorkspaceSource, mcpService)
	registerMCPDeletionCleanup(eventBus, agentSettingsRepo, log)
	lifecycleMgr.SetRuntimeOwner(runtimeOwner)

	// Persistence writer for executors_running, wired before Start runs its
	// recovery pass: Start reads ListLiveStandaloneExecutorsRunning to build
	// the recovery-inventory correlation guard (AC-EXECUTORS-SURVIVAL-002), and
	// that read silently returns no candidates when no writer is set yet. This
	// must happen here rather than after provideLifecycleManager returns, or
	// every recovery pass sees an empty inventory regardless of what is
	// actually durable, misclassifying every live standalone instance as an
	// orphan.
	lifecycleMgr.SetExecutorRunningWriter(runningWriter)

	// Install the startup recovery guard before the standalone backend gets its
	// unstoppable-session sink. Both must refer to the same guard instance, or a
	// failed duplicate stop can retain a different guard than the one launch
	// admission checks.
	lifecycleMgr.SetRecoveryGuard(startupRecoveryGuard)

	// Wire recovery's bounded stop-retry budget (AC-EXECUTORS-SURVIVAL-002.13/
	// 002.15) and the AC-EXECUTORS-SURVIVAL-002.16 unstoppable-session sink
	// into the standalone backend before recovery starts.
	standaloneExec.SetRecoveryRetryConfig(cfg.Agentctl.RecoveryReadTimeout, cfg.Agentctl.RecoveryReadRetries)
	standaloneExec.SetUnstoppableSessionRecorder(lifecycleMgr.RecoveryGuard())

	// AC-EXECUTORS-SURVIVAL-003.7: the single bound covering this pass's
	// adoption+enumeration+reconstruction work, clocked from this launch's
	// first contact with a recorded control endpoint (zero when there was
	// none -- Start then falls back to its own invocation time).
	lifecycleMgr.SetRecoveryDeadline(cfg.Agentctl.RecoveryDeadline)
	lifecycleMgr.SetRecoveryDeadlineStart(recoveryDeadlineStart)
	lifecycleMgr.SetInheritedRecordScope(inheritedRecordScope)

	// Register environment preparers (keyed by ExecutorType — the
	// "local"/"worktree"/"local_docker"/"sprites" taxonomy, not Runtime).
	// The Worktree preparer is registered separately in
	// Manager.SetWorktreeManager once a worktree.Manager is wired.
	preparerRegistry := lifecycle.NewPreparerRegistry(log)
	localPreparer := lifecycle.NewLocalPreparer(log)
	preparerRegistry.Register(models.ExecutorTypeLocal, localPreparer)
	preparerRegistry.Register(models.ExecutorTypeMockRemote, localPreparer)
	preparerRegistry.Register(models.ExecutorTypeLocalDocker, lifecycle.NewDockerPreparer(log))
	preparerRegistry.Register(models.ExecutorTypeSprites, lifecycle.NewSpritesPreparer(log))
	sshPreparer := lifecycle.NewSSHPreparer(log)
	if validator, ok := managedSSH.(interface {
		ValidateSession(context.Context, string) error
	}); ok {
		sshPreparer.SetManagedValidation(validator.ValidateSession)
	}
	preparerRegistry.Register(models.ExecutorTypeSSH, sshPreparer)
	registerKubernetesPreparer(preparerRegistry, log)
	lifecycleMgr.SetPreparerRegistry(preparerRegistry)
	lifecycleMgr.SetSecretStore(secretStores.runtime)
	startupConfig := cfg.ManagedAgentctlStartupConfig()
	if taskMemory != nil {
		startupConfig.TaskMemory = taskMemory.StartupLocalConfig()
	}
	if err := lifecycleMgr.SetAgentctlStartupConfig(startupConfig); err != nil {
		return nil, fmt.Errorf("configure managed agentctl startup: %w", err)
	}
	if taskMemory != nil {
		lifecycleMgr.SetTaskMemoryRemote(taskMemory.StartupRemoteEnabled())
	}
	// Record the standalone agentctl control-server PID (populated by
	// provideAgentctlLauncher, which runs before this) so local/standalone
	// executor rows carry a real host-local liveness handle.
	lifecycleMgr.SetStandaloneHostPID(cfg.Agent.StandalonePID)
	// Wire the agent_profiles reader so the launch-prep skill deploy hook
	// (ADR 0005 Wave A) can resolve full profile rows including the office
	// enrichment fields. Without a wired SkillDeployer this is a no-op,
	// but the reader still lets future Wave-B/C consumers light up.
	lifecycleMgr.SetAgentProfileReader(agentSettingsRepo)
	lifecycleMgr.SetManagedRuntimeSelectionStore(managedRuntimeSelections)
	lifecycleMgr.SetManagedRuntimeSingleUserOwner(singleUserManagedRuntimeOwner(authSvc))
	lifecycleMgr.SetSpriteGitHubLoginResolver(github.ResolveVerifiedGitHubLogin)

	// MCP handler is set later in main.go after MCP handlers are registered
	// via lifecycleMgr.SetMCPHandler(gateway.Dispatcher)
	// Wire the base-branch provider before Start so recovered executions are
	// seeded during startup as well as newly-created executions.
	lifecycleMgr.SetBaseBranchProvider(baseBranchProvider)
	// Wire the comparison-target provider before Start so recovered executions
	// hydrate the exact provider-qualified ref before their first status poll.
	lifecycleMgr.SetComparisonTargetProvider(comparisonTargetProvider)
	// Recovered executions can dispatch MCP calls as soon as Start resumes
	// their streams. Install both trusted scopes before Start, not after route
	// registration, so the first recovered call has the same authority boundary
	// as every later call.
	if mcpIdentityScoper != nil {
		lifecycleMgr.SetMCPIdentityScoper(mcpIdentityScoper)
	}
	if mcpPrincipalScoper != nil {
		lifecycleMgr.SetMCPPrincipalScoper(mcpPrincipalScoper)
	}
	lifecycleMgr.SetBuiltinActionResolver(func(profile mcpprofile.Context) ([]string, error) {
		return mcpserver.ResolveBuiltinActions(profile, log)
	})
	// AC-EXECUTORS-SURVIVAL-002.14: wire the workspace info provider before
	// Start so a recovered execution's task-environment identity is
	// reconstructed from the durable store during this same startup pass,
	// instead of staying empty until something else happens to resolve it.
	if workspaceInfoProvider != nil {
		lifecycleMgr.SetWorkspaceInfoProvider(workspaceInfoProvider)
	}
	if workspaceRecoveryErrorReporter != nil {
		lifecycleMgr.SetWorkspaceRecoveryErrorReporter(workspaceRecoveryErrorReporter)
	}
	// AC-EXECUTORS-SURVIVAL-005.3: wire the durable passthrough-mode lookup
	// before Start so the startup recovery guard can exclude a confirmed
	// passthrough session from guarding instead of treating every recovered
	// session as guardable.
	if passthroughSessionProvider != nil {
		lifecycleMgr.SetPassthroughLookup(passthroughLookupFromSessionProvider(passthroughSessionProvider))
	}
	// Kill-path #4 (design 01 "Kill paths that must change together"):
	// StopAgentWithReason needs the capability state to decide survivable
	// detach versus terminating stop on backend shutdown.
	lifecycleMgr.SetAgentSurvivalEnabled(cfg.Features.AgentSurvival)
	log.Info("Agent Manager configured",
		zap.Int("runtimes", len(executorRegistry.List())),
		zap.Int("agent_types", len(agentRegistry.List())))
	return lifecycleMgr, nil
}

// passthroughLookupFromSessionProvider adapts a durable session reader into
// the lifecycle.PassthroughLookup closure consumed by
// Manager.SetPassthroughLookup (AC-EXECUTORS-SURVIVAL-005.3). A failed or
// empty read answers ok=false so the caller treats the session's mode as
// unknown and falls back to guarding it -- the safe default documented on
// Manager.passthroughLookup: guarding a passthrough session by mistake only
// costs one refused launch, never excluding a real recovery candidate.
func passthroughLookupFromSessionProvider(provider lifecycle.PassthroughSessionProvider) lifecycle.PassthroughLookup {
	return func(ctx context.Context, sessionID string) (bool, bool) {
		session, err := provider.GetTaskSession(ctx, sessionID)
		if err != nil || session == nil {
			return false, false
		}
		return session.IsPassthrough, true
	}
}

type lifecycleSecretStores struct {
	runtime     secrets.SecretStore
	credentials secrets.SecretStore
}

func newLifecycleSecretStores(raw secrets.SecretStore) lifecycleSecretStores {
	return lifecycleSecretStores{
		runtime:     raw,
		credentials: secrets.NewUserVisibleStore(raw),
	}
}

func registerKubernetesBackend(
	registry *lifecycle.ExecutorRegistry,
	agentctlResolver *lifecycle.AgentctlResolver,
	log *logger.Logger,
) {
	registry.Register(lifecycle.NewKubernetesExecutor(agentctlResolver, log))
	log.Info("Kubernetes runtime registered (lazy initialization)")
}

func registerKubernetesPreparer(registry *lifecycle.PreparerRegistry, log *logger.Logger) {
	registry.Register(models.ExecutorTypeKubernetes, lifecycle.NewKubernetesPreparer(log))
	log.Info("Kubernetes preparer registered")
}

type mcpTaskDataCleaner interface {
	DeleteMCPTaskData(context.Context, string, []string) error
}

type mcpWorkspaceDataCleaner interface {
	DeleteMCPWorkspaceData(context.Context, string) error
}

func registerMCPDeletionCleanup(eventBus bus.EventBus, repo interface{}, log *logger.Logger) {
	if eventBus == nil || repo == nil {
		return
	}
	registerMCPSessionDeletionCleanup(eventBus, repo, log)
	if cleaner, ok := repo.(mcpTaskDataCleaner); ok {
		if _, err := eventBus.Subscribe(events.TaskDeleted, func(ctx context.Context, event *bus.Event) error {
			taskID, sessionIDs := mcpTaskDeletionData(event)
			if taskID == "" {
				return nil
			}
			if err := cleaner.DeleteMCPTaskData(ctx, taskID, sessionIDs); err != nil {
				return fmt.Errorf("delete MCP task data: %w", err)
			}
			return nil
		}); err != nil {
			log.Error("failed to subscribe to MCP task deletion cleanup", zap.Error(err))
		}
	}
	if cleaner, ok := repo.(mcpWorkspaceDataCleaner); ok {
		if _, err := eventBus.Subscribe(events.WorkspaceDeleted, func(ctx context.Context, event *bus.Event) error {
			workspaceID := mcpEventString(event, "id")
			if workspaceID == "" {
				return nil
			}
			if err := cleaner.DeleteMCPWorkspaceData(ctx, workspaceID); err != nil {
				return fmt.Errorf("delete MCP workspace data: %w", err)
			}
			return nil
		}); err != nil {
			log.Error("failed to subscribe to MCP workspace deletion cleanup", zap.Error(err))
		}
	}
}

func mcpTaskDeletionData(event *bus.Event) (string, []string) {
	taskID := mcpEventString(event, "task_id")
	if event == nil {
		return taskID, nil
	}
	data, ok := event.Data.(map[string]interface{})
	if !ok {
		return taskID, nil
	}
	return taskID, mcpEventStrings(data["mcp_session_ids"])
}

func mcpEventString(event *bus.Event, key string) string {
	if event == nil {
		return ""
	}
	data, ok := event.Data.(map[string]interface{})
	if !ok {
		return ""
	}
	value, _ := data[key].(string)
	return strings.TrimSpace(value)
}

func mcpEventStrings(value interface{}) []string {
	var values []string
	switch typed := value.(type) {
	case []string:
		values = typed
	case []interface{}:
		values = make([]string, 0, len(typed))
		for _, item := range typed {
			if value, ok := item.(string); ok {
				values = append(values, value)
			}
		}
	default:
		return nil
	}
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

type legacyMCPWorkspaceSource interface {
	ListWorkspaces(context.Context) ([]*models.Workspace, error)
}

type legacyMCPWorkspaceLister struct {
	source   legacyMCPWorkspaceSource
	profiles settingsstore.Repository
}

func (l legacyMCPWorkspaceLister) ListMCPProfileWorkspaces(ctx context.Context, profileID string) ([]string, error) {
	if l.profiles != nil {
		profile, err := l.profiles.GetAgentProfile(ctx, profileID)
		if err != nil {
			return nil, err
		}
		if profile != nil && strings.TrimSpace(profile.WorkspaceID) != "" {
			return []string{profile.WorkspaceID}, nil
		}
	}
	workspaces, err := l.source.ListWorkspaces(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(workspaces))
	for _, workspace := range workspaces {
		if workspace != nil && strings.TrimSpace(workspace.ID) != "" {
			ids = append(ids, workspace.ID)
		}
	}
	return ids, nil
}

func importLegacyMCPProfiles(
	ctx context.Context,
	log *logger.Logger,
	agentSettingsRepo settingsstore.Repository,
	workspaceSource legacyMCPWorkspaceSource,
	mcpService *mcpconfig.Service,
) {
	if workspaceSource == nil || mcpService == nil {
		return
	}
	importer, ok := newLegacyMCPImporter(agentSettingsRepo, workspaceSource, mcpService)
	if !ok {
		return
	}
	agents, err := agentSettingsRepo.ListAgents(ctx)
	if err != nil {
		log.Warn("failed to list agents for legacy MCP import", zap.Error(err))
		return
	}
	for _, agent := range agents {
		if agent == nil || strings.TrimSpace(agent.ID) == "" {
			continue
		}
		importLegacyMCPAgentProfiles(ctx, log, agentSettingsRepo, mcpService, importer, agent.ID)
	}
}

func newLegacyMCPImporter(
	agentSettingsRepo settingsstore.Repository,
	workspaceSource legacyMCPWorkspaceSource,
	mcpService *mcpconfig.Service,
) (*mcpconfig.LegacyImporter, bool) {
	catalogRepo, catalogOK := agentSettingsRepo.(mcpconfig.CatalogRepository)
	selectionRepo, selectionOK := agentSettingsRepo.(mcpconfig.SelectionRepository)
	if !catalogOK || !selectionOK {
		return nil, false
	}
	catalog := mcpconfig.NewCatalogService(catalogRepo)
	catalog.SetSelectionRepository(selectionRepo)
	selections := mcpconfig.NewSelectionService(selectionRepo, catalogRepo)
	var states mcpconfig.LegacyImportStateRepository
	if stateRepo, ok := agentSettingsRepo.(mcpconfig.LegacyImportStateRepository); ok {
		states = stateRepo
	}
	return mcpconfig.NewLegacyImporter(
		mcpService,
		legacyMCPWorkspaceLister{source: workspaceSource, profiles: agentSettingsRepo},
		catalog,
		selections,
		states,
	), true
}

func importLegacyMCPAgentProfiles(
	ctx context.Context,
	log *logger.Logger,
	agentSettingsRepo settingsstore.Repository,
	mcpService *mcpconfig.Service,
	importer *mcpconfig.LegacyImporter,
	agentID string,
) {
	profiles, err := agentSettingsRepo.ListAgentProfiles(ctx, agentID)
	if err != nil {
		log.Warn("failed to list agent profiles for legacy MCP import",
			zap.String("agent_id", agentID), zap.Error(err))
		return
	}
	for _, profile := range profiles {
		if profile == nil || strings.TrimSpace(profile.ID) == "" {
			continue
		}
		if shouldSkipLegacyMCPProfile(ctx, log, mcpService, profile.ID) {
			continue
		}
		if _, err := importer.ImportProfile(ctx, profile.ID); err != nil {
			log.Warn("legacy MCP import requires attention",
				zap.String("profile_id", profile.ID), zap.Error(err))
		}
	}
}

func shouldSkipLegacyMCPProfile(
	ctx context.Context,
	log *logger.Logger,
	mcpService *mcpconfig.Service,
	profileID string,
) bool {
	if _, err := mcpService.GetConfigByProfileID(ctx, profileID); err == nil {
		return false
	} else if errors.Is(err, mcpconfig.ErrAgentMcpUnsupported) {
		return true
	} else {
		log.Warn("failed to read legacy MCP profile",
			zap.String("profile_id", profileID), zap.Error(err))
		return true
	}
}

func configureMCPResolver(
	lifecycleMgr *lifecycle.Manager,
	agentSettingsRepo settingsstore.Repository,
	mcpService *mcpconfig.Service,
	secretStore secrets.SecretStore,
) {
	catalogRepo, ok := agentSettingsRepo.(mcpconfig.CatalogRepository)
	if !ok {
		return
	}
	selectionRepo, ok := agentSettingsRepo.(mcpconfig.SelectionRepository)
	if !ok {
		return
	}
	mcpResolver := mcpconfig.NewResolver(catalogRepo, selectionRepo)
	var importStates mcpconfig.LegacyImportStateReader
	if stateRepo, ok := agentSettingsRepo.(mcpconfig.LegacyImportStateReader); ok {
		importStates = stateRepo
	}
	mcpResolver.SetLegacyProvider(mcpService, importStates)
	if secretStore != nil {
		mcpResolver.SetSecretResolver(lifecycleMgr.ResolveMCPSecret)
	}
	lifecycleMgr.SetMCPResolver(mcpResolver)
}

func credentialFilePath(cfg *config.Config) string {
	if cfg != nil {
		return strings.TrimSpace(cfg.Credentials.File)
	}
	return strings.TrimSpace(os.Getenv("KANDEV_CREDENTIALS_FILE"))
}

// copilotAppGrantResolverAdapter exposes the GitHub service resolver to the
// lifecycle launch boundary.
type copilotAppGrantResolverAdapter struct {
	github *github.Service
}

func (a copilotAppGrantResolverAdapter) ResolveCopilotAppGrant(
	ctx context.Context,
	req lifecycle.CopilotAppGrantRequest,
) (lifecycle.CopilotAppGrantToken, error) {
	access, err := a.github.ResolveCopilotAppGrant(ctx, github.CopilotAppGrantResolveRequest{
		ActorUserID:      req.ActorUserID,
		WorkspaceID:      req.WorkspaceID,
		GrantID:          req.GrantID,
		Purpose:          "copilot",
		TaskID:           req.TaskID,
		SessionID:        req.SessionID,
		ExecutionID:      req.ExecutionID,
		RejectedRevision: req.RejectedRevision,
	})
	if err != nil {
		return lifecycle.CopilotAppGrantToken{}, err
	}
	return lifecycle.CopilotAppGrantToken{AccessToken: access.AccessToken, Revision: access.Revision}, nil
}

func (a copilotAppGrantResolverAdapter) RejectCopilotAppGrant(
	ctx context.Context,
	req lifecycle.CopilotAppGrantRequest,
) error {
	return a.github.RejectCopilotAppGrant(ctx, github.CopilotAppGrantResolveRequest{
		ActorUserID:      req.ActorUserID,
		WorkspaceID:      req.WorkspaceID,
		GrantID:          req.GrantID,
		Purpose:          "copilot",
		TaskID:           req.TaskID,
		SessionID:        req.SessionID,
		ExecutionID:      req.ExecutionID,
		RejectedRevision: req.RejectedRevision,
	})
}
