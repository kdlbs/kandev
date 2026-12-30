package lifecycle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/coder/acp-go-sdk"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/settings/profileconfig"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/tracing"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/appctx"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/sessioncatalog"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const (
	modelConfigOptionID                = "model"
	attachmentDeliveryPath             = "path"
	attachmentDeliveryPrompt           = "prompt"
	pendingDispatchedPromptWaitTimeout = 10 * time.Second
)

// ErrSteerNotDispatched reports that a steer found no active prompt generation
// to reuse. The orchestrator must run the ordinary prompt admission path when
// it receives this result because a new turn may have become promptable.
var ErrSteerNotDispatched = errors.New("steer was not dispatched")

// ErrSteerAttachmentMaterialization wraps an attachment delivery failure that
// happened before agentctl accepted the steer. The orchestrator uses this
// identity to release the steer slot and retry a queued successor drain.
var ErrSteerAttachmentMaterialization = errors.New("steer attachment materialization failed")

// PendingDispatchedPromptTimeoutError reports that a successor prompt could
// not observe completion of an earlier dispatch-only prompt within the
// bounded admission interval. The pending gate remains set so cancellation
// escalation remains the only path that can release the predecessor.
type PendingDispatchedPromptTimeoutError struct {
	ExecutionID string
	Timeout     time.Duration
}

func (e *PendingDispatchedPromptTimeoutError) Error() string {
	return fmt.Sprintf(
		"pending dispatched prompt completion timed out for execution %q after %s",
		e.ExecutionID,
		e.Timeout,
	)
}

// SetCompletionGuidance installs the outbound workflow policy resolver at startup.
func (m *Manager) SetCompletionGuidance(resolve func(context.Context, string, string, string) string) {
	m.sessionManager.completionGuidance = resolve
}

func (sm *SessionManager) withCompletionGuidance(ctx context.Context, e *AgentExecution, prompt string) string {
	if sm.completionGuidance == nil || e.TaskID == "" || e.SessionID == "" || e.IsPassthrough || strings.TrimSpace(prompt) == "" || isSlashCommandPrompt(prompt) {
		return prompt
	}
	if profile := e.McpProfile; profile != nil && profile.Surface != mcpprofile.SurfaceKanbanTask && profile.Surface != mcpprofile.SurfaceOfficeTask {
		return prompt
	}
	block := sm.completionGuidance(ctx, e.TaskID, e.SessionID, e.workflowInvocationIDValue())
	if block == "" {
		return prompt
	}
	return block + "\n\n" + prompt
}

func isSlashCommandPrompt(prompt string) bool {
	fields := strings.Fields(prompt)
	if len(fields) == 0 || len(fields[0]) < 2 || fields[0][0] != '/' {
		return false
	}
	return !strings.Contains(fields[0][1:], "/")
}

// SessionManager handles ACP session initialization and management.
type SessionManager struct {
	completionGuidance       func(context.Context, string, string, string) string
	preparePromptMCP         func(context.Context, *AgentExecution) error
	executorAdmission        func(context.Context, string, string, string) (context.Context, error)
	logger                   *logger.Logger
	eventPublisher           *EventPublisher
	streamManager            *StreamManager
	executionStore           *ExecutionStore
	promptStarter            func(executionID string) (uint64, error)
	persistPromptTurnBinding func(context.Context, *AgentExecution) error
	initialPromptFailure     func(failure InitialPromptFailure)
	historyManager           *SessionHistoryManager
	catalogDiscoveryStore    catalogDiscoveryStartupStore
	attachmentReader         AttachmentReader
	stopCh                   <-chan struct{} // For graceful shutdown coordination
	turnChangeAdmitted       func(context.Context, *AgentExecution, uint64) error
	turnChangeFailed         func(context.Context, *AgentExecution, uint64, error)
	promptHandoffEnded       func(execution *AgentExecution, generation uint64, unsent bool)
	// beforeSteerDispatchHook, when set (tests only), runs inside tryDispatchSteer
	// after the active generation is selected but before the steer RPC, while
	// promptLifecycleMu is held — used to drive the completion-vs-dispatch race
	// deterministically.
	beforeSteerDispatchHook func()
	// beforePromptDispatchHook, when set (tests only), runs inside sendPrompt after
	// the generation is begun but before it is dispatched — used to pin a
	// predecessor in the admitted-but-undispatched window so a racing steer's
	// ordering can be observed deterministically.
	beforePromptDispatchHook func()
}

// InitialPromptFailure captures the immutable prompt identity at the point
// where initial delivery fails, before a successor can begin.
type InitialPromptFailure struct {
	ExecutionID              string
	SessionID                string
	PromptGeneration         uint64
	InitialPromptReservation uint64
	TurnID                   string
	Err                      error
}

type sendPromptCallbacks struct {
	beforeAdmission          func(context.Context, string, []v1.MessageAttachment) error
	onAdmissionRejected      func(InitialPromptFailure)
	onDispatched             func()
	onFailure                func(InitialPromptFailure)
	onInitialPromptWork      func()
	deliverySubmissionID     string
	initialPromptReservation uint64
}

// NewSessionManager creates a new SessionManager
func NewSessionManager(log *logger.Logger, stopCh <-chan struct{}) *SessionManager {
	return &SessionManager{
		logger: log,
		stopCh: stopCh,
	}
}

// SetDependencies sets the optional dependencies for full session orchestration.
// These are set after construction to avoid circular dependencies.
func (sm *SessionManager) SetDependencies(ep *EventPublisher, strm *StreamManager, store *ExecutionStore, history *SessionHistoryManager) {
	sm.eventPublisher = ep
	sm.streamManager = strm
	sm.executionStore = store
	sm.historyManager = history
}

// SetAttachmentReader wires the backend attachment reader used to materialize
// claimed file descriptors into the active agentctl session before prompts.
func (sm *SessionManager) SetAttachmentReader(reader AttachmentReader) {
	sm.attachmentReader = reader
}

func (sm *SessionManager) SetPromptStarter(starter func(executionID string) (uint64, error)) {
	sm.promptStarter = starter
}

func (sm *SessionManager) SetInitialPromptFailureHandler(handler func(failure InitialPromptFailure)) {
	sm.initialPromptFailure = handler
}

func (sm *SessionManager) SetTurnChangeCaptureCallbacks(
	admitted func(context.Context, *AgentExecution, uint64) error,
	failed func(context.Context, *AgentExecution, uint64, error),
) {
	sm.turnChangeAdmitted = admitted
	sm.turnChangeFailed = failed
}

// InitializeResult contains the result of session initialization
type InitializeResult struct {
	AttachmentAttemptID string
	AgentName           string
	AgentVersion        string
	SessionID           string
	CatalogDiscovery    *sessioncatalog.Discovery
	// WorkflowEndpointUnverified reports that the conversation loaded, but the
	// agent did not connect to the required workflow endpoint.
	WorkflowEndpointUnverified bool
}

// InitializeSession initializes an ACP session with the agent.
// It handles the initialize handshake and session creation/loading based on config.
//
// Session behavior:
//   - If agentConfig.Runtime().SessionConfig.NativeSessionResume is true AND existingSessionID is provided: restore via the adapter
//   - If NativeSessionResume is false (CLI handles resume): always use session/new
//   - Otherwise: use session/new
func (sm *SessionManager) InitializeSession(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctl.Client,
	agentConfig agents.Agent,
	existingSessionID string,
	workspacePath string,
	mcpServers []agentctltypes.McpServer,
	restoreIdentities ...RestoreIdentity,
) (*InitializeResult, error) {
	return sm.InitializeSessionWithSettingsPolicy(
		ctx, execution, client, agentConfig, existingSessionID, workspacePath, mcpServers,
		SessionSettingsPolicyStrict, restoreIdentities...,
	)
}

// InitializeSessionWithDirectories initializes an ACP session with
// server-granted writable roots.
func (sm *SessionManager) InitializeSessionWithDirectories(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctl.Client,
	agentConfig agents.Agent,
	existingSessionID string,
	workspacePath string,
	mcpServers []agentctltypes.McpServer,
	additionalDirectories []string,
	restoreIdentities ...RestoreIdentity,
) (*InitializeResult, error) {
	return sm.InitializeSessionWithSettingsPolicyAndDirectories(
		ctx, execution, client, agentConfig, existingSessionID, workspacePath, mcpServers,
		SessionSettingsPolicyStrict, additionalDirectories, restoreIdentities...,
	)
}

// InitializeSessionWithSettingsPolicy initializes an ACP session with an
// explicit per-attempt settings policy.
func (sm *SessionManager) InitializeSessionWithSettingsPolicy(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctl.Client,
	agentConfig agents.Agent,
	existingSessionID string,
	workspacePath string,
	mcpServers []agentctltypes.McpServer,
	settingsPolicy SessionSettingsPolicy,
	restoreIdentities ...RestoreIdentity,
) (*InitializeResult, error) {
	attempt := deliveryStartupAttemptFor(execution)
	return sm.initializeSessionWithSettingsPolicy(
		ctx, execution, client, agentConfig, existingSessionID, workspacePath, mcpServers,
		settingsPolicy, attempt, nil, restoreIdentities...,
	)
}

// InitializeSessionWithSettingsPolicyAndDirectories applies both the host
// settings policy and server-granted writable roots to an ACP session.
func (sm *SessionManager) InitializeSessionWithSettingsPolicyAndDirectories(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctl.Client,
	agentConfig agents.Agent,
	existingSessionID string,
	workspacePath string,
	mcpServers []agentctltypes.McpServer,
	settingsPolicy SessionSettingsPolicy,
	additionalDirectories []string,
	restoreIdentities ...RestoreIdentity,
) (*InitializeResult, error) {
	attempt := deliveryStartupAttemptFor(execution)
	return sm.initializeSessionWithSettingsPolicy(
		ctx, execution, client, agentConfig, existingSessionID, workspacePath, mcpServers,
		settingsPolicy, attempt, additionalDirectories, restoreIdentities...,
	)
}

// deliveryStartupAttemptFor keeps direct InitializeSession callers compatible.
// A startup attempt exists only while InitializeAndPromptWithLayers owns it.
func deliveryStartupAttemptFor(execution *AgentExecution) *deliveryStartupAttempt {
	if execution == nil {
		return nil
	}
	return execution.deliveryStartupSnapshot()
}

func (sm *SessionManager) initializeSessionWithSettingsPolicy(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctl.Client,
	agentConfig agents.Agent,
	existingSessionID string,
	workspacePath string,
	mcpServers []agentctltypes.McpServer,
	settingsPolicy SessionSettingsPolicy,
	attempt *deliveryStartupAttempt,
	additionalDirectories []string,
	restoreIdentities ...RestoreIdentity,
) (*InitializeResult, error) {
	if settingsPolicy != SessionSettingsPolicyStrict && settingsPolicy != SessionSettingsPolicyProviderRestored {
		return nil, fmt.Errorf("unsupported session settings policy: %d", settingsPolicy)
	}
	rt := agentConfig.Runtime()
	if err := validateRequiredNativeConversation(ctx, existingSessionID, rt.SessionConfig.NativeSessionResume); err != nil {
		return nil, err
	}
	if settingsPolicy == SessionSettingsPolicyProviderRestored &&
		(!rt.SessionConfig.NativeSessionResume || existingSessionID == "") {
		return nil, fmt.Errorf("native conversation restore requires a native resumable session identity")
	}
	if turnID := execution.workflowInvocationIDValue(); turnID != "" {
		ctx = streams.WithWorkflowInvocationID(ctx, turnID)
	}
	sm.logger.Info("initializing ACP session",
		zap.String("agent_type", agentConfig.ID()),
		zap.String("workspace_path", workspacePath),
		zap.Bool("native_session_resume", rt.SessionConfig.NativeSessionResume),
		zap.String("existing_session_id", existingSessionID))

	// Step 1: Send initialize request
	sm.logger.Info("sending ACP initialize request",
		zap.String("agent_type", agentConfig.ID()))

	processGeneration := client.ProcessGeneration()
	agentInfo, err := client.Initialize(ctx, "kandev", "1.0.0")
	if err != nil {
		sm.logger.Error("ACP initialize failed",
			zap.String("agent_type", agentConfig.ID()),
			zap.Error(err))
		return nil, &SessionInitializationPhaseError{
			Phase:             SessionInitializationPhaseACPInitialize,
			ProcessGeneration: processGeneration,
			Cause:             err,
		}
	}

	result := &InitializeResult{
		AgentName:    "unknown",
		AgentVersion: "unknown",
	}
	if agentInfo != nil {
		result.AgentName = agentInfo.Name
		result.AgentVersion = agentInfo.Version
	}
	if err := sm.publishNegotiatedDeliveryMode(client, execution, attempt, agentConfig.ID()); err != nil {
		return nil, err
	}

	sm.logger.Info("ACP initialize response received",
		zap.String("agent_type", agentConfig.ID()),
		zap.String("agent_name", result.AgentName),
		zap.String("agent_version", result.AgentVersion))

	// Step 2: Create or resume ACP session based on configuration
	var restoreIdentity RestoreIdentity
	if len(restoreIdentities) > 0 {
		restoreIdentity = restoreIdentities[0]
	}
	if restoreIdentity.NativeSessionID == "" {
		restoreIdentity.NativeSessionID = existingSessionID
	}
	if restoreIdentity.TargetWorkspace == "" {
		restoreIdentity.TargetWorkspace = workspacePath
	}
	if restoreIdentity.OriginalWorkspace == "" {
		restoreIdentity.OriginalWorkspace = workspacePath
	}
	sessionID, err := sm.createOrLoadSession(ctx, client, agentConfig, existingSessionID, workspacePath, mcpServers, settingsPolicy, restoreIdentity, additionalDirectories)
	if err != nil {
		return nil, err
	}
	if !sessionID.WorkflowEndpointUnverified {
		execution.markWorkflowInvocationAttached(execution.workflowInvocationIDValue())
	}

	result.SessionID = sessionID.SessionID
	result.WorkflowEndpointUnverified = sessionID.WorkflowEndpointUnverified
	result.AttachmentAttemptID = sessionID.AttachmentAttemptID
	result.CatalogDiscovery = sessionID.CatalogDiscovery
	return result, nil
}

// publishNegotiatedDeliveryMode publishes the negotiated mode before
// session/new or session/load can emit events on the connected updates stream.
func (sm *SessionManager) publishNegotiatedDeliveryMode(
	client *agentctl.Client,
	execution *AgentExecution,
	attempt *deliveryStartupAttempt,
	agentType string,
) error {
	peerDelivery, advertised := client.DurableDeliveryCapability()
	peerVersion := uint32(0)
	peerDurable := false
	peerUnresolved := false
	if advertised {
		peerVersion = peerDelivery.Version
		peerDurable = peerDelivery.Durable
		peerUnresolved = peerDelivery.Unresolved
		if !peerDurable && peerDelivery.Reason == "storage_not_durable" {
			// A supported peer can explicitly report that its executor has no
			// retained volume. That is genuine legacy compatibility, unlike a
			// configured journal that failed to open.
			peerVersion = 0
		}
	}
	decision := NegotiateDurableDelivery(
		journal.StorageCapability{Version: journal.CurrentProtocolVersion, Durable: true},
		peerVersion,
		peerDurable,
		peerUnresolved,
	)
	if decision.Mode == DurableDeliveryBlocked {
		return fmt.Errorf("durable delivery negotiation blocked: %s", decision.Reason)
	}
	if execution != nil {
		execution.DeliveryMode = decision.Mode
		attempt.finishNegotiation(nil)
	}
	sm.logger.Info("agentctl delivery capability negotiated",
		zap.String("agent_type", agentType),
		zap.String("mode", string(decision.Mode)),
		zap.String("reason", decision.Reason),
		zap.Bool("capability_advertised", advertised))
	return nil
}

type sessionMCPResult struct {
	SessionID                  string
	AttachmentAttemptID        string
	CatalogDiscovery           *sessioncatalog.Discovery
	WorkflowEndpointUnverified bool
}

// createOrLoadSession creates a new session or loads an existing one based on agent config.
func (sm *SessionManager) createOrLoadSession(
	ctx context.Context,
	client *agentctl.Client,
	agentConfig agents.Agent,
	existingSessionID string,
	workspacePath string,
	mcpServers []agentctltypes.McpServer,
	settingsPolicy SessionSettingsPolicy,
	restoreIdentity RestoreIdentity,
	additionalDirectories []string,
) (sessionMCPResult, error) {
	rt := agentConfig.Runtime()
	sm.logger.Debug("createOrLoadSession decision",
		zap.String("agent_type", agentConfig.ID()),
		zap.Bool("native_session_resume", rt.SessionConfig.NativeSessionResume),
		zap.String("existing_session_id", existingSessionID),
		zap.Bool("will_attempt_load", rt.SessionConfig.NativeSessionResume && existingSessionID != ""))
	if rt.SessionConfig.NativeSessionResume && existingSessionID != "" {
		sessionID, err := sm.restoreExistingSession(
			ctx, client, agentConfig, existingSessionID, workspacePath, mcpServers, restoreIdentity, settingsPolicy, additionalDirectories,
		)
		if err != nil && settingsPolicy == SessionSettingsPolicyProviderRestored {
			return sessionMCPResult{}, fmt.Errorf("provider-restored recovery could not load the stored session: %w", err)
		}
		return sessionID, err
	}
	return sm.createNewSession(ctx, client, agentConfig, workspacePath, mcpServers, additionalDirectories)
}

// restoreExistingSession keeps native restore as the only automatic recovery
// action. The coordinator owns the typed outcome and metrics; transport-dead
// failures retain their original error so the caller can rebuild the connection
// instead of recording a native-state recovery block.
func (sm *SessionManager) restoreExistingSession(
	ctx context.Context,
	client *agentctl.Client,
	agentConfig agents.Agent,
	existingSessionID string,
	workspacePath string,
	mcpServers []agentctltypes.McpServer,
	identity RestoreIdentity,
	settingsPolicy SessionSettingsPolicy,
	additionalDirectories []string,
) (sessionMCPResult, error) {
	identity.NativeSessionID = existingSessionID
	identity.TargetWorkspace = workspacePath
	if identity.OriginalWorkspace == "" {
		identity.OriginalWorkspace = workspacePath
	}
	identity.NativeStateReference = existingSessionID
	capabilities := RestoreCapabilities{
		SupportsNativeLoad:    true,
		SupportsNativeResume:  true,
		SupportsDirectoryMove: !agentConfig.Runtime().SessionConfig.NewSessionOnWorkspaceRebind,
		RequiresNativeState:   true,
	}
	identityFailure := EvaluateWorkspaceRestore(WorkspaceRestoreInput{
		OriginalAgentCWD:      identity.OriginalWorkspace,
		TargetAgentCWD:        workspacePath,
		NativeStatePresent:    existingSessionID != "",
		SupportsDirectoryMove: capabilities.SupportsDirectoryMove,
	})
	var loadErr error
	var loaded sessionMCPResult
	result, err := (&RestoreCoordinator{}).Restore(ctx, RestoreCoordinatorRequest{
		Identity:        identity,
		AgentType:       agentConfig.ID(),
		AdapterVersion:  identity.AdapterVersion,
		Action:          RestoreActionNativeResume,
		TargetWorkspace: workspacePath,
		Capabilities:    capabilities,
		Failure:         identityFailure,
	}, RestoreCoordinatorHooks{
		LoadNative: func(loadCtx context.Context, nativeSessionID string) error {
			loaded, loadErr = sm.loadSession(loadCtx, client, agentConfig, nativeSessionID, mcpServers, settingsPolicy, additionalDirectories)
			return loadErr
		},
	})
	if err != nil {
		if isTransportDeadErr(loadErr) {
			sm.logger.Warn("session/load failed at transport layer, not recording native recovery block",
				zap.String("agent_type", agentConfig.ID()),
				zap.String("existing_session_id", existingSessionID),
				zap.String("reason", loadErr.Error()))
			return sessionMCPResult{}, loadErr
		}
		sm.logger.Warn("session/load blocked native replacement",
			zap.String("agent_type", agentConfig.ID()),
			zap.String("existing_session_id", existingSessionID),
			zap.String("reason", string(result.Decision.Reason)))
		return sessionMCPResult{}, err
	}
	if !result.DispatchAllowed || result.NativeSessionID == "" {
		return sessionMCPResult{}, &RestoreRequiredError{Decision: result.Decision}
	}
	return loaded, nil
}

// shouldInjectResumeContext determines if we should inject resume context for this session.
// Returns true if:
// 1. The agent explicitly opts in via SessionConfig.HistoryContextInjection
// 2. There's existing history for this session
func (sm *SessionManager) shouldInjectResumeContext(agentConfig agents.Agent, taskSessionID string) bool {
	if sm.historyManager == nil {
		return false
	}

	rt := agentConfig.Runtime()

	// Only inject if the agent explicitly opts in to history-based context injection
	if !rt.SessionConfig.HistoryContextInjection {
		return false
	}

	// Check if we have history for this session
	return sm.historyManager.HasHistory(taskSessionID)
}

// getResumeContextPrompt generates a prompt with resume context if available.
// If there's no history or context injection is disabled, returns the original prompt.
func (sm *SessionManager) getResumeContextPrompt(agentConfig agents.Agent, taskSessionID, originalPrompt string) string {
	if !sm.shouldInjectResumeContext(agentConfig, taskSessionID) {
		return originalPrompt
	}

	resumePrompt, err := sm.historyManager.GenerateResumeContext(taskSessionID, originalPrompt)
	if err != nil {
		sm.logger.Warn("failed to generate resume context, using original prompt",
			zap.String("session_id", taskSessionID),
			zap.Error(err))
		return originalPrompt
	}

	return resumePrompt
}

// loadSession restores an existing session using the adapter's compatible ACP request.
func (sm *SessionManager) loadSession(
	ctx context.Context,
	client *agentctl.Client,
	agentConfig agents.Agent,
	sessionID string,
	mcpServers []agentctltypes.McpServer,
	settingsPolicy SessionSettingsPolicy,
	additionalDirectories []string,
) (sessionMCPResult, error) {
	sm.logger.Info("restoring existing ACP session",
		zap.String("agent_type", agentConfig.ID()),
		zap.String("session_id", sessionID))

	loadSettingsPolicy := streams.SessionSettingsPolicyStrict
	if settingsPolicy == SessionSettingsPolicyProviderRestored {
		loadSettingsPolicy = streams.SessionSettingsPolicyProviderRestored
	}
	loadResult, err := client.LoadSessionWithResultAndAdditionalDirectories(ctx, sessionID, mcpServers, loadSettingsPolicy, additionalDirectories)
	if err != nil {
		// context.Canceled is caller teardown (WS disconnect, session already
		// gone) rather than an agent or transport fault, so it does not warrant
		// an ERROR + stacktrace. DeadlineExceeded is a real startup/handshake
		// timeout and stays ERROR — matching the executor startup-deadline
		// classification. The caller still classifies canceled loads as
		// transport-dead and skips the session/new fallback.
		if errors.Is(err, context.Canceled) {
			sm.logger.Warn("ACP session restoration aborted by context",
				zap.String("agent_type", agentConfig.ID()),
				zap.String("session_id", sessionID),
				zap.Error(err))
		} else {
			sm.logger.Error("ACP session restoration failed",
				zap.String("agent_type", agentConfig.ID()),
				zap.String("session_id", sessionID),
				zap.Error(err))
		}
		return sessionMCPResult{}, fmt.Errorf("session/load failed: %w", err)
	}

	sm.logger.Info("ACP session restored successfully",
		zap.String("agent_type", agentConfig.ID()),
		zap.String("session_id", sessionID))

	return sessionMCPResult{
		SessionID:           sessionID,
		AttachmentAttemptID: loadResult.AttachmentAttemptID,
		CatalogDiscovery:    loadResult.CatalogDiscovery,
		WorkflowEndpointUnverified: streams.WorkflowEndpointHandshakeRequiredFromContext(ctx) &&
			!loadResult.WorkflowEndpointConnected,
	}, nil
}

// createNewSession creates a new session via ACP session/new
func (sm *SessionManager) createNewSession(
	ctx context.Context,
	client *agentctl.Client,
	agentConfig agents.Agent,
	workspacePath string,
	mcpServers []agentctltypes.McpServer,
	additionalDirectories []string,
) (sessionMCPResult, error) {
	sm.logger.Info("sending ACP session/new request",
		zap.String("agent_type", agentConfig.ID()),
		zap.String("workspace_path", workspacePath))

	response, err := client.NewSessionWithResultAndAdditionalDirectories(ctx, workspacePath, mcpServers, additionalDirectories)
	if err != nil {
		sm.logger.Error("ACP session/new failed",
			zap.String("agent_type", agentConfig.ID()),
			zap.String("workspace_path", workspacePath),
			zap.Error(err))
		return sessionMCPResult{}, fmt.Errorf("session/new failed: %w", err)
	}

	sm.logger.Info("ACP session created successfully",
		zap.String("agent_type", agentConfig.ID()),
		zap.String("session_id", response.SessionID))

	return sessionMCPResult{SessionID: response.SessionID, AttachmentAttemptID: response.AttachmentAttemptID, CatalogDiscovery: response.CatalogDiscovery}, nil
}

// InitializeAndPrompt performs full ACP session initialization and sends the initial prompt.
// This offices:
// 1. Session initialization (initialize + creation or restoration through the adapter)
// 2. Publishing ACP session created event
// 3. Connecting WebSocket streams
// 4. Sending the initial task prompt (if provided)
// 5. Marking the execution as ready
//
// Returns the session ID on success.
func (sm *SessionManager) InitializeAndPrompt(
	ctx context.Context,
	execution *AgentExecution,
	agentConfig agents.Agent,
	taskDescription string,
	attachments []MessageAttachment,
	mcpServers []agentctltypes.McpServer,
	markReady func(executionID string) error,
	startModelPolicy StartModelPolicy,
	profileMode string,
	profileConfigOptions map[string]string,
) error {
	// Preserve the legacy call contract for direct callers: its supplied
	// configuration rides the profile layer (no separate runtime override).
	// The lifecycle manager uses the layered entry point so profile settings
	// can be snapshotted first.
	return sm.InitializeAndPromptWithLayers(
		ctx, execution, agentConfig, taskDescription, attachments, mcpServers,
		markReady,
		startModelPolicy.Model, profileMode, profileConfigOptions,
		"", "", nil,
		startModelPolicy,
	)
}

// InitializeAndPromptWithLayers performs ACP initialization with a distinct
// profile layer and final runtime layer. The original effective snapshot is
// published after the profile layer and before the runtime layer.
func (sm *SessionManager) InitializeAndPromptWithLayers(
	ctx context.Context,
	execution *AgentExecution,
	agentConfig agents.Agent,
	taskDescription string,
	attachments []MessageAttachment,
	mcpServers []agentctltypes.McpServer,
	markReady func(executionID string) error,
	profileModel string,
	profileMode string,
	profileConfigOptions map[string]string,
	runtimeModel string,
	runtimeMode string,
	runtimeConfigOptions map[string]string,
	startModelPolicy StartModelPolicy,
	setupAccepted ...func(string),
) error {
	return sm.initializeAndPromptWithLayers(
		ctx, execution, agentConfig, taskDescription, attachments, mcpServers, markReady,
		profileModel, profileMode, profileConfigOptions, runtimeModel, runtimeMode,
		runtimeConfigOptions, startModelPolicy, nil, setupAccepted...,
	)
}

func (sm *SessionManager) initializeAndPromptWithLayers(
	ctx context.Context,
	execution *AgentExecution,
	agentConfig agents.Agent,
	taskDescription string,
	attachments []MessageAttachment,
	mcpServers []agentctltypes.McpServer,
	markReady func(executionID string) error,
	profileModel string,
	profileMode string,
	profileConfigOptions map[string]string,
	runtimeModel string,
	runtimeMode string,
	runtimeConfigOptions map[string]string,
	startModelPolicy StartModelPolicy,
	reportableConfigOptions map[string]string,
	setupAccepted ...func(string),
) error {
	catalog := newStartupCatalogDiscovery(execution)
	defer func() { sm.settleStartupCatalogDiscovery(ctx, catalog, false) }()
	attempt := execution.beginDeliveryStartupAttempt(ctx)
	defer execution.releaseDeliveryStartupAttempt(attempt)
	// Every exit before native success releases pending setup-event work with
	// its own cause. A published success is idempotent and stays final.
	defer attempt.fail(ErrDurableAdoptionBlocked)
	// Withhold recognized startup model warnings from native restore until this
	// attempt's settings settle. The window is scoped to this attempt and
	// closes on every exit. Once dispatch starts, the dispatch callbacks own
	// the admission boundary so a warning can still settle during the prompt
	// handshake.
	if previous := execution.currentStartupNoticeToken(); previous != 0 {
		sm.closeStartupModelNotices(ctx, execution, previous)
	}
	noticeToken := execution.beginStartupModelNoticeWindow(
		firstNonEmptyModel(runtimeModel, profileModel, startModelPolicy.Model),
	)
	startupDispatched := false
	defer func() {
		if !startupDispatched {
			sm.closeStartupModelNotices(ctx, execution, noticeToken)
		}
	}()
	// A restored native conversation can be entering durable delivery for the
	// first time. Its setup frames still need to wait for SQL authority.
	execution.deliveryBootstrap.Store(execution.DeliveryHarnessGeneration == 1)
	defer func() {
		if !execution.isSessionInitialized() {
			execution.clearDeliveryBootstrapForAttempt(attempt)
		}
	}()
	ctx, result, err := sm.initializeCatalogOwnedACPConnection(ctx, execution, catalog, agentConfig, mcpServers, attempt)
	if err != nil {
		attempt.fail(err)
		return err
	}
	// The native start or restore accepted one host attachment operation. Bind
	// it to the notice window before configuration settlement so a delayed
	// live warning can reuse the same decision after admission closes.
	execution.acceptStartupModelNoticeOrigin(noticeToken, result.AttachmentAttemptID)
	startModelPolicy = strictAuggieTaskStartModelPolicy(startModelPolicy, execution, agentConfig)

	execution.setACPSessionID(result.SessionID)
	for _, accepted := range setupAccepted {
		accepted(result.AttachmentAttemptID)
	}
	if sm.eventPublisher != nil {
		sm.eventPublisher.PublishACPSessionCreatedWithAttempt(
			execution, result.SessionID, ResumeAttemptIDFromContext(ctx),
		)
	}
	// Native success is final once the returned identity has been accepted and
	// published. Later configuration waits and prompt dispatch must not hold
	// this result, because setup events wait on it before SQL authority exists.
	attempt.finishNative(nil)
	config := startupSessionLayerConfig{
		profileModel: profileModel, profileMode: profileMode, profileConfigOptions: profileConfigOptions,
		runtimeModel: runtimeModel, runtimeMode: runtimeMode, runtimeConfigOptions: runtimeConfigOptions,
		startModelPolicy: startModelPolicy, reportableConfigOptions: reportableConfigOptions,
	}
	modelState, err := sm.prepareStartupSessionModel(ctx, execution, agentConfig.ID(), result.SessionID, config)
	if err != nil {
		return err
	}
	layers, err := sm.applyStartupSessionLayers(ctx, execution, agentConfig.ID(), result.SessionID, modelState)
	if err != nil {
		return err
	}
	sm.finishStartupSession(ctx, execution, result.SessionID, taskDescription, attachments, noticeToken, layers)
	sm.settleStartupCatalogDiscovery(ctx, catalog, true)

	// Send the task prompt if provided, or mark the execution as ready.
	startupDispatched = true
	sm.dispatchInitialPrompt(ctx, execution, agentConfig, taskDescription, attachments, markReady, noticeToken)

	return nil
}

type startupSessionLayerConfig struct {
	profileModel            string
	profileMode             string
	profileConfigOptions    map[string]string
	runtimeModel            string
	runtimeMode             string
	runtimeConfigOptions    map[string]string
	startModelPolicy        StartModelPolicy
	reportableConfigOptions map[string]string
}

type startupSessionModelState struct {
	config                startupSessionLayerConfig
	providerDefaultConfig *CachedModelState
	preRuleModel          string
	preRuleState          *CachedModelState
	effectiveModel        startupModelSelection
	noticeRequest         string
}

type startupSessionLayerState struct {
	providerDefaultConfig *CachedModelState
	effectiveModel        startupModelSelection
	finalConfigID         string
	runtimeFailures       []string
	profileUnavailable    []unavailableLaunchSetting
	runtimeUnavailable    []unavailableLaunchSetting
	optionCatalog         *CachedModelState
}

func (sm *SessionManager) prepareStartupSessionModel(
	ctx context.Context,
	execution *AgentExecution,
	agentID, sessionID string,
	config startupSessionLayerConfig,
) (startupSessionModelState, error) {
	if !cacheFreshSessionModelState(execution) &&
		(config.profileModel != "" || config.runtimeModel != "") {
		waitForFreshSessionModelState(ctx, sm.logger, execution)
	}
	providerDefaultConfig := execution.GetModelState()
	if execution.sessionSettingsStartupPolicy() == SessionSettingsPolicyProviderRestored {
		config = providerRestoredStartupSessionLayers(config, providerDefaultConfig)
	}
	state := startupSessionModelState{
		config: config, providerDefaultConfig: providerDefaultConfig,
		preRuleModel: config.profileModel, preRuleState: cloneCachedModelState(execution.GetModelState()),
	}
	state.noticeRequest = firstNonEmptyModel(
		config.runtimeModel, config.profileModel, config.startModelPolicy.Model,
	)
	if execution.sessionSettingsStartupPolicy() == SessionSettingsPolicyProviderRestored {
		state.noticeRequest = ""
	}
	state.effectiveModel = sm.applyStartModelPolicyToEffectiveModel(
		ctx, execution, sessionID, config.profileModel, config.runtimeModel, config.startModelPolicy,
	)
	if state.effectiveModel.err != nil {
		return startupSessionModelState{}, state.effectiveModel.err
	}
	state.noticeRequest = startupNoticeRequestedModel(state.noticeRequest, state.effectiveModel.decision)
	if state.effectiveModel.decision.Warning {
		sm.publishModelSelectionWarningEvent(execution, sessionID, state.effectiveModel.decision)
	}
	state.config.profileModel = state.effectiveModel.model
	return state, nil
}

// Provider-restored sessions keep provider-owned settings and omit saved launch choices.
func providerRestoredStartupSessionLayers(
	config startupSessionLayerConfig,
	providerDefault *CachedModelState,
) startupSessionLayerConfig {
	config.profileModel = ""
	config.profileMode = ""
	config.profileConfigOptions = sanitizeProviderRestoredConfigOptions(config.profileConfigOptions, providerDefault)
	config.runtimeModel = ""
	config.runtimeMode = ""
	config.runtimeConfigOptions = sanitizeProviderRestoredConfigOptions(config.runtimeConfigOptions, providerDefault)
	config.startModelPolicy = StartModelPolicy{}
	return config
}

func (sm *SessionManager) applyStartupSessionLayers(
	ctx context.Context,
	execution *AgentExecution,
	agentID, sessionID string,
	modelState startupSessionModelState,
) (startupSessionLayerState, error) {
	config := modelState.config
	effectiveModel := modelState.effectiveModel
	piMode := startupPiModeConfigForAgent(ctx, execution, agentID, effectiveModel.decision.EffectiveModel,
		startupPiModeConfig{
			profileMode: config.profileMode, profileConfigOptions: config.profileConfigOptions,
			runtimeMode: config.runtimeMode, runtimeConfigOptions: config.runtimeConfigOptions,
		})
	config.profileMode, config.profileConfigOptions = piMode.profileMode, piMode.profileConfigOptions
	config.runtimeMode, config.runtimeConfigOptions = piMode.runtimeMode, piMode.runtimeConfigOptions
	var optionCatalog *CachedModelState
	if len(config.profileConfigOptions) > 0 || len(config.runtimeConfigOptions) > 0 {
		optionCatalog = startupModelCatalog(ctx, execution, sessionID, effectiveModel)
	}
	finalConfigID, profileModelApplied, profileOptionsApplied, profileUnavailable := sm.applyProfileSessionLayers(
		ctx, execution, config.profileModel, config.profileConfigOptions,
		effectiveModel.handled, effectiveModel.appliedModel, optionCatalog,
		config.reportableConfigOptions,
	)
	if profileModelApplied != "" && !effectiveModel.decision.SetModelCalled {
		modelState.noticeRequest = profileModelApplied
	}
	execution.updateStartupModelRequest(modelState.noticeRequest, effectiveModel.previousGeneration)
	profileOptionsApplied = appliedProfileOptions(
		profileOptionsApplied, config.profileMode, piMode.thinkingConfigID,
	)
	originalModel, originalState := originalConfigurationSnapshot(
		profileModelApplied, config.runtimeModel, modelState.preRuleModel, modelState.preRuleState, execution.GetModelState(),
	)
	sm.publishOriginalConfigOptionsWithState(
		execution, sessionID, originalModel, profileOptionsApplied, originalState,
	)
	finalConfigID, runtimeFailures, runtimeUnavailable := sm.applyRuntimeSessionLayers(
		ctx, execution, finalConfigID, config.runtimeConfigOptions, optionCatalog, config.reportableConfigOptions,
	)
	requestedMode := config.runtimeMode
	if requestedMode == "" {
		requestedMode = config.profileMode
	}
	if err := sm.applyStartupSessionMode(
		ctx, execution, sessionID, requestedMode, piMode.thinkingConfigID, piMode.thinkingModelState,
		config.runtimeMode != "",
	); err != nil {
		return startupSessionLayerState{}, err
	}
	return startupSessionLayerState{
		providerDefaultConfig: modelState.providerDefaultConfig,
		effectiveModel:        effectiveModel, finalConfigID: finalConfigID,
		runtimeFailures: runtimeFailures, profileUnavailable: profileUnavailable,
		runtimeUnavailable: runtimeUnavailable, optionCatalog: optionCatalog,
	}, nil
}

func appliedProfileOptions(
	options map[string]string,
	profileMode, thinkingConfigID string,
) map[string]string {
	if thinkingConfigID == "" || profileMode == "" {
		return options
	}
	if options == nil {
		options = make(map[string]string)
	}
	options[thinkingConfigID] = profileMode
	return options
}

func (sm *SessionManager) finishStartupSession(
	ctx context.Context,
	execution *AgentExecution,
	sessionID, taskDescription string,
	attachments []MessageAttachment,
	noticeToken uint64,
	layers startupSessionLayerState,
) {
	sm.settleStartupModelNoticesForLaunch(
		ctx, execution, sessionID, layers.finalConfigID, layers.providerDefaultConfig,
		layers.effectiveModel, noticeToken,
	)
	if taskDescription != "" || len(attachments) > 0 {
		execution.reserveInitialPrompt()
	}
	execution.setSessionInitialized(true)
	sm.publishWorkflowSessionConfigFailures(execution, sessionID, layers.runtimeFailures)
	if execution.sessionSettingsStartupPolicy() != SessionSettingsPolicyProviderRestored &&
		unavailableLaunchSettingsAllowedForModel(layers.effectiveModel.decision) {
		sm.publishUnavailableLaunchSettingsEvent(
			execution, sessionID,
			mergeUnavailableLaunchSettings(layers.profileUnavailable, layers.runtimeUnavailable), layers.optionCatalog,
		)
	}
}

type startupPiModeConfig struct {
	profileMode          string
	profileConfigOptions map[string]string
	runtimeMode          string
	runtimeConfigOptions map[string]string
	thinkingConfigID     string
	thinkingModelState   *CachedModelState
}

func startupPiModeConfigForAgent(
	ctx context.Context,
	execution *AgentExecution,
	agentID, effectiveModel string,
	config startupPiModeConfig,
) startupPiModeConfig {
	if agentID != acpcompat.PiAgentID {
		return config
	}
	if config.profileMode != "" || config.runtimeMode != "" ||
		len(config.profileConfigOptions) > 0 || len(config.runtimeConfigOptions) > 0 {
		config.thinkingModelState = piStartupModelState(ctx, execution, effectiveModel)
	}
	config.thinkingConfigID = piThinkingConfigID(config.thinkingModelState)
	config.profileMode, config.profileConfigOptions = profileconfig.PiThinkingIntent(
		config.profileMode, config.profileConfigOptions, config.thinkingConfigID,
	)
	config.runtimeMode, config.runtimeConfigOptions = profileconfig.PiThinkingIntent(
		config.runtimeMode, config.runtimeConfigOptions, config.thinkingConfigID,
	)
	if execution.sessionSettingsStartupPolicy() == SessionSettingsPolicyProviderRestored {
		config.profileMode, config.runtimeMode = "", ""
	}
	return config
}

func (sm *SessionManager) settleStartupModelNoticesForLaunch(
	ctx context.Context,
	execution *AgentExecution,
	sessionID, finalConfigID string,
	providerDefault *CachedModelState,
	selection startupModelSelection,
	noticeToken uint64,
) {
	if settled, authoritative := sm.publishSettledConfigOptions(
		execution, sessionID, finalConfigID, providerDefault,
	); settled != nil {
		sm.settleStartupModelNotices(ctx, execution, noticeToken,
			startupNoticeProof(selection, settled, authoritative))
		return
	}
	if proof := startupNoticeProof(selection, nil, false); proof.valid {
		// The correlated provider response is fresh evidence even when the
		// settled stream snapshot lags, so it can settle this warning.
		sm.settleStartupModelNotices(ctx, execution, noticeToken, proof)
	}
}

func strictAuggieTaskStartModelPolicy(
	policy StartModelPolicy,
	execution *AgentExecution,
	agentConfig agents.Agent,
) StartModelPolicy {
	if execution == nil ||
		(execution.TaskScope != TaskLaunchScopeTask && execution.TaskScope != TaskLaunchScopeAutomation) ||
		execution.IsPassthrough ||
		agentConfig == nil || agentConfig.ID() != "auggie" {
		return policy
	}
	policy.FallbackModel = ""
	policy.AutoFallback = false
	policy.RequireExactModel = true
	return policy
}

// applyStartModelPolicyToEffectiveModel resolves the effective model (profile
// start model, overridden by the persisted runtime model) and applies the
// executor-authoritative policy. The caller neutralizes the runtime override
// afterwards because the decision already accounted for it.
func (sm *SessionManager) applyStartModelPolicyToEffectiveModel(
	ctx context.Context,
	execution *AgentExecution,
	acpSessionID string,
	profileModel, runtimeModel string,
	startModelPolicy StartModelPolicy,
) (effective startupModelSelection) {
	effective.model = profileModel
	if runtimeModel != "" {
		effective.model = runtimeModel
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if effective.model == "" || client == nil {
		return effective
	}
	// The policy owns this model decision even when it deliberately continues
	// without an applied model (auto-fallback or method-not-found). Later
	// profile layers must not retry an outcome that was already handled.
	effective.handled = true
	startModelPolicy.Model = effective.model
	applier := &startupModelApplier{client: client}
	effective.captureModelBeforeSelection(client, acpSessionID)
	decision, policyErr := applyStartModelPolicy(
		ctx, sm.logger, applier,
		execution.GetModelState(), startModelPolicy,
	)
	effective.configuration = applier.result
	if policyErr != nil {
		sm.logger.Error("start model unavailable, failing session start",
			zap.String("execution_id", execution.ID),
			zap.Error(policyErr))
		effective.err = policyErr
		return effective
	}
	effective.decision = decision
	if decision.Outcome == ModelSelectionOutcomeApplied ||
		decision.Outcome == ModelSelectionOutcomeExplicitFallback ||
		decision.Outcome == ModelSelectionOutcomeUniqueVariation {
		effective.appliedModel = decision.EffectiveModel
	}
	if decision.Outcome == ModelSelectionOutcomeExplicitFallback {
		effective.model = decision.EffectiveModel
	}
	return effective
}

func (sm *SessionManager) initializeACPConnection(
	ctx context.Context,
	execution *AgentExecution,
	agentConfig agents.Agent,
	mcpServers []agentctltypes.McpServer,
	attempt *deliveryStartupAttempt,
) (context.Context, *InitializeResult, error) {
	_, sessionSpan := tracing.TraceSessionStart(
		context.Background(), execution.TaskID, execution.SessionID, execution.ID,
	)
	execution.SetSessionSpan(sessionSpan)
	ctx = trace.ContextWithSpan(ctx, sessionSpan)
	client, releaseClient := execution.AcquireAgentCtlClient()
	if client != nil {
		client.SetTraceContext(execution.SessionTraceContext())
	} else {
		return ctx, nil, fmt.Errorf("execution %q has no agentctl client", execution.ID)
	}
	ctx, initSpan := tracing.TraceSessionInit(ctx, execution.TaskID, execution.SessionID, execution.ID)
	defer initSpan.End()

	rt := agentConfig.Runtime()
	agentctlURL := client.BaseURL()
	releaseClient()
	sm.logger.Info("initializing ACP session",
		zap.String("execution_id", execution.ID), zap.String("agentctl_url", agentctlURL),
		zap.String("agent_type", agentConfig.ID()), zap.String("existing_acp_session_id", execution.ACPSessionID()),
		zap.Bool("native_session_resume", rt.SessionConfig.NativeSessionResume))
	if sm.streamManager != nil {
		if err := sm.streamManager.ConnectAllAndWait(ctx, execution); err != nil {
			return ctx, nil, err
		}
	}
	client, releaseClient = execution.AcquireAgentCtlClient()
	if client == nil {
		return ctx, nil, fmt.Errorf("execution %q has no agentctl client", execution.ID)
	}
	if execution.RequiredNativeConversationID != "" {
		ctx = context.WithValue(ctx, requiredNativeConversationKey{}, execution.RequiredNativeConversationID)
	}
	acpSessionID := execution.ACPSessionID()
	result, err := sm.initializeSessionWithSettingsPolicy(
		ctx,
		execution,
		client,
		agentConfig,
		acpSessionID,
		execution.WorkspacePath,
		mcpServers,
		execution.sessionSettingsStartupPolicy(),
		attempt,
		execution.ProjectWritableRoots,
		RestoreIdentity{
			SessionID:            execution.SessionID,
			NativeSessionID:      acpSessionID,
			AdapterVersion:       adapterVersionForExecution(execution),
			OriginalWorkspace:    execution.OriginalWorkspacePath,
			TargetWorkspace:      execution.WorkspacePath,
			NativeStateReference: acpSessionID,
		},
	)
	if err == nil && execution.InterruptedSubmissionID != "" {
		if result == nil || result.SessionID != execution.RequiredNativeConversationID {
			err = ErrDeliveryOwnerMismatch
		} else {
			err = retireInterruptedDeliverySubmission(ctx, sm.deliveryJournalReleaser(), client, execution)
		}
	}
	if err == nil && execution.replacesPredecessorGeneration() {
		if retireErr := retireUnresolvedDeliverySubmissions(ctx, sm.deliveryJournalReleaser(), client, execution); retireErr != nil {
			err = retireErr
		}
	}
	releaseClient()
	if err != nil {
		// loadSession already logged the root cause. context.Canceled is
		// caller teardown, so keep this outer boundary at WARN too —
		// otherwise the intentional load-path downgrade is undone by a
		// second ERROR stacktrace here. DeadlineExceeded stays ERROR.
		if errors.Is(err, context.Canceled) {
			sm.logger.Warn("session initialization aborted by context",
				zap.String("execution_id", execution.ID), zap.Error(err))
		} else {
			sm.logger.Error("session initialization failed",
				zap.String("execution_id", execution.ID), zap.Error(err))
		}
		return ctx, nil, err
	}
	sm.logger.Info("ACP session initialized",
		zap.String("execution_id", execution.ID), zap.String("agent_name", result.AgentName),
		zap.String("agent_version", result.AgentVersion), zap.String("session_id", result.SessionID))
	return ctx, result, nil
}

func retireUnresolvedDeliverySubmissions(
	ctx context.Context,
	releaser deliveryJournalReleaser,
	client *agentctl.Client,
	execution *AgentExecution,
) error {
	if client == nil || execution == nil || execution.SessionID == "" || execution.DeliveryHarnessGeneration == 0 {
		return nil
	}
	submissions, err := client.ListDeliverySubmissions(ctx, execution.SessionID)
	if err != nil {
		return fmt.Errorf("list prior durable delivery submissions: %w", err)
	}
	for _, submission := range submissions {
		if submission.HarnessGeneration >= execution.DeliveryHarnessGeneration || !submissionNeedsRecoveryRetirement(submission) {
			continue
		}
		if err := releaser.retire(ctx, client, submission.ID); err != nil {
			return fmt.Errorf("retire durable delivery submission %s: %w", submission.ID, err)
		}
	}
	return nil
}

// replacesPredecessorGeneration reports whether this execution starts a new
// native conversation that supersedes the committed harness generation.
func (e *AgentExecution) replacesPredecessorGeneration() bool {
	return e.ForceContextContinuation || e.ReplacesNativeConversation
}

func submissionNeedsRecoveryRetirement(submission journal.Submission) bool {
	switch submission.State {
	case journal.SubmissionPrepared, journal.SubmissionAccepted, journal.SubmissionDispatching, journal.SubmissionInterruptedUnknown:
		return true
	case journal.SubmissionCompleted:
		return !submission.TerminalEventRetained
	default:
		return false
	}
}

func (sm *SessionManager) applyProfileSessionLayers(
	ctx context.Context,
	execution *AgentExecution,
	profileModel string,
	profileConfigOptions map[string]string,
	modelPolicyHandled bool,
	policyAppliedModel string,
	optionCatalog *CachedModelState,
	reportableConfigOptions map[string]string,
) (string, string, map[string]string, []unavailableLaunchSetting) {
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return "", "", nil, nil
	}
	finalConfigID := ""
	profileModelApplied := ""
	profileConfigOptionsApplied := make(map[string]string)
	var unavailableSettings []unavailableLaunchSetting
	if profileModel != "" {
		if modelPolicyHandled {
			if policyAppliedModel == "" {
				sm.logger.Debug("start-model policy handled model without applying one",
					zap.String("execution_id", execution.ID), zap.String("model", profileModel))
			} else {
				// The start-model policy applied this model via SetModel before
				// the layers ran — record it as applied without repeating the
				// call, so a duplicate SetModel cannot fail silently behind the
				// policy's back.
				finalConfigID = modelConfigIDFromState(execution.GetModelState())
				profileModelApplied = policyAppliedModel
				sm.logger.Info("profile model applied by start-model policy",
					zap.String("execution_id", execution.ID), zap.String("model", policyAppliedModel))
			}
		} else if err := client.SetModel(ctx, profileModel); err != nil {
			sm.logger.Warn("failed to set profile model via ACP",
				zap.String("execution_id", execution.ID), zap.String("model", profileModel), zap.Error(err))
		} else {
			finalConfigID = modelConfigIDFromState(execution.GetModelState())
			profileModelApplied = profileModel
			sm.logger.Info("set profile model on ACP session",
				zap.String("execution_id", execution.ID), zap.String("model", profileModel))
		}
	}
	sanitizedOptions := verifiedStartupOptions(profileConfigOptions, optionCatalog)
	for _, configID := range sortedConfigOptionKeys(sanitizedOptions) {
		value, matched, unavailable, option := launchSettingAvailability(
			execution.AgentID, optionCatalog, configID, sanitizedOptions[configID],
		)
		if unavailable {
			if savedValue, reportable := savedLaunchSettingValueForReport(reportableConfigOptions[configID], sanitizedOptions[configID]); reportable {
				unavailableSettings = append(unavailableSettings,
					unavailableLaunchSettingFromOption(configID, savedValue, option))
			}
			continue
		}
		if matched {
			profileConfigOptionsApplied[configID] = value
			continue
		}
		// The initial value cannot confirm a runtime override after a profile write.
		setConfigOptionValue(optionCatalog.ConfigOptions, configID, "")
		if err := setStartupSessionConfigOption(ctx, execution, client, configID, value); err != nil {
			sm.logger.Warn("failed to set profile config option via ACP",
				zap.String("execution_id", execution.ID), zap.String("config_id", configID),
				zap.String("value", value), zap.Error(err))
			continue
		}
		finalConfigID = configID
		profileConfigOptionsApplied[configID] = value
		sm.logger.Info("set profile config option on ACP session",
			zap.String("execution_id", execution.ID), zap.String("config_id", configID), zap.String("value", value))
	}
	return finalConfigID, profileModelApplied, profileConfigOptionsApplied, unavailableSettings
}

func (sm *SessionManager) applyRuntimeSessionLayers(
	ctx context.Context,
	execution *AgentExecution,
	finalConfigID string,
	runtimeConfigOptions map[string]string,
	optionCatalog *CachedModelState,
	reportableConfigOptions map[string]string,
) (string, []string, []unavailableLaunchSetting) {
	failed := make([]string, 0)
	var unavailableSettings []unavailableLaunchSetting
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return finalConfigID, failed, nil
	}
	sanitizedOptions := verifiedStartupOptions(runtimeConfigOptions, optionCatalog)
	for _, configID := range sortedConfigOptionKeys(sanitizedOptions) {
		value, matched, unavailable, option := launchSettingAvailability(
			execution.AgentID, optionCatalog, configID, sanitizedOptions[configID],
		)
		if unavailable {
			if savedValue, reportable := savedLaunchSettingValueForReport(reportableConfigOptions[configID], sanitizedOptions[configID]); reportable {
				unavailableSettings = append(unavailableSettings,
					unavailableLaunchSettingFromOption(configID, savedValue, option))
			}
			continue
		}
		if matched {
			continue
		}
		if err := setStartupSessionConfigOption(ctx, execution, client, configID, value); err != nil {
			failed = append(failed, configID)
			sm.logger.Warn("failed to set runtime config option via ACP",
				zap.String("execution_id", execution.ID), zap.String("config_id", configID),
				zap.String("value", value), zap.Error(err))
			continue
		}
		finalConfigID = configID
	}
	return finalConfigID, failed, unavailableSettings
}

func setStartupSessionConfigOption(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctl.Client,
	configID, value string,
) error {
	if execution != nil && execution.sessionSettingsStartupPolicy() == SessionSettingsPolicyProviderRestored {
		return client.SetConfigOptionWithPolicy(ctx, configID, value, streams.SessionSettingsPolicyProviderRestored)
	}
	return client.SetConfigOption(ctx, configID, value)
}

func sanitizeProviderRestoredConfigOptions(options map[string]string, state *CachedModelState) map[string]string {
	if len(options) == 0 {
		return nil
	}
	_, catalogKnown := capturedRuntimeConfigOptionCatalog(state)
	if !catalogKnown {
		return nil
	}
	type optionIdentity struct {
		option streams.ConfigOption
		count  int
	}
	identities := make(map[string]optionIdentity, len(state.ConfigOptions))
	for _, option := range state.ConfigOptions {
		id := strings.TrimSpace(option.ID)
		if id == "" {
			continue
		}
		key := strings.ToLower(id)
		identity := identities[key]
		identity.count++
		identity.option = option
		identities[key] = identity
	}
	sanitized := make(map[string]string, len(options))
	for id, value := range options {
		if strings.TrimSpace(id) != id {
			continue
		}
		identity, advertised := identities[strings.ToLower(id)]
		if !advertised || identity.count != 1 || identity.option.ID != id ||
			strings.TrimSpace(identity.option.Category) == "" ||
			!isRestorableRuntimeConfigOption(id, identity.option.Category, value) {
			continue
		}
		sanitized[id] = value
	}
	if len(sanitized) == 0 {
		return nil
	}
	return sanitized
}

func (sm *SessionManager) applyExplicitSessionMode(ctx context.Context, execution *AgentExecution, sessionID, mode string) error {
	if mode == "" {
		return nil
	}
	label := "permission mode"
	if execution.AgentID == acpcompat.PiAgentID {
		label = "thinking level"
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return permissionModeBootstrapFailure(
			execution, mode, "", models.AgentErrorCauseCodePermissionModeFailed,
			models.AgentErrorCauseReasonClientUnavailable,
			fmt.Errorf("requested %s %q cannot be applied: agentctl client is unavailable", label, mode),
		)
	}
	result, err := client.SetMode(ctx, sessionID, mode)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return permissionModeBootstrapFailure(
			execution, mode, "", models.AgentErrorCauseCodePermissionModeFailed,
			models.AgentErrorCauseReasonApplicationFailed,
			fmt.Errorf("apply requested %s %q before the first prompt: %w", label, mode, err),
		)
	}
	if !result.Confirmed || result.Effective == "" {
		return permissionModeBootstrapFailure(
			execution, mode, result.Effective, models.AgentErrorCauseCodePermissionModeUnconfirmed,
			models.AgentErrorCauseReasonConfirmationMissing,
			fmt.Errorf("requested %s %q was not confirmed by the agent; the first prompt was not sent", label, mode),
		)
	}
	if result.Effective != mode {
		return permissionModeBootstrapFailure(
			execution, mode, result.Effective, models.AgentErrorCauseCodePermissionModeMismatch,
			models.AgentErrorCauseReasonEffectiveMismatch,
			fmt.Errorf("requested %s %q was not applied; agent reported %q and the first prompt was not sent", label, mode, result.Effective),
		)
	}
	sm.logger.Info("session mode confirmed before first prompt",
		zap.String("execution_id", execution.ID), zap.String("session_id", sessionID),
		zap.String("requested_mode", mode), zap.String("effective_mode", result.Effective))
	return nil
}

func permissionModeBootstrapFailure(
	execution *AgentExecution,
	requestedMode, effectiveMode, code, reason string,
	cause error,
) *BootstrapFailure {
	promptNotSent := true
	failure := &BootstrapFailure{
		Operation:     bootstrapOperation(execution),
		Code:          code,
		Reason:        reason,
		Detail:        bootstrapFailureDetail(code),
		RequestedMode: requestedMode,
		EffectiveMode: effectiveMode,
		PromptNotSent: &promptNotSent,
		Cause:         cause,
	}

	if execution.AgentID == acpcompat.PiAgentID {
		classifyThinkingFailure(failure)
	}
	return failure
}

func sortedConfigOptionKeys(options map[string]string) []string {
	keys := make([]string, 0, len(options))
	for key := range options {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func (sm *SessionManager) publishSettledConfigOptions(
	execution *AgentExecution,
	acpSessionID string,
	finalConfigID string,
	providerDefaultConfig *CachedModelState,
) (*CachedModelState, bool) {
	baselineCandidate, live, ready := execution.SettleConfigOptions(finalConfigID, providerDefaultConfig)
	if !ready || baselineCandidate == nil || live == nil {
		return nil, false
	}
	if sm.eventPublisher != nil {
		event := agentctl.AgentEvent{
			Type:                    streams.EventTypeSessionModels,
			SessionID:               acpSessionID,
			SessionSettingsPolicy:   providerRestoredSettingsPolicy(execution),
			CurrentModelID:          live.CurrentModelID,
			SessionModels:           live.Models,
			ConfigOptions:           live.ConfigOptions,
			VerifiedConfigOptionIDs: live.VerifiedConfigOptionIDs,
			ConfigBaselineCandidate: baselineCandidate.ConfigOptions,
			Data:                    map[string]any{"config_options_settled": true},
		}
		if live.ConfigOptionsComplete {
			event.Data[streams.ConfigOptionsCompleteKey] = true
		}
		if live.ConfigOptionsDisplayOnly {
			event.Data[streams.ConfigOptionsDisplayOnlyKey] = true
			event.Data[streams.ConfigOptionsConfigIDKey] = live.ConfigID
		}
		if live.ConfigOptionsComplete || len(live.VerifiedConfigOptionIDs) > 0 || live.ConfigOptionsDisplayOnly {
			event.SessionSettingsGeneration = live.SessionSettingsGeneration
		}
		sm.eventPublisher.PublishAgentStreamEvent(execution, event)
	}
	authoritative := finalConfigID != "" ||
		live.ConfigSource == streams.ConfigOptionsSourceProviderResponse
	return live, authoritative
}

// publishModelFallbackEvent broadcasts an explicit "using fallback model"
// signal so the UI can surface why the session is not on the configured
// start model. The event carries the fallback model id in Data.
func (sm *SessionManager) publishModelFallbackEvent(
	execution *AgentExecution,
	acpSessionID string,
	fallbackModel string,
) {
	if sm.eventPublisher == nil || fallbackModel == "" {
		return
	}
	sm.eventPublisher.PublishAgentStreamEvent(execution, agentctl.AgentEvent{
		Type:          streams.EventTypeSessionModelFallback,
		SessionID:     acpSessionID,
		FallbackModel: fallbackModel,
	})
}

// publishModelSelectionWarningEvent emits the provider-neutral decision and
// keeps the legacy fallback event as a compatibility projection for clients
// that still listen for session_model_fallback.
func (sm *SessionManager) publishModelSelectionWarningEvent(
	execution *AgentExecution,
	acpSessionID string,
	decision ModelSelectionDecision,
) {
	if sm.eventPublisher == nil || execution == nil || !decision.Warning {
		return
	}
	decisionIDBytes := sha256.Sum256([]byte(strings.Join([]string{
		execution.ID,
		acpSessionID,
		decision.RequestedModel,
		decision.Reason,
		decision.EffectiveModel,
	}, "|")))
	warning := &streams.ModelSelectionWarning{
		Kind:              "model_selection_warning",
		DecisionID:        hex.EncodeToString(decisionIDBytes[:]),
		Reason:            decision.Reason,
		RequestedModel:    decision.RequestedModel,
		EffectiveModel:    decision.EffectiveModel,
		AgentID:           execution.AgentID,
		ExecutorType:      string(execution.RuntimeName),
		ExecutorProfileID: execution.metadataString(MetadataKeyExecutorProfileID),
	}
	if decision.Outcome == ModelSelectionOutcomeExplicitFallback {
		warning.FallbackModel = decision.EffectiveModel
	}
	sm.eventPublisher.PublishAgentStreamEvent(execution, agentctl.AgentEvent{
		Type:                  streams.EventTypeSessionModelSelectionWarning,
		SessionID:             acpSessionID,
		CurrentModelID:        warning.EffectiveModel,
		ModelSelectionWarning: warning,
	})
	if warning.FallbackModel != "" {
		sm.publishModelFallbackEvent(execution, acpSessionID, warning.FallbackModel)
	}
}

func (sm *SessionManager) publishWorkflowSessionConfigFailures(
	execution *AgentExecution,
	acpSessionID string,
	failures []string,
) {
	if sm.eventPublisher == nil || len(failures) == 0 {
		return
	}
	sm.eventPublisher.PublishAgentStreamEvent(execution, agentctl.AgentEvent{
		Type:      streams.EventTypeSessionModels,
		SessionID: acpSessionID,
		Data: map[string]any{
			"workflow_session_config_failures": append([]string(nil), failures...),
		},
	})
}

// publishOriginalConfigOptions publishes the profile-settled model and option
// values before any runtime override layer is applied. The orchestrator uses
// the marker to write the task session's immutable original snapshot once.
func originalConfigurationSnapshot(
	profileModelApplied, runtimeModel, preRuleModel string,
	preRuleState, appliedState *CachedModelState,
) (string, *CachedModelState) {
	if runtimeModel == "" || runtimeModel == preRuleModel {
		return profileModelApplied, appliedState
	}
	return preRuleModel, preRuleStateForModel(preRuleModel, preRuleState)
}

// preRuleStateForModel retains observed options only when they belong to the
// model. When a workflow override selected another model before the profile
// model was applied, those defaults are unverified for the profile model; omit
// them so restore selects the model and lets the provider settle its defaults.
func preRuleStateForModel(model string, state *CachedModelState) *CachedModelState {
	if state == nil {
		return nil
	}
	snapshot := cloneCachedModelState(state)
	if strings.TrimSpace(model) == "" || strings.TrimSpace(snapshot.CurrentModelID) == strings.TrimSpace(model) {
		return snapshot
	}
	snapshot.CurrentModelID = model
	snapshot.ConfigOptions = nil
	snapshot.ConfigOptionsComplete = false
	snapshot.ConfigOptionsDisplayOnly = false
	snapshot.ConfigOptionsSettled = false
	snapshot.VerifiedConfigOptionIDs = nil
	return snapshot
}

func (sm *SessionManager) publishOriginalConfigOptions(execution *AgentExecution, acpSessionID string) {
	sm.publishOriginalConfigOptionsWithProfile(execution, acpSessionID, "", nil)
}

func (sm *SessionManager) publishOriginalConfigOptionsWithProfile(
	execution *AgentExecution,
	acpSessionID string,
	profileModel string,
	profileConfigOptions map[string]string,
) {
	sm.publishOriginalConfigOptionsWithState(
		execution, acpSessionID, profileModel, profileConfigOptions, execution.GetModelState(),
	)
}

func (sm *SessionManager) publishOriginalConfigOptionsWithState(
	execution *AgentExecution,
	acpSessionID string,
	profileModel string,
	profileConfigOptions map[string]string,
	state *CachedModelState,
) {
	if sm.eventPublisher == nil || execution == nil {
		return
	}
	if state == nil {
		return
	}
	options := make([]streams.ConfigOption, len(state.ConfigOptions))
	copy(options, state.ConfigOptions)
	currentModel := state.CurrentModelID
	if profileModel != "" {
		currentModel = profileModel
	}
	if currentModel != "" {
		if !setConfigOptionValue(options, modelConfigOptionID, currentModel) {
			options = append(options, streams.ConfigOption{ID: modelConfigOptionID, Category: modelConfigOptionID, CurrentValue: currentModel})
		}
	}
	for configID, value := range profileconfig.SanitizeConfigOptions(profileConfigOptions) {
		if !setConfigOptionValue(options, configID, value) {
			options = append(options, streams.ConfigOption{ID: configID, CurrentValue: value})
		}
	}
	if currentModel == "" && len(options) == 0 {
		return
	}
	sm.eventPublisher.PublishAgentStreamEvent(execution, agentctl.AgentEvent{
		Type:                    streams.EventTypeSessionModels,
		SessionID:               acpSessionID,
		SessionSettingsPolicy:   providerRestoredSettingsPolicy(execution),
		CurrentModelID:          currentModel,
		SessionModels:           state.Models,
		ConfigOptions:           options,
		OriginalConfigCandidate: options,
		Data:                    map[string]any{"original_config_settled": true},
	})
}

func providerRestoredSettingsPolicy(execution *AgentExecution) streams.SessionSettingsPolicy {
	if execution == nil {
		return ""
	}
	return sessionSettingsProjectionPolicy(execution.sessionSettingsProjectionPolicy())
}

func setConfigOptionValue(options []streams.ConfigOption, configID, value string) bool {
	for index := range options {
		if options[index].ID == configID || (configID == modelConfigOptionID && options[index].Category == modelConfigOptionID) {
			options[index].CurrentValue = value
			return true
		}
	}
	return false
}

func modelConfigIDFromState(state *CachedModelState) string {
	if state == nil {
		return modelConfigOptionID
	}
	for _, option := range state.ConfigOptions {
		if option.ID == modelConfigOptionID || option.Category == modelConfigOptionID {
			return option.ID
		}
	}
	return modelConfigOptionID
}

// convertAttachments converts lifecycle.MessageAttachment to v1.MessageAttachment for ACP.
func convertAttachments(attachments []MessageAttachment) []v1.MessageAttachment {
	if len(attachments) == 0 {
		return nil
	}
	result := make([]v1.MessageAttachment, 0, len(attachments))
	for _, att := range attachments {
		result = append(result, v1.MessageAttachment{
			CommentID: att.CommentID, AttachmentID: att.AttachmentID,
			Type:         att.Type,
			Data:         att.Data,
			MimeType:     att.MimeType,
			Name:         att.Name,
			SizeBytes:    att.SizeBytes,
			DeliveryMode: att.DeliveryMode,
		})
	}
	return result
}

func (e *AgentExecution) reserveInitialPrompt() uint64 {
	e.promptLifecycleMu.Lock()
	defer e.promptLifecycleMu.Unlock()
	e.initialPromptReservation++
	e.initialPromptPending = true
	return e.initialPromptReservation
}

func (e *AgentExecution) releaseInitialPrompt(reservation uint64) {
	e.promptLifecycleMu.Lock()
	defer e.promptLifecycleMu.Unlock()
	if e.initialPromptReservation == reservation {
		e.initialPromptPending = false
	}
}

// dispatchInitialPrompt sends the initial task prompt or marks the execution as ready.
// For sessions with a task description, sends the prompt asynchronously.
// For resumed sessions (fork_session pattern), defers context injection to the first user message.
// For all other cases, marks the execution ready immediately.
func (sm *SessionManager) dispatchInitialPrompt(ctx context.Context, execution *AgentExecution, agentConfig agents.Agent, taskDescription string, attachments []MessageAttachment, markReady func(executionID string) error, noticeToken uint64) {
	closeAdmission := func() { sm.closeStartupModelNotices(ctx, execution, noticeToken) }
	switch {
	case taskDescription != "" || len(attachments) > 0:
		sm.dispatchInitialTaskPrompt(ctx, execution, agentConfig, taskDescription, attachments, closeAdmission)
	case sm.shouldInjectResumeContext(agentConfig, execution.SessionID):
		execution.needsResumeContext = true
		sm.logger.Info("session has history for context injection, will inject on first user prompt",
			zap.String("execution_id", execution.ID),
			zap.String("session_id", execution.SessionID))
		closeAdmission()
		sm.markInitialPromptReady(execution, markReady)
	default:
		sm.logger.Debug("no task description and no resume context needed, marking as ready",
			zap.String("execution_id", execution.ID))
		closeAdmission()
		sm.markInitialPromptReady(execution, markReady)
	}
}

func (sm *SessionManager) markInitialPromptReady(execution *AgentExecution, markReady func(executionID string) error) {
	if err := markReady(execution.ID); err != nil {
		sm.logger.Error("failed to mark execution as ready",
			zap.String("execution_id", execution.ID),
			zap.Error(err))
	}
}

func (sm *SessionManager) dispatchInitialTaskPrompt(
	ctx context.Context,
	execution *AgentExecution,
	agentConfig agents.Agent,
	taskDescription string,
	attachments []MessageAttachment,
	closeAdmission func(),
) {
	reservation := execution.reserveInitialPrompt()
	// The orchestrator wrapped the prompt with the Kandev system block
	// before handing it to the runtime; do not re-wrap here.
	effectivePrompt := sm.getResumeContextPrompt(agentConfig, execution.SessionID, taskDescription)
	if effectivePrompt != taskDescription {
		sm.logger.Info("injecting resume context into initial prompt",
			zap.String("execution_id", execution.ID),
			zap.String("session_id", execution.SessionID),
			zap.Int("original_length", len(taskDescription)),
			zap.Int("effective_length", len(effectivePrompt)),
			zap.String("original_hash", continuationPromptHash(taskDescription)),
			zap.String("effective_hash", continuationPromptHash(effectivePrompt)))
	}
	acpAttachments := convertAttachments(attachments)
	beforeAdmission, onDispatched, onInitialPromptFailure := execution.takeInitialPromptDispatchCallbacks()
	onInitialPromptWorkAccepted := execution.takeInitialPromptCompletionCallback()
	onDispatched = wrapStartupNoticeDispatch(onDispatched, closeAdmission)
	onDispatched = wrapOfficeWakeDispatch(execution, taskDescription, onDispatched)
	initialSubmissionID := initialPromptDeliverySubmissionID(execution)
	admissionRejectedHandler, failureHandler := sm.initialPromptHandlers(onInitialPromptFailure)
	admissionRejectedHandler = wrapStartupNoticeFailure(admissionRejectedHandler, closeAdmission)
	failureHandler = wrapStartupNoticeFailure(failureHandler, closeAdmission)
	go func() {
		defer execution.releaseInitialPrompt(reservation)
		defer closeAdmission()
		promptCtx, cancel := appctx.Detached(ctx, sm.stopCh, 0)
		defer cancel()
		_, err := sm.sendPrompt(
			promptCtx,
			execution,
			effectivePrompt,
			false,
			acpAttachments,
			false,
			sendPromptCallbacks{
				beforeAdmission:          beforeAdmission,
				onAdmissionRejected:      admissionRejectedHandler,
				onDispatched:             onDispatched,
				onFailure:                failureHandler,
				onInitialPromptWork:      onInitialPromptWorkAccepted,
				deliverySubmissionID:     initialSubmissionID,
				initialPromptReservation: reservation,
			},
			false,
		)
		if err != nil {
			// During graceful shutdown the agent subprocess is terminated,
			// so an in-flight initial prompt fails with a transport death
			// or context cancellation. That is an expected teardown race,
			// not a fault: log WARN without a stack trace so it does not
			// masquerade as a crash.
			if sm.stopChClosed() || isTransportDeadErr(err) {
				sm.logger.Warn("initial prompt aborted during shutdown",
					zap.String("execution_id", execution.ID),
					zap.String("error", err.Error()))
			} else {
				sm.logger.Error("initial prompt failed",
					zap.String("execution_id", execution.ID),
					zap.Error(err))
			}
			return
		}
	}()
}

func (sm *SessionManager) initialPromptHandlers(
	onInitialPromptFailure func(),
) (func(InitialPromptFailure), func(InitialPromptFailure)) {
	if onInitialPromptFailure == nil {
		return nil, sm.initialPromptFailure
	}
	initialPromptFailure := sm.initialPromptFailure
	admissionRejected := func(InitialPromptFailure) { onInitialPromptFailure() }
	failure := func(failure InitialPromptFailure) {
		onInitialPromptFailure()
		if initialPromptFailure != nil {
			initialPromptFailure(failure)
		}
	}
	return admissionRejected, failure
}

func wrapStartupNoticeDispatch(handler func(), closeAdmission func()) func() {
	if handler == nil {
		return closeAdmission
	}
	return func() {
		closeAdmission()
		handler()
	}
}

func wrapOfficeWakeDispatch(execution *AgentExecution, taskDescription string, handler func()) func() {
	wake := execution.officeWakePrompt.Load()
	if wake == nil || *wake != taskDescription {
		return handler
	}
	return func() {
		execution.officeWakePrompt.CompareAndSwap(wake, nil)
		if handler != nil {
			handler()
		}
	}
}

func wrapStartupNoticeFailure(handler func(InitialPromptFailure), closeAdmission func()) func(InitialPromptFailure) {
	return func(failure InitialPromptFailure) {
		closeAdmission()
		if handler != nil {
			handler(failure)
		}
	}
}

// buildEffectivePrompt applies resume context injection if needed, returning the effective prompt to send.
// The Kandev MCP system block is intentionally NOT re-injected here — it is
// only attached to the very first prompt of a task at the orchestrator layer.
// On resume, the agent CLI's restored conversation already contains it.
func (sm *SessionManager) buildEffectivePrompt(execution *AgentExecution, prompt string) string {
	if !execution.needsResumeContext || execution.resumeContextInjected || isSlashCommandPrompt(prompt) {
		return prompt
	}
	effectivePrompt := prompt
	if sm.historyManager != nil {
		resumePrompt, err := sm.historyManager.GenerateResumeContext(execution.SessionID, prompt)
		switch {
		case err != nil:
			sm.logger.Warn("failed to generate resume context for follow-up prompt",
				zap.String("execution_id", execution.ID),
				zap.Error(err))
		case resumePrompt != prompt:
			effectivePrompt = resumePrompt
			sm.logger.Info("injecting resume context into follow-up prompt",
				zap.String("execution_id", execution.ID),
				zap.String("session_id", execution.SessionID),
				zap.Int("original_length", len(prompt)),
				zap.Int("effective_length", len(effectivePrompt)),
				zap.String("original_hash", continuationPromptHash(prompt)),
				zap.String("effective_hash", continuationPromptHash(effectivePrompt)))
		}
	}
	execution.resumeContextInjected = true
	return effectivePrompt
}

func continuationPromptHash(prompt string) string {
	hash := sha256.Sum256([]byte(prompt))
	return hex.EncodeToString(hash[:])
}

// waitForPromptDone waits for the prompt to complete, checking for stalls periodically.
func (sm *SessionManager) waitForPromptDone(
	ctx context.Context,
	execution *AgentExecution,
	promptGeneration uint64,
) (*PromptResult, error) {
	stallInterval, stallThreshold := promptStallTiming()
	stallTicker := time.NewTicker(stallInterval)
	defer stallTicker.Stop()
	var reportedStall stallReport
	startupGeneration := execution.startupAttemptSnapshot()

	for {
		select {
		case signal := <-execution.promptDoneCh:
			if signal.StartupGeneration != startupGeneration &&
				(signal.StartupGeneration != 0 || startupGeneration != 0) {
				sm.logger.Debug("ignoring completion signal for superseded startup generation",
					zap.String("execution_id", execution.ID),
					zap.Uint64("signal_startup_generation", signal.StartupGeneration),
					zap.Uint64("active_startup_generation", startupGeneration))
				continue
			}
			if promptGeneration != 0 && signal.PromptGeneration != promptGeneration &&
				(signal.PromptGeneration != 0 || !signal.IsError) {
				sm.logger.Debug("ignoring completion signal for superseded prompt generation",
					zap.String("execution_id", execution.ID),
					zap.Uint64("signal_prompt_generation", signal.PromptGeneration),
					zap.Uint64("active_prompt_generation", promptGeneration))
				continue
			}
			if signal.IsError {
				// A transport death or cancel-release during shutdown is a
				// benign teardown race, not an agent fault. Log WARN (no stack
				// trace) for those; keep ERROR for genuine agent failures on an
				// active session.
				if isBenignPromptTeardown(signal.Error) || sm.stopChClosed() {
					sm.logger.Warn("prompt aborted during shutdown",
						zap.String("execution_id", execution.ID),
						zap.String("error", signal.Error))
				} else {
					sm.logger.Error("prompt completed with error",
						zap.String("execution_id", execution.ID),
						zap.String("error", signal.Error))
				}
				// Wrap cancel-release sentinels so PromptTask can identify them and
				// skip the REVIEW task-state transition — the user is cancelling, not
				// hitting a real agent failure.
				if isCancelReleaseError(signal.Error) {
					return nil, fmt.Errorf("%w: %s: %w", ErrAgentReported, signal.Error, ErrCancelEscalated)
				}
				if signal.Uncertain {
					return nil, fmt.Errorf("%w: %s", ErrUncertainPromptDelivery, signal.Error)
				}
				if signal.PromptFailureDisposition == streams.PromptFailureDispositionRetainRuntime &&
					signal.PromptFailureDisposition.Valid() {
					return nil, &RetainedPromptFailureError{
						Message:     signal.Error,
						Disposition: signal.PromptFailureDisposition,
					}
				}
				return nil, fmt.Errorf("%w: %s", ErrAgentReported, signal.Error)
			}

			// Peek at buffer for return value
			execution.messageMu.Lock()
			agentMessage := execution.messageBuffer.String()
			execution.messageMu.Unlock()

			sm.logger.Info("prompt completed",
				zap.String("execution_id", execution.ID),
				zap.String("stop_reason", signal.StopReason),
				zap.Int("message_length", len(agentMessage)))

			// Note: markReady is NOT called here — handleAgentEvent(complete) already handles it.
			return &PromptResult{
				StopReason:   signal.StopReason,
				AgentMessage: agentMessage,
			}, nil

		case <-ctx.Done():
			return nil, ctx.Err()

		case <-stallTicker.C:
			reportedStall = sm.reportPromptStall(ctx, execution, promptGeneration, stallThreshold, reportedStall)
		}
	}
}

// stallReport identifies one reported silence. Turn activity advances the epoch,
// so a later silence in the same prompt has a different identity.
type stallReport struct {
	generation    uint64
	activityEpoch uint64
}

// reportPromptStall publishes one stall notice when the current silence reaches
// threshold and was not already reported as last. It returns the most recently
// reported silence.
func (sm *SessionManager) reportPromptStall(
	ctx context.Context,
	execution *AgentExecution,
	promptGeneration uint64,
	threshold time.Duration,
	last stallReport,
) stallReport {
	snapshot, owned := sm.capturePromptStall(ctx, execution, promptGeneration)
	if !owned {
		return last
	}
	current := stallReport{generation: promptGeneration, activityEpoch: snapshot.activityEpoch}
	elapsed := time.Since(snapshot.lastActivity)
	if current == last || elapsed < threshold {
		return last
	}
	snapshot.diagnostic.StreamStages = captureStreamStages(execution)
	snapshot.diagnostic.ElapsedMillis = elapsed.Milliseconds()
	sm.logger.Warn("agent stall detected: no events received",
		zap.Any("stall", snapshot.diagnostic))
	if sm.eventPublisher != nil {
		sm.eventPublisher.PublishAgentStalled(
			ctx,
			execution,
			promptGeneration,
			snapshot.lastActivity,
			elapsed,
			snapshot.activityEpoch,
			!snapshot.outputObserved,
			snapshot.accepted,
		)
	}
	return current
}

func isCancelReleaseError(msg string) bool {
	return strings.HasPrefix(msg, "cancel escalated") ||
		strings.Contains(msg, "prompt abandoned after cancel")
}

// stopChClosed reports whether graceful shutdown has already been signalled.
// A closed stopCh means an in-flight prompt failure is a teardown race rather
// than a fault. A nil stopCh (e.g. tests that don't wire shutdown) is treated
// as not shutting down.
func (sm *SessionManager) stopChClosed() bool {
	if sm.stopCh == nil {
		return false
	}
	select {
	case <-sm.stopCh:
		return true
	default:
		return false
	}
}

// isBenignPromptTeardown reports whether a prompt-completion error string is a
// benign teardown race: an ACP transport death (the agent subprocess was
// terminated mid-prompt during shutdown) or a cancel-release sentinel. The
// prompt-completion signal carries the error as a string, so this matches the
// same phrases isTransportDeadErr matches on an error value.
func isBenignPromptTeardown(msg string) bool {
	if msg == "" {
		return false
	}
	if isCancelReleaseError(msg) {
		return true
	}
	return strings.Contains(msg, "peer disconnected") ||
		strings.Contains(msg, "connection closed") ||
		strings.Contains(msg, "notification queue overflow") ||
		strings.Contains(msg, context.Canceled.Error())
}

// SendPrompt sends a prompt to an agent execution and waits for completion.
// For initial prompts, pass validateStatus=false. For follow-up prompts, pass validateStatus=true.
// When dispatchOnly is true, returns once agentctl.Prompt has accepted the prompt
// instead of blocking on the agent's complete event — used by the MCP message_task
// path so the tool call doesn't hang for the duration of the target's turn.
// Attachments (images) are passed to the agent if provided.
// Returns the prompt result containing the stop reason and agent message.
// Note: MarkReady is handled by handleAgentEvent(complete), not by this method.
func (sm *SessionManager) SendPrompt(
	ctx context.Context,
	execution *AgentExecution,
	prompt string,
	validateStatus bool,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
) (*PromptResult, error) {
	return sm.sendPrompt(ctx, execution, prompt, validateStatus, attachments, dispatchOnly, sendPromptCallbacks{}, false)
}

// SendPromptWithDispatchCallback reports the point at which agentctl accepted
// the prompt while preserving SendPrompt's completion semantics.
func (sm *SessionManager) SendPromptWithDispatchCallback(
	ctx context.Context,
	execution *AgentExecution,
	prompt string,
	validateStatus bool,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	onDispatched func(),
) (*PromptResult, error) {
	return sm.SendPromptWithDispatchCallbackAndSubmissionID(
		ctx, execution, prompt, validateStatus, attachments, dispatchOnly, onDispatched, "",
	)
}

// SendPromptWithDispatchCallbackAndSubmissionID is the queue-delivery variant
// that preserves a backend-owned submission identity through reconnects.
func (sm *SessionManager) SendPromptWithDispatchCallbackAndSubmissionID(
	ctx context.Context,
	execution *AgentExecution,
	prompt string,
	validateStatus bool,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	onDispatched func(),
	submissionID string,
) (*PromptResult, error) {
	return sm.sendPrompt(
		ctx,
		execution,
		prompt,
		validateStatus,
		attachments,
		dispatchOnly,
		sendPromptCallbacks{
			onDispatched:         onDispatched,
			deliverySubmissionID: submissionID,
		},
		false,
	)
}

// SendPromptWithAdmissionCallback reports the final point before a new prompt
// generation is allocated. Callers can revalidate dispatch ownership after
// stream preparation and reject work that was cancelled or superseded.
func (sm *SessionManager) SendPromptWithAdmissionCallback(
	ctx context.Context,
	execution *AgentExecution,
	prompt string,
	validateStatus bool,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched func(),
) (*PromptResult, error) {
	return sm.SendPromptWithAdmissionCallbackAndSubmissionID(
		ctx, execution, prompt, validateStatus, attachments, dispatchOnly, beforeAdmission, onDispatched, "",
	)
}

// SendPromptWithAdmissionCallbackAndSubmissionID combines queue admission
// fencing with a durable delivery identity for one prompt submission.
func (sm *SessionManager) SendPromptWithAdmissionCallbackAndSubmissionID(
	ctx context.Context,
	execution *AgentExecution,
	prompt string,
	validateStatus bool,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched func(),
	submissionID string,
) (*PromptResult, error) {
	return sm.sendPrompt(
		ctx,
		execution,
		prompt,
		validateStatus,
		attachments,
		dispatchOnly,
		sendPromptCallbacks{
			beforeAdmission:      beforeAdmission,
			onDispatched:         onDispatched,
			deliverySubmissionID: submissionID,
		},
		false,
	)
}

// activePromptGeneration returns the dispatched, in-flight prompt generation a
// steer must reuse, or 0 when there is none to steer into. The execution store
// is the authoritative, lock-guarded source; tests that build a SessionManager
// without one apply the same predicate directly.
func (sm *SessionManager) activePromptGeneration(execution *AgentExecution) uint64 {
	if sm.executionStore != nil {
		return sm.executionStore.ActivePromptGeneration(execution.ID)
	}
	gen := execution.promptGeneration
	if gen == 0 || execution.dispatchedPromptGeneration != gen || execution.promptCompletionGeneration == gen {
		return 0
	}
	return gen
}

// markPromptDispatched records that an ordinary prompt's generation reached
// agentctl, making it eligible for a steer to reuse. Mirrors the store predicate
// for the no-store test path.
func (sm *SessionManager) markPromptDispatched(execution *AgentExecution, generation uint64) {
	if sm.executionStore != nil {
		sm.executionStore.MarkPromptDispatched(execution.ID, generation)
		return
	}
	execution.promptLifecycleMu.Lock()
	defer execution.promptLifecycleMu.Unlock()
	if generation != 0 && execution.promptGeneration == generation &&
		execution.promptCompletionGeneration != generation && execution.dispatchedPromptGeneration != generation {
		execution.dispatchedPromptGeneration = generation
		execution.armAcceptedPromptActivity()
	}
}

// SendPromptSteerWithDispatchCallback delivers a steer into a still-generating
// turn. It deliberately bypasses the serialized path in sendPrompt: taking
// execution.promptMu or waiting on the pending-dispatch barrier would hold the
// steer until the very turn it is meant to interrupt has ended, defeating the
// feature. Instead it issues the ACP PromptSteer against the *active* prompt
// generation, so agentctl folds the message into the running turn (or hands the
// turn off) while the predecessor's completion waiter and streaming buffers stay
// authoritative.
//
// Reusing the active generation is load-bearing: the single real completion the
// ACP adapter emits (the predecessor's early end_turn is suppressed there) then
// carries that generation and wakes the predecessor's waitForPromptDone. A fresh
// generation would be discarded as a mismatch and the predecessor would hang.
// This path therefore never begins a new generation, resets buffers, drains
// promptDoneCh, or opens a completion barrier — the ACP adapter's
// beginSteerHandoff owns the gate transfer and generation-keyed suppression.
//
// Delivery is opportunistic: with no live turn to fold into (idle, a turn that
// was admitted but not yet dispatched, one that already completed, or a
// disconnected stream) there is nothing to steer. The orchestrator receives
// ErrSteerNotDispatched and re-enters ordinary prompt admission in submission
// order rather than sending around the queue.
func (sm *SessionManager) SendPromptSteerWithDispatchCallback(
	ctx context.Context,
	execution *AgentExecution,
	prompt string,
	validateStatus bool,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	onDispatched func(),
) (*PromptResult, error) {
	if err := execution.validateBuiltinIntent(ctx); err != nil {
		return nil, err
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	releaseClient()
	if client == nil {
		return nil, fmt.Errorf("execution %q has no agentctl client", execution.ID)
	}
	if validateStatus && execution.Status != v1.AgentStatusRunning && execution.Status != v1.AgentStatusReady {
		return nil, fmt.Errorf("execution %q is not ready for prompts (status: %s)", execution.ID, execution.Status)
	}

	// Avoid an upload when there is no generation to steer into. This is only an
	// optimization; the lock-guarded dispatch below remains authoritative for
	// the race where the active generation completes during materialization.
	if sm.activePromptGeneration(execution) == 0 {
		return nil, ErrSteerNotDispatched
	}

	// Resolve claimed descriptors before the steer takes promptLifecycleMu.
	// Materialization streams file bytes to agentctl and dispatchSteerLocked holds
	// that lock under a bounded timeout, so uploading inside it would let a large
	// attachment block the lifecycle lock for the length of a network write.
	//
	// A failure here returns instead of falling back: the ordinary prompt route
	// would carry the same unresolved descriptor, and the agent would receive a
	// reference to bytes that are absent from the session.
	materialized, err := sm.materializeAttachments(ctx, execution, attachments)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSteerAttachmentMaterialization, err)
	}

	steered, err := sm.tryDispatchSteer(ctx, execution, prompt, materialized)
	if err != nil {
		return nil, err
	}
	if !steered {
		return nil, ErrSteerNotDispatched
	}
	if onDispatched != nil {
		onDispatched()
	}
	// A steer never owns turn completion — the predecessor's waiter does — so it
	// always returns dispatched-and-continue regardless of the caller's
	// dispatchOnly hint.
	return &PromptResult{StopReason: PromptStopReasonDispatched}, nil
}

// steerDispatchTimeout bounds how long tryDispatchSteer holds promptLifecycleMu
// waiting for agentctl to acknowledge the steer. The healthy path is a single WS
// round-trip (agentctl acks before it runs the prompt), but sendStreamRequest has
// no deadline of its own, so a half-open connection could otherwise pin the lock
// — wedging this execution's completion claims and new prompts — until the stream
// tears down. A timeout lands on the error path without retrying the steer.
// Exposed as a var so tests can shorten it.
var steerDispatchTimeout = 5 * time.Second

// tryDispatchSteer selects the active dispatched generation and issues the steer
// against it while holding promptLifecycleMu, so neither a completion
// (claimPromptCompletion) nor a new turn (beginExecutionPrompt) — both of which
// take the same lock — can invalidate the chosen generation between the read and
// the send. Without this the read-then-send gap is a TOCTOU: the turn could
// complete in the window and the steer would fire on a dead generation whose
// completion the manager then discards as already-claimed.
//
// Holding the lock across the RPC is deadlock-free: the ACP client resolves the
// prompt-ack on its read loop, while the event worker that takes this lock is a
// separate goroutine (see agent.go readUpdatesStream) — a completion event
// arriving first is enqueued, never inline, so it cannot backpressure the ack.
// The RPC is bounded by steerDispatchTimeout so the lock is never held on a
// stalled connection, and the history append is done after the lock is released.
//
// Returns (false, nil) when there is nothing to steer into — no live generation,
// or the stream is not connected — so the orchestrator can admit an ordinary
// prompt.
// It deliberately uses the single fast RPC, not dispatchPrompt's reconnect path:
// a disconnected stream means there is no live turn to fold into, and reconnect
// can block for seconds, which must not run under the lifecycle lock.
func (sm *SessionManager) tryDispatchSteer(
	ctx context.Context,
	execution *AgentExecution,
	prompt string,
	attachments []v1.MessageAttachment,
) (bool, error) {
	if sessionSpan := trace.SpanFromContext(execution.SessionTraceContext()); sessionSpan.SpanContext().IsValid() {
		ctx = trace.ContextWithSpan(ctx, sessionSpan)
	}
	execution.promptLifecycleMu.Lock()
	generation := sm.activePromptGeneration(execution)
	execution.promptLifecycleMu.Unlock()
	if generation == 0 {
		return false, nil
	}
	turn := execution.workflowInvocationIDValue()
	outbound := sm.withCompletionGuidance(ctx, execution, prompt)
	dispatched, err := sm.dispatchSteerLocked(ctx, execution, outbound, attachments, generation, turn)
	if err != nil {
		if isAgentStreamNotConnectedErr(err) {
			return false, nil
		}
		return false, err
	}
	if !dispatched {
		return false, nil
	}
	// History I/O is done outside promptLifecycleMu so a slow history store never
	// extends the lifecycle lock's hold.
	sm.recordSteerActivity(execution, prompt)
	return true, nil
}

// dispatchSteerLocked performs the lock-guarded critical section of a steer: read
// the live generation and issue the bounded RPC under promptLifecycleMu. Returns
// (false, nil) when there is no live generation to steer into.
func (sm *SessionManager) dispatchSteerLocked(
	ctx context.Context,
	execution *AgentExecution,
	prompt string,
	attachments []v1.MessageAttachment, expected uint64, turn string,
) (bool, error) {
	execution.promptLifecycleMu.Lock()
	defer execution.promptLifecycleMu.Unlock()

	generation := sm.activePromptGeneration(execution)
	if generation == 0 || generation != expected || execution.workflowInvocationIDValue() != turn {
		return false, nil
	}
	if sm.beforeSteerDispatchHook != nil {
		sm.beforeSteerDispatchHook()
	}
	effectivePrompt := sm.buildEffectivePrompt(execution, prompt)
	dispatchCtx, cancel := context.WithTimeout(ctx, steerDispatchTimeout)
	defer cancel()
	if err := sm.callAgentctlPrompt(dispatchCtx, execution, effectivePrompt, attachments, generation, true, ""); err != nil {
		return false, err
	}
	return true, nil
}

// recordSteerActivity mirrors the ordinary prompt path's history append and
// activity-timestamp bump for a steer that actually dispatched. A no-dispatch
// result never reaches this method, so ordinary fallback is not recorded twice.
//
// Deliberately does not touch agentEventSincePrompt: a steer is user input
// injected into an already-running turn, not agent output, so it must not
// mask a stalled agent as having produced something.
func (sm *SessionManager) recordSteerActivity(execution *AgentExecution, prompt string) {
	if sm.historyManager != nil && execution.historyEnabled && execution.SessionID != "" {
		if err := sm.historyManager.AppendUserMessage(execution.SessionID, prompt); err != nil {
			sm.logger.Warn("failed to store steer user message to history", zap.Error(err))
		}
	}
	execution.markLifecycleActivity()
}

func (sm *SessionManager) sendPrompt(
	ctx context.Context,
	execution *AgentExecution,
	prompt string,
	validateStatus bool,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	callbacks sendPromptCallbacks,
	steer bool,
) (_ *PromptResult, err error) {
	transportStarted := false
	defer func() {
		if err != nil && !transportStarted {
			err = MarkPromptNotDispatched(err)
		}
	}()
	var admissionErr error
	ctx, admissionErr = sm.admitExecutorPrompt(ctx, execution)
	if admissionErr != nil {
		return nil, admissionErr
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	releaseClient()
	if client == nil {
		err := fmt.Errorf("execution %q has no agentctl client", execution.ID)
		sm.reportPromptFailure(execution, 0, err, callbacks.onFailure, callbacks.initialPromptReservation)
		return nil, err
	}

	// Agentctl acknowledges prompt dispatch before the adapter's session/prompt
	// RPC completes. Serialize here as well as in the ACP adapter so two callers
	// cannot reset the same buffers and race on the shared completion channel.
	execution.promptMu.Lock()
	defer execution.promptMu.Unlock()

	// Dispatch-only callers return before the agent completes, but the next prompt
	// still must not reset shared buffers or consume that earlier completion as its
	// own. Keep the pending completion as an execution-level barrier.
	if err := waitForPendingDispatchedPrompt(ctx, execution); err != nil {
		return nil, err
	}
	handoverCtx, cancelHandover := context.WithCancel(context.Background())
	defer cancelHandover()
	finishHandover, err := execution.promptHandover.begin(cancelHandover)
	if err != nil {
		sm.reportPromptFailure(execution, 0, err, callbacks.onFailure, callbacks.initialPromptReservation)
		return nil, err
	}
	defer finishHandover()
	if err := sm.waitForTurnChangeCapture(ctx, execution); err != nil {
		return nil, err
	}

	releaseInitialDispatch, err := execution.acquireInitialPromptDispatch(callbacks.initialPromptReservation)
	if err != nil {
		return nil, err
	}
	defer releaseInitialDispatch()

	// Signal when this prompt completes so CancelAgent can wait for it.
	// In dispatch-only mode there is no in-flight wait to coordinate with, so the
	// barrier is unused — skip it to avoid closing the channel before the agent's
	// async processing actually finishes.
	if !dispatchOnly {
		defer beginPromptBarrier(execution)()
	}

	ctx, admissionErr = sm.admitExecutorPrompt(ctx, execution)
	if admissionErr != nil {
		return nil, admissionErr
	}
	preparedCtx, effectivePrompt, err := sm.preparePrompt(ctx, execution, prompt, validateStatus, attachments)
	if err != nil {
		sm.reportPromptFailure(execution, 0, err, callbacks.onFailure, callbacks.initialPromptReservation)
		return nil, err
	}
	materializedAttachments, err := sm.materializeAttachments(preparedCtx, execution, attachments)
	if err != nil {
		sm.reportPromptFailure(execution, 0, err, callbacks.onFailure, callbacks.initialPromptReservation)
		return nil, err
	}
	flushStreamingStateWithHistory(execution, sm.historyManager, sm.logger)
	if callbacks.beforeAdmission != nil {
		if err := callbacks.beforeAdmission(preparedCtx, effectivePrompt, materializedAttachments); err != nil {
			handler := callbacks.onAdmissionRejected
			var persistenceFailure *PromptAdmissionPersistenceError
			if errors.As(err, &persistenceFailure) {
				handler = callbacks.onFailure
			}
			sm.reportPromptFailure(execution, 0, err, handler, callbacks.initialPromptReservation)
			return nil, err
		}
	}
	initialDelivery, err := sm.persistInitialDeliveryBeforeDispatch(preparedCtx, execution, effectivePrompt, materializedAttachments, callbacks.deliverySubmissionID)
	if err != nil {
		sm.reportPromptFailure(execution, 0, err, callbacks.onFailure, callbacks.initialPromptReservation)
		return nil, err
	}
	if sm.preparePromptMCP != nil {
		if err := sm.preparePromptMCP(preparedCtx, execution); err != nil {
			err = sm.settleUnsentInitialDelivery(preparedCtx, initialDelivery, &agentctl.RequestNotSentError{Err: err})
			sm.reportPromptFailure(execution, 0, err, callbacks.onFailure, callbacks.initialPromptReservation)
			return nil, err
		}
	}
	if execution.promptHandover.stopped() {
		return nil, sm.abandonStoppedPrompt(preparedCtx, execution, initialDelivery, 0, callbacks, finishHandover)
	}
	promptGeneration, err := sm.admitPrompt(execution, validateStatus)
	if err != nil {
		err = sm.settleUnsentInitialDelivery(
			preparedCtx, initialDelivery, &agentctl.RequestNotSentError{Err: err},
		)
		sm.reportPromptFailure(execution, promptGeneration, err, callbacks.onFailure, callbacks.initialPromptReservation)
		return nil, err
	}
	execution.promptHandover.admit(promptGeneration)
	defer func() {
		if sm.promptHandoffEnded != nil {
			sm.promptHandoffEnded(execution, promptGeneration, err != nil && (!transportStarted || isUnsentPrompt(err)))
		}
	}()
	if callbacks.deliverySubmissionID != "" {
		execution.setDeliverySubmissionID(deliverySubmissionIdentityForPrompt(callbacks.deliverySubmissionID, ""))
	}
	// Clear signals from an earlier dispatch only after this prompt owns a
	// generation. An autonomous completion can arrive while admission waits and
	// occupy the one slot before this point. Once admitted, unnumbered completions
	// are fenced from this prompt, so the drain cannot steal its terminal signal.
	select {
	case <-execution.promptDoneCh:
	default:
	}
	if err := sm.persistDurablePromptTurnBinding(preparedCtx, execution, callbacks.deliverySubmissionID); err != nil {
		sm.reportPromptFailure(execution, promptGeneration, err, callbacks.onFailure, callbacks.initialPromptReservation)
		return nil, err
	}
	dispatchCtx, cancelDispatch := context.WithCancel(preparedCtx)
	defer cancelDispatch()
	stopDispatchCancellation := context.AfterFunc(handoverCtx, cancelDispatch)
	defer stopDispatchCancellation()
	if handoverCtx.Err() != nil {
		cancelDispatch()
	}
	if sm.turnChangeAdmitted != nil {
		if err := sm.turnChangeAdmitted(dispatchCtx, execution, promptGeneration); err != nil {
			sm.logger.Warn("failed to capture turn-change start checkpoint",
				zap.String("execution_id", execution.ID), zap.Uint64("prompt_generation", promptGeneration), zap.Error(err))
		}
	}
	if sm.beforePromptDispatchHook != nil {
		sm.beforePromptDispatchHook()
	}
	var initialWorkStartupGeneration uint64
	var initialWorkAttemptID string
	if callbacks.onInitialPromptWork != nil {
		initialWorkStartupGeneration, initialWorkAttemptID = execution.armInitialPromptWorkAcceptance(
			promptGeneration, callbacks.onInitialPromptWork,
		)
		defer execution.clearInitialPromptWorkAcceptance(
			promptGeneration, initialWorkStartupGeneration, initialWorkAttemptID,
		)
	}
	err = sm.dispatchAdmittedPrompt(
		dispatchCtx, execution, effectivePrompt, materializedAttachments,
		promptGeneration, steer, callbacks.deliverySubmissionID,
	)
	if errors.Is(err, ErrPromptCancelledBeforeDispatch) {
		return nil, sm.abandonStoppedPrompt(
			preparedCtx, execution, initialDelivery, promptGeneration, callbacks, finishHandover,
		)
	}
	transportStarted = true
	if err != nil {
		if errors.Is(err, streams.ErrPromptAdmissionDeferred) {
			err = MarkPromptNotDispatched(err)
		}
		err = sm.settleUnsentInitialDelivery(preparedCtx, initialDelivery, err)
		if sm.turnChangeFailed != nil {
			sm.turnChangeFailed(preparedCtx, execution, promptGeneration, err)
		}
		sm.reportPromptFailure(execution, promptGeneration, err, callbacks.onFailure, callbacks.initialPromptReservation)
		return nil, err
	}
	if sm.historyManager != nil && execution.historyEnabled && execution.SessionID != "" {
		if err := sm.historyManager.AppendUserMessage(execution.SessionID, prompt); err != nil {
			sm.logger.Warn("failed to store user message to history", zap.Error(err))
		}
	}
	// The generation is now accepted by agentctl and in flight, so a concurrent
	// steer may reuse it. (The steer path never marks — it reuses, not owns.)
	sm.markPromptDispatched(execution, promptGeneration)
	finishHandover()
	releaseInitialDispatch()
	result, err := sm.finishAcceptedPrompt(
		preparedCtx,
		execution,
		dispatchOnly,
		callbacks.onDispatched,
		promptGeneration,
	)
	if err != nil {
		sm.reportPromptFailure(execution, promptGeneration, err, callbacks.onFailure, callbacks.initialPromptReservation)
	} else if callbacks.onInitialPromptWork != nil && result != nil && successfulInitialPromptStopReason(result.StopReason) {
		execution.withStartupAttempt(initialWorkStartupGeneration, func(activeAttemptID string) {
			if activeAttemptID == initialWorkAttemptID {
				execution.acceptInitialPromptWork(
					promptGeneration, initialWorkStartupGeneration, initialWorkAttemptID,
				)
			}
		})
	}
	return result, err
}

func isUnsentPrompt(err error) bool {
	var notSent *agentctl.RequestNotSentError
	return errors.As(err, &notSent) || errors.Is(err, ErrPromptNotDispatched)
}

func successfulInitialPromptStopReason(stopReason string) bool {
	switch strings.ToLower(strings.TrimSpace(stopReason)) {
	case "cancelled", "canceled", "interrupted", "abort", "aborted", pluginExecutorReasonStopped, PromptStopReasonDispatched:
		return false
	default:
		return true
	}
}

func (e *AgentExecution) acquireInitialPromptDispatch(reservation uint64) (func(), error) {
	if reservation == 0 {
		return func() {}, nil
	}
	e.initialDispatchMu.Lock()
	e.promptLifecycleMu.Lock()
	current := e.initialPromptPending && e.initialPromptReservation == reservation
	e.promptLifecycleMu.Unlock()
	if !current {
		e.initialDispatchMu.Unlock()
		return nil, errors.New("initial prompt was superseded")
	}
	return sync.OnceFunc(e.initialDispatchMu.Unlock), nil
}

func (sm *SessionManager) reportPromptFailure(
	execution *AgentExecution,
	promptGeneration uint64,
	err error,
	handler func(InitialPromptFailure),
	initialPromptReservation uint64,
) {
	if handler == nil {
		return
	}
	handler(InitialPromptFailure{
		ExecutionID:              execution.ID,
		SessionID:                execution.SessionID,
		PromptGeneration:         promptGeneration,
		InitialPromptReservation: initialPromptReservation,
		TurnID:                   execution.promptTurnIDSnapshot(),
		Err:                      err,
	})
}

// materializeAttachments resolves claimed backend descriptors into the active
// agentctl session. The prompt and queue protocols carry only bounded
// descriptors; bytes are streamed directly from backend storage to agentctl.
// Materialized descriptors preserve the requested delivery mode. Path-mode
// files stay on disk; prompt-mode images are converted to native ACP content
// by agentctl from the materialized file. Legacy inline attachments are left
// intact.
func (sm *SessionManager) materializeAttachments(
	ctx context.Context,
	execution *AgentExecution,
	attachments []v1.MessageAttachment,
) ([]v1.MessageAttachment, error) {
	return sm.materializeAttachmentsForSession(ctx, execution, execution.ACPSessionID(), attachments)
}

func (sm *SessionManager) materializeAttachmentsForSession(
	ctx context.Context,
	execution *AgentExecution,
	materializationSessionID string,
	attachments []v1.MessageAttachment,
) ([]v1.MessageAttachment, error) {
	if len(attachments) == 0 {
		return attachments, nil
	}
	result := append([]v1.MessageAttachment(nil), attachments...)
	for i, attachment := range result {
		if attachment.AttachmentID == "" {
			continue
		}
		if sm.attachmentReader == nil {
			return nil, fmt.Errorf("attachment %q cannot be delivered: attachment storage is unavailable", attachment.AttachmentID)
		}
		if materializationSessionID == "" {
			return nil, fmt.Errorf("attachment %q cannot be delivered: ACP session is not ready", attachment.AttachmentID)
		}
		reader, name, mimeType, sizeBytes, err := sm.attachmentReader.OpenClaimed(
			ctx, attachment.AttachmentID, execution.TaskID, execution.SessionID,
		)
		if err != nil {
			return nil, fmt.Errorf("open attachment %q: %w", attachment.AttachmentID, err)
		}
		client, releaseClient := execution.AcquireAgentCtlClient()
		if client == nil {
			_ = reader.Close()
			return nil, fmt.Errorf("execution %q has no agentctl client", execution.ID)
		}
		materialized, materializeErr := client.MaterializeAttachment(
			ctx,
			materializationSessionID,
			attachment.AttachmentID,
			name,
			mimeType,
			sizeBytes,
			reader,
		)
		releaseClient()
		closeErr := reader.Close()
		if materializeErr != nil {
			return nil, fmt.Errorf("materialize attachment %q: %w", attachment.AttachmentID, materializeErr)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("close attachment %q: %w", attachment.AttachmentID, closeErr)
		}
		if materialized == nil || strings.TrimSpace(materialized.Name) == "" {
			return nil, fmt.Errorf("materialize attachment %q: agentctl returned no filename", attachment.AttachmentID)
		}
		result[i].Name = materialized.Name
		if attachment.CommentID != "" {
			result[i].Name = name
		}
		result[i].MimeType = mimeType
		result[i].SizeBytes = sizeBytes
		result[i].Path = materialized.Path
		result[i].Data = ""
		if result[i].DeliveryMode == "" {
			result[i].DeliveryMode = attachmentDeliveryPrompt
		}
		if result[i].DeliveryMode != attachmentDeliveryPath {
			sm.logger.Debug("preserving native delivery for staged attachment",
				zap.String("attachment_id", attachment.AttachmentID),
				zap.String("requested_delivery_mode", attachment.DeliveryMode),
				zap.Int64("size_bytes", sizeBytes))
		}
	}
	return result, nil
}

func (sm *SessionManager) preparePrompt(
	ctx context.Context,
	execution *AgentExecution,
	prompt string,
	validateStatus bool,
	attachments []v1.MessageAttachment,
) (context.Context, string, error) {
	if sessionSpan := trace.SpanFromContext(execution.SessionTraceContext()); sessionSpan.SpanContext().IsValid() {
		ctx = trace.ContextWithSpan(ctx, sessionSpan)
	}
	// For follow-up prompts, validate status before claiming a new generation.
	if validateStatus {
		if execution.Status != v1.AgentStatusRunning && execution.Status != v1.AgentStatusReady {
			return ctx, "", fmt.Errorf("execution %q is not ready for prompts (status: %s)", execution.ID, execution.Status)
		}
	}
	effectivePrompt := sm.buildEffectivePrompt(execution, prompt)
	sm.logger.Info("sending prompt to agent",
		zap.String("execution_id", execution.ID),
		zap.Int("prompt_length", len(effectivePrompt)),
		zap.Int("attachments_count", len(attachments)))
	return ctx, effectivePrompt, nil
}

func (sm *SessionManager) admitPrompt(execution *AgentExecution, validateStatus bool) (uint64, error) {
	if validateStatus && execution.Status != v1.AgentStatusRunning && execution.Status != v1.AgentStatusReady {
		return 0, fmt.Errorf("execution %q is not ready for prompts (status: %s)", execution.ID, execution.Status)
	}
	var promptGeneration uint64
	switch {
	case sm.promptStarter != nil:
		var err error
		promptGeneration, err = sm.promptStarter(execution.ID)
		if err != nil {
			return 0, err
		}
	case sm.executionStore != nil:
		var err error
		promptGeneration, err = sm.executionStore.BeginPrompt(execution.ID)
		if err != nil {
			return 0, err
		}
	default:
		execution.promptLifecycleMu.Lock()
		if execution.promptSettlementGeneration != 0 {
			execution.promptLifecycleMu.Unlock()
			return 0, ErrPromptSettlementPending
		}
		if execution.turnChangeCaptureGeneration != 0 {
			execution.promptLifecycleMu.Unlock()
			return 0, ErrPromptSettlementPending
		}
		promptGeneration = beginExecutionPromptLocked(execution)
		execution.promptLifecycleMu.Unlock()
	}
	execution.messageMu.Lock()
	execution.resetStreamingStateLocked()
	execution.messageMu.Unlock()
	return promptGeneration, nil
}

func (sm *SessionManager) triggerPrompt(
	ctx context.Context,
	execution *AgentExecution,
	prompt string,
	attachments []v1.MessageAttachment,
	promptGeneration uint64,
	steer bool,
	submissionID string,
) error {
	err := sm.dispatchPrompt(ctx, execution, prompt, attachments, promptGeneration, steer, submissionID)
	if err == nil {
		return nil
	}
	if isCancelReleaseError(err.Error()) {
		sm.logger.Info("prompt trigger abandoned after cancel; requeueing",
			zap.String("execution_id", execution.ID), zap.Error(err))
		return fmt.Errorf("failed to trigger prompt: %w: %w", err, ErrCancelEscalated)
	}
	if errors.Is(err, agentctl.ErrScheduledTurnActive) {
		return fmt.Errorf("failed to trigger prompt: %w", err)
	}
	sm.logger.Error("failed to trigger prompt",
		zap.String("execution_id", execution.ID), zap.Error(err))
	return fmt.Errorf("failed to trigger prompt: %w", err)
}

func waitForPendingDispatchedPrompt(ctx context.Context, execution *AgentExecution) error {
	if !execution.dispatchedPromptPending.Load() {
		return nil
	}
	generation := execution.promptGenerationSnapshot()
	timer := time.NewTimer(pendingDispatchedPromptWaitTimeout)
	defer timer.Stop()
	for {
		select {
		case signal := <-execution.promptDoneCh:
			if err, accepted := acceptPendingPromptSignal(execution, generation, signal); accepted || err != nil {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			// Prefer a matching completion that arrived at the timeout boundary.
			// Stale signals cannot release a later generation's dispatch gate.
			for {
				select {
				case signal := <-execution.promptDoneCh:
					if err, accepted := acceptPendingPromptSignal(execution, generation, signal); accepted || err != nil {
						return err
					}
				default:
					return &PendingDispatchedPromptTimeoutError{
						ExecutionID: execution.ID,
						Timeout:     pendingDispatchedPromptWaitTimeout,
					}
				}
			}
		}
	}
}

func acceptPendingPromptSignal(
	execution *AgentExecution,
	generation uint64,
	signal PromptCompletionSignal,
) (error, bool) {
	if signal.PromptGeneration != generation {
		if current := execution.promptGenerationSnapshot(); current != generation {
			return ErrPromptActivityNotOwned, false
		}
		return nil, false
	}
	if execution.promptGenerationSnapshot() != generation {
		return ErrPromptActivityNotOwned, false
	}
	execution.dispatchedPromptPending.Store(false)
	return nil, true
}

func (sm *SessionManager) markDispatchedPromptPending(execution *AgentExecution, generation uint64) {
	execution.promptLifecycleMu.Lock()
	defer execution.promptLifecycleMu.Unlock()

	if sm.executionStore != nil {
		snapshot, exists := sm.executionStore.promptLifecycleSnapshot(execution.ID)
		if !exists || snapshot.execution != execution || snapshot.generation != generation ||
			snapshot.dispatchedGeneration != generation || snapshot.completedGeneration == generation {
			return
		}
	} else if generation == 0 || execution.promptGeneration != generation ||
		execution.dispatchedPromptGeneration != generation ||
		execution.promptCompletionGeneration == generation {
		return
	}

	execution.dispatchedPromptPending.Store(true)
}

func (sm *SessionManager) finishAcceptedPrompt(
	ctx context.Context,
	execution *AgentExecution,
	dispatchOnly bool,
	onDispatched func(),
	promptGeneration uint64,
) (*PromptResult, error) {
	if dispatchOnly {
		sm.markDispatchedPromptPending(execution, promptGeneration)
	}
	if onDispatched != nil {
		onDispatched()
	}
	if dispatchOnly {
		return &PromptResult{StopReason: PromptStopReasonDispatched}, nil
	}
	// Wait for completion signal from handleAgentEvent(complete) or stream disconnect.
	return sm.waitForPromptDone(ctx, execution, promptGeneration)
}

// callAgentctlPrompt selects the steer or ordinary prompt RPC. Kept in one place
// so the initial dispatch and the post-reconnect retry cannot diverge on which
// one they send.
func (sm *SessionManager) callAgentctlPrompt(
	ctx context.Context,
	execution *AgentExecution,
	prompt string,
	attachments []v1.MessageAttachment,
	promptGeneration uint64,
	steer bool,
	submissionID string,
) error {
	prompt, attachments, err := v1.RenderCommentFiles(prompt, attachments)
	if err != nil {
		return &agentctl.RequestNotSentError{Err: err}
	}
	if !steer {
		outbound := sm.withCompletionGuidance(ctx, execution, prompt)
		if outbound != prompt {
			ctx = agentctl.WithWorkflowPrefix(ctx, strings.TrimSuffix(outbound, prompt))
			prompt = outbound
		}
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return &agentctl.RequestNotSentError{Err: fmt.Errorf("execution %q has no agentctl client", execution.ID)}
	}
	if steer {
		if submissionID != "" {
			err = client.PromptSteerWithSubmissionID(ctx, prompt, attachments, promptGeneration, submissionID)
		} else {
			err = client.PromptSteer(ctx, prompt, attachments, promptGeneration)
		}
	} else {
		if submissionID != "" {
			err = client.PromptWithSubmissionID(ctx, prompt, attachments, promptGeneration, submissionID)
		} else {
			err = client.Prompt(ctx, prompt, attachments, promptGeneration)
		}
	}
	if err == nil {
		acknowledgedID := client.LastDeliverySubmissionID()
		activeID := deliverySubmissionIdentityForPrompt(submissionID, acknowledgedID)
		execution.setDeliverySubmissionID(activeID)
	}
	return err
}

func (sm *SessionManager) dispatchPrompt(
	ctx context.Context,
	execution *AgentExecution,
	prompt string,
	attachments []v1.MessageAttachment,
	promptGeneration uint64,
	steer bool,
	submissionID string,
) error {
	err := sm.callAgentctlPrompt(ctx, execution, prompt, attachments, promptGeneration, steer, submissionID)
	var notSent *agentctl.RequestNotSentError
	if err == nil || !errors.As(err, &notSent) || !isAgentStreamNotConnectedErr(err) || sm.streamManager == nil {
		return err
	}

	// The refusal proves the prompt was not sent, so the decision reopens and Stop
	// can win while the stream reconnects.
	execution.promptHandover.reopenDispatch(false)
	sm.logger.Warn("agent stream not connected, reconnecting and retrying prompt once",
		zap.String("execution_id", execution.ID))
	retryErr := sm.retryPromptAfterReconnect(ctx, execution, prompt, attachments, promptGeneration, steer, submissionID)
	if retryErr == nil {
		return nil
	}
	sm.logger.Warn("prompt retry after stream reconnect failed",
		zap.String("execution_id", execution.ID),
		zap.Error(retryErr))
	return retryErr
}

// beginPromptBarrier sets up a completion signal on the execution so CancelAgent
// can wait for the in-flight SendPrompt to finish before the caller retries.
// Returns a cleanup function that must be deferred: defer beginPromptBarrier(exec)()
func beginPromptBarrier(execution *AgentExecution) func() {
	ch := make(chan struct{})
	execution.promptFinishedMu.Lock()
	execution.promptFinished = ch
	execution.promptFinishedMu.Unlock()
	return func() { close(ch) }
}

func (sm *SessionManager) retryPromptAfterReconnect(
	ctx context.Context,
	execution *AgentExecution,
	prompt string,
	attachments []v1.MessageAttachment,
	promptGeneration uint64,
	steer bool,
	submissionID string,
) error {
	reconnectCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var lastErr error
	for {
		client, releaseClient := execution.AcquireAgentCtlClient()
		if client == nil {
			return &agentctl.RequestNotSentError{Err: fmt.Errorf("execution %q has no agentctl client", execution.ID)}
		}
		hasAgentStream := client.HasAgentStream()
		releaseClient()
		if !hasAgentStream {
			ready := make(chan struct{})
			sm.streamManager.connectUpdatesStreamAsync(execution, ready)

			select {
			case <-ready:
			case <-reconnectCtx.Done():
				if lastErr != nil {
					return fmt.Errorf("timed out waiting for updates stream reconnect: %w", lastErr)
				}
				return &agentctl.RequestNotSentError{Err: reconnectCtx.Err()}
			}
		}

		client, releaseClient = execution.AcquireAgentCtlClient()
		if client == nil {
			return &agentctl.RequestNotSentError{Err: fmt.Errorf("execution %q has no agentctl client", execution.ID)}
		}
		hasAgentStream = client.HasAgentStream()
		releaseClient()
		if hasAgentStream {
			if !execution.promptHandover.claimDispatch() {
				return &agentctl.RequestNotSentError{Err: ErrPromptCancelledBeforeDispatch}
			}
			if err := sm.callAgentctlPrompt(
				reconnectCtx, execution, prompt, attachments, promptGeneration, steer, submissionID,
			); err == nil {
				return nil
			} else if !errors.As(err, new(*agentctl.RequestNotSentError)) || !isAgentStreamNotConnectedErr(err) {
				return err
			} else {
				lastErr = err
				execution.promptHandover.reopenDispatch(false)
			}
		} else {
			lastErr = &agentctl.RequestNotSentError{Err: agentctl.ErrAgentStreamNotConnected}
		}

		select {
		case <-reconnectCtx.Done():
			if lastErr != nil {
				return fmt.Errorf("timed out waiting for updates stream reconnect: %w", lastErr)
			}
			return &agentctl.RequestNotSentError{Err: reconnectCtx.Err()}
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// jsonRPCMethodNotFound is the JSON-RPC 2.0 error code for "Method not found".
const jsonRPCMethodNotFound = -32601

// jsonRPCResourceNotFound is the ACP-specific error code that agents return when
// asked to load a session ID they don't know about (e.g. claude-agent-acp after
// its in-memory session map was cleared by a restart).
const jsonRPCResourceNotFound = -32002

// isMethodNotFoundErr checks if an error wraps a JSON-RPC "Method not found" error.
func isMethodNotFoundErr(err error) bool {
	var reqErr *acp.RequestError
	if errors.As(err, &reqErr) {
		return reqErr.Code == jsonRPCMethodNotFound
	}
	return false
}

// isSessionUnknownErr reports whether a session/load error proves that the
// agent no longer has the requested native session state.
func isSessionUnknownErr(err error) bool {
	if err == nil {
		return false
	}
	var reqErr *acp.RequestError
	if errors.As(err, &reqErr) && reqErr.Code == jsonRPCResourceNotFound {
		return true
	}
	// Some agents return the error in the wrapped message string instead of a
	// structured RequestError. Match only the canonical projected phrase; a
	// broader substring would discard an unrelated internal error that happens
	// to mention a missing resource.
	return hasCanonicalSessionLoadMessage(err, "Resource not found")
}

const (
	jsonRPCInternalError         = -32603
	jsonRPCInvalidParams         = -32602
	missingProviderRolloutPrefix = "no rollout found for thread id "
	missingProviderSessionPrefix = "Session not found: "
	// Codex reports a session it has archived with an internal error whose
	// details name the requested session ("session <id> is archived. ...").
	// The stored native session can no longer be loaded, like the other
	// missing-provider-session shapes.
	missingProviderArchivedSessionSuffix = " is archived"
)

type sessionLoadRequestError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Details string `json:"details"`
	} `json:"data"`
}

// isMissingProviderSessionErr recognizes Codex's explicit not-found response
// after its process-local rollout state disappeared, Codex's archived-session
// response, and Auggie's session not found error. The session ID must match the
// one Kandev attempted to load so an unrelated provider error cannot be
// classified as missing native state.
func isMissingProviderSessionErr(err error, expectedSessionID, agentType string) bool {
	if err == nil || strings.TrimSpace(expectedSessionID) == "" {
		return false
	}
	var reqErr *acp.RequestError
	if errors.As(err, &reqErr) {
		encoded, marshalErr := json.Marshal(reqErr)
		if marshalErr == nil && matchesMissingProviderSession(encoded, expectedSessionID, agentType) {
			return true
		}
	}
	message := err.Error()
	for offset := strings.IndexByte(message, '{'); offset >= 0; {
		candidate := message[offset:]
		if matchesMissingProviderSession([]byte(candidate), expectedSessionID, agentType) {
			return true
		}
		next := strings.IndexByte(candidate[1:], '{')
		if next < 0 {
			break
		}
		offset += next + 1
	}
	return false
}

func matchesMissingProviderSession(encoded []byte, expectedSessionID, agentType string) bool {
	var projected sessionLoadRequestError
	if err := json.Unmarshal(encoded, &projected); err != nil {
		return false
	}
	if projected.Code == jsonRPCInternalError &&
		projected.Message == "Internal error" &&
		projected.Data.Details == missingProviderRolloutPrefix+expectedSessionID {
		return true
	}
	archivedDetail := "session " + expectedSessionID + missingProviderArchivedSessionSuffix
	if agentType == codexACPAgentID && projected.Code == jsonRPCInternalError &&
		projected.Message == "Internal error" &&
		(projected.Data.Details == archivedDetail || projected.Data.Details == archivedDetail+"." ||
			strings.HasPrefix(projected.Data.Details, archivedDetail+". ")) {
		return true
	}
	if projected.Code == jsonRPCInvalidParams &&
		projected.Message == "Invalid params" &&
		projected.Data.Details == missingProviderSessionPrefix+expectedSessionID {
		return true
	}
	return false
}

func hasCanonicalSessionLoadMessage(err error, canonical string) bool {
	if err == nil {
		return false
	}
	message := strings.TrimSpace(strings.ToLower(err.Error()))
	want := strings.TrimSpace(strings.ToLower(canonical))
	return message == want || strings.HasSuffix(message, ": "+want)
}

func isAgentStreamNotConnectedErr(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "agent stream not connected")
}

// isTransportDeadErr reports whether a session/load failure is caused by the
// underlying ACP connection being gone rather than an agent-side error. The
// coder/acp-go-sdk surfaces this as a JSON-RPC internal-error whose data map
// carries the canonical phrase "peer disconnected before response" (also
// emitted while waiting for pre-response notifications). The error reaches us
// as a string through the agentctl WS layer, so we match the phrase.
// "connection closed" is the SDK's own cause string emitted from
// shutdownReceive — pulling double duty as a fallback for paths where the
// peer-disconnected wrapping isn't applied. Canonical context cancellation
// errors short-circuit too: the caller's ctx going down means session/new
// retry will fail for the same reason, so treat it as transport-dead.
func isTransportDeadErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "peer disconnected") ||
		strings.Contains(msg, "connection closed") ||
		strings.Contains(msg, "notification queue overflow") ||
		strings.Contains(msg, context.DeadlineExceeded.Error())
}
