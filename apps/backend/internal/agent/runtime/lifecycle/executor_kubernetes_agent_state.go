package lifecycle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	goruntime "runtime"
	"strings"

	"github.com/Masterminds/semver/v3"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"

	"github.com/kandev/kandev/internal/agent/agents"
	kubeexecutor "github.com/kandev/kandev/internal/agent/kubernetes"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	"github.com/kandev/kandev/internal/agent/remoteauth"
	"github.com/kandev/kandev/internal/common/launchwrapper"
	"github.com/kandev/kandev/internal/executors/authmode"
	"github.com/kandev/kandev/internal/task/models"
	pkgagent "github.com/kandev/kandev/pkg/agent"
)

const kubernetesDurableStateSessionsRoot = "/var/lib/kandev/sessions"

type kubernetesAgentStatePlan struct {
	Spec     *agents.AgentStateSpec
	Dir      string
	Delivery string
}

// kubernetesResolveAgentState decides whether this session may place its
// native agent state on the durable split-v1 mount. Every unqualified
// condition falls back to ephemeral home storage.
func kubernetesResolveAgentState(req *ExecutorCreateRequest) (kubernetesAgentStatePlan, bool) {
	if req == nil || req.AgentConfig == nil || req.SessionID == "" || req.Env == nil {
		return kubernetesAgentStatePlan{}, false
	}
	// Executor mode keeps the destination login in the pod home. A durable
	// state root would relocate it away from that login.
	if executorOwnsAgentAuth(req) {
		return kubernetesAgentStatePlan{}, false
	}
	if getMetadataString(req.Metadata, MetadataKeyKubernetesStorageLayout) != string(kubeexecutor.StorageLayoutSplitV1) {
		return kubernetesAgentStatePlan{}, false
	}
	spec := agents.StateSpecFor(req.AgentConfig)
	if spec == nil || spec.StateSubdir == "" || spec.StateEnvVar == "" {
		return kubernetesAgentStatePlan{}, false
	}
	if !spec.AnyRuntimeQualified() || hasCredentialConflict(req.Env, spec) {
		return kubernetesAgentStatePlan{}, false
	}
	if !kubernetesAgentStateEligible(req, spec) {
		return kubernetesAgentStatePlan{}, false
	}
	dir := path.Join(
		kubernetesDurableStateSessionsRoot,
		kubernetesSessionIDHash(req.SessionID),
		spec.StateSubdir,
	)
	if kubernetesAgentStateEnvOverridden(req, spec, dir) {
		return kubernetesAgentStatePlan{}, false
	}
	delivery, ok := kubernetesAgentCredentialDelivery(req, spec)
	if !ok || !spec.DurableSafe(delivery) {
		return kubernetesAgentStatePlan{}, false
	}
	return kubernetesAgentStatePlan{Spec: spec, Dir: dir, Delivery: delivery}, true
}

func kubernetesRecordedAuthModeCompatible(req *ExecutorCreateRequest, policy string) error {
	recordedMode := getMetadataString(req.Metadata, metadataKubernetesAgentAuthMode)
	currentMode := string(executorAgentAuthMode(req))
	if policy != string(agents.StatePolicyEphemeralHomeOnly) || currentMode == "" {
		return nil
	}
	incompatible := (currentMode == string(authmode.Executor) && recordedMode != string(authmode.Executor)) ||
		(currentMode == string(authmode.Managed) && recordedMode == string(authmode.Executor))
	if !incompatible {
		return nil
	}
	displayRecorded := recordedMode
	if displayRecorded == "" {
		displayRecorded = string(authmode.Managed)
	}
	return fmt.Errorf(
		"%w: recorded native agent state was created under the %s authentication mode and cannot move to %s",
		models.ErrWorkspaceReuseUnsafe, displayRecorded, currentMode,
	)
}

// kubernetesAgentStateEnvOverridden reports whether an explicit profile,
// wrapper, or template setting points the state env var somewhere other than
// the computed durable directory. A wrapper can redirect the CLI even when the
// profile env is empty, so it participates in the same override check.
func kubernetesAgentStateEnvOverridden(
	req *ExecutorCreateRequest,
	spec *agents.AgentStateSpec,
	dir string,
) bool {
	if override := strings.TrimSpace(req.Env[spec.StateEnvVar]); override != "" && path.Clean(override) != dir {
		return true
	}
	if launchWrapperSetsEnv(req.LaunchWrapper, spec.StateEnvVar) {
		return true
	}
	_, configured := kubernetesPinnedTemplateEnv(req.Metadata, spec.StateEnvVar)
	return configured
}

const metadataKubernetesAgentAuthMode = "kubernetes_agent_auth_mode"

// kubernetesResolveSessionAgentState pins the first launch's state location.
// Credential or runtime changes must fail explicitly instead of silently
// moving a session into a different CLI home and stranding native state.
func kubernetesResolveSessionAgentState(
	req *ExecutorCreateRequest,
) (kubernetesAgentStatePlan, bool, error) {
	if req.StateLayoutKnown && req.StateLayout != "" {
		switch models.TaskSessionStateLayout(req.StateLayout) {
		case models.TaskSessionStateLayoutDurableStateV1:
			plan, ok := kubernetesResolveAgentState(req)
			if !ok {
				return kubernetesAgentStatePlan{}, false, errors.New(
					"kubernetes lifecycle: pinned durable agent state is incompatible with the current credentials or runtime",
				)
			}
			req.Metadata[MetadataKeyKubernetesAgentStatePolicy] = string(agents.StatePolicyDurableStateRoot)
			req.Metadata[MetadataKeyKubernetesAgentStateHome] = plan.Dir
			return plan, true, nil
		case models.TaskSessionStateLayoutEphemeralHomeOnly,
			models.TaskSessionStateLayoutLegacyHome,
			models.TaskSessionStateLayoutLegacyDockerHostDir:
			req.Metadata[MetadataKeyKubernetesAgentStatePolicy] = string(agents.StatePolicyEphemeralHomeOnly)
			delete(req.Metadata, MetadataKeyKubernetesAgentStateHome)
			return kubernetesAgentStatePlan{}, false, nil
		}
	}
	if req.StateLayoutKnown && req.StateLayout == "" {
		plan, ok := kubernetesResolveAgentState(req)
		return plan, ok, nil
	}
	policy, home, recorded := kubernetesRecordedAgentState(req)
	if recorded {
		if err := kubernetesRecordedAuthModeCompatible(req, policy); err != nil {
			return kubernetesAgentStatePlan{}, false, err
		}
	} else if req.PreviousExecutionID != "" {
		// A retained session without a recorded policy used the managed session
		// home under the legacy layout. Treat it as ephemeral managed state so an
		// executor-mode switch fails before the pod home is used.
		if err := kubernetesRecordedAuthModeCompatible(req, string(agents.StatePolicyEphemeralHomeOnly)); err != nil {
			return kubernetesAgentStatePlan{}, false, err
		}
	}
	if req.Metadata != nil {
		if mode := string(executorAgentAuthMode(req)); mode != "" {
			req.Metadata[metadataKubernetesAgentAuthMode] = mode
		}
	}
	if recorded {
		switch policy {
		case string(agents.StatePolicyEphemeralHomeOnly):
			return kubernetesAgentStatePlan{}, false, nil
		case string(agents.StatePolicyDurableStateRoot):
			if home == "" {
				return kubernetesAgentStatePlan{}, false, errors.New(
					"kubernetes lifecycle: recorded durable agent state home is missing",
				)
			}
			plan, ok := kubernetesResolveAgentState(req)
			if !ok || plan.Dir != home {
				return kubernetesAgentStatePlan{}, false, errors.New(
					"kubernetes lifecycle: recorded durable agent state is incompatible with the current credentials or runtime",
				)
			}
			return plan, true, nil
		default:
			return kubernetesAgentStatePlan{}, false, errors.New(
				"kubernetes lifecycle: recorded agent state policy is invalid",
			)
		}
	}
	if req.PreviousExecutionID != "" {
		// A legacy session without a recorded choice used ephemeral home
		// storage. Keep that location rather than moving its native state.
		return kubernetesAgentStatePlan{}, false, nil
	}
	plan, ok := kubernetesResolveAgentState(req)
	if !ok {
		return kubernetesAgentStatePlan{}, false, nil
	}
	return plan, true, nil
}

func kubernetesRecordedAgentState(req *ExecutorCreateRequest) (policy, home string, recorded bool) {
	if req == nil || req.Metadata == nil {
		return "", "", false
	}
	if _, ok := req.Metadata[MetadataKeyKubernetesAgentStatePolicy]; !ok {
		return "", "", false
	}
	return getMetadataString(req.Metadata, MetadataKeyKubernetesAgentStatePolicy),
		getMetadataString(req.Metadata, MetadataKeyKubernetesAgentStateHome), true
}

// kubernetesSessionAgentStatePlan reads the pinned session choice for
// environment and overlay materialization. Fresh session selection uses
// kubernetesResolveSessionAgentState before this is called.
func kubernetesSessionAgentStatePlan(req *ExecutorCreateRequest) (kubernetesAgentStatePlan, bool) {
	if executorOwnsAgentAuth(req) {
		return kubernetesAgentStatePlan{}, false
	}
	policy, home, recorded := kubernetesRecordedAgentState(req)
	if !recorded {
		return kubernetesResolveAgentState(req)
	}
	if policy != string(agents.StatePolicyDurableStateRoot) || home == "" || req.AgentConfig == nil {
		return kubernetesAgentStatePlan{}, false
	}
	spec := agents.StateSpecFor(req.AgentConfig)
	if spec == nil || spec.StateEnvVar == "" {
		return kubernetesAgentStatePlan{}, false
	}
	expected := path.Join(
		kubernetesDurableStateSessionsRoot,
		kubernetesSessionIDHash(req.SessionID),
		spec.StateSubdir,
	)
	if path.Clean(home) != expected {
		return kubernetesAgentStatePlan{}, false
	}
	delivery, _ := kubernetesAgentCredentialDelivery(req, spec)
	return kubernetesAgentStatePlan{Spec: spec, Dir: home, Delivery: delivery}, true
}

func kubernetesAgentStateEligible(
	req *ExecutorCreateRequest,
	spec *agents.AgentStateSpec,
) bool {
	return kubernetesAgentRunsSupportedProtocol(req) &&
		kubernetesAgentStateRuntimeQualified(req, spec) &&
		!kubernetesAgentHasBinaryOverride(req, spec) &&
		!kubernetesAgentUsesFileCredential(req)
}

func kubernetesAgentRunsSupportedProtocol(req *ExecutorCreateRequest) bool {
	if req.IsPassthrough {
		return false
	}
	protocol := req.Protocol
	if protocol == "" && req.AgentConfig != nil {
		if agentRuntime := req.AgentConfig.Runtime(); agentRuntime != nil {
			protocol = string(agentRuntime.Protocol)
		}
	}
	return protocol == string(pkgagent.ProtocolACP) ||
		protocol == string(pkgagent.ProtocolCodexAppServer)
}

func kubernetesAgentStateRuntimeQualified(
	req *ExecutorCreateRequest,
	spec *agents.AgentStateSpec,
) bool {
	variant, ok := spec.RuntimeVariantFor(string(req.ManagedRuntimeFamily))
	if !ok || !variant.Qualified || variant.MinRuntimeVersion == "" {
		return false
	}
	minimum, err := semver.NewVersion(variant.MinRuntimeVersion)
	if err != nil {
		return false
	}
	if variant.RuntimePackage == "" {
		return nativeRuntimeAtLeast(req.NativeRuntimeVersionEvidence, minimum)
	}
	if req.ManagedRuntimeSource == managedruntime.OpenCodeSourceNative {
		// A native OpenCode binary does not prove the selected managed package.
		return false
	}
	managed, ok := req.AgentConfig.(agents.ManagedNPMRuntimeAgent)
	if !ok {
		return false
	}
	runtimeSpec := managed.ManagedNPMRuntime()
	if openCode, ok := req.AgentConfig.(*agents.OpenCodeACP); ok && req.ManagedRuntimeFamily != "" {
		familySpec, err := openCode.ManagedNPMRuntimeForFamily(req.ManagedRuntimeFamily)
		if err != nil {
			return false
		}
		runtimeSpec = familySpec
	}
	if runtimeSpec.Package != variant.RuntimePackage {
		return false
	}
	command := req.AgentConfig.BuildCommand(agents.CommandOptions{
		ManagedRuntimeVersion: req.ManagedRuntimeVersion,
		ManagedRuntimeFamily:  req.ManagedRuntimeFamily,
		ManagedRuntimeSource:  req.ManagedRuntimeSource,
	})
	invocation, ok := runtimeSpec.MatchRuntimeCommand(command.Args())
	if !ok {
		return false
	}
	version, ok := packageSpecVersion(invocation.PackageSpec)
	if !ok {
		return false
	}
	effective, err := semver.NewVersion(version)
	if err != nil {
		return false
	}
	return !effective.LessThan(minimum)
}

// nativeRuntimeAtLeast applies the inclusive SemVer floor to an observed
// native binary version. An unknown version never qualifies.
func nativeRuntimeAtLeast(version string, minimum *semver.Version) bool {
	version = strings.TrimSpace(version)
	if version == "" || minimum == nil {
		return false
	}
	effective, err := semver.NewVersion(version)
	if err != nil {
		return false
	}
	return !effective.LessThan(minimum)
}

func packageSpecVersion(packageSpec string) (string, bool) {
	separator := strings.LastIndexByte(packageSpec, '@')
	if separator <= 0 || separator == len(packageSpec)-1 {
		return "", false
	}
	return packageSpec[separator+1:], true
}

func kubernetesAgentHasBinaryOverride(
	req *ExecutorCreateRequest,
	spec *agents.AgentStateSpec,
) bool {
	if spec.BinaryOverrideEnvVar == "" {
		return false
	}
	if value := strings.TrimSpace(req.Env[spec.BinaryOverrideEnvVar]); value != "" {
		return true
	}
	if launchWrapperSetsEnv(req.LaunchWrapper, spec.BinaryOverrideEnvVar) {
		return true
	}
	_, configured := kubernetesPinnedTemplateEnv(req.Metadata, spec.BinaryOverrideEnvVar)
	return configured
}

// launchWrapperSetsEnv inspects the declarative CommandPrefix token list. An
// opaque interpreter script is not parsed or trusted; shell constructs that
// could compute an override at runtime keep the launch on ephemeral storage.
func launchWrapperSetsEnv(spec launchwrapper.Spec, name string) bool {
	if spec.IsZero() || name == "" {
		return false
	}
	needle := name + "="
	for _, token := range spec.Argv {
		if strings.Contains(token, needle) || strings.ContainsAny(token, "$`;&|<>") {
			return true
		}
	}
	return false
}

func kubernetesAgentUsesFileCredential(req *ExecutorCreateRequest) bool {
	catalog := remoteauth.BuildCatalogForHost(
		[]agents.Agent{req.AgentConfig}, goruntime.GOOS, mustUserHome(),
	)
	methods, err := kubernetesSelectedCredentialMethods(req, catalog)
	if err != nil {
		return true
	}
	return len(methods) > 0
}

// kubernetesPinnedTemplateEnv reads a main-container environment variable from
// the recorded workload snapshot. It distinguishes a template-authored value
// from the generated session environment so state resolution stays idempotent.
func kubernetesPinnedTemplateEnv(metadata map[string]interface{}, name string) (string, bool) {
	template, mainContainer := kubernetesPinnedPodTemplate(metadata)
	if template == nil {
		return "", false
	}
	for _, container := range template.Template.Spec.Containers {
		if container.Name != mainContainer {
			continue
		}
		var value string
		configured := false
		for _, env := range container.Env {
			if env.Name != name {
				continue
			}
			if env.ValueFrom != nil {
				value = ""
				configured = true
				continue
			}
			value = strings.TrimSpace(env.Value)
			configured = value != ""
		}
		return value, configured
	}
	return "", false
}

func kubernetesPinnedPodTemplate(
	metadata map[string]interface{},
) (*corev1.PodTemplate, string) {
	if template, mainContainer, ok := kubernetesSnapshotPodTemplate(metadata); ok {
		return template, mainContainer
	}
	mainContainer := getMetadataString(metadata, MetadataKeyKubernetesProfileMainContainer)
	if mainContainer == "" {
		mainContainer = getMetadataString(metadata, MetadataKeyKubernetesMainContainer)
	}
	if mainContainer == "" {
		mainContainer = kubeexecutor.DefaultMainContainerName
	}
	raw := getMetadataString(metadata, MetadataKeyKubernetesPodTemplateYAML)
	if raw == "" {
		return nil, mainContainer
	}
	template, err := kubeexecutor.ParsePodTemplate(raw)
	if err != nil {
		return nil, mainContainer
	}
	return template, mainContainer
}

func kubernetesSnapshotPodTemplate(
	metadata map[string]interface{},
) (*corev1.PodTemplate, string, bool) {
	raw := getMetadataString(metadata, MetadataKeyKubernetesProfileSnapshot)
	if raw == "" {
		return nil, "", false
	}
	var profile kubeexecutor.ProfileConfig
	if err := json.Unmarshal([]byte(raw), &profile); err != nil || profile.PodTemplateYAML == "" {
		return nil, "", false
	}
	template, err := kubeexecutor.ParsePodTemplate(profile.PodTemplateYAML)
	if err != nil {
		return nil, "", false
	}
	if profile.MainContainer == "" {
		profile.MainContainer = kubeexecutor.DefaultMainContainerName
	}
	return template, profile.MainContainer, true
}

func kubernetesAgentCredentialDelivery(
	req *ExecutorCreateRequest,
	spec *agents.AgentStateSpec,
) (string, bool) {
	if req != nil && req.LLMProxy != nil {
		return proxyStateCredentialDelivery(req)
	}
	if req.ProviderGatewayAuth != nil {
		return agents.StateDeliveryGateway, true
	}
	if spec == nil {
		return "", false
	}
	return spec.CredentialDelivery(req.Env, false)
}

func kubernetesSessionIDHash(sessionID string) string {
	sum := sha256.Sum256([]byte(sessionID))
	return hex.EncodeToString(sum[:16])
}

func (r *KubernetesExecutor) logKubernetesAgentState(req *ExecutorCreateRequest) {
	if r == nil || r.logger == nil || req == nil {
		return
	}
	agentID := ""
	delivery := ""
	policy := agents.StatePolicyEphemeralHomeOnly
	if req.AgentConfig != nil {
		agentID = req.AgentConfig.ID()
	}
	if plan, ok := kubernetesSessionAgentStatePlan(req); ok {
		policy = agents.StatePolicyDurableStateRoot
		delivery = plan.Delivery
	}
	r.logger.Debug("resolved Kubernetes agent state policy",
		zap.String("agent_id", agentID),
		zap.String("session_id", req.SessionID),
		zap.String("state_policy", string(policy)),
		zap.String("credential_delivery", delivery),
	)
}

type kubernetesAgentStateFiles interface {
	WriteFile(context.Context, string, []byte, os.FileMode) error
	ReadFile(context.Context, string) ([]byte, error)
}

// materializeKubernetesAgentStateConfig merges the qualified credential-store
// setting into the portable agent configuration, or into the retained file on
// a replacement Pod. The overlay runs after portable-config upload so a fresh
// host copy cannot discard the ephemeral store setting.
func (r *KubernetesExecutor) materializeKubernetesAgentStateConfig(
	ctx context.Context,
	uploader kubernetesAgentStateFiles,
	req *ExecutorCreateRequest,
	home string,
) error {
	if executorOwnsAgentAuth(req) {
		return nil
	}
	plan, ok := kubernetesSessionAgentStatePlan(req)
	if !ok || plan.Spec.StateConfigRelPath == "" || plan.Spec.EphemeralStoreConfig == nil {
		return nil
	}
	relative := path.Join(plan.Spec.StateSubdir, plan.Spec.StateConfigRelPath)
	source := path.Join(home, "."+relative)
	destination := path.Join(plan.Dir, plan.Spec.StateConfigRelPath)
	existing, err := readKubernetesAgentStateConfig(ctx, uploader, source, destination)
	if err != nil {
		return fmt.Errorf("kubernetes lifecycle: read agent durable state config: %w", err)
	}
	merged, err := plan.Spec.EphemeralStoreConfig(existing)
	if err != nil {
		return fmt.Errorf("kubernetes lifecycle: merge agent durable state config: %w", err)
	}
	if err := uploader.WriteFile(ctx, destination, merged, 0o600); err != nil {
		return fmt.Errorf("kubernetes lifecycle: write agent durable state config: %w", err)
	}
	return nil
}

func readKubernetesAgentStateConfig(
	ctx context.Context,
	uploader kubernetesAgentStateFiles,
	source, destination string,
) ([]byte, error) {
	data, err := uploader.ReadFile(ctx, destination)
	if err == nil {
		return data, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	data, err = uploader.ReadFile(ctx, source)
	if err == nil {
		return data, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return nil, err
}
