// Package backendapp runs the Kandev backend server.
//
//revive:disable:file-length-limit
package backendapp

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	runsmodels "github.com/kandev/kandev/internal/runs/models"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/hostnames"
	authhttpmw "github.com/kandev/kandev/internal/auth/httpmw"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/automation"
	"github.com/kandev/kandev/internal/common/httpmw"
	"github.com/kandev/kandev/internal/entityrefs"
	"github.com/kandev/kandev/internal/executors/policy"
	"github.com/kandev/kandev/internal/org"
	"github.com/kandev/kandev/internal/persistence/requiredstores"
	"go.uber.org/zap"

	// Common packages
	"github.com/kandev/kandev/internal/backendapp/ownershiplock"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/subproc"
	"github.com/kandev/kandev/internal/profiles"
	"github.com/kandev/kandev/internal/startup"
	taskchanges "github.com/kandev/kandev/internal/task/changes"
	"github.com/kandev/kandev/internal/task/deliveryretention"
	"github.com/kandev/kandev/internal/task/inventoryrepair"

	// Event bus
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"

	// SSH executor reachability poller
	reachabilitypkg "github.com/kandev/kandev/internal/executors/reachability"

	// GitHub integration
	githubpkg "github.com/kandev/kandev/internal/github"
	gitlabpkg "github.com/kandev/kandev/internal/gitlab"

	// JIRA integration
	jirapkg "github.com/kandev/kandev/internal/jira"
	linearpkg "github.com/kandev/kandev/internal/linear"
	"github.com/kandev/kandev/internal/promptsync"
	sentrypkg "github.com/kandev/kandev/internal/sentry"
	workflowsyncpkg "github.com/kandev/kandev/internal/workflowsync"

	// Agent infrastructure
	"github.com/kandev/kandev/internal/agent/hostutility"
	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/kandev/kandev/internal/agent/registry"
	runtimeapi "github.com/kandev/kandev/internal/agent/runtime"
	agentctlclient "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	runtimeskill "github.com/kandev/kandev/internal/agent/runtime/lifecycle/skill"
	agentsettingscontroller "github.com/kandev/kandev/internal/agent/settings/controller"
	settingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	agentctltracing "github.com/kandev/kandev/internal/agentctl/tracing"
	llmproxytypes "github.com/kandev/kandev/internal/agentctl/types/llmproxy"
	mcpscope "github.com/kandev/kandev/internal/mcp/scope"
	"github.com/kandev/kandev/internal/utility/profilebinding"

	// WebSocket gateway
	gateways "github.com/kandev/kandev/internal/gateway/websocket"

	editorcontroller "github.com/kandev/kandev/internal/editors/controller"
	notificationcontroller "github.com/kandev/kandev/internal/notifications/controller"
	promptcontroller "github.com/kandev/kandev/internal/prompts/controller"
	promptservice "github.com/kandev/kandev/internal/prompts/service"
	usercontroller "github.com/kandev/kandev/internal/user/controller"
	userservice "github.com/kandev/kandev/internal/user/service"
	userstore "github.com/kandev/kandev/internal/user/store"
	utilitycontroller "github.com/kandev/kandev/internal/utility/controller"

	// Orchestrator
	"github.com/kandev/kandev/internal/office/configloader"
	officeservice "github.com/kandev/kandev/internal/office/service"
	"github.com/kandev/kandev/internal/orchestrator"

	// Office feature packages
	office "github.com/kandev/kandev/internal/office"
	officeagents "github.com/kandev/kandev/internal/office/agents"
	officeapprovals "github.com/kandev/kandev/internal/office/approvals"
	officechannels "github.com/kandev/kandev/internal/office/channels"
	officeconfig "github.com/kandev/kandev/internal/office/config"
	officeconfigsync "github.com/kandev/kandev/internal/office/configsync"
	officecosts "github.com/kandev/kandev/internal/office/costs"
	officemodelsdev "github.com/kandev/kandev/internal/office/costs/modelsdev"
	officedashboard "github.com/kandev/kandev/internal/office/dashboard"
	officeinfra "github.com/kandev/kandev/internal/office/infra"
	officelabels "github.com/kandev/kandev/internal/office/labels"
	officemodels "github.com/kandev/kandev/internal/office/models"
	officeonboarding "github.com/kandev/kandev/internal/office/onboarding"
	officepause "github.com/kandev/kandev/internal/office/pause"
	officeprojects "github.com/kandev/kandev/internal/office/projects"
	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/kandev/kandev/internal/office/retention"
	officeroutines "github.com/kandev/kandev/internal/office/routines"
	"github.com/kandev/kandev/internal/office/routing"
	officescheduler "github.com/kandev/kandev/internal/office/scheduler"
	officeshared "github.com/kandev/kandev/internal/office/shared"
	officeskills "github.com/kandev/kandev/internal/office/skills"
	officewakeup "github.com/kandev/kandev/internal/office/wakeup"
	orchexecutor "github.com/kandev/kandev/internal/orchestrator/executor"

	// Runs queue (Phase 3 of task-model-unification)
	runssqlite "github.com/kandev/kandev/internal/runs/repository/sqlite"
	runsscheduler "github.com/kandev/kandev/internal/runs/scheduler"
	runsservice "github.com/kandev/kandev/internal/runs/service"
	schedulercron "github.com/kandev/kandev/internal/scheduler/cron"

	// Workflow engine adapters (Phase 3.2 of task-model-unification)
	officeengineadapters "github.com/kandev/kandev/internal/office/engine_adapters"
	officeenginedispatcher "github.com/kandev/kandev/internal/office/engine_dispatcher"
	workflowadapters "github.com/kandev/kandev/internal/workflow/adapters"
	workflowengine "github.com/kandev/kandev/internal/workflow/engine"

	taskhandlers "github.com/kandev/kandev/internal/task/handlers"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	repoerrors "github.com/kandev/kandev/internal/task/repository/repoerrors"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
	workflowservice "github.com/kandev/kandev/internal/workflow/service"
	"github.com/kandev/kandev/internal/workflow/stepevents"

	// Repository cloning
	"github.com/kandev/kandev/internal/repoclone"
	"github.com/kandev/kandev/internal/runtimeflags"

	// Secrets
	"github.com/kandev/kandev/internal/secrets"

	// System pages (status / database / backups / logs / updates / about)
	systemsvc "github.com/kandev/kandev/internal/system"
	systeminfo "github.com/kandev/kandev/internal/system/info"
	"github.com/kandev/kandev/internal/system/metrics"
	"github.com/kandev/kandev/internal/system/sessioncapacity"
	storagepkg "github.com/kandev/kandev/internal/system/storage"
	"github.com/kandev/kandev/internal/system/storage/tempartifacts"
	systemtaskmemory "github.com/kandev/kandev/internal/system/taskmemory"

	// Database
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/delivery"

	"github.com/kandev/kandev/internal/common/ports"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// Build-time variables are set by cmd/kandev before Run is called. Defaults
// apply when running un-stamped builds.
var (
	Version   = "dev"
	Commit    = "unknown"
	BuildTime = "unknown"
)

// BuildInfo contains build metadata injected into the top-level command.
type BuildInfo struct {
	Version   string
	Commit    string
	BuildTime string
}

type backendFlags struct {
	Port     int
	LogLevel string
	Help     bool
	Version  bool
}

// parseBackendFlags parses the `kandev __backend` command-line flags into a
// backendFlags struct, returning the parsed flags, a usage printer, and any
// parse error.
func parseBackendFlags(args []string) (backendFlags, func(), error) {
	flags := flag.NewFlagSet("kandev __backend", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	out := backendFlags{}
	flags.IntVar(&out.Port, "port", 0, fmt.Sprintf("HTTP server port (default: %d)", ports.Backend))
	flags.StringVar(&out.LogLevel, "log-level", "", "Log level: debug, info, warn, error")
	flags.BoolVar(&out.Help, "help", false, "Show help message")
	flags.BoolVar(&out.Version, versionFieldKey, false, "Show version information")
	flags.Usage = func() {
		_, _ = fmt.Fprintf(flags.Output(), "Usage: kandev __backend [options]\n\n")
		_, _ = fmt.Fprintf(flags.Output(), "Kandev backend server. This mode is normally started by the launcher.\n\n")
		_, _ = fmt.Fprintf(flags.Output(), "Options:\n")
		flags.PrintDefaults()
	}
	return out, flags.Usage, flags.Parse(args)
}

// ready is the readiness flag consulted by the GET /ready handler. Until it
// flips true, /ready returns 503 — so callers polling for readiness
// (Playwright fixtures, container orchestrators, manual curl loops) keep
// waiting instead of racing ahead of route registration. GET /health is a
// liveness probe and is unaffected by this flag: it answers 200 as soon as
// the listener is bound (see bindBootstrapListeners), because the launcher's
// healthcheck must succeed regardless of startup progress — making it depend
// on readiness would bring back the crash loop docs/specs/startup-listener-
// before-recovery/spec.md exists to fix. startGatewayAndServe flips this flag
// before swapping the bootstrap handler for the fully wired router (in that
// order — see the comment at the call site), so a request racing the swap
// never observes the real router with ready still false.
var ready atomic.Bool

// Run contains all startup logic and returns 0 on success or 1 on fatal error.
// Deferred cleanup is registered here so it always executes before Run returns.
func Run(args []string, build BuildInfo) int {
	setBuildInfo(build)
	ready.Store(false)

	parsedFlags, usage, err := parseBackendFlags(args)
	if err != nil {
		return 1
	}
	if parsedFlags.Help {
		usage()
		return 0
	}
	if parsedFlags.Version {
		fmt.Printf("kandev version %s (commit %s, built %s)\n", Version, Commit, BuildTime)
		return 0
	}

	// 1. Load configuration
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load configuration: %v\n", err)
		return 1
	}
	if _, _, err := profiles.ApplyProfile(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to apply profile defaults: %v\n", err)
		return 1
	}
	constants.ApplyPreparationTimeout(cfg.Tasks.PreparationTimeout)
	subproc.ConfigureCaps(cfg.Limits.GHMaxConcurrent, cfg.Limits.GitMaxConcurrent)

	// Apply command-line flag overrides (flags take precedence over config/env)
	if parsedFlags.Port > 0 {
		cfg.Server.Port = parsedFlags.Port
	}
	if parsedFlags.LogLevel != "" {
		cfg.Logging.Level = parsedFlags.LogLevel
	}
	agentctltracing.ConfigureEndpoint(cfg.Observability.OTLPEndpoint)

	// Acquire runtime-state ownership before any shared-state initialization.
	// The lock remains held through logger and service cleanup, so a second
	// backend cannot reconcile or migrate the live home before its bind fails.
	owner, err := acquireRuntimeStateOwnership(cfg)
	if err != nil {
		if errors.Is(err, inventoryrepair.ErrRepairPending) {
			fmt.Fprintf(os.Stderr, "Backend startup refused: %v\n", err)
			return 1
		}
		writeDesktopStartupConflictMarker(os.Stderr, cfg, err)
		fmt.Fprintf(os.Stderr,
			"Failed to acquire backend runtime-state ownership: %v; use a separate KANDEV_HOME_DIR for an intentional second instance\n",
			err)
		return 1
	}
	defer func() {
		if closeErr := owner.Close(); closeErr != nil {
			fmt.Fprintf(os.Stderr, "Failed to release backend runtime-state ownership: %v\n", closeErr)
		}
	}()

	// Initialize logger only after runtime-state ownership is secured.
	log, err := logger.NewBackendLogger(logger.BackendLoggingConfig{
		HomeDir:      cfg.ResolvedHomeDir(),
		Level:        cfg.Logging.Level,
		Format:       cfg.Logging.Format,
		ConsoleLevel: os.Getenv("KANDEV_CONSOLE_LOG_LEVEL"),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		return 1
	}

	cleanups := make([]func() error, 0)
	cleanupsRan := false
	runCleanups := func() {
		if cleanupsRan {
			return
		}
		cleanupsRan = true
		for i := len(cleanups) - 1; i >= 0; i-- {
			if cleanups[i] == nil {
				continue
			}
			if err := cleanups[i](); err != nil {
				log.Warn("cleanup failed", zap.Error(err))
			}
		}
	}
	defer func() {
		runCleanups()
		_ = log.Close()
	}()
	logger.SetDefault(log)

	log.Info("Starting Kandev (unified mode)...",
		zap.String("db_path", cfg.Database.Path),
	)

	if !run(cfg, log, &cleanups, runCleanups) {
		return 1
	}
	return 0
}

// acquireRuntimeStateOwnership acquires the advisory ownership lock over the
// backend's runtime state (home dir and database), preventing a second backend
// instance from acting on the same state.
func acquireRuntimeStateOwnership(cfg *config.Config) (*ownershiplock.Owner, error) {
	targets, err := ownershiplock.Targets(cfg.ResolvedHomeDir(), cfg.Database.Driver, cfg.Database.Path)
	if err != nil {
		return nil, fmt.Errorf("resolve backend runtime-state ownership: %w", err)
	}
	owner, err := ownershiplock.Acquire(targets)
	if err != nil {
		return nil, err
	}
	if err := inventoryrepair.CheckPendingTargets(targets); err != nil {
		return nil, errors.Join(err, owner.Close())
	}
	return owner, nil
}

// setBuildInfo stamps the package-level build variables with the provided
// build metadata, skipping fields that were not populated.
func setBuildInfo(build BuildInfo) {
	if build.Version != "" {
		Version = build.Version
	}
	if build.Commit != "" {
		Commit = build.Commit
	}
	if build.BuildTime != "" {
		BuildTime = build.BuildTime
	}
}

// run initializes all services and runs the server. Returns false on fatal startup error.
func run(cfg *config.Config, log *logger.Logger, cleanups *[]func() error, runCleanups func()) bool {
	addCleanup := func(fn func() error) { *cleanups = append(*cleanups, fn) }

	// 3. Create context with cancellation
	ctx, cancel := context.WithCancel(context.Background())
	addCleanup(func() error { cancel(); return nil })

	return runWithBootstrap(ctx, cfg, log, func(ctx context.Context) bool {
		return initializeApplication(ctx, cfg, log, addCleanup, runCleanups)
	})
}

func initializeApplication(ctx context.Context, cfg *config.Config, log *logger.Logger,
	addCleanup func(func() error), runCleanups func()) bool {
	// Initialize the event bus only after the liveness listener is available.
	eventBusProvider, cleanup, err := events.Provide(cfg, log)
	if err != nil {
		log.Error("Failed to initialize event bus", zap.Error(err))
		return false
	}
	addCleanup(cleanup)
	eventBus := eventBusProvider.Bus

	return startServices(ctx, cfg, log, addCleanup, eventBus, runCleanups, workerCancelFromContext(ctx))
}

func startTaskBackgroundWorkers(ctx context.Context, taskSvc *taskservice.Service, stallDetectionThreshold time.Duration) {
	startup.AfterReady(ctx, func() { taskSvc.StartAutoArchiveLoop(ctx) })
	taskSvc.SetStallDetectionThreshold(stallDetectionThreshold)
	startup.AfterReady(ctx, func() { taskSvc.StartSessionReconciliationLoop(ctx) })
}

// applyStartupRuntimeFlags resolves persisted runtime-flag overrides and
// applies them to the config, returning false if resolution fails. It is a
// no-op when no runtime-flag repository is configured.
func applyStartupRuntimeFlags(ctx context.Context, cfg *config.Config, repos *Repositories, log *logger.Logger) bool {
	if repos.RuntimeFlags != nil {
		svc := runtimeflags.NewService(repos.RuntimeFlags, runtimeflags.OptionsFromConfig(cfg))
		states, err := svc.ListStates(ctx)
		if err != nil {
			if log != nil {
				log.Error("Failed to resolve runtime flag overrides", zap.Error(err))
			}
			return false
		}
		runtimeflags.ApplyStatesToConfig(cfg, states)
	}
	// Resolve the four coordinator compatibility bits into one cumulative
	// level before any service, route, tool, job, or feature boot data reads
	// them. Mixed persisted bits never grant a higher level than their prefix.
	runtimeflags.NormalizeCoordinatorFeatures(&cfg.Features)
	return true
}

const featurePairRecovery = "Block remote access before restarting. Temporarily set KANDEV_FEATURES_MULTI_TENANCY=false " +
	"and unset KANDEV_FEATURES_AUTH. Enable Authentication & users in Settings > System > Feature Toggles, " +
	"restart and verify sign-in. Restore the Organizations setting, restart and verify sign-in before reopening access."

// validateResolvedFeaturePair refuses organizations without authentication
// after every source has been resolved. Booting would create a tenant boundary
// with no identity behind it, so the process stops before serving or migrating.
func validateResolvedFeaturePair(cfg *config.Config, log *logger.Logger) bool {
	err := org.ValidateStartup(cfg.Features.MultiTenancy, cfg.Features.Auth)
	if err == nil {
		return true
	}
	if log != nil {
		log.Error("Invalid feature configuration: Organizations require Authentication & users",
			zap.Bool("features.multiTenancy", cfg.Features.MultiTenancy),
			zap.Bool("features.auth", cfg.Features.Auth),
			zap.String("recovery", featurePairRecovery),
			zap.Error(err))
	}
	return false
}

// startServices initializes task-level services and all downstream infrastructure.
func startServices( //nolint:cyclop
	ctx context.Context,
	cfg *config.Config,
	log *logger.Logger,
	addCleanup func(func() error),
	eventBus bus.EventBus,
	runCleanups func(),
	cancelWorkers context.CancelFunc,
) bool {
	// ============================================
	// TASK SERVICE
	// ============================================
	log.Info("Initializing Task Service...")

	// Capture the configured defaults before repository construction resolves
	// persisted overrides onto cfg; the running flag service compares against
	// these defaults to report restart-required changes.
	runtimeFlagDefaults := runtimeflags.OptionsFromConfig(cfg).DefaultValues
	dbPool, repos, repoCleanups, err := provideRepositories(ctx, cfg, log, Version)
	if err != nil {
		log.Error("Failed to initialize repositories", zap.Error(err), zap.String("phase", string(startup.FromContext(ctx).Snapshot().Phase)))
		return false
	}
	for _, c := range repoCleanups {
		addCleanup(c)
	}

	executionPolicy, err := policy.Load(ctx, repos.SystemSettings, cfg.Executors.DisabledTypes)
	if err != nil {
		log.Error("Failed to load executor policy", zap.Error(err))
		return false
	}

	agentRegistry, _, err := registry.Provide(log, cfg.Features.CodexAppServer)
	if err != nil {
		log.Error("Failed to initialize agent registry", zap.Error(err))
		return false
	}

	agentRegistry.SetExecutionPolicy(executionPolicy)
	services, agentSettingsController, err := provideServices(ctx, cfg, log, repos, dbPool, eventBus, agentRegistry, Version)
	if err != nil {
		log.Error("Failed to initialize services", zap.Error(err))
		return false
	}
	if dbPool != nil && dbPool.Writer() != nil && dbPool.Writer().DriverName() == "sqlite3" {
		services.TurnHistoryStore = taskchanges.NewGitHistoryStore(filepath.Join(cfg.ResolvedDataDir(), "turn-history"), nil)
	}
	services.TurnHistory = taskchanges.NewHistoryService(repos.Task, services.TurnHistoryStore, nil)
	if services.PluginsCleanup != nil {
		addCleanup(services.PluginsCleanup)
	}
	agentRegistry.SetManagedRuntimeSelectionStore(services.ManagedRuntimeSelections)
	if services.Workflow != nil {
		addCleanup(services.Workflow.Close)
	}
	if services.GitLabCleanup != nil {
		addCleanup(services.GitLabCleanup)
	}
	services.ExecutionPolicy = executionPolicy
	agentSettingsController.SetExecutionPolicy(executionPolicy)
	services.RuntimeFlags = runtimeflags.NewService(
		repos.RuntimeFlags,
		runtimeflags.RuntimeOptionsFromAppliedConfig(runtimeFlagDefaults, cfg),
	)
	log.Info("Task Service initialized")

	services.Auth, err = provideAuthService(ctx, cfg, dbPool, repos, log)
	if err != nil {
		log.Error("Failed to initialize auth service", zap.Error(err))
		return false
	}
	warnIfExposedWithoutAuth(cfg, services.Auth, log)
	taskservice.SetTenancyEnforced(cfg.Features.MultiTenancy)
	if services.Org != nil && services.Org.Enabled() {
		services.Auth.SetAdminCreatedHook(services.Org.ClaimSetupAdmin)
		services.Org.SetFirstAdminCreator(services.Auth.CreateUserInOrg)
		// Workspace fan-out needs to know which organization a user belongs
		// to, so an org-visible workspace reaches its own org only.
		services.Task.SetUserOrgResolver(func(ctx context.Context, userID string) (string, error) {
			user, err := repos.UserAccounts.GetUser(ctx, userID)
			if err != nil || user == nil {
				return "", err
			}
			return user.OrgID, nil
		})
	}
	if services.Org != nil && services.Org.Enabled() {
		// A suspended organization fails every session and token closed, which
		// is what makes suspension a real lever rather than a label. An
		// unreadable status is unavailable rather than invalid: the credential
		// may still be valid once the organization store recovers.
		services.Auth.SetOrgStatusChecker(organizationStatusChecker(services.Org))
	}
	hostnameStore := repos.HostnameCache
	if hostnameStore == nil {
		log.Error("Failed to initialize session hostname cache: required store is unavailable")
		return false
	}
	hostnameResolver := hostnames.NewResolver(
		hostnameStore,
		func(settingsCtx context.Context, userID string) (bool, error) {
			settings, err := repos.User.GetUserSettings(settingsCtx, userID)
			if err != nil {
				return false, err
			}
			return settings.ResolveSessionHostnames, nil
		},
		services.Auth.SessionIPs,
		eventBus,
		log,
	)
	startup.AfterReady(ctx, func() { hostnameResolver.Start(ctx) })
	addCleanup(hostnameResolver.Close)
	hostnameSettingsSubscription, err := eventBus.QueueSubscribe(
		events.UserSettingsUpdated,
		"session-hostname-resolver",
		hostnameResolver.HandleUserSettingsUpdated,
	)
	if err != nil {
		log.Error("Failed to subscribe session hostname resolver to user settings", zap.Error(err))
		return false
	}
	addCleanup(hostnameSettingsSubscription.Unsubscribe)
	services.SessionHostnameResolver = hostnameResolver

	if err := runInitialAgentSetup(ctx, services.User, agentSettingsController, log); err != nil {
		// Agent registry seeding is a hard prerequisite for every
		// HTTP surface that lists or operates on agents — including
		// the e2e harness, the office onboarding wizard, and the
		// task-create dialog. Letting startup continue with an empty
		// registry produces silent flakes that look like "no agent
		// profile available" with no log trail at the failure site.
		// Fail loudly so the cause shows up in the backend log
		// instead of cascading into downstream UI confusion.
		log.Error("Failed to run initial agent setup — aborting startup", zap.Error(err))
		return false
	}
	log.Info("ACP messages will be stored as comments")

	taskMemoryEnvironment := systemtaskmemory.ReadEnvironment()
	taskMemoryPool := systemtaskmemory.NewPlatformPool()
	if taskMemoryEnvironment.BrowserTest {
		taskMemoryPool = systemtaskmemory.NewUnavailablePool()
	}
	if repos.SystemSettings == nil {
		log.Error("Failed to initialize task memory settings: system settings store is unavailable")
		return false
	}
	taskMemorySvc := systemtaskmemory.NewService(
		systemtaskmemory.NewStore(repos.SystemSettings), taskMemoryPool, taskMemoryEnvironment, log,
	)
	loadTaskMemoryStartup(ctx, taskMemorySvc, log)
	services.TaskMemory = taskMemorySvc

	// ============================================
	// STARTUP RECOVERY GUARD (AC-EXECUTORS-SURVIVAL-002.8)
	// ============================================
	// Read the live standalone recovery-inventory records and take a guard
	// for every session they name (except a confirmed passthrough one)
	// before contacting any control server -- including the adoption attempt
	// provideAgentctlLauncher makes just below. Deferring this until the
	// lifecycle manager's own Start() runs would be too late: adoption is
	// this backend's first control-server contact, and design 02 "Startup"
	// step 3 must precede step 4.
	startupRecoveryGuard := lifecycle.TakeStartupRecoveryGuards(
		ctx, repos.Task, passthroughLookupFromSessionProvider(services.Task), log)

	// ============================================
	// AGENTCTL LAUNCHER (for standalone mode)
	// ============================================
	agentRuntimeAvailability := agentctlclient.NewRuntimeOwner(eventBus, log, systeminfo.NewBootID())
	addCleanup(func() error {
		agentRuntimeAvailability.Stop()
		return nil
	})
	agentRuntimeRecovery := agentctlclient.NewRecoveryCoordinator(
		agentRuntimeAvailability,
		func(attemptCtx context.Context, onRuntimeLoss agentctlclient.RuntimeLossHandler) error {
			replacementConfig := *cfg
			replacementConfig.Agent = cfg.Agent
			result, err := provideAgentctlLauncher(attemptCtx, &replacementConfig, log,
				agentRuntimeAvailability, repos.Task, repos.Secrets, agentctlProvisionOptions{
					onRuntimeLoss:        onRuntimeLoss,
					requireControlRecord: true,
					// attemptCtx is cancelled as soon as this attempt returns;
					// the replacement's renewal loop must outlive it.
					lifetimeCtx: ctx,
					taskMemory:  taskMemorySvc,
				})
			if err != nil {
				return err
			}
			if result == nil {
				return errors.New("runtime replacement did not return an adopted or launched server")
			}
			return nil
		},
		agentctlclient.RecoveryCoordinatorOptions{Logger: log},
	)
	addCleanup(func() error {
		agentRuntimeRecovery.Stop()
		return nil
	})
	onRuntimeLoss := func(epoch uint64, reason string, safeToReplace bool) {
		if !agentRuntimeRecovery.NotifyRuntimeLoss(epoch, reason, safeToReplace) {
			log.Debug("ignored agent runtime loss from a retired or stopping epoch",
				zap.Uint64("runtime_epoch", epoch), zap.String("reason", reason))
		}
	}
	agentctlResult, err := provideAgentctlLauncher(ctx, cfg, log, agentRuntimeAvailability, repos.Task, repos.Secrets,
		agentctlProvisionOptions{onRuntimeLoss: onRuntimeLoss, taskMemory: taskMemorySvc})
	if err != nil {
		log.Error("Failed to start agentctl subprocess", zap.Error(err))
		return false
	}
	var agentctlBinaryPath string
	var recoveryDeadlineStart time.Time
	var inheritedRecordScope lifecycle.InheritedRecordScope
	var peerCapabilities []string
	if agentctlResult != nil {
		defer func() {
			if r := recover(); r != nil {
				log.Error("panic recovered, stopping agentctl", zap.Any("panic", r))
				if stopErr := agentctlResult.cleanup(); stopErr != nil {
					log.Error("failed to stop agentctl on panic", zap.Error(stopErr))
				}
				panic(r)
			}
		}()

		// Capture the binary path so initOfficeServices can include it in the
		// ServiceOptions when constructing the office service.
		agentctlBinaryPath = agentctlResult.binaryPath
		recoveryDeadlineStart = agentctlResult.recoveryDeadlineStart
		inheritedRecordScope = agentctlResult.inheritedRecordScope
		peerCapabilities = append([]string(nil), agentctlResult.peerCapabilities...)
	}

	return startAgentInfrastructure(ctx, cfg, log, addCleanup, eventBus, agentRuntimeAvailability, agentRuntimeRecovery,
		dbPool, repos, services, agentSettingsController, agentRegistry, agentctlBinaryPath, recoveryDeadlineStart, inheritedRecordScope, peerCapabilities,
		startupRecoveryGuard, runCleanups, cancelWorkers)
}

func loadTaskMemoryStartup(ctx context.Context, svc *systemtaskmemory.Service, log *logger.Logger) {
	if err := svc.LoadStartup(ctx); err != nil {
		log.Warn("Failed to load task memory settings; continuing with task memory off", zap.Error(err))
	}
}

// startAgentInfrastructure initializes the agent lifecycle manager, worktree, orchestrator,
// gateway, and HTTP server.
//
//nolint:funlen // Moved legacy backend startup orchestration; split after launcher migration settles.
func startAgentInfrastructure(
	ctx context.Context,
	cfg *config.Config,
	log *logger.Logger,
	addCleanup func(func() error),
	eventBus bus.EventBus,
	agentRuntimeAvailability *agentctlclient.Availability,
	agentRuntimeRecovery *agentctlclient.RecoveryCoordinator,
	dbPool *db.Pool,
	repos *Repositories,
	services *Services,
	agentSettingsController *agentsettingscontroller.Controller,
	agentRegistry *registry.Registry,
	agentctlBinaryPath string,
	recoveryDeadlineStart time.Time,
	inheritedRecordScope lifecycle.InheritedRecordScope,
	peerCapabilities []string,
	startupRecoveryGuard *lifecycle.RecoveryGuard,
	runCleanups func(),
	cancelWorkers context.CancelFunc,
) bool {
	restoreCleanups := []func() error{repos.UsageHistoryStop}
	var databaseQuiesce func() error
	addRuntimeCleanup := func(fn func() error) func() error {
		if fn == nil {
			return nil
		}
		var stopOnce sync.Once
		var stopErr error
		stop := func() error {
			stopOnce.Do(func() { stopErr = fn() })
			return stopErr
		}
		addCleanup(stop)
		restoreCleanups = append(restoreCleanups, stop)
		return stop
	}
	if services.CredentialRefresh != nil {
		// Registered before the pollers so restore quiesce drains admitted
		// exchanges last, after every refresh producer has stopped.
		addRuntimeCleanup(func() error {
			closeCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			return services.CredentialRefresh.Close(closeCtx)
		})
	}
	userSecretStore := secrets.NewUserVisibleStore(repos.Secrets)
	mcpScopeResolver := mcpscope.NewResolver(
		repos.Task,
		services.Auth,
		func() bool { return services.Auth != nil && services.Auth.Mode() != auth.ModeDisabled },
		log,
	)
	if services.Coordinator != nil {
		mcpScopeResolver.SetCoordinatorLookup(services.Coordinator)
	}
	// ============================================
	// AGENT MANAGER
	// ============================================
	lifecycleMgr, err := provideLifecycleManager(
		ctx,
		cfg,
		agentRuntimeAvailability,
		log,
		eventBus,
		repos.AgentSettings,
		services.Task,
		agentRegistry,
		repos.Secrets,
		services.Task.TaskBaseBranches,
		services.Task.TaskComparisonTargets,
		services.ManagedRuntimeSelections,
		mcpScopeResolver.Scope,
		mcpScopeResolver.ScopePrincipal,
		recoveryDeadlineStart,
		inheritedRecordScope,
		peerCapabilities,
		services.Task,
		services.Task,
		services.Task,
		repos.Task,
		startupRecoveryGuard,
		managedSSHRuntime(services),
		services.Auth,
		services.TaskMemory,
	)
	if err != nil {
		log.Error("Failed to initialize agent manager", zap.Error(err))
		return false
	}
	if services.TaskMemory != nil {
		services.TaskMemory.SetOnChange(func() {
			lifecycleMgr.SetTaskMemoryRemote(services.TaskMemory.StartupRemoteEnabled())
		})
	}
	lifecycleMgr.SetExecutionPolicy(services.ExecutionPolicy)
	lifecycleMgr.SetAgentDeliveryRepository(repos.Task)
	lifecycleMgr.SetWakeupHoldStore(repos.Task)
	if services.GitHub != nil {
		lifecycleMgr.SetCopilotAppGrantResolver(copilotAppGrantResolverAdapter{github: services.GitHub})
	}
	if services.DynamicProfileResolver != nil {
		services.DynamicProfileResolver.SetModelProviderResolver(providerModelResolver(agentRegistry))
		lifecycleMgr.SetResourceCircuitKeyResolver(services.DynamicProfileResolver.ResourceCircuitKeyForProfile)
	}

	// ============================================
	// WORKTREE MANAGER
	// ============================================
	log.Info("Initializing Worktree Manager...")

	services.Task.SetSSHTaskDirReclaimer(newSSHTaskDirReclaimerAdapter(log, services.SSHConnections))
	worktreeMgr, worktreeCleanup, err := provideWorktreeManager(dbPool, cfg, log, lifecycleMgr, services.Task)
	if err != nil {
		log.Error("Failed to initialize worktree manager", zap.Error(err))
		return false
	}
	services.WorktreeMgr = worktreeMgr
	addRuntimeCleanup(worktreeCleanup)
	log.Info("Worktree Manager initialized",
		zap.Bool("enabled", cfg.Worktree.Enabled))

	liveBranchMaterializer := newBranchMaterializer(repos.Task, worktreeMgr, lifecycleMgr, log)
	services.Task.SetBranchMaterializer(liveBranchMaterializer)
	workspaceSourceMaterializer := newWorkspaceSourceMaterializer(repos.Task, worktreeMgr, lifecycleMgr, log)
	services.Task.SetWorkspaceSourceMaterializer(workspaceSourceMaterializer)
	services.Task.SetWorkspaceSourceRescanner(lifecycleMgr)
	services.Task.SetNestedWorkspaceExclusioner(worktreeMgr)
	services.Task.SetWorkspaceSourceProviderRefresher(newTaskMCPProviderRefresher(repos.Task, lifecycleMgr, log))
	services.Task.StartWorktreeAdoptionWorker(ctx)
	addRuntimeCleanup(func() error {
		services.Task.StopWorktreeAdoptionWorker()
		return nil
	})
	registerWorktreeAdoptionSubscriber(eventBus, services.Task, log)
	services.Task.SetAgentBaseBranchPusher(lifecycleMgr)
	services.Task.SetAgentComparisonTargetPusher(lifecycleMgr)
	services.Task.SetExecutorCapabilityProber(lifecycleMgr)
	services.Task.SetRepositoryCheckoutCredentialPolicy(func(ctx context.Context, workspaceID string) (bool, error) {
		if services.GitHub == nil {
			return false, nil
		}
		policy, err := services.GitHub.DescribeTaskGitCredentialPolicy(ctx, workspaceID)
		return policy.Mode == githubpkg.TaskGitCredentialsModeManaged, err
	})

	// Session/environment-scoped HTTP surfaces (shell, files, ports, vscode,
	// LSP, terminals) enforce per-user workspace scoping (opt-in auth). The
	// GetOrEnsure* execution paths run these checks internally; the vscode and
	// port reverse proxies (bare lookup + cache) call CheckSessionAccess at
	// the handler, and the SSR terminal-list routes call CheckTaskAccess /
	// CheckEnvironmentAccess / CheckTaskEnvironmentAccess in a route guard.
	wireLifecycleAccessCheckers(lifecycleMgr, services.Task)
	wireExternalAgentTokenAccess(services.Auth, services.Task)
	wireExecutorAdmission(services.Auth, services.Task, lifecycleMgr)
	// Automation credential checks use the same profile and repository readers
	// as lifecycle environment construction.
	lifecycleMgr.SetExecutorProfileReader(repos.Task)
	lifecycleMgr.SetLaunchEnvironmentRecordStore(repos.Task)
	services.LLMProxyBroker = wireLLMProxyBroker(
		lifecycleMgr.SetLLMProxyBroker, lifecycleMgr.VerifyLLMProxyGeneration,
		repos.Task, userSecretStore, cfg.LLMProxy, log,
	)
	if services.CredentialRefresh != nil && services.LLMProxyBroker != nil {
		services.CredentialRefresh.SetRecorder(services.LLMProxyBroker.Metrics())
	}
	if services.GitHub != nil {
		services.GitHub.SetExecutorContext(services.Task.PrepareAutonomousExecutor)
	}
	if services.GitLab != nil {
		services.GitLab.SetExecutorContext(services.Task.PrepareAutonomousExecutor)
	}
	if services.Jira != nil {
		services.Jira.SetExecutorContext(services.Task.PrepareAutonomousExecutor)
	}
	if services.Linear != nil {
		services.Linear.SetExecutorContext(services.Task.PrepareAutonomousExecutor)
	}
	if services.Sentry != nil {
		services.Sentry.SetExecutorContext(services.Task.PrepareAutonomousExecutor)
	}
	if services.Automation != nil {
		services.Automation.Service.SetExecutorContext(services.Task.PrepareAutonomousExecutor)
		credentialValidator := lifecycleAutomationCredentialValidator{
			manager: lifecycleMgr, service: services.Automation.Service,
			prepareCreator: services.Task.PrepareAutomationCredentialActorContext,
		}
		services.Automation.Service.SetCredentialValidator(credentialValidator)
		services.Automation.Service.SetPersonalCredentialBindingValidator(credentialValidator)
		lifecycleMgr.SetExecutionPrincipalRunVerifier(func(ctx context.Context, taskID, runID, userID string) error {
			return services.Automation.Service.VerifyExecutionPrincipal(ctx, taskID, runID, userID)
		})
		lifecycleMgr.SetAutomationCredentialBindingReader(lifecycleAutomationCredentialBindingReader{service: services.Automation.Service})
		credentialSecretStore, _ := userSecretStore.(automation.CredentialSecretStore)
		services.Automation.Service.SetWorkspaceCredentialGrantDependencies(
			func(ctx context.Context, workspaceID string) (string, error) {
				workspace, err := repos.Task.GetWorkspace(ctx, workspaceID)
				if err != nil || workspace == nil {
					return "", err
				}
				return workspace.OwnerID, nil
			}, repos.Task, credentialSecretStore,
			func(ctx context.Context, userID string) (context.Context, error) {
				return services.Task.ExecutorActorContext(ctx, userID)
			},
			func(ctx context.Context, workspaceID, creatorID, profileID string) error {
				return services.Task.PrepareAutomationCredentialActor(ctx, workspaceID, creatorID, profileID)
			},
		)
		services.Automation.Service.SetWorkspaceCredentialOwnerRevisionLookup(func(ctx context.Context, workspaceID string) (int64, error) {
			workspace, err := repos.Task.GetWorkspace(ctx, workspaceID)
			if err != nil {
				return 0, err
			}
			if workspace == nil {
				return 0, automation.ErrCredentialChoiceUnavailable
			}
			return workspace.OwnershipRevision, nil
		})
		services.Automation.Service.SetCredentialCreatorNameLookup(func(ctx context.Context, userID string) (string, error) {
			if services.Auth == nil {
				return "", nil
			}
			name, ok, err := services.Auth.UserDisplayName(ctx, userID)
			if err != nil || !ok {
				return "", err
			}
			return name, nil
		})
	}

	// TODO(task-model-unification Phase 2, ADR 0004): wire agentruntime.New(lifecycleMgr)
	// once a real consumer (workflow-engine / cron-driven trigger handlers) exists.
	// Allocating the facade in Phase 1 without a caller is dead code.

	// Lets user shell terminals export the executor profile's env vars, so the
	// terminal sees the same variables the agent subprocess and the repository
	// setup script get.
	lifecycleMgr.SetSessionSettingsSnapshotWriter(repos.Task)
	if services.Plugins != nil {
		lifecycleMgr.SetPluginExecutorProfileLoader(services.Task)
		lifecycleMgr.SetPluginRuntimeAPIURL(pluginRuntimeAPIURL(cfg))
		services.Plugins.SetExecutorProviderInventoryReader(repos.Task)
		pluginExecutor := lifecycle.NewPluginRemoteExecutor(services.Plugins, log)
		pluginExecutor.SetRecoveryDependencies(services.Task, repos.Task)
		lifecycleMgr.RegisterExecutorBackend(pluginExecutor)
		services.Plugins.SetExecutorProviderHostHandler(lifecycleMgr)
	}

	// Configure quick-chat workspace cleanup
	if homeDir := cfg.ResolvedHomeDir(); homeDir != "" {
		quickChatDir := filepath.Join(homeDir, "quick-chat")
		services.Task.SetQuickChatDir(quickChatDir)
		log.Info("Quick-chat workspace cleanup configured", zap.String("quick_chat_dir", quickChatDir))
	}

	// ============================================
	// REPO CLONER
	// ============================================
	repoCloner := repoclone.NewClonerWithProtocolResolver(repoclone.Config{
		BasePath: cfg.RepoClone.BasePath,
	}, repoclone.NewGitProtocolResolver(), cfg.ResolvedHomeDir(), log)
	if services.GitHub != nil || services.Plugins != nil {
		repoCloner.SetGitCredentialProvider(
			newRepositoryCloneCredentialProvider(services.GitHub, services.Plugins),
		)
	}
	services.Task.SetRemoteOriginBranchLister(repoCloner)
	if services.Plugins != nil {
		repoCloner.SetPluginInsecureHTTPPolicy(services.Plugins.AllowsInsecureHTTPForProvider)
		services.Task.SetPluginInsecureHTTPPolicy(services.Plugins.AllowsInsecureHTTPForProvider)
	}
	log.Info("Repository cloner configured",
		zap.String("base_path", cfg.RepoClone.BasePath))

	// Let the task service treat the cloner's base path as an implicit
	// allow-listed root. Without this, deploys that put the clone base
	// outside HOME (e.g. KANDEV_REPOCLONE_BASEPATH=/data/repos in a
	// container) fail the discoveryRoots() allow-list check and local
	// branch listing returns nothing.
	services.Task.SetRepoCloneLocation(repoCloner)

	// ============================================
	// ORCHESTRATOR
	// ============================================
	log.Info("Initializing Orchestrator...")

	sessionCapacityEnvironment := sessioncapacity.ReadEnvironment()
	services.capacityRetryClock = newE2ECapacityRetryClock()
	orchestratorSvc, msgCreator, err := provideOrchestrator(ctx, cfg, log, dbPool, eventBus, repos.Task, services.Task, services.TurnHistoryStore, services.Auth, services.User,
		lifecycleMgr, agentRegistry, services.Workflow, userSecretStore, repoCloner, services.Prompts, services.GitHub, services.GitCredentials,
		repos.SystemSettings, sessionCapacityEnvironment, services.capacityRetryClock, repos.RequiredStores)
	if err != nil {
		log.Error("Failed to initialize orchestrator", zap.Error(err))
		return false
	}
	orchestratorSvc.SetWorkflowRuleProfiles(repos.AgentSettings)
	services.Task.SetWorkflowMovePreflight(orchestratorSvc)
	services.EnvironmentSetup = newEnvironmentSetupService(
		cfg, services, repos, orchestratorSvc, lifecycleMgr, eventBus, userSecretStore, log,
	)
	orchestratorSvc.SetEnvironmentSetupReader(services.EnvironmentSetup)
	orchestratorSvc.SetAgentctlBinaryPath(agentctlBinaryPath)
	if services.Plugins != nil {
		services.Plugins.SetSSHCloneRecovery(orchestratorSvc.RecoverSSHCloneForAction)
		orchestratorSvc.SetPluginInsecureHTTPPolicy(services.Plugins.AllowsInsecureHTTPForProvider)
	}
	lifecycleMgr.SetLaunchPendingCheck(orchestratorSvc.IsAcceptedLaunchPending)
	// These queries distinguish successfully re-tracked executions from remote
	// owners whose guarded retry is still pending during startup reconciliation.
	orchestratorSvc.SetRetrackedSessionChecker(lifecycleMgr.WasSessionRetracked)
	orchestratorSvc.SetPendingRemoteRecoveryChecker(lifecycleMgr.HasPendingRemoteRecovery)
	lifecycleMgr.SetAbsentRemoteOwnerHandler(orchestratorSvc.SettleAbsentRemoteOwner)
	lifecycleMgr.SetRemoteRecoveryProgressListener(orchestratorSvc.RefreshRecoverySummary)
	orchestratorSvc.SetRouteActionHandler(dynamicRouteActionHandler(
		repos.Task,
		repos.AgentSettings,
		services.DynamicProfileResolver,
		orchestratorSvc.PersistDynamicCandidateSwitch,
		orchestratorSvc.LaunchDynamicRouteAction,
	))
	if services.DynamicProfileResolver != nil {
		services.DynamicProfileResolver.SetKeywordCredentialBindingResolver(keywordCredentialBindingResolver(lifecycleMgr, agentRegistry))
	}
	orchestratorSvc.SetProfileExecutionResolver(services.DynamicProfileResolver)

	// Wire the soft-deleted-profile pre-flight into the watcher dispatch.
	// Orphan watchers (their agent profile was soft-deleted by the
	// reconciler when its agent type left the registry) self-heal on the
	// next poll instead of looping on "profile not found" forever.
	orchestratorSvc.SetProfileLookup(&profileLookupAdapter{store: repos.AgentSettings})
	// Watcher dispatch self-heals a binding whose repository was soft-deleted
	// after the watch was configured, instead of creating an orphan task row.
	orchestratorSvc.SetRepositoryChecker(&repositoryLookupAdapter{svc: services.Task})
	if services.Coordinator != nil {
		orchestratorSvc.SetCoordinatorLookup(services.Coordinator)
		orchestratorSvc.SetCoordinatorStandingInstructionsReader(coordinatorStandingInstructionsReader(services.Coordinator, log))
	}

	// Wire the watcher-dependency enumerator into the agent settings
	// controller so the profile-delete UI can surface "this will also
	// disable N watchers" before the user confirms.
	agentSettingsController.SetWatcherDependencyChecker(&watcherDepsAdapter{
		linear: services.Linear,
		jira:   services.Jira,
		github: services.GitHub,
		log:    log,
	})
	agentSettingsController.SetUtilityDependencyChecker(&utilityDepsAdapter{svc: services.Utility, userSvc: services.User})
	agentSettingsController.SetRoutingTierDependencyChecker(&routingTierDepsAdapter{
		repo: repos.Office,
	})
	if services.DynamicProfileResolver != nil {
		agentSettingsController.SetAccountBlockReleaser(services.DynamicProfileResolver)
		agentSettingsController.SetRoutingCircuitReader(newRoutingCircuitReader(services.DynamicProfileResolver))
	}
	// An enabled automation is a standing instruction to launch against a
	// profile. Nothing is running, so it never reaches the active-session list,
	// but deleting the profile would leave the schedule firing into nothing —
	// quietly, hours later. Name them in the confirmation instead.
	if services.Automation != nil {
		agentSettingsController.SetAutomationDependencyChecker(&automationDepsAdapter{
			svc: services.Automation.Service,
		})
	}

	// Wire automation service into orchestrator for trigger-based task creation.
	// The service is constructed and wired here, but starts after the orchestrator
	// has subscribed to automation.triggered in startGatewayAndServe.
	// The Automation subsystem is independent of the Office feature flag — it
	// has its own cron scheduler, GitHub poller, webhook handler, and creates
	// tasks via the task service directly.
	if services.Automation != nil {
		orchestratorSvc.SetAutomationService(services.Automation.Service)
		services.Automation.Service.SetRunStopper(orchestratorSvc)
		services.Automation.Service.SetRunLivenessChecker(orchestratorSvc)
		services.Automation.Service.SetPRTaskController(orchestratorSvc)
		if services.Task != nil {
			orchestratorSvc.SetAutomationPRTaskLifecycle(services.Task)
		}
	}

	// Wire GitHub service into orchestrator for PR auto-detection on push
	if services.GitHub != nil {
		orchestratorSvc.SetGitHubService(services.GitHub)
		services.GitHub.SetSubscribedPRProvider(orchestratorSvc)
		services.GitHub.SetTaskActivityProvider(&githubTaskActivityAdapter{repo: repos.Task})
		services.GitHub.SetInboxTaskReader(&githubTaskActivityAdapter{repo: repos.Task})
		services.GitHub.SetTaskDeleter(&taskDeleterAdapter{svc: services.Task})
		taskStoreAdapter := githubTaskIssueStoreAdapter{svc: services.Task}
		services.GitHub.SetTaskIssueStore(taskStoreAdapter)
		services.GitHub.SetWorkflowPolicyReader(repos.Task)
		services.GitHub.SetTaskRepositoryBaseBranchUpdater(taskStoreAdapter)
		services.GitHub.SetTaskSessionChecker(&taskSessionCheckerAdapter{repo: repos.Task})
		services.GitHub.SetWorkspaceGroupOwnerResolver(repos.Task)
		log.Info("GitHub service configured for orchestrator (PR auto-detection enabled)")

	}

	// Start GitLab background poller + wire the service into the
	// orchestrator so review/issue watch events get turned into tasks.
	if services.GitLab != nil {
		orchestratorSvc.SetGitLabService(services.GitLab)
		orchestratorSvc.SetGitLabMRLinkService(services.GitLab)
		orchestratorSvc.SetGitLabCredentialResolver(services.GitLab)
		orchestratorSvc.SetGitLabMRAutomationService(services.GitLab)
		services.GitLab.SetTaskDeleter(&taskDeleterAdapter{svc: services.Task})
		services.GitLab.SetTaskSessionChecker(&taskSessionCheckerAdapter{repo: repos.Task})
		services.GitLab.SetTaskAuthorizer(services.Task)
		glPoller := gitlabpkg.NewPoller(services.GitLab, eventBus, log)
		glPoller.SetSubscribedMRProvider(orchestratorSvc)
		startup.AfterReady(ctx, func() { glPoller.Start(ctx) })
		addRuntimeCleanup(func() error { glPoller.Stop(); return nil })
		log.Info("GitLab poller started")
	}
	// Bind only the path-returning orchestrator seam after its clone pipeline
	// and workspace-scoped GitLab credential resolver are both configured.
	workspaceSourceMaterializer.SetHostRepositoryCloner(orchestratorSvc)
	liveBranchMaterializer.SetHostRepositoryCloner(orchestratorSvc)

	// Start JIRA poller. Drives two background loops sharing one service: an
	// auth-health probe (so the UI can show connect status without polling
	// JIRA itself) and an issue-watch loop that runs configured JQL queries
	// and emits NewJiraIssueEvent for the orchestrator to turn into tasks.
	if services.Jira != nil {
		orchestratorSvc.SetJiraService(&jiraServiceAdapter{svc: services.Jira})
		jiraPoller := jirapkg.NewPoller(services.Jira, log)
		startup.AfterReady(ctx, func() { jiraPoller.Start(ctx) })
		addRuntimeCleanup(func() error { jiraPoller.Stop(); return nil })
	}

	// Start Linear poller. Mirrors the Jira shape: auth-health probe plus an
	// issue-watch loop that runs configured filters and emits
	// NewLinearIssueEvent for the orchestrator to turn into tasks.
	if services.Linear != nil {
		orchestratorSvc.SetLinearService(&linearServiceAdapter{svc: services.Linear})
		linearPoller := linearpkg.NewPoller(services.Linear, log)
		startup.AfterReady(ctx, func() { linearPoller.Start(ctx) })
		addRuntimeCleanup(func() error { linearPoller.Stop(); return nil })
	}

	// Start Sentry poller: an auth-health probe plus an issue-watch loop that
	// runs configured filters and emits NewSentryIssueEvent. The dedup adapter
	// lets the orchestrator turn matching Sentry issues into kandev tasks.
	if services.Sentry != nil {
		orchestratorSvc.SetSentryService(&sentryServiceAdapter{svc: services.Sentry})
		sentryPoller := sentrypkg.NewPoller(services.Sentry, log)
		startup.AfterReady(ctx, func() { sentryPoller.Start(ctx) })
		addRuntimeCleanup(func() error { sentryPoller.Stop(); return nil })
	}

	// Start workflow-sync poller: periodically pulls workflow definition
	// files from each workspace's configured GitHub repo and reconciles the
	// workspace's synced workflows with them.
	if services.WorkflowSync != nil {
		workflowSyncPoller := workflowsyncpkg.NewPoller(services.WorkflowSync, log)
		startup.AfterReady(ctx, func() { workflowSyncPoller.Start(ctx) })
		addRuntimeCleanup(func() error { workflowSyncPoller.Stop(); return nil })
		log.Info("Workflow sync poller started")
	}
	if services.PromptSync != nil {
		promptSyncPoller := promptsync.NewPoller(services.PromptSync, log)
		startup.AfterReady(ctx, func() { promptSyncPoller.Start(ctx) })
		addRuntimeCleanup(func() error { promptSyncPoller.Stop(); return nil })
	}

	// Start Office config sync poller: periodically pulls agent/skill/
	// project/routine definition files from each workspace's configured
	// GitHub or GitLab repo and reconciles Office's tables with them.
	if services.OfficeSvcs != nil && services.OfficeSvcs.ConfigSync != nil {
		officeConfigSyncPoller := officeconfigsync.NewPoller(services.OfficeSvcs.ConfigSync, log)
		startup.AfterReady(ctx, func() { officeConfigSyncPoller.Start(ctx) })
		addRuntimeCleanup(func() error { officeConfigSyncPoller.Stop(); return nil })
		log.Info("Office config sync poller started")
	}

	// Start SSH executor reachability poller: sweeps every eligible SSH
	// executor on a configurable interval, probing reachability and
	// persisting results through a hysteresis-owning write path. Wired with
	// a publisher (state/reason changes reach WS clients) and registered as
	// the task service's executor-save observer (a changed host resets the
	// record and dispatches an off-cycle probe) so both the poller and the
	// reachability HTTP routes below share the one running instance.
	sshReachabilityPoller := startSSHReachabilityPoller(
		ctx,
		repos.Task,
		cfg.Executors.SSHReachabilityIntervalSeconds,
		log,
		reachabilitypkg.NewPublisher(eventBus, log),
		addRuntimeCleanup,
		managedSSHProbe(services),
	)
	services.Task.SetExecutorSaveObserver(reachabilitypkg.NewSaveObserver(sshReachabilityPoller))

	// Start the SSH orphaned-agentctl sweep: reconciles each SSH executor's
	// remote agentctl process table against Kandev's task/session state,
	// stopping any process left behind by a lost-transport stop or a
	// reconciliation path that deleted its executors_running row without a
	// remote kill. Triggered by the same reachability-changed event this
	// poller publishes, plus its own slow interval backstop.
	startSSHOrphanSweepScheduler(
		ctx, repos.Task, eventBus, log, addRuntimeCleanup,
		lifecycleMgr.AcquireSSHOrphanSweepFence, managedSSHExecutor(services),
	)

	// Launch-time session.launch.warning producer (task 05): repos.Task
	// already implements the narrow read accessor (same method used by the
	// reachability HTTP routes). probingEnabled mirrors the poller's own
	// effective interval so a configured 0 (disabled) keeps the warning
	// gated on staleness alone. warningWindowSeconds is 3x the reachability
	// package's own default interval, not the configured one, per
	// AC-EXECUTORS-SSH-REACHABILITY-001.28.
	lifecycleMgr.SetSSHReachabilityWarningPolicy(
		repos.Task,
		sshReachabilityPoller.EffectiveIntervalSeconds() != 0,
		3*reachabilitypkg.DefaultIntervalSeconds,
	)

	// Start the plugin system's event delivery and health monitor
	// background loops.
	if services.Plugins != nil {
		services.PluginToolCatalog = newPluginToolCatalogFanout(lifecycleMgr, log)
		startPluginsSubsystems(ctx, services.Plugins, lifecycleMgr, services.PluginToolCatalog, eventBus, log,
			func(fn func() error) { addRuntimeCleanup(fn) })
	}

	startConversationSearch(ctx, repos.Task, log, func(stop func() error) { addRuntimeCleanup(stop) })

	// Start the task delivery ledger sweep. Must run after task/repository
	// tables exist (already true here, provided in provideRepositories) —
	// the ledger's foreign keys require them present at CREATE TABLE time
	// on PostgreSQL. services.Task satisfies delivery.CheckoutResolver.
	_, deliveryCleanup, deliveryErr := delivery.ProvideWithContext(ctx, dbPool.Writer(), dbPool.Reader(), services.Task, log)
	if recordErr := recordRequiredStore(ctx, repos.RequiredStores, "delivery", deliveryErr); recordErr != nil {
		log.Error("delivery ledger initialization failed", zap.Error(recordErr))
		return false
	}
	// Must be addRuntimeCleanup, not addCleanup: RestoreQuiesce only
	// stops workers registered here, and a restore checkpoints, closes,
	// and replaces the shared database pool. A five-minute sweep pass
	// overlapping that would race the pool swap.
	deliveryQuiesce := addRuntimeCleanup(deliveryCleanup)
	databaseQuiesce = quiesceDeliveryRetention(func() {
		if services.DeliveryRetention != nil {
			services.DeliveryRetention.Stop()
		}
	}, deliveryQuiesce)

	// Recovery publishes agent events synchronously. Subscribe the orchestrator
	// after all event-handler dependencies are wired, but before lifecycle
	// recovery, so a retained terminal outcome cannot be published into an empty
	// in-memory bus while Service.Start is still doing its startup reconciliation.
	// Service.Start calls Watcher.Start again; the watcher is idempotent and keeps
	// these subscriptions.
	//
	// storage is stores.services's last admission chronologically, so it has
	// to happen here, immediately before the phase transition and
	// lifecycleMgr.Start below (which is what actually runs
	// sessions.recovery's BeginStep/Advance/EndStep sequence): its old
	// position deep inside startGatewayAndServe ran chronologically after
	// sessions.recovery had already begun, so BeginStep force-closed
	// stores.services early and every admission after that point --
	// including storage's own -- silently no-op'd.
	storageStore, err := provideStorageStore(ctx, dbPool, repos.RequiredStores)
	if err != nil {
		log.Error("Failed to initialize storage store", zap.Error(err))
		return false
	}

	return startGatewayAndServe(ctx, cfg, log, eventBus, agentRuntimeAvailability, agentRuntimeRecovery, dbPool, repos, services,
		agentSettingsController, lifecycleMgr, agentRegistry, orchestratorSvc, msgCreator, repoCloner, agentctlBinaryPath,
		sessionCapacityEnvironment, storageStore, func(fn func() error) { addRuntimeCleanup(fn) }, runCleanups, cancelWorkers,
		restoreCleanups, databaseQuiesce, sshReachabilityPoller)
}

// startOrchestratorAndAutomationConsumers establishes the startup chain in
// dependency order: the HTTP listener must be bound (so the launcher's
// liveness probe can succeed) before the orchestrator runs its startup
// recovery sweeps, which can run long. The GitHub poller performs an
// immediate sweep on start, so both downstream consumers must be ready
// before it is started.
func startOrchestratorAndAutomationConsumers(
	bindListeners func() error,
	startOrchestrator func() error,
	startAutomation func(),
	startGitHubPoller func(),
) error {
	if err := bindListeners(); err != nil {
		return err
	}
	if err := startOrchestrator(); err != nil {
		return err
	}
	startAutomation()
	startGitHubPoller()
	return nil
}

// closeBoundListeners releases the HTTP listener(s) bound by bindListeners
// when a later startup step fails and startGatewayAndServe returns early.
// listeners.Stop only halts the background bind-retry loop; the bound TCP
// sockets are released by the shared http.Server (see serverListeners's doc
// comment), so an early return that skips this leaves the port held by this
// process even though the caller sees a start failure. server is non-nil
// whenever listeners is, since bindListeners assigns both together.
func closeBoundListeners(server *http.Server, listeners *serverListeners, log *logger.Logger) {
	if listeners == nil {
		return
	}
	listeners.Stop()
	if err := server.Close(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Warn("failed to close HTTP listeners after startup failure", zap.Error(err))
	}
}

// startGatewayAndServe sets up the WebSocket gateway, HTTP routes, starts the server,
// and blocks until a shutdown signal.
//
//nolint:funlen // Moved legacy backend startup orchestration; split after launcher migration settles.
func startGatewayAndServe(
	ctx context.Context,
	cfg *config.Config,
	log *logger.Logger,
	eventBus bus.EventBus,
	agentRuntimeAvailability *agentctlclient.Availability,
	agentRuntimeRecovery *agentctlclient.RecoveryCoordinator,
	dbPool *db.Pool,
	repos *Repositories,
	services *Services,
	agentSettingsController *agentsettingscontroller.Controller,
	lifecycleMgr *lifecycle.Manager,
	agentRegistry *registry.Registry,
	orchestratorSvc *orchestrator.Service,
	msgCreator *messageCreatorAdapter,
	repoCloner *repoclone.Cloner,
	agentctlBinaryPath string,
	sessionCapacityEnvironment sessioncapacity.Environment,
	storageStore *storagepkg.Store,
	addCleanup func(func() error),
	runCleanups func(),
	cancelWorkers context.CancelFunc,
	restoreCleanups []func() error,
	databaseQuiesce func() error,
	sshReachabilityPoller *reachabilitypkg.Poller,
) bool {
	// ============================================
	// WEBSOCKET GATEWAY
	// ============================================
	log.Info("Initializing WebSocket Gateway...")
	var referenceValidator entityrefs.SubmissionValidator
	if services.Mentions != nil {
		referenceValidator = services.Mentions.Submission
	}
	gateway, notificationSvc, notificationCtrl, terminalSvc, err := provideGateway(
		ctx, log, eventBus, services.Task, services.User,
		orchestratorSvc, lifecycleMgr, agentRegistry,
		repos.Notification, repos.Task, repos.Terminal, services.GitHub, services.GitLab,
		referenceValidator,
		// Notifications drop rather than redirect when a task's owner cannot
		// be resolved while authentication is enforced.
		services.Auth,
		cfg.Notifications,
		cfg.ResolvedHomeDir(),
		func(fn func() error) { addCleanup(fn) },
		orchestratorSvc.AcquireSessionLifecycleFence,
		cfg.Notifications.WebhookAllowPrivateNetworks,
		cfg.Limits.LSPMaxConnections,
	)
	if terminalSvc != nil {
		services.Terminal = terminalSvc
	}
	if err != nil {
		log.Error("Failed to initialize WebSocket gateway", zap.Error(err))
		return false
	}
	if services.Plugins != nil {
		services.Plugins.SetNotificationProviderAccess(notificationSvc)
		notificationSvc.SetFormatterRuntime(services.Plugins)
	}
	addCleanup(func() error { notificationSvc.CloseFormatterCaptures(); return nil })

	gateways.RegisterSessionStreamNotifications(ctx, eventBus, gateway.Hub, log)
	gateways.RegisterSecretNotifications(ctx, eventBus, gateway.Hub, log)
	if cfg.Features.Canvases {
		gateways.RegisterCanvasNotifications(ctx, eventBus, gateway.Hub, log)
	}
	gateway.Hub.SetSessionDataProvider(buildSessionDataProvider(repos.Task, lifecycleMgr, orchestratorSvc, orchestratorSvc, log))
	gateway.Hub.SetSessionGitDataProvider(buildSessionGitDataProvider(repos.Task, lifecycleMgr, log))
	gateway.Hub.SetSessionGitRefreshProvider(buildSessionGitRefreshProvider(repos.Task, lifecycleMgr, log))
	gateway.Hub.SetConversationSourceReader(services.Task)
	log.Info("Session data provider configured for session subscriptions (git status from snapshots)")

	// WS gateway per-user scoping (opt-in auth): connection auth on upgrade
	// and proxy routes, subscription visibility checks, and workspace-owner
	// broadcast routing. Must be installed before SetupRoutes runs in
	// buildHTTPServer.
	gateway.SetAuthPolicy(gatewayAuthPolicy(services.Auth, services.Task, repos.Task, repos.Office))
	if services.Auth != nil {
		services.Auth.SetRevocationNotifier(func(_ context.Context, userID string) {
			gateway.Hub.RevalidateUser(userID)
		})
	}

	waitForAgentctlControlHealthy(ctx, cfg, log)

	// ============================================
	// HOST UTILITY MANAGER
	// ============================================
	// Long-lived per-agent-type agentctl instances for boot-time capability
	// probes, on-demand refresh via settings, and sessionless utility prompts
	// (e.g. "enhance prompt" before a task/session exists).
	hostUtilityMgr := hostutility.NewManager(agentRegistry, "", 0, nil, log)
	hostUtilityMgr.SetExecutionPolicy(services.ExecutionPolicy)
	hostUtilityMgr.SetRuntimeOwner(agentRuntimeAvailability)
	pluginProfileResolver := profilebinding.New(repos.AgentSettings, func(agentID string) bool {
		_, ok := agentRegistry.GetInferenceAgent(agentID)
		return ok
	})
	hostUtilityMgr.SetProfileResolver(pluginProfileResolver)
	hostUtilityMgr.SetProfileEnvironmentResolver(lifecycleMgr.ResolveUtilityProfileEnvironment)
	hostUtilityMgr.SetProviderGatewayAuthResolver(lifecycleMgr.ResolveProviderGatewayAuth)
	hostUtilityMgr.SetManagedRuntimeSelectionStore(services.ManagedRuntimeSelections)
	hostUtilityMgr.SetManagedRuntimeSingleUserOwner(singleUserManagedRuntimeOwner(services.Auth))
	// Wire the host utility manager into the settings controller so
	// /api/v1/agent-models/:agentName reads live capability data.
	agentSettingsController.SetHostUtility(hostUtilityMgr)
	agentSettingsController.SetOpenCodeMigrationGuard(func(ctx context.Context) (context.Context, func(), error) {
		activationCtx, releaseLifecycle, err := lifecycleMgr.AcquireOpenCodeMigration(ctx)
		if err != nil {
			return nil, nil, err
		}
		releaseUtility, err := hostUtilityMgr.AcquireRuntimeMaintenance(activationCtx, "opencode-acp")
		if err != nil {
			releaseLifecycle()
			return nil, nil, err
		}
		return activationCtx, func() {
			releaseUtility()
			releaseLifecycle()
		}, nil
	})
	// Read each installed vendor CLI's model catalogue once, off the request
	// path, so the first settings page load serves a discovered list.
	go agentSettingsController.WarmHostCLIModels(ctx)
	profileReconciler := agentsettingscontroller.NewProfileReconciler(hostUtilityMgr, agentRegistry, repos.AgentSettings, log)

	// Wire Host.InvokeUtilityAgent at the first point where the sessionless
	// host-utility tier is live. The host reads the platform default from user
	// settings; plugins provide any per-call override explicitly.
	if services.Plugins != nil && services.User != nil {
		services.Plugins.SetUtilityAgent(
			pluginsDefaultUtilityProfileAdapter{source: services.User},
			pluginsAgentProfileAdapter{resolver: pluginProfileResolver},
			pluginsHostUtilityAdapter{mgr: hostUtilityMgr},
		)
	}

	bootstrap := ctx.Value(bootstrapContextKey{}).(*bootstrapRuntime)
	handler, server, listeners := bootstrap.handler, bootstrap.server, bootstrap.listeners
	bindListeners := func() error { return ctx.Err() }

	// ============================================
	// SYSTEM PAGES, STORAGE, RETENTION & REQUIRED STORES
	// ============================================
	// Composed before HTTP routes so the registration pass below can mount
	// the /api/v1/system/* group; started before the listener so the
	// updates poller is alive as soon as we accept connections.
	// restoreQuiesceFn is assigned after scheduling runtime starts; systemSvc
	// captures the outer closure and will only invoke it after StartBackground,
	// so the nil guard below is exercised only during early startup error returns.
	var restoreQuiesceFn func() error
	restoreQuiesce := func() error {
		if restoreQuiesceFn != nil {
			return restoreQuiesceFn()
		}
		return nil
	}
	persistenceHealth := requiredstores.NewHealth(repos.RequiredStores, dbPool, log)
	systemSvc := systemsvc.Provide(cfg, log, dbPool, eventBus, systemsvc.BuildInfo{
		Version:   Version,
		Commit:    Commit,
		BuildTime: BuildTime,
		BootID:    agentRuntimeAvailability.BootID(),
	}, systemsvc.Wiring{
		OrchestratorShutdown:       func() { _ = orchestratorSvc.Stop() },
		DatabaseQuiesce:            databaseQuiesce,
		RestoreQuiesce:             restoreQuiesce,
		SystemSettings:             repos.SystemSettings,
		RequiredStores:             repos.RequiredStores,
		PersistenceHealth:          persistenceHealth,
		MessageQueue:               orchestratorSvc.GetMessageQueue(),
		MessageQueueConfig:         queueConfiguration(cfg),
		SessionCapacity:            orchestratorSvc,
		SessionCapacityEnvironment: sessionCapacityEnvironment,
		TaskMemory:                 services.TaskMemory,
		TaskSessions:               repos.Task,
		HistoryCompaction:          historyCompactorAdapter{service: services.TurnHistory},
		CleanupHistory: func(ctx context.Context) error {
			if services.TurnHistory == nil {
				return nil
			}
			return services.TurnHistory.CleanupExpired(ctx)
		},
		HistoryBackup:           services.TurnHistory,
		CleanupCandidates:       cleanupCandidatesAdapter{repo: repos.Task},
		DetailPackingRepository: repos.Task,
		AgentRuntimeRecovery:    agentRuntimeRecovery,
		ToolPayloadChanged: func(eventCtx context.Context, ids []string) {
			for _, id := range ids {
				message, err := services.Task.GetMessage(eventCtx, id)
				if err != nil {
					log.Warn("failed to load retained tool message for publication", zap.Error(err))
					continue
				}
				if err := services.Task.PublishMessageEvent(eventCtx, events.MessageUpdated, message); err != nil {
					log.Warn("failed to publish retained tool message", zap.Error(err))
				}
			}
		},
	})
	storageComposition, err := provideStorageCompositionWithDependencies(
		cfg, dbPool, systemSvc.Jobs, eventBus, lifecycleMgr, services.WorktreeMgr, services.Task,
		log,
		func(message string, err error) { log.Error(message, zap.Error(err)) },
		storageStore, repos.SystemSettings,
	)
	if err != nil {
		log.Error("Failed to initialize storage maintenance", zap.Error(err))
		closeBoundListeners(server, listeners, log)
		return false
	}

	// Assign Storage & StorageRuntime BEFORE router construction so routes & settings operations capture them.
	systemSvc.Storage = storageComposition.handler
	systemSvc.StorageRuntime = storageComposition.runtime

	// Construct Retention BEFORE router construction so /api/v1/system/retention and health checkers capture it.
	services.Retention = retention.NewRuntime(dbPool, repos.SystemSettings,
		func(message string, err error) { log.Error(message, zap.Error(err)) })
	addCleanup(func() error { services.Retention.Stop(); return nil })

	// Construct Office services BEFORE router construction so Office routes and callbacks are captured.
	runProcessorSvc, ok := constructOfficeServices(ctx, cfg, log, repos, services, orchestratorSvc, eventBus, agentctlBinaryPath, addCleanup, lifecycleMgr, agentRegistry)
	if !ok {
		closeBoundListeners(server, listeners, log)
		return false
	}

	if err := repos.RequiredStores.ValidateComplete(); err != nil {
		log.Error("Required-store bootstrap is incomplete", zap.Error(err))
		closeBoundListeners(server, listeners, log)
		return false
	}
	if err := persistenceHealth.Check(ctx); err != nil {
		log.Error("Required-store health check failed", zap.Error(err))
		closeBoundListeners(server, listeners, log)
		return false
	}
	addCleanup(persistenceHealth.Start(ctx))
	hostUtilityMgr.SetTemporaryArtifactRegistry(storageComposition.tempArtifacts)

	// ============================================
	// HTTP SERVER (Router & MCP Route Registration)
	// ============================================
	retentionConfig := cfg.Tasks.DeliveryRetention
	services.DeliveryRetention = deliveryretention.New(repos.Task, dbPool, deliveryretention.Options{
		Interval:     retentionConfig.Interval,
		BatchRows:    retentionConfig.BatchRows,
		BatchBytes:   int64(retentionConfig.BatchBytes),
		PayloadGrace: retentionConfig.PayloadGrace,
		ReplayAge:    retentionConfig.ReplayAge,
		ReplayEvents: retentionConfig.ReplayEvents,
		Readiness:    repos.Task.CheckAgentDeliveryRetentionReady,
		Logger:       log,
		Progress:     systemSvc.Maintenance.Register(deliveryretention.ProgressKind),
		Backlog:      repos.Task.CountExpiredAgentDeliveryPositions,
	})
	stopDeliveryRetention := func() error { services.DeliveryRetention.Stop(); return nil }
	addCleanup(stopDeliveryRetention)
	restoreCleanups = append(restoreCleanups, stopDeliveryRetention)

	e2eRuntimeUpdateHooks := newE2ERuntimeUpdateHooks()
	if e2eRuntimeUpdateHooks != nil {
		agentSettingsController.SetRuntimeUpdateStatusResolver(e2eRuntimeUpdateHooks.resolveLatestVersion)
	}
	if e2eDisablesNativeUpdateChecks() {
		// E2E backends never run a host agent CLI or reach a real release feed.
		agentSettingsController.DisableNativeUpdateCheckExecution()
	}
	// Build the real router and register all handlers, which wires the real
	// dispatcher into lifecycleMgr.SetMCPHandler and installs MCP scope handlers
	// BEFORE lifecycleMgr.Start recovers sessions.
	builtServer, err := buildHTTPServer(ctx, cfg, log, gateway, repos, services, agentSettingsController,
		lifecycleMgr, eventBus, orchestratorSvc, notificationCtrl, notificationSvc, msgCreator, agentRegistry, hostUtilityMgr,
		addCleanup, restoreWorkerCleanupRegistrar(addCleanup, &restoreCleanups),
		repoCloner, systemSvc, storageComposition.workspaceRestorer,
		storageComposition.tempArtifacts, dbPool, agentRuntimeAvailability, e2eRuntimeUpdateHooks, sshReachabilityPoller, startup.FromContext(ctx), persistenceHealth)
	if err != nil {
		log.Error("Failed to build HTTP server", zap.Error(err))
		closeBoundListeners(server, listeners, log)
		return false
	}

	// Wire the Host data API's late write dependencies (ADR 0043 phase 2): the
	// task-message delivery path backs SendMessage (api_write:messages), and
	// the orchestrator backs CreateTask's start_agent.
	//
	// Deliberately wired here before session recovery: that ensures any recovered
	// stream or first launch dispatching plugin tools or messaging has complete
	// write dependencies installed.
	if services.Plugins != nil {
		messenger := pluginsTaskMessengerAdapter{tasks: services.Task, orch: orchestratorSvc, log: log}
		services.Plugins.SetWriteDeps(messenger, pluginsTaskStarterAdapter{orch: orchestratorSvc, log: log})
		if queue := orchestratorSvc.GetMessageQueue(); queue != nil {
			services.Plugins.SetPendingTaskTransitionSource(pluginsPendingTaskTransitionAdapter{queue: queue})
			services.Plugins.SetExactExecutionController(pluginsExactExecutionController{
				tasks: services.Task, orchestrator: orchestratorSvc, lifecycle: lifecycleMgr, queue: queue, steps: services.Task,
			})
		}
	}

	// Wire the managed conversation dispatcher, for the same boot-ordering
	// reason as SetWriteDeps just above: AgentConversations was constructed
	// during service initialization, but its dispatch path needs the
	// orchestrator, which exists only here.
	if queue := orchestratorSvc.GetMessageQueue(); queue != nil {
		orchestratorSvc.SetManagedInputStorage(queue.ManagedInputStorage())
	}
	if services.AgentConversations != nil {
		SetAgentConversationsDispatcher(services.AgentConversations, services.Task, orchestratorSvc, log)
		services.AgentConversations.SetManagedExecutionStopper(func(ctx context.Context, taskID string) error {
			_, err := orchestratorSvc.StopTaskForCoordinator(ctx, taskID)
			return err
		})
		if queue := orchestratorSvc.GetMessageQueue(); queue != nil {
			services.AgentConversations.SetManagedInputStorage(
				queue.ManagedInputStorage(), queue.ResolveSessionIdentity, queue.MaxPerSession,
			)
			services.AgentConversations.SetManagedInputNotifier(orchestratorSvc.NotifyQueuedUserPrompt)
		}
		services.AgentConversations.SetManagedInputExecutionStopper(func(
			ctx context.Context, taskID, sessionID, expectedExecutionID string,
		) (bool, error) {
			return orchestratorSvc.StopManagedInputExecution(ctx, taskID, sessionID, expectedExecutionID)
		})
	}

	var usageAdapter *usageProviderAdapter
	var tierUsage *tierUsageSnapshot
	// Bind the pace-tier usage lookup before orchestrator or scheduling workers
	// start reading DynamicProfileResolver concurrently.
	if cfg.Features.DynamicAgentRouting && services.DynamicProfileResolver != nil {
		usageAdapter = newUsageProviderAdapter(repos.AgentSettings, agentRegistry)
		tierUsage = newTierUsageSnapshot(usageAdapter)
		services.DynamicProfileResolver.SetCandidateUsageLookup(tierUsage.Lookup)
	}

	// ============================================
	// SESSION RECOVERY (Watcher + Lifecycle Manager)
	// ============================================
	startup.SetPhase(ctx, startup.RecoveringSessions)
	if err := orchestratorSvc.StartEventWatcher(ctx); err != nil {
		log.Error("Failed to start orchestrator event watcher for agent recovery", zap.Error(err))
		closeBoundListeners(server, listeners, log)
		return false
	}
	if err := orchestratorSvc.PrepareStartup(ctx); err != nil {
		log.Error("Failed to prepare startup housekeeping", zap.Error(err))
		closeBoundListeners(server, listeners, log)
		return false
	}
	if err := reconcileStartupExecutorPolicy(ctx, services.ExecutionPolicy, lifecycleMgr.DrainExecutionPolicy); err != nil {
		_ = orchestratorSvc.StopEventWatcher()
		log.Error("Failed to reconcile disabled executor types", zap.Error(err))
		closeBoundListeners(server, listeners, log)
		return false
	}
	if err := lifecycleMgr.StartDeferredRemoteRecovery(ctx); err != nil {
		_ = orchestratorSvc.StopEventWatcher()
		log.Error("Failed to recover agent manager", zap.Error(err))
		closeBoundListeners(server, listeners, log)
		return false
	}

	// ============================================
	// ORCHESTRATOR & AUTOMATION CONSUMERS
	// ============================================
	if err := startOrchestratorAndAutomationConsumers(
		bindListeners,
		func() error { return orchestratorSvc.Start(ctx) },
		func() {
			if services.Automation == nil {
				return
			}
			startup.AfterReady(ctx, func() { services.Automation.Start(ctx) })
			addCleanup(func() error { services.Automation.Stop(); return nil })
			log.Info("Automation scheduler and evaluator started")
		},
		func() {
			if services.GitHub == nil {
				return
			}
			ghPoller := githubpkg.NewPoller(services.GitHub, eventBus, log)
			ghPoller.SetTaskBranchProvider(orchestratorSvc)
			ghPoller.SetTaskActivityProvider(&githubTaskActivityAdapter{repo: repos.Task})
			startup.AfterReady(ctx, func() { ghPoller.Start(ctx) })
			addCleanup(func() error { ghPoller.Stop(); return nil })
			log.Info("GitHub poller started")
		},
	); err != nil {
		if shouldLogStartupOrchestratorError(err) {
			log.Error("Failed to start orchestrator", zap.Error(err))
		}
		closeBoundListeners(server, listeners, log)
		return false
	}
	log.Info("Orchestrator initialized")

	// ============================================
	// OFFICE FEATURES + GLOBAL RUN SCHEDULING
	// ============================================
	if !activateOfficeServices(ctx, cfg, repos, services, eventBus, log) {
		closeBoundListeners(server, listeners, log)
		return false
	}
	if err := runProcessorSvc.ReconcileRunSessions(ctx); err != nil {
		log.Error("Failed to reconcile Office run sessions", zap.Error(err))
		closeBoundListeners(server, listeners, log)
		return false
	}
	scheduling, err := startSchedulingRuntime(
		ctx, repos, services, eventBus, orchestratorSvc, runProcessorSvc, log,
		runsscheduler.TickIntervalFromConfig(cfg.Office.SchedulerTickMs),
		launchSafetyLimitsFromConfig(cfg),
	)
	if err != nil {
		log.Error("Failed to start scheduling runtime", zap.Error(err))
		closeBoundListeners(server, listeners, log)
		return false
	}
	addCleanup(scheduling.Stop)
	var restoreQuiesceOnce sync.Once
	var restoreQuiesceErr error
	restoreQuiesceFn = func() error {
		restoreQuiesceOnce.Do(func() {
			workers := make([]func() error, 0, len(restoreCleanups))
			for i := len(restoreCleanups) - 1; i >= 0; i-- {
				workers = append(workers, restoreCleanups[i])
			}
			restoreQuiesceErr = quiesceForRestore(
				func() {
					if cancelWorkers != nil {
						cancelWorkers()
					}
					_ = startup.WaitForActivation(context.WithoutCancel(ctx))
				},
				scheduling.Stop,
				orchestratorSvc.Stop,
				func() error { return stopLifecycleManager(lifecycleMgr, log) },
				workers,
			)
		})
		return restoreQuiesceErr
	}

	// Wire subscription usage provider into the office agents service so the
	// /agents/:id/utilization endpoint can fetch live utilization data.
	// Skipped when the Office feature flag is off (services.OfficeSvcs is nil).
	if services.OfficeSvcs != nil && services.OfficeSvcs.Agents != nil {
		if usageAdapter == nil {
			usageAdapter = newUsageProviderAdapter(repos.AgentSettings, agentRegistry)
		}
		services.OfficeSvcs.Agents.SetUsageProvider(usageAdapter)
	}
	// Start the pace-tier refresher after startup readiness and register its
	// stop hook for shutdown and DB restore quiesce.
	if tierUsage != nil {
		tierUsageCtx, tierUsageCancel := context.WithCancel(ctx)
		var tierUsageWG sync.WaitGroup
		startup.AfterReady(ctx, func() {
			tierUsageWG.Add(1)
			go func() {
				defer tierUsageWG.Done()
				tierUsage.Run(tierUsageCtx, log.Zap())
			}()
		})
		stopTierUsage := func() error {
			tierUsageCancel()
			tierUsageWG.Wait()
			return nil
		}
		addCleanup(stopTierUsage)
		restoreCleanups = append(restoreCleanups, stopTierUsage)
	}

	startTaskBackgroundWorkers(ctx, services.Task, cfg.Tasks.StallDetectionThreshold)
	hostUtilityCtx, hostUtilityCancel := context.WithCancel(ctx)
	hostUtilityReady := make(chan struct{})
	var hostUtilityWG sync.WaitGroup
	startup.AfterReady(ctx, func() {
		hostUtilityWG.Add(1)
		go func() {
			defer hostUtilityWG.Done()
			if err := hostUtilityMgr.Start(hostUtilityCtx); err != nil {
				log.Warn("host utility manager bootstrap error", zap.Error(err))
			}
			close(hostUtilityReady)
			// Reconcile profiles against fresh probe results — seeds defaults for
			// newly probed agents, heals stale profile models/modes, cleans up
			// orphans referencing removed agents.
			if err := profileReconciler.Run(hostUtilityCtx); err != nil {
				log.Warn("profile reconciler error", zap.Error(err))
			}
			if migrated, err := services.Utility.MigrateLegacyBindings(hostUtilityCtx); err != nil {
				if errors.Is(err, context.Canceled) {
					log.Debug("utility profile migration failed (context canceled during shutdown)", zap.Error(err))
				} else {
					log.Warn("utility profile migration failed", zap.Error(err))
				}
			} else if migrated > 0 {
				log.Info("migrated utility profile bindings", zap.Int("updated", migrated))
			}
			migrateDefaultUtilityProfile(hostUtilityCtx, services.User, repos.AgentSettings, agentRegistry, log)
		}()
	})
	addCleanup(func() error {
		hostUtilityCancel()
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		hostUtilityMgr.Stop(stopCtx)
		hostUtilityWG.Wait()
		return nil
	})

	startup.AfterReady(ctx, func() {
		if err := services.Retention.Start(ctx); err != nil {
			log.Warn("office run retention scheduler failed to start", zap.Error(err))
		}
	})
	if systemSvc.LogBundles != nil {
		systemSvc.LogBundles.SetNotifier(gateway.Hub)
		systemSvc.LogBundles.SetSessionProvider(newDiagnosticSessionProvider(services.Task))
		systemSvc.LogBundles.SetACPExporter(newDiagnosticACPExporter(lifecycleMgr))
	}
	if systemSvc.Metrics != nil {
		systemSvc.Metrics.SetBroadcaster(gateway.Hub.BroadcastToSystemMetrics)
		gateway.Hub.SetSystemMetricsInterestTracker(systemSvc.Metrics)
		systemSvc.Metrics.SetExecutionProvider(lifecycleMetricProvider{manager: lifecycleMgr})
		services.Task.SetRemoteExecutionMetricsReader(systemSvc.Metrics)
	}
	resourceStream := metrics.NewResourceStream(
		sessionResourceReader{executions: lifecycleMgr, workloads: repos.Task},
		gateway.Hub.DeliverResource,
	)
	if systemSvc.Metrics != nil {
		resourceStream.SetHistoryRecorder(systemSvc.Metrics.HistoryRecorder())
		resourceStream.SetBackgroundInterval(systemSvc.Metrics.BackgroundInterval())
		systemSvc.Metrics.SetSettingsListener(func(settings metrics.GlobalSettings) {
			resourceStream.SetBackgroundInterval(time.Duration(settings.IntervalSeconds) * time.Second)
		})
		collectionPolicy := &resourceCollectionPolicy{
			runningSessions: func() []string { return runningResourceSessions(lifecycleMgr) },
			users:           repos.UserAccounts,
			settings:        repos.User,
			authorize:       services.Task.AuthorizeSessionAccess,
			authEnforced: func() bool {
				return services.Auth != nil && services.Auth.Mode() != auth.ModeDisabled
			},
		}
		resourceStream.SetCollectionPolicy(collectionPolicy)
		if _, err := eventBus.Subscribe(events.UserSettingsUpdated, func(_ context.Context, _ *bus.Event) error {
			collectionPolicy.Invalidate()
			resourceStream.RequestBackgroundRefresh()
			return nil
		}); err != nil {
			log.Warn("failed to subscribe resource collection policy to user settings", zap.Error(err))
		}
		if _, err := eventBus.Subscribe(events.SessionRemoved, func(_ context.Context, event *bus.Event) error {
			if sessionID := mcpEventString(event, "session_id"); sessionID != "" {
				resourceStream.EvictSession(sessionID)
			}
			return nil
		}); err != nil {
			log.Warn("failed to subscribe resource history to session deletion", zap.Error(err))
		}
	}
	gateway.Hub.SetResourceInterestTracker(resourceStream)
	gateway.Hub.SetResourceSessionLister(resourceSessionLister{
		runningSessions: func() []string { return runningResourceSessions(lifecycleMgr) },
		sessions:        repos.Task,
		executors:       repos.Task,
		environments:    repos.Task,
		authorize:       services.Task.AuthorizeSessionAccess,
	})
	addCleanup(func() error { resourceStream.Close(); return nil })
	if systemSvc.Updates != nil {
		systemSvc.Updates.SetNotifier(notificationSvc)
		// E2E mode must not replay cached release alerts into unrelated tests.
		if os.Getenv("KANDEV_E2E_MOCK") != "true" {
			gateway.Hub.AddUserSubscriptionListener(func(userID string) {
				if userID != userstore.DefaultUserID {
					return
				}
				if err := systemSvc.Updates.ReplayCachedUpdate(ctx); err != nil {
					log.Warn("failed to replay cached update notification", zap.Error(err))
				}
			})
		}
	}
	agentSettingsController.SetRuntimeUpdateNotifier(notificationSvc)
	var runtimeUpdateReadiness <-chan struct{} = hostUtilityReady
	if e2eRuntimeUpdateHooks != nil {
		runtimeUpdateReadiness = e2eRuntimeUpdateHooks.startupReadiness(ctx, hostUtilityReady)
	}
	stopRuntimeUpdates := agentSettingsController.StartRuntimeUpdateBackground(ctx, runtimeUpdateReadiness)
	stopRuntimeUpdatesCleanup := func() error { stopRuntimeUpdates(); return nil }
	addCleanup(stopRuntimeUpdatesCleanup)
	restoreCleanups = append(restoreCleanups, stopRuntimeUpdatesCleanup)
	gateway.Hub.AddUserSubscriptionListener(func(string) {
		agentSettingsController.RequestRuntimeUpdateReplay()
	})
	startup.AfterReady(ctx, func() { systemSvc.StartBackground(ctx) })
	addCleanup(func() error { systemSvc.StopBackground(); return nil })
	gateways.RegisterSystemNotifications(processRuntimeContext(ctx), eventBus, gateway.Hub, log)
	gateways.RegisterAgentRuntimeNotifications(ctx, eventBus, gateway.Hub, func() (any, bool) {
		if agentRuntimeAvailability == nil {
			return nil, false
		}
		snapshot, ok := agentRuntimeAvailability.Snapshot()
		return snapshot, ok
	}, log)

	log.Info("API configured",
		zap.String("websocket", websocketRoutePath),
		zap.String("health", "/health"),
		zap.String("http", "/api/v1"),
	)
	// Record the version only after every required store, the immediate health
	// probe, and the complete HTTP wiring have succeeded. A late startup
	// failure must leave the previous version marker intact so the next boot
	// still takes the upgrade backup.
	if err := recordSchemaVersionAfterPersistence(
		repos.RequiredStores.ValidateComplete,
		func() error { return persistenceHealth.Check(ctx) },
		func() { recordSchemaVersion(dbPool.Writer(), cfg.Database.Driver, Version, log) },
	); err != nil {
		log.Error("Required persistence changed before readiness", zap.Error(err))
		closeBoundListeners(server, listeners, log)
		return false
	}

	if !bootstrap.beginReadinessPublication(ctx) {
		return false
	}

	markStartupReady(func() { startup.SetPhase(ctx, startup.Ready) }, func() {
		publishReadiness(func() {
			ready.Store(true)
			bootstrap.ready.Store(true)
		}, func() { handler.Store(builtServer.Handler) })
	})
	if err := startup.Activate(ctx); err != nil {
		log.Error("Failed to activate runtime workers", zap.Error(err))
		return false
	}
	if err := services.DeliveryRetention.Start(ctx); err != nil && ctx.Err() == nil {
		log.Error("failed to start durable delivery retention worker", zap.Error(err))
		return false
	}
	if agentRuntimeRecovery != nil {
		agentRuntimeRecovery.Start(ctx)
	}

	awaitShutdown(ctx, server, listeners, scheduling, orchestratorSvc, lifecycleMgr, runCleanups, log, services.EnvironmentSetup)
	return true
}

// markStartupReady transitions the startup phase to Ready and then publishes
// readiness, in that order — never the reverse. A GET /ready request racing
// the two must never observe a successful status against a snapshot that
// still reports an earlier phase (AC-PLATFORM-STARTUP-PROGRESS-002.3).
func markStartupReady(setPhaseReady func(), publish func()) {
	setPhaseReady()
	publish()
}

// publishReadiness flips readiness and then swaps in the fully wired router,
// in that order — never the reverse. A request landing between the two must
// never observe the real router while ready is still false: readyHandler
// gates on ready.Load(), so the reverse order would 503 a client on a router
// that is otherwise already fully up, recreating the exact flap
// docs/specs/startup-listener-before-recovery/spec.md exists to prevent.
// Flipping ready first means any request in that window still hits the
// bootstrap handler, whose /health branch is unconditionally 200 and whose
// every other path (including /ready) is a deterministic 503 "starting" —
// never a stale ready=false read through the real router.
func publishReadiness(markReady func(), swapHandler func()) {
	markReady()
	swapHandler()
}

// serverListenAddr formats the host and port into a listen address, binding
// all interfaces when host is empty.
func serverListenAddr(host string, port int) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return fmt.Sprintf(":%d", port)
	}
	return net.JoinHostPort(host, fmt.Sprint(port))
}

// constructOfficeServices builds the run processor service for every backend and
// adds Office-only service definitions, repository wirings, and feature services
// so that HTTP routes and MCP handlers can mount them before runtime activation.
func constructOfficeServices(
	ctx context.Context,
	cfg *config.Config,
	log *logger.Logger,
	repos *Repositories,
	services *Services,
	orchestratorSvc *orchestrator.Service,
	eventBus bus.EventBus,
	agentctlBinaryPath string,
	addCleanup func(func() error),
	lifecycleMgr *lifecycle.Manager,
	agentRegistry *registry.Registry,
) (*officeservice.Service, bool) {
	configBasePath := cfg.ResolvedHomeDir()
	var cfgLoader *configloader.ConfigLoader
	var cfgWriter *configloader.FileWriter
	if cfg.Features.Office {
		cfgLoader, cfgWriter = initOfficeConfigLoader(configBasePath, log, addCleanup)
	}

	runProcessorSvc := newRunProcessorService(
		cfg, repos, services, orchestratorSvc, eventBus,
		agentctlBinaryPath, cfgLoader, cfgWriter, lifecycleMgr, log,
	)

	// Task dependencies are a core Kanban relationship, not an Office feature.
	// The task_blockers table physically lives in the Office repository's DDL but
	// sits in the same database, so wire the store BEFORE the Office early return
	// below. Wiring it after left a Kanban-only install with no dependency store
	// at all: blocked_by on create failed and list_related_tasks reported nothing.
	services.Task.SetBlockerRepository(repos.Office)
	services.Task.SetRelationRepository(repos.Office)

	// office-costs Wave B: lazy models.dev pricing lookup. The Client
	// allocates no resources at startup — the first non-claude-acp cost
	// event triggers a disk read; the first missing cache file triggers
	// a background fetch. Workspaces running only claude-acp stay
	// untouched because Layer A handles every event before lookup.
	//
	// Constructed here, above the Office early return, because
	// task_usage_events's ledger writer (docs/specs/task-cost-ledger/spec.md
	// AC-10, AC-26) needs it in every install, not just Office-enabled ones.
	// SetPricingLookup/SetModelInfoLookup below stay gated - the Office
	// service and orchestrator model-info surface those Office features
	// widen only apply when the feature is on.
	modelsdevCachePath := filepath.Join(cfg.ResolvedHomeDir(), "cache", "models-dev.json")
	pricingLookup := officemodelsdev.New(officemodelsdev.Config{
		CachePath: modelsdevCachePath,
	}, log)

	// The ledger writer is the sole writer of task_sessions' usage rollup
	// columns (AC-10) and must run in every install, so it too is
	// constructed and started before the Office early return.
	usageWriter, err := startTaskUsageWriter(repos.Task, usagePricingAdapter{lookup: pricingLookup}, eventBus, log, addCleanup)
	if err != nil {
		log.Error("Failed to subscribe task usage ledger writer", zap.Error(err))
		return nil, false
	}
	services.UsageWriter = usageWriter
	if orchestratorSvc != nil {
		orchestratorSvc.SetUsageAdmission(usageWriter.AdmitUsage)
	}
	services.Pricing = pricingLookup

	if !cfg.Features.Office {
		log.Info("Office feature disabled; Office services skipped while global run scheduling remains enabled")
		return runProcessorSvc, true
	}

	services.Office = runProcessorSvc
	addCleanup(func() error {
		services.Office.StopUsageObligationRetry()
		return nil
	})
	log.Info("Office service constructed with all dependencies")

	services.Office.SetPricingLookup(pricingLookup)
	orchestratorSvc.SetModelInfoLookup(pricingLookup)

	// ADR 0005 Wave E: plug the runtime-tier skill deployer into the
	// lifecycle manager. The deployer reads office's skills repo +
	// instructions repo via small adapters; office no longer ships
	// its own delivery code.
	wireRuntimeSkillDeployer(lifecycleMgr, agentRegistry, repos.Office, services.Office, services.Prompts, cfg.ResolvedHomeDir(), log)

	// Wire office-owned repositories into the task service for cross-package
	// operations. The blocker repository is wired above, before the Office gate,
	// because task dependencies are not Office-only.
	services.Task.SetCommentRepository(repos.Office)

	// Build feature-package services and wire all inter-service dependencies.
	services.OfficeSvcs = buildOfficeFeatureServices(
		repos.Office, repos.Task, repos.AgentSettings, cfgLoader, cfgWriter, configBasePath,
		agentRegistry, log, services, lifecycleMgr, eventBus, cfg.Office.JWTSigningKey,
	)
	wireOfficeSvcsDependencies(services, repos, eventBus, orchestratorSvc, agentRegistry)

	// System skill sync. Upserts every embedded SKILL.md (the ones written
	// to disk by EnsureBundledSkills above) into office_skills as
	// is_system = true rows for each known workspace, removing system
	// rows that no longer have a matching embed. Per-agent
	// desired_skills references are preserved.
	syncSystemSkills(ctx, repos.Office, services, log)
	// Backfill default skills onto agents that pre-date the system-skill
	// rollout. Idempotent: only agents whose `desired_skills` is empty
	// receive defaults; curated lists are left alone.
	backfillAgentDefaultSkills(ctx, services, log)

	return runProcessorSvc, true
}

// activateOfficeServices reconciles office infrastructure, starts startup routine scan,
// and registers office event subscribers once MCP dispatcher and recovery are complete.
func activateOfficeServices(
	ctx context.Context,
	cfg *config.Config,
	repos *Repositories,
	services *Services,
	eventBus bus.EventBus,
	log *logger.Logger,
) bool {
	if !cfg.Features.Office || services.Office == nil {
		return true
	}

	// Reconcile using the new infra package.
	reconciler := officeinfra.NewReconciler(repos.Office, log)
	reconcileSignal := reconciler.ReconcileAll(ctx)
	log.Info("Office reconciliation complete")

	// Startup scan (REQ-OFFICE-ROUTINE-ARMING-003): a read-only pass over
	// every routine's schedule state, logged and counted for an unattended
	// install. Launched after reconciliation so a trigger-less routine
	// reconciliation would have fixed is not reported prematurely; does not
	// block startup and cannot affect its result.
	startup.AfterReady(ctx, func() { go officeroutines.RunStartupScan(ctx, reconcileSignal, repos.Office, log, time.Now().UTC()) })

	// Handoff completion reports are opt-in behind the same cross-workspace
	// collaboration flag their report grant belongs to. Wire the policy before
	// the subscribers so a disabled flag stays the default-off state.
	services.Office.SetHandoffCompletionPolicy(
		newOfficeHandoffCompletionPolicy(cfg.Features.WorkspaceCollaboration, repos.Task, repos.Office),
	)

	// Register Office-only event subscribers. Global scheduling starts after
	// this initializer returns, regardless of the feature flag.
	if err := services.Office.RegisterEventSubscribers(eventBus); err != nil {
		log.Error("Failed to register office event subscribers", zap.Error(err))
		return false
	}

	if err := services.OfficeSvcs.Scheduler.RegisterTaskCompletionSubscriber(eventBus); err != nil {
		log.Error("Failed to register office completion subscriber", zap.Error(err))
		return false
	}

	if err := services.OfficeSvcs.Scheduler.RegisterBlockerFailureSubscriber(eventBus); err != nil {
		log.Error("Failed to register office blocker failure subscriber", zap.Error(err))
		return false
	}

	return true
}

// newRunProcessorService constructs the office run-processor service, wiring
// its workspace, task, PR, and task-starter adapters to the backend services.
func newRunProcessorService(
	cfg *config.Config,
	repos *Repositories,
	services *Services,
	orchestratorSvc *orchestrator.Service,
	eventBus bus.EventBus,
	agentctlBinaryPath string,
	cfgLoader *configloader.ConfigLoader,
	cfgWriter *configloader.FileWriter,
	runtimeBackend officeRunProcessorRuntime,
	log *logger.Logger,
) *officeservice.Service {
	apiPort := cfg.Server.Port
	if apiPort == 0 {
		apiPort = ports.Backend
	}
	svc := officeservice.NewService(officeservice.ServiceOptions{
		Repo:               repos.Office,
		Logger:             log,
		CfgLoader:          cfgLoader,
		CfgWriter:          cfgWriter,
		WorkspaceCreator:   &taskWorkspaceCreatorAdapter{taskSvc: services.Task},
		TaskWorkspace:      services.Task,
		TaskCreator:        &taskCreatorAdapter{taskSvc: services.Task, policy: repos.Office},
		TaskPRs:            &taskPRListerAdapter{gh: services.GitHub},
		APIBaseURL:         fmt.Sprintf("http://localhost:%d/api/v1", apiPort),
		TaskStarter:        newOfficeTaskStarter(orchestratorSvc),
		TaskCanceller:      orchestratorSvc,
		AgentctlBinaryPath: agentctlBinaryPath,
		EventBus:           eventBus,
	})
	svc.SetRunSessionLauncher(newOfficeRunSessionLauncher(repos.Office, runtimeBackend, services.DynamicProfileResolver, log))
	if repos.Office != nil {
		orchestratorSvc.SetAdmittedExecutionSource(&officeRunCapacitySource{runs: repos.Office, grades: services.DynamicProfileResolver})
	}
	wireOfficeRunClaimSessionProbe(svc, repos.Task, runtimeBackend)
	return svc
}

// wireOfficeSvcsDependencies wires inter-service dependencies into the
// OfficeSvcs feature package. Extracted to keep initOfficeServices within
// funlen limits.
func wireOfficeSvcsDependencies(
	services *Services,
	repos *Repositories,
	eventBus bus.EventBus,
	orchestratorSvc *orchestrator.Service,
	agentRegistry *registry.Registry,
) {
	// Wire the workflow-domain decisions store so approve/request-changes
	// route to workflow_step_decisions (ADR 0005 Wave E).
	services.OfficeSvcs.Dashboard.SetDecisionStore(repos.Workflow)
	registerOfficeCompletionPolicy(repos.Task, repos.Office, repos.Workflow)
	if orchestratorSvc != nil && repos.Office != nil {
		orchestratorSvc.SetParentChildrenCompletionWakeRecorder(func(
			ctx context.Context, parentID, childSetKey, generation, operationID string,
		) error {
			return repos.Office.RecordWorkflowChildrenCompletedWake(ctx, parentID, childSetKey, generation, operationID)
		})
	}
	if !repos.Task.CompletionPoliciesConfigured() {
		panic("Office completion gate not configured")
	}
	services.OfficeSvcs.Dashboard.SetTaskHumanDoneCompleter(officeHumanDoneCompleterAdapter{tasks: services.Task})
	// Wire the event bus into the dashboard service for status-change events.
	services.OfficeSvcs.Dashboard.SetEventBus(eventBus)
	services.OfficeSvcs.Channels.SetEventBus(eventBus)
	// Wire the office service as the channel relay's run resolver so
	// relayed-comment activity rows get tagged with the originating
	// run id (Tasks Touched on the run detail page).
	services.OfficeSvcs.Channels.SetRunResolver(services.Office)
	// Wire the office service as the dashboard's run resolver so the
	// synchronous task_status_changed activity write (UpdateTaskStatus)
	// tags its row with the originating run id, matching the async
	// subscriber it replaced.
	services.OfficeSvcs.Dashboard.SetRunResolver(services.Office)
	// Wire the office service as the dashboard's run event appender so a
	// refused agent comment read is recorded on the caller's run, the same
	// way the runtime action surface already records a refused runtime call.
	services.OfficeSvcs.Dashboard.SetRunEventAppender(services.Office)
	// Wire the Office activity projection before task.state_changed events
	// reach the WebSocket broadcaster, so workflow moves have durable timeline
	// data when the frontend refetches the task detail.
	services.Task.SetTaskStateActivityLogger(services.OfficeSvcs.Dashboard)
	// Route an Office task's terminal-step completion through Office's own
	// status pipeline (approval gate included) instead of a raw state write.
	orchestratorSvc.SetOfficeTaskStatusUpdater(services.OfficeSvcs.Dashboard)
	// A human move that would complete an Office task is refused while its
	// approvers are pending.
	services.Task.SetApproverNameResolver(officeApproverNameResolverAdapter{reader: services.OfficeSvcs.Dashboard})
	// Wire the office service as the retry canceller for task reassignment.
	services.OfficeSvcs.Dashboard.SetRetryCanceller(services.Office)
	// Wire the office service as the terminal-shape recorder so a
	// dashboard-driven displaced-run cancellation still counts toward
	// office_loop_terminal_total.
	services.OfficeSvcs.Dashboard.SetTerminalShapeRecorder(services.Office)
	// Wire the office service as the task canceller for status→cancelled hard-cancels.
	services.OfficeSvcs.Dashboard.SetTaskCanceller(services.Office)
	if services.Task != nil {
		services.OfficeSvcs.TaskWriter = services.Task
	}
	// Route the Office "No parent" mutation through the canonical task detach
	// operation so inherited workspace sharing remains valid.
	services.OfficeSvcs.Dashboard.SetTaskDetacher(services.Task)
	// A user's Done request on a task before its final workflow step moves the
	// task to that step through the human move path.
	if services.Workflow != nil {
		services.OfficeSvcs.Dashboard.SetTaskFinalStepMover(officeFinalStepMoverAdapter{tasks: services.Task, steps: services.Workflow})
	}
	// Publish task.updated for Office status changes so WS-driven UI outside
	// the Office board (All-Workflows kanban, task views, task/statussummary)
	// sees the mutation instead of rendering stale state until a refetch.
	services.OfficeSvcs.Dashboard.SetTaskLifecyclePublisher(services.Task)
	services.OfficeSvcs.Dashboard.SetTaskStateChangePublisher(services.Task)
	// Human assignee writes from the office PATCH surface go through the task
	// service, which authorizes the caller and validates the assignee. That
	// route carries no :wsId, so it is not covered by the office
	// workspace-scope middleware and must not write the column directly.
	services.OfficeSvcs.Dashboard.SetHumanAssigneeWriter(services.Task)
	// Wire the reactivity pipeline so property mutations queue downstream runs.
	services.OfficeSvcs.Dashboard.SetReactivityApplier(
		officescheduler.NewDashboardReactivityAdapter(services.OfficeSvcs.Scheduler),
	)
	// Wire the approval-flow run queuer so decisions trigger
	// task_changes_requested / task_ready_to_close runs.
	services.OfficeSvcs.Dashboard.SetApprovalReactivityQueuer(
		officescheduler.NewDashboardApprovalAdapter(services.OfficeSvcs.Scheduler),
	)
	// Wire the office session terminator so participation removal flips the
	// (task, agent) session row to COMPLETED.
	officeSessionTerm := orchestratorSvc.OfficeSessionTerminator()
	services.OfficeSvcs.Dashboard.SetSessionTerminator(officeSessionTerm)
	services.OfficeSvcs.Agents.SetSessionTerminator(officeSessionTerm)
	if services.OfficeSvcs.ConfigSync != nil {
		services.OfficeSvcs.ConfigSync.SetSessionTerminator(officeSessionTerm)
	}
	// Wire the failure notifier so reassignments auto-dismiss the
	// prior (task, agent) inbox entry.
	services.OfficeSvcs.Dashboard.SetFailureNotifier(services.Office)
	// Wire the failure-tracking inbox source + dismiss handler so the
	// inbox surfaces agent_run_failed / agent_paused_after_failures rows.
	services.OfficeSvcs.Dashboard.SetFailureInboxSource(
		newOfficeFailureInboxAdapter(services.Office),
	)
	services.OfficeSvcs.Dashboard.SetMarkFixedHandler(services.Office)
	wireOfficeProviderRouting(services, repos, orchestratorSvc, eventBus, agentRegistry)
}

// wireOfficeProviderRouting builds the routing resolver + TaskStarter
// adapter and wires the scheduler.SchedulerService as the office
// service's routing dispatcher. No-op effect on non-routing launches
// because the resolver short-circuits when no workspace has routing
// enabled.
func wireOfficeProviderRouting(
	services *Services,
	repos *Repositories,
	orchestratorSvc *orchestrator.Service,
	eventBus bus.EventBus,
	agentRegistry *registry.Registry,
) {
	scheduler := services.OfficeSvcs.Scheduler
	resolver := routing.NewResolver(&officeRoutingRepoAdapter{repo: repos.Office}, nil)
	resolver.SetExecutionProfileStore(repos.AgentSettings, agentRegistry)
	scheduler.SetResolver(resolver)
	orchestratorSvc.SetOfficeLaunchProfilePreview((&officeLaunchProfilePreview{
		agents: repos.Office, resolver: resolver,
	}).Preview)
	scheduler.SetTaskStarter(&schedulerTaskStarterAdapter{orch: orchestratorSvc})
	scheduler.SetRunSessionLauncher(services.Office.RunSessionLauncherHandle())
	scheduler.SetEventBus(eventBus)
	services.Office.SetRoutingDispatcher(scheduler)

	provider := routing.NewProvider(repos.Office, agentRegistry, resolver, scheduler)
	provider.SetExecutionProfileStore(repos.AgentSettings)
	services.OfficeSvcs.Dashboard.SetRoutingProvider(provider)
	services.OfficeSvcs.Dashboard.SetRouteAttemptLister(repos.Office)
	if services.Workflow != nil {
		services.Workflow.SetImportExclusionAdvisor(&importExclusionAdvisorAdapter{setup: provider})
		services.OfficeSvcs.Dashboard.SetSeatAuthorExclusionWriter(&seatExclusionWriterAdapter{
			workflow:  services.Workflow,
			publisher: stepevents.NewPublisher(eventBus, "office-routing", logger.Default()),
		})
	}
	services.OfficeSvcs.Agents.SetKnownProvidersFn(func() []routing.ProviderID {
		return routing.KnownProviders(agentRegistry)
	})
}

// officeRoutingRepoAdapter satisfies routing.Repo over the office
// sqlite repo. Lives here (not in the routing package) so the routing
// package stays repo-agnostic.
type officeRoutingRepoAdapter struct {
	repo *officesqlite.Repository
}

// GetWorkspaceRouting returns the routing configuration for a workspace.
func (a *officeRoutingRepoAdapter) GetWorkspaceRouting(
	ctx context.Context, workspaceID string,
) (*routing.WorkspaceConfig, error) {
	return a.repo.GetWorkspaceRouting(ctx, workspaceID)
}

// ListProviderHealth returns the provider health statuses for a workspace.
func (a *officeRoutingRepoAdapter) ListProviderHealth(
	ctx context.Context, workspaceID string,
) ([]officemodels.ProviderHealth, error) {
	return a.repo.ListProviderHealth(ctx, workspaceID)
}

// schedulerTaskStarterAdapter satisfies scheduler.TaskStarter against
// the orchestrator service.
type schedulerTaskStarterAdapter struct {
	orch *orchestrator.Service
}

// The production routed-launch adapter is required to satisfy
// TaskStarterWithSession — no silent fallback to a session-less launch
// (AC-OFFICE-LOOP-LIVENESS-002.7). A compile-time assertion pins this
// harder than a runtime wiring test: dropping the method fails the
// build, not just a test run.
var _ officescheduler.TaskStarterWithSession = (*schedulerTaskStarterAdapter)(nil)

// StartTask starts a task on the orchestrator with the given launch parameters.
func (a *schedulerTaskStarterAdapter) StartTask(
	ctx context.Context,
	taskID, agentProfileID, executorID, executorProfileID string,
	priority, prompt, workflowStepID string,
	planMode bool, attachments []interface{},
) error {
	_, err := a.orch.StartTask(ctx, taskID, agentProfileID,
		executorID, executorProfileID, priority, prompt,
		workflowStepID, planMode, false, nil)
	return err
}

// StartTaskWithRoute starts a task on the orchestrator with an explicit launch
// context and route override.
func (a *schedulerTaskStarterAdapter) StartTaskWithRoute(
	ctx context.Context,
	taskID, agentProfileID string,
	launch officescheduler.LaunchContext,
	route officescheduler.RouteOverride,
) error {
	_, err := a.startTaskWithRoute(ctx, taskID, agentProfileID, launch, route)
	return err
}

// StartTaskWithRouteReturningSession implements
// officescheduler.TaskStarterWithSession so the routed launch path can
// persist the session id it started (AC-OFFICE-LOOP-LIVENESS-002.7).
func (a *schedulerTaskStarterAdapter) StartTaskWithRouteReturningSession(
	ctx context.Context,
	taskID, agentProfileID string,
	launch officescheduler.LaunchContext,
	route officescheduler.RouteOverride,
) (string, error) {
	execution, err := a.startTaskWithRoute(ctx, taskID, agentProfileID, launch, route)
	if errors.Is(err, orchestrator.ErrCeilingLaunchDeferred) {
		return "", officeservice.ErrLaunchDeferredByCapacity
	}
	if err != nil || execution == nil {
		return "", err
	}
	return execution.SessionID, nil
}

func (a *schedulerTaskStarterAdapter) startTaskWithRoute(
	ctx context.Context,
	taskID, agentProfileID string,
	launch officescheduler.LaunchContext,
	route officescheduler.RouteOverride,
) (*orchexecutor.TaskExecution, error) {
	return a.orch.StartTaskWithRoute(ctx, taskID, agentProfileID,
		orchestratorLaunchContext(launch),
		orchexecutor.RouteOverride{
			ExecutionProfileID: route.ExecutionProfileID,
			ProviderID:         route.ProviderID,
			Model:              route.Model,
			Tier:               route.Tier,
			Mode:               route.Mode,
			Flags:              route.Flags,
			Env:                route.Env,
		})
}

// launchSafetyLimits bundles the boot-time-resolved
// REQ-OFFICE-LAUNCH-SAFETY / REQ-OFFICE-BACKPRESSURE-003 operator
// overrides, mirroring the tickInterval pre-resolve-then-pass pattern
// startSchedulingRuntime already uses for office.schedulerTickMs: every
// field here is read once from cfg at startup and handed to the owning
// repository/service via its SetXxx method, never polled at runtime.
type launchSafetyLimits struct {
	claim                     runssqlite.ClaimSafetyLimits
	maxCausationDepth         int
	selfTriggerAllowance      int
	selfTriggerTotalAllowance int
	gateFailureThreshold      int
}

func launchSafetyLimitsFromConfig(cfg *config.Config) launchSafetyLimits {
	return launchSafetyLimits{
		claim: runssqlite.ClaimSafetyLimits{
			MaxConcurrentInstance:  cfg.Office.MaxConcurrentInstance,
			MaxConcurrentWorkspace: cfg.Office.MaxConcurrentWorkspace,
			WorkspaceBudgetPerHour: cfg.Office.WorkspaceBudgetPerHour,
			RoutineBudgetPerHour:   cfg.Office.RoutineBudgetPerHour,
			PromotionAge:           time.Duration(cfg.Office.PromotionAgeMinutes) * time.Minute,
		},
		maxCausationDepth:         cfg.Office.MaxCausationDepth,
		selfTriggerAllowance:      cfg.Office.SelfTriggerAllowance,
		selfTriggerTotalAllowance: cfg.Office.SelfTriggerTotalAllowance,
		gateFailureThreshold:      cfg.Office.GateFailureThreshold,
	}
}

// startSchedulingRuntime wires the backend-wide runs service, workflow engine
// dispatcher, runs scheduler, and shared cron loop. Office recovery is attached
// only when Office feature services were initialized and runs after dispatcher
// wiring but before scheduling workers start.
func startSchedulingRuntime(
	ctx context.Context,
	repos *Repositories,
	services *Services,
	eventBus bus.EventBus,
	orchestratorSvc *orchestrator.Service,
	runProcessorSvc *officeservice.Service,
	log *logger.Logger,
	tickInterval time.Duration,
	safetyLimits launchSafetyLimits,
) (*schedulingRuntime, error) {
	log.Info("Global run processor wired to orchestrator StartTask")
	orchScheduler := officeservice.NewSchedulerIntegration(
		runProcessorSvc, tickInterval,
	)
	if services.Task != nil {
		orchScheduler.SetTaskCreationAttachmentReader(services.Task)
	}
	// Bind Office credentials to the concrete launch session before dispatch.
	// Deferred starts refresh credentials after their persisted-token redaction.
	orchestratorSvc.SetLaunchCredentialReminter(orchScheduler)
	// Let the run processor settle an Office run whose deferred launch the
	// session ceiling replayed or terminally dropped. The ceiling remains the
	// only launcher; this only records the outcome on the run it queued.
	orchestratorSvc.SetCeilingDeferredLaunchSettler(runProcessorSvc)
	// Office task-handoffs prompt enrichment. The HandoffService is
	// constructed alongside the HTTP routes (helpers.go); we stash the
	// scheduler reference on the Services struct so registerRoutes can
	// wire SetTaskContextProvider once both exist.
	services.OrchScheduler = orchScheduler
	// Wire the runs queue service so office.QueueRun delegates the
	// insert + publish + signal to it (Phase 3 of task-model-unification).
	runsRepo := repos.Office.RunsRepository()
	runsRepo.SetClaimSafetyLimits(safetyLimits.claim)
	runsRepo.SetGateFailureThreshold(safetyLimits.gateFailureThreshold)
	runsSvc := runsservice.New(
		runsRepo, eventBus, log, nil,
	)
	runsSvc.SetLaunchSafetyLimits(safetyLimits.maxCausationDepth, safetyLimits.selfTriggerAllowance, safetyLimits.selfTriggerTotalAllowance)
	runsSvc.SetTaskStepResolver(repos.Office.GetTaskWorkflowStepID)
	runProcessorSvc.SetRunsService(runsSvc)
	// office/scheduler.SchedulerService.QueueRun/QueueRunCtx (approval-resolved
	// and reactivity wakes) also delegate through the same seam, gaining
	// causation resolution and the launch-safety refusal gates
	// (AC-CONSOLIDATION-001.6). services.OfficeSvcs is populated by
	// initOfficeServices before this function runs; nil only when
	// features.office is off, in which case there's no scheduler to wire.
	if services.OfficeSvcs != nil && services.OfficeSvcs.Scheduler != nil {
		services.OfficeSvcs.Scheduler.SetRunsService(runsSvc)
	}
	// Phase 4 (ADR-0004): wire the workflow engine's dependencies and a
	// dispatcher so office event subscribers route through the engine
	// unconditionally.
	engineDispatcher, engineParticipants := wireWorkflowEngineForOffice(
		orchestratorSvc, runProcessorSvc, services.Task, services.Workflow, repos, runsSvc, log,
	)
	if services.OfficeSvcs != nil {
		services.OfficeSvcs.Dashboard.SetWorkflowEngineDispatcher(engineDispatcher)
		// For payload parity with the engine-routed producers, the
		// cascade producer resolves the parent's current step directly,
		// since it never goes through the engine.
		services.OfficeSvcs.Scheduler.SetWorkflowStepGetter(services.Workflow)
		// Same parity need for queue_run_for_each_participant: cascade must
		// see the exact seats the engine's own fan-out would resolve, so it
		// is wired the same engine.ParticipantStore instance.
		services.OfficeSvcs.Scheduler.SetParticipantStore(engineParticipants)
		// Gate the remaining task_assigned producers (assignment events,
		// the unstarted-task recovery sweep, and the onboarding task's
		// initial wake) to steps that actually auto-start an agent — see
		// shared.IsAssignmentWakeEligible. Workspaces and TreeControls are
		// the same *service.Service singleton, so one call wires both the
		// event-subscriber and recovery-sweep code paths.
		services.OfficeSvcs.Workspaces.SetWorkflowStepGetter(services.Workflow)
		if services.OfficeSvcs.Onboarding != nil {
			services.OfficeSvcs.Onboarding.SetWorkflowStepGetter(services.Workflow)
		}
	}
	if services.Office != nil {
		// Settle deferred agent failures only after the workflow engine
		// dispatcher is wired, so a restored permanent failure can dispatch its
		// configured on_agent_error workflow before scheduling workers start.
		if err := services.Office.ReconcileAgentErrorSessionVerdicts(ctx); err != nil {
			return nil, fmt.Errorf("reconcile Office agent-error session verdicts: %w", err)
		}
	}
	// Start the runs scheduler (tick + signal listener). It drives
	// orchScheduler.Tick on both periodic ticks and event-driven signals.
	runScheduler := runsscheduler.New(
		orchScheduler, runsSvc.SubscribeSignal(),
		tickInterval, log,
	)
	startup.AfterReady(ctx, func() { runScheduler.Start(ctx) })
	log.Info("Runs scheduler started",
		zap.Duration("tick", tickInterval))
	// Phase 5 (ADR-0004): start the shared cron loop. The routines handler
	// degrades to a no-op when routineSvc is nil, so omitting Office's
	// scheduler is safe when features.office is off.
	var officeRoutines *officeroutines.RoutineService
	if services.OfficeSvcs != nil {
		officeRoutines = services.OfficeSvcs.Routines
	}
	var officeRecovery schedulercron.Handler
	var parentWakeReconciler schedulercron.Handler
	if services.Office != nil {
		officeRecovery = officeservice.NewOfficeRecoveryHandler(orchScheduler)
		parentWakeReconciler = officeservice.NewParentWakeReconciler(orchScheduler)
	}
	cronLoop := startCronScheduler(
		ctx, repos, engineDispatcher, officeRoutines, officeRecovery, parentWakeReconciler, log,
	)
	return &schedulingRuntime{runs: runScheduler, cron: cronLoop}, nil
}

// wireWorkflowEngineForOffice composes the Phase 2 (ADR-0004)
// dependencies the workflow engine needs to evaluate office triggers,
// then builds an engine-dispatcher and hands it to the office service.
//
// Engine options wired here:
//   - RunQueueAdapter        — runs service (Phase 3.1)
//   - ParticipantStore       — workflow_step_participants
//   - DecisionStore          — workflow_step_decisions
//   - PrimaryAgentResolver   — current task runner / workflow_steps.agent_profile_id
//   - CEOAgentResolver       — agent_profiles WHERE role='ceo' AND workspace_id != ”
//   - ParticipantSeatWriter  — workflow_step_participants (REQ-OFFICE-REVIEW-SEATS-001)
//   - ParticipantSeatCaster  — casting resolution over workspace CEO agents (REQ-OFFICE-REVIEW-SEATS-002)
//   - AgentProfileResolver   — drops a required seat whose agent profile was deleted since casting (REQ-OFFICE-REVIEW-SEATS-004.3)
//
// The orchestrator's engine is rebuilt with these options applied, then
// the office service is given a dispatcher pointing at it. The four
// task-scoped event subscribers (comment, blockers_resolved,
// children_completed, approval_resolved) route through the engine
// unconditionally after Phase 4.
func wireWorkflowEngineForOffice(
	orchestratorSvc *orchestrator.Service,
	officeSvc *officeservice.Service,
	taskSvc *taskservice.Service,
	workflowSvc *workflowservice.Service,
	repos *Repositories,
	runsSvc *runsservice.Service,
	log *logger.Logger,
) (*officeenginedispatcher.Dispatcher, workflowengine.ParticipantStore) {
	// Build the workflow-domain adapters.
	participants := workflowadapters.NewParticipantAdapter(repos.Workflow)
	decisions := workflowadapters.NewDecisionAdapter(repos.Workflow)
	primary := workflowadapters.NewPrimaryAgentAdapter(repos.Workflow)
	// Office-domain CEO resolver.
	ceo := officeengineadapters.NewCEOAgentAdapter(repos.Office)
	// Phase 8 delegation adapters: task creator + workflow switcher.
	taskCreator := officeengineadapters.NewTaskCreatorAdapter(
		repos.Task, &childTaskCreatorAdapter{taskSvc: taskSvc, policy: repos.Office})
	// AC-OFFICE-RUN-CAUSATION-001.24: a child task created by a workflow
	// step's create_child_task action must carry its parent's causation
	// lineage forward instead of silently rooting at depth 0.
	taskCreator.SetCarrierResolver(officeSvc)
	workflowSwitcher := officeengineadapters.NewWorkflowSwitcherAdapter(
		&startStepResolverAdapter{svc: workflowSvc}, repos.Task)
	// Wire each dependency via its dedicated setter so the orchestrator
	// captures it both for engine.With* options and for the Phase 2 / 8
	// callback registry.
	orchestratorSvc.SetEngineRunQueue(&runsServiceEngineAdapter{svc: runsSvc, officeSvc: officeSvc})
	orchestratorSvc.SetEngineParticipantStore(participants)
	orchestratorSvc.SetEngineDecisionStore(decisions)
	orchestratorSvc.SetEngineCEOResolver(ceo)
	orchestratorSvc.SetPrimaryAgentResolver(primary)
	orchestratorSvc.SetEngineTaskCreator(taskCreator)
	orchestratorSvc.SetEngineWorkflowSwitcher(workflowSwitcher)
	// REQ-OFFICE-REVIEW-SEATS-001/-002: the writer persists seats; the
	// caster resolves who fills them via the casting resolution algorithm
	// (system design "Casting resolution") over the workspace's CEO agents,
	// falling back to the task's runner when none are eligible.
	orchestratorSvc.SetEngineParticipantSeatWriter(workflowadapters.NewParticipantSeatWriterAdapter(repos.Workflow))
	orchestratorSvc.SetEngineParticipantSeatCaster(officeengineadapters.NewSeatCasterAdapter(repos.Office, repos.Workflow))
	// REQ-OFFICE-REVIEW-SEATS-004.3: drop a required seat whose agent profile
	// was deleted after casting, rather than waiting forever on it.
	orchestratorSvc.SetEngineAgentProfileResolver(officeengineadapters.NewAgentProfileResolverAdapter(repos.Office))
	// REQ-OFFICE-STALL-VISIBILITY-002: the decision-waiting detector's
	// false-positive guard. Without this the detector reports nothing rather
	// than reporting tasks it cannot prove are idle.
	orchestratorSvc.SetOfficeRunInFlightReader(repos.Office)
	eng := orchestratorSvc.WorkflowEngine()
	if eng == nil {
		log.Warn("workflow engine not initialised; office engine dispatcher disabled")
		return nil, nil
	}
	// Build the dispatcher. The session resolver is the task repo,
	// which exposes GetActiveTaskSessionByTaskID.
	dispatcher := officeenginedispatcher.New(eng, repos.Task, log)
	officeSvc.SetWorkflowEngineDispatcher(dispatcher)
	log.Info("workflow engine dispatcher wired for office")

	repos.Task.SetStepEntryDispatcher(&engineStepEntryDispatcherAdapter{engineProvider: orchestratorSvc, log: log})
	log.Info("step entry dispatcher wired for workflow engine")

	return dispatcher, participants
}

// workflowEngineProvider is the seam engineStepEntryDispatcherAdapter reads
// the engine through. orchestrator.Service.WorkflowEngine satisfies it
// structurally. Declared as an interface (rather than holding a
// *workflowengine.Engine field directly) so the adapter always reads the
// engine that is current *at dispatch time*, not whatever engine existed at
// boot-wiring time — see DispatchStepEntry.
type workflowEngineProvider interface {
	WorkflowEngine() *workflowengine.Engine
}

// engineStepEntryDispatcherAdapter adapts (*engine.Engine).DispatchStepEntry
// to tasksqlite.StepEntryDispatcher, the seam every registered
// step-transition writer calls synchronously after its own commit. See
// docs/specs/office/system-design/step-entry-sequence-execution.md.
type engineStepEntryDispatcherAdapter struct {
	engineProvider workflowEngineProvider
	log            *logger.Logger
}

// DispatchStepEntry runs the step's session-independent on_enter sequence and
// logs the entry identity, step, attempted action kinds, and any failure
// reason (design's Observability section). Excluded (session-shaped) kinds
// are not logged here — DispatchStepEntry itself skips them silently, which
// is the contract, not an anomaly to report.
//
// The engine is resolved from engineProvider on every call, not captured at
// construction time: wireWorkflowEngineForOffice runs from
// startSchedulingRuntime, which executes before later boot wiring (e.g.
// SetReviewRunner) calls orchestrator.Service.reinitWorkflowEngine, which
// REPLACES s.workflowEngine with a new *engine.Engine rather than mutating
// the existing one. A captured pointer would permanently miss any callback
// registered by a Set* call that runs after this adapter is built —
// concretely, run_code_review would silently no-op on every step-entry
// dispatch, since buildWorkflowCallbacks only registers
// ActionRunCodeReview once SetReviewRunner has been called. This mirrors
// switchWorkflowDispatcher's existing lazy read of svc.workflowEngine
// (workflow_callbacks.go).
func (a *engineStepEntryDispatcherAdapter) DispatchStepEntry(ctx context.Context, taskID, workflowID, stepID, entryID string, markerEntryID int64) {
	eng := a.engineProvider.WorkflowEngine()
	if eng == nil {
		a.log.Warn("step entry dispatch skipped: workflow engine not initialised",
			zap.String("task_id", taskID),
			zap.String("workflow_id", workflowID),
			zap.String("step_id", stepID),
			zap.String("entry_id", entryID))
		return
	}
	results := eng.DispatchStepEntry(ctx, taskID, workflowID, stepID, entryID, markerEntryID)
	for _, result := range results {
		fields := []zap.Field{
			zap.String("task_id", taskID),
			zap.String("workflow_id", workflowID),
			zap.String("step_id", stepID),
			zap.String("entry_id", entryID),
			zap.String("action_kind", string(result.Kind)),
		}
		if result.Err != nil {
			a.log.Warn("step entry action failed", append(fields, zap.Error(result.Err))...)
			continue
		}
		a.log.Debug("step entry action dispatched", fields...)
	}
}

// runsServiceEngineAdapter bridges runs/service.Service.QueueRun (which
// takes runs/service.QueueRunRequest) to engine.RunQueueAdapter (which
// takes engine.QueueRunRequest). The queue fields are intentionally duplicated
// so neither package imports the other. The engine request also carries the
// source task for cross-task actions; the adapter consumes that field while
// translating the request and does not pass it to the runs service.
type runsServiceEngineAdapter struct {
	svc *runsservice.Service
	// officeSvc sources the actor and causation lineage for every
	// request. The target task is req.TaskID; the source task is
	// req.CausingTaskID when a queue_run action targets another task.
	// When req.CausingStepTransitionID is set (a step-entry wake —
	// DispatchStepEntry or the Office auto-start path), the carrier
	// resolves from that task_step_transitions ledger row via
	// TaskBoundaryCarrierForStepTransition instead, since a step-entry
	// action has no claimed-run scope to key off
	// (AC-OFFICE-RUN-CAUSATION-001.25). Otherwise the carrier is resolved
	// from the source task, preferring the run currently claimed against
	// that task by req.CausingAgentProfileID over the task's own
	// already-resolved carrier — the same live-run preference
	// office/service.TaskBoundaryCarrierMetadata applies for
	// create_child_task, needed here so a chain of queue_run actions also
	// advances the causation depth hop by hop. Nil only in tests that
	// construct this adapter directly.
	officeSvc *officeservice.Service
}

// QueueRun enqueues a run, translating the engine's QueueRunRequest into the
// runs-service request shape.
func (a *runsServiceEngineAdapter) QueueRun(
	ctx context.Context, req workflowengine.QueueRunRequest,
) (workflowengine.QueueOutcome, error) {
	var carrier officeservice.TaskBoundaryCarrier
	causingTaskID := strings.TrimSpace(req.CausingTaskID)
	if causingTaskID == "" {
		causingTaskID = req.TaskID
	}
	causingStepTransitionID := strings.TrimSpace(req.CausingStepTransitionID)
	if a.officeSvc != nil && causingTaskID != "" {
		if causingStepTransitionID != "" {
			carrier = a.officeSvc.TaskBoundaryCarrierForStepTransition(ctx, causingTaskID, causingStepTransitionID)
		} else {
			carrier = a.officeSvc.TaskBoundaryCarrierForRunQueue(ctx, causingTaskID, req.CausingAgentProfileID)
		}
	}
	if carrier.ActorKind == "" {
		carrier.ActorKind = runsmodels.ActorKindSystem
	}
	humanRooted := carrier.HumanRooted
	outcome, err := a.svc.QueueRun(ctx, runsservice.QueueRunRequest{
		AgentProfileID:        req.AgentProfileID,
		TaskID:                req.TaskID,
		WorkflowStepID:        req.WorkflowStepID,
		Reason:                req.Reason,
		IdempotencyKey:        req.IdempotencyKey,
		Payload:               req.Payload,
		ActorKind:             carrier.ActorKind,
		ActorID:               carrier.ActorID,
		RoutineID:             carrier.RoutineID,
		CarrierHumanRooted:    &humanRooted,
		CarrierCreatingRunID:  carrier.CreatingRunID,
		CarrierCausationID:    carrier.CausationID,
		CarrierCausationDepth: carrier.CausationDepth,
		WakeWaveKey:           req.WaveKey,
		WakeWaveString:        req.WaveString,
	})
	return workflowengine.QueueOutcome(outcome), err
}

// wireRuntimeSkillDeployer plugs the runtime-tier SkillDeployer into the
// lifecycle manager (ADR 0005 Wave E). The deployer bridges office's
// skills repo + instructions repo to the runtime via small adapters in
// internal/office/skills, so kanban and office launches share a single
// skill-deploy code path. A non-nil promptSvc expands saved-prompt
// references in delivered skills. A nil officeSvc / repo leaves the manager
// with the Wave A no-op deployer.
func wireRuntimeSkillDeployer(
	lifecycleMgr *lifecycle.Manager,
	agentRegistry *registry.Registry,
	officeRepo *officesqlite.Repository,
	officeSvc *officeservice.Service,
	promptSvc *promptservice.Service,
	basePath string,
	log *logger.Logger,
) {
	if lifecycleMgr == nil || officeSvc == nil || officeRepo == nil {
		return
	}
	skillReader := officeskills.NewSkillReaderAdapter(officeSvc)
	if promptSvc != nil {
		skillReader = skillReader.WithPromptReferenceExpander(promptSvc, log.Zap())
	}
	deployer, err := runtimeskill.New(runtimeskill.Config{
		Logger:                  log,
		BasePath:                basePath,
		SkillReader:             skillReader,
		InstructionLister:       officeskills.NewInstructionListerAdapter(officeRepo),
		ProjectSkillDirResolver: makeProjectSkillDirResolver(agentRegistry),
		WorkspaceSlugFn:         makeWorkspaceSlugFn(),
	})
	if err != nil {
		log.Warn("failed to construct runtime skill deployer; launches will skip skill delivery",
			zap.Error(err))
		return
	}
	lifecycleMgr.SetSkillDeployer(lifecycle.NewSkillDeployerAdapter(deployer))
	log.Info("Runtime skill deployer wired into lifecycle manager")
}

// makeProjectSkillDirResolver returns a runtimeskill.ProjectSkillDirResolver
// backed by the agent registry. The agent type ID equals the agent_id on
// the agent_profiles row after ADR 0005 — we look up the agent and read
// its declared ProjectSkillDir, falling back to the runtime default.
func makeProjectSkillDirResolver(reg *registry.Registry) runtimeskill.ProjectSkillDirResolver {
	if reg == nil {
		return nil
	}
	return func(agentTypeID string) string {
		ag, ok := reg.Get(agentTypeID)
		if !ok {
			return ""
		}
		if rt := ag.Runtime(); rt != nil && rt.ProjectSkillDir != "" {
			return rt.ProjectSkillDir
		}
		return ""
	}
}

// makeUserSkillDirResolver returns a provider user-skill-dir resolver backed by
// the agent registry. Providers that do not declare a user skill dir are omitted
// from discovery.
func makeUserSkillDirResolver(reg *registry.Registry) officeskills.UserSkillDirResolver {
	if reg == nil {
		return nil
	}
	return func(provider string) (string, bool) {
		ag, ok := reg.Get(provider)
		if !ok {
			return "", false
		}
		if rt := ag.Runtime(); rt != nil && rt.UserSkillDir != "" {
			return rt.UserSkillDir, true
		}
		return "", false
	}
}

// makeWorkspaceSlugFn returns a slug-resolver that maps a workspace ID
// to a slug used in on-host runtime paths. The office stack is currently
// single-workspace-per-install, so every ID resolves to the constant
// "default". When multi-workspace lands, this becomes a real lookup
// against officesqlite.Repository (e.g. GetWorkspaceNameByID) — until
// then we deliberately ignore the workspace ID rather than passing a
// repo dependency that has nothing to query.
func makeWorkspaceSlugFn() func(string) string {
	return func(string) string { return "default" }
}

// initOfficeConfigLoader initialises the filesystem config loader, writes
// officeFailureInboxAdapter forwards from the office Service (which
// returns service-package row types) to the dashboard
// FailureInboxSource interface (which expects dashboard-package row
// types). Trivial conversion — dashboard intentionally avoids
// importing the office repo or service so the package boundary stays
// clean.
type officeFailureInboxAdapter struct {
	svc *officeservice.Service
}

// newOfficeFailureInboxAdapter wraps an office service in the dashboard
// failure-inbox adapter so its rows can be served through the dashboard API.
func newOfficeFailureInboxAdapter(svc *officeservice.Service) *officeFailureInboxAdapter {
	return &officeFailureInboxAdapter{svc: svc}
}

// ListFailedRunInboxRows returns the failed-run inbox rows for a workspace and
// user, mapped into the dashboard failure-inbox row type.
func (a *officeFailureInboxAdapter) ListFailedRunInboxRows(
	ctx context.Context, workspaceID, userID string,
) ([]officedashboard.FailureInboxRow, error) {
	rows, err := a.svc.ListFailedRunInboxRows(ctx, workspaceID, userID)
	if err != nil {
		return nil, err
	}
	out := make([]officedashboard.FailureInboxRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, officedashboard.FailureInboxRow{
			Kind:           "agent_run_failed",
			ItemID:         r.RunID,
			AgentProfileID: r.AgentProfileID,
			AgentName:      r.AgentName,
			TaskID:         r.TaskID,
			ErrorMessage:   r.ErrorMessage,
			FailedAt:       r.FailedAt,
		})
	}
	return out, nil
}

// ListPausedAgentInboxRows returns the paused-agent inbox rows for a workspace
// and user, mapped into the dashboard failure-inbox row type.
func (a *officeFailureInboxAdapter) ListPausedAgentInboxRows(
	ctx context.Context, workspaceID, userID string,
) ([]officedashboard.FailureInboxRow, error) {
	rows, err := a.svc.ListPausedAgentInboxRows(ctx, workspaceID, userID)
	if err != nil {
		return nil, err
	}
	out := make([]officedashboard.FailureInboxRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, officedashboard.FailureInboxRow{
			Kind:                "agent_paused_after_failures",
			ItemID:              r.AgentID,
			AgentProfileID:      r.AgentID,
			AgentName:           r.AgentName,
			PauseReason:         r.PauseReason,
			ConsecutiveFailures: r.ConsecutiveFailures,
			FailedAt:            r.UpdatedAt,
		})
	}
	return out, nil
}

// bundled skills, and registers shutdown cleanup for symlinks.
func initOfficeConfigLoader(
	basePath string, log *logger.Logger, addCleanup func(func() error),
) (*configloader.ConfigLoader, *configloader.FileWriter) {
	cfgLoader := configloader.NewConfigLoader(basePath)
	if err := cfgLoader.Load(); err != nil {
		log.Error("Failed to load office config from filesystem", zap.Error(err))
	} else {
		log.Info("Office config loaded from filesystem",
			zap.String("base_path", basePath),
			zap.Int("workspaces", len(cfgLoader.GetWorkspaces())))
	}
	if err := configloader.EnsureBundledSkills(basePath); err != nil {
		log.Error("Failed to write bundled skills", zap.Error(err))
	} else {
		slugs, _ := configloader.BundledSkillSlugs()
		log.Info("Bundled skills ensured", zap.Strings("slugs", slugs))
	}
	return cfgLoader, configloader.NewFileWriter(basePath, cfgLoader)
}

// syncSystemSkills reconciles the office_skills table against the
// embedded bundled skill set for every known workspace. Pulls the
// workspace list from the task service (workspace ids are shared
// across task + office persistence). Failures are logged but do not
// gate startup — system skills are surfaced lazily by the Skills
// page, which simply shows an empty System group until a later
// retry succeeds.
func syncSystemSkills(
	ctx context.Context,
	repo *officesqlite.Repository,
	services *Services,
	log *logger.Logger,
) {
	workspaces, err := services.Task.ListWorkspaces(ctx)
	if err != nil {
		log.Error("system skill sync: list workspaces", zap.Error(err))
		return
	}
	ids := make([]string, 0, len(workspaces))
	for _, w := range workspaces {
		ids = append(ids, w.ID)
	}
	if _, err := officeskills.SyncSystemSkills(ctx, repo, ids, nil, log); err != nil {
		log.Error("system skill sync failed", zap.Error(err))
	}
}

// backfillAgentDefaultSkills delegates to the agents service so each
// workspace's existing agents inherit the system-skill defaults for
// their role when their desired_skills array is empty. Errors per
// workspace are absorbed inside the service call; startup must not
// fail because of a curated-list edge case.
func backfillAgentDefaultSkills(
	ctx context.Context,
	services *Services,
	log *logger.Logger,
) {
	if services.OfficeSvcs == nil || services.OfficeSvcs.Agents == nil {
		return
	}
	workspaces, err := services.Task.ListWorkspaces(ctx)
	if err != nil {
		log.Error("backfill default skills: list workspaces", zap.Error(err))
		return
	}
	for _, w := range workspaces {
		services.OfficeSvcs.Agents.BackfillDefaultSkillsForWorkspace(ctx, w.ID)
	}
}

// newOfficeTaskStarter adapts the orchestrator launch methods to the Office
// task starter interfaces, including TaskStarterWithLaunchContextSession, so
// the direct (non-routed) path forwards per-run skills and causation and
// persists the session id the orchestrator's *executor.TaskExecution already
// carries (AC-OFFICE-LOOP-LIVENESS-002.7) instead of discarding it. Extracted
// from initOfficeServices to keep that function under the funlen cap.
func newOfficeTaskStarter(orchestratorSvc *orchestrator.Service) officeservice.TaskStarter {
	return &officeOrchestratorTaskStarter{orch: orchestratorSvc}
}

func orchestratorLaunchContext(launch officeservice.LaunchContext) orchexecutor.LaunchContext {
	return orchexecutor.LaunchContext{
		ExecutorID:           launch.ExecutorID,
		ExecutorProfileID:    launch.ExecutorProfileID,
		Priority:             launch.Priority,
		CausingRunID:         launch.CausingRunID,
		SessionPrepared:      launch.SessionPrepared,
		Prompt:               launch.Prompt,
		WorkflowStepID:       launch.WorkflowStepID,
		PlanMode:             launch.PlanMode,
		Attachments:          launch.Attachments,
		Env:                  launch.Env,
		AdditionalSkillSlugs: append([]string(nil), launch.AdditionalSkillSlugs...),
		TargetSessionID:      launch.TargetSessionID,
	}
}

// officeOrchestratorTaskStarter satisfies officeservice.TaskStarter,
// TaskStarterWithEnv, TaskStarterWithLaunchContext, TaskStarterWithSession,
// and TaskStarterWithLaunchContextSession against the orchestrator service's
// direct launch path.
type officeOrchestratorTaskStarter struct {
	orch *orchestrator.Service
}

// The production direct-launch adapter is required to satisfy
// TaskStarterWithLaunchContextSession for the same reason as the routed
// adapter above (AC-OFFICE-LOOP-LIVENESS-002.7): the session id must be
// recorded unconditionally, whether or not the launch also carries skills.
var _ officeservice.TaskStarterWithLaunchContextSession = (*officeOrchestratorTaskStarter)(nil)

// StartTask implements officeservice.TaskStarter.
func (a *officeOrchestratorTaskStarter) StartTask(
	ctx context.Context, taskID, agentProfileID, executorID,
	executorProfileID string, priority string, prompt, workflowStepID string,
	planMode bool, attachments []v1.MessageAttachment,
) error {
	_, err := a.startTaskWithEnvAndSkills(ctx, taskID, agentProfileID, executorID,
		executorProfileID, priority, prompt, workflowStepID, planMode, attachments, nil, nil)
	return err
}

// StartTaskWithEnv implements officeservice.TaskStarterWithEnv.
func (a *officeOrchestratorTaskStarter) StartTaskWithEnv(
	ctx context.Context, taskID, agentProfileID, executorID,
	executorProfileID string, priority string, prompt, workflowStepID string,
	planMode bool, attachments []v1.MessageAttachment, env map[string]string,
) error {
	_, err := a.startTaskWithEnvAndSkills(ctx, taskID, agentProfileID, executorID,
		executorProfileID, priority, prompt, workflowStepID, planMode, attachments, env, nil)
	return err
}

// StartTaskWithEnvReturningSession implements
// officeservice.TaskStarterWithSession.
func (a *officeOrchestratorTaskStarter) StartTaskWithEnvReturningSession(
	ctx context.Context, taskID, agentProfileID, executorID,
	executorProfileID string, priority string, prompt, workflowStepID string,
	planMode bool, attachments []v1.MessageAttachment, env map[string]string,
) (string, error) {
	execution, err := a.startTaskWithEnvAndSkills(ctx, taskID, agentProfileID, executorID,
		executorProfileID, priority, prompt, workflowStepID, planMode, attachments, env, nil)
	if errors.Is(err, orchestrator.ErrCeilingLaunchDeferred) {
		return "", officeservice.ErrLaunchDeferredByCapacity
	}
	if err != nil || execution == nil {
		return "", err
	}
	return execution.SessionID, nil
}

// StartTaskWithLaunchContext implements officeservice.TaskStarterWithLaunchContext.
func (a *officeOrchestratorTaskStarter) StartTaskWithLaunchContext(
	ctx context.Context, taskID, agentProfileID string, launch officeservice.LaunchContext,
) error {
	_, err := a.orch.StartTaskWithLaunchContext(ctx, taskID, agentProfileID,
		orchestratorLaunchContext(launch))
	return err
}

// StartTaskWithLaunchContextReturningSession implements
// officeservice.TaskStarterWithLaunchContextSession.
func (a *officeOrchestratorTaskStarter) StartTaskWithLaunchContextReturningSession(
	ctx context.Context, taskID, agentProfileID string, launch officeservice.LaunchContext,
) (string, error) {
	execution, err := a.orch.StartTaskWithLaunchContext(ctx, taskID, agentProfileID,
		orchestratorLaunchContext(launch))
	if errors.Is(err, orchestrator.ErrCeilingLaunchDeferred) {
		return "", officeservice.ErrLaunchDeferredByCapacity
	}
	if err != nil || execution == nil {
		return "", err
	}
	return execution.SessionID, nil
}

func (a *officeOrchestratorTaskStarter) startTaskWithEnvAndSkills(
	ctx context.Context, taskID, agentProfileID, executorID,
	executorProfileID string, priority string, prompt, workflowStepID string,
	planMode bool, attachments []v1.MessageAttachment, env map[string]string, additionalSkillSlugs []string,
) (*orchexecutor.TaskExecution, error) {
	return a.orch.StartTaskWithEnvAndSkills(ctx, taskID, agentProfileID,
		executorID, executorProfileID, priority, prompt,
		workflowStepID, planMode, false, attachments, env, additionalSkillSlugs)
}

func (a *officeOrchestratorTaskStarter) GetOpenSessionRecoveryBlock(
	ctx context.Context, sessionID string,
) (*taskmodels.SessionRecoveryBlock, error) {
	return a.orch.GetOpenSessionRecoveryBlock(ctx, sessionID)
}

func (a *officeOrchestratorTaskStarter) GetSessionRecoveryBlock(
	ctx context.Context, blockID string,
) (*taskmodels.SessionRecoveryBlock, error) {
	return a.orch.GetSessionRecoveryBlock(ctx, blockID)
}

// newAgentAuth wraps officeagents.NewAgentAuth with a dev-mode warning when
// no signing key is configured, so the empty-key fallback can't silently
// invalidate agent tokens on every restart in production.
func newAgentAuth(jwtSigningKey string, log *logger.Logger) *officeagents.AgentAuth {
	if jwtSigningKey == "" {
		log.Warn("office.jwtSigningKey is empty; generating an ephemeral key. " +
			"Agent JWTs will be invalidated on every backend restart. " +
			"Set KANDEV_OFFICE_JWTSIGNINGKEY for stable tokens.")
	}
	return officeagents.NewAgentAuth(jwtSigningKey)
}

// buildOfficeFeatureServices creates the feature-level office services used by
// the HTTP handler layer (office.RegisterAllRoutes). The monolithic
// services.Office is passed for shared interfaces during the transition period.
func buildOfficeFeatureServices(
	repo *officesqlite.Repository,
	taskRepo *tasksqlite.Repository,
	settingsRepo settingsstore.Repository,
	cfgLoader *configloader.ConfigLoader,
	cfgWriter *configloader.FileWriter,
	homeDir string,
	agentRegistry *registry.Registry,
	log *logger.Logger,
	services *Services,
	lifecycleMgr *lifecycle.Manager,
	eventBus bus.EventBus,
	jwtSigningKey string,
) *office.Services {
	activity := officeshared.NewActivityLogger(repo, log)
	if services.Office != nil {
		services.Office.SetTaskStateWriter(taskRepo)
		services.Office.SetTaskStateBatchWriter(taskRepo)
		services.Office.SetTaskStateChangePublisher(services.Task)
	}

	agentSvc := officeagents.NewAgentService(repo, log, activity)
	agentSvc.SetEventBus(eventBus)
	agentSvc.SetProfileStore(settingsRepo)
	agentSvc.SetAuth(newAgentAuth(jwtSigningKey, log))
	if services.Office != nil {
		services.Office.SetAgentTokenMinter(agentSvc)
	}
	skillSvc := officeskills.NewSkillService(repo, log, activity, agentSvc, cfgLoader)
	skillSvc.SetUserSkillDirResolver(makeUserSkillDirResolver(agentRegistry))
	projectSvc := officeprojects.NewProjectService(repo, log, activity)
	costSvc := officecosts.NewCostService(repo, log, activity, agentSvc, agentSvc)
	// Office service delegates budget evaluation (pre-execution + post-event)
	// to the costs feature — the only place that owns CRUD for budget policies.
	if services.Office != nil {
		services.Office.SetBudgetChecker(costSvc)
	}
	routineSvc := officeroutines.NewRoutineService(repo, log, activity)
	// PR 3 of office-heartbeat-rework: wire routines into the wakeup
	// dispatcher so the lightweight (taskless) flow enqueues a fresh
	// taskless run, and into the task path so the heavy flow creates a
	// real task in the routine system workflow.
	routineWakeupDispatcher := officewakeup.NewDispatcher(repo, repo, log)
	routineWakeupDispatcher.SetRoutineLookup(repo)
	// services.Office is already assigned (by initOfficeServices, before this
	// function runs) but its runs service is wired later in
	// startSchedulingRuntime — safe because QueueRunFromWakeup only reads
	// that field when Dispatch is actually called, well after startup
	// completes (AC-OFFICE-ENQUEUE-CONSOLIDATION-001.2).
	routineWakeupDispatcher.SetRunQueuer(services.Office)
	if services.Office != nil {
		services.Office.SetWakeupRequestDispatcher(routineWakeupDispatcher)
	}
	routineSvc.SetWakeupEnqueuer(&routineWakeupAdapter{
		repo:       repo,
		dispatcher: routineWakeupDispatcher,
	})
	routineSvc.SetWorkflowEnsurer(&workflowEnsurerAdapter{repo: taskRepo})
	routineSvc.SetTaskCreator(&taskCreatorAdapter{taskSvc: services.Task, policy: repo})
	// office-routine-runs: closes out a heavy routine run when its
	// linked task reaches a terminal step, so the routine's next fire
	// isn't gated by a task that already finished.
	if services.Office != nil {
		services.Office.SetRoutineRunSyncer(routineSvc)
		services.Office.SetRoutineRunTaskStateReader(taskRepo)
	}
	approvalSvc := officeapprovals.NewApprovalService(repo, log, activity, services.Office)
	approvalSvc.SetEventBus(eventBus)
	approvalSvc.SetAgentWriter(agentSvc)
	skillSvc.SetGovernanceSettings(repo)
	skillSvc.SetApprovalCreator(approvalSvc)
	approvalSvc.SetSkillApprovalApplier(skillSvc)
	channelSvc := officechannels.NewChannelService(repo, log, activity, agentSvc)
	configSvc := officeconfig.NewConfigService(repo, cfgLoader, cfgWriter, log, activity)
	dashboardSvc := buildOfficeDashboardService(
		repo, taskRepo, log, activity, agentSvc, costSvc,
		skillSvc, routineSvc, approvalSvc,
		cfgLoader, cfgWriter,
	)
	dashboardSvc.SetWorkspaceLister(services.Task)
	documentSvc := taskservice.NewDocumentService(taskRepo, log)
	onboardingSvc := officeonboarding.NewOnboardingService(
		repo, cfgLoader, cfgWriter, log,
		agentSvc, settingsRepo, agentSvc,
		&taskWorkspaceCreatorAdapter{taskSvc: services.Task},
		&workflowEnsurerAdapter{repo: taskRepo},
		&taskCreatorAdapter{taskSvc: services.Task, policy: repo},
		services.Office,
		&configSyncerAdapter{svc: configSvc},
	)
	onboardingSvc.SetCoordinatorRoutineInstaller(routineSvc)
	schedulerSvc := officescheduler.NewSchedulerService(repo, log, services.Office)
	if services.Office != nil {
		services.Office.SetDeferredAssignmentQueue(schedulerSvc)
	}
	labelSvc := officelabels.NewLabelService(repo)
	gitMgr := configloader.NewGitManager(cfgLoader.BasePath(), cfgLoader, log)
	configSyncSvc := initOfficeConfigSyncService(repo, services.GitHub, services.GitLab, log)

	// Workspace kill switch: one pause gate wired into every launch/gate
	// site (routine dispatch, both QueueRun paths, run processing, and
	// the wakeup dispatcher). services.Office satisfies TaskCanceller
	// (it already delegates to the orchestrator via SetTaskCanceller);
	// services.Task satisfies WorkspaceChecker.
	pauseSvc := officepause.NewService(repo, services.Office, services.Task, log)
	pauseSvc.SetRunExecutionStopper(runtimeapi.New(lifecycleMgr))
	if services.Office != nil {
		runRuntime := runtimeapi.New(lifecycleMgr)
		services.Office.SetRunExecutionStopper(runRuntime)
		services.Office.SetRunPermissionResolver(runRuntime)
	}
	routineSvc.SetPauseGate(pauseSvc)
	routineWakeupDispatcher.SetPauseGate(pauseSvc)
	schedulerSvc.SetPauseGate(pauseSvc)
	if services.Office != nil {
		services.Office.SetPauseGate(pauseSvc)
		pauseSvc.SetAssignmentReplayer(services.Office)
	}

	return &office.Services{
		Agents:       agentSvc,
		Skills:       skillSvc,
		Projects:     projectSvc,
		Costs:        costSvc,
		Routines:     routineSvc,
		Approvals:    approvalSvc,
		Channels:     channelSvc,
		Config:       configSvc,
		ConfigSync:   configSyncSvc,
		Dashboard:    dashboardSvc,
		Documents:    documentSvc,
		Labels:       labelSvc,
		Onboarding:   onboardingSvc,
		Scheduler:    schedulerSvc,
		TreeControls: services.Office,
		Workspaces:   services.Office,
		Pause:        pauseSvc,
		Repo:         repo,
		GitManager:   gitMgr,
		KandevHome:   homeDir,
	}
}

// initOfficeConfigSyncService wires the Office config sync service. Either
// integration may be nil; a workspace configured for the unavailable one
// gets an actionable failure at sync time rather than the service failing to
// boot (same non-fatal convention as initWorkflowSyncService). Returns nil
// only if the store itself fails to initialize.
func initOfficeConfigSyncService(
	repo *officesqlite.Repository, githubSvc *githubpkg.Service, gitlabSvc *gitlabpkg.Service, log *logger.Logger,
) *officeconfigsync.Service {
	var githubClients officeconfigsync.GitHubClientProvider
	if githubSvc != nil {
		githubClients = githubSvc
	}
	var gitlabClients officeconfigsync.GitLabClientProvider
	if gitlabSvc != nil {
		gitlabClients = gitlabSvc
	}
	svc, _, err := officeconfigsync.Provide(repo.Writer(), repo.ReaderDB(), repo, githubClients, gitlabClients, log)
	if err != nil {
		log.Warn("office config sync service initialization failed (non-fatal)", zap.Error(err))
		return nil
	}
	return svc
}

// buildOfficeDashboardService constructs the dashboard service and wires
// all of its cross-service dependencies (governance, skill/routine listers,
// settings provider, coordinator-routine installer). Extracted from
// buildOfficeFeatureServices to keep the parent under funlen's 80-line cap.
func buildOfficeDashboardService(
	repo *officesqlite.Repository,
	taskRepo *tasksqlite.Repository,
	log *logger.Logger,
	activity officeshared.ActivityLogger,
	agentSvc *officeagents.AgentService,
	costSvc *officecosts.CostService,
	skillSvc *officeskills.SkillService,
	routineSvc *officeroutines.RoutineService,
	approvalSvc *officeapprovals.ApprovalService,
	cfgLoader *configloader.ConfigLoader,
	cfgWriter *configloader.FileWriter,
) *officedashboard.DashboardService {
	dashboardSvc := officedashboard.NewDashboardService(repo, log, activity, agentSvc, costSvc)
	dashboardSvc.SetTaskStateWriter(taskRepo)
	dashboardSvc.SetTaskStatusSummaryReader(taskRepo)
	dashboardSvc.SetProjectBudgetEvaluator(costSvc)
	dashboardSvc.SetGovernanceStore(repo)
	dashboardSvc.SetSkillLister(skillSvc)
	dashboardSvc.SetRoutineLister(routineSvc)
	agentSvc.SetGovernanceSettings(dashboardSvc)
	agentSvc.SetGovernanceApproval(approvalSvc)
	// office-heartbeat-as-routine: every coordinator agent (onboarding or
	// post-onboarding via the agents API) gets a "Coordinator heartbeat"
	// routine on creation. The routines service is the canonical owner;
	// both creators delegate to it via a slim interface.
	agentSvc.SetCoordinatorRoutineInstaller(routineSvc)
	if cfgLoader != nil && cfgWriter != nil {
		dashboardSvc.SetSettingsProvider(&workspaceSettingsProviderAdapter{
			loader: cfgLoader,
			writer: cfgWriter,
		})
	}
	return dashboardSvc
}

// buildHTTPServer creates the HTTP server with all routes registered.
var newInterimSettingsInterlockToken = httpmw.NewInterimSettingsInterlockToken

// previewPublicOriginEnv supplies the exact browser origin of a deployed PR
// preview. Empty keeps the request-host policy.
const previewPublicOriginEnv = "KANDEV_PREVIEW_PUBLIC_ORIGIN"

// resolvedHTTPPort returns the configured HTTP server port, falling back to
// the default backend port when unset.
func resolvedHTTPPort(cfg *config.Config) int {
	if cfg.Server.Port != 0 {
		return cfg.Server.Port
	}
	return ports.Backend
}

// buildHTTPServer creates the HTTP server with all middleware and routes
// registered against the gateway and service layer.
func buildHTTPServer(
	ctx context.Context,
	cfg *config.Config,
	log *logger.Logger,
	gateway *gateways.Gateway,
	repos *Repositories,
	services *Services,
	agentSettingsController *agentsettingscontroller.Controller,
	lifecycleMgr *lifecycle.Manager,
	eventBus bus.EventBus,
	orchestratorSvc *orchestrator.Service,
	notificationCtrl *notificationcontroller.Controller,
	runtimeUpdateNotifier e2eRuntimeUpdateNotifier,
	msgCreator *messageCreatorAdapter,
	agentRegistry *registry.Registry,
	hostUtilityMgr *hostutility.Manager,
	addCleanup func(func() error),
	addRestoreCleanup func(func() error),
	repoCloner *repoclone.Cloner,
	systemSvc *systemsvc.Service,
	workspaceRestorer taskhandlers.WorkspaceQuarantineRestorer,
	temporaryArtifacts *tempartifacts.Registry,
	dbPool *db.Pool,
	agentRuntimeAvailability *agentctlclient.Availability,
	e2eRuntimeUpdateHooks *e2eRuntimeUpdateHooks,
	sshReachabilityPoller *reachabilitypkg.Poller,
	progress *startup.Reporter,
	persistenceHealth ...*requiredstores.Health,
) (*http.Server, error) {
	gin.SetMode(gin.ReleaseMode)
	originPolicy, err := httpmw.ParseOriginPolicy(os.Getenv(previewPublicOriginEnv))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", previewPublicOriginEnv, err)
	}
	router := gin.New()
	// Trusted-proxy configuration for X-Forwarded-For via KANDEV_TRUSTED_PROXIES
	// (comma-separated IPs/CIDRs). gin trusts all proxies out of the box,
	// which would let a directly-reachable backend accept a spoofed client IP
	// and defeat the login rate limiter (keyed on ClientIP). The default is no
	// trusted proxies: ClientIP() falls back to the real peer RemoteAddr and
	// forwarded headers are ignored. Deployments behind a real proxy set the
	// env var to the proxy's IPs/CIDRs; a directly-reachable backend with the
	// var set can have X-Forwarded-For spoofed, which also defeats the
	// ClientIP-keyed login rate limiter.
	// X-Forwarded-Host feeds the port-scoped cookie-name resolver; honor it
	// only from the same trusted proxies that may rewrite it (an untrusted
	// value is stripped with a warning, so the resolver falls back to Host).
	trusted := configureTrustedProxies(router, log, cfg.Server.TrustedProxies)
	router.Use(authhttpmw.StripUntrustedForwardedHost(trusted, log))
	router.Use(authhttpmw.BindTrustedProxies(trusted))
	router.Use(httpmw.RequestLogger(log, kandevName))
	router.Use(httpmw.OtelTracing(kandevName))
	router.Use(gin.Recovery())
	router.Use(originPolicyMiddleware(originPolicy))
	router.Use(corsMiddleware())
	router.Use(httpmw.Gzip(httpmw.WithPathPredicate(isCompressibleAPIPath)))
	// Generate the interim-settings interlock token before touching any
	// service deps, so a failure here aborts early (the test path passes nil
	// services to exercise exactly this).
	interimSettingsInterlockToken, err := newInterimSettingsInterlockToken()
	if err != nil {
		return nil, fmt.Errorf("generate interim settings interlock token: %w", err)
	}
	userSecretStore := secrets.NewUserVisibleStore(repos.Secrets)
	// The login PTY manager is shared by agent-login dialogs and Quick
	// Terminal tabs. The latter uses an owner-aware exit callback to keep its
	// durable descriptor accurate even while no browser is attached.
	loginMgr, quickTerminalSvc := buildLoginPTYServices(
		log,
		repos.QuickTerminal,
		services.Task,
		agentSettingsController,
		addCleanup,
	)

	systemSvc.RegisterRestoreRecoveryRoutes(router)
	var requiredHealth *requiredstores.Health
	if len(persistenceHealth) > 0 {
		requiredHealth = persistenceHealth[0]
	}
	// Gate stateful requests before authentication can query the required
	// stores. This preserves the actionable persistence_unavailable 503 when
	// auth is enabled and the database is unhealthy.
	router.Use(requiredPersistenceMiddleware(requiredHealth))
	// Opt-in authentication. In disabled mode it only injects the synthetic
	// single-user identity (behavior unchanged).
	router.Use(authhttpmw.Middleware(services.Auth))
	// Per-user workspace ownership on the third-party integration route
	// groups (jira/gitlab/github/...), which resolve a caller-supplied
	// workspace_id with no gate of their own. No-op when auth is disabled.
	router.Use(integrationWorkspaceScopeMiddleware(services.Auth, services.Task))

	secretsSvc := secrets.NewService(userSecretStore, log)
	secretsSvc.SetAuthEnabled(func() bool { return cfg.Features.Auth })
	secretsSvc.SetOrganizationsEnabled(func() bool { return cfg.Features.MultiTenancy })
	secretsSvc.SetOrgIdentityResolver(services.Auth.IdentityForUser)
	secretsSvc.SetChangePublisher(secretChangePublisher(eventBus, log))
	services.Task.SetOrgSecretAuthority(secretsSvc)
	services.Task.SetWorkspaceProfileSecretAuthority(secretsSvc)
	agentSettingsController.SetOrgSecretAuthority(secretsSvc)
	secretsSvc.SetSharedSecretAuthority(sharedSecretAuthorityFor(services.Task, services.Auth))
	secretsSvc.SetOrgSecretTaskMetadataResolver(func(ctx context.Context, id string) (string, string, error) {
		task, err := repos.Task.GetTask(ctx, id)
		if err != nil || task == nil {
			return "", "", err
		}
		return task.WorkspaceID, task.Title, nil
	})
	secretsSvc.SetSharedSecretUsageEnrichers(
		func(ctx context.Context, userID string) (string, error) {
			user, err := repos.UserAccounts.GetUser(ctx, userID)
			if err != nil || user == nil {
				return "", err
			}
			if user.DisplayName != "" {
				return user.DisplayName, nil
			}
			return user.Email, nil
		},
		func(ctx context.Context, taskID string) (string, error) {
			task, err := repos.Task.GetTask(ctx, taskID)
			if err != nil || task == nil {
				return "", err
			}
			return task.Title, nil
		},
	)
	if lifecycleMgr != nil {
		lifecycleMgr.SetSecretRuntimeResolver(secretsSvc)
		lifecycleMgr.SetWorkspaceProfileSlotResolver(services.Task.ResolveWorkspaceProfileSecret)
	}
	services.Task.SetTaskSecretUseChecker(secretsSvc.AuthorizeTaskSecretUse)
	if services.Automation != nil && services.Automation.Service != nil {
		services.Automation.Service.SetSharedSecretEligibility(secretsSvc.SharedSecretUsable)
		services.Automation.Service.SetSharedSecretUseRecorder(secretsSvc.RecordGrantedSharedSecretUse)
	}
	var automationSecretReferences secretAutomationReferenceReader
	if services.Automation != nil && services.Automation.Service != nil {
		automationSecretReferences = services.Automation.Service.Store()
	}
	mcpSecretReferences, _ := repos.AgentSettings.(secretMCPCatalogReferenceReader)
	referenceChecker := secretReferenceChecker{
		agents: repos.AgentSettings, tasks: repos.Task, automations: automationSecretReferences,
		mcpCatalog:         mcpSecretReferences,
		authorizeWorkspace: services.Task.AuthorizeWorkspaceAccess,
	}
	secretsSvc.SetReferenceChecker(referenceChecker.list)
	secretsSvc.SetWorkspaceProfileSlotRouter(referenceChecker.workspacesReferencingProfileSlot)
	// Workspace classification happens here, at the wiring boundary, where both
	// packages are importable: the task service's not-found sentinel becomes
	// the secrets sentinel (404), while raw lookup/storage errors pass through
	// unclassified (sanitized 500).
	// Workspace secrets are a shared credential the workspace owner is
	// accountable for, so they require secret.manage rather than mere reach:
	// a collaborator contributes to the workspace, they do not hold its keys.
	secretsSvc.SetWorkspaceAuthorizer(func(ctx context.Context, workspaceID string) error {
		err := services.Task.AuthorizeWorkspaceScope(ctx, workspaceID, authz.ScopeSecretManage)
		if errors.Is(err, repoerrors.ErrWorkspaceNotFound) {
			return secrets.ErrWorkspaceAccessDenied
		}
		return err
	})
	secretsSvc.SetWorkspaceExistenceChecker(func(ctx context.Context, workspaceID string) error {
		_, err := services.Task.GetWorkspace(ctx, workspaceID)
		if errors.Is(err, repoerrors.ErrWorkspaceNotFound) {
			return secrets.ErrWorkspaceAccessDenied
		}
		return err
	})
	wireLLMProxyCredentialAuthorization(services.LLMProxyBroker, secretsSvc, userSecretStore)
	if services.LLMProxyBroker != nil {
		services.Task.SetLLMProxyRouteValidator(func(_ context.Context, routeID, authKind string) error {
			_, _, err := services.LLMProxyBroker.Routes().Lookup(routeID, llmproxytypes.AuthKind(authKind))
			return err
		})
	}
	services.Task.SetLLMProxyHandleValidator(func(
		ctx context.Context, workspaceID, handleID, routeID, authKind string,
	) error {
		return secretsSvc.ValidateLLMProxyHandleSelection(
			ctx, handleID, workspaceID, routeID, authKind)
	})
	loginMgr.SetExecutionPolicy(services.ExecutionPolicy)
	registerExecutorPolicyRoutes(router, services.ExecutionPolicy, cfg.Features.MultiTenancy, services.Plugins, log,
		func(drainCtx context.Context) error {
			var hostErr error
			if services.ExecutionPolicy.Check("local") != nil {
				hostErr = errors.Join(loginMgr.StopAll(), hostUtilityMgr.DrainLocalLogin(drainCtx))
			}
			return errors.Join(hostErr, lifecycleMgr.DrainExecutionPolicy(drainCtx))
		})
	var secretRevisionReader secrets.ValueRevisionReader
	if reader, ok := repos.Secrets.(secrets.ValueRevisionReader); ok {
		secretRevisionReader = reader
	}
	registerRoutes(routeParams{
		ctx:                           ctx,
		router:                        router,
		gateway:                       gateway,
		taskSvc:                       services.Task,
		taskRepo:                      repos.Task,
		officeRepo:                    repos.Office,
		analyticsRepo:                 repos.Analytics,
		usageHistoryControl:           repos.usageHistoryControl,
		orchestratorSvc:               orchestratorSvc,
		lifecycleMgr:                  lifecycleMgr,
		llmProxyBroker:                services.LLMProxyBroker,
		loginMgr:                      loginMgr,
		quickTerminalSvc:              quickTerminalSvc,
		hostUtilityMgr:                hostUtilityMgr,
		eventBus:                      eventBus,
		services:                      services,
		systemSvc:                     systemSvc,
		workspaceRestorer:             workspaceRestorer,
		temporaryArtifacts:            temporaryArtifacts,
		runtimeFlagsSvc:               services.RuntimeFlags,
		dbPool:                        dbPool,
		persistenceHealth:             requiredHealth,
		agentSettingsController:       agentSettingsController,
		runtimeUpdateNotifier:         runtimeUpdateNotifier,
		e2eRuntimeUpdateHooks:         e2eRuntimeUpdateHooks,
		agentSettingsRepo:             repos.AgentSettings,
		agentList:                     agentRegistry,
		agentRegistry:                 agentRegistry,
		userCtrl:                      usercontroller.NewController(services.User),
		notificationCtrl:              notificationCtrl,
		editorCtrl:                    editorcontroller.NewController(services.Editor),
		promptCtrl:                    promptcontroller.NewController(services.Prompts),
		utilityCtrl:                   utilitycontroller.NewController(services.Utility),
		msgCreator:                    msgCreator,
		secretsSvc:                    secretsSvc,
		secretStore:                   userSecretStore,
		secretRevisionReader:          secretRevisionReader,
		mcpConfigSvc:                  mcpconfig.NewService(repos.AgentSettings),
		authSvc:                       services.Auth,
		agentRuntimeAvailability:      agentRuntimeAvailability,
		addCleanup:                    addCleanup,
		addRestoreCleanup:             addRestoreCleanup,
		repoCloner:                    repoCloner,
		version:                       Version,
		commit:                        Commit,
		webInternalURL:                cfg.Server.WebInternalURL,
		webTitlePrefix:                cfg.Server.WebTitlePrefix,
		devMode:                       cfg.Debug.DevMode || cfg.Debug.PprofEnabled,
		pprofEnabled:                  cfg.Debug.PprofEnabled,
		httpPort:                      resolvedHTTPPort(cfg),
		features:                      cfg.Features,
		planCoalesceWindow:            time.Duration(cfg.Planning.CoalesceWindowMs) * time.Millisecond,
		planCoalesceWindowConfigured:  true,
		homeDir:                       cfg.ResolvedHomeDir(),
		dataDir:                       cfg.ResolvedDataDir(),
		interimSettingsInterlockToken: interimSettingsInterlockToken,
		sshReachabilityPoller:         sshReachabilityPoller,
		log:                           log,
		progress:                      progress,
	})

	// Addr is intentionally left unset: bind addresses are resolved from
	// cfg.Server.ResolvedBinds() and served via startHTTPServers, which may
	// create several listeners on one shared handler. server.Shutdown closes
	// all of them regardless of Addr.
	return &http.Server{
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeoutDuration(),
		WriteTimeout: cfg.Server.WriteTimeoutDuration(),
	}, nil
}

// awaitShutdown waits for an OS signal then performs graceful shutdown.
func awaitShutdown(
	ctx context.Context,
	server *http.Server,
	listeners *serverListeners,
	scheduling *schedulingRuntime,
	orchestratorSvc *orchestrator.Service,
	lifecycleMgr *lifecycle.Manager,
	runCleanups func(),
	log *logger.Logger,
	setupShutdown ...interface{ Shutdown(context.Context) error },
) {
	// ============================================
	// GRACEFUL SHUTDOWN
	// ============================================
	shutdownCtx := processContextFromContext(ctx)
	if shutdownCtx == nil {
		shutdownCtx = ctx
	}
	if controller := startupSignalControllerFromContext(ctx); controller != nil {
		sig := controller.wait(shutdownCtx)
		if sig == nil {
			log.Info("Shutdown context canceled without OS signal", zap.Int("pid", os.Getpid()))
			return
		}
		log.Info("Received shutdown signal",
			zap.String("signal", sig.String()),
			zap.Int("pid", os.Getpid()))
		runGracefulShutdown(server, listeners, scheduling, orchestratorSvc, lifecycleMgr, runCleanups, log, setupShutdown...)
		return
	}

	quit := make(chan os.Signal, 2)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	log.Debug("shutdown signal handler armed",
		zap.Int("pid", os.Getpid()),
		zap.Int("ppid", os.Getppid()))
	sig := <-quit

	// If we get a second signal, exit immediately.
	go func() {
		second := <-quit
		log.Warn("Received second shutdown signal, forcing exit", zap.String("signal", second.String()))
		_ = log.Close()
		os.Exit(1)
	}()

	log.Info("Received shutdown signal",
		zap.String("signal", sig.String()),
		zap.Int("pid", os.Getpid()))
	runGracefulShutdown(server, listeners, scheduling, orchestratorSvc, lifecycleMgr, runCleanups, log, setupShutdown...)
}

func shouldLogStartupOrchestratorError(err error) bool {
	return !errors.Is(err, errServerBindFailed) &&
		!errors.Is(err, context.Canceled) &&
		!errors.Is(err, context.DeadlineExceeded)
}

// migrateDefaultUtilityProfile upgrades the portable user's legacy default
// pair only when it identifies one eligible profile. Ambiguous and missing
// values remain untouched for a later retry or user repair.
func migrateDefaultUtilityProfile(
	ctx context.Context,
	userSvc *userservice.Service,
	profiles settingsstore.Repository,
	agentRegistry *registry.Registry,
	log *logger.Logger,
) {
	settings, err := userSvc.GetUserSettings(ctx)
	if err != nil || settings.DefaultUtilityAgentProfileID != "" || (settings.DefaultUtilityAgentID == "" && settings.DefaultUtilityModel == "") {
		return
	}
	resolver := profilebinding.New(profiles, func(agentID string) bool {
		_, ok := agentRegistry.GetInferenceAgent(agentID)
		return ok
	})
	profile, err := resolver.MatchLegacy(ctx, settings.DefaultUtilityAgentID, settings.DefaultUtilityModel)
	if err != nil || profile == nil {
		return
	}
	profileID := profile.ID
	if _, err := userSvc.UpdateUserSettings(ctx, &userservice.UpdateUserSettingsRequest{DefaultUtilityAgentProfileID: &profileID}); err != nil {
		log.Warn("failed to persist migrated default utility profile", zap.Error(err))
	}
}
