// Package lifecycle provides agent runtime abstractions.
package lifecycle

import (
	"context"
	"encoding/json"
	"fmt"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/common/offlinebudget"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/executor"
	agentkubernetes "github.com/kandev/kandev/internal/agent/kubernetes"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/agentctl/types/llmproxy"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/acpprovider"
	commonconfig "github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/launchwrapper"
	"github.com/kandev/kandev/internal/common/sshlaunch"
	"github.com/kandev/kandev/internal/executors/authmode"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/internal/task/models"
	agenttypes "github.com/kandev/kandev/pkg/agent"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func remoteContributionsFromMetadata(metadata map[string]interface{}) (map[string]models.RemoteContribution, error) {
	if metadata == nil {
		return nil, nil
	}
	raw, ok := metadata[MetadataKeyRemoteContributions]
	if !ok || raw == nil {
		return nil, nil
	}
	if typed, ok := raw.(map[string]models.RemoteContribution); ok {
		return validateRemoteContributions(typed)
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("encode remote contributions: %w", err)
	}
	var decoded map[string]models.RemoteContribution
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, fmt.Errorf("decode remote contributions: %w", err)
	}
	return validateRemoteContributions(decoded)
}

func validateRemoteContributions(values map[string]models.RemoteContribution) (map[string]models.RemoteContribution, error) {
	if len(values) == 0 {
		return nil, nil
	}
	validated := make(map[string]models.RemoteContribution, len(values))
	for key, binding := range values {
		if err := binding.Validate(); err != nil {
			return nil, fmt.Errorf("validate remote contribution %q: %w", key, err)
		}
		validated[key] = binding
	}
	return validated, nil
}

func contributionDestinationsFromMetadata(metadata map[string]interface{}) (map[string]models.ContributionDestination, error) {
	if metadata == nil {
		return nil, nil
	}
	raw, ok := metadata[MetadataKeyContributionDestinations]
	if !ok || raw == nil {
		return nil, nil
	}
	if typed, ok := raw.(map[string]models.ContributionDestination); ok {
		return validateContributionDestinations(typed)
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("encode contribution destinations: %w", err)
	}
	var decoded map[string]models.ContributionDestination
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, fmt.Errorf("decode contribution destinations: %w", err)
	}
	return validateContributionDestinations(decoded)
}

func validateContributionDestinations(values map[string]models.ContributionDestination) (map[string]models.ContributionDestination, error) {
	if len(values) == 0 {
		return nil, nil
	}
	validated := make(map[string]models.ContributionDestination, len(values))
	for key, destination := range values {
		if err := destination.Validate(); err != nil {
			return nil, fmt.Errorf("validate contribution destination %q: %w", key, err)
		}
		validated[key] = destination
	}
	return validated, nil
}

func comparisonTargetsFromMetadata(metadata map[string]interface{}) (map[string]models.ComparisonTarget, error) {
	if metadata == nil {
		return nil, nil
	}
	raw, ok := metadata[MetadataKeyComparisonTargets]
	if !ok || raw == nil {
		return nil, nil
	}
	if typed, ok := raw.(map[string]models.ComparisonTarget); ok {
		return validateComparisonTargets(typed)
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("encode comparison targets: %w", err)
	}
	var decoded map[string]models.ComparisonTarget
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, fmt.Errorf("decode comparison targets: %w", err)
	}
	return validateComparisonTargets(decoded)
}

func validateComparisonTargets(values map[string]models.ComparisonTarget) (map[string]models.ComparisonTarget, error) {
	if len(values) == 0 {
		return nil, nil
	}
	validated := make(map[string]models.ComparisonTarget, len(values))
	for key, target := range values {
		if err := target.Validate(); err != nil {
			return nil, fmt.Errorf("validate comparison target %q: %w", key, err)
		}
		validated[key] = target
	}
	return validated, nil
}

// Runtime abstracts the agent execution environment (Docker, Standalone, K8s, SSH, etc.)
// Each runtime is responsible for creating and managing agentctl instances.
// Agent subprocess launching is handled separately via agentctl client methods.
type ExecutorBackend interface {
	// Name returns the runtime identifier (e.g., "docker", "standalone", "k8s")
	Name() executor.Name

	// HealthCheck verifies the runtime is available and operational
	HealthCheck(ctx context.Context) error

	// CreateInstance creates a new agentctl instance for a task.
	// This starts the agentctl process/container with workspace access (shell, git, files).
	// Agent subprocess is NOT started - use agentctl.Client.ConfigureAgent() + Start().
	CreateInstance(ctx context.Context, req *ExecutorCreateRequest) (*ExecutorInstance, error)

	// StopInstance stops an agentctl instance.
	StopInstance(ctx context.Context, instance *ExecutorInstance, force bool) error

	// RecoverInstances discovers and recovers instances that were running before a restart.
	// records is the live standalone recovery-inventory read at startup step 3
	// (Manager.ListLiveStandaloneExecutorsRunning); only the standalone runtime
	// acts on it today, every other implementation ignores it.
	// Returns recovered instances that can be re-tracked by the manager.
	RecoverInstances(ctx context.Context, records []*models.ExecutorRunning) ([]*ExecutorInstance, error)

	// GetInteractiveRunner returns the interactive runner for passthrough mode.
	// May return nil if the runtime doesn't support passthrough mode.
	GetInteractiveRunner() *process.InteractiveRunner

	// RequiresCloneURL reports whether this executor needs a git clone URL
	// instead of a local filesystem path for repository access.
	RequiresCloneURL() bool

	// ShouldApplyPreferredShell reports whether the user's preferred shell
	// should be injected into the agent environment.
	ShouldApplyPreferredShell() bool

	// IsAlwaysResumable reports whether sessions on this executor can be
	// resumed even without an explicit resume token.
	IsAlwaysResumable() bool
}

// RecoveryCandidateOutcome represents the classified recovery outcome for one candidate record.
type RecoveryCandidateOutcome string

const (
	RecoveryOutcomeNoMatchingInstance     RecoveryCandidateOutcome = "no_matching_instance"
	RecoveryOutcomeRecordedResourceAbsent RecoveryCandidateOutcome = "recorded_resource_absent"
	RecoveryOutcomeEnumerationFailed      RecoveryCandidateOutcome = "enumeration_failed"
	RecoveryOutcomeUnknown                RecoveryCandidateOutcome = "unknown"
	// RecoveryOutcomeAgentStopped means the recorded resource still exists but the
	// provider reports it parked or stopped, so no agent process can be running in it.
	RecoveryOutcomeAgentStopped RecoveryCandidateOutcome = "agent_stopped"
)

// DetailedRecoveryBackend is an optional extension for ExecutorBackend implementations
// that report detailed per-candidate recovery outcomes.
type DetailedRecoveryBackend interface {
	RecoverInstancesDetailed(ctx context.Context, records []*models.ExecutorRunning) ([]*ExecutorInstance, map[string]RecoveryCandidateOutcome, error)
}

// McpServerConfig holds configuration for an MCP server.
// Type alias for agentctl.McpServerConfig to avoid conversion boilerplate.
type McpServerConfig = agentctl.McpServerConfig

// Metadata keys for runtime-specific configuration
const (
	MetadataKeyMainRepoGitDir = "main_repo_git_dir"
	MetadataKeyWorktreeID     = "worktree_id"
	MetadataKeyWorktreePath   = "worktree_path"
	MetadataKeyWorktreeBranch = "worktree_branch"

	// Remote executor metadata keys
	MetadataKeyRepositoryPath = "repository_path"
	// MetadataKeyRepositoryConfigured is set by launch from RepoSpecs, not task metadata.
	MetadataKeyRepositoryConfigured = "repository_configured"
	MetadataKeySetupScript          = "setup_script"
	MetadataKeyCleanupScript        = "cleanup_script"
	MetadataKeyRepoSetupScript      = "repository_setup_script"
	MetadataKeyBaseBranch           = "base_branch"
	// MetadataKeyBaseBranches stores a map[string]string (RepositoryName →
	// base branch ref) for per-repo diff-stat resolution inside agentctl.
	// The empty key "" applies to the root / single-repo tracker.
	MetadataKeyBaseBranches             = "base_branches"
	MetadataKeyRemoteContributions      = "remote_contributions"
	MetadataKeyContributionDestinations = "contribution_destinations"
	MetadataKeyComparisonTargets        = "comparison_targets"
	MetadataKeyExecutorType             = "executor_type"
	MetadataKeyTaskEnvironmentID        = "task_environment_id"
	MetadataKeyIsRemote                 = "is_remote"
	MetadataKeyRemoteAuthHome           = "remote_auth_target_home"
	MetadataKeyAgentConfigBundles       = "agent_config_bundles"
	MetadataKeyExecutorProfileID        = "executor_profile_id"
	MetadataKeyPluginExecutor           = "plugin_executor"
	MetadataKeyGitUserName              = "git_user_name"
	MetadataKeyGitUserEmail             = "git_user_email"
	MetadataKeyImageTagOverride         = "image_tag_override"
	MetadataKeyAllowUserNamespaces      = "allow_user_namespaces"
	MetadataKeyDockerNetwork            = "docker_network"
	MetadataKeyDockerNetworkGwPriority  = "docker_network_gw_priority"
	MetadataKeyDockerAdditionalNetworks = "docker_additional_networks"
	MetadataKeyDockerMemoryLimit        = "docker_memory_limit"
	MetadataKeyDockerTmpSize            = "docker_tmp_size"
	MetadataKeyDockerLogMaxSize         = "docker_log_max_size"
	MetadataKeyDockerLogMaxFiles        = "docker_log_max_files"
	MetadataKeyContainerID              = "container_id"
	MetadataKeySpritesVersion           = "sprites_version"
	MetadataKeySpritesMaxCPUs           = "sprites_max_cpus"
	MetadataKeySpritesMaxRAMGb          = "sprites_max_ram_gb"
	MetadataKeySpritesMaxDiskGb         = "sprites_max_disk_gb"
	MetadataKeySpritesAutoIdle          = "sprites_auto_idle"
	MetadataKeySpritesIdleTimeoutMs     = "sprites_idle_timeout_ms"
	MetadataKeySpriteHostLoginUsed      = "sprite_host_login_used"
	MetadataKeySpriteName               = "sprite_name"
	MetadataKeySpriteBackend            = "sprite_backend"
	MetadataKeySpriteState              = "sprite_state"
	MetadataKeySpriteCreatedAt          = "sprite_created_at"
	MetadataKeyLocalPort                = "local_port"
	MetadataKeyReuseExistingProcess     = "reuse_existing_process"

	// Kubernetes executor connection metadata. These names mirror the persisted
	// executor config parsed by internal/agent/kubernetes.
	MetadataKeyKubernetesAuthMode              = "auth_mode"
	MetadataKeyKubernetesKubeconfigPath        = "kubeconfig_path"
	MetadataKeyKubernetesKubeContext           = "kube_context"
	MetadataKeyKubernetesConfigNamespace       = "namespace"
	MetadataKeyKubernetesRequestTimeoutSeconds = "request_timeout_seconds"
	MetadataKeyKubernetesTransport             = "transport"
	MetadataKeyKubernetesProfilePlatform       = "platform"
	MetadataKeyKubernetesProfileMainContainer  = "main_container"
	MetadataKeyKubernetesPodTemplateYAML       = "pod_template_yaml"
	MetadataKeyKubernetesWorkloadType          = "workload_type"
	MetadataKeyKubernetesSandboxManifestYAML   = "sandbox_manifest_yaml"
	MetadataKeyKubernetesSandboxTemplateName   = "sandbox_template_name"
	MetadataKeyKubernetesSandboxWarmPoolName   = "sandbox_warm_pool_name"
	MetadataKeyKubernetesWorkspaceMode         = "workspace.mode"
	MetadataKeyKubernetesWorkspaceSize         = "workspace.size"
	MetadataKeyKubernetesWorkspaceStorageClass = "workspace.storage_class"
	MetadataKeyKubernetesWorkspaceAccessModes  = "workspace.access_modes"
	MetadataKeyKubernetesWorkspaceClaimName    = "workspace.claim_name"

	// Kubernetes runtime inventory. The local forward port is deliberately not
	// represented: every process reconnect must allocate a fresh loopback port.
	MetadataKeyKubernetesNamespace             = "kubernetes_namespace"
	MetadataKeyKubernetesPodName               = "kubernetes_pod_name"
	MetadataKeyKubernetesPodUID                = "kubernetes_pod_uid"
	MetadataKeyKubernetesMainContainer         = "kubernetes_main_container"
	MetadataKeyKubernetesPlatform              = "kubernetes_platform"
	MetadataKeyKubernetesRuntimeWorkspaceMode  = "kubernetes_workspace_mode"
	MetadataKeyKubernetesStorageLayout         = "kubernetes_storage_layout"
	MetadataKeyKubernetesAgentStatePolicy      = "kubernetes_agent_state_policy"
	MetadataKeyKubernetesAgentStateHome        = "kubernetes_agent_state_home"
	MetadataKeyKubernetesPVCName               = "kubernetes_pvc_name"
	MetadataKeyKubernetesPVCUID                = "kubernetes_pvc_uid"
	MetadataKeyKubernetesPVCCreated            = "kubernetes_pvc_created"
	MetadataKeyKubernetesAgentctlRemotePort    = "kubernetes_agentctl_remote_port"
	MetadataKeyKubernetesAgentctlInstanceID    = "kubernetes_agentctl_instance_id"
	MetadataKeyKubernetesContainerRestartCount = "kubernetes_main_container_restart_count"
	MetadataKeyKubernetesResourceInstanceID    = agentkubernetes.MetadataKeyResourceInstanceID
	MetadataKeyKubernetesResourceExecutorID    = agentkubernetes.MetadataKeyResourceExecutorID
	MetadataKeyKubernetesResourceProfileID     = agentkubernetes.MetadataKeyResourceProfileID
	MetadataKeyKubernetesResourceTaskID        = agentkubernetes.MetadataKeyResourceTaskID
	MetadataKeyKubernetesResourceSessionID     = agentkubernetes.MetadataKeyResourceSessionID
	MetadataKeyKubernetesResourceEnvironmentID = agentkubernetes.MetadataKeyResourceEnvironmentID
	MetadataKeyKubernetesExecutorConfigHash    = "kubernetes_executor_config_hash"
	MetadataKeyKubernetesProfileConfigHash     = "kubernetes_profile_config_hash"
	MetadataKeyKubernetesTemplateHash          = "kubernetes_template_hash"
	MetadataKeyKubernetesProfileSnapshot       = "kubernetes_profile_snapshot"
	// MetadataKeyKubernetesInventoryState records how far Kubernetes admission
	// progressed. Create-returned UIDs are checkpointed before validation so a
	// failed rollback remains exactly recoverable after process restart.
	MetadataKeyKubernetesInventoryState = "kubernetes_inventory_state"

	// MetadataKeyModelOverride holds a user-requested model that overrides the
	// agent profile's configured model on the next launch. Set by SetSessionModel
	// for passthrough sessions, which restart the PTY to apply the new --model.
	MetadataKeyModelOverride = "model_override"

	// Office metadata keys
	MetadataKeySkillManifestJSON = "skill_manifest_json"
	// MetadataKeyOfficeAgentProfileID persists AgentExecution.OfficeAgentProfileID
	// (AC-EXECUTORS-SURVIVAL-002.14's "Office profile identity" reconstruction
	// row): a new key in the existing metadata column rather than a schema
	// change. Empty for every non-Office launch, which is legitimate, not
	// missing.
	MetadataKeyOfficeAgentProfileID = "office_agent_profile_id"
	// MetadataKeyCausingRunID keeps the Office cause across a lifecycle restart.
	MetadataKeyCausingRunID = "causing_run_id"
	// MetadataKeyTerminalCausingRunID preserves the launch identity for terminal events.
	MetadataKeyTerminalCausingRunID = "terminal_causing_run_id"
	// MetadataKeyOriginalWorkspacePath preserves the first agent-visible CWD
	// across runtime and backend restarts so restore policy can distinguish a
	// relocation from an unchanged workspace.
	MetadataKeyOriginalWorkspacePath = "original_workspace_path"

	// SSH runtime metadata keys (per-session, except SSHWorkdirRoot which is per-profile).
	MetadataKeySSHHostAlias            = "ssh_host_alias"
	MetadataKeySSHHost                 = "ssh_host"
	MetadataKeySSHPort                 = "ssh_port"
	MetadataKeySSHUser                 = "ssh_user"
	MetadataKeySSHHostFingerprint      = "ssh_host_fingerprint"
	MetadataKeySSHRemoteTaskDir        = "ssh_remote_task_dir"
	MetadataKeySSHRemoteSessionDir     = "ssh_remote_session_dir"
	MetadataKeySSHRemoteAgentctlPort   = "ssh_remote_agentctl_port"
	MetadataKeySSHRemoteControlPort    = "ssh_remote_control_port"
	MetadataKeySSHRemoteAgentctlPID    = "ssh_remote_agentctl_pid"
	MetadataKeySSHAgentctlInstanceID   = "ssh_remote_agentctl_instance_id"
	MetadataKeySSHLocalForwardPort     = "ssh_local_forward_port"
	MetadataKeySSHRemoteAgentctlURL    = "ssh_remote_agentctl_url"
	MetadataKeySSHRuntimeAPILocalURL   = "ssh_runtime_api_local_url"
	MetadataKeySSHRuntimeAPIRemotePort = "ssh_runtime_api_remote_port"
	MetadataKeySSHWorkdirRoot          = "ssh_workdir_root"
	MetadataKeySSHProxyJump            = "ssh_proxy_jump"
	MetadataKeySSHIdentitySource       = "ssh_identity_source"
	MetadataKeySSHIdentityFile         = "ssh_identity_file"
	MetadataKeySSHIdentityAgent        = "ssh_identity_agent"
	// MetadataKeyRemoteDockerAgentctlInstanceID is the actual agentctl
	// instance ID inside the remote container. It can differ from the backend
	// execution ID when a live same-session process is adopted, so recovery
	// must use it for control lookups and ownership checks.
	MetadataKeyRemoteDockerAgentctlInstanceID = "remote_docker_agentctl_instance_id"
	// MetadataKeySSHShell names the login shell used when running commands
	// over SSH on the remote (probe, agentctl launch, install, setup
	// scripts). Empty / unset falls back to "bash" at runtime — see
	// WrapLoginShell. Stored per-profile so different profiles on the same
	// host can use different shells; flows into req.Metadata via the
	// standard executor-config merge in buildLaunchMetadata.
	MetadataKeySSHShell = "ssh_shell"
	// MetadataKeySSHReclaimTaskDir opts a profile in to removing the remote
	// task directory once its owning task reaches a terminal outcome. Only
	// the exact string "true" enables it; absent, empty, and every other
	// value leave the pre-existing behavior of keeping the directory
	// forever. Default-off is deliberate: existing hosts hold directories
	// created under a documented promise that Kandev would not delete them,
	// and an upgrade must not retroactively break that promise against data
	// on a machine Kandev does not own.
	//
	// This is an *authoritative* profile key (see
	// profileConfigAuthoritativeKeys in internal/orchestrator/executor) —
	// task-supplied metadata can never enable it, because that would let a
	// task arm a destructive remote operation its profile never approved.
	MetadataKeySSHReclaimTaskDir = "ssh_reclaim_task_dir"
	// MetadataKeyOfflineBudgetMinutes carries the profile's offline budget.
	// It is an authoritative profile key: task-supplied metadata cannot set it.
	MetadataKeyOfflineBudgetMinutes = offlinebudget.Key
	// MetadataKeySSHLaunchReceipt carries the immutable launch proof a managed
	// SSH controller self-reported during its authenticated handshake. It is
	// the only durable evidence that survives session-directory loss, so it
	// must be cleared by every replacement/reset path rather than merged.
	MetadataKeySSHLaunchReceipt = sshlaunch.MetadataKey
	// MetadataKeyAgentAuthMode carries the resolved agent authentication mode
	// independently of the parent Kubernetes executor's "auth_mode" cluster
	// connection setting. It is server-owned recovery evidence only.
	MetadataKeyAgentAuthMode = "agent_auth_mode"
	// MetadataKeyAgentAuthModeExplicit carries whether the resolved mode came
	// from an explicit profile selection. It is server-owned recovery evidence
	// only; absent means the legacy implicit default.
	MetadataKeyAgentAuthModeExplicit = "agent_auth_mode_explicit"
)

// persistentMetadataKeys lists metadata keys carried forward from a previous
// ExecutorRunning record when a session is resumed. Keys not listed here
// (e.g., task_description, session_id) are treated as launch-time-only and
// are NOT copied on resume.
var persistentMetadataKeys = map[string]bool{
	idleActivityMetadataKey:                 true,
	metadataKeySSHPassthroughState:          true,
	deliveryPromptTurnBindingMetadataKey:    true,
	MetadataKeyDurableJournalPath:           true,
	MetadataKeyDurableJournalOwnerID:        true,
	MetadataKeyDeliveryStreamID:             true,
	MetadataKeyDeliveryIncarnationID:        true,
	MetadataKeyDeliveryHarnessGeneration:    true,
	MetadataKeyDeliveryRetention:            true,
	MetadataKeyDockerJournalVolume:          true,
	MetadataKeySSHConnectionID:              true,
	MetadataKeySSHRouteStamp:                true,
	MetadataKeySSHIdentityGeneration:        true,
	MetadataKeySSHBastionIdentityGeneration: true,
	MetadataKeyResourceCircuitIdentity:      true,
	MetadataKeyLLMProxyIntent:               true,
	"kandev.builtin_mcp_binding":            true,
	// Sprites runtime
	MetadataKeySpriteHostLoginUsed: true,
	MetadataKeySpriteName:          true,
	MetadataKeySpriteBackend:       true,
	MetadataKeySpriteState:         true,
	MetadataKeySpriteCreatedAt:     true,
	MetadataKeyLocalPort:           true,

	// SSH runtime
	MetadataKeySSHHost:                 true,
	MetadataKeySSHPort:                 true,
	MetadataKeySSHUser:                 true,
	MetadataKeySSHHostFingerprint:      true,
	MetadataKeySSHRemoteTaskDir:        true,
	MetadataKeySSHRemoteSessionDir:     true,
	MetadataKeySSHRemoteAgentctlPort:   true,
	MetadataKeySSHRemoteControlPort:    true,
	MetadataKeySSHRemoteAgentctlPID:    true,
	MetadataKeySSHAgentctlInstanceID:   true,
	MetadataKeySSHLocalForwardPort:     true,
	MetadataKeySSHRemoteAgentctlURL:    true,
	MetadataKeySSHRuntimeAPILocalURL:   true,
	MetadataKeySSHRuntimeAPIRemotePort: true,
	MetadataKeySSHWorkdirRoot:          true,
	MetadataKeySSHProxyJump:            true,
	MetadataKeySSHIdentitySource:       true,
	MetadataKeySSHIdentityFile:         true,
	MetadataKeySSHIdentityAgent:        true,
	MetadataKeySSHShell:                true,
	MetadataKeySSHRemotePlatform:       true,
	MetadataKeySSHReclaimTaskDir:       true,
	MetadataKeyOfflineBudgetMinutes:    true,
	MetadataKeySSHLaunchReceipt:        true,
	MetadataKeyAgentAuthMode:           true,
	MetadataKeyAgentAuthModeExplicit:   true,
	metadataKubernetesAgentAuthMode:    true,

	// Remote Docker adopted agentctl identity.
	MetadataKeyRemoteDockerAgentctlInstanceID: true,

	// Kubernetes connection and exact resource inventory.
	MetadataKeyKubernetesAuthMode:               true,
	MetadataKeyKubernetesKubeconfigPath:         true,
	MetadataKeyKubernetesKubeContext:            true,
	MetadataKeyKubernetesConfigNamespace:        true,
	MetadataKeyKubernetesRequestTimeoutSeconds:  true,
	MetadataKeyKubernetesTransport:              true,
	MetadataKeyKubernetesNamespace:              true,
	MetadataKeyKubernetesPodName:                true,
	MetadataKeyKubernetesPodUID:                 true,
	MetadataKeyKubernetesMainContainer:          true,
	MetadataKeyKubernetesPlatform:               true,
	MetadataKeyKubernetesRuntimeWorkspaceMode:   true,
	MetadataKeyKubernetesStorageLayout:          true,
	MetadataKeyKubernetesAgentStatePolicy:       true,
	MetadataKeyKubernetesAgentStateHome:         true,
	MetadataKeyKubernetesPVCName:                true,
	MetadataKeyKubernetesPVCUID:                 true,
	MetadataKeyKubernetesPVCCreated:             true,
	MetadataKeyKubernetesAgentctlRemotePort:     true,
	MetadataKeyKubernetesAgentctlInstanceID:     true,
	MetadataKeyKubernetesContainerRestartCount:  true,
	metadataKubernetesTaskOwned:                 true,
	agentkubernetes.MetadataKeyOwnershipVersion: true,
	MetadataKeyKubernetesResourceInstanceID:     true,
	MetadataKeyKubernetesResourceExecutorID:     true,
	MetadataKeyKubernetesResourceProfileID:      true,
	MetadataKeyKubernetesResourceTaskID:         true,
	MetadataKeyKubernetesResourceSessionID:      true,
	MetadataKeyKubernetesResourceEnvironmentID:  true,
	MetadataKeyKubernetesExecutorConfigHash:     true,
	MetadataKeyKubernetesProfileConfigHash:      true,
	MetadataKeyKubernetesTemplateHash:           true,
	MetadataKeyKubernetesProfileSnapshot:        true,
	MetadataKeyKubernetesInventoryState:         true,
	metadataWorkspaceSlotKeys:                   true,
	metadataPreparedWorkspaceHasSlots:           true,

	MetadataKeyKubernetesSandboxRootKind:           true,
	MetadataKeyKubernetesSandboxRootName:           true,
	MetadataKeyKubernetesSandboxRootUID:            true,
	MetadataKeyKubernetesSandboxName:               true,
	MetadataKeyKubernetesSandboxUID:                true,
	MetadataKeyKubernetesSandboxCreateNonce:        true,
	MetadataKeyKubernetesSandboxSnapshot:           true,
	MetadataKeyKubernetesSandboxSourceUID:          true,
	agentkubernetes.MetadataKeySandboxSourceKind:   true,
	agentkubernetes.MetadataKeySandboxPVCInventory: true,

	// Executor type marker
	MetadataKeyExecutorType:      true,
	MetadataKeyTaskEnvironmentID: true,
	MetadataKeyIsRemote:          true,

	// Executor profile / auth config
	MetadataKeyCleanupScript:            true,
	MetadataKeyRepoSetupScript:          true,
	MetadataKeyRemoteAuthHome:           true,
	MetadataKeyAgentConfigBundles:       true,
	MetadataKeyGitUserName:              true,
	MetadataKeyGitUserEmail:             true,
	"remote_credentials":                true,
	"remote_auth_secrets":               true,
	"executor_mcp_policy":               true,
	"sprites_network_policy_rules":      true,
	MetadataKeySpritesVersion:           true,
	MetadataKeySpritesMaxCPUs:           true,
	MetadataKeySpritesMaxRAMGb:          true,
	MetadataKeySpritesMaxDiskGb:         true,
	MetadataKeySpritesAutoIdle:          true,
	MetadataKeySpritesIdleTimeoutMs:     true,
	MetadataKeyExecutorProfileID:        true,
	MetadataKeyPluginExecutor:           true,
	MetadataKeyImageTagOverride:         true,
	MetadataKeyAllowUserNamespaces:      true,
	MetadataKeyDockerNetwork:            true,
	MetadataKeyDockerNetworkGwPriority:  true,
	MetadataKeyDockerAdditionalNetworks: true,
	MetadataKeyDockerMemoryLimit:        true,
	MetadataKeyDockerTmpSize:            true,
	MetadataKeyDockerLogMaxSize:         true,
	MetadataKeyDockerLogMaxFiles:        true,
	MetadataKeyContainerID:              true,
	MetadataKeyDockerStateVolume:        true,
	MetadataKeyAgentStateLayout:         true,
	MetadataKeyWorktreeBranch:           true,
	metadataCheckoutBranch:              true,
	metadataCheckoutRef:                 true,
	MetadataKeyRemoteContributions:      true,
	MetadataKeyContributionDestinations: true,
	MetadataKeyOfficeAgentProfileID:     true,
	MetadataKeyCausingRunID:             true,
	MetadataKeyTerminalCausingRunID:     true,
	MetadataKeyOriginalWorkspacePath:    true,
	metadataKeyPassthroughMCPClaims:     true,
}

// persistentMetadataPrefixes lists key prefixes that should persist.
// Any key starting with one of these prefixes is carried forward.
var persistentMetadataPrefixes = []string{
	"env_secret_id_", // Secret store UUIDs for profile env vars
}

// sessionScopedMetadataKeys lists metadata keys that point to per-session
// runtime resources (process PIDs, allocated ports, session directories on
// the remote). These keys ARE persisted across a SAME-session resume — that's
// how a backend restart reattaches to a still-running remote agent — but they
// MUST NOT be carried across SIBLING sessions on the same task. This includes
// the SSH runtime API reverse-tunnel URL and port. If they were,
// the second session would try to attach to the first session's agentctl
// process and end up sharing its ACP session and instance port.
var sessionScopedMetadataKeys = map[string]bool{
	MetadataKeySpriteHostLoginUsed:       true,
	MetadataKeyResourceCircuitIdentity:   true,
	MetadataKeyLLMProxyIntent:            true,
	"kandev.builtin_mcp_binding":         true,
	idleActivityMetadataKey:              true,
	metadataKeySSHPassthroughState:       true,
	deliveryPromptTurnBindingMetadataKey: true,
	MetadataKeyDurableJournalPath:        true,
	MetadataKeyDurableJournalOwnerID:     true,
	MetadataKeyDeliveryStreamID:          true,
	MetadataKeyDeliveryIncarnationID:     true,
	MetadataKeyDeliveryHarnessGeneration: true,
	MetadataKeyDeliveryRetention:         true,
	MetadataKeyDockerJournalVolume:       true,
	// Project MCP ownership belongs to the execution that materialized the
	// workspace file. It survives same-session recovery but must not be copied
	// into a sibling session's launch request.
	metadataKeyPassthroughMCPClaims: true,

	// Office identity belongs to the session that produced the runtime row and
	// must not be inherited by a sibling session sharing the environment.
	MetadataKeyOfficeAgentProfileID:  true,
	MetadataKeyCausingRunID:          true,
	MetadataKeyTerminalCausingRunID:  true,
	MetadataKeyOriginalWorkspacePath: true,

	MetadataKeySSHRemoteSessionDir:              true,
	MetadataKeySSHLaunchReceipt:                 true,
	MetadataKeySSHRemoteAgentctlPort:            true,
	MetadataKeySSHRemoteAgentctlPID:             true,
	MetadataKeySSHAgentctlInstanceID:            true,
	MetadataKeySSHLocalForwardPort:              true,
	MetadataKeySSHRemoteAgentctlURL:             true,
	MetadataKeySSHRuntimeAPILocalURL:            true,
	MetadataKeySSHRuntimeAPIRemotePort:          true,
	MetadataKeyRemoteDockerAgentctlInstanceID:   true,
	MetadataKeyTaskEnvironmentID:                true,
	MetadataKeyKubernetesAuthMode:               true,
	MetadataKeyKubernetesKubeconfigPath:         true,
	MetadataKeyKubernetesKubeContext:            true,
	MetadataKeyKubernetesConfigNamespace:        true,
	MetadataKeyKubernetesRequestTimeoutSeconds:  true,
	MetadataKeyKubernetesTransport:              true,
	MetadataKeyKubernetesNamespace:              true,
	MetadataKeyKubernetesPodName:                true,
	MetadataKeyKubernetesPodUID:                 true,
	MetadataKeyKubernetesMainContainer:          true,
	MetadataKeyKubernetesPlatform:               true,
	MetadataKeyKubernetesRuntimeWorkspaceMode:   true,
	MetadataKeyKubernetesStorageLayout:          true,
	MetadataKeyKubernetesAgentStatePolicy:       true,
	MetadataKeyKubernetesAgentStateHome:         true,
	MetadataKeyKubernetesPVCName:                true,
	MetadataKeyKubernetesPVCUID:                 true,
	MetadataKeyKubernetesPVCCreated:             true,
	MetadataKeyKubernetesAgentctlRemotePort:     true,
	MetadataKeyKubernetesAgentctlInstanceID:     true,
	MetadataKeyKubernetesContainerRestartCount:  true,
	metadataKubernetesTaskOwned:                 true,
	agentkubernetes.MetadataKeyOwnershipVersion: true,
	MetadataKeyKubernetesResourceInstanceID:     true,
	MetadataKeyKubernetesResourceExecutorID:     true,
	MetadataKeyKubernetesResourceProfileID:      true,
	MetadataKeyKubernetesResourceTaskID:         true,
	MetadataKeyKubernetesResourceSessionID:      true,
	MetadataKeyKubernetesResourceEnvironmentID:  true,
	MetadataKeyKubernetesExecutorConfigHash:     true,
	MetadataKeyKubernetesProfileConfigHash:      true,
	MetadataKeyKubernetesTemplateHash:           true,
	MetadataKeyKubernetesProfileSnapshot:        true,
	MetadataKeyKubernetesInventoryState:         true,

	MetadataKeyKubernetesSandboxRootKind:           true,
	MetadataKeyKubernetesSandboxRootName:           true,
	MetadataKeyKubernetesSandboxRootUID:            true,
	MetadataKeyKubernetesSandboxName:               true,
	MetadataKeyKubernetesSandboxUID:                true,
	MetadataKeyKubernetesSandboxCreateNonce:        true,
	MetadataKeyKubernetesSandboxSnapshot:           true,
	MetadataKeyKubernetesSandboxSourceUID:          true,
	agentkubernetes.MetadataKeySandboxSourceKind:   true,
	agentkubernetes.MetadataKeySandboxPVCInventory: true,
}

// ShouldPersistMetadataKey returns true if the given metadata key should
// be carried forward when resuming a session from an ExecutorRunning record.
func ShouldPersistMetadataKey(key string) bool {
	if persistentMetadataKeys[key] {
		return true
	}
	for _, prefix := range persistentMetadataPrefixes {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

// IsSessionScopedMetadataKey reports whether key references per-session
// runtime resources that must not leak across sibling sessions on the same
// task environment.
func IsSessionScopedMetadataKey(key string) bool {
	return sessionScopedMetadataKeys[key]
}

// SSH workspace fallback supplies the shared connection selector and shell
// settings when there is no retained runtime.
var sshWorkspaceFallbackKeys = map[string]bool{
	MetadataKeySSHConnectionID: true,
	MetadataKeySSHWorkdirRoot:  true,
	MetadataKeySSHShell:        true,
}

// FilterSSHWorkspaceFallbackConfig returns the subset of a stored SSH executor
// config that is safe to project into workspace metadata as a fallback for the
// terminal / workspace-restore path. Only stable connection + per-profile keys
// are copied (see sshWorkspaceFallbackKeys); session-scoped runtime keys are
// intentionally dropped. Returns nil when nothing matches.
func FilterSSHWorkspaceFallbackConfig(config map[string]string) map[string]interface{} {
	if len(config) == 0 {
		return nil
	}
	filtered := make(map[string]interface{})
	for k, v := range config {
		if sshWorkspaceFallbackKeys[k] {
			filtered[k] = v
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	return filtered
}

// FilterPersistentMetadata returns a copy of src containing only keys that
// should be carried forward across session resumes. Returns nil if no keys match.
func FilterPersistentMetadata(src map[string]interface{}) map[string]interface{} {
	if src == nil {
		return nil
	}
	filtered := make(map[string]interface{})
	for k, v := range src {
		if ShouldPersistMetadataKey(k) {
			filtered[k] = v
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	return filtered
}

// RemoteStatus describes runtime health/details for remote executors.
// It is intentionally generic so each executor can include extra details in Details.
type RemoteStatus struct {
	RuntimeName   agentruntime.Runtime   `json:"runtime_name"`
	RemoteName    string                 `json:"remote_name,omitempty"`
	State         string                 `json:"state,omitempty"`
	CreatedAt     *time.Time             `json:"created_at,omitempty"`
	LastCheckedAt time.Time              `json:"last_checked_at"`
	ErrorMessage  string                 `json:"error_message,omitempty"`
	Details       map[string]interface{} `json:"details,omitempty"`
	// connectionCurrent reports whether the connection this result was read
	// through is still held. Nil when the result is not tied to a connection.
	connectionCurrent func() bool
}

// RemoteSessionResumer is an optional capability for remote runtimes that need
// explicit reattachment logic on resume (e.g. reconnect to an existing sprite).
type RemoteSessionResumer interface {
	ResumeRemoteInstance(ctx context.Context, req *ExecutorCreateRequest) error
}

// RemoteStatusProvider is an optional capability for runtimes that can expose
// remote environment status for UX (cloud icon tooltip, degraded state, etc.).
type RemoteStatusProvider interface {
	GetRemoteStatus(ctx context.Context, instance *ExecutorInstance) (*RemoteStatus, error)
}

// RemoteInstanceRefresh is a staged replacement for a live remote control
// connection. Commit installs it after lifecycle has durably persisted the
// replacement token/inventory; Abort closes only the staged resources.
type RemoteInstanceRefresh struct {
	Instance               *ExecutorInstance
	AgentConfig            agents.Agent
	McpServers             []McpServerConfig
	AutoApprovePermissions bool
	ProcessRestarted       bool
	// Commit installs the staged runtime connection and invokes publish before
	// closing the prior connection. Callers use publish to atomically expose the
	// matching lifecycle client under their client-replacement write lock.
	Commit func(publish func()) error
	Abort  func()
}

// RemoteInstanceRefresher is an optional capability for a tracked remote whose
// control process can restart independently of the backend process.
type RemoteInstanceRefresher interface {
	RefreshRemoteInstance(ctx context.Context, instance *ExecutorInstance) (*RemoteInstanceRefresh, error)
}

// ExecutorCreateRequest contains parameters for creating an agentctl instance.
type ExecutorCreateRequest struct {
	workspaceSlotInventoryVersion time.Time
	PreferACPV2                   bool

	InstanceID    string
	CausingRunID  string
	IsPassthrough bool
	// ExecutorType is retained in execution metadata so recovered sessions can
	// safely re-check host-local filesystem eligibility.
	ExecutorType string
	// AgentAuthMode is the resolved agent authentication policy for this
	// launch. Empty preserves legacy managed behavior.
	AgentAuthMode authmode.Mode
	// AgentAuthModeExplicit reports an explicit profile selection.
	AgentAuthModeExplicit bool
	// AgentProviderEnvKeys are the selected agent's declared provider
	// authentication keys, used by the agentctl subprocess policy.
	AgentProviderEnvKeys []string
	// AgentProviderEnvKeyPrefixes are provider key prefixes such as
	// GOOGLE_CLOUD_ that cannot be enumerated as exact names.
	AgentProviderEnvKeyPrefixes []string
	// LLMProxy is the trusted Mechanism A launch intent. Nil uses the legacy
	// credential delivery policy.
	LLMProxy *llmproxy.Intent
	// ExecutorProfileConfig is the authorized executor profile config that
	// selected credential methods and non-auth bundles.
	ExecutorProfileConfig map[string]string
	// ExecutorProfileResolved reports that the config came from an authorized
	// profile.
	ExecutorProfileResolved bool
	TaskID                  string
	TaskTitle               string
	SessionID               string
	TaskEnvironmentID       string // Env this execution belongs to (shared across sessions in same task)
	WorkspaceID             string
	RepositoryIDs           []string
	// WorkspaceReuseRequired means this runtime must attach to the supplied
	// environment handle and must never fall back to provisioning a replacement.
	WorkspaceReuseRequired      bool
	generatedSSHBranchCandidate bool
	// ForceContextContinuation records that the explicit recovery path started
	// a new native conversation from a bounded Kandev context snapshot.
	ForceContextContinuation bool
	// ReplacesNativeConversation records an explicit fresh start on the
	// successor harness generation.
	ReplacesNativeConversation bool
	AgentProfileID             string
	OfficeAgentProfileID       string
	PromptTurnID               string
	WorkspacePath              string
	OriginalWorkspacePath      string
	// DurableJournalHostRoot is the retained storage root owned by the
	// executor. Providers map it to their own stable environment path.
	DurableJournalHostRoot   string
	DurableJournalOwnerID    string
	DurableJournalInitialize *bool
	// DeliveryStreamID is stable across agentctl replacement within one
	// harness generation. The incarnation and generation fence stale events.
	DeliveryStreamID string
	// DeliveryJournalSetAsideID authorizes replacing a damaged delivery journal.
	DeliveryJournalSetAsideID string
	DeliveryIncarnationID     string
	DeliveryHarnessGeneration uint64
	// CopilotNativeSessionEvents is the manager-resolved opt-in after checking
	// the provider, durable delivery, canonical projector, and authenticated
	// peer capability. Executors only forward it; they never re-derive it.
	CopilotNativeSessionEvents bool
	SessionNotices             bool
	WorkspaceSourceRoots       []string
	ProjectWritableRoots       []string
	WorkspaceExcludedRoots     []string
	TaskWorkspaceRoot          string
	Protocol                   string
	CodexAppServerEnabled      bool
	// Env is the launch request environment. Executors that adopt a retained
	// process keep the peer's own environment instead (see ExecutorInstance.Env).
	Env map[string]string
	// StateLayout is the session's persisted native state layout. Known is
	// false for historical rows. PersistStateLayout records a newly resolved
	// layout before the executor creates native state.
	StateLayout        string
	StateLayoutKnown   bool
	PersistStateLayout func(context.Context, string) error
	// DurableStateKeepHashes is a test-only static snapshot. Production sets
	// DurableStateKeepHashesFn so the read happens at sweep time.
	DurableStateKeepHashes   []string
	DurableStateKeepHashesFn func(context.Context) ([]string, error)
	// RetainedBuiltinBinding is the exact persisted built-in MCP binding of the
	// previous execution, captured before fresh-helper launch metadata strips it.
	// Only a retained-peer adoption may restore it; fresh helpers never inherit it.
	RetainedBuiltinBinding any
	// RetainedResourceCircuitIdentity is the exact persisted resource-circuit
	// identity of the previous execution. Adoption restores only this value and
	// leaves the resource unknown when it is unavailable.
	RetainedResourceCircuitIdentity any
	// ApprovedSecretEnvKeys contains repository binding keys explicitly
	// approved for SSH forwarding. Other request env keys remain filtered.
	ApprovedSecretEnvKeys  []string
	AutoApprovePermissions bool
	// AutoApprovePermissionsOverride is set when a resolved profile explicitly
	// selected the auto-approve value. Nil preserves agentctl defaults/env fallback.
	AutoApprovePermissionsOverride *bool
	Metadata                       map[string]interface{}
	// RemoteContributions carries validated, credential-free bindings to the
	// runtime/agentctl boundary. Keys use the same workspace subpath convention
	// as BaseBranches; the empty key is the workspace root.
	RemoteContributions      map[string]models.RemoteContribution
	ContributionDestinations map[string]models.ContributionDestination
	ComparisonTargets        map[string]models.ComparisonTarget
	McpServers               []McpServerConfig
	// ProviderGatewayAuth authenticates the ACP agent against an
	// OpenAI-compatible gateway right after initialize. Resolved from the
	// launching profile's OpenAI-compatible provider fields.
	ProviderGatewayAuth *acpprovider.GatewayAuth
	// AuthPolicy is the internal child-process authentication contract for an
	// eligible host-local provider. Nil preserves existing behavior.
	AuthPolicy *acpcompat.AuthPolicy
	// LocalRuntimeEnv pins a validated host-local helper after environment merge.
	LocalRuntimeEnv map[string]string
	// LaunchWrapper is the profile command prefix applied to the final agent
	// command. It is part of the effective runtime selection.
	LaunchWrapper launchwrapper.Spec
	AgentConfig   agents.Agent // Agent type info needed by runtimes
	// ManagedRuntimeVersion is the effective exact version resolved for this
	// launch. Remote executors use it during preflight before agentctl receives
	// the final command.
	ManagedRuntimeVersion string
	// ManagedRuntimeInstallerEnvDigest fingerprints the authorized installer
	// environment for reusable managed npm repairs. Empty disables reuse.
	ManagedRuntimeInstallerEnvDigest string
	ManagedRuntimeOwnerUserID        string
	LaunchActorUserID                string
	LaunchActorSynthetic             bool
	CopilotAppGrantID                string
	ManagedRuntimeFamily             managedruntime.OpenCodeFamily
	ManagedRuntimeSource             managedruntime.OpenCodeSource
	NativeRuntimeVersion             string
	NativeRuntimeVersionEvidence     string
	// OpenCodePluginRuntime is the typed resolved runtime evidence for the
	// Kandev integration plugin. Nil keeps the integration off.
	OpenCodePluginRuntime *agentctltypes.OpenCodePluginRuntime
	PreviousExecutionID   string   // Non-empty when reconnecting to a previous execution
	McpMode               string   // MCP tool mode: "task" (default), "task-title-pending", "config", "office", or "automation"
	PromptSuggestions     bool     // Ask a native-suggestion agent to emit next-prompt suggestions
	McpProviders          []string // Normalized provider capabilities attached to the task
	RichOutputPublication bool
	McpProfile            *mcpprofile.Context
	AuthToken             string // Previously handshaken agentctl token for reconnects
	BootstrapNonce        string // Stored nonce for re-handshake after container restart
	AgentctlStartupConfig commonconfig.AgentctlStartupConfig

	// OnProgress is an optional callback for streaming preparation progress.
	// Executors that perform multi-step setup (e.g. Sprites, remote Docker) can
	// call this to report real-time progress to the frontend.
	OnProgress PrepareProgressCallback

	// CheckpointRuntimeInventory persists exact, non-secret resource inventory
	// before a Kubernetes launch enters its next fallible phase. It is nil for
	// runtimes and embedded tests that do not support provisional persistence.
	CheckpointRuntimeInventory func(context.Context, map[string]interface{}) error
	// ReleaseRuntimeInventory removes this launch's provisional row after every
	// created resource was rolled back. Implementations must use execution CAS.
	ReleaseRuntimeInventory func(context.Context) error
	// ReleaseKubernetesEnvironmentInventory removes only provisional task metadata
	// after every resource created by a failed first launch was confirmed gone.
	ReleaseKubernetesEnvironmentInventory func(context.Context) error
	// PluginExecutor contains a host-authorized provider/profile snapshot. Secret
	// values are transient and must never be copied to runtime metadata.
	PluginExecutor *PluginExecutorLaunch
}

func codexAppServerEnabledForAgent(agentConfig agents.Agent) bool {
	if agentConfig == nil || !agentConfig.Enabled() {
		return false
	}
	runtime := agentConfig.Runtime()
	return runtime != nil && runtime.Protocol == agenttypes.ProtocolCodexAppServer
}

func protocolForAgent(agentConfig agents.Agent) string {
	if agentConfig == nil || agentConfig.Runtime() == nil {
		return ""
	}
	return string(agentConfig.Runtime().Protocol)
}

// ExecutorInstance represents an agentctl instance created by a runtime.
// This is returned by the runtime and contains enough info to build an AgentExecution.
type ExecutorInstance struct {
	// Core identifiers
	InstanceID string
	TaskID     string
	SessionID  string

	// Runtime name (e.g., "docker", "standalone") - set by the runtime that created this instance
	RuntimeName agentruntime.Runtime

	// ReusedWorkspace reports that this instance attached to compute that
	// already existed instead of allocating it. It is process-local launch
	// provenance and is never inferred from a container ID alone.
	ReusedWorkspace bool
	// ProvisionedEnvironment reports that a reconnect started replacement
	// compute on a retained workspace, so no value from an earlier launch
	// remains in its environment. It is never persisted.
	ProvisionedEnvironment    bool
	generatedSSHBranchCreated bool

	// Agentctl client for communicating with this instance
	Client                    *agentctl.Client
	remotePassthroughSnapshot *agentctltypes.PassthroughSnapshot

	// DiscardRecovery closes only host-side resources allocated for this
	// recovery attempt. It must never stop the remote process or resource. The
	// manager calls it when a candidate cannot be authenticated or tracked;
	// successful tracking transfers ownership to the runtime backend.
	DiscardRecovery func() `json:"-"`

	// Runtime-specific identifiers (only one set is populated)
	ContainerID          string // Docker
	ContainerIP          string // Docker
	StandaloneInstanceID string // Standalone
	StandalonePort       int    // Standalone
	resumeWorkspaceStop  **standaloneResumeStop

	// Common fields
	WorkspacePath   string
	Metadata        map[string]interface{}
	StopReason      string
	AgentStopFailed bool

	// Env is the adopted instance's own runtime environment, read back rather
	// than pushed (AC-EXECUTORS-SURVIVAL-002.14's "runtime environment" row:
	// deliberately memory-only, so it is only ever populated by a recovery
	// path -- StandaloneExecutor.RecoverInstances -- reading it back from the
	// live instance; a fresh launch's environment flows through
	// ExecutorCreateRequest.Env instead, never through this field.
	Env map[string]string

	// WorkspaceSourceRoots is the adopted instance's own live source-root
	// allowlist, read back rather than pushed (AC-EXECUTORS-SURVIVAL-002.14's
	// "workspace source roots" row). Same recovery-only shape as Env above.
	WorkspaceSourceRoots []string

	// ProviderSessionID is the adopted instance's own live agent-CLI session
	// identity, read back rather than pushed (AC-EXECUTORS-SURVIVAL-002.14's
	// "provider session identity" row). Same recovery-only shape as Env above.
	ProviderSessionID string

	// CopilotNativeSessionEvents reports the adopted instance's actual vendor
	// subscription state. Recovery must not infer it from the launch request:
	// an older peer may have ignored the opt-in.
	CopilotNativeSessionEvents bool

	// DeliveryStatus is the authenticated recovery descriptor captured from the
	// surviving instance before lifecycle re-tracking. It is nil for legacy
	// runtimes and isolated recovery callers that do not advertise the durable
	// delivery capability.
	DeliveryStatus *agentctl.DeliveryStatus
	// DeliveryLegacyEvidence is true only when an authenticated old peer
	// positively lacks the durable-delivery capability and explicitly does not
	// implement the status route. It is distinct from an undiscovered or failed
	// status request, both of which block durable recovery.
	DeliveryLegacyEvidence bool
	// DeliveryHistoryUnverified is set when legacy acceptance cannot prove that
	// the retained journal covered every event. A terminal signal alone never
	// clears this classification.
	DeliveryHistoryUnverified bool
	// DeliveryRecoveryError carries an adoption evidence failure back to the
	// lifecycle manager. The instance remains attached so the manager can use
	// its existing bounded stop and recovery-guard path.
	DeliveryRecoveryError error
	// agentSessionAssociation is the authenticated, read-only owner projection
	// captured for this exact recovery attempt. It is process-local only.
	agentSessionAssociation  *agentctl.AgentSessionAssociation
	expectedDeliveryStreamID string

	// AgentAuthMode is the resolved authentication policy reported by the
	// runtime that created this instance.
	AgentAuthMode authmode.Mode

	// AgentProfileID is a recovery-only carrier for
	// AC-EXECUTORS-SURVIVAL-002.14's "agent profile identity" row: the
	// recovery-inventory record's execution-profile column, read by
	// StandaloneExecutor.buildRecoveredInstances so the recovery loop can set
	// AgentExecution.AgentProfileID before re-deriving agent identity, without
	// waiting on persistExecutorRunningResult's separate DB-backed self-heal.
	// A fresh launch's profile flows through ExecutorCreateRequest.AgentProfileID
	// instead, never through this field.
	AgentProfileID string

	// AuthToken is the agentctl auth token retrieved via handshake.
	// Populated by authenticated container/remote executors for encrypted storage in SecretStore.
	// Empty for standalone, where the shared local runtime owner supplies the
	// credential to each bound instance client, and Sprites (no agentctl auth).
	AuthToken string

	// ControlAuthToken is the current agentctl control credential for this
	// attempt. It is process-local cleanup evidence; it is never persisted.
	ControlAuthToken string

	// CreatedAgentctlInstanceID records the exact helper this attempt created
	// inside retained compute. Empty means an adopted or pre-existing helper or
	// a fresh container allocation. It is never inferred from process reuse.
	CreatedAgentctlInstanceID string

	// BootstrapNonce is the one-time nonce injected into the remote agentctl environment.
	// It is persisted so a restarted container can complete a fresh handshake
	// against the newly started agentctl process.
	BootstrapNonce string

	// ReleaseRuntimeInventory is carried into manager-owned post-create rollback
	// paths. It must run only after exact runtime cleanup succeeds.
	ReleaseRuntimeInventory func(context.Context) error
}

// ToAgentExecution converts a ExecutorInstance to an AgentExecution.
func (ri *ExecutorInstance) ToAgentExecution(req *ExecutorCreateRequest) *AgentExecution {
	metadata := make(map[string]interface{}, len(req.Metadata)+len(ri.Metadata)+1)
	for k, v := range req.Metadata {
		if mcpprofile.IsProviderMCPMetadataKey(k) {
			continue
		}
		metadata[k] = v
	}
	// Merge runtime metadata
	for k, v := range ri.Metadata {
		if mcpprofile.IsProviderMCPMetadataKey(k) && !instanceReusesExistingProcess(ri) {
			continue
		}
		metadata[k] = v
	}
	adoptedPeer := ri.RuntimeName == agentruntime.RuntimeStandalone && instanceReusesExistingProcess(ri)
	if adoptedPeer {
		// Only the retained execution's persisted resource identity may charge
		// that process. Leave the resource unknown when the evidence is absent;
		// the requested execution's current-policy identity must not apply.
		if value, ok := ri.Metadata[MetadataKeyResourceCircuitIdentity]; ok {
			metadata[MetadataKeyResourceCircuitIdentity] = value
		} else {
			delete(metadata, MetadataKeyResourceCircuitIdentity)
		}
	}
	// The adopted agentctl identity is process/runtime provenance, not a
	// request preference. A fresh allocation must not inherit a stale adopted
	// ID from the previous execution's metadata.
	if _, ok := ri.Metadata[MetadataKeyRemoteDockerAgentctlInstanceID]; !ok {
		delete(metadata, MetadataKeyRemoteDockerAgentctlInstanceID)
	}
	executorType := req.ExecutorType
	if executorType != "" {
		metadata[MetadataKeyExecutorType] = executorType
	} else {
		delete(metadata, MetadataKeyExecutorType)
	}

	workspacePath := ri.WorkspacePath
	if workspacePath == "" {
		workspacePath = req.WorkspacePath
	}
	workspaceSourceRoots := req.WorkspaceSourceRoots
	if adoptedPeer || ri.WorkspaceSourceRoots != nil {
		// A retained instance's own live allowlist is authoritative for
		// adoption, including an explicitly empty list; request roots describe
		// the replacement launch.
		workspaceSourceRoots = ri.WorkspaceSourceRoots
	}
	runtimeEnv := req.Env
	if adoptedPeer || ri.Env != nil {
		// An adopted instance keeps the environment it was created with,
		// including an empty one; a launch request's overrides must not be
		// pushed into a surviving peer.
		runtimeEnv = ri.Env
	}
	originalWorkspacePath := req.OriginalWorkspacePath
	if originalWorkspacePath == "" {
		originalWorkspacePath = workspacePath
	}
	metadata[MetadataKeyOriginalWorkspacePath] = originalWorkspacePath

	var historyEnabled bool
	var agentID string
	if req.AgentConfig != nil {
		agentID = req.AgentConfig.ID()
		if rt := req.AgentConfig.Runtime(); rt != nil {
			historyEnabled = rt.SessionConfig.HistoryContextInjection ||
				rt.SessionConfig.NewSessionOnWorkspaceRebind
		}
	}
	causingRunID := req.CausingRunID
	if causingRunID == "" && req.Metadata != nil {
		causingRunID, _ = req.Metadata[MetadataKeyCausingRunID].(string)
	}
	terminalCausingRunID := causingRunID
	if req.Metadata != nil {
		if persisted, ok := req.Metadata[MetadataKeyTerminalCausingRunID].(string); ok {
			terminalCausingRunID = persisted
		}
	}
	historyEnabled = historyEnabled || req.ForceContextContinuation
	authMode := req.AgentAuthMode
	authModeExplicit := req.AgentAuthModeExplicit
	if authMode == "" {
		authMode = ri.AgentAuthMode
	}
	if authMode == "" {
		if raw, ok := metadata[MetadataKeyAgentAuthMode].(string); ok && raw != "" {
			authMode, _ = authmode.Parse(raw)
		}
	}
	if !authModeExplicit {
		if raw, ok := metadata[MetadataKeyAgentAuthModeExplicit].(bool); ok {
			authModeExplicit = raw
		}
	}
	providerEnvKeys := append([]string(nil), req.AgentProviderEnvKeys...)
	if len(providerEnvKeys) == 0 {
		providerEnvKeys = agentProviderEnvKeysForAgent(req.AgentConfig, authMode, nil)
	}
	providerEnvKeyPrefixes := append([]string(nil), req.AgentProviderEnvKeyPrefixes...)
	if len(providerEnvKeyPrefixes) == 0 {
		providerEnvKeyPrefixes = providerEnvKeyPrefixesForAgent(req.AgentConfig, authMode)
	}

	execution := &AgentExecution{
		startupDisposition:               startupDispositionFromMetadata(metadata),
		ID:                               ri.InstanceID,
		CausingRunID:                     causingRunID,
		TerminalCausingRunID:             terminalCausingRunID,
		ExecutorType:                     executorType,
		AgentAuthMode:                    authMode,
		AgentAuthModeExplicit:            authModeExplicit,
		AgentProviderEnvKeys:             providerEnvKeys,
		AgentProviderEnvKeyPrefixes:      providerEnvKeyPrefixes,
		RunID:                            req.Env["KANDEV_RUN_ID"],
		TaskID:                           req.TaskID,
		SessionID:                        req.SessionID,
		TaskEnvironmentID:                req.TaskEnvironmentID,
		WorkspaceID:                      req.WorkspaceID,
		RepositoryIDs:                    append([]string(nil), req.RepositoryIDs...),
		AgentProfileID:                   req.AgentProfileID,
		OfficeAgentProfileID:             req.OfficeAgentProfileID,
		promptTurnID:                     req.PromptTurnID,
		AgentID:                          agentID,
		AuthPolicy:                       req.AuthPolicy,
		LocalRuntimeEnv:                  cloneStringMap(req.LocalRuntimeEnv),
		ContainerID:                      ri.ContainerID,
		ContainerIP:                      ri.ContainerIP,
		WorkspacePath:                    workspacePath,
		OriginalWorkspacePath:            originalWorkspacePath,
		WorkspaceSourceRoots:             append([]string(nil), workspaceSourceRoots...),
		ProjectWritableRoots:             append([]string(nil), req.ProjectWritableRoots...),
		DeliveryStreamID:                 req.DeliveryStreamID,
		DeliveryIncarnationID:            req.DeliveryIncarnationID,
		DeliveryHarnessGeneration:        req.DeliveryHarnessGeneration,
		LLMProxy:                         req.LLMProxy,
		ForceContextContinuation:         req.ForceContextContinuation,
		ReplacesNativeConversation:       req.ReplacesNativeConversation,
		ManagedRuntimeInstallerEnvDigest: req.ManagedRuntimeInstallerEnvDigest,
		ManagedRuntimeOwnerUserID:        req.ManagedRuntimeOwnerUserID,
		LaunchActorUserID:                req.LaunchActorUserID,
		LaunchActorSynthetic:             req.LaunchActorSynthetic,
		CopilotAppGrantID:                req.CopilotAppGrantID,
		RuntimeName:                      ri.RuntimeName,
		attachedExistingCompute:          ri.ReusedWorkspace,
		provisionedEnvironment:           ri.ProvisionedEnvironment,
		attemptCreatedAgentctlInstanceID: ri.CreatedAgentctlInstanceID,
		agentctlControlToken:             ri.ControlAuthToken,
		Status:                           v1.AgentStatusRunning,
		StartedAt:                        time.Now(),
		metadata:                         metadata,
		agentctl:                         ri.Client,
		standaloneInstanceID:             ri.StandaloneInstanceID,
		standalonePort:                   ri.StandalonePort,
		runtimeEpoch:                     runtimeEpochFromClient(ri.Client),
		standaloneHostPID:                runtimeProcessIDFromClient(ri.Client),
		historyEnabled:                   historyEnabled,
		promptDoneCh:                     make(chan PromptCompletionSignal, 1),
	}
	execution.setRuntimeEnvironment(runtimeEnv)
	execution.sshApprovedEnvKeys = append([]string(nil), req.ApprovedSecretEnvKeys...)
	return execution
}

func runtimeEpochFromClient(client *agentctl.Client) uint64 {
	if client == nil {
		return 0
	}
	return client.RuntimeEpoch()
}

func runtimeProcessIDFromClient(client *agentctl.Client) int {
	if client == nil {
		return 0
	}
	return client.RuntimeProcessID()
}
