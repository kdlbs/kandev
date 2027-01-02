//revive:disable:file-length-limit // Launch orchestration shares one preparation and admission boundary.
package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/antigravityruntime"
	"github.com/kandev/kandev/internal/agent/executor"
	kubeexecutor "github.com/kandev/kandev/internal/agent/kubernetes"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	"github.com/kandev/kandev/internal/agent/remoteauth"
	"github.com/kandev/kandev/internal/agent/runtime/activity"
	agentctlclient "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agent/settings/cliflags"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/acpprovider"
	"github.com/kandev/kandev/internal/common/launchwrapper"
	"github.com/kandev/kandev/internal/common/mcpmode"
	"github.com/kandev/kandev/internal/common/subproc"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/executors/authmode"
	"github.com/kandev/kandev/internal/mcp/plugintools"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/internal/sysprompt"
	storageworkspaces "github.com/kandev/kandev/internal/system/storage/workspaces"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
	"github.com/kandev/kandev/pkg/agent"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const legacyExecutorTypeLocalPC = "local_pc"

const runtimeEnvOverlayMetadataKey = "runtime_env"

const registeredLaunchRollbackRetries = 3

var registeredLaunchRollbackRetryDelays = [...]time.Duration{
	100 * time.Millisecond,
	500 * time.Millisecond,
	2 * time.Second,
}

// ErrTaskCleanupActive indicates a durable task cleanup intent owns lifecycle admission.
var ErrTaskCleanupActive = errors.New("task cleanup is active")

var errTaskCleanupActive = ErrTaskCleanupActive

var (
	ErrManagedToolPolicyInvalid     = errors.New("managed tool policy is invalid")
	ErrManagedToolPolicyUnsupported = errors.New("agent does not support managed tool policy")
	ErrInitialPromptInputSuperseded = errors.New("initial prompt input is owned by another launch")
)

func workspaceOnlyNoAgentRequest(req *LaunchRequest) bool {
	return req != nil && !req.StartAgent && !req.IsPassthrough &&
		strings.TrimSpace(executionProfileID(req)) == ""
}

// resolveAgentProfile resolves the agent profile and returns the agent type name and profile info.
func (m *Manager) resolveAgentProfile(ctx context.Context, req *LaunchRequest) (string, *AgentProfileInfo, error) {
	profileID := executionProfileID(req)
	if workspaceOnlyNoAgentRequest(req) {
		if m.profileResolver != nil {
			if info, err := m.profileResolver.ResolveProfile(ctx, profileID); err == nil && info != nil {
				return info.AgentName, info, nil
			}
		}
		return "", nil, nil
	}
	if m.profileResolver == nil {
		// Fallback: treat AgentProfileID as agent type directly (for backward compat)
		m.logger.Warn("no profile resolver configured, using profile ID as agent type",
			zap.String("agent_type", profileID))
		return profileID, nil, nil
	}
	profileInfo, err := m.profileResolver.ResolveProfile(ctx, profileID)
	if err != nil {
		return "", nil, fmt.Errorf("failed to resolve agent profile: %w", err)
	}
	m.logger.Debug("resolved agent profile",
		zap.String("profile_id", profileID),
		zap.String("agent_name", profileInfo.AgentName),
		zap.String("agent_type", profileInfo.AgentName))
	return profileInfo.AgentName, profileInfo, nil
}

func (m *Manager) validateManagedToolPolicyAdmission(ctx context.Context, req *LaunchRequest) error {
	if req == nil || req.McpProfile == nil {
		return nil
	}
	if policy := req.McpProfile.ProjectDelegation; policy != nil && policy.Enforced {
		if err := validateProjectDelegationPolicyShape(req, policy); err != nil {
			return err
		}
	}
	profileContext := req.McpProfile
	managed := profileContext.Surface == mcpprofile.SurfaceManagedConversation || profileContext.ManagedToolPolicy != nil
	if !managed {
		return nil
	}
	if profileContext.Surface != mcpprofile.SurfaceManagedConversation || profileContext.ManagedToolPolicy == nil {
		return ErrManagedToolPolicyInvalid
	}
	if err := profileContext.ManagedToolPolicy.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrManagedToolPolicyInvalid, err)
	}
	agentTypeName, _, err := m.resolveAgentProfile(ctx, req)
	if err != nil {
		return fmt.Errorf("resolve agent for managed tool policy: %w", err)
	}
	if strings.TrimSpace(agentTypeName) == "" {
		return fmt.Errorf("%w: managed tool policy requires an agent profile", ErrManagedToolPolicyUnsupported)
	}
	if m.registry == nil {
		return fmt.Errorf("%w: agent registry is unavailable", ErrManagedToolPolicyUnsupported)
	}
	agentConfig, err := m.resolveLaunchableAgent(agentTypeName)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrManagedToolPolicyUnsupported, err)
	}
	return validateManagedToolPolicyProvider(profileContext, agentTypeName, agentConfig.Runtime())
}

func validateManagedToolPolicyProvider(profileContext *mcpprofile.Context, agentTypeName string, runtime *agents.RuntimeConfig) error {
	if profileContext == nil {
		return nil
	}
	managed := profileContext.Surface == mcpprofile.SurfaceManagedConversation || profileContext.ManagedToolPolicy != nil
	if !managed {
		return nil
	}
	if profileContext.Surface != mcpprofile.SurfaceManagedConversation || profileContext.ManagedToolPolicy == nil {
		return ErrManagedToolPolicyInvalid
	}
	if err := profileContext.ManagedToolPolicy.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrManagedToolPolicyInvalid, err)
	}
	if runtime == nil || !runtime.SupportsManagedToolPolicy {
		return fmt.Errorf("%w: %s", ErrManagedToolPolicyUnsupported, agentTypeName)
	}
	return nil
}

func executionProfileID(req *LaunchRequest) string {
	if req == nil {
		return ""
	}
	if req.ExecutionProfileID != "" {
		return req.ExecutionProfileID
	}
	return req.AgentProfileID
}

// trustedExecutorConfigKeys are the metadata keys whose value MUST come from
// the configured executor record — never from request-supplied metadata —
// because they steer the connection (host, fingerprint, identity). Letting a
// task override them would allow pivoting an SSH launch to a different host
// or bypassing the pinned host-key.
var trustedExecutorConfigKeys = map[string]bool{
	MetadataKeySSHConnectionID:                 true,
	MetadataKeySSHHost:                         true,
	MetadataKeySSHHostAlias:                    true,
	MetadataKeySSHPort:                         true,
	MetadataKeySSHUser:                         true,
	MetadataKeySSHHostFingerprint:              true,
	MetadataKeySSHIdentitySource:               true,
	MetadataKeySSHIdentityFile:                 true,
	MetadataKeySSHProxyJump:                    true,
	MetadataKeyKubernetesAuthMode:              true,
	MetadataKeyKubernetesKubeconfigPath:        true,
	MetadataKeyKubernetesKubeContext:           true,
	MetadataKeyKubernetesConfigNamespace:       true,
	MetadataKeyKubernetesRequestTimeoutSeconds: true,
	MetadataKeyKubernetesTransport:             true,
}

func isTrustedExecutorConfigKey(k string) bool { return trustedExecutorConfigKeys[k] }

var kubernetesProfileMetadataKeys = [...]string{
	MetadataKeyKubernetesProfilePlatform,
	MetadataKeyKubernetesProfileMainContainer,
	MetadataKeyKubernetesPodTemplateYAML,
	MetadataKeyKubernetesWorkloadType,
	MetadataKeyKubernetesSandboxManifestYAML,
	MetadataKeyKubernetesSandboxTemplateName,
	MetadataKeyKubernetesSandboxWarmPoolName,
	MetadataKeyKubernetesWorkspaceMode,
	MetadataKeyKubernetesWorkspaceSize,
	MetadataKeyKubernetesWorkspaceStorageClass,
	MetadataKeyKubernetesWorkspaceAccessModes,
	MetadataKeyKubernetesWorkspaceClaimName,
}

var kubernetesConnectionMetadataKeys = [...]string{
	MetadataKeyKubernetesAuthMode,
	MetadataKeyKubernetesKubeconfigPath,
	MetadataKeyKubernetesKubeContext,
	MetadataKeyKubernetesConfigNamespace,
	MetadataKeyKubernetesRequestTimeoutSeconds,
	MetadataKeyKubernetesTransport,
}

// applyAuthoritativeKubernetesProfileConfig replaces fresh-launch Pod and
// workspace inputs with the stored executor-profile value. A retained launch
// keeps its immutable lifecycle-produced snapshot so profile edits or deletion
// cannot change or prevent recovery of the recorded workload.
func (m *Manager) applyAuthoritativeKubernetesProfileConfig(
	ctx context.Context,
	req *LaunchRequest,
	metadata map[string]interface{},
) error {
	if req == nil || req.ExecutorType != string(models.ExecutorTypeKubernetes) {
		return nil
	}
	if req.PreviousExecutionID != "" && hasCompleteKubernetesRecordedResumeMetadata(metadata) {
		return nil
	}
	if m.executorProfileReader == nil {
		return errors.New("load Kubernetes executor profile: profile reader is not configured")
	}
	profileID := strings.TrimSpace(getMetadataString(metadata, MetadataKeyExecutorProfileID))
	if profileID == "" {
		return errors.New("load Kubernetes executor profile: profile ID is missing")
	}
	profile, err := m.executorProfileReader.GetExecutorProfile(ctx, profileID)
	if err != nil {
		return fmt.Errorf("load Kubernetes executor profile %q: %w", profileID, err)
	}
	if profile == nil {
		return fmt.Errorf("load Kubernetes executor profile %q: not found", profileID)
	}
	if strings.TrimSpace(profile.ExecutorID) == "" {
		return fmt.Errorf("load Kubernetes executor profile %q: executor ID is missing", profileID)
	}
	executorID := strings.TrimSpace(getMetadataString(metadata, "executor_id"))
	if executorID != "" && executorID != profile.ExecutorID {
		return fmt.Errorf(
			"load Kubernetes executor profile %q: belongs to executor %q, not %q",
			profileID, profile.ExecutorID, executorID,
		)
	}
	typedProfile, err := kubeexecutor.ParseProfileConfig(profile.Config)
	if err != nil {
		return fmt.Errorf("load Kubernetes executor profile %q: invalid config: %w", profileID, err)
	}
	metadata["executor_id"] = profile.ExecutorID
	if err := applyKubernetesProfileConfigToMetadata(metadata, typedProfile); err != nil {
		return fmt.Errorf("load Kubernetes executor profile %q: canonicalize config: %w", profileID, err)
	}
	return nil
}

func applyKubernetesProfileConfigToMetadata(
	metadata map[string]interface{},
	profile kubeexecutor.ProfileConfig,
) error {
	accessModes := ""
	if len(profile.Workspace.AccessModes) > 0 {
		encoded, err := json.Marshal(profile.Workspace.AccessModes)
		if err != nil {
			return err
		}
		accessModes = string(encoded)
	}
	values := map[string]string{
		MetadataKeyKubernetesProfilePlatform:       string(profile.Platform),
		MetadataKeyKubernetesProfileMainContainer:  profile.MainContainer,
		MetadataKeyKubernetesPodTemplateYAML:       profile.PodTemplateYAML,
		MetadataKeyKubernetesWorkloadType:          string(profile.WorkloadType),
		MetadataKeyKubernetesSandboxManifestYAML:   profile.SandboxManifestYAML,
		MetadataKeyKubernetesSandboxTemplateName:   profile.SandboxTemplateName,
		MetadataKeyKubernetesSandboxWarmPoolName:   profile.SandboxWarmPoolName,
		MetadataKeyKubernetesWorkspaceMode:         string(profile.Workspace.Mode),
		MetadataKeyKubernetesWorkspaceSize:         profile.Workspace.Size,
		MetadataKeyKubernetesWorkspaceStorageClass: profile.Workspace.StorageClass,
		MetadataKeyKubernetesWorkspaceAccessModes:  accessModes,
		MetadataKeyKubernetesWorkspaceClaimName:    profile.Workspace.ClaimName,
	}
	for _, key := range kubernetesProfileMetadataKeys {
		metadata[key] = values[key]
	}
	return nil
}

func hasCompleteKubernetesRecordedResumeMetadata(metadata map[string]interface{}) bool {
	required := []string{
		MetadataKeyKubernetesNamespace,
		MetadataKeyKubernetesPodName,
		MetadataKeyKubernetesPodUID,
		MetadataKeyKubernetesMainContainer,
		MetadataKeyKubernetesRuntimeWorkspaceMode,
		MetadataKeyKubernetesAgentctlRemotePort,
		MetadataKeyKubernetesAgentctlInstanceID,
		MetadataKeyKubernetesResourceExecutorID,
		MetadataKeyKubernetesResourceProfileID,
		MetadataKeyKubernetesResourceInstanceID,
		MetadataKeyKubernetesResourceTaskID,
		MetadataKeyKubernetesResourceSessionID,
		MetadataKeyKubernetesResourceEnvironmentID,
		MetadataKeyKubernetesExecutorConfigHash,
		MetadataKeyKubernetesProfileConfigHash,
		MetadataKeyKubernetesTemplateHash,
		MetadataKeyKubernetesProfileSnapshot,
	}
	for _, key := range required {
		if getMetadataString(metadata, key) == "" {
			return false
		}
	}
	switch getMetadataString(metadata, MetadataKeyKubernetesRuntimeWorkspaceMode) {
	case string(kubeexecutor.WorkspaceModeEmptyDir):
		return true
	case string(kubeexecutor.WorkspaceModeManagedPVC):
		return getMetadataString(metadata, MetadataKeyKubernetesPVCName) != "" &&
			getMetadataString(metadata, MetadataKeyKubernetesPVCUID) != "" &&
			(getMetadataBool(metadata, MetadataKeyKubernetesPVCCreated) || (isSandboxEnvironment(metadata) && getMetadataString(metadata, MetadataKeyKubernetesSandboxUID) != ""))
	case string(kubeexecutor.WorkspaceModeExistingClaim):
		return getMetadataString(metadata, MetadataKeyKubernetesPVCName) != "" &&
			getMetadataString(metadata, MetadataKeyKubernetesPVCUID) != ""
	default:
		return false
	}
}

// buildLaunchMetadata builds runtime metadata for the Launch request.
//
// Saved executor config is authoritative for fresh connection routing.
// Retained SSH transport metadata is projected from runtime inventory. Other keys (per-task settings
// like setup_script, base_branch, repo_setup_script, etc.) keep the caller's
// value when present.
func buildLaunchMetadata(req *LaunchRequest, mainRepoGitDir, worktreeID, worktreeBranch string) map[string]interface{} {
	metadata := make(map[string]interface{})
	for k, v := range req.Metadata {
		if !IsRuntimeSecretMetadataKey(k) && !mcpprofile.IsProviderMCPMetadataKey(k) {
			metadata[k] = v
		}
	}
	if req.CausingRunID != "" {
		metadata[MetadataKeyCausingRunID] = req.CausingRunID
		metadata[MetadataKeyTerminalCausingRunID] = req.CausingRunID
	} else {
		delete(metadata, MetadataKeyCausingRunID)
		delete(metadata, MetadataKeyTerminalCausingRunID)
	}
	delete(metadata, mcpprofile.ManagedToolPolicyMetadataKey)
	delete(metadata, mcpprofile.SurfaceMetadataKey)
	if req.McpProfile != nil {
		metadata[mcpprofile.SurfaceMetadataKey] = string(req.McpProfile.Surface)
	}
	if req.McpProfile != nil && req.McpProfile.ManagedToolPolicy != nil {
		encoded, err := mcpprofile.MarshalManagedToolPolicy(*req.McpProfile.ManagedToolPolicy)
		if err != nil {
			metadata[mcpprofile.ManagedToolPolicyMetadataKey] = map[string]any{"invalid": true}
		} else {
			metadata[mcpprofile.ManagedToolPolicyMetadataKey] = encoded
		}
	}
	delete(metadata, mcpprofile.CoordinatorToolPolicyMetadataKey)
	if req.McpProfile != nil && req.McpProfile.CoordinatorToolPolicy != nil {
		encoded, err := mcpprofile.MarshalCoordinatorToolPolicy(*req.McpProfile.CoordinatorToolPolicy)
		if err != nil {
			metadata[mcpprofile.CoordinatorToolPolicyMetadataKey] = map[string]any{"invalid": true}
		} else {
			metadata[mcpprofile.CoordinatorToolPolicyMetadataKey] = encoded
		}
	}
	delete(metadata, mcpprofile.ProjectDelegationMetadataKey)
	if req.McpProfile != nil && req.McpProfile.ProjectDelegation != nil {
		encoded, err := mcpprofile.MarshalProjectDelegationPolicy(*req.McpProfile.ProjectDelegation)
		if err != nil {
			metadata[mcpprofile.ProjectDelegationMetadataKey] = map[string]any{"invalid": true}
		} else {
			metadata[mcpprofile.ProjectDelegationMetadataKey] = encoded
		}
	}
	putBuiltinLaunchMetadata(metadata, req.McpProfile)
	putPrimaryCheckoutOptions(metadata, req)
	sshLaunch := projectSSHLaunchBinding(req, metadata)
	for k, v := range req.ExecutorConfig {
		if sshLaunch && IsSSHRuntimeRouteMetadataKey(k) {
			continue
		}
		if isTrustedExecutorConfigKey(k) {
			// Executor config wins for connection-routing keys so a malicious
			// or buggy task metadata payload can't swap out the SSH host /
			// pinned fingerprint and pivot the launch to a different target.
			metadata[k] = v
			continue
		}
		if mcpprofile.IsProviderMCPMetadataKey(k) || k == mcpprofile.CoordinatorToolPolicyMetadataKey || k == mcpprofile.BuiltinBindingMetadataKey {
			continue
		}
		if _, exists := metadata[k]; !exists {
			metadata[k] = v
		}
	}
	if req.ExecutorType == string(models.ExecutorTypeKubernetes) {
		for _, key := range kubernetesConnectionMetadataKeys {
			metadata[key] = req.ExecutorConfig[key]
		}
	}
	if mainRepoGitDir != "" {
		metadata[MetadataKeyMainRepoGitDir] = mainRepoGitDir
	}
	if worktreeID != "" {
		metadata[MetadataKeyWorktreeID] = worktreeID
	}
	if worktreeBranch != "" {
		metadata[MetadataKeyWorktreeBranch] = worktreeBranch
	}
	if req.SetupScript != "" {
		metadata[MetadataKeySetupScript] = req.SetupScript
	}
	if req.BaseBranch != "" {
		metadata[MetadataKeyBaseBranch] = req.BaseBranch
	}
	if branches := collectBaseBranches(req); len(branches) > 0 {
		metadata[MetadataKeyBaseBranches] = branches
	}
	setSelectedCheckoutMetadata(req, metadata)
	applyTrustedRepositoryContextToMetadata(metadata, req)
	return metadata
}

func projectSSHLaunchBinding(req *LaunchRequest, metadata map[string]interface{}) bool {
	if req.ExecutorType != string(models.ExecutorTypeSSH) {
		return false
	}
	if req.PreviousExecutionID != "" && getMetadataString(metadata, MetadataKeySSHRemoteSessionDir) != "" {
		return true
	}
	for key := range metadata {
		if IsSSHRuntimeRouteMetadataKey(key) {
			delete(metadata, key)
		}
	}
	if connectionID := req.ExecutorConfig[MetadataKeySSHConnectionID]; connectionID != "" {
		metadata[MetadataKeySSHConnectionID] = connectionID
	}
	return true
}

func applyTrustedRepositoryContextToMetadata(metadata map[string]interface{}, req *LaunchRequest) {
	delete(metadata, MetadataKeyRepositoryConfigured)
	delete(metadata, MetadataKeyRepositoryPath)
	specs := req.RepoSpecs()
	metadata[MetadataKeyRepositoryConfigured] = len(specs) > 0
	if len(specs) > 0 && specs[0].RepositoryPath != "" {
		metadata[MetadataKeyRepositoryPath] = specs[0].RepositoryPath
	}
}

// applyLaunchRepositoryContextToExecution refreshes trusted source identity
// during promotion when the launch request carries repository specs. A
// workspace-only promotion without specs retains its existing trusted context.
func applyLaunchRepositoryContextToExecution(execution *AgentExecution, req *LaunchRequest) {
	if execution == nil || req == nil {
		return
	}
	specs := req.RepoSpecs()
	if len(specs) == 0 {
		return
	}
	execution.setMetadataValue(MetadataKeyRepositoryConfigured, true)
	if specs[0].RepositoryPath == "" {
		execution.deleteMetadataValues(MetadataKeyRepositoryPath)
		return
	}
	execution.setMetadataValue(MetadataKeyRepositoryPath, specs[0].RepositoryPath)
}

// collectComparisonTargets projects the validated per-repository comparison
// targets into the same workspace-subpath keys used by base branches. The
// target remains credential-free and is revalidated at the runtime boundary.
func collectComparisonTargets(req *LaunchRequest) (map[string]models.ComparisonTarget, error) {
	if req == nil {
		return nil, nil
	}
	specs := req.RepoSpecs()
	if len(specs) == 0 {
		if req.ComparisonTarget == nil {
			return nil, nil
		}
		if err := req.ComparisonTarget.Validate(); err != nil {
			return nil, fmt.Errorf("validate comparison target: %w", err)
		}
		return map[string]models.ComparisonTarget{"": *req.ComparisonTarget}, nil
	}
	targets := make(map[string]models.ComparisonTarget)
	for index, spec := range specs {
		if spec.ComparisonTarget == nil {
			continue
		}
		if err := spec.ComparisonTarget.Validate(); err != nil {
			return nil, fmt.Errorf("validate comparison target for repository %q: %w", spec.RepoName, err)
		}
		key, err := launchRepositoryProjectionKey(req, spec, index)
		if err != nil {
			return nil, fmt.Errorf("resolve comparison target workspace for repository %q: %w", spec.RepoName, err)
		}
		if existing, ok := targets[key]; ok && !existing.Equal(*spec.ComparisonTarget) {
			return nil, fmt.Errorf("multiple comparison targets map to workspace repository %q", key)
		}
		targets[key] = *spec.ComparisonTarget
	}
	if len(targets) == 0 {
		return nil, nil
	}
	return targets, nil
}

func comparisonTargetsFromWorkspaceRepositories(specs []WorkspaceRepositorySpec, executorType string) (map[string]models.ComparisonTarget, error) {
	if len(specs) == 0 {
		return nil, nil
	}
	targets := make(map[string]models.ComparisonTarget)
	request := &LaunchRequest{ExecutorType: executorType}
	for index, spec := range specs {
		if spec.ComparisonTarget == nil {
			continue
		}
		if err := spec.ComparisonTarget.Validate(); err != nil {
			return nil, fmt.Errorf("validate comparison target for repository %q: %w", spec.RepoName, err)
		}
		key, err := launchRepositoryProjectionKey(request, RepoLaunchSpec{
			RepoName: spec.RepoName, BaseBranch: spec.BaseBranch, CheckoutBranch: spec.CheckoutBranch,
			BranchSlug: spec.BranchSlug,
		}, index)
		if err != nil {
			return nil, fmt.Errorf("resolve comparison target workspace for repository %q: %w", spec.RepoName, err)
		}
		if existing, ok := targets[key]; ok && !existing.Equal(*spec.ComparisonTarget) {
			return nil, fmt.Errorf("comparison target collision for workspace repository %q", key)
		}
		targets[key] = *spec.ComparisonTarget
	}
	if len(targets) == 0 {
		return nil, nil
	}
	return targets, nil
}

// collectRemoteContributions projects validated per-repository bindings into
// the workspace keys understood by agentctl. Remote keys follow the actual
// materialized directories; repo-less legacy launches keep the root key.
func collectRemoteContributions(req *LaunchRequest) (map[string]models.RemoteContribution, error) {
	if req == nil {
		return nil, nil
	}
	specs := req.RepoSpecs()
	if len(specs) == 0 {
		if req.RemoteContribution == nil {
			return nil, nil
		}
		if err := req.RemoteContribution.Validate(); err != nil {
			return nil, fmt.Errorf("validate remote contribution: %w", err)
		}
		return map[string]models.RemoteContribution{"": *req.RemoteContribution}, nil
	}
	bindings := make(map[string]models.RemoteContribution)
	for index, spec := range specs {
		if spec.RemoteContribution == nil {
			continue
		}
		if err := spec.RemoteContribution.Validate(); err != nil {
			return nil, fmt.Errorf("validate remote contribution for repository %q: %w", spec.RepoName, err)
		}
		key, err := launchRepositoryProjectionKey(req, spec, index)
		if err != nil {
			return nil, fmt.Errorf("resolve remote contribution workspace for repository %q: %w", spec.RepoName, err)
		}
		if existing, ok := bindings[key]; ok && existing.CanonicalURL != spec.RemoteContribution.CanonicalURL {
			return nil, fmt.Errorf("multiple remote contributions target workspace repository %q", key)
		}
		bindings[key] = *spec.RemoteContribution
	}
	if len(bindings) == 0 {
		return nil, nil
	}
	return bindings, nil
}

// collectContributionDestinations projects server-authored managed fork
// destinations using the same workspace-subpath keys as remote contributions.
func collectContributionDestinations(req *LaunchRequest) (map[string]models.ContributionDestination, error) {
	if req == nil {
		return nil, nil
	}
	specs := req.RepoSpecs()
	if len(specs) == 0 {
		if req.ContributionDestination == nil {
			return nil, nil
		}
		if err := req.ContributionDestination.Validate(); err != nil {
			return nil, fmt.Errorf("validate contribution destination: %w", err)
		}
		return map[string]models.ContributionDestination{"": *req.ContributionDestination}, nil
	}
	destinations := make(map[string]models.ContributionDestination)
	for index, spec := range specs {
		if spec.ContributionDestination == nil {
			continue
		}
		if err := spec.ContributionDestination.Validate(); err != nil {
			return nil, fmt.Errorf("validate contribution destination for repository %q: %w", spec.RepoName, err)
		}
		key, err := launchRepositoryProjectionKey(req, spec, index)
		if err != nil {
			return nil, fmt.Errorf("resolve contribution destination workspace for repository %q: %w", spec.RepoName, err)
		}
		if existing, ok := destinations[key]; ok {
			if !sameContributionDestinationTarget(existing, *spec.ContributionDestination) {
				return nil, fmt.Errorf("multiple contribution destinations target workspace repository %q", key)
			}
			continue
		}
		destinations[key] = *spec.ContributionDestination
	}
	if len(destinations) == 0 {
		return nil, nil
	}
	return destinations, nil
}

func sameContributionDestinationTarget(left, right models.ContributionDestination) bool {
	return strings.EqualFold(left.TargetRepository.Host, right.TargetRepository.Host) &&
		left.TargetRepository.Path == right.TargetRepository.Path &&
		left.TargetRepository.ProviderID == right.TargetRepository.ProviderID &&
		left.TargetRepository.RemoteURL == right.TargetRepository.RemoteURL
}

// collectBaseBranches builds the per-workspace-entry base-branch map that
// agentctl reads to scope diff stats. Entries at the workspace root use the
// empty key; plugin remote entries use their materialized directory names.
// Repositories without a base branch are skipped so agentctl can use its
// existing fallback list.
func collectBaseBranches(req *LaunchRequest) map[string]string {
	specs := req.RepoSpecs()
	if len(specs) == 0 {
		return nil
	}
	out := make(map[string]string, len(specs)+1)
	for index, spec := range specs {
		if spec.BaseBranch == "" {
			continue
		}
		key := baseBranchMetadataKey(spec)
		if req != nil && models.IsRemoteExecutorType(models.ExecutorType(req.ExecutorType)) {
			if req.ExecutorType == string(models.ExecutorTypePluginRemote) || index > 0 {
				key = remoteWorkspaceRepositoryDirectory(spec)
			} else {
				key = ""
			}
			if key == "" && (req.ExecutorType == string(models.ExecutorTypePluginRemote) || index > 0) {
				continue
			}
		} else if key == "" {
			continue
		}
		out[key] = spec.BaseBranch
	}
	if req.BaseBranch != "" && req.ExecutorType != string(models.ExecutorTypePluginRemote) {
		if _, ok := out[""]; !ok {
			out[""] = req.BaseBranch
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func baseBranchMetadataKey(spec RepoLaunchSpec) string {
	repoName := worktree.SanitizeRepoDirName(spec.RepoName)
	if repoName == "" {
		repoName = spec.RepoName
	}
	branchSlug := worktree.SanitizeBranchSlug(spec.BranchSlug)
	if branchSlug == "" {
		return repoName
	}
	return repoName + "-" + branchSlug
}

// agentCommands holds both the display strings and structured argv for an agent execution.
type agentCommands struct {
	openCodeRuntime managedruntime.OpenCodeRuntime
	wrapper         launchwrapper.Spec
	initial         string
	continue_       string // continue command for one-shot agents (empty if not applicable)
	args            []string
	continueArgs    []string
}

func newAgentCommands(args, continueArgs []string) agentCommands {
	return agentCommands{
		initial:      strings.Join(args, " "),
		continue_:    strings.Join(continueArgs, " "),
		args:         args,
		continueArgs: continueArgs,
	}
}

// resolveProfileLaunchTokens resolves the user-configured cli_flags argv tokens
// and the launcher command_prefix tokens for a profile. Both must be applied on
// every command build — the initial launch AND fresh restarts (context reset) —
// or a configured profile could silently relaunch without its wrapper.
//
// cli_flags are best-effort: a malformed entry is logged and dropped so a typo
// doesn't block the task. command_prefix is launcher policy, so it fails closed:
// a profile that configured a prefix which cannot be resolved returns an error
// and aborts the launch rather than running the agent unwrapped.
func (m *Manager) resolveProfileLaunchTokens(profileInfo *AgentProfileInfo, agentIDs ...string) (cliFlagTokens, commandPrefixTokens []string, err error) {
	if profileInfo == nil {
		return nil, nil, nil
	}
	profileFlags := profileInfo.CLIFlags
	if profileInfo.AgentName == agents.CopilotACPAgentID || (len(agentIDs) > 0 && agentIDs[0] == agents.CopilotACPAgentID) {
		if err := cliflags.ValidateFusion(profileFlags, profileInfo.Model, profileInfo.ConfigOptions, profileInfo.CLIPassthrough); err != nil {
			return nil, nil, err
		}
	}
	return m.profileCommandTokens(profileInfo, agentIDs...)
}

func (m *Manager) profileCommandTokens(profileInfo *AgentProfileInfo, agentIDs ...string) (cliFlagTokens, commandPrefixTokens []string, err error) {
	if profileInfo == nil {
		return nil, nil, nil
	}
	profileFlags := profileInfo.CLIFlags
	if len(agentIDs) > 0 && agentIDs[0] == agents.AntigravityACPAgentID {
		profileFlags = cliflags.NormalizeExactFlag(profileFlags, cliflags.AntigravitySkipPermissionsFlag)
	}
	if tokens, resolveErr := cliflags.Resolve(profileFlags); resolveErr != nil {
		m.logger.Warn("failed to resolve cli_flags for profile, launching without user-configured flags",
			zap.String("profile_id", profileInfo.ProfileID),
			zap.Error(resolveErr))
	} else {
		cliFlagTokens = tokens
	}
	if strings.TrimSpace(profileInfo.CommandPrefix) != "" {
		if validateErr := cliflags.ValidateCommandPrefix(profileInfo.CommandPrefix); validateErr != nil {
			return nil, nil, fmt.Errorf("resolve command_prefix for profile %s: %w",
				profileInfo.ProfileID, validateErr)
		}
		commandPrefixTokens, err = cliflags.Tokenise(profileInfo.CommandPrefix)
		if err != nil {
			return nil, nil, fmt.Errorf("resolve command_prefix for profile %s: %w",
				profileInfo.ProfileID, err)
		}
	}
	return cliFlagTokens, commandPrefixTokens, nil
}

// profileLaunchWrapper exposes the validated command prefix as the wrapper spec
// that agentctl applies to the final agent command. It is best-effort here
// because command construction owns the fail-closed prefix validation later in
// the launch; an invalid prefix must not change when the runtime allocation
// occurs.
func (m *Manager) profileLaunchWrapper(
	profileInfo *AgentProfileInfo,
	agentID string,
) launchwrapper.Spec {
	_, tokens, err := m.profileCommandTokens(profileInfo, agentID)
	if err != nil {
		return launchwrapper.Spec{}
	}
	return launchwrapper.Profile(tokens)
}

func (m *Manager) buildAgentCommandWithContext(
	ctx context.Context,
	req *LaunchRequest,
	profileInfo *AgentProfileInfo,
	agentConfig agents.Agent,
	runtime agentruntime.Runtime,
	preferNative bool,
) (agentCommands, error) {
	options, err := m.resolveManagedRuntimeCommandOptions(ctx, runtime, agentConfig)
	if err != nil {
		return agentCommands{}, err
	}
	return m.buildAgentCommandWithRuntimeOptions(ctx, req, profileInfo, agentConfig, runtime, preferNative, options)
}

func (m *Manager) buildAgentCommandWithRuntimeOptions(
	ctx context.Context,
	req *LaunchRequest,
	profileInfo *AgentProfileInfo,
	agentConfig agents.Agent,
	runtime agentruntime.Runtime,
	preferNative bool,
	managedRuntimeOptions agents.CommandOptions,
) (agentCommands, error) {
	model := ""
	autoApprove := false
	permissionValues := make(map[string]bool)
	if profileInfo != nil {
		model = profileInfo.Model
		autoApprove = profileInfo.AutoApprove
		permissionValues[agents.PermissionKeyAutoApprove] = profileInfo.AutoApprove
		permissionValues["allow_indexing"] = profileInfo.AllowIndexing
		permissionValues["dangerously_skip_permissions"] = profileInfo.DangerouslySkipPermissions
	}
	var delegationPolicy *mcpprofile.ProjectDelegationPolicy
	if req != nil && req.McpProfile != nil {
		delegationPolicy = req.McpProfile.ProjectDelegation
	}
	if delegationPolicy != nil && delegationPolicy.Enforced {
		if err := validateProjectDelegationLaunch(req, profileInfo, agentConfig); err != nil {
			return agentCommands{}, err
		}
		autoApprove = false
		for key := range permissionValues {
			permissionValues[key] = false
		}
	}
	cliFlagTokens, commandPrefixTokens, err := m.resolveProfileLaunchTokens(profileInfo, agentConfig.ID())
	if err != nil {
		return agentCommands{}, err
	}
	if delegationPolicy != nil && delegationPolicy.Enforced {
		cliFlagTokens = projectDelegationFlagTokens(delegationPolicy)
		commandPrefixTokens = nil
	}
	if agentConfig.ID() == agents.CopilotACPAgentID && profileInfo != nil && len(profileInfo.CopilotSelectedPlugins) > 0 {
		// Native-binary preference is not version-qualified. Typed plugin
		// selections must use the selected managed package so inventory and
		// the ACP process agree on one runtime.
		preferNative = false
	}
	// Allow model override from request (for dynamic model switching)
	if req.ModelOverride != "" {
		model = req.ModelOverride
	}
	if agentConfig.ID() == agents.CopilotACPAgentID && profileInfo != nil && req.ModelOverride != "" {
		if err := cliflags.ValidateFusion(profileInfo.CLIFlags, model, profileInfo.ConfigOptions, profileInfo.CLIPassthrough); err != nil {
			return agentCommands{}, err
		}
	}
	// Only pass SessionID (for --resume flag) if the agent supports recovery.
	// Agents with CanRecover=false (e.g. Auggie) use history context injection instead.
	sessionID := req.ACPSessionID
	if rt := agentConfig.Runtime(); rt != nil && !rt.SessionConfig.SupportsRecovery() {
		sessionID = ""
	}
	cmdOpts := agents.CommandOptions{
		Model:                        model,
		SessionID:                    sessionID,
		AutoApprove:                  autoApprove,
		PermissionValues:             permissionValues,
		CLIFlagTokens:                cliFlagTokens,
		Runtime:                      runtime,
		PreferNativeBinary:           preferNative,
		ManagedRuntimeVersion:        managedRuntimeOptions.ManagedRuntimeVersion,
		ManagedRuntimeFamily:         managedRuntimeOptions.ManagedRuntimeFamily,
		ManagedRuntimeSource:         managedRuntimeOptions.ManagedRuntimeSource,
		NativeRuntimeVersion:         managedRuntimeOptions.NativeRuntimeVersion,
		NativeRuntimeVersionEvidence: managedRuntimeOptions.NativeRuntimeVersionEvidence,
	}
	if runtime != "" && runtime != agentruntime.RuntimeStandalone && agentConfig.ID() == agents.OpenCodeACPAgentID {
		cmdOpts.PreferNativeBinary = false
	}
	args := m.commandBuilder.BuildCommandArgs(agentConfig, cmdOpts)
	continueArgs := m.commandBuilder.BuildContinueCommandArgs(agentConfig, cmdOpts)
	authPolicy, localEnv, args, continueArgs, err := m.applyLocalRuntimeCommand(
		ctx, req, agentConfig, runtime, args, continueArgs, req.RuntimeAdapterVersion,
		req.RequiredNativeConversationID != "" || req.ACPSessionID != "",
	)
	if err != nil {
		return agentCommands{}, err
	}
	req.AuthPolicy = authPolicy
	req.LocalRuntimeEnv = localEnv
	if err := validateBuiltAgentCommands(args, continueArgs); err != nil {
		return agentCommands{}, err
	}
	commands := newAgentCommands(args, continueArgs)
	commands.openCodeRuntime = managedruntime.OpenCodeRuntime{
		Family: cmdOpts.ManagedRuntimeFamily, Source: cmdOpts.ManagedRuntimeSource, Version: cmdOpts.ManagedRuntimeVersion,
	}
	commands.wrapper = launchwrapper.Profile(commandPrefixTokens)
	return commands, nil
}

func (m *Manager) resolveManagedRuntimeCommandOptions(
	ctx context.Context,
	runtime agentruntime.Runtime,
	agentConfig agents.Agent,
) (agents.CommandOptions, error) {
	managed, ok := agentConfig.(agents.ManagedNPMRuntimeAgent)
	if !ok {
		return agents.CommandOptions{}, nil
	}
	openCode, isOpenCode := agentConfig.(*agents.OpenCodeACP)
	reader, hasSelectionReader := m.managedRuntimeSelections.(managedruntime.OpenCodeSelectionReader)
	if isOpenCode && hasSelectionReader {
		return m.resolveOpenCodeCommandOptions(ctx, runtime, openCode, reader)
	}
	return m.resolveOtherManagedRuntimeOptions(ctx, agentConfig, managed)
}

// proxyRuntimeEvidence converts the effective command selection into the
// exact package or native identity that proxy admission must prove.
func proxyRuntimeEvidence(
	agentConfig agents.Agent,
	options agents.CommandOptions,
	runtime agentruntime.Runtime,
) agents.AgentProxyRuntimeEvidence {
	evidence := agents.AgentProxyRuntimeEvidence{Family: string(options.ManagedRuntimeFamily)}
	if runtime == agentruntime.RuntimeStandalone &&
		(options.ManagedRuntimeSource == managedruntime.OpenCodeSourceNative || options.NativeRuntimeVersionEvidence != "") {
		evidence.Native = true
		evidence.Version = options.NativeRuntimeVersionEvidence
		return evidence
	}
	if managed, ok := agentConfig.(agents.ManagedNPMRuntimeAgent); ok && options.ManagedRuntimeVersion != "" {
		runtimeSpec := managed.ManagedNPMRuntime()
		if openCode, ok := agentConfig.(*agents.OpenCodeACP); ok && options.ManagedRuntimeFamily != "" {
			if familySpec, err := openCode.ManagedNPMRuntimeForFamily(options.ManagedRuntimeFamily); err == nil {
				runtimeSpec = familySpec
			}
		}
		evidence.Package = runtimeSpec.Package
		evidence.Version = options.ManagedRuntimeVersion
	}
	return evidence
}

func (m *Manager) resolveOpenCodeCommandOptions(
	ctx context.Context,
	runtime agentruntime.Runtime,
	openCode *agents.OpenCodeACP,
	reader managedruntime.OpenCodeSelectionReader,
) (agents.CommandOptions, error) {
	selected, err := openCode.ResolveSelectedRuntimeWithReader(ctx, reader)
	if err != nil {
		return agents.CommandOptions{}, fmt.Errorf("resolve OpenCode runtime selection: %w", err)
	}
	options := agents.CommandOptions{
		ManagedRuntimeFamily:  selected.Family,
		ManagedRuntimeSource:  selected.Source,
		ManagedRuntimeVersion: selected.Version,
	}
	if runtime != agentruntime.RuntimeStandalone || selected.Source != managedruntime.OpenCodeSourceNative ||
		!selected.Spec.NativeBinaryOnPath() {
		return options, nil
	}
	options.PreferNativeBinary = true
	native, found, err := agents.DetectOpenCodeNativeRuntime(ctx)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return agents.CommandOptions{}, fmt.Errorf("detect native OpenCode runtime: %w", errors.Join(ctxErr, err))
	}
	if err != nil {
		return m.fallbackOpenCodeCommandOptions(err, selected, options)
	}
	if !found {
		return agents.CommandOptions{}, errors.New("selected native OpenCode runtime is unavailable")
	}
	options.NativeRuntimeVersion = native.Version
	options.NativeRuntimeVersionEvidence = native.Version
	return options, nil
}

// fallbackOpenCodeCommandOptions keeps a native OpenCode launch alive when the
// version probe fails transiently. The native command's arguments are identical
// for every supported major, so the selected family's known version is a safe
// substitute; an unsupported major stays fail-closed, and a missing or
// unparseable selected version preserves the probe error.
func (m *Manager) fallbackOpenCodeCommandOptions(
	probeErr error,
	selected agents.OpenCodeRuntimeResolution,
	options agents.CommandOptions,
) (agents.CommandOptions, error) {
	if err := validateNativeOpenCodeProbeFallback(probeErr, selected.Version); err != nil {
		return agents.CommandOptions{}, fmt.Errorf("detect native OpenCode runtime: %w", err)
	}
	m.logger.Warn("native OpenCode version probe failed; using the selected runtime version",
		zap.String("selected_version", selected.Version),
		zap.Error(probeErr))
	options.NativeRuntimeVersion = selected.Version
	// The fallback keeps the ACP command buildable but is not observed binary
	// evidence, so plugin eligibility must remain unavailable.
	options.NativeRuntimeVersionEvidence = ""
	return options, nil
}

func (m *Manager) resolveOtherManagedRuntimeOptions(
	ctx context.Context,
	agentConfig agents.Agent,
	managed agents.ManagedNPMRuntimeAgent,
) (agents.CommandOptions, error) {
	spec := managed.ManagedNPMRuntime()
	effectiveVersion := spec.DefaultVersion
	if effectiveVersion == "" {
		// Test and embedded agents may construct a spec literal. PackageSpec
		// still resolves a known built-in package's reviewed default.
		packageSpec := spec.PackageSpec("")
		if packageSpec != spec.Package {
			effectiveVersion = strings.TrimPrefix(packageSpec, spec.Package+"@")
		}
	}
	if m.managedRuntimeSelections == nil {
		return agents.CommandOptions{ManagedRuntimeVersion: effectiveVersion}, nil
	}
	selection, found, err := m.managedRuntimeSelections.Get(ctx, agentConfig.ID(), spec.Package)
	if err != nil {
		return agents.CommandOptions{}, fmt.Errorf("resolve active managed runtime version for %s: %w", agentConfig.ID(), err)
	}
	if !found || selection.Package != spec.Package {
		return agents.CommandOptions{ManagedRuntimeVersion: effectiveVersion}, nil
	}
	return agents.CommandOptions{ManagedRuntimeVersion: selection.Version}, nil
}

func (m *Manager) applyLocalRuntimeCommand(
	ctx context.Context,
	req *LaunchRequest,
	agentConfig agents.Agent,
	runtime agentruntime.Runtime,
	args, continueArgs []string,
	savedAdapterVersion string,
	resumingNativeConversation bool,
) (*acpcompat.AuthPolicy, map[string]string, []string, []string, error) {
	if runtime != agentruntime.RuntimeStandalone {
		if agentConfig != nil && acpcompat.IsAntigravity(agentConfig.ID()) {
			args = antigravityruntime.FilterDangerouslySkipPermissions(args, false)
			continueArgs = antigravityruntime.FilterDangerouslySkipPermissions(continueArgs, false)
		}
		return nil, nil, args, continueArgs, nil
	}
	if agentConfig == nil {
		return nil, nil, args, continueArgs, nil
	}
	var env map[string]string
	if resolver, ok := agentConfig.(agents.LocalRuntimeAgent); ok {
		var local agents.LocalRuntimeSelection
		var err error
		if req != nil && req.LocalRuntimeSelection != nil {
			local = *req.LocalRuntimeSelection
		} else {
			if resumingNativeConversation {
				if savedResolver, ok := agentConfig.(agents.SavedLocalRuntimeAgent); ok {
					local, err = savedResolver.ResolveSavedLocalRuntime(ctx, savedAdapterVersion)
				} else {
					local, err = resolver.ResolveLocalRuntime(ctx)
				}
			} else {
				local, err = resolver.ResolveLocalRuntime(ctx)
			}
		}
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf("resolve local %s runtime: %w", agentConfig.DisplayName(), err)
		}
		if req != nil && req.LocalRuntimeSelection == nil {
			selection := local
			req.LocalRuntimeSelection = &selection
		}
		env = local.Env
		baseArgs := agentConfig.Runtime().Cmd.Args()
		if len(args) > 0 {
			var ok bool
			args, ok = replaceCommandPrefix(args, baseArgs, local.Command.Args())
			if !ok {
				return nil, nil, nil, nil, fmt.Errorf("replace base command for local %s runtime", agentConfig.DisplayName())
			}
		}
		if len(continueArgs) > 0 {
			var ok bool
			continueArgs, ok = replaceCommandPrefix(continueArgs, baseArgs, local.Command.Args())
			if !ok {
				return nil, nil, nil, nil, fmt.Errorf("replace continue command for local %s runtime", agentConfig.DisplayName())
			}
		}
		if acpcompat.IsAntigravity(agentConfig.ID()) {
			if local.Variant == acpcompat.AntigravityRuntimeCLI {
				args = antigravityruntime.RequireWorkerMode(args)
				continueArgs = antigravityruntime.RequireWorkerMode(continueArgs)
			}
			args = filterAntigravitySkipPermissions(args, local, req)
			continueArgs = filterAntigravitySkipPermissions(continueArgs, local, req)
			return acpcompat.AntigravityAuthPolicyForRuntime(local.Variant, local.Version, false), env, args, continueArgs, nil
		}
	}
	if acpcompat.IsAntigravity(agentConfig.ID()) {
		args = filterAntigravitySkipPermissions(args, agents.LocalRuntimeSelection{}, req)
		continueArgs = filterAntigravitySkipPermissions(continueArgs, agents.LocalRuntimeSelection{}, req)
		return acpcompat.AntigravityAuthPolicy(false), env, args, continueArgs, nil
	}
	return nil, env, args, continueArgs, nil
}

func replaceCommandPrefix(command, baseArgs, localArgs []string) ([]string, bool) {
	if len(baseArgs) == 0 || len(command) < len(baseArgs) || len(localArgs) == 0 {
		return nil, false
	}
	for index, arg := range baseArgs {
		if command[index] != arg {
			return nil, false
		}
	}
	replaced := make([]string, 0, len(localArgs)+len(command)-len(baseArgs))
	replaced = append(replaced, localArgs...)
	replaced = append(replaced, command[len(baseArgs):]...)
	return replaced, true
}

func validateBuiltAgentCommands(args, continueArgs []string) error {
	if err := cliflags.ValidateCommandArgs(args); err != nil {
		return &routingerr.BuiltCommandValidationError{Command: "agent", Cause: err}
	}
	if continueArgs != nil {
		if err := cliflags.ValidateCommandArgs(continueArgs); err != nil {
			return &routingerr.BuiltCommandValidationError{Command: "continue", Cause: err}
		}
	}
	return nil
}

// launchResolveWorkspacePath resolves the effective workspace path for non-worktree executors.
// For worktree executors, workspace resolution is handled by the WorktreePreparer.
// For tasks without repositories, creates a workspace directory in ~/.kandev/quick-chat/.
// Returns workspacePath, mainRepoGitDir, worktreeID, worktreeBranch.
// resolveResumeWorktreePath resolves workspace path for worktree resume using the provider.
func (m *Manager) resolveResumeWorktreePath(ctx context.Context, req *LaunchRequest) (string, string, string, string) {
	ws := m.resolveWorkspaceFromProvider(ctx, req)
	if ws == "" {
		m.logger.Warn("could not resolve workspace path for worktree resume",
			zap.String("session_id", req.SessionID))
		return "", "", "", ""
	}
	var mainRepoGitDir string
	if req.RepositoryPath != "" {
		mainRepoGitDir = filepath.Join(req.RepositoryPath, ".git")
	}
	return ws, mainRepoGitDir, req.WorktreeID, ""
}

// resolveWorkspaceFromProvider looks up the workspace path from the info provider.
func (m *Manager) resolveWorkspaceFromProvider(ctx context.Context, req *LaunchRequest) string {
	if m.workspaceInfoProvider == nil {
		return ""
	}
	info, err := m.workspaceInfoProvider.GetWorkspaceInfoForSession(ctx, req.TaskID, req.SessionID)
	if err != nil || info.WorkspacePath == "" {
		return ""
	}
	m.logger.Debug("resolved workspace from provider for resume",
		zap.String("session_id", req.SessionID),
		zap.String("path", info.WorkspacePath))
	return info.WorkspacePath
}

func (m *Manager) launchResolveWorkspacePath(ctx context.Context, req *LaunchRequest) (workspacePath, mainRepoGitDir, worktreeID, worktreeBranch string) {
	// Clone-based runtimes own their workspace filesystem. In particular, never
	// pass a host checkout into Docker, SSH, or Sprites on reset/reconnect.
	if backend, err := m.getExecutorBackend(req.ExecutorType); err == nil && backend.RequiresCloneURL() {
		return "", "", "", ""
	}
	// Worktree mode requires a repository. Repo-less tasks fall through to the
	// scratch workspace path below — even if the executor type was worktree.
	useWorktree := req.UseWorktree && req.RepositoryPath != ""
	if useWorktree && req.ACPSessionID == "" {
		return "", "", "", ""
	}
	if useWorktree && req.ACPSessionID != "" {
		return m.resolveResumeWorktreePath(ctx, req)
	}
	workspacePath = req.WorkspacePath
	if req.RepositoryPath != "" && workspacePath == "" {
		workspacePath = req.RepositoryPath
	}
	if workspacePath == "" && req.RepositoryPath == "" && len(req.WorkspaceFolders) == 1 {
		// A single selected folder is already the live workspace. Keep its
		// direct path even when the session is being resumed so no generated
		// root or self-referential folder link is introduced.
		workspacePath = req.WorkspaceFolders[0].LocalPath
	}
	if workspacePath == "" && req.ACPSessionID != "" {
		if resolved := m.resolveWorkspaceFromProvider(ctx, req); resolved != "" {
			return resolved, "", "", ""
		}
	}
	// For tasks without a repository, create a scratch workspace.
	// - Non-ephemeral repo-less tasks: <homeDir>/tasks/<workspaceID>/<taskID>/
	//   (task-scoped, persists across sessions, mirrors the worktree task layout).
	// - Ephemeral tasks (quick chat): <dataDir>/quick-chat/<sessionID>/
	//   (session-scoped, cleaned up on task delete via performTaskCleanup).
	// Office tasks that have no repo (onboarding, planning) take the
	// non-ephemeral branch and land under <homeDir>/tasks/...
	if workspacePath == "" && (req.SessionID != "" || req.Owner.Kind == ExecutionOwnerRun) && m.dataDir != "" {
		workspacePath = m.resolveScratchWorkspace(ctx, req)
	}
	return
}

func shouldPrepareEnvironment(req *LaunchRequest) bool {
	if req == nil || req.ACPSessionID == "" || req.NativeWorkspacePath != "" {
		return true
	}
	return req.UseWorktree && req.RepositoryPath != ""
}

// resolveScratchWorkspace creates and returns the scratch workspace path for a
// repo-less task. Returns empty string when the path could not be created.
func (m *Manager) resolveScratchWorkspace(ctx context.Context, req *LaunchRequest) string {
	scratchPath := m.scratchWorkspacePath(req)
	if scratchPath == "" {
		return ""
	}
	if err := os.MkdirAll(scratchPath, 0755); err != nil {
		m.logger.Warn("failed to create scratch workspace, continuing without workspace",
			zap.String("session_id", req.SessionID),
			zap.String("workspace_path", scratchPath),
			zap.Error(err))
		return ""
	}
	if !req.IsEphemeral && req.Owner.Kind != ExecutionOwnerRun {
		if err := storageworkspaces.WriteOwnershipMarker(scratchPath, storageworkspaces.OwnershipMarker{
			TaskID: req.TaskID, WorkspaceID: req.WorkspaceID, TaskDirName: req.TaskID,
			LayoutVersion: storageworkspaces.LayoutVersionScratch,
		}); err != nil {
			m.logger.Warn("failed to mark scratch workspace ownership",
				zap.String("workspace_path", scratchPath), zap.Error(err))
			return ""
		}
	}
	if err := m.initGitRepo(ctx, scratchPath); err != nil {
		m.logger.Warn("failed to initialize git repository in scratch workspace",
			zap.String("session_id", req.SessionID),
			zap.String("workspace_path", scratchPath),
			zap.Error(err))
		// Continue anyway - git is optional for repo-less workspaces.
	}
	m.logger.Info("created scratch workspace",
		zap.String("session_id", req.SessionID),
		zap.String("task_id", req.TaskID),
		zap.String("workspace_path", scratchPath))
	return scratchPath
}

// scratchWorkspacePath computes the scratch workspace path for a launch request.
// Returns empty string if the inputs are invalid (path traversal guard, missing IDs).
func (m *Manager) scratchWorkspacePath(req *LaunchRequest) string {
	if req.Owner.Kind == ExecutionOwnerRun {
		if req.WorkspaceID == "" || req.Owner.RunSessionID == "" || strings.ContainsAny(req.Owner.RunSessionID, `/\\`) {
			m.logger.Warn("run-owned scratch workspace requires safe workspace and session IDs",
				zap.String("run_session_id", req.Owner.RunSessionID),
				zap.String("workspace_id", req.WorkspaceID))
			return ""
		}
		return filepath.Join(m.dataDir, "office-runs", req.WorkspaceID, req.Owner.RunSessionID)
	}
	if req.IsEphemeral {
		// Legacy quick-chat path — session-scoped, kept for backward compat with
		// ephemeral one-shot flows.
		if strings.ContainsAny(req.SessionID, `/\`) {
			m.logger.Warn("session ID contains path separator, rejecting",
				zap.String("session_id", req.SessionID))
			return ""
		}
		return filepath.Join(m.dataDir, "quick-chat", req.SessionID)
	}
	// Non-ephemeral repo-less task: place under <homeDir>/tasks/<workspaceID>/<taskID>/
	// so it sits alongside repo-bound worktrees and persists across sessions.
	if req.TaskID == "" || req.WorkspaceID == "" {
		m.logger.Warn("scratch workspace requires task_id and workspace_id",
			zap.String("session_id", req.SessionID),
			zap.String("task_id", req.TaskID),
			zap.String("workspace_id", req.WorkspaceID))
		return ""
	}
	if invalidScratchPathID(req.TaskID) || invalidScratchPathID(req.WorkspaceID) {
		m.logger.Warn("task or workspace ID contains path separator, rejecting",
			zap.String("task_id", req.TaskID),
			zap.String("workspace_id", req.WorkspaceID))
		return ""
	}
	// m.dataDir is misnamed — cmd/kandev/agents.go passes cfg.ResolvedHomeDir()
	// (the kandev root, e.g. ~/.kandev), not ResolvedDataDir(). So scratch
	// workspaces live alongside the existing repo-bound worktree task dirs
	// at <kandevHome>/tasks/<workspaceID>/<taskID>/.
	return filepath.Join(m.dataDir, "tasks", req.WorkspaceID, req.TaskID)
}

func invalidScratchPathID(id string) bool {
	return id == "." || id == ".." || strings.ContainsAny(id, `/\`)
}

// launchPrepareRequest copies the launch request, sets the resolved workspace path,
// and populates metadata from the request fields. Runtime/profile environment
// values are composed later, after every managed source has been collected.
func (m *Manager) launchPrepareRequest(ctx context.Context, req *LaunchRequest, profileInfo *AgentProfileInfo, workspacePath string) (LaunchRequest, string, error) {
	if err := m.validateLaunchCheckoutOptions(req); err != nil {
		return LaunchRequest{}, "", err
	}
	executionID := uuid.New().String()
	if req.CandidateExecutionID != "" {
		if req.OnExecutionAllocated == nil {
			return LaunchRequest{}, "", errors.New("restore candidate requires an allocation checkpoint callback")
		}
		if _, exists := m.executionStore.Get(req.CandidateExecutionID); exists {
			return LaunchRequest{}, "", fmt.Errorf("restore candidate execution %q already exists", req.CandidateExecutionID)
		}
		executionID = req.CandidateExecutionID
		if err := req.OnExecutionAllocated(ctx, executionID); err != nil {
			return LaunchRequest{}, "", fmt.Errorf("record restore candidate launch boundary: %w", err)
		}
	}
	reqWithWorktree := *req
	reqWithWorktree.WorkspacePath = workspacePath

	if reqWithWorktree.Metadata == nil {
		reqWithWorktree.Metadata = make(map[string]interface{})
	}
	if !req.EnvironmentFinalized {
		captureResourceCircuitIdentity(reqWithWorktree.Metadata, executionID, profileInfo)
	}
	if req.ModelSwitchInput {
		delete(reqWithWorktree.Metadata, "task_description")
		delete(reqWithWorktree.Metadata, "attachments")
	} else {
		if req.TaskDescription != "" {
			reqWithWorktree.Metadata["task_description"] = req.TaskDescription
		}
		if len(req.Attachments) > 0 {
			reqWithWorktree.Metadata["attachments"] = req.Attachments
		}
	}
	if req.SessionID != "" {
		reqWithWorktree.Metadata["session_id"] = req.SessionID
	}
	if req.TurnID != "" {
		reqWithWorktree.Metadata["prompt_turn_id"] = req.TurnID
	}
	if req.InitialDeliverySubmissionID != "" {
		reqWithWorktree.Metadata[initialDeliverySubmissionIDMetadataKey] = req.InitialDeliverySubmissionID
	}

	return reqWithWorktree, executionID, nil
}

// newProgressCallback builds a PrepareProgressCallback that publishes progress events for a task/session.
func (m *Manager) newProgressCallback(taskID, sessionID string) PrepareProgressCallback {
	return m.newProgressCallbackForPreparation(taskID, sessionID, "", time.Time{})
}

func (m *Manager) newProgressCallbackForPreparation(taskID, sessionID, preparationID string, preparationStartedAt time.Time) PrepareProgressCallback {
	var sequence atomic.Uint64
	return func(step PrepareStep, stepIndex int, totalSteps int) {
		m.eventPublisher.PublishPrepareProgress(sessionID, &PrepareProgressEventPayload{
			Transfer: step.Transfer, Sequence: sequence.Add(1),
			TaskID:                       taskID,
			SessionID:                    sessionID,
			PreparationID:                preparationID,
			PreparationStartedAt:         preparationStartedAtString(preparationStartedAt),
			StepName:                     step.Name,
			StepKind:                     step.Kind,
			MCPProvider:                  step.MCPProvider,
			MCPServerID:                  step.MCPServerID,
			Diagnostic:                   normalizeCursorMCPDiagnostic(step.Diagnostic),
			RemotePlatform:               step.RemotePlatform,
			FailureCode:                  step.FailureCode,
			StepCommand:                  step.Command,
			EnvironmentSetupKind:         step.EnvironmentSetupKind,
			EnvironmentSetupRepositoryID: step.EnvironmentSetupRepositoryID,
			StepIndex:                    stepIndex,
			TotalSteps:                   totalSteps,
			Status:                       string(step.Status),
			ExitCode:                     step.ExitCode,
			Output:                       step.Output,
			Error:                        step.Error,
			Warning:                      step.Warning,
			WarningDetail:                step.WarningDetail,
			StartedAt:                    step.StartedAt,
			EndedAt:                      step.EndedAt,
			Timestamp:                    time.Now().UTC().Format(time.RFC3339Nano),
		})
	}
}

func preparationStartedAtString(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func mergePreparationAttemptResult(result *EnvPrepareResult, recorder *prepareProgressRecorder, workspacePath string) *EnvPrepareResult {
	if recorder == nil {
		return result
	}
	if result == nil {
		result = &EnvPrepareResult{Success: true}
	}
	result.PreparationID = recorder.preparationID
	result.PreparationStartedAt = recorder.preparationStartedAt
	if workspacePath != "" {
		result.WorkspacePath = workspacePath
	}
	result.Steps = recorder.Steps()
	if !recorder.preparationStartedAt.IsZero() {
		result.Duration = time.Since(recorder.preparationStartedAt)
	}
	return result
}

func persistedEnvironmentPrepareSteps(metadata map[string]interface{}) []PrepareStep {
	steps := persistedPrepareSteps(metadata)
	filtered := make([]PrepareStep, 0, len(steps))
	for _, step := range steps {
		if strings.HasPrefix(step.Kind, "agent_mcp_") {
			continue
		}
		filtered = append(filtered, step)
	}
	return filtered
}

func persistedPrepareSteps(metadata map[string]interface{}) []PrepareStep {
	value, exists := metadata["prepare_result"]
	if !exists || value == nil {
		return nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var stored struct {
		Steps []PrepareStep `json:"steps"`
	}
	if json.Unmarshal(data, &stored) != nil {
		return nil
	}
	steps := append([]PrepareStep(nil), stored.Steps...)
	for index := range steps {
		steps[index].Diagnostic = normalizeCursorMCPDiagnostic(steps[index].Diagnostic)
	}
	return steps
}

func (m *Manager) newPreparationAttemptRecorder(taskID, sessionID string) *prepareProgressRecorder {
	preparationID := uuid.NewString()
	startedAt := time.Now().UTC()
	recorder := newPrepareProgressRecorder(m.newProgressCallbackForPreparation(taskID, sessionID, preparationID, startedAt))
	recorder.preparationID = preparationID
	recorder.preparationStartedAt = startedAt
	return recorder
}

type prepareProgressRecorder struct {
	mu                   sync.Mutex
	steps                []PrepareStep
	seededSteps          int
	secretValues         map[string]string
	callback             PrepareProgressCallback
	preparationID        string
	preparationStartedAt time.Time
}

func newPrepareProgressRecorder(callback PrepareProgressCallback) *prepareProgressRecorder {
	return &prepareProgressRecorder{callback: callback}
}

func (r *prepareProgressRecorder) Callback(offset int) PrepareProgressCallback {
	return func(step PrepareStep, stepIndex int, totalSteps int) {
		step = r.sanitizeStep(step)
		absoluteIndex := stepIndex + offset
		r.recordStep(step, absoluteIndex)
		if r.callback != nil {
			r.callback(step, absoluteIndex, totalSteps+offset)
		}
	}
}

// NamedCallback keeps independent runtime steps that each report from index zero.
func (r *prepareProgressRecorder) NamedCallback() PrepareProgressCallback {
	indexes := make(map[string]int)
	var mu sync.Mutex
	return func(step PrepareStep, _, _ int) {
		mu.Lock()
		defer mu.Unlock()
		if index, ok := indexes[step.Name]; ok {
			r.UpdateStep(index, step)
			return
		}
		indexes[step.Name] = r.AppendStep(step)
	}
}

func (r *prepareProgressRecorder) AppendStep(step PrepareStep) int {
	step = r.sanitizeStep(step)
	r.mu.Lock()
	index := len(r.steps)
	r.steps = append(r.steps, step)
	total := len(r.steps)
	callback := r.callback
	r.mu.Unlock()
	if callback != nil {
		callback(step, index, total)
	}
	return index
}

func (r *prepareProgressRecorder) SeedSteps(steps []PrepareStep) {
	if len(steps) == 0 {
		return
	}
	safeSteps := make([]PrepareStep, len(steps))
	for index, step := range steps {
		safeSteps[index] = r.sanitizeStep(step)
	}
	r.mu.Lock()
	if len(r.steps) == 0 {
		r.steps = append(r.steps, safeSteps...)
		r.seededSteps = len(r.steps)
	}
	r.mu.Unlock()
}

// RestoreSteps republishes the prior snapshot under this attempt's identity.
func (r *prepareProgressRecorder) RestoreSteps(steps []PrepareStep) {
	if len(steps) == 0 {
		return
	}
	restored := make([]PrepareStep, len(steps))
	for index, step := range steps {
		restored[index] = r.sanitizeStep(step)
	}
	r.mu.Lock()
	r.steps = restored
	r.seededSteps = 0
	callback := r.callback
	r.mu.Unlock()
	if callback != nil {
		for index, step := range restored {
			callback(step, index, len(restored))
		}
	}
}

func (r *prepareProgressRecorder) UpdateStep(index int, step PrepareStep) {
	step = r.sanitizeStep(step)
	r.mu.Lock()
	if index < 0 || index >= len(r.steps) {
		r.mu.Unlock()
		return
	}
	r.steps[index] = step
	total := len(r.steps)
	callback := r.callback
	r.mu.Unlock()
	if callback != nil {
		callback(step, index, total)
	}
}

func (r *prepareProgressRecorder) Merge(steps []PrepareStep) {
	r.mergeAt(0, steps)
}

func (r *prepareProgressRecorder) mergeAt(offset int, steps []PrepareStep) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for index, step := range steps {
		step = sanitizePrepareStep(step, r.secretValues)
		i := offset + index
		if i >= len(r.steps) {
			r.steps = append(r.steps, step)
			continue
		}
		if r.steps[i].Name == "" {
			r.steps[i] = step
		}
	}
}

func (r *prepareProgressRecorder) SetSecretEnvironment(env map[string]string, approvedKeys []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.secretValues = prepareSecretEnvironmentValues(env, approvedKeys)
	for index, step := range r.steps {
		r.steps[index] = sanitizePrepareStep(step, r.secretValues)
	}
}

func (r *prepareProgressRecorder) sanitizeStep(step PrepareStep) PrepareStep {
	r.mu.Lock()
	secrets := maps.Clone(r.secretValues)
	r.mu.Unlock()
	return sanitizePrepareStep(step, secrets)
}

func (r *prepareProgressRecorder) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.steps)
}

func (r *prepareProgressRecorder) CurrentLen() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.steps) - r.seededSteps
}

func (r *prepareProgressRecorder) Steps() []PrepareStep {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]PrepareStep, len(r.steps))
	copy(out, r.steps)
	return out
}

func (r *prepareProgressRecorder) recordStep(step PrepareStep, index int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for len(r.steps) <= index {
		r.steps = append(r.steps, PrepareStep{})
	}
	r.steps[index] = step
}

// launchBuildExecutorRequest resolves MCP servers, builds the ExecutorCreateRequest,
// and creates the runtime instance.
func (m *Manager) launchBuildExecutorRequest(ctx context.Context, executionID string, reqWithWorktree *LaunchRequest, agentConfig agents.Agent, profileInfo *AgentProfileInfo, mainRepoGitDir, worktreeID, worktreeBranch string, onProgress PrepareProgressCallback) (*ExecutorCreateRequest, *ExecutorInstance, ExecutorBackend, error) {
	ctx = m.launchSecretContext(ctx, reqWithWorktree)
	if reqWithWorktree.LaunchActorUserID == "" {
		reqWithWorktree.LaunchActorUserID, reqWithWorktree.LaunchActorSynthetic = launchActorIdentity(ctx)
	}
	rt, err := m.getExecutorBackend(reqWithWorktree.ExecutorType)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("no runtime configured: %w", err)
	}
	if err := m.resolveAgentAuthMode(reqWithWorktree, agentConfig, profileInfo); err != nil {
		return nil, nil, nil, err
	}
	if err := m.resolveConfiguredLLMProxyIntent(reqWithWorktree, agentConfig); err != nil {
		return nil, nil, nil, err
	}
	if err := m.preflightWorkspaceProviderSlot(ctx, reqWithWorktree, profileInfo); err != nil {
		return nil, nil, nil, err
	}

	env, err := m.buildEnvForExecution(ctx, executionID, reqWithWorktree, agentConfig, profileInfo)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("build launch environment: %w", err)
	}
	applyContainerAgentEnvironment(env, agentConfig, models.ExecutorType(reqWithWorktree.ExecutorType))
	if reqWithWorktree.LLMProxy != nil {
		filterProviderEnvByKeys(env, proxyLaunchStripKeys(reqWithWorktree, agentConfig), nil)
	}

	metadata := buildLaunchMetadata(reqWithWorktree, mainRepoGitDir, worktreeID, worktreeBranch)
	stripCopilotSelectorFromMetadata(metadata)
	var persistedBuiltinBinding, persistedResourceCircuitIdentity any
	hasPersistedBuiltinBinding, hasPersistedResourceCircuitIdentity := false, false
	if reqWithWorktree.SessionID != "" {
		persistedBuiltinBinding, hasPersistedBuiltinBinding = m.retainedExecutionMetadataForSession(
			ctx, reqWithWorktree.SessionID, mcpprofile.BuiltinBindingMetadataKey,
		)
		persistedResourceCircuitIdentity, hasPersistedResourceCircuitIdentity = m.retainedExecutionMetadataForSession(
			ctx, reqWithWorktree.SessionID, MetadataKeyResourceCircuitIdentity,
		)
	}
	mcpMetadata := metadata
	if _, hasBuiltin := metadata[mcpprofile.BuiltinBindingMetadataKey]; !hasBuiltin && hasPersistedBuiltinBinding {
		mcpMetadata = maps.Clone(metadata)
		mcpMetadata[mcpprofile.BuiltinBindingMetadataKey] = persistedBuiltinBinding
	}

	acpMcpServers, err := m.resolveMcpServersForLaunchWithMetadata(ctx, reqWithWorktree, mcpMetadata, agentConfig)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("resolve MCP servers for launch: %w", err)
	}

	var mcpServers []McpServerConfig
	for _, srv := range acpMcpServers {
		mcpServers = append(mcpServers, McpServerConfig{
			Name:               srv.Name,
			URL:                srv.URL,
			Type:               srv.Type,
			Command:            srv.Command,
			Args:               srv.Args,
			Env:                srv.Env,
			Headers:            srv.Headers,
			DefinitionID:       srv.DefinitionID,
			DefinitionRevision: srv.DefinitionRevision,
			Origins:            append([]agentctltypes.McpServerOrigin(nil), srv.Origins...),
		})
	}
	if err := m.applyAuthoritativeKubernetesProfileConfig(ctx, reqWithWorktree, metadata); err != nil {
		return nil, nil, nil, err
	}
	remoteContributions, err := collectRemoteContributions(reqWithWorktree)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(remoteContributions) > 0 {
		metadata[MetadataKeyRemoteContributions] = remoteContributions
	}
	comparisonTargets, err := collectComparisonTargets(reqWithWorktree)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(comparisonTargets) > 0 {
		metadata[MetadataKeyComparisonTargets] = comparisonTargets
	}
	contributionDestinations, err := collectContributionDestinations(reqWithWorktree)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(contributionDestinations) > 0 {
		metadata[MetadataKeyContributionDestinations] = contributionDestinations
	}
	projectRoots, err := projectWritableRoots(reqWithWorktree.ProjectWorkspace)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("resolve agent project write roots: %w", err)
	}

	launchSecrets, err := m.resolveLaunchRuntimeSecrets(ctx, runtimeLaunchBinding{
		taskID: reqWithWorktree.TaskID, sessionID: reqWithWorktree.SessionID, environmentID: reqWithWorktree.TaskEnvironmentID,
		previousID: reqWithWorktree.PreviousExecutionID, executorType: reqWithWorktree.ExecutorType, reuse: reqWithWorktree.WorkspaceReuseRequired,
	}, metadata)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("resolve launch auth token: %w", err)
	}
	// The journal is opened by the agentctl process, so concurrent sessions
	// sharing one task environment must have separate files. A session remains
	// the stable owner across agentctl replacement; the environment fallback is
	// only for callers that do not provide a session identity.
	journalOwnerID := reqWithWorktree.SessionID
	if journalOwnerID == "" {
		journalOwnerID = reqWithWorktree.TaskEnvironmentID
	}

	autoApprove := profileInfo != nil && profileInfo.AutoApprove
	var autoApproveOverride *bool
	if profileInfo != nil {
		autoApproveOverride = boolPtr(profileInfo.AutoApprove)
	}
	// A coordinator session ignores the profile's auto-approve flag and the
	// agentctl auto-approve environment variable: only the exact six
	// coordinator tool names are auto-approved, decided by agentctl's own
	// mode check (docs/specs/coordinator/system-design/copilot.md#permission-policy).
	if reqWithWorktree.McpMode == mcpmode.Coordinator {
		autoApprove = false
		autoApproveOverride = boolPtr(false)
	}
	if reqWithWorktree.McpProfile != nil && reqWithWorktree.McpProfile.ProjectDelegation != nil &&
		reqWithWorktree.McpProfile.ProjectDelegation.Enforced {
		autoApprove = false
		autoApproveOverride = boolPtr(false)
	}

	providerGatewayAuth, providerKeyEnvVar, providerKey := (*acpprovider.GatewayAuth)(nil), "", ""
	if reqWithWorktree.AgentAuthMode != authmode.Executor && reqWithWorktree.LLMProxy == nil {
		providerGatewayAuth, providerKeyEnvVar, providerKey, err = m.resolveProviderGatewayAuth(
			ctx, profileInfo, agentConfig, models.ExecutorType(reqWithWorktree.ExecutorType).Runtime())
		if err != nil {
			return nil, nil, nil, err
		}
	}
	if providerKey != "" && providerKeyEnvVar != "" && reqWithWorktree.LLMProxy == nil {
		if env == nil {
			env = map[string]string{}
		}
		// The profile-declared provider key wins over any inherited value so a
		// stale shell-exported OPENAI_API_KEY cannot shadow it.
		env[providerKeyEnvVar] = providerKey
	}

	if err := validateOfflineBudgetMetadata(metadata); err != nil {
		return nil, nil, nil, err
	}

	pluginRuntimeOptions, pluginRuntimeErr := m.resolveManagedRuntimeCommandOptions(ctx, rt.Name(), agentConfig)
	var openCodePluginRuntime *agentctltypes.OpenCodePluginRuntime
	if pluginRuntimeErr != nil {
		m.logger.Warn("opencode plugin runtime resolution failed", zap.Error(pluginRuntimeErr))
		pluginRuntimeOptions = agents.CommandOptions{}
	} else {
		var pluginSkipReason string
		openCodePluginRuntime, pluginSkipReason = openCodePluginRuntimeFor(
			agentConfig, pluginRuntimeOptions,
		)
		logOpenCodePluginEligibility(m.logger, pluginSkipReason, pluginRuntimeOptions)
	}
	proxyEvidence := proxyRuntimeEvidence(agentConfig, pluginRuntimeOptions, rt.Name())
	if err := validateLLMProxyAdapterRuntime(reqWithWorktree.LLMProxy, agentConfig, proxyEvidence); err != nil {
		return nil, nil, nil, err
	}
	launchWrapper := launchwrapper.Spec{}
	if agentConfig != nil {
		launchWrapper = m.profileLaunchWrapper(profileInfo, agentConfig.ID())
	}
	execReq := &ExecutorCreateRequest{
		InstanceID:                       executionID,
		IsPassthrough:                    reqWithWorktree.IsPassthrough,
		CausingRunID:                     reqWithWorktree.CausingRunID,
		ExecutorType:                     reqWithWorktree.ExecutorType,
		AgentAuthMode:                    reqWithWorktree.AgentAuthMode,
		AgentAuthModeExplicit:            reqWithWorktree.AgentAuthModeExplicit,
		ExecutorProfileConfig:            reqWithWorktree.ExecutorProfileConfig,
		ExecutorProfileResolved:          reqWithWorktree.ExecutorProfileResolved,
		AgentProviderEnvKeys:             agentProviderEnvKeysForPolicy(agentConfig, reqWithWorktree.AgentAuthMode, reqWithWorktree.LLMProxy, remoteauth.ProviderEnvKeys(agentConfig)),
		AgentProviderEnvKeyPrefixes:      providerEnvKeyPrefixesForMode(agentConfig, reqWithWorktree.AgentAuthMode, reqWithWorktree.LLMProxy),
		LLMProxy:                         reqWithWorktree.LLMProxy,
		TaskID:                           reqWithWorktree.TaskID,
		TaskTitle:                        reqWithWorktree.TaskTitle,
		SessionID:                        launchInventorySessionID(reqWithWorktree),
		TaskEnvironmentID:                reqWithWorktree.TaskEnvironmentID,
		WorkspaceID:                      reqWithWorktree.WorkspaceID,
		RepositoryIDs:                    repositoryIDsFromLaunch(reqWithWorktree),
		WorkspaceReuseRequired:           reqWithWorktree.WorkspaceReuseRequired,
		generatedSSHBranchCandidate:      reqWithWorktree.generatedSSHBranchCandidate,
		ForceContextContinuation:         reqWithWorktree.ForceContextContinuation,
		ReplacesNativeConversation:       reqWithWorktree.ReplaceNativeConversation,
		AgentProfileID:                   executionProfileID(reqWithWorktree),
		OfficeAgentProfileID:             reqWithWorktree.AgentProfileID,
		PromptTurnID:                     reqWithWorktree.TurnID,
		WorkspacePath:                    reqWithWorktree.WorkspacePath,
		OriginalWorkspacePath:            reqWithWorktree.OriginalWorkspacePath,
		DeliveryStreamID:                 reqWithWorktree.DeliveryStreamID,
		DeliveryJournalSetAsideID:        reqWithWorktree.DeliveryJournalSetAsideID,
		DeliveryIncarnationID:            reqWithWorktree.DeliveryIncarnationID,
		DeliveryHarnessGeneration:        reqWithWorktree.DeliveryHarnessGeneration,
		CopilotNativeSessionEvents:       m.copilotNativeLaunchAllowed(rt, launchAgentType(agentConfig), reqWithWorktree.DeliveryStreamID),
		SessionNotices:                   m.sessionNoticeLaunchAllowed(reqWithWorktree.DeliveryStreamID),
		DurableJournalHostRoot:           m.dataDir,
		DurableJournalOwnerID:            journalOwnerID,
		WorkspaceSourceRoots:             workspaceSourceRoots(reqWithWorktree.WorkspaceFolders, workspaceRepositorySpecsFromLaunch(reqWithWorktree), reqWithWorktree.ProjectWorkspace),
		ProjectWritableRoots:             projectRoots,
		WorkspaceExcludedRoots:           append([]string(nil), reqWithWorktree.DetachedWorkspaceRoots...),
		TaskWorkspaceRoot:                m.taskWorkspaceRootForLaunch(reqWithWorktree),
		Protocol:                         protocolForAgent(agentConfig),
		CodexAppServerEnabled:            agentConfig != nil && agentConfig.Enabled() && agentConfig.Runtime() != nil && agentConfig.Runtime().Protocol == agent.ProtocolCodexAppServer,
		Env:                              env,
		StateLayout:                      reqWithWorktree.StateLayout,
		StateLayoutKnown:                 reqWithWorktree.StateLayoutKnown,
		PersistStateLayout:               reqWithWorktree.PersistStateLayout,
		DurableStateKeepHashes:           reqWithWorktree.DurableStateKeepHashes,
		DurableStateKeepHashesFn:         reqWithWorktree.DurableStateKeepHashesFn,
		AutoApprovePermissions:           autoApprove,
		AutoApprovePermissionsOverride:   autoApproveOverride,
		Metadata:                         metadata,
		AgentConfig:                      agentConfig,
		ApprovedSecretEnvKeys:            append([]string(nil), reqWithWorktree.ApprovedSecretEnvKeys...),
		McpServers:                       mcpServers,
		PreviousExecutionID:              reqWithWorktree.PreviousExecutionID,
		McpMode:                          reqWithWorktree.McpMode,
		PromptSuggestions:                m.promptSuggestionsForLaunch(ctx, reqWithWorktree.McpMode),
		McpProviders:                     reqWithWorktree.McpProviders,
		McpProfile:                       reqWithWorktree.McpProfile,
		AuthToken:                        launchSecrets.authToken,
		BootstrapNonce:                   launchSecrets.bootstrapNonce,
		AgentctlStartupConfig:            agentctlStartupConfigForExecutor(m.agentctlStartupConfig, reqWithWorktree.ExecutorType, m.taskMemoryRemote.Load()),
		OpenCodePluginRuntime:            openCodePluginRuntime,
		ManagedRuntimeVersion:            pluginRuntimeOptions.ManagedRuntimeVersion,
		ManagedRuntimeFamily:             pluginRuntimeOptions.ManagedRuntimeFamily,
		ManagedRuntimeSource:             pluginRuntimeOptions.ManagedRuntimeSource,
		NativeRuntimeVersion:             pluginRuntimeOptions.NativeRuntimeVersion,
		NativeRuntimeVersionEvidence:     pluginRuntimeOptions.NativeRuntimeVersionEvidence,
		OnProgress:                       onProgress,
		RemoteContributions:              remoteContributions,
		ContributionDestinations:         contributionDestinations,
		ComparisonTargets:                comparisonTargets,
		ProviderGatewayAuth:              providerGatewayAuth,
		AuthPolicy:                       reqWithWorktree.AuthPolicy,
		LocalRuntimeEnv:                  reqWithWorktree.LocalRuntimeEnv,
		LaunchWrapper:                    launchWrapper,
		ManagedRuntimeInstallerEnvDigest: reqWithWorktree.ManagedRuntimeInstallerEnvDigest,
		ManagedRuntimeOwnerUserID:        reqWithWorktree.ManagedRuntimeOwnerUserID,
		LaunchActorUserID:                reqWithWorktree.LaunchActorUserID,
		LaunchActorSynthetic:             reqWithWorktree.LaunchActorSynthetic,
		CopilotAppGrantID:                reqWithWorktree.CopilotAppGrantID,
	}
	execReq.PreferACPV2 = m.prefersACPV2(reqWithWorktree, execReq, rt.Name())
	if reqWithWorktree.LLMProxy != nil {
		if err := validateLLMProxyBinaryOverride(agentConfig, execReq.Env, execReq.LaunchWrapper, execReq.Metadata); err != nil {
			return nil, nil, nil, err
		}
	}
	if reqWithWorktree.ExecutorType == string(models.ExecutorTypePluginRemote) {
		if err := m.preparePluginExecutorLaunch(ctx, execReq, metadata, reqWithWorktree.TaskEnvironmentID); err != nil {
			return nil, nil, nil, err
		}
	}
	if hasPersistedBuiltinBinding {
		// The persisted row is the authority for a retained peer. The launch
		// metadata may carry a current-policy binding for a fresh helper.
		execReq.RetainedBuiltinBinding = persistedBuiltinBinding
	}
	if hasPersistedResourceCircuitIdentity {
		execReq.RetainedResourceCircuitIdentity = persistedResourceCircuitIdentity
	}
	m.wireKubernetesInventoryPersistence(execReq, reqWithWorktree.ExecutorType)
	m.wirePluginExecutorInventoryPersistence(execReq, reqWithWorktree.ExecutorType)

	if err := resolveAndPersistStateLayout(ctx, execReq); err != nil {
		return nil, nil, nil, err
	}

	launchCtx, launchCancel := withLaunchPhaseTimeout(ctx)
	defer launchCancel()
	if err := resumeRemoteInstancePreflight(launchCtx, rt, execReq); err != nil {
		return nil, nil, nil, err
	}

	m.scheduleSSHLaunchWarning(launchCtx, reqWithWorktree, metadata, reqWithWorktree.SessionID)
	if execReq.PluginExecutor != nil {
		if err := m.registerPluginExecutorCallbacks(execReq); err != nil {
			return nil, nil, nil, err
		}
		defer m.unregisterPluginExecutorCallbacks(execReq.InstanceID)
	}

	execInstance, err := rt.CreateInstance(launchCtx, execReq)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to create execution: %w", err)
	}
	return execReq, execInstance, rt, nil
}

func applyContainerAgentEnvironment(env map[string]string, agentConfig agents.Agent, executorType models.ExecutorType) {
	if env == nil || agentConfig == nil || !executorType.Runtime().IsContainerized() {
		return
	}
	runtimeConfig := agentConfig.Runtime()
	if runtimeConfig == nil {
		return
	}
	for key, value := range runtimeConfig.ContainerEnv {
		if _, exists := env[key]; !exists {
			env[key] = value
		}
	}
}

func isDockerExecutorType(executorType string) bool {
	return executorType == string(models.ExecutorTypeLocalDocker) || executorType == string(models.ExecutorTypeRemoteDocker)
}

func resumeRemoteInstancePreflight(ctx context.Context, rt ExecutorBackend, req *ExecutorCreateRequest) error {
	resumer, ok := rt.(RemoteSessionResumer)
	if !ok {
		return nil
	}
	if err := resumer.ResumeRemoteInstance(ctx, req); err != nil {
		return fmt.Errorf("failed remote resume preflight: %w", err)
	}
	return nil
}

// runEnvironmentPreparer runs the environment preparer for the executor type, if one is registered.
// Returns the prepare result (nil if no preparer ran). Does NOT publish PrepareCompleted;
// the caller is responsible for publishing based on the returned result.
func (m *Manager) runEnvironmentPreparer(
	ctx context.Context,
	req *LaunchRequest,
	workspacePath string,
) *EnvPrepareResult {
	return m.runEnvironmentPreparerWithProgress(ctx, req, workspacePath, m.newProgressCallback(req.TaskID, req.SessionID))
}

func (m *Manager) runEnvironmentPreparerWithProgress(
	ctx context.Context,
	req *LaunchRequest,
	workspacePath string,
	onProgress PrepareProgressCallback,
) *EnvPrepareResult {
	if m.preparerRegistry == nil {
		return nil
	}
	// Preparer registry is keyed by ExecutorType (the "local"/"worktree"/
	// "local_docker"/... taxonomy), not Runtime — so executor types that
	// share a runtime backend (local + worktree both run on standalone)
	// can still get distinct preparation logic.
	execType := models.ExecutorType(req.ExecutorType)
	preparer := m.preparerRegistry.Get(execType)
	if preparer == nil && execType == "" {
		// Fall back to LocalPreparer only for a genuinely empty ExecutorType
		// — legacy task rows (e.g. PR-watcher-created tasks without an
		// explicit executor) rely on local environment prep, including
		// missing-branch detection. Typed-but-unregistered values like
		// "remote_docker" intentionally return nil so the caller skips prep
		// rather than running local git operations against a remote executor.
		preparer = m.preparerRegistry.Get(models.ExecutorTypeLocal)
	}
	if preparer == nil {
		return nil
	}
	// The EnvPrepareRequest carries the resolved Runtime (executor.Name),
	// which preparer_script.go uses for runtime-level decisions like
	// picking the default prepare template.
	execName := execType.Runtime()

	// Skip environment preparation for repo-less tasks (e.g. config chat).
	// Preparers assume a repository is available; without one the session
	// falls through to the quick-chat workspace path instead.
	if req.RepositoryPath == "" {
		m.logger.Debug("skipping environment preparer — no repository path",
			zap.String("task_id", req.TaskID),
			zap.String("session_id", req.SessionID),
			zap.String("preparer", preparer.Name()))
		return nil
	}

	prepReq := buildEnvPrepareRequest(req, workspacePath, execName)

	secretValues := prepareSecretEnvironmentValues(req.Env, req.ApprovedSecretEnvKeys)
	safeProgress := func(step PrepareStep, stepIndex, totalSteps int) {
		step = sanitizePrepareStep(step, secretValues)
		if onProgress != nil {
			onProgress(step, stepIndex, totalSteps)
		}
	}
	result, err := preparer.Prepare(ctx, prepReq, safeProgress)
	if err != nil {
		safeErr := &prepareResultError{message: sanitizePrepareText(err.Error(), secretValues), cause: err}
		m.logger.Warn("environment preparation failed",
			zap.String("task_id", req.TaskID),
			zap.String("preparer", preparer.Name()),
			zap.Error(safeErr))
		return &EnvPrepareResult{
			Success:      false,
			ErrorMessage: safeErr.Error(),
			Error:        safeErr,
		}
	}
	if result != nil {
		for index := range result.Steps {
			result.Steps[index] = sanitizePrepareStep(result.Steps[index], secretValues)
		}
		result.ErrorMessage = sanitizePrepareText(result.ErrorMessage, secretValues)
		if result.Error != nil {
			result.Error = &prepareResultError{message: sanitizePrepareText(result.Error.Error(), secretValues), cause: result.Error}
		}
	}
	return result
}

func buildEnvPrepareRequest(req *LaunchRequest, workspacePath string, execName executor.Name) *EnvPrepareRequest {
	repoSetupScript, _ := req.Metadata[MetadataKeyRepoSetupScript].(string)
	prepReq := &EnvPrepareRequest{
		TaskID:                     req.TaskID,
		WorkspaceID:                req.WorkspaceID,
		SessionID:                  req.SessionID,
		TaskEnvironmentID:          req.TaskEnvironmentID,
		TaskTitle:                  req.TaskTitle,
		ExecutorType:               execName,
		WorkspacePath:              workspacePath,
		WorkspaceLayout:            req.WorkspaceLayout,
		NativeWorkspacePath:        req.NativeWorkspacePath,
		WorkspaceRelativePath:      req.WorkspaceRelativePath,
		RepositoryPath:             req.RepositoryPath,
		RepositoryID:               req.RepositoryID,
		TaskRepositoryID:           req.TaskRepositoryID,
		UseWorktree:                req.UseWorktree,
		WorkspaceReuseRequired:     req.WorkspaceReuseRequired,
		AllowBranchReplacement:     req.AllowBranchReplacement,
		WorktreeID:                 req.WorktreeID,
		SetupScript:                req.SetupScript,
		RepoSetupScript:            repoSetupScript,
		BaseBranch:                 req.BaseBranch,
		BaseBranchFallbackPolicy:   req.BaseBranchFallbackPolicy,
		IntegrationRef:             req.IntegrationRef,
		DefaultBranch:              req.DefaultBranch,
		CheckoutBranch:             req.CheckoutBranch,
		PRNumber:                   req.PRNumber,
		QualifiedPRBase:            req.QualifiedPRBase,
		RemoteContribution:         req.RemoteContribution,
		CheckoutOptions:            req.CheckoutOptions,
		ContributionDestination:    req.ContributionDestination,
		WorktreeBranch:             getMetadataString(req.Metadata, MetadataKeyWorktreeBranch),
		WorktreeBranchPrefix:       req.WorktreeBranchPrefix,
		WorktreeBranchTemplate:     req.WorktreeBranchTemplate,
		WorktreeBranchTicket:       req.WorktreeBranchTicket,
		PullBeforeWorktree:         req.PullBeforeWorktree,
		RemoteSyncHandled:          req.RemoteSyncHandled,
		RefreshRepository:          req.RefreshRepository,
		RefreshRepositoryWithState: req.RefreshRepositoryWithState,
		RemoteRefState:             req.RemoteRefState,
		TaskDirName:                req.TaskDirName,
		RepoName:                   req.RepoName,
		BranchSlug:                 req.BranchSlug,
		BranchIdentitySlug:         req.BranchIdentitySlug,
		Env:                        req.Env,
	}
	// Multi-repo: forward the repo list when the launch request carries one.
	// Each per-repo entry inherits the request-level RepoSetupScript when its
	// own is empty so single-repo callers continue to work unchanged.
	if len(req.Repositories) > 0 {
		specs := make([]RepoPrepareSpec, 0, len(req.Repositories))
		for _, r := range req.Repositories {
			setup := r.RepoSetupScript
			if setup == "" {
				setup = repoSetupScript
			}
			specs = append(specs, RepoPrepareSpec{
				TaskRepositoryID:           r.TaskRepositoryID,
				RepositoryID:               r.RepositoryID,
				RepositoryPath:             r.RepositoryPath,
				RepoName:                   r.RepoName,
				CopyFiles:                  r.CopyFiles,
				BaseBranch:                 r.BaseBranch,
				BaseBranchFallbackPolicy:   r.BaseBranchFallbackPolicy,
				IntegrationRef:             r.IntegrationRef,
				DefaultBranch:              r.DefaultBranch,
				CheckoutBranch:             r.CheckoutBranch,
				PRNumber:                   r.PRNumber,
				QualifiedPRBase:            r.QualifiedPRBase,
				RemoteContribution:         r.RemoteContribution,
				CheckoutOptions:            r.CheckoutOptions,
				WorktreeID:                 r.WorktreeID,
				AllowBranchReplacement:     req.AllowBranchReplacement || r.AllowBranchReplacement,
				WorktreeBranchPrefix:       r.WorktreeBranchPrefix,
				WorktreeBranchTemplate:     r.WorktreeBranchTemplate,
				WorktreeBranchTicket:       r.WorktreeBranchTicket,
				PullBeforeWorktree:         r.PullBeforeWorktree,
				RemoteSyncHandled:          r.RemoteSyncHandled,
				RefreshRepository:          r.RefreshRepository,
				RefreshRepositoryWithState: r.RefreshRepositoryWithState,
				RemoteRefState:             r.RemoteRefState,
				RepoSetupScript:            setup,
				BranchSlug:                 r.BranchSlug,
				BranchIdentitySlug:         r.BranchIdentitySlug,
				WorkspaceRelativePath:      r.WorkspaceRelativePath,
				ContributionDestination:    r.ContributionDestination,
			})
		}
		prepReq.Repositories = specs
	}
	return prepReq
}

func safeSpritePreparationSteps(steps []PrepareStep, detail string) []PrepareStep {
	safeSteps := append([]PrepareStep(nil), steps...)
	for index := range safeSteps {
		safeSteps[index].Command = ""
		safeSteps[index].Output = ""
		safeSteps[index].Warning = ""
		safeSteps[index].WarningDetail = ""
		safeSteps[index].Diagnostic = nil
		if safeSteps[index].Status == PrepareStepFailed {
			safeSteps[index].Error = detail
		} else {
			safeSteps[index].Error = ""
		}
	}
	return safeSteps
}

func spriteControllerBootstrapFailureFrom(err error) *BootstrapFailure {
	var failure *BootstrapFailure
	if errors.As(err, &failure) && strings.HasPrefix(failure.SafeClass(), "sprite_controller_") {
		return failure
	}
	return nil
}

func (m *Manager) launchApplyPrepareResult(
	req *LaunchRequest,
	result *EnvPrepareResult,
	workspacePath, mainRepoGitDir, worktreeID, worktreeBranch *string,
) error {
	if result != nil && req != nil {
		secrets := prepareSecretEnvironmentValues(req.Env, req.ApprovedSecretEnvKeys)
		for index := range result.Steps {
			result.Steps[index] = sanitizePrepareStep(result.Steps[index], secrets)
		}
		result.ErrorMessage = sanitizePrepareText(result.ErrorMessage, secrets)
		if result.Error != nil {
			result.Error = &prepareResultError{message: sanitizePrepareText(result.Error.Error(), secrets), cause: result.Error}
		}
	}
	if !result.Success {
		m.eventPublisher.PublishPrepareCompleted(req.SessionID, &PrepareCompletedEventPayload{
			TaskID:               req.TaskID,
			SessionID:            req.SessionID,
			PreparationID:        result.PreparationID,
			PreparationStartedAt: preparationStartedAtString(result.PreparationStartedAt),
			Success:              false,
			ErrorMessage:         result.ErrorMessage,
			Steps:                result.Steps,
		})
		// Prefer the typed chain on result.Error so errors.Is/errors.As reach
		// the underlying sentinel (worktree.ErrBranchCheckedOut, etc.). Fall
		// back to the textual ErrorMessage when the preparer did not supply a
		// typed error. The formatted message is identical in both cases.
		if result.Error != nil {
			displayMessage := result.ErrorMessage
			if displayMessage == "" {
				displayMessage = result.Error.Error()
			}
			return fmt.Errorf("environment preparation failed: %w", &prepareResultError{
				message: displayMessage,
				cause:   result.Error,
			})
		}
		return fmt.Errorf("environment preparation failed: %s", result.ErrorMessage)
	}
	if result.WorkspacePath != "" {
		*workspacePath = result.WorkspacePath
	}
	if result.MainRepoGitDir != "" {
		*mainRepoGitDir = result.MainRepoGitDir
	}
	if result.WorktreeID != "" {
		*worktreeID = result.WorktreeID
	}
	if result.WorktreeBranch != "" {
		*worktreeBranch = result.WorktreeBranch
	}
	return nil
}

func (m *Manager) publishLaunchPrepareCompleted(req *LaunchRequest, result *EnvPrepareResult, recorder *prepareProgressRecorder, workspacePath string, success bool, err error) {
	if req.ACPSessionID != "" && !shouldPrepareEnvironment(req) && recorder.CurrentLen() == 0 {
		return
	}
	if result != nil && !recorder.preparationStartedAt.IsZero() {
		result.Duration = time.Since(recorder.preparationStartedAt)
	}

	steps := recorder.Steps()
	if len(steps) == 0 && result != nil {
		steps = result.Steps
	}

	payload := &PrepareCompletedEventPayload{
		TaskID:               req.TaskID,
		SessionID:            req.SessionID,
		PreparationID:        recorder.preparationID,
		PreparationStartedAt: preparationStartedAtString(recorder.preparationStartedAt),
		Success:              success,
		WorkspacePath:        workspacePath,
		Steps:                steps,
	}
	if result != nil {
		payload.DurationMs = result.Duration.Milliseconds()
		if payload.PreparationID == "" {
			payload.PreparationID = result.PreparationID
		}
		if payload.PreparationStartedAt == "" {
			payload.PreparationStartedAt = preparationStartedAtString(result.PreparationStartedAt)
		}
		if payload.WorkspacePath == "" {
			payload.WorkspacePath = result.WorkspacePath
		}
	}
	if err != nil {
		payload.Success = false
		if failure := spriteControllerBootstrapFailureFrom(err); failure != nil {
			payload.ErrorMessage = failure.SafeDetail()
			payload.Steps = safeSpritePreparationSteps(payload.Steps, failure.SafeDetail())
		} else {
			payload.ErrorMessage = err.Error()
		}
		if result != nil {
			result.Success = false
			result.ErrorMessage = payload.ErrorMessage
			result.Steps = payload.Steps
		}
	}
	m.eventPublisher.PublishPrepareCompleted(req.SessionID, payload)
}

func (m *Manager) publishExecutionPrepareCompleted(execution *AgentExecution, recorder *prepareProgressRecorder, err error) {
	if execution == nil || recorder == nil || (recorder.CurrentLen() == 0 && execution.PrepareResult == nil) {
		return
	}
	result := mergePreparationAttemptResult(execution.PrepareResult, recorder, execution.WorkspacePath)
	execution.PrepareResult = result
	payload := &PrepareCompletedEventPayload{
		TaskID:               execution.TaskID,
		SessionID:            execution.SessionID,
		ExecutionID:          execution.ID,
		PreparationID:        recorder.preparationID,
		PreparationStartedAt: preparationStartedAtString(recorder.preparationStartedAt),
		Success:              result.Success,
		DurationMs:           result.Duration.Milliseconds(),
		WorkspacePath:        result.WorkspacePath,
		Steps:                recorder.Steps(),
	}
	if err != nil {
		payload.Success = false
		if failure := spriteControllerBootstrapFailureFrom(err); failure != nil {
			payload.ErrorMessage = failure.SafeDetail()
			payload.Steps = safeSpritePreparationSteps(payload.Steps, failure.SafeDetail())
		} else {
			payload.ErrorMessage = err.Error()
		}
		result.Success = false
		result.ErrorMessage = payload.ErrorMessage
		result.Steps = payload.Steps
		execution.PrepareResult = result
	}
	m.eventPublisher.PublishPrepareCompleted(execution.SessionID, payload)
	execution.prepareProgressRecorder = nil
}

// Launch launches a new agent for a task. Concurrent calls for the same
// req.SessionID are collapsed via the same singleflight bucket used by
// EnsureWorkspaceExecutionForSession and GetOrEnsureExecution — this closes
// the check-then-act race that previously could spawn a runtime instance,
// fail at executionStore.Add (race), and then have the orchestrator persist
// the orphan execution_id to disk before rollback completed (the original
// agent-execution-id divergence bug).
//
// If req.SessionID is empty (quick chat / pre-session contexts), no
// deduplication key exists and we fall through to direct execution.
func (m *Manager) Launch(ctx context.Context, req *LaunchRequest) (*AgentExecution, error) {
	if req == nil {
		return nil, errors.New("launch request is required")
	}
	if req.ModelSwitchInput && req.ModelSwitchAttemptID == "" {
		req.ModelSwitchAttemptID = uuid.NewString()
	}
	ctx = m.launchSecretContext(ctx, req)
	if err := m.CheckExecutionPolicy(launchPolicyType(req)); err != nil {
		return nil, err
	}
	if req.McpProfile != nil && req.McpProfile.BuiltinPackages != nil {
		if err := m.validateBuiltinOwner(ctx, req.TaskID, req.SessionID, req.WorkspaceID, req.McpProfile); err != nil {
			return nil, err
		}
	}
	if m.executorAdmission != nil {
		var err error
		ctx, err = m.executorAdmission(ctx, req.SessionID, getMetadataString(req.Metadata, "executor_id"), getMetadataString(req.Metadata, MetadataKeyExecutorProfileID))
		if err != nil {
			return nil, err
		}
	}
	if err := m.validateManagedToolPolicyAdmission(ctx, req); err != nil {
		return nil, err
	}
	if err := m.admitExecutionOwner(ctx, req); err != nil {
		return nil, err
	}
	// Required-runtime admission runs after actor/ownership authorization and
	// before preparation credentials, scripts, workspace mutation, or runtime
	// allocation.
	if err := m.ValidateExecutorRuntime(req.ExecutorType); err != nil {
		return nil, err
	}
	if err := m.ensureLaunchTaskNotArchived(ctx, req.TaskID); err != nil {
		return nil, err
	}
	if req.NativeWorkspacePath != "" && !req.AllowBranchReplacement && !nativeWorkspaceDirectoryExists(req.NativeWorkspacePath) {
		return nil, nativeWorkspaceIncompatible()
	}
	// AC-EXECUTORS-SURVIVAL-002.8/002.16: refuse rather than queue or block a
	// launch for a session whose recovery guard is currently held. Checked
	// first, before any activity lease or singleflight coalescing, so a
	// guarded session can never partially acquire launch-path state.
	if req.SessionID != "" {
		if err := m.recoveryGuard.CheckLaunchAllowed(req.SessionID); err != nil {
			if !errors.Is(err, ErrSessionRecoveryGuarded) || !m.settleIdleSpriteControllerLoss(ctx, req) {
				return nil, err
			}
			if err = m.recoveryGuard.CheckLaunchAllowed(req.SessionID); err != nil {
				return nil, err
			}
		}
	}
	if req.SessionID == "" {
		activityLease, err := m.acquireActivity(ctx, activity.KindExecutionStarting)
		if err != nil {
			return nil, err
		}
		transferredActivity := false
		defer func() {
			if !transferredActivity {
				activityLease.Release()
			}
		}()
		activityLease.SetKind(activity.KindExecutionPreparing)
		execution, launchErr := m.launchInternal(ctx, req)
		if launchErr == nil && req.StartAgent {
			m.markAgentStartPending(execution)
			m.trackActivity(executionActivityKey(execution.ID), activityLease)
			transferredActivity = true
		}
		return execution, launchErr
	}
	value, err := m.coalesceSessionLaunch(ctx, req)
	if err != nil {
		return nil, err
	}
	execution := value.(*AgentExecution)
	// Both owners and waiters of the coalesced ensure/launch operation compare
	// the returned execution with the admitted selection before any promotion
	// or agent start.
	if err := m.ValidateExecutionRuntime(ctx, req.SessionID, req.TaskEnvironmentID, req.ExecutorType); err != nil {
		return nil, err
	}
	// If this Launch call joined a workspace-only ensure peer's singleflight
	// slot (EnsureWorkspaceExecutionForSession / GetOrEnsureExecution), the
	// returned execution has no AgentCommand and the orchestrator's subsequent
	// StartAgentProcess() would fail with "no agent command configured".
	// Promote it in place so the agent subprocess can start against the
	// existing agentctl instance.
	if execution.AgentCommand == "" && !workspaceOnlyNoAgentRequest(req) {
		execution, err = m.promoteJoinedWorkspaceExecution(ctx, execution, req)
		if err != nil {
			return nil, err
		}
	}
	if err := validateLaunchInitialPromptInput(execution, req); err != nil {
		return nil, err
	}
	if req.StartAgent {
		activityLease, err := m.acquireActivity(ctx, activity.KindExecutionPreparing)
		if err != nil {
			return nil, err
		}
		m.markAgentStartPending(execution)
		m.trackActivity(executionActivityKey(execution.ID), activityLease)
	}
	execution.bindSuccessorGenerationOwner(ctx, req)
	return execution, nil
}

// promoteJoinedWorkspaceExecution gives a joined workspace-only execution its
// agent command, or replaces it when the request needs a new execution.
func (m *Manager) promoteJoinedWorkspaceExecution(ctx context.Context, execution *AgentExecution, req *LaunchRequest) (*AgentExecution, error) {
	requiresCreation, err := m.joinedWorkspacePromotionRequiresCreation(ctx, execution, req)
	if err != nil {
		return nil, err
	}
	if req.startsSuccessorGeneration() || requiresCreation {
		value, err := m.doCoalescedExecution(ctx, req.SessionID, func(sharedCtx context.Context) (interface{}, error) {
			return m.launchInternal(sharedCtx, req)
		})
		if err != nil {
			return nil, err
		}
		return value.(*AgentExecution), nil
	}
	if err := m.adoptPromotionLLMProxyIntent(ctx, req, execution); err != nil {
		return nil, err
	}
	if err := m.promoteWorkspaceExecution(ctx, execution, req); err != nil {
		return nil, err
	}
	return execution, nil
}

// markAgentStartPending distinguishes a launch that owns an imminent agent
// start from a workspace-only execution. It happens synchronously before
// Launch returns so a concurrent resume cannot mistake the registered runtime
// for stale state while StartAgentProcess is waiting for agentctl readiness.
func (m *Manager) markAgentStartPending(execution *AgentExecution) {
	if execution == nil {
		return
	}
	execution.remoteInstanceLifecycleMu.Lock()
	defer execution.remoteInstanceLifecycleMu.Unlock()
	execution.passthroughLifecycleMu.Lock()
	defer execution.passthroughLifecycleMu.Unlock()
	if m.hasLiveLocalPassthroughLocked(execution) {
		return
	}
	_ = m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
		current.Status = v1.AgentStatusStarting
		current.StartedAt = time.Now()
	})
}

// promoteWorkspaceExecution populates the agent command fields on a
// workspace-only execution so a subsequent StartAgentProcess() can configure
// and start the agent subprocess. Promotion shares the session slot with
// workspace creation and cleanup, and runs its own admission checks.
func (m *Manager) promoteWorkspaceExecution(ctx context.Context, execution *AgentExecution, req *LaunchRequest) error {
	_, err := m.doSerializedExecution(ctx, req.SessionID, func(sharedCtx context.Context) (interface{}, error) {
		if err := m.ensureLaunchSessionStillActive(sharedCtx, req.SessionID, executionAdmissionAgent); err != nil {
			return nil, err
		}
		// Promotion mutates MCP/profile state and admits an authenticated agent
		// process, so the retained execution must satisfy the selected runtime
		// before any of that work.
		if err := m.ValidateExecutionRuntime(sharedCtx, req.SessionID, req.TaskEnvironmentID, req.ExecutorType); err != nil {
			return nil, err
		}
		current, exists := m.executionStore.GetBySessionID(req.SessionID)
		if !exists || current != execution {
			return nil, models.ErrExecutionRotated
		}
		if err := validateLaunchInitialPromptInput(execution, req); err != nil {
			return nil, err
		}
		activityLease, acquireErr := m.acquireActivity(sharedCtx, activity.KindExecutionPreparing)
		if acquireErr != nil {
			return nil, acquireErr
		}
		defer activityLease.Release()
		if execution.AgentCommand != "" {
			return nil, nil
		}
		agentTypeName, profileInfo, err := m.resolveAgentProfile(sharedCtx, req)
		if err != nil {
			return nil, err
		}
		agentConfig, err := m.resolveLaunchableAgent(agentTypeName)
		if err != nil {
			return nil, err
		}
		if !agentConfig.Enabled() {
			return nil, fmt.Errorf("agent type %q is disabled", agentTypeName)
		}
		if err := m.resolveAgentAuthMode(req, agentConfig, profileInfo); err != nil {
			return nil, err
		}
		if err := m.validateMistralVibeLoginAdmission(sharedCtx, agentTypeName, req.ExecutorType, req, agentConfig, profileInfo); err != nil {
			return nil, err
		}

		promotedEnv, err := m.managedGitEnvironmentForPromotion(sharedCtx, execution, req.Env)
		if err != nil {
			return nil, err
		}
		if err := m.prepareBuiltinWorkspaceExecution(sharedCtx, execution, req); err != nil {
			return nil, err
		}
		if len(req.McpProviders) > 0 && !adoptionPreservesPeer(nil, execution) {
			client, releaseClient := execution.AcquireAgentCtlClient()
			defer releaseClient()
			if client == nil {
				return nil, fmt.Errorf("execution %q has no agentctl client for MCP provider promotion", execution.ID)
			}
			if err := m.updateBuiltinProfile(sharedCtx, execution, builtinProviderUpdate(req.McpProviders), func() error { return client.SetMcpProviders(sharedCtx, req.McpProviders) }); err != nil {
				return nil, fmt.Errorf("set MCP providers during workspace execution promotion: %w", err)
			}
		}
		// Re-check after acquiring the slot — a peer Launch may have already
		// promoted while we were waiting.
		if execution.AgentCommand != "" {
			return nil, nil
		}
		releaseOpenCodeAdmission := m.acquireOpenCodeLaunchAdmission(agentTypeName)
		defer releaseOpenCodeAdmission()
		if req.LocalRuntimeSelection == nil {
			req.LocalRuntimeSelection = execution.LocalRuntimeSelection
		}
		if req.AuthPolicy == nil {
			req.AuthPolicy = execution.AuthPolicy
		}
		if req.LocalRuntimeEnv == nil {
			req.LocalRuntimeEnv = cloneStringMap(execution.LocalRuntimeEnv)
		}
		cmds, preferACPV2, err := m.buildPromotedAgentCommand(sharedCtx, req, profileInfo, agentConfig, execution)
		if err != nil {
			return nil, err
		}
		if err := m.ensureLaunchSessionStillActive(sharedCtx, req.SessionID, executionAdmissionAgent); err != nil {
			return nil, err
		}
		execution.AgentCommand = cmds.initial
		execution.ContinueCommand = cmds.continue_
		execution.AgentArgs = cmds.args
		execution.ContinueArgs = cmds.continueArgs
		execution.LaunchWrapper = cmds.wrapper
		execution.OpenCodeRuntime = cmds.openCodeRuntime
		execution.preferACPV2 = preferACPV2
		execution.AuthPolicy = req.AuthPolicy
		authMode := req.AgentAuthMode
		execution.AgentAuthMode = authMode
		execution.AgentAuthModeExplicit = req.AgentAuthModeExplicit || req.LLMProxy != nil
		execution.AgentProviderEnvKeys = agentProviderEnvKeysForPolicy(agentConfig, authMode, req.LLMProxy, remoteauth.ProviderEnvKeys(agentConfig))
		execution.AgentProviderEnvKeyPrefixes = providerEnvKeyPrefixesForMode(agentConfig, authMode, req.LLMProxy)
		execution.setMetadataValue(MetadataKeyAgentAuthMode, string(authMode))
		if req.AgentAuthModeExplicit || req.LLMProxy != nil {
			execution.setMetadataValue(MetadataKeyAgentAuthModeExplicit, true)
		} else {
			execution.deleteMetadataValues(MetadataKeyAgentAuthModeExplicit)
		}
		execution.LocalRuntimeSelection = req.LocalRuntimeSelection
		execution.LocalRuntimeEnv = cloneStringMap(req.LocalRuntimeEnv)
		execution.McpProfile = nil
		if req.McpProfile != nil {
			profile := mcpprofile.Normalize(*req.McpProfile)
			execution.McpProfile = &profile
		}
		execution.ExecutionProfileID = executionProfileID(req)
		if profileInfo != nil {
			execution.CopilotSelectedPlugins = append([]string{}, profileInfo.CopilotSelectedPlugins...)
		}
		if req.ACPSessionID != "" {
			execution.setACPSessionIDIfEmpty(req.ACPSessionID)
		}
		// The admitted launch owns resume intent. A workspace restored from a
		// predecessor must not suppress a fresh successor's initial prompt.
		execution.isResumedSession = req.resumesSession()
		execution.officeWakePrompt.Store(req.resumedOfficeWakePrompt())
		execution.IsPassthrough = req.IsPassthrough
		applyLaunchRepositoryContextToExecution(execution, req)
		progressRecorder := m.newPreparationAttemptRecorder(execution.TaskID, execution.SessionID)
		if execution.PrepareResult != nil {
			progressRecorder.SeedSteps(persistedEnvironmentPrepareSteps(map[string]interface{}{
				"prepare_result": SerializePrepareResult(execution.PrepareResult),
			}))
		}
		execution.TaskScope = req.TaskScope
		execution.setSessionSettingsStartupPolicy(req.SessionSettingsPolicy)
		execution.RequiredNativeConversationID = req.RequiredNativeConversationID
		execution.InterruptedSubmissionID = req.InterruptedSubmissionID
		execution.InterruptedStreamID = req.InterruptedStreamID
		execution.InterruptedHarnessGeneration = req.InterruptedHarnessGeneration
		execution.RestartSynthesizedRestore = req.RestartSynthesizedRestore
		execution.startupRoundAttempt = req.StartupRoundAttempt
		// The workspace-only execution was created before a prompt was admitted.
		// Transfer this launch's prompt payload before StartAgentProcess reads it.
		if err := execution.bindLaunchPromptInput(req); err != nil {
			return nil, err
		}
		if !req.ModelSwitchInput {
			execution.setMetadataValue("task_description", req.TaskDescription)
			execution.setMetadataValue("attachments", append([]MessageAttachment(nil), req.Attachments...))
		}
		execution.setMetadataValue(initialDeliverySubmissionIDMetadataKey, req.InitialDeliverySubmissionID)
		execution.setMetadataValue("session_id", req.SessionID)
		execution.setMetadataValue("prompt_turn_id", req.TurnID)
		execution.promptLifecycleMu.Lock()
		execution.promptTurnID = req.TurnID
		execution.setOfficeRunIDsLocked(req.CausingRunID, req.CausingRunID)
		execution.promptLifecycleMu.Unlock()
		// Project MCP resolves from execution.AgentProfileID, so the selected
		// profile must be in place before materialization. It is persisted only
		// after the final agent-launch admission succeeds.
		previousProfileID := execution.AgentProfileID
		profileChanged := false
		if profileInfo != nil && profileInfo.ProfileID != "" && execution.AgentProfileID != profileInfo.ProfileID {
			execution.AgentProfileID = profileInfo.ProfileID
			profileChanged = true
		}
		if !req.IsPassthrough {
			executorType := req.ExecutorType
			if executorType == "" {
				executorType = execution.ExecutorType
			}
			if !adoptionPreservesPeer(nil, execution) {
				if err := m.materializeRuntimeProjectMCPWithPreparation(sharedCtx, execution, agentConfig, profileInfo, executorType, progressRecorder); err != nil {
					m.publishExecutionPrepareCompleted(execution, progressRecorder, err)
					execution.AgentProfileID = previousProfileID
					execution.AgentCommand = ""
					execution.ContinueCommand = ""
					execution.AgentArgs = nil
					execution.ContinueArgs = nil
					execution.LaunchWrapper = launchwrapper.Spec{}
					execution.isResumedSession = false
					execution.IsPassthrough = false
					return nil, err
				}
			}
			if progressRecorder.CurrentLen() > 0 {
				execution.PrepareResult = mergePreparationAttemptResult(execution.PrepareResult, progressRecorder, execution.WorkspacePath)
				m.publishExecutionPrepareCompleted(execution, progressRecorder, nil)
			}
		} else {
			execution.prepareProgressRecorder = progressRecorder
		}
		if promotedEnv != nil {
			// The admitted launch owns the credentials for the new subprocess.
			execution.setRuntimeEnvironment(promotedEnv)
			// The workspace installer digest predates the promoted environment.
			execution.ManagedRuntimeInstallerEnvDigest = ""
		}
		// A promotion adopts the admitted launch's auth policy and current
		// environment. The overlay carries the newly resolved managed values
		// (or destination-owned values filtered by the policy at start).
		execution.setMetadataValue(runtimeEnvOverlayMetadataKey, cloneStringMap(req.Env))
		// Workspace-only executions can be created from a session row that stores
		// the task assignee. The launch request carries the acting Office identity,
		// so persist it only after the final agent-launch admission succeeds.
		if req.AgentProfileID != "" {
			execution.OfficeAgentProfileID = req.AgentProfileID
			profileChanged = true
		}
		if profileChanged {
			m.persistExecutorRunning(context.WithoutCancel(sharedCtx), execution)
		}
		m.logger.Info("promoted workspace-only execution to agent execution",
			zap.String("execution_id", execution.ID),
			zap.String("session_id", req.SessionID),
			zap.String("agent_profile_id", req.AgentProfileID),
			zap.Bool("resume", req.ACPSessionID != ""))
		return nil, nil
	})
	return err
}

// launchRequestCarriesRetainedEvidence reports whether a cold launch asks to
// reconnect to or resume existing execution state, even when no session cache
// or inventory row is available to prove it.
func launchRequestCarriesRetainedEvidence(req *LaunchRequest) bool {
	if req == nil {
		return false
	}
	return strings.TrimSpace(req.ACPSessionID) != "" ||
		strings.TrimSpace(req.PreviousExecutionID) != "" ||
		(req.IsPassthrough && req.ResumePassthrough)
}

// launchInternal is the body of Launch run inside the per-session singleflight
// slot. Callers must not invoke this directly except via Launch.
func prepareProjectWorkspaceForLaunch(
	prepared *LaunchRequest,
	result *EnvPrepareResult,
	workspacePath *string,
) error {
	if !prepared.UseWorktree || result == nil || !result.Success {
		return fmt.Errorf("agent project requires a prepared local worktree")
	}
	repositoryWorktreePaths, primaryWorktreePath := projectPreparedWorktrees(result, prepared.RepositoryID)
	if primaryWorktreePath == "" || len(repositoryWorktreePaths) == 0 {
		return fmt.Errorf("agent project primary repository worktree is unavailable")
	}
	prepared.ProjectWorkspace.RepositoryWorktreePaths = repositoryWorktreePaths
	*workspacePath = primaryWorktreePath
	prepared.WorkspacePath = *workspacePath
	if _, err := reconcileProjectWorkspace(
		*workspacePath, prepared.ProjectWorkspace.ContextPath,
		prepared.TaskID, prepared.WorkspaceID, prepared.TaskDirName,
	); err != nil {
		return err
	}
	if err := applyAgentProjectInstructions(prepared, primaryWorktreePath); err != nil {
		return err
	}
	return nil
}

func projectPreparedWorktrees(result *EnvPrepareResult, primaryRepositoryID string) ([]string, string) {
	var paths []string
	primaryPath := ""
	if len(result.Worktrees) > 0 {
		for _, repository := range result.Worktrees {
			if repository.WorktreePath == "" {
				continue
			}
			paths = append(paths, repository.WorktreePath)
			if repository.RepositoryID == primaryRepositoryID {
				primaryPath = repository.WorktreePath
			}
		}
		return paths, primaryPath
	}
	if result.WorktreeID != "" && result.WorkspacePath != "" {
		return []string{result.WorkspacePath}, result.WorkspacePath
	}
	return nil, ""
}

// resolveLaunchAgentConfig returns the enabled agent config that may run this
// launch. A workspace-only prepare launch has no agent process, so it has none.
func (m *Manager) resolveLaunchAgentConfig(req *LaunchRequest, agentTypeName string, profileInfo *AgentProfileInfo) (agents.Agent, error) {
	if agentTypeName == "" {
		return nil, nil
	}
	agentConfig, err := m.resolveLaunchableAgent(agentTypeName)
	if err != nil {
		return nil, err
	}
	if !agentConfig.Enabled() {
		return nil, fmt.Errorf("agent type %q is disabled", agentTypeName)
	}
	if err := validateProjectDelegationLaunch(req, profileInfo, agentConfig); err != nil {
		return nil, err
	}
	if err := validateProjectWorkspaceAgent(req, profileInfo, agentConfig); err != nil {
		return nil, err
	}
	if err := validateManagedToolPolicyProvider(req.McpProfile, agentTypeName, agentConfig.Runtime()); err != nil {
		return nil, err
	}
	return agentConfig, nil
}

func (m *Manager) launchInternal(ctx context.Context, req *LaunchRequest) (*AgentExecution, error) {
	release, err := m.admitExecutorCreation(ctx, launchPolicyType(req), getMetadataString(req.Metadata, MetadataKeyExecutorProfileID))
	if err != nil {
		return nil, err
	}
	defer release()
	// Required-runtime admission is repeated before profile resolution so a
	// sibling launch path cannot prepare credentials or workspaces for an
	// unavailable required backend.
	if err := m.ValidateExecutorRuntime(req.ExecutorType); err != nil {
		return nil, err
	}
	// Cold Launch has no cached execution to compare, but a durable row can
	// still describe a retained worker. A resume request is retained evidence
	// even when the row cannot be read; refuse that uncertainty before profile
	// resolution, workspace mutation, or runtime allocation.
	if err := m.ensureDurableExecutionSelectionCompatible(
		ctx, req.SessionID, req.TaskEnvironmentID, req.ExecutorType,
		launchRequestCarriesRetainedEvidence(req),
	); err != nil {
		return nil, err
	}
	m.logger.Debug("launching agent",
		zap.String("task_id", req.TaskID),
		zap.String("agent_profile_id", req.AgentProfileID),
		zap.Bool("use_worktree", req.UseWorktree))

	// 1. Resolve the agent profile to get agent type info
	agentTypeName, profileInfo, err := m.resolveAgentProfile(ctx, req)
	if err != nil {
		return nil, err
	}
	releaseOpenCodeAdmission := m.acquireOpenCodeLaunchAdmission(agentTypeName)
	defer releaseOpenCodeAdmission()

	// 2. Get agent config from registry
	agentConfig, err := m.resolveLaunchAgentConfig(req, agentTypeName, profileInfo)
	if err != nil {
		return nil, err
	}
	if err := m.resolveAgentAuthMode(req, agentConfig, profileInfo); err != nil {
		return nil, err
	}
	// Resolve the selected credential route before replacement checks,
	// environment preparation, setup scripts, or any legacy credential reveal.
	if err := m.resolveConfiguredLLMProxyIntent(req, agentConfig); err != nil {
		return nil, err
	}
	if err := m.restoreAcceptedLLMProxyIntent(ctx, req); err != nil {
		return nil, err
	}

	// 3. Check if session already has an agent running. A workspace-only
	// execution created by EnsureWorkspaceExecutionForSession /
	// GetOrEnsureExecution has no AgentCommand — return it so the outer Launch
	// can promote it instead of erroring as if a real agent were running.
	admissionChecked := false
	if req.SessionID != "" {
		if existingExecution, exists := m.executionStore.GetBySessionID(req.SessionID); exists {
			switch {
			case req.startsSuccessorGeneration() && existingExecution.DeliveryHarnessGeneration < req.DeliveryHarnessGeneration:
				// The retained agentctl instance owns the old generation. Replace it
				// before the successor starts so journal retirement uses the new one.
				if err := m.cleanupStaleExecution(ctx, existingExecution); err != nil {
					return nil, err
				}
			case m.isRetiredLocalExecution(existingExecution):
				if existingExecution.AgentCommand != "" && req.RecoveryAction == "" &&
					!m.isIdleSettledRetiredLocalExecution(existingExecution) {
					return nil, m.runtimeReplacementRecoveryError(existingExecution)
				}
				m.retireStaleLocalExecution(existingExecution)
			case existingExecution.AgentCommand == "":
				freshInputs := workspacePromotionRequiresCreation(existingExecution, req, profileInfo)
				if freshInputs {
					if err := m.validateMistralVibeLoginAdmission(ctx, agentTypeName, req.ExecutorType, req, agentConfig, profileInfo); err != nil {
						return nil, err
					}
					admissionChecked = true
					if err := m.preflightWorkspacePromotion(ctx, existingExecution, req, agentConfig, profileInfo); err != nil {
						return nil, err
					}
					if req.WorkspacePath == "" {
						req.WorkspacePath = existingExecution.WorkspacePath
					}
				}
				if (req.LLMProxy != nil && existingExecution.LLMProxy == nil) || freshInputs {
					if !admissionChecked {
						if err := m.validateMistralVibeLoginAdmission(ctx, agentTypeName, req.ExecutorType, req, agentConfig, profileInfo); err != nil {
							return nil, err
						}
						admissionChecked = true
					}
					if err := m.cleanupWorkspacePromotion(ctx, existingExecution); err != nil {
						return nil, err
					}
					break
				}
				return existingExecution, nil
			default:
				return nil, fmt.Errorf("%w: session %q (execution: %s)", ErrAgentAlreadyRunning, req.SessionID, existingExecution.ID)
			}
		}
	}
	// Admission runs only after the retained-session path has returned, so a
	// live process is not re-evaluated. Check the effective host-local API key
	// before workspace preparation or provider updates begin.
	if !admissionChecked {
		if err := m.validateMistralVibeLoginAdmission(ctx, agentTypeName, req.ExecutorType, req, agentConfig, profileInfo); err != nil {
			return nil, err
		}
	}
	if err := m.prepareManagedGoCacheEnvironment(ctx, req); err != nil {
		return nil, err
	}

	// 4. Resolve workspace path (non-worktree executors use this directly)
	if err := validateWorkspaceFolderExecutor(req.ExecutorType, req.WorkspaceFolders); err != nil {
		return nil, err
	}
	workspacePath, mainRepoGitDir, worktreeID, worktreeBranch := m.launchResolveWorkspacePath(ctx, req)
	if err := validateLaunchWorkspaceAdmissionWithAdoption(ctx, req, workspacePath, m.worktreeMgr); err != nil {
		return nil, err
	}
	managedSources := workspaceSourcesNeedManagedRoot(req)
	if !managedSources {
		if err := m.reconcileWorkspaceSourcesForLaunch(ctx, req, workspacePath); err != nil {
			return nil, err
		}
	}
	progressRecorder := m.launchPreparationRecorder(ctx, req)
	var prepResult *EnvPrepareResult
	completionPublished := false
	completionFailed := false
	publishPrepareCompletion := func(success bool, cause error) {
		if !success && completionPublished && completionFailed {
			return
		}
		m.publishLaunchPrepareCompleted(req, prepResult, progressRecorder, workspacePath, success, cause)
		completionPublished = true
		completionFailed = !success || cause != nil
	}
	if req.ACPSessionID != "" && !shouldPrepareEnvironment(req) {
		progressRecorder.SeedSteps(persistedEnvironmentPrepareSteps(req.Metadata))
	}

	// Compose the request before preparation so setup scripts receive the same
	// final snapshot that the runtime, agent, shell, and terminal will use.
	reqWithWorktree, executionID, err := m.launchPrepareRequest(ctx, req, profileInfo, workspacePath)
	if err != nil {
		publishPrepareCompletion(false, err)
		return nil, err
	}
	applyEnvironmentSetupPrepareScript(&reqWithWorktree)
	if err := m.resolveLLMProxyIntent(&reqWithWorktree, executionID); err != nil {
		publishPrepareCompletion(false, err)
		return nil, err
	}
	if err := m.preflightWorkspaceProviderSlot(ctx, &reqWithWorktree, profileInfo); err != nil {
		publishPrepareCompletion(false, err)
		return nil, err
	}
	finalEnv, err := m.buildEnvForExecution(ctx, executionID, &reqWithWorktree, agentConfig, profileInfo)
	if err != nil {
		publishPrepareCompletion(false, err)
		return nil, err
	}
	if err := applyToolTimeoutFloor(finalEnv, agentConfig, reqWithWorktree.Metadata); err != nil {
		publishPrepareCompletion(false, err)
		return nil, err
	}
	reqWithWorktree.Env = finalEnv
	progressRecorder.SetSecretEnvironment(finalEnv, reqWithWorktree.ApprovedSecretEnvKeys)
	reqWithWorktree.EnvironmentDefinitions = nil
	reqWithWorktree.EnvironmentResolutionRequired = false
	reqWithWorktree.EnvironmentFinalized = true

	// 4b. Run environment preparation (if preparer registered for this executor type).
	// Native ACP resume normally reuses the already-prepared workspace, but a
	// worktree resume must re-enter preparation so a missing branch can be
	// reported and an explicit replacement action can materialize it.
	offset := progressRecorder.Len()
	if shouldPrepareEnvironment(req) {
		prepResult = m.runEnvironmentPreparerWithProgress(ctx, &reqWithWorktree, workspacePath, progressRecorder.Callback(offset))
	} else {
		m.logger.Debug("skipping environment preparation for resumed session",
			zap.String("task_id", req.TaskID),
			zap.String("session_id", req.SessionID))
	}
	if prepResult != nil {
		prepResult.PreparationID = progressRecorder.preparationID
		prepResult.PreparationStartedAt = progressRecorder.preparationStartedAt
		progressRecorder.mergeAt(offset, prepResult.Steps)
		prepResult.Steps = progressRecorder.Steps()
		if err := m.launchApplyPrepareResult(&reqWithWorktree, prepResult, &workspacePath, &mainRepoGitDir, &worktreeID, &worktreeBranch); err != nil {
			publishPrepareCompletion(false, err)
			return nil, err
		}
		// The preparer owns the final workspace location for worktree-backed
		// launches. Keep the executor request in sync with the local launch
		// state; otherwise standalone receives the repository path (or an empty
		// path) that was present before preparation completed.
		reqWithWorktree.WorkspacePath = workspacePath
		// The environment was finalized before the worktree existed, so the
		// artifact folder is set here from the prepared path.
		setTaskArtifactsEnv(reqWithWorktree.Env, reqWithWorktree.ExecutorType, workspacePath)
		if prepResult.WorktreePath != "" {
			metadata := make(map[string]interface{}, len(reqWithWorktree.Metadata)+1)
			maps.Copy(metadata, reqWithWorktree.Metadata)
			metadata[MetadataKeyWorktreePath] = prepResult.WorktreePath
			reqWithWorktree.Metadata = metadata
		}
	}
	if req.NativeWorkspacePath != "" && prepResult == nil {
		err := nativeWorkspaceIncompatible()
		publishPrepareCompletion(false, err)
		return nil, err
	}
	if managedSources {
		workspacePath, err = m.prepareManagedWorkspaceSources(ctx, &reqWithWorktree, prepResult, workspacePath)
		if err != nil {
			publishPrepareCompletion(false, err)
			return nil, err
		}
	}
	if reqWithWorktree.ProjectWorkspace != nil {
		if err := prepareProjectWorkspaceForLaunch(&reqWithWorktree, prepResult, &workspacePath); err != nil {
			publishPrepareCompletion(false, err)
			return nil, err
		}
	}

	if req.NativeWorkspacePath != "" && workspacePath != req.NativeWorkspacePath {
		err := nativeWorkspaceIncompatible()
		publishPrepareCompletion(false, err)
		return nil, err
	}

	// 6b. Deploy per-profile skills + custom prompt (ADR 0005 Wave A).
	// Best-effort: a deploy failure is logged but does not abort the launch
	// — the agent can still start with whatever skills were already on disk.
	m.runSkillDeploy(ctx, req, &reqWithWorktree)

	// 7. Build runtime request and create instance (agent not started yet)
	if policy, localEnv, _, _, err := m.applyLocalRuntimeCommand(
		ctx, &reqWithWorktree, agentConfig, models.ExecutorType(reqWithWorktree.ExecutorType).Runtime(), nil, nil,
		reqWithWorktree.RuntimeAdapterVersion,
		reqWithWorktree.RequiredNativeConversationID != "" || reqWithWorktree.ACPSessionID != "",
	); err != nil {
		publishPrepareCompletion(false, err)
		return nil, err
	} else {
		reqWithWorktree.AuthPolicy = policy
		reqWithWorktree.LocalRuntimeEnv = localEnv
	}
	var runtimeProgress PrepareProgressCallback
	if shouldPrepareEnvironment(req) {
		runtimeProgress = progressRecorder.Callback(progressRecorder.Len())
		if reqWithWorktree.ExecutorType == string(models.ExecutorTypeKubernetes) {
			runtimeProgress = progressRecorder.NamedCallback()
		}
	}
	generatedSSHBranch := prepResult != nil && prepResult.generatedSSH.name != ""
	reqWithWorktree.generatedSSHBranchCandidate = generatedSSHBranch
	execReq, execInstance, rt, err := m.launchBuildExecutorRequest(ctx, executionID, &reqWithWorktree, agentConfig, profileInfo, mainRepoGitDir, worktreeID, worktreeBranch, runtimeProgress)
	if err != nil {
		publishPrepareCompletion(false, err)
		return nil, err
	}
	if strictErr := strictEnvironmentSetupPrepareFailure(&reqWithWorktree, progressRecorder.Steps()); strictErr != nil {
		rollbackErr := m.stopLaunchRuntimeOnRollback(context.WithoutCancel(ctx), rt, execInstance, nil)
		if execInstance != nil && execInstance.Client != nil {
			execInstance.Client.Close()
		}
		err = errors.Join(strictErr, rollbackErr)
		publishPrepareCompletion(false, err)
		return nil, err
	}
	var proxyClient *agentctlclient.Client
	if execInstance != nil {
		proxyClient = execInstance.Client
	}
	if proxyErr := m.admitLLMProxyLaunch(ctx, proxyClient, reqWithWorktree.LLMProxy); proxyErr != nil {
		rollbackErr := m.stopLaunchRuntimeOnRollback(context.WithoutCancel(ctx), rt, execInstance, nil)
		if execInstance != nil && execInstance.Client != nil {
			execInstance.Client.Close()
		}
		err = errors.Join(proxyErr, rollbackErr)
		publishPrepareCompletion(false, err)
		return nil, err
	}
	if identityErr := validateCreatedExecutionIdentity(reqWithWorktree.ExecutorType, rt, execInstance); identityErr != nil {
		rollbackErr := m.stopLaunchRuntimeOnRollback(context.WithoutCancel(ctx), rt, execInstance, nil)
		err = errors.Join(identityErr, rollbackErr)
		publishPrepareCompletion(false, err)
		return nil, err
	}
	if projectionErr := reconcileLaunchWorkspace(ctx, rt, &reqWithWorktree, execInstance); projectionErr != nil {
		rollbackErr := m.stopLaunchRuntimeOnRollback(context.WithoutCancel(ctx), rt, execInstance, nil)
		err = errors.Join(fmt.Errorf("reconstruct remote workspace repositories: %w", projectionErr), rollbackErr)
		publishPrepareCompletion(false, err)
		return nil, err
	}

	// Remote executors clone the workspace inside the
	// container, so the worktree path's host-side copy_files never ran.
	// Ship the bytes through agentctl now that the instance is up. The
	// worktree path is already gated by reqWithWorktree.UseWorktree, so
	// it's safe to skip when that's true. For multi-repo launches, use each
	// repository's materialized workspace path.
	if !reqWithWorktree.UseWorktree && execInstance != nil && execInstance.Client != nil {
		shipRemoteCopyfilesForLaunch(ctx, m.logger, &reqWithWorktree, execInstance.Client, runtimeProgress, progressRecorder)
	}

	// Run approved remote environment setup after every repository is
	// materialized and before the agent process starts.
	if setupErr := m.runEnvironmentSetupStage(ctx, &reqWithWorktree, execInstance, workspacePath, progressRecorder); setupErr != nil {
		rollbackErr := m.stopLaunchRuntimeOnRollback(context.WithoutCancel(ctx), rt, execInstance, nil)
		if execInstance != nil && execInstance.Client != nil {
			execInstance.Client.Close()
		}
		err = errors.Join(setupErr, rollbackErr)
		m.publishLaunchPrepareCompleted(req, prepResult, progressRecorder, workspacePath, false, err)
		return nil, err
	}

	// Build the in-memory AgentExecution from the runtime instance. Extracted
	// to keep launchInternal under the cyclomatic-complexity budget.
	execution, err := m.buildExecutionFromInstance(ctx, &reqWithWorktree, execReq, execInstance, rt, profileInfo, agentConfig, prepResult)
	if err != nil {
		// Command resolution failed (e.g. a configured command_prefix could not
		// be tokenised). The execution isn't built yet, so stop the runtime
		// instance directly to avoid leaking it, then fail closed.
		if rt != nil && execInstance != nil {
			cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if stopErr := m.stopLaunchRuntimeOnRollback(cleanupCtx, rt, execInstance, nil); stopErr != nil {
				m.logger.Warn("failed to stop runtime instance after command resolution error",
					zap.Error(stopErr))
			}
			cancel()
		}
		if execInstance != nil && execInstance.Client != nil {
			execInstance.Client.Close()
		}
		publishPrepareCompletion(false, err)
		return nil, err
	}
	if !reqWithWorktree.IsPassthrough && !adoptionPreservesPeer(execInstance, execution) {
		if err := m.materializeRuntimeProjectMCPWithPreparation(ctx, execution, agentConfig, profileInfo, reqWithWorktree.ExecutorType, progressRecorder); err != nil {
			publishPrepareCompletion(false, err)
			m.rollbackLaunchExecution(ctx, rt, execInstance, execution, "project MCP materialization failed")
			return nil, err
		}
	}
	prepResult = mergePreparationAttemptResult(prepResult, progressRecorder, workspacePath)
	execution.PrepareResult = prepResult
	if reqWithWorktree.IsPassthrough {
		execution.prepareProgressRecorder = progressRecorder
	} else {
		publishPrepareCompletion(prepResult == nil || prepResult.Success, nil)
	}

	// Track + persist + publish. Returns the rollback error if Add lost a race.
	if err := m.registerAndPublishExecution(ctx, execution, rt, execInstance, req.SessionID); err != nil {
		publishPrepareCompletion(false, err)
		return nil, err
	}
	m.recordLaunchEnvironment(ctx, execution, &reqWithWorktree)
	if reqWithWorktree.LLMProxy != nil {
		if err := m.provisionLLMProxy(ctx, execution, reqWithWorktree.LLMProxy); err != nil {
			if failure := bootstrapFailureFor(execution, err); failure != nil {
				err = failure
			}
			publishPrepareCompletion(false, err)
			m.revokeLLMProxyBinding(context.WithoutCancel(ctx), execution)
			m.rollbackRegisteredLaunch(rt, execInstance, execution, "llm proxy provisioning failed")
			return nil, err
		}
	}
	m.logger.Debug("agentctl execution created (agent not started)",
		zap.String("execution_id", execution.ID),
		zap.String("task_id", req.TaskID),
		zap.Stringer("runtime", execution.RuntimeName))

	return execution, nil
}

func validateProjectDelegationPolicyShape(req *LaunchRequest, policy *mcpprofile.ProjectDelegationPolicy) error {
	if req == nil || policy == nil || !policy.Enforced {
		return nil
	}
	if err := policy.Validate(); err != nil {
		return err
	}
	if req.McpProfile == nil || req.McpProfile.Surface != mcpprofile.SurfaceProjectCoordinator {
		return errors.New("enforced project delegation requires the project coordinator MCP surface")
	}
	return nil
}

func validateProjectDelegationLaunch(req *LaunchRequest, profileInfo *AgentProfileInfo, agentConfig agents.Agent) error {
	if req == nil || req.McpProfile == nil || req.McpProfile.ProjectDelegation == nil || !req.McpProfile.ProjectDelegation.Enforced {
		return nil
	}
	if err := validateProjectDelegationPolicyShape(req, req.McpProfile.ProjectDelegation); err != nil {
		return err
	}
	if req.IsPassthrough || (profileInfo != nil && profileInfo.CLIPassthrough) {
		return errors.New("enforced project coordinator must use ACP session mode")
	}
	if agentConfig == nil || agentConfig.ID() != agents.CopilotACPAgentID {
		return errors.New("enforced project delegation is not verified for this coordinator provider")
	}
	return validateDelegationProfile(profileInfo)
}

func validateDelegationProfile(profileInfo *AgentProfileInfo) error {
	if profileInfo == nil {
		return errors.New("enforced project coordinator profile is unavailable")
	}
	if len(profileInfo.CLIFlags) > 0 {
		return errors.New("enforced project delegation rejects profile CLI flags")
	}
	if strings.TrimSpace(profileInfo.CommandPrefix) != "" {
		return errors.New("enforced project delegation rejects profile command prefixes")
	}
	if len(profileInfo.CopilotSelectedPlugins) > 0 {
		return errors.New("enforced project delegation rejects selected plugins")
	}
	if len(profileInfo.MCPSelectedServers) > 0 {
		return errors.New("enforced project delegation rejects selected MCP servers")
	}
	return nil
}

func projectDelegationFlagTokens(policy *mcpprofile.ProjectDelegationPolicy) []string {
	if policy == nil || !policy.Enforced {
		return nil
	}
	tokens := []string{"--available-tools"}
	for _, toolName := range policy.AllowedTools {
		if strings.TrimSpace(toolName) == "" {
			continue
		}
		tokens = append(tokens, "kandev-"+toolName)
	}
	return append(tokens, "--disable-builtin-mcps", "--deny-tool", "shell", "write")
}

func validateProjectWorkspaceAgent(req *LaunchRequest, profileInfo *AgentProfileInfo, agentConfig agents.Agent) error {
	if req == nil || req.ProjectWorkspace == nil {
		return nil
	}
	if req.IsPassthrough || (profileInfo != nil && profileInfo.CLIPassthrough) {
		return fmt.Errorf("agent project profiles must use ACP session workspace access")
	}
	capability, supported := agentConfig.(agents.ProjectWorkspaceDirectoriesAgent)
	if !supported || !capability.SupportsProjectWorkspaceDirectories() {
		return fmt.Errorf("the selected agent cannot receive project workspace write access")
	}
	return nil
}

func applyAgentProjectInstructions(req *LaunchRequest, primaryWorktreePath string) error {
	if req == nil || req.ProjectWorkspace == nil {
		return nil
	}
	tier := req.ProjectWorkspace.Tier
	if tier != "coordinator" && tier != "economy" && tier != "frontier" {
		return fmt.Errorf("agent project tier is unavailable for launch instructions")
	}
	req.TaskDescription = sysprompt.InjectAgentProjectInstructions(
		req.TaskDescription,
		sysprompt.AgentProjectInstructions(
			tier,
			req.ProjectWorkspace.ContextPath,
			primaryWorktreePath,
			req.ProjectWorkspace.RepositoryWorktreePaths,
		),
	)
	if req.Metadata == nil {
		req.Metadata = make(map[string]interface{})
	}
	req.Metadata["task_description"] = req.TaskDescription
	return nil
}

func (m *Manager) admitExecutionOwner(ctx context.Context, req *LaunchRequest) error {
	if req == nil || req.Owner.Kind != ExecutionOwnerRun {
		return nil
	}
	admission := req.OwnerAdmission
	if admission == nil {
		admission = m.ownerAdmission
	}
	if admission == nil {
		return fmt.Errorf("execution owner %q has no admission provider", req.Owner.Kind)
	}
	return admission.AdmitExecution(ctx, req.Owner)
}

func executionOwnerKind(execution *AgentExecution) ExecutionOwnerKind {
	if execution == nil {
		return ""
	}
	if execution.RunID != "" || execution.RunSessionID != "" {
		return ExecutionOwnerRun
	}
	if execution.TaskID != "" || execution.SessionID != "" {
		return ExecutionOwnerTask
	}
	return ""
}

// validateLaunchWorkspaceAdmission checks host-side repository identity before
// any durable folder or repository links are reconciled. A linked worktree is
// valid when its Git common directory matches the selected repository. Remote
// executors own a different filesystem and perform their checks in the
// executor backend instead.
func validateLaunchWorkspaceAdmission(ctx context.Context, req *LaunchRequest, workspacePath string) error {
	return validateLaunchWorkspaceAdmissionWithAdoption(ctx, req, workspacePath, nil)
}

func validateLaunchWorkspaceAdmissionWithAdoption(ctx context.Context, req *LaunchRequest, workspacePath string, manager *worktree.Manager) error {
	if req == nil {
		return nil
	}
	if err := validateWorkspaceFolderExecutor(req.ExecutorType, req.WorkspaceFolders); err != nil {
		return err
	}
	if workspacePath == "" || models.IsRemoteExecutorType(models.ExecutorType(req.ExecutorType)) {
		return nil
	}
	if req.ExecutorType != string(models.ExecutorTypeLocal) &&
		req.ExecutorType != legacyExecutorTypeLocalPC &&
		(req.ExecutorType != string(models.ExecutorTypeWorktree) || req.ACPSessionID == "") {
		return nil
	}
	repositories := workspaceRepositorySpecsFromLaunch(req)
	if len(repositories) == 0 {
		return nil
	}
	if workspaceSourcesNeedManagedRoot(req) && workspaceRepositoryLinksSupported(req.ExecutorType) {
		// The launch may still be rooted at the primary checkout before local
		// preparation creates the task root. Validate the durable sources here;
		// the managed root and its links are materialized immediately afterward.
		for _, repository := range repositories {
			if err := validateLocalRepositoryWorkspace(ctx, repository.RepositoryPath, repository.RepositoryPath); err != nil {
				return launchRepositoryValidationError(repository, err)
			}
		}
		return nil
	}
	for index, repository := range repositories {
		if err := validateLaunchRepositoryWorkspace(ctx, manager, req, repository, workspacePath, repositories, index); err != nil {
			return err
		}
	}
	if workspaceRepositoryLinksSupported(req.ExecutorType) {
		return validateRepositoryLinkNames(workspacePath, req.WorkspaceLayout, repositories)
	}
	return nil
}

func validateLaunchRepositoryWorkspace(ctx context.Context, manager *worktree.Manager, req *LaunchRequest, repository WorkspaceRepositorySpec, workspacePath string, repositories []WorkspaceRepositorySpec, index int) error {
	candidates := launchRepositoryValidationCandidates(ctx, manager, req, workspacePath, repositories, index)
	if localSecondaryRepository(req.ExecutorType, workspacePath, repositories, index) {
		if err := validateLocalSecondaryCheckout(ctx, candidates[0], repository); err != nil {
			return launchRepositoryValidationError(repository, err)
		}
		return nil
	}
	adoptionRoot := workspacePath
	if index > 0 && req.NativeWorkspacePath != "" && req.WorkspaceLayout == workspaceLayoutRepository {
		adoptionRoot = filepath.Dir(req.NativeWorkspacePath)
	}
	var validationErr error
	for _, candidate := range candidates {
		// Missing resume checkouts reach the preparer's typed branch-recovery checks.
		if shouldDeferMissingWorktreeResumeValidation(req, candidate) {
			return nil
		}
		if manager != nil && req.ExecutorType == string(models.ExecutorTypeWorktree) {
			adopted, err := validateAdoptedLaunchWorkspace(ctx, manager, req, repository, adoptionRoot)
			if err != nil || adopted {
				return err
			}
		}
		validationErr = validateLocalRepositoryWorkspace(ctx, candidate, repository.RepositoryPath)
		if validationErr == nil {
			return nil
		}
	}
	return launchRepositoryValidationError(repository, validationErr)
}

func launchRepositoryValidationCandidates(ctx context.Context, manager *worktree.Manager, req *LaunchRequest, workspacePath string, repositories []WorkspaceRepositorySpec, index int) []string {
	if req.NativeWorkspacePath != "" && req.WorkspaceLayout == workspaceLayoutRepository {
		if index == 0 {
			return []string{req.NativeWorkspacePath}
		}
		if id := repositories[index].WorktreeID; manager != nil && id != "" {
			if wt, err := manager.GetByID(ctx, id); err == nil && wt != nil && wt.Path != "" {
				return []string{wt.Path}
			}
		}
		return workspaceRepositoryValidationCandidates(filepath.Dir(req.NativeWorkspacePath), workspaceLayoutTaskRoot, repositories, index)
	}
	return workspaceRepositoryValidationCandidates(workspacePath, req.WorkspaceLayout, repositories, index)
}

func launchRepositoryValidationError(repository WorkspaceRepositorySpec, err error) error {
	return describeMissingRepositoryPath(repository, fmt.Errorf("validate launch workspace repository %q: %w", repository.RepositoryID, err))
}

func describeMissingRepositoryPath(repository WorkspaceRepositorySpec, err error) error {
	var missing *os.PathError
	if !errors.Is(err, os.ErrNotExist) || !errors.As(err, &missing) {
		return err
	}
	message := fmt.Sprintf("repository %q (%s) path does not exist: %s", repository.RepoName, repository.RepositoryID, missing.Path)
	if missing.Path == "" && repository.WorkspaceRelativePath != "" {
		message = fmt.Sprintf("workspace relative path %q is invalid or escapes the task root", repository.WorkspaceRelativePath)
	}
	return &prepareResultError{message: message, cause: err}
}

func localSecondaryRepository(executorType, workspacePath string, repositories []WorkspaceRepositorySpec, index int) bool {
	return index > 0 && workspaceRepositoryLinksSupported(executorType) && repositories[index].WorkspaceRelativePath == "" &&
		sameDirectory(workspacePath, repositories[0].RepositoryPath)
}

func validateLocalSecondaryCheckout(ctx context.Context, candidate string, repository WorkspaceRepositorySpec) error {
	if err := validateLocalRepositoryWorkspace(ctx, repository.RepositoryPath, repository.RepositoryPath); err != nil {
		return err
	}
	_, err := worktree.DirectoryLinkRequired(ctx, candidate, repository.RepositoryPath)
	if errors.Is(err, worktree.ErrWorkspacePathOccupied) {
		return permanentLocalWorkspaceReuseRefusal("the workspace entry does not point to the selected checkout")
	}
	if err != nil {
		return localWorkspaceInspectionFailure("inspect workspace entry", err)
	}
	return nil
}

func validateAdoptedLaunchWorkspace(ctx context.Context, manager *worktree.Manager, req *LaunchRequest, repository WorkspaceRepositorySpec, workspacePath string) (bool, error) {
	if repository.WorktreeID == "" {
		return false, nil
	}
	wt, err := manager.GetByID(ctx, repository.WorktreeID)
	if err != nil || wt == nil {
		return false, err
	}
	adopted, err := manager.ValidateWorkspaceAdoptionForReuse(ctx, worktree.CreateRequest{
		TaskEnvironmentID: req.TaskEnvironmentID, RepositoryID: repository.RepositoryID,
		WorktreeID: repository.WorktreeID, BranchSlug: repository.BranchSlug,
		BranchIdentitySlug: repository.BranchIdentitySlug,
	}, wt.Path)
	if err != nil || !adopted {
		return adopted, err
	}
	if workspacePath != wt.Path && workspacePath != filepath.Dir(wt.Path) {
		return false, models.ErrWorkspaceAdoptionStale
	}
	return true, nil
}

// workspaceRepositoryEntryName returns the directory segment below the task
// root that holds a repository's checkout. A launch spec carries the
// repository's display name, which may contain path separators or a drive
// letter; the worktree manager sanitizes it before creating the directory, so
// admission has to resolve the same segment or it inspects a path that was
// never written. An unusable name is left as-is for the caller to reject.
func workspaceRepositoryEntryName(repoName string) string {
	if sanitized := worktree.SanitizeRepoDirName(repoName); sanitized != "" {
		return sanitized
	}
	return repoName
}

func shouldDeferMissingWorktreeResumeValidation(req *LaunchRequest, workspacePath string) bool {
	if req == nil || req.ExecutorType != string(models.ExecutorTypeWorktree) || req.ACPSessionID == "" || workspacePath == "" {
		return false
	}
	_, err := os.Stat(workspacePath)
	return errors.Is(err, os.ErrNotExist)
}

// retainedExecutionMetadataForSession reads one exact persisted metadata value
// from a session's live runtime row. Only an adopted peer may restore it.
func (m *Manager) retainedExecutionMetadataForSession(ctx context.Context, sessionID, key string) (any, bool) {
	if m == nil || sessionID == "" || key == "" {
		return nil, false
	}
	reader, ok := m.runningWriter.(executorRunningReader)
	if !ok {
		return nil, false
	}
	running, err := reader.GetExecutorRunningBySessionID(ctx, sessionID)
	if err != nil || running == nil || running.Metadata == nil {
		return nil, false
	}
	value, found := running.Metadata[key]
	return value, found
}

func launchAgentType(agentConfig agents.Agent) string {
	if agentConfig == nil {
		return ""
	}
	return agentConfig.ID()
}

// buildExecutionFromInstance turns the spawned ExecutorInstance + request shape
// into an in-memory *AgentExecution ready for Add. Pulled out of launchInternal
// to keep the orchestration loop's cyclomatic complexity within the linter budget.
func (m *Manager) buildExecutionFromInstance(
	ctx context.Context,
	req *LaunchRequest,
	execReq *ExecutorCreateRequest,
	execInstance *ExecutorInstance,
	rt ExecutorBackend,
	profileInfo *AgentProfileInfo,
	agentConfig agents.Agent,
	prepResult *EnvPrepareResult,
) (*AgentExecution, error) {
	if req.CandidateExecutionID != "" && execInstance.InstanceID != req.CandidateExecutionID {
		return nil, fmt.Errorf("restore candidate execution %q cannot adopt retained execution %q", req.CandidateExecutionID, execInstance.InstanceID)
	}
	execution := execInstance.ToAgentExecution(execReq)
	execution.LLMProxy = execReq.LLMProxy
	execution.ExecutionProfileID = executionProfileID(req)
	m.applyCopilotNativeLaunchCapability(execution, rt, execReq.DeliveryStreamID)
	if profileInfo != nil {
		execution.CopilotSelectedPlugins = append([]string{}, profileInfo.CopilotSelectedPlugins...)
	}
	execution.SessionID = req.SessionID
	execution.TaskScope = req.TaskScope
	execution.setSessionSettingsStartupPolicy(req.SessionSettingsPolicy)
	execution.RequiredNativeConversationID = req.RequiredNativeConversationID
	execution.suppressBootStatusMessage = req.SuppressBootStatusMessage
	execution.startupRoundAttempt = req.StartupRoundAttempt
	execution.officeWakePrompt.Store(req.resumedOfficeWakePrompt())
	execution.InterruptedSubmissionID = req.InterruptedSubmissionID
	execution.InterruptedStreamID = req.InterruptedStreamID
	execution.InterruptedHarnessGeneration = req.InterruptedHarnessGeneration
	execution.RestartSynthesizedRestore = req.RestartSynthesizedRestore
	if err := execution.bindLaunchPromptInput(req); err != nil {
		return nil, err
	}
	execution.ResumeAttemptID = ResumeAttemptIDFromContext(ctx)
	execution.RuntimeName = rt.Name()
	execution.McpProfile = nil
	if req.McpProfile != nil {
		profile := mcpprofile.Normalize(*req.McpProfile)
		execution.McpProfile = &profile
	} else {
		execution.McpProfile = restoreMcpProfileContext(execution.metadata)
	}
	execution.WorkspaceID = req.WorkspaceID
	if instanceReusesExistingProcess(execInstance) {
		if err := m.restoreProviderMCPMetadata(ctx, execution); err != nil {
			return nil, err
		}
	}
	execution.RunID = req.Owner.RunID
	execution.RunSessionID = req.Owner.RunSessionID
	execution.RunAttempt = req.Owner.Attempt
	execution.Owner = req.Owner
	execution.OwnerAdmission = req.OwnerAdmission
	if req.Owner.AgentProfileID != "" {
		execution.OfficeAgentProfileID = req.Owner.AgentProfileID
	}
	if req.ACPSessionID != "" {
		execution.setACPSessionID(req.ACPSessionID)
	}
	execution.PrepareResult = prepResult
	if prepResult != nil && !req.resumesSession() && execInstance != nil && execInstance.generatedSSHBranchCreated {
		execution.generatedSSH = prepResult.generatedSSH
	}
	if req.resumesSession() {
		execution.isResumedSession = true
	}
	execution.IsPassthrough = req.IsPassthrough
	execution.preferACPV2 = execReq.PreferACPV2
	m.populateLaunchTurnChangeCheckouts(ctx, execution)
	// Use the resolved runtime (set from rt.Name() above), matching
	// promoteWorkspaceExecution's call site rather than re-deriving from the
	// requested ExecutorType.
	preferNative := m.preferNativeBinary(agentConfig, execution.RuntimeName, execReq.Metadata)
	cmds, err := m.buildExecutionAgentCommand(ctx, req, execReq, profileInfo, agentConfig, execution.RuntimeName, preferNative)
	if err != nil {
		return nil, err
	}
	execution.AgentCommand = cmds.initial
	execution.ContinueCommand = cmds.continue_
	execution.AgentArgs = cmds.args
	execution.ContinueArgs = cmds.continueArgs
	execution.LaunchWrapper = cmds.wrapper
	execution.OpenCodeRuntime = cmds.openCodeRuntime
	execution.LocalRuntimeSelection = req.LocalRuntimeSelection
	execution.LocalRuntimeEnv = cloneStringMap(req.LocalRuntimeEnv)
	return execution, nil
}

func (m *Manager) buildExecutionAgentCommand(
	ctx context.Context, req *LaunchRequest, execReq *ExecutorCreateRequest, profile *AgentProfileInfo,
	agentConfig agents.Agent, runtime agentruntime.Runtime, preferNative bool,
) (agentCommands, error) {
	if agentConfig == nil {
		return agentCommands{}, nil
	}
	// Use the exact selection that admission validated. Re-resolving here
	// could start a different package or family after executor preparation.
	// Retained/legacy recovery requests that carry no runtime identity fall
	// back to the resolver once; cold launches always carry one.
	if execReq.ManagedRuntimeVersion == "" && execReq.ManagedRuntimeFamily == "" &&
		execReq.NativeRuntimeVersion == "" && execReq.NativeRuntimeVersionEvidence == "" {
		return m.buildAgentCommandWithContext(ctx, req, profile, agentConfig, runtime, preferNative)
	}
	effective := agents.CommandOptions{
		ManagedRuntimeVersion:        execReq.ManagedRuntimeVersion,
		ManagedRuntimeFamily:         execReq.ManagedRuntimeFamily,
		ManagedRuntimeSource:         execReq.ManagedRuntimeSource,
		NativeRuntimeVersion:         execReq.NativeRuntimeVersion,
		NativeRuntimeVersionEvidence: execReq.NativeRuntimeVersionEvidence,
	}
	return m.buildAgentCommandWithRuntimeOptions(ctx, req, profile, agentConfig, runtime, preferNative, effective)
}

// registerAndPublishExecution does the post-spawn lockstep dance: track in the
// in-memory store, persist the executors_running row, publish events, kick off
// the readiness poll. On a session-conflict race during Add, rolls back the
// runtime instance so we never leak a subprocess.
func (m *Manager) registerAndPublishExecution(
	ctx context.Context,
	execution *AgentExecution,
	rt ExecutorBackend,
	execInstance *ExecutorInstance,
	sessionID string,
) error {
	if execution != nil {
		ownerReq := &LaunchRequest{
			OwnerAdmission: execution.OwnerAdmission,
			Owner: ExecutionOwner{
				Kind:           executionOwnerKind(execution),
				WorkspaceID:    execution.WorkspaceID,
				TaskID:         execution.TaskID,
				SessionID:      execution.SessionID,
				RunID:          execution.RunID,
				RunSessionID:   execution.RunSessionID,
				Attempt:        execution.RunAttempt,
				AgentProfileID: execution.OfficeAgentProfileID,
			},
		}
		if ownerReq.Owner.Kind == ExecutionOwnerRun {
			if err := m.admitExecutionOwner(ctx, ownerReq); err != nil {
				m.rollbackLaunchExecution(ctx, rt, execInstance, execution, "owner admission failed")
				return err
			}
		}
	}
	if err := m.ensureLaunchSessionStillActive(ctx, sessionID, executionAdmissionAgent); err != nil {
		m.rollbackLaunchExecution(ctx, rt, execInstance, execution, "session ended during runtime creation")
		return err
	}
	if addErr := m.executionStore.Add(execution); addErr != nil {
		if errors.Is(addErr, ErrExecutionAlreadyExistsForSession) {
			m.rollbackRacedExecution(ctx, rt, execInstance, execution)
			return fmt.Errorf("%w: session %q (race resolved during register)", ErrAgentAlreadyRunning, sessionID)
		}
		return fmt.Errorf("failed to register execution: %w", addErr)
	}
	m.ensureWakeupHoldLoaded(execution)
	// This execution is durably in the store as of the Add above, and it got
	// there via Launch -- never via the recovery path, which adds directly to
	// executionStore and marks retrackedSessions instead -- so sessionID's row
	// is "created this lifetime" from this point on (see
	// standaloneOwnSessions).
	m.markSessionCreatedThisLifetime(sessionID)
	createdRuntimeSecrets, err := m.persistLaunchedRuntimeSecrets(ctx, execInstance, execution)
	if err != nil {
		m.rollbackRegisteredLaunch(rt, execInstance, execution, "runtime secret persistence failed")
		return err
	}
	// Make the execution visible to durable cleanup before the final session
	// read. This closes the precheck -> Add -> persist gap: deletion cleanup can
	// now inventory the row, while a deletion that already ran is caught below.
	if err := m.persistExecutorRunningResult(ctx, execution); err != nil {
		secretCleanupErr := m.deleteCreatedRuntimeSecrets(ctx, execution, createdRuntimeSecrets)
		m.rollbackRegisteredLaunchAfterPersistFailure(rt, execInstance, execution)
		return errors.Join(fmt.Errorf("persist execution registration: %w", err), secretCleanupErr)
	}

	if err := m.ensureLaunchSessionStillActive(ctx, sessionID, executionAdmissionAgent); err != nil {
		if errors.Is(err, errTaskCleanupActive) {
			m.rollbackRegisteredLaunchForTaskCleanup(rt, execInstance, execution)
		} else {
			m.rollbackRegisteredLaunch(rt, execInstance, execution, "session ended during execution registration")
		}
		return err
	}
	m.setRuntimeInterest(execution.SessionID, true)

	go m.pollOneRemoteStatus(context.Background(), execution)

	m.eventPublisher.PublishAgentEvent(ctx, events.AgentStarted, execution)
	m.eventPublisher.PublishAgentctlEvent(ctx, events.AgentctlStarting, execution, "")

	// Wait for agentctl to be ready (for shell/workspace access).
	// NOTE: This does NOT start the agent process — call StartAgentProcess() explicitly.
	go m.waitForAgentctlReady(execution)
	return nil
}

// ensureLaunchSessionStillActive closes the remote-runtime creation race: SSH,
// Docker, and other remote CreateInstance calls can outlive a concurrent task
// delete. Callers read both immediately before and after registration. The
// durable cleanup-intent check is the admission boundary between them: either
// launch persists first and cleanup's final inventory observes it, or cleanup
// persists first and launch rolls the runtime back.
func (m *Manager) ensureLaunchSessionStillActive(
	ctx context.Context,
	sessionID string,
	purpose executionAdmissionPurpose,
) error {
	if m.executorProfileReader == nil || sessionID == "" {
		return nil
	}
	session, err := m.executorProfileReader.GetTaskSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("verify session before registering execution: %w", err)
	}
	if session == nil {
		return fmt.Errorf("verify session before registering execution: session %q not found", sessionID)
	}
	if purpose == executionAdmissionWorkspaceOnly {
		if err := m.ensureWorkspaceTaskAdmission(ctx, session); err != nil {
			return err
		}
	} else if err := m.ensureLaunchTaskNotArchived(ctx, session.TaskID); err != nil {
		return err
	}
	cleanupActive, err := m.executorProfileReader.HasActiveTaskResourceCleanupJob(ctx, session.TaskID)
	if err != nil {
		return fmt.Errorf("verify task cleanup before registering execution: %w", err)
	}
	if cleanupActive {
		return fmt.Errorf("verify task cleanup before registering execution: %w for task %q", errTaskCleanupActive, session.TaskID)
	}
	// Re-read after the cleanup-intent lookup. A cleanup can transition to a
	// terminal state between separate queries; its job then no longer appears
	// active, but the session deletion/cancellation remains authoritative.
	session, err = m.executorProfileReader.GetTaskSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("reverify session after task cleanup admission: %w", err)
	}
	if session == nil {
		return fmt.Errorf("reverify session after task cleanup admission: session %q not found", sessionID)
	}
	if purpose == executionAdmissionWorkspaceOnly {
		if err := m.ensureWorkspaceTaskAdmission(ctx, session); err != nil {
			return err
		}
	} else if err := m.ensureLaunchTaskNotArchived(ctx, session.TaskID); err != nil {
		return err
	}
	return validateLaunchSessionState(sessionID, session, purpose)
}

func validateLaunchSessionState(
	sessionID string,
	session *models.TaskSession,
	purpose executionAdmissionPurpose,
) error {
	switch session.State {
	case models.TaskSessionStateCancelled,
		models.TaskSessionStateCompleted,
		models.TaskSessionStateFailed:
		if purpose == executionAdmissionWorkspaceOnly {
			return nil
		}
		return fmt.Errorf("verify session before registering execution: session %q is %s: %w", sessionID, session.State, ErrSessionTerminal)
	default:
		return nil
	}
}

func (m *Manager) ensureWorkspaceTaskAdmission(ctx context.Context, session *models.TaskSession) error {
	if session == nil || session.TaskID == "" {
		return fmt.Errorf("workspace restore has ambiguous task ownership")
	}
	task, err := m.executorProfileReader.GetTask(ctx, session.TaskID)
	if err != nil {
		return fmt.Errorf("verify task before registering workspace execution: %w", err)
	}
	if task == nil || task.ID == "" || task.ID != session.TaskID {
		return fmt.Errorf("verify task before registering workspace execution: task %q not found", session.TaskID)
	}
	if task.ArchivedAt != nil {
		return fmt.Errorf("verify task before registering workspace execution: task %q is archived: %w", session.TaskID, ErrSessionTerminal)
	}
	return nil
}

func (m *Manager) ensureLaunchTaskNotArchived(ctx context.Context, taskID string) error {
	if m.executorProfileReader == nil || taskID == "" {
		return nil
	}
	task, err := m.executorProfileReader.GetTask(ctx, taskID)
	if err != nil {
		return fmt.Errorf("verify task before launch admission: %w", err)
	}
	if task == nil || task.ID == "" || task.ID != taskID {
		return fmt.Errorf("verify task before launch admission: task %q not found", taskID)
	}
	if task.ArchivedAt != nil {
		return fmt.Errorf("verify task before launch admission: task %q is archived: %w", taskID, ErrSessionTerminal)
	}
	return nil
}

// rollbackRegisteredLaunchForTaskCleanup cannot assume the session is
// terminal: the task mutation may still fail after persisting its prepared
// cleanup intent. Preserve resumable state while removing the rejected live
// execution; committed cleanup can subsequently remove the stopped row.
func (m *Manager) rollbackRegisteredLaunchForTaskCleanup(
	rt ExecutorBackend,
	execInstance *ExecutorInstance,
	execution *AgentExecution,
) {
	m.rollbackRegisteredLaunchWithRetry(rt, execInstance, execution, true, "task cleanup won execution registration")
}

// rollbackRegisteredLaunchAfterPersistFailure preserves any prior durable row
// for the session. If the failed upsert actually committed before returning an
// ambiguous transport error, clean it up resume-safely only after confirming
// that it belongs to this exact execution.
func (m *Manager) rollbackRegisteredLaunchAfterPersistFailure(
	rt ExecutorBackend,
	execInstance *ExecutorInstance,
	execution *AgentExecution,
) {
	m.rollbackRegisteredLaunchWithRetry(rt, execInstance, execution, false, "execution registration persistence failed")
}

func (m *Manager) rollbackRegisteredLaunchWithRetry(
	rt ExecutorBackend,
	execInstance *ExecutorInstance,
	execution *AgentExecution,
	taskCleanupActive bool,
	reason string,
) {
	m.rollbackRegisteredLaunchWithRetryMode(rt, execInstance, execution, taskCleanupActive, false, reason)
}

func (m *Manager) rollbackRegisteredLaunchWithRetryMode(
	rt ExecutorBackend,
	execInstance *ExecutorInstance,
	execution *AgentExecution,
	taskCleanupActive bool,
	discardDurable bool,
	reason string,
) {
	if err := m.stopRegisteredLaunchRuntime(rt, execInstance, execution); err == nil {
		m.finishRegisteredLaunchRollback(execution, taskCleanupActive, discardDurable)
		return
	} else {
		m.logger.Warn("registered launch rollback retained ownership after stop failure",
			zap.String("execution_id", execution.ID),
			zap.String("session_id", execution.SessionID),
			zap.String("reason", reason),
			zap.Error(err))
	}

	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		for attempt := 0; attempt < registeredLaunchRollbackRetries; attempt++ {
			timer := time.NewTimer(registeredLaunchRollbackRetryDelays[attempt])
			select {
			case <-m.stopCh:
				timer.Stop()
				return
			case <-timer.C:
			}
			if _, exists := m.executionStore.Get(execution.ID); !exists {
				return
			}
			if err := m.stopRegisteredLaunchRuntime(rt, execInstance, execution); err == nil {
				m.finishRegisteredLaunchRollback(execution, taskCleanupActive, discardDurable)
				return
			} else {
				m.logger.Warn("registered launch rollback retry failed",
					zap.String("execution_id", execution.ID),
					zap.Int("attempt", attempt+1),
					zap.Error(err))
			}
		}
		m.logger.Error("registered launch rollback exhausted retries; retaining cleanup ownership",
			zap.String("execution_id", execution.ID),
			zap.String("session_id", execution.SessionID),
			zap.String("reason", reason))
	}()
}

func (m *Manager) stopRegisteredLaunchRuntime(
	rt ExecutorBackend,
	execInstance *ExecutorInstance,
	execution *AgentExecution,
) error {
	execution.remoteInstanceLifecycleMu.Lock()
	defer execution.remoteInstanceLifecycleMu.Unlock()
	execution.agentctlLifecycleMu.Lock()
	defer execution.agentctlLifecycleMu.Unlock()
	preservePeer := adoptionPreservesPeer(execInstance, execution)
	if preservePeer {
		// A failed adoption owns only the transport client it opened. Keep the
		// selected peer process, journal handle, and MCP claims for retry and
		// explicit Stop.
		if client := execution.currentAgentCtlClient(); client != nil { // protected by agentctlLifecycleMu
			client.Close()
		}
		execution.EndSessionSpan()
		return nil
	}
	// Release remote files before the runtime (and its helper endpoint) stops.
	if client := execution.currentAgentCtlClient(); client != nil {
		if err := m.cleanupProjectMCPFiles(context.Background(), execution, client); err != nil {
			m.logger.Warn("failed to release project MCP files during registered launch rollback",
				zap.String("execution_id", execution.ID), zap.Error(err))
		}
	}
	if rt != nil && execInstance != nil {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		retainedRuntime := retainsRuntimeOnLaunchRollback(execution)
		if retainedRuntime {
			// A reused container must not receive a destructive reason, even
			// when an earlier attempt already assigned one. Rollback and empty
			// reasons would make the executor treat it as fresh allocation
			// cleanup.
			if execution.RuntimeName == agentruntime.RuntimeDocker ||
				execution.RuntimeName == agentruntime.RuntimeRemoteDocker {
				execInstance.StopReason = StopReasonAgentBootstrapFailed
			}
		} else if !execution.isResumedSession && execInstance.StopReason == "" {
			execInstance.StopReason = StopReasonLaunchRollback
		}
		if retainedRuntime {
			m.cleanupAttemptCreatedLocalDockerHelper(cleanupCtx, rt, execInstance, execution)
		}
		err := m.stopWorkspaceRuntime(cleanupCtx, rt, execInstance, !retainedRuntime)
		if err == nil && execution.RuntimeName == agentruntime.RuntimeKubernetes && !retainedRuntime {
			err = m.deleteKubernetesRuntimeSecrets(cleanupCtx, buildRunningFromExecution(execution, nil))
		}
		if err == nil && !retainedRuntime {
			err = releaseExecutorInstanceRuntimeInventory(cleanupCtx, execInstance)
			if err != nil {
				err = fmt.Errorf("release stopped runtime inventory: %w", err)
			}
		}
		cancel()
		if err != nil {
			return err
		}
	}
	if client := execution.currentAgentCtlClient(); client != nil { // protected by agentctlLifecycleMu
		client.Close()
	}
	execution.EndSessionSpan()
	return nil
}

func (m *Manager) finishRegisteredLaunchRollback(execution *AgentExecution, taskCleanupActive, discardDurable bool) {
	if retainsRuntimeOnLaunchRollback(execution) {
		// A failed resume only owns the newly opened local client and forward.
		// The recorded runtime inventory remains the authority for a later retry
		// or terminal cleanup, so never discard its durable row here.
		m.cleanupPassthroughMCPConfig(execution)
		m.releaseStartupModelNotices(execution)
		m.executionStore.Remove(execution.ID)
		return
	}
	m.cleanupPassthroughMCPConfig(execution)
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if !discardDurable || taskCleanupActive {
		m.deleteExecutorRunning(cleanupCtx, executionInventorySessionID(execution))
	} else if reader, ok := m.runningWriter.(executorRunningReader); ok {
		running, err := reader.GetExecutorRunningBySessionID(cleanupCtx, execution.SessionID)
		if err == nil && running != nil && running.AgentExecutionID == execution.ID {
			if err := m.deleteExecutorRunningRow(cleanupCtx, execution.SessionID, execution.ID); err != nil &&
				!errors.Is(err, models.ErrExecutorRunningNotFound) {
				m.logger.Warn("failed to delete exact executor-running row after launch rollback",
					zap.String("execution_id", execution.ID),
					zap.String("session_id", execution.SessionID),
					zap.Error(err))
			}
		}
	}
	m.releaseStartupModelNotices(execution)
	m.executionStore.Remove(execution.ID)
}

func (m *Manager) rollbackLaunchExecution(_ context.Context, rt ExecutorBackend, execInstance *ExecutorInstance, execution *AgentExecution, reason string) {
	execution.remoteInstanceLifecycleMu.Lock()
	defer execution.remoteInstanceLifecycleMu.Unlock()
	execution.agentctlLifecycleMu.Lock()
	defer execution.agentctlLifecycleMu.Unlock()
	m.logger.Warn("rolling back launch execution",
		zap.String("execution_id", execution.ID),
		zap.String("session_id", execution.SessionID),
		zap.String("reason", reason))
	// Cleanup may use the client while the lifecycle write lease is already
	// held; never re-acquire it here.
	if client := execution.currentAgentCtlClient(); client != nil && !adoptionPreservesPeer(execInstance, execution) {
		if err := m.cleanupProjectMCPFiles(context.Background(), execution, client); err != nil {
			m.logger.Warn("failed to release project MCP files during launch rollback",
				zap.String("execution_id", execution.ID), zap.Error(err))
		}
	}
	if rt != nil && execInstance != nil {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if stopErr := m.stopLaunchRuntimeOnRollback(cleanupCtx, rt, execInstance, execution); stopErr != nil {
			m.logger.Warn("failed to stop runtime instance during launch rollback",
				zap.String("execution_id", execution.ID),
				zap.Error(stopErr))
		}
	}
	if client := execution.currentAgentCtlClient(); client != nil { // protected by agentctlLifecycleMu
		client.Close()
	}
	execution.EndSessionSpan()
	execution.clearProjectMCPDelivery()
	m.cleanupPassthroughMCPConfig(execution)
}

// rollbackRegisteredLaunch stops the runtime before removing either side of
// the execution registration. A failed stop retains both in-memory and durable
// ownership for retry; successful terminal rollback removes the exact row
// without normal resume-token repair.
func (m *Manager) rollbackRegisteredLaunch(rt ExecutorBackend, execInstance *ExecutorInstance, execution *AgentExecution, reason string) {
	m.rollbackRegisteredLaunchWithRetryMode(rt, execInstance, execution, false, true, reason)
}

// SetExecutionDescription updates the task description stored in an execution's metadata.
// This is used when starting an agent on a workspace that was launched without a prompt.
func (m *Manager) SetExecutionDescription(_ context.Context, executionID string, description string) error {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("execution %q not found", executionID)
	}
	execution.setMetadataValue("task_description", description)
	return nil
}

// BindOfficeWake replaces the previous launch's prompt only after the session start claim.
func (m *Manager) BindOfficeWake(ctx context.Context, executionID, runID, turnID, prompt string) error {
	if runID == "" || turnID == "" {
		return errors.New("office wake requires a run and turn")
	}
	execution, ok := m.executionStore.Get(executionID)
	if !ok {
		return ErrExecutionNotFound
	}
	if !execution.initialDispatchMu.TryLock() {
		return errors.New("initial prompt dispatch is in progress")
	}
	defer execution.initialDispatchMu.Unlock()
	bound := false
	err := m.executionStore.WithPromptLifecycleLock(executionID, func(e *AgentExecution) {
		if e != execution {
			return
		}
		bound = true
		e.initialPromptReservation++
		e.initialPromptPending = false
		e.setOfficeRunIDsLocked(runID, runID)
		e.promptTurnID = turnID
		e.setMetadataValue("prompt_turn_id", turnID)
		e.setMetadataValue("task_description", prompt)
		e.deleteMetadataValues(initialDeliverySubmissionIDMetadataKey)
		if e.isResumedSession && prompt != "" {
			e.officeWakePrompt.Store(&prompt)
		} else {
			e.officeWakePrompt.Store(nil)
		}
	})
	if err != nil {
		return err
	}
	if !bound {
		return ErrExecutionNotFound
	}
	return m.persistExecutorRunningResult(ctx, execution)
}

// SetPromptTurnID binds the next prompt completion to a durable Kandev turn.
// The value is kept on the in-memory execution so it can be snapshotted onto
// the terminal stream event before AgentReady can admit a successor prompt.
func (m *Manager) SetPromptTurnID(_ context.Context, executionID, turnID string) error {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("execution %q not found", executionID)
	}
	execution.setPromptTurnID(turnID)
	return nil
}

// SetWorkflowInvocationID binds the current MCP endpoint to a persisted
// workflow-stamped turn. Existing conversations are reattached before the
// prompt so a retained endpoint keeps its original source identity.
func (m *Manager) SetWorkflowInvocationID(ctx context.Context, executionID, turnID string) error {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("execution %q not found", executionID)
	}
	previous := execution.workflowInvocationIDValue()
	if execution.workflowInvocationAttachedID() == turnID {
		return nil
	}
	execution.setWorkflowInvocationID(turnID)
	if turnID == "" || !execution.isSessionInitialized() || execution.ACPSessionID() == "" || execution.Status != v1.AgentStatusReady {
		return nil
	}
	if err := m.rebindWorkflowInvocation(ctx, execution, turnID); err != nil {
		if errors.Is(err, errWorkflowReattachmentUnsupported) {
			execution.setWorkflowInvocationID("")
			return m.workflowEndpointUnattached(execution, models.WorkflowEndpointReasonUnsupported)
		}
		var unattached *WorkflowEndpointUnattachedError
		if errors.As(err, &unattached) {
			execution.setWorkflowInvocationID("")
			return m.workflowEndpointUnattached(execution, unattached.Reason)
		}
		execution.setWorkflowInvocationID(previous)
		return err
	}
	return nil
}

// SetInitialDeliverySubmissionID preserves a persisted first-message identity
// on a workspace-only execution before StartAgentProcess initializes its ACP
// session and sends the prompt.
func (m *Manager) SetInitialDeliverySubmissionID(
	_ context.Context,
	executionID, submissionID string,
) error {
	if submissionID == "" {
		return nil
	}
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("execution %q not found: %w", executionID, ErrExecutionNotFound)
	}
	if execution.isSessionInitialized() || execution.ACPSessionID() != "" {
		return fmt.Errorf("execution %q already has an initialized agent session", executionID)
	}
	execution.setMetadataValue(initialDeliverySubmissionIDMetadataKey, submissionID)
	return nil
}

// SetExecutionEnv stores per-run environment variables for the next agent subprocess start.
func (m *Manager) SetExecutionEnv(_ context.Context, executionID string, env map[string]string) error {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("execution %q not found", executionID)
	}
	execution.setMetadataValue(runtimeEnvOverlayMetadataKey, cloneStringMap(env))
	return nil
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// SetMcpMode changes the MCP tool mode on an existing execution's agentctl instance.
// This is used when a session transitions to plan/config mode after the workspace was
// already prepared with the default (task) mode.
func (m *Manager) SetMcpMode(ctx context.Context, executionID string, mode string) error {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("execution %q not found", executionID)
	}
	if err := execution.remoteInstanceLifecycleMu.LockContext(ctx); err != nil {
		return err
	}
	defer execution.remoteInstanceLifecycleMu.Unlock()
	if current, currentExists := m.executionStore.Get(executionID); !currentExists || current != execution {
		return fmt.Errorf("execution %q not found", executionID)
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return fmt.Errorf("execution %q has no agentctl client", executionID)
	}
	return m.updateBuiltinProfile(ctx, execution, builtinModeUpdate(mode), func() error { return client.SetMcpMode(ctx, mode) })
}

// SetMcpProvidersForSession replaces the task-mode MCP provider capabilities
// on the live execution attached to sessionID. The execution store is the
// source of truth for active agentctl instances; an absent execution is a
// successful no-op because the next launch or resume derives providers from
// the persisted task repositories.
func (m *Manager) SetMcpProvidersForSession(ctx context.Context, sessionID string, providers []string) error {
	if sessionID == "" {
		return fmt.Errorf("session_id is required")
	}
	execution, exists := m.GetExecutionBySessionID(sessionID)
	if !exists || execution == nil {
		m.logger.Debug("MCP provider refresh skipped: no execution for session",
			zap.String("session_id", sessionID))
		return nil
	}
	if err := execution.remoteInstanceLifecycleMu.LockContext(ctx); err != nil {
		return err
	}
	defer execution.remoteInstanceLifecycleMu.Unlock()
	if current, currentExists := m.executionStore.Get(execution.ID); !currentExists || current != execution {
		return nil
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return fmt.Errorf("execution %q has no agentctl client", execution.ID)
	}
	if err := m.updateBuiltinProfile(ctx, execution, builtinProviderUpdate(providers), func() error { return client.SetMcpProviders(ctx, providers) }); err != nil {
		return fmt.Errorf("set MCP providers for session %s: %w", sessionID, err)
	}
	return nil
}

// SetPluginToolsForAllExecutions pushes a complete revisioned catalog to each
// live agentctl. One unavailable execution does not prevent the others from
// converging; stale delivery is rejected by agentctl's snapshot revision.
func (m *Manager) SetPluginToolsForAllExecutions(ctx context.Context, snapshot plugintools.Snapshot) error {
	var refreshErr error
	for _, execution := range m.ListExecutions() {
		if execution == nil {
			continue
		}
		client, releaseClient := execution.AcquireAgentCtlClient()
		if client == nil {
			continue
		}
		err := client.SetPluginTools(ctx, pluginToolSnapshotForExecution(execution, snapshot))
		releaseClient()
		if err != nil {
			refreshErr = errors.Join(refreshErr, fmt.Errorf("refresh execution %s plugin tools: %w", execution.ID, err))
		}
	}
	return refreshErr
}

// pluginToolSnapshotForExecution keeps legacy task agents on a surface-safe
// catalog while a coordinator execution receives its coordinator-capable
// projection, so a live refresh does not drop its plugin tools.
func pluginToolSnapshotForExecution(execution *AgentExecution, snapshot plugintools.Snapshot) plugintools.Snapshot {
	if execution == nil {
		return plugintools.ProjectLegacySafe(snapshot)
	}
	if _, coordinator := execution.metadataValue(mcpprofile.CoordinatorToolPolicyMetadataKey); coordinator {
		return plugintools.ProjectCoordinatorOnly(snapshot)
	}
	return plugintools.ProjectLegacySafe(snapshot)
}

// resolveAgentDisplayName resolves the agent display name from the execution's
// agent profile and registry.
func (m *Manager) resolveAgentDisplayName(ctx context.Context, execution *AgentExecution) string {
	if execution.AgentProfileID == "" || m.profileResolver == nil {
		return ""
	}
	profileInfo, err := m.profileResolver.ResolveProfile(ctx, execution.AgentProfileID)
	if err != nil {
		return ""
	}
	// Look up display name from registry (e.g. "Claude", "Auggie", "Codex")
	if agentCfg, ok := m.registry.Get(profileInfo.AgentName); ok && agentCfg.DisplayName() != "" {
		return agentCfg.DisplayName()
	}
	return profileInfo.AgentName
}

// createBootMessage creates a boot message and starts the stderr polling goroutine.
// Returns nil values when boot messages are unavailable.
func (m *Manager) createBootMessage(ctx context.Context, execution *AgentExecution, bootCommand, agentDisplayName string) (*models.Message, chan struct{}) {
	if m.bootMessageService == nil || execution == nil ||
		execution.suppressBootStatusMessage || m.shouldSuppressWakeupHoldBootMessage(execution) {
		return nil, nil
	}
	metadata := map[string]interface{}{
		"script_type": "agent_boot",
		"agent_name":  agentDisplayName,
		"command":     bootCommand,
		"status":      "running",
		"is_resuming": execution.ACPSessionID() != "",
		"started_at":  time.Now().UTC().Format(time.RFC3339Nano),
	}
	if execution.startupRoundAttempt {
		metadata["startup_round_attempt"] = true
	}
	bootMsg, bootErr := m.bootMessageService.CreateMessage(ctx, &BootMessageRequest{
		TaskSessionID: execution.SessionID,
		TaskID:        execution.TaskID,
		Content:       "",
		AuthorType:    "agent",
		Type:          "script_execution",
		Metadata:      metadata,
	})
	if bootErr != nil {
		m.logger.Warn("failed to create boot message, continuing without boot output",
			zap.String("execution_id", execution.ID),
			zap.Error(bootErr))
		return nil, nil
	}
	bootStopCh := make(chan struct{})
	go m.pollAgentStderr(execution, bootMsg, bootStopCh)
	return bootMsg, bootStopCh
}

func (req *LaunchRequest) resumesSession() bool {
	return req.PreviousExecutionID != "" || req.IsPassthrough && req.ResumePassthrough
}

func (req *LaunchRequest) resumedOfficeWakePrompt() *string {
	if req.CausingRunID == "" || req.TaskDescription == "" || !req.resumesSession() {
		return nil
	}
	prompt := req.TaskDescription
	return &prompt
}

func validateLaunchInitialPromptInput(execution *AgentExecution, req *LaunchRequest) error {
	if execution == nil || req == nil || !req.ModelSwitchInput {
		return nil
	}
	input := execution.initialPromptInput.Load()
	if input == nil {
		if execution.AgentCommand == "" {
			return nil
		}
		return ErrInitialPromptInputSuperseded
	}
	if input.attemptID != req.ModelSwitchAttemptID {
		return ErrInitialPromptInputSuperseded
	}
	return nil
}

func (e *AgentExecution) bindLaunchPromptInput(req *LaunchRequest) error {
	if req == nil {
		return nil
	}
	if req.ModelSwitchInput {
		e.deleteMetadataValues("task_description", "attachments")
		return e.bindInitialPromptInput(req.ModelSwitchAttemptID, req.TaskDescription, req.Attachments)
	}
	if req.StartAgent && req.resumesSession() && req.CausingRunID == "" {
		if req.InitialDeliverySubmissionID != "" || req.ForceContextContinuation && req.TaskDescription != "" {
			return e.bindInitialPromptInput(uuid.NewString(), req.TaskDescription, req.Attachments)
		}
		if len(req.Attachments) > 0 {
			return e.bindInitialPromptInput(uuid.NewString(), "", req.Attachments)
		}
	}
	e.initialPromptInputMu.Lock()
	e.initialPromptInput.Store(nil)
	e.initialPromptInputMu.Unlock()
	return nil
}

func (e *AgentExecution) bindInitialPromptInput(attemptID, taskDescription string, attachments []MessageAttachment) error {
	if attemptID == "" {
		return errors.New("initial prompt input requires an attempt identity")
	}
	input := &initialPromptInput{
		attemptID:       attemptID,
		taskDescription: taskDescription,
		attachments:     append([]MessageAttachment(nil), attachments...),
	}
	e.initialPromptInputMu.Lock()
	defer e.initialPromptInputMu.Unlock()
	if current := e.initialPromptInput.Load(); current != nil && current.attemptID != attemptID {
		return ErrInitialPromptInputSuperseded
	}
	e.deleteMetadataValues("task_description", "attachments")
	e.initialPromptInput.Store(input)
	return nil
}

func (e *AgentExecution) acpStartupInput() (string, []MessageAttachment, *initialPromptInput) {
	if input := e.initialPromptInput.Load(); input != nil {
		return input.taskDescription, append([]MessageAttachment(nil), input.attachments...), input
	}
	if e.isResumedSession && e.officeWakePrompt.Load() == nil {
		return e.acpStartupPrompt(), nil, nil
	}
	return e.acpStartupPrompt(), getAttachmentsFromMetadata(e), nil
}

func (e *AgentExecution) acpStartupPrompt() string {
	if input := e.initialPromptInput.Load(); input != nil {
		return input.taskDescription
	}
	if prompt := e.officeWakePrompt.Load(); prompt != nil {
		return *prompt
	}
	return getTaskDescriptionFromMetadata(e)
}

// getTaskDescriptionFromMetadata returns the task description for a fresh
// execution. A resumed execution restores its existing conversation and waits
// for the caller's next prompt instead of replaying the original launch prompt.
func getTaskDescriptionFromMetadata(execution *AgentExecution) string {
	if execution.isResumedSession {
		return ""
	}
	return execution.metadataString("task_description")
}

// getAttachmentsFromMetadata extracts attachments from execution metadata.
func getAttachmentsFromMetadata(execution *AgentExecution) []MessageAttachment {
	value, _ := execution.metadataValue("attachments")
	attachments, _ := value.([]MessageAttachment)
	return attachments
}

// configureAndStartAgent configures the agent command and starts the agent subprocess.
// Returns the effective boot command (full command with adapter args, or base command).
func (m *Manager) configureAndStartAgent(ctx context.Context, execution *AgentExecution) (string, error) {
	return m.configureAndStartAgentWithPreparation(ctx, execution, nil)
}

func (m *Manager) configureAndStartAgentWithPreparedArgs(
	ctx context.Context,
	execution *AgentExecution,
	preparedArgs []string,
) (string, error) {
	return m.configureAndStartAgentWithPreparedArgsAndPreparation(ctx, execution, preparedArgs, nil)
}

func (m *Manager) configureAndStartAgentWithPreparation(
	ctx context.Context,
	execution *AgentExecution,
	preparation *agentctltypes.ManagedRuntimePreparationDirective,
) (string, error) {
	return m.configureAndStartAgentWithPreparedArgsAndPreparation(ctx, execution, nil, preparation)
}

func (m *Manager) configureAndStartAgentWithPreparedArgsAndPreparation(
	ctx context.Context,
	execution *AgentExecution,
	preparedArgs []string,
	preparation *agentctltypes.ManagedRuntimePreparationDirective,
) (string, error) {
	startupGeneration := execution.startupAttemptSnapshot()
	if err := hydrateExecutionAgentAuthPolicy(execution); err != nil {
		return "", err
	}
	m.hydrateLLMProxyProviderEnvKeys(execution)
	env, err := m.environmentForPreparedLaunch(ctx, execution)
	if err != nil {
		return "", err
	}
	stripCopilotAppGrantSelector(env)
	if execution.CopilotAppGrantID != "" && hasExplicitCopilotToken(env) {
		err := fmt.Errorf("copilot App grant selection conflicts with an explicit COPILOT_GITHUB_TOKEN")
		m.updateExecutionError(execution.ID, err.Error())
		return "", err
	}
	if execution.LLMProxy != nil {
		filterProviderEnvByKeys(env, execution.AgentProviderEnvKeys, execution.AgentProviderEnvKeyPrefixes)
	}
	normalizeManagedGitHelperEnvironment(execution.RuntimeName, env)
	if err := spillLargeWakePayloadEnv(env, execution.WorkspacePath, m.logger.Zap()); err != nil {
		m.updateExecutionError(execution.ID, "failed to prepare agent env: "+err.Error())
		return "", fmt.Errorf("failed to prepare agent env: %w", err)
	}
	configureEnv := cloneStringMap(env)
	if configureEnv == nil && len(execution.LocalRuntimeEnv) > 0 {
		configureEnv = make(map[string]string, len(execution.LocalRuntimeEnv))
	}
	for key, value := range execution.LocalRuntimeEnv {
		configureEnv[key] = value
	}
	stripCopilotAppGrantSelector(configureEnv)
	execution.setRuntimeEnvironment(env)
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return "", fmt.Errorf("execution %q has no agentctl client", execution.ID)
	}
	if err := m.ensureLLMProxyExecution(ctx, execution, client); err != nil {
		m.updateExecutionError(execution.ID, "llm proxy admission failed: "+err.Error())
		return "", err
	}

	agentArgs := preparedArgs
	if agentArgs == nil {
		var err error
		agentArgs, err = m.prepareCopilotPluginArgs(ctx, execution, configureEnv, execution.AgentArgs)
		if err != nil {
			m.updateExecutionError(execution.ID, "failed to prepare copilot profile plugins: "+err.Error())
			return "", err
		}
	} else {
		agentArgs = append([]string{}, preparedArgs...)
	}

	// Starting with stale agent configuration could expose an old credential
	// set, so the subprocess must not start when configuration delivery fails.
	if execution.AuthPolicy != nil {
		if err := client.RequireCapability(ctx, acpcompat.AntigravityRuntimeCapability(execution.AuthPolicy)); err != nil {
			return "", err
		}
	}
	delivery, err := execution.mcpProjectDeliveryFor(client)
	if err != nil {
		return "", err
	}
	if delivery != nil {
		if err := client.RequireCapability(ctx, agentctltypes.ProjectMCPDeliveryCapability); err != nil {
			return "", err
		}
	}
	installContext := managedRuntimeInstallContext(execution)
	if installContext != nil && hasRuntimeEnvOverlay(execution.MetadataSnapshot()) {
		// A per-run environment overlay can change installer inputs after the
		// launch digest was captured. Reuse is not safe without fresh trusted
		// provenance, so keep the private/ordinary path.
		installContext = nil
	}
	configure := func() error {
		return client.ConfigureAgentRuntimeWithAuthPolicy(
			ctx, execution.AgentCommand, agentArgs, configureEnv,
			execution.ContinueCommand, execution.ContinueArgs, delivery, installContext,
			execution.OpenCodeRuntime, execution.LaunchWrapper, execution.preferACPV2,
			string(execution.AgentAuthMode), execution.AgentAuthModeExplicit, execution.AgentProviderEnvKeys, execution.AgentProviderEnvKeyPrefixes,
		)
	}
	err = configure()
	if agentctlclient.IsConfigureWhileRunning(err) {
		// An earlier execution's agent is still alive in this instance (for
		// example after its stream dropped and the turn was failed). Stop it and
		// retry once; a second refusal is reported rather than looped on.
		if stopErr := m.stopLeftoverAgent(ctx, execution, client, startupGeneration); stopErr != nil {
			m.updateExecutionError(execution.ID, stopErr.Error())
			return "", stopErr
		}
		err = configure()
	}
	if err != nil {
		if execution.AgentAuthMode != "" {
			return "", fmt.Errorf("%w: configure agent authentication policy: %v", ErrExecutorRuntimeMismatch, err)
		}
		return "", fmt.Errorf("failed to configure agent: %w", err)
	}

	if err := m.provisionOpenCodeCredentials(ctx, execution, client); err != nil {
		return "", err
	}
	copilotToken, copilotRevision, err := m.resolveCopilotAppGrantToken(ctx, execution)
	if err != nil {
		m.updateExecutionError(execution.ID, err.Error())
		return "", err
	}
	if !m.copilotGrantLaunchCurrent(execution, startupGeneration) {
		err := errors.New("copilot App grant resolved for a superseded launch attempt")
		m.updateExecutionError(execution.ID, err.Error())
		return "", err
	}
	if copilotToken != "" {
		execution.setCopilotGrantRevision(copilotRevision)
	}

	var fullCommand string
	if preparation != nil {
		directive, directiveErr := managedRuntimePreparationWithRemainingBudget(ctx, *preparation)
		if directiveErr != nil {
			return "", directiveErr
		}
		if copilotToken != "" {
			fullCommand, err = client.StartWithManagedRuntimePreparationAndCopilotAppToken(ctx, directive, copilotToken)
		} else {
			fullCommand, err = client.StartWithManagedRuntimePreparation(ctx, directive)
		}
	} else if copilotToken != "" {
		fullCommand, err = client.StartWithCopilotAppToken(ctx, copilotToken)
	} else {
		fullCommand, err = client.Start(ctx)
	}
	if err != nil {
		m.updateExecutionError(execution.ID, "failed to start agent: "+err.Error())
		return "", fmt.Errorf("failed to start agent: %w", err)
	}

	bootCommand := fullCommand
	if bootCommand == "" {
		bootCommand = execution.AgentCommand
	}
	return bootCommand, nil
}

// managedRuntimeInstallContext carries only authenticated installer
// provenance. The digest is computed from resolved environment definitions and
// is never derived from task or transport identifiers.
func managedRuntimeInstallContext(execution *AgentExecution) *agentctltypes.ManagedRuntimeInstallContext {
	if execution == nil || !supportsManagedRuntimeStartupRecovery(execution.RuntimeName) ||
		execution.ManagedRuntimeInstallerEnvDigest == "" ||
		execution.ManagedRuntimeOwnerUserID == "" {
		return nil
	}
	return &agentctltypes.ManagedRuntimeInstallContext{
		InstallerEnvDigest: execution.ManagedRuntimeInstallerEnvDigest,
		OwnerScope:         managedruntime.RepairOwnerScopeTask(execution.ManagedRuntimeOwnerUserID),
	}
}

// managedRuntimePreparationWithRemainingBudget binds publication to the
// caller's original recovery deadline. An expired deadline never starts a
// replacement.
func managedRuntimePreparationWithRemainingBudget(
	ctx context.Context,
	preparation agentctltypes.ManagedRuntimePreparationDirective,
) (agentctltypes.ManagedRuntimePreparationDirective, error) {
	deadline, ok := ctx.Deadline()
	if !ok {
		return preparation, nil
	}
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return preparation, errors.New("managed runtime recovery deadline expired")
	}
	seconds := int(remaining / time.Second)
	if seconds < 1 {
		seconds = 1
	}
	preparation.RemainingBudgetSeconds = seconds
	preparation.DeadlineUnixNano = deadline.UnixNano()
	return preparation, nil
}

func (m *Manager) environmentForPreparedLaunch(ctx context.Context, execution *AgentExecution) (map[string]string, error) {
	runtimeSnapshot := execution.RuntimeEnvironment()
	metadata := execution.MetadataSnapshot()
	metadataEnv := runtimeEnvFromMetadata(metadata)
	var env map[string]string
	switch {
	case runtimeSnapshot == nil:
		env = cloneStringMap(metadataEnv)
		if env == nil {
			env = make(map[string]string)
		}
		if err := m.mergeAgentProfileEnvForExecution(ctx, execution, env); err != nil {
			m.updateExecutionError(execution.ID, "failed to resolve agent profile environment: "+err.Error())
			return nil, fmt.Errorf("resolve agent profile environment: %w", err)
		}
	case !hasRuntimeEnvOverlay(metadata):
		// Without a SetExecutionEnv overlay the snapshot is the environment
		// this launch composed, including the managed credential broker
		// values its helper entries expand. Nothing newer can replace them.
		env = runtimeSnapshot
	default:
		// SetExecutionEnv carries per-run values such as repository credentials.
		// Compose them with the launch snapshot without re-reading profile
		// secrets. Generated credential entries are filtered here, while the normal
		// agentctl Configure boundary composes the request with the instance's
		// canonical environment and preserves inherited user entries.
		var err error
		env, err = composeExecutionRuntimeEnvironment(runtimeSnapshot, metadataEnv)
		if err != nil {
			m.updateExecutionError(execution.ID, "failed to compose agent env: "+err.Error())
			return nil, fmt.Errorf("compose agent environment: %w", err)
		}
	}
	if execution.AgentAuthMode == authmode.Executor {
		filterProviderEnvByKeys(env, execution.AgentProviderEnvKeys, execution.AgentProviderEnvKeyPrefixes)
	}

	return env, nil
}

// hasRuntimeEnvOverlay reports whether SetExecutionEnv delivered a per-run
// environment for the next start.
func hasRuntimeEnvOverlay(metadata map[string]interface{}) bool {
	_, ok := metadata[runtimeEnvOverlayMetadataKey]
	return ok
}

func runtimeEnvFromMetadata(metadata map[string]interface{}) map[string]string {
	env := map[string]string{}
	if metadata == nil {
		return env
	}
	if typed, ok := metadata[runtimeEnvOverlayMetadataKey].(map[string]string); ok {
		for k, v := range typed {
			env[k] = v
		}
	}
	if raw, ok := metadata[runtimeEnvOverlayMetadataKey].(map[string]interface{}); ok {
		for k, v := range raw {
			if str, strOK := v.(string); strOK {
				env[k] = str
			}
		}
	}
	return env
}

// initializeAgentSession handles post-startup initialization: boot message, ACP session,
// MCP servers. It finalizes the boot message on success or failure.
func (m *Manager) initializeAgentSession(
	ctx context.Context,
	execution *AgentExecution,
	bootCommand, agentDisplayName, taskDescription string,
	attachments []MessageAttachment,
	operations ...*preparedMCPOperation,
) error {
	bootMsg, bootStopCh := m.createBootMessage(ctx, execution, bootCommand, agentDisplayName)

	// Give the agent process a moment to initialize
	time.Sleep(500 * time.Millisecond)

	agentConfig, err := m.getAgentConfigForExecution(execution)
	if err != nil {
		m.finalizeBootMessage(execution, bootMsg, bootStopCh, "failed")
		return fmt.Errorf("failed to get agent config: %w", err)
	}

	var operation *preparedMCPOperation
	if len(operations) > 0 {
		operation = operations[0]
	}
	if operation == nil {
		operation, err = m.prepareExecutionMCP(ctx, execution, agentConfig)
	}
	if err != nil {
		m.finalizeBootMessage(execution, bootMsg, bootStopCh, "failed")
		m.updateExecutionError(execution.ID, "failed to resolve MCP config: "+err.Error())
		return fmt.Errorf("failed to resolve MCP config: %w", err)
	}

	ctx = operation.context(ctx)
	mcpServers := operation.servers

	if err := m.initializeACPSession(ctx, execution, agentConfig, taskDescription, attachments, mcpServers); err != nil {
		attempted, retryErr := m.retryManagedRuntimeStartupWithProgress(
			ctx,
			execution,
			err,
			agentConfig,
			taskDescription,
			attachments,
			mcpServers,
			func() { m.updateBootMessageStartupRetryProgress(execution, bootMsg) },
		)
		if attempted {
			if retryErr == nil {
				m.finalizeBootMessage(execution, bootMsg, bootStopCh, containerStateExited)
				return nil
			}
			err = retryErr
		} else if retryErr != nil {
			err = retryErr
		}
		m.finalizeBootMessage(execution, bootMsg, bootStopCh, "failed")
		m.updateExecutionError(execution.ID, "failed to initialize ACP: "+err.Error())
		return fmt.Errorf("failed to initialize ACP: %w", err)
	}

	m.finalizeBootMessage(execution, bootMsg, bootStopCh, containerStateExited)
	return nil
}

// initGitRepo initializes a git repository in the given directory.
// Creates an initial commit so the workspace has a clean git state.
// Existing repositories are reused and keep Kandev metadata out of git status.
func (m *Manager) initGitRepo(ctx context.Context, workspacePath string) error {
	gitDir := filepath.Join(workspacePath, ".git")
	if info, err := os.Lstat(gitDir); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("invalid git directory: %s", gitDir)
		}
		return excludeWorkspaceOwnershipMarker(gitDir)
	} else if !os.IsNotExist(err) {
		// Non-ENOENT error (permissions, I/O, etc.) - fail explicitly
		return fmt.Errorf("failed to check for .git directory: %w", err)
	}

	// Initialize git repository
	cmd := subproc.NewGitCommand(ctx, "init")
	cmd.Dir = workspacePath
	if output, err := subproc.RunGitCombinedOutputClass(ctx, subproc.GitLifecycle, cmd); err != nil {
		return fmt.Errorf("git init failed: %w (output: %s)", err, string(output))
	}

	// Configure git user (required for initial commit)
	configName := subproc.NewGitCommand(ctx, "config", "user.name", "Kandev Quick Chat")
	configName.Dir = workspacePath
	_ = subproc.RunGitClass(ctx, subproc.GitLifecycle, configName) // Ignore error - might already be configured globally

	configEmail := subproc.NewGitCommand(ctx, "config", "user.email", "quickchat@kandev.local")
	configEmail.Dir = workspacePath
	_ = subproc.RunGitClass(ctx, subproc.GitLifecycle, configEmail) // Ignore error - might already be configured globally

	// Create initial commit with empty .gitkeep file
	gitkeepPath := filepath.Join(workspacePath, ".gitkeep")
	if err := os.WriteFile(gitkeepPath, []byte(""), 0644); err != nil {
		return fmt.Errorf("failed to create .gitkeep: %w", err)
	}

	addCmd := subproc.NewGitCommand(ctx, "add", ".gitkeep")
	addCmd.Dir = workspacePath
	if output, err := subproc.RunGitCombinedOutputClass(ctx, subproc.GitLifecycle, addCmd); err != nil {
		return fmt.Errorf("git add failed: %w (output: %s)", err, string(output))
	}

	commitCmd := subproc.NewGitCommand(ctx, "commit", "-m", "Initial commit")
	commitCmd.Dir = workspacePath
	if output, err := subproc.RunGitCombinedOutputClass(ctx, subproc.GitLifecycle, commitCmd); err != nil {
		return fmt.Errorf("git commit failed: %w (output: %s)", err, string(output))
	}

	return excludeWorkspaceOwnershipMarker(gitDir)
}

// taskWorkspaceRootForLaunch resolves the containment boundary used by
// agentctl's linked-worktree observer. Host worktree tasks always live under
// the task root, even when the agent's CWD is a single repository checkout.
func (m *Manager) taskWorkspaceRootForLaunch(req *LaunchRequest) string {
	return launchTaskWorkspaceRoot(req)
}

func launchUsesTaskRoot(req *LaunchRequest) bool {
	if req == nil {
		return false
	}
	return req.WorkspaceLayout == workspaceLayoutTaskRoot ||
		(req.WorkspaceLayout == "" && len(req.RepoSpecs()) > 1)
}

// launchTaskWorkspaceRoot returns the containing directory that is provably
// owned by this task. A legacy flat worktree shares its parent with other
// tasks, so containment stays at the primary checkout unless TaskDirName
// matches the parent directory.
func launchTaskWorkspaceRoot(req *LaunchRequest) string {
	if req == nil {
		return ""
	}
	return taskWorkspaceRootFor(
		req.ExecutorType, req.WorkspacePath, req.WorkspaceLayout, req.TaskDirName, len(req.RepoSpecs()),
	)
}

// taskWorkspaceRootFor resolves the containment boundary for linked-worktree
// discovery from persisted layout evidence. Launch requests and workspace-only
// execution creation must agree on it so a cold reopen restores the same
// trackers as the original launch.
func taskWorkspaceRootFor(executorType, workspacePath, workspaceLayout, taskDirName string, repositoryCount int) string {
	if workspacePath == "" {
		return ""
	}
	if executorType == string(models.ExecutorTypeLocal) || executorType == "local_pc" {
		return workspacePath
	}
	if executorType != string(models.ExecutorTypeWorktree) {
		return ""
	}
	parentLayout := workspaceLayout == workspaceLayoutTaskRoot ||
		(workspaceLayout == "" && repositoryCount > 1)
	if parentLayout {
		return workspacePath
	}
	parent := filepath.Dir(workspacePath)
	if parent == workspacePath || taskDirName == "" || filepath.Base(parent) != taskDirName {
		return workspacePath
	}
	return parent
}
