// Package adapter provides protocol adapters for agent communication.
//
// Architecture:
//   - Transport layer (transport/*): Handles protocol-level communication
//   - Factory: Creates the configured ACP or native Codex adapter
//
// Agent configuration (commands, discovery, models) is handled by the agent/registry package
// using agents.json as the source of truth. This package only handles protocol communication.
package adapter

import (
	"context"
	"io"
	"time"

	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/acpprovider"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// Re-export permission types from the shared types package for convenience.
// This allows users of the adapter package to access these types without
// importing the types package directly.
type (
	PermissionRequest   = types.PermissionRequest
	PermissionResponse  = types.PermissionResponse
	PermissionOption    = streams.PermissionOption
	PermissionHandler   = types.PermissionHandler
	UserInputOption     = types.UserInputOption
	UserInputQuestion   = types.UserInputQuestion
	UserInputRequest    = types.UserInputRequest
	UserInputAnswer     = types.UserInputAnswer
	UserInputAttachment = types.UserInputAttachment
	UserInputResponse   = types.UserInputResponse
)

// UserInputRequestHandler creates a clarification request and waits for its
// response. Its context is cancelled when the provider resolves the request.
type UserInputRequestHandler = types.UserInputRequestHandler

// UserInputRequestHandlerSetter is an optional capability implemented by
// adapters that support protocol-native questions.
type UserInputRequestHandlerSetter interface {
	SetUserInputRequestHandler(handler UserInputRequestHandler)
}

// Re-export stream types for convenience.
type (
	AgentEvent                 = streams.AgentEvent
	PlanEntry                  = streams.PlanEntry
	SessionRestoreCapabilities = shared.SessionRestoreCapabilities
)

// SessionRestoreCapabilitiesProvider is optional so older adapters and test
// doubles remain source-compatible while lifecycle can use negotiated native
// restore evidence when it is available.
type SessionRestoreCapabilitiesProvider interface {
	GetSessionRestoreCapabilities() SessionRestoreCapabilities
}

// Re-export agent event type constants from streams package.
const (
	EventTypeMessageChunk        = streams.EventTypeMessageChunk
	EventTypeReasoning           = streams.EventTypeReasoning
	EventTypeToolCall            = streams.EventTypeToolCall
	EventTypeToolUpdate          = streams.EventTypeToolUpdate
	EventTypePlan                = streams.EventTypePlan
	EventTypeComplete            = streams.EventTypeComplete
	EventTypeError               = streams.EventTypeError
	EventTypePermissionRequest   = streams.EventTypePermissionRequest
	EventTypePermissionCancelled = streams.EventTypePermissionCancelled
	EventTypeContextWindow       = streams.EventTypeContextWindow
	EventTypeSessionStatus       = streams.EventTypeSessionStatus
	EventTypeRateLimit           = streams.EventTypeRateLimit
)

// OneShotAdapter is an optional interface implemented by adapters that spawn
// a new process per prompt. When an adapter is one-shot, the process manager
// skips subprocess creation and the adapter manages its own subprocess
// lifecycle internally. No production adapter implements this today; Amp is
// now an ACP agent and goes through the standard subprocess path.
type OneShotAdapter interface {
	IsOneShot() bool
}

// OneShotConfig holds command configuration for one-shot adapters that manage
// their own subprocess lifecycle. The adapter spawns a new process per prompt.
type OneShotConfig struct {
	// InitialArgs is the command for the first prompt in a new session.
	InitialArgs []string
	// ContinueArgs is the command for follow-up prompts.
	// The thread/session ID is appended at runtime.
	ContinueArgs []string
	// Env is the environment variables for the subprocess.
	Env []string
	// WorkDir is the working directory for the subprocess.
	WorkDir string
}

// StderrProvider provides access to recent stderr output for error context.
// This is used by adapters to include stderr in error events when the agent
// reports an error without a detailed message (e.g., rate limit errors).
type StderrProvider interface {
	// GetRecentStderr returns the most recent stderr lines from the agent process.
	GetRecentStderr() []string
}

// StderrLineConsumer receives cleaned stderr lines as they are emitted by the
// managed agent process. Implementations must return promptly; a consumer is
// an optional diagnostic signal and must never apply backpressure to the child
// process's stderr pipe.
type StderrLineConsumer interface {
	ConsumeStderrLine(line string)
}

// StderrLineSanitizer projects stderr lines before they are logged, buffered,
// or included in process-exit events. Returning keep=false excludes a line
// from those generic diagnostics while allowing a protocol-specific consumer
// to inspect the original line in memory.
type StderrLineSanitizer interface {
	SanitizeStderrLine(line string) (safeLine string, keep bool)
}

// SessionCapabilityProvider exposes capabilities negotiated by ACP initialize.
// It is optional so adapters and focused tests that do not expose capability
// details retain the existing AgentAdapter contract.
type SessionCapabilityProvider interface {
	SupportsSessionResume() bool
	SupportsSessionLoad() bool
}

// ACPProtocolVersion returns the adapter's reported ACP version, or zero if unavailable.
func ACPProtocolVersion(adpt AgentAdapter) uint16 {
	if reporter, ok := adpt.(interface{ ACPProtocolVersion() uint16 }); ok {
		return reporter.ACPProtocolVersion()
	}
	return 0
}

// SessionOperationAuthMethodsProvider exposes the initialize method snapshot
// for a typed session-operation failure response.
type SessionOperationAuthMethodsProvider interface {
	GetSessionOperationAuthMethods() []streams.AuthMethodInfo
}

// StderrProviderSetter is an optional interface implemented by adapters that can use
// stderr output for error context. The process manager checks for this interface
// and calls SetStderrProvider if available.
type StderrProviderSetter interface {
	SetStderrProvider(provider StderrProvider)
}

// ModeSettableAdapter is an optional interface implemented by adapters that
// support changing the session mode (e.g., ACP adapters with session/set_mode).
type ModeSettableAdapter interface {
	SetMode(ctx context.Context, modeID string) (streams.ModeResult, error)
}

// ModelSettableAdapter is an optional interface implemented by adapters that
// support changing the session model (e.g., ACP adapters with session/set_model).
type ModelSettableAdapter interface {
	SetModel(ctx context.Context, modelID string) error
}

// ModelConfigurationResultAdapter reports only values read from the response
// to the model change request. Session update notifications remain useful for
// selector state, but are not evidence for the request that caused them.
type ModelConfigurationResultAdapter interface {
	SetModelWithResult(ctx context.Context, modelID string) (streams.ConfigurationResult, error)
}

// SessionModelStateProvider exposes the model catalog returned by the most
// recent session creation or load. The agent stream still emits the same
// session_models event, but this synchronous snapshot prevents lifecycle
// decisions from racing that event's downstream dispatch.
type SessionModelStateProvider interface {
	GetSessionModelState() *streams.SessionModelState
}

// SessionTitleSetter is an optional interface implemented by adapters whose
// agent advertises session/set_title support.
type SessionTitleSetter interface {
	SetSessionTitle(ctx context.Context, sessionID, title string) (string, error)
}

// AuthenticatableAdapter is an optional interface implemented by adapters that
// support ACP authentication (session/authenticate).
type AuthenticatableAdapter interface {
	Authenticate(ctx context.Context, methodID string) error
}

// AuthStatusProvider exposes a transient provider authentication snapshot for
// the dedicated operator sign-in instance.
type AuthStatusProvider interface {
	AuthStatus() streams.AuthStatus
}

// ProviderErrorContextProvider exposes the adapter state a generic ACP
// prompt-error projection needs but cannot read from the error itself: the
// negotiated provider identity and the session's settled model identity, read
// under the adapter's own lock at projection time. modelID is empty when no
// model has been settled for the session yet.
type ProviderErrorContextProvider interface {
	ProviderErrorContext() (providerID, modelID string)
}

// ConfigOptionSettableAdapter is an optional interface implemented by adapters
// that support setting an arbitrary session config option (ACP
// session/set_config_option). Useful for agent-specific runtime knobs that
// aren't covered by mode/model.
type ConfigOptionSettableAdapter interface {
	SetConfigOption(ctx context.Context, key, value string) error
}

// ConfigOptionResultAdapter exposes the value returned by the correlated ACP
// set_config_option response when the provider includes it.
type ConfigOptionResultAdapter interface {
	SetConfigOptionWithResult(ctx context.Context, key, value string) (streams.ConfigurationResult, error)
}

// SessionResettableAdapter is an optional interface implemented by adapters that
// can reset context by creating a new session on the same connection, without
// restarting the agent subprocess. Only ACP adapters support this.
type SessionResettableAdapter interface {
	ResetSession(ctx context.Context, mcpServers []types.McpServer) (string, error)
}

// ProjectWorkspaceAdapter is implemented by ACP adapters that accept the
// server-granted project context and repository roots on session transitions.
type ProjectWorkspaceAdapter interface {
	NewSessionWithAdditionalDirectories(ctx context.Context, mcpServers []types.McpServer, directories []string) (string, error)
	LoadSessionWithAdditionalDirectories(ctx context.Context, sessionID string, mcpServers []types.McpServer, directories []string) error
	ResetSessionWithAdditionalDirectories(ctx context.Context, mcpServers []types.McpServer, directories []string) (string, error)
}

// ForkableSession is an optional capability for providers that can fork a
// completed conversation without changing the active session.
type ForkableSession interface {
	ForkSession(ctx context.Context, sourceSessionID, completedTurnID string) (string, error)
}

// TurnStartRecorder is an optional interface implemented by adapters that
// record a wall-clock turn-start timestamp per session, covering both a
// human prompt dispatch and a synthetic ScheduleWakeup self-resume (spec
// docs/specs/disambiguate-waiting/spec.md, D3). Only ACP adapters implement
// this today. The background-workload liveness probe (agent.background.probe)
// uses it to anchor the probe's start-time comparison.
type TurnStartRecorder interface {
	RecordedTurnStart(sessionID string) (time.Time, bool)
}

// BackgroundWorkProvider is an optional capability implemented by adapters that
// support querying background workload snapshots or performing actions on workloads.
type BackgroundWorkProvider interface {
	BackgroundWorkSnapshot(ctx context.Context) (*streams.BackgroundWorkSnapshot, error)
	PerformBackgroundWorkAction(ctx context.Context, req streams.BackgroundWorkActionRequest) (*streams.BackgroundWorkActionResponse, error)
}

// AgentInfo contains information about the connected agent.
type AgentInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// AgentAdapter defines the interface for protocol adapters.
// Each adapter translates ACP, the only supported protocol, into the
// normalized AgentEvent format that agentctl exposes via its HTTP API.
//
// Lifecycle:
//  1. Create adapter with New*Adapter(cfg, logger)
//  2. Call PrepareEnvironment() before starting the agent process
//  3. Call PrepareCommandArgs() to get extra command-line args
//  4. Start the agent process and obtain stdin/stdout pipes
//  5. Call Connect(stdin, stdout) to wire up communication
//  6. Call Initialize() to establish protocol handshake
//  7. Use NewSession/LoadSession/Prompt/Cancel for agent interactions
//  8. Call Close() when done
type AgentAdapter interface {
	// PrepareEnvironment performs protocol-specific setup before the agent process starts.
	// Must be called before the agent subprocess is started.
	// Returns a map of environment variables to add to the subprocess environment.
	PrepareEnvironment() (map[string]string, error)

	// PrepareCommandArgs returns extra command-line arguments for the agent process.
	// The ACP adapter returns nil (no extra args needed).
	// Must be called after PrepareEnvironment and before starting the subprocess.
	PrepareCommandArgs() []string

	// Connect wires up the stdin/stdout pipes from the running agent subprocess.
	// Must be called after the subprocess is started and before Initialize.
	Connect(stdin io.Writer, stdout io.Reader) error

	// Initialize establishes the protocol connection with the agent.
	Initialize(ctx context.Context) error

	// GetAgentInfo returns information about the connected agent.
	// Returns nil if Initialize has not been called yet.
	GetAgentInfo() *AgentInfo

	// NewSession creates a new provider session and returns its provider ID.
	NewSession(ctx context.Context, mcpServers []types.McpServer) (string, error)

	// LoadSession resumes an existing provider session by ID.
	// mcpServers contains the MCP servers to configure for the resumed session.
	// Agents that receive MCP configs via the protocol (e.g. ACP with AssumeMcpSse)
	// need these to reconnect to MCP servers on a new agentctl instance.
	LoadSession(ctx context.Context, sessionID string, mcpServers []types.McpServer) error

	// Prompt sends a prompt to the agent.
	// The agent's responses are streamed via the Updates channel.
	// Attachments (images) are passed to the agent if provided.
	Prompt(ctx context.Context, message string, attachments []v1.MessageAttachment, promptGeneration uint64) error

	// Cancel cancels the current operation.
	Cancel(ctx context.Context) error

	// Updates returns a channel that receives agent events.
	// The channel is closed when the adapter is closed.
	Updates() <-chan AgentEvent

	// GetSessionID returns the current session ID.
	GetSessionID() string

	// GetOperationID returns the current operation/turn ID.
	// Returns empty string if no operation is in progress, or if the connected
	// ACP agent does not report a turn ID.
	GetOperationID() string

	// SetPermissionHandler sets the handler for permission requests.
	SetPermissionHandler(handler PermissionHandler)

	// Close releases resources held by the adapter.
	Close() error

	// RequiresProcessKill returns true if the adapter's subprocess needs to be
	// explicitly killed during shutdown. Most ACP agents return false because
	// closing stdin causes the subprocess to exit. Some agents (e.g. opencode
	// acp) keep an internal HTTP server and MCP child processes alive after
	// stdin closes, so their config sets this true to force an immediate
	// process-group kill instead of waiting on a graceful stdin close.
	RequiresProcessKill() bool
}

// NativeInterruptConfirmer reports when Cancel directly confirmed an
// interruption through a provider-native control surface.
type NativeInterruptConfirmer interface {
	CancelWithEvidence(ctx context.Context) (nativeInterruptionConfirmed bool, err error)
}

// BackgroundRequestBlocker refuses later requests from the background subagents
// that are running now, until the next prompt.
type BackgroundRequestBlocker interface {
	BlockBackgroundRequests()
}

// ProviderTurnEndEvidenceReporter reports whether this adapter can emit
// explicit, normalized terminal evidence for an agent-started turn.
type ProviderTurnEndEvidenceReporter interface {
	SupportsProviderTurnEndEvidence() bool
}

// MCPAttachmentEventPublisher routes best-effort attachment diagnostics through
// the adapter's ordered event queue when one is available.
type MCPAttachmentEventPublisher interface {
	TryPublishMCPAttachmentEvent(AgentEvent, func(AgentEvent) (AgentEvent, error)) (bool, error)
}

// MCPAttachmentEventPersisterSetter lets an adapter commit its own attachment
// events through the same ordered journal path used for observations.
type MCPAttachmentEventPersisterSetter interface {
	SetMCPAttachmentEventPersister(func(AgentEvent) (AgentEvent, error))
}

// OpenCodePluginContextObserverSetter lets the process manager publish a
// foreground context binding as soon as the adapter binds or revokes it.
type OpenCodePluginContextObserverSetter interface {
	SetOpenCodePluginContextObserver(func())
}

// McpServerConfig holds configuration for an MCP server.
type McpServerConfig struct {
	// Name is the human-readable name of the MCP server
	Name string `json:"name"`
	// URL is the URL for HTTP/SSE transport
	URL string `json:"url,omitempty"`
	// Type is the transport type: "stdio", "sse", "http", or "streamable_http"
	Type string `json:"type,omitempty"`
	// Command is the command for stdio transport
	Command string `json:"command,omitempty"`
	// Args are the arguments for stdio transport
	Args []string `json:"args,omitempty"`
	// Env holds environment variables for stdio transport
	Env map[string]string `json:"env,omitempty"`
	// Headers holds HTTP headers for SSE/HTTP transport
	Headers map[string]string `json:"headers,omitempty"`
	// DefinitionID, DefinitionRevision, and Origins are sanitized backend
	// provenance carried through adapter construction for attachment evidence.
	DefinitionID       string                  `json:"definition_id,omitempty"`
	DefinitionRevision int64                   `json:"definition_revision,omitempty"`
	Origins            []types.McpServerOrigin `json:"origins,omitempty"`
}

// Config holds configuration for creating adapters
type Config struct {
	// ACPProtocolVersion requests a specific wire version for an ACP launch.
	// Zero uses the legacy v1 transport.
	ACPProtocolVersion uint16

	// WorkDir is the working directory for the agent
	WorkDir string

	// ClaudeConfigDir is the effective Claude Code data root from the launch
	// environment. The ACP transport uses it only for qualified Monitor
	// completion evidence.
	ClaudeConfigDir string

	// AutoApprove automatically approves permission requests
	AutoApprove bool

	// PermissionTimeout bounds provider permission callbacks. Zero uses the
	// transport default.
	PermissionTimeout time.Duration

	// McpServers is a list of MCP servers to configure for the agent
	McpServers []McpServerConfig

	// ProjectMCPDelivery is execution-bound evidence that the host materialized
	// the bound built-in packages into a project configuration file. It is
	// accepted only from the authenticated configure request.
	ProjectMCPDelivery *types.ProjectMCPDelivery

	// AgentID is the agent identifier from the registry (e.g., "auggie", "amp", "claude-code").
	// Used for logging and debug capture. Adapters should use this instead of hardcoded names.
	AgentID string

	// AgentName is the human-readable agent name (e.g., "Auggie", "AMP", "Claude Code").
	// Used for display purposes.
	AgentName string

	// BaseURL, AuthHeader, AuthValue, and Headers are unused by any adapter
	// today (no HTTP-based transport exists). Config.ToSharedConfig still
	// propagates them to shared.Config, but no transport reads them.
	BaseURL    string            // Base URL of the agent's HTTP API
	AuthHeader string            // Optional auth header name
	AuthValue  string            // Optional auth header value
	Headers    map[string]string // Additional headers

	// Protocol-specific configuration
	Extra map[string]string

	// OneShotConfig is set for one-shot adapters that manage their own subprocess.
	// When non-nil, the process manager skips subprocess creation.
	OneShotConfig *OneShotConfig

	// AssumeMcpSse overrides MCP capability filtering to assume SSE support.
	AssumeMcpSse bool

	// AssumeMcpHttp overrides MCP capability filtering to assume HTTP support.
	AssumeMcpHttp bool

	// RequiresProcessKill is read by the transport adapter's RequiresProcessKill()
	// method. Set true for agents whose subprocess does not exit on stdin close
	// (opencode acp). The process manager uses the adapter's return value to
	// decide whether to kill the entire process group on shutdown.
	RequiresProcessKill bool

	// NotificationQueueCapacity is the server-resolved ACP inbound queue size.
	NotificationQueueCapacity int

	// AgentBackgroundWorkEnabled is the effective shared background-work
	// feature value resolved by the backend for this launch. Adapters use it
	// to gate provider background attestation; false preserves the existing
	// provider-neutral behavior.
	AgentBackgroundWorkEnabled bool

	// PromptCancelJoinTimeout is an optional per-adapter ACP cancellation join bound.
	PromptCancelJoinTimeout time.Duration

	// ProviderGatewayAuth authenticates the ACP agent against an
	// OpenAI-compatible gateway right after initialize.
	ProviderGatewayAuth *acpprovider.GatewayAuth

	// AuthPolicy selects a provider-specific authentication method after
	// initialize. It is an internal child-process contract.
	AuthPolicy *acpcompat.AuthPolicy

	// PromptSuggestions asks an agent with native next-prompt suggestions to emit them.
	PromptSuggestions bool

	// CopilotNativeSessionEvents enables Copilot's opt-in native compaction and
	// attributed usage notifications for this launch.
	CopilotNativeSessionEvents bool

	// UsageAccountID and UsageCounterEpoch carry verified provider connection
	// identity into durable cumulative counters. Empty withholds cumulative
	// counters as an explicit gap instead of sharing a default namespace.
	UsageAccountID    string
	UsageCounterEpoch string

	SessionNotices bool
}

// ToSharedConfig converts this Config to the shared.Config used by transport adapters.
func (c *Config) ToSharedConfig() *shared.Config {
	mcpServers := make([]shared.McpServerConfig, len(c.McpServers))
	for i, srv := range c.McpServers {
		mcpServers[i] = shared.McpServerConfig{
			Name:         srv.Name,
			URL:          srv.URL,
			Type:         srv.Type,
			Command:      srv.Command,
			Args:         srv.Args,
			Env:          srv.Env,
			Headers:      srv.Headers,
			DefinitionID: srv.DefinitionID, DefinitionRevision: srv.DefinitionRevision,
			Origins: append([]types.McpServerOrigin(nil), srv.Origins...),
		}
	}
	return &shared.Config{
		WorkDir:                    c.WorkDir,
		ClaudeConfigDir:            c.ClaudeConfigDir,
		AutoApprove:                c.AutoApprove,
		PermissionTimeout:          c.PermissionTimeout,
		McpServers:                 mcpServers,
		ProjectMCPDelivery:         c.ProjectMCPDelivery.Clone(),
		AgentID:                    c.AgentID,
		UsageAccountID:             c.UsageAccountID,
		UsageCounterEpoch:          c.UsageCounterEpoch,
		AgentName:                  c.AgentName,
		BaseURL:                    c.BaseURL,
		AuthHeader:                 c.AuthHeader,
		AuthValue:                  c.AuthValue,
		Headers:                    c.Headers,
		Extra:                      c.Extra,
		AssumeMcpSse:               c.AssumeMcpSse,
		AssumeMcpHttp:              c.AssumeMcpHttp,
		RequiresProcessKill:        c.RequiresProcessKill,
		NotificationQueueCapacity:  c.NotificationQueueCapacity,
		AgentBackgroundWorkEnabled: c.AgentBackgroundWorkEnabled,
		PromptCancelJoinTimeout:    c.PromptCancelJoinTimeout,
		ProviderGatewayAuth:        c.ProviderGatewayAuth,
		AuthPolicy:                 c.AuthPolicy,
		PromptSuggestions:          c.PromptSuggestions,
		CopilotNativeSessionEvents: c.CopilotNativeSessionEvents,
		SessionNotices:             c.SessionNotices,
	}
}

// SteerablePrompter is implemented by an adapter that can deliver a prompt into
// a turn that is still generating, instead of holding it until the turn ends.
//
// It is an optional interface rather than a method on AgentAdapter so transports
// that cannot steer need no change — the same shape the process manager uses for
// RequiresProcessKill. Callers must type-assert and must also check
// SupportsSteering(), which reflects the connected agent's negotiated
// advertisement and is therefore only known after initialize.
//
// Delivery is opportunistic: whether the agent folds the prompt into the running
// turn or runs it as the next turn is the agent's decision and is not advertised
// over the protocol. See docs/specs/platform/requirements/mid-turn-steering.md.
type SteerablePrompter interface {
	SupportsSteering() bool
	PromptSteer(
		ctx context.Context,
		message string,
		attachments []v1.MessageAttachment,
		promptGeneration uint64,
	) error
}

// PromptAdmitter lets an adapter complete prompt admission before agentctl
// acknowledges the prompt request, so an admission deferral can be returned as
// a distinct refusal instead of an asynchronous prompt failure. On success the
// caller must either run the returned callback or call abort; run owns the
// admitted turn's cleanup.
type PromptAdmitter interface {
	AdmitPrompt(
		ctx context.Context,
		message string,
		attachments []v1.MessageAttachment,
		promptGeneration uint64,
	) (run func(context.Context) error, abort func(), err error)
}
