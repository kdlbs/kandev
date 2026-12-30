// Package acp implements the ACP (Agent Communication Protocol) transport adapter.
// ACP uses JSON-RPC 2.0 over stdin/stdout for agent communication.
package acp

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	acpclient "github.com/kandev/kandev/internal/agentctl/server/acp"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/deliverylimits"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	"go.opentelemetry.io/otel/attribute"
	"go.uber.org/zap"
	"golang.org/x/sync/semaphore"
)

// Re-export types needed by external packages
type (
	PermissionRequest  = types.PermissionRequest
	PermissionResponse = types.PermissionResponse
	PermissionOption   = streams.PermissionOption
	PermissionHandler  = types.PermissionHandler
	AgentEvent         = streams.AgentEvent
	PlanEntry          = streams.PlanEntry
)

// Content block type constants.
const (
	contentTypeImage    = "image"
	contentTypeAudio    = "audio"
	contentTypeResource = "resource"
	contentTypeText     = "text"
	toolContentType     = "content"

	// configOptionIDModel is the well-known ConfigOption ID/Category value used
	// by ACP agents to surface the active model as a selectable option.
	configOptionIDModel = "model"
)

// wakeupPromptTimeout bounds how long a synthetic wakeup prompt can run.
// Wakeup turns can perform real work (the model often runs a few tool calls
// before stopping) so we mirror what a normal user-initiated prompt would
// allow rather than a tight RPC deadline.
const wakeupPromptTimeout = 30 * time.Minute

// notifQueueCapacity sizes the buffered channel that feeds the update
// worker. 4096 covers any realistic session/load replay burst (the failure
// case that motivated this was ~5-10k notifications spread over several
// seconds, well within the worker's sub-microsecond drain rate). This is
// the internal hand-off between the SDK's update handler and our worker;
// it sits in front of the larger acpNotifQueueDefault SDK inbound queue and
// can be smaller because the worker drains it well under SDK fill rate.
const notifQueueCapacity = 4096

// acpNotifQueueDefault is the per-connection capacity passed to the SDK's
// inbound notification queue. Long session/load replays can emit tens of
// thousands of notifications before the response, so default to the configured
// ceiling instead of requiring operators to know about KANDEV_ACP_NOTIF_QUEUE.
// The SDK still bounds memory to (capacity * avg notification size).
const acpNotifQueueDefault = 131072

// acpNotifQueueBytes is the encoded-byte budget for notifications held before
// tool-report preparation, applied per agent connection at two points: the
// SDK's inbound queue and the adapter's hand-off queue. Count limits alone let
// one cumulative tool_output tree reach many GiB; at this bound the SDK
// receive loop stops reading so the provider's pipe applies backpressure.
const acpNotifQueueBytes int64 = deliverylimits.ACPNotificationQueueBytes

// notificationPauseWarnInterval rate-limits the operator warning emitted while
// the hand-off queue waits for its byte budget.
const notificationPauseWarnInterval = time.Minute

// acpNotifQueueMin / acpNotifQueueMax clamp KANDEV_ACP_NOTIF_QUEUE so a
// misconfigured value can't either re-introduce the overflow (too low) or
// blow the heap (too high).
const (
	acpNotifQueueMin = 1024
	acpNotifQueueMax = 131072
)

// acpNotifQueueCapacity returns the per-connection inbound notification queue
// capacity. Managed servers pass the resolved value explicitly; the legacy
// environment fallback remains for directly constructed adapters.
func acpNotifQueueCapacity(configured ...int) int {
	if len(configured) > 0 && configured[0] != 0 {
		return clampACPNotifQueueCapacity(configured[0])
	}
	raw := os.Getenv("KANDEV_ACP_NOTIF_QUEUE")
	if raw == "" {
		return acpNotifQueueDefault
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return acpNotifQueueDefault
	}
	return clampACPNotifQueueCapacity(n)
}

func clampACPNotifQueueCapacity(n int) int {
	if n < acpNotifQueueMin {
		return acpNotifQueueMin
	}
	if n > acpNotifQueueMax {
		return acpNotifQueueMax
	}
	return n
}

// AgentInfo contains information about the connected agent.
type AgentInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Adapter implements the transport adapter for agents using the ACP protocol.
// ACP (Agent Communication Protocol) uses JSON-RPC 2.0 over stdin/stdout.
// The subprocess is managed externally (by process.Manager) and stdin/stdout
// are connected via the Connect method after the process starts.
type Adapter struct {
	shared.AutomaticControl
	cfg    *shared.Config
	logger *logger.Logger

	// Agent identity (from config, for logging)
	agentID string

	// copilotNativeSessionEvents enables the opt-in Copilot native session-event
	// subscription and its normalization path for this launch.
	copilotNativeSessionEvents bool
	// copilotNativeActive requires both the launch opt-in and a qualified
	// Copilot runtime contract. An unqualified runtime keeps the legacy gauge
	// and reports native collection unavailable. It is written during
	// Initialize while SDK notifications may already arrive, so it is atomic.
	copilotNativeActive atomic.Bool

	// pendingCopilotWarningEcho is the one paired assistant chunk expected
	// after an eligible native Copilot warning. Guarded by mu.
	pendingCopilotWarningEcho *copilotSkillBudgetWarningEcho

	// pendingCopilotNative buffers bounded vendor events that arrive while the
	// native conversation is being created, loaded, or replaced. It is drained
	// in FIFO order after the binding barrier and never re-pointed to another
	// session.
	pendingCopilotNative        []decodedCopilotNativeEvent
	pendingCopilotNativeDropped bool

	// nativeGaugeMaxSize is the sticky native token-limit baseline per session.
	// It is deliberately separate from usageBySession so native root readings
	// never alter prompt token/cost accounting.
	nativeGaugeMaxSize map[string]int64

	// bindingCopilotNative holds vendor events while a session/new response is
	// establishing the native conversation identity.
	bindingCopilotNative bool
	// bindingStartupNoticeOrigin is the host attachment attempt that owns
	// recognized startup model notices staged during the current native
	// session start, load, or resume. It is never derived from provider
	// fields and is cleared when the binding barrier settles.
	bindingStartupNoticeOrigin string
	// onNativeBindingInstalled is a test hook that runs on the update worker
	// after the binding is published and before buffered events drain.
	onNativeBindingInstalled func()

	// antigravityJournalRoot overrides the host native journal root. Empty
	// resolves the current user's home; tests and qualification set it.
	antigravityJournalRoot string

	// backgroundWorkEnabled is the effective shared background-work feature
	// value resolved by the backend for this launch.
	backgroundWorkEnabled bool
	claudeShellOutput     *claudeShellOutputFollower

	// Normalizer for converting tool data to NormalizedPayload
	normalizer *Normalizer

	// Subprocess stdin/stdout (set via Connect)
	stdin io.Writer
	// promptFrames wraps stdin for the current connection.
	promptFrames *promptFrameWriter
	stdout       io.Reader

	// ACP SDK connection
	acpClient *acpclient.Client
	acpConn   *acp.ClientSideConnection
	sessionID string
	// builtinMCPServersBySession records host-injected package names supplied
	// for each ACP session. Provider-reported wrapper fields cannot establish
	// that provenance by themselves.
	builtinMCPServersBySession map[string]map[string]struct{}
	// A handed-off or abandoned RPC can still emit unowned assistant text.
	quotaNoticeAmbiguousSessionID string
	// An unacknowledged native cancellation fences only its ACP session and connection.
	nativeRetryFencedConn      *acp.ClientSideConnection
	nativeRetryFencedSessionID string

	// Agent info (populated after Initialize)
	agentInfo      *AgentInfo
	titleForwarded bool
	capabilities   acp.AgentCapabilities

	// authStatus is the transient provider authentication snapshot used by the
	// dedicated operator sign-in instance. It never contains durable state.
	authStatus    streams.AuthStatus
	authConsentCh chan string

	// promptQueueing caches the negotiated prompt-queueing advertisement from the
	// initialize response. It is derived once under `mu` rather than re-read from
	// `capabilities` on each prompt because the prompt path reads it concurrently
	// with nothing else holding the write side, and a plain read of the untyped
	// `capabilities.Meta` map would race.
	promptQueueing bool

	// promptSuggestionSupport caches the generic native-suggestion support
	// resolved from the initialize response. It is support only: effective
	// enablement also requires the launch request. Derived once under `mu`
	// rather than re-read from `capabilities` because the untyped metadata map
	// would race with concurrent readers.
	promptSuggestionSupport bool
	airGoals                bool
	goalOrder               airGoalOrder

	// Update channel
	updatesCh chan AgentEvent
	// mcpAttachmentEventPersister commits attachment events before they enter
	// the adapter queue so later observations cannot overtake their attempt.
	mcpAttachmentEventPersister func(AgentEvent) (AgentEvent, error)
	// Emission is serialized independently of mu so control events flush pending
	// shell output without holding the adapter state lock during backpressure.
	updateEmitMu       sync.Mutex
	shellSnapshots     shellSnapshotState
	shellSnapshotTimer *time.Timer
	pendingQuotaNotice *quotaNotice

	// notifQueue decouples the ACP SDK's notification goroutine from the
	// per-notification processing we do in handleACPUpdate. The SDK's inbound
	// channel is a 1024-slot non-blocking send — if our handler ever stalls
	// (slow disk, GC, downstream backpressure on updatesCh), the SDK closes
	// the connection. By front-loading a buffered channel + dedicated worker,
	// the SDK only ever sees nanosecond-scale enqueues. workerWg lets Close
	// wait for in-flight notifications to drain before tearing down updatesCh.
	//
	// Items are notifWork so the queue can also carry barrier-sync requests
	// from syncNotifQueue — the worker closes the barrier's channel in FIFO
	// order, which lets sendPrompt wait for queued text chunks before it
	// emits EventTypeComplete.
	//
	// Drained-by-cancel, not by close: Close cancels lifetimeCtx (which the
	// worker selects on) but never closes notifQueue, so any items queued
	// after Close are dropped on the floor rather than re-delivered. Close
	// is terminal — fine for shutdown but worth knowing when reading the loop.
	notifQueue chan notifWork
	// notifAdmissionMu orders admission to notifQueue. The update worker never
	// takes it, so it can always release bytes to a waiting sender.
	notifAdmissionMu sync.Mutex
	workerWg         sync.WaitGroup

	// notifBytes bounds the encoded size of notifications held on notifQueue
	// and in the worker. enqueueACPUpdate charges the SDK-reported size (capped
	// at the budget) before channel admission; the worker releases it after
	// handleACPUpdate. This is the second half of the pre-preparation bound:
	// the SDK stops reading at its own budget, and this stops accepting
	// notifications from the SDK at the same measure.
	notifBytes *semaphore.Weighted
	// notifBudgetBytes is the budget notifBytes was created with. Zero or a
	// nil semaphore disables the adapter-side bound for directly built
	// Adapters; NewAdapter always sets both.
	notifBudgetBytes int64
	// notifPauseWarnAt rate-limits the paused-reader warning. Guarded by mu.
	notifPauseWarnAt time.Time
	// onNotificationBytePause is a test hook that runs on the notification
	// goroutine when admission must wait for the byte budget. Nil in production.
	onNotificationBytePause func()

	// Permission handler
	permissionHandler PermissionHandler

	// Context injection for fork_session pattern (ACP agents that don't support session/load)
	// When set, this context will be prepended to the first prompt sent to the session.
	pendingContext string

	// isLoadingSession is true during LoadSession() to suppress history replay notifications.
	// ACP agents stream the entire conversation history during session/load which should
	// not be emitted as new message events.
	// During load, we capture the last Plan so we can re-emit it after load completes.
	// AvailableCommandsUpdate is NOT suppressed — it may arrive after the replay as a
	// "ready" signal, and the last one always wins in the frontend.
	isLoadingSession    bool
	copilotInterruption copilotInterruptionState
	// Session creation buffers startup reports until the provider's returned ID is bound.
	sessionCreationPending        bool
	pendingSessionStartupWarnings []AgentEvent
	// loadingSessionID identifies the restore owner before the binding barrier
	// publishes it as sessionID.
	loadingSessionID string
	loadReplayPlan   *acp.SessionUpdatePlan

	// nativeGeneration identifies the current native conversation within this
	// process. A reset, new, load, or resume advances it so stale plugin claims
	// and callbacks cannot select a successor session.
	nativeGeneration uint64
	// openCodePluginClaims retains immutable launch bindings after the active
	// tool-call map drops the foreground launch at prompt end.
	openCodePluginClaims map[string]opencodeplugin.Claim
	// contextWindowOwnership fences plugin context measurements to the bound
	// native session generation and active foreground turn.
	contextWindowOwnership *shared.ContextWindowOwnership

	// Tool call tracking for result normalization
	// Maps toolCallId -> NormalizedPayload so we can update with results
	activeToolCalls                map[string]*streams.NormalizedPayload
	toolCallGenerations            map[string]uint64
	retiredPayloadKeys             []retiredToolCallKey
	toolCallNames                  map[string]string
	antigravityPermissionToolNames map[permissionToolNameKey]permissionToolName
	contextCompactions             map[string]*streams.NormalizedPayload
	// retiredToolCalls records calls removed from active tracking under the
	// exact native session generation that retired them. Only a match here can
	// classify a later untracked update as retired output; unrelated or reused
	// IDs stay live unless explicitly retired again in the current binding.
	// A call that the adapter cancelled keeps its payload for one late result.
	retiredToolCalls       map[retiredToolCallKey]*streams.NormalizedPayload
	retiredToolGenerations map[retiredToolCallKey]uint64
	// cursorTaskMetaBySession stores Cursor's non-standard `cursor/task`
	// metadata until the matching subagent tool_call appears, keyed by session
	// then wire tool-call ID. An entry is drained either when its tool_call
	// arrives (applyPendingCursorTaskMetaLocked) or when the session is cleared
	// on turn end / reset (clearCursorTaskMetaLocked), so it never outlives the
	// turn that produced it.
	cursorTaskMetaBySession map[string]map[string]cursorTaskMeta
	// cursorTodosBySession holds the full todo list that Cursor's partial
	// reports build on. It outlives a turn and is dropped on session reset.
	cursorTodosBySession map[string][]cursorTodo
	// cursorTodosMu keeps plan events in the order their reports were merged.
	// Take it before mu.
	cursorTodosMu sync.Mutex
	// openCodeChildren tracks OpenCode child-session envelopes and launch
	// correlations for the current native session binding.
	openCodeChildren        *openCodeChildTracker
	opencodeChildConversion atomic.Bool
	// grokChildren tracks Grok child sessions, launch-card bindings, pending
	// unbound frames and extension notification metadata for the current root.
	// grokReplacementRoot names the successor while a native transition is
	// publishing its session identity.
	grokChildren        *grokChildTracker
	grokReplacementRoot string
	// openCodeChildDispatchMu serializes notification-worker child dispatch
	// with native-generation transitions so an accepted terminal child outcome
	// cannot be dropped by the post-update binding check.
	openCodeChildDispatchMu sync.Mutex
	// Dispatch bindings last one prompt. Retired child IDs suppress replay until
	// the native session changes or the adapter closes.
	retiredCursorChildren map[string]struct{}
	cursorChildLaunches   map[cursorLaunchKey]cursorLaunch
	cursorChildren        map[string]cursorChild
	cursorShellWatches    map[string]cursorShellWatch
	// OMP reports background jobs on the tool call that launched them. Calls are
	// forgotten when the native session changes or the adapter closes.
	ompCalls         map[string]*ompCall
	ompGraceTimer    *time.Timer
	ompGraceDeadline time.Time
	// toolCallParents preserves nested tool lineage while a handed-off
	// predecessor continues streaming beside its human successor.
	toolCallParents map[string]string
	// handoffProtectedToolCalls identifies predecessor background work that a
	// successor's prompt-end sweep must not terminate.
	handoffProtectedToolCalls map[string]struct{}
	// codexSubagentCorrelations deduplicates the collaboration and activity
	// tool_call frames codex-acp emits for one logical child, keyed by session,
	// wire tool-call ID, and child session ID. Incomplete entries are retained
	// until completion or session cleanup so delayed lifecycle frames cannot
	// split a live card; only completed tombstones are bounded. Emitted-ID
	// reservations are intentionally retained for the session so a pruned
	// tombstone's ID cannot be reused by a later card.
	codexSubagentCorrelations map[codexSubagentCorrelationKey]*codexSubagentCorrelation
	codexEmittedToolCallIDs   map[string]map[string]*codexSubagentCorrelation
	codexSubagentSequence     uint64
	// codexControlToolCalls correlates title-less wait/close updates with their
	// validated initial tool calls, scoped to the ACP session.
	codexControlToolCalls map[string]map[string]streams.SubagentControl
	// copilotSubagents correlates Copilot child tool calls with safe parent cards.
	copilotSubagents map[string]*copilotSubagentSessionState

	// copilotShells maps a native session and shell ID to its confirmed launch.
	copilotShells map[copilotShellKey]copilotShellLaunch
	// claudeSubagents tracks Claude background cards across prompt completion and resume.
	claudeSubagents map[string]*claudeSubagentSessionState

	// Active Monitor tools, keyed by sessionID -> taskID -> toolCallID.
	// Claude-acp's Monitor tool runs a background script that streams events
	// back to the LLM as `<task-notification>` envelopes. We hold this map so
	// later agent_message_chunks carrying those envelopes can be routed back
	// to the originating Monitor's tool_call card. Cleared by terminal evidence
	// or rebuilt during session/load replay.
	activeMonitors map[string]map[string]string
	// claudeMonitorReaders consumes newly appended native completion records
	// for an exact Claude session. It is retained across prompts while a Monitor
	// is live and fenced by the session generation.
	claudeMonitorReaders              map[string]*claudeMonitorReaderState
	pendingClaudeMonitorCompletions   map[string]map[claudeMonitorCompletionKey]claudeMonitorCompletion
	completedClaudeMonitorCompletions map[string]map[claudeMonitorCompletionKey]struct{}
	claudeMonitorReaderWg             sync.WaitGroup

	// ScheduleWakeup tracking. The Claude Agent SDK's ScheduleWakeup tool
	// fires its timer inside the SDK's async-iterator, but the upstream
	// @agentclientprotocol/claude-agent-acp bridge only drains that iterator
	// inside its prompt() handler — so a wakeup that fires while no prompt
	// is in flight produces no output. wakeup re-injects the wakeup as a
	// synthetic session/prompt at fire time. pendingWakeups tracks per-tool-
	// call info (prompt + scheduledFor) since these arrive in separate
	// notifications.
	wakeup           *wakeupScheduler
	pendingWakeups   map[string]*pendingWakeup
	wakeupHoldPaused bool

	// OTel tracing: active prompt span context.
	// Notification spans become children of the prompt span for visual grouping.
	promptTraceCtx  context.Context
	promptTraceTurn *promptTurnState
	promptTraceMu   sync.RWMutex

	// Attachment management
	attachMgr *shared.AttachmentManager

	// Available models from the most recent session creation/load.
	// Used by SetModel to validate the requested model exists.
	availableModels            []modelInfo
	availableCommandsBySession map[string][]streams.AvailableCommand

	// usageBySession tracks the latest and previously consumed cumulative
	// `usage_update` samples. codex-acp DOES emit a typed per-turn usage
	// frame on the prompt response, but it is scoped to the LAST model
	// request of the turn, not the whole turn (see
	// normalizeCodexPromptUsage in dialect_codex.go) — so this cache
	// mainly contributes the provider-reported cost delta for adapters
	// like claude-acp / opencode-acp that report a real `result.usage`.
	// For an adapter with no typed usage frame at all, the prompt-complete
	// handler falls back to nonnegative context-occupancy growth as an
	// estimated input count (fallbackUsageForNilTypedUsage in
	// adapter_prompt.go). It attaches when context occupancy grew
	// (delta > 0) OR a provider-reported cost sample is present —
	// either condition alone is enough.
	usageBySession map[string]*usageTracker
	// restoredUsage remembers verified restored-session intent even when a
	// provider load replay has not created a usage tracker yet.
	restoredUsage map[string]bool

	// Available auth methods captured from the ACP initialize response.
	// Re-emitted via EventTypeAuthRequired when session/new fails with the
	// AuthenticationRequired error code so the frontend can surface a picker
	// without re-running initialize.
	availableAuthMethods []streams.AuthMethodInfo
	credentialCheck      acp.AuthMethodId

	// Available modes from the most recent session creation/load.
	// Used by SetMode to include cached modes in the event so the
	// frontend mode selector can render available options.
	availableModes []streams.SessionModeInfo

	// currentModeID is the mode the agent last reported, from session
	// creation/load or a current_mode_update. SetMode compares against it
	// rather than echoing the requested mode.
	currentModeID string
	// modeSessionID and modeObservationGeneration identify reports from the
	// active provider session. SetMode captures the generation before its RPC
	// and accepts only a later report from that session.
	modeSessionID             string
	modeObservationGeneration uint64
	// modeObserved closes on each mode report so a waiter can settle.
	modeObserved chan struct{}
	// A timed-out set_mode can report after the next request starts. ACP mode
	// reports have no request ID, so an uncorrelated report cannot resolve an
	// earlier uncertain result, even if it arrives while the adapter is idle.
	modeOutcomeUncertain bool

	// Available config options from the most recent session creation/load.
	// Used by emitSetModelEvent to include cached options in the convergence
	// event emitted after SetModel succeeds so the frontend doesn't lose
	// the options list when the model is changed.
	availableConfigOptions []streams.ConfigOption
	modelCatalog           modelCatalogEvidence

	// sessionSettingsPolicy is host-selected provenance for unsolicited
	// settings reports from the currently loaded session. Explicit setter
	// outcomes are emitted separately without this marker.
	sessionSettingsPolicy streams.SessionSettingsPolicy
	// sessionSettingsGeneration is monotonic for this adapter across session transitions.
	sessionSettingsGeneration uint64

	dialect acpDialect

	// Session configuration changes are serialized across model and option
	// RPCs. configGeneration is incremented when a change begins so an older
	// completion cannot overwrite a newer selection.
	// Session transitions use a separate mutex because a reset must keep the
	// adapter transitionally consistent from session/new through session/close.
	sessionTransitionMu sync.Mutex
	sessionCleanupDone  chan struct{}
	sessionCleanupWg    sync.WaitGroup
	modeChangeMu        sync.Mutex
	configChangeMu      sync.Mutex
	configGeneration    uint64
	contextSamples      map[string]contextWindowSample

	// Synchronization
	mu     sync.RWMutex
	closed bool
	// closedCh is closed as soon as shutdown begins so direct sendUpdate
	// callers stop waiting before updatesCh is closed. updateSendWg lets Close
	// wait for those callers before closing the channel.
	closedCh     chan struct{}
	updateSendWg sync.WaitGroup

	// promptTurn tracks the in-flight session/prompt RPC so Cancel can interrupt it
	// and wait for acknowledgment before reporting success.
	promptTurnMu sync.Mutex
	promptTurn   *promptTurnState
	// suggestionOrigin is guarded by promptTurnMu.
	suggestionOrigin promptSuggestionOrigin

	// promptGate is a 1-slot ownership token for session/prompt calls. Calls are
	// serialized by default so ScheduleWakeup cannot race a user prompt and
	// misalign the bridge's prompt responses. A provider-attested human
	// foreground handoff may transfer the existing token directly to one waiting
	// human successor while the old RPC returns; synthetic wakeups never observe
	// that handoff and continue waiting for the owning RPC to finish.
	// An admitted scheduled turn also holds this token so foreground prompt
	// admission cannot overlap or inherit the automatic turn's terminal.
	promptGate chan struct{}
	// scheduledTurn is guarded by promptTurnMu and owns promptGate while an
	// admitted OpenCode scheduled root run is active.
	scheduledTurn           *scheduledTurnOwner
	pendingPromptAdmissions int

	// asyncTurnFinalizers synthesize a turn completion for ACP updates that
	// arrive while no session/prompt RPC is active. Claude's Monitor tool can
	// produce assistant chunks from a background callback without returning a
	// prompt response, so sendPrompt's normal complete emission never runs.
	asyncTurnMu         sync.Mutex
	asyncTurnFinalizers map[string]*asyncTurnFinalizer
	cancelJoinTimeout   time.Duration
	asyncTurnEpochs     map[string]uint64

	// turnStartedAt records, per session, the time agentctl last dispatched
	// session/prompt for it (human or synthetic). It is agentctl's own clock
	// and never crosses the process boundary; the background-workload
	// liveness probe compares descendant process start times against it.
	// Guarded by asyncTurnMu and cleared on the same lifecycle as the
	// asyncTurn maps above (new session, adapter close).
	turnStartedAt map[string]time.Time
	// providerSettlementStartedAt preserves the first prompt or session
	// attachment in this provider process for replacement safety checks.
	providerSettlementStartedAt map[string]time.Time

	// lifetimeCtx is cancelled by Close. Background work that may outlive
	// the call site (e.g. the synthetic wakeup prompt goroutine) derives its
	// context from this one so it aborts when the adapter shuts down rather
	// than continuing to drive a dead subprocess.
	lifetimeCtx    context.Context
	lifetimeCancel context.CancelFunc
}

// promptTurnState holds synchronization for one in-flight session/prompt RPC.
type promptTurnState struct {
	nativeRetry                  nativeRetryState
	nativeRetryChanged           chan struct{}
	nativeRetryWait              time.Duration
	endTurn                      context.CancelCauseFunc
	rpcDone                      chan struct{}
	abortCh                      chan struct{}
	handoffCh                    chan struct{}
	providerErrorCh              chan openCodeStderrDiagnostic
	promptGeneration             uint64
	evidenceMu                   sync.Mutex
	quotaNoticeClosed            bool // guarded by Adapter.updateEmitMu
	quotaNoticeCancelled         atomic.Bool
	configurationCommand         *configurationCommandTracker
	codexSystemError             bool
	codexCapacity                bool
	codexUsageLimit              *streams.ProviderError
	cursorRetriableMsg           string
	cursorRetriableComplete      bool
	cursorRetriableAt            time.Time
	continuationTools            map[string]bool
	continuationSupportOverride  streams.ContinuationSupport
	continuationPermissions      uint16
	continuationPermissionTools  map[string]struct{}
	continuationPermissionUnsafe bool
	continuationUnsafe           bool
	capacityTools                map[string]capacityToolEvidence
	capacityUnknown              bool
	capacityBackground           bool
	capacityPermissions          int
	allowHandoff                 bool
	handedOff                    bool
	transferred                  bool
	gateOwned                    bool
	finishing                    bool
	// outputCleanupQueued is owned by the prompt goroutine. It means that the
	// update worker flushes notices and settles calls for this turn.
	outputCleanupQueued bool
	// suggestion is guarded by the adapter's promptTurnMu.
	suggestion promptSuggestionTurn
}

func (t *promptTurnState) observeCodexEvidence(systemError, capacity bool) {
	if t == nil || (!systemError && !capacity) {
		return
	}
	t.evidenceMu.Lock()
	t.codexSystemError = t.codexSystemError || systemError
	t.codexCapacity = t.codexCapacity || capacity
	t.evidenceMu.Unlock()
}

func (t *promptTurnState) codexCapacityFailure() bool {
	if t == nil {
		return false
	}
	t.evidenceMu.Lock()
	defer t.evidenceMu.Unlock()
	return t.codexSystemError && t.codexCapacity
}

func (t *promptTurnState) observeCodexUsageLimit(providerError streams.ProviderError) {
	if t == nil || !providerError.Valid() {
		return
	}
	t.evidenceMu.Lock()
	if t.codexUsageLimit == nil {
		copy := providerError
		t.codexUsageLimit = &copy
	}
	t.evidenceMu.Unlock()
}

func (t *promptTurnState) codexUsageLimitFailure() (*streams.ProviderError, bool) {
	if t == nil {
		return nil, false
	}
	t.evidenceMu.Lock()
	defer t.evidenceMu.Unlock()
	if t.codexUsageLimit == nil {
		return nil, false
	}
	copy := *t.codexUsageLimit
	return &copy, true
}

func (t *promptTurnState) hasCodexSystemError() bool {
	if t == nil {
		return false
	}
	t.evidenceMu.Lock()
	defer t.evidenceMu.Unlock()
	return t.codexSystemError
}

func (t *promptTurnState) setCursorRetriable(msg string, complete bool) {
	if t == nil {
		return
	}
	t.evidenceMu.Lock()
	if t.cursorRetriableMsg == "" {
		t.cursorRetriableAt = time.Now().UTC()
	}
	t.cursorRetriableMsg = msg
	t.cursorRetriableComplete = complete
	t.evidenceMu.Unlock()
}

func (t *promptTurnState) clearCursorRetriable() {
	if t == nil {
		return
	}
	t.evidenceMu.Lock()
	t.cursorRetriableMsg = ""
	t.cursorRetriableComplete = false
	t.cursorRetriableAt = time.Time{}
	t.evidenceMu.Unlock()
}

func (t *promptTurnState) cursorRetriableFailure() bool {
	failure, _, _, _ := t.cursorRetriableFailureDetails()
	return failure
}

func (t *promptTurnState) cursorRetriableFailureDetails() (bool, string, time.Time, bool) {
	if t == nil {
		return false, "", time.Time{}, false
	}
	t.evidenceMu.Lock()
	defer t.evidenceMu.Unlock()
	return t.cursorRetriableMsg != "", t.cursorRetriableMsg, t.cursorRetriableAt, t.cursorRetriableComplete
}

type asyncTurnFinalizer struct {
	messageID        string
	childMessageIDs  map[string]string
	activeTools      map[string]struct{}
	launches         map[string]asyncLaunchRetirement
	timer            *time.Timer
	seq              uint64
	promptEpoch      uint64
	nativeSessionID  string
	nativeGeneration uint64
	nativeBound      bool
	recheckUsed      bool
	mainActivity     bool
}

// asyncLaunchRetirement captures the exact native ownership of an unverified
// launch before the finalizer releases its epoch lock.
type asyncLaunchRetirement struct {
	SessionID        string
	NativeSessionID  string
	NativeGeneration uint64
	ToolCallID       string
	WorkID           string
}

// promptCancelJoinTimeout is the production default and preserves existing direct-test behavior.
var promptCancelJoinTimeout = 3 * time.Second

// NewAdapter creates a new ACP protocol adapter.
// Call Connect() after starting the subprocess to wire up stdin/stdout.
// cfg.AgentID is required for debug file naming.
func NewAdapter(cfg *shared.Config, log *logger.Logger) *Adapter {
	l := log.WithFields(zap.String("adapter", "acp"), zap.String("agent_id", cfg.AgentID))
	ctx, cancel := context.WithCancel(context.Background())
	a := &Adapter{
		cfg:                               cfg,
		logger:                            l,
		agentID:                           cfg.AgentID,
		copilotNativeSessionEvents:        cfg.CopilotNativeSessionEvents && cfg.AgentID == copilotAgentID,
		backgroundWorkEnabled:             cfg.AgentBackgroundWorkEnabled,
		normalizer:                        NewNormalizerWithBackgroundWork(cfg.AgentID, cfg.AgentBackgroundWorkEnabled),
		dialect:                           newACPDialect(cfg.AgentID),
		updatesCh:                         make(chan AgentEvent, 100),
		notifQueue:                        make(chan notifWork, notifQueueCapacity),
		notifBytes:                        semaphore.NewWeighted(acpNotifQueueBytes),
		notifBudgetBytes:                  acpNotifQueueBytes,
		activeToolCalls:                   make(map[string]*streams.NormalizedPayload),
		builtinMCPServersBySession:        make(map[string]map[string]struct{}),
		retiredToolCalls:                  make(map[retiredToolCallKey]*streams.NormalizedPayload),
		toolCallNames:                     make(map[string]string),
		antigravityPermissionToolNames:    make(map[permissionToolNameKey]permissionToolName),
		contextCompactions:                make(map[string]*streams.NormalizedPayload),
		openCodePluginClaims:              make(map[string]opencodeplugin.Claim),
		contextWindowOwnership:            shared.NewContextWindowOwnership(),
		cursorTaskMetaBySession:           make(map[string]map[string]cursorTaskMeta),
		cursorTodosBySession:              make(map[string][]cursorTodo),
		cursorShellWatches:                make(map[string]cursorShellWatch),
		ompCalls:                          make(map[string]*ompCall),
		toolCallParents:                   make(map[string]string),
		handoffProtectedToolCalls:         make(map[string]struct{}),
		activeMonitors:                    make(map[string]map[string]string),
		claudeMonitorReaders:              make(map[string]*claudeMonitorReaderState),
		pendingClaudeMonitorCompletions:   make(map[string]map[claudeMonitorCompletionKey]claudeMonitorCompletion),
		completedClaudeMonitorCompletions: make(map[string]map[claudeMonitorCompletionKey]struct{}),
		pendingWakeups:                    make(map[string]*pendingWakeup),
		usageBySession:                    make(map[string]*usageTracker),
		restoredUsage:                     make(map[string]bool),
		contextSamples:                    make(map[string]contextWindowSample),
		nativeGaugeMaxSize:                make(map[string]int64),
		attachMgr:                         shared.NewAttachmentManager(cfg.WorkDir, l.Zap()),
		promptGate:                        make(chan struct{}, 1),
		asyncTurnFinalizers:               make(map[string]*asyncTurnFinalizer),
		cancelJoinTimeout:                 cfg.PromptCancelJoinTimeout,
		asyncTurnEpochs:                   make(map[string]uint64),
		turnStartedAt:                     make(map[string]time.Time),
		providerSettlementStartedAt:       make(map[string]time.Time),
		lifetimeCtx:                       ctx,
		lifetimeCancel:                    cancel,
		closedCh:                          make(chan struct{}),
	}
	a.claudeShellOutput = newClaudeShellOutputFollower(ctx, a.sendUpdate)
	a.shellSnapshotTimer = time.NewTimer(shellSnapshotInterval)
	a.shellSnapshotTimer.Stop()
	a.wakeup = newWakeupScheduler(l, a.fireWakeup)
	// Start the update worker before returning so any caller that connects
	// the SDK (Initialize, or any future direct wiring) always has a live
	// consumer for notifQueue. Moving this out of Initialize closes a latent
	// footgun where a future caller bypassing Initialize would silently fill
	// the queue and lose notifications.
	a.startUpdateWorker()
	return a
}

// PrepareEnvironment is a no-op for ACP.
// ACP passes MCP servers through the protocol during session creation.
func (a *Adapter) PrepareEnvironment() (map[string]string, error) {
	return nil, nil
}

// PrepareCommandArgs returns extra command-line arguments for the agent process.
// For ACP, no extra args are needed - MCP servers are passed through the protocol.
func (a *Adapter) PrepareCommandArgs() []string {
	return nil
}

// Connect wires up the stdin/stdout pipes from the running agent subprocess.
func (a *Adapter) Connect(stdin io.Writer, stdout io.Reader) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.stdin != nil || a.stdout != nil {
		return fmt.Errorf("adapter already connected")
	}

	a.stdin = stdin
	a.stdout = stdout
	return nil
}

// Initialize establishes the ACP connection with the agent subprocess.
// The subprocess should already be running (started by process.Manager).
func (a *Adapter) Initialize(ctx context.Context) error {
	a.logger.Info("initializing ACP adapter",
		zap.String("workdir", a.cfg.WorkDir))

	// Create ACP client with update handler that enqueues for the worker.
	a.acpClient = acpclient.NewClient(
		acpclient.WithLogger(a.logger.Zap()),
		acpclient.WithWorkspaceRoot(a.cfg.WorkDir),
		acpclient.WithUpdateHandler(a.enqueueACPUpdate),
		acpclient.WithPermissionHandler(a.handlePermissionRequest),
		acpclient.WithCursorTaskHandler(a.handleCursorTask),
		acpclient.WithCursorTodosHandler(a.handleCursorTodos),
		acpclient.WithExtensionNotificationHandler(a.handleExtensionNotification),
	)

	// Create ACP SDK connection. Raise the inbound notification queue cap
	// to acpNotifQueueDefault (well above the SDK's built-in default) so
	// long session/load replays don't overflow and tear the connection
	// down. The internal notifQueueCapacity channel sits in front of this
	// queue and is drained by our update worker. Requires a coder/acp-go-sdk
	// fork with WithMaxQueuedNotifications; see go.mod replace directive.
	notifQueueCap := acpNotifQueueCapacity(a.cfg.NotificationQueueCapacity)
	connectionOptions := []acp.ConnectionOption{
		acp.WithMaxQueuedNotifications(notifQueueCap),
		acp.WithMaxQueuedNotificationBytes(a.notificationByteBudget()),
	}
	if a.copilotNativeSessionEvents {
		connectionOptions = append(connectionOptions,
			acp.WithAllowedExtensionNotifications(copilotSessionEventMethod))
	}
	if a.agentID == openCodeAgentID {
		connectionOptions = append(connectionOptions,
			acp.WithAllowedExtensionNotifications(openCodeChildUpdateMethod))
	}
	if a.agentID == grokAgentID {
		connectionOptions = append(connectionOptions,
			acp.WithAllowedExtensionNotifications(grokSessionNotificationMethod))
	}
	var sessionClient acp.Client = a.acpClient
	if a.agentID == cursorAgentID {
		sessionClient = cursorSessionClient{Client: a.acpClient, adapter: a}
	}
	a.promptFrames = &promptFrameWriter{Writer: a.stdin}
	a.acpConn = acpclient.NewClientSideConnectionWithLogger(
		sessionClient,
		a.promptFrames,
		a.stdout,
		slog.Default().With("component", "acp-conn"),
		connectionOptions...,
	)
	a.logger.Debug("ACP connection notification queue sized",
		zap.Int("capacity", notifQueueCap),
		zap.Int64("byte_budget", a.notificationByteBudget()))

	// Perform ACP handshake - this exchanges capabilities with the agent
	ctx, span := shared.TraceProtocolRequest(ctx, shared.ProtocolACP, a.agentID, "initialize")
	defer span.End()

	resp, err := a.acpConn.Initialize(ctx, acp.InitializeRequest{
		ProtocolVersion:    acp.ProtocolVersionNumber,
		ClientCapabilities: a.sessionClientCapabilities(),
		ClientInfo:         clientInfoForAgent(a.agentID, a.cfg.AuthPolicy),
	})
	if err != nil {
		span.RecordError(err)
		return fmt.Errorf("ACP initialize handshake failed: %w", err)
	}

	// Store agent info and capabilities
	a.agentInfo = &AgentInfo{
		Name:    "unknown",
		Version: "unknown",
	}
	if resp.AgentInfo != nil {
		a.agentInfo.Name = resp.AgentInfo.Name
		a.agentInfo.Version = resp.AgentInfo.Version
	}
	if a.agentID == acpcompat.GrokAgentID {
		var standard string
		if resp.AgentInfo != nil {
			standard = resp.AgentInfo.Version
		}
		a.agentInfo.Version = acpcompat.ObservedAgentVersion(a.agentID, standard, resp.Meta)
	}
	a.capabilities = resp.AgentCapabilities
	if applyHandshakeMCPCompatibility(a.agentInfo, &a.capabilities) {
		a.logger.Info("inferred Streamable HTTP MCP support from implementation name",
			zap.String("agent_name", a.agentInfo.Name),
			zap.String("agent_version", a.agentInfo.Version))
	}
	a.copilotNativeActive.Store(a.copilotNativeSessionEvents && a.agentInfo != nil &&
		copilotRuntimeQualified(a.agentInfo.Version))
	promptQueueing := agentAdvertisesPromptQueueing(resp.AgentCapabilities)
	promptSuggestionSupport, suggestionEvidence := claudePromptSuggestionSupport(
		a.agentInfo.Name, resp.AgentCapabilities,
	)

	span.SetAttributes(
		attribute.String("agent_name", a.agentInfo.Name),
		attribute.String("agent_version", a.agentInfo.Version),
		attribute.Bool("supports_load_session", a.capabilities.LoadSession),
		attribute.Bool("supports_prompt_queueing", promptQueueing),
		attribute.Bool("supports_prompt_suggestions", promptSuggestionSupport),
		attribute.String("prompt_suggestion_evidence", string(suggestionEvidence)),
	)

	a.logger.Info("ACP adapter initialized",
		zap.String("agent_name", a.agentInfo.Name),
		zap.String("agent_version", a.agentInfo.Version),
		zap.Bool("supports_load_session", a.capabilities.LoadSession),
		zap.Bool("supports_prompt_queueing", promptQueueing),
		zap.Bool("supports_prompt_suggestions", promptSuggestionSupport),
		zap.String("prompt_suggestion_evidence", string(suggestionEvidence)))

	// Cache auth methods so we can re-emit them on auth_required without re-running initialize.
	authMethods := convertAuthMethods(resp.AuthMethods)
	a.mu.Lock()
	a.availableAuthMethods = authMethods
	a.credentialCheck = acpcompat.ZCodeCredentialCheckMethod(a.agentID, resp.AuthMethods)
	a.promptQueueing = promptQueueing
	a.promptSuggestionSupport = promptSuggestionSupport
	a.airGoals = a.dialect.supportsAirGoals(a.agentInfo.Name, resp.Meta)
	a.mu.Unlock()

	// Emit agent capabilities event with prompt capabilities and auth methods.
	// Raw support is provider evidence; the legacy field keeps its effective
	// launch-enablement meaning.
	nativePromptSuggestionsSupported := promptSuggestionSupport
	a.sendUpdate(AgentEvent{
		Type:                             streams.EventTypeAgentCapabilities,
		SupportsImage:                    a.capabilities.PromptCapabilities.Image,
		SupportsAudio:                    a.capabilities.PromptCapabilities.Audio,
		SupportsEmbeddedContext:          a.capabilities.PromptCapabilities.EmbeddedContext,
		SupportsPromptQueueing:           promptQueueing,
		SupportsPromptSuggestions:        a.cfg.PromptSuggestions && promptSuggestionSupport,
		NativePromptSuggestionsSupported: &nativePromptSuggestionsSupported,
		AuthMethods:                      authMethods,
	})

	if err := a.applyProviderGatewayAuth(ctx); err != nil {
		span.RecordError(err)
		return err
	}
	if err := a.applyAntigravityPersonalAuth(ctx, resp); err != nil {
		span.RecordError(err)
		return err
	}

	return nil
}

// mistralVibeImplementationName is the ACP implementation name Vibe reports in
// its initialize response. Vibe accepts Streamable HTTP MCP servers while
// advertising neither transport capability.
const mistralVibeImplementationName = "@mistralai/mistral-vibe"

// applyHandshakeMCPCompatibility supplies a transport capability that a known
// peer omits from its initialize response. An advertised transport always wins,
// and every other peer keeps its reported capabilities.
func applyHandshakeMCPCompatibility(info *AgentInfo, caps *acp.AgentCapabilities) bool {
	if info == nil || caps == nil || info.Name != mistralVibeImplementationName {
		return false
	}
	if caps.McpCapabilities.Http || caps.McpCapabilities.Sse {
		return false
	}
	caps.McpCapabilities.Http = true
	return true
}

// applyProviderGatewayAuth authenticates the agent against a Kandev-configured
// OpenAI-compatible gateway (base URL + bearer key) right after initialize. It
// is a no-op unless the launch carries provider gateway auth. A failure aborts
// the connection rather than letting the agent silently fall back to its
// built-in vendor endpoint.
func (a *Adapter) applyProviderGatewayAuth(ctx context.Context) error {
	gw := a.cfg.ProviderGatewayAuth
	if gw == nil {
		return nil
	}
	if _, err := a.acpConn.Authenticate(ctx, acp.AuthenticateRequest{
		MethodId: acp.AuthMethodId(gw.MethodID),
		Meta:     gw.Meta,
	}); err != nil {
		return fmt.Errorf("OpenAI-compatible provider authentication failed: %w", err)
	}
	a.logger.Info("authenticated against OpenAI-compatible provider gateway",
		zap.String("auth_method", gw.MethodID))
	return nil
}

// GetAgentInfo returns information about the connected agent.
func (a *Adapter) GetAgentInfo() *AgentInfo {
	return a.agentInfo
}

// SupportsSessionResume reports the ACP session/resume capability negotiated
// during initialize. It is intentionally distinct from the static registry
// resume setting used by Kandev's own conversation fallback.
func (a *Adapter) SupportsSessionResume() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.capabilities.SessionCapabilities.Resume != nil
}

// SupportsSessionLoad reports the ACP session/load capability negotiated during
// initialize.
func (a *Adapter) SupportsSessionLoad() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.capabilities.LoadSession
}

// SupportsProviderTurnEndEvidence reports the Claude ACP usage-origin
// boundary used to settle agent-started turns.
func (a *Adapter) SupportsProviderTurnEndEvidence() bool {
	return a.agentID == claudeAgentID
}

// SetPendingContext sets the context to be injected into the next prompt.
// This is used by the fork_session pattern for ACP agents that don't support session/load.
// The context will be prepended to the first prompt sent to this session.
func (a *Adapter) SetPendingContext(context string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pendingContext = context
}

// Updates returns the channel for agent events.
func (a *Adapter) Updates() <-chan AgentEvent {
	return a.updatesCh
}

// GetSessionID returns the current session ID.
func (a *Adapter) GetSessionID() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.sessionID
}

// GetSessionModelState returns the latest session model snapshot while holding
// the adapter lock. The snapshot is used in the synchronous session response;
// the normal session_models stream event remains the long-lived cache update.
func (a *Adapter) GetSessionModelState() *streams.SessionModelState {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if len(a.availableModels) == 0 && len(a.availableConfigOptions) == 0 && a.modelCatalog.generation == 0 {
		return nil
	}
	state := &streams.SessionModelState{
		SessionID:                 a.sessionID,
		CurrentModelID:            currentModelFromConfig(a.availableConfigOptions),
		Models:                    cloneSessionModels(convertSessionModels(a.availableModels)),
		ConfigOptions:             cloneConfigOptions(a.availableConfigOptions),
		SessionSettingsGeneration: a.sessionSettingsGeneration,
		ConfigOptionsDisplayOnly:  a.modelCatalog.displayOnly,
	}
	if a.modelCatalog.generation != 0 {
		state.CurrentModelID = a.modelCatalog.modelID
		state.SessionSettingsGeneration = a.modelCatalog.generation
		state.ConfigOptionsComplete = a.modelCatalog.complete
		state.VerifiedConfigOptionIDs = append([]string(nil), a.modelCatalog.verified...)
	}
	return state
}

// ProviderErrorContext implements adapter.ProviderErrorContextProvider.
// modelID is empty until the adapter has settled a model for the session: a
// non-empty currentModelFromConfig(availableConfigOptions) value at read time.
func (a *Adapter) ProviderErrorContext() (providerID, modelID string) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.agentID, currentModelFromConfig(a.availableConfigOptions)
}

func cloneSessionModels(models []streams.SessionModelInfo) []streams.SessionModelInfo {
	if len(models) == 0 {
		return nil
	}
	cloned := append([]streams.SessionModelInfo(nil), models...)
	for i, model := range cloned {
		if model.Meta != nil {
			cloned[i].Meta = make(map[string]any, len(model.Meta))
			for key, value := range model.Meta {
				cloned[i].Meta[key] = value
			}
		}
	}
	return cloned
}

func cloneConfigOptions(options []streams.ConfigOption) []streams.ConfigOption {
	if len(options) == 0 {
		return nil
	}
	cloned := append([]streams.ConfigOption(nil), options...)
	for i, option := range cloned {
		cloned[i].Options = append([]streams.ConfigOptionValue(nil), option.Options...)
	}
	return cloned
}

// GetOperationID returns the current operation/turn ID.
// ACP protocol doesn't have explicit turn/operation IDs, so this returns empty string.
func (a *Adapter) GetOperationID() string {
	// ACP doesn't have explicit operation/turn IDs
	return ""
}

// SetPermissionHandler sets the handler for permission requests.
func (a *Adapter) SetPermissionHandler(handler PermissionHandler) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.permissionHandler = handler
}

// sendUpdate safely sends an event to the updates channel.
//
// Stream events are lossless at this boundary: when the per-agent consumer is
// slower than the ACP producer, the ACP update worker applies backpressure to
// that agent instead of silently dropping transcript content. The lifetime
// context makes the wait cancelable during shutdown. Do not hold a.mu while
// waiting; Close needs the write lock to cancel the context and unblock us.
func (a *Adapter) sendUpdate(event AgentEvent) {
	a.sendUpdateWithQuotaNotice(event, nil)
}

func (a *Adapter) sendUpdateWithQuotaNotice(event AgentEvent, turn *promptTurnState) {
	a.endContextWindowTurnOnTerminal(event)
	a.updateEmitMu.Lock()
	defer a.updateEmitMu.Unlock()
	if turn != nil && a.holdQuotaNoticeLocked(turn, event) {
		return
	}
	if notice := a.pendingQuotaNotice; notice != nil && event.SessionID == notice.event.SessionID &&
		quotaNoticeBoundary(event.Type) {
		a.flushQuotaNoticeLocked(false)
	}
	a.emitUpdateLocked(event)
}

func (a *Adapter) emitUpdateLocked(event AgentEvent) {
	event, images := a.splitToolImages(event)
	a.flushShellSnapshotLocked()
	a.shellSnapshots = shellSnapshotState{}
	if a.sendUpdateNow(event) {
		for _, image := range images {
			if !a.sendUpdateNow(image) {
				return
			}
		}
		a.activateClaudeShellOutputForEvent(event)
		if event.Type == streams.EventTypeToolUpdate && event.NormalizedPayload != nil && event.NormalizedPayload.IsActiveMonitor() {
			a.startClaudeMonitorCompletionReader(event.SessionID, nil)
		}
	}
}

func (a *Adapter) activateClaudeShellOutputForEvent(event AgentEvent) {
	if a.claudeShellOutput == nil || event.Type != streams.EventTypeToolUpdate || event.NormalizedPayload == nil {
		return
	}
	background := event.NormalizedPayload.BackgroundWork()
	if background == nil || background.Kind != streams.BackgroundWorkKindShell || background.WorkID == "" ||
		background.Ended || background.Capabilities == nil || background.Capabilities.Output != "stream" {
		return
	}
	a.claudeShellOutput.activate(event.SessionID, background.WorkID)
}

func (a *Adapter) sendUpdateNow(event AgentEvent) bool {
	event = streams.PrepareToolEvent(event)
	a.mu.RLock()
	if a.closed {
		a.mu.RUnlock()
		return false
	}
	updatesCh := a.updatesCh
	lifetimeCtx := a.lifetimeCtx
	if lifetimeCtx == nil {
		lifetimeCtx = context.Background()
	}
	event.NormalizedPayload = event.NormalizedPayload.Snapshot()
	closedCh := a.closedCh
	if closedCh != nil {
		a.updateSendWg.Add(1)
	}
	a.mu.RUnlock()
	if closedCh != nil {
		defer a.updateSendWg.Done()
	}

	select {
	case updatesCh <- event:
		return true
	case <-closedCh:
		return false
	case <-lifetimeCtx.Done():
		// Shutdown cancels the wait. The event is intentionally discarded after
		// the adapter has become terminal; no later transcript can be applied.
		return false
	}
}

// sendUpdateLocked enqueues an event without acquiring a.mu. Callers must
// hold a.mu for reading or writing.
func (a *Adapter) sendUpdateLocked(event AgentEvent) bool {
	return !a.closed && a.trySendUpdate(event)
}

func (a *Adapter) trySendUpdate(event AgentEvent) bool {
	event = streams.PrepareToolEvent(event)
	event.NormalizedPayload = event.NormalizedPayload.Snapshot()
	select {
	case a.updatesCh <- event:
		return true
	default:
		return false
	}
}

// Close releases resources held by the adapter.
func (a *Adapter) Close() error {
	// Cancel lifetime-bound sends before closing admission and draining output.
	if a.lifetimeCancel != nil {
		a.lifetimeCancel()
	}
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		a.waitForSessionCleanup()
		return nil
	}
	a.closeOMPJobsLocked()
	openCodeOutput := a.flushOpenCodeChildrenLocked()
	a.closed = true
	clear(a.builtinMCPServersBySession)
	clear(a.retiredToolCalls)
	clear(a.retiredToolGenerations)
	clear(a.cursorShellWatches)
	clear(a.cursorChildren)
	clear(a.cursorChildLaunches)
	clear(a.retiredCursorChildren)
	a.clearOpenCodeChildrenLocked()
	a.clearGrokChildrenLocked("")
	a.clearCopilotInterruptionLocked()
	a.clearCopilotSkillBudgetWarningEchoLocked()
	if a.closedCh != nil {
		close(a.closedCh)
	}
	claudeReaders := a.cancelClaudeMonitorReadersLocked("")
	a.mu.Unlock()
	a.invalidateScheduledTurnOwnership()
	a.revokeContextWindowOwnership()
	for _, reader := range claudeReaders {
		_ = reader.Close()
	}

	a.logger.Info("closing ACP adapter")

	// Stop any pending ScheduleWakeup timer so it doesn't fire after close.
	if a.wakeup != nil {
		a.wakeup.cancel()
	}
	a.cancelAllAsyncTurnCompletes()
	if a.claudeShellOutput != nil {
		a.claudeShellOutput.clear()
		a.claudeShellOutput.wait()
	}

	// A successful reset returns before its best-effort session/close request,
	// but adapter shutdown owns that worker and must drain it before returning.
	// Synchronizing with the transition mutex first ensures a reset that is just
	// committing its cleanup has registered the wait-group entry.
	a.waitForSessionCleanup()

	a.claudeMonitorReaderWg.Wait()
	// Wait for the update worker to exit before closing updatesCh.
	// handleACPUpdate may call sendUpdate, so updatesCh must remain open
	// until the worker is gone.
	a.workerWg.Wait()
	a.updateSendWg.Wait()
	a.mu.Lock()
	a.clearCodexSubagentCorrelationsLocked("")
	a.clearClaudeSubagentsLocked("")
	a.clearCursorTaskMetaLocked("")
	clear(a.cursorTodosBySession)
	a.clearPromptHandoffToolTrackingLocked()
	clear(a.usageBySession)
	clear(a.restoredUsage)
	a.mu.Unlock()

	// Clean up any saved attachments
	a.attachMgr.Cleanup()

	// Offer unadmitted child output only while queue capacity is available.
	for _, event := range openCodeOutput {
		a.trySendUpdate(event)
	}
	close(a.updatesCh)

	// Note: We don't close stdin or manage the subprocess here.
	// That's handled by process.Manager which owns the subprocess.

	return nil
}

// RequiresProcessKill reports whether the agent's process group must be killed
// on shutdown. Most ACP agents exit cleanly when stdin closes, but some (notably
// opencode acp) keep an HTTP server and MCP child tree alive after EOF —
// those agents set cfg.RequiresProcessKill so the process manager reaps the
// entire group instead of waiting for a graceful exit that never comes.
// See GH issue #1247.
func (a *Adapter) RequiresProcessKill() bool {
	return a.cfg != nil && a.cfg.RequiresProcessKill
}

// getPromptTraceCtx returns the current prompt span context for child-span linking.
// Returns context.Background() if no prompt is active.
func (a *Adapter) getPromptTraceCtx() context.Context {
	a.promptTraceMu.RLock()
	defer a.promptTraceMu.RUnlock()
	if a.promptTraceCtx != nil {
		return a.promptTraceCtx
	}
	return context.Background()
}

// setPromptTraceCtx stores the prompt span context.
func (a *Adapter) setPromptTraceCtx(turn *promptTurnState, ctx context.Context) {
	a.promptTraceMu.Lock()
	defer a.promptTraceMu.Unlock()
	a.promptTraceCtx = ctx
	a.promptTraceTurn = turn
}

// clearPromptTraceCtx clears the prompt span context only when turn still owns
// it. A handed-off RPC may return after its successor installed a new trace.
func (a *Adapter) clearPromptTraceCtx(turn *promptTurnState) {
	a.promptTraceMu.Lock()
	defer a.promptTraceMu.Unlock()
	if a.promptTraceTurn == turn {
		a.promptTraceCtx = nil
		a.promptTraceTurn = nil
	}
}

// GetACPConnection returns the underlying ACP connection for advanced usage.
func (a *Adapter) GetACPConnection() *acp.ClientSideConnection {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.acpConn
}
