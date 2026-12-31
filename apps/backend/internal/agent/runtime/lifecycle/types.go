// Package lifecycle manages agent execution lifecycles including tracking,
// state transitions, and cleanup.
package lifecycle

import (
	"context"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/mcpconfig"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentctl/types/llmproxy"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/ctxmutex"
	"github.com/kandev/kandev/internal/common/launchwrapper"
	"github.com/kandev/kandev/internal/common/opencode"
	"github.com/kandev/kandev/internal/common/ports"
	"github.com/kandev/kandev/internal/executors/authmode"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/internal/repoclone"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.opentelemetry.io/otel/trace"
)

// AgentCtlPort is the default agentctl control port.
const AgentCtlPort = ports.AgentCtl

type initialPromptInput struct {
	attemptID       string
	taskDescription string
	attachments     []MessageAttachment
}

// AgentExecution represents a running agent execution.
type AgentExecution struct {
	// Immutable after registration. Recovered executions have no generation proof.
	generatedSSH   generatedSSHBranch
	copilotGrantMu sync.Mutex
	// registrationSettled closes after this newly created execution is either
	// persisted as the session's current runtime or rolled back.
	registrationSettled     chan struct{}
	registrationSettledOnce sync.Once
	builtinMCPMu            sync.Mutex
	providerEffectMu        sync.Mutex
	providerEffects         int
	// projectMCP carries execution-bound evidence that the host materialized
	// the selected built-in packages into a project configuration file. It is
	// produced only after a successful write and never persisted.
	projectMCP                   projectMCPDeliveryState
	builtinDispatch              *builtinDispatchState
	RequiredNativeConversationID string
	InterruptedSubmissionID      string
	InterruptedStreamID          string
	InterruptedHarnessGeneration uint64
	successorGenerationOwner     atomic.Pointer[successorGenerationOwner]
	streamProgress               atomic.Pointer[streamProjectionProgress]
	streamProjection             atomic.Pointer[streamProjectionTracker]
	streamRecoveryMu             sync.Mutex
	streamRecovery               streamRecoveryFailureState
	streamReattachMu             sync.Mutex
	streamReattachActive         bool
	streamReattachPending        *streamReattachRequest
	// A re-attached socket is connected before its replay has been processed.
	// Catch-up confirms the replay and records the request count it covered.
	streamReattachRequests  atomic.Uint64
	streamReplayConfirmedAt atomic.Uint64

	ID string
	// CausingRunID is the trusted Office run that initiated this task-owned
	// execution. RunID remains reserved for run-owned runtime identity.
	CausingRunID string
	// TerminalCausingRunID keeps the launch cause on terminal events after
	// CausingRunID is consumed by the first ready event. A new prompt replaces
	// this value with its current launch cause.
	TerminalCausingRunID string
	// startupDisposition is frozen from the merged executor metadata before
	// this execution is published to lifecycle callers.
	startupDisposition AgentStartupDisposition
	// ResumeAttemptID identifies the immutable recovery attempt that created or
	// started this execution. It is copied onto every lifecycle callback so a
	// delayed callback cannot be accepted by a replacement attempt.
	ResumeAttemptID string
	// RunID identifies the Office run that launched this execution. It is
	// retained after runtime environment cleanup so delayed stop events can
	// still be attributed to the correct run.
	RunID        string
	RunSessionID string
	RunAttempt   int
	Owner        ExecutionOwner
	// OwnerAdmission is retained with the execution so the registration gate
	// uses the same durable owner authority as the pre-allocation gate.
	OwnerAdmission        OwnerAdmission
	TaskScope             TaskLaunchScope
	SessionSettingsPolicy SessionSettingsPolicy
	// SessionSettingsProjectionPolicy describes provider reports from the
	// running conversation. It is separate from startup authority so a
	// reconstructed provider-restored session never opts into omission on a
	// later independent launch.
	SessionSettingsProjectionPolicy SessionSettingsPolicy
	TaskID                          string
	SessionID                       string
	TaskEnvironmentID               string // Env owning this execution; sessions in the same task share one env
	TurnChangeCheckouts             []TurnChangeCheckout
	WorkspaceID                     string
	// ExecutorType preserves launch locality for features that must only access
	// the backend user's host filesystem. Empty means locality is unknown.
	ExecutorType string
	// AgentAuthMode is the resolved managed vs executor authentication policy
	// for this execution's agent subprocess.
	AgentAuthMode authmode.Mode
	// AgentAuthModeExplicit reports an explicit profile selection.
	AgentAuthModeExplicit bool
	// AgentProviderEnvKeys are the provider keys governed by that policy.
	AgentProviderEnvKeys []string
	// AgentProviderEnvKeyPrefixes are provider key prefixes governed by it.
	AgentProviderEnvKeyPrefixes []string
	RepositoryIDs               []string
	// AgentProfileID is the concrete profile used by the running CLI. The
	// historical name is retained inside lifecycle because profile resolution,
	// MCP, env, and command construction all consume this value.
	AgentProfileID string
	// CopilotSelectedPlugins carries the stable plugin identities from the
	// authorized profile snapshot. Roots are resolved at each new process
	// boundary and never persisted here.
	CopilotSelectedPlugins []string
	// ExecutionProfileID names the concrete CLI profile that owns this
	// execution. Empty falls back to AgentProfileID for legacy sessions.
	ExecutionProfileID string
	// OfficeAgentProfileID is the stable Office identity. Empty for non-Office
	// launches, where AgentProfileID owns both identity and execution config.
	OfficeAgentProfileID string
	AgentID              string // Agent type ID (e.g., "claude-acp", "codex") — used for fallback auth methods
	// LocalRuntimeSelection pins host-local command provenance across later promotion.
	LocalRuntimeSelection *agents.LocalRuntimeSelection
	LocalRuntimeEnv       map[string]string
	// McpProfile preserves the launch permission surface when a context reset
	// rebuilds the provider command without a new LaunchRequest.
	McpProfile *mcpprofile.Context
	// CopilotNativeSessionEvents reports whether this launch requested the
	// Copilot native event stream from a capable agentctl peer.
	CopilotNativeSessionEvents bool
	// ManagedRuntimeInstallerEnvDigest fingerprints the authorized installer
	// environment for reusable managed npm repairs. It is runtime-only and is
	// never persisted with the execution.
	ManagedRuntimeInstallerEnvDigest string
	// ManagedRuntimeOwnerUserID is the authenticated application owner of this
	// launch. It scopes reusable repairs without entering child environment.
	ManagedRuntimeOwnerUserID string
	// LaunchActorUserID is the authenticated actor captured at launch admission.
	// It is empty for background launches that have no delegated actor.
	LaunchActorUserID    string
	LaunchActorSynthetic bool
	// CopilotAppGrantID is the saved-profile opt-in reference. It is runtime-only
	// and never part of child or installer environment.
	CopilotAppGrantID       string
	copilotAppGrantRevision int64
	AuthPolicy              *acpcompat.AuthPolicy
	ContainerID             string
	ContainerIP             string   // IP address of the container for agentctl communication
	WorkspacePath           string   // Path to the workspace (worktree or repository path)
	WorkspaceSourceRoots    []string // Canonical durable source roots permitted by agentctl file operations
	ProjectWritableRoots    []string // Server-granted ACP roots for project context and selected repositories
	// acpSessionID is the provider conversation this live execution owns. Launch,
	// restart, and recovery publish it while concurrent callers look up the
	// value, so every access goes through the accessors below.
	acpSessionID   string
	acpSessionIDMu sync.RWMutex
	// acpSessionUnprompted is true only for a conversation this execution
	// created and has not sent any prompt to. Guarded by acpSessionIDMu.
	acpSessionUnprompted      bool
	DeliveryStreamID          string // Generation-scoped durable agentctl stream
	DeliveryIncarnationID     string // Kandev session incarnation owning the stream
	DeliveryHarnessGeneration uint64 // Native harness generation owning the stream
	// LLMProxy is the trusted Mechanism A intent bound to this execution.
	LLMProxy *llmproxy.Intent
	// Fresh native startup buffers delivery until its initial SQL generation exists.
	deliveryBootstrap          atomic.Bool
	deliveryStartup            atomic.Pointer[deliveryStartupAttempt]
	deliveryStreamConnectError atomic.Pointer[deliveryStreamFailure]
	deliveryStartupDialContext context.Context
	cancelDeliveryStartupDial  context.CancelFunc
	// DeliveryMode records the recovery protocol selected for this execution.
	// It is set before an adopted execution is published so admission and stream
	// replay cannot observe an undiscovered peer as legacy.
	DeliveryMode DurableDeliveryMode
	// DeliveryDescriptor is the authenticated owner snapshot captured during
	// adoption. It is retained in memory for bounded replay and Stop
	// reconciliation; prompt payloads are never present in it.
	DeliveryDescriptor *agentctl.DeliveryStatus
	// DeliveryReplayCursor is the exact SQL projected position captured during
	// adoption. It is used to reconcile the descriptor's bounded high-water
	// mark before a live stream is attached.
	DeliveryReplayCursor uint64
	// deliveryOwnershipMu guards the generation-zero sequence evidence that
	// keeps a delayed or replayed unowned completion from settling a later
	// native turn on the same delivery stream.
	deliveryOwnershipMu     sync.Mutex
	generationZeroSequences map[string]uint64
	completedAsyncSequences map[string]uint64
	AgentCommand            string             // Command to start the agent subprocess
	ContinueCommand         string             // Command for follow-up prompts (one-shot agents)
	LaunchWrapper           launchwrapper.Spec `json:"-"`
	OpenCodeRuntime         opencode.Runtime
	preferACPV2             bool
	AgentArgs               []string             // Structured argv for AgentCommand
	ContinueArgs            []string             // Structured argv for ContinueCommand
	RuntimeName             agentruntime.Runtime // Name of the runtime used (e.g., "docker", "standalone")
	Status                  v1.AgentStatus
	StartedAt               time.Time
	FinishedAt              *time.Time
	ExitCode                *int
	ErrorMessage            string
	// OriginalWorkspacePath is the first agent-visible CWD for this native
	// session. It is retained separately from the current target so restore
	// policy can classify relocation before touching native state.
	OriginalWorkspacePath string
	// ForceContextContinuation records that this execution was explicitly
	// authorized to replace native context with a bounded Kandev snapshot.
	ForceContextContinuation bool
	// ReplacesNativeConversation records an explicit fresh start whose new
	// native conversation succeeds the committed harness generation.
	ReplacesNativeConversation bool
	// FailureCode and FailureDetails carry a bounded, structured startup
	// diagnostic to the orchestrator. They remain separate from the generic
	// error message so user-facing recovery can choose a stable presentation.
	FailureCode            string
	FailureDetails         string
	StartupFailureReason   string
	StartupFailureAttempts int
	StartupFailureNPMCode  string
	startupFailureMu       sync.RWMutex
	ProviderError          *streams.ProviderError
	bootMessageMu          sync.Mutex
	bootMessageFinalized   bool
	// metadata is unexported on purpose: it is touched from the launch, prompt
	// and stop paths concurrently, so all access must go through the metadataMu
	// helpers in execution_metadata.go.
	metadata   map[string]interface{}
	metadataMu sync.RWMutex
	// runtimeEnv is the effective environment used to create the task's
	// runtime instance. It is kept in memory only so authorized task-scoped
	// terminals and passthrough processes can inherit the same credentials and
	// PATH as the agent subprocess without persisting secrets in metadata.
	runtimeEnv               map[string]string
	runtimeEnvMu             sync.RWMutex
	promptGeneration         uint64
	initialPromptReservation uint64
	initialPromptPending     bool
	// promptCompletionGeneration prevents duplicate terminal events for the
	// same prompt from replacing the first terminal outcome or provider error.
	promptCompletionGeneration uint64
	// promptSettlementGeneration fences successor admission until the durable
	// turn owner acknowledges this generation and its waiter has been released.
	// These fields are protected by promptLifecycleMu.
	promptSettlementGeneration               uint64
	promptSettlementAcknowledgedGeneration   uint64
	promptSettlementWaiterReleasedGeneration uint64
	turnChangeCaptureGeneration              uint64
	turnChangeCaptureDone                    chan struct{}
	// dispatchedPromptGeneration is the generation of the prompt that has been
	// accepted by agentctl and is still in flight. It is set only after the
	// ordinary prompt's triggerPrompt succeeds and reset by beginExecutionPrompt.
	// A mid-turn steer reuses this exact generation, so the getter must not hand
	// out a generation that was merely admitted (not yet dispatched — its buffers
	// are still being reset) or already completed.
	dispatchedPromptGeneration uint64
	// promptHandoffGeneration is the generation whose dispatch is still being
	// decided; deferredIdle is a provider idle report it fenced meanwhile.
	// promptAdmittedFromReady restores READY when that prompt is never sent.
	// All three are guarded by promptLifecycleMu.
	promptHandoffGeneration uint64
	promptAdmittedFromReady bool
	deferredIdle            *agentctl.AgentEvent
	// promptTurnID is the durable Kandev turn bound to the currently
	// dispatched prompt. It is snapshotted onto terminal AgentEvents before
	// AgentReady is published, so a queued successor cannot overwrite the
	// completion's attribution while its stream frame is in flight.
	promptTurnID                 string
	promptTurnIDs                map[uint64]string
	promptLifecycleMu            ctxmutex.Mutex
	workflowInvocationMu         sync.RWMutex
	workflowInvocationID         string
	attachedWorkflowInvocationID string
	// scheduledTurnID names the active OpenCode scheduled root run that owns
	// automatic-turn settlement. It is independent of prompt generations so a
	// pending foreground admission cannot be mistaken for the automatic owner.
	scheduledTurnID         string
	scheduledTurnUncertain  bool
	scheduledTurnReason     string
	scheduledTurnRelease    *scheduledTurnRelease
	scheduledTurnPublishing bool
	// cancelEscalatedPromptGeneration identifies a prompt whose cancellation
	// released the execution locally before the agentctl stream closed. The
	// resulting disconnect is expected teardown and must not replace the
	// reusable execution with a failed one.
	cancelEscalatedPromptGeneration atomic.Uint64
	// agentStartedTurnRetired is set only after an agent-started turn has its
	// old provider process and stream owner retired. The next prompt resumes the
	// native conversation when supported, or starts a new conversation otherwise.
	agentStartedTurnRetired atomic.Bool
	// providerTurnEndSequence advances only for accepted explicit terminal
	// evidence, never for a completion inferred from silence.
	providerTurnEndSequence atomic.Uint64

	// recoveryAppliedControlTurnID is the control-server-assigned turn
	// identifier (streams.AgentEvent.ControlTurnID) of a retained turn
	// outcome this execution already applied during re-tracking
	// (AC-EXECUTORS-SURVIVAL-004.2). A later live-delivered event carrying
	// the same identifier is the redelivery design 03 describes -- the
	// backend re-attaching finally unblocks agentctl's parked send of the
	// exact same event the recovery loop already fetched and applied via
	// GetTurnOutcome -- and must be a no-op (AC-EXECUTORS-SURVIVAL-004.4).
	// Zero means "nothing applied via recovery," matching ControlTurnID's
	// own "not retained" zero value, so the check in handleAgentEvent is a
	// single comparison with no separate presence flag needed. atomic
	// because it is set once during recovery (before streams reconnect) but
	// read from the stream-processing goroutine handleAgentEvent runs on.
	recoveryAppliedControlTurnID atomic.Int64

	// recoveredPromptGenerationPending is true when this execution was
	// reconstructed by recovery with a turn believed still in flight (nothing
	// retained per AC-EXECUTORS-SURVIVAL-004.2's outcome peek):
	// promptGeneration was recreated from zero along with the rest of this
	// execution object, so it cannot match the nonzero PromptGeneration the
	// live completion for that pre-restart turn will carry. claimPromptCompletion
	// adopts the event's own PromptGeneration as this execution's generation
	// the first time this flag is observed true, mirroring what
	// applyRecoveredTurnOutcome already does explicitly for a turn that
	// completed while the backend was detached -- there is nothing to
	// supersede yet, since no prompt has ever been dispatched through this
	// object. beginExecutionPrompt clears it the moment a prompt IS
	// dispatched through this object, so a late, genuinely-stale completion
	// from before that dispatch cannot clobber the newly assigned generation.
	recoveredPromptGenerationPending atomic.Bool

	// PrepareResult carries the environment preparation result back to the caller
	// so it can be persisted synchronously before UpdateTaskSession clobbers metadata.
	PrepareResult           *EnvPrepareResult `json:"-"`
	prepareProgressRecorder *prepareProgressRecorder

	// agentctl client for this execution
	agentctl         *agentctl.Client
	agentctlOverride atomic.Pointer[agentctl.Client]
	// agentctlURLFallback is the URL a replacement or detach publishes before it
	// takes agentctlSourceMu's write side, so a concurrent persistence read never
	// reports an empty endpoint for an execution that still has one.
	agentctlURLFallback       atomic.Pointer[string]
	agentctlLifecycleMu       sync.RWMutex
	agentctlSourceMu          sync.RWMutex
	remoteInstanceLifecycleMu ctxmutex.Mutex
	// activeWorkspaceDownloads counts file downloads still streaming from this
	// execution's workspace. Idle suspension must not stop the runtime under them.
	activeWorkspaceDownloads atomic.Int64
	// contextResetMu owns the reset attempt boundary. While a session reset is
	// in flight, bounded setup events and all retired-watch projections are
	// retained until the lifecycle manager commits the new ACP session. A
	// timed-out attempt discards those events and fences later provider use until
	// an explicit restart succeeds.
	// contextResetAdmissionMu is the shared operation lease: ordinary provider
	// operations hold a read lease, while a reset holds the write lease through
	// session replacement, configuration restoration, and ready publication.
	contextResetAdmissionMu      sync.RWMutex
	contextResetMu               sync.Mutex
	contextResetInFlight         bool
	contextResetFenced           bool
	contextResetFenceReason      string
	contextResetRecoveryInFlight bool
	contextResetEvents           []agentctl.AgentEvent
	contextResetSetupEventCount  int
	// agentctlReady records the successful health check independently of the
	// agent process and workspace stream lifecycles. Prepared sessions have a
	// healthy agentctl before either of those is started or attached.
	agentctlReady atomic.Bool

	// Unified workspace stream for shell I/O, git status, and file changes
	workspaceStream   *agentctl.WorkspaceStream
	workspaceStreamMu sync.RWMutex

	// Standalone mode info (when not using Docker)
	standaloneInstanceID string // Instance ID in standalone agentctl
	standalonePort       int    // Port of the standalone execution
	runtimeEpoch         uint64 // Local agentctl generation that owns this execution
	resumeWorkspaceStop  *standaloneResumeStop
	standaloneHostPID    int // Local agentctl process that created this execution

	// IsPassthrough captures the session's mode as decided at session-creation
	// time (TaskSession.IsPassthrough snapshot). StartAgentProcess uses this
	// instead of re-resolving the live profile so a profile that toggles
	// CLIPassthrough after the session was created cannot strand existing
	// sessions in the wrong launch path.
	IsPassthrough bool

	// Passthrough mode info (CLI passthrough without ACP)
	// passthroughLifecycleMu serializes process replacement paths. A workflow
	// context reset and a delayed exit auto-restart must not both replace the
	// same PTY, or the execution can point at the wrong process.
	remotePassthroughMu       sync.Mutex
	remotePassthroughRecordMu sync.Mutex
	remotePassthrough         remotePassthroughState
	sshApprovedEnvKeys        []string
	passthroughLifecycleMu    sync.Mutex
	PassthroughProcessID      string    // Process ID in the interactive runner (empty if not in passthrough mode)
	PassthroughStartedAt      time.Time // When the current passthrough process was launched; used to detect fast-fail exits and skip auto-restart loops
	// passthroughInitialPromptProcessID identifies the fresh PTY process that
	// still needs its initial task prompt through stdin.
	passthroughInitialPromptProcessID string
	// passthroughLaunchUsedResume is true if the current passthrough process was
	// launched via ResumePassthroughSession with the resume flag attached. The
	// fast-fail handler reads this to decide whether to retry once with a fresh
	// command (no resume flag) — covers the "No conversation found to continue"
	// case where the CLI's local conversation history is gone after a backend
	// restart.
	passthroughLaunchUsedResume bool
	// passthroughResumeFailed sticks once a resume launch exits non-zero, so that
	// subsequent ResumePassthroughSession calls (e.g. from EnsurePassthroughExecution
	// when the frontend reconnects its terminal WS) build a fresh command
	// instead of thrashing on the same broken resume flag.
	passthroughResumeFailed bool

	// isResumedSession is true when this execution was created as part of a session resume
	// (e.g., after backend restart). Used by StartAgentProcess to route passthrough sessions
	// to ResumePassthroughSession instead of startPassthroughSession.
	isResumedSession bool
	// A scheduled Office wake can restore a conversation and bring a new prompt.
	// Only the current launch can supply it. Passive recovery must never replay it.
	officeWakePrompt atomic.Pointer[string]
	// An explicitly supplied startup message belongs to one attempt and is transient.
	initialPromptInputMu sync.Mutex
	initialPromptInput   atomic.Pointer[initialPromptInput]
	// attachedExistingCompute records that this attempt attached to runtime
	// storage that already existed instead of allocating it. Recovery retention
	// reads it so a reused workspace is not destroyed with the failed attempt.
	// Conversation-resume intent is a separate fact and never authorizes or
	// prevents destructive cleanup.
	attachedExistingCompute bool
	// provisionedEnvironment records that this launch started replacement
	// compute, so a resume delivered a complete environment.
	provisionedEnvironment bool
	// workspaceHandedOff records that agent start was requested for a session.
	// The task environment then owns the container, so a failed start must not
	// remove it.
	workspaceHandedOff atomic.Bool
	// attemptCreatedAgentctlInstanceID records the exact agentctl helper this
	// attempt created inside retained compute. It authorizes attempt-local
	// cleanup only; an empty value means the helper was adopted or pre-existing.
	// It is never inferred from process reuse and never persisted.
	attemptCreatedAgentctlInstanceID string
	// agentctlControlToken is the process-local control credential paired with
	// an attempt-created helper. It is never persisted.
	agentctlControlToken string
	// suppressBootStatusMessage is set only for silent restart restore, where a
	// boot status would otherwise create a synthetic completed transcript turn.
	suppressBootStatusMessage bool
	// startupRoundAttempt tags the boot message of a retry round launch.
	startupRoundAttempt bool

	// Buffers for accumulating agent response during a prompt. Each buffer
	// carries the parent tool call that owns its current segment so fallback
	// publications cannot lose child ownership across coalescing or append boundaries.
	messageBuffer        strings.Builder
	messageBufferParent  string
	thinkingBuffer       strings.Builder
	thinkingBufferParent string
	messageMu            sync.Mutex
	streamMu             sync.Mutex
	stream               *streamCoalescer

	// Legacy streaming message tracking for agents that omit protocol message IDs.
	// These are set when we create a streaming message and cleared on tool_call/complete.
	currentMessageID      string
	currentMessageParent  string
	currentThinkingID     string
	currentThinkingParent string

	// Protocol message correlation maps source-protocol IDs to Kandev message
	// record IDs. Assistant and thought IDs use separate namespaces so an agent
	// reusing the same source ID cannot merge visible and reasoning content.
	protocolMessageIDs  map[string]string
	protocolThinkingIDs map[string]string
	// lastAssistantMessageIDByGeneration outlives streaming correlation reset
	// until the terminal turn-change record has persisted its reply anchor.
	lastAssistantMessageIDByGeneration map[uint64]string
	// responseAttemptMessageIDs preserves allocation order for assistant and
	// thinking records created since the latest committed response boundary.
	responseAttemptMessageIDs []string
	// assistantHistoryBuffer accumulates assistant chunks in wire order for
	// history-context injection. Tool and completion boundaries persist it as
	// one segment before recording the boundary event.
	assistantHistoryBuffer strings.Builder

	// History-based context injection for agents without native session resume (e.g. Auggie).
	// historyEnabled gates recording and injection; it is enabled by either
	// HistoryContextInjection or NewSessionOnWorkspaceRebind.
	// needsResumeContext is set to true when the session has history that should be injected.
	// resumeContextInjected is set to true after context has been injected into a prompt.
	historyEnabled        bool
	needsResumeContext    bool
	resumeContextInjected bool

	// sessionInitialized is set to true after InitializeAndPrompt completes successfully.
	// Used to distinguish launch-phase failures from normal prompt failures.
	sessionInitialized   bool
	sessionInitializedMu sync.RWMutex

	// Available commands from the agent (for slash command menu)
	availableCommands   []streams.AvailableCommand
	availableCommandsMu sync.RWMutex

	// Cached session mode state (for re-sending on subscribe after page refresh)
	modeState   *CachedModeState
	modeStateMu sync.RWMutex

	// Cached session model state (for re-sending on subscribe after page refresh)
	modelState                   *CachedModelState
	providerDefaultModelState    *CachedModelState
	authoritativeConfigResponses map[string]*CachedModelState
	pendingConfigSettlement      *configSettlement
	sessionConfigurationMu       sync.Mutex
	modelStateMu                 sync.RWMutex

	// Startup model notice window is owned by the execution and scoped to one
	// startup attempt. Admission and settlement serialize through its mutex.
	startupNoticeMu             sync.Mutex
	startupNotice               *startupModelNoticeWindow
	startupNoticeTokenSeq       uint64
	startupNoticeRetiredOrigins map[string]struct{}

	// Cached auth methods from agent_capabilities (for error recovery metadata)
	authMethods   []streams.AuthMethodInfo
	authMethodsMu sync.RWMutex

	// Channel signaled by handleAgentEvent(complete) or stream disconnect to unblock SendPrompt.
	// Buffered (size 1) so the sender never blocks.
	promptDoneCh chan PromptCompletionSignal
	// promptMu keeps exactly one SendPrompt completion waiter and one set of
	// response buffers active for an execution. Agentctl accepts prompt requests
	// asynchronously, so its transport-level gate alone cannot provide this.
	promptMu       sync.Mutex
	promptHandover promptHandover
	// initialDispatchMu fences Office wake binding against initial prompt admission and send.
	initialDispatchMu                      sync.Mutex
	dispatchedPromptPending                atomic.Bool
	idleSuspensionMu                       sync.Mutex
	idleSuspensionInProgress               atomic.Bool
	idleSuspensionAgentStopped             atomic.Bool
	idleSuspensionEvents                   []idleSuspensionEvent
	wakeupHoldMu                           sync.Mutex
	wakeupHold                             *models.WakeupHold
	wakeupHoldLoaded                       bool
	wakeupHoldRetiring                     bool
	wakeupHoldRetirementExitConfirmed      bool
	wakeupHoldRetirementWriteInFlight      bool
	wakeupHoldRetirementPersistencePending bool
	wakeupHoldRetireSnapshot               *cancelPromptSnapshot
	wakeupHoldEvents                       []idleSuspensionEvent
	wakeupHoldGap                          bool
	wakeupHoldLatestWork                   *streams.WorkloadRunObservation
	wakeupHoldNativeBlockedPending         bool
	// Initial-prompt callbacks are installed before StartAgentProcess for
	// model-switch launches. Lifecycle sends the initial prompt asynchronously,
	// so they must be captured before startup begins and consumed once that
	// prompt is accepted or fails before acceptance.
	initialPromptAdmissionCallback     func(context.Context, string, []v1.MessageAttachment) error
	initialPromptDispatchCallback      func()
	initialPromptCompletedCallback     func()
	initialPromptFailureCallback       func()
	initialPromptDispatchCallbackInput *initialPromptInput
	initialPromptDispatchCallbackMu    sync.Mutex
	initialPromptWorkMu                sync.Mutex
	initialPromptWork                  *initialPromptWorkAcceptance

	// Closed when the current SendPrompt returns, so CancelAgent can wait
	// for the in-flight prompt to finish before the caller retries.
	promptFinished   chan struct{}
	promptFinishedMu sync.Mutex

	// deliverySubmissionID identifies the accepted durable prompt currently
	// associated with this execution. It is advisory until agentctl confirms
	// the submission state, but it prevents a stream disconnect from being
	// mistaken for a completed or failed prompt without reconciliation.
	deliverySubmissionID string
	deliverySubmissionMu sync.RWMutex

	// Last time a turn-content event was received (for stall detection).
	// Advanced only by recordActivity for turnContentEventTypes, plus
	// armPromptActivity, markAgentActivity, and recordSteerActivity. A
	// metadata-only event (usage_update, context_window,
	// available_commands_update, session_info_update, ...) does not move it,
	// so a never-started prompt cannot be kept alive by traffic that carries
	// no evidence of a turn.
	lastActivityAt time.Time
	// lastLiveActivityAt belongs to this backend process. Unknown replay may
	// discard restored history but cannot discard activity observed here.
	lastLiveActivityAt time.Time
	// agentEventSincePrompt is armed (false) on each prompt dispatch and set
	// true by the first genuine agent event (recordActivity/handleCompleteEvent)
	// that follows. It lets the stall watchdog distinguish "the agent never
	// produced a single frame for this prompt" from "it worked, then paused" —
	// both cases otherwise bump the same lastActivityAt timestamp.
	agentEventSincePrompt bool
	// providerDiagnosticCandidate and providerDiagnosticText retain the
	// sanitized marked diagnostic for the terminal evidence snapshot. A marked
	// diagnostic does not count as ordinary output, but its text is needed to
	// correlate a failure when stream and failure events are delivered out of order.
	providerDiagnosticCandidate bool
	providerDiagnosticText      string
	// promptActivityEpoch changes when a prompt is armed or a genuine agent
	// event arrives. Stall consumers use it to reject a snapshot that became
	// stale while the event was crossing the bus.
	promptActivityEpoch uint64
	lastActivityAtMu    sync.Mutex
	activeTool          *activeTopLevelTool
	activeToolMu        sync.RWMutex

	// Fires once on the first agent event to publish AgentRunning.
	firstActivityOnce sync.Once

	// Session-level trace span for grouping all operations under one trace
	sessionSpan   trace.Span
	sessionSpanMu sync.RWMutex

	// Startup attempts are generation-bearing so callbacks from the first
	// process cannot fail a replacement process after npm recovery starts.
	// This state has its own mutex because stream setup can run while
	// promptLifecycleMu is held by workspace rebind waiting for readiness.
	startupAttemptGeneration uint64
	startupRecoveryStarted   bool
	startupRecoveryCancelled bool // A stopped execution cannot start another replacement.
	startupRecoveryCancel    context.CancelCauseFunc
	// startupAttemptIDs preserves the recovery identity for each startup
	// generation. The execution ID can be reused by managed-runtime repair, so
	// callbacks must use their captured generation identity instead of the
	// execution's current mutable label.
	startupAttemptIDs                   map[uint64]string
	startupLifecycleMu                  sync.Mutex
	workspaceRebindDisconnectGeneration atomic.Uint64
	workspaceRebindDisconnectObserved   atomic.Bool
	// startupCallbackMu leases the complete callback mutation. Startup
	// replacement and adopted-execution binding take its write lock, so a
	// callback cannot validate one generation and mutate another after the
	// validation lock is released.
	startupCallbackMu sync.RWMutex
}

type initialPromptWorkAcceptance struct {
	promptGeneration  uint64
	startupGeneration uint64
	attemptID         string
	callback          func()
}

func (e *AgentExecution) settleRegistration() {
	if e == nil || e.registrationSettled == nil {
		return
	}
	e.registrationSettledOnce.Do(func() {
		close(e.registrationSettled)
	})
}

func (e *AgentExecution) waitRegistrationSettled(ctx context.Context) error {
	if e == nil || e.registrationSettled == nil {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-e.registrationSettled:
		return nil
	}
}

// SessionSettingsPolicy controls whether startup restores the saved mode/model
// settings or uses settings already held by the provider conversation.
type SessionSettingsPolicy uint8

const (
	// SessionSettingsPolicyStrict reapplies saved selections during startup.
	SessionSettingsPolicyStrict SessionSettingsPolicy = iota
	// SessionSettingsPolicyProviderRestored keeps the existing provider
	// conversation and refuses to create a replacement if it cannot be loaded.
	SessionSettingsPolicyProviderRestored
)

// TaskLaunchScope records the canonical owner of a task session at launch.
// Automation task failure and concurrency remain owned by the coordinator, so
// automation launches do not opt into interactive retained-turn settlement.
// Unknown is retained for legacy callers and opts into no scope-specific policy.
type TaskLaunchScope string

const (
	TaskLaunchScopeUnknown    TaskLaunchScope = ""
	TaskLaunchScopeTask       TaskLaunchScope = "task"
	TaskLaunchScopeOffice     TaskLaunchScope = "office"
	TaskLaunchScopeAutomation TaskLaunchScope = "automation"
)

// OwnerSnapshot returns the immutable durable owner carried by this
// execution. The value is copied so restart reconciliation cannot mutate the
// lifecycle store through a runtime observation.
func (e *AgentExecution) OwnerSnapshot() ExecutionOwner {
	if e == nil {
		return ExecutionOwner{}
	}
	return e.Owner
}

// ExecutionOwnerKind identifies the durable coordinator that owns a runtime
// execution. Task and run owners have different admission and event rules.
type ExecutionOwnerKind string

const (
	ExecutionOwnerTask ExecutionOwnerKind = "task"
	ExecutionOwnerRun  ExecutionOwnerKind = "run"
)

// ExecutionOwner is immutable identity carried through launch and lifecycle
// callbacks. Run-owned executions never need a synthetic task ID.
type ExecutionOwner struct {
	Kind           ExecutionOwnerKind
	WorkspaceID    string
	TaskID         string
	SessionID      string
	RunID          string
	RunSessionID   string
	Attempt        int
	AgentProfileID string
}

// OwnerAdmission is supplied by the durable owner (for example Office) and
// must fail closed when the owner is missing, stale, paused or unreadable.
type OwnerAdmission interface {
	AdmitExecution(ctx context.Context, owner ExecutionOwner) error
}

// ACPSessionID returns the live execution's native provider conversation ID,
// or "" while the execution is unbound.
func (e *AgentExecution) ACPSessionID() string {
	if e == nil {
		return ""
	}
	e.acpSessionIDMu.RLock()
	defer e.acpSessionIDMu.RUnlock()
	return e.acpSessionID
}

// setACPSessionID publishes a native provider conversation ID. Callers must not
// hold the ID lock across I/O, callbacks, or event publication.
func (e *AgentExecution) setACPSessionID(id string) {
	if e == nil {
		return
	}
	e.acpSessionIDMu.Lock()
	e.acpSessionID = id
	e.acpSessionUnprompted = false
	e.acpSessionIDMu.Unlock()
}

// setCreatedACPSessionID publishes a conversation this execution just created.
// A provider may not be able to load it until it has received a prompt.
func (e *AgentExecution) setCreatedACPSessionID(id string) {
	if e == nil {
		return
	}
	e.acpSessionIDMu.Lock()
	e.acpSessionID = id
	e.acpSessionUnprompted = true
	e.acpSessionIDMu.Unlock()
}

func (e *AgentExecution) markACPSessionPrompted() {
	if e == nil {
		return
	}
	e.acpSessionIDMu.Lock()
	e.acpSessionUnprompted = false
	e.acpSessionIDMu.Unlock()
}

func (e *AgentExecution) isACPSessionUnprompted() bool {
	if e == nil {
		return false
	}
	e.acpSessionIDMu.RLock()
	defer e.acpSessionIDMu.RUnlock()
	return e.acpSessionUnprompted
}

// setACPSessionIDIfEmpty fills the ID only while the execution is still
// unbound, keeping the check and assignment under one write lock.
func (e *AgentExecution) setACPSessionIDIfEmpty(id string) {
	if e == nil {
		return
	}
	e.acpSessionIDMu.Lock()
	if e.acpSessionID == "" {
		e.acpSessionID = id
	}
	e.acpSessionIDMu.Unlock()
}

func (e *AgentExecution) setDeliverySubmissionID(id string) {
	if e == nil {
		return
	}
	e.deliverySubmissionMu.Lock()
	e.deliverySubmissionID = id
	e.deliverySubmissionMu.Unlock()
}

func (e *AgentExecution) deliverySubmissionIDSnapshot() string {
	if e == nil {
		return ""
	}
	e.deliverySubmissionMu.RLock()
	defer e.deliverySubmissionMu.RUnlock()
	return e.deliverySubmissionID
}

func (e *AgentExecution) clearDeliverySubmissionID(id string) {
	if e == nil {
		return
	}
	e.deliverySubmissionMu.Lock()
	if id == "" || e.deliverySubmissionID == id {
		e.deliverySubmissionID = ""
	}
	e.deliverySubmissionMu.Unlock()
}

func (e *AgentExecution) isSessionInitialized() bool {
	e.sessionInitializedMu.RLock()
	defer e.sessionInitializedMu.RUnlock()
	return e.sessionInitialized
}

func (e *AgentExecution) setSessionInitialized(value bool) {
	e.sessionInitializedMu.Lock()
	e.sessionInitialized = value
	e.sessionInitializedMu.Unlock()
}

func (e *AgentExecution) setInitialPromptDispatchCallbacks(
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched, onFailure func(),
) {
	e.setInitialPromptDispatchCallbacksForInput(e.initialPromptInput.Load(), beforeAdmission, onDispatched, onFailure)
}

func (e *AgentExecution) setInitialPromptDispatchCallbacksForInput(
	input *initialPromptInput,
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched, onFailure func(),
) {
	e.initialPromptDispatchCallbackMu.Lock()
	e.initialPromptDispatchCallbackInput = input
	e.initialPromptAdmissionCallback = beforeAdmission
	e.initialPromptDispatchCallback = onDispatched
	e.initialPromptFailureCallback = onFailure
	e.initialPromptDispatchCallbackMu.Unlock()
}

func (e *AgentExecution) setInitialPromptCompletionCallback(onCompleted func()) {
	e.initialPromptDispatchCallbackMu.Lock()
	e.initialPromptCompletedCallback = onCompleted
	e.initialPromptDispatchCallbackMu.Unlock()
}

func (e *AgentExecution) takeInitialPromptDispatchCallbacks() (func(context.Context, string, []v1.MessageAttachment) error, func(), func()) {
	e.initialPromptDispatchCallbackMu.Lock()
	beforeAdmission := e.initialPromptAdmissionCallback
	onDispatched := e.initialPromptDispatchCallback
	onFailure := e.initialPromptFailureCallback
	e.initialPromptDispatchCallbackInput = nil
	e.initialPromptAdmissionCallback = nil
	e.initialPromptDispatchCallback = nil
	e.initialPromptFailureCallback = nil
	e.initialPromptDispatchCallbackMu.Unlock()
	return beforeAdmission, onDispatched, onFailure
}

func (e *AgentExecution) takeInitialPromptDispatchCallbacksForInput(
	input *initialPromptInput,
) (func(context.Context, string, []v1.MessageAttachment) error, func(), func(), bool) {
	e.initialPromptInputMu.Lock()
	defer e.initialPromptInputMu.Unlock()
	if e.initialPromptInput.Load() != input {
		return nil, nil, nil, false
	}
	e.initialPromptDispatchCallbackMu.Lock()
	defer e.initialPromptDispatchCallbackMu.Unlock()
	hasCallbacks := e.initialPromptAdmissionCallback != nil ||
		e.initialPromptDispatchCallback != nil || e.initialPromptFailureCallback != nil
	if hasCallbacks && e.initialPromptDispatchCallbackInput != input {
		return nil, nil, nil, false
	}
	beforeAdmission := e.initialPromptAdmissionCallback
	onDispatched := e.initialPromptDispatchCallback
	onFailure := e.initialPromptFailureCallback
	e.initialPromptDispatchCallbackInput = nil
	e.initialPromptAdmissionCallback = nil
	e.initialPromptDispatchCallback = nil
	e.initialPromptFailureCallback = nil
	return beforeAdmission, onDispatched, onFailure, true
}

func (e *AgentExecution) takeInitialPromptCompletionCallback() func() {
	e.initialPromptDispatchCallbackMu.Lock()
	defer e.initialPromptDispatchCallbackMu.Unlock()
	onCompleted := e.initialPromptCompletedCallback
	e.initialPromptCompletedCallback = nil
	return onCompleted
}

func (e *AgentExecution) armInitialPromptWorkAcceptance(
	promptGeneration uint64,
	callback func(),
) (uint64, string) {
	startupGeneration, attemptID := e.startupAttemptIdentitySnapshot()
	if callback == nil {
		return startupGeneration, attemptID
	}
	e.initialPromptWorkMu.Lock()
	e.initialPromptWork = &initialPromptWorkAcceptance{
		promptGeneration:  promptGeneration,
		startupGeneration: startupGeneration,
		attemptID:         attemptID,
		callback:          callback,
	}
	e.initialPromptWorkMu.Unlock()
	return startupGeneration, attemptID
}

func (e *AgentExecution) acceptInitialPromptWork(
	promptGeneration, startupGeneration uint64,
	attemptID string,
) bool {
	e.initialPromptWorkMu.Lock()
	acceptance := e.initialPromptWork
	if acceptance == nil || acceptance.promptGeneration != promptGeneration ||
		acceptance.startupGeneration != startupGeneration || acceptance.attemptID != attemptID {
		e.initialPromptWorkMu.Unlock()
		return false
	}
	e.initialPromptWork = nil
	e.initialPromptWorkMu.Unlock()
	acceptance.callback()
	return true
}

func (e *AgentExecution) clearInitialPromptWorkAcceptance(promptGeneration, startupGeneration uint64, attemptID string) {
	e.initialPromptWorkMu.Lock()
	if acceptance := e.initialPromptWork; acceptance != nil &&
		acceptance.promptGeneration == promptGeneration &&
		acceptance.startupGeneration == startupGeneration && acceptance.attemptID == attemptID {
		e.initialPromptWork = nil
	}
	e.initialPromptWorkMu.Unlock()
}

type activeTopLevelTool struct {
	ToolCallID string
	Name       string
	Title      string
	Status     string
}

func (e *AgentExecution) setActiveTool(tool activeTopLevelTool) {
	e.activeToolMu.Lock()
	e.activeTool = &tool
	e.activeToolMu.Unlock()
}

func (e *AgentExecution) clearActiveTool(toolCallID string) {
	e.activeToolMu.Lock()
	if e.activeTool != nil && e.activeTool.ToolCallID == toolCallID {
		e.activeTool = nil
	}
	e.activeToolMu.Unlock()
}

func (e *AgentExecution) resetActiveTool() {
	e.activeToolMu.Lock()
	e.activeTool = nil
	e.activeToolMu.Unlock()
}

func (e *AgentExecution) activeToolSnapshot() *activeTopLevelTool {
	e.activeToolMu.RLock()
	defer e.activeToolMu.RUnlock()
	if e.activeTool == nil {
		return nil
	}
	tool := *e.activeTool
	return &tool
}

// setRuntimeEnvironment stores a defensive copy of the effective task runtime
// environment. Callers must use RuntimeEnvironment when reading it.
func (e *AgentExecution) setRuntimeEnvironment(env map[string]string) {
	if e == nil {
		return
	}
	e.runtimeEnvMu.Lock()
	e.runtimeEnv = cloneStringMap(env)
	e.runtimeEnvMu.Unlock()
}

// RuntimeEnvironment returns a defensive copy of the effective task runtime
// environment. The lifecycle manager only exposes an execution after the
// caller's task/session ownership check has succeeded.
func (e *AgentExecution) RuntimeEnvironment() map[string]string {
	if e == nil {
		return nil
	}
	e.runtimeEnvMu.RLock()
	env := cloneStringMap(e.runtimeEnv)
	e.runtimeEnvMu.RUnlock()
	return env
}

func (e *AgentExecution) clearRuntimeEnvironment() {
	if e == nil {
		return
	}
	e.runtimeEnvMu.Lock()
	e.runtimeEnv = nil
	e.runtimeEnvMu.Unlock()
}

func (e *AgentExecution) officeProfileID() string {
	if e == nil {
		return ""
	}
	if e.OfficeAgentProfileID != "" {
		return e.OfficeAgentProfileID
	}
	return e.AgentProfileID
}

// PromptCompletionSignal carries the result from a complete event or disconnect.
type PromptCompletionSignal struct {
	StopReason               string
	IsError                  bool
	Uncertain                bool
	Error                    string
	PromptFailureDisposition streams.PromptFailureDisposition
	PromptGeneration         uint64
	StartupGeneration        uint64
}

// RetainedPromptFailureError marks a failed prompt whose lifecycle event owns
// the durable turn settlement. Callers must not settle the session a second
// time while that event is being processed.
type RetainedPromptFailureError struct {
	Message     string
	Disposition streams.PromptFailureDisposition
}

func (e *RetainedPromptFailureError) Error() string {
	if e == nil || e.Message == "" {
		return ErrAgentReported.Error()
	}
	return e.Message
}

func (e *RetainedPromptFailureError) Unwrap() error {
	return ErrAgentReported
}

func (e *AgentExecution) promptGenerationSnapshot() uint64 {
	e.promptLifecycleMu.Lock()
	defer e.promptLifecycleMu.Unlock()
	return e.promptGeneration
}

// markRecoveryTurnOutcomeApplied records turnID as the control-server-
// assigned identifier of a retained turn outcome just applied during
// re-tracking (AC-EXECUTORS-SURVIVAL-004.2). A zero turnID is a no-op: it
// means nothing was retained, and zero is also ControlTurnID's own
// "not retained" value, so recording it would make every ordinary live
// event with an unset ControlTurnID look like a match.
func (e *AgentExecution) markRecoveryTurnOutcomeApplied(turnID int64) {
	if turnID == 0 {
		return
	}
	e.recoveryAppliedControlTurnID.Store(turnID)
}

// isRecoveryDuplicateEvent reports whether event is a live redelivery of a
// turn outcome this execution already applied from a retained read
// (AC-EXECUTORS-SURVIVAL-004.4). An event with no ControlTurnID stamp (the
// overwhelming majority -- only a terminal event that was ever retained
// while detached carries one) never matches.
func (e *AgentExecution) isRecoveryDuplicateEvent(event *agentctl.AgentEvent) bool {
	if event == nil || event.ControlTurnID == 0 {
		return false
	}
	return e.recoveryAppliedControlTurnID.Load() == event.ControlTurnID
}

func (e *AgentExecution) armPromptActivity() {
	e.lastActivityAtMu.Lock()
	e.lastActivityAt = time.Now()
	e.lastLiveActivityAt = e.lastActivityAt
	e.agentEventSincePrompt = false
	e.providerDiagnosticCandidate = false
	e.providerDiagnosticText = ""
	e.promptActivityEpoch++
	e.lastActivityAtMu.Unlock()
}

func (e *AgentExecution) markAgentActivity() {
	e.lastActivityAtMu.Lock()
	e.lastActivityAt = time.Now()
	e.lastLiveActivityAt = e.lastActivityAt
	e.agentEventSincePrompt = true
	e.promptActivityEpoch++
	e.lastActivityAtMu.Unlock()
}

// armAcceptedPromptActivity starts the silence interval at acceptance only when
// the current generation has not already produced output.
func (e *AgentExecution) armAcceptedPromptActivity() {
	e.lastActivityAtMu.Lock()
	defer e.lastActivityAtMu.Unlock()
	if e.agentEventSincePrompt {
		return
	}
	e.lastActivityAt = time.Now()
	e.lastLiveActivityAt = e.lastActivityAt
	e.promptActivityEpoch++
}

// markRecoveredAgentActivity records output and advances the activity epoch
// using the retained observation time, never the time of replay.
func (e *AgentExecution) markRecoveredAgentActivity(at *time.Time) {
	e.lastActivityAtMu.Lock()
	e.setRecoveredActivityAtLocked(at)
	e.agentEventSincePrompt = true
	e.promptActivityEpoch++
	e.lastActivityAtMu.Unlock()
}

const idleActivityMetadataKey = "idle_activity"

func (e *AgentExecution) restoreIdleActivity(metadata map[string]interface{}) {
	snapshot, ok := metadata[idleActivityMetadataKey].(map[string]interface{})
	if !ok || getMetadataString(snapshot, "execution_id") != e.ID {
		return
	}
	at, err := time.Parse(time.RFC3339Nano, getMetadataString(snapshot, "activity_at"))
	if err != nil || at.IsZero() || at.After(time.Now()) {
		return
	}
	e.lastActivityAtMu.Lock()
	e.lastActivityAt = at
	e.promptActivityEpoch++
	e.lastActivityAtMu.Unlock()
}

// Unknown replay time discards uncertain restored history while preserving
// observations made by this backend. Without live activity, the idle owner
// starts a full interval at the first settled observation.
func (e *AgentExecution) setRecoveredActivityAtLocked(at *time.Time) {
	if at == nil || at.IsZero() || at.After(time.Now()) {
		e.lastActivityAt = e.lastLiveActivityAt
		return
	}
	if at.After(e.lastActivityAt) {
		e.lastActivityAt = *at
	}
}

func (e *AgentExecution) markLifecycleActivity() {
	e.lastActivityAtMu.Lock()
	e.lastActivityAt = time.Now()
	e.lastLiveActivityAt = e.lastActivityAt
	e.promptActivityEpoch++
	e.lastActivityAtMu.Unlock()
}

func (e *AgentExecution) promptActivitySnapshot() (time.Time, bool, uint64) {
	e.lastActivityAtMu.Lock()
	defer e.lastActivityAtMu.Unlock()
	return e.lastActivityAt, e.agentEventSincePrompt, e.promptActivityEpoch
}

// promptAttemptEvidenceSnapshot captures the replay-safety state before a
// terminal completion handler marks that completion as activity. A genuine
// turn-content event is deliberately conservative evidence of both output and
// effects because lifecycle does not own the downstream persistence boundary.
func (e *AgentExecution) promptAttemptEvidenceSnapshot() PromptAttemptEvidence {
	e.lastActivityAtMu.Lock()
	defer e.lastActivityAtMu.Unlock()
	return PromptAttemptEvidence{
		EvidenceKnown:               true,
		OutputObserved:              e.agentEventSincePrompt,
		EffectObserved:              e.agentEventSincePrompt,
		ProviderDiagnosticCandidate: e.providerDiagnosticCandidate,
		ProviderDiagnosticText:      e.providerDiagnosticText,
	}
}

func (e *AgentExecution) promptActivityEpochSnapshot() uint64 {
	e.lastActivityAtMu.Lock()
	defer e.lastActivityAtMu.Unlock()
	return e.promptActivityEpoch
}

// beginStartupAttempt starts a generation for a new ACP process. Generation
// zero is reserved for executions that predate startup tracking.
func (e *AgentExecution) beginStartupAttempt() uint64 {
	return e.beginStartupAttemptWithID("")
}

func (e *AgentExecution) beginStartupAttemptWithID(attemptID string) uint64 {
	e.startupCallbackMu.Lock()
	defer e.startupCallbackMu.Unlock()
	e.startupLifecycleMu.Lock()
	defer e.startupLifecycleMu.Unlock()
	e.SessionSettingsProjectionPolicy = e.SessionSettingsPolicy
	e.invalidateDeliveryStartupDialLocked()
	e.startupAttemptGeneration++
	e.startupRecoveryStarted = false
	e.recordStartupAttemptIDLocked(e.startupAttemptGeneration, attemptID)
	return e.startupAttemptGeneration
}

func (e *AgentExecution) setSessionSettingsStartupPolicy(policy SessionSettingsPolicy) {
	if e == nil {
		return
	}
	e.startupCallbackMu.Lock()
	defer e.startupCallbackMu.Unlock()
	e.startupLifecycleMu.Lock()
	defer e.startupLifecycleMu.Unlock()
	e.SessionSettingsPolicy = policy
	e.SessionSettingsProjectionPolicy = policy
}

func (e *AgentExecution) sessionSettingsProjectionPolicy() SessionSettingsPolicy {
	if e == nil {
		return SessionSettingsPolicyStrict
	}
	e.startupLifecycleMu.Lock()
	defer e.startupLifecycleMu.Unlock()
	return e.SessionSettingsProjectionPolicy
}

func (e *AgentExecution) sessionSettingsStartupPolicy() SessionSettingsPolicy {
	if e == nil {
		return SessionSettingsPolicyStrict
	}
	e.startupLifecycleMu.Lock()
	defer e.startupLifecycleMu.Unlock()
	return e.SessionSettingsPolicy
}

func (e *AgentExecution) beginStartupAttemptPreservingIdentity() uint64 {
	e.startupCallbackMu.Lock()
	defer e.startupCallbackMu.Unlock()
	e.startupLifecycleMu.Lock()
	defer e.startupLifecycleMu.Unlock()
	e.SessionSettingsProjectionPolicy = e.SessionSettingsPolicy
	attemptID := e.startupAttemptIDs[e.startupAttemptGeneration]
	if attemptID == "" {
		attemptID = e.ResumeAttemptID
	}
	e.invalidateDeliveryStartupDialLocked()
	e.startupAttemptGeneration++
	e.startupRecoveryStarted = false
	e.recordStartupAttemptIDLocked(e.startupAttemptGeneration, attemptID)
	return e.startupAttemptGeneration
}

func (e *AgentExecution) expectWorkspaceRebindDisconnect(generation uint64) {
	e.workspaceRebindDisconnectObserved.Store(false)
	e.workspaceRebindDisconnectGeneration.Store(generation + 1)
}

func (e *AgentExecution) clearWorkspaceRebindDisconnectExpectation() {
	e.workspaceRebindDisconnectGeneration.Store(0)
	e.workspaceRebindDisconnectObserved.Store(false)
}

func (e *AgentExecution) isExpectedWorkspaceRebindDisconnect(generation uint64) bool {
	return e.workspaceRebindDisconnectGeneration.Load() == generation+1
}

func (e *AgentExecution) recordExpectedWorkspaceRebindDisconnect(generation uint64) bool {
	if !e.isExpectedWorkspaceRebindDisconnect(generation) {
		return false
	}
	e.workspaceRebindDisconnectObserved.Store(true)
	return true
}

// beginStartupRecovery advances the startup generation exactly once. The
// caller uses the returned generation when wiring the replacement streams.
func (e *AgentExecution) beginStartupRecovery() (uint64, bool) {
	return e.beginStartupRecoveryWithCancel(nil)
}

// beginStartupRecoveryWithCancel registers recovery cancellation with its execution owner.
func (e *AgentExecution) beginStartupRecoveryWithCancel(cancel context.CancelCauseFunc) (uint64, bool) {
	e.startupCallbackMu.Lock()
	defer e.startupCallbackMu.Unlock()
	e.startupLifecycleMu.Lock()
	defer e.startupLifecycleMu.Unlock()
	if e.startupRecoveryStarted || e.startupRecoveryCancelled {
		return e.startupAttemptGeneration, false
	}
	e.startupRecoveryStarted = true
	e.startupRecoveryCancel = cancel
	e.invalidateDeliveryStartupDialLocked()
	e.startupAttemptGeneration++
	currentAttemptID := e.startupAttemptIDs[e.startupAttemptGeneration-1]
	e.recordStartupAttemptIDLocked(e.startupAttemptGeneration, currentAttemptID)
	return e.startupAttemptGeneration, true
}

func (e *AgentExecution) cancelStartupRecovery() {
	if e == nil {
		return
	}
	e.startupLifecycleMu.Lock()
	e.startupRecoveryCancelled = true
	cancel := e.startupRecoveryCancel
	e.startupLifecycleMu.Unlock()
	if cancel != nil {
		cancel(context.Canceled)
	}
}

func (e *AgentExecution) recordStartupAttemptIDLocked(generation uint64, attemptID string) {
	if attemptID == "" {
		attemptID = e.ResumeAttemptID
	}
	if e.startupAttemptIDs == nil {
		e.startupAttemptIDs = make(map[uint64]string)
	}
	e.startupAttemptIDs[generation] = attemptID
	// Keep a small bounded history so delayed callbacks can still be attributed
	// without retaining every retry for the execution lifetime.
	if generation > 8 {
		delete(e.startupAttemptIDs, generation-8)
	}
}

// bindStartupAttemptIDWithLease assigns a recovery identity to the current
// startup generation. It lets a prompt-owned resume adopt an execution whose
// stream was started by an earlier ordinary launch without accepting a new
// stream or changing the generation that its callbacks already captured.
func (e *AgentExecution) bindStartupAttemptIDWithLease(attemptID string) bool {
	if e == nil || attemptID == "" {
		return false
	}
	e.startupLifecycleMu.Lock()
	defer e.startupLifecycleMu.Unlock()
	e.recordStartupAttemptIDLocked(e.startupAttemptGeneration, attemptID)
	return true
}

func (e *AgentExecution) currentStartupAttemptID() string {
	if e == nil {
		return ""
	}
	e.startupLifecycleMu.Lock()
	defer e.startupLifecycleMu.Unlock()
	if attemptID, ok := e.startupAttemptIDs[e.startupAttemptGeneration]; ok {
		return attemptID
	}
	return e.ResumeAttemptID
}

func (e *AgentExecution) startupAttemptIdentitySnapshot() (uint64, string) {
	if e == nil {
		return 0, ""
	}
	e.startupLifecycleMu.Lock()
	defer e.startupLifecycleMu.Unlock()
	attemptID := e.startupAttemptIDs[e.startupAttemptGeneration]
	if attemptID == "" {
		attemptID = e.ResumeAttemptID
	}
	return e.startupAttemptGeneration, attemptID
}

func (e *AgentExecution) finishStartupRecovery() {
	e.startupLifecycleMu.Lock()
	e.startupRecoveryStarted = false
	e.startupRecoveryCancel = nil
	e.startupLifecycleMu.Unlock()
}

func (e *AgentExecution) startupAttemptSnapshot() uint64 {
	e.startupLifecycleMu.Lock()
	defer e.startupLifecycleMu.Unlock()
	return e.startupAttemptGeneration
}

// StartupAttemptGeneration returns the generation that fences callbacks from
// the execution's active startup and stream attempt.
func (e *AgentExecution) StartupAttemptGeneration() uint64 {
	return e.startupAttemptSnapshot()
}

func (e *AgentExecution) restoreSessionSettingsSource(
	sourceGeneration uint64,
	attemptID string,
	projectionPolicy SessionSettingsPolicy,
) {
	if e == nil {
		return
	}
	e.startupCallbackMu.Lock()
	defer e.startupCallbackMu.Unlock()
	e.startupLifecycleMu.Lock()
	defer e.startupLifecycleMu.Unlock()
	e.invalidateDeliveryStartupDialLocked()
	e.startupAttemptGeneration = sourceGeneration
	e.startupAttemptIDs = nil
	e.startupRecoveryStarted = false
	e.ResumeAttemptID = attemptID
	e.SessionSettingsProjectionPolicy = projectionPolicy
	e.recordStartupAttemptIDLocked(sourceGeneration, attemptID)
}

func (e *AgentExecution) startupGenerationForAttemptID(attemptID string) (uint64, bool) {
	if e == nil || attemptID == "" {
		return 0, false
	}
	e.startupLifecycleMu.Lock()
	defer e.startupLifecycleMu.Unlock()
	for generation, candidate := range e.startupAttemptIDs {
		if candidate == attemptID {
			return generation, true
		}
	}
	return 0, false
}

func (e *AgentExecution) acceptsStartupAttempt(generation uint64) bool {
	e.startupLifecycleMu.Lock()
	defer e.startupLifecycleMu.Unlock()
	return e.startupAttemptGeneration == generation
}

// withStartupAttempt leases one callback's immutable startup identity through
// all of its state and publication work. A generation check by itself is not
// sufficient because a replacement can advance the generation immediately
// after that check and before the callback mutates buffers or status.
func (e *AgentExecution) withStartupAttempt(generation uint64, callback func(attemptID string)) bool {
	if e == nil || callback == nil {
		return false
	}
	e.startupCallbackMu.RLock()
	defer e.startupCallbackMu.RUnlock()
	e.startupLifecycleMu.Lock()
	if e.startupAttemptGeneration != generation {
		e.startupLifecycleMu.Unlock()
		return false
	}
	attemptID := e.startupAttemptIDs[generation]
	if attemptID == "" {
		attemptID = e.ResumeAttemptID
	}
	e.startupLifecycleMu.Unlock()
	callback(attemptID)
	return true
}

// signalPromptCompletionForStartupGeneration claims the current startup
// generation and enqueues its completion signal as one ownership operation.
// A stream can finish its generation check just before recovery advances the
// execution, so checking and sending under the same mutex prevents an old
// stream from publishing into the replacement prompt's channel.
func (e *AgentExecution) signalPromptCompletionForStartupGeneration(
	startupGeneration uint64,
	signal PromptCompletionSignal,
) bool {
	if e == nil {
		return false
	}
	e.startupCallbackMu.RLock()
	defer e.startupCallbackMu.RUnlock()
	return e.signalPromptCompletionForStartupGenerationLeased(startupGeneration, signal)
}

// signalPromptCompletionForStartupGenerationLeased is called by a callback
// that already holds startupCallbackMu. Keeping the implementation separate
// avoids recursive read-lock acquisition when a writer is waiting.
func (e *AgentExecution) signalPromptCompletionForStartupGenerationLeased(
	startupGeneration uint64,
	signal PromptCompletionSignal,
) bool {
	if e == nil {
		return false
	}
	e.startupLifecycleMu.Lock()
	defer e.startupLifecycleMu.Unlock()
	if e.startupAttemptGeneration != startupGeneration {
		return false
	}
	signal.StartupGeneration = startupGeneration
	select {
	case e.promptDoneCh <- signal:
	default:
	}
	return true
}

func (e *AgentExecution) promptTurnIDSnapshot() string {
	if e == nil {
		return ""
	}
	e.promptLifecycleMu.Lock()
	defer e.promptLifecycleMu.Unlock()
	return e.promptTurnID
}

// promptTurnIDForEvent only inherits a dispatched turn while the event has
// dispatch ownership or a prompt is pending. Native async activity has no such
// owner; the orchestrator captures its active turn at the readiness boundary.
func (e *AgentExecution) promptTurnIDForEvent(event agentctl.AgentEvent) string {
	if event.TurnID != "" || e == nil || event.ParentToolCallID != "" {
		return event.TurnID
	}
	e.promptLifecycleMu.Lock()
	defer e.promptLifecycleMu.Unlock()
	if event.PromptGeneration != 0 {
		if turnID := e.promptTurnIDs[event.PromptGeneration]; turnID != "" {
			return turnID
		}
		// A surviving prompt keeps its restored turn while the first live
		// completion adopts its generation. New dispatch clears this allowance.
		if event.PromptGeneration != e.promptGeneration && !e.recoveredPromptGenerationPending.Load() {
			return ""
		}
	}
	if event.PromptGeneration != 0 || event.DeliverySubmissionID != "" || e.dispatchedPromptPending.Load() {
		if toolOutputDoesNotInheritPromptTurn(event) {
			return ""
		}
		return e.promptTurnID
	}
	return ""
}

// toolOutputDoesNotInheritPromptTurn keeps unnumbered tool output from
// borrowing a pending prompt's turn. Current-prompt updates carry their prompt
// generation; generation-zero output can be late cancelled-command history and
// must keep its original canonical ownership.
func toolOutputDoesNotInheritPromptTurn(event agentctl.AgentEvent) bool {
	if event.PromptGeneration != 0 || event.DeliverySubmissionID != "" {
		return false
	}
	return event.Type == streams.EventTypeToolUpdate || event.Type == streams.EventTypeShellOutputUpdate
}

func (e *AgentExecution) promptTurnIDForGeneration(generation uint64) string {
	if e == nil || generation == 0 {
		return ""
	}
	e.promptLifecycleMu.Lock()
	defer e.promptLifecycleMu.Unlock()
	return e.promptTurnIDs[generation]
}

func (e *AgentExecution) setPromptTurnID(turnID string) {
	if e == nil {
		return
	}
	e.promptLifecycleMu.Lock()
	e.promptTurnID = turnID
	e.promptLifecycleMu.Unlock()
}

func (e *AgentExecution) setWorkflowInvocationID(turnID string) {
	if e == nil {
		return
	}
	e.workflowInvocationMu.Lock()
	e.workflowInvocationID = turnID
	e.workflowInvocationMu.Unlock()
}

func (e *AgentExecution) workflowInvocationIDValue() string {
	if e == nil {
		return ""
	}
	e.workflowInvocationMu.RLock()
	defer e.workflowInvocationMu.RUnlock()
	return e.workflowInvocationID
}

func (e *AgentExecution) markWorkflowInvocationAttached(turnID string) {
	if e == nil {
		return
	}
	e.workflowInvocationMu.Lock()
	e.attachedWorkflowInvocationID = turnID
	e.workflowInvocationMu.Unlock()
}

func (e *AgentExecution) workflowInvocationAttachedID() string {
	if e == nil {
		return ""
	}
	e.workflowInvocationMu.RLock()
	defer e.workflowInvocationMu.RUnlock()
	return e.attachedWorkflowInvocationID
}

// currentAgentCtlClient returns the unpinned client snapshot. Callers must
// already hold agentctlLifecycleMu, agentctlSourceMu (at least a TryRLock),
// or be implementing the scoped lease.
func (ae *AgentExecution) currentAgentCtlClient() *agentctl.Client {
	if ae == nil {
		return nil
	}
	if current := ae.agentctlOverride.Load(); current != nil {
		return current
	}
	return ae.agentctl
}

// AcquireAgentCtlClient pins the current client for one bounded operation.
// Remote replacement takes the write side before publishing a client, while
// terminal stop takes it while closing and detaching the client. An in-flight
// operation therefore never observes its client being closed underneath it.
// Callers must invoke the returned release function as soon as the bounded
// client operation finishes.
func (ae *AgentExecution) AcquireAgentCtlClient() (*agentctl.Client, func()) {
	if ae == nil {
		return nil, func() {}
	}
	ae.agentctlLifecycleMu.RLock()
	client := ae.currentAgentCtlClient()
	if client == nil {
		ae.agentctlLifecycleMu.RUnlock()
		return nil, func() {}
	}
	return client, ae.agentctlLifecycleMu.RUnlock
}

// acquireAgentCtlClientContext is AcquireAgentCtlClient for optional work: it
// gives up when ctx ends instead of waiting behind a replacement or stop.
func (ae *AgentExecution) acquireAgentCtlClientContext(ctx context.Context) (*agentctl.Client, func(), error) {
	if err := waitForContextResetLease(ctx, ae.agentctlLifecycleMu.TryRLock); err != nil {
		return nil, func() {}, err
	}
	client := ae.currentAgentCtlClient()
	if client == nil {
		ae.agentctlLifecycleMu.RUnlock()
		return nil, func() {}, nil
	}
	return client, ae.agentctlLifecycleMu.RUnlock, nil
}

// withAgentCtlClient keeps a workspace callback scoped to the client that
// opened its stream. Holding the read lease through callback publication
// fences it against a concurrent client replacement or detach.
func (ae *AgentExecution) withAgentCtlClient(client *agentctl.Client, callback func()) bool {
	if ae == nil || client == nil || callback == nil {
		return false
	}
	ae.agentctlSourceMu.RLock()
	defer ae.agentctlSourceMu.RUnlock()
	if ae.currentAgentCtlClient() != client {
		return false
	}
	callback()
	return true
}

// publishAgentctlURL records the URL that reads must fall back to while a
// client replacement or detach holds agentctlSourceMu's write side. Detach
// retains the installed URL until the client is cleared, so persistence cannot
// blank a still-installed endpoint while a workspace callback delays detach.
func (ae *AgentExecution) publishAgentctlURL(url string) {
	if ae == nil {
		return
	}
	ae.agentctlURLFallback.Store(&url)
}

// replaceAgentctlClient atomically publishes a replacement connection while
// retaining the construction-time field for test/source compatibility.
func (ae *AgentExecution) replaceAgentctlClient(client *agentctl.Client) *agentctl.Client {
	if ae == nil || client == nil {
		return nil
	}
	ae.publishAgentctlURL(client.BaseURL())
	ae.agentctlSourceMu.Lock()
	defer ae.agentctlSourceMu.Unlock()
	return ae.replaceAgentctlClientLocked(client)
}

// replaceAgentctlClientLocked publishes under the caller's source write lease.
func (ae *AgentExecution) replaceAgentctlClientLocked(client *agentctl.Client) *agentctl.Client {
	previous := ae.currentAgentCtlClient()
	ae.agentctlOverride.Store(client)
	return previous
}

// detachAgentctlClient clears every lookup tier after terminal teardown.
// Callers must hold agentctlLifecycleMu for writing.
func (ae *AgentExecution) detachAgentctlClient() {
	if ae == nil {
		return
	}
	url := ""
	if client := ae.currentAgentCtlClient(); client != nil {
		url = client.BaseURL()
	}
	ae.publishAgentctlURL(url)
	ae.agentctlSourceMu.Lock()
	defer ae.agentctlSourceMu.Unlock()
	ae.agentctl = nil
	ae.agentctlOverride.Store(nil)
	ae.publishAgentctlURL("")
}

// MarkAgentctlReady records that agentctl passed its startup health check.
func (ae *AgentExecution) MarkAgentctlReady() {
	ae.agentctlReady.Store(true)
}

// IsAgentctlReady reports whether agentctl passed its startup health check.
func (ae *AgentExecution) IsAgentctlReady() bool {
	return ae.agentctlReady.Load()
}

// AgentctlURL returns the base URL of the agentctl HTTP server for this
// execution. Returns an empty string when no agentctl client is set (e.g.
// before the execution has been wired to an agentctl instance).
//
// It never blocks and never takes the client lease. Persistence reads it under
// the execution store lock, possibly from a caller that already holds a read
// lease, and a terminal stop may be waiting for the lease's write side. The
// base URL is immutable per client, so an atomic or try-locked snapshot is
// enough. While a replacement or detach holds the source write side, the read
// returns the URL that writer published before taking it, so a concurrent
// persistence write never blanks a live endpoint.
func (ae *AgentExecution) AgentctlURL() string {
	if ae == nil {
		return ""
	}
	if client := ae.agentctlOverride.Load(); client != nil {
		return client.BaseURL()
	}
	if !ae.agentctlSourceMu.TryRLock() {
		if url := ae.agentctlURLFallback.Load(); url != nil {
			return *url
		}
		return ""
	}
	defer ae.agentctlSourceMu.RUnlock()
	if client := ae.currentAgentCtlClient(); client != nil {
		return client.BaseURL()
	}
	return ""
}

// SetWorkspaceStream sets the unified workspace stream for this execution
func (ae *AgentExecution) SetWorkspaceStream(ws *agentctl.WorkspaceStream) {
	ae.workspaceStreamMu.Lock()
	defer ae.workspaceStreamMu.Unlock()
	ae.workspaceStream = ws
}

// ClearWorkspaceStream clears the workspace stream if it is still the active stream.
func (ae *AgentExecution) ClearWorkspaceStream(ws *agentctl.WorkspaceStream) {
	ae.workspaceStreamMu.Lock()
	defer ae.workspaceStreamMu.Unlock()
	if ae.workspaceStream == ws {
		ae.workspaceStream = nil
	}
}

// GetWorkspaceStream returns the unified workspace stream for this execution
func (ae *AgentExecution) GetWorkspaceStream() *agentctl.WorkspaceStream {
	ae.workspaceStreamMu.RLock()
	defer ae.workspaceStreamMu.RUnlock()
	return ae.workspaceStream
}

// SetAvailableCommands sets the available commands for this execution
func (ae *AgentExecution) SetAvailableCommands(commands []streams.AvailableCommand) {
	ae.availableCommandsMu.Lock()
	defer ae.availableCommandsMu.Unlock()
	ae.availableCommands = commands
}

// GetAvailableCommands returns the available commands for this execution
func (ae *AgentExecution) GetAvailableCommands() []streams.AvailableCommand {
	ae.availableCommandsMu.RLock()
	defer ae.availableCommandsMu.RUnlock()
	return ae.availableCommands
}

// CachedModeState holds the last-known session mode state for re-sending on subscribe.
type CachedModeState struct {
	CurrentModeID  string
	AvailableModes []streams.SessionModeInfo
}

// CachedModelState holds the last-known session model state for re-sending on subscribe.
type CachedModelState struct {
	CurrentModelID            string
	Models                    []streams.SessionModelInfo
	ConfigOptions             []streams.ConfigOption
	ConfigSource              string
	ConfigID                  string
	SessionSettingsGeneration uint64
	ConfigOptionsComplete     bool
	ConfigOptionsDisplayOnly  bool
	VerifiedConfigOptionIDs   []string
	// ConfigOptionsSettled is true after startup config application has a
	// complete provider snapshot, including snapshots with no options.
	ConfigOptionsSettled bool
}

type configSettlement struct {
	configID        string
	providerDefault *CachedModelState
}

// SetModeState caches the session mode state on this execution.
func (ae *AgentExecution) SetModeState(state *CachedModeState) {
	ae.modeStateMu.Lock()
	defer ae.modeStateMu.Unlock()
	ae.modeState = state
}

// GetModeState returns the cached session mode state.
func (ae *AgentExecution) GetModeState() *CachedModeState {
	ae.modeStateMu.RLock()
	defer ae.modeStateMu.RUnlock()
	return ae.modeState
}

// SetModelState caches the session model state on this execution.
func (ae *AgentExecution) SetModelState(state *CachedModelState) {
	ae.modelStateMu.Lock()
	defer ae.modelStateMu.Unlock()
	ae.modelState = state
	ae.captureProviderDefaultModelState(state)
	ae.cacheAuthoritativeConfigResponse(state)
}

// SettleConfigOptions pairs the initial provider defaults with the live state
// after the final startup RPC. When that response is still in flight, it keeps
// both values until the stream dispatcher receives the matching update.
func (ae *AgentExecution) SettleConfigOptions(
	configID string,
	providerDefault *CachedModelState,
) (*CachedModelState, *CachedModelState, bool) {
	ae.modelStateMu.Lock()
	defer ae.modelStateMu.Unlock()
	providerDefault = cloneCachedModelState(providerDefault)
	if providerDefault == nil {
		providerDefault = cloneCachedModelState(ae.providerDefaultModelState)
	}
	if configID == "" {
		if ae.modelState == nil {
			ae.pendingConfigSettlement = &configSettlement{providerDefault: providerDefault}
			return nil, nil, false
		}
		state := cloneCachedModelState(ae.modelState)
		if providerDefault == nil {
			providerDefault = state
		}
		return providerDefault, state, true
	}
	if response := ae.consumeAuthoritativeConfigResponse(configID); response != nil {
		if providerDefault == nil {
			providerDefault = response
		}
		return providerDefault, cloneCachedModelState(ae.modelState), true
	}
	ae.pendingConfigSettlement = &configSettlement{
		configID: configID, providerDefault: providerDefault,
	}
	return nil, nil, false
}

// SetModelStateApplyingSettlement caches provider state and applies a pending
// startup settlement exactly once when stream delivery lagged initialization.
func (ae *AgentExecution) SetModelStateApplyingSettlement(state *CachedModelState) (*CachedModelState, bool) {
	ae.modelStateMu.Lock()
	defer ae.modelStateMu.Unlock()
	ae.modelState = state
	ae.captureProviderDefaultModelState(state)
	ae.cacheAuthoritativeConfigResponse(state)

	settlement := ae.pendingConfigSettlement
	if settlement == nil {
		return state, false
	}
	if settlement.configID == "" {
		ae.pendingConfigSettlement = nil
		state.ConfigOptionsSettled = true
		if settlement.providerDefault != nil {
			settled := cloneCachedModelState(settlement.providerDefault)
			settled.ConfigOptionsSettled = true
			return settled, true
		}
		return state, true
	}
	response := ae.consumeAuthoritativeConfigResponse(settlement.configID)
	if response == nil {
		return state, false
	}
	ae.pendingConfigSettlement = nil
	state.ConfigOptionsSettled = true
	if settlement.providerDefault != nil {
		settled := cloneCachedModelState(settlement.providerDefault)
		settled.ConfigOptionsSettled = true
		return settled, true
	}
	if ae.providerDefaultModelState != nil {
		settled := cloneCachedModelState(ae.providerDefaultModelState)
		settled.ConfigOptionsSettled = true
		return settled, true
	}
	response.ConfigOptionsSettled = true
	return response, true
}

func (ae *AgentExecution) captureProviderDefaultModelState(state *CachedModelState) {
	if ae.providerDefaultModelState == nil && state != nil && len(state.ConfigOptions) > 0 {
		ae.providerDefaultModelState = cloneCachedModelState(state)
	}
}

func (ae *AgentExecution) cacheAuthoritativeConfigResponse(state *CachedModelState) {
	if state == nil || state.ConfigSource != "provider_response" || state.ConfigID == "" {
		return
	}
	if ae.authoritativeConfigResponses == nil {
		ae.authoritativeConfigResponses = make(map[string]*CachedModelState)
	}
	ae.authoritativeConfigResponses[state.ConfigID] = cloneCachedModelState(state)
}

func (ae *AgentExecution) consumeAuthoritativeConfigResponse(configID string) *CachedModelState {
	response := ae.authoritativeConfigResponses[configID]
	delete(ae.authoritativeConfigResponses, configID)
	return response
}

func cloneCachedModelState(state *CachedModelState) *CachedModelState {
	if state == nil {
		return nil
	}
	cloned := *state
	cloned.Models = append([]streams.SessionModelInfo(nil), state.Models...)
	cloned.ConfigOptions = append([]streams.ConfigOption(nil), state.ConfigOptions...)
	cloned.VerifiedConfigOptionIDs = append([]string(nil), state.VerifiedConfigOptionIDs...)
	for i := range cloned.ConfigOptions {
		cloned.ConfigOptions[i].Options = append(
			[]streams.ConfigOptionValue(nil),
			state.ConfigOptions[i].Options...,
		)
	}
	return &cloned
}

func cachedModelStateFromStream(state *streams.SessionModelState) *CachedModelState {
	return &CachedModelState{
		CurrentModelID:            state.CurrentModelID,
		Models:                    state.Models,
		ConfigOptions:             state.ConfigOptions,
		SessionSettingsGeneration: state.SessionSettingsGeneration,
		ConfigOptionsComplete:     state.ConfigOptionsComplete,
		ConfigOptionsDisplayOnly:  state.ConfigOptionsDisplayOnly,
		VerifiedConfigOptionIDs:   state.VerifiedConfigOptionIDs,
		ConfigOptionsSettled:      state.ConfigOptionsSettled,
	}
}

// GetModelState returns the cached session model state.
func (ae *AgentExecution) GetModelState() *CachedModelState {
	ae.modelStateMu.RLock()
	defer ae.modelStateMu.RUnlock()
	return cloneCachedModelState(ae.modelState)
}

// SetAuthMethods caches the auth methods on this execution.
func (ae *AgentExecution) SetAuthMethods(methods []streams.AuthMethodInfo) {
	ae.authMethodsMu.Lock()
	defer ae.authMethodsMu.Unlock()
	ae.authMethods = methods
}

// GetAuthMethods returns the cached auth methods for this execution.
func (ae *AgentExecution) GetAuthMethods() []streams.AuthMethodInfo {
	ae.authMethodsMu.RLock()
	defer ae.authMethodsMu.RUnlock()
	return ae.authMethods
}

// SetSessionSpan stores the session-level trace span on the execution.
func (ae *AgentExecution) SetSessionSpan(span trace.Span) {
	ae.sessionSpanMu.Lock()
	defer ae.sessionSpanMu.Unlock()
	ae.sessionSpan = span
}

// SessionTraceContext returns a context carrying the session span for creating child spans.
// Uses context.Background() so the span lifetime is independent of request cancellation.
// Returns plain context.Background() when no session span is set (no-op safe).
func (ae *AgentExecution) SessionTraceContext() context.Context {
	ae.sessionSpanMu.RLock()
	defer ae.sessionSpanMu.RUnlock()
	if ae.sessionSpan == nil {
		return context.Background()
	}
	return trace.ContextWithSpan(context.Background(), ae.sessionSpan)
}

// EndSessionSpan ends the session-level trace span if one exists. Idempotent.
func (ae *AgentExecution) EndSessionSpan() {
	ae.sessionSpanMu.Lock()
	defer ae.sessionSpanMu.Unlock()
	if ae.sessionSpan != nil {
		ae.sessionSpan.End()
		ae.sessionSpan = nil
	}
}

// RepoLaunchSpec describes one repository for a multi-repo task launch.
// Mirrors the per-repo launch fields that LaunchRequest historically carried at
// the top level. When LaunchRequest.Repositories is set, each entry produces
// one prepared worktree under the shared TaskDirName.
type RepoLaunchSpec struct {
	TaskRepositoryID         string
	RepositoryID             string
	RepositoryPath           string
	RepositoryURL            string // Clone URL for remote executors that need to clone
	RepoName                 string // Repository name used as subdirectory inside TaskDirName
	BaseBranch               string
	BaseBranchFallbackPolicy models.BaseBranchFallbackPolicy
	IntegrationRef           string
	DefaultBranch            string // Repository's default_branch, used as fallback when BaseBranch is missing
	CheckoutBranch           string
	PRNumber                 int // GitHub PR number when CheckoutBranch is a PR head; enables refs/pull/<N>/head fetch for fork PRs.
	QualifiedPRBase          *models.PRBase
	RemoteContribution       *models.RemoteContribution
	CheckoutOptions          *models.RepositoryCheckoutOptions
	WorktreeID               string // Existing worktree ID to reuse (skip creation if set)
	// AllowBranchReplacement permits the explicit new-branch recovery action for
	// this repository while retaining its environment record.
	AllowBranchReplacement bool
	WorktreeBranchPrefix   string
	WorktreeBranchTemplate string
	WorktreeBranchTicket   string
	PullBeforeWorktree     bool
	RemoteSyncHandled      bool
	// RefreshRepository is an optional provider-authenticated refresh deferred
	// until worktree materialization. A valid reusable worktree bypasses it.
	RefreshRepository          func(context.Context) error
	RefreshRepositoryWithState func(context.Context) (repoclone.RemoteRefState, error)
	RemoteRefState             repoclone.RemoteRefState
	RepoSetupScript            string // Repository-level setup script (optional)
	RepoCleanupScript          string // Repository-level cleanup script (optional)
	CopyFiles                  string // Comma-separated paths/globs to copy from the source repo (gitignored .env / config files)
	ContributionDestination    *models.ContributionDestination
	ComparisonTarget           *models.ComparisonTarget
	// BranchSlug, when set, suffixes the worktree directory as
	// {RepoName}-{BranchSlug} so multi-branch tasks (same repo, multiple
	// branches) don't collide.
	BranchSlug string
	// BranchIdentitySlug is the stable branch key used for worktree reuse and
	// persisted environment metadata. It may differ from BranchSlug when a
	// primary branch keeps the flat legacy path.
	BranchIdentitySlug    string
	WorkspaceRelativePath string
}

// WorkspaceFolderSpec is a durable host folder attachment projected into both
// fresh launches and workspace-only resume construction.
type WorkspaceFolderSpec struct {
	Name                  string
	LocalPath             string
	WorkspaceRelativePath string
}

// ProjectWorkspaceAccess carries the durable context root and the project
// task's isolated repository worktrees into runtime workspace admission.
type ProjectWorkspaceAccess struct {
	ContextPath             string
	Tier                    string
	PrimaryRepositoryID     string
	RepositoryWorktreePaths []string
}

// WorkspaceRepositorySpec is the durable host-side source needed to recreate
// a task's owned repository entry after a restart.
type WorkspaceRepositorySpec struct {
	RepositoryID             string
	TaskRepositoryID         string
	TaskEnvironmentRepoID    string
	RepositorySubpath        string
	RepositorySubpathKnown   bool
	RepositoryPath           string
	WorktreePath             string
	WorktreeBranch           string
	CloneRelocation          *worktree.ManagedCloneRelocationProof
	WorktreeSourceClonePath  string
	WorktreeSourceCommonDir  string
	RepoName                 string
	IntegrationRef           string
	BaseBranch               string
	BaseBranchFallbackPolicy models.BaseBranchFallbackPolicy
	DefaultBranch            string
	CheckoutBranch           string
	PRNumber                 int
	QualifiedPRBase          *models.PRBase
	ComparisonTarget         *models.ComparisonTarget
	WorktreeID               string
	WorktreeBranchPrefix     string
	WorktreeBranchTemplate   string
	PullBeforeWorktree       bool
	RemoteSyncHandled        bool
	BranchSlug               string
	BranchIdentitySlug       string
	WorkspaceRelativePath    string
}

// RouteOverride carries a fully resolved provider profile for one
// routing-driven launch. Empty fields mean "use the base profile value"
// — so when the dispatcher does NOT supply an override, launch behavior
// is byte-identical to today.
type RouteOverride struct {
	ExecutionProfileID string
	ProviderID         string
	Model              string
	Tier               string
	Mode               string
	Flags              []string
	Env                map[string]string
}

// LaunchRequest contains parameters for launching an agent
type LaunchRequest struct {
	// ResumePassthrough preserves provider resume intent after runtime cleanup.
	ResumePassthrough            bool
	RequiredNativeConversationID string
	InterruptedSubmissionID      string
	InterruptedStreamID          string
	InterruptedHarnessGeneration uint64
	// CandidateExecutionID is a fresh per-process identity persisted by the
	// orchestrator before this request can load a native conversation.
	CandidateExecutionID string `json:"-"`
	// OnExecutionAllocated advances the restore checkpoint before launch
	// side effects. It is runtime-only and never serialized with deferred work.
	OnExecutionAllocated func(context.Context, string) error `json:"-"`

	TaskID                string
	TaskScope             TaskLaunchScope
	SessionSettingsPolicy SessionSettingsPolicy
	WorkspaceID           string // Kandev workspace ID — used to build the scratch dir for repo-less tasks
	SessionID             string
	TaskEnvironmentID     string // Env this session belongs to (shared across sessions in same task)
	// CausingRunID is carried separately from Owner.RunID because Office task
	// sessions remain task-owned while a scheduler run initiates their launch.
	CausingRunID string
	// WorkspaceReuseRequired selects attach-only environment preparation.
	WorkspaceReuseRequired      bool
	generatedSSHBranchCandidate bool
	// TaskEnvironmentProvisioned reports that the launch provisions the
	// session's task environment, so even a resume records a new baseline.
	TaskEnvironmentProvisioned bool
	// AllowBranchReplacement is an explicit user-selected recovery permission.
	// Normal resume leaves it false so a missing branch remains a visible error.
	AllowBranchReplacement bool
	// ForceContextContinuation starts a new native conversation with the
	// bounded continuation prompt instead of loading a native session.
	ForceContextContinuation bool
	// ReplaceNativeConversation starts a new native conversation on the
	// harness generation after the committed one, with its own stream.
	ReplaceNativeConversation bool
	// RecoveryAction is a server-authorized recovery settlement. It remains
	// internal to the lifecycle launch boundary and is never client-controlled.
	RecoveryAction string
	TaskTitle      string // Human-readable task title for semantic worktree naming
	// AgentProfileID is the stable Office identity for routed Office launches.
	// For non-Office launches it is also the concrete execution profile.
	AgentProfileID string
	// ExecutionProfileID selects the complete CLI runtime profile. Empty keeps
	// backward-compatible behavior by using AgentProfileID.
	ExecutionProfileID string
	StartAgent         bool // Transfer launch activity through initial startup/prompt
	// SuppressBootStatusMessage keeps silent restore initialization out of the
	// transcript without changing the resumed agent startup itself.
	SuppressBootStatusMessage bool
	// StartupRoundAttempt marks a launch whose failure an automatic startup
	// retry round reports itself.
	StartupRoundAttempt   bool
	TurnID                string              // Durable Kandev turn for the initial prompt, when present
	WorkspacePath         string              // Host path to workspace (original repository path)
	OriginalWorkspacePath string              // First agent-visible path for native restore policy
	TaskDescription       string              // Task description to send via ACP prompt
	Attachments           []MessageAttachment // Attachments (images/files) for the initial prompt
	ModelSwitchInput      bool                `json:"-"` // Keep this prompt transient across replacement startup
	ModelSwitchAttemptID  string              `json:"-"`
	Env                   map[string]string   // Additional env vars
	// StateLayout is the session's persisted native state layout. Known is
	// false for historical rows whose column predates layout pinning. Persist
	// records a newly resolved layout before native state may be created.
	StateLayout              string
	StateLayoutKnown         bool
	PersistStateLayout       func(context.Context, string) error `json:"-"`
	DurableStateKeepHashes   []string
	DurableStateKeepHashesFn func(context.Context) ([]string, error) `json:"-"`
	// AuthPolicy is the internal child-process authentication contract for
	// eligible host-local providers. Nil preserves existing behavior.
	AuthPolicy *acpcompat.AuthPolicy
	// RuntimeAdapterVersion pins a resumed native conversation to its recorded
	// local provider runtime. Empty legacy Antigravity values select standalone.
	RuntimeAdapterVersion string
	// LocalRuntimeSelection pins one qualified host-local command across command
	// construction, instance creation, and promotion for this launch.
	LocalRuntimeSelection *agents.LocalRuntimeSelection `json:"-"`
	// LocalRuntimeEnv pins a validated host-local helper after environment merge.
	LocalRuntimeEnv map[string]string
	WorkspaceLayout string
	// NativeWorkspacePath is the recorded directory selected for this launch.
	NativeWorkspacePath string
	// AdditionalSkillSlugs are materialized for this launch in addition to the
	// durable profile selection.
	AdditionalSkillSlugs []string
	// ApprovedSecretEnvKeys contains repository binding keys that SSH may
	// forward in addition to its managed credential allowlist.
	ApprovedSecretEnvKeys []string
	// EnvironmentDefinitions preserve source identity until lifecycle has added
	// every managed runtime value and can perform the final strict resolution.
	EnvironmentDefinitions        []runtimeenv.Definition
	EnvironmentResolutionRequired bool
	resolvedWorkspaceSlots        bool
	// launchEnvironmentRecord fingerprints the user-manageable environment
	// this launch resolved; it is persisted after the execution registers.
	launchEnvironmentRecord *runtimeenv.LaunchRecord
	// ManagedRuntimeInstallerEnvDigest fingerprints the authorized installer
	// environment for reusable managed npm repairs. It is runtime-only and is
	// never persisted with the execution.
	ManagedRuntimeInstallerEnvDigest string
	// ManagedRuntimeOwnerUserID is the authenticated application owner of this
	// launch. It scopes reusable repairs without entering child environment.
	ManagedRuntimeOwnerUserID string
	// LaunchActorUserID is the authenticated actor that initiated this launch.
	LaunchActorUserID    string
	LaunchActorSynthetic bool
	// CopilotAppGrantID is the saved-profile grant selection. It is never child
	// environment and is resolved only at the final start boundary.
	CopilotAppGrantID string
	// EnvironmentFinalized marks the immutable effective snapshot passed to the
	// runtime. Later lifecycle steps must not merge profile or credential values
	// over this snapshot.
	EnvironmentFinalized bool
	ACPSessionID         string // ACP session ID to resume, if available
	// LLMProxy is a trusted, opt-in Mechanism A launch intent. Nil preserves
	// the existing credential-delivery policy.
	LLMProxy *llmproxy.Intent

	// Durable delivery identity is resolved by the orchestrator from the
	// persisted session incarnation and harness generation.
	DeliveryStreamID string
	// DeliveryJournalSetAsideID is set only by an explicit recovery of a
	// damaged delivery journal.
	DeliveryJournalSetAsideID   string
	DeliveryIncarnationID       string
	DeliveryHarnessGeneration   uint64
	InitialDeliverySubmissionID string
	Metadata                    map[string]interface{}
	ModelOverride               string         // If set, use this model instead of the profile's model
	RouteOverride               *RouteOverride // If set, overrides agent_id/model/mode/etc per provider routing

	// Ephemeral tasks (quick chat) get fallback workspace directories when no repo is configured.
	// Non-ephemeral tasks without a workspace path will not receive a fallback directory.
	IsEphemeral bool

	// IsPassthrough is the session's mode snapshot taken when the session was
	// created (TaskSession.IsPassthrough). When the launch request originates
	// from an existing session, this is the source of truth for the launch
	// path so a profile that toggles CLIPassthrough after the session was
	// created does not strand the session in the wrong mode. Non-session
	// launches (e.g. the low-level controller.LaunchAgent path) leave this
	// false and fall back to live profile resolution.
	IsPassthrough bool

	// Executor configuration - determines which runtime to use
	ExecutorType   string            // Executor type (e.g., "local", "worktree", "local_docker") - determines runtime
	ExecutorConfig map[string]string // Executor config (docker_host, git_token, etc.)
	// ExecutorProfileConfig is the authorized executor profile config used to
	// resolve the agent authentication mode at the final launch boundary. It
	// is server-owned and never accepted from task metadata.
	ExecutorProfileConfig map[string]string
	// ExecutorProfileResolved reports that an authorized profile supplied the
	// config. An empty config is then authoritative over recovery evidence.
	ExecutorProfileResolved bool
	// ExecutorProfileEnvVars are the authorized executor profile environment
	// declarations used for managed-intent detection.
	ExecutorProfileEnvVars []models.ProfileEnvVar
	// AgentAuthMode is the final resolved agent authentication mode. It is
	// process-local and also persisted as recovery evidence in metadata.
	AgentAuthMode         authmode.Mode
	AgentAuthModeExplicit bool
	PreviousExecutionID   string   // Previous execution ID for runtime reconnect
	McpMode               string   // MCP tool mode: "task" (default), "task-title-pending", "config", "office", or "automation"
	McpProviders          []string // Normalized provider capabilities attached to the task
	McpProfile            *mcpprofile.Context
	Owner                 ExecutionOwner
	OwnerAdmission        OwnerAdmission

	// Environment preparation
	SetupScript string // Setup script to run before agent starts
	// EnvironmentSetup is the resolved saved or candidate remote environment
	// setup to run in a new environment. It is never persisted in session
	// metadata.
	EnvironmentSetup *EnvironmentSetupLaunch

	// CopyFiles is the per-repository copy_files spec resolved from
	// Repository.CopyFiles by the orchestrator. For worktree executors the
	// worktree.Manager applies it host-side during Create. For remote
	// executors (Docker, Sprites) the launch path ships the bytes via
	// agentctl after CreateInstance. Empty disables the feature.
	CopyFiles string

	// Worktree configuration
	UseWorktree              bool   // Whether to use a Git worktree for isolation
	WorktreeID               string // Existing worktree ID to reuse (skip creation if set)
	RepositoryID             string // Repository ID for worktree tracking
	TaskRepositoryID         string // Exact task_repositories row for worktree recovery
	RepositoryPath           string // Path to the main repository (for worktree creation)
	BaseBranch               string // Base branch for the worktree (e.g., "main")
	BaseBranchFallbackPolicy models.BaseBranchFallbackPolicy
	IntegrationRef           string // Verified terminal integration target for managed branch compaction
	DefaultBranch            string // Repository's default_branch, used as fallback when BaseBranch is missing
	CheckoutBranch           string // Branch to fetch and checkout after worktree creation (e.g., PR head branch)
	PRNumber                 int    // GitHub PR number when CheckoutBranch is a PR head; enables refs/pull/<N>/head fetch for fork PRs.
	QualifiedPRBase          *models.PRBase
	RemoteContribution       *models.RemoteContribution
	CheckoutOptions          *models.RepositoryCheckoutOptions
	ComparisonTarget         *models.ComparisonTarget
	WorktreeBranchPrefix     string // Branch prefix for worktree branches
	WorktreeBranchTemplate   string // Branch name template for worktree branches
	WorktreeBranchTicket     string // External ticket value for branch templates
	PullBeforeWorktree       bool   // Whether to pull from remote before creating the worktree
	RemoteSyncHandled        bool   // Authenticated provider refresh already completed
	// RefreshRepository is an optional provider-authenticated refresh deferred
	// until worktree materialization. A valid reusable worktree bypasses it.
	RefreshRepository          func(context.Context) error
	RefreshRepositoryWithState func(context.Context) (repoclone.RemoteRefState, error)
	RemoteRefState             repoclone.RemoteRefState
	ContributionDestination    *models.ContributionDestination

	// Task directory mode: place worktree at ~/.kandev/tasks/{TaskDirName}/{RepoName}/
	TaskDirName string // Semantic task directory name (e.g. "fix-bug_ab12")
	RepoName    string // Repository name used as subdirectory inside the task directory
	BranchSlug  string // Optional branch directory suffix for multi-branch tasks
	// BranchIdentitySlug is the stable branch key used for single-repo reuse.
	// It may be non-empty when BranchSlug is empty to preserve a flat path.
	BranchIdentitySlug    string
	WorkspaceRelativePath string

	// Repositories carries one entry per repository when the launch is multi-repo.
	// When non-empty it is the source of truth; the legacy single-repo top-level
	// fields above are populated from Repositories[0] for callers that have not
	// yet been updated.
	Repositories           []RepoLaunchSpec
	WorkspaceFolders       []WorkspaceFolderSpec
	DetachedWorkspaceRoots []string
	ProjectWorkspace       *ProjectWorkspaceAccess

	// managedGoCachePath is resolved once before local preparation so setup
	// scripts and the runtime instance cannot observe different settings.
	managedGoCachePath string
}

// RepoSpecs returns the per-repo launch specs for this request. When
// Repositories is set it is returned verbatim; otherwise a length-1 list is
// synthesized from the legacy top-level single-repo fields. Returns an empty
// slice for repo-less launches (e.g. quick chat).
func (r *LaunchRequest) RepoSpecs() []RepoLaunchSpec {
	if len(r.Repositories) > 0 {
		return r.Repositories
	}
	if r.RepositoryID == "" && r.RepositoryPath == "" {
		return nil
	}
	return []RepoLaunchSpec{{
		TaskRepositoryID:           r.TaskRepositoryID,
		RepositoryID:               r.RepositoryID,
		RepositoryPath:             r.RepositoryPath,
		RepoName:                   r.RepoName,
		BaseBranch:                 r.BaseBranch,
		BaseBranchFallbackPolicy:   r.BaseBranchFallbackPolicy,
		IntegrationRef:             r.IntegrationRef,
		DefaultBranch:              r.DefaultBranch,
		CheckoutBranch:             r.CheckoutBranch,
		PRNumber:                   r.PRNumber,
		QualifiedPRBase:            r.QualifiedPRBase,
		RemoteContribution:         r.RemoteContribution,
		CheckoutOptions:            r.CheckoutOptions,
		ComparisonTarget:           r.ComparisonTarget,
		ContributionDestination:    r.ContributionDestination,
		WorktreeID:                 r.WorktreeID,
		AllowBranchReplacement:     r.AllowBranchReplacement,
		WorktreeBranchPrefix:       r.WorktreeBranchPrefix,
		WorktreeBranchTemplate:     r.WorktreeBranchTemplate,
		WorktreeBranchTicket:       r.WorktreeBranchTicket,
		PullBeforeWorktree:         r.PullBeforeWorktree,
		RemoteSyncHandled:          r.RemoteSyncHandled,
		RefreshRepository:          r.RefreshRepository,
		RefreshRepositoryWithState: r.RefreshRepositoryWithState,
		RemoteRefState:             r.RemoteRefState,
		CopyFiles:                  r.CopyFiles,
		BranchSlug:                 r.BranchSlug,
		BranchIdentitySlug:         r.BranchIdentitySlug,
		WorkspaceRelativePath:      r.WorkspaceRelativePath,
	}}
}

// MessageAttachment represents an image or file attachment for agent prompts.
type MessageAttachment struct {
	CommentID    string
	AttachmentID string // file-backed descriptor ID; Data is empty for staged files
	Type         string // "image", "audio", or "resource"
	Data         string // base64-encoded data
	MimeType     string // MIME type
	Name         string // optional filename for resource attachments
	SizeBytes    int64  // raw byte size for file-backed descriptors
	DeliveryMode string // "prompt" (native/default) or "path"
}

// AttachmentReader opens an authorized, claimed backend attachment for
// streaming into the active agent execution. Implementations must enforce the
// task/session ownership checks before returning any bytes.
type AttachmentReader interface {
	OpenClaimed(ctx context.Context, id, taskID, sessionID string) (io.ReadCloser, string, string, int64, error)
}

// CredentialsManager interface for credential retrieval
type CredentialsManager interface {
	GetCredentialValue(ctx context.Context, key string) (value string, err error)
}

// AgentProfileInfo contains resolved profile information
type AgentProfileInfo struct {
	ExecutionGrade     string
	ProfileID          string
	ProfileName        string
	AgentID            string
	AgentName          string // e.g., "auggie", "claude", "codex"
	Model              string // applied through ACP model selection at session start
	Mode               string // applied via ACP session/set_mode at session start (empty = use agent default)
	ConfigOptions      map[string]string
	ResourceCircuitKey string
	// FallbackModel is the optional single ACP model ID to switch to when
	// Model is unavailable. Ignored when AutoFallback is enabled.
	FallbackModel string
	// AutoFallback opts the profile into the legacy automatic-fallback
	// behavior (session-start best-effort).
	AutoFallback bool
	// RequireExactModel makes the configured model an explicit identity
	// requirement. False preserves compatible pre-PR behavior.
	RequireExactModel       bool
	AllowIndexing           bool // Deprecated: legacy, kept so existing call sites compile; launch path reads CLIFlags.
	CLIPassthrough          bool
	CursorMCPAuthEnabled    bool
	CursorPluginsMCPEnabled bool
	MCPSelectionMode        string
	MCPSelectedServers      []string
	CopilotSelectedPlugins  []string
	NativeSessionResume     bool // Agent supports ACP session/load for resume
	SupportsMCP             bool
	// CLIFlags is the resolved user-configurable list of CLI flags for this
	// profile. Passed verbatim to cliflags.Resolve at launch time.
	CLIFlags []settingsmodels.CLIFlag
	// CommandPrefix is an optional launcher prefix (e.g. "greywall --")
	// shell-tokenised and prepended to the agent command at launch time.
	CommandPrefix string
	// EnvVars are user-configured environment variables for this profile.
	EnvVars []settingsmodels.ProfileEnvVar

	// ProviderKind / ProviderBaseURL / ProviderAPIKeySecretID configure an
	// injected OpenAI-compatible provider (empty ProviderKind = native).
	ProviderKind                  string
	ProviderBaseURL               string
	ProviderAPIKeySecretID        string
	ProviderAPIKeyWorkspaceSlotID string

	// Deprecated: legacy permission fields, no longer consulted by the launch
	// path. Kept so existing call sites compile during the transition.
	AutoApprove                bool
	DangerouslySkipPermissions bool
}

// ProfileResolver resolves agent profile IDs to profile information
type ProfileResolver interface {
	ResolveProfile(ctx context.Context, profileID string) (*AgentProfileInfo, error)
}

// BootMessageService creates and updates boot messages displayed in chat during agent startup.
type BootMessageService interface {
	CreateMessage(ctx context.Context, req *BootMessageRequest) (*models.Message, error)
	UpdateMessage(ctx context.Context, message *models.Message) error
}

// BootMessageRequest contains parameters for creating a boot message.
type BootMessageRequest struct {
	TaskSessionID string
	TaskID        string
	Content       string
	AuthorType    string
	Type          string
	Metadata      map[string]interface{}
}

// McpConfigProvider returns MCP configuration for a given agent profile ID.
type McpConfigProvider interface {
	GetConfigByProfileID(ctx context.Context, profileID string) (*mcpconfig.ProfileConfig, error)
}

// MCPResolutionProvider is the typed effective-set boundary used when catalog
// and scope-selection storage is available. Legacy providers remain supported
// for unimported workspaces and focused test managers.
type MCPResolutionProvider interface {
	Resolve(context.Context, mcpconfig.ResolutionContext, mcpconfig.Policy) (*mcpconfig.EffectiveMCPResolution, error)
}

// WorkspaceInfo contains information about a task's workspace for on-demand execution creation
type WorkspaceInfo struct {
	DeliveryIncarnationID     string
	DeliveryHarnessGeneration uint64
	DeliveryStreamID          string
	TaskID                    string
	AgentProjectID            string
	// OwnerUserID is the authenticated application owner used for reusable
	// repair identity. Empty disables reuse rather than sharing implicitly.
	OwnerUserID       string
	SessionID         string // Task session ID (from task_sessions table)
	TaskEnvironmentID string // Env this session belongs to (shared across sessions in same task)
	// RecoveryErrorObservation captures session and owner identity before
	// selected-workspace inspection so a refusal can be conditionally recorded.
	RecoveryErrorObservation *models.WorkspaceRecoveryErrorObservation
	// EnvironmentOwnerTaskID and OwnershipGeneration are the durable identity
	// used to guard host worktree recovery across inherited environments.
	EnvironmentOwnerTaskID string
	OwnershipGeneration    int64
	// ValidatedTaskEnvironmentID and ValidatedExecutorType identify the
	// environment and executor ownership used during workspace admission. They
	// are populated from the durable task environment, not from a session path.
	// Host execution creation rejects a repo-backed workspace when either value
	// is missing or no longer matches the selected environment.
	ValidatedTaskEnvironmentID string
	ValidatedExecutorType      string
	// ValidatedTaskEnvironmentGeneration fences workspace attachment against a
	// concurrent environment ownership transfer. A zero value is retained for
	// legacy callers that do not project the generation.
	ValidatedTaskEnvironmentGeneration int64
	WorktreeRecoveryAdmitted           bool
	// TaskArchived and WorkspaceOwnerArchived are projected by the task service
	// so lifecycle callers cannot restore an archived task through a cached or
	// direct workspace entry point.
	TaskArchived           bool
	WorkspaceOwnerArchived bool
	WorkspacePath          string // Path to the effective workspace root or repository
	// DetachedLocalWorkspacePath carries the durable task-environment path when
	// a detached local session still has a live executors_running row, so
	// restart recovery can avoid caching a removed repository snapshot path
	// without changing WorkspacePath for non-recovery callers.
	DetachedLocalWorkspacePath string
	// WorkspaceLayout classifies WorkspacePath so repository-relative source
	// destinations can be resolved after a restart. Empty is legacy data.
	WorkspaceLayout string
	// NativeWorkspaceSelected identifies a path from the committed generation.
	NativeWorkspaceSelected bool

	WorkspaceFolders       []WorkspaceFolderSpec
	WorkspaceRepositories  []WorkspaceRepositorySpec
	DetachedWorkspaceRoots []string
	ProjectWorkspace       *ProjectWorkspaceAccess
	TaskDirName            string
	WorkspaceID            string
	AgentProfileID         string // Stable Office agent identity (or the execution profile for legacy sessions)
	ExecutionProfileID     string // Concrete CLI profile selected for this execution
	ExecutorProfileID      string // Concrete executor profile selected for this execution
	AgentID                string // Agent type ID (e.g., "auggie", "codex") - required for runtime creation
	ACPSessionID           string // Agent's session ID for conversation resumption (from session metadata)
	// SessionMode is the persisted session permission mode (e.g. "acceptEdits")
	// from session metadata, declared via the set_session_mode workflow action or
	// a user toggle. Applied as a mode override at ACP session init so a fresh
	// launch starts in the declared mode before the first prompt. See issue #1183.
	SessionMode string
	// RuntimeModel/RuntimeConfigOptions are restored ACP session settings built
	// from provider state plus explicit user overrides. They take precedence over
	// profile defaults when resuming or recreating a session.
	RuntimeModel            string
	RuntimeConfigOptions    map[string]string
	RuntimeConfigOptionsSet bool
	// ExplicitRuntimeConfigOptions contains the option values saved in
	// runtime_config_overrides, separate from the provider snapshot they overlay.
	ExplicitRuntimeConfigOptions map[string]string
	// StartingModel/StartingConfigOptions carry the settled new-task seed for
	// the first launch of a session. They join the profile layer so original
	// configuration capture includes them and excludes workflow overrides.
	StartingModel            string
	StartingConfigOptions    map[string]string
	StartingConfigOptionsSet bool

	// Executor-aware fields for correct runtime selection and remote reconnection
	ExecutorType     string                 // Executor type (e.g., "local_pc", "sprites")
	RuntimeName      agentruntime.Runtime   // Runtime name from ExecutorRunning record
	AgentExecutionID string                 // Previous execution ID (for remote reconnect)
	Metadata         map[string]interface{} // Additional metadata (reconnect flags)

	// McpMode carries the MCP tool mode to an agentctl instance the lifecycle
	// builds from WorkspaceInfo alone (workspace-only restore/admission),
	// which never passes through the executor's mode resolvers. Set by
	// GetWorkspaceInfoForSession from the task row alone: mcpmode.Coordinator
	// for a coordinator-origin task, empty otherwise
	// (docs/specs/coordinator/system-design/copilot.md#fail-closed).
	McpMode string
}

// WorkspaceInfoProvider provides workspace information for tasks
type WorkspaceInfoProvider interface {
	// GetWorkspaceInfoForSession returns workspace info for a specific task session
	GetWorkspaceInfoForSession(ctx context.Context, taskID, sessionID string) (*WorkspaceInfo, error)
	// GetWorkspaceInfoForEnvironment returns workspace info for a task environment.
	GetWorkspaceInfoForEnvironment(ctx context.Context, taskEnvironmentID string) (*WorkspaceInfo, error)
}

// PassthroughSessionProvider reads a task session's durable passthrough-mode
// snapshot (TaskSession.IsPassthrough) so backend startup composition can
// build the PassthroughLookup used by SetPassthroughLookup
// (AC-EXECUTORS-SURVIVAL-005.3).
type PassthroughSessionProvider interface {
	GetTaskSession(ctx context.Context, sessionID string) (*models.TaskSession, error)
}

// RecoveredExecution contains info about an execution recovered from a runtime.
type RecoveredExecution struct {
	ExecutionID        string
	TaskID             string
	SessionID          string
	ContainerID        string
	AgentProfileID     string
	ExecutionProfileID string
}

// PromptResult contains the result of a prompt operation
type PromptResult struct {
	StopReason   string // The reason the agent stopped (e.g., "end_turn")
	AgentMessage string // The agent's accumulated response message
}

// PromptStopReasonDispatched is the StopReason returned when SendPrompt was
// called in dispatch-only mode and returned after the agent acknowledged the
// prompt instead of waiting for the turn to complete.
const PromptStopReasonDispatched = "dispatched"
