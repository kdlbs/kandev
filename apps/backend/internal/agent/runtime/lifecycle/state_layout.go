package lifecycle

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"path"
	"strings"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/docker"
	"github.com/kandev/kandev/internal/agent/kubernetes"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/models"
	pkgagent "github.com/kandev/kandev/pkg/agent"
	"go.uber.org/zap"
)

const (
	// MetadataKeyAgentStateLayout records the resolved layout on the runtime
	// row so recovery can explain the exact native state location.
	MetadataKeyAgentStateLayout = "agent_state_layout"
	// MetadataKeyAgentStateDir is the per-session agent state directory.
	MetadataKeyAgentStateDir = "agent_state_dir"
	// MetadataKeyDockerStateVolume names the environment-owned Docker volume
	// mounted at the private session state root.
	MetadataKeyDockerStateVolume = "docker_state_volume"
	// MetadataKeySpritesControlToken authenticates the Sprite controller
	// process started by the prepare script.
	MetadataKeySpritesControlToken = "sprites_control_token"
	// MetadataKeySpritesTokenSecret is the global secret reference for the
	// Sprites API token copied from the executor profile environment.
	MetadataKeySpritesTokenSecret = "env_secret_id_SPRITES_API_TOKEN"
	// MetadataKeySpritesAPIToken carries a literal profile token for an
	// in-memory destroy call when no secret reference is configured.
	MetadataKeySpritesAPIToken = "sprites_api_token"
	// MetadataKeySpritesTokenProfileFallback marks destroy credentials sourced
	// from the current profile rather than the metadata bound to the sandbox.
	MetadataKeySpritesTokenProfileFallback = "kandev_sprites_token_profile_fallback"
	// MetadataKeySpritesTokenProfileFallbackSecret carries a current profile
	// secret reference alongside an unavailable resource-bound secret.
	MetadataKeySpritesTokenProfileFallbackSecret = "sprites_token_profile_fallback_secret"
	// MetadataKeySpritesTokenProfileFallbackAPIToken carries a current profile
	// token alongside an unavailable resource-bound secret for immediate cleanup.
	MetadataKeySpritesTokenProfileFallbackAPIToken = "sprites_token_profile_fallback_api_token"
	// MetadataKeySSHStateRoot is the managed SSH task state root.
	MetadataKeySSHStateRoot = "ssh_state_root"

	agentStateSessionsRoot    = "/var/lib/kandev/sessions"
	durableStateProbeYes      = "yes"
	durableStateMissingMarker = "__KANDEV_MISSING__"
)

// resolveAndPersistStateLayout decides the session's native state location,
// validates an existing pin, and records a new one before any executor may
// create that state.
func resolveAndPersistStateLayout(ctx context.Context, req *ExecutorCreateRequest) error {
	if req == nil || req.AgentConfig == nil {
		return nil
	}
	if models.ExecutorType(req.ExecutorType) == models.ExecutorTypeKubernetes ||
		models.ExecutorType(req.ExecutorType) == models.ExecutorTypeSSH {
		// The executor resolves its platform/storage owner first, validates an
		// existing pin, and records a new pin from that evidence.
		return nil
	}
	layout, err := resolveStateLayout(req)
	if err != nil {
		return err
	}
	applyStateLayoutEnvironment(req, layout)
	if req.Metadata == nil {
		req.Metadata = map[string]interface{}{}
	}
	req.Metadata[MetadataKeyAgentStateLayout] = string(layout)
	if req.StateLayoutKnown && req.StateLayout != "" {
		if models.TaskSessionStateLayout(req.StateLayout) != layout &&
			models.TaskSessionStateLayout(req.StateLayout) == models.TaskSessionStateLayoutDurableStateV1 {
			return fmt.Errorf(
				"recorded durable state layout for session %s is incompatible with the current launch",
				req.SessionID,
			)
		}
		req.StateLayout = string(layout)
		return nil
	}
	if req.PersistStateLayout != nil && layout != "" {
		if err := req.PersistStateLayout(ctx, string(layout)); err != nil {
			return fmt.Errorf("record native session state layout: %w", err)
		}
	}
	req.StateLayout = string(layout)
	req.StateLayoutKnown = true
	return nil
}

func resolveStateLayout(req *ExecutorCreateRequest) (models.TaskSessionStateLayout, error) {
	recorded := models.TaskSessionStateLayout(req.StateLayout)
	if req.StateLayoutKnown {
		if recorded == "" {
			// An explicit empty value is a fresh row that has not needed
			// native state yet. It is unpinned, even when a previous runtime
			// row is still present from a failed or retried launch.
			return freshStateLayout(req), nil
		}
		if !recorded.Valid() {
			return "", fmt.Errorf("invalid recorded state layout %q", recorded)
		}
		if recorded == models.TaskSessionStateLayoutDurableStateV1 && !durableStateEligible(req) {
			return "", fmt.Errorf(
				"session %s is pinned to durable native state but the current credentials or runtime are not qualified",
				req.SessionID,
			)
		}
		return recorded, nil
	}

	// SQL NULL is a historical row from before per-session layout pinning.
	// It keeps its original native location even after runtime-row loss.
	return historicalStateLayout(req), nil
}

func freshStateLayout(req *ExecutorCreateRequest) models.TaskSessionStateLayout {
	if durableStateEligible(req) {
		return models.TaskSessionStateLayoutDurableStateV1
	}
	return models.TaskSessionStateLayoutEphemeralHomeOnly
}

func historicalLaunch(req *ExecutorCreateRequest) bool {
	return req.PreviousExecutionID != "" ||
		strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyContainerID)) != "" ||
		strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeySpriteName)) != ""
}

func historicalStateLayout(req *ExecutorCreateRequest) models.TaskSessionStateLayout {
	switch models.ExecutorType(req.ExecutorType) {
	case models.ExecutorTypeLocalDocker, models.ExecutorTypeRemoteDocker:
		return models.TaskSessionStateLayoutLegacyDockerHostDir
	case models.ExecutorTypeSSH, models.ExecutorTypeSprites:
		return models.TaskSessionStateLayoutLegacyHome
	case models.ExecutorTypeKubernetes:
		if getMetadataString(req.Metadata, MetadataKeyKubernetesAgentStatePolicy) ==
			string(agents.StatePolicyDurableStateRoot) {
			return models.TaskSessionStateLayoutDurableStateV1
		}
		return models.TaskSessionStateLayoutLegacyHome
	default:
		return models.TaskSessionStateLayoutEphemeralHomeOnly
	}
}

// durableStateLayoutActive reports whether the request has an active durable
// state layout and the destination does not own agent authentication.
func durableStateLayoutActive(req *ExecutorCreateRequest) bool {
	return req != nil &&
		req.StateLayout == string(models.TaskSessionStateLayoutDurableStateV1) &&
		!executorOwnsAgentAuth(req)
}

func durableStateEligible(req *ExecutorCreateRequest) bool {
	if req == nil || req.AgentConfig == nil || req.IsPassthrough {
		return false
	}
	// The destination owns agent authentication in executor mode. Relocating
	// native state would strand that login and shadow the host's own home.
	if executorOwnsAgentAuth(req) {
		return false
	}
	if !executorSupportsDurableStateLayout(models.ExecutorType(req.ExecutorType)) ||
		!durableStateStorageEligible(req) {
		return false
	}
	spec := agents.StateSpecFor(req.AgentConfig)
	return spec != nil && durableStateSpecEligible(req, spec)
}

// stateCredentialDelivery classifies the trusted credential route. A proxy
// intent is an independent delivery: only adapters with explicit qualification
// may use durable state, and the raw credential env vars are already stripped.
func stateCredentialDelivery(req *ExecutorCreateRequest, spec *agents.AgentStateSpec) (string, bool) {
	if req != nil && req.LLMProxy != nil {
		return proxyStateCredentialDelivery(req)
	}
	return spec.CredentialDelivery(req.Env, req.ProviderGatewayAuth != nil)
}

// proxyStateCredentialDelivery accepts only a typed intent that names the
// qualified adapter for the selected agent. Missing identity, a mismatched
// adapter, or an unqualified declaration fails closed.
func proxyStateCredentialDelivery(req *ExecutorCreateRequest) (string, bool) {
	if req == nil || req.LLMProxy == nil || req.AgentConfig == nil {
		return "", false
	}
	if req.LLMProxy.Adapter == "" {
		// A generic Core intent keeps its existing ephemeral state layout. The
		// typed adapter contract is required for new durable eligibility.
		return "", false
	}
	adapter := agents.ProxyAdapterFor(req.AgentConfig)
	if adapter == nil || adapter.ID != req.LLMProxy.Adapter || !adapter.AnyQualified() {
		return "", false
	}
	return agents.StateDeliveryLLMProxy, true
}

func hasCredentialConflict(env map[string]string, spec *agents.AgentStateSpec) bool {
	if spec == nil {
		return false
	}
	for _, key := range spec.ConflictingEnvVars {
		if strings.TrimSpace(env[key]) != "" {
			return true
		}
	}
	return false
}

func durableStateStorageEligible(req *ExecutorCreateRequest) bool {
	if models.ExecutorType(req.ExecutorType) != models.ExecutorTypeKubernetes {
		return true
	}
	layout := getMetadataString(req.Metadata, MetadataKeyKubernetesStorageLayout)
	if layout == "" {
		// A fresh managed-PVC environment selects split-v1 inside the
		// Kubernetes executor, after this resolver runs. Existing claims,
		// emptyDir, and recorded legacy layouts stay ephemeral.
		return getMetadataString(req.Metadata, MetadataKeyKubernetesWorkspaceMode) ==
			string(kubernetes.WorkspaceModeManagedPVC)
	}
	return layout == string(kubernetes.StorageLayoutSplitV1)
}

func durableStateSpecEligible(req *ExecutorCreateRequest, spec *agents.AgentStateSpec) bool {
	variant, ok := spec.RuntimeVariantFor(string(req.ManagedRuntimeFamily))
	if !spec.AnyRuntimeQualified() || !ok || !variant.Qualified || variant.MinRuntimeVersion == "" ||
		spec.StateSubdir == "" || spec.StateEnvVar == "" || !agentRunsDurableStateProtocol(req) {
		return false
	}
	if hasCredentialConflict(req.Env, spec) {
		return false
	}
	delivery, ok := stateCredentialDelivery(req, spec)
	if !ok || !spec.DurableSafe(delivery) {
		return false
	}
	if kubernetesAgentUsesFileCredential(req) || kubernetesAgentHasBinaryOverride(req, spec) ||
		!kubernetesAgentStateRuntimeQualified(req, spec) {
		return false
	}
	return !kubernetesAgentStateEnvOverridden(req, spec, containerAgentStateDir(req.SessionID, spec))
}

func executorSupportsDurableStateLayout(executorType models.ExecutorType) bool {
	switch executorType {
	case models.ExecutorTypeKubernetes,
		models.ExecutorTypeLocalDocker,
		models.ExecutorTypeRemoteDocker,
		models.ExecutorTypeSSH,
		models.ExecutorTypeSprites:
		return true
	default:
		return false
	}
}

func agentRunsDurableStateProtocol(req *ExecutorCreateRequest) bool {
	protocol := req.Protocol
	if protocol == "" && req.AgentConfig != nil {
		if runtimeConfig := req.AgentConfig.Runtime(); runtimeConfig != nil {
			protocol = string(runtimeConfig.Protocol)
		}
	}
	return protocol == string(pkgagent.ProtocolACP) ||
		protocol == string(pkgagent.ProtocolCodexAppServer)
}

// applyStateLayoutEnvironment sets the durable state directory for executors
// whose state root is known before launch. SSH resolves its remote home per
// host and sets the variable inside its own create path.
func applyStateLayoutEnvironment(req *ExecutorCreateRequest, layout models.TaskSessionStateLayout) {
	if req == nil || layout != models.TaskSessionStateLayoutDurableStateV1 || req.AgentConfig == nil ||
		executorOwnsAgentAuth(req) {
		return
	}
	spec := agents.StateSpecFor(req.AgentConfig)
	if spec == nil {
		return
	}
	dir := containerAgentStateDir(req.SessionID, spec)
	req.Metadata[MetadataKeyAgentStateDir] = dir
	switch models.ExecutorType(req.ExecutorType) {
	case models.ExecutorTypeLocalDocker, models.ExecutorTypeRemoteDocker, models.ExecutorTypeSprites:
		if req.Env == nil {
			req.Env = map[string]string{}
		}
		req.Env[spec.StateEnvVar] = dir
	}
}

// dockerStateVolumeName returns the daemon-owned volume shared by every
// session that belongs to one physical task environment. The environment
// identity is authoritative; the task identity is only a fallback for
// callers that predate task environments.
func dockerStateVolumeName(req *ExecutorCreateRequest) string {
	return dockerStateVolumeNameFor(req.TaskEnvironmentID, req.TaskID)
}

func dockerStateVolumeNameFor(environmentID, taskID string) string {
	owner := strings.TrimSpace(environmentID)
	if owner == "" {
		owner = strings.TrimSpace(taskID)
	}
	sum := sha256.Sum256([]byte(owner))
	return "kandev-state-" + hex.EncodeToString(sum[:8])
}

func dockerStateVolumeLabels(req *ExecutorCreateRequest) map[string]string {
	return dockerStateVolumeLabelsFor(req.TaskEnvironmentID)
}

func dockerStateVolumeLabelsFor(environmentID string) map[string]string {
	labels := map[string]string{
		"kandev.managed":    boolStringTrue,
		"kandev.state_root": agentStateSessionsRoot,
	}
	if environmentID != "" {
		labels["kandev.environment_id"] = environmentID
	}
	return labels
}

// dockerStatePrepareScript creates the per-session state directory and applies
// the credential-store overlay inside the container, where the environment
// volume is mounted. It runs before the agent process starts.
func dockerStatePrepareScript(req *ExecutorCreateRequest) string {
	if req == nil || req.AgentConfig == nil || executorOwnsAgentAuth(req) {
		return ""
	}
	spec := agents.StateSpecFor(req.AgentConfig)
	if spec == nil {
		return ""
	}
	dir := getMetadataString(req.Metadata, MetadataKeyAgentStateDir)
	if dir == "" {
		dir = containerAgentStateDir(req.SessionID, spec)
	}
	script := "\numask 077\n"
	if dockerHasPreviousLaunch(req) {
		script += "if [ ! -d " + shellQuote(dir) + " ]; then echo 'pinned durable state directory is missing' >&2; exit 1; fi\n"
	}
	script += "mkdir -p " + shellQuote(dir) + "\nchmod 700 " + shellQuote(dir) + "\n"
	if spec.StateConfigRelPath != "" && spec.EphemeralStoreConfig != nil {
		merged, err := spec.EphemeralStoreConfig(nil)
		if err != nil {
			return ""
		}
		target := path.Join(dir, spec.StateConfigRelPath)
		encoded := base64.StdEncoding.EncodeToString(merged)
		script += "if [ -f " + shellQuote(target) + " ]; then\n" +
			"  " + stateConfigMergeShell(spec, target) + "\n" +
			"else\n" +
			"  printf %s " + shellQuote(encoded) + " | base64 -d > " + shellQuote(target) + "\n" +
			"  chmod 600 " + shellQuote(target) + "\n" +
			"fi\n"
	}
	return script
}

// stateConfigMergeShell updates one key in an existing TOML-like file without
// discarding retained portable settings. The key and value are constant
// identifiers from the agent declaration.
func stateConfigMergeShell(spec *agents.AgentStateSpec, target string) string {
	if spec.StateConfigKey == "" || spec.StateConfigValue == "" {
		return boolStringTrue
	}
	tmp := target + ".kandev-tmp"
	filtered := target + ".kandev-filtered"
	assignment := spec.StateConfigKey + " = \"" + spec.StateConfigValue + "\""
	awk := `awk -v assignment='` + assignment + `' '` +
		`BEGIN { inserted = 0 } ` +
		`/^[[:space:]]*\[/ { if (!inserted) { print assignment; inserted = 1 } } ` +
		`{ print } ` +
		`END { if (!inserted) print assignment }'`
	return "grep -vE '^[[:space:]]*" + spec.StateConfigKey + "[[:space:]]*=' " + shellQuote(target) +
		" > " + shellQuote(filtered) + " || true; " +
		awk + " " + shellQuote(filtered) + " > " + shellQuote(tmp) + "; " +
		"chmod 600 " + shellQuote(tmp) + " && mv " + shellQuote(tmp) + " " + shellQuote(target) +
		"; rm -f " + shellQuote(filtered)
}

// durableStateKeepSet resolves the authoritative keep set as close to the
// destructive sweep as possible. A nil/error read skips the sweep.
func durableStateKeepSet(
	ctx context.Context,
	fn func(context.Context) ([]string, error),
	static []string,
) ([]string, bool) {
	if fn != nil {
		hashes, err := fn(ctx)
		if err != nil || hashes == nil {
			return nil, false
		}
		return hashes, true
	}
	if static == nil {
		return nil, false
	}
	return static, true
}

// cleanupDurableStateVolume releases the environment-owned state volume only
// for terminal task cleanup. Session deletion keeps the volume because sibling
// sessions on the same task environment still own their state there.
func cleanupDurableStateVolume(
	ctx context.Context,
	client *docker.Client,
	instance *ExecutorInstance,
	log *logger.Logger,
) error {
	if instance == nil {
		return nil
	}
	volume := getMetadataString(instance.Metadata, MetadataKeyDockerStateVolume)
	if volume == "" {
		return nil
	}
	if !removesOwnedTaskState(instance.StopReason) {
		return nil
	}
	if err := client.RemoveVolume(ctx, volume); err != nil {
		if log != nil {
			log.Warn("failed to release durable session state volume",
				zap.String("volume", volume), zap.Error(err))
		}
		return err
	}
	return nil
}

func removesOwnedTaskState(reason string) bool {
	switch strings.ToLower(strings.TrimSpace(reason)) {
	case StopReasonTaskArchived, StopReasonTaskDeleted,
		StopReasonCascadeArchive, StopReasonCascadeDelete,
		StopReasonTaskTreeArchived, StopReasonTaskTreeDeleted:
		return true
	default:
		return false
	}
}

// verifyReconnectedDurableState proves that an adopted Docker container still
// mounts the environment volume its pinned session wrote native state into.
func verifyReconnectedDurableState(
	ctx context.Context,
	client *docker.Client,
	info *docker.ContainerInfo,
	req *ExecutorCreateRequest,
) error {
	if req == nil || req.StateLayout != string(models.TaskSessionStateLayoutDurableStateV1) || info == nil {
		return nil
	}
	volumeName := getMetadataString(req.Metadata, MetadataKeyDockerStateVolume)
	if volumeName == "" {
		volumeName = dockerStateVolumeName(req)
	}
	volume, found, err := client.InspectVolume(ctx, volumeName)
	if err != nil {
		return fmt.Errorf("verify durable session state volume: %w", err)
	}
	if !found {
		return fmt.Errorf("durable session state volume %s is missing", volumeName)
	}
	if err := verifyDockerStateVolumeOwner(volume, req); err != nil {
		return err
	}
	if err := verifyDockerStateMount(info, volumeName); err != nil {
		return err
	}
	return nil
}

// durableStateVolumeAvailable reports whether a pinned Docker session can
// safely switch to a fresh container because its private volume still carries
// the expected owner labels and local session directory.
func durableStateVolumeAvailable(
	ctx context.Context,
	client *docker.Client,
	req *ExecutorCreateRequest,
) bool {
	volumeName := getMetadataString(req.Metadata, MetadataKeyDockerStateVolume)
	if volumeName == "" {
		volumeName = dockerStateVolumeName(req)
	}
	volume, found, err := client.InspectVolume(ctx, volumeName)
	if err != nil || !found {
		return false
	}
	if verifyDockerStateVolumeOwner(volume, req) != nil {
		return false
	}
	return true
}

func verifyDockerStateVolumeOwner(volume docker.VolumeInfo, req *ExecutorCreateRequest) error {
	for key, want := range dockerStateVolumeLabels(req) {
		if volume.Labels[key] != want {
			return fmt.Errorf("durable session state volume %s has foreign owner label %s", volume.Name, key)
		}
	}
	return nil
}

func verifyDockerStateMount(info *docker.ContainerInfo, volumeName string) error {
	for _, mount := range info.MountDetails {
		if mount.Type != "volume" || mount.Name != volumeName || mount.Destination != agentStateSessionsRoot {
			continue
		}
		if !mount.ReadWrite {
			return fmt.Errorf("durable session state volume %s is mounted read-only", volumeName)
		}
		return nil
	}
	return fmt.Errorf("durable session state volume %s is not mounted at %s by the retained container",
		volumeName, agentStateSessionsRoot)
}

func dockerHasPreviousLaunch(req *ExecutorCreateRequest) bool {
	return req != nil && (req.PreviousExecutionID != "" ||
		strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyContainerID)) != "")
}

func containerAgentStateDir(sessionID string, spec *agents.AgentStateSpec) string {
	return path.Join(agentStateSessionsRoot, sessionStateHash(sessionID), spec.StateSubdir)
}

func sessionStateHash(sessionID string) string {
	sum := sha256.Sum256([]byte(sessionID))
	return hex.EncodeToString(sum[:16])
}
