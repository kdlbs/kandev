// Package lifecycle manages agent instance lifecycles including tracking,
// state transitions, and cleanup.
package lifecycle

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/docker"
	"github.com/kandev/kandev/internal/agent/docker/seccomp"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/llmproxy"
	"github.com/kandev/kandev/internal/common/acpprovider"
	commonconfig "github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/executors/authmode"
	"github.com/kandev/kandev/internal/gitconfigenv"
	"github.com/kandev/kandev/internal/githubauth"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	dockerAgentctlInstancePortBase  = 41001
	dockerAgentctlInstancePortMax   = 41100
	boolStringTrue                  = "true"
	boolStringFalse                 = "false"
	boolStringOn                    = "on"
	boolStringOff                   = "off"
	e2eDockerScopeEnv               = "KANDEV_E2E_DOCKER_SCOPE"
	e2eDockerScopeLabel             = "kandev.e2e.run"
	gitHubCredentialHelperConfigKey = "credential.https://github.com.helper"
	remoteAgentctlExecutablePath    = "/usr/local/bin/agentctl"
	containerPrepareResultPath      = "/tmp/kandev-prepare-result"
)

// ContainerConfig holds configuration for launching a Docker container
const (
	defaultContainerAgentImage = "kandev/multi-agent"
	defaultContainerAgentTag   = "latest"
	defaultContainerWorkDir    = "/workspace"
)

// containerRuntimeConfig returns the agent runtime config for a container
// launch. Workspace-only setup and clean-check tasks have no agent profile, so
// they use the base multi-agent image with standard resource limits.
func containerRuntimeConfig(agentConfig agents.Agent) *agents.RuntimeConfig {
	if agentConfig != nil {
		if rt := agentConfig.Runtime(); rt != nil {
			return rt
		}
	}
	return &agents.RuntimeConfig{
		Image:          defaultContainerAgentImage,
		Tag:            defaultContainerAgentTag,
		WorkingDir:     defaultContainerWorkDir,
		ResourceLimits: agents.DefaultResourceLimits,
	}
}

type ContainerConfig struct {
	// CopilotNativeSessionEvents is the manager-resolved native-event opt-in.
	CopilotNativeSessionEvents bool
	SessionNotices             bool
	// ProviderGatewayAuth authenticates the ACP agent against an
	// OpenAI-compatible gateway right after initialize.
	ProviderGatewayAuth         *acpprovider.GatewayAuth
	LLMProxy                    *llmproxy.Intent
	AgentConfig                 agents.Agent
	AgentAuthMode               authmode.Mode
	AgentAuthModeExplicit       bool
	AgentProviderEnvKeys        []string
	AgentProviderEnvKeyPrefixes []string
	// ExecutorProfileConfig is the authorized executor profile config for this
	// launch. Remote Docker reads the portable configuration selection from it
	// instead of caller-writable task metadata.
	ExecutorProfileConfig map[string]string
	// ExecutorProfileResolved reports that ExecutorProfileConfig came from an
	// authorized executor profile.
	ExecutorProfileResolved        bool
	WorkspacePath                  string // If empty, workspace is not mounted (will clone inside container)
	TaskID                         string
	TaskTitle                      string
	WorkspaceID                    string
	TaskEnvironmentID              string
	TaskDescription                string
	Model                          string
	SessionID                      string
	ExecutorProfileID              string
	Credentials                    map[string]string
	AutoApprovePermissions         bool
	AutoApprovePermissionsOverride *bool
	ProfileInfo                    *AgentProfileInfo
	InstanceID                     string
	MainRepoGitDir                 string // Path to main repo's .git directory (for worktrees)
	McpServers                     []McpServerConfig
	McpMode                        string
	PromptSuggestions              bool
	McpProviders                   []string
	McpProfile                     *mcpprofile.Context
	PrepareScript                  string // Script to run inside container before agent starts (e.g., clone repo)
	RequiredStepsScript            string // Kandev-owned workspace and agent setup rerun after a prepare failure.
	PrepareResultPath              string // Private status file written by the entrypoint.
	AgentctlExecutable             string // Empty uses the mounted agentctl path.
	StatePrepareScript             string // Mandatory durable-state preparation, run as a separate checked stage.
	StateRequireExisting           bool   // Replacement must reopen an existing pinned session directory.
	ImageTagOverride               string // If set, replaces the agent runtime's default image (e.g. profile.config.image_tag)
	AllowUserNamespaces            bool   // If true, the container is launched with a relaxed seccomp profile and apparmor=unconfined.
	LocalClonePath                 string // Host path for file:// repository clone URLs; mounted read-only at the same path.
	BootstrapNonce                 string // one-time nonce for agentctl handshake (set internally)
	AgentctlStartupConfig          commonconfig.AgentctlStartupConfig
	Metadata                       map[string]interface{} // Optional metadata (e.g., office runtime dir)
	// BaseBranches maps RepositoryName → base branch ref; forwarded into
	// agentctl's CreateInstanceRequest so each WorkspaceTracker resolves
	// diff stats against the task-recorded base.
	BaseBranches                map[string]string
	RemoteContributions         map[string]models.RemoteContribution
	ContributionDestinations    map[string]models.ContributionDestination
	ComparisonTargets           map[string]models.ComparisonTarget
	DurableJournalHostPath      string
	DurableJournalContainerPath string
	DurableJournalInitialize    *bool
	// JournalVolume is the daemon-local named volume mounted at
	// durableJournalContainerRoot for new remote Docker owners.
	JournalVolume                string
	JournalVolumeRequireExisting bool
	// StateLayout is the session's pinned native state layout. StateVolume is
	// the daemon-owned volume mounted at the private session state root for
	// durable_state_v1.
	StateLayout               string
	StateVolume               string
	DurableStateKeepHashes    []string
	DurableStateKeepHashesFn  func(context.Context) ([]string, error)
	DeliveryStreamID          string
	DeliveryIncarnationID     string
	DeliveryHarnessGeneration uint64
	OpenCodePluginRuntime     *agentctltypes.OpenCodePluginRuntime
	// OnProgress streams preparation progress for this launch. The remote
	// runtime seeds container inputs during the launch rather than before it,
	// so its warnings reach the user through the launch's own callback rather
	// than a field on the shared container manager.
	OnProgress PrepareProgressCallback
	// Network is the resolved primary network for this launch. It is resolved
	// on the launch path rather than held on the manager, because one manager
	// serves every profile that reaches its daemon.
	Network            containerNetwork
	DockerMemoryBytes  int64
	DockerTmpSizeBytes int64
	DockerLogMaxSize   string
	DockerLogMaxFiles  string
}

func boolPtr(v bool) *bool {
	return &v
}

func cloneBoolPointer(value *bool) *bool {
	if value == nil {
		return nil
	}
	v := *value
	return &v
}

func autoApprovePermissionsOverride(enabled bool, override *bool) *bool {
	if override != nil {
		return override
	}
	if enabled {
		// Preserve compatibility for callers that still only set the legacy bool.
		return boolPtr(true)
	}
	return nil
}

func namespacesMCPToolsByServerFromAgent(agent agents.Agent) bool {
	if agent == nil {
		return false
	}
	rt := agent.Runtime()
	return rt != nil && rt.NamespacesMCPToolsByServer
}

// buildContainerCreateInstanceRequest builds the agentctl request for a fresh
// Docker instance, including the task and session identity used by MCP tools.
func buildContainerCreateInstanceRequest(
	config ContainerConfig,
	agentType string,
	disableAskQuestion, assumeMcpSse, assumeMcpHttp, requiresProcessKill bool,
	stripEnv []string,
) *agentctl.CreateInstanceRequest {
	return &agentctl.CreateInstanceRequest{
		ID:                    config.InstanceID,
		ScopedMCPRoutes:       true,
		WorkspacePath:         "/workspace",
		AgentCommand:          "",
		AgentType:             agentType,
		Protocol:              protocolForAgent(config.AgentConfig),
		CodexAppServerEnabled: codexAppServerEnabledForAgent(config.AgentConfig),
		Env:                   selectedCheckoutAgentEnv(config.Credentials, config.Metadata),
		AutoApprovePermissions: autoApprovePermissionsOverride(
			config.AutoApprovePermissions,
			config.AutoApprovePermissionsOverride,
		),
		AutoStart:                   false,
		McpServers:                  config.McpServers,
		SessionID:                   config.SessionID,
		TaskID:                      config.TaskID,
		WorkspaceID:                 config.WorkspaceID,
		DisableAskQuestion:          disableAskQuestion,
		AssumeMcpSse:                assumeMcpSse,
		AssumeMcpHttp:               assumeMcpHttp,
		McpMode:                     config.McpMode,
		PromptSuggestions:           config.PromptSuggestions,
		CopilotNativeSessionEvents:  config.CopilotNativeSessionEvents,
		SessionNotices:              config.SessionNotices,
		McpProviders:                config.McpProviders,
		McpProfile:                  config.McpProfile,
		NamespacesMCPToolsByServer:  namespacesMCPToolsByServerFromAgent(config.AgentConfig),
		RequiresProcessKill:         requiresProcessKill,
		OfflineBudgetMinutes:        offlineBudgetFromMetadata(config.Metadata),
		StripEnv:                    stripEnv,
		AgentAuthMode:               string(config.AgentAuthMode),
		AgentAuthModeExplicit:       config.AgentAuthModeExplicit,
		AgentProviderEnvKeys:        config.AgentProviderEnvKeys,
		AgentProviderEnvKeyPrefixes: config.AgentProviderEnvKeyPrefixes,
		ProviderGatewayAuth:         config.ProviderGatewayAuth,
		LLMProxy:                    config.LLMProxy,
		BaseBranches:                config.BaseBranches,
		RemoteContributions:         config.RemoteContributions,
		ContributionDestinations:    config.ContributionDestinations,
		ComparisonTargets:           config.ComparisonTargets,
		DurableJournalPath:          config.DurableJournalContainerPath,
		DurableJournalInitialize:    config.DurableJournalInitialize,
		DeliveryStreamID:            config.DeliveryStreamID,
		DeliveryIncarnationID:       config.DeliveryIncarnationID,
		DeliveryHarnessGeneration:   config.DeliveryHarnessGeneration,
		OpenCodePluginRuntime:       config.OpenCodePluginRuntime,
	}
}

// ContainerManager handles Docker container lifecycle operations
type ContainerManager struct {
	dockerClient   *docker.Client
	commandBuilder *CommandBuilder
	logger         *logger.Logger
	// kandevHomeDir is the resolved Kandev root dir, used to derive the
	// per-container agent session dirs that replace host home bind-mounts.
	// Empty means "fall back to legacy {home}/.<agent>" — production callers
	// always pass a non-empty value.
	kandevHomeDir string
	// resolveAgentctlBinary returns the host path to the Linux agentctl binary
	// that runs in the named image. Its context and progress callback are scoped
	// to the active launch.
	resolveAgentctlBinary func(ctx context.Context, imageName string, onProgress PrepareProgressCallback) (string, error)
	// resolveMockAgentBinary returns the host path to a linux/amd64 mock-agent
	// binary. When it returns "" without error, no mock-agent mount is added
	// (production case). Used by Docker E2E tests.
	resolveMockAgentBinary func() (string, error)
	// containerHostFiles resolves mount sources that live outside the image.
	// Nil means the local provider built from the resolvers above; a remote
	// daemon installs one that resolves on the remote host instead.
	containerHostFiles ContainerHostFiles
	// endpointResolver turns a container port into an address the backend can
	// dial. Nil means the local resolver; a remote daemon installs one that
	// forwards the remote host's published ports back to backend loopback.
	endpointResolver containerEndpointResolver
	// networkInspector reads a network's driver from the daemon this manager
	// talks to. Nil means the manager's own Docker client.
	networkInspector networkInspector
	// networkConn attaches a created container to its additional networks.
	// Nil means the manager's own Docker client.
	networkConn networkConnector
	// seedCreatedContainer delivers container inputs into a created container
	// before it is started. Nil for a daemon that shares the backend's
	// filesystem, where those inputs are bind-mounted instead.
	seedCreatedContainer func(ctx context.Context, containerID string, config ContainerConfig) error
}

// NewContainerManager creates a new ContainerManager. kandevHomeDir is the
// resolved Kandev root dir used to host per-container agent session dirs;
// pass "" only in legacy callers/tests that don't exercise the session-dir
// mount path.
func NewContainerManager(dockerClient *docker.Client, kandevHomeDir string, log *logger.Logger, resolvers ...*AgentctlResolver) *ContainerManager {
	var resolver *AgentctlResolver
	if len(resolvers) > 0 {
		resolver = resolvers[0]
	}
	if resolver == nil {
		resolver = NewAgentctlResolver(log)
	}
	mockResolver := NewMockAgentResolver(log)
	return &ContainerManager{
		dockerClient:   dockerClient,
		commandBuilder: NewCommandBuilder(),
		logger:         log.WithFields(zap.String("component", "container-manager")),
		kandevHomeDir:  kandevHomeDir,
		resolveAgentctlBinary: func(ctx context.Context, imageName string, onProgress PrepareProgressCallback) (string, error) {
			arch, err := dockerClient.ImageArchitecture(ctx, imageName)
			if err != nil {
				return "", err
			}
			return resolver.ResolveRemoteBinaryContext(ctx, containerHelperPlatform(arch), onProgress)
		},
		resolveMockAgentBinary: mockResolver.ResolveLinuxBinary,
	}
}

// containerHelperPlatform selects the agentctl helper for an image. The image
// decides, not the daemon, because an arm64 daemon can emulate an amd64 image.
// Every architecture without a helper of its own keeps the amd64 one.
func containerHelperPlatform(imageArch string) SSHRemotePlatform {
	platform := SSHRemotePlatform{GOOS: sshRemoteGOOSLinux, GOARCH: sshRemoteGOARCHAMD64}
	if imageArch == sshRemoteGOARCHARM64 {
		platform.GOARCH = sshRemoteGOARCHARM64
	}
	return platform
}

// fallbackHomeDir is the directory used when os.UserHomeDir() fails.
const fallbackHomeDir = "/tmp"

// homeDir returns the current user's home directory, falling back to /tmp.
func homeDir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return fallbackHomeDir
	}
	return h
}

// LaunchResult holds the result of a successful container launch.
type LaunchResult struct {
	ContainerID           string
	Client                *agentctl.Client
	AuthToken             string // auth token retrieved via handshake (for encrypted storage)
	BootstrapNonce        string // nonce injected into container env for future restart handshakes
	PrepareScriptExitCode *int
	PrepareScriptTimedOut bool
	PrepareScriptOutput   string
}

// LaunchContainer creates and starts a Docker container for an agent.
// It uses a bootstrap nonce to perform a secure handshake with agentctl:
// the nonce is passed via env var, agentctl generates its own token,
// and the backend retrieves it via POST /auth/handshake.
func (cm *ContainerManager) LaunchContainer(ctx context.Context, config ContainerConfig) (*LaunchResult, error) {
	baseCtx := preparationContext(ctx)
	launchCtx, launchCancel := withLaunchPhaseTimeout(baseCtx)
	defer launchCancel()

	// Generate bootstrap nonce (NOT the auth token — agentctl generates that)
	nonce, err := generateBootstrapNonce()
	if err != nil {
		return nil, fmt.Errorf("failed to generate bootstrap nonce: %w", err)
	}
	config.BootstrapNonce = nonce

	containerID, containerIP, controlHost, controlPort, err := cm.createAndStartContainer(launchCtx, config)
	if err != nil {
		return nil, err
	}

	// Create ControlClient (no auth token yet — handshake hasn't happened)
	ctl := agentctl.NewControlClient(controlHost, controlPort, cm.logger)

	// Wait for agentctl to be healthy
	if err := cm.waitForHealth(baseCtx, ctl); err != nil {
		cm.removeContainerBestEffort(containerID)
		return nil, fmt.Errorf("agentctl health check failed: %w", err)
	}

	// Perform handshake: nonce → token
	handshakeCtx, handshakeCancel := withLaunchPhaseTimeout(baseCtx)
	defer handshakeCancel()
	authToken, err := ctl.Handshake(handshakeCtx, nonce)
	if err != nil {
		cm.removeContainerBestEffort(containerID)
		return nil, fmt.Errorf("agentctl handshake failed: %w", err)
	}

	// Reconcile only after the private root is mounted and the control
	// credential is established. An incomplete keep set skips the sweep.
	if config.StateVolume != "" {
		if _, err := ctl.ReconcileDurableState(handshakeCtx, func(keepCtx context.Context) ([]string, error) {
			keep, complete := durableStateKeepSet(keepCtx, config.DurableStateKeepHashesFn, config.DurableStateKeepHashes)
			if !complete {
				return nil, fmt.Errorf("durable state keep set is incomplete")
			}
			return keep, nil
		}); err != nil {
			cm.logger.Warn("failed to reconcile durable session state",
				zap.String("container_id", containerID), zap.Error(err))
		}
	}

	// Create instance and client
	client, err := cm.createInstanceAndClient(handshakeCtx, ctl, config, containerID, containerIP)
	if err != nil {
		return nil, err
	}
	prepareExitCode, prepareTimedOut, prepareOutput, err := readContainerPrepareResult(handshakeCtx, client, config)
	if err != nil {
		cm.logger.Warn("container prepare result is unavailable",
			zap.String("container_id", containerID), zap.Error(err))
		reportDockerPrepareResultUnavailable(config.OnProgress)
	}

	cm.logger.Info("docker container launched with handshake auth",
		zap.String("container_id", containerID),
		zap.String("container_ip", containerIP),
		zap.String("instance_id", config.InstanceID))

	return &LaunchResult{
		ContainerID:           containerID,
		Client:                client,
		AuthToken:             authToken,
		BootstrapNonce:        nonce,
		PrepareScriptExitCode: prepareExitCode,
		PrepareScriptTimedOut: prepareTimedOut,
		PrepareScriptOutput:   prepareOutput,
	}, nil
}

func readContainerPrepareResult(ctx context.Context, client *agentctl.Client, config ContainerConfig) (*int, bool, string, error) {
	if strings.TrimSpace(config.PrepareScript) == "" {
		return nil, false, "", nil
	}
	path := strings.TrimSpace(config.PrepareResultPath)
	if path == "" {
		path = containerPrepareResultPath
	}
	output, err := runAgentctlCommand(ctx, agentctlCommandRequest{
		Client: client, SessionID: config.SessionID, Command: "cat " + shellQuote(path), Timeout: 5 * time.Second,
	})
	if err != nil {
		return nil, false, "", fmt.Errorf("read container prepare result")
	}
	status, rest, _ := strings.Cut(string(output), "\n")
	code, err := strconv.Atoi(strings.TrimSpace(status))
	if err != nil || code < 0 || code > 255 {
		return nil, false, "", fmt.Errorf("container prepare result is invalid")
	}
	timedOutText, detail, found := strings.Cut(rest, "\n")
	if !found || (timedOutText != "0" && timedOutText != "1") {
		return nil, false, "", fmt.Errorf("container prepare result is invalid")
	}
	return &code, timedOutText == "1", strings.TrimRight(detail, "\n"), nil
}

// createAndStartContainer builds, creates, and starts a Docker container.
func (cm *ContainerManager) createAndStartContainer(
	ctx context.Context, config ContainerConfig,
) (string, string, string, int, error) {
	if err := verifyPrimaryNetwork(ctx, cm.networks(), config.Network.Name); err != nil {
		cm.logger.Error("container network rejected",
			zap.String("network", config.Network.Name),
			zap.Error(err))
		return "", "", "", 0, err
	}
	cm.logger.Info("container network resolved",
		zap.String("primary_network", config.Network.Name),
		zap.Int("additional_networks", len(config.Network.Additional)))

	containerCfg, err := cm.buildContainerConfigWithContext(ctx, config)
	if err != nil {
		return "", "", "", 0, fmt.Errorf("failed to build container config: %w", err)
	}

	containerID, err := createSeedAndStart(ctx, cm.dockerClient, containerCfg, containerCreateHooks{
		attachNetworks: cm.attachNetworksHook(config),
		seed:           cm.seedCreatedContainerHook(config),
	}, cm.logger)
	if err != nil {
		return "", "", "", 0, err
	}

	containerIP, err := cm.dockerClient.GetContainerIPOn(ctx, containerID, config.Network.Name)
	if err != nil {
		cm.logger.Warn("failed to get container IP, trying localhost",
			zap.String("container_id", containerID), zap.Error(err))
		containerIP = "127.0.0.1"
	}

	controlHost, controlPort, err := cm.resolveContainerEndpoint(ctx, containerID, AgentCtlPort, containerIP)
	if err != nil {
		cm.removeContainerBestEffort(containerID)
		return "", "", "", 0, fmt.Errorf("failed to resolve agentctl control endpoint: %w", err)
	}
	return containerID, containerIP, controlHost, controlPort, nil
}

// createInstanceAndClient creates an agent instance in the container and returns the client.
func (cm *ContainerManager) createInstanceAndClient(
	ctx context.Context,
	ctl *agentctl.ControlClient,
	config ContainerConfig,
	containerID, containerIP string,
) (*agentctl.Client, error) {
	agentType := ""
	if config.AgentConfig != nil {
		agentType = config.AgentConfig.ID()
	}
	disableAskQuestion := !agents.SupportsInteractiveMCPTools(config.AgentConfig)
	assumeMcpSse := false
	assumeMcpHttp := false
	requiresProcessKill := false
	var stripEnv []string
	if config.AgentConfig != nil {
		if rt := config.AgentConfig.Runtime(); rt != nil {
			assumeMcpSse = rt.AssumeMcpSse
			assumeMcpHttp = rt.AssumeMcpHttp
			requiresProcessKill = rt.RequiresProcessKill
			stripEnv = rt.StripEnv
		}
	}

	createReq := buildContainerCreateInstanceRequest(
		config, agentType, disableAskQuestion, assumeMcpSse, assumeMcpHttp, requiresProcessKill, stripEnv,
	)

	resp, err := ctl.CreateInstance(ctx, createReq)
	if err != nil {
		cm.removeContainerBestEffort(containerID)
		return nil, fmt.Errorf("failed to create instance in container: %w", err)
	}

	instanceHost, instancePort, err := cm.resolveContainerEndpoint(ctx, containerID, resp.Port, containerIP)
	if err != nil {
		cm.removeContainerBestEffort(containerID)
		return nil, fmt.Errorf("failed to resolve agent instance endpoint: %w", err)
	}

	// ControlClient already has the auth token set via Handshake —
	// read it back for the per-instance Client.
	client := agentctl.NewClient(instanceHost, instancePort, cm.logger,
		agentctl.WithExecutionID(config.InstanceID),
		agentctl.WithSessionID(config.SessionID),
		agentctl.WithAuthToken(ctl.AuthToken()),
		agentctl.WithBuiltinMCPScopedRoutes(resp.ScopedMCPRoutes))

	return client, nil
}

// resolveContainerEndpoint returns an address the backend can dial for a
// container port.
//
// The error is propagated rather than absorbed into the fallback. The local
// resolver owns its own container-IP fallback and does not fail, so an error
// here means a remote endpoint that genuinely cannot be reached; substituting
// a container IP in that case hands back an address that hangs on first use.
func (cm *ContainerManager) resolveContainerEndpoint(ctx context.Context, containerID string, containerPort int, fallbackHost string) (string, int, error) {
	host, port, err := cm.endpoints().Resolve(ctx, containerID, containerPort, fallbackHost)
	if err != nil {
		cm.logger.Warn("failed to resolve container endpoint",
			zap.String("container_id", containerID),
			zap.Int("container_port", containerPort),
			zap.Error(err))
		return "", 0, err
	}
	return host, port, nil
}

// attachNetworksHook returns the additional-network attachment step for one
// launch, or nil when the launch configures none.
func (cm *ContainerManager) attachNetworksHook(config ContainerConfig) func(context.Context, string) error {
	if len(config.Network.Additional) == 0 {
		return nil
	}
	return func(ctx context.Context, containerID string) error {
		if err := attachAdditionalNetworks(ctx, cm.connector(), containerID, config.Network.Additional); err != nil {
			cm.logger.Error("failed to attach additional network",
				zap.String("container_id", containerID),
				zap.Error(err))
			return err
		}
		return nil
	}
}

// connector returns the manager's network connector, defaulting to its own
// Docker client.
func (cm *ContainerManager) connector() networkConnector {
	if cm.networkConn != nil {
		return cm.networkConn
	}
	return cm.dockerClient
}

// networks returns the manager's network inspector, defaulting to its own
// Docker client.
func (cm *ContainerManager) networks() networkInspector {
	if cm.networkInspector != nil {
		return cm.networkInspector
	}
	return cm.dockerClient
}

// endpoints returns the manager's resolver, defaulting to the local one built
// over its own Docker client.
func (cm *ContainerManager) endpoints() containerEndpointResolver {
	if cm.endpointResolver != nil {
		return cm.endpointResolver
	}
	return newLocalEndpointResolver(dockerPublishedPorts{client: cm.dockerClient})
}

// dockerPublishedPorts adapts the Docker client to containerPublishedPorts.
type dockerPublishedPorts struct {
	client *docker.Client
}

func (d dockerPublishedPorts) PublishedPort(ctx context.Context, containerID string, containerPort int) (string, int, error) {
	return d.client.GetContainerHostPort(ctx, containerID, containerPort)
}

// seedCreatedContainerHook binds the manager's configured seeder to one
// launch's configuration, or returns nil when no seeder is installed.
func (cm *ContainerManager) seedCreatedContainerHook(
	config ContainerConfig,
) func(context.Context, string) error {
	if cm.seedCreatedContainer == nil {
		return nil
	}
	return func(ctx context.Context, containerID string) error {
		return cm.seedCreatedContainer(ctx, containerID, config)
	}
}

func (cm *ContainerManager) removeContainerBestEffort(containerID string) {
	if containerID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := cm.dockerClient.RemoveContainer(ctx, containerID, true); err != nil {
		cm.logger.Warn("failed to remove container after launch failure",
			zap.String("container_id", containerID),
			zap.Error(err))
	}
}

// waitForHealth waits for agentctl to be healthy with retries.
// The budget covers the time it takes for the container's bootstrap to exec
// agentctl after the prepare script's own common setup timeout.
func (cm *ContainerManager) waitForHealth(ctx context.Context, ctl *agentctl.ControlClient) error {
	const retryDelay = 500 * time.Millisecond

	launchTimeout := constants.AgentLaunchTimeout
	healthCtx, cancel := withLaunchPhaseTimeout(preparationContext(ctx))
	defer cancel()

	var lastErr error
	for {
		if err := ctl.Health(healthCtx); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if healthCtx.Err() != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("agentctl not healthy after %s: %w", launchTimeout, lastErr)
		}

		timer := time.NewTimer(retryDelay)
		select {
		case <-healthCtx.Done():
			timer.Stop()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("agentctl not healthy after %s: %w", launchTimeout, lastErr)
		case <-timer.C:
		}
	}
}

// StopContainer stops and removes a Docker container
func (cm *ContainerManager) StopContainer(ctx context.Context, containerID string, timeout time.Duration) error {
	if containerID == "" {
		return nil
	}

	if err := cm.dockerClient.StopContainer(ctx, containerID, timeout); err != nil {
		cm.logger.Warn("failed to stop container gracefully, forcing removal",
			zap.String("container_id", containerID),
			zap.Error(err))
	}

	if err := cm.dockerClient.RemoveContainer(ctx, containerID, true); err != nil {
		return fmt.Errorf("failed to remove container: %w", err)
	}

	cm.logger.Info("container stopped and removed",
		zap.String("container_id", containerID))

	return nil
}

// buildContainerConfig builds the Docker container configuration
func (cm *ContainerManager) buildContainerConfig(config ContainerConfig) (docker.ContainerConfig, error) {
	return cm.buildContainerConfigWithContext(context.Background(), config)
}

func (cm *ContainerManager) buildContainerConfigWithContext(ctx context.Context, config ContainerConfig) (docker.ContainerConfig, error) {
	rt := containerRuntimeConfig(config.AgentConfig)

	// Build image name with tag. A profile-level image_tag override (e.g. a
	// custom Dockerfile built via the executor profile UI) takes precedence
	// over the agent's hardcoded runtime default.
	imageName := rt.Image
	if rt.Tag != "" {
		imageName = fmt.Sprintf("%s:%s", rt.Image, rt.Tag)
	}
	if config.ImageTagOverride != "" {
		imageName = config.ImageTagOverride
	}

	// We don't pre-build the agent CLI command here: agentctl receives it later
	// via its HTTP API (CreateInstance). The container only needs to launch
	// agentctl as its main process — see the Entrypoint setup below.

	// Two paths through here use different "workspace" strings:
	//   - Mount sources expand against the HOST workspace path (config.WorkspacePath
	//     when set, otherwise no host mount in clone-inside-container mode).
	//   - WorkingDir is an in-container path; it must always be the container-side
	//     mount target. Both modes converge on /workspace (the bind-mount target
	//     in host mode, the clone destination in clone-inside mode), so we hard-
	//     code it here. Without this distinction, host-bind setups would set
	//     WorkingDir to the host path, and Docker would happily start the
	//     container in an unrelated directory.
	const containerWorkspacePath = "/workspace"

	mounts, err := cm.buildContainerMounts(ctx, config, imageName)
	if err != nil {
		return docker.ContainerConfig{}, err
	}
	// Build environment variables
	env, err := cm.buildEnvVars(config)
	if err != nil {
		return docker.ContainerConfig{}, err
	}

	// Calculate resource limits
	memoryBytes := rt.ResourceLimits.MemoryMB * 1024 * 1024
	if config.DockerMemoryBytes > 0 {
		memoryBytes = config.DockerMemoryBytes
	}
	cpuQuota := int64(rt.ResourceLimits.CPUCores * 100000) // Docker CPU quota

	containerName := fmt.Sprintf("kandev-agent-%s", config.InstanceID[:8])
	if config.JournalVolume != "" {
		// Serialize replacements of a retained volume at the daemon. Two
		// separate containers must not concurrently mount it for writing.
		containerName = "kandev-agent-" + config.JournalVolume
	}

	// If a prepare script is provided, pass it as env var for the bootstrap to run
	if config.PrepareScript != "" {
		env = append(env, "KANDEV_PREPARE_SCRIPT="+config.PrepareScript)
	}
	if config.RequiredStepsScript != "" {
		env = append(env, "KANDEV_REQUIRED_STEPS_SCRIPT="+config.RequiredStepsScript)
	}
	if config.StatePrepareScript != "" {
		env = append(env, "KANDEV_DURABLE_STATE_SCRIPT="+config.StatePrepareScript)
	}
	if config.StateRequireExisting {
		env = append(env, "KANDEV_DURABLE_STATE_REQUIRE_EXISTING=1")
	}
	if selectedCheckoutIsPullRequest(config.Metadata) {
		env = append(env, selectedCheckoutMarker+"=1")
	}

	bootstrap := buildContainerEntrypoint(config)

	containerCfg := docker.ContainerConfig{
		Name:            containerName,
		Image:           imageName,
		Entrypoint:      bootstrap,
		Cmd:             nil,
		Env:             env,
		WorkingDir:      cm.expandMountSource(rt.WorkingDir, containerWorkspacePath),
		Mounts:          mounts,
		PortBindings:    dockerAgentctlPortBindings(),
		NetworkMode:     config.Network.Name,
		NetworkEndpoint: config.Network.endpointConfig(),
		// Give every agent container the host.docker.internal alias so a profile
		// whose OpenAI-compatible provider is a service on the developer's host
		// (loopback URLs are rewritten to this hostname) resolves on Linux too,
		// matching Docker Desktop. Requires Docker Engine 20.10+.
		ExtraHosts:     []string{acpprovider.DockerHostGatewayHost + ":host-gateway"},
		Memory:         memoryBytes,
		CPUQuota:       cpuQuota,
		Labels:         buildContainerLabels(imageName, config),
		AutoRemove:     false, // We manage cleanup ourselves
		TmpfsSizeBytes: config.DockerTmpSizeBytes,
		LogMaxSize:     config.DockerLogMaxSize,
		LogMaxFiles:    config.DockerLogMaxFiles,
	}
	if config.AllowUserNamespaces {
		securityOpt, err := securityOptsForUserNamespaces()
		if err != nil {
			return docker.ContainerConfig{}, err
		}
		containerCfg.SecurityOpt = securityOpt
	}
	return containerCfg, nil
}

func buildContainerLabels(imageName string, config ContainerConfig) map[string]string {
	labels := map[string]string{
		"kandev.managed":             boolStringTrue,
		"kandev.instance_id":         config.InstanceID,
		"kandev.task_id":             config.TaskID,
		"kandev.session_id":          config.SessionID,
		"kandev.task_environment_id": config.TaskEnvironmentID,
		"kandev.home_dir":            homeDir(),
		"com.kandev.image":           imageName,
		"kandev.agent_auth_mode":     string(config.AgentAuthMode),
	}
	if scope := os.Getenv(e2eDockerScopeEnv); scope != "" {
		labels[e2eDockerScopeLabel] = scope
	}
	if config.ExecutorProfileID != "" {
		labels["kandev.executor_profile_id"] = config.ExecutorProfileID
		labels["kandev.profile_id"] = config.ExecutorProfileID
	}
	if config.TaskTitle != "" {
		labels["kandev.task_title"] = config.TaskTitle
	}
	if config.ProfileInfo != nil && config.ProfileInfo.ProfileID != "" {
		labels["kandev.profile_id"] = config.ProfileInfo.ProfileID
	}
	return labels
}

// buildContainerEntrypoint starts agentctl; its HTTP API starts the agent command.
func buildContainerEntrypoint(config ContainerConfig) []string {
	return []string{"sh", "-c", containerEntrypointScript(config)}
}

func containerEntrypointScript(config ContainerConfig) string {
	resultPath := strings.TrimSpace(config.PrepareResultPath)
	if resultPath == "" {
		resultPath = containerPrepareResultPath
	}
	agentctlPath := strings.TrimSpace(config.AgentctlExecutable)
	if agentctlPath == "" {
		agentctlPath = remoteAgentctlExecutablePath
	}
	return `entrypoint_umask=$(umask)
` + containerBrokerBootstrapScript() + containerScriptRunnerBootstrap(resultPath) +
		containerPrepareScriptStage() + containerDurableStateStageScript() +
		containerSelectedCheckoutCredentialScript(config.Metadata) + containerAgentctlExecScript(agentctlPath)
}

func containerBrokerBootstrapScript() string {
	return `case "${KANDEV_GITHUB_CREDENTIAL_BROKER_URL:-}" in
  "")
    ;;
  *)
    case "${KANDEV_GITHUB_CREDENTIAL_LEASE:-}" in
      "")
        ;;
      *)
` + brokerReachabilityScript + `
  probe_rc=$?
  case "$probe_rc" in 0) ;; *) exit "$probe_rc" ;; esac
        ;;
    esac
    ;;
esac
`
}

func containerPrepareScriptStage() string {
	return `case "${KANDEV_PREPARE_SCRIPT:-}" in
  "") ;;
  *)
    run_kandev_script prepare
    prep_rc=$?
    case "$prep_rc" in
      0) ;;
      *)
        [ "$KANDEV_SCRIPT_STOP_CONFIRMED" = "1" ] || { echo "environment_script_not_stopped" >&2; exit 125; }
        echo "[kandev-bootstrap] prepare script failed (exit $prep_rc); running required steps" >&2
        [ -n "${KANDEV_REQUIRED_STEPS_SCRIPT:-}" ] || {
          echo "[kandev-bootstrap] required steps are missing" >&2
          exit 125
        }
        run_kandev_script required
        required_rc=$?
        case "$required_rc" in
          0) ;;
          *)
            [ "$KANDEV_SCRIPT_STOP_CONFIRMED" = "1" ] || { echo "environment_script_not_stopped" >&2; exit 125; }
            echo "[kandev-bootstrap] required steps failed (exit $required_rc)" >&2
            exit "$required_rc"
            ;;
        esac
        ;;
    esac
    ;;
esac
`
}

func containerDurableStateStageScript() string {
	return `case "${KANDEV_DURABLE_STATE_REQUIRED:-}" in
  1)
    [ -n "${KANDEV_DURABLE_STATE_SCRIPT:-}" ] || {
      echo "[kandev-bootstrap] durable state script is required" >&2
      exit 125
    }
    ;;
esac
case "${KANDEV_DURABLE_STATE_SCRIPT:-}" in
  "") ;;
  *)
    run_kandev_script durable
    state_rc=$?
    case "$state_rc" in
      0) ;;
      *)
        [ "$KANDEV_SCRIPT_STOP_CONFIRMED" = "1" ] || { echo "environment_script_not_stopped" >&2; exit 125; }
        echo "[kandev-bootstrap] durable state preparation failed (exit $state_rc); refusing to start the agent" >&2
        exit "$state_rc"
        ;;
    esac
    ;;
esac
`
}

func containerSelectedCheckoutCredentialScript(metadata map[string]interface{}) string {
	return `case "${` + selectedCheckoutMarker + `:-}" in
  1)
    ` + selectedCheckoutCredentialScrubScript(metadata) + `
    rm -f /run/kandev/auth.env 2>/dev/null || true
    ;;
esac
`
}

func containerAgentctlExecScript(agentctlPath string) string {
	return `case "${KANDEV_DURABLE_STATE_REQUIRED:-}" in
  1) umask 077 ;;
  *) umask "$entrypoint_umask" ;;
esac
exec ` + shellQuote(agentctlPath)
}

func containerScriptRunnerBootstrap(resultPath string) string {
	limit := strconv.Itoa(int(constants.SetupScriptTimeout / time.Second))
	requiredLimit := strconv.Itoa(int(requiredScriptTimeout / time.Second))
	return `run_kandev_script() {
  script_kind=$1
  KANDEV_SCRIPT_STOP_CONFIRMED=0
  KANDEV_SCRIPT_TIMED_OUT=0
  runner_dir=$(umask 077; mktemp -d /tmp/kandev-script.XXXXXX) || return 125
  (umask 077
    printf %s ` + shellQuote(scriptRunnerCommon) + ` >"$runner_dir/common.sh" || exit 1
    printf %s ` + shellQuote(scriptRunnerProgram) + ` >"$runner_dir/runner.sh" || exit 1
    printf %s ` + shellQuote(scriptRunnerConfirm) + ` >"$runner_dir/confirm.sh" || exit 1
    chmod 700 "$runner_dir/runner.sh" "$runner_dir/confirm.sh"
  ) || { rm -rf "$runner_dir"; return 125; }
  case "$script_kind" in
    prepare) (umask 077; : >"$runner_dir/output") || { rm -rf "$runner_dir"; return 125; } ;;
  esac
  case "$script_kind" in
    prepare) (umask "$entrypoint_umask"; sh "$runner_dir/runner.sh" "$runner_dir/state" ` + limit + ` sh -c 'eval "$KANDEV_PREPARE_SCRIPT"') >"$runner_dir/output" 2>&1 ;;
    required) (umask "$entrypoint_umask"; sh "$runner_dir/runner.sh" "$runner_dir/state" ` + requiredLimit + ` sh -c 'eval "$KANDEV_REQUIRED_STEPS_SCRIPT"') ;;
    durable) (umask "$entrypoint_umask"; sh "$runner_dir/runner.sh" "$runner_dir/state" ` + limit + ` sh -c 'eval "$KANDEV_DURABLE_STATE_SCRIPT"') ;;
    *) return 125 ;;
  esac
  script_rc=$?
  case "$script_rc" in
    0) ;;
    *)
      confirm_output=$(sh "$runner_dir/confirm.sh" "$runner_dir/state" 2>&1)
      confirm_rc=$?
      [ "$confirm_rc" -eq 0 ] || { echo "environment_script_not_stopped" >&2; return 125; }
` + containerScriptTimeoutMarkerCheck + `
      KANDEV_SCRIPT_STOP_CONFIRMED=1
      ;;
  esac
  case "$script_kind" in
    prepare)
      (umask 077
      mkdir -p "$(dirname ` + shellQuote(resultPath) + `)" || exit 1
      { printf '%s\n%s\n' "$script_rc" "$KANDEV_SCRIPT_TIMED_OUT"; tail -c 32768 "$runner_dir/output" 2>/dev/null || true; } >` + shellQuote(resultPath) + ` || exit 1
      chmod 600 ` + shellQuote(resultPath) + `
      ) || echo "[kandev-bootstrap] prepare result unavailable" >&2
      tail -c 32768 "$runner_dir/output" >&2 2>/dev/null || true
      ;;
  esac
  rm -rf "$runner_dir"
  return "$script_rc"
}
`
}

const containerScriptTimeoutMarkerCheck = `    printf '%s\n' "$confirm_output" | grep -Fx 'kandev-script-timeout' >/dev/null && KANDEV_SCRIPT_TIMED_OUT=1`

// buildAgentctlMounts mounts the agentctl helper that runs in the image. It
// returns no mount when the helper reaches the container another way.
func (cm *ContainerManager) buildAgentctlMounts(ctx context.Context, config ContainerConfig, imageName string) ([]docker.MountConfig, error) {
	var source string
	var err error
	if cm.containerHostFiles != nil {
		source, err = cm.containerHostFiles.AgentctlBinary()
	} else if cm.resolveAgentctlBinary != nil {
		onProgress := config.OnProgress
		if onProgress != nil {
			callback := onProgress
			onProgress = func(step PrepareStep, index, total int) {
				callback(step, index+1, total+1)
			}
		}
		source, err = cm.resolveAgentctlBinary(ctx, imageName, onProgress)
	}
	if err != nil || source == "" {
		return nil, err
	}
	return []docker.MountConfig{{Source: source, Target: remoteAgentctlExecutablePath, ReadOnly: true}}, nil
}

func (cm *ContainerManager) buildContainerMounts(ctx context.Context, config ContainerConfig, imageName string) ([]docker.MountConfig, error) {
	ag := config.AgentConfig
	rt := containerRuntimeConfig(ag)
	mounts, err := cm.expandMounts(rt.Mounts, config.WorkspacePath, ag, config.InstanceID, config.AgentAuthMode)
	if err != nil {
		return nil, err
	}
	if config.StateLayout == string(models.TaskSessionStateLayoutDurableStateV1) {
		sessionTarget := rt.SessionConfig.SessionDirTarget
		if sessionTarget != "" {
			filtered := mounts[:0]
			for _, mount := range mounts {
				if mount.Target == sessionTarget {
					continue
				}
				filtered = append(filtered, mount)
			}
			mounts = filtered
		}
	}
	if config.MainRepoGitDir != "" {
		mounts = append(mounts, docker.MountConfig{
			Source:   config.MainRepoGitDir,
			Target:   config.MainRepoGitDir,
			ReadOnly: false,
		})
		cm.logger.Debug("added main repo .git directory mount for worktree",
			zap.String("path", config.MainRepoGitDir))
	}
	if config.LocalClonePath != "" {
		mounts = append(mounts, docker.MountConfig{
			Source:   config.LocalClonePath,
			Target:   config.LocalClonePath,
			ReadOnly: true,
		})
		cm.logger.Debug("added local clone source mount",
			zap.String("path", config.LocalClonePath))
	}
	if config.DurableJournalHostPath != "" && config.DurableJournalContainerPath != "" {
		mounts = append(mounts, docker.MountConfig{
			Source:   filepath.Dir(config.DurableJournalHostPath),
			Target:   filepath.Dir(config.DurableJournalContainerPath),
			ReadOnly: false,
		})
	}
	if mount, ok := dockerJournalVolumeMount(config); ok {
		mounts = append(mounts, mount)
	}
	if config.StateVolume != "" {
		mounts = append(mounts, docker.MountConfig{
			Source:   config.StateVolume,
			Target:   agentStateSessionsRoot,
			Volume:   true,
			NoCopy:   true,
			ReadOnly: false,
		})
	}

	agentctlMounts, err := cm.buildAgentctlMounts(ctx, config, imageName)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve the agentctl helper: %w", err)
	}
	mounts = append(mounts, agentctlMounts...)

	mockPath, err := cm.hostFiles().MockAgentBinary()
	if err != nil {
		return nil, err
	}
	if mockPath != "" {
		mounts = append(mounts, docker.MountConfig{
			Source:   mockPath,
			Target:   "/usr/local/bin/mock-agent",
			ReadOnly: true,
		})
	}
	return mounts, nil
}

// securityOptsForUserNamespaces returns Docker SecurityOpt values that relax
// seccomp and AppArmor to allow user namespace creation by processes without
// CAP_SYS_ADMIN. An error is returned rather than swallowed: the operator
// explicitly opted the profile in, so silently launching a container without
// the relaxation would reproduce the exact bwrap failure the setting exists to
// fix, with no signal as to why.
func securityOptsForUserNamespaces() ([]string, error) {
	profileJSON, err := seccomp.UsernsProfileJSON()
	if err != nil {
		return nil, fmt.Errorf("build user namespace seccomp profile: %w", err)
	}
	return []string{
		"seccomp=" + profileJSON,
		"apparmor=unconfined",
	}, nil
}

// formatCoreutilsTimeout converts a Go duration to the single-unit format
// accepted by GNU timeout. time.Duration.String can emit compound values such
// as "10m0s", which GNU timeout rejects as an invalid interval.
func formatCoreutilsTimeout(timeout time.Duration) string {
	return strconv.FormatFloat(timeout.Seconds(), 'f', -1, 64) + "s"
}

func dockerAgentctlPortBindings() []docker.PortBindingConfig {
	bindings := make([]docker.PortBindingConfig, 0, 1+dockerAgentctlInstancePortMax-dockerAgentctlInstancePortBase+1)
	bindings = append(bindings, newDockerPortBinding(AgentCtlPort))
	for port := dockerAgentctlInstancePortBase; port <= dockerAgentctlInstancePortMax; port++ {
		bindings = append(bindings, newDockerPortBinding(port))
	}
	return bindings
}

func newDockerPortBinding(containerPort int) docker.PortBindingConfig {
	return docker.PortBindingConfig{
		ContainerPort: containerPort,
		HostIP:        "127.0.0.1",
		HostPort:      "0",
	}
}

// expandMounts expands mount templates with actual paths.
//
// Per-agent session dirs (SessionConfig.SessionDirTemplate) are mapped to a
// kandev-managed path under <kandev-home>/agent-sessions/<instance_id>/, NOT
// the user's host home. The seeder (SeedAgentSessionDir) selectively copies
// auth files from the host beforehand, so every agent gets a fresh, isolated
// session dir per launch — host state DBs and session caches that contain
// absolute host paths (e.g. codex's state.db) stay out of the container.
func (cm *ContainerManager) expandMounts(templates []agents.MountTemplate, workspacePath string, ag agents.Agent, instanceID string, agentAuthMode authmode.Mode) ([]docker.MountConfig, error) {
	mounts := make([]docker.MountConfig, 0, len(templates)+1) // +1 for potential session dir

	for _, mt := range templates {
		// Skip workspace mounts if no workspace path is provided
		if strings.Contains(mt.Source, "{workspace}") && workspacePath == "" {
			cm.logger.Debug("skipping workspace mount - no workspace path provided",
				zap.String("target", mt.Target))
			continue
		}

		source := cm.expandMountSource(mt.Source, workspacePath)
		mounts = append(mounts, docker.MountConfig{
			Source:   source,
			Target:   mt.Target,
			ReadOnly: mt.ReadOnly,
		})
	}

	// Add session directory mount from SessionConfig. Executor mode keeps the
	// image's own login store visible, so the managed session dir must not
	// shadow it. Workspace-only containers have no agent session to seed.
	if ag != nil {
		sessionDirSource, sessionDirTarget, err := cm.hostFiles().SessionDir(ag, instanceID)
		if err != nil {
			return nil, err
		}
		if agentAuthMode == authmode.Executor {
			sessionDirSource, sessionDirTarget = "", ""
		}
		if sessionDirSource != "" && sessionDirTarget != "" {
			mounts = append(mounts, docker.MountConfig{
				Source:   sessionDirSource,
				Target:   sessionDirTarget,
				ReadOnly: false,
			})
			cm.logger.Debug("added session directory mount",
				zap.String("source", sessionDirSource),
				zap.String("target", sessionDirTarget))
		}
	}

	return mounts, nil
}

// expandMountSource expands template variables in mount source paths.
// Only `{workspace}` is honoured here — agent session dirs that used to use
// `{home}/.<agent>` now route through the kandev-managed per-container
// session dir (see SessionDirHostPath), which keeps host state DBs out of
// the container. Production agents don't ship `{home}` in Mounts; codex_acp
// has a regression test asserting this.
func (cm *ContainerManager) expandMountSource(source, workspacePath string) string {
	return strings.ReplaceAll(source, "{workspace}", workspacePath)
}

// buildEnvVars builds environment variables for the container
func (cm *ContainerManager) buildEnvVars(config ContainerConfig) ([]string, error) {
	if err := validateAgentctlStartupConfig(config.AgentctlStartupConfig); err != nil {
		return nil, fmt.Errorf("invalid agentctl startup configuration: %w", err)
	}
	rt := containerRuntimeConfig(config.AgentConfig)
	env := make([]string, 0)

	// Add default env from agent config
	for k, v := range rt.Env {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}

	// Add standard kandev env vars
	env = append(env,
		fmt.Sprintf("KANDEV_TASK_ID=%s", config.TaskID),
		fmt.Sprintf("KANDEV_INSTANCE_ID=%s", config.InstanceID),
	)

	// Pass protocol to agentctl inside the container
	if rt.Protocol != "" {
		env = append(env, fmt.Sprintf("AGENTCTL_PROTOCOL=%s", rt.Protocol))
	}

	// Configure Git settings via environment
	// - Trust all directories (for mounted workspaces)
	// - URL rewriting: SSH → HTTPS for GitHub (enables token auth)
	// - Credential helper for GitHub HTTPS auth (uses GH_TOKEN env var)
	gitConfig := map[string]string{
		"GIT_CONFIG_COUNT":   "3",
		"GIT_CONFIG_KEY_0":   "safe.directory",
		"GIT_CONFIG_VALUE_0": "*",
		"GIT_CONFIG_KEY_1":   "url.https://github.com/.insteadOf",
		"GIT_CONFIG_VALUE_1": "git@github.com:",
		"GIT_CONFIG_KEY_2":   "url.https://github.com/.insteadOf",
		"GIT_CONFIG_VALUE_2": "ssh://git@github.com/",
	}

	// If GitHub token is provided, add credential helper
	// Use ${GH_TOKEN:-${GITHUB_TOKEN}} to support either env var being set
	if config.Credentials["GH_TOKEN"] != "" || config.Credentials["GITHUB_TOKEN"] != "" {
		gitConfig["GIT_CONFIG_COUNT"] = "4"
		gitConfig["GIT_CONFIG_KEY_3"] = gitHubCredentialHelperConfigKey
		gitConfig["GIT_CONFIG_VALUE_3"] = `!f() { echo "username=x-access-token"; echo "password=${GH_TOKEN:-${GITHUB_TOKEN}}"; }; f`
	}
	gitConfig, err := gitconfigenv.Merge(gitConfig, config.Credentials)
	if err != nil {
		return nil, fmt.Errorf("compose container Git config: %w", err)
	}
	gitConfigEntries, err := gitconfigenv.EnvironmentEntries(gitConfig)
	if err != nil {
		return nil, fmt.Errorf("serialize container Git config: %w", err)
	}
	env = append(env, gitConfigEntries...)

	// Inject credentials from the provided credentials map. A qualified
	// durable launch keeps provider keys out of the container config; the
	// authenticated agentctl configure path delivers them to the agent process.
	for k, v := range config.Credentials {
		if k == "GIT_CONFIG_COUNT" || strings.HasPrefix(k, "GIT_CONFIG_KEY_") ||
			strings.HasPrefix(k, "GIT_CONFIG_VALUE_") || k == githubauth.CredentialHelperPathEnv {
			continue
		}
		if config.StateLayout == string(models.TaskSessionStateLayoutDurableStateV1) && durableAgentCredentialEnvKey(k) {
			continue
		}
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}
	if hasManagedGitHubBrokerEnv(config.Credentials) {
		env = append(env, githubauth.CredentialHelperPathEnv+"="+remoteAgentctlExecutablePath)
	}

	// Add profile-specific label if available
	if config.ProfileInfo != nil && config.ProfileInfo.ProfileID != "" {
		env = append(env, fmt.Sprintf("KANDEV_AGENT_PROFILE_ID=%s", config.ProfileInfo.ProfileID))
	}

	env = append(env,
		fmt.Sprintf("AGENTCTL_PORT=%d", AgentCtlPort),
		fmt.Sprintf("AGENTCTL_INSTANCE_PORT_BASE=%d", dockerAgentctlInstancePortBase),
		fmt.Sprintf("AGENTCTL_INSTANCE_PORT_MAX=%d", dockerAgentctlInstancePortMax),
	)
	if config.StateLayout == string(models.TaskSessionStateLayoutDurableStateV1) {
		owner := config.TaskEnvironmentID
		if owner == "" {
			owner = config.TaskID
		}
		env = append(env,
			"AGENTCTL_DURABLE_STATE_ROOT="+agentStateSessionsRoot,
			"AGENTCTL_DURABLE_STATE_OWNER="+owner,
			"KANDEV_DURABLE_STATE_REQUIRED=1",
		)
	}

	// Inject bootstrap nonce for agentctl handshake (NOT the auth token)
	if config.BootstrapNonce != "" {
		env = append(env, "AGENTCTL_BOOTSTRAP_NONCE="+config.BootstrapNonce)
	}
	env = removeEnvKey(env, commonconfig.InternalAgentctlStartupConfigEnv)
	for key, value := range agentctlStartupEnvironment(config.AgentctlStartupConfig) {
		env = append(env, key+"="+value)
	}

	return env, nil
}

func durableAgentCredentialEnvKey(key string) bool {
	switch key {
	case "ANTHROPIC_API_KEY", "OPENAI_API_KEY", "CODEX_API_KEY",
		"COPILOT_GITHUB_TOKEN", "CURSOR_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN",
		"GEMINI_API_KEY", "GOOGLE_API_KEY", "OPENROUTER_API_KEY",
		"XAI_API_KEY", "META_API_KEY", "GROQ_API_KEY", "WINDSURF_API_KEY",
		"AUGMENT_SESSION_AUTH":
		return true
	default:
		return false
	}
}

func removeEnvKey(env []string, key string) []string {
	prefix := key + "="
	filtered := env[:0]
	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

// generateBootstrapNonce creates a cryptographically random 32-byte hex-encoded nonce.
func generateBootstrapNonce() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("failed to generate bootstrap nonce: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// ListManagedContainers returns all containers managed by kandev
func (cm *ContainerManager) ListManagedContainers(ctx context.Context) ([]docker.ContainerInfo, error) {
	labels := map[string]string{"kandev.managed": boolStringTrue}
	if scope := os.Getenv(e2eDockerScopeEnv); scope != "" {
		labels[e2eDockerScopeLabel] = scope
	}
	return cm.dockerClient.ListContainers(ctx, labels)
}

// GetContainerInfo returns information about a specific container
func (cm *ContainerManager) GetContainerInfo(ctx context.Context, containerID string) (*docker.ContainerInfo, error) {
	return cm.dockerClient.GetContainerInfo(ctx, containerID)
}

// RemoveContainer removes a container
func (cm *ContainerManager) RemoveContainer(ctx context.Context, containerID string, force bool) error {
	return cm.dockerClient.RemoveContainer(ctx, containerID, force)
}
