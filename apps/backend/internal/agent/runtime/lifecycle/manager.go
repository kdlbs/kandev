// Package lifecycle manages agent instance lifecycles including tracking,
// state transitions, and cleanup.
package lifecycle

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/copilotplugins"
	"github.com/kandev/kandev/internal/agent/docker"
	"github.com/kandev/kandev/internal/agent/executor"
	brokerllm "github.com/kandev/kandev/internal/agent/llmproxy"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/kandev/kandev/internal/agent/registry"
	"github.com/kandev/kandev/internal/agent/runtime/activity"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	commonconfig "github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/executors/policy"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
)

// ExecutorFallbackPolicy is retained for internal source compatibility only.
// A concrete executor selection is always required: an unavailable mapped
// backend is refused instead of replaced, regardless of this value. The
// constants remain so existing wiring and tests can migrate independently of
// the required-runtime correction.
type ExecutorFallbackPolicy string

const (
	// ExecutorFallbackAllow is retained for compatibility; it no longer
	// authorizes replacing a concrete selection with the default runtime.
	ExecutorFallbackAllow ExecutorFallbackPolicy = "allow"
	// ExecutorFallbackWarn is retained for compatibility; it no longer
	// authorizes replacing a concrete selection with the default runtime.
	ExecutorFallbackWarn ExecutorFallbackPolicy = "warn"
	// ExecutorFallbackDeny expresses the required-runtime intent. Production
	// wiring uses it, although selection admission no longer depends on it.
	ExecutorFallbackDeny ExecutorFallbackPolicy = "deny"
)

// Manager manages agent instance lifecycles
type Manager struct {
	executionPolicy          *policy.Policy
	openCodeCredentialSource openCodeCredentialSource
	registry                 *registry.Registry
	eventBus                 bus.EventBus
	credsMgr                 CredentialsManager
	profileResolver          ProfileResolver
	ownerAdmission           OwnerAdmission
	worktreeMgr              *worktree.Manager
	mcpProvider              McpConfigProvider
	mcpResolver              MCPResolutionProvider
	mcpStateRepo             mcpconfig.SessionMCPSelectionStateRepository
	cursorInventoryLoader    func(context.Context) (mcpconfig.CursorNativeInventory, error)
	cursorNativeMCPRunner    mcpconfig.NativeMCPCommandRunner
	// copilotPlugins is the bounded native inventory runner. Tests inject a
	// fake so plugin resolution never requires an installed Copilot runtime.
	copilotPlugins copilotplugins.Runner
	// copilotAppGrants resolves a saved protected Copilot App grant only at
	// the authenticated start boundary.
	copilotAppGrants CopilotAppGrantResolver
	// passthroughRunnerOverride is a test seam for the interactive process
	// boundary. Production always resolves the executor-backed runner.
	passthroughRunnerOverride executionPassthroughRunner
	logger                    *logger.Logger
	// Optional executor capability for observing an owned lock ticket. Nil
	// means the unsupported default; no lock queue is created here.
	lockObserverMu sync.RWMutex
	lockObserver   LockTicketObserver
	// dataDir is the kandev root directory. Misnamed for historical reasons:
	// cmd/kandev/agents.go passes cfg.ResolvedHomeDir() (the kandev root —
	// typically ~/.kandev) here, not ResolvedDataDir(). Used for:
	// - Session history storage (SessionHistoryManager)
	// - Ephemeral workspace creation (quick chat) at <root>/quick-chat/<sessionID>
	// - Scratch workspaces for repo-less tasks at <root>/tasks/<workspaceID>/<taskID>
	dataDir string

	// ExecutorRegistry manages multiple runtimes (Docker, Standalone, etc.)
	// Each task can select its runtime based on executor type.
	executorRegistry *ExecutorRegistry

	// executorFallbackPolicy controls behavior when a requested runtime is unavailable.
	executorFallbackPolicy ExecutorFallbackPolicy

	// Refactored components for separation of concerns
	executionStore *ExecutionStore        // Thread-safe execution tracking
	llmProxyBroker *brokerllm.Broker      // Optional Mechanism A credential broker
	commandBuilder *CommandBuilder        // Builds agent commands from registry config
	sessionManager *SessionManager        // Handles ACP session initialization
	streamManager  *StreamManager         // Manages WebSocket streams
	eventPublisher *EventPublisher        // Publishes lifecycle events
	historyManager *SessionHistoryManager // Stores session history for context injection (fork_session pattern)
	runtimeOwner   *agentctl.RuntimeOwner // Owns the local standalone agentctl binding

	runtimeAvailabilityMu           sync.Mutex
	runtimeAvailabilitySubscription bus.Subscription

	// Workspace info provider for on-demand instance creation
	workspaceInfoProvider          WorkspaceInfoProvider
	workspaceRecoveryErrorReporter WorkspaceRecoveryErrorReporter
	turnChangeCaptureHandler       TurnChangeCaptureHandler
	absentRemoteOwnerHandler       func(context.Context, *models.ExecutorRunning) error
	// beforeUnnumberedCompletionStoreLock pauses the unowned completion claim
	// before it reads execution state under the store lock. Tests use it to order
	// a recovery generation change against a live completion callback.
	beforeUnnumberedCompletionStoreLock func()
	// beforeIdleReplay pauses the replay of a held idle report in tests.
	beforeIdleReplay func()

	// taskRuntimeFences serialize runtime creation with task-scoped cleanup.
	taskRuntimeFences taskRuntimeOwnershipFences

	// passthroughMCPMu serializes project-local MCP materialization and cleanup.
	// The file is shared by executions that use the same workspace, so the
	// filesystem operation and its ownership claim must be one critical section.
	passthroughMCPMu               sync.Mutex
	passthroughMCPActiveClaims     map[string]map[string]passthroughMCPFileClaim
	passthroughMCPActiveExecutions map[string]map[string]*AgentExecution

	// bootMessageService creates boot messages displayed in chat during agent startup.
	bootMessageService BootMessageService

	// startupRecoveryDelay overrides the managed-runtime retry delay in tests.
	startupRecoveryDelay func() time.Duration

	// managedRuntimeSingleUserOwner supplies the disabled-authentication
	// single-user repair owner. Backend composition owns the live auth mode.
	managedRuntimeSingleUserOwner func() (string, bool)
	spriteGitHubLogin             func(context.Context, string) (string, error)

	// preparerRegistry maps executor types to environment preparers.
	preparerRegistry *PreparerRegistry

	// sessionAccessCheck enforces per-user workspace scoping on session-scoped
	// surfaces (opt-in auth). Nil = no scoping. See SetSessionAccessChecker.
	sessionAccessCheck func(ctx context.Context, sessionID string) error

	// sessionExecCheck enforces the session.exec scope on surfaces that hand
	// the caller a shell, a file write, or a port preview. Reading a
	// transcript and running a command in the worktree are different
	// permissions, so they get different checks.
	sessionExecCheck   func(ctx context.Context, sessionID string) error
	launchPendingCheck func(sessionID string) bool
	executorAdmission  func(context.Context, string, string, string) (context.Context, error)

	// mistralVibeLogin resolves the read-only Vibe login for the launch
	// guard. Wired to the process-environment resolver in NewManager; tests
	// replace it with a fake per login state.
	mistralVibeLogin func(context.Context) agents.MistralVibeLogin

	// recoveryGuard is the in-memory per-session acquire-or-observe map of
	// AC-EXECUTORS-SURVIVAL-002.8, taken over the live standalone
	// recovery-inventory records at startup step 3 before any control server
	// is contacted, and consulted by Launch to refuse a concurrent request
	// for a session that might still be re-tracking. Always non-nil.
	recoveryGuard *RecoveryGuard

	// runtimeStorage holds the latest owner-verified advisory capacity per
	// session. It is runtime-only and never persisted.
	runtimeStorage *runtimeStorageProbeState
	// runtimeStorageClock is a test seam for independent capacity and pressure
	// receipt ages.
	runtimeStorageClock func() time.Time

	// retrackedSessionsMu guards retrackedSessions.
	retrackedSessionsMu sync.RWMutex

	// retrackedSessions is the set of session IDs this backend successfully
	// re-tracked during its most recent Start() recovery pass
	// (AC-EXECUTORS-SURVIVAL-003.1). Reset at the start of each Start() call,
	// then populated once per recovered execution, right after it lands in
	// executionStore -- never for an instance this pass explicitly refused
	// to re-track (unreconstructable agent identity, unretrievable turn
	// status). Queried by the orchestrator's startup reconciliation via
	// WasSessionRetracked so a session whose agent actually survived the
	// restart skips "backend died mid-turn" cleanup
	// (AC-EXECUTORS-SURVIVAL-003.2/.3/.4/.5). Always non-nil after
	// construction.
	retrackedSessions map[string]struct{}

	// standaloneOwnSessionsMu guards standaloneOwnSessions.
	standaloneOwnSessionsMu sync.RWMutex

	// standaloneOwnSessions is the set of session IDs whose executors_running
	// row this backend itself created via Launch during this process's
	// lifetime -- never populated by the recovery path (which adds directly
	// to executionStore and marks retrackedSessions instead). Consulted by
	// the standalone liveness classifier's own-record-vs-inherited-record
	// carve-out (design 02 "Persistence": "A server this backend STARTED is
	// not a server it adopted" -- a row this backend created is checkable
	// against whichever control server this backend is currently using,
	// adopted or freshly started, because that server is the only authority
	// that can answer for it; an inherited row that server has never heard of
	// classifies unknown instead of dead). Unlike retrackedSessions, this is
	// NEVER reset by Start() -- it must accumulate for the whole process
	// lifetime, not just one recovery pass. Always non-nil after
	// construction.
	standaloneOwnSessions map[string]struct{}

	// passthroughLookup reads a session's durable passthrough mode
	// (TaskSession.IsPassthrough) for AC-EXECUTORS-SURVIVAL-005.3's startup
	// guard exclusion. Nil = every live standalone session is guarded (the
	// safe default: guarding a passthrough session by mistake only costs one
	// refused launch, never excluding a real candidate). See
	// SetPassthroughLookup.
	passthroughLookup PassthroughLookup
	wakeupHoldStore   WakeupHoldStore

	// recoveryDeadline and recoveryDeadlineStart implement the
	// AC-EXECUTORS-SURVIVAL-003.7 single bound covering this startup pass's
	// adoption+enumeration+reconstruction work. recoveryDeadlineStart is the
	// instant this launch first contacted a recorded control endpoint (zero
	// when it never did -- Start then falls back to its own invocation
	// time); recoveryDeadline is the configured duration from that instant.
	// A zero recoveryDeadline falls back to the AC's own 30s default. See
	// SetRecoveryDeadline / SetRecoveryDeadlineStart.
	recoveryDeadline      time.Duration
	recoveryDeadlineStart time.Time

	// agentSurvivalEnabled mirrors the features.agentSurvival runtime flag
	// (config.Config.Features.AgentSurvival). When true and a stop's reason is
	// StopReasonBackendShutdown, StopAgentWithReason takes the survivable-detach
	// branch instead of the terminating one (design 01/02 kill-path #4). Set
	// once during startup wiring via SetAgentSurvivalEnabled; false (today's
	// unconditional terminating stop) is the correct zero value.
	agentSurvivalEnabled bool

	// inheritedRecordScope records what this launch found at the recorded
	// control endpoint, so classifyStandaloneLiveness can judge records
	// inherited from an earlier launch correctly. Set once during startup
	// wiring via SetInheritedRecordScope; the zero value (no server
	// answered) is correct for a launch that never attempted adoption.
	inheritedRecordScope InheritedRecordScope

	// environmentAccessCheck is the environment-keyed sibling of
	// sessionAccessCheck, used by the terminal environment-shell route which
	// resolves executions by environment ID. Nil = no scoping.
	environmentAccessCheck func(ctx context.Context, environmentID string) error

	// environmentExecCheck enforces session.exec on the environment-keyed
	// surfaces that tear down or hand out a PTY. environmentAccessCheck is the
	// read-level sibling used by the SSR terminal lists: listing terminals and
	// destroying one are different permissions on the same identifier.
	environmentExecCheck func(ctx context.Context, environmentID string) error

	// taskAccessCheck is the task-keyed sibling of sessionAccessCheck, used by
	// the task-keyed SSR terminal list which reads terminal rows by task ID
	// without resolving an execution at all. Nil = no scoping.
	taskAccessCheck func(ctx context.Context, taskID string) error

	// taskEnvironmentAccessCheck authorizes a (task, environment) pair for
	// surfaces that merge state keyed by both, where authorizing each ID on
	// its own would not establish that they belong together. Nil = no scoping.
	taskEnvironmentAccessCheck func(ctx context.Context, taskID, environmentID string) error

	// singleflight deduplicates concurrent GetOrEnsureExecution calls for the same session
	ensureExecutionGroup singleflight.Group
	remoteRefreshGroup   singleflight.Group

	// Background remote status polling
	remoteStatusPollInterval time.Duration
	remoteStatusMu           sync.RWMutex
	remoteStatusBySession    map[string]*RemoteStatus
	// Orders in-flight status observations; see beginRemoteStatusObservation.
	remoteStatusOrder        map[string]*remoteStatusOrder
	remoteRecoveryMu         sync.Mutex
	remoteRecoveryPending    map[string]*remoteRecoveryRetry
	remoteRecoveryCursor     string
	remoteRecoveryProgressMu sync.Mutex
	remoteRecoveryProgress   map[string]RemoteRecoveryProgress
	remoteRecoveryListener   func(string)
	remoteWakeMu             sync.Mutex
	remoteWakes              map[string]*remoteWakeOperation
	stopContext              context.Context
	cancelStop               context.CancelFunc
	// Bounds the non-mutating contribution push check before agent launch.
	// A zero value uses the production default and keeps test Manager literals safe.
	remoteContributionPreflightTimeout time.Duration
	stopCh                             chan struct{}
	stopOnce                           sync.Once
	streamCheckTicks                   <-chan time.Time
	streamCheckOnce                    sync.Once
	turnChangeRetryMu                  sync.Mutex
	wg                                 sync.WaitGroup
	// shuttingDown is flipped true when graceful shutdown begins (see
	// StopAllAgents) so handlers running in detached goroutines can
	// short-circuit work that would otherwise race the teardown and log
	// confusing errors against children already being stopped.
	shuttingDown atomic.Bool

	// recoveryComplete is flipped true once Start's synchronous recovery
	// pass (adoption, enumeration, and per-instance reconstruction) has
	// finished for this process's lifetime. AC-EXECUTORS-SURVIVAL-003.6
	// requires a caller outside that pass (e.g. RowLiveness, the idle
	// reclaim path) to answer Unknown without enumerating while recovery is
	// still in flight, rather than racing a live enumeration against work
	// recovery itself has not finished doing.
	recoveryComplete atomic.Bool

	// pollAggregator routes hub session-mode events to agentctl. See
	// manager_subscription.go.
	pollAggregator *workspacePollAggregator

	// baseBranchProvider hydrates a task's stored per-repo base-branch map so
	// every workspace can be seeded at agentctl-ready time, not just full
	// launches. See manager_base_branches.go.
	baseBranchProvider BaseBranchProvider

	// promptSuggestionsPreference reads the user's next-prompt suggestion opt-in at launch.
	promptSuggestionsPreference PromptSuggestionsPreference

	// comparisonTargetProvider hydrates task-repository comparison bindings so
	// every workspace creation path can seed agentctl from durable state.
	comparisonTargetProvider ComparisonTargetProvider

	// secretStore encrypts/decrypts runtime auth tokens (e.g., agentctl handshake tokens).
	// Used to persist tokens across backend restarts for remote executor recovery.
	secretStore secrets.SecretStore
	// secretRuntimeResolver resolves workspace secret values with role and use
	// policy enforcement. Nil preserves the store-level reveal behavior.
	secretRuntimeResolver        secrets.RuntimeResolver
	workspaceProfileSlotResolver func(context.Context, string, string) (string, error)

	// runningWriter persists the executors_running row in lockstep with executionStore.
	// See SetExecutorRunningWriter and persistence.go. The lifecycle manager is the
	// only component allowed to write the lifecycle-owned columns of this table.
	runningWriter  ExecutorRunningWriter
	runRecoveryErr error

	// executorProfileReader resolves the executor profile bound to a task
	// environment so user shell terminals can be given the same profile env
	// vars the agent subprocess gets. See executor_profile_env.go. Nil → the
	// terminal inherits only the backend process environment.
	executorProfileReader            ExecutorProfileReader
	launchEnvironmentStore           LaunchEnvironmentRecordStore
	executionPrincipalVerifier       func(context.Context, string, string, string) error
	legacyExecutionPrincipalVerifier func(context.Context, string, string) error
	sessionSettingsSnapshotWriter    SessionSettingsSnapshotWriter
	pluginExecutorProfileLoader      PluginExecutorProfileLoader
	pluginRuntimeAPIURL              string
	pluginExecutorCallbackMu         sync.Mutex
	pluginExecutorCallbacks          map[string]*ExecutorCreateRequest

	// agentProfileReader resolves the full agent_profiles row (including the
	// office-enrichment fields added in ADR 0005 Wave A) for the launch-prep
	// SkillDeployer hook. Nil → skill deploy is skipped.
	agentProfileReader                AgentProfileReader
	automationCredentialBindingReader AutomationCredentialBindingReader

	// reachabilityReader resolves an ssh executor's stored reachability
	// record for the launch-time session.launch.warning producer. Nil →
	// no warning is ever published (feature not wired). See
	// manager_launch_reachability_warning.go and SetSSHReachabilityWarningPolicy.
	reachabilityReader ReachabilityReader
	// reachabilityProbingEnabled mirrors whether the reachability poller's
	// periodic sweep is on (interval != 0). When true, a stored unreachable
	// record is always warning-eligible regardless of how old checked_at is.
	reachabilityProbingEnabled bool
	// reachabilityWarningWindowSeconds is 3x the reachability package's own
	// default interval (not the configured/effective one), evaluated even
	// with probing disabled per AC-EXECUTORS-SSH-REACHABILITY-001.28.
	reachabilityWarningWindowSeconds int

	// skillDeployer materialises per-profile skills + custom prompt before
	// the agent process starts. Defaults to a no-op deployer; office wires
	// its concrete implementation via SetSkillDeployer.
	skillDeployer SkillDeployer

	// remediateNpxCache is the hook fired when the routing classifier
	// returns CodeNpxCacheCorrupted. NewManager wires routingerr.RemediateNpxCache;
	// tests override it to avoid touching the real filesystem.
	remediateNpxCache func(path string, log *zap.Logger) error

	// standaloneHostPID is the boot-time fallback OS PID for older standalone
	// callers. Production executions capture the process identity from their
	// immutable runtime binding instead. Never used for SSH/remote rows.
	standaloneHostPID atomic.Int64

	// agentctlStartupConfig is the resolved child contract applied to every
	// managed agentctl launch path.
	agentctlStartupConfig commonconfig.AgentctlStartupConfig
	taskMemoryRemote      atomic.Bool

	// managedGoCache provides the opt-in GOCACHE for host-local executions.
	// System storage wiring installs it after settings persistence is ready.
	managedGoCache ManagedGoCacheEnvironmentProvider
	// managedRuntimeSelections supplies exact versions for host-local managed
	// npm runtimes. Remote/container runtimes intentionally do not consult it.
	managedRuntimeSelections managedruntime.SelectionReader

	activityCoordinator *activity.Coordinator
	activityMu          sync.Mutex
	openCodeAdmission   sync.RWMutex
	activityLeases      map[string]*activity.TaskLease
	activityLeaseOwners map[string]uint64
	activityPending     map[string]map[uint64]*executionActivityClaim
	activityGeneration  uint64
}

// SetCursorNativeMCPCommandRunner installs the bounded runner used for native
// Cursor MCP approval and readiness checks. Production uses the exec runner;
// tests inject a fake so they never mutate a developer's Cursor account.
func (m *Manager) SetCursorNativeMCPCommandRunner(runner mcpconfig.NativeMCPCommandRunner) {
	m.cursorNativeMCPRunner = runner
}

// SetCopilotPluginRunner installs the bounded runner used to resolve Copilot
// plugin directories for new local processes. Production uses the exec runner.
func (m *Manager) SetCopilotPluginRunner(runner copilotplugins.Runner) {
	m.copilotPlugins = runner
}

// SetOwnerAdmission wires the durable owner gate used by run-owned launches.
// Task launches keep their existing task/session admission when no owner gate
// is configured.
func (m *Manager) SetOwnerAdmission(admission OwnerAdmission) {
	m.ownerAdmission = admission
}

// ManagedGoCacheEnvironmentProvider supplies the environment for one new
// local execution. Implementations must return an absolute GOCACHE path.
type ManagedGoCacheEnvironmentProvider interface {
	ExecutionEnvironment(ctx context.Context) (map[string]string, error)
}

// SetManagedGoCacheEnvironmentProvider wires install-wide managed cache settings.
func (m *Manager) SetManagedGoCacheEnvironmentProvider(provider ManagedGoCacheEnvironmentProvider) {
	m.managedGoCache = provider
}

// SetManagedRuntimeSingleUserOwner wires the live authentication mode and the
// established single-user identity. The callback must return allowed=false for
// setup, enabled, unknown, or unavailable authentication.
func (m *Manager) SetManagedRuntimeSingleUserOwner(owner func() (string, bool)) {
	m.managedRuntimeSingleUserOwner = owner
}

// SetManagedRuntimeSelectionStore wires the install-wide exact-version
// resolver used by standalone managed-agent launches.
func (m *Manager) SetManagedRuntimeSelectionStore(store managedruntime.SelectionReader) {
	m.managedRuntimeSelections = store
}

// SetMCPResolver wires the workspace catalog and additive scope resolver.
// Leaving it unset preserves legacy profile JSON behavior for compatibility.
func (m *Manager) SetMCPResolver(resolver MCPResolutionProvider) {
	m.mcpResolver = resolver
}

// SetMCPSelectionStateRepository wires durable desired/applied state for
// task-session MCP reconfiguration. It is optional for embedded managers.
func (m *Manager) SetMCPSelectionStateRepository(repo mcpconfig.SessionMCPSelectionStateRepository) {
	m.mcpStateRepo = repo
}

// SetActivityCoordinator wires the install-wide host-resource activity gate.
// It is optional so embedded and test configurations retain legacy behavior.
func (m *Manager) SetActivityCoordinator(coordinator *activity.Coordinator) {
	m.activityMu.Lock()
	m.activityCoordinator = coordinator
	if m.activityLeases == nil {
		m.activityLeases = make(map[string]*activity.TaskLease)
	}
	if m.activityLeaseOwners == nil {
		m.activityLeaseOwners = make(map[string]uint64)
	}
	if m.activityPending == nil {
		m.activityPending = make(map[string]map[uint64]*executionActivityClaim)
	}
	m.activityMu.Unlock()
	if m.executorRegistry == nil {
		return
	}
	backend, err := m.executorRegistry.GetBackend(executor.NameDocker)
	if err != nil {
		return
	}
	if dockerExecutor, ok := backend.(*DockerExecutor); ok {
		dockerExecutor.SetActivityCoordinator(coordinator)
	}
}

// SetStandaloneHostPID records the local agentctl control-server PID so
// local/standalone executor rows can carry a real host-local liveness handle.
// Wired during DI from the agentctl launcher (see backendapp). Safe to leave
// unset in tests that don't exercise the persistence path.
func (m *Manager) SetStandaloneHostPID(pid int) {
	m.standaloneHostPID.Store(int64(pid))
}

// SetRuntimeOwner shares local agentctl ownership with lifecycle consumers.
// Per-execution clients retain their immutable generation and reject delayed
// work after a replacement is published.
func (m *Manager) SetRuntimeOwner(owner *agentctl.RuntimeOwner) {
	m.runtimeAvailabilityMu.Lock()
	m.runtimeOwner = owner
	if owner != nil && m.eventBus != nil && m.runtimeAvailabilitySubscription == nil {
		select {
		case <-m.stopCh:
		default:
			subscription, err := m.eventBus.Subscribe(events.AgentRuntimeAvailabilityChanged, m.handleRuntimeAvailabilityChanged)
			if err != nil {
				m.logger.Error("failed to subscribe to local runtime availability", zap.Error(err))
			} else {
				m.runtimeAvailabilitySubscription = subscription
			}
		}
	}
	m.runtimeAvailabilityMu.Unlock()
	if m.executorRegistry == nil || owner == nil {
		return
	}
	backend, err := m.executorRegistry.GetBackend(executor.NameStandalone)
	if err != nil {
		return
	}
	if standalone, ok := backend.(*StandaloneExecutor); ok {
		standalone.SetRuntimeOwner(owner)
	}
}

func (m *Manager) runtimeExecutionCurrent(execution *AgentExecution) bool {
	if execution == nil || execution.runtimeEpoch == 0 || m.runtimeOwner == nil {
		return true
	}
	// A suspended runtime still hosts its executions.
	return m.runtimeOwner.IsEpochBound(execution.runtimeEpoch)
}

// SetAgentctlStartupConfig wires the resolved backend-owned agentctl values
// into every executor request. Remote and container executors serialize this
// contract explicitly instead of inheriting the backend environment.
func (m *Manager) SetAgentctlStartupConfig(startup commonconfig.AgentctlStartupConfig) error {
	if err := startup.Validate(); err != nil {
		return err
	}
	m.agentctlStartupConfig = startup
	return nil
}

// NewManager creates a new lifecycle manager.
// The executorRegistry manages multiple runtimes (Docker, Standalone, etc.) for task-specific execution.
// The fallbackPolicy controls behavior when a requested runtime is unavailable.
func NewManager(
	reg *registry.Registry,
	eventBus bus.EventBus,
	executorRegistry *ExecutorRegistry,
	credsMgr CredentialsManager,
	profileResolver ProfileResolver,
	mcpProvider McpConfigProvider,
	fallbackPolicy ExecutorFallbackPolicy,
	dataDir string,
	log *logger.Logger,
) *Manager {
	componentLogger := log.WithFields(zap.String("component", "lifecycle-manager"))

	// Initialize command builder
	commandBuilder := NewCommandBuilder()

	// Create stop channel for graceful shutdown
	stopCh := make(chan struct{})
	stopContext, cancelStop := context.WithCancel(context.Background())

	// Initialize session manager
	sessionManager := NewSessionManager(log, stopCh)

	// Initialize event publisher
	eventPublisher := NewEventPublisher(eventBus, log)

	// Initialize execution store
	executionStore := NewExecutionStore()

	// Initialize session history manager for fork_session pattern (context injection)
	historyManager, err := NewSessionHistoryManager("", dataDir, log)
	if err != nil {
		log.Warn("failed to create session history manager, context injection disabled", zap.Error(err))
	}

	mgr := &Manager{
		openCodeCredentialSource:       captureOpenCodeCredentialSource(),
		registry:                       reg,
		eventBus:                       eventBus,
		executorRegistry:               executorRegistry,
		executorFallbackPolicy:         fallbackPolicy,
		credsMgr:                       credsMgr,
		profileResolver:                profileResolver,
		mcpProvider:                    mcpProvider,
		logger:                         componentLogger,
		dataDir:                        dataDir,
		executionStore:                 executionStore,
		commandBuilder:                 commandBuilder,
		sessionManager:                 sessionManager,
		eventPublisher:                 eventPublisher,
		historyManager:                 historyManager,
		remoteStatusPollInterval:       60 * time.Second,
		remoteStatusBySession:          make(map[string]*RemoteStatus),
		remoteRecoveryPending:          make(map[string]*remoteRecoveryRetry),
		stopContext:                    stopContext,
		cancelStop:                     cancelStop,
		stopCh:                         stopCh,
		skillDeployer:                  NoopSkillDeployer(),
		remediateNpxCache:              routingerr.RemediateNpxCache,
		recoveryGuard:                  NewRecoveryGuard(),
		runtimeStorage:                 newRuntimeStorageProbeState(),
		retrackedSessions:              make(map[string]struct{}),
		standaloneOwnSessions:          make(map[string]struct{}),
		passthroughMCPActiveClaims:     make(map[string]map[string]passthroughMCPFileClaim),
		passthroughMCPActiveExecutions: make(map[string]map[string]*AgentExecution),
		mistralVibeLogin:               agents.DefaultMistralVibeLoginResolver().ResolveContext,
	}
	// Initialize stream manager with callbacks that delegate to manager methods
	// mcpHandler will be set later via SetMCPHandler.
	// stopCh is shared with the manager so workspace-stream backoff drains on Stop.
	mgr.streamManager = NewStreamManager(log, StreamCallbacks{
		OnAgentEvent:                     mgr.handleAgentEvent,
		PrepareCanonicalAgentEvent:       mgr.bindWakeupHoldHistoryTurn,
		BeforeCanonicalAgentEvent:        mgr.guardCanonicalAgentEventBeforeProjection,
		OnDurableTerminalUsage:           mgr.publishFailedTerminalUsage,
		OnSessionNotice:                  mgr.publishSessionNotice,
		OnStreamDisconnect:               mgr.handleStreamDisconnect,
		OnAgentEventWithGeneration:       mgr.handleAgentEventWithStartupGeneration,
		OnStreamDisconnectWithGeneration: mgr.handleStreamDisconnectWithStartupGeneration,
		OnGitStatus:                      mgr.handleGitStatusUpdate,
		OnGitCommit:                      mgr.handleGitCommitCreated,
		OnGitReset:                       mgr.handleGitResetDetected,
		OnBranchSwitch:                   mgr.handleBranchSwitch,
		OnFileChange:                     mgr.handleFileChangeNotification,
		OnWorktreeInventory:              mgr.handleWorktreeInventory,
		OnShellOutput:                    mgr.handleShellOutput,
		OnShellExit:                      mgr.handleShellExit,
		OnProcessOutput:                  mgr.handleProcessOutput,
		OnProcessStatus:                  mgr.handleProcessStatus,
	}, nil, stopCh)
	mgr.streamManager.isExecutionCurrent = func(execution *AgentExecution) bool {
		current, exists := mgr.executionStore.Get(execution.ID)
		return exists && current == execution && mgr.runtimeExecutionCurrent(execution)
	}
	mgr.streamManager.executionEligibilityState = mgr.streamExecutionEligibility
	mgr.streamManager.onDeliveryReconciliationPhase = mgr.recordDeliveryReconciliationPhase
	mgr.streamManager.restoreSSHDelivery = mgr.reconnectSSHDelivery
	mgr.streamManager.onRuntimeStorageProbe = mgr.applyRuntimeStorageProbe
	mgr.streamManager.onRuntimeStoragePressure = mgr.applyRuntimeStoragePressure
	mgr.streamManager.onRuntimeStorageDetached = mgr.retireRuntimeStorageObservation

	// Set session manager dependencies for full orchestration
	sessionManager.SetDependencies(eventPublisher, mgr.streamManager, executionStore, historyManager)
	sessionManager.SetPromptStarter(mgr.BeginPrompt)
	sessionManager.promptHandoffEnded = mgr.endPromptHandoff
	sessionManager.preparePromptMCP = mgr.preparePromptMCP
	sessionManager.persistPromptTurnBinding = mgr.persistExecutorRunningResult
	sessionManager.SetInitialPromptFailureHandler(mgr.handleInitialPromptFailure)
	sessionManager.SetTurnChangeCaptureCallbacks(mgr.admitTurnChangeCapture, mgr.failTurnChangeDispatch)

	mgr.pollAggregator = newWorkspacePollAggregator(mgr)

	if executorRegistry != nil {
		mgr.logger.Info("initialized with runtimes", zap.Int("count", len(executorRegistry.List())))
	}

	return mgr
}

// SetTurnChangeCaptureHandler installs the task-owned immutable interval
// coordinator. Set this during backend composition before runtime prompts are
// accepted.
func (m *Manager) SetTurnChangeCaptureHandler(handler TurnChangeCaptureHandler) {
	m.turnChangeCaptureHandler = handler
}

// SetAbsentRemoteOwnerHandler installs the orchestrator's settlement for a
// session whose remote owner is proven absent. Deferred recovery finishes after
// startup reconciliation has already skipped the session. The handler runs while
// the launch guard is still held. An error keeps recovery pending for retry.
// Set it during backend composition.
func (m *Manager) SetAbsentRemoteOwnerHandler(handler func(context.Context, *models.ExecutorRunning) error) {
	m.absentRemoteOwnerHandler = handler
}

func (m *Manager) handleInitialPromptFailure(failure InitialPromptFailure) {
	execution, exists := m.executionStore.Get(failure.ExecutionID)
	if !exists {
		m.logger.Debug("ignoring stale initial prompt delivery failure",
			zap.String("execution_id", failure.ExecutionID),
			zap.Uint64("prompt_generation", failure.PromptGeneration))
		return
	}
	if failure.SessionID != "" && execution.SessionID != failure.SessionID {
		m.logger.Debug("ignoring initial prompt failure for a different session",
			zap.String("execution_id", failure.ExecutionID),
			zap.String("failure_session_id", failure.SessionID),
			zap.String("execution_session_id", execution.SessionID))
		return
	}
	storage, _ := agentctl.StorageDiagnosticFromError(failure.Err)
	settled := m.handleErrorEventWithInitialPromptReservation(execution, agentctl.AgentEvent{
		Type: toolStatusError,
		// Preserve the ACP prompt failure. Dynamic profiles classify this exact
		// provider diagnostic to decide whether a safe pre-result retry or
		// fallback is permitted; replacing it with a generic label makes a 529
		// indistinguishable from a local delivery failure.
		Error:            routingerr.Sanitize(failure.Err.Error()),
		Storage:          storage,
		SessionID:        execution.ACPSessionID(),
		PromptGeneration: failure.PromptGeneration,
		TurnID:           failure.TurnID,
	}, failure.InitialPromptReservation)
	if !settled {
		m.logger.Debug("ignoring superseded initial prompt delivery failure",
			zap.String("execution_id", failure.ExecutionID),
			zap.Uint64("prompt_generation", failure.PromptGeneration))
	}
}

// HandleSessionMode routes a session-level mode transition (from the gateway
// hub) into the per-workspace aggregator, which pushes the resulting
// workspace-effective mode to agentctl. See manager_subscription.go.
func (m *Manager) HandleSessionMode(sessionID string, mode WorkspacePollMode) {
	if m.pollAggregator == nil {
		return
	}
	m.pollAggregator.HandleSessionMode(sessionID, mode)
}

// flushCachedPollMode pushes any session mode the gateway cached before this
// execution was ready. Closes the pre-execution-focus race where the frontend
// sent session.focus during execution startup and the cached mode never
// reached agentctl. No-op when nothing was cached.
func (m *Manager) flushCachedPollMode(sessionID string) {
	if m.pollAggregator == nil {
		return
	}
	m.pollAggregator.FlushSessionMode(sessionID)
}

// SetWorktreeManager sets the worktree manager for Git worktree isolation.
//
// This must be called before launching agents if Git worktree support is enabled in the runtime.
// The worktree manager creates isolated Git working directories for each agent execution,
// allowing multiple agents to work on the same repository without conflicts.
//
// Call this during initialization, typically when setting up the orchestrator service.
// If not set, agents will work directly in the repository's main working directory.
func (m *Manager) SetWorktreeManager(worktreeMgr *worktree.Manager) {
	m.worktreeMgr = worktreeMgr
	// Register the worktree preparer so that executor type "worktree" gets
	// worktree-specific preparation (create git worktree, checkout PR branch)
	// instead of the generic local preparer.
	if m.preparerRegistry != nil {
		m.preparerRegistry.Register(models.ExecutorTypeWorktree, NewWorktreePreparer(worktreeMgr, m.logger))
	}
}

// WorktreeManager returns the configured worktree manager. Returns nil
// when worktree support has not been wired (legacy / tests). Used by
// the office task-handoffs cleaner to translate worktree IDs into
// disk operations.
func (m *Manager) WorktreeManager() *worktree.Manager {
	return m.worktreeMgr
}

// SetMCPHandler sets the MCP request handler for dispatching MCP tool calls.
//
// MCP requests from agents flow through the agent stream (WebSocket) to the backend,
// where they are dispatched to this handler. This enables agents to use MCP tools
// like listing workspaces, boards, tasks, and asking user questions.
//
// Streams resolve the current handler for each request, so recovered streams
// can connect before startup wiring installs the dispatcher.
func (m *Manager) SetMCPHandler(handler agentctl.MCPHandler) {
	m.streamManager.setMCPHandler(handler)
}

// MCPHandlerFor returns the execution-bound MCP handler for one execution's stream.
func (m *Manager) MCPHandlerFor(execution *AgentExecution) agentctl.MCPHandler {
	if m == nil || m.streamManager == nil {
		return nil
	}
	return m.streamManager.mcpHandlerFor(execution)
}

// SetAgentDeliveryRepository wires the backend inbox used by retained
// agentctl streams. The repository is optional for isolated runtimes and
// legacy embedders; when present, reconnects resume from the projected cursor.
func (m *Manager) SetAgentDeliveryRepository(repository AgentDeliveryRepository) {
	if m == nil || m.streamManager == nil {
		return
	}
	m.streamManager.setAgentDeliveryRepository(repository)
}

// CredentialsManager returns the credentials manager the manager launches
// agents with, for read-only inspection by admission checks.
func (m *Manager) CredentialsManager() CredentialsManager {
	return m.credsMgr
}

// SetMCPIdentityScoper installs the per-user scoping hook for in-session MCP
// tool calls.
//
// Unlike the external /mcp endpoint — where the agent presents a personal
// access token and the auth middleware resolves the identity — MCP requests
// relayed over an agent's own stream carry no credential. Without this hook
// they reach the task service with no identity, which that service reads as an
// internal caller and serves unscoped, so an agent supplying another user's
// task_id or workflow_id would be given their data.
//
// Set once during startup wiring, before agents start making MCP calls. Leave
// unset to keep dispatch unscoped (single-user instances).
func (m *Manager) SetMCPIdentityScoper(scoper MCPIdentityScoper) {
	m.streamManager.setMCPIdentityScoper(scoper)
}

// SetMCPPrincipalScoper installs the trusted in-session MCP principal resolver.
// The resolver derives automation identity and workspace boundaries from the
// execution's own task and session, never from the agent request payload.
func (m *Manager) SetMCPPrincipalScoper(scoper MCPPrincipalScoper) {
	m.streamManager.setMCPPrincipalScoper(scoper)
}

// SetSessionAccessChecker installs the per-user session visibility check used
// by GetOrEnsureExecution and EnsurePassthroughExecution. The checker must
// return nil for contexts without a request identity (internal callers). Set
// once during startup wiring, before the HTTP server accepts connections.
func (m *Manager) SetSessionAccessChecker(check func(ctx context.Context, sessionID string) error) {
	m.sessionAccessCheck = check
}

// SetSessionExecAccessChecker installs the session.exec check used by the
// terminal, shell, file-write, VS Code and port-preview surfaces.
func (m *Manager) SetSessionExecAccessChecker(check func(ctx context.Context, sessionID string) error) {
	m.sessionExecCheck = check
}

// SetLaunchPendingCheck installs the read that reports whether a session has an
// accepted launch still in progress. Set once during startup wiring, before the
// HTTP server accepts connections.
func (m *Manager) SetLaunchPendingCheck(check func(sessionID string) bool) {
	m.launchPendingCheck = check
}

// CheckSessionExecAccess authorizes an execution-capable session operation.
// It falls back to the read check when no exec checker is wired, so an
// unwired build is no more permissive than before this scope existed.
func (m *Manager) CheckSessionExecAccess(ctx context.Context, sessionID string) error {
	if m.executionPolicy != nil {
		if execution, ok := m.executionStore.GetBySessionID(sessionID); ok {
			if err := m.CheckExecutionPolicy(executionPolicyType(execution)); err != nil {
				return err
			}
		}
	}
	if m.sessionExecCheck == nil {
		return m.CheckSessionAccess(ctx, sessionID)
	}
	return m.sessionExecCheck(ctx, sessionID)
}

// SetPassthroughLookup installs the durable passthrough-mode read used at
// startup step 3 to exclude passthrough sessions from the recovery guard
// (AC-EXECUTORS-SURVIVAL-005.3). Must read TaskSession.IsPassthrough from the
// durable store, never from in-memory execution state -- that state is empty
// at this point in startup, which would silently guard every passthrough
// session instead of excluding it. Set once during startup wiring, before
// Start runs.
func (m *Manager) SetPassthroughLookup(lookup PassthroughLookup) {
	m.passthroughLookup = lookup
}

// SetRecoveryGuard installs a pre-populated recovery guard, replacing the
// empty one NewManager created. Backend startup composition uses this to
// hand Start the same guard TakeStartupRecoveryGuards already took sessions
// on before any control server was contacted (AC-EXECUTORS-SURVIVAL-002.8) --
// something that must happen ahead of an adoption attempt this Manager
// doesn't yet exist to perform itself. Start's own guard-taking is still
// safe to run afterward: AcquireOrObserve treats an already-guarded session
// as observed, not re-acquired. A nil guard is ignored so a caller with
// nothing pre-taken leaves the Manager's own default in place.
func (m *Manager) SetRecoveryGuard(guard *RecoveryGuard) {
	if guard == nil {
		return
	}
	m.recoveryGuard = guard
}

// SetRecoveryDeadline installs the configured AC-EXECUTORS-SURVIVAL-003.7
// recovery deadline duration. Zero (unset) falls back to the AC's own 30s
// default at Start.
func (m *Manager) SetRecoveryDeadline(d time.Duration) {
	m.recoveryDeadline = d
}

// SetRecoveryDeadlineStart installs the AC-EXECUTORS-SURVIVAL-003.7 recovery
// deadline's clock start: the instant this launch first contacted a recorded
// control endpoint. A zero value (no adoption attempted, or none recorded)
// falls back to Start's own invocation time. Set once during startup wiring,
// before Start runs.
func (m *Manager) SetRecoveryDeadlineStart(t time.Time) {
	m.recoveryDeadlineStart = t
}

// SetAgentSurvivalEnabled installs the features.agentSurvival capability
// state that StopAgentWithReason reads to decide between a survivable detach
// and today's terminating stop on backend shutdown. Set once during startup
// wiring, before Start runs.
func (m *Manager) SetAgentSurvivalEnabled(enabled bool) {
	m.agentSurvivalEnabled = enabled
}

// RecoveryGuard exposes the in-memory recovery guard so it can be wired into
// an ExecutorBackend that supports AC-EXECUTORS-SURVIVAL-002.16 (currently
// StandaloneExecutor, via SetUnstoppableSessionRecorder). Always non-nil.
func (m *Manager) RecoveryGuard() *RecoveryGuard {
	return m.recoveryGuard
}

// WasSessionRetracked reports whether sessionID was successfully re-tracked
// during this backend's most recent Start() recovery pass
// (AC-EXECUTORS-SURVIVAL-003.1). Safe for concurrent use.
func (m *Manager) WasSessionRetracked(sessionID string) bool {
	if sessionID == "" {
		return false
	}
	m.retrackedSessionsMu.RLock()
	defer m.retrackedSessionsMu.RUnlock()
	_, ok := m.retrackedSessions[sessionID]
	return ok
}

// markSessionRetracked records sessionID as re-tracked for the current
// Start() pass. See retrackedSessions.
func (m *Manager) markSessionRetracked(sessionID string) {
	if sessionID == "" {
		return
	}
	m.retrackedSessionsMu.Lock()
	m.retrackedSessions[sessionID] = struct{}{}
	m.retrackedSessionsMu.Unlock()
}

// resetRetrackedSessions clears the re-tracked set at the start of a new
// Start() pass.
func (m *Manager) resetRetrackedSessions() {
	m.retrackedSessionsMu.Lock()
	m.retrackedSessions = make(map[string]struct{})
	m.retrackedSessionsMu.Unlock()
}

// wasCreatedThisLifetime reports whether sessionID's executors_running row
// was created by THIS backend process via Launch, as opposed to inherited
// from an earlier launch and re-tracked at startup. See
// standaloneOwnSessions. Safe for concurrent use.
func (m *Manager) wasCreatedThisLifetime(sessionID string) bool {
	if sessionID == "" {
		return false
	}
	m.standaloneOwnSessionsMu.RLock()
	defer m.standaloneOwnSessionsMu.RUnlock()
	_, ok := m.standaloneOwnSessions[sessionID]
	return ok
}

// markSessionCreatedThisLifetime records sessionID as created by this
// backend process. See standaloneOwnSessions. Never cleared: unlike
// retrackedSessions this must survive for the whole process lifetime, not
// just one Start() pass.
func (m *Manager) markSessionCreatedThisLifetime(sessionID string) {
	if sessionID == "" {
		return
	}
	m.standaloneOwnSessionsMu.Lock()
	m.standaloneOwnSessions[sessionID] = struct{}{}
	m.standaloneOwnSessionsMu.Unlock()
}

// SetAttachmentReader wires the backend attachment reader used by prompt
// dispatch. Claimed descriptors are streamed into the active agentctl
// session immediately before an ACP prompt is sent.
func (m *Manager) SetAttachmentReader(reader AttachmentReader) {
	if m.sessionManager != nil {
		m.sessionManager.SetAttachmentReader(reader)
	}
}

// SetEnvironmentAccessChecker installs the per-user environment visibility
// check used by GetOrEnsureExecutionForEnvironment (terminal env-shell route).
func (m *Manager) SetEnvironmentAccessChecker(check func(ctx context.Context, environmentID string) error) {
	m.environmentAccessCheck = check
}

// SetEnvironmentExecAccessChecker installs the session.exec check for the
// environment-keyed surfaces that destroy or open a PTY.
func (m *Manager) SetEnvironmentExecAccessChecker(check func(ctx context.Context, environmentID string) error) {
	m.environmentExecCheck = check
}

// CheckEnvironmentExecAccess authorizes an execution-capable environment
// operation. It falls back to the read check when no exec checker is wired,
// so an unwired build is no more permissive than before this scope existed.
func (m *Manager) CheckEnvironmentExecAccess(ctx context.Context, taskEnvironmentID string) error {
	if m.environmentExecCheck == nil {
		return m.CheckEnvironmentAccess(ctx, taskEnvironmentID)
	}
	return m.environmentExecCheck(ctx, taskEnvironmentID)
}

// SetTaskAccessChecker installs the per-user task visibility check used by
// the task-keyed SSR terminal route. The checker must return nil for contexts
// without a request identity (internal callers).
func (m *Manager) SetTaskAccessChecker(check func(ctx context.Context, taskID string) error) {
	m.taskAccessCheck = check
}

// SetTaskEnvironmentAccessChecker installs the per-user check for a
// (task, environment) pair, used by the task-keyed SSR terminal route which
// merges terminals from the task with unmanaged shells from the environment.
func (m *Manager) SetTaskEnvironmentAccessChecker(check func(ctx context.Context, taskID, environmentID string) error) {
	m.taskEnvironmentAccessCheck = check
}

// CheckSessionAccess authorizes a session-scoped operation for the ctx
// identity. Handlers that resolve an execution by a bare in-memory lookup
// (vscode/port reverse proxies) must call this before serving, since only the
// GetOrEnsure* paths run the check internally. No-op when no checker is set.
func (m *Manager) CheckSessionAccess(ctx context.Context, sessionID string) error {
	if m.sessionAccessCheck == nil {
		return nil
	}
	return m.sessionAccessCheck(ctx, sessionID)
}

// CheckEnvironmentAccess authorizes an environment-scoped operation for the ctx
// identity. The environment-keyed sibling of CheckSessionAccess, for handlers
// that act on a task environment without going through
// GetOrEnsureExecutionForEnvironment (the user-shell tear-down path).
// No-op when no checker is set.
func (m *Manager) CheckEnvironmentAccess(ctx context.Context, taskEnvironmentID string) error {
	if m.environmentAccessCheck == nil {
		return nil
	}
	return m.environmentAccessCheck(ctx, taskEnvironmentID)
}

// CheckTaskAccess authorizes a task-scoped operation for the ctx identity.
// The task-keyed sibling of CheckSessionAccess, for handlers that read
// task-owned state (the SSR terminal list) without going through an
// execution. No-op when no checker is set.
func (m *Manager) CheckTaskAccess(ctx context.Context, taskID string) error {
	if m.taskAccessCheck == nil {
		return nil
	}
	return m.taskAccessCheck(ctx, taskID)
}

// CheckTaskEnvironmentAccess authorizes a (task, environment) pair for the ctx
// identity: both IDs visible, and the environment actually bound to the task.
// Handlers that merge state keyed by both must use this rather than the two
// single-ID checks, which pass independently for an unrelated pair. No-op when
// no checker is set.
func (m *Manager) CheckTaskEnvironmentAccess(ctx context.Context, taskID, taskEnvironmentID string) error {
	if m.taskEnvironmentAccessCheck == nil {
		return nil
	}
	return m.taskEnvironmentAccessCheck(ctx, taskID, taskEnvironmentID)
}

// SetWorkspaceInfoProvider sets the provider for workspace information.
//
// The WorkspaceInfoProvider interface allows the lifecycle manager to dynamically create
// agent executions on-demand when the frontend connects to a session that doesn't have
// an active execution yet. This enables session resume after server restart or when
// accessing a session via URL (/task/[id]/[sessionId]).
//
// The provider must implement:
//   - GetWorkspaceInfoBySessionID(ctx, sessionID) - Returns workspace path, worktree info,
//     and MCP servers configured for the session
//
// This is typically called during initialization, with the task service as the provider.
// Without this, EnsureWorkspaceExecutionForSession will fail.
func (m *Manager) SetWorkspaceInfoProvider(provider WorkspaceInfoProvider) {
	m.workspaceInfoProvider = provider
}

// SetWorkspaceRecoveryErrorReporter installs the task-service callback for
// verified managed-clone relocation refusals.
func (m *Manager) SetWorkspaceRecoveryErrorReporter(reporter WorkspaceRecoveryErrorReporter) {
	m.workspaceRecoveryErrorReporter = reporter
}

// SetBootMessageService sets the service used to create boot messages in chat
// during agent startup. If not set, no boot messages will be created.
func (m *Manager) SetBootMessageService(svc BootMessageService) {
	m.bootMessageService = svc
}

// SetPreparerRegistry sets the registry of environment preparers.
func (m *Manager) SetPreparerRegistry(registry *PreparerRegistry) {
	m.preparerRegistry = registry
}

// SetSecretStore sets the secret store for encrypting runtime auth tokens.
func (m *Manager) SetSecretStore(store secrets.SecretStore) {
	m.secretStore = store
	m.wireKubernetesEnvironmentStore()
}

// SetSecretRuntimeResolver wires role-aware workspace secret resolution for
// task environments. A nil resolver keeps the store-level reveal behavior.
func (m *Manager) SetSecretRuntimeResolver(resolver secrets.RuntimeResolver) {
	m.secretRuntimeResolver = resolver
}

// SetAgentProfileReader wires the reader the launch-prep SkillDeployer uses
// to resolve full agent_profiles rows by id. Without it, the skill deploy
// step is silently skipped.
func (m *Manager) SetAgentProfileReader(reader AgentProfileReader) {
	m.agentProfileReader = reader
}

func (m *Manager) SetAutomationCredentialBindingReader(reader AutomationCredentialBindingReader) {
	m.automationCredentialBindingReader = reader
}

// SetSkillDeployer plugs in a concrete deployer that materialises per-profile
// skills + custom prompt into the workspace before launch. Default is a
// no-op deployer; office wires its real implementation here.
func (m *Manager) SetSkillDeployer(deployer SkillDeployer) {
	if deployer == nil {
		m.skillDeployer = NoopSkillDeployer()
		return
	}
	m.skillDeployer = deployer
}

// DockerClientProvider returns a function that lazily resolves the Docker client
// from the Docker executor in the registry. Returns nil if Docker is unavailable.
func (m *Manager) DockerClientProvider() func() *docker.Client {
	return func() *docker.Client {
		if m.executorRegistry == nil {
			return nil
		}
		backend, err := m.executorRegistry.GetBackend(executor.NameDocker)
		if err != nil {
			return nil
		}
		dockerExec, ok := backend.(*DockerExecutor)
		if !ok {
			return nil
		}
		return dockerExec.Client()
	}
}

// execAccessCheck returns the check that execution-capable surfaces must pass.
//
// It prefers the session.exec checker and falls back to the plain access check
// when no scoped checker is wired. The fallback is never weaker than the
// behavior before session.exec existed; production always wires both.
func (m *Manager) execAccessCheck() func(ctx context.Context, sessionID string) error {
	if m.sessionExecCheck != nil {
		return m.sessionExecCheck
	}
	return m.sessionAccessCheck
}

func (m *Manager) SetExecutorAdmission(admit func(context.Context, string, string, string) (context.Context, error)) {
	m.executorAdmission = admit
	if m.sessionManager != nil {
		m.sessionManager.executorAdmission = admit
	}
}

func (m *Manager) SetExecutionPolicy(p *policy.Policy) {
	m.executionPolicy = p
	if m.executorRegistry != nil {
		backend, _ := m.executorRegistry.GetBackend(executor.NameStandalone)
		if standalone, ok := backend.(*StandaloneExecutor); ok {
			standalone.executionPolicy = p
		}
	}
}

// SetSpriteGitHubLoginResolver wires verified host login for workspace recovery.
func (m *Manager) SetSpriteGitHubLoginResolver(resolve func(context.Context, string) (string, error)) {
	m.spriteGitHubLogin = resolve
}
