// Package config provides unified configuration for agentctl.
//
// agentctl is runtime-agnostic - it behaves identically whether running
// inside a Docker container or directly on the host. The caller (kandev backend)
// handles any Docker vs standalone differences.
//
// Configuration hierarchy:
//   - Config: Global server settings (ports, logging, instance limits)
//   - Config.Defaults: Default values for new instances
//   - InstanceConfig: Per-instance settings (derived from Defaults + overrides)
package config

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	llmproxytypes "github.com/kandev/kandev/internal/agentctl/types/llmproxy"
	"github.com/kandev/kandev/internal/common/acpprovider"
	commonconfig "github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/launchwrapper"
	"github.com/kandev/kandev/internal/common/mcpurl"
	"github.com/kandev/kandev/internal/common/opencode"
	"github.com/kandev/kandev/internal/common/sshlaunch"
	"github.com/kandev/kandev/internal/common/subproc"
	"github.com/kandev/kandev/internal/gitconfigenv"
	"github.com/kandev/kandev/internal/githubauth"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	mcpproviders "github.com/kandev/kandev/internal/mcp/providers"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/pkg/agent"
)

const (
	windowsOS  = "windows"
	pathEnvKey = "PATH"

	defaultUnownedPeriod      = 10 * time.Minute
	defaultDetachedEventLimit = 100

	// diagnosticLogFileName is the fixed name of agentctl's own detached
	// diagnostic log file (AC-EXECUTORS-SURVIVAL-001.3). It lives under
	// HomeDir/logs alongside the backend's own "backend-logs.log" and the
	// per-session ACP debug logs under logs/acp/ -- a distinct file, so two
	// processes never rotate the same file or share one set of rollover
	// journals.
	diagnosticLogFileName = "agentctl-diagnostic.log"
)

// Config is the agentctl configuration.
// agentctl always exposes the same instance management API regardless of
// deployment context (Docker container or host machine).
type Config struct {
	// Port is the control/API server port
	Port int

	// Ports configures the port range for instance allocation
	Ports PortConfig

	// Defaults provides default values for new instances
	Defaults InstanceDefaults

	// Shell configuration
	ShellEnabled bool // Enable auto-shell feature (default: true)

	// Logging configuration
	LogLevel   string
	LogFormat  string
	McpLogFile string // Optional file path for MCP debug logs

	// VS Code server configuration
	VscodeCommand string // Command to run code-server (default: "code-server")

	// AuthToken is a shared secret for authenticating requests from the kandev backend.
	// Generated internally when AGENTCTL_BOOTSTRAP_NONCE is present.
	// Empty means authentication is disabled (e.g. dev/test without nonce).
	AuthToken string

	// ListenHostOverride forces HTTP listeners to a specific host
	// (AGENTCTL_LISTEN_HOST) even though bootstrap authentication is enabled.
	// Launches that know the only address the backend dials set it: the local
	// standalone launcher passes agent.standaloneHost, and SSH and Kubernetes
	// launches pass 127.0.0.1 because the backend reaches them only through a
	// forward.
	ListenHostOverride string

	// BootstrapNonce is a one-time-use nonce for the handshake protocol.
	// When set (via AGENTCTL_BOOTSTRAP_NONCE), agentctl generates its own AuthToken.
	// at startup and exposes POST /auth/handshake for the backend to retrieve it.
	// The nonce is burned after a single successful handshake.
	BootstrapNonce string

	// bootstrapNonceConfigured records whether AGENTCTL_BOOTSTRAP_NONCE was set
	// at startup. Unlike BootstrapNonce, it stays true after the nonce is
	// burned, so handshake-failure diagnostics can tell "bootstrap nonce mode
	// was never on" apart from "the configured nonce was already consumed" —
	// both otherwise look identical once BootstrapNonce reads empty.
	bootstrapNonceConfigured bool

	// bootstrapNonceFingerprint is the diagnostic fingerprint (see
	// commonconfig.NonceFingerprint) of whichever nonce was configured at
	// startup. Survives the nonce being burned so a later rejected handshake
	// can still be attributed to a mismatch against this value, an
	// already-burned nonce, or bootstrap mode never having been configured.
	bootstrapNonceFingerprint string

	// IdleTimeout is the duration after which an instance with no in-flight
	// requests and no recent HTTP activity is reaped by the instance
	// manager. Sourced from KANDEV_ACP_IDLE_TIMEOUT (default 1h).
	// Setting it to 0 disables the reaper.
	IdleTimeout time.Duration

	// IdleReaperInterval is how often the idle reaper scans for stale
	// instances. Sourced from KANDEV_ACP_IDLE_REAPER_INTERVAL (default 1m).
	// Only the test suite needs to override this; production code should
	// rely on the default.
	IdleReaperInterval time.Duration

	// NotificationQueueCapacity is the resolved ACP inbound notification
	// queue capacity for every instance created by this server.
	NotificationQueueCapacity int

	// PromptCancelJoinTimeout overrides ACP cancellation acknowledgement only for the E2E profile.
	PromptCancelJoinTimeout time.Duration

	// OTLPEndpoint is the resolved endpoint used by agentctl transport tracing.
	OTLPEndpoint string

	// UnownedPeriod is how long this control server tolerates having no
	// owning backend before it stops its instances and exits. Sourced from
	// KANDEV_ACP_UNOWNED_PERIOD (default 10m). Only meaningful when the
	// agent-survival capability is active; unused otherwise.
	UnownedPeriod time.Duration

	// DetachedEventLimit bounds the per-instance retained-event count while
	// this control server has no owning backend attached. Sourced from
	// KANDEV_ACP_DETACHED_EVENT_LIMIT (default 100). Only meaningful when the
	// agent-survival capability is active; unused otherwise.
	DetachedEventLimit int

	// HomeDir is the resolved Kandev root directory this agentctl process was
	// started for. It is installation identity: the adopting backend compares
	// it against its own resolved home before ever authenticating, per design
	// 01's "Ownership identity and credential". Reported on GET /identity.
	HomeDir string

	// ServerIdentity is an opaque value generated once per process launch,
	// echoed on GET /identity and compared by the adopting backend, never
	// logged. It answers "is this the process a previous launch started",
	// distinct from AuthToken which answers "is the caller authorized".
	ServerIdentity string

	// DurableStateRoot is the private per-session native state root this
	// process may reconcile. It is fixed at provisioning from trusted executor
	// identity (AGENTCTL_DURABLE_STATE_ROOT). Empty disables reconciliation.
	DurableStateRoot string

	// DurableStateOwner is the physical storage owner (task environment or
	// task) provisioned with the root. Reconciliation must name it.
	DurableStateOwner string

	// DiagnosticLogPath is the durable file agentctl's own diagnostic
	// output is written to while it may be running detached from any
	// backend (AC-EXECUTORS-SURVIVAL-001.3). Derived from HomeDir with a
	// fixed filename -- the sink adds no configuration key and no
	// environment variable of its own. Empty only when HomeDir itself
	// could not be resolved. Echoed on GET /identity so an adopting or
	// freshly-spawning backend records it into the control-server record
	// without independently re-deriving the same path formula.
	DiagnosticLogPath string

	// AgentSurvivalEnabled is whether the agent-survival capability is
	// engaged for this launch, copied directly from the managed startup
	// contract (never "unresolved" the way UnownedPeriod/DetachedEventLimit
	// can be -- a managed launch always states it, and false is the
	// legitimate "disabled" answer). An unmanaged/direct launch (Load(),
	// no startup contract) always resolves this to false. Gates
	// StartUnownedReaper, the detached diagnostic log sink switch, and the
	// launcher-side kill-path removal (Layer 5.9).
	AgentSurvivalEnabled bool

	// AgentBackgroundWorkEnabled is the effective shared background-work
	// feature value for this launch, copied directly from the managed startup
	// contract. An unmanaged/direct launch (Load(), no startup contract)
	// resolves this to false. It gates OpenCode's provider background
	// attestation, never the existing Claude/Codex observations.
	AgentBackgroundWorkEnabled bool

	// SSHLaunchBinding is the backend-issued owner and generation for a managed
	// SSH launch attempt. It is copied from the private startup contract and is
	// nil for every other launch shape. When set, the control server must
	// self-capture a launch receipt during the handshake.
	SSHLaunchBinding *sshlaunch.Binding

	// mu protects BootstrapNonce from concurrent access during handshake.
	mu sync.Mutex
}

// PortConfig defines port allocation for instances
type PortConfig struct {
	// Base is the starting port for instance allocation (multi-instance mode)
	Base int
	// Max is the maximum port for instance allocation
	Max int
}

// InstanceDefaults provides default values for new instances.
// These can be overridden when creating an instance.
type InstanceDefaults struct {
	// Protocol for agent communication (acp)
	Protocol agent.Protocol

	// AgentCommand is the command to run the agent (e.g., "auggie --acp")
	AgentCommand string

	// WorkDir is the default working directory
	WorkDir string

	// AutoStart starts the agent automatically when the instance is created
	AutoStart bool

	// AutoApprovePermissions auto-approves permission requests (for testing/CI)
	AutoApprovePermissions bool

	// HealthCheckInterval is the interval in seconds for health checks
	HealthCheckInterval int

	// ProcessBufferMaxBytes is the max bytes per process output buffer (default 2MB)
	ProcessBufferMaxBytes int64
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
	// DefinitionID and DefinitionRevision identify the selected workspace-owned
	// definition. Origins are sanitized scope metadata used for attachment
	// evidence and never contain secrets or transport values.
	DefinitionID       string                          `json:"definition_id,omitempty"`
	DefinitionRevision int64                           `json:"definition_revision,omitempty"`
	Origins            []agentctltypes.McpServerOrigin `json:"origins,omitempty"`
}

// InstanceConfig holds configuration for a single agent instance.
// This is passed to the process manager and API server.
type InstanceConfig struct {
	PreferACPV2 bool
	// HomeDir is the resolved Kandev root for this agentctl process. Private
	// launch files are created beneath it, never inside the workspace.
	HomeDir string `json:"-"`

	// ManagedRuntimeInstallContext carries authenticated installer provenance
	// for reusable managed npm repairs. Nil disables reuse for this instance.
	ManagedRuntimeInstallContext *agentctltypes.ManagedRuntimeInstallContext

	// InstanceID is the stable identifier the InstanceManager assigned to
	// this instance. Used by the API middleware to reject requests whose
	// X-Instance-ID header doesn't match — a stale client that still
	// targets a port that has since been recycled to a new instance
	// (e.g. after the previous instance was deleted) gets 404 instead
	// of accidentally configuring or starting the new instance's agent.
	InstanceID string

	// ScopedMCPRoutes binds native built-in MCP endpoints to this helper ID.
	ScopedMCPRoutes    bool
	ScopedInstanceAuth bool

	// NativeMCPRoutePrefix is the validated prefix shared by native routes and
	// transports for this helper.
	NativeMCPRoutePrefix string `json:"-"`

	// Port is the HTTP server port for this instance
	Port int

	// MCPHost is the address injected MCP clients use to reach this instance.
	// It is derived from the listener bind host and is never sent over the API.
	MCPHost string `json:"-"`

	// Protocol for agent communication
	Protocol agent.Protocol

	// AgentCommand is the command to run the agent
	AgentCommand string

	// AgentCommandConfigured distinguishes an explicit command from the inherited default.
	AgentCommandConfigured bool `json:"-"`

	// AgentArgs is the parsed command (derived from AgentCommand)
	AgentArgs             []string
	OpenCodeRuntime       opencode.Runtime   `json:"opencode_runtime,omitzero"`
	LaunchWrapper         launchwrapper.Spec `json:"launch_wrapper,omitzero"`
	LaunchWrapperRequired bool               `json:"launch_wrapper_required,omitempty"`

	// WorkDir is the working directory for the agent process
	WorkDir string

	// AgentEnv is the environment variables to pass to the agent
	AgentEnv []string
	// AgentAuthMode is the resolved managed vs executor policy for this
	// instance's agent child environment.
	AgentAuthMode string
	// AgentAuthModeExplicit distinguishes an explicit managed selection from
	// the legacy implicit default.
	AgentAuthModeExplicit bool
	// AgentProviderEnvKeys are the agent-declared provider auth keys governed
	// by the policy.
	AgentProviderEnvKeys []string
	// AgentProviderEnvKeyPrefixes are provider key prefixes governed by the
	// policy.
	AgentProviderEnvKeyPrefixes []string
	// ControllerEnvKeys are the keys the launch request supplied. Executor
	// mode uses them to distinguish controller values from destination env.
	ControllerEnvKeys []string
	// ControllerEnv carries the create-time controller values so a destination
	// value that differs from them can be preserved.
	ControllerEnv map[string]string
	// DestinationEnv is the destination process environment captured at
	// creation, before any controller overlay.
	DestinationEnv []string
	// CopilotGitIsolated removes Kandev's managed gh shim from this child.
	CopilotGitIsolated bool

	// AutoStart starts the agent automatically
	AutoStart bool

	// AutoApprovePermissions auto-approves permission requests
	AutoApprovePermissions bool

	// PermissionTimeout overrides how long provider permission callbacks wait.
	// Zero uses the adapter default.
	PermissionTimeout time.Duration `json:"-"`

	// ShellEnabled enables auto-shell feature
	ShellEnabled bool

	// LogLevel for this instance
	LogLevel string

	// LogFormat for this instance
	LogFormat string

	// AgentType identifies the agent (e.g., "auggie", "codex", "claude")
	// Used for agent-specific adapter selection
	AgentType string

	// McpServers is a list of MCP servers to configure for the agent
	McpServers []McpServerConfig

	// InjectedKandevMCP records that this instance configuration was created
	// with the host-owned Kandev MCP server injected into McpServers.
	InjectedKandevMCP bool `json:"-"`

	// ProcessBufferMaxBytes caps per-process output buffer size
	ProcessBufferMaxBytes int64

	// NotificationQueueCapacity is the ACP inbound notification queue size
	// inherited from the server startup contract.
	NotificationQueueCapacity int

	// PromptCancelJoinTimeout is inherited from the server startup configuration.
	PromptCancelJoinTimeout time.Duration

	// DetachedEventLimit bounds the per-instance retained-event count
	// (AC-EXECUTORS-SURVIVAL-001.6), inherited from the server startup
	// contract. It sizes the process manager's updates channel buffer.
	DetachedEventLimit int

	// AgentBackgroundWorkEnabled is the effective shared background-work
	// feature value inherited from the server startup contract. False keeps
	// provider background attestation off for this instance.
	AgentBackgroundWorkEnabled bool

	// OpenCodePluginRuntime is the resolved OpenCode family/source/version for
	// this launch. Nil keeps the integration off.
	OpenCodePluginRuntime *agentctltypes.OpenCodePluginRuntime
	// LLMProxy is the trusted Mechanism A launch intent. Nil disables the
	// per-process loopback proxy injection.
	LLMProxy *llmproxytypes.Intent `json:"-"`
	// LLMProxyNonceObserved receives each minted per-process nonce for
	// qualification and diagnostics. It is never serialized and callers must
	// not log or persist the value.
	LLMProxyNonceObserved func(nonce string) `json:"-"`

	// SessionID is the session ID for this agent instance (used in MCP tool calls)
	SessionID string

	// TaskID is the task ID for this agent instance (used in MCP plan tool calls)
	TaskID string

	// WorkspaceID is the stable host workspace owner bound to this instance.
	// It scopes provider usage identity separately from per-session IDs.
	WorkspaceID string

	// ContinueCommand is the command template for follow-up prompts in one-shot agents.
	// When set, the adapter spawns a new process per prompt using this command for
	// continuation (thread ID appended at runtime). No production adapter is
	// one-shot today; see OneShotAdapter in adapter/adapter.go.
	ContinueCommand string

	// ContinueArgs is the structured argv for ContinueCommand.
	ContinueArgs []string

	// VscodeCommand is the command to run the VS Code server (e.g., "code-server")
	VscodeCommand string

	// DisableAskQuestion disables the ask_user_question MCP tool.
	// Used for TUI/passthrough agents that don't need clarification tools.
	DisableAskQuestion bool

	// PromptSuggestions asks an agent with native next-prompt suggestions to emit them.
	PromptSuggestions bool

	// CopilotNativeSessionEvents enables Copilot's opt-in native compaction and
	// attributed usage notifications for this launch.
	CopilotNativeSessionEvents bool

	SessionNotices bool

	// AssumeMcpSse overrides MCP capability filtering to assume the agent supports SSE.
	AssumeMcpSse bool

	// AssumeMcpHttp overrides MCP capability filtering to assume the agent supports HTTP.
	AssumeMcpHttp bool

	// McpMode controls which MCP tools are registered for this instance.
	// "task" (default), "task-title-pending", "config", "office", and
	// "automation" select distinct tool surfaces.
	McpMode string

	// McpProviders limits task-mode review automation tools to attached providers.
	McpProviders []string

	// McpProfile is the backend-owned typed MCP tool profile.
	RichOutputPublication bool
	McpProfile            *mcpprofile.Context
	ProviderMCP           *ProviderMCPConfig `json:"-"`

	// ProjectMCPDelivery is execution-bound evidence that the host materialized
	// the bound built-in packages into a project configuration file. It is
	// accepted only through the authenticated configure request and is never
	// persisted or serialized.
	ProjectMCPDelivery *agentctltypes.ProjectMCPDelivery `json:"-"`

	// NamespacesMCPToolsByServer enables the per-instance MCP name adapter for
	// clients that append the injected server name to every tool.
	NamespacesMCPToolsByServer bool

	// AuthToken is a shared secret for authenticating requests.
	// Inherited from the parent Config at instance creation time.
	AuthToken string

	// RequiresProcessKill skips the graceful stdin-close wait and reaps the
	// agent's process group immediately. Required for agents whose runtime
	// keeps child processes alive when stdin closes (opencode acp).
	RequiresProcessKill bool

	// IsolateAgentNode starts npx agents with the Node.js selected outside the
	// workspace, through the agent-launch subcommand.
	IsolateAgentNode bool

	// StripEnv lists environment variables to strip from the agent's child
	// process environment entirely (not just set to empty).
	StripEnv []string

	// ProviderGatewayAuth authenticates the ACP agent against an
	// OpenAI-compatible gateway right after initialize.
	ProviderGatewayAuth *acpprovider.GatewayAuth

	// AuthPolicy selects a provider-specific authentication method after
	// initialize. It is an internal child-process contract.
	AuthPolicy *acpcompat.AuthPolicy

	// BaseBranches maps RepositoryName → base branch ref for per-repo diff
	// stats. The empty key "" applies to the root / single-repo tracker.
	// process.Manager reads this at construction and stamps each
	// WorkspaceTracker's baseBranch. Empty falls back to the hardcoded
	// origin/main → master priority list inside workspace_git_status.go.
	BaseBranches map[string]string

	// ComparisonTargets maps repository subpaths to provider-qualified,
	// credential-free comparison bindings. Targets are installed before
	// tracker polling so an unavailable target cannot fall back to origin.
	ComparisonTargets map[string]models.ComparisonTarget

	// RemoteContributions maps workspace repository subpaths to the
	// server-authored contribution binding used for source-routed writes.
	RemoteContributions      map[string]models.RemoteContribution
	ContributionDestinations map[string]models.ContributionDestination

	// WorkspaceSourceRoots are canonical durable source roots permitted for
	// linked workspace file operations.
	WorkspaceSourceRoots []string

	// WorkspaceExcludedRoots are paths that must not be rediscovered as
	// repository children, such as a detached worktree kept for cleanup.
	WorkspaceExcludedRoots []string

	// TaskWorkspaceRoot is the containment boundary for linked-worktree
	// discovery. Empty falls back to WorkDir.
	TaskWorkspaceRoot string

	// DurableJournalPath is an optional owner-scoped bbolt path on retained
	// executor storage. Empty means the instance uses legacy delivery.
	DurableJournalPath string
	// DurableJournalInitialize authorizes creating a fresh owner journal when
	// true or requires an existing journal when false. Nil allows prepared
	// marker-authorized initialization for legacy callers.
	DurableJournalInitialize *bool

	// DeliveryStreamID is the generation-scoped durable event stream identity.
	// It remains stable when agentctl is replaced within the same generation.
	DeliveryStreamID string
	// DeliveryJournalSetAsideID authorizes replacing a damaged journal.
	DeliveryJournalSetAsideID string

	// DeliveryIncarnationID identifies the owning Kandev session incarnation.
	DeliveryIncarnationID string

	// DeliveryHarnessGeneration identifies the native conversation generation
	// that owns this agentctl instance.
	DeliveryHarnessGeneration uint64

	// CreateReadyMillis is written once by instance.Manager.CreateInstance
	// with the elapsed milliseconds from CreateInstance's entry (including
	// the creation-queue mutex wait) to the instant this instance's HTTP
	// server starts listening. Backs the diagnostic agentctl_create_ready_ms
	// metric (api.handleSystemMetrics). A pointer so InstanceConfig can be
	// read concurrently by the metrics handler while instance.Manager holds
	// the only writer; zero means "not yet recorded" (a create still in
	// flight, or a config built directly by a test/harness that never goes
	// through CreateInstance).
	CreateReadyMillis *atomic.Int64
}

// Load loads the configuration from environment variables. Managed launches
// should use LoadWithStartup so their resolved child contract is explicit.
func Load() *Config {
	return load(nil)
}

// LoadWithStartup loads the configuration and applies the resolved backend
// startup contract. The contract is validated before it is used so a managed
// child cannot silently fall back to a different timeout or queue size.
func LoadWithStartup(startup commonconfig.AgentctlStartupConfig) (*Config, error) {
	if err := startup.Validate(); err != nil {
		return nil, err
	}
	return load(&startup), nil
}

// StartupConfigFromEnv reads the private managed-child contract. A missing
// variable means agentctl was started directly and should retain legacy
// environment compatibility. A present but malformed variable is fatal to
// that managed launch.
func StartupConfigFromEnv() (commonconfig.AgentctlStartupConfig, bool, error) {
	raw, found := os.LookupEnv(commonconfig.InternalAgentctlStartupConfigEnv)
	if !found {
		return commonconfig.AgentctlStartupConfig{}, false, nil
	}
	startup, err := commonconfig.DecodeAgentctlStartupConfig(raw)
	if err != nil {
		return commonconfig.AgentctlStartupConfig{}, true, err
	}
	return startup, true, nil
}

func directE2EPromptCancelJoinTimeout() time.Duration {
	if !isProfileTruthy(os.Getenv("KANDEV_E2E_MOCK")) {
		return 0
	}
	return getEnvDuration("KANDEV_E2E_PROMPT_CANCEL_JOIN_TIMEOUT", 0)
}

func isProfileTruthy(value string) bool {
	switch strings.TrimSpace(value) {
	case "true", "1", "yes", "on":
		return true
	default:
		return false
	}
}

func load(startup *commonconfig.AgentctlStartupConfig) *Config {
	idleTimeout := getEnvDuration("KANDEV_ACP_IDLE_TIMEOUT", time.Hour)
	idleReaperInterval := getEnvDuration("KANDEV_ACP_IDLE_REAPER_INTERVAL", time.Minute)
	notificationQueueCapacity := getEnvInt("KANDEV_ACP_NOTIF_QUEUE", 131072)
	promptCancelJoinTimeout := directE2EPromptCancelJoinTimeout()
	otlpEndpoint := getEnv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	unownedPeriod := getEnvDuration("KANDEV_ACP_UNOWNED_PERIOD", defaultUnownedPeriod)
	detachedEventLimit := getEnvInt("KANDEV_ACP_DETACHED_EVENT_LIMIT", defaultDetachedEventLimit)
	homeDir := resolveHomeDir()
	agentSurvivalEnabled := false
	agentBackgroundWorkEnabled := false
	var sshLaunchBinding *sshlaunch.Binding
	if startup != nil {
		idleTimeout = startup.IdleTimeout
		idleReaperInterval = startup.IdleReaperInterval
		notificationQueueCapacity = startup.NotificationQueueCapacity
		otlpEndpoint = startup.OTLPEndpoint
		promptCancelJoinTimeout = startup.PromptCancelJoinTimeout
		// Zero means the caller did not resolve these (an older backend, or
		// one built before agent survival existed) — keep the env/built-in
		// value already computed above rather than adopting zero.
		if startup.UnownedPeriod != 0 {
			unownedPeriod = startup.UnownedPeriod
		}
		if startup.DetachedEventLimit != 0 {
			detachedEventLimit = startup.DetachedEventLimit
		}
		// Unlike the two tunables above, false is a meaningful resolved
		// answer here (every managed launch states it), so it is copied
		// unconditionally rather than guarded by a zero-value check.
		agentSurvivalEnabled = startup.AgentSurvivalEnabled
		agentBackgroundWorkEnabled = startup.AgentBackgroundWorkEnabled
		sshLaunchBinding = startup.SSHLaunch
	}

	cfg := &Config{
		Port: getEnvInt("AGENTCTL_PORT", 39429),
		Ports: PortConfig{
			Base: getEnvInt("AGENTCTL_INSTANCE_PORT_BASE", 41001),
			Max:  getEnvInt("AGENTCTL_INSTANCE_PORT_MAX", 41100),
		},
		Defaults: InstanceDefaults{
			Protocol:               agent.Protocol(getEnv("AGENTCTL_PROTOCOL", string(agent.ProtocolACP))),
			AgentCommand:           getEnv("AGENTCTL_AGENT_COMMAND", "auggie --acp"),
			WorkDir:                getEnv("AGENTCTL_WORKDIR", "/workspace"),
			AutoStart:              getEnvBool("AGENTCTL_AUTO_START", false),
			AutoApprovePermissions: getEnvBool("AGENTCTL_AUTO_APPROVE_PERMISSIONS", false),
			HealthCheckInterval:    getEnvInt("AGENTCTL_HEALTH_CHECK_INTERVAL", 5),
			ProcessBufferMaxBytes:  getEnvInt64("AGENTCTL_PROCESS_BUFFER_MAX_BYTES", 2*1024*1024),
		},
		ShellEnabled:               getEnvBool("AGENTCTL_SHELL_ENABLED", true),
		LogLevel:                   getEnvWithFallback("AGENTCTL_LOG_LEVEL", "KANDEV_LOG_LEVEL", "info"),
		LogFormat:                  getEnv("AGENTCTL_LOG_FORMAT", "json"),
		McpLogFile:                 getEnv("KANDEV_MCP_LOG_FILE", ""),
		VscodeCommand:              getEnv("AGENTCTL_VSCODE_COMMAND", "code-server"),
		ListenHostOverride:         getEnv("AGENTCTL_LISTEN_HOST", ""),
		IdleTimeout:                idleTimeout,
		IdleReaperInterval:         idleReaperInterval,
		NotificationQueueCapacity:  notificationQueueCapacity,
		PromptCancelJoinTimeout:    promptCancelJoinTimeout,
		OTLPEndpoint:               otlpEndpoint,
		UnownedPeriod:              unownedPeriod,
		DetachedEventLimit:         detachedEventLimit,
		HomeDir:                    homeDir,
		DurableStateRoot:           strings.TrimSpace(getEnv("AGENTCTL_DURABLE_STATE_ROOT", "")),
		DurableStateOwner:          strings.TrimSpace(getEnv("AGENTCTL_DURABLE_STATE_OWNER", "")),
		ServerIdentity:             generateSelfToken(),
		DiagnosticLogPath:          resolveDiagnosticLogPath(homeDir),
		AgentSurvivalEnabled:       agentSurvivalEnabled,
		AgentBackgroundWorkEnabled: agentBackgroundWorkEnabled,
		SSHLaunchBinding:           sshLaunchBinding,
	}

	if token := strings.TrimSpace(os.Getenv("AGENTCTL_AUTH_TOKEN")); token != "" {
		cfg.AuthToken = token
	}
	// Bootstrap nonce mode: agentctl generates its own token and the backend
	// retrieves it via handshake using the nonce as proof-of-parentage.
	if nonce := os.Getenv("AGENTCTL_BOOTSTRAP_NONCE"); nonce != "" {
		cfg.BootstrapNonce = nonce
		cfg.AuthToken = generateSelfToken()
		cfg.bootstrapNonceConfigured = true
		cfg.bootstrapNonceFingerprint = commonconfig.NonceFingerprint(nonce)
	}

	return cfg
}

// BootstrapNonceConfigured reports whether AGENTCTL_BOOTSTRAP_NONCE was set at
// startup, independent of whether the nonce has since been burned by a
// successful handshake.
func (c *Config) BootstrapNonceConfigured() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.bootstrapNonceConfigured
}

// BootstrapNonceFingerprint returns the diagnostic fingerprint of the nonce
// configured at startup, or empty if bootstrap nonce mode was never
// configured. Unlike BootstrapNonce, it survives the nonce being burned.
func (c *Config) BootstrapNonceFingerprint() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.bootstrapNonceFingerprint
}

// ListenHost returns the interface agentctl should bind its HTTP listeners to.
//
// When no AuthToken is configured the bearer-token middleware is a pass-through
// (auth disabled), which would otherwise expose command/shell/process routes
// unauthenticated. In that case we bind to loopback only so the surface is
// never reachable beyond the local host. This does not affect the normal flow:
// the launcher always injects AGENTCTL_BOOTSTRAP_NONCE, so a token is generated
// and auth is enforced — including Docker, where the backend must reach agentctl
// across the container boundary and an all-interfaces bind is required.
//
// An empty return means "all interfaces" (the historical ":port" form).
func (c *Config) ListenHost() string {
	if c.ListenHostOverride != "" {
		return c.ListenHostOverride
	}
	if c.AuthToken == "" {
		return "127.0.0.1"
	}
	return ""
}

// MCPReachableHost returns an agent-facing host for the current listener.
func (c *Config) MCPReachableHost() string {
	return MCPReachableHost(c.ListenHost())
}

// ConsumeNonce atomically validates and burns the bootstrap nonce.
// Returns the auth token if the nonce matches, empty string otherwise.
// The nonce is invalidated after a single successful call (one-shot).
func (c *Config) ConsumeNonce(nonce string) string {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.BootstrapNonce == "" || nonce == "" {
		return ""
	}
	if subtle.ConstantTimeCompare([]byte(c.BootstrapNonce), []byte(nonce)) != 1 {
		return ""
	}

	// Burn the nonce — only one handshake allowed
	c.BootstrapNonce = ""
	return c.AuthToken
}

// resolveHomeDir determines the Kandev root directory this agentctl process
// was started for, honoring KANDEV_HOME_DIR (already the Kandev root) ahead
// of $HOME so dev/e2e isolation and Docker/K8s roots resolve consistently.
// This duplicates adapter/transport/shared.resolveACPLogDir's precedence
// rather than importing it: config is a leaf package with no dependency on
// adapter/transport/shared, and pulling that dependency in for one four-line
// primitive would invert the layering.
func resolveHomeDir() string {
	if home := os.Getenv("KANDEV_HOME_DIR"); home != "" {
		return home
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".kandev")
	}
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return ""
}

// resolveDiagnosticLogPath derives agentctl's own detached diagnostic log
// path from the resolved home directory (AC-EXECUTORS-SURVIVAL-001.3): a
// fixed filename under HomeDir/logs, not an operator-configurable value.
// Empty when homeDir itself could not be resolved.
func resolveDiagnosticLogPath(homeDir string) string {
	if homeDir == "" {
		return ""
	}
	return filepath.Join(homeDir, "logs", diagnosticLogFileName)
}

// generateSelfToken creates a cryptographically random 32-byte hex-encoded token.
func generateSelfToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		// Fallback should never happen; crypto/rand rarely fails.
		panic("crypto/rand failed: " + err.Error())
	}
	return hex.EncodeToString(b)
}

// NewInstanceConfig creates an InstanceConfig from defaults with optional overrides.
// If port is 0, it should be allocated by the caller.
func (c *Config) NewInstanceConfig(port int, overrides *InstanceOverrides) (*InstanceConfig, error) {
	cfg := &InstanceConfig{
		HomeDir:                    c.HomeDir,
		Port:                       port,
		MCPHost:                    c.MCPReachableHost(),
		Protocol:                   c.Defaults.Protocol,
		AgentCommand:               c.Defaults.AgentCommand,
		WorkDir:                    c.Defaults.WorkDir,
		AutoStart:                  c.Defaults.AutoStart,
		AutoApprovePermissions:     c.Defaults.AutoApprovePermissions,
		ShellEnabled:               c.ShellEnabled,
		LogLevel:                   c.LogLevel,
		LogFormat:                  c.LogFormat,
		ProcessBufferMaxBytes:      c.Defaults.ProcessBufferMaxBytes,
		NotificationQueueCapacity:  c.NotificationQueueCapacity,
		PromptCancelJoinTimeout:    c.PromptCancelJoinTimeout,
		DetachedEventLimit:         c.DetachedEventLimit,
		AgentBackgroundWorkEnabled: c.AgentBackgroundWorkEnabled,
		VscodeCommand:              c.VscodeCommand,
		McpMode:                    "task",
		AuthToken:                  c.AuthToken,
		CreateReadyMillis:          &atomic.Int64{},
	}

	applyOverrides(cfg, overrides)
	routePrefix, err := mcpurl.RoutePrefix(cfg.InstanceID, cfg.ScopedMCPRoutes)
	if err != nil {
		return nil, fmt.Errorf("invalid scoped MCP instance identity")
	}
	cfg.NativeMCPRoutePrefix = routePrefix
	if cfg.McpProfile != nil && cfg.McpProfile.BuiltinPackages != nil && port <= 0 {
		return nil, fmt.Errorf("built-in MCP packages require an instance port")
	}

	// Inject local kandev MCP server for MCP tunneling through the agent stream.
	// This adds the kandev MCP server as an entry in InstanceConfig.McpServers.
	// The MCP server uses the agent stream WebSocket connection (bidirectional)
	// to forward tool calls to the backend.
	if port > 0 {
		servers, err := injectInstanceBuiltinMCP(cfg)
		if err != nil {
			return nil, err
		}
		cfg.McpServers = servers
		cfg.InjectedKandevMCP = true
	}

	// Parse agent command into args
	cfg.AgentArgs = ParseCommand(cfg.AgentCommand)

	// Collect environment if not explicitly set
	if cfg.AgentEnv == nil {
		cfg.AgentEnv = CollectAgentEnv(nil)
	}

	return cfg, nil
}

// applyOverrides applies non-zero fields from overrides to cfg.
func applyOverrides(cfg *InstanceConfig, overrides *InstanceOverrides) {
	if overrides == nil {
		return
	}
	if overrides.InstanceID != "" {
		cfg.InstanceID = overrides.InstanceID
	}
	cfg.ScopedMCPRoutes = overrides.ScopedMCPRoutes
	cfg.ScopedInstanceAuth = overrides.ScopedInstanceAuth
	if overrides.Protocol != "" {
		cfg.Protocol = overrides.Protocol
	}
	if overrides.AgentCommand != "" {
		cfg.AgentCommand = overrides.AgentCommand
		cfg.AgentCommandConfigured = true
	}
	if overrides.WorkDir != "" {
		cfg.WorkDir = overrides.WorkDir
	}
	if overrides.AutoStart != nil {
		cfg.AutoStart = *overrides.AutoStart
	}
	applyApprovalOverrides(cfg, overrides)
	if overrides.AgentType != "" {
		cfg.AgentType = overrides.AgentType
	}
	if overrides.AgentAuthMode != "" {
		cfg.AgentAuthMode = overrides.AgentAuthMode
	}
	cfg.AgentAuthModeExplicit = overrides.AgentAuthModeExplicit
	cfg.AgentProviderEnvKeys = append([]string(nil), overrides.AgentProviderEnvKeys...)
	cfg.AgentProviderEnvKeyPrefixes = append([]string(nil), overrides.AgentProviderEnvKeyPrefixes...)
	cfg.ControllerEnvKeys = append([]string(nil), overrides.ControllerEnvKeys...)
	cfg.ControllerEnv = make(map[string]string, len(overrides.ControllerEnv))
	for key, value := range overrides.ControllerEnv {
		cfg.ControllerEnv[key] = value
	}
	cfg.DestinationEnv = append([]string(nil), overrides.DestinationEnv...)
	cfg.CopilotGitIsolated = overrides.CopilotGitIsolated
	if len(overrides.McpServers) > 0 {
		cfg.McpServers = overrides.McpServers
	}
	if overrides.SessionID != "" {
		cfg.SessionID = overrides.SessionID
	}
	if overrides.TaskID != "" {
		cfg.TaskID = overrides.TaskID
	}
	if overrides.WorkspaceID != "" {
		cfg.WorkspaceID = overrides.WorkspaceID
	}
	if overrides.DisableAskQuestion {
		cfg.DisableAskQuestion = true
	}
	if overrides.PromptSuggestions {
		cfg.PromptSuggestions = true
	}
	if overrides.CopilotNativeSessionEvents {
		cfg.CopilotNativeSessionEvents = true
	}
	if overrides.SessionNotices {
		cfg.SessionNotices = true
	}
	if overrides.AssumeMcpSse {
		cfg.AssumeMcpSse = true
	}
	if overrides.AssumeMcpHttp {
		cfg.AssumeMcpHttp = true
	}
	if overrides.McpMode != "" {
		cfg.McpMode = overrides.McpMode
	}
	if overrides.McpProviders != nil {
		cfg.McpProviders = mcpproviders.Normalize(overrides.McpProviders)
	}
	cfg.RichOutputPublication = overrides.RichOutputPublication
	if overrides.McpProfile != nil {
		profileContext := mcpprofile.Normalize(*overrides.McpProfile)
		cfg.McpProfile = &profileContext
	}
	if overrides.NamespacesMCPToolsByServer {
		cfg.NamespacesMCPToolsByServer = true
	}
	if overrides.IsolateAgentNode {
		cfg.IsolateAgentNode = true
	}
	if overrides.RequiresProcessKill {
		cfg.RequiresProcessKill = true
	}
	if len(overrides.StripEnv) > 0 {
		cfg.StripEnv = overrides.StripEnv
	}
	if overrides.ProviderGatewayAuth != nil {
		cfg.ProviderGatewayAuth = overrides.ProviderGatewayAuth
	}
	if overrides.AuthPolicy != nil {
		cfg.AuthPolicy = overrides.AuthPolicy
	}
	if overrides.LLMProxy != nil {
		cfg.LLMProxy = overrides.LLMProxy
	}
	if len(overrides.BaseBranches) > 0 {
		cfg.BaseBranches = overrides.BaseBranches
	}
	if len(overrides.ComparisonTargets) > 0 {
		cfg.ComparisonTargets = cloneComparisonTargets(overrides.ComparisonTargets)
	}
	if len(overrides.RemoteContributions) > 0 {
		cfg.RemoteContributions = cloneRemoteContributions(overrides.RemoteContributions)
	}
	if len(overrides.ContributionDestinations) > 0 {
		cfg.ContributionDestinations = cloneContributionDestinations(overrides.ContributionDestinations)
	}
	if overrides.WorkspaceSourceRoots != nil {
		cfg.WorkspaceSourceRoots = append([]string(nil), overrides.WorkspaceSourceRoots...)
	}
	if overrides.WorkspaceExcludedRoots != nil {
		cfg.WorkspaceExcludedRoots = append([]string(nil), overrides.WorkspaceExcludedRoots...)
	}
	if overrides.TaskWorkspaceRoot != "" {
		cfg.TaskWorkspaceRoot = overrides.TaskWorkspaceRoot
	}
	if overrides.DurableJournalPath != "" {
		cfg.DurableJournalPath = overrides.DurableJournalPath
	}
	if overrides.DurableJournalInitialize != nil {
		value := *overrides.DurableJournalInitialize
		cfg.DurableJournalInitialize = &value
	}
	if overrides.DeliveryJournalSetAsideID != "" {
		cfg.DeliveryJournalSetAsideID = overrides.DeliveryJournalSetAsideID
	}
	if overrides.DeliveryStreamID != "" {
		cfg.DeliveryStreamID = overrides.DeliveryStreamID
	}
	if overrides.DeliveryIncarnationID != "" {
		cfg.DeliveryIncarnationID = overrides.DeliveryIncarnationID
	}
	if overrides.DeliveryHarnessGeneration > 0 {
		cfg.DeliveryHarnessGeneration = overrides.DeliveryHarnessGeneration
	}
	if overrides.OpenCodePluginRuntime != nil {
		cfg.OpenCodePluginRuntime = overrides.OpenCodePluginRuntime
	}
	if overrides.ManagedRuntimeInstallContext != nil {
		cfg.ManagedRuntimeInstallContext = overrides.ManagedRuntimeInstallContext.Clone()
	}
}

// applyApprovalOverrides sets approval-related instance overrides. Env is a
// legacy path that can only enable auto-approve; explicit values win.
func applyApprovalOverrides(cfg *InstanceConfig, overrides *InstanceOverrides) {
	if overrides.Env != nil {
		cfg.AgentEnv = overrides.Env
		if envBool(overrides.Env, "AGENTCTL_AUTO_APPROVE_PERMISSIONS") {
			cfg.AutoApprovePermissions = true
		}
	}
	if overrides.AutoApprovePermissions != nil {
		cfg.AutoApprovePermissions = *overrides.AutoApprovePermissions
	}
}

// InstanceOverrides allows overriding default values when creating an instance
type InstanceOverrides struct {
	InstanceID                   string
	ScopedMCPRoutes              bool
	ScopedInstanceAuth           bool
	Protocol                     agent.Protocol
	AgentCommand                 string
	WorkDir                      string
	AutoStart                    *bool
	Env                          []string
	AgentAuthMode                string
	AgentAuthModeExplicit        bool
	AgentProviderEnvKeys         []string
	AgentProviderEnvKeyPrefixes  []string
	ControllerEnvKeys            []string
	ControllerEnv                map[string]string
	DestinationEnv               []string
	CopilotGitIsolated           bool
	AutoApprovePermissions       *bool
	AgentType                    string
	McpServers                   []McpServerConfig
	SessionID                    string
	TaskID                       string
	WorkspaceID                  string
	DisableAskQuestion           bool
	PromptSuggestions            bool
	CopilotNativeSessionEvents   bool
	SessionNotices               bool
	AssumeMcpSse                 bool
	AssumeMcpHttp                bool
	McpMode                      string
	McpProviders                 []string
	RichOutputPublication        bool
	McpProfile                   *mcpprofile.Context
	NamespacesMCPToolsByServer   bool
	RequiresProcessKill          bool
	IsolateAgentNode             bool
	StripEnv                     []string
	ProviderGatewayAuth          *acpprovider.GatewayAuth
	AuthPolicy                   *acpcompat.AuthPolicy
	BaseBranches                 map[string]string
	ComparisonTargets            map[string]models.ComparisonTarget
	RemoteContributions          map[string]models.RemoteContribution
	ContributionDestinations     map[string]models.ContributionDestination
	WorkspaceSourceRoots         []string
	WorkspaceExcludedRoots       []string
	TaskWorkspaceRoot            string
	DurableJournalPath           string
	DurableJournalInitialize     *bool
	DeliveryJournalSetAsideID    string
	DeliveryStreamID             string
	DeliveryIncarnationID        string
	DeliveryHarnessGeneration    uint64
	OpenCodePluginRuntime        *agentctltypes.OpenCodePluginRuntime
	ManagedRuntimeInstallContext *agentctltypes.ManagedRuntimeInstallContext
	LLMProxy                     *llmproxytypes.Intent
}

func cloneComparisonTargets(values map[string]models.ComparisonTarget) map[string]models.ComparisonTarget {
	if len(values) == 0 {
		return nil
	}
	cloned := make(map[string]models.ComparisonTarget, len(values))
	for key, value := range values {
		cloned[key] = value
	}
	return cloned
}

func cloneRemoteContributions(values map[string]models.RemoteContribution) map[string]models.RemoteContribution {
	if len(values) == 0 {
		return nil
	}
	cloned := make(map[string]models.RemoteContribution, len(values))
	for key, value := range values {
		cloned[key] = value
	}
	return cloned
}

func cloneContributionDestinations(values map[string]models.ContributionDestination) map[string]models.ContributionDestination {
	if len(values) == 0 {
		return nil
	}
	cloned := make(map[string]models.ContributionDestination, len(values))
	for key, value := range values {
		cloned[key] = value
	}
	return cloned
}

// ParseCommand splits a command string into arguments
func ParseCommand(cmd string) []string {
	return strings.Fields(cmd)
}

// ValidateCommandArgs rejects argv that cannot safely identify an executable.
func ValidateCommandArgs(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("agent command cannot be empty")
	}
	executable := strings.TrimSpace(args[0])
	if executable == "" || strings.HasPrefix(executable, "-") {
		return fmt.Errorf("agent command executable is invalid")
	}
	return nil
}

// CollectAgentEnv collects environment variables to pass to the agent.
// It filters out AGENTCTL_* variables and optionally merges additional env vars.
func CollectAgentEnv(additional map[string]string) []string {
	env, err := CollectAgentEnvWithError(additional)
	if err == nil {
		return env
	}
	// Legacy callers cannot surface an error. Preserve their filtered parent
	// environment rather than returning nil when an optional overlay is bad.
	return CollectAgentEnvWithoutAdditional()
}

func CollectAgentEnvWithoutAdditional() []string {
	env := make([]string, 0, len(os.Environ()))
	for _, value := range os.Environ() {
		if idx := strings.Index(value, "="); idx > 0 &&
			!strings.HasPrefix(value[:idx], "AGENTCTL_") && !isNpmEnvVar(value[:idx]) &&
			!launchwrapper.IsAgentDebugSetting(value[:idx]) {
			env = append(env, value)
		}
	}
	return env
}

// CollectAgentEnvWithError collects environment variables for an agent instance.
// It rejects malformed indexed Git configuration rather than changing Git's effective config.
func CollectAgentEnvWithError(additional map[string]string) ([]string, error) {
	return collectAgentEnvWithError(additional, false)
}

func collectAgentEnvWithError(additional map[string]string, instance bool) ([]string, error) {
	return collectAgentEnvWithPolicy(additional, instance, InstanceAgentEnvPolicy{})
}

// CollectDestinationAgentEnv returns the destination process environment
// without agentctl-owned, npm, or debug settings. It is captured once at
// instance creation so a policy switch can recompose from the destination
// instead of treating a previous managed overlay as destination input.
func CollectDestinationAgentEnv() []string {
	envMap := destinationEnvMap()
	env := make([]string, 0, len(envMap))
	for key, value := range envMap {
		env = append(env, key+"="+value)
	}
	return env
}

func destinationEnvMap() map[string]string {
	envMap := make(map[string]string)
	for _, e := range os.Environ() {
		if idx := strings.Index(e, "="); idx > 0 {
			key := e[:idx]
			if !strings.HasPrefix(key, "AGENTCTL_") && !isNpmEnvVar(key) &&
				!launchwrapper.IsAgentDebugSetting(key) {
				envMap[key] = e[idx+1:]
			}
		}
	}
	return envMap
}

func collectAgentEnvWithPolicy(additional map[string]string, instance bool, policy InstanceAgentEnvPolicy) ([]string, error) {
	additional = subproc.WithoutAutolaunchSessionBus(additional)
	envMap := destinationEnvMap()

	if instance {
		var err error
		envMap, err = withoutInheritedManagedGitAuthorization(envMap)
		if err != nil {
			return nil, err
		}
	}
	additional = applyInstanceAgentEnvAuthPolicy(envMap, additional, policy)

	// Merge additional env vars. Git's indexed configuration environment is a
	// single ordered protocol, so it must not be overlaid key by key.
	var err error
	envMap, err = gitconfigenv.Merge(envMap, additional)
	if err != nil {
		return nil, fmt.Errorf("compose indexed Git config: %w", err)
	}
	if envMap[githubauth.CredentialBrokerURLEnv] != "" || envMap[githubauth.CredentialScratchDeniedEnv] == "1" {
		if envMap[githubauth.CredentialCLIShimDirEnv] == "" && (envMap[githubauth.CredentialScratchDeniedEnv] == "1" || githubauth.HasScratchCLIScope(envMap)) {
			return nil, fmt.Errorf("managed workspace GitHub CLI is unavailable: restart agentctl")
		}
		ActivateManagedGitTools(
			envMap,
			envMap[githubauth.CredentialCLIShimDirEnv],
			envMap[githubauth.CredentialCLIBashEnvEnv],
		)
	}

	// Agent processes must never receive agentctl's ACP debug-log settings, not
	// even through an explicit per-instance override: a nested tool would write
	// its frames into the developer's real log directory.
	for key := range envMap {
		if launchwrapper.IsAgentDebugSetting(key) {
			delete(envMap, key)
		}
	}

	// Convert back to slice
	result := make([]string, 0, len(envMap))
	for k, v := range envMap {
		result = append(result, k+"="+v)
	}
	return result, nil
}

// ActivateManagedGitTools adds the installed GitHub CLI shims to an agent's
// executable path and wraps its Bash startup hook while preserving the parent.
func ActivateManagedGitTools(env map[string]string, shimDir, startupEnv string) {
	if shimDir != "" {
		env[githubauth.CredentialCLIShimDirEnv] = shimDir
		prependPathEntry(env, shimDir, runtime.GOOS == windowsOS)
	}
	if startupEnv == "" {
		return
	}
	env[githubauth.CredentialCLIBashEnvEnv] = startupEnv
	configureGitHubCLIStartupEnv(env)
}

// DeactivateManagedGitTools removes only PATH and Bash entries owned by the
// installed managed tools. An unrelated replacement hook remains untouched.
func DeactivateManagedGitTools(env map[string]string, shimDir, startupEnv string) {
	if shimDir != "" && env[githubauth.CredentialCLIShimDirEnv] == shimDir {
		removePathEntry(env, shimDir, runtime.GOOS == windowsOS)
	}
	if runtime.GOOS == windowsOS || startupEnv == "" || env[githubauth.CredentialCLIBashEnvEnv] != startupEnv {
		return
	}
	if !samePathEntry(env["BASH_ENV"], startupEnv, false) {
		return
	}
	if parentEnv := env[githubauth.CredentialParentBashEnv]; parentEnv != "" {
		env["BASH_ENV"] = parentEnv
	} else {
		delete(env, "BASH_ENV")
	}
}

func configureGitHubCLIStartupEnv(env map[string]string) {
	if runtime.GOOS == windowsOS {
		return
	}
	startupEnv := env[githubauth.CredentialCLIBashEnvEnv]
	if startupEnv == "" {
		return
	}
	parentEnv := env["BASH_ENV"]
	resolvedParentEnv := expandBashEnvParameters(parentEnv, env)
	if resolvedParentEnv != "" && filepath.Clean(resolvedParentEnv) != filepath.Clean(startupEnv) {
		env[githubauth.CredentialParentBashEnv] = resolvedParentEnv
	} else {
		delete(env, githubauth.CredentialParentBashEnv)
	}
	env["BASH_ENV"] = startupEnv
}

func expandBashEnvParameters(value string, env map[string]string) string {
	var expanded strings.Builder
	for index := 0; index < len(value); {
		dollarOffset := strings.IndexByte(value[index:], '$')
		if dollarOffset < 0 {
			expanded.WriteString(value[index:])
			break
		}
		dollar := index + dollarOffset
		expanded.WriteString(value[index:dollar])
		name, end, ok := bashEnvParameterAt(value, dollar)
		if !ok {
			expanded.WriteByte('$')
			index = dollar + 1
			continue
		}
		expanded.WriteString(env[name])
		index = end
	}
	return expanded.String()
}

func bashEnvParameterAt(value string, dollar int) (string, int, bool) {
	if dollar+1 >= len(value) {
		return "", 0, false
	}
	if value[dollar+1] == '{' {
		closeOffset := strings.IndexByte(value[dollar+2:], '}')
		if closeOffset < 0 {
			return "", 0, false
		}
		end := dollar + 2 + closeOffset
		name := value[dollar+2 : end]
		return name, end + 1, isBashEnvName(name)
	}
	end := dollar + 1
	for end < len(value) && isBashEnvNameByte(value[end], end == dollar+1) {
		end++
	}
	if end == dollar+1 {
		return "", 0, false
	}
	return value[dollar+1 : end], end, true
}

func isBashEnvName(name string) bool {
	for index := range len(name) {
		if !isBashEnvNameByte(name[index], index == 0) {
			return false
		}
	}
	return name != ""
}

func isBashEnvNameByte(value byte, first bool) bool {
	letter := value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z'
	return letter || value == '_' || !first && value >= '0' && value <= '9'
}

func prependPathEntry(env map[string]string, entry string, caseInsensitive bool) {
	if entry == "" {
		return
	}
	key := searchPathKey(env, caseInsensitive)
	cleanEntry := filepath.Clean(entry)
	parts := filepath.SplitList(env[key])
	filtered := make([]string, 0, len(parts)+1)
	filtered = append(filtered, entry)
	for _, part := range parts {
		if !samePathEntry(part, cleanEntry, caseInsensitive) {
			filtered = append(filtered, part)
		}
	}
	env[key] = strings.Join(filtered, string(os.PathListSeparator))
}

func removePathEntry(env map[string]string, entry string, caseInsensitive bool) {
	key := searchPathKey(env, caseInsensitive)
	if _, exists := env[key]; !exists {
		return
	}
	parts := filepath.SplitList(env[key])
	filtered := make([]string, 0, len(parts))
	for _, part := range parts {
		if !samePathEntry(part, entry, caseInsensitive) {
			filtered = append(filtered, part)
		}
	}
	env[key] = strings.Join(filtered, string(os.PathListSeparator))
}

func samePathEntry(left, right string, caseInsensitive bool) bool {
	left, right = filepath.Clean(left), filepath.Clean(right)
	if caseInsensitive {
		return strings.EqualFold(left, right)
	}
	return left == right
}

// searchPathKey returns the key env already carries the executable search path
// under. Windows inherits it as "Path" and matches variable names
// case-insensitively, so writing "PATH" leaves the inherited entry in place and
// adds a second variable holding only the shim directory. The agent is launched
// through `cmd /c`, which then resolves against that variable alone and dies
// with "'npx' is not recognized" — the shim dir is all it can see.
//
// Unix variable names are case-sensitive, so a "Path" there is a genuinely
// different variable and must not be mistaken for the search path; the fold is
// gated on caseInsensitive, matching how environmentValue in
// internal/tools/installer scopes the same lookup to Windows. The flag is a
// parameter rather than a runtime.GOOS read inside so the Windows branch stays
// testable on every runner. An exact "PATH" always wins, so a caller-supplied
// key still takes precedence over an inherited case variant.
func searchPathKey(env map[string]string, caseInsensitive bool) string {
	if _, ok := env[pathEnvKey]; ok {
		return pathEnvKey
	}
	if caseInsensitive {
		for key := range env {
			if strings.EqualFold(key, pathEnvKey) {
				return key
			}
		}
	}
	return pathEnvKey
}

func envBool(env []string, key string) bool {
	prefix := key + "="
	for _, entry := range env {
		value, ok := strings.CutPrefix(entry, prefix)
		if !ok {
			continue
		}
		return value == "1" || strings.EqualFold(value, "true") || strings.EqualFold(value, "yes")
	}
	return false
}

// isNpmEnvVar returns true if the key is an npm-related environment variable
// that should be filtered out to prevent warnings in npx commands.
func isNpmEnvVar(key string) bool {
	return strings.HasPrefix(key, "npm_config_") ||
		strings.HasPrefix(key, "npm_package_") ||
		strings.HasPrefix(key, "npm_lifecycle_") ||
		strings.HasPrefix(key, "npm_execpath") ||
		strings.HasPrefix(key, "npm_node_execpath")
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvWithFallback checks the primary key, then the fallback key, then returns defaultValue.
func getEnvWithFallback(primary, fallback, defaultValue string) string {
	if value := os.Getenv(primary); value != "" {
		return value
	}
	if value := os.Getenv(fallback); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if i, err := strconv.Atoi(value); err == nil {
			return i
		}
	}
	return defaultValue
}

func getEnvInt64(key string, defaultValue int64) int64 {
	if value := os.Getenv(key); value != "" {
		if i, err := strconv.ParseInt(value, 10, 64); err == nil {
			return i
		}
	}
	return defaultValue
}

func getEnvBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		return strings.ToLower(value) == "true" || value == "1"
	}
	return defaultValue
}

// getEnvDuration parses a duration value from an env var. Accepts any value
// time.ParseDuration accepts (e.g. "1h", "30m", "500ms"). "0" disables the
// feature. Invalid or missing values return defaultValue.
func getEnvDuration(key string, defaultValue time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	d, err := time.ParseDuration(value)
	if err != nil {
		return defaultValue
	}
	return d
}

// kandevMcpServerName is the name used for the local kandev MCP server.
const kandevMcpServerName = "kandev"

// injectKandevMcpServer prepends the local kandev MCP server to the list of MCP servers.
// This replaces any existing kandev server to avoid duplicates.
// The kandev MCP server provides tools like ask_user_question to the agent.
// Both HTTP and SSE variants are injected - agent capability filtering will select the
// appropriate one. HTTP is listed first so that when an agent advertises both transports
// the "first surviving entry wins" dedup keeps the HTTP entry (modern streamable MCP);
// SSE remains as a fallback for SSE-only agents.
func injectKandevMcpServer(servers []McpServerConfig, port int) []McpServerConfig {
	return injectKandevMcpServerAtHost(servers, port, "localhost")
}

func injectKandevMcpServerAtHost(servers []McpServerConfig, port int, host string) []McpServerConfig {
	result, _ := injectKandevMcpServerForInstance(servers, port, host, "", false)
	return result
}

func injectKandevMcpServerForInstance(servers []McpServerConfig, port int, host, instanceID string, scoped bool) ([]McpServerConfig, error) {
	sseURL, err := MCPServerURLForInstance(host, port, instanceID, scoped, "/sse")
	if err != nil {
		return nil, err
	}
	httpURL, err := MCPServerURLForInstance(host, port, instanceID, scoped, "/mcp")
	if err != nil {
		return nil, err
	}
	kandevMcpSse := McpServerConfig{
		Name: kandevMcpServerName,
		Type: "sse",
		URL:  sseURL,
	}
	kandevMcpHttp := McpServerConfig{
		Name: kandevMcpServerName,
		Type: "http",
		URL:  httpURL,
	}

	// Filter out any existing kandev server and prepend the local ones
	result := make([]McpServerConfig, 0, len(servers)+2)
	result = append(result, kandevMcpHttp, kandevMcpSse)
	for _, srv := range servers {
		if srv.Name != kandevMcpServerName {
			result = append(result, srv)
		}
	}
	return result, nil
}
