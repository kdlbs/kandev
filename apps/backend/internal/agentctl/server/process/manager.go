// Package process manages the agent subprocess lifecycle
package process

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/antigravityruntime"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentctl/journal"
	llmproxyserver "github.com/kandev/kandev/internal/agentctl/llmproxy"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
	"github.com/kandev/kandev/internal/agentctl/server/process/probe"
	"github.com/kandev/kandev/internal/agentctl/server/shell"
	"github.com/kandev/kandev/internal/agentctl/server/utility"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/deliverylimits"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/agentlaunch"
	"github.com/kandev/kandev/internal/common/launchwrapper"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/mcpmode"
	"github.com/kandev/kandev/internal/common/opencode"
	"github.com/kandev/kandev/internal/common/processidentity"
	"github.com/kandev/kandev/internal/common/securityutil"
	"github.com/kandev/kandev/internal/common/startupdiag"
	"github.com/kandev/kandev/internal/common/taskmemory"
	"github.com/kandev/kandev/internal/gitconfigenv"
	"github.com/kandev/kandev/internal/githubauth"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	systemmetrics "github.com/kandev/kandev/internal/system/metrics"
	tools "github.com/kandev/kandev/internal/tools/installer"
	"github.com/kandev/kandev/pkg/agent"
	"go.uber.org/zap"
)

// Status represents the agent process status
type Status string

const (
	copilotAppGrantEnvKey = "KANDEV_COPILOT_APP_GRANT"
	copilotTokenEnvKey    = "COPILOT_GITHUB_TOKEN"
)

const (
	StatusStopped      Status = "stopped"
	StatusStarting     Status = "starting"
	StatusRunning      Status = "running"
	StatusPaused       Status = "paused"
	StatusStopping     Status = "stopping"
	StatusError        Status = "error"
	claudeACPAgentType        = "claude-acp"
)

// defaultUpdatesChannelCapacity is the updates channel buffer size used when
// InstanceConfig.DetachedEventLimit is left at its Go zero value -- the
// common case for tests and any other caller that builds a config.InstanceConfig
// directly instead of going through Config.NewInstanceConfig. It matches the
// agentctl.detachedEventLimit catalog tunable's own default
// (AC-EXECUTORS-SURVIVAL-001.6).
const defaultUpdatesChannelCapacity = 100

// errorWrapper wraps an error so it can be stored in atomic.Value (which cannot store nil)
type errorWrapper struct {
	err error
}

type taskMemoryRuntime struct {
	enabled      bool
	oomKillCount func() (uint64, error)
}

// PendingPermission represents a permission request waiting for user response
type PendingPermission struct {
	ID                string
	RequestID         string
	Request           *adapter.PermissionRequest
	Snapshot          streams.PendingAgentPermission
	ResponseCh        chan *adapter.PermissionResponse
	CreatedAt         time.Time
	State             string
	AutoApproveOption *adapter.PermissionOption
	// HumanInput marks a provider-native question only a person can answer.
	// It bypasses every automatic policy branch and never carries an
	// AutoApproveOption.
	HumanInput bool
}

// PermissionOperationError carries a stable code across the agentctl stream.
type PermissionOperationError struct {
	Code string
}

func (e *PermissionOperationError) Error() string { return e.Code }

const maxPermissionTombstones = 256

// PermissionNotification is sent when the agent requests permission
type PermissionNotification struct {
	PendingID     string                     `json:"pending_id"`
	SessionID     string                     `json:"session_id"`
	ToolCallID    string                     `json:"tool_call_id"`
	Title         string                     `json:"title"`
	Options       []adapter.PermissionOption `json:"options"`
	ActionType    string                     `json:"action_type,omitempty"`
	ActionDetails map[string]interface{}     `json:"action_details,omitempty"`
	CreatedAt     time.Time                  `json:"created_at"`
}

// defaultStderrBufferSize is the number of recent stderr lines to keep for error context
const defaultStderrBufferSize = 50

const processKillRequiredExitGrace = 250 * time.Millisecond

// processDefaultExitGrace is the no-deadline upper bound for graceful adapters
// after adapter/stdin close. It is intentionally longer than the kill-required
// fast path so ACP-style agents can flush state, while still bounding callers
// that pass context.Background().
const processDefaultExitGrace = 5 * time.Second

const processGroupTerminateGrace = 2 * time.Second
const processGroupPollInterval = 50 * time.Millisecond
const shutdownObservationInitialBackoff = 50 * time.Millisecond
const shutdownObservationMaxBackoff = 200 * time.Millisecond
const processStderrDrainTimeout = time.Second

// Manager manages the agent subprocess
type Manager struct {
	providerAdmission      providerAdmission
	providerScoped         atomic.Bool
	providerScopeOnce      sync.Once
	providerScopeActivated chan struct{}
	// postedMessages pairs post_message_kandev calls with committed tool calls.
	publications              chan publicationRequest
	postedMessages            postedMessageBarrier
	postedMessageClaimTimeout time.Duration
	filePreviewOnce           sync.Once
	filePreviews              *filePreviewPool
	processManagerID          string
	questionImageWorkDir      string
	questionImageOnce         sync.Once
	questionImageSlots        chan struct{}
	cfg                       *config.InstanceConfig
	llmProxyMu                sync.Mutex
	llmProxy                  *llmproxyserver.Server
	llmProxyPendingNonce      string
	llmProxyNonces            map[uint64]string
	llmProxyEnv               []string
	llmProxyDirs              map[string][]string
	llmProxyOMPStateDir       string
	antigravityMCPInventoryMu sync.RWMutex
	antigravityMCPNames       []string
	antigravityMCPNamesKnown  bool
	builtinCatalogMu          sync.RWMutex
	builtinCatalog            func() map[mcpprofile.PackageID][]string
	logger                    *logger.Logger
	managedGitTools           installedManagedGitTools
	materializeGitHelperPath  string

	// deliveryJournal is opened before any agent process starts. A configured
	// but unreadable journal is an admission error, never a legacy fallback.
	deliveryJournal             *journal.Journal
	deliveryJournalErr          error
	deliveryLimit               int64
	deliveryWriter              *deliveryEventWriter
	shellDeliveryMu             sync.Mutex
	shellDelivery               map[shellDeliveryKey]shellDeliveryBaseline
	deliveryJournalMu           sync.RWMutex
	journalReclaim              journalReclaimer
	deliveryJournalClose        sync.Once
	deliveryJournalCloseErr     error
	deliveryWakeOnce            sync.Once
	deliveryWakeCh              chan struct{}
	deliverySubmissionMu        sync.Mutex
	deliveryActiveMu            sync.RWMutex
	deliveryActiveID            string
	deliveryHealth              DeliveryHealth
	deliveryFailureRevision     atomic.Uint64
	deliveryFailedSubmissionID  string
	deliveryFailureDrain        time.Duration
	deliveryPausedWriters       int
	deliveryBlocked             bool
	deliveryPressureCancelledID string
	deliveryPressureTerminalID  string
	deliveryPressureCauses      map[string]*streams.DeliveryStorageDiagnostic
	deliveryUserCancelledID     string
	deliveryCancellationFailed  bool
	deliveryPromptMu            sync.Mutex
	publicationEpoch            uint64
	deliveryPromptByGeneration  map[uint64]string
	deliverySubmissionHistory   map[uint64]string
	deliverySubmissionOrder     []uint64

	// deliveryTerminal orders the terminal decision for a submission with a
	// user cancellation's commit. Taken before deliveryActiveMu when both are needed.
	deliveryTerminal deliveryTerminalLock
	// deliveryCommitHook, when set, runs before the ordered writer commits a
	// batch. Tests use it to hold a commit at a known point.
	deliveryCommitHook func([]adapter.AgentEvent)

	openCodePluginMu             sync.Mutex
	openCodePluginSyncMu         sync.Mutex
	openCodePluginHost           *opencodeplugin.Host
	openCodePluginValidator      openCodePluginAdmissionValidator
	openCodePluginGuard          openCodePluginAdmissionGuard
	openCodePluginScheduledFence openCodePluginScheduledAdmissionGuard
	openCodePluginRetirer        openCodePluginClaimRetirer
	openCodePluginScheduledRaw   string
	openCodePluginScheduledReady bool
	openCodePluginContextRaw     string
	openCodePluginContextReady   bool
	contextWindowOrderMu         sync.Mutex
	contextWindowOrderKey        string
	contextWindowOrderStep       uint64
	openCodePluginBaseCaptured   bool
	openCodePluginBasePresent    bool
	openCodePluginBaseValue      string

	// diskSampler is the process-wide advisory capacity cache shared by every
	// instance. Nil falls back to a direct bounded read on the advisory route.
	diskSampler   *systemmetrics.DiskCapacitySampler
	diskSamplerMu sync.RWMutex
	// runtimeStorageCache is the last advisory snapshot produced by the
	// dedicated route. Ordinary status reads it without filesystem I/O.
	runtimeStorageCacheMu sync.RWMutex
	runtimeStorageCache   *streams.RuntimeStorageSnapshot

	// Process state
	cmd                         *exec.Cmd
	processLifecycle            processLifecycleHandle
	processLifecycleMu          sync.Mutex
	turnProcessGroupMu          sync.Mutex
	turnProcessGroups           map[string]turnProcessGroupIdentity
	turnProcessGroupHandles     map[turnProcessGroupKey]string
	turnProcessGroupInventoryMu sync.Mutex
	turnProcessGroupInventory   turnProcessGroupInventoryState
	stdin                       io.WriteCloser
	stdout                      io.ReadCloser
	stderr                      io.ReadCloser
	stderrPipeMu                sync.Mutex
	stderrReader                io.ReadCloser
	stderrWriter                io.WriteCloser
	status                      atomic.Value // Status
	stopInProgress              atomic.Int32
	exitCode                    atomic.Int32
	exitErr                     atomic.Value // error
	taskMemory                  taskMemoryRuntime
	oomKillAtStart              atomic.Uint64
	oomKillRecorded             atomic.Bool

	// Stderr buffering for error context
	stderrBuffer            []string
	stderrBufferTruncated   bool
	startupDiagnosticReason string
	stderrMu                sync.RWMutex
	managedNPMRawLines      []string
	managedNPMRawBytes      int
	managedNPMRawOverflow   bool
	stderrConsumer          adapter.StderrLineConsumer
	stderrSanitizer         adapter.StderrLineSanitizer

	// Workspace tracker for git status and file changes
	workspaceTracker *WorkspaceTracker
	passthrough      *PassthroughOwner
	projectMCP       *ProjectMCPFilesOwner
	providerProject  *providerProjectChange
	piBaseline       *piProjectBaseline
	// repoTrackers holds per-repository trackers for multi-repo task roots.
	// Each tracker stamps RepositoryName onto its emitted events and shares
	// subscriber channels with the root via the Manager fan-out.
	// Empty for single-repo workspaces.
	//
	// Mutated post-launch by RescanRepositories (multi-branch add) while other
	// goroutines (gateway subscribe/unsubscribe, poll-mode updates) iterate
	// the slice — every read and write must go through repoTrackersMu.
	// workspaceTracker is also guarded by the same lock because rescan can
	// swap it when transitioning single→multi mode.
	repoTrackers   []*WorkspaceTracker
	repoTrackersMu sync.RWMutex
	// workspaceSourceRoots is the canonical durable-source allowlist used both
	// by workspace operations and repository-child discovery. It is guarded by
	// repoTrackersMu so a rebind snapshots its proposed policy before creating
	// replacement trackers.
	workspaceSourceRoots           []string
	workspaceExcludedRoots         []string
	workspaceFileExclusions        []string
	workspaceFileExclusionRevision uint64
	// rescanMu serializes RescanRepositories calls so two concurrent
	// rescans can't both observe an empty tracker set and double-bootstrap
	// (or both append duplicate trackers for the same new child). The
	// per-field repoTrackersMu still allows concurrent subscribe/unsubscribe
	// readers while a rescan is in flight.
	rescanMu sync.Mutex
	// workspacePollMode is the most recent mode the gateway pushed for this
	// workspace. Trackers created after that point — rescan, rebind or
	// reconcile adding a repository to a workspace that is already focused —
	// inherit it, because no further push arrives unless the session's own
	// mode changes.
	//
	// Guarded by repoTrackersMu rather than a mutex of its own: the mode and
	// the tracker set have to move together. A separate lock let a tracker read
	// the mode, then get registered after a concurrent push had already
	// snapshotted the set — adopting a stale mode with its grace timer disarmed,
	// with nothing left to correct it.
	workspacePollMode    PollMode
	workspacePollModeSet bool
	// workspaceTrackersBySubpath caches per-subpath trackers for multi-repo
	// task roots. Key is the cleaned subpath (relative to cfg.WorkDir). The
	// root tracker lives in workspaceTracker above.
	workspaceTrackersBySubpath map[string]*WorkspaceTracker
	workspaceTrackersMu        sync.Mutex

	// baseBranchesMu guards mutations to cfg.BaseBranches so the
	// UpdateBaseBranches writer doesn't race with the rescan-path and
	// lazy-subpath readers that look up per-repo overrides via
	// lookupBaseBranch. Two existing mutexes already cover the trackers
	// themselves (repoTrackersMu, workspaceTrackersMu) but each guards a
	// different field — without this dedicated lock the writer could
	// publish a new map under repoTrackersMu while a reader walked the
	// same map under workspaceTrackersMu.
	baseBranchesMu sync.RWMutex

	// comparisonTargetsMu guards the provider-qualified target map separately
	// from branch-only overrides. Updating one target must not race tracker
	// creation or rewrite siblings' authoritative state.
	comparisonTargetsMu sync.RWMutex
	// trackerGitEnv is the process manager's detached snapshot of the instance
	// environment used by workspace trackers. Each tracker receives its own
	// copy so tracker-local changes cannot affect another tracker.
	trackerGitEnv   []string
	trackerGitEnvMu sync.RWMutex

	// comparisonTargetOps tracks one cancellable materialization per
	// repository scope. The wait group lets teardown observe all operations
	// that were admitted before shutdown.
	comparisonTargetOps          map[string]*comparisonTargetOperation
	comparisonTargetOpsMu        sync.Mutex
	comparisonTargetOpsWG        sync.WaitGroup
	comparisonTargetOpsStopping  bool
	comparisonTargetOpsPermanent bool

	// streamSubscribers tracks every workspace-stream subscriber attached
	// via SubscribeWorkspaceStream so RescanRepositories can wire new
	// per-repo trackers into the same channels without re-subscription. The
	// gateway only subscribes once per session; without this list, trackers
	// added post-launch (multi-branch transition) would emit events that
	// never reach the UI.
	streamSubscribers   map[types.WorkspaceStreamSubscriber]struct{}
	streamSubscribersMu sync.Mutex
	// workspaceGraphAfterPublish is an optional test synchronization hook. It
	// runs with streamSubscribersMu held, after a replacement graph is
	// published and before subscribers move to it. Nil in production.
	workspaceGraphAfterPublish func()

	// Script/process runner (dev server, setup, cleanup, custom)
	processRunner *ProcessRunner

	// workspacePreview owns ephemeral loopback static servers for current
	// editor-buffer HTML previews. It is closed with the agentctl instance.
	workspacePreview *WorkspacePreviewManager

	// Embedded shell session (auto-created when agent starts). Keep reads
	// independent of the teardown mutex and comparison-target admission.
	shell atomic.Pointer[shell.Session]

	// Per-terminal shell sessions for remote executor support
	shellMgr *shell.Manager

	// Protocol adapter for agent communication
	adapter                 adapter.AgentAdapter
	adapterCfg              *adapter.Config
	userInputRequestHandler adapter.UserInputRequestHandler
	// createAdapterFn is an optional test seam for adapter construction. Nil
	// uses createAdapter.
	createAdapterFn func() error

	// Agent event notifications (protocol-agnostic)
	updatesCh        chan adapter.AgentEvent
	adapterStageSeen atomic.Uint64
	adapterStageAt   atomic.Int64

	// Pending permission requests waiting for user response
	pendingPermissions       map[string]*PendingPermission
	permissionTombstones     map[string]string
	permissionTombstoneOrder []string
	permissionMu             sync.RWMutex

	// VS Code server manager (lazy-initialized on demand)
	vscode   *VscodeManager
	vscodeMu sync.Mutex

	// Git operator for git operations (lazy-initialized)
	gitOperator   *GitOperator
	gitOperatorMu sync.Mutex
	// gitOperatorsBySubpath caches per-subpath operators for multi-repo task
	// roots. Key is the cleaned subpath (relative to cfg.WorkDir); empty key
	// is reserved for the root operator and lives in gitOperator above.
	gitOperatorsBySubpath map[string]*GitOperator

	// Final command string (full command with all adapter args)
	finalCommand string

	// Synchronization
	mu     sync.RWMutex
	wg     sync.WaitGroup
	stopCh chan struct{}
	// stopChSnapshot mirrors stopCh for readers that must not take mu: Stop
	// holds mu.Lock() for its entire teardown, including waiting for
	// waitForExit to finish, so a stop-aware blocking send reached from that
	// same goroutine (e.g. the exit-error send in waitForExit) would deadlock
	// against Stop if it read stopCh under mu.RLock() instead. Start and
	// startOneShot store the freshly created channel here in the same place
	// they assign stopCh itself.
	stopChSnapshot atomic.Value // chan struct{}
	shutdownIntent atomic.Pointer[atomic.Bool]
	doneCh         chan struct{}
	// attach tracks the live backend event-stream connections (see
	// attachment.go). Zero value correctly starts an instance detached.
	attach attachTracker
	// offlineClock is nil in production and injects a controlled clock in tests.
	offlineClock offlineBudgetClock
	// turnOutcomeMu guards recorder wiring independently of lifecycle transitions.
	turnOutcomeMu            sync.RWMutex
	turnOutcomeRecorder      TurnOutcomeRecorder
	turnOutcomeInstanceID    string
	startMu                  sync.Mutex
	credentialImport         bool // guarded by startMu
	credentialImportBlocked  bool // guarded by startMu; held after uncertain process cleanup
	credentialStoreLock      *os.File
	startOperationMu         sync.Mutex
	admissionMu              sync.Mutex
	admissionCount           int
	agentStreamAdmissions    int
	reclaiming               bool
	reclaimDone              chan struct{}
	admissionDrained         chan struct{}
	stopping                 bool
	instanceCleanupHooks     []func() error
	lifetimeCtx              context.Context
	lifetimeCancel           context.CancelFunc
	mainReapPending          atomic.Bool
	openCodeServers          atomic.Pointer[[]openCodeServer]
	startupEvidenceMu        sync.Mutex
	startupGeneration        uint64
	startupEvidence          *types.ManagedStartupEvidence
	startupEvidenceDone      chan struct{}
	startupRuntime           managedRuntimeStartupSnapshot
	preparedRuntime          *managedruntime.PreparedRuntime
	retainedPreparedRuntimes []*managedruntime.PreparedRuntime
	managedRuntimeCommand    []string
	repairStore              *managedruntime.RepairStore
	repairPublicationTimer   *time.Timer
	configRevision           uint64
	workspaceEnvironment     *providerWorkspaceEnvironment
	preparedRuntimeRevision  uint64
	preparedRepairContext    *managedruntime.RepairContext
	preparedRepairEnv        []string
	preparedRepairInherited  []string
	repairInitialized        bool
	stopGeneration           uint64
	// repairPublicationContext is a deterministic test seam for publication
	// revalidation. Production leaves it nil and uses the repair store.
	repairPublicationContext func(context.Context, managedruntime.RepairContextInput) (managedruntime.RepairContext, error)
	// repairExpiryBeforeLock is a deterministic test seam for the publication
	// expiry race. Production leaves it nil.
	repairExpiryBeforeLock func()
	repairPublicationMu    sync.Mutex
	// stopChClosed guards close(stopCh), which is the only part of teardown
	// that is not naturally idempotent. It is reset wherever stopCh itself is
	// created so the flag always describes the current channel — a Start that
	// fails before reaching that point must not leave the flag describing a
	// channel that no longer exists.
	stopChClosed     atomic.Bool
	groupAliveFn     func(int) bool
	terminateGroupFn func(int) error
	killGroupFn      func(int) error
	waitGroupExitFn  func(context.Context, int) bool
	managerWaitFn    func(context.Context, <-chan struct{}, time.Duration) bool

	// agentProcessIdentity is the running agent child's birth identity,
	// reported in the delivery descriptor for per-session termination proof.
	agentProcessIdentity atomic.Pointer[processidentity.Identity]
	resourceProofs       resourceProofs
}

// ErrManagerStopping indicates that process admission is closed for teardown.
var ErrManagerStopping = errors.New("process manager is stopping")

// ErrConfigureWhileRunning reports a configuration attempt that arrived while
// the agent process was already starting or running. Callers classify this
// sentinel instead of matching error text.
var ErrConfigureWhileRunning = errors.New("cannot configure while agent is running")

func (m *Manager) admitStart() (func(), error) {
	return m.admitOperation(context.Background(), false)
}

func (m *Manager) admitOperation(ctx context.Context, agentStream bool) (func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		m.admissionMu.Lock()
		if m.stopping {
			m.admissionMu.Unlock()
			return nil, ErrManagerStopping
		}
		if !agentStream && m.reclaiming {
			done := m.reclaimDone
			m.admissionMu.Unlock()
			select {
			case <-done:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if m.admissionCount == 0 {
			m.admissionDrained = make(chan struct{})
		}
		m.admissionCount++
		if agentStream {
			m.agentStreamAdmissions++
		}
		m.admissionMu.Unlock()
		return m.admissionRelease(agentStream), nil
	}
}

func (m *Manager) admissionRelease(agentStream bool) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			m.admissionMu.Lock()
			m.admissionCount--
			if agentStream {
				m.agentStreamAdmissions--
			}
			if m.admissionCount == 0 {
				close(m.admissionDrained)
			}
			m.admissionMu.Unlock()
		})
	}
}

// beginOwnedReclamation atomically admits a journal reclamation only when no
// foreground operation owns an admission. Foreground admissions wait for the
// active reclamation through admitOperation.
func (m *Manager) beginOwnedReclamation(parent context.Context) (context.Context, func(), bool, error) {
	if parent == nil {
		parent = context.Background()
	}
	m.admissionMu.Lock()
	if m.stopping {
		m.admissionMu.Unlock()
		return nil, nil, false, ErrManagerStopping
	}
	if m.reclaiming || m.admissionCount > m.agentStreamAdmissions {
		m.admissionMu.Unlock()
		return nil, nil, false, nil
	}
	m.reclaiming = true
	m.reclaimDone = make(chan struct{})
	done := m.reclaimDone
	if m.admissionCount == 0 {
		m.admissionDrained = make(chan struct{})
	}
	m.admissionCount++
	m.admissionMu.Unlock()
	var once sync.Once
	releaseAdmission := func() {
		once.Do(func() {
			m.admissionMu.Lock()
			m.admissionCount--
			m.reclaiming = false
			close(done)
			if m.admissionCount == 0 {
				close(m.admissionDrained)
			}
			m.admissionMu.Unlock()
		})
	}
	operationCtx, release := m.ownedOperationContext(parent, releaseAdmission)
	return operationCtx, release, true, nil
}

func (m *Manager) foregroundIdleForReclaim() bool {
	m.admissionMu.Lock()
	defer m.admissionMu.Unlock()
	return m.reclaiming && m.admissionCount == m.agentStreamAdmissions+1
}

func (m *Manager) ownedOperationContext(parent context.Context, releaseAdmission func()) (context.Context, func()) {
	operationCtx, cancel := context.WithCancel(parent)
	lifetimeCtx := m.lifetimeCtx
	if lifetimeCtx == nil {
		lifetimeCtx = context.Background()
	}
	stopLifetimeCancel := context.AfterFunc(lifetimeCtx, cancel)
	var once sync.Once
	release := func() {
		once.Do(func() {
			stopLifetimeCancel()
			cancel()
			releaseAdmission()
		})
	}
	return operationCtx, release
}

// CloseAdmission rejects new process owners without waiting for in-flight
// handlers. Instance teardown calls it before shutting down HTTP.
func (m *Manager) CloseAdmission() {
	m.comparisonTargetOpsMu.Lock()
	m.comparisonTargetOpsStopping = true
	m.comparisonTargetOpsPermanent = true
	for _, operation := range m.comparisonTargetOps {
		operation.cancel()
	}
	m.comparisonTargetOpsMu.Unlock()

	m.admissionMu.Lock()
	m.stopping = true
	lifetimeCancel := m.lifetimeCancel
	m.admissionMu.Unlock()
	if lifetimeCancel != nil {
		lifetimeCancel()
	}
	if m.processRunner != nil {
		m.processRunner.BeginStop()
	}
	if m.shellMgr != nil {
		m.shellMgr.BeginStop()
	}
}

// CloseAdmissionIfIdle closes starts only when no workspace process owns the instance.
func (m *Manager) CloseAdmissionIfIdle() bool {
	m.admissionMu.Lock()
	defer m.admissionMu.Unlock()
	activeOperations := m.admissionCount
	if m.agentStreamAdmissions > 0 && m.Status() == StatusStopped && !m.mainReapPending.Load() {
		activeOperations -= m.agentStreamAdmissions
	}
	if m.stopping || m.stopInProgress.Load() > 0 || activeOperations != 0 || m.passthrough.Live() ||
		(m.shellMgr != nil && m.shellMgr.HasRunningTerminals()) {
		return false
	}
	if shell := m.Shell(); shell != nil && shell.HasUserWork() {
		return false
	}
	if m.hasWorkspaceEditor() || m.workspacePreview.hasOpenRoots() {
		return false
	}
	for _, process := range m.ListProcesses("") {
		switch process.Status {
		case types.ProcessStatusExited, types.ProcessStatusFailed, types.ProcessStatusStopped:
		default:
			return false
		}
	}
	m.stopping = true
	return true
}

func (m *Manager) hasWorkspaceEditor() bool {
	m.vscodeMu.Lock()
	defer m.vscodeMu.Unlock()
	if m.vscode == nil {
		return false
	}
	switch m.vscode.Info().Status {
	case VscodeStatusRunning, VscodeStatusStarting, VscodeStatusInstalling:
		return true
	default:
		return m.vscode.HasUnreapedOwnership()
	}
}

// BeginOwnedOperation admits instance-scoped work and returns a context that
// is canceled when either the caller ends or instance teardown begins. The
// release function must be called so StopForTeardown can finish draining.
func (m *Manager) BeginOwnedOperation(parent context.Context) (context.Context, func(), error) {
	return m.beginOwnedOperation(parent, false)
}

// BeginAgentStream tracks the delivery connection for teardown. Requests on
// that connection hold their own workspace admission while they execute.
func (m *Manager) BeginAgentStream(parent context.Context) (context.Context, func(), error) {
	return m.beginOwnedOperation(parent, true)
}

func (m *Manager) beginOwnedOperation(parent context.Context, agentStream bool) (context.Context, func(), error) {
	releaseAdmission, err := m.admitOperation(parent, agentStream)
	if err != nil {
		return nil, nil, err
	}
	operationCtx, release := m.ownedOperationContext(parent, releaseAdmission)
	return operationCtx, release, nil
}

// WaitForAdmission waits for starts admitted before CloseAdmission to finish.
func (m *Manager) WaitForAdmission(ctx context.Context) error {
	m.admissionMu.Lock()
	if m.admissionCount == 0 {
		m.admissionMu.Unlock()
		return nil
	}
	drained := m.admissionDrained
	m.admissionMu.Unlock()
	select {
	case <-drained:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// BeginStop closes process admission and drains starts already in flight.
func (m *Manager) BeginStop() {
	m.CloseAdmission()
	_ = m.WaitForAdmission(context.Background())
}

// NewManager creates a new process manager
func NewManager(cfg *config.InstanceConfig, log *logger.Logger) *Manager {
	imageWorkDir, _ := filepath.EvalSymlinks(cfg.WorkDir)
	cfg.WorkDir = resolveExistingWorkDir(cfg.WorkDir, log.WithFields(zap.String("component", "process-manager")))
	updatesChannelCapacity := cfg.DetachedEventLimit
	if updatesChannelCapacity <= 0 {
		updatesChannelCapacity = defaultUpdatesChannelCapacity
	}
	lifetimeCtx, lifetimeCancel := context.WithCancel(context.Background())
	m := &Manager{
		processManagerID:           uuid.NewString(),
		providerScopeActivated:     make(chan struct{}),
		questionImageWorkDir:       imageWorkDir,
		cfg:                        cfg,
		logger:                     log.WithFields(zap.String("component", "process-manager")),
		managedGitTools:            installedManagedGitToolsFromEnvironment(cfg.AgentEnv),
		materializeGitHelperPath:   config.InstalledGitCredentialHelperPath(),
		updatesCh:                  make(chan adapter.AgentEvent, updatesChannelCapacity),
		pendingPermissions:         make(map[string]*PendingPermission),
		lifetimeCtx:                lifetimeCtx,
		journalReclaim:             newJournalReclaimer(),
		lifetimeCancel:             lifetimeCancel,
		publications:               make(chan publicationRequest),
		deliveryPromptByGeneration: make(map[uint64]string),
		deliverySubmissionHistory:  make(map[uint64]string),
		deliveryPressureCauses:     make(map[string]*streams.DeliveryStorageDiagnostic),
		workspaceSourceRoots:       canonicalWorkspaceSourceRoots(cfg.WorkspaceSourceRoots),
		workspaceExcludedRoots:     canonicalWorkspaceSourceRoots(cfg.WorkspaceExcludedRoots),
		trackerGitEnv:              append([]string(nil), cfg.AgentEnv...),
		taskMemory: taskMemoryRuntime{
			enabled:      taskmemory.KillPreferenceEnabled(),
			oomKillCount: taskmemory.OOMKillCount,
		},
	}
	m.refreshAntigravityMCPInventory()
	if cfg.HomeDir != "" {
		exclusions := append([]string{cfg.WorkDir}, cfg.WorkspaceSourceRoots...)
		store, storeErr := managedruntime.OpenRepairStore(cfg.HomeDir, exclusions...)
		if storeErr != nil {
			log.Warn("managed runtime repair reuse is unavailable",
				zap.String("component", "process-manager"),
				zap.String("reason", "store_unavailable"))
		} else {
			m.repairStore = store
		}
	}
	if cfg.ProviderMCP != nil {
		m.requireProviderMCPProtocol()
	}
	if cfg.DurableJournalPath != "" {
		m.startDeliveryJournal(lifetimeCtx)
	}
	// Build the root plus any immediate sibling repositories and recursively
	// declared initialized submodules. The root remains a real empty-named
	// scope when it is itself a Git repository; a bare task root keeps the
	// existing multi-repository behavior.
	m.workspaceTracker, m.repoTrackers = m.buildWorkspaceTrackerGraph(
		lifetimeCtx,
		cfg.WorkDir,
		m.workspaceSourceRoots,
		false,
		false,
	)
	m.processRunner = NewProcessRunner(m.workspaceTracker, log, cfg.ProcessBufferMaxBytes)
	m.processRunner.SetInstanceID(cfg.InstanceID)
	m.workspacePreview = NewWorkspacePreviewManager(log)
	m.shellMgr = shell.NewManager(cfg.WorkDir, log)
	m.status.Store(StatusStopped)
	m.exitCode.Store(-1)
	m.passthrough = newPassthroughOwner(m)
	m.projectMCP = newProjectMCPFilesOwner(m)
	return m
}

// DeliveryJournal returns the owner-scoped journal and its initialization
// result. A configured storage failure is returned to admission callers so it
// cannot be misreported as a legacy-compatible peer.
func (m *Manager) DeliveryJournal() (*journal.Journal, error) {
	if m == nil {
		return nil, fmt.Errorf("process manager is nil")
	}
	m.deliveryJournalMu.RLock()
	defer m.deliveryJournalMu.RUnlock()
	if m.deliveryJournalErr != nil {
		return nil, m.deliveryJournalErr
	}
	if m.deliveryJournal == nil {
		return nil, journal.ErrJournalCorrupt
	}
	return m.deliveryJournal, nil
}

// DeliveryWakeups returns the bounded notification channel for committed
// journal output. The journal remains the source of truth; a wake only tells a
// stream writer to read from its own cursor.
func (m *Manager) DeliveryWakeups() <-chan struct{} {
	if !m.deliveryJournalAvailable() {
		return nil
	}
	m.deliveryWakeOnce.Do(func() {
		m.deliveryWakeCh = make(chan struct{}, 1)
	})
	return m.deliveryWakeCh
}

func (m *Manager) signalDeliveryWakeup() {
	if m.DeliveryWakeups() == nil {
		return
	}
	select {
	case m.deliveryWakeCh <- struct{}{}:
	default:
	}
}

func (m *Manager) deliveryJournalAvailable() bool {
	if m == nil {
		return false
	}
	m.deliveryJournalMu.RLock()
	defer m.deliveryJournalMu.RUnlock()
	return m.cfg != nil && m.cfg.DurableJournalPath != "" && m.deliveryJournal != nil && m.deliveryJournalErr == nil
}

// DeliveryCapability is the initialization-time protocol advertisement. A
// manager without an explicitly retained journal remains a genuine legacy
// peer; a configured journal failure is reported as unavailable instead.
func (m *Manager) DeliveryCapability() journal.StorageCapability {
	if m == nil || m.cfg == nil || m.cfg.DurableJournalPath == "" {
		return journal.StorageCapability{Version: journal.CurrentProtocolVersion, Reason: "storage_not_durable"}
	}
	m.deliveryJournalMu.RLock()
	defer m.deliveryJournalMu.RUnlock()
	if m.deliveryJournalErr != nil || m.deliveryJournal == nil {
		return journal.StorageCapability{Version: journal.CurrentProtocolVersion, Reason: "storage_unavailable"}
	}
	// Stream records are replayable and can be acknowledged by the connected
	// backend while a session is starting. Only an unsettled prompt outcome
	// makes a new prompt unsafe to admit here; recovery status still reports
	// unacknowledged stream records through the full descriptor.
	unresolved, err := m.deliveryJournal.HasUnresolvedSubmissions(context.Background())
	if err != nil {
		return journal.StorageCapability{Version: journal.CurrentProtocolVersion, Reason: "storage_unavailable"}
	}
	capability := journal.StorageCapability{Version: journal.CurrentProtocolVersion, Durable: true, Unresolved: unresolved}
	return capability.WithLimits(m.deliveryJournal)
}

// DeliveryRecoveryDescriptor returns the authenticated instance's durable
// identity and bounded retained-work evidence. A configured journal failure is
// returned to the caller; it must never look like an empty legacy journal.
func (m *Manager) DeliveryRecoveryDescriptor(ctx context.Context, streamID string) (journal.RecoveryDescriptor, error) {
	return m.deliveryRecoveryDescriptor(ctx, streamID, false)
}

// DeliveryCursorDescriptor reads authenticated cursor metadata without scheduled evidence.
func (m *Manager) DeliveryCursorDescriptor(ctx context.Context, streamID string) (journal.RecoveryDescriptor, error) {
	return m.deliveryRecoveryDescriptor(ctx, streamID, true)
}

func (m *Manager) deliveryRecoveryDescriptor(ctx context.Context, streamID string, cursorOnly bool) (journal.RecoveryDescriptor, error) {
	if m == nil || m.cfg == nil {
		return journal.RecoveryDescriptor{}, journal.ErrJournalCorrupt
	}
	currentStreamID := m.DeliveryStreamID()
	if streamID == "" {
		streamID = currentStreamID
	}
	if streamID != currentStreamID {
		return journal.RecoveryDescriptor{}, journal.ErrOwnerMismatch
	}
	capability := m.DeliveryCapability()
	if !capability.Durable {
		if capability.Reason == "storage_not_durable" {
			return journal.RecoveryDescriptor{
				StorageCapability: capability,
				ProcessManagerID:  m.ProcessManagerID(),
				SessionID:         m.cfg.SessionID,
				IncarnationID:     m.DeliveryIncarnationID(),
				HarnessGeneration: m.DeliveryHarnessGeneration(),
				StreamID:          currentStreamID,
				AgentProcess:      m.AgentProcessIdentity(),
			}, nil
		}
		return journal.RecoveryDescriptor{}, journal.ErrJournalCorrupt
	}
	deliveryJournal, err := m.DeliveryJournal()
	if err != nil {
		return journal.RecoveryDescriptor{}, err
	}
	read := deliveryJournal.RecoveryDescriptor
	if cursorOnly {
		read = deliveryJournal.RecoveryCursorDescriptor
	}
	descriptor, err := read(
		ctx,
		m.cfg.SessionID,
		m.DeliveryIncarnationID(),
		m.DeliveryHarnessGeneration(),
		currentStreamID,
	)
	if err != nil {
		return journal.RecoveryDescriptor{}, err
	}
	descriptor.StorageCapability = capability
	descriptor.ProcessManagerID = m.ProcessManagerID()
	descriptor.AgentProcess = m.AgentProcessIdentity()
	return descriptor, nil
}

// SuccessorDeliveryStreams lists streams in this session lifetime that belong
// to generations newer than the process owner's configured generation.
func (m *Manager) SuccessorDeliveryStreams(ctx context.Context) ([]journal.Stream, error) {
	if m == nil || m.cfg == nil {
		return nil, journal.ErrOwnerMismatch
	}
	deliveryJournal, err := m.DeliveryJournal()
	if err != nil {
		return nil, err
	}
	return deliveryJournal.ListSuccessorStreams(
		ctx, m.cfg.SessionID, m.DeliveryIncarnationID(), m.DeliveryHarnessGeneration(),
	)
}

// AbandonSuccessorDeliveryStream removes an uncommitted successor stream while
// the configured generation owner is idle. This process owns the journal and
// emits only to its configured stream, so a newer-generation stream has no
// live writer through this owner.
func (m *Manager) AbandonSuccessorDeliveryStream(ctx context.Context, expected journal.Stream) error {
	if m == nil || m.cfg == nil {
		return journal.ErrOwnerMismatch
	}
	deliveryJournal, err := m.DeliveryJournal()
	if err != nil {
		return err
	}
	if !m.deliverySubmissionMu.TryLock() {
		return journal.ErrSubmissionState
	}
	defer m.deliverySubmissionMu.Unlock()
	sessionID, incarnationID, generation := m.DeliverySubmissionIdentity()
	if expected.SessionID != sessionID || expected.IncarnationID != incarnationID ||
		expected.HarnessGeneration <= generation || m.activeDeliverySubmissionID() != "" {
		return journal.ErrOwnerMismatch
	}
	return deliveryJournal.AbandonStream(ctx, expected)
}

// AbandonFailedBootstrapDeliveryStream removes this owner's stream after its
// agent process has stopped and the lifecycle has confirmed that SQL never
// committed the successor generation or its cursor.
func (m *Manager) AbandonFailedBootstrapDeliveryStream(ctx context.Context, streamID string, generation uint64) error {
	if m == nil || m.cfg == nil || m.Status() != StatusStopped {
		return journal.ErrSubmissionState
	}
	deliveryJournal, err := m.DeliveryJournal()
	if err != nil {
		return err
	}
	if !m.deliverySubmissionMu.TryLock() {
		return journal.ErrSubmissionState
	}
	defer m.deliverySubmissionMu.Unlock()
	sessionID, incarnationID, configuredGeneration := m.DeliverySubmissionIdentity()
	if streamID != m.DeliveryStreamID() || generation != configuredGeneration ||
		m.activeDeliverySubmissionID() != "" {
		return journal.ErrOwnerMismatch
	}
	stream, err := deliveryJournal.GetStream(ctx, streamID)
	if err != nil {
		return err
	}
	if stream.SessionID != sessionID || stream.IncarnationID != incarnationID ||
		stream.HarnessGeneration != generation {
		return journal.ErrOwnerMismatch
	}
	return deliveryJournal.AbandonStream(ctx, stream)
}

// DeliveryStreamID returns the stable transport stream identity. Agentctl
// instance IDs identify a process incarnation and may change during executor
// replacement; the Kandev session owns the retained event stream.
func (m *Manager) DeliveryStreamID() string {
	if m == nil {
		return ""
	}
	m.deliveryJournalMu.RLock()
	defer m.deliveryJournalMu.RUnlock()
	return m.deliveryStreamIDLocked()
}

func (m *Manager) deliveryStreamIDLocked() string {
	if m.cfg == nil {
		return ""
	}
	if m.cfg.DeliveryStreamID != "" {
		return m.cfg.DeliveryStreamID
	}
	if m.cfg.SessionID != "" {
		return m.cfg.SessionID
	}
	return m.cfg.InstanceID
}

var errDeliveryFenceUncertified = errors.New("delivery fence cannot certify uncommitted updates")

// DeliveryOrigin returns the current delivery stream identity and the exact
// committed sequence preceding a bridge request. It fences the adapter update
// queue so later notifications cannot advance the snapshot and earlier events
// are committed first; unavailable storage or uncommitted earlier updates fail
// closed.
//
// The journal read runs on the caller goroutine while the adapter's sole
// update consumer waits at the fence. That keeps a slow or canceled journal
// read off the forwarding loop and bounds the consumer wait by the fence
// deadline.
func (m *Manager) DeliveryOrigin(ctx context.Context) (string, uint64, bool) {
	if m == nil || ctx == nil || ctx.Err() != nil {
		return "", 0, false
	}
	m.mu.RLock()
	adpt := m.adapter
	m.mu.RUnlock()
	fenceCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if fence, ok := adpt.(interface {
		WithDeliveryFence(context.Context, func()) error
	}); ok {
		snapshotReady := make(chan struct{}, 1)
		releaseCapture := make(chan struct{})
		var releaseOnce sync.Once
		release := func() { releaseOnce.Do(func() { close(releaseCapture) }) }
		fenceDone := make(chan error, 1)
		go func() {
			fenceDone <- fence.WithDeliveryFence(fenceCtx, func() {
				snapshotReady <- struct{}{}
				select {
				case <-releaseCapture:
				case <-fenceCtx.Done():
				}
			})
		}()
		select {
		case <-snapshotReady:
			streamID, sequence, ok := m.deliveryOriginCommitted(fenceCtx)
			release()
			if err := <-fenceDone; err != nil || !ok {
				return "", 0, false
			}
			return streamID, sequence, true
		case <-fenceCtx.Done():
			release()
			cancel()
			<-fenceDone
			return "", 0, false
		case <-fenceDone:
			return "", 0, false
		}
	}
	streamID, sequence, ok := m.deliveryOriginCommitted(fenceCtx)
	return streamID, sequence, ok
}

func (m *Manager) deliveryOriginCommitted(ctx context.Context) (string, uint64, bool) {
	if ctx == nil || ctx.Err() != nil {
		return "", 0, false
	}
	streamID := m.DeliveryStreamID()
	if streamID == "" {
		return "", 0, false
	}
	deliveryJournal, err := m.DeliveryJournal()
	if err != nil {
		return "", 0, false
	}
	stream, err := deliveryJournal.GetStream(ctx, streamID)
	if err != nil || stream.HighWater == 0 || ctx.Err() != nil {
		return "", 0, false
	}
	return streamID, stream.HighWater, true
}

// RolloverDeliveryStream changes only the retained transport identity after
// the current stream is idle and settled. Native harness generation and the
// active ACP conversation remain unchanged; callers persist the corresponding
// backend checkpoint before admitting the next submission.
func (m *Manager) RolloverDeliveryStream(ctx context.Context, replacementID string) error {
	if m == nil || replacementID == "" {
		return journal.ErrOwnerMismatch
	}
	if m.activeDeliverySubmissionID() != "" {
		return journal.ErrSubmissionState
	}
	deliveryJournal, err := m.DeliveryJournal()
	if err != nil {
		return err
	}
	oldID := m.DeliveryStreamID()
	sessionID, incarnationID, generation := m.DeliverySubmissionIdentity()
	if err := deliveryJournal.RolloverStream(ctx, oldID, journal.Stream{
		StreamID: replacementID, SessionID: sessionID, IncarnationID: incarnationID, HarnessGeneration: generation,
	}); err != nil {
		return err
	}
	m.deliveryJournalMu.Lock()
	if m.cfg != nil {
		m.cfg.DeliveryStreamID = replacementID
	}
	m.deliveryJournalMu.Unlock()
	return nil
}

// DeliveryIncarnationID returns the durable Kandev session lifetime that owns
// this agentctl instance. The stream ID fallback preserves legacy test and
// standalone configurations that do not provide continuity metadata.
func (m *Manager) DeliveryIncarnationID() string {
	if m == nil {
		return ""
	}
	m.deliveryJournalMu.RLock()
	defer m.deliveryJournalMu.RUnlock()
	return m.deliveryIncarnationIDLocked()
}

func (m *Manager) deliveryIncarnationIDLocked() string {
	if m.cfg == nil {
		return ""
	}
	if m.cfg.DeliveryIncarnationID != "" {
		return m.cfg.DeliveryIncarnationID
	}
	return m.deliveryStreamIDLocked()
}

// DeliveryHarnessGeneration returns the native conversation generation for
// durable owner fencing. Legacy configurations start at generation one.
func (m *Manager) DeliveryHarnessGeneration() uint64 {
	if m == nil {
		return 1
	}
	m.deliveryJournalMu.RLock()
	defer m.deliveryJournalMu.RUnlock()
	return m.deliveryHarnessGenerationLocked()
}

func (m *Manager) deliveryHarnessGenerationLocked() uint64 {
	if m.cfg == nil || m.cfg.DeliveryHarnessGeneration == 0 {
		return 1
	}
	return m.cfg.DeliveryHarnessGeneration
}

// AdmitDeliverySubmission records a submission and advances it to accepted
// before the caller acknowledges admission. Dispatch is a separate operation
// because an accepted record can safely wait for reconciliation.
func (m *Manager) AdmitDeliverySubmission(ctx context.Context, submission journal.Submission) (journal.Submission, error) {
	deliveryJournal, err := m.DeliveryJournal()
	if err != nil {
		return journal.Submission{}, err
	}
	if err := m.refreshDeliveryPressure(ctx, deliveryJournal, ""); err != nil {
		return journal.Submission{}, err
	}
	m.deliveryActiveMu.RLock()
	blockedErr := m.deliveryBlockedErrorLocked()
	m.deliveryActiveMu.RUnlock()
	if blockedErr != nil {
		return journal.Submission{}, blockedErr
	}
	if submission.StreamID == "" {
		submission.StreamID = m.DeliveryStreamID()
	}
	return (&SubmissionDelivery{Journal: deliveryJournal}).Admit(ctx, submission)
}

// DispatchDeliverySubmission reconciles the immutable submission before it
// invokes the harness. The manager-level lock prevents two requests in this
// process from both observing accepted and dispatching the same prompt.
func (m *Manager) DispatchDeliverySubmission(
	ctx context.Context,
	id string,
	call func(context.Context) error,
) (journal.Submission, error) {
	deliveryJournal, err := m.DeliveryJournal()
	if err != nil {
		return journal.Submission{}, err
	}
	m.deliverySubmissionMu.Lock()
	defer m.deliverySubmissionMu.Unlock()
	if err := m.refreshDeliveryPressure(ctx, deliveryJournal, ""); err != nil {
		return journal.Submission{}, err
	}
	m.deliveryActiveMu.Lock()
	if blockedErr := m.deliveryBlockedErrorLocked(); blockedErr != nil {
		m.deliveryActiveMu.Unlock()
		return journal.Submission{}, blockedErr
	}
	m.deliveryActiveID = id
	m.deliveryActiveMu.Unlock()
	defer func() {
		m.deliveryActiveMu.Lock()
		m.deliveryActiveID = ""
		m.deliveryActiveMu.Unlock()
	}()
	stopping := m.shutdownIntent.Load()
	return (&SubmissionDelivery{Journal: deliveryJournal, Stopping: stopping}).Dispatch(ctx, id, func(ctx context.Context) error {
		m.setBudgetInFlight(id)
		defer m.clearBudgetInFlight(id)
		return call(streams.WithPromptSubmissionID(ctx, id))
	})
}

func (m *Manager) activeDeliverySubmissionID() string {
	m.deliveryActiveMu.RLock()
	defer m.deliveryActiveMu.RUnlock()
	return m.deliveryActiveID
}

// TrackDeliverySubmission associates the current prompt generation with its
// immutable submission. Older generations remain attributable through bounded
// history after a successor is dispatched.
func (m *Manager) TrackDeliverySubmission(submissionID string, promptGeneration uint64) {
	if m == nil || submissionID == "" {
		return
	}
	m.deliveryPromptMu.Lock()
	if m.deliveryPromptByGeneration == nil {
		m.deliveryPromptByGeneration = make(map[uint64]string)
	}
	m.publicationEpoch++
	clear(m.deliveryPromptByGeneration)
	m.deliveryPromptByGeneration[promptGeneration] = submissionID
	m.recordDeliverySubmissionHistoryLocked(promptGeneration, submissionID)
	m.deliveryPromptMu.Unlock()
}

// recordDeliverySubmissionHistoryLocked keeps bounded attribution for claims
// captured during an older prompt. It never lets a late observation adopt the
// current active submission.
func (m *Manager) recordDeliverySubmissionHistoryLocked(generation uint64, submissionID string) {
	if generation == 0 || submissionID == "" {
		return
	}
	if m.deliverySubmissionHistory == nil {
		m.deliverySubmissionHistory = make(map[uint64]string)
	}
	if _, exists := m.deliverySubmissionHistory[generation]; !exists {
		m.deliverySubmissionOrder = append(m.deliverySubmissionOrder, generation)
	}
	m.deliverySubmissionHistory[generation] = submissionID
	for len(m.deliverySubmissionOrder) > 64 {
		oldest := m.deliverySubmissionOrder[0]
		m.deliverySubmissionOrder = m.deliverySubmissionOrder[1:]
		delete(m.deliverySubmissionHistory, oldest)
	}
}

func (m *Manager) submissionForGeneration(generation uint64) string {
	m.deliveryPromptMu.Lock()
	defer m.deliveryPromptMu.Unlock()
	return m.deliverySubmissionHistory[generation]
}

func (m *Manager) deliverySubmissionIDForEvent(update adapter.AgentEvent) string {
	if update.Type == streams.EventTypeMCPStartupWarning || streams.IsSessionNoticeEvent(update.Type) {
		return ""
	}
	active := m.activeDeliverySubmissionID()
	m.deliveryPromptMu.Lock()
	defer m.deliveryPromptMu.Unlock()
	mapped := m.deliveryPromptByGeneration[update.PromptGeneration]
	if mapped == "" && update.PromptGeneration != 0 {
		mapped = m.deliverySubmissionHistory[update.PromptGeneration]
	}
	if isTerminalDeliveryEvent(update) {
		m.publicationEpoch++
		switch update.Data[streams.AgentEventDataSyntheticReason] {
		case streams.SyntheticReasonScheduleWakeup, streams.SyntheticReasonAsyncTurnIdle,
			streams.SyntheticReasonCancelledPromptEnd:
			return ""
		}
		delete(m.deliveryPromptByGeneration, update.PromptGeneration)
	}
	if update.DeliverySubmissionID != "" {
		return update.DeliverySubmissionID
	}
	if mapped != "" {
		return mapped
	}
	if active != "" {
		return active
	}
	return ""
}

// DeliverySubmissionIdentity returns the durable owner identity used by
// prompt submissions. The instance ID changes with a replacement agentctl;
// the Kandev session remains the stable conversation identity.
func (m *Manager) DeliverySubmissionIdentity() (sessionID, incarnationID string, generation uint64) {
	if m == nil || m.cfg == nil {
		return "", "", 0
	}
	m.deliveryJournalMu.RLock()
	defer m.deliveryJournalMu.RUnlock()
	return m.cfg.SessionID, m.deliveryIncarnationIDLocked(), m.deliveryHarnessGenerationLocked()
}

// RetireDeliverySubmission seals explicitly recovered work. A native resume
// acknowledgement requires an idle dispatcher and the current owner identity.
func (m *Manager) RetireDeliverySubmission(ctx context.Context, id string, recoveryGeneration uint64) error {
	deliveryJournal, err := m.DeliveryJournal()
	if err != nil {
		return err
	}
	if !m.deliverySubmissionMu.TryLock() {
		return journal.ErrSubmissionState
	}
	defer m.deliverySubmissionMu.Unlock()
	submission, err := deliveryJournal.GetSubmission(ctx, id)
	if err != nil {
		return err
	}
	sessionID, incarnationID, generation := m.DeliverySubmissionIdentity()
	if submission.SessionID != sessionID || submission.IncarnationID != incarnationID ||
		generation != recoveryGeneration || submission.HarnessGeneration > generation {
		return journal.ErrOwnerMismatch
	}
	_, err = deliveryJournal.RetireStaleSubmission(ctx, id, recoveryGeneration)
	return err
}

// RetireMissingUnknownDeliverySubmission writes a non-replayable journal record
// for a SQL-confirmed interrupted prompt while the process dispatcher is idle.
func (m *Manager) RetireMissingUnknownDeliverySubmission(ctx context.Context, submission journal.Submission) error {
	deliveryJournal, err := m.DeliveryJournal()
	if err != nil {
		return err
	}
	if !m.deliverySubmissionMu.TryLock() {
		return journal.ErrSubmissionState
	}
	defer m.deliverySubmissionMu.Unlock()
	if !validMissingUnknownSubmissionShape(submission) || !m.missingUnknownSubmissionOwned(submission) {
		return journal.ErrOwnerMismatch
	}
	existing, err := deliveryJournal.GetSubmission(ctx, submission.ID)
	if errors.Is(err, journal.ErrSubmissionNotFound) {
		return m.createMissingUnknownSubmission(ctx, deliveryJournal, submission)
	}
	if err != nil {
		return err
	}
	return m.retireExistingMissingUnknown(ctx, deliveryJournal, existing, submission)
}

func validMissingUnknownSubmissionShape(submission journal.Submission) bool {
	return submission.ID != "" && submission.Hash != "" && len(submission.Payload) == 0 &&
		submission.State == journal.SubmissionInterruptedUnknown && !submission.Retired &&
		submission.HarnessGeneration > 0 && submission.StreamID != ""
}

func (m *Manager) missingUnknownSubmissionOwned(submission journal.Submission) bool {
	sessionID, incarnationID, generation := m.DeliverySubmissionIdentity()
	return submission.SessionID == sessionID && submission.IncarnationID == incarnationID &&
		submission.HarnessGeneration <= generation && submission.StreamID == m.DeliveryStreamID()
}

func (m *Manager) createMissingUnknownSubmission(ctx context.Context, deliveryJournal *journal.Journal, submission journal.Submission) error {
	submission.Retired = true
	created, err := deliveryJournal.PutSubmission(ctx, submission)
	if err != nil {
		return err
	}
	if !created.Retired || created.State != journal.SubmissionInterruptedUnknown || !sameMissingUnknownSubmissionIdentity(created, submission) {
		return journal.ErrSubmissionState
	}
	return nil
}

func (m *Manager) retireExistingMissingUnknown(ctx context.Context, deliveryJournal *journal.Journal, existing, requested journal.Submission) error {
	if !sameMissingUnknownSubmissionIdentity(existing, requested) {
		return journal.ErrOwnerMismatch
	}
	if existing.State != journal.SubmissionInterruptedUnknown {
		if existing.State == journal.SubmissionPrepared || existing.State == journal.SubmissionDispatching || existing.State == journal.SubmissionAccepted {
			return journal.ErrSubmissionState
		}
		return journal.ErrOwnerMismatch
	}
	if existing.Retired {
		return nil
	}
	_, err := deliveryJournal.RetireSubmission(ctx, requested.ID, m.DeliveryHarnessGeneration())
	return err
}

func sameMissingUnknownSubmissionIdentity(existing, requested journal.Submission) bool {
	return existing.ID == requested.ID && existing.SessionID == requested.SessionID &&
		existing.IncarnationID == requested.IncarnationID &&
		existing.HarnessGeneration == requested.HarnessGeneration &&
		existing.StreamID == requested.StreamID && existing.Hash == requested.Hash
}

// CancelDeliverySubmission settles one prompt after an explicit user cancel.
// Unlike retirement, cancellation is valid in the current harness generation
// and preserves the record as an auditable terminal outcome.
func (m *Manager) CancelDeliverySubmission(ctx context.Context, id string) error {
	if err := m.deliveryTerminal.acquire(ctx); err != nil {
		return err
	}
	defer m.deliveryTerminal.release()
	deliveryJournal, err := m.DeliveryJournal()
	if err != nil {
		return err
	}
	submission, err := deliveryJournal.GetSubmission(ctx, id)
	if err != nil {
		return err
	}
	m.deliveryActiveMu.Lock()
	m.deliveryUserCancelledID = id
	delete(m.deliveryPressureCauses, id)
	m.deliveryActiveMu.Unlock()
	payload, err := json.Marshal(adapter.AgentEvent{
		Type:                 adapter.EventTypeComplete,
		SessionID:            submission.SessionID,
		DeliverySubmissionID: id,
		Data:                 map[string]any{"stop_reason": stopReasonCancelled},
	})
	if err != nil {
		return err
	}
	err = deliveryJournal.CancelSubmission(ctx, id, journal.Event{
		SessionID: submission.SessionID, IncarnationID: submission.IncarnationID,
		HarnessGeneration: submission.HarnessGeneration, StreamID: submission.StreamID,
		SubmissionID: id, Type: adapter.EventTypeComplete, Terminal: true, Payload: payload,
		CreatedAt: time.Now().UTC(),
	})
	if err == nil {
		m.signalDeliveryWakeup()
	}
	return err
}

// getBaseBranches returns a snapshot of cfg.BaseBranches under the
// dedicated baseBranchesMu so callers (rescan, lazy-subpath, the
// UpdateBaseBranches re-stamp loop) read a consistent map even when a
// concurrent UpdateBaseBranches writer is publishing a replacement.
func (m *Manager) getBaseBranches() map[string]string {
	m.baseBranchesMu.RLock()
	defer m.baseBranchesMu.RUnlock()
	if m.cfg == nil || m.cfg.BaseBranches == nil {
		return nil
	}
	out := make(map[string]string, len(m.cfg.BaseBranches))
	for k, v := range m.cfg.BaseBranches {
		out[k] = v
	}
	return out
}

// setBaseBranches replaces cfg.BaseBranches under baseBranchesMu so the
// write is serialized with every getBaseBranches reader. UpdateBaseBranches
// uses this to publish the new map after sanitizing it at the HTTP edge.
func (m *Manager) setBaseBranches(branches map[string]string) {
	m.baseBranchesMu.Lock()
	defer m.baseBranchesMu.Unlock()
	if m.cfg == nil {
		return
	}
	m.cfg.BaseBranches = branches
}

// SetWorkspaceSourceRoots atomically refreshes the canonical durable-source
// allowlist used by workspace file operations. Roots are set on every active
// tracker because rebind/rescan can swap the root tracker live.
func (m *Manager) SetWorkspaceSourceRoots(roots []string) {
	canonical := canonicalWorkspaceSourceRoots(roots)
	m.rescanMu.Lock()
	defer m.rescanMu.Unlock()
	m.repoTrackersMu.RLock()
	trackers := append([]*WorkspaceTracker{m.workspaceTracker}, m.repoTrackers...)
	m.repoTrackersMu.RUnlock()
	m.repoTrackersMu.Lock()
	m.workspaceSourceRoots = canonical
	m.cfg.WorkspaceSourceRoots = append([]string(nil), canonical...)
	m.repoTrackersMu.Unlock()
	for _, tracker := range trackers {
		if tracker != nil {
			tracker.SetAllowedSourceRoots(canonical)
		}
	}
}

// SetWorkspaceExcludedRoots replaces the detached checkouts that repository
// discovery must not re-adopt.
func (m *Manager) SetWorkspaceExcludedRoots(roots []string) {
	canonical := canonicalWorkspaceSourceRoots(roots)
	m.repoTrackersMu.Lock()
	defer m.repoTrackersMu.Unlock()
	m.workspaceExcludedRoots = canonical
	m.cfg.WorkspaceExcludedRoots = append([]string(nil), canonical...)
}

// SetWorkspaceFileExclusions installs exact trusted recovery-artifact paths
// on every current tracker. The update is serialized with tracker rescans so
// newly created trackers inherit the same filter.
func (m *Manager) SetWorkspaceFileExclusions(paths []string) {
	canonical := canonicalWorkspaceFileExclusions(paths)
	m.rescanMu.Lock()
	defer m.rescanMu.Unlock()
	m.repoTrackersMu.Lock()
	if sameStringSlice(m.workspaceFileExclusions, canonical) {
		m.repoTrackersMu.Unlock()
		return
	}
	m.workspaceFileExclusions = canonical
	m.workspaceFileExclusionRevision++
	trackers := append([]*WorkspaceTracker{m.workspaceTracker}, m.repoTrackers...)
	m.repoTrackersMu.Unlock()
	m.workspaceTrackersMu.Lock()
	for _, tracker := range m.workspaceTrackersBySubpath {
		trackers = append(trackers, tracker)
	}
	m.workspaceTrackersMu.Unlock()
	for _, tracker := range trackers {
		if tracker != nil {
			tracker.SetRecoveryArtifactExclusions(canonical)
		}
	}
}

func canonicalWorkspaceFileExclusions(paths []string) []string {
	set := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			continue
		}
		clean := filepath.Clean(path)
		if clean != string(filepath.Separator) {
			set[clean] = struct{}{}
		}
	}
	canonical := make([]string, 0, len(set))
	for path := range set {
		canonical = append(canonical, path)
	}
	sort.Strings(canonical)
	return canonical
}

func (m *Manager) currentWorkspaceFileExclusions() []string {
	m.repoTrackersMu.RLock()
	defer m.repoTrackersMu.RUnlock()
	return append([]string(nil), m.workspaceFileExclusions...)
}

func (m *Manager) currentWorkspaceFileExclusionRevision() uint64 {
	m.repoTrackersMu.RLock()
	defer m.repoTrackersMu.RUnlock()
	return m.workspaceFileExclusionRevision
}

// SetUserInputRequestHandler configures protocol-native question routing before
// the agent process starts. Adapters without question support ignore it.
func (m *Manager) SetUserInputRequestHandler(handler adapter.UserInputRequestHandler) {
	m.userInputRequestHandler = handler
}

func (m *Manager) currentWorkspaceSourceRoots() []string {
	m.repoTrackersMu.RLock()
	defer m.repoTrackersMu.RUnlock()
	return append([]string{}, m.workspaceSourceRoots...)
}

// WorkspaceSourceRoots returns the live, current source-root allowlist
// (AC-EXECUTORS-SURVIVAL-002.14's "workspace source roots" reconstruction
// row: read back from the adopted instance, never pushed). A rescan or
// rebind changes this in place, so callers always see the value this
// instance is enforcing right now, not a snapshot from creation.
func (m *Manager) WorkspaceSourceRoots() []string {
	return m.currentWorkspaceSourceRoots()
}

// lookupBaseBranch reads the task's recorded base branch for a given
// repository name from the per-instance map. The empty key "" addresses the
// single-repo / root tracker. Falls back to the empty-key entry when the
// per-repo entry is missing — preserves single-repo behavior for tasks
// that record only one base branch under the legacy unkeyed slot.
//
// Each value is re-sanitised through SanitizeGitRef before it leaves the
// function. The map was sanitised at the HTTP boundary and again on
// SetBaseBranch, but static analysis (CodeQL `go/command-injection`)
// loses the sanitised state across map writes and field stores —
// transforming the value at every read point keeps the source→sink path
// covered no matter which entry point the analyser walks.
func lookupBaseBranch(branches map[string]string, repoName string) string {
	if len(branches) == 0 {
		return ""
	}
	if v, ok := branches[repoName]; ok && v != "" {
		return SanitizeGitRef(v)
	}
	if repoName != "" {
		if v, ok := branches[""]; ok && v != "" {
			return SanitizeGitRef(v)
		}
	}
	return ""
}

// repositorySubdir is one git-repo child of a multi-repo task root.
type repositorySubdir struct {
	name string // directory basename (used as RepositoryName on emitted events)
	path string // absolute path to the repo subdir
}

// scanRepositorySubdirs returns the immediate child directories of workDir
// that are themselves git repositories or worktrees. Returns an empty slice
// when workDir doesn't exist, isn't readable, or contains zero git children.
// Used to detect multi-repo task roots at Manager construction.
func scanRepositorySubdirs(workDir string, allowedSourceRoots []string, excludedRoots ...[]string) []repositorySubdir {
	if workDir == "" {
		return nil
	}
	entries, err := os.ReadDir(workDir)
	if err != nil {
		return nil
	}
	var excluded []string
	if len(excludedRoots) > 0 {
		excluded = excludedRoots[0]
	}
	var out []repositorySubdir
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		candidate := filepath.Join(workDir, entry.Name())
		linkInfo, err := os.Lstat(candidate)
		if err != nil {
			continue
		}
		repositoryPath, contained, ok := repositorySubdirPath(candidate, linkInfo, allowedSourceRoots)
		if !ok {
			continue
		}
		if len(excluded) > 0 && pathWithinSourceRoots(contained, excluded) {
			continue
		}
		out = append(out, repositorySubdir{name: entry.Name(), path: repositoryPath})
	}
	return out
}

// repositorySubdirPath validates one directory entry as a repository scope.
// Directory links are how a Local task exposes durable folder and repository
// attachments. DirEntry.IsDir is false for a Unix symlink; Stat follows only a
// link already proven under a registered source root.
// codeql[go/path-injection] Candidate is a child of workDir; links pass containment at the caller.
func repositorySubdirPath(candidate string, linkInfo os.FileInfo, allowedSourceRoots []string) (string, string, bool) {
	repositoryPath := candidate
	if linkInfo.Mode()&os.ModeSymlink != 0 {
		resolved, err := filepath.EvalSymlinks(candidate)
		if err != nil || !pathWithinSourceRoots(resolved, allowedSourceRoots) {
			return "", "", false
		}
		repositoryPath = resolved
	}
	info, err := os.Stat(repositoryPath)
	if err != nil || !info.IsDir() {
		return "", "", false
	}
	if resolveGitIndexPath(repositoryPath) == "" {
		return "", "", false
	}
	contained := repositoryPath
	if resolved, err := filepath.EvalSymlinks(repositoryPath); err == nil {
		contained = resolved
	}
	return repositoryPath, contained, true
}

func canonicalWorkspaceSourceRoots(roots []string) []string {
	canonical := make([]string, 0, len(roots))
	seen := make(map[string]struct{}, len(roots))
	for _, root := range roots {
		resolved, err := filepath.EvalSymlinks(filepath.Clean(root))
		if err != nil {
			continue
		}
		info, err := os.Stat(resolved)
		if err != nil || !info.IsDir() {
			continue
		}
		if _, ok := seen[resolved]; ok {
			continue
		}
		seen[resolved] = struct{}{}
		canonical = append(canonical, resolved)
	}
	return canonical
}

func pathWithinSourceRoots(path string, roots []string) bool {
	for _, root := range roots {
		rel, err := filepath.Rel(root, path)
		if err == nil && !pathEscapesRoot(rel) {
			return true
		}
	}
	return false
}

// Status returns the current process status
func (m *Manager) Status() Status {
	return m.status.Load().(Status)
}

// ExitCode returns the exit code (-1 if not exited)
func (m *Manager) ExitCode() int {
	return int(m.exitCode.Load())
}

// ExitError returns the exit error if any
func (m *Manager) ExitError() error {
	if v := m.exitErr.Load(); v != nil {
		if w, ok := v.(errorWrapper); ok {
			return w.err
		}
	}
	return nil
}

// GetWorkspaceTracker returns the workspace tracker for git status and file monitoring
func (m *Manager) GetWorkspaceTracker() *WorkspaceTracker {
	m.repoTrackersMu.RLock()
	defer m.repoTrackersMu.RUnlock()
	return m.workspaceTracker
}

// snapshotTrackers returns the current root + per-repo trackers under
// repoTrackersMu so callers can iterate without holding the lock. Concurrent
// rescan writes can't observably mutate either while a snapshot is in flight.
func (m *Manager) snapshotTrackers() (*WorkspaceTracker, []*WorkspaceTracker) {
	m.repoTrackersMu.RLock()
	defer m.repoTrackersMu.RUnlock()
	repos := make([]*WorkspaceTracker, len(m.repoTrackers))
	copy(repos, m.repoTrackers)
	return m.workspaceTracker, repos
}

// GitPollStats aggregates completed git-status poll tick counts and their
// mean duration across this instance's root and per-repo workspace trackers.
// Backs the diagnostic agentctl_git_poll_ms metric (api.handleSystemMetrics).
// count == 0 means no tracker has completed a tick yet.
func (m *Manager) GitPollStats() (count int64, meanMillis float64) {
	root, trackers := m.snapshotTrackers()
	var totalCount, totalNanos int64
	accumulate := func(wt *WorkspaceTracker) {
		if wt == nil {
			return
		}
		c, n := wt.GitPollTickStats()
		totalCount += c
		totalNanos += n
	}
	accumulate(root)
	for _, t := range trackers {
		accumulate(t)
	}
	if totalCount == 0 {
		return 0, 0
	}
	return totalCount, float64(totalNanos) / float64(totalCount) / float64(time.Millisecond)
}

// MonitorPollStats aggregates completed workspace monitor scans and their
// mean duration across this instance's root and per-repo workspace trackers.
// The initial scan is included. count == 0 means no scan has completed yet.
func (m *Manager) MonitorPollStats() (count int64, meanMillis float64) {
	root, trackers := m.snapshotTrackers()
	var totalCount, totalNanos int64
	accumulate := func(wt *WorkspaceTracker) {
		if wt == nil {
			return
		}
		c, n := wt.MonitorTickStats()
		totalCount += c
		totalNanos += n
	}
	accumulate(root)
	for _, t := range trackers {
		accumulate(t)
	}
	if totalCount == 0 {
		return 0, 0
	}
	return totalCount, float64(totalNanos) / float64(totalCount) / float64(time.Millisecond)
}

// StartAllWorkspaceTrackers starts root + per-repo trackers (idempotent) so file-change events fire in passthrough mode.
func (m *Manager) StartAllWorkspaceTrackers(ctx context.Context) {
	root, trackers := m.snapshotTrackers()
	if root != nil {
		root.Start(ctx)
	}
	for _, t := range trackers {
		t.Start(ctx)
	}
}

// stopWorkspaceTrackers stops root, per-repo, and lazy trackers idempotently.
func (m *Manager) stopWorkspaceTrackers() {
	root, trackers := m.snapshotTrackers()
	m.workspaceTrackersMu.Lock()
	for _, tracker := range m.workspaceTrackersBySubpath {
		trackers = append(trackers, tracker)
	}
	m.workspaceTrackersMu.Unlock()
	if root != nil {
		root.Stop()
	}
	for _, t := range trackers {
		t.Stop()
	}
}

// SubscribeWorkspaceStream creates a single workspace stream subscriber and
// fans it out across the root tracker plus every per-repo tracker, so the
// caller receives events from all repositories on one channel. Use
// UnsubscribeWorkspaceStream to detach and close.
//
// For single-repo workspaces this is equivalent to
// GetWorkspaceTracker().SubscribeWorkspaceStream() — the per-repo list is
// empty and only the root tracker fires events.
//
// Registration and attachment happen under streamSubscribersMu so a graph
// handoff cannot snapshot the old tracker set, then attach this channel after
// that set was retired.
func (m *Manager) SubscribeWorkspaceStream() types.WorkspaceStreamSubscriber {
	sub := make(types.WorkspaceStreamSubscriber, 100)
	m.streamSubscribersMu.Lock()
	defer m.streamSubscribersMu.Unlock()
	if m.streamSubscribers == nil {
		m.streamSubscribers = make(map[types.WorkspaceStreamSubscriber]struct{})
	}
	m.streamSubscribers[sub] = struct{}{}
	root, trackers := m.snapshotTrackers()
	root.AttachWorkspaceStreamSubscriber(sub)
	for _, t := range trackers {
		t.AttachWorkspaceStreamSubscriber(sub)
	}
	return sub
}

// UnsubscribeWorkspaceStream detaches the subscriber from every tracker and
// closes the channel exactly once. Deregistration, detachment and closure share
// streamSubscribersMu with graph handoff so a retired tracker cannot keep a
// channel that is about to close.
func (m *Manager) UnsubscribeWorkspaceStream(sub types.WorkspaceStreamSubscriber) {
	m.streamSubscribersMu.Lock()
	defer m.streamSubscribersMu.Unlock()
	delete(m.streamSubscribers, sub)
	root, trackers := m.snapshotTrackers()
	root.DetachWorkspaceStreamSubscriber(sub)
	for _, t := range trackers {
		t.DetachWorkspaceStreamSubscriber(sub)
	}
	close(sub)
}

// GetWorkspaceTrackerFor returns a workspace tracker scoped to a sub-directory
// of the workspace. Used by multi-repo task roots where each repository lives
// at {WorkDir}/{subpath}. Empty subpath returns the root tracker.
//
// Per-subpath trackers are created lazily on first request and cached. They
// are NOT started (no polling goroutines) — the multi-repo path uses them
// only for synchronous git-status queries via GetCurrentGitStatus, which
// falls through to getGitStatus when no cache is present. This keeps the
// per-repo cost cheap while preserving the long-running polling behavior of
// the root tracker for the agent's primary workspace.
func (m *Manager) GetWorkspaceTrackerFor(subpath string) (*WorkspaceTracker, error) {
	cleaned, full, err := m.resolveSubpath(subpath)
	if err != nil {
		return nil, err
	}
	if cleaned == "" {
		return m.GetWorkspaceTracker(), nil
	}
	if tracker := m.findRepositoryTracker(cleaned); tracker != nil {
		return tracker, nil
	}

	m.workspaceTrackersMu.Lock()
	if tracker, ok := m.workspaceTrackersBySubpath[cleaned]; ok {
		if tracker.live() {
			m.workspaceTrackersMu.Unlock()
			return tracker, nil
		}
		// Stop is terminal; a cached tracker from a previous lifecycle cannot
		// serve a later read. Drop it and build a live replacement below.
		delete(m.workspaceTrackersBySubpath, cleaned)
	}
	m.workspaceTrackersMu.Unlock()

	// Lazy creation is instance-owned work. Permanent teardown admission must
	// reject it before a replacement tracker or its first observation starts
	// outside the teardown cancellation and drain. A cached live tracker above
	// remains reusable without admission.
	release, err := m.admitStart()
	if err != nil {
		return nil, err
	}
	defer release()

	m.workspaceTrackersMu.Lock()
	defer m.workspaceTrackersMu.Unlock()
	if m.workspaceTrackersBySubpath == nil {
		m.workspaceTrackersBySubpath = make(map[string]*WorkspaceTracker)
	}
	if t, ok := m.workspaceTrackersBySubpath[cleaned]; ok && t.live() {
		return t, nil
	}
	t := NewWorkspaceTrackerForRepo(full, cleaned, m.logger)
	m.configureTracker(t, cleaned, m.currentWorkspaceSourceRoots())
	m.prepareTrackerComparisonTarget(t, false)
	m.workspaceTrackersBySubpath[cleaned] = t
	return t, nil
}

// UpdateBaseBranches replaces the per-repo base-branch map and re-stamps every
// active tracker with the new value for its repositoryName, then triggers a
// non-blocking RefreshGitStatus on each so the UI sees the new
// BaseCommit/Ahead/Behind without waiting for the next poll tick. Idempotent
// for unchanged values (RefreshGitStatus is cheap — it's the same call the
// frontend already makes after stage/unstage).
//
// Newly-spawned trackers (rescan path, lazy subpath lookup) read the updated
// map via lookupBaseBranch — no second push needed for them.
func (m *Manager) UpdateBaseBranches(ctx context.Context, branches map[string]string) {
	m.setBaseBranches(branches)

	m.repoTrackersMu.RLock()
	root := m.workspaceTracker
	trackers := make([]*WorkspaceTracker, len(m.repoTrackers))
	copy(trackers, m.repoTrackers)
	m.repoTrackersMu.RUnlock()

	m.workspaceTrackersMu.Lock()
	bySubpath := make(map[string]*WorkspaceTracker, len(m.workspaceTrackersBySubpath))
	for k, v := range m.workspaceTrackersBySubpath {
		bySubpath[k] = v
	}
	m.workspaceTrackersMu.Unlock()

	// Stamp the new baseBranch on each tracker synchronously so the field is
	// visible to the next poll, but kick the RefreshGitStatus probes
	// (which can each spawn 3–5 git subprocesses) onto a background
	// goroutine. The HTTP handler that called us doesn't need to block on
	// per-tracker git work; the picker UI re-fetches via the existing WS
	// stream once Refresh emits a new GitStatusUpdate. Detach from the
	// caller's ctx so an HTTP request cancel after the field stores
	// can't strand half the trackers without their refresh.
	if root != nil {
		root.SetBaseBranchIfNotSubmodule(lookupBaseBranch(branches, root.RepositoryName()))
	}
	for _, t := range trackers {
		t.SetBaseBranchIfNotSubmodule(lookupBaseBranch(branches, t.RepositoryName()))
	}
	for subpath, t := range bySubpath {
		t.SetBaseBranchIfNotSubmodule(lookupBaseBranch(branches, subpath))
	}
	go m.refreshTrackersDetached(root, trackers, bySubpath)
}

// refreshTrackersDetached runs RefreshGitStatus on every supplied tracker
// using a background context. Spawned as a goroutine by UpdateBaseBranches
// so the per-tracker git subprocesses don't block the HTTP handler that
// drove the picker-save.
func (m *Manager) refreshTrackersDetached(root *WorkspaceTracker, trackers []*WorkspaceTracker, bySubpath map[string]*WorkspaceTracker) {
	ctx := context.Background()
	// A plain task-root tracker owns Files events but is not a Git scope.
	// Refreshing it would publish an unavailable snapshot under the empty
	// repository name and manufacture a refresh failure the Changes panel
	// cannot clear.
	if gitEligibleTracker(root) {
		root.RefreshGitStatus(ctx)
	}
	for _, t := range trackers {
		if gitEligibleTracker(t) {
			t.RefreshGitStatus(ctx)
		}
	}
	for _, t := range bySubpath {
		if gitEligibleTracker(t) {
			t.RefreshGitStatus(ctx)
		}
	}
}

// gitEligibleTracker reports whether a tracker owns a real Git repository.
// Only those trackers may publish Git status; the empty repository scope is
// valid exactly when the root tracker passes this check.
func gitEligibleTracker(tracker *WorkspaceTracker) bool {
	return tracker != nil && tracker.gitIndexPath != ""
}

// StartProcess runs a script/process with isolated stdout/stderr.
func (m *Manager) StartProcess(ctx context.Context, req StartProcessRequest) (*ProcessInfo, error) {
	release, err := m.admitStart()
	if err != nil {
		return nil, err
	}
	defer release()
	if m.processRunner == nil {
		return nil, fmt.Errorf("process runner not available")
	}
	effectiveReq, err := m.buildProcessRequest(req)
	if err != nil {
		return nil, fmt.Errorf("prepare process environment: %w", err)
	}
	return m.processRunner.Start(ctx, effectiveReq)
}

// StartPipedProcess starts a directly executed process whose stdio is bridged
// by agentctl while preserving the manager's admission and teardown guarantees.
func (m *Manager) StartPipedProcess(req PipedStartRequest) (*PipedProcess, error) {
	release, err := m.admitStart()
	if err != nil {
		return nil, err
	}
	defer release()
	if m.processRunner == nil {
		return nil, fmt.Errorf("process runner not available")
	}
	effectiveReq, err := m.buildPipedProcessRequest(req)
	if err != nil {
		return nil, fmt.Errorf("prepare process environment: %w", err)
	}
	return m.processRunner.StartPiped(effectiveReq)
}

// StopProcess stops a running process by ID.
func (m *Manager) StopProcess(ctx context.Context, req StopProcessRequest) error {
	if m.processRunner == nil {
		return fmt.Errorf("process runner not available")
	}
	return m.processRunner.Stop(ctx, req)
}

// GetProcess returns an active or retained terminal process by ID.
func (m *Manager) GetProcess(id string, includeOutput bool) (*ProcessInfo, bool) {
	if m.processRunner == nil {
		return nil, false
	}
	return m.processRunner.Observe(id, includeOutput)
}

// ListProcesses returns active processes for a session (or all if sessionID empty).
func (m *Manager) ListProcesses(sessionID string) []ProcessInfo {
	if m.processRunner == nil {
		return nil
	}
	return m.processRunner.List(sessionID)
}

// ListProcessObservations returns active and retained terminal processes for
// session-scoped observation.
func (m *Manager) ListProcessObservations(sessionID string) []ProcessInfo {
	if m.processRunner == nil {
		return nil
	}
	return m.processRunner.ListObservations(sessionID)
}

// RepoSubpaths returns the subpath name (relative to cfg.WorkDir) for every
// per-repo tracker discovered at construction time. Empty for single-repo
// workspaces. Used by callers that want to fan an op out across repos.
func (m *Manager) RepoSubpaths() []string {
	_, trackers := m.snapshotTrackers()
	out := make([]string, 0, len(trackers))
	for _, t := range trackers {
		if t.repositoryName != "" {
			out = append(out, t.repositoryName)
		}
	}
	sort.Strings(out)
	return out
}

// RepositoryScopes returns the stable scope order used by unpinned Git API
// fan-out. The empty scope is included only when the workspace root tracker
// owns a real Git repository; a bare multi-repository task root therefore
// retains its legacy named-only response.
func (m *Manager) RepositoryScopes() []string {
	root, trackers := m.snapshotTrackers()
	scopes := make([]string, 0, len(trackers)+1)
	if root != nil && root.gitIndexPath != "" {
		scopes = append(scopes, "")
	}
	for _, tracker := range trackers {
		if tracker != nil && tracker.repositoryName != "" {
			scopes = append(scopes, tracker.repositoryName)
		}
	}
	if root != nil && root.gitIndexPath != "" {
		sort.Strings(scopes[1:])
	} else {
		sort.Strings(scopes)
	}
	return scopes
}

func (m *Manager) findRepositoryTracker(repositoryName string) *WorkspaceTracker {
	_, trackers := m.snapshotTrackers()
	for _, tracker := range trackers {
		if tracker != nil && tracker.repositoryName == repositoryName {
			return tracker
		}
	}
	return nil
}

// newTrackerForRepo builds a per-repo tracker that inherits the workspace's
// current poll mode. Used for every tracker created after launch — rescan and
// lazy subpath creation — because the gateway only pushes on a session mode
// transition: a repository added to a workspace that is already focused would
// otherwise sit at its construction default and be demoted by the grace timer
// 60s later, while the user is looking at it.
func (m *Manager) newTrackerForRepo(path, repositoryName string) *WorkspaceTracker {
	tracker := NewWorkspaceTrackerForRepo(path, repositoryName, m.logger)
	tracker.SetGitEnvironment(m.trackerGitEnvironment())
	return tracker
}

// applyWorkspacePollModeLocked gives newly built trackers the last mode the
// gateway pushed, if it ever pushed one. SetPollMode also disarms a tracker's
// grace demotion, which is correct: the gateway has spoken for this workspace,
// so the fallback must not override it. With no prior push the trackers keep
// their construction default and the grace timer stays in charge.
//
// Callers must hold repoTrackersMu for writing, and must call this in the same
// critical section that publishes the trackers. Reading the mode and
// registering the tracker have to be one step: otherwise a SetWorkspacePollMode
// running in between stores a new mode and fans it out to a tracker set that
// does not include this one yet, so the tracker adopts the stale mode — and
// because SetPollMode marks it as pushed and disarms the grace timer, nothing
// ever corrects it. It would poll at the wrong cadence for the life of the
// process, which is the exact failure the grace timer exists to prevent.
func (m *Manager) applyWorkspacePollModeLocked(trackers ...*WorkspaceTracker) {
	if !m.workspacePollModeSet {
		return
	}
	for _, t := range trackers {
		if t != nil {
			t.SetPollMode(m.workspacePollMode)
		}
	}
}

// SetWorkspacePollMode propagates a poll-mode change to the root tracker and
// every per-repo tracker, then forces a RefreshGitStatus on each non-paused
// tracker so a fresh snapshot reaches every subscriber. Without the refresh,
// monitorTick only pushes on detected change — multi-repo workspaces would
// leave the per-repo state map sparse (one repo present, the other missing)
// after a focus event, since the agent's initial pushes happen at boot and
// no replay path exists for clients that subscribe later.
func (m *Manager) SetWorkspacePollMode(ctx context.Context, mode PollMode) {
	// Reject before storing, not just before applying. Every tracker already
	// ignores an invalid mode, so an invalid push is harmless to the trackers
	// that exist — but recording it would overwrite the last valid one, and
	// trackers created afterwards inherit what is stored. A single malformed
	// push would leave every later tracker on its construction default, and
	// applyWorkspacePollModeLocked could not tell that apart from a workspace
	// the gateway has genuinely never spoken for.
	if !mode.IsValid() {
		m.logger.Warn("ignoring invalid workspace poll mode", zap.String("mode", string(mode)))
		return
	}

	// Storing the mode and fanning it out happen under one write lock, the same
	// one the rescan paths hold while they publish new trackers. That ordering
	// is what makes the two safe against each other: a tracker is either already
	// registered and gets this push, or it is registered afterwards and reads
	// this mode when it does. Anything in between would leave it on a stale mode
	// with its grace timer disarmed — see applyWorkspacePollModeLocked.
	//
	// SetPollMode is a mutex update plus a non-blocking wake-up, so holding the
	// lock across the fan-out costs nothing. RefreshGitStatus is the slow part
	// and stays outside, in the goroutine below.
	m.repoTrackersMu.Lock()
	m.workspacePollMode = mode
	m.workspacePollModeSet = true
	root := m.workspaceTracker
	trackers := make([]*WorkspaceTracker, len(m.repoTrackers))
	copy(trackers, m.repoTrackers)
	if root != nil {
		root.SetPollMode(mode)
	}
	for _, t := range trackers {
		t.SetPollMode(mode)
	}
	m.repoTrackersMu.Unlock()
	if mode == PollModePaused {
		return
	}
	// Refresh in background — RefreshGitStatus blocks on git commands which
	// can take seconds on large repos; the HTTP caller shouldn't wait.
	go func() {
		if gitEligibleTracker(root) {
			root.RefreshGitStatus(ctx)
		}
		for _, t := range trackers {
			if gitEligibleTracker(t) {
				t.RefreshGitStatus(ctx)
			}
		}
	}()
}

// RefreshWorkspace performs one file and Git scan across the root and all
// repository trackers. Lifecycle uses this at turn completion; the manual
// refresh surface uses it as an explicit access retry.
func (m *Manager) RefreshWorkspace(ctx context.Context, trigger string) {
	trigger = NormalizeWorkspaceTrigger(trigger)
	root, trackers := m.snapshotTrackers()
	if root != nil {
		root.RefreshWorkspace(ctx, trigger)
	}
	for _, tracker := range trackers {
		tracker.RefreshWorkspace(ctx, trigger)
	}
}

// GitOperator returns the git operator for git operations against the
// workspace root. Lazy-initialized.
func (m *Manager) GitOperator() *GitOperator {
	m.gitOperatorMu.Lock()
	defer m.gitOperatorMu.Unlock()

	if m.gitOperator == nil {
		m.gitOperator = NewGitOperator(m.cfg.WorkDir, m.logger, m.GetWorkspaceTracker())
		m.gitOperator.setEnvironmentProvider(m.gitEnvironment)
		m.gitOperator.setWorkspaceStreamHandoffLock(&m.streamSubscribersMu)
		if binding, ok := m.cfg.RemoteContributions[""]; ok {
			m.gitOperator.setRemoteContribution(&binding)
		}
		if destination, ok := m.cfg.ContributionDestinations[""]; ok {
			m.gitOperator.setContributionDestination(&destination)
		}
	}
	return m.gitOperator
}

// rebindGitOperatorTrackers points cached operators at the replacement graph so
// later stage, commit, reset, and refresh work reaches the live workspace
// stream. Operators keep their operation locks and other cached state.
func (m *Manager) rebindGitOperatorTrackers(root *WorkspaceTracker, trackers []*WorkspaceTracker) {
	m.gitOperatorMu.Lock()
	defer m.gitOperatorMu.Unlock()
	if m.gitOperator != nil {
		m.gitOperator.setWorkspaceTracker(root)
	}
	if len(m.gitOperatorsBySubpath) == 0 {
		return
	}
	byRepository := make(map[string]*WorkspaceTracker, len(trackers))
	for _, tracker := range trackers {
		if tracker != nil && tracker.RepositoryName() != "" {
			byRepository[tracker.RepositoryName()] = tracker
		}
	}
	for subpath, operator := range m.gitOperatorsBySubpath {
		tracker := byRepository[subpath]
		if tracker == nil {
			tracker = root
		}
		operator.setWorkspaceTracker(tracker)
	}
}

// GitOperatorFor returns a git operator scoped to a sub-directory of the
// workspace. Used by multi-repo task roots where each repository lives at
// {WorkDir}/{subpath}. Empty subpath returns the root operator.
//
// The subpath is validated to prevent path-traversal: it must be a clean
// relative path with no parent-references and must resolve to an existing
// directory inside cfg.WorkDir.
func (m *Manager) GitOperatorFor(subpath string) (*GitOperator, error) {
	cleaned, full, err := m.resolveSubpath(subpath)
	if err != nil {
		return nil, err
	}
	if cleaned == "" {
		return m.GitOperator(), nil
	}

	m.gitOperatorMu.Lock()
	defer m.gitOperatorMu.Unlock()
	if m.gitOperatorsBySubpath == nil {
		m.gitOperatorsBySubpath = make(map[string]*GitOperator)
	}
	if op, ok := m.gitOperatorsBySubpath[cleaned]; ok {
		return op, nil
	}
	tracker := m.findRepositoryTracker(cleaned)
	if tracker == nil {
		tracker = m.GetWorkspaceTracker()
	}
	op := NewGitOperatorForRepo(full, cleaned, m.logger, tracker)
	op.setEnvironmentProvider(m.gitEnvironment)
	op.setWorkspaceStreamHandoffLock(&m.streamSubscribersMu)
	if binding, ok := m.cfg.RemoteContributions[cleaned]; ok {
		op.setRemoteContribution(&binding)
	}
	if destination, ok := m.cfg.ContributionDestinations[cleaned]; ok {
		op.setContributionDestination(&destination)
	}
	m.gitOperatorsBySubpath[cleaned] = op
	return op, nil
}

func (m *Manager) gitEnvironment() []string { return m.workspaceEnvSnapshot() }

func (m *Manager) trackerGitEnvironment() []string {
	m.trackerGitEnvMu.RLock()
	defer m.trackerGitEnvMu.RUnlock()
	return append([]string(nil), m.trackerGitEnv...)
}

func (m *Manager) setTrackerGitEnvironment(env []string) {
	detached := append([]string(nil), env...)
	m.trackerGitEnvMu.Lock()
	m.trackerGitEnv = detached
	m.trackerGitEnvMu.Unlock()

	root, trackers := m.snapshotTrackers()
	if root != nil {
		root.SetGitEnvironment(detached)
	}
	for _, tracker := range trackers {
		tracker.SetGitEnvironment(detached)
	}
}

// resolveSubpath normalises and validates a repo subpath relative to
// cfg.WorkDir. Returns ("", "", nil) for the root (empty/"."); otherwise
// returns the cleaned relative path and the absolute full path.
//
// Rejects: parent-references, absolute paths, paths containing "..",
// and paths that don't resolve to an existing directory.
func (m *Manager) resolveSubpath(subpath string) (string, string, error) {
	subpath = strings.TrimSpace(subpath)
	if subpath == "" || subpath == "." {
		return "", m.cfg.WorkDir, nil
	}

	cleaned := filepath.Clean(subpath)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "..") {
		return "", "", fmt.Errorf("invalid repo subpath: %q", subpath)
	}
	if filepath.IsAbs(cleaned) {
		return "", "", fmt.Errorf("repo subpath must be relative: %q", subpath)
	}
	for _, part := range strings.Split(cleaned, string(filepath.Separator)) {
		if part == ".." {
			return "", "", fmt.Errorf("repo subpath escapes workspace: %q", subpath)
		}
	}

	// Repository scope names are also used as API keys and Git paths. Keep
	// those keys slash-separated on every platform; filepath.Clean uses the
	// native separator, which made Windows lookups miss the trackers built
	// from Git's slash-separated gitlink paths and create an unanchored lazy
	// tracker instead.
	scope := filepath.ToSlash(cleaned)
	if tracked := m.trackedRepositoryPath(scope); tracked != "" {
		return scope, tracked, nil
	}
	full := filepath.Join(m.cfg.WorkDir, filepath.FromSlash(scope))
	info, err := os.Stat(full)
	if err != nil {
		return "", "", fmt.Errorf("repo subpath not found: %w", err)
	}
	if !info.IsDir() {
		return "", "", fmt.Errorf("repo subpath is not a directory: %q", subpath)
	}
	return scope, full, nil
}

// workspaceRootForDiscovery is the containment boundary for linked-worktree
// discovery. Host launches pass the task root explicitly; single-repository
// legacy launches fall back to the agent workspace.
func (m *Manager) workspaceRootForDiscovery() string {
	if m == nil || m.cfg == nil {
		return ""
	}
	if m.cfg.TaskWorkspaceRoot != "" {
		return filepath.Clean(m.cfg.TaskWorkspaceRoot)
	}
	return filepath.Clean(m.cfg.WorkDir)
}

// trackedRepositoryPath returns the live tracker root for a repository scope.
// A linked worktree can live at an arbitrary depth (for example
// .claude/worktrees/fix-b), so its repository name cannot be joined onto the
// workspace root.
func (m *Manager) trackedRepositoryPath(repositoryName string) string {
	if repositoryName == "" {
		return ""
	}
	_, trackers := m.snapshotTrackers()
	for _, tracker := range trackers {
		if tracker == nil || !tracker.live() || tracker.RepositoryName() != repositoryName {
			continue
		}
		if _, err := os.Stat(tracker.workDir); err != nil {
			return ""
		}
		return tracker.workDir
	}
	return ""
}

// WorkDir returns the absolute workspace root for this agentctl instance.
// Handlers that bypass WorkspaceTracker (e.g. the batched copy-files endpoint
// that writes into a per-repo subdir directly) need the resolved root.
func (m *Manager) WorkDir() string {
	return m.cfg.WorkDir
}

// ResolveRepoSubdir returns the absolute filesystem directory for an
// optional repo subpath under the workspace. Same validation as the
// internal resolveSubpath helper (rejects traversal, requires existence).
// Empty subpath returns the workspace root.
func (m *Manager) ResolveRepoSubdir(subpath string) (string, error) {
	_, full, err := m.resolveSubpath(subpath)
	return full, err
}

// PublishWorkspacePreview publishes a current HTML editor buffer under the
// selected workspace or repository root.
func (m *Manager) PublishWorkspacePreview(req WorkspacePreviewRequest) (WorkspacePreviewResponse, error) {
	if m.workspacePreview == nil {
		return WorkspacePreviewResponse{}, ErrWorkspacePreviewUnavailable
	}
	release, err := m.admitStart()
	if err != nil {
		return WorkspacePreviewResponse{}, ErrWorkspacePreviewUnavailable
	}
	defer release()
	root, err := m.resolveWorkspacePreviewRoot(req.Repo)
	if err != nil {
		return WorkspacePreviewResponse{}, err
	}
	return m.workspacePreview.Publish(root, req)
}

// CloseWorkspacePreview stops all ephemeral preview servers owned by this
// agentctl process.
func (m *Manager) CloseWorkspacePreview(ctx context.Context) error {
	if m.workspacePreview == nil {
		return nil
	}
	return m.workspacePreview.Close(ctx)
}

func (m *Manager) resolveWorkspacePreviewRoot(repo string) (string, error) {
	_, root, err := m.resolveSubpath(repo)
	if err != nil {
		return "", err
	}
	canonicalRoot, err := canonicalPreviewDirectory(root)
	if err != nil {
		return "", fmt.Errorf("resolve preview root: %w", err)
	}
	canonicalWorkDir, err := canonicalPreviewDirectory(m.cfg.WorkDir)
	if err != nil {
		return "", fmt.Errorf("resolve workspace root: %w", err)
	}
	if previewPathWithinRoot(canonicalWorkDir, canonicalRoot) {
		return canonicalRoot, nil
	}
	for _, sourceRoot := range m.currentWorkspaceSourceRoots() {
		canonicalSourceRoot, sourceErr := canonicalPreviewDirectory(sourceRoot)
		if sourceErr == nil && previewPathWithinRoot(canonicalSourceRoot, canonicalRoot) {
			return canonicalRoot, nil
		}
	}
	return "", fmt.Errorf("%w: preview root escapes workspace", ErrWorkspacePreviewPathInvalid)
}

// JoinRepoPath validates a repo subpath and returns the workspace-relative
// path obtained by joining `subpath` and `path`. Empty `subpath` returns
// `path` unchanged (single-repo workspaces). Used by file content / update
// handlers to scope a per-repo path under the right repository directory
// before delegating to the workspace tracker.
func (m *Manager) JoinRepoPath(subpath, path string) (string, error) {
	cleaned, _, err := m.resolveSubpath(subpath)
	if err != nil {
		return "", err
	}
	if cleaned == "" {
		return path, nil
	}
	return filepath.Join(cleaned, path), nil
}

// SetLLMProxy attaches the per-instance loopback credential proxy that
// authenticates this manager's agent subprocess.
func (m *Manager) SetLLMProxy(proxy *llmproxyserver.Server) {
	m.llmProxyMu.Lock()
	defer m.llmProxyMu.Unlock()
	m.llmProxy = proxy
}

// LLMProxy returns the attached proxy, if any.
func (m *Manager) LLMProxy() *llmproxyserver.Server {
	m.llmProxyMu.Lock()
	defer m.llmProxyMu.Unlock()
	return m.llmProxy
}

func (m *Manager) attachLLMProxyEnvironment() error {
	if m.cfg.LLMProxy == nil {
		m.llmProxyMu.Lock()
		m.llmProxyEnv = nil
		m.llmProxyMu.Unlock()
		return nil
	}
	m.llmProxyMu.Lock()
	proxy := m.llmProxy
	m.llmProxyMu.Unlock()
	if proxy == nil {
		return errors.New("llm proxy is required but not wired")
	}
	env, err := proxy.BeginProcess()
	if err != nil {
		return err
	}
	nonce := env[llmproxyserver.EnvToken]
	m.llmProxyMu.Lock()
	m.llmProxyPendingNonce = nonce
	m.llmProxyMu.Unlock()
	if m.cfg.LLMProxyNonceObserved != nil && nonce != "" {
		m.cfg.LLMProxyNonceObserved(nonce)
	}
	m.llmProxyMu.Lock()
	m.llmProxyEnv = m.llmProxyEnv[:0]
	for key, value := range env {
		m.llmProxyEnv = append(m.llmProxyEnv, key+"="+value)
	}
	m.llmProxyMu.Unlock()
	return nil
}

func (m *Manager) bindLLMProxyGeneration(generation uint64) {
	m.llmProxyMu.Lock()
	defer m.llmProxyMu.Unlock()
	if m.llmProxyPendingNonce == "" {
		return
	}
	if m.llmProxyNonces == nil {
		m.llmProxyNonces = make(map[uint64]string)
	}
	m.llmProxyNonces[generation] = m.llmProxyPendingNonce
}

func (m *Manager) clearPendingLLMProxyNonce() {
	m.llmProxyMu.Lock()
	nonce := m.llmProxyPendingNonce
	m.llmProxyPendingNonce = ""
	m.llmProxyEnv = nil
	m.llmProxyMu.Unlock()
	if nonce != "" && m.llmProxy != nil {
		m.llmProxy.EndProcess(nonce)
	}
	m.cleanupLLMProxyDirs(nonce)
}

func (m *Manager) endLLMProxyGeneration(generation uint64) {
	m.llmProxyMu.Lock()
	nonce := m.llmProxyNonces[generation]
	delete(m.llmProxyNonces, generation)
	if m.llmProxyPendingNonce == nonce {
		m.llmProxyPendingNonce = ""
		m.llmProxyEnv = nil
	}
	proxy := m.llmProxy
	m.llmProxyMu.Unlock()
	if nonce != "" && proxy != nil {
		proxy.EndProcess(nonce)
	}
	m.cleanupLLMProxyDirs(nonce)
}

// Start starts the agent process
func (m *Manager) Start(ctx context.Context) error {
	_, err := m.StartWithGeneration(ctx)
	return err
}

// StartWithGeneration starts the agent process and returns the generation
// created by this call while startup remains serialized against replacement.
// A compatible published repair is selected before the first attempt.
func (m *Manager) StartWithGeneration(ctx context.Context) (uint64, error) {
	return m.startSelectedGeneration(ctx, types.StartOptions{})
}

// StartWithOptions starts with one-shot start secrets that must stay out of
// instance configuration and persisted metadata.
func (m *Manager) StartWithOptions(ctx context.Context, options types.StartOptions) (uint64, error) {
	if options.CopilotAppToken == "" {
		return m.StartWithGeneration(ctx)
	}
	return m.startSelectedGeneration(ctx, options)
}

func (m *Manager) startSelectedGeneration(
	ctx context.Context,
	options types.StartOptions,
) (uint64, error) {
	providerRelease, err := m.BeginProviderOperation("")
	if err != nil {
		return 0, err
	}
	defer providerRelease()
	operationCtx, release, err := m.BeginOwnedOperation(ctx)
	if err != nil {
		return 0, err
	}
	defer release()
	ctx = operationCtx
	m.startOperationMu.Lock()
	defer m.startOperationMu.Unlock()
	m.startMu.Lock()
	revision := m.configRevision
	stopGeneration := m.stopGeneration
	m.startMu.Unlock()
	prepared, _, repairContext, contextOK := m.selectManagedRuntimeRepairWithContext(ctx)
	if err := ctx.Err(); err != nil {
		if prepared != nil {
			_ = prepared.Close()
		}
		return 0, err
	}
	var expectedRepairContext *managedruntime.RepairContext
	if contextOK {
		expectedRepairContext = &repairContext
	}
	generation, startErr := m.startWithGeneration(ctx, nil, prepared, &revision, &stopGeneration, expectedRepairContext, &options)
	if prepared != nil && !m.ownsPreparedRuntime(prepared) {
		if closeErr := prepared.Close(); closeErr != nil {
			m.retainPreparedRuntime(prepared)
			startErr = errors.Join(startErr, closeErr)
		}
	}
	return generation, startErr
}

// StartWithManagedRuntimePreparation starts with a private npm project/cache
// after validating the exact failed process generation and package evidence.
func (m *Manager) StartWithManagedRuntimePreparation(
	ctx context.Context,
	directive types.ManagedRuntimePreparationDirective,
) (uint64, error) {
	return m.startWithManagedRuntimePreparation(ctx, directive, types.StartOptions{})
}

// StartWithManagedRuntimePreparationAndOptions adds one-shot start secrets to
// a prepared-runtime start.
func (m *Manager) StartWithManagedRuntimePreparationAndOptions(
	ctx context.Context,
	directive types.ManagedRuntimePreparationDirective,
	options types.StartOptions,
) (uint64, error) {
	return m.startWithManagedRuntimePreparation(ctx, directive, options)
}

func (m *Manager) startWithManagedRuntimePreparation(
	ctx context.Context,
	directive types.ManagedRuntimePreparationDirective,
	options types.StartOptions,
) (uint64, error) {
	providerRelease, err := m.BeginProviderOperation("")
	if err != nil {
		return 0, err
	}
	defer providerRelease()
	if directive.RemainingBudgetSeconds < 0 {
		return 0, errors.New("managed runtime preparation budget is invalid")
	}
	deadline := managedRuntimePublicationDeadline(time.Now(), directive.RemainingBudgetSeconds)
	if directive.DeadlineUnixNano > 0 {
		deadline = time.Unix(0, directive.DeadlineUnixNano)
	}
	if !deadline.After(time.Now()) {
		return 0, errors.New("managed runtime recovery deadline expired")
	}
	ctx, release, err := m.BeginOwnedOperation(ctx)
	if err != nil {
		return 0, err
	}
	defer release()
	m.startOperationMu.Lock()
	defer m.startOperationMu.Unlock()

	prepareCtx, cancelPrepare := context.WithDeadline(ctx, deadline)
	defer cancelPrepare()
	plan, err := m.prepareManagedRuntimeStart(prepareCtx, deadline, directive)
	if err != nil {
		return 0, err
	}
	var expectedRepairContext *managedruntime.RepairContext
	if plan.contextOK {
		expectedRepairContext = &plan.repairContext
	}
	generation, startErr := m.startWithGeneration(
		ctx, &directive, plan.prepared, &plan.revision, &plan.stopGeneration, expectedRepairContext, &options,
	)
	m.finalizeManagedRuntimeStart(plan, deadline, &startErr)
	return generation, startErr
}

type managedRuntimeStartPlan struct {
	prepared       *managedruntime.PreparedRuntime
	revision       uint64
	stopGeneration uint64
	repairContext  managedruntime.RepairContext
	snapshotEnv    []string
	contextOK      bool
}

func (m *Manager) prepareManagedRuntimeStart(
	prepareCtx context.Context,
	deadline time.Time,
	directive types.ManagedRuntimePreparationDirective,
) (*managedRuntimeStartPlan, error) {
	m.startMu.Lock()
	snapshot, err := m.validateManagedRuntimePreparationDirective(directive)
	plan := &managedRuntimeStartPlan{
		revision: m.configRevision, stopGeneration: m.stopGeneration,
		snapshotEnv: append([]string(nil), snapshot.Env...),
	}
	repairInput, contextOK := m.repairContextInputLocked()
	m.startMu.Unlock()
	if err != nil {
		return nil, err
	}
	plan.contextOK = contextOK
	if contextOK {
		plan.repairContext, err = m.repairStore.Context(prepareCtx, repairInput)
		if err != nil {
			if prepareCtx.Err() != nil {
				return nil, prepareCtx.Err()
			}
			m.logger.Warn("managed runtime repair context is unavailable", zap.Error(err))
			plan.contextOK = false
			plan.repairContext = managedruntime.RepairContext{}
		}
	}
	var outcome string
	plan.prepared, outcome, err = m.prepareManagedRuntimeRepair(prepareCtx, directive, snapshot, plan.repairContext, plan.contextOK)
	if err != nil {
		if plan.prepared != nil {
			m.retainPreparedRuntime(plan.prepared)
		}
		return nil, err
	}
	m.logger.Info("managed runtime repair recovery selected", zap.String("outcome", outcome))
	if plan.prepared != nil && !time.Now().Before(deadline) {
		_ = plan.prepared.Close()
		return nil, errors.New("managed runtime recovery deadline expired before start")
	}
	return plan, nil
}

func (m *Manager) finalizeManagedRuntimeStart(
	plan *managedRuntimeStartPlan,
	deadline time.Time,
	startErr *error,
) {
	if plan.contextOK && *startErr == nil && plan.prepared != nil && !plan.prepared.RepairPublished() {
		m.startMu.Lock()
		snapshotContext := plan.repairContext
		m.preparedRepairContext = &snapshotContext
		m.preparedRepairEnv = append([]string(nil), plan.snapshotEnv...)
		m.preparedRepairInherited = os.Environ()
		m.startMu.Unlock()
		m.scheduleManagedRuntimePublicationExpiry(plan.prepared, deadline, plan.revision)
	}
	if plan.prepared != nil && !m.ownsPreparedRuntime(plan.prepared) {
		if closeErr := plan.prepared.Close(); closeErr != nil {
			m.retainPreparedRuntime(plan.prepared)
			*startErr = errors.Join(*startErr, closeErr)
		}
	}
}

func (m *Manager) startWithGeneration(
	ctx context.Context,
	preparation *types.ManagedRuntimePreparationDirective,
	prepared *managedruntime.PreparedRuntime,
	expectedRevision *uint64,
	expectedStopGeneration *uint64,
	expectedRepairContext *managedruntime.RepairContext,
	optionValues ...*types.StartOptions,
) (uint64, error) {
	var options *types.StartOptions
	if len(optionValues) > 0 {
		options = optionValues[0]
	}
	return m.startGeneration(ctx, preparation, prepared, expectedRevision, expectedStopGeneration, expectedRepairContext, true, options)
}

func (m *Manager) startConfiguredProcess(workspace bool, reservedGeneration uint64, options *types.StartOptions) (uint64, error) {
	// One-shot adapters manage their own subprocess per prompt.
	// Skip process creation — the adapter spawns processes in Prompt().
	if oneShotAdapter, ok := m.adapter.(adapter.OneShotAdapter); ok && oneShotAdapter.IsOneShot() {
		if options != nil && options.CopilotAppToken != "" {
			m.clearPendingLLMProxyNonce()
			return 0, errors.New("copilot App credential delivery requires a persistent ACP process")
		}
		if err := m.startOneShotWithWorkspace(workspace); err != nil {
			return 0, err
		}
		return m.ProcessGeneration(), nil
	}

	// Assemble final command (does not start the process yet)
	if err := m.prepareFinalCommand(); err != nil {
		m.clearPendingLLMProxyNonce()
		m.status.Store(StatusError)
		m.closeOpenCodePlugin(context.Background())
		return 0, err
	}
	injectCopilotAppToken(m.cmd, options)
	generation, err := m.startManagedProcessWithWorkspace(workspace, reservedGeneration)
	scrubCopilotAppToken(m.cmd)
	if err != nil {
		m.closeOpenCodePlugin(context.Background())
	}
	return generation, err
}

// prepareFinalCommand verifies the provider runtime on this executor before
// assembling its command.
func (m *Manager) prepareFinalCommand() error {
	if len(m.cfg.AgentArgs) > 0 {
		if err := agents.VerifyExecutorLaunch(context.Background(), m.cfg.AgentType, m.cfg.AgentArgs[0]); err != nil {
			return err
		}
	}
	return m.buildFinalCommand()
}

// injectCopilotAppToken adds the one-shot credential to the final child
// environment only. The value never enters the instance configuration,
// configure request, installer environment, journal, or logs.
func injectCopilotAppToken(cmd *exec.Cmd, options *types.StartOptions) {
	if cmd == nil {
		return
	}
	cmd.Env = removeEnvEntry(cmd.Env, copilotAppGrantEnvKey)
	if options == nil || options.CopilotAppToken == "" {
		return
	}
	cmd.Env = append(removeEnvEntry(cmd.Env, copilotTokenEnvKey),
		copilotTokenEnvKey+"="+options.CopilotAppToken)
}

func scrubCopilotAppToken(cmd *exec.Cmd) {
	if cmd == nil || cmd.Env == nil {
		return
	}
	cmd.Env = removeEnvEntry(cmd.Env, copilotTokenEnvKey)
	cmd.Env = removeEnvEntry(cmd.Env, copilotAppGrantEnvKey)
}

func removeEnvEntry(env []string, key string) []string {
	if len(env) == 0 {
		return env
	}
	filtered := env[:0]
	for _, entry := range env {
		if name, _, ok := strings.Cut(entry, "="); ok && strings.EqualFold(name, key) {
			continue
		}
		filtered = append(filtered, entry)
	}
	return filtered
}

func (m *Manager) installPreparedRuntime(prepared *managedruntime.PreparedRuntime) error {
	if m.providerCleanupPending() {
		return errors.New("previous managed runtime descendants are still owned")
	}
	if m.preparedRuntime != nil {
		if err := m.preparedRuntime.Close(); err != nil {
			m.retainedPreparedRuntimes = append(m.retainedPreparedRuntimes, m.preparedRuntime)
		}
		m.preparedRuntime = nil
	}
	if m.repairPublicationTimer != nil {
		m.repairPublicationTimer.Stop()
		m.repairPublicationTimer = nil
	}
	m.preparedRuntime = prepared
	m.preparedRuntimeRevision = m.configRevision
	m.repairInitialized = false
	if prepared == nil || prepared.RepairPublished() {
		m.preparedRepairContext = nil
		m.preparedRepairEnv = nil
		m.preparedRepairInherited = nil
	}
	return nil
}

// detachPreparedRuntimeLocked releases any selected or pending handle when a
// normal start misses or changes its installation context. Published files
// remain available to their consumers.
func (m *Manager) detachPreparedRuntimeLocked() {
	if m.preparedRuntime == nil {
		return
	}
	if err := m.preparedRuntime.Close(); err != nil {
		m.retainedPreparedRuntimes = append(m.retainedPreparedRuntimes, m.preparedRuntime)
	}
	m.preparedRuntime = nil
	m.preparedRuntimeRevision = 0
	m.preparedRepairContext = nil
	m.preparedRepairEnv = nil
	m.preparedRepairInherited = nil
	m.repairInitialized = false
	if m.repairPublicationTimer != nil {
		m.repairPublicationTimer.Stop()
		m.repairPublicationTimer = nil
	}
}

func (m *Manager) startManagedProcess() (uint64, error) {
	return m.startManagedProcessWithWorkspace(true, 0)
}

// startOneShot initialises a one-shot adapter without spawning a long-lived subprocess.
// The adapter manages its own per-prompt subprocess lifecycle internally.
func (m *Manager) startOneShot() error {
	return m.startOneShotWithWorkspace(true)
}

// buildAdapterConfig constructs the adapter configuration and initialises the
// protocol adapter, including merging any adapter-provided environment variables.
func (m *Manager) buildAdapterConfig() error {
	// Delivery evidence authorizes exactly one process generation. Keep it
	// pending until this adapter configuration is fully established so a
	// retryable construction failure does not discard accepted evidence.
	projectDelivery := m.cfg.ProjectMCPDelivery
	mcpServers, err := m.adapterMCPServers()
	if err != nil {
		return fmt.Errorf("resolve MCP servers for agent session: %w", err)
	}
	usageAccountID, usageCounterEpoch := shared.DeriveUsageIdentity(
		m.cfg.HomeDir, m.cfg.WorkspaceID, m.cfg.AgentType, m.cfg.AgentEnv,
	)
	m.adapterCfg = &adapter.Config{
		ACPProtocolVersion:         m.requestedACPProtocolVersion(),
		WorkDir:                    m.cfg.WorkDir,
		ClaudeConfigDir:            claudeConfigDirFromLaunch(m.cfg.AgentType, m.cfg.AgentEnv, m.cfg.StripEnv),
		AutoApprove:                m.adapterAutoApprove(),
		PermissionTimeout:          m.cfg.PermissionTimeout,
		McpServers:                 mcpServers,
		ProjectMCPDelivery:         projectDelivery.Clone(),
		AgentID:                    m.cfg.AgentType, // From registry (e.g., "auggie", "amp", "claude-code")
		AssumeMcpSse:               m.cfg.AssumeMcpSse,
		AssumeMcpHttp:              m.cfg.AssumeMcpHttp,
		RequiresProcessKill:        m.cfg.RequiresProcessKill,
		NotificationQueueCapacity:  m.cfg.NotificationQueueCapacity,
		AgentBackgroundWorkEnabled: m.cfg.AgentBackgroundWorkEnabled,
		PromptCancelJoinTimeout:    m.cfg.PromptCancelJoinTimeout,
		ProviderGatewayAuth:        m.cfg.ProviderGatewayAuth,
		AuthPolicy:                 m.cfg.AuthPolicy,
		PromptSuggestions:          m.cfg.PromptSuggestions,
		CopilotNativeSessionEvents: m.cfg.CopilotNativeSessionEvents,
		UsageAccountID:             usageAccountID,
		UsageCounterEpoch:          usageCounterEpoch,
		SessionNotices:             m.cfg.SessionNotices,
	}

	if m.cfg.AuthPolicy != nil && acpcompat.IsAntigravity(m.cfg.AgentType) {
		harness := ""
		if m.cfg.AuthPolicy.RuntimeVariant != acpcompat.AntigravityRuntimeCLI {
			harness = acpcompat.EnvValue(m.cfg.AgentEnv, acpcompat.AntigravityHarnessPathEnv)
			if harness == "" {
				bundle, err := antigravityruntime.Resolve(context.Background(), antigravityruntime.ResolveOptions{})
				if err != nil {
					return fmt.Errorf("resolve Antigravity harness: %w", err)
				}
				harness = bundle.HarnessPath
			}
		}
		env, err := acpcompat.PrepareLocalAntigravityEnv(m.cfg.AgentEnv, harness)
		if err != nil {
			return fmt.Errorf("prepare Antigravity child environment: %w", err)
		}
		m.cfg.AgentEnv = env
	}

	// Configure one-shot mode when a continue command is provided.
	// One-shot adapters spawn a new subprocess per prompt.
	continueArgs := m.cfg.ContinueArgs
	if continueArgs == nil && m.cfg.ContinueCommand != "" {
		continueArgs = config.ParseCommand(m.cfg.ContinueCommand)
	}
	if len(continueArgs) > 0 {
		m.adapterCfg.OneShotConfig = &adapter.OneShotConfig{
			InitialArgs:  m.cfg.AgentArgs,
			ContinueArgs: continueArgs,
			Env:          m.cfg.AgentEnv,
			WorkDir:      m.cfg.WorkDir,
		}
	}

	for i, srv := range mcpServers {
		m.logger.Debug("MCP server config",
			zap.Int("index", i),
			zap.String("name", srv.Name),
			zap.String("url", srv.URL),
			zap.String("type", srv.Type),
			zap.String("command", srv.Command))
	}

	createAdapter := m.createAdapter
	if m.createAdapterFn != nil {
		createAdapter = m.createAdapterFn
	}
	if err := createAdapter(); err != nil {
		return fmt.Errorf("failed to create adapter: %w", err)
	}

	// Merge adapter-provided environment variables into the subprocess environment
	adapterEnv, err := m.adapter.PrepareEnvironment()
	if err != nil {
		m.logger.Warn("failed to prepare protocol environment", zap.Error(err))
	}
	for k, v := range adapterEnv {
		m.cfg.AgentEnv = append(m.cfg.AgentEnv, fmt.Sprintf("%s=%s", k, v))
	}

	m.cfg.AgentEnv = acpcompat.PrepareZCodeEnv(m.cfg.AgentType, m.cfg.AgentEnv)

	// Strip agent-declared environment variables from the final child process
	// environment entirely (not just set to empty). Applied after adapter env
	// merge so that adapter-injected values are also stripped. Some programs
	// distinguish unset from empty string — see RuntimeConfig.StripEnv docs.
	for _, key := range m.cfg.StripEnv {
		m.cfg.AgentEnv = utility.RemoveEnvEntry(m.cfg.AgentEnv, key)
	}
	if m.adapterCfg.OneShotConfig != nil {
		m.adapterCfg.OneShotConfig.Env = m.cfg.AgentEnv
	}
	m.publishWorkspaceEnvironmentLocked()
	// The adapter owns the immutable copy from here; a replacement process
	// must be configured with fresh evidence.
	m.cfg.ProjectMCPDelivery = nil
	return nil
}

func claudeConfigDirFromLaunch(agentType string, env, stripEnv []string) string {
	if agentType != claudeACPAgentType {
		return ""
	}
	for _, key := range stripEnv {
		if key == "CLAUDE_CONFIG_DIR" {
			return ""
		}
	}
	if configDir := acpcompat.EnvValue(env, "CLAUDE_CONFIG_DIR"); configDir != "" {
		if !filepath.IsAbs(configDir) {
			return ""
		}
		return filepath.Clean(configDir)
	}
	homeVariable := "HOME"
	if runtime.GOOS == checkpointWindowsOS && acpcompat.EnvValue(env, "USERPROFILE") != "" {
		homeVariable = "USERPROFILE"
	}
	for _, key := range stripEnv {
		if key == homeVariable {
			return ""
		}
	}
	home := acpcompat.EnvValue(env, homeVariable)
	if !filepath.IsAbs(home) {
		return ""
	}
	return filepath.Join(filepath.Clean(home), ".claude")
}

// buildFinalCommand assembles the full command args and creates the exec.Cmd.
// The process group is set so child processes can be killed together.
func (m *Manager) buildFinalCommand() error {
	extraArgs := m.adapter.PrepareCommandArgs()

	cmdArgs := make([]string, 0, len(m.cfg.AgentArgs)-1+len(extraArgs))
	cmdArgs = append(cmdArgs, m.cfg.AgentArgs[1:]...)
	cmdArgs = append(cmdArgs, extraArgs...)

	m.cfg.AgentEnv = launchwrapper.StripControlCredentials(m.cfg.AgentEnv)
	m.cfg.AgentEnv = removeEnvEntry(m.cfg.AgentEnv, copilotAppGrantEnvKey)
	logicalCommand := append([]string{m.cfg.AgentArgs[0]}, cmdArgs...)
	m.managedRuntimeCommand = append([]string(nil), logicalCommand...)
	commandArgs, err := m.prepareManagedRuntimeCommand(logicalCommand)
	if err != nil {
		return err
	}
	finalArgs, err := m.prepareSessionArgs(m.isolateAgentNode(commandArgs))
	if err != nil {
		return err
	}
	if err := m.prepareOneShotArgs(); err != nil {
		return err
	}
	m.finalCommand = strings.Join(agentlaunch.Unwrap(finalArgs), " ")
	if !m.cfg.LaunchWrapper.IsZero() {
		m.finalCommand = "[wrapped agent]"
	}
	cmdArgs = finalArgs[1:]

	m.prepareOpenCodePlugin()

	// Compose the child environment after plugin preparation so the final
	// OPENCODE_CONFIG_CONTENT reaches the process.
	childEnv := m.cfg.AgentEnv
	m.llmProxyMu.Lock()
	if len(m.llmProxyEnv) > 0 {
		childEnv = append(append([]string(nil), m.cfg.AgentEnv...), m.llmProxyEnv...)
	}
	m.llmProxyMu.Unlock()

	// NOTE: We intentionally don't use exec.CommandContext here because we don't want
	// the HTTP request context to kill the agent process when the request completes.
	m.cmd = exec.Command(finalArgs[0], cmdArgs...)
	m.cmd.Dir = m.cfg.WorkDir
	m.cmd.Env = childEnv
	if auth := m.cfg.ProviderMCP; auth != nil && projectProvider(m.cfg.AgentType) {
		m.cmd.Env = upsertEnvValue(m.cmd.Env, projectCredentialName(auth), auth.Credential)
	}
	if m.cfg.Protocol == agent.ProtocolCodexAppServer || m.cfg.Protocol == agent.ProtocolACP {
		m.cmd.Env = upsertEnvValue(m.cmd.Env, probe.ProviderWorkloadEnvKey, m.ProcessManagerID())
	}
	// Create a new process group so we can kill all child processes together.
	// This is important for agents like OpenCode that spawn child processes
	// (npx -> sh -> node -> opencode binary).
	setAgentProcGroup(m.cmd)

	envBytes, largestEnv := summarizeEnvBytes(m.cfg.AgentEnv, 3)
	m.logger.Info("agent command prepared",
		zap.Strings("args", m.cfg.AgentArgs),
		zap.Strings("extra_args", extraArgs),
		zap.String("workdir", m.cfg.WorkDir),
		zap.Int("env_count", len(m.cfg.AgentEnv)),
		zap.Int("env_bytes", envBytes),
		zap.String("largest_env_keys", formatEnvEntrySizes(largestEnv)))

	return nil
}

func (m *Manager) prepareManagedRuntimeCommand(args []string) ([]string, error) {
	if m.preparedRuntime == nil {
		return args, nil
	}
	packageSpec, ok := exactManagedRuntimePackage(m.cfg.AgentType, args)
	if !ok || packageSpec != m.preparedRuntime.PackageSpec() {
		return args, nil
	}
	return m.preparedRuntime.RewriteNpxCommand(args)
}

type envEntrySize struct {
	key   string
	bytes int
}

func formatAgentStartError(err error, env []string) error {
	if isArgumentListTooLong(err) {
		total, largest := summarizeEnvBytes(env, 3)
		return fmt.Errorf(
			"failed to start agent: environment/arguments too large; env_bytes=%d largest_env_keys=%s: %w",
			total, formatEnvEntrySizes(largest), err,
		)
	}
	return fmt.Errorf("failed to start agent: %w", err)
}

func isArgumentListTooLong(err error) bool {
	if errors.Is(err, syscall.E2BIG) {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "argument list too long")
}

func summarizeEnvBytes(env []string, limit int) (int, []envEntrySize) {
	entries := make([]envEntrySize, 0, len(env))
	total := 0
	for _, item := range env {
		size := len(item) + 1
		total += size
		key := item
		if idx := strings.IndexByte(item, '='); idx >= 0 {
			key = item[:idx]
		}
		entries = append(entries, envEntrySize{key: key, bytes: size})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].bytes == entries[j].bytes {
			return entries[i].key < entries[j].key
		}
		return entries[i].bytes > entries[j].bytes
	})
	if limit > 0 && len(entries) > limit {
		entries = entries[:limit]
	}
	return total, entries
}

func formatEnvEntrySizes(entries []envEntrySize) string {
	if len(entries) == 0 {
		return "[]"
	}
	parts := make([]string, 0, len(entries))
	for _, entry := range entries {
		parts = append(parts, fmt.Sprintf("%s:%d", entry.key, entry.bytes))
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func upsertEnvValue(env []string, key, value string) []string {
	prefix := key + "="
	next := make([]string, 0, len(env)+1)
	replaced := false
	for _, item := range env {
		if strings.HasPrefix(item, prefix) {
			if !replaced {
				next = append(next, prefix+value)
				replaced = true
			}
			continue
		}
		next = append(next, item)
	}
	if !replaced {
		next = append(next, prefix+value)
	}
	return next
}

// startProcessPipes creates stdin, stdout, and stderr pipes for the agent subprocess.
// The pipes must be created before the process starts.
func (m *Manager) startProcessPipes() error {
	var err error
	m.stdin, err = m.cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("failed to create stdin pipe: %w", err)
	}
	m.stdout, err = m.cmd.StdoutPipe()
	if err != nil {
		_ = m.stdin.Close()
		return fmt.Errorf("failed to create stdout pipe: %w", err)
	}
	stderrReader, stderrWriter, err := os.Pipe()
	if err != nil {
		_ = m.stdin.Close()
		_ = m.stdout.Close()
		return fmt.Errorf("failed to create stderr pipe: %w", err)
	}
	m.stderr = stderrReader
	m.stderrPipeMu.Lock()
	m.stderrReader = stderrReader
	m.stderrWriter = stderrWriter
	m.stderrPipeMu.Unlock()
	m.cmd.Stderr = stderrWriter
	return nil
}

func (m *Manager) closeStderrReader() error {
	m.stderrPipeMu.Lock()
	reader := m.stderrReader
	m.stderrReader = nil
	m.stderrPipeMu.Unlock()
	if reader == nil {
		return nil
	}
	return reader.Close()
}

func (m *Manager) closeStderrWriter() error {
	m.stderrPipeMu.Lock()
	writer := m.stderrWriter
	m.stderrWriter = nil
	m.stderrPipeMu.Unlock()
	if writer == nil {
		return nil
	}
	return writer.Close()
}

func (m *Manager) closeStderrPipe() error {
	return errors.Join(m.closeStderrWriter(), m.closeStderrReader())
}

// startAgentShell auto-creates a shell session when ShellEnabled is configured.
// Failure is non-fatal: the agent can still work without a shell session.
func (m *Manager) startAgentShell() {
	if !m.cfg.ShellEnabled || m.shell.Load() != nil {
		return
	}
	// Start calls this while holding startMu. Copy AgentEnv directly instead of
	// calling agentEnvSnapshot, which would attempt to acquire the same mutex.
	shellCfg, err := m.buildShellConfigWithAgentEnv(m.workspaceEnvLocked())
	if err != nil {
		m.logger.Warn("failed to prepare shell environment", zap.Error(err))
		return
	}
	shellSession, err := shell.NewSession(shellCfg, m.logger)
	if err != nil {
		m.logger.Warn("failed to create shell session", zap.Error(err))
		return
	}
	m.shell.Store(shellSession)
	m.logger.Info("shell session auto-created")
}

func (m *Manager) buildShellConfigWithAgentEnv(agentEnv []string) (shell.Config, error) {
	shellCfg := shell.DefaultConfig(m.cfg.WorkDir)
	shellCfg.ShellCommand = preferredShellCommand(agentEnv)
	var err error
	shellCfg.Env, err = mergeAgentEnvIntoShellConfigWithError(agentEnv, nil)
	if err != nil {
		return shell.Config{}, err
	}
	return shellCfg, nil
}

// buildProcessRequest applies the instance environment to a task-scoped
// process request. Explicit request values remain authoritative.
func (m *Manager) buildProcessRequest(req StartProcessRequest) (StartProcessRequest, error) {
	var err error
	req.Env, err = mergeAgentEnvIntoShellConfigWithError(m.workspaceEnvSnapshot(), req.Env)
	return req, err
}

func (m *Manager) buildPipedProcessRequest(req PipedStartRequest) (PipedStartRequest, error) {
	var err error
	req.Env, err = mergeAgentEnvIntoShellConfigWithError(m.workspaceEnvSnapshot(), req.Env)
	if err != nil {
		return req, err
	}
	req.Args = append([]string(nil), req.Args...)
	if err := managedruntime.PrepareNPMProjectPrefix(req.Args); err != nil {
		return req, errors.New("managed npm project prefix could not be prepared")
	}
	return req, err
}

func preferredShellCommand(env []string) string {
	if value := lookupEnvValue(env, "AGENTCTL_SHELL_COMMAND"); value != "" {
		return value
	}
	return lookupEnvValue(env, "SHELL")
}

func lookupEnvValue(env []string, key string) string {
	prefix := key + "="
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			return strings.TrimPrefix(entry, prefix)
		}
	}
	return ""
}

// Configure sets the agent command and optional environment variables.
// This must be called before Start() if the instance was created without a command.
// continueCommand is optional — when set, the adapter uses it for one-shot follow-up prompts.
func (m *Manager) Configure(command string, agentArgs []string, agentArgsPresent bool, env map[string]string, continueCommand string, continueArgs []string, continueArgsPresent bool, wrapper ...launchwrapper.Spec) error {
	return m.configure(command, agentArgs, agentArgsPresent, env, continueCommand, continueArgs, continueArgsPresent, false, false, nil, nil, opencode.Runtime{}, wrapper...)
}

// ConfigureWithEnvironment sets the agent command and replaces the complete
// effective indexed Git configuration block supplied by env. Ordinary
// instance variables that are absent from env remain available to the agent.
// This must be called before Start() if the instance was created without a command.
func (m *Manager) ConfigureWithEnvironment(command string, agentArgs []string, agentArgsPresent bool, env map[string]string, continueCommand string, continueArgs []string, continueArgsPresent bool, wrapper ...launchwrapper.Spec) error {
	return m.configure(command, agentArgs, agentArgsPresent, env, continueCommand, continueArgs, continueArgsPresent, true, false, nil, nil, opencode.Runtime{}, wrapper...)
}

// ConfigureWithProjectDelivery sets the agent command together with
// execution-bound project delivery evidence. A missing record clears any
// previous evidence so a new configuration cannot inherit it by omission.
func (m *Manager) ConfigureWithProjectDelivery(command string, agentArgs []string, agentArgsPresent bool, env map[string]string, continueCommand string, continueArgs []string, continueArgsPresent bool, delivery *types.ProjectMCPDelivery, wrapper ...launchwrapper.Spec) error {
	return m.configure(command, agentArgs, agentArgsPresent, env, continueCommand, continueArgs, continueArgsPresent, false, false, delivery, nil, opencode.Runtime{}, wrapper...)
}

// ConfigureWithProjectDeliveryAndInstallContext adds authenticated installer
// provenance for reusable managed npm repairs.
func (m *Manager) ConfigureWithProjectDeliveryAndInstallContext(command string, agentArgs []string, agentArgsPresent bool, env map[string]string, continueCommand string, continueArgs []string, continueArgsPresent bool, delivery *types.ProjectMCPDelivery, installContext *types.ManagedRuntimeInstallContext, wrapper ...launchwrapper.Spec) error {
	return m.configure(command, agentArgs, agentArgsPresent, env, continueCommand, continueArgs, continueArgsPresent, false, false, delivery, installContext, opencode.Runtime{}, wrapper...)
}

// ConfigureWithEnvironmentAndProjectDelivery combines complete environment
// replacement with execution-bound project delivery evidence.
func (m *Manager) ConfigureWithEnvironmentAndProjectDelivery(command string, agentArgs []string, agentArgsPresent bool, env map[string]string, continueCommand string, continueArgs []string, continueArgsPresent bool, delivery *types.ProjectMCPDelivery, wrapper ...launchwrapper.Spec) error {
	return m.configure(command, agentArgs, agentArgsPresent, env, continueCommand, continueArgs, continueArgsPresent, true, false, delivery, nil, opencode.Runtime{}, wrapper...)
}

// ConfigureWithEnvironmentAndProjectDeliveryAndInstallContext combines
// complete environment replacement with authenticated installer provenance.
func (m *Manager) ConfigureWithEnvironmentAndProjectDeliveryAndInstallContext(command string, agentArgs []string, agentArgsPresent bool, env map[string]string, continueCommand string, continueArgs []string, continueArgsPresent bool, delivery *types.ProjectMCPDelivery, installContext *types.ManagedRuntimeInstallContext, wrapper ...launchwrapper.Spec) error {
	return m.configure(command, agentArgs, agentArgsPresent, env, continueCommand, continueArgs, continueArgsPresent, true, false, delivery, installContext, opencode.Runtime{}, wrapper...)
}

// ConfigureRuntime atomically carries resolved runtime identity with launch
// configuration.
func (m *Manager) ConfigureRuntime(command string, agentArgs []string, agentArgsPresent bool, env map[string]string, continueCommand string, continueArgs []string, continueArgsPresent, replaceEnv, preferACPV2 bool, delivery *types.ProjectMCPDelivery, installContext *types.ManagedRuntimeInstallContext, runtime opencode.Runtime, wrapper launchwrapper.Spec) error {
	return m.configure(command, agentArgs, agentArgsPresent, env, continueCommand, continueArgs, continueArgsPresent, replaceEnv, preferACPV2, delivery, installContext, runtime, wrapper)
}

func (m *Manager) configure(command string, agentArgs []string, agentArgsPresent bool, env map[string]string, continueCommand string, continueArgs []string, continueArgsPresent, replaceEnv, preferACPV2 bool, delivery *types.ProjectMCPDelivery, installContext *types.ManagedRuntimeInstallContext, runtime opencode.Runtime, wrapper ...launchwrapper.Spec) error {
	return m.configureWithAuthPolicy(command, agentArgs, agentArgsPresent, env, continueCommand, continueArgs,
		continueArgsPresent, replaceEnv, preferACPV2, delivery, installContext, runtime, wrapper, "", false, nil, nil)
}

// ConfigureRuntimeWithAuthPolicy applies the resolved child authentication
// policy atomically with the configuration change.
func (m *Manager) ConfigureRuntimeWithAuthPolicy(
	command string,
	agentArgs []string,
	agentArgsPresent bool,
	env map[string]string,
	continueCommand string,
	continueArgs []string,
	continueArgsPresent, replaceEnv, preferACPV2 bool,
	delivery *types.ProjectMCPDelivery,
	installContext *types.ManagedRuntimeInstallContext,
	runtime opencode.Runtime,
	wrapper launchwrapper.Spec,
	authMode string,
	authModeExplicit bool,
	providerEnvKeys []string,
	providerEnvKeyPrefixes []string,
) error {
	return m.configureWithAuthPolicy(command, agentArgs, agentArgsPresent, env, continueCommand, continueArgs,
		continueArgsPresent, replaceEnv, preferACPV2, delivery, installContext, runtime, []launchwrapper.Spec{wrapper},
		authMode, authModeExplicit, providerEnvKeys, providerEnvKeyPrefixes)
}

func configuredAgentArgs(command string, agentArgs []string, present bool) ([]string, error) {
	args := agentArgs
	if !present {
		args = config.ParseCommand(command)
	}
	if err := config.ValidateCommandArgs(args); err != nil {
		return nil, err
	}
	return args, nil
}

type agentAuthPolicySnapshot struct {
	mode     string
	explicit bool
	keys     []string
	prefixes []string
	copilot  bool
}

func snapshotAgentAuthPolicy(cfg *config.InstanceConfig) agentAuthPolicySnapshot {
	return agentAuthPolicySnapshot{
		mode:     cfg.AgentAuthMode,
		explicit: cfg.AgentAuthModeExplicit,
		keys:     append([]string(nil), cfg.AgentProviderEnvKeys...),
		prefixes: append([]string(nil), cfg.AgentProviderEnvKeyPrefixes...),
		copilot:  cfg.CopilotGitIsolated,
	}
}

func restoreAgentAuthPolicy(cfg *config.InstanceConfig, policy agentAuthPolicySnapshot) {
	cfg.AgentAuthMode = policy.mode
	cfg.AgentAuthModeExplicit = policy.explicit
	cfg.AgentProviderEnvKeys = policy.keys
	cfg.AgentProviderEnvKeyPrefixes = policy.prefixes
	cfg.CopilotGitIsolated = policy.copilot
}

type configuredAgentState struct {
	command             string
	args                []string
	openCodeRuntime     opencode.Runtime
	preferACPV2         bool
	spec                launchwrapper.Spec
	acceptedDelivery    *types.ProjectMCPDelivery
	continueCommand     string
	continueArgs        []string
	continueArgsPresent bool
	mergedEnv           []string
	installContext      *types.ManagedRuntimeInstallContext
}

func (m *Manager) commitConfiguredAgentState(state configuredAgentState) {
	if !sameManagedCommand(m.cfg.AgentArgs, state.args) || !sameManagedCommand(m.cfg.LaunchWrapper.Argv, state.spec.Argv) {
		m.invalidateManagedStartupEvidence()
		m.managedRuntimeCommand = nil
	}
	m.cfg.AgentCommand = state.command
	m.cfg.AgentCommandConfigured = true
	m.cfg.AgentArgs = state.args
	m.cfg.OpenCodeRuntime = state.openCodeRuntime
	m.cfg.PreferACPV2 = state.preferACPV2
	m.cfg.LaunchWrapper = launchwrapper.Profile(state.spec.Argv)
	m.cfg.LaunchWrapperRequired = !state.spec.IsZero()
	m.cfg.ProjectMCPDelivery = state.acceptedDelivery
	if state.continueArgsPresent || state.continueCommand != "" {
		m.cfg.ContinueCommand = state.continueCommand
		m.cfg.ContinueArgs = state.continueArgs
	}
	m.cfg.AgentEnv = state.mergedEnv
	m.cfg.ManagedRuntimeInstallContext = state.installContext.Clone()
	if m.adapterCfg != nil && m.adapterCfg.OneShotConfig != nil {
		m.adapterCfg.OneShotConfig.Env = append([]string(nil), m.cfg.AgentEnv...)
	}
	m.publishWorkspaceEnvironmentLocked()
}

func (m *Manager) applyAgentAuthPolicy(authMode string, authModeExplicit bool, providerEnvKeys, providerEnvKeyPrefixes []string) {
	if authMode == "" {
		return
	}
	m.cfg.AgentAuthMode = authMode
	m.cfg.AgentAuthModeExplicit = authModeExplicit
	m.cfg.CopilotGitIsolated = authMode == agentAuthModeExecutor && m.cfg.AgentType == "copilot-acp"
	m.cfg.AgentProviderEnvKeys = append([]string(nil), providerEnvKeys...)
	if len(providerEnvKeyPrefixes) == 0 && m.cfg.AgentType == "antigravity-acp" {
		providerEnvKeyPrefixes = []string{"GOOGLE_CLOUD_"}
	}
	m.cfg.AgentProviderEnvKeyPrefixes = append([]string(nil), providerEnvKeyPrefixes...)
}

func (m *Manager) configureWithAuthPolicy(
	command string,
	agentArgs []string,
	agentArgsPresent bool,
	env map[string]string,
	continueCommand string,
	continueArgs []string,
	continueArgsPresent, replaceEnv, preferACPV2 bool,
	delivery *types.ProjectMCPDelivery,
	installContext *types.ManagedRuntimeInstallContext,
	runtime opencode.Runtime,
	wrapper []launchwrapper.Spec,
	authMode string,
	authModeExplicit bool,
	providerEnvKeys []string,
	providerEnvKeyPrefixes []string,
) error {
	providerRelease, err := m.BeginProviderOperation("")
	if err != nil {
		return err
	}
	defer providerRelease()
	m.startMu.Lock()
	defer m.startMu.Unlock()
	return m.configureLocked(command, agentArgs, agentArgsPresent, env, continueCommand, continueArgs,
		continueArgsPresent, replaceEnv, preferACPV2, delivery, installContext, runtime, wrapper,
		authMode, authModeExplicit, providerEnvKeys, providerEnvKeyPrefixes)
}

func (m *Manager) configureLocked(
	command string,
	agentArgs []string,
	agentArgsPresent bool,
	env map[string]string,
	continueCommand string,
	continueArgs []string,
	continueArgsPresent, replaceEnv, preferACPV2 bool,
	delivery *types.ProjectMCPDelivery,
	installContext *types.ManagedRuntimeInstallContext,
	runtime opencode.Runtime,
	wrapper []launchwrapper.Spec,
	authMode string,
	authModeExplicit bool,
	providerEnvKeys []string,
	providerEnvKeyPrefixes []string,
) error {
	previousPolicy := snapshotAgentAuthPolicy(m.cfg)
	policyCommitted := false
	defer func() {
		if !policyCommitted {
			restoreAgentAuthPolicy(m.cfg, previousPolicy)
		}
	}()
	if authMode != "" && authMode != agentAuthModeManaged && authMode != agentAuthModeExecutor {
		return errors.New("invalid agent auth mode")
	}
	m.applyAgentAuthPolicy(authMode, authModeExplicit, providerEnvKeys, providerEnvKeyPrefixes)
	if m.credentialImport {
		return errors.New("OpenCode credential import is in progress")
	}

	if m.commandActive() {
		return ErrConfigureWhileRunning
	}

	spec, err := configuredLaunchWrapper(wrapper, agentArgsPresent)
	if err != nil {
		return err
	}
	args, err := configuredAgentArgs(command, agentArgs, agentArgsPresent)
	if err != nil {
		return err
	}
	continueArgs, err = configuredContinueArgs(continueArgs, continueArgsPresent, continueCommand)
	if err != nil {
		return err
	}

	// Compose the environment before changing any other configuration so a
	// malformed indexed Git block leaves the instance fully unchanged.
	env = filterConfiguredAgentAuthOverlay(env, m.cfg)
	mergedEnv, err := composeConfiguredAgentEnvironmentWithManagedGitTools(configuredAgentAuthBase(m.cfg, previousPolicy.mode), env, replaceEnv, m.managedGitTools)
	if err != nil {
		return fmt.Errorf("compose configured agent environment: %w", err)
	}
	mergedEnv = isolateConfiguredAgentGitPolicy(mergedEnv, m.cfg)
	// Delivery evidence is validated before any accepted state changes. An
	// invalid explicit record fails configuration instead of replacing it.
	acceptedDelivery, err := m.acceptProjectMCPDelivery(delivery)
	if err != nil {
		return err
	}

	m.commitConfiguredAgentState(configuredAgentState{
		command:             command,
		args:                args,
		openCodeRuntime:     runtime,
		preferACPV2:         preferACPV2,
		spec:                spec,
		acceptedDelivery:    acceptedDelivery,
		continueCommand:     continueCommand,
		continueArgs:        continueArgs,
		continueArgsPresent: continueArgsPresent,
		mergedEnv:           mergedEnv,
		installContext:      installContext,
	})

	m.configRevision++
	m.logger.Info("agent configured", zap.Int("env_count", len(env)), zap.Bool("wrapped", !spec.IsZero()))

	policyCommitted = true
	return nil
}

// configuredContinueArgs normalizes the optional continue command while
// preserving the present-vs-derived distinction callers already rely on.
func configuredContinueArgs(continueArgs []string, present bool, command string) ([]string, error) {
	if present {
		if err := config.ValidateCommandArgs(continueArgs); err != nil {
			return nil, fmt.Errorf("invalid continue command: %w", err)
		}
		return continueArgs, nil
	}
	if command == "" {
		return continueArgs, nil
	}
	parsed := config.ParseCommand(command)
	if err := config.ValidateCommandArgs(parsed); err != nil {
		return nil, fmt.Errorf("invalid continue command: %w", err)
	}
	return parsed, nil
}

func (m *Manager) commandActive() bool {
	status := m.Status()
	return status == StatusRunning || status == StatusStarting || status == StatusStopping
}

type installedManagedGitTools struct {
	helperPath string
	shimDir    string
	bashEnv    string
}

func installedManagedGitToolsFromEnvironment(env []string) installedManagedGitTools {
	values := environmentMapFromSlice(env)
	return installedManagedGitTools{
		helperPath: values[githubauth.CredentialHelperPathEnv],
		shimDir:    values[githubauth.CredentialCLIShimDirEnv],
		bashEnv:    values[githubauth.CredentialCLIBashEnvEnv],
	}
}

func composeConfiguredAgentEnvironmentWithManagedGitTools(current []string, overlay map[string]string, replaceIndexed bool, tools installedManagedGitTools) ([]string, error) {
	base := environmentMapFromSlice(current)
	managed := base[githubauth.CredentialBrokerURLEnv] != "" || base[githubauth.CredentialLeaseEnv] != ""
	config.DeactivateManagedGitTools(
		base,
		base[githubauth.CredentialCLIShimDirEnv],
		base[githubauth.CredentialCLIBashEnvEnv],
	)
	githubauth.RemoveManagedCredentialEnvironment(base)
	filtered, err := gitconfigenv.Filter(base, func(index int, entries []gitconfigenv.Entry) bool {
		return !githubauth.IsHostGitHubCredentialHelperEntry(entries[index].Key, entries[index].Value) &&
			!githubauth.IsManagedGitCredentialConfigEntry(index, entries, managed)
	})
	if err != nil {
		return nil, fmt.Errorf("remove generated Git credential helpers: %w", err)
	}
	if replaceIndexed {
		// A complete environment owns the entire indexed block, including an
		// empty block. Remove the previous block unconditionally so a logout or
		// policy change cannot retain stale generated entries.
		filtered, err = gitconfigenv.Filter(filtered, func(int, []gitconfigenv.Entry) bool { return false })
		if err != nil {
			return nil, fmt.Errorf("replace indexed Git configuration: %w", err)
		}
	}
	if len(filtered) == 0 && len(overlay) == 0 {
		return nil, nil
	}
	merged, err := gitconfigenv.Merge(filtered, overlay)
	if err != nil {
		return nil, err
	}
	activateManagedGitToolsForCurrentAuthorization(merged, tools)
	if merged[githubauth.CredentialCLIShimDirEnv] == "" && (merged[githubauth.CredentialScratchDeniedEnv] == "1" || githubauth.HasScratchCLIScope(merged)) {
		return nil, fmt.Errorf("managed workspace GitHub CLI is unavailable: restart agentctl")
	}
	keys := make([]string, 0, len(merged))
	for key := range merged {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make([]string, 0, len(keys))
	for _, key := range keys {
		result = append(result, key+"="+merged[key])
	}
	return result, nil
}

func activateManagedGitToolsForCurrentAuthorization(env map[string]string, tools installedManagedGitTools) {
	if env[githubauth.CredentialScratchDeniedEnv] != "1" && (env[githubauth.CredentialBrokerURLEnv] == "" || env[githubauth.CredentialLeaseEnv] == "") {
		return
	}
	if env[githubauth.CredentialHelperPathEnv] == "" {
		env[githubauth.CredentialHelperPathEnv] = tools.helperPath
	}
	shimDir := tools.shimDir
	if shimDir == "" {
		shimDir = env[githubauth.CredentialCLIShimDirEnv]
	}
	bashEnv := tools.bashEnv
	if bashEnv == "" {
		bashEnv = env[githubauth.CredentialCLIBashEnvEnv]
	}
	// Incoming snapshots can already carry managed PATH and BASH_ENV entries.
	// Unwrap those owned entries before rebuilding the active environment.
	config.DeactivateManagedGitTools(env, shimDir, bashEnv)
	config.ActivateManagedGitTools(env, shimDir, bashEnv)
}

func environmentMapFromSlice(env []string) map[string]string {
	result := make(map[string]string, len(env))
	for _, entry := range env {
		eq := strings.IndexByte(entry, '=')
		if eq <= 0 {
			continue
		}
		result[entry[:eq]] = entry[eq+1:]
	}
	return result
}

// createAdapter creates the appropriate protocol adapter based on configuration.
// This should be called before starting the process so PrepareEnvironment can run.
func (m *Manager) createAdapter() error {
	protocol := m.cfg.Protocol
	if protocol == "" {
		return fmt.Errorf("protocol not specified in configuration")
	}

	m.logger.Debug("creating adapter", zap.String("protocol", string(protocol)))
	adpt, err := adapter.NewAdapter(protocol, m.adapterCfg, m.logger)
	if err != nil {
		return fmt.Errorf("failed to create adapter: %w", err)
	}
	if setter, ok := adpt.(adapter.MCPAttachmentEventPersisterSetter); ok {
		setter.SetMCPAttachmentEventPersister(m.persistDeliveryEvent)
	}
	if setter, ok := adpt.(adapter.OpenCodePluginContextObserverSetter); ok {
		setter.SetOpenCodePluginContextObserver(func() {
			if m.GetAdapter() == adpt {
				m.syncOpenCodePluginClaims(adpt)
			}
		})
	}

	// Set stderr provider if the adapter implements the optional StderrProviderSetter interface
	if setter, ok := adpt.(adapter.StderrProviderSetter); ok {
		setter.SetStderrProvider(m)
	}
	if consumer, ok := adpt.(adapter.StderrLineConsumer); ok {
		m.stderrConsumer = consumer
	} else {
		m.stderrConsumer = nil
	}
	if sanitizer, ok := adpt.(adapter.StderrLineSanitizer); ok {
		m.stderrSanitizer = sanitizer
	} else {
		m.stderrSanitizer = nil
	}

	// Set the permission handler
	adpt.SetPermissionHandler(m.handlePermissionRequest)
	if setter, ok := adpt.(adapter.UserInputRequestHandlerSetter); ok {
		setter.SetUserInputRequestHandler(m.providerUserInputHandler())
	}

	m.mu.Lock()
	m.adapter = adpt
	m.mu.Unlock()
	return nil
}

// forwardUpdates forwards updates from the adapter to the manager's channel.
func (m *Manager) forwardUpdates(agentAdapter adapter.AgentAdapter, stopCh <-chan struct{}) {
	defer m.wg.Done()
	defer m.closeDeliveryEventWriter()

	updatesCh := agentAdapter.Updates()
	var suppressedSubmissionID string
	suppressOrdinaryOutput := false
	fenceUncertifiable := false
	var pending *adapter.AgentEvent
	var request *publicationRequest
	var segments publicationSegments
	var remaining int
	for {
		var update adapter.AgentEvent
		var ok bool
		if pending != nil {
			update, ok = *pending, true
			pending = nil
		} else if request != nil {
			if remaining == 0 {
				if m.commitPublication(*request, suppressOrdinaryOutput) {
					segments.split(request.event)
				}
				request = nil
				continue
			}
			remaining--
			update, ok = <-updatesCh
			if ok {
				m.recordAdapterStage()
			}
		} else {
			select {
			case req := <-m.publications:
				request = &req
				remaining = len(updatesCh)
				continue
			case update, ok = <-updatesCh:
				if ok {
					m.recordAdapterStage()
				}
			case <-stopCh:
				var fenceErr error
				if fenceUncertifiable || suppressOrdinaryOutput {
					fenceErr = errDeliveryFenceUncertified
				}
				m.drainSegmentedUpdates(updatesCh, fenceErr, &segments)
				return
			}
		}
		if !ok {
			return
		}
		if update.DeliveryFence != nil {
			var certifyErr error
			if fenceUncertifiable || suppressOrdinaryOutput {
				certifyErr = errDeliveryFenceUncertified
			}
			update.DeliveryFence(certifyErr)
			continue
		}
		m.prepareProviderEvent(&update)
		update.DeliverySubmissionID = m.deliverySubmissionIDForEvent(update)
		if m.RichOutputEnabled() {
			segments.apply(&update)
		}
		m.syncOpenCodePluginClaims(agentAdapter)
		if suppressOrdinaryOutput && !isTerminalDeliveryEvent(update) {
			if update.DeliverySubmissionID == "" || update.DeliverySubmissionID == suppressedSubmissionID {
				continue
			}
		}
		persisted := update
		var err error
		if !isCommittedMCPAttachmentEvent(update) {
			persisted, err = m.persistDeliveryEvent(update)
		}
		if err != nil {
			m.logger.Error("failed to commit durable delivery event", zap.Error(err))
			// Capture the failure before cancellation, then keep the sole
			// adapter consumer alive through a bounded drain so an actual
			// terminal can still settle the retained submission.
			suppressedSubmissionID = update.DeliverySubmissionID
			suppressOrdinaryOutput = true
			fenceUncertifiable = true
			m.cancelDeliveryAfterStorageFailure(
				update.DeliverySubmissionID, streams.DeliveryStorageDiagnosticFromError(err),
			)
			rejectPendingPublication(&request, &remaining)
			cont, terminalCommitted, carried := m.drainAfterDeliveryFailure(updatesCh, stopCh, suppressedSubmissionID)
			if !cont {
				return
			}
			if terminalCommitted {
				suppressedSubmissionID = ""
				suppressOrdinaryOutput = false
			}
			pending = carried
			continue
		}
		if suppressOrdinaryOutput && (isTerminalDeliveryEvent(persisted) &&
			persisted.DeliverySubmissionID == suppressedSubmissionID ||
			persisted.DeliverySubmissionID != "" && persisted.DeliverySubmissionID != suppressedSubmissionID) {
			suppressedSubmissionID = ""
			suppressOrdinaryOutput = false
		}
		update = persisted
		if update.Type == "" {
			continue
		}
		m.postedMessages.observe(update)
		m.recordTerminalOutcome(&update)
		if update.DeliverySequence > 0 && m.deliveryJournalAvailable() {
			m.signalDeliveryWakeup()
			continue
		}
		select {
		case m.updatesCh <- update:
		case <-stopCh:
			return
		}
	}
}

func (m *Manager) drainDeliveryUpdates(updates <-chan adapter.AgentEvent, fenceErr error) {
	m.drainSegmentedUpdates(updates, fenceErr, &publicationSegments{})
}

func (m *Manager) drainSegmentedUpdates(updates <-chan adapter.AgentEvent, fenceErr error, segments *publicationSegments) {
	for {
		select {
		case update, ok := <-updates:
			if !ok {
				return
			}
			m.recordAdapterStage()
			if update.DeliveryFence != nil {
				update.DeliveryFence(fenceErr)
				continue
			}
			m.prepareProviderEvent(&update)
			update.DeliverySubmissionID = m.deliverySubmissionIDForEvent(update)
			segments.apply(&update)
			persisted, err := m.persistDeliveryEvent(update)
			if err != nil {
				return
			}
			m.recordTerminalOutcome(&persisted)
			m.signalDeliveryWakeup()
		default:
			return
		}
	}
}

func (m *Manager) closeDeliveryEventWriter() {
	m.deliveryJournalMu.RLock()
	writer := m.deliveryWriter
	m.deliveryJournalMu.RUnlock()
	if writer != nil {
		writer.close()
	}
}

// persistDeliveryEvent establishes the journal commit-before-publish barrier.
// The normalized event is kept as an opaque payload here; backend projection
// remains the owner of canonical task messages and workflow effects.
func (m *Manager) persistDeliveryEvent(update adapter.AgentEvent) (adapter.AgentEvent, error) {
	return m.persistDeliveryEventContext(context.Background(), update)
}

// persistDeliveryEventContext is the cancellable variant used by the plugin
// ingress. A cancelled caller receives an error and no acknowledgement even if
// the writer later commits the queued observation.
func (m *Manager) persistDeliveryEventContext(ctx context.Context, update adapter.AgentEvent) (adapter.AgentEvent, error) {
	if connectionScopedStartupControlEvent(update) {
		return update, nil
	}
	if m.suppressProviderReplacementTerminal(update) {
		return adapter.AgentEvent{}, nil
	}
	deliveryJournal, eventLimit, configured, writer := m.deliveryWriteState()
	if eventLimit <= 0 {
		eventLimit = deliverylimits.MaxEventBytes
	}
	update = prepareImageMessage(update, eventLimit)
	update = streams.PrepareToolEventWithLimit(update, deliverylimits.DisplayBudgetFor(eventLimit))
	if !configured {
		return update, nil
	}
	if deliveryJournal == nil {
		_, err := m.DeliveryJournal()
		if err != nil {
			m.recordDeliveryWriteFailure(err, update, eventLimit)
		}
		return update, err
	}
	if isTerminalDeliveryEvent(update) {
		// Classification and the commit that follows must not interleave with a
		// user cancellation. Otherwise a terminal classified as dispatching can
		// fail its sequence check after the cancellation commits its own terminal.
		if err := m.deliveryTerminal.acquire(ctx); err != nil {
			return update, err
		}
		defer m.deliveryTerminal.release()
	}
	update, drop := m.resolveCancelledPromptEnd(ctx, deliveryJournal, update)
	if drop {
		return adapter.AgentEvent{}, nil
	}
	if writer != nil {
		persisted, err := writer.persist(ctx, update)
		if err != nil {
			m.recordDeliveryWriteFailure(err, update, eventLimit)
		}
		return persisted, err
	}
	committed, err := m.persistDeliveryBatch(ctx, []adapter.AgentEvent{update})
	if err != nil {
		m.recordDeliveryWriteFailure(err, update, eventLimit)
		return update, err
	}
	return committed[0], nil
}

// deliveryWriteState snapshots the journal and ordered writer under one lock.
func (m *Manager) deliveryWriteState() (*journal.Journal, int64, bool, *deliveryEventWriter) {
	m.deliveryJournalMu.Lock()
	defer m.deliveryJournalMu.Unlock()
	configured := m.cfg != nil && m.cfg.DurableJournalPath != ""
	deliveryJournal := m.deliveryJournal
	eventLimit := m.deliveryLimit
	if eventLimit <= 0 && deliveryJournal != nil && m.deliveryJournalErr == nil {
		eventLimit = deliveryJournal.MaxEventBytes()
	}
	if configured && deliveryJournal != nil && m.deliveryJournalErr == nil && (m.deliveryWriter == nil ||
		(m.deliveryWriter.ctx.Err() != nil && (m.Status() == StatusRunning || m.Status() == StatusStarting))) {
		m.deliveryWriter = newDeliveryEventWriter(m)
	}
	return deliveryJournal, eventLimit, configured, m.deliveryWriter
}

func (m *Manager) persistDeliveryBatchRaw(ctx context.Context, updates []adapter.AgentEvent) ([]adapter.AgentEvent, error) {
	m.deliveryJournalMu.RLock()
	configured := m.cfg != nil && m.cfg.DurableJournalPath != ""
	deliveryJournal := m.deliveryJournal
	deliveryJournalErr := m.deliveryJournalErr
	m.deliveryJournalMu.RUnlock()
	if !configured {
		return updates, nil
	}
	if deliveryJournal == nil {
		if deliveryJournalErr != nil {
			return updates, deliveryJournalErr
		}
		return updates, journal.ErrJournalCorrupt
	}
	events := make([]journal.Event, len(updates))
	for i, update := range updates {
		if update.Type == adapter.EventTypeComplete || update.Type == adapter.EventTypeError {
			update = m.applyTerminalStamp(update)
			updates[i] = update
		}
		payload, err := json.Marshal(update)
		if err != nil {
			return updates, err
		}
		sessionID := ""
		if m.cfg != nil {
			sessionID = m.cfg.SessionID
		}
		if sessionID == "" {
			sessionID = update.SessionID
		}
		streamID := m.DeliveryStreamID()
		incarnationID := streamID
		harnessGeneration := m.DeliveryHarnessGeneration()
		if m.DeliveryIncarnationID() != "" {
			incarnationID = m.DeliveryIncarnationID()
		}
		if streamID == "" {
			return updates, fmt.Errorf("durable delivery stream identity is missing")
		}
		if sessionID == "" {
			sessionID = streamID
		}
		submissionID := update.DeliverySubmissionID
		if submissionID == "" && update.DeliveryEventID == "" {
			submissionID = m.deliverySubmissionIDForEvent(update)
		}
		events[i] = journal.Event{
			SessionID:         sessionID,
			IncarnationID:     incarnationID,
			HarnessGeneration: harnessGeneration,
			StreamID:          streamID,
			SubmissionID:      submissionID,
			Identity:          update.DeliveryEventID,
			OperationID:       update.OperationID,
			Type:              update.Type,
			Payload:           payload,
			Terminal:          update.Type == adapter.EventTypeComplete || update.Type == adapter.EventTypeError,
		}
	}
	committed, err := m.appendDeliveryWithRecovery(ctx, deliveryJournal, events)
	if err != nil {
		return updates, err
	}
	for i := range updates {
		updates[i].DeliveryStreamID = committed[i].StreamID
		updates[i].DeliveryIncarnationID = committed[i].IncarnationID
		updates[i].DeliveryHarnessGeneration = committed[i].HarnessGeneration
		updates[i].DeliverySequence = committed[i].Sequence
		updates[i].DeliverySubmissionID = committed[i].SubmissionID
	}
	m.signalDeliveryWakeup()
	return updates, nil
}

func connectionScopedStartupControlEvent(event adapter.AgentEvent) bool {
	if event.SessionID != "" || event.DeliveryStreamID != "" || event.DeliveryIncarnationID != "" ||
		event.DeliveryHarnessGeneration != 0 || event.DeliverySequence != 0 {
		return false
	}
	switch event.Type {
	case streams.EventTypeAgentCapabilities, streams.EventTypeAuthRequired:
		return true
	default:
		return false
	}
}

func isCommittedMCPAttachmentEvent(event adapter.AgentEvent) bool {
	return event.Type == streams.EventTypeMCPAttachment && event.DeliveryStreamID != "" && event.DeliverySequence > 0
}

// GetUpdates returns the channel for agent event notifications
func (m *Manager) GetUpdates() <-chan adapter.AgentEvent {
	return m.updatesCh
}

// SendErrorEvent sends an error event on the updates channel so the
// lifecycle manager (and ultimately the UI) learns about the failure.
func (m *Manager) SendErrorEvent(errorMessage string, promptGeneration uint64) {
	m.SendErrorEventWithProviderError(errorMessage, promptGeneration, nil)
}

// SendErrorEventWithProviderError sends an error event with optional safe
// provider details. The details are already normalized by the adapter and are
// never populated from the manager's raw stderr ring.
//
// This is a COVERED site (AC-EXECUTORS-SURVIVAL-001.5/.6): the agent ERROR
// event must park on a full channel rather than being dropped, since it is
// one of the events most likely to matter across a detached gap.
func (m *Manager) SendErrorEventWithProviderError(
	errorMessage string,
	promptGeneration uint64,
	providerError *streams.ProviderError,
	storage ...*streams.DeliveryStorageDiagnostic,
) {
	m.SendErrorEventWithUsage(errorMessage, promptGeneration, providerError, nil, storage...)
}

// SendErrorEventWithUsage sends a prompt failure with optional provider usage.
// The usage payload is persisted with the failure so it keeps the same ordered
// delivery guarantees as the terminal event.
func (m *Manager) SendErrorEventWithUsage(
	errorMessage string,
	promptGeneration uint64,
	providerError *streams.ProviderError,
	usage *streams.PromptUsage,
	storage ...*streams.DeliveryStorageDiagnostic,
) {
	if adpt := m.GetAdapter(); adpt != nil {
		m.syncOpenCodePluginClaims(adpt)
	}
	event := adapter.AgentEvent{
		Type:             adapter.EventTypeError,
		Error:            errorMessage,
		PromptGeneration: promptGeneration,
		ProviderError:    providerError,
		Usage:            usage,
	}
	if len(storage) > 0 && storage[0] != nil {
		event.Storage = storage[0]
	}
	if persisted, err := m.persistDeliveryEvent(event); err != nil {
		m.logger.Error("failed to commit durable error event", zap.Error(err))
		return
	} else {
		event = persisted
	}
	m.sendUpdateBlocking(event)
}

// PublishMCPAttachment forwards safe MCP attachment evidence through the
// existing agent update stream. Diagnostics are best effort: an overloaded
// consumer must never delay the agent process or create a second stream.
func (m *Manager) PublishMCPAttachment(evidence streams.MCPAttachmentEvidence) {
	m.publishMCPAttachmentEvent(adapter.AgentEvent{
		Type:          streams.EventTypeMCPAttachment,
		MCPAttachment: &evidence,
	},
		"failed to commit durable MCP attachment event",
		"adapter updates channel full, dropping MCP attachment evidence",
		"updates channel full, dropping MCP attachment evidence",
		zap.String("attempt_id", evidence.AttemptID),
		zap.String("server_name", evidence.ServerName),
		zap.String("kind", string(evidence.Kind)),
	)
}

func (m *Manager) publishMCPAttachmentEvent(
	event adapter.AgentEvent,
	commitFailureMessage string,
	adapterDropMessage string,
	fallbackDropMessage string,
	fields ...zap.Field,
) {
	if publisher := m.mcpAttachmentEventPublisher(); publisher != nil {
		queued, err := publisher.TryPublishMCPAttachmentEvent(event, m.persistDeliveryEvent)
		if err != nil {
			m.logMCPAttachmentCommitError(commitFailureMessage, err)
		} else if !queued {
			m.logger.Warn(adapterDropMessage, fields...)
		}
		return
	}
	if persisted, err := m.persistDeliveryEvent(event); err != nil {
		m.logMCPAttachmentCommitError(commitFailureMessage, err)
		return
	} else {
		event = persisted
	}
	if m.sendUpdateNonBlockingRecorded(event) {
		return
	} else {
		m.logger.Warn(fallbackDropMessage, fields...)
	}
}

// PublishMCPAttachmentAttempt starts an attachment-evidence timeline through
// the existing non-blocking agent update stream.
func (m *Manager) PublishMCPAttachmentAttempt(attempt streams.MCPAttachmentAttempt) {
	m.publishMCPAttachmentEvent(adapter.AgentEvent{
		Type:                 streams.EventTypeMCPAttachment,
		MCPAttachmentAttempt: &attempt,
	},
		"failed to commit durable MCP attachment attempt",
		"adapter updates channel full, dropping MCP attachment attempt",
		"updates channel full, dropping MCP attachment attempt",
		zap.String("attempt_id", attempt.AttemptID),
	)
}

func (m *Manager) mcpAttachmentEventPublisher() adapter.MCPAttachmentEventPublisher {
	if m.stopInProgress.Load() > 0 {
		return nil
	}
	if status, ok := m.status.Load().(Status); ok && (status == StatusStopping || status == StatusStopped) {
		return nil
	}
	publisher, _ := m.GetAdapter().(adapter.MCPAttachmentEventPublisher)
	return publisher
}

// GetAdapter returns the protocol adapter
func (m *Manager) GetAdapter() adapter.AgentAdapter {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.adapter
}

// GetAdapterForGeneration validates and captures the adapter while startup is
// serialized, so a stale request cannot select a replacement process adapter.
func (m *Manager) GetAdapterForGeneration(generation uint64) (adapter.AgentAdapter, bool) {
	m.startMu.Lock()
	defer m.startMu.Unlock()
	if generation != 0 && generation != m.ProcessGeneration() {
		return nil, false
	}
	return m.GetAdapter(), true
}

// GetSessionID returns the current session ID from the adapter.
// The adapter is the single source of truth for session ID.
func (m *Manager) GetSessionID() string {
	m.mu.RLock()
	a := m.adapter
	m.mu.RUnlock()

	if a != nil {
		return a.GetSessionID()
	}
	return ""
}

// CopilotNativeSessionEventsActive reports the live adapter's actual vendor
// subscription state. An older adapter omits the optional method.
func (m *Manager) CopilotNativeSessionEventsActive() bool {
	m.mu.RLock()
	a := m.adapter
	m.mu.RUnlock()
	if a == nil {
		return false
	}
	reporter, ok := a.(interface{ CopilotNativeSessionEventsActive() bool })
	return ok && reporter.CopilotNativeSessionEventsActive()
}

// Stop stops the agent process
func (m *Manager) Stop(ctx context.Context) error {
	return m.stop(ctx)
}

// StopAgentProcess stops only the agent subprocess. Workspace shells, VS Code,
// terminal sessions, and workspace processes remain owned by this manager.
func (m *Manager) StopAgentProcess(ctx context.Context) error {
	m.retireManagedRuntimeRepair()
	m.stopInProgress.Add(1)
	defer m.stopInProgress.Add(-1)
	defer m.closeOpenCodePlugin(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stopAgentProcessLocked(ctx, nil, false, m.processExitGrace(ctx))
}

// StopForTeardown permanently closes process admission and drains prior owners
// before stopping every process owned by the manager.
func (m *Manager) StopForTeardown(ctx context.Context) error {
	stages := newTeardownStages()
	m.StopOfflineBudget()
	m.CloseAdmission()
	passthroughErr := m.passthrough.StopAll(ctx)
	passthroughErr = errors.Join(passthroughErr, m.cleanupPassthroughFiles(ctx))
	previewErr := m.CloseWorkspacePreview(ctx)
	if err := m.WaitForAdmission(ctx); err != nil {
		// Close durable storage even when an owner misses the drain deadline.
		// Late readers then fail with a typed closed-journal error, and cannot
		// mistake shutdown for an empty successful replay.
		return errors.Join(previewErr, fmt.Errorf("wait for process admission to drain: %w", err), m.closeDeliveryJournal())
	}
	m.journalReclaim.wg.Wait()
	stages.mark("admission_drain")
	stopErr := m.stop(ctx)
	stages.mark("runtime_stop")
	if stopErr == nil {
		m.restorePiProject(ctx)
	}
	stages.mark("project_restore")
	preparedErr := m.closePreparedRuntimeOwnersAfterTeardown()
	stages.mark("prepared_owner_cleanup")
	instanceCleanupErr := m.closeInstanceCleanupHooks()
	stages.mark("instance_hooks")
	journalErr := m.closeDeliveryJournal()
	stages.mark("journal_close")
	stages.report(m.logger, "instance teardown stages")
	return errors.Join(passthroughErr, previewErr, stopErr, preparedErr, instanceCleanupErr, journalErr)
}

// RegisterInstanceCleanupHook attaches resources whose lifetime is bounded by
// this agentctl instance rather than by an individual HTTP request.
func (m *Manager) RegisterInstanceCleanupHook(cleanup func() error) error {
	if cleanup == nil {
		return errors.New("instance cleanup hook is required")
	}
	m.admissionMu.Lock()
	defer m.admissionMu.Unlock()
	if m.stopping {
		return ErrManagerStopping
	}
	m.instanceCleanupHooks = append(m.instanceCleanupHooks, cleanup)
	return nil
}

func (m *Manager) closeInstanceCleanupHooks() error {
	m.admissionMu.Lock()
	hooks := m.instanceCleanupHooks
	m.instanceCleanupHooks = nil
	m.admissionMu.Unlock()
	var closeErrors []error
	var retained []func() error
	for _, cleanup := range hooks {
		if err := cleanup(); err != nil {
			closeErrors = append(closeErrors, err)
			retained = append(retained, cleanup)
		}
	}
	if len(retained) != 0 {
		m.admissionMu.Lock()
		m.instanceCleanupHooks = append(m.instanceCleanupHooks, retained...)
		m.admissionMu.Unlock()
	}
	return errors.Join(closeErrors...)
}

func (m *Manager) closePreparedRuntimeOwnersAfterTeardown() error {
	if m.providerCleanupPending() {
		return errors.New("retain private managed runtime while process descendants remain owned")
	}
	if m.cmd != nil && m.cmd.Process != nil && m.processGroupAlive(m.cmd.Process.Pid) {
		return errors.New("retain private managed runtime while process descendants remain live")
	}
	m.startMu.Lock()
	defer m.startMu.Unlock()
	if m.repairPublicationTimer != nil {
		m.repairPublicationTimer.Stop()
		m.repairPublicationTimer = nil
	}
	var closeErrors []error
	if m.preparedRuntime != nil {
		if err := m.preparedRuntime.Close(); err != nil {
			closeErrors = append(closeErrors, err)
		} else {
			m.preparedRuntime = nil
		}
	}
	retained := m.retainedPreparedRuntimes[:0]
	for _, prepared := range m.retainedPreparedRuntimes {
		if err := prepared.Close(); err != nil {
			closeErrors = append(closeErrors, err)
			retained = append(retained, prepared)
		}
	}
	m.retainedPreparedRuntimes = retained
	return errors.Join(closeErrors...)
}

func (m *Manager) closeDeliveryJournal() error {
	if m == nil {
		return nil
	}
	m.deliveryJournalClose.Do(func() {
		m.deliveryJournalMu.Lock()
		m.deliveryJournalErr = journal.ErrJournalClosed
		writer := m.deliveryWriter
		m.deliveryJournalMu.Unlock()
		if writer != nil {
			writer.close()
		}
		m.deliveryJournalMu.Lock()
		defer m.deliveryJournalMu.Unlock()
		if m.deliveryJournal == nil {
			return
		}
		m.deliveryJournalCloseErr = m.deliveryJournal.Close()
		m.deliveryJournal = nil
		m.deliveryJournalErr = journal.ErrJournalClosed
		if m.deliveryJournalCloseErr != nil {
			m.deliveryJournalErr = errors.Join(journal.ErrJournalClosed, m.deliveryJournalCloseErr)
		}
	})
	return m.deliveryJournalCloseErr
}

func (m *Manager) stop(ctx context.Context) error {
	m.retireManagedRuntimeRepair()
	return m.stopWithWorkspace(ctx, true)
}

func (m *Manager) agentPID() int {
	if m.cmd == nil || m.cmd.Process == nil {
		return 0
	}
	return m.cmd.Process.Pid
}

// AgentPID returns the running agent subprocess's PID, or 0 if no process is
// running. Exposed for the background-workload liveness probe (spec
// docs/specs/disambiguate-waiting/spec.md), which walks this PID's
// transitive descendant set.
func (m *Manager) AgentPID() int {
	return m.agentPID()
}

func (m *Manager) agentProtocol() string {
	if m.cfg == nil {
		return ""
	}
	return string(m.cfg.Protocol)
}

// stopShellAndProcesses stops the shell session, VS Code, and workspace processes.
func (m *Manager) stopShellAndProcesses(ctx context.Context) error {
	var errs []error
	// Stop VS Code server if running
	m.logger.Debug("stopping vscode server")
	if err := m.StopVscode(ctx); err != nil {
		m.logger.Debug("failed to stop vscode server", zap.Error(err))
		errs = append(errs, err)
	}
	m.logger.Debug("vscode server stopped")

	m.logger.Debug("stopping shell session")
	if session := m.shell.Load(); session != nil {
		if err := session.Stop(); err != nil {
			m.logger.Debug("failed to stop shell session", zap.Error(err))
			errs = append(errs, err)
		} else {
			m.shell.CompareAndSwap(session, nil)
		}
	}
	m.logger.Debug("shell session stopped")

	m.logger.Debug("stopping terminal shells")
	if m.shellMgr != nil {
		if err := m.shellMgr.StopAll(); err != nil {
			m.logger.Debug("failed to stop terminal shells", zap.Error(err))
			errs = append(errs, err)
		}
	}
	m.logger.Debug("terminal shells stopped")

	// Stop all running workspace processes (dev server, setup, cleanup, custom).
	m.logger.Debug("stopping workspace processes")
	if m.processRunner != nil {
		if err := m.processRunner.StopAllAndWait(ctx); err != nil {
			m.logger.Debug("failed to stop workspace processes", zap.Error(err))
			errs = append(errs, err)
		}
	}
	m.logger.Debug("workspace processes stopped")
	return errors.Join(errs...)
}

// closeAdapterAndStdin closes the protocol adapter, the stop channel, and stdin.
// Adapter.Close and stdin.Close are idempotent, so they run unconditionally —
// that matters after a Start that failed once an adapter had already been
// created. close(stopCh) is not idempotent and is guarded instead.
//
// It reports whether this call closed stopCh, i.e. whether goroutines were just
// released and still need draining.
func (m *Manager) closeAdapterAndStdin() bool {
	if stopping := m.shutdownIntent.Load(); stopping != nil {
		stopping.Store(true)
	}
	m.logger.Debug("closing adapter")
	if m.adapter != nil {
		if err := m.adapter.Close(); err != nil {
			m.logger.Debug("failed to close adapter", zap.Error(err))
		}
	}
	m.logger.Debug("adapter closed")

	closedStopCh := false
	if m.stopCh != nil && m.stopChClosed.CompareAndSwap(false, true) {
		close(m.stopCh)
		closedStopCh = true
	}
	m.logger.Debug("stop channel closed", zap.Bool("closed_now", closedStopCh))

	// Close stdin to signal EOF to agent
	m.logger.Debug("closing stdin")
	if m.stdin != nil {
		if err := m.stdin.Close(); err != nil {
			m.logger.Debug("failed to close stdin", zap.Error(err))
		}
	}
	m.logger.Debug("stdin closed")
	return closedStopCh
}

// finishPreviousLifecycle completes a teardown the previous lifecycle never ran
// before Start replaces stopCh, doneCh and the adapter.
//
// Start accepts StatusStopped and StatusError, so it can be reached after the
// agent process exited on its own without an intervening Stop. In that case the
// previous forwardUpdates is still waiting on the old stopCh and the previous
// adapter's update worker is still live; reassigning the fields would strand
// both permanently.
func (m *Manager) finishPreviousLifecycle(ctx context.Context) {
	m.closeOpenCodePlugin(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.closeAdapterAndStdin() {
		return
	}
	m.logger.Info("draining previous agent lifecycle before restart")
	m.drainAfterLateTeardown(ctx)
}

// drainAfterLateTeardown waits for the manager's goroutines to finish after a
// teardown that ran later than the process exit. Unlike waitForProcessExit it
// never signals a process group: the manager has already reported StatusStopped,
// so m.cmd may hold a stale PID it no longer owns.
func (m *Manager) drainAfterLateTeardown(ctx context.Context) {
	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()
	if m.waitForManagerDone(ctx, done, m.processExitGrace(ctx)) {
		return
	}
	m.logger.Warn("manager goroutines still running after late adapter teardown")
}

// killProcessGroupIfRequired immediately kills the entire process group for
// agents (such as OpenCode) that are known not to exit when stdin is closed.
// Other adapters still get process-group cleanup in waitForProcessExit after
// their graceful stdin-close path has had a chance to finish.
func (m *Manager) killProcessGroupIfRequired() {
	if m.adapter == nil || !m.adapter.RequiresProcessKill() {
		return
	}
	if m.cmd == nil || m.cmd.Process == nil {
		return
	}
	// We kill the process group to ensure all child processes are killed too.
	// This is important because OpenCode spawns: npx -> sh -> node -> opencode binary
	pid := m.cmd.Process.Pid
	m.logger.Debug("agent process group SIGKILL requested",
		zap.Int("pgid", pid),
		zap.String("reason", "adapter_requires_process_kill"))
	if err := m.killProcessGroup(pid); err != nil {
		m.logger.Debug("failed to kill process group, trying single process", zap.Error(err))
		m.logger.Debug("agent process SIGKILL requested",
			zap.Int("pid", pid),
			zap.String("reason", "process_group_kill_failed"))
		if err := m.cmd.Process.Kill(); err != nil {
			m.logger.Warn("failed to kill process", zap.Error(err))
		}
	}
}

// waitForProcessExit waits for all goroutines to finish, force-killing on context timeout.
//
// On timeout the entire process group is killed (not just the leader) so that
// child processes — most importantly MCP servers spawned by the agent — don't
// re-parent to init and leak. setAgentProcGroup at command-build time puts the
// agent in its own pgid; here we deliver SIGKILL to that pgid. If the command
// leader exits before its descendants do, we still terminate the remaining
// process group before reporting shutdown complete. Falls back to a
// single-process kill only if the process-group call fails.
func (m *Manager) waitForProcessExit(ctx context.Context) error {
	return m.waitForProcessExitWithGrace(ctx, m.processExitGrace(ctx))
}

func (m *Manager) waitForProcessExitWithGrace(ctx context.Context, exitGrace time.Duration) error {
	m.logger.Debug("waiting for process to exit")
	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()

	pid := 0
	if m.cmd != nil && m.cmd.Process != nil {
		pid = m.cmd.Process.Pid
	}

	if m.waitForManagerDone(ctx, done, exitGrace) {
		m.logger.Info("agent process stopped gracefully")
		return m.reapRemainingProcessGroup(ctx, pid)
	}
	if pid == 0 {
		return fmt.Errorf("agent process goroutines were not reaped")
	}
	if ctx.Err() != nil {
		m.logger.Warn("force killing agent process group", zap.Int("pgid", pid))
		return m.forceKillProcessGroupAndWait(done, pid)
	}

	m.logger.Warn("agent process did not exit after graceful wait; terminating process group",
		zap.Int("pgid", pid),
		zap.Duration("grace", exitGrace))
	m.logger.Debug("agent process group SIGTERM requested",
		zap.Int("pgid", pid),
		zap.String("reason", "graceful_wait_expired"),
		zap.Duration("grace", exitGrace))
	if err := m.terminateProcessGroup(pid); err != nil {
		if !isProcessGroupMissing(err) {
			m.logger.Warn("failed to terminate agent process group, force killing",
				zap.Int("pgid", pid),
				zap.Error(err))
			return m.forceKillProcessGroupAndWait(done, pid)
		}
		return m.waitForMissingGroupCleanup(ctx, done, pid)
	}
	if m.waitForManagerDone(ctx, done, processGroupTerminateGrace) {
		m.logger.Info("agent process stopped after process group termination",
			zap.Int("pgid", pid))
		return m.reapRemainingProcessGroup(ctx, pid)
	}
	m.logger.Warn("agent process did not stop after termination; force killing process group",
		zap.Int("pgid", pid))
	return m.forceKillProcessGroupAndWait(done, pid)
}

// processExitGrace returns the initial graceful wait before process-group
// termination. Adapters that declare RequiresProcessKill are known not to exit
// from stdin close, so they keep the short legacy wait. Normal adapters get the
// caller's remaining deadline during backend shutdown, or processDefaultExitGrace
// when the caller did not provide one.
func (m *Manager) processExitGrace(ctx context.Context) time.Duration {
	if m.adapter != nil && m.adapter.RequiresProcessKill() {
		return processKillRequiredExitGrace
	}
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining > 0 {
			return remaining
		}
		return 0
	}
	return processDefaultExitGrace
}

func waitForManagerDone(ctx context.Context, done <-chan struct{}, timeout time.Duration) bool {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-ctx.Done():
		return false
	case <-timer.C:
		return false
	}
}

func (m *Manager) reapRemainingProcessGroup(ctx context.Context, pid int) error {
	if err, owned := m.reapMainProcessLifecycle(); owned {
		return err
	}
	if pid == 0 || !m.processGroupAlive(pid) {
		return nil
	}

	m.logger.Warn("agent process group still alive after leader exit; terminating",
		zap.Int("pgid", pid))
	m.logger.Debug("agent process group SIGTERM requested",
		zap.Int("pgid", pid),
		zap.String("reason", "leader_exited_with_live_descendants"))
	if err := m.terminateProcessGroup(pid); err != nil {
		if isProcessGroupMissing(err) {
			return nil
		}
		m.logger.Warn("failed to terminate agent process group, force killing",
			zap.Int("pgid", pid),
			zap.Error(err))
		return m.forceKillProcessGroupAndWait(nil, pid)
	}

	waitCtx, cancel := context.WithTimeout(ctx, processGroupTerminateGrace)
	defer cancel()
	if m.waitForProcessGroupExit(waitCtx, pid) {
		m.logger.Info("agent process group stopped after termination",
			zap.Int("pgid", pid))
		return nil
	}

	m.logger.Warn("agent process group did not stop after termination; force killing",
		zap.Int("pgid", pid))
	return m.forceKillProcessGroupAndWait(nil, pid)
}

func (m *Manager) reapMainProcessLifecycle() (error, bool) {
	m.processLifecycleMu.Lock()
	defer m.processLifecycleMu.Unlock()
	if !ownsProcessLifecycle(m.processLifecycle) {
		return nil, false
	}
	if err := reapProcessLifecycle(m.processLifecycle); err != nil {
		return err, true
	}
	m.processLifecycle = processLifecycleHandle{}
	return nil, true
}

func (m *Manager) forceKillProcessGroup(pid int) {
	m.logger.Debug("agent process group SIGKILL requested",
		zap.Int("pgid", pid),
		zap.String("reason", "force_kill"))
	if err := m.killProcessGroup(pid); err != nil {
		if isProcessGroupMissing(err) {
			return
		}
		if m.cmd != nil && m.cmd.Process != nil {
			m.logger.Warn("failed to kill agent process group, falling back to single-process kill",
				zap.Error(err))
			m.logger.Debug("agent process SIGKILL requested",
				zap.Int("pid", m.cmd.Process.Pid),
				zap.String("reason", "process_group_kill_failed"))
			if err := m.cmd.Process.Kill(); err != nil {
				m.logger.Warn("failed to kill agent process", zap.Error(err))
			}
			return
		}
		m.logger.Warn("failed to kill agent process group", zap.Error(err))
	}
}

func (m *Manager) forceKillProcessGroupAndWait(done <-chan struct{}, pid int) error {
	m.forceKillProcessGroup(pid)

	waitCtx, cancel := context.WithTimeout(context.Background(), processGroupTerminateGrace)
	defer cancel()
	managerDone := done == nil || m.waitForManagerDone(waitCtx, done, processGroupTerminateGrace)
	groupDone := m.waitForProcessGroupExit(waitCtx, pid)
	if managerDone && groupDone {
		m.logger.Info("agent process stopped after force kill",
			zap.Int("pgid", pid))
		return nil
	}
	var errs []error
	if !managerDone {
		errs = append(errs, fmt.Errorf("agent process goroutines were not reaped after force kill"))
	}
	if !groupDone {
		errs = append(errs, fmt.Errorf("agent process group %d remains alive after force kill", pid))
	}
	return errors.Join(errs...)
}

// waitForMissingGroupCleanup waits within the shared process-group termination
// grace for already-pending local cleanup observations after termination
// reported the group missing. It never signals the vanished group again.
func (m *Manager) waitForMissingGroupCleanup(ctx context.Context, done <-chan struct{}, pid int) error {
	if m.mainCleanupObservationsComplete(done, pid) {
		return m.finishMissingGroupCleanup()
	}
	waitCtx, cancel := context.WithTimeout(ctx, processGroupTerminateGrace)
	defer cancel()
	backoff := shutdownObservationInitialBackoff
	for {
		notified := waitForShutdownObservation(waitCtx, done, backoff)
		if m.mainCleanupObservationsComplete(done, pid) {
			return m.finishMissingGroupCleanup()
		}
		if waitCtx.Err() != nil {
			return m.mainCleanupObservationError(done, pid)
		}
		if !notified {
			backoff = min(backoff*2, shutdownObservationMaxBackoff)
		}
	}
}

func (m *Manager) finishMissingGroupCleanup() error {
	if err, owned := m.reapMainProcessLifecycle(); owned {
		return err
	}
	return nil
}

func (m *Manager) mainCleanupObservationsComplete(done <-chan struct{}, pid int) bool {
	workersDone := true
	if done != nil {
		select {
		case <-done:
		default:
			workersDone = false
		}
	}
	groupGone := pid == 0 || !m.processGroupAlive(pid)
	return workersDone && groupGone
}

func (m *Manager) mainCleanupObservationError(done <-chan struct{}, pid int) error {
	var errs []error
	if done != nil {
		select {
		case <-done:
		default:
			errs = append(errs, fmt.Errorf("agent process goroutines were not reaped"))
		}
	}
	if pid != 0 && m.processGroupAlive(pid) {
		errs = append(errs, fmt.Errorf("agent process group %d remains alive", pid))
	}
	return errors.Join(errs...)
}

// waitForShutdownObservation waits for the next completion notification or
// poll interval. The boolean reports whether the completion channel fired.
func waitForShutdownObservation(ctx context.Context, done <-chan struct{}, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	var pendingDone <-chan struct{}
	if done != nil {
		select {
		case <-done:
		default:
			pendingDone = done
		}
	}
	select {
	case <-pendingDone:
		return true
	case <-timer.C:
		return false
	case <-ctx.Done():
		return false
	}
}

func (m *Manager) processGroupAlive(pid int) bool {
	if m.groupAliveFn != nil {
		return m.groupAliveFn(pid)
	}
	return processGroupAlive(pid)
}

func (m *Manager) waitForManagerDone(ctx context.Context, done <-chan struct{}, timeout time.Duration) bool {
	if m.managerWaitFn != nil {
		return m.managerWaitFn(ctx, done, timeout)
	}
	return waitForManagerDone(ctx, done, timeout)
}

func (m *Manager) terminateProcessGroup(pid int) error {
	if m.terminateGroupFn != nil {
		return m.terminateGroupFn(pid)
	}
	return terminateProcessGroup(pid)
}

func (m *Manager) killProcessGroup(pid int) error {
	if m.killGroupFn != nil {
		return m.killGroupFn(pid)
	}
	return killProcessGroup(pid)
}

func (m *Manager) waitForProcessGroupExit(ctx context.Context, pid int) bool {
	if m.waitGroupExitFn != nil {
		return m.waitGroupExitFn(ctx, pid)
	}
	if !m.processGroupAlive(pid) {
		return true
	}
	ticker := time.NewTicker(processGroupPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return !m.processGroupAlive(pid)
		case <-ticker.C:
			if !m.processGroupAlive(pid) {
				return true
			}
		}
	}
}

func waitForProcessGroupExit(ctx context.Context, pid int) bool {
	if !processGroupAlive(pid) {
		return true
	}
	ticker := time.NewTicker(processGroupPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return !processGroupAlive(pid)
		case <-ticker.C:
			if !processGroupAlive(pid) {
				return true
			}
		}
	}
}

type stderrReadResult struct {
	readErr   error
	sawOutput bool
}

// readStderr reads and logs stderr from the agent.
func (m *Manager) readStderr(stderrDone chan<- stderrReadResult) {
	defer m.wg.Done()

	scanner := bufio.NewScanner(m.stderr)
	result := stderrReadResult{}
	for scanner.Scan() {
		result.sawOutput = true
		rawLine := stripANSI(scanner.Text())
		m.appendManagedNPMRawDiagnostic(rawLine)
		if m.stderrConsumer != nil {
			// Protocol-specific consumers inspect the line in memory. Their
			// normalized output is projected separately before any generic
			// logging, buffering, or process-exit event can expose it.
			m.stderrConsumer.ConsumeStderrLine(rawLine)
		}

		// Recognized toolchain signatures project to a fixed safe marker before
		// a launch wrapper can discard the otherwise-untrusted raw line.
		if marker, reason := startupdiag.ProjectLine(rawLine); marker != "" {
			m.recordStartupDiagnostic(reason)
			m.appendStderr(marker)
			continue
		}

		line, keep := safeManagedNpmStderrLine(rawLine)
		if !keep && m.cfg != nil && !m.cfg.LaunchWrapper.IsZero() {
			continue
		}
		if !keep {
			line, keep = rawLine, true
			if m.stderrSanitizer != nil {
				line, keep = m.stderrSanitizer.SanitizeStderrLine(rawLine)
			}
		}
		if !keep || line == "" {
			continue
		}
		m.logger.Debug("agent stderr", zap.String("line", line))

		// Buffer only the safe projection for error context.
		m.appendStderr(line)
	}

	result.readErr = scanner.Err()
	if result.readErr != nil {
		m.logger.Debug("stderr reader error", zap.Error(result.readErr))
	}
	stderrDone <- result
	close(stderrDone)
}

func (m *Manager) waitForStderrDrain(stderrDone <-chan stderrReadResult) (complete bool, sawOutput bool) {
	if stderrDone == nil {
		return false, false
	}
	timer := time.NewTimer(processStderrDrainTimeout)
	defer timer.Stop()
	select {
	case result, ok := <-stderrDone:
		return ok && result.readErr == nil, !ok || result.sawOutput
	case <-timer.C:
		m.logger.Warn("timed out waiting for agent stderr to drain")
		_ = m.closeStderrReader()
		return false, true
	}
}

// ansiEscapeRegex matches ANSI escape sequences
var ansiEscapeRegex = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

// stripANSI removes ANSI escape codes from a string
func stripANSI(s string) string {
	return ansiEscapeRegex.ReplaceAllString(s, "")
}

// appendStderr adds a line to the stderr ring buffer
func (m *Manager) appendStderr(line string) {
	m.stderrMu.Lock()
	defer m.stderrMu.Unlock()

	// Strip ANSI escape codes for cleaner display
	cleanLine := stripANSI(line)

	if len(m.stderrBuffer) >= defaultStderrBufferSize {
		// Ring buffer: drop oldest line
		m.stderrBuffer = m.stderrBuffer[1:]
		m.stderrBufferTruncated = true
	}
	m.stderrBuffer = append(m.stderrBuffer, cleanLine)
}

// GetRecentStderr returns a copy of the recent stderr lines
func (m *Manager) GetRecentStderr() []string {
	m.stderrMu.RLock()
	defer m.stderrMu.RUnlock()

	result := make([]string, len(m.stderrBuffer))
	copy(result, m.stderrBuffer)
	return result
}

func (m *Manager) managedStartupStderrSnapshot() ([]string, bool) {
	m.stderrMu.RLock()
	defer m.stderrMu.RUnlock()
	result := make([]string, len(m.stderrBuffer))
	copy(result, m.stderrBuffer)
	return result, !m.stderrBufferTruncated
}

// managedStartupDiagnosticSnapshot returns the recognized reason with the
// current retention completeness. Ring eviction invalidates attribution.
func (m *Manager) managedStartupDiagnosticSnapshot() (string, bool) {
	m.stderrMu.RLock()
	defer m.stderrMu.RUnlock()
	return m.startupDiagnosticReason, !m.stderrBufferTruncated
}

func (m *Manager) recordStartupDiagnostic(reason string) {
	if reason == "" {
		return
	}
	m.stderrMu.Lock()
	defer m.stderrMu.Unlock()
	if m.startupDiagnosticReason == "" {
		m.startupDiagnosticReason = reason
	}
}

// ClearStderrBuffer clears the stderr buffer (e.g., after successful operation)
func (m *Manager) ClearStderrBuffer() {
	m.stderrMu.Lock()
	defer m.stderrMu.Unlock()
	m.stderrBuffer = nil
	m.stderrBufferTruncated = false
	m.startupDiagnosticReason = ""
	m.managedNPMRawLines = nil
	m.managedNPMRawBytes = 0
	m.managedNPMRawOverflow = false
}

func (m *Manager) recordTaskMemoryStart() {
	m.oomKillRecorded.Store(false)
	if !m.taskMemory.enabled || m.taskMemory.oomKillCount == nil {
		return
	}
	count, err := m.taskMemory.oomKillCount()
	if err != nil {
		return
	}
	m.oomKillAtStart.Store(count)
	m.oomKillRecorded.Store(true)
}

func (m *Manager) taskMemoryOOMKilled(err error) bool {
	if !m.taskMemory.enabled || m.taskMemory.oomKillCount == nil || !m.oomKillRecorded.Load() {
		return false
	}
	if !processExitedByKillSignal(err) {
		return false
	}
	count, err := m.taskMemory.oomKillCount()
	return err == nil && count > m.oomKillAtStart.Load()
}

// waitForExit waits for the process to exit
func (m *Manager) waitForExit(stderrDone <-chan stderrReadResult) {
	m.waitForExitGeneration(stderrDone, m.ProcessGeneration())
}

func (m *Manager) waitForExitGeneration(stderrDone <-chan stderrReadResult, generation uint64) {
	defer m.wg.Done()
	defer close(m.doneCh)
	defer m.endLLMProxyGeneration(generation)

	pid := m.agentPID()
	// The manager owns stderr's read/write pipe, so Wait can reap the process
	// without closing the reader. The reader drains the pipe concurrently.
	err := m.cmd.Wait()
	m.clearAgentProcessIdentity(pid)
	m.discardTurnProcessGroupTrackingAfterUnexpectedExit(generation)
	// Wait has observed process exit; now bound the reader drain in case a child
	// process inherited the stderr writer and kept the pipe open.
	stderrComplete, stderrPresent := m.waitForStderrDrain(stderrDone)
	_ = m.closeStderrReader()
	intentionalStop := m.Status() == StatusStopping
	recentStderr, stderrRetainedComplete := m.managedStartupStderrSnapshot()
	diagnosticReason, diagnosticRetained := m.managedStartupDiagnosticSnapshot()
	evidence := newManagedStartupEvidence(generation, err, intentionalStop, stderrComplete, stderrRetainedComplete, stderrPresent, recentStderr, diagnosticReason, diagnosticRetained)
	evidence.CacheEvidence = m.managedRuntimeCacheEvidence(generation, evidence)
	m.recordManagedStartupEvidence(evidence)

	switch {
	case intentionalStop:
		m.exitCode.Store(0)
		m.logger.Info("agent process exited during intentional stop",
			zap.String("exit_disposition", string(evidence.ExitDisposition)),
			zap.Uint64("process_generation", generation))
	case err != nil:
		oomKilled := m.taskMemoryOOMKilled(err)
		if oomKilled {
			m.exitErr.Store(errorWrapper{err: fmt.Errorf("tasks ran out of memory: %w", err)})
		} else {
			m.exitErr.Store(errorWrapper{err: err})
		}
		exitCode := -1
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
			m.exitCode.Store(int32(exitCode))
		}
		// Include recent stderr for better error diagnostics
		m.logger.Error("agent process exited with error",
			zap.Error(err),
			zap.Int("exit_code", exitCode),
			zap.String("exit_disposition", string(evidence.ExitDisposition)),
			zap.Uint64("process_generation", generation),
			zap.String("process_reason", evidence.DiagnosticReason),
			zap.Strings("recent_stderr", recentStderr))

		// Send error event to the updates channel so UI can display it. This is
		// a COVERED site (AC-EXECUTORS-SURVIVAL-001.5/.6) and the only report
		// that the agent process died at all, so it must park on a full
		// channel rather than being dropped. sendUpdateBlocking selects
		// against the stop-channel snapshot rather than m.mu-guarded state
		// deliberately: Stop holds m.mu for its entire teardown, including
		// waiting on this same waitForExit goroutine to finish, so reading
		// stopCh under m.mu here would deadlock against it.
		errorMsg := fmt.Sprintf("Agent process exited with code %d", exitCode)
		if oomKilled {
			errorMsg = fmt.Sprintf("Agent process exited with code %d: tasks ran out of memory", exitCode)
		}
		if len(recentStderr) > 0 {
			errorMsg = fmt.Sprintf("%s: %s", errorMsg, strings.Join(recentStderr, "; "))
		}
		data := map[string]any{
			"exit_code":          exitCode,
			"recent_stderr":      recentStderr,
			"process_generation": generation,
			"process_manager_id": m.ProcessManagerID(),
			"startup_evidence":   evidence,
		}
		if oomKilled {
			data["reason"] = "out_of_memory"
		}
		event := adapter.AgentEvent{
			Type:  adapter.EventTypeError,
			Error: errorMsg,
			Data:  data,
		}
		m.publishProviderExitError(event)
	default:
		m.exitCode.Store(0)
		m.logger.Info("agent process exited successfully",
			zap.Int("exit_code", 0),
			zap.String("exit_disposition", string(evidence.ExitDisposition)),
			zap.Uint64("process_generation", generation),
			zap.String("process_reason", evidence.DiagnosticReason))
	}

	if !intentionalStop {
		if err := m.reapRemainingProcessGroup(context.Background(), pid); err != nil {
			m.mainReapPending.Store(true)
			m.logger.Warn("agent process group reap remains pending", zap.Error(err))
		} else {
			m.mainReapPending.Store(false)
		}
	}
	m.status.Store(StatusStopped)
	m.closeOpenCodePlugin(context.Background())
}

// GetFinalCommand returns the full command string that was used to start the agent process,
// including all adapter-added arguments (sandbox mode, MCP flags, etc.).
func (m *Manager) GetFinalCommand() string {
	return m.finalCommand
}

// GetProcessInfo returns information about the process
func (m *Manager) GetProcessInfo() map[string]interface{} {
	info := map[string]interface{}{
		"status":    string(m.Status()),
		"exit_code": m.ExitCode(),
	}

	if m.cmd != nil && m.cmd.Process != nil {
		info["pid"] = m.cmd.Process.Pid
	}

	if err := m.ExitError(); err != nil {
		info["exit_error"] = err.Error()
	}

	return info
}

// handlePermissionRequest handles permission requests from the agent
// It stores the pending request and waits for a response from the backend
func (m *Manager) handlePermissionRequest(ctx context.Context, req *adapter.PermissionRequest) (*adapter.PermissionResponse, error) {
	// Use the adapter-provided pending ID if available, otherwise generate one.
	// This ensures the ID sent to the frontend matches the one used for response lookup.
	// For OpenCode (per_xxx) and Claude Code (requestID), the adapter passes its ID
	// so we use the same ID throughout the permission flow.
	pendingID := req.PendingID
	if pendingID == "" {
		pendingID = fmt.Sprintf("%s-%s-%d", req.SessionID, req.ToolCallID, time.Now().UnixNano())
	}

	req.HumanInput = m.classifyHumanInputPermission(req)
	m.logger.Info("handling permission request",
		zap.String("pending_id", pendingID),
		zap.String("session_id", req.SessionID),
		zap.String("tool_call_id", req.ToolCallID),
		zap.Bool("human_input", req.HumanInput),
		zap.Bool("auto_approve", m.cfg.AutoApprovePermissions))

	if m.requiresProjectDelegationEnforcement() {
		if response, approved := m.autoApproveProjectDelegationPermission(req); approved {
			return response, nil
		}
		toolName := ""
		if req != nil && req.ToolName != nil {
			toolName = *req.ToolName
		}
		m.logger.Warn("enforced project delegation denied a permission request",
			zap.String("reason", "project_delegation_tool_denied"),
			zap.String("tool_name", toolName))
		return &adapter.PermissionResponse{Cancelled: true}, nil
	}
	// A native human question is classified before every automatic policy
	// branch. Coordinator, managed-MCP, and blanket auto-approval would
	// otherwise select an offered allow option, which is the user's answer.
	switch {
	case req.HumanInput:
		// Wait for the person. Nothing below may answer this request.
	case m.cfg.McpMode == mcpmode.Coordinator:
		// A coordinator session's agentctl instance does not consult its own
		// blanket AutoApprovePermissions flag or the generic "any kandev tool"
		// injected-MCP approval; only the exact seven-tool coordinator allowlist
		// decides (docs/specs/coordinator/system-design/copilot.md#permission-policy).
		if response, approved := m.autoApproveCoordinatorPermission(req); approved {
			return response, nil
		}
	case m.RequiresManagedToolPolicy():
		if response, approved := m.autoApproveInjectedKandevPermission(req); approved {
			return response, nil
		}
		toolName := ""
		if req.ToolName != nil {
			toolName = *req.ToolName
		}
		m.logger.Warn("managed agent tool policy denied a native permission request",
			zap.String("reason", "native_tool_denied"),
			zap.String("tool_name", toolName))
		return &adapter.PermissionResponse{Cancelled: true}, nil
	}

	// A coordinator session never takes the blanket or injected-tool approval:
	// only its allowlist above decides, and anything else waits for a person.
	// A human question never takes any automatic approval at all.
	var autoApproveOption *adapter.PermissionOption
	if !req.HumanInput && m.cfg.McpMode != mcpmode.Coordinator {
		var response *adapter.PermissionResponse
		if autoApproveOption, response = m.nonCoordinatorAutoApproval(req); response != nil {
			return response, nil
		}
	}

	// Create pending permission with response channel
	createdAt := time.Now().UTC()
	pending := &PendingPermission{
		ID:                pendingID,
		RequestID:         uuid.NewString(),
		Request:           req,
		ResponseCh:        make(chan *adapter.PermissionResponse, 1),
		CreatedAt:         createdAt,
		State:             streams.PermissionStatusPending,
		AutoApproveOption: autoApproveOption,
		HumanInput:        req.HumanInput,
	}
	pending.Snapshot = m.permissionSnapshot(pending)

	// Store pending permission
	m.permissionMu.Lock()
	if replaced := m.pendingPermissions[pendingID]; replaced != nil {
		m.addPermissionTombstoneLocked(replaced.RequestID, streams.PermissionErrorStale)
		select {
		case replaced.ResponseCh <- &adapter.PermissionResponse{Cancelled: true}:
		default:
		}
	}
	m.pendingPermissions[pendingID] = pending
	m.permissionMu.Unlock()

	// Clean up when done
	defer func() {
		m.permissionMu.Lock()
		if current := m.pendingPermissions[pendingID]; current == pending {
			delete(m.pendingPermissions, pendingID)
			m.addPermissionTombstoneLocked(pending.RequestID, streams.PermissionErrorStale)
		}
		m.permissionMu.Unlock()
	}()

	// Send notification to backend via updates channel
	m.sendPermissionNotification(pending)

	// Wait for response indefinitely - user may close and reopen the page
	select {
	case resp := <-pending.ResponseCh:
		m.logger.Info("received permission response",
			zap.String("pending_id", pendingID),
			zap.String("option_id", resp.OptionID),
			zap.Bool("cancelled", resp.Cancelled))
		if resp.Cancelled {
			m.sendPermissionCancelledNotification(pending)
		}
		return resp, nil
	case <-ctx.Done():
		m.logger.Warn("permission request context cancelled",
			zap.String("pending_id", pendingID))
		// Claim the terminal transition ourselves so a concurrent resolve/cancel/
		// respond call that is already past the state check cannot also "win" and
		// report success for a request this goroutine is about to stop listening on.
		if _, err := m.consumePermission(pendingID, pending.RequestID, nil,
			&adapter.PermissionResponse{Cancelled: true}, streams.PermissionErrorStale); err != nil {
			// Someone else consumed it first; deliver whatever they sent instead of
			// fabricating our own cancellation.
			select {
			case resp := <-pending.ResponseCh:
				return resp, nil
			default:
				return &adapter.PermissionResponse{Cancelled: true}, nil
			}
		}
		// Send cancellation notification so the backend can update the permission message status
		m.sendPermissionCancelledNotification(pending)
		return &adapter.PermissionResponse{Cancelled: true}, nil
	}
}

// autoApprovePermission answers a permission request by selecting the first
// offered option whose kind is an allow. It reports false when no such option
// exists, including for an empty option list, so the caller falls through to
// the pending permission flow rather than answering with an option the provider
// meant as a refusal.
type autoApprovalDecision struct {
	response *adapter.PermissionResponse
	option   adapter.PermissionOption
}

// nonCoordinatorAutoApproval returns either the option the blanket
// auto-approve selected, or an immediate response for an injected Kandev tool.
// The backend must persist a selected option before it resolves the live
// request, so the caller keeps the provider waiting until that durable claim
// succeeds.
func (m *Manager) nonCoordinatorAutoApproval(req *adapter.PermissionRequest) (*adapter.PermissionOption, *adapter.PermissionResponse) {
	if m.cfg.AutoApprovePermissions {
		if decision, approved := m.autoApprovePermission(req); approved {
			return &decision.option, nil
		}
	}
	if response, approved := m.autoApproveInjectedKandevPermission(req); approved {
		return nil, response
	}
	return nil, nil
}

func (m *Manager) autoApprovePermission(req *adapter.PermissionRequest) (autoApprovalDecision, bool) {
	var selectedOption *adapter.PermissionOption
	for i := range req.Options {
		if isAllowPermissionKind(req.Options[i].Kind) {
			selectedOption = &req.Options[i]
			break
		}
	}
	if selectedOption == nil {
		m.logger.Info("auto-approve found no allow option, prompting instead",
			zap.Int("option_count", len(req.Options)))
		return autoApprovalDecision{}, false
	}

	m.logger.Info("auto-approving permission request",
		zap.String("option_id", selectedOption.OptionID),
		zap.String("kind", string(selectedOption.Kind)))

	return autoApprovalDecision{
		response: &adapter.PermissionResponse{OptionID: selectedOption.OptionID},
		option:   *selectedOption,
	}, true
}

// sendPermissionNotification sends a permission request notification through the updates channel.
//
// This is the eighth COVERED site (AC-EXECUTORS-SURVIVAL-001.5/.6) and the
// only one of the eight that must branch on attached/detached state, rather
// than always parking: while ATTACHED, a blocking send with a five-second
// timeout is a deliberate safety valve against a stalled UI, and must
// survive unchanged -- auto-cancelling the permission so the agent doesn't
// hang waiting for a response. While DETACHED, that same auto-cancel would
// silently deny every permission the agent asks for, five seconds apart, so
// it must park instead: the wait ends either because a backend later
// attaches (which starts draining the channel, satisfying the same select
// sendUpdateBlocking already performs) or because the instance stops.
// permissionRequestEvent builds the stream event describing a permission
// request. Shared by the pending flow and by the auto-approved record so both
// present the same redacted snapshot to the backend.
func (m *Manager) permissionRequestEvent(pending *PendingPermission) adapter.AgentEvent {
	options := make([]streams.PermissionOption, len(pending.Snapshot.Options))
	for i, option := range pending.Snapshot.Options {
		options[i] = streams.PermissionOption{
			OptionID: option.OptionID,
			Name:     option.Name,
			Kind:     option.Kind,
		}
	}
	event := adapter.AgentEvent{
		Type:                       adapter.EventTypePermissionRequest,
		SessionID:                  m.permissionSessionID(pending),
		ToolCallID:                 pending.Request.ToolCallID,
		RequestID:                  pending.RequestID,
		PendingID:                  pending.ID,
		PermissionTitle:            pending.Snapshot.Title,
		PermissionOptions:          options,
		PermissionHumanInput:       pending.HumanInput,
		PermissionBackground:       pending.Request.Background,
		PermissionParentToolCallID: pending.Request.ParentToolCallID,
		ActionType:                 pending.Snapshot.Action.Type,
		ActionDetails:              permissionActionDetailsForEvent(pending.Snapshot.Action),
	}
	if pending.AutoApproveOption != nil {
		event.AutoApprovedOptionID = pending.AutoApproveOption.OptionID
		event.AutoApprovedOptionKind = string(pending.AutoApproveOption.Kind)
		event.AutoApprovalSource = streams.PermissionDecisionSourceAutoApprove
		event.AutoApprovalPending = true
	}
	return event
}

func (m *Manager) sendPermissionNotification(pending *PendingPermission) {
	event := m.permissionRequestEvent(pending)

	m.logger.Info("sending permission notification via updates channel",
		zap.String("pending_id", pending.ID),
		zap.String("action_type", pending.Request.ActionType))
	if persisted, err := m.persistDeliveryEvent(event); err != nil {
		m.logger.Error("failed to commit durable permission notification", zap.Error(err))
		select {
		case pending.ResponseCh <- &adapter.PermissionResponse{Cancelled: true}:
		default:
		}
		return
	} else {
		event = persisted
	}

	if !m.IsAttached() || pending.HumanInput {
		m.sendUpdateBlocking(event)
		return
	}

	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case m.updatesCh <- event:
		// Sent successfully
	case <-timer.C:
		m.logger.Error("failed to deliver permission notification, auto-cancelling",
			zap.String("pending_id", pending.ID))
		select {
		case pending.ResponseCh <- &adapter.PermissionResponse{Cancelled: true}:
		default:
		}
	}
}

// sendPermissionCancelledNotification sends a notification that a permission request was cancelled.
// This happens when the context is cancelled (e.g., agent completes or user stops the task)
// before the user responds to the permission request.
//
// This is a COVERED site (AC-EXECUTORS-SURVIVAL-001.5/.6): it must park on a
// full channel rather than being dropped.
func (m *Manager) sendPermissionCancelledNotification(pending *PendingPermission) {
	event := adapter.AgentEvent{
		Type:      adapter.EventTypePermissionCancelled,
		SessionID: m.permissionSessionID(pending),
		RequestID: pending.RequestID,
		PendingID: pending.ID,
	}

	m.logger.Info("sending permission cancelled notification",
		zap.String("pending_id", pending.ID),
		zap.String("session_id", pending.Request.SessionID))
	if persisted, err := m.persistDeliveryEvent(event); err != nil {
		m.logger.Error("failed to commit durable permission cancellation", zap.Error(err))
		return
	} else {
		event = persisted
	}

	m.sendUpdateBlocking(event)
}

func (m *Manager) permissionSessionID(pending *PendingPermission) string {
	if m.cfg != nil && m.cfg.SessionID != "" {
		return m.cfg.SessionID
	}
	if pending != nil && pending.Request != nil {
		return pending.Request.SessionID
	}
	return ""
}

func (m *Manager) permissionSnapshot(pending *PendingPermission) streams.PendingAgentPermission {
	title, titleRedacted := securityutil.SanitizePermissionText(pending.Request.Title)
	action := securityutil.ProjectPermissionAction(
		pending.Request.ActionType,
		pending.Request.Title,
		pending.Request.ActionDetails,
	)
	options := make([]streams.PermissionChoice, 0, len(pending.Request.Options))
	for _, option := range pending.Request.Options {
		name, nameRedacted := securityutil.SanitizePermissionText(option.Name)
		action.Redacted = action.Redacted || nameRedacted
		options = append(options, streams.PermissionChoice{
			OptionID: option.OptionID,
			Name:     name,
			Kind:     option.Kind,
		})
	}
	action.Redacted = action.Redacted || titleRedacted
	taskID := ""
	if m.cfg != nil {
		taskID = m.cfg.TaskID
	}
	return streams.PendingAgentPermission{
		TaskID:     taskID,
		SessionID:  m.permissionSessionID(pending),
		RequestID:  pending.RequestID,
		PendingID:  pending.ID,
		ToolCallID: pending.Request.ToolCallID,
		Title:      title,
		Action: streams.PermissionAction{
			Type:        action.Type,
			Description: action.Description,
			Command:     action.Command,
			CWD:         action.CWD,
			Path:        action.Path,
			Destination: action.Destination,
			Server:      action.Server,
			Tool:        action.Tool,
			Redacted:    action.Redacted,
		},
		Options:    options,
		HumanInput: pending.HumanInput,
		Background: pending.Request.Background,
		CreatedAt:  pending.CreatedAt,
		Status:     streams.PermissionStatusPending,
	}
}

func permissionActionDetailsForEvent(action streams.PermissionAction) map[string]any {
	projected := securityutil.PermissionActionProjection{
		Type:        action.Type,
		Description: action.Description,
		Command:     action.Command,
		CWD:         action.CWD,
		Path:        action.Path,
		Destination: action.Destination,
		Server:      action.Server,
		Tool:        action.Tool,
		Redacted:    action.Redacted,
	}
	return securityutil.PermissionActionDetailsForEvent(projected)
}

// ListPendingPermissions returns bounded immutable snapshots of live requests.
func (m *Manager) ListPendingPermissions() []streams.PendingAgentPermission {
	m.permissionMu.RLock()
	permissions := make([]streams.PendingAgentPermission, 0, len(m.pendingPermissions))
	for _, pending := range m.pendingPermissions {
		if pending == nil || pending.State != streams.PermissionStatusPending {
			continue
		}
		snapshot := pending.Snapshot
		snapshot.Options = append([]streams.PermissionChoice(nil), pending.Snapshot.Options...)
		permissions = append(permissions, snapshot)
	}
	m.permissionMu.RUnlock()

	sort.Slice(permissions, func(i, j int) bool {
		if permissions[i].CreatedAt.Equal(permissions[j].CreatedAt) {
			return permissions[i].RequestID < permissions[j].RequestID
		}
		return permissions[i].CreatedAt.Before(permissions[j].CreatedAt)
	})
	if len(permissions) > 100 {
		permissions = permissions[:100]
	}
	return permissions
}

// consumePermission is the single terminal-transition chokepoint for a live
// permission request. Every path that can end a request generation — explicit
// resolve, explicit cancel, the internal respond endpoint, or the request
// context finishing — must go through this so exactly one caller observes a
// pending->resolving transition and delivers the response; every later caller
// gets a stable error instead of silently "succeeding" against an entry
// nobody is listening on anymore. optionalRequestID empty skips the identity
// check (RespondToPermission has no requestID). validate runs after the
// pending/requestID/state checks but before the state mutates, so a rejected
// option (for example) never claims the transition.
func (m *Manager) consumePermission(
	pendingID, optionalRequestID string,
	validate func(*PendingPermission) error,
	resp *adapter.PermissionResponse,
	terminalCode string,
) (*PendingPermission, error) {
	m.permissionMu.Lock()
	defer m.permissionMu.Unlock()

	pending := m.pendingPermissions[pendingID]
	if pending == nil {
		code := m.permissionTombstones[optionalRequestID]
		if code == "" {
			code = streams.PermissionErrorNotFound
		}
		return nil, &PermissionOperationError{Code: code}
	}
	if optionalRequestID != "" && pending.RequestID != optionalRequestID {
		return nil, &PermissionOperationError{Code: streams.PermissionErrorStale}
	}
	if pending.State != streams.PermissionStatusPending {
		return nil, &PermissionOperationError{Code: streams.PermissionErrorInProgress}
	}
	if validate != nil {
		if err := validate(pending); err != nil {
			return nil, err
		}
	}

	pending.State = streams.PermissionStatusResolving
	select {
	case pending.ResponseCh <- resp:
		delete(m.pendingPermissions, pendingID)
		m.addPermissionTombstoneLocked(pending.RequestID, terminalCode)
		return pending, nil
	default:
		delete(m.pendingPermissions, pendingID)
		m.addPermissionTombstoneLocked(pending.RequestID, streams.PermissionErrorDeliveryFailed)
		return nil, &PermissionOperationError{Code: streams.PermissionErrorDeliveryFailed}
	}
}

// ResolvePermission validates and consumes one exact live request generation.
// The provider response is sent at most once while the identity lock is held.
func (m *Manager) ResolvePermission(requestID, pendingID, optionID string) (*streams.PermissionResolveResponse, error) {
	var selected *streams.PermissionChoice
	validate := func(pending *PendingPermission) error {
		for i := range pending.Snapshot.Options {
			if pending.Snapshot.Options[i].OptionID == optionID {
				selected = &pending.Snapshot.Options[i]
				return nil
			}
		}
		return &PermissionOperationError{Code: streams.PermissionErrorOptionNotOffered}
	}
	_, err := m.consumePermission(pendingID, requestID, validate,
		&adapter.PermissionResponse{OptionID: optionID}, streams.PermissionErrorAlreadyResolved)
	if err != nil {
		return nil, err
	}
	m.logger.Info("resolved permission request",
		zap.String("request_id", requestID),
		zap.String("pending_id", pendingID),
		zap.String("option_id", optionID))
	return &streams.PermissionResolveResponse{
		RequestID:  requestID,
		PendingID:  pendingID,
		OptionID:   optionID,
		OptionKind: selected.Kind,
		Status:     "resolved",
	}, nil
}

// CancelPermission dismisses one exact live request generation. This is an
// internal compatibility path for the web UI when a provider offers no reject
// option; it is deliberately separate from option-only external resolution.
func (m *Manager) CancelPermission(requestID, pendingID string) (*streams.PermissionCancelResponse, error) {
	_, err := m.consumePermission(pendingID, requestID, nil,
		&adapter.PermissionResponse{Cancelled: true}, streams.PermissionErrorAlreadyResolved)
	if err != nil {
		return nil, err
	}
	return &streams.PermissionCancelResponse{RequestID: requestID, PendingID: pendingID, Status: "cancelled"}, nil
}

func (m *Manager) addPermissionTombstoneLocked(requestID, code string) {
	if requestID == "" {
		return
	}
	if m.permissionTombstones == nil {
		m.permissionTombstones = make(map[string]string)
	}
	if _, exists := m.permissionTombstones[requestID]; !exists {
		m.permissionTombstoneOrder = append(m.permissionTombstoneOrder, requestID)
	}
	m.permissionTombstones[requestID] = code
	for len(m.permissionTombstoneOrder) > maxPermissionTombstones {
		oldest := m.permissionTombstoneOrder[0]
		m.permissionTombstoneOrder = m.permissionTombstoneOrder[1:]
		delete(m.permissionTombstones, oldest)
	}
}

// RespondToPermission responds to a pending permission request
func (m *Manager) RespondToPermission(pendingID string, optionID string, cancelled bool) error {
	validate := func(pending *PendingPermission) error {
		if !cancelled && !permissionOffersOption(pending, optionID) {
			return fmt.Errorf("permission option not offered: %s", optionID)
		}
		return nil
	}
	_, err := m.consumePermission(pendingID, "", validate, &adapter.PermissionResponse{
		OptionID:  optionID,
		Cancelled: cancelled,
	}, streams.PermissionErrorAlreadyResolved)
	if err != nil {
		var opErr *PermissionOperationError
		if errors.As(err, &opErr) {
			return fmt.Errorf("pending permission %s: %s", pendingID, opErr.Code)
		}
		return err
	}
	m.logger.Info("responding to permission request",
		zap.String("pending_id", pendingID),
		zap.String("option_id", optionID),
		zap.Bool("cancelled", cancelled))
	return nil
}

func permissionOffersOption(pending *PendingPermission, optionID string) bool {
	if pending == nil || pending.Request == nil {
		return false
	}
	for _, option := range pending.Request.Options {
		if option.OptionID == optionID {
			return true
		}
	}
	return false
}

// CancelPendingPermissions cancels all pending permission requests.
func (m *Manager) CancelPendingPermissions() {
	m.cancelPermissions(func(*PendingPermission) bool { return true })
}

// CancelForegroundPermissions cancels the requests that belong to the previous
// foreground turn before a new prompt. Requests from background subagents
// outlive that turn.
func (m *Manager) CancelForegroundPermissions() {
	m.cancelPermissions(func(p *PendingPermission) bool { return !p.Request.Background })
}

func (m *Manager) cancelPermissions(include func(*PendingPermission) bool) {
	m.permissionMu.RLock()
	pending := make([]*PendingPermission, 0, len(m.pendingPermissions))
	for _, p := range m.pendingPermissions {
		if include(p) {
			pending = append(pending, p)
		}
	}
	m.permissionMu.RUnlock()

	for _, p := range pending {
		m.logger.Info("cancelling pending permission",
			zap.String("pending_id", p.ID))
		// Best-effort: another terminal path may have already consumed this
		// exact generation between the snapshot above and this call.
		_, _ = m.consumePermission(p.ID, p.RequestID, nil,
			&adapter.PermissionResponse{Cancelled: true}, streams.PermissionErrorAlreadyResolved)
	}
}

// Shell returns the embedded shell session, or nil if not available
func (m *Manager) Shell() *shell.Session {
	return m.shell.Load()
}

// WriteWorkspaceShellInput serializes user input with idle instance reclaim.
func (m *Manager) WriteWorkspaceShellInput(data []byte) (int, error) {
	release, err := m.admitStart()
	if err != nil {
		return 0, err
	}
	defer release()
	session := m.Shell()
	if session == nil {
		return 0, errors.New("shell not available")
	}
	return session.Write(data)
}

// ShellManager returns the per-terminal shell session manager.
func (m *Manager) ShellManager() *shell.Manager {
	return m.shellMgr
}

// StartShell creates and starts the shell session independently of the agent process.
// This is used in passthrough mode where the agent runs directly via InteractiveRunner
// but we still need shell access for the workspace.
// Returns nil if shell is already started or if ShellEnabled is false.
func (m *Manager) StartShell() error {
	m.startMu.Lock()
	defer m.startMu.Unlock()
	release, err := m.admitStart()
	if err != nil {
		return err
	}
	defer release()
	m.mu.Lock()
	defer m.mu.Unlock()

	// Already running
	if m.shell.Load() != nil {
		return nil
	}

	// Shell disabled
	if !m.cfg.ShellEnabled {
		return nil
	}
	shellCfg, err := m.buildShellConfigWithAgentEnv(m.workspaceEnvLocked())
	if err != nil {
		return fmt.Errorf("prepare shell environment: %w", err)
	}
	shellSession, err := shell.NewSession(shellCfg, m.logger)
	if err != nil {
		return fmt.Errorf("failed to create shell session: %w", err)
	}

	m.shell.Store(shellSession)
	m.logger.Info("shell session started independently")
	return nil
}

// StartTerminalShell creates a managed per-terminal shell. The shell inherits the
// instance's agent environment (executor-profile env vars, credentials, KANDEV_*
// metadata) so a terminal opened on a remote workspace sees the same variables
// the agent subprocess does. Caller-supplied cfg.Env still wins.
func (m *Manager) StartTerminalShell(cfg shell.Config, req types.ShellTerminalStartRequest) (types.ShellTerminalStartResult, error) {
	release, err := m.admitStart()
	if err != nil {
		return types.ShellTerminalStartResult{}, err
	}
	defer release()
	cfg.Env, err = mergeAgentEnvIntoShellConfigWithError(m.workspaceEnvSnapshot(), cfg.Env)
	if err != nil {
		return types.ShellTerminalStartResult{}, fmt.Errorf("prepare terminal shell environment: %w", err)
	}
	cfg.WorkDir = m.terminalWorkingDirectory(req.WorkingDir)
	return m.shellMgr.Start(cfg, req)
}

// agentEnvSnapshot returns a copy of the instance agent environment under the
// start lock, so a concurrent Configure appending to AgentEnv can't race.
func (m *Manager) agentEnvSnapshot() []string {
	m.startMu.Lock()
	defer m.startMu.Unlock()
	return append([]string(nil), m.cfg.AgentEnv...)
}

// mergeAgentEnvIntoShellConfig folds the instance agent env into the shell's
// override map. Explicit overrides take precedence over the inherited value.
func mergeAgentEnvIntoShellConfig(agentEnv []string, overrides map[string]string) map[string]string {
	merged, err := mergeAgentEnvIntoShellConfigWithError(agentEnv, overrides)
	if err != nil {
		return overrides
	}
	return merged
}

func mergeAgentEnvIntoShellConfigWithError(agentEnv []string, overrides map[string]string) (map[string]string, error) {
	if len(agentEnv) == 0 && len(overrides) == 0 {
		return overrides, nil
	}
	base := make(map[string]string, len(agentEnv))
	for _, entry := range agentEnv {
		eq := strings.IndexByte(entry, '=')
		if eq <= 0 {
			continue
		}
		base[entry[:eq]] = entry[eq+1:]
	}
	return gitconfigenv.Merge(base, overrides)
}

// StartVscode starts the code-server process on a random OS-assigned port.
// The VS Code server runs independently of the agent process.
// Start is non-blocking — the caller should poll VscodeInfo() for status updates.
func (m *Manager) StartVscode(_ context.Context, theme string) error {
	release, err := m.admitStart()
	if err != nil {
		return err
	}
	defer release()
	return m.startVscode(theme)
}

func (m *Manager) startVscode(theme string) error {
	m.vscodeMu.Lock()
	defer m.vscodeMu.Unlock()

	if m.vscode != nil {
		info := m.vscode.Info()
		if info.Status == VscodeStatusRunning || info.Status == VscodeStatusStarting || info.Status == VscodeStatusInstalling {
			return nil
		}
		if m.vscode.HasUnreapedOwnership() {
			return fmt.Errorf("previous code-server process cleanup is incomplete")
		}
	}

	command := m.cfg.VscodeCommand
	if command == "" {
		command = "code-server"
	}

	strategy := codeServerInstallStrategy(m.logger)
	m.vscode = NewVscodeManager(command, m.cfg.WorkDir, theme, strategy, m.logger)
	m.vscode.Start()
	return nil
}

// codeServerInstallStrategy returns a tarball strategy that auto-installs code-server.
func codeServerInstallStrategy(log *logger.Logger) tools.Strategy {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	installDir := filepath.Join(home, ".kandev", "tools", "code-server")

	return tools.NewGithubTarballStrategy(installDir, "code-server", tools.GithubTarballConfig{
		Owner:        "coder",
		Repo:         "code-server",
		Version:      "4.96.4",
		AssetPattern: "code-server-{version}-{os}-{arch}.tar.gz",
		BinaryPath:   "code-server-{version}-{os}-{arch}/bin/code-server",
		Targets: map[string]string{
			"darwin/arm64": "macos-arm64",
			"darwin/amd64": "macos-amd64",
			"linux/amd64":  "linux-amd64",
			"linux/arm64":  "linux-arm64",
		},
	}, log)
}

// StopVscode stops the code-server process if running.
func (m *Manager) StopVscode(ctx context.Context) error {
	m.vscodeMu.Lock()
	defer m.vscodeMu.Unlock()

	if m.vscode == nil {
		return nil
	}

	err := m.vscode.Stop(ctx)
	if err == nil {
		m.vscode = nil
	}
	return err
}

// VscodeInfo returns the current VS Code server status.
func (m *Manager) VscodeInfo() VscodeInfo {
	m.vscodeMu.Lock()
	defer m.vscodeMu.Unlock()

	if m.vscode == nil {
		return VscodeInfo{Status: VscodeStatusStopped}
	}
	return m.vscode.Info()
}

// VscodeOpenFile opens a file in the running VS Code instance via the Remote CLI.
// If code-server is not running, it auto-starts it and waits for readiness.
//
// Note: there is a benign race between the needsStart check and WaitForRunning —
// another goroutine could stop vscode in between. WaitForRunning handles this
// correctly by returning an error for stopped/error states.
func (m *Manager) VscodeOpenFile(ctx context.Context, path string, line, col int) error {
	release, err := m.admitStart()
	if err != nil {
		return err
	}
	defer release()
	m.vscodeMu.Lock()
	needsStart := m.vscode == nil
	if !needsStart {
		info := m.vscode.Info()
		needsStart = info.Status == VscodeStatusStopped || info.Status == VscodeStatusError
	}
	m.vscodeMu.Unlock()

	if needsStart {
		m.logger.Info("auto-starting code-server for open-file request")
		if err := m.startVscode(""); err != nil {
			return err
		}
	}

	m.vscodeMu.Lock()
	vscode := m.vscode
	m.vscodeMu.Unlock()

	if vscode == nil {
		return fmt.Errorf("failed to initialize code-server")
	}

	if err := vscode.WaitForRunning(ctx); err != nil {
		return fmt.Errorf("code-server not ready: %w", err)
	}

	return vscode.OpenFile(ctx, path, line, col)
}
