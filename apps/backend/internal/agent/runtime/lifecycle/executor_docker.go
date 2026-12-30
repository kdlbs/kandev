package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/containerd/errdefs"
	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/docker"
	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/agent/remoteauth"
	"github.com/kandev/kandev/internal/agent/runtime/activity"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/executors/authmode"
	"github.com/kandev/kandev/internal/task/models"
)

const dockerWorkspacePath = "/workspace"
const dockerStopContainerTimeout = 30 * time.Second
const dockerFallbackCleanupTimeout = dockerStopContainerTimeout + 5*time.Second

// getMetadataString retrieves a string value from metadata map.
func getMetadataString(metadata map[string]interface{}, key string) string {
	if metadata == nil {
		return ""
	}
	if v, ok := metadata[key].(string); ok {
		return v
	}
	return ""
}

// getMetadataStringMap extracts a map[string]string at key from metadata. The
// value may have been deserialized as map[string]interface{} (e.g. when the
// metadata round-tripped through JSON for a remote executor) or kept as a
// concrete map; both are handled. Returns nil when the key is absent or the
// value is not a string-keyed map of strings.
func getMetadataStringMap(metadata map[string]interface{}, key string) map[string]string {
	if metadata == nil {
		return nil
	}
	switch v := metadata[key].(type) {
	case map[string]string:
		if len(v) == 0 {
			return nil
		}
		return v
	case map[string]interface{}:
		if len(v) == 0 {
			return nil
		}
		out := make(map[string]string, len(v))
		for k, raw := range v {
			if s, ok := raw.(string); ok {
				out[k] = s
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	}
	return nil
}

// DockerExecutor implements Runtime for Docker-based agent execution.
// The Docker client is created lazily on first use (not at startup).
type DockerExecutor struct {
	cfg              config.DockerConfig
	kandevHomeDir    string
	logger           *logger.Logger
	agentctlResolver *AgentctlResolver

	// newClientFunc creates the Docker client. Defaults to docker.NewClient.
	// Override in tests to simulate failures.
	newClientFunc   func(config.DockerConfig, *logger.Logger) (*docker.Client, error)
	brokerPreflight func(context.Context, agentctlProcessClient, string, map[string]string) error

	// endpoints resolves container ports for the reconnect path. Nil means
	// the daemon shares the backend's network, so a published port is
	// directly dialable. A remote daemon supplies a forwarding resolver;
	// without it reconnect hands back the remote host's loopback, which the
	// backend cannot reach.
	endpoints containerEndpointResolver

	// beforeContainerStart re-delivers container inputs into a preserved
	// container about to be restarted for a reconnect. Nil when the inputs
	// are bind-mounted, which is every daemon that shares the backend's
	// filesystem. A remote daemon supplies one so a container preserved
	// across a backend upgrade does not resume on a stale helper.
	beforeContainerStart     func(ctx context.Context, containerID string) error
	validateReconnectStorage func(context.Context, *docker.Client, *ExecutorCreateRequest, *docker.ContainerInfo) error

	// Lazy-initialized on first use via ensureClient().
	// Uses mu + initialized instead of sync.Once so that transient Docker
	// daemon failures can be retried on subsequent calls.
	mu           sync.Mutex
	initialized  bool
	docker       *docker.Client
	containerMgr *ContainerManager
	activity     *activity.Coordinator
}

// NewDockerExecutor creates a new Docker runtime.
// The Docker client is NOT created here — it is initialized lazily
// when CreateInstance is called. kandevHomeDir is the resolved kandev root
// directory used to host per-container agent session dirs (the replacement
// for host home bind mounts that were leaking host state into containers).

func NewDockerExecutor(cfg config.DockerConfig, kandevHomeDir string, log *logger.Logger, resolvers ...*AgentctlResolver) *DockerExecutor {
	var resolver *AgentctlResolver
	if len(resolvers) > 0 {
		resolver = resolvers[0]
	}
	if resolver == nil {
		resolver = NewAgentctlResolver(log)
	}
	return &DockerExecutor{
		cfg:              cfg,
		kandevHomeDir:    kandevHomeDir,
		logger:           log.WithFields(zap.String("runtime", "docker")),
		agentctlResolver: resolver,
		newClientFunc:    docker.NewClient,
		brokerPreflight:  runBrokerReachabilityViaAgentctl,
	}
}

// ensureClient lazily creates the Docker client and ContainerManager.
// Unlike sync.Once, this retries on failure so transient Docker daemon
// unavailability doesn't permanently disable the executor.
func (r *DockerExecutor) ensureClient() (*docker.Client, *ContainerManager, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.initialized {
		return r.docker, r.containerMgr, nil
	}

	cli, err := r.newClientFunc(r.cfg, r.logger)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create docker client: %w", err)
	}
	cli.SetActivityCoordinator(r.activity)

	r.docker = cli
	r.containerMgr = NewContainerManager(cli, r.kandevHomeDir, r.logger, r.agentctlResolver)
	r.initialized = true

	return r.docker, r.containerMgr, nil
}

func (r *DockerExecutor) SetActivityCoordinator(coordinator *activity.Coordinator) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.activity = coordinator
	if r.docker != nil {
		r.docker.SetActivityCoordinator(coordinator)
	}
}

// Client returns the lazily-initialized Docker client, or nil if Docker is unavailable.
func (r *DockerExecutor) Client() *docker.Client {
	cli, _, _ := r.ensureClient()
	return cli
}

// ContainerMgr returns the lazily-initialized ContainerManager, or nil if Docker is unavailable.
func (r *DockerExecutor) ContainerMgr() *ContainerManager {
	_, cm, _ := r.ensureClient()
	return cm
}

func (r *DockerExecutor) Name() executor.Name {
	return executor.NameDocker
}

func (r *DockerExecutor) HealthCheck(_ context.Context) error {
	// No-op: Docker availability is checked lazily when CreateInstance is called.
	return nil
}

func (r *DockerExecutor) CreateInstance(ctx context.Context, req *ExecutorCreateRequest) (instance *ExecutorInstance, err error) {
	baseCtx := preparationContext(ctx)
	if err := validateAgentctlStartupConfig(req.AgentctlStartupConfig); err != nil {
		return nil, fmt.Errorf("invalid agentctl startup configuration: %w", err)
	}
	if _, err := validateRemoteContributions(req.RemoteContributions); err != nil {
		return nil, err
	}
	if _, err := validateContributionDestinations(req.ContributionDestinations); err != nil {
		return nil, err
	}
	if _, err := validateComparisonTargets(req.ComparisonTargets); err != nil {
		return nil, err
	}
	dockerClient, containerMgr, err := r.ensureClient()
	if err != nil {
		return nil, fmt.Errorf("docker unavailable: %w", err)
	}

	if req.OnProgress != nil {
		defer reportCreateInstanceProgress(req, &err)()
	}

	if reconnected, ok, reconnectErr := r.tryReconnect(baseCtx, dockerClient, req); reconnectErr != nil {
		return nil, reconnectErr
	} else if ok {
		return reconnected, nil
	}
	if req.WorkspaceReuseRequired {
		return nil, fmt.Errorf("%w: existing Docker workspace could not be attached", models.ErrWorkspaceReuseUnsafe)
	}

	if !executorOwnsAgentAuth(req) {
		if err := r.seedSessionDir(baseCtx, req); err != nil {
			return nil, fmt.Errorf("prepare agent session configuration: %w", err)
		}
	}

	containerCfg, err := r.buildContainerLaunchConfig(req)
	if err != nil {
		return nil, fmt.Errorf("build container launch config: %w", err)
	}
	if err := applyDevcontainer(baseCtx, dockerClient, req, &containerCfg); err != nil {
		return nil, err
	}
	if containerCfg.StateVolume != "" {
		if _, err := dockerClient.EnsureVolume(baseCtx, containerCfg.StateVolume, dockerStateVolumeLabels(req)); err != nil {
			return nil, fmt.Errorf("prepare durable session state volume: %w", err)
		}
		req.Metadata[MetadataKeyDockerStateVolume] = containerCfg.StateVolume
	}
	result, err := containerMgr.LaunchContainer(ctx, containerCfg)
	if err != nil {
		return nil, fmt.Errorf("failed to launch container: %w", err)
	}
	if err := r.deliverExecutorModeBundles(ctx, dockerClient, result.ContainerID, req); err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		_ = dockerClient.StopContainer(cleanupCtx, result.ContainerID, 10*time.Second)
		_ = dockerClient.RemoveContainer(cleanupCtx, result.ContainerID, true)
		cancel()
		return nil, err
	}

	containerIP, _ := dockerClient.GetContainerIP(baseCtx, result.ContainerID)
	r.logger.Info("docker instance created",
		zap.String("instance_id", req.InstanceID),
		zap.String("container_id", result.ContainerID),
		zap.String("container_ip", containerIP))

	return r.buildCreatedInstance(req, result, containerIP), nil
}

// RemoteHelperCacheMounts reports helper paths mounted by local Docker
// containers so the shared cache retains helpers needed by reconnectable work.
func (r *DockerExecutor) RemoteHelperCacheMounts(ctx context.Context) ([]string, error) {
	_, manager, err := r.ensureClient()
	if err != nil {
		return nil, err
	}
	if manager == nil {
		return nil, fmt.Errorf("docker container manager is unavailable")
	}
	containers, err := manager.ListManagedContainers(ctx)
	if err != nil {
		return nil, err
	}
	var mounts []string
	for _, containerInfo := range containers {
		mounts = append(mounts, containerInfo.Mounts...)
	}
	return mounts, nil
}

// reportCreateInstanceProgress wires the "Waiting for Docker container" step
// into the caller's OnProgress callback. The returned closure must run after
// CreateInstance finishes (deferred) so it sees the final err state.
func reportCreateInstanceProgress(req *ExecutorCreateRequest, errPtr *error) func() {
	step := beginStep("Waiting for Docker container")
	reportProgress(req.OnProgress, step, 0, 1)
	return func() {
		if *errPtr != nil {
			completeStepError(&step, (*errPtr).Error())
		} else {
			completeStepSuccess(&step)
		}
		reportProgress(req.OnProgress, step, 0, 1)
	}
}

// tryReconnect returns (instance, true, nil) if the request points at an
// existing container that's healthy enough to resume; otherwise
// (nil, false, nil) and the caller falls back to provisioning a fresh
// container. A blocked journal owner is an error: launching a fresh container
// would abandon the retained workspace.
func (r *DockerExecutor) tryReconnect(ctx context.Context, dockerClient *docker.Client, req *ExecutorCreateRequest) (*ExecutorInstance, bool, error) {
	if req.PreviousExecutionID == "" && strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyContainerID)) == "" {
		return nil, false, nil
	}
	reconnected, reconnectErr := r.reconnectToContainer(ctx, dockerClient, req)
	if reconnectErr == nil {
		return reconnected, true, nil
	}
	if errors.Is(reconnectErr, errReconnectOwnerBlocked) {
		return nil, false, reconnectErr
	}
	if req.StateLayout == string(models.TaskSessionStateLayoutDurableStateV1) {
		if err := r.replacePinnedDockerContainer(ctx, dockerClient, req, reconnectErr); err != nil {
			return nil, false, err
		}
		return nil, false, nil
	}
	r.logger.Info("could not reconnect to existing container",
		zap.String("previous_execution_id", req.PreviousExecutionID),
		zap.Error(reconnectErr))
	return nil, false, nil
}

func (r *DockerExecutor) replacePinnedDockerContainer(
	ctx context.Context,
	dockerClient *docker.Client,
	req *ExecutorCreateRequest,
	reconnectErr error,
) error {
	if !durableStateVolumeAvailable(ctx, dockerClient, req) {
		return fmt.Errorf("pinned durable session state is unavailable on the retained Docker compute: %w", reconnectErr)
	}
	if containerRef, refErr := resolveReconnectContainerRef(req); refErr == nil && containerRef != "" {
		if stopErr := dockerClient.StopContainer(ctx, containerRef, dockerStopContainerTimeout); stopErr != nil {
			return fmt.Errorf("stop retained Docker container before pinned-state replacement: %w", stopErr)
		}
	}
	r.logger.Info("retained Docker container is unavailable; launching a fresh container on the pinned state volume",
		zap.String("previous_execution_id", req.PreviousExecutionID), zap.Error(reconnectErr))
	return nil
}

// seedSessionDir copies the agent's auth files and selected configuration
// bundles into the per-container session dir. Replaces the older pattern of
// bind-mounting the host's whole ~/.<agent>, which leaked absolute host
// paths into agent state DBs and broke resume on codex.
func (r *DockerExecutor) seedSessionDir(ctx context.Context, req *ExecutorCreateRequest) error {
	if req.AgentConfig == nil || r.kandevHomeDir == "" {
		return nil
	}
	instanceRoot := InstanceSessionRoot(r.kandevHomeDir, req.InstanceID)
	selectedBundles := selectedPortableConfigBundleIDs(req.Metadata)
	skipAuth := req.StateLayout == string(models.TaskSessionStateLayoutDurableStateV1) ||
		suppressDirectProviderCredentials(req)
	var authFileMethods []remoteauth.Method
	if !skipAuth {
		methods, err := managedAuthFileMethods(
			req.AgentConfig,
			executorAgentAuthMode(req),
			executorAgentAuthModeExplicit(req),
			req.ExecutorProfileResolved,
			req.ExecutorProfileConfig,
			req.Metadata,
		)
		if err != nil {
			return fmt.Errorf("resolve selected agent credentials: %w", err)
		}
		authFileMethods = methods
	}
	if err := seedAgentSessionDir(
		ctx,
		req.AgentConfig,
		instanceRoot,
		r.logger,
		selectedBundles,
		authFileMethods,
		func(warnings []PortableConfigWarning) {
			reportPortableConfigWarnings(req.OnProgress, warnings)
		},
	); err != nil {
		r.logger.Warn("failed to seed agent session dir (continuing)",
			zap.String("instance_id", req.InstanceID),
			zap.String("agent_id", req.AgentConfig.ID()),
			zap.Error(err))
	}
	return nil
}

func (r *DockerExecutor) buildContainerLaunchConfig(req *ExecutorCreateRequest) (ContainerConfig, error) {
	return buildDockerContainerConfig(req, string(models.ExecutorTypeLocalDocker))
}

func (r *DockerExecutor) buildCreatedInstance(req *ExecutorCreateRequest, result *LaunchResult, containerIP string) *ExecutorInstance {
	metadata := map[string]interface{}{
		MetadataKeyIsRemote: true,
	}
	if volume := getMetadataString(req.Metadata, MetadataKeyDockerStateVolume); volume != "" {
		metadata[MetadataKeyDockerStateVolume] = volume
	}
	if layout := getMetadataString(req.Metadata, MetadataKeyAgentStateLayout); layout != "" {
		metadata[MetadataKeyAgentStateLayout] = layout
	}
	if dir := getMetadataString(req.Metadata, MetadataKeyAgentStateDir); dir != "" {
		metadata[MetadataKeyAgentStateDir] = dir
	}
	if worktreeID := getMetadataString(req.Metadata, MetadataKeyWorktreeID); worktreeID != "" {
		metadata["worktree_id"] = worktreeID
		metadata["worktree_path"] = dockerWorkspacePath
		metadata["worktree_branch"] = getMetadataString(req.Metadata, MetadataKeyWorktreeBranch)
	}
	return &ExecutorInstance{
		InstanceID:     req.InstanceID,
		TaskID:         req.TaskID,
		SessionID:      req.SessionID,
		RuntimeName:    r.Name(),
		Client:         result.Client,
		ContainerID:    result.ContainerID,
		ContainerIP:    containerIP,
		WorkspacePath:  dockerWorkspacePath,
		Metadata:       metadata,
		AuthToken:      result.AuthToken,
		BootstrapNonce: result.BootstrapNonce,
	}
}

const defaultAgentHomePath = "/root"

// deliverExecutorModeBundles keeps explicitly selected non-auth portable
// bundles in executor mode without restoring the managed auth session mount.
func (r *DockerExecutor) deliverExecutorModeBundles(
	ctx context.Context,
	dockerClient *docker.Client,
	containerID string,
	req *ExecutorCreateRequest,
) error {
	if !executorOwnsAgentAuth(req) || req.AgentConfig == nil || dockerClient == nil {
		return nil
	}
	selected := selectedPortableConfigBundleIDs(req.Metadata)
	if len(selected) == 0 {
		return nil
	}
	target := req.AgentConfig.Runtime().SessionConfig.SessionDirTarget
	home := defaultAgentHomePath
	if target != "" {
		resolved, err := containerHomeForSession(req.AgentConfig, target)
		if err != nil {
			return fmt.Errorf("resolve portable bundle destination: %w", err)
		}
		home = resolved
	}
	up := newTarFileUploader()
	warnings := UploadPortableConfigBundles(ctx, up, req.AgentConfig, selected, home, r.logger)
	reportPortableConfigWarnings(req.OnProgress, warnings)
	if err := up.Err(); err != nil {
		return fmt.Errorf("build portable bundle archive: %w", err)
	}
	if up.IsEmpty() {
		return nil
	}
	if err := dockerClient.CopyToContainer(ctx, containerID, "/", up.Archive()); err != nil {
		return fmt.Errorf("deliver portable bundles: %w", err)
	}
	return nil
}

func (r *DockerExecutor) validateRetainedDockerAuthMode(info *docker.ContainerInfo, req *ExecutorCreateRequest) error {
	current := string(executorAgentAuthMode(req))
	if current == "" || info == nil {
		return nil
	}
	recorded := info.Labels["kandev.agent_auth_mode"]
	if recorded != "" && recorded != current {
		return fmt.Errorf("%w: retained Docker container was created under the %s authentication mode and cannot move to %s",
			models.ErrWorkspaceReuseUnsafe, recorded, current)
	}
	if recorded == "" && current == string(authmode.Executor) && r.hasManagedSessionMount(info) {
		return fmt.Errorf("%w: retained Docker container has a managed authentication mount and cannot switch to executor mode",
			models.ErrWorkspaceReuseUnsafe)
	}
	return nil
}

func (r *DockerExecutor) hasManagedSessionMount(info *docker.ContainerInfo) bool {
	root := AgentSessionsRoot(r.kandevHomeDir)
	if root == "" {
		return false
	}
	for _, source := range info.Mounts {
		rel, err := filepath.Rel(root, filepath.Clean(source))
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// reconnectToContainer attempts to reconnect to an existing Docker container
// from a previous execution. Returns the reconnected instance if successful.
func (r *DockerExecutor) reconnectToContainer(ctx context.Context, dockerClient *docker.Client, req *ExecutorCreateRequest) (*ExecutorInstance, error) {
	containerRef, err := resolveReconnectContainerRef(req)
	if err != nil {
		return nil, err
	}
	if retained, inspectErr := dockerClient.GetContainerInfo(ctx, containerRef); inspectErr == nil {
		if err := r.validateRetainedDockerAuthMode(retained, req); err != nil {
			return nil, err
		}
		if r.validateReconnectStorage != nil {
			if err := r.validateReconnectStorage(ctx, dockerClient, req, retained); err != nil {
				return nil, fmt.Errorf("%w: %w", errReconnectOwnerBlocked, err)
			}
			containerRef = retained.ID
		}
	} else if r.validateReconnectStorage != nil && !errdefs.IsNotFound(inspectErr) {
		return nil, fmt.Errorf("%w: inspect retained container before reconnect: %w", errReconnectOwnerBlocked, inspectErr)
	}
	info, containerIP, err := r.ensureContainerRunning(ctx, dockerClient, containerRef)
	if err != nil {
		return nil, err
	}
	if err := r.validateRetainedDockerAuthMode(info, req); err != nil {
		return nil, err
	}
	if err := verifyReconnectedDurableState(ctx, dockerClient, info, req); err != nil {
		return nil, err
	}

	if err := prepareLocalDockerReconnectJournal(ctx, dockerClient, req, info.ID); err != nil {
		return nil, fmt.Errorf("%w: %w", errReconnectOwnerBlocked, err)
	}

	conn, err := r.bringupAgentctl(ctx, dockerClient, info.ID, containerIP, req)
	if err != nil {
		return nil, err
	}

	instanceID := conn.instanceID
	if instanceID == "" {
		instanceID = req.InstanceID
	}
	client := agentctl.NewClient(conn.instanceHost, conn.instancePort, r.logger,
		agentctl.WithExecutionID(instanceID),
		agentctl.WithSessionID(req.SessionID),
		agentctl.WithAuthToken(conn.authToken),
		agentctl.WithBuiltinMCPScopedRoutes(conn.scopedMCPRoutes))

	r.logger.Info("reconnected to existing docker container",
		zap.String("container_ref", containerRef),
		zap.String("container_id", info.ID),
		zap.String("container_ip", containerIP),
		zap.String("instance_host", conn.instanceHost),
		zap.Int("instance_port", conn.instancePort),
		zap.String("requested_instance_id", req.InstanceID),
		zap.String("agentctl_instance_id", instanceID),
		zap.Bool("reusing_process", conn.reusingProcess))

	refreshedAuthToken := ""
	if conn.authToken != "" && conn.authToken != req.AuthToken {
		refreshedAuthToken = conn.authToken
	}
	createdAgentctlInstanceID := ""
	if conn.createdInstance {
		createdAgentctlInstanceID = conn.instanceID
	}
	metadata := map[string]interface{}{
		MetadataKeyIsRemote:                       true,
		MetadataKeyContainerID:                    info.ID,
		MetadataKeyReuseExistingProcess:           conn.reusingProcess,
		MetadataKeyRemoteDockerAgentctlInstanceID: instanceID,
		MetadataKeyDockerStateVolume:              getMetadataString(req.Metadata, MetadataKeyDockerStateVolume),
		MetadataKeyAgentStateLayout:               getMetadataString(req.Metadata, MetadataKeyAgentStateLayout),
	}
	copyDockerJournalMetadata(metadata, req)
	return &ExecutorInstance{
		InstanceID:                req.InstanceID,
		TaskID:                    req.TaskID,
		SessionID:                 req.SessionID,
		RuntimeName:               r.Name(),
		Client:                    client,
		ContainerID:               info.ID,
		ContainerIP:               containerIP,
		WorkspacePath:             dockerWorkspacePath,
		ReusedWorkspace:           true,
		Metadata:                  metadata,
		AuthToken:                 refreshedAuthToken,
		ControlAuthToken:          conn.authToken,
		CreatedAgentctlInstanceID: createdAgentctlInstanceID,
	}, nil
}

// ensureContainerRunning inspects containerRef, starts it if it's stopped,
// re-inspects, and returns the live container info and IP. Errors out if the
// container can't be brought to a running state — the caller can't reconnect
// to a container that isn't alive.
func (r *DockerExecutor) ensureContainerRunning(ctx context.Context, dockerClient *docker.Client, containerRef string) (*docker.ContainerInfo, string, error) {
	info, err := dockerClient.GetContainerInfo(ctx, containerRef)
	if err != nil {
		return nil, "", fmt.Errorf("failed to inspect container %s: %w", containerRef, err)
	}
	if shouldStartExistingDockerContainer(info.State) {
		r.logger.Info("starting stopped docker container for reconnect",
			zap.String("container_id", info.ID),
			zap.String("state", info.State))
		if r.beforeContainerStart != nil {
			if err := r.beforeContainerStart(ctx, info.ID); err != nil {
				return nil, "", fmt.Errorf("failed to prepare container %s for restart: %w", info.ID, err)
			}
		}
		if err := dockerClient.StartContainer(ctx, info.ID); err != nil {
			return nil, "", fmt.Errorf("failed to start container %s: %w", info.ID, err)
		}
		info, err = dockerClient.GetContainerInfo(ctx, info.ID)
		if err != nil {
			return nil, "", fmt.Errorf("failed to inspect started container %s: %w", containerRef, err)
		}
	}
	if info.State != containerStateRunning {
		return nil, "", fmt.Errorf("container %s is %s, not %s", containerRef, info.State, containerStateRunning)
	}
	containerIP, err := dockerClient.GetContainerIP(ctx, info.ID)
	if err != nil {
		return nil, "", fmt.Errorf("failed to get IP for container %s: %w", info.ID, err)
	}
	return info, containerIP, nil
}

// reconnectAgentctlConn captures the resolved endpoint state needed by the
// caller after agentctl has been brought up: the instance-level host:port for
// the user-facing client, the auth token in effect (which may have been
// refreshed via re-handshake), and whether the agent subprocess is reusable.
type reconnectAgentctlConn struct {
	// instanceID is the agentctl instance that actually owns the endpoint. It
	// can differ from the requested execution ID when a live same-session
	// owner is adopted.
	instanceID      string
	instanceHost    string
	instancePort    int
	authToken       string
	reusingProcess  bool
	scopedMCPRoutes bool
	// createdInstance is affirmative evidence that this attempt created the
	// helper. It is never derived from reusingProcess or container reuse.
	createdInstance bool
}

type reconnectControlClient interface {
	GetInstance(context.Context, string) (*agentctl.InstanceInfo, error)
	DeleteInstance(context.Context, string) error
	CreateInstance(context.Context, *agentctl.CreateInstanceRequest) (*agentctl.CreateInstanceResponse, error)
}

// bringupAgentctl health-checks agentctl on the container, finds (or creates)
// the agent instance, transparently re-handshakes on a 401, and returns the
// resolved instance endpoint for the user-facing client.
func (r *DockerExecutor) bringupAgentctl(ctx context.Context, dockerClient *docker.Client, containerID, containerIP string, req *ExecutorCreateRequest) (reconnectAgentctlConn, error) {
	controlHost, controlPort, err := r.resolveEndpoint(ctx, dockerClient, containerID, AgentCtlPort, containerIP)
	if err != nil {
		return reconnectAgentctlConn{}, err
	}
	ctl := agentctl.NewControlClient(controlHost, controlPort, r.logger,
		agentctl.WithControlAuthToken(req.AuthToken))
	if err := r.waitForAgentctlHealth(ctx, ctl); err != nil {
		return reconnectAgentctlConn{}, fmt.Errorf("agentctl not healthy in container %s: %w", containerID, err)
	}

	authToken := req.AuthToken
	instanceID := reconnectInstanceID(req, req.PreviousExecutionID)
	instancePort, reusingProcess, actualInstanceID, scopedMCPRoutes, createdInstance, err := r.findExistingInstance(ctx, dockerClient, ctl, req, containerID, containerIP, instanceID, authToken)
	if err != nil && req.BootstrapNonce != "" && isAgentctlAuthError(err) {
		var handshakeErr error
		authToken, handshakeErr = ctl.Handshake(ctx, req.BootstrapNonce)
		if handshakeErr != nil {
			return reconnectAgentctlConn{}, fmt.Errorf("agentctl auth failed and re-handshake failed in container %s: %w", containerID, handshakeErr)
		}
		instancePort, reusingProcess, actualInstanceID, scopedMCPRoutes, createdInstance, err = r.findExistingInstance(ctx, dockerClient, ctl, req, containerID, containerIP, instanceID, authToken)
	}
	if err != nil {
		return reconnectAgentctlConn{}, fmt.Errorf("failed to find instance in container %s: %w", containerID, err)
	}
	instanceHost, resolvedInstancePort, err := r.resolveEndpoint(ctx, dockerClient, containerID, instancePort, containerIP)
	if err != nil {
		return reconnectAgentctlConn{}, err
	}
	if actualInstanceID == "" {
		actualInstanceID = instanceID
	}
	return reconnectAgentctlConn{
		instanceID:      actualInstanceID,
		instanceHost:    instanceHost,
		instancePort:    resolvedInstancePort,
		authToken:       authToken,
		reusingProcess:  reusingProcess,
		scopedMCPRoutes: scopedMCPRoutes,
		createdInstance: createdInstance,
	}, nil
}

var errContainerEndpointResolution = errors.New("container endpoint resolution failed")

// resolveEndpoint routes reconnect endpoint lookups through the configured
// resolver. Local Docker retains its container-IP fallback; a configured
// remote resolver must surface failures because its container IP is not
// reachable from the backend.
func (r *DockerExecutor) resolveEndpoint(
	ctx context.Context, dockerClient hostPortLookup, containerID string, containerPort int, containerIP string,
) (string, int, error) {
	if r.endpoints == nil {
		host, port := resolveDockerEndpoint(ctx, dockerClient, containerID, containerPort, containerIP, r.logger)
		return host, port, nil
	}
	host, port, err := r.endpoints.Resolve(ctx, containerID, containerPort, containerIP)
	if err != nil {
		r.logger.Warn("failed to resolve container endpoint on reconnect",
			zap.String("container_id", containerID),
			zap.Int("container_port", containerPort),
			zap.Error(err))
		return "", 0, fmt.Errorf("%w: %w", errContainerEndpointResolution, err)
	}
	return host, port, nil
}

func reconnectInstanceID(req *ExecutorCreateRequest, previousExecutionID string) string {
	if req != nil && strings.TrimSpace(req.InstanceID) != "" {
		return req.InstanceID
	}
	return previousExecutionID
}

func resolveReconnectContainerRef(req *ExecutorCreateRequest) (string, error) {
	if req == nil {
		return "", fmt.Errorf("executor create request is nil")
	}
	if containerID := strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyContainerID)); containerID != "" {
		return containerID, nil
	}
	prevID := req.PreviousExecutionID
	if len(prevID) < 8 {
		return "", fmt.Errorf("previous execution ID too short: %s", prevID)
	}
	return fmt.Sprintf("kandev-agent-%s", prevID[:8]), nil
}

func shouldStartExistingDockerContainer(state string) bool {
	switch state {
	case containerStateCreated, containerStateExited:
		return true
	default:
		return false
	}
}

func isAgentctlAuthError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "status 401") ||
		strings.Contains(msg, "health check failed: 401") ||
		strings.Contains(msg, "unauthorized") ||
		strings.Contains(msg, "auth token")
}

// findExistingInstance checks if a previous instance is still running in the container.
// Returns the instance port and whether the agent subprocess is also running.
func (r *DockerExecutor) findExistingInstance(
	ctx context.Context,
	dockerClient hostPortLookup,
	ctl reconnectControlClient,
	req *ExecutorCreateRequest,
	containerID string,
	containerIP string,
	requestedInstanceID string,
	authToken string,
) (port int, reusingProcess bool, instanceID string, scopedMCPRoutes bool, created bool, err error) {
	// Try to get the existing instance by its ID
	instance, err := ctl.GetInstance(ctx, requestedInstanceID)
	if err == nil && instance != nil && instance.Port > 0 {
		if hasManagedGitHubBrokerEnv(req.Env) {
			instanceHost, instancePort, resolveErr := r.resolveEndpoint(
				ctx, dockerClient, containerID, instance.Port, containerIP)
			if resolveErr != nil {
				return 0, false, "", false, false, resolveErr
			}
			client := agentctl.NewClient(instanceHost, instancePort, r.logger,
				agentctl.WithAuthToken(authToken))
			defer client.Close()
			if preflightErr := r.brokerPreflight(ctx, client, req.SessionID, req.Env); preflightErr != nil {
				return 0, false, "", false, false, fmt.Errorf("%w: broker preflight for retained container: %w", errReconnectOwnerBlocked, preflightErr)
			}
			if deleteErr := ctl.DeleteInstance(ctx, requestedInstanceID); deleteErr != nil {
				return 0, false, "", false, false, fmt.Errorf("%w: delete stale broker-backed instance: %w", errReconnectOwnerBlocked, deleteErr)
			}
			createdPort, createdReusing, createdID, createdScoped, createErr := createReconnectInstance(ctx, ctl, req, requestedInstanceID)
			if createErr != nil {
				return 0, false, "", false, false, fmt.Errorf("%w: %w", errReconnectOwnerBlocked, createErr)
			}
			return createdPort, createdReusing, createdID, createdScoped, true, nil
		}
		// Instance exists, check if agent subprocess is running
		instanceHost, instancePort, resolveErr := r.resolveEndpoint(ctx, dockerClient, containerID, instance.Port, containerIP)
		if resolveErr != nil {
			return 0, false, "", false, false, resolveErr
		}
		client := agentctl.NewClient(instanceHost, instancePort, r.logger,
			agentctl.WithAuthToken(authToken))
		status, statusErr := client.GetStatus(ctx)
		processRunning := statusErr == nil && status != nil && status.IsAgentRunning()
		return instance.Port, processRunning, instance.ID, instance.ScopedMCPRoutes, false, nil
	}
	if err != nil && isAgentctlAuthError(err) {
		return 0, false, "", false, false, err
	}
	if err != nil && !errors.Is(err, agentctl.ErrInstanceNotFound) {
		return 0, false, "", false, false, fmt.Errorf("inspect requested agent instance: %w", err)
	}

	// The requested execution is absent, but the previous same-session
	// instance may still own the journal. Reconcile that exact owner before
	// creating a replacement; otherwise the second open waits on the first
	// owner's bbolt lock until it times out.
	if req.PreviousExecutionID != "" || req.SessionID != "" {
		port, reusingProcess, actualInstanceID, scopedMCPRoutes, handled, reconcileErr := r.reconcilePreviousJournalOwner(
			ctx, dockerClient, ctl, req, containerID, containerIP,
			requestedInstanceID, req.PreviousExecutionID, authToken,
		)
		if reconcileErr != nil {
			return 0, false, "", false, false, fmt.Errorf("%w: %w", errReconnectOwnerBlocked, reconcileErr)
		}
		if handled {
			return port, reusingProcess, actualInstanceID, scopedMCPRoutes, false, nil
		}
	}

	// Instance not found — create a new instance in the existing container
	createdPort, createdReusing, createdID, createdScoped, createErr := createReconnectInstance(ctx, ctl, req, requestedInstanceID)
	if createErr != nil {
		// The container is already retained. A failed replacement open is a
		// blocked recovery, not a reason to launch a fresh container.
		return 0, false, "", false, false, fmt.Errorf("%w: %w", errReconnectOwnerBlocked, createErr)
	}
	return createdPort, createdReusing, createdID, createdScoped, true, nil
}

func createReconnectInstance(
	ctx context.Context,
	ctl reconnectControlClient,
	req *ExecutorCreateRequest,
	instanceID string,
) (int, bool, string, bool, error) {
	createReq := buildReconnectCreateInstanceRequest(req, instanceID)
	resp, createErr := ctl.CreateInstance(ctx, createReq)
	if createErr != nil {
		return 0, false, "", false, fmt.Errorf("failed to create new instance: %w", createErr)
	}
	return resp.Port, false, resp.ID, resp.ScopedMCPRoutes, nil
}

func buildReconnectCreateInstanceRequest(req *ExecutorCreateRequest, instanceID string) *agentctl.CreateInstanceRequest {
	agentType := ""
	disableAskQuestion := false
	assumeMcpSse := false
	assumeMcpHttp := false
	requiresProcessKill := false
	var stripEnv []string
	if req.AgentConfig != nil {
		agentType = req.AgentConfig.ID()
		disableAskQuestion = !agents.SupportsInteractiveMCPTools(req.AgentConfig)
		if rt := req.AgentConfig.Runtime(); rt != nil {
			assumeMcpSse = rt.AssumeMcpSse
			assumeMcpHttp = rt.AssumeMcpHttp
			requiresProcessKill = rt.RequiresProcessKill
			stripEnv = rt.StripEnv
		}
	}
	createReq := &agentctl.CreateInstanceRequest{
		ID:                    instanceID,
		ScopedMCPRoutes:       true,
		WorkspacePath:         dockerWorkspacePath,
		Protocol:              req.Protocol,
		CodexAppServerEnabled: req.CodexAppServerEnabled,
		AgentType:             agentType,
		Env:                   selectedCheckoutAgentEnv(req.Env, req.Metadata),
		AutoApprovePermissions: autoApprovePermissionsOverride(
			req.AutoApprovePermissions,
			req.AutoApprovePermissionsOverride,
		),
		AutoStart:                  false,
		McpServers:                 req.McpServers,
		McpProviders:               req.McpProviders,
		McpProfile:                 req.McpProfile,
		NamespacesMCPToolsByServer: namespacesMCPToolsByServerFromReq(req),
		SessionID:                  req.SessionID,
		TaskID:                     req.TaskID,
		WorkspaceID:                req.WorkspaceID,
		DisableAskQuestion:         disableAskQuestion,
		AssumeMcpSse:               assumeMcpSse,
		AssumeMcpHttp:              assumeMcpHttp,
		McpMode:                    req.McpMode,
		PromptSuggestions:          req.PromptSuggestions,
		CopilotNativeSessionEvents: req.CopilotNativeSessionEvents,
		SessionNotices:             req.SessionNotices,
		RequiresProcessKill:        requiresProcessKill,
		OfflineBudgetMinutes:       offlineBudgetFromMetadata(req.Metadata),
		StripEnv:                   stripEnv,
		ProviderGatewayAuth:        req.ProviderGatewayAuth,
		BaseBranches:               getMetadataStringMap(req.Metadata, MetadataKeyBaseBranches),
		RemoteContributions:        req.RemoteContributions,
		ContributionDestinations:   req.ContributionDestinations,
		ComparisonTargets:          req.ComparisonTargets,
		DeliveryStreamID:           req.DeliveryStreamID,
		DeliveryJournalSetAsideID:  req.DeliveryJournalSetAsideID,
		DeliveryIncarnationID:      req.DeliveryIncarnationID,
		DeliveryHarnessGeneration:  req.DeliveryHarnessGeneration,
		OpenCodePluginRuntime:      req.OpenCodePluginRuntime,
	}
	if req.DurableJournalOwnerID != "" && (req.ExecutorType != string(models.ExecutorTypeRemoteDocker) ||
		getMetadataString(req.Metadata, MetadataKeyDockerJournalVolume) != "") {
		if path, err := durableJournalContainerPath(req); err == nil {
			createReq.DurableJournalPath = path
			// A shared container may already exist before this session's first launch.
			createReq.DurableJournalInitialize = cloneBoolPointer(req.DurableJournalInitialize)
			if createReq.DurableJournalInitialize == nil {
				createReq.DurableJournalInitialize = boolPtr(req.SessionID != "" && req.SessionID == req.DurableJournalOwnerID &&
					req.PreviousExecutionID == "" && getMetadataString(req.Metadata, MetadataKeyDurableJournalPath) == "" &&
					getMetadataString(req.Metadata, MetadataKeyDeliveryRetention) == "")
			}
		}
	}
	applyAgentAuthPolicyToCreateRequest(createReq, req)
	return createReq
}

// healthChecker is the narrow interface waitForAgentctlHealth needs from the
// agentctl control client. *agentctl.ControlClient satisfies it; tests can
// stub it without spinning up an HTTP server.
type healthChecker interface {
	Health(ctx context.Context) error
}

const (
	agentctlHealthMaxRetries = 240
	agentctlHealthRetryDelay = 500 * time.Millisecond
)

func (r *DockerExecutor) waitForAgentctlHealth(ctx context.Context, ctl healthChecker) error {
	return waitForAgentctlHealthWith(ctx, ctl, agentctlHealthMaxRetries, agentctlHealthRetryDelay)
}

// waitForAgentctlHealthWith is the parameterised body — exposed for tests so
// they can drive the retry loop without a 2-minute wait. The production path
// always calls it with the package constants.
func waitForAgentctlHealthWith(ctx context.Context, ctl healthChecker, maxRetries int, retryDelay time.Duration) error {
	var lastErr error
	for i := 0; i < maxRetries; i++ {
		if err := ctl.Health(ctx); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if i+1 < maxRetries {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(retryDelay):
			}
		}
	}

	if lastErr != nil {
		return fmt.Errorf("agentctl not healthy after %s: %w",
			time.Duration(maxRetries)*retryDelay, lastErr)
	}
	return fmt.Errorf("agentctl not healthy after %s",
		time.Duration(maxRetries)*retryDelay)
}

// hostPortLookup is the narrow interface resolveDockerEndpoint needs from the
// docker client. *docker.Client satisfies it; tests can stub it without
// having to spin up a docker daemon.
type hostPortLookup interface {
	GetContainerHostPort(ctx context.Context, containerID string, containerPort int) (string, int, error)
}

func resolveDockerEndpoint(
	ctx context.Context,
	dockerClient hostPortLookup,
	containerID string,
	containerPort int,
	fallbackHost string,
	log *logger.Logger,
) (string, int) {
	host, port, err := dockerClient.GetContainerHostPort(ctx, containerID, containerPort)
	if err == nil {
		return host, port
	}
	log.Warn("failed to resolve published Docker port, falling back to container IP",
		zap.String("container_id", containerID),
		zap.Int("container_port", containerPort),
		zap.String("fallback_host", fallbackHost),
		zap.Error(err))
	return fallbackHost, containerPort
}

func (r *DockerExecutor) StopInstance(ctx context.Context, instance *ExecutorInstance, force bool) error {
	if instance == nil {
		return nil
	}

	if instance.StopReason == stopReasonWorkspacePromotion {
		return r.stopWorkspaceHelper(ctx, instance)
	}

	// On destructive stop reasons (task/session deleted/archived), clean up
	// the kandev-managed per-container session dir so we don't leak GBs of
	// agent state on disk. Plain stops and stale execution cleanup preserve the
	// dir because a resume may re-attach to the same container and its bind
	// mounts.
	teardownContainer := shouldTeardownDockerContainer(instance.StopReason)
	if shouldRunSessionScopedCleanup(instance.StopReason) && r.kandevHomeDir != "" && instance.InstanceID != "" {
		CleanupAgentSessionDir(InstanceSessionRoot(r.kandevHomeDir, instance.InstanceID), r.logger)
	}

	if instance.ContainerID == "" {
		if removesOwnedTaskState(instance.StopReason) {
			client, _, err := r.ensureClient()
			if err != nil {
				r.logger.Warn("skipping durable state volume cleanup: docker unavailable",
					zap.String("instance_id", instance.InstanceID), zap.Error(err))
			} else {
				return cleanupDurableStateVolume(ctx, client, instance, r.logger)
			}
		}
		return nil // No container to stop
	}

	// Plain "stop the agent" runs (e.g. user clicks Stop, then later wants to
	// resume) must not stop the Docker container after agentctl stopped cleanly.
	// The container holds the cloned workspace and agentctl process for fast
	// resume; destructive lifecycle events or failed agentctl stops should tear
	// it down.
	if !force && !instance.AgentStopFailed && !teardownContainer {
		r.logger.Info("preserving docker container after agent stop",
			zap.String("container_id", instance.ContainerID),
			zap.String("instance_id", instance.InstanceID),
			zap.String("stop_reason", instance.StopReason))
		return nil
	}

	dockerClient, containerMgr, err := r.ensureClient()
	if err != nil {
		return fmt.Errorf("docker unavailable: %w", err)
	}

	cleanupCtx, cancel := dockerCleanupContext(ctx, instance.AgentStopFailed)
	defer cancel()

	if instance.StopReason == stopReasonExecutorPolicy {
		return dockerClient.StopContainer(cleanupCtx, instance.ContainerID, dockerStopContainerTimeout)
	}
	if force {
		if killErr := dockerClient.KillContainer(cleanupCtx, instance.ContainerID, "SIGKILL"); killErr != nil {
			r.logger.Warn("failed to kill docker container before forced removal",
				zap.String("container_id", instance.ContainerID),
				zap.Error(killErr))
		}
		if removeErr := dockerClient.RemoveContainer(cleanupCtx, instance.ContainerID, true); removeErr != nil {
			return fmt.Errorf("failed to remove container after kill: %w", removeErr)
		}
		return cleanupDurableStateVolume(cleanupCtx, dockerClient, instance, r.logger)
	}

	if shouldRunExecutorCleanup(instance.StopReason) {
		if err := containerMgr.StopContainer(cleanupCtx, instance.ContainerID, dockerStopContainerTimeout); err != nil {
			return fmt.Errorf("failed to stop and remove container: %w", err)
		}
		return cleanupDurableStateVolume(cleanupCtx, dockerClient, instance, r.logger)
	}

	// Stale execution cleanup deliberately stops but preserves the container.
	// A page refresh may still recover the durable task environment by starting
	// that same container; only destructive task/session lifecycle reasons own
	// removal. Failed-launch rollback uses the force branch above.
	if err := dockerClient.StopContainer(cleanupCtx, instance.ContainerID, dockerStopContainerTimeout); err != nil {
		return fmt.Errorf("failed to stop container: %w", err)
	}

	return nil
}

// shouldTeardownDockerContainer extends terminal cleanup with stale execution
// cleanup for Docker only. Stale cleanup must stop the old container before a
// retry/resume launch, but its per-instance session dir must remain available
// because the stopped container still references its bind mounts. Destructive
// task/session lifecycle reasons own removal; see shouldRunExecutorCleanup.
func shouldTeardownDockerContainer(reason string) bool {
	if shouldRunExecutorCleanup(reason) {
		return true
	}
	return strings.ToLower(strings.TrimSpace(reason)) == stopReasonStaleExecutionCleanup
}

func dockerCleanupContext(ctx context.Context, agentStopFailed bool) (context.Context, context.CancelFunc) {
	if agentStopFailed {
		return context.WithTimeout(context.WithoutCancel(ctx), dockerFallbackCleanupTimeout)
	}
	return ctx, func() {}
}

func (r *DockerExecutor) RecoverInstances(_ context.Context, _ []*models.ExecutorRunning) ([]*ExecutorInstance, error) {
	// No-op: Docker client is initialized lazily on first use.
	// If no session has used Docker yet, there's nothing to recover.
	// Running containers from a previous backend process will be detected
	// when the user navigates to that session (via EnsureWorkspaceExecutionForSession).
	return nil, nil
}

// Close closes the Docker client if it was initialized.
// Safe to call even if the client was never created.
func (r *DockerExecutor) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.docker != nil {
		err := r.docker.Close()
		r.docker = nil
		r.containerMgr = nil
		r.initialized = false
		return err
	}
	return nil
}

// GetInteractiveRunner returns nil for Docker runtime.
// Passthrough mode is not supported in Docker-based execution.
func (r *DockerExecutor) GetInteractiveRunner() *process.InteractiveRunner {
	return nil
}

func (r *DockerExecutor) RequiresCloneURL() bool          { return true }
func (r *DockerExecutor) ShouldApplyPreferredShell() bool { return false }
func (r *DockerExecutor) IsAlwaysResumable() bool         { return true }

// resolvePrepareScript builds the resolved prepare script using scriptengine.
// This script clones the repository inside the container.
//
// The kandev-managed feature-branch checkout is appended as an invariant
// postlude — older profiles that snapshot a then-current default lacked it,
// so simply updating DefaultPrepareScript wouldn't reach those users. The
// postlude runs after the user's prepare script and is idempotent.
func (r *DockerExecutor) resolvePrepareScript(req *ExecutorCreateRequest) (string, error) {
	return resolveDockerPrepareScript(req, string(models.ExecutorTypeLocalDocker))
}

func localCloneMountPath(metadata map[string]interface{}) string {
	return localPathFromCloneURL(getMetadataString(metadata, "repository_clone_url"))
}

func localPathFromCloneURL(raw string) string {
	if raw == "" {
		return ""
	}
	if filepath.IsAbs(raw) {
		return raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "file" {
		return ""
	}
	if parsed.Host != "" && parsed.Host != "localhost" {
		return ""
	}
	path, err := url.PathUnescape(parsed.Path)
	if err != nil || !filepath.IsAbs(path) {
		return ""
	}
	return path
}
