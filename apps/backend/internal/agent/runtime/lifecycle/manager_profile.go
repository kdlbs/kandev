package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/agent/mcpconfig"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentruntime"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/internal/task/models"
)

// ResolveAgentProfile resolves an agent profile ID to profile information.
// This is exposed for external callers (like the orchestrator executor) to get profile info.
// The profile's model is guaranteed to be non-empty as it's validated at creation time.
func (m *Manager) ResolveAgentProfile(ctx context.Context, profileID string) (*AgentProfileInfo, error) {
	if m.profileResolver == nil {
		return nil, fmt.Errorf("profile resolver not configured")
	}
	return m.profileResolver.ResolveProfile(ctx, profileID)
}

// getAgentConfigForExecution retrieves the agent configuration for an execution.
// The execution must have AgentCommand set (which includes the agent type).
func (m *Manager) getAgentConfigForExecution(execution *AgentExecution) (agents.Agent, error) {
	agentConfig, _, err := m.getAgentConfigAndProfileForExecution(context.Background(), execution)
	return agentConfig, err
}

func (m *Manager) getAgentConfigAndProfileForExecution(ctx context.Context, execution *AgentExecution) (agents.Agent, *AgentProfileInfo, error) {
	if execution.AgentProfileID == "" {
		return nil, nil, fmt.Errorf("%w: execution %s has no agent profile ID",
			errRecoveredAgentIdentityAbsent, execution.ID)
	}

	if m.profileResolver == nil {
		return nil, nil, fmt.Errorf("profile resolver not configured")
	}

	profileInfo, err := m.profileResolver.ResolveProfile(ctx, execution.AgentProfileID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to resolve profile: %w", err)
	}
	if profileInfo == nil {
		return nil, nil, fmt.Errorf("%w: failed to resolve profile: empty profile",
			errRecoveredAgentIdentityAbsent)
	}

	agentTypeName := profileInfo.AgentName
	agentConfig, err := m.resolveLaunchableAgent(agentTypeName)
	if err != nil {
		return nil, nil, err
	}

	return agentConfig, profileInfo, nil
}

// resolveLaunchableAgent returns the registry agent for a resolved agent type
// name. Virtual execution families (such as the dynamic routing family) own
// no subprocess: selecting one for a direct launch must fail closed here
// with ErrVirtualProfile instead of reaching command building, where the
// empty virtual command would surface only as a generic empty-command error.
func (m *Manager) resolveLaunchableAgent(agentTypeName string) (agents.Agent, error) {
	agentConfig, ok := m.registry.Get(agentTypeName)
	if !ok {
		return nil, fmt.Errorf("%w: agent type %q not found in registry",
			errRecoveredAgentIdentityAbsent, agentTypeName)
	}
	if agents.IsVirtualAgent(agentConfig) {
		return nil, fmt.Errorf("%w: agent type %q: %w",
			errRecoveredAgentIdentityAbsent, agentTypeName, ErrVirtualProfile)
	}
	return agentConfig, nil
}

// resolveMcpServers centralizes MCP resolution for a session:
// - loads per-agent MCP config,
// - applies executor-scoped transport rules, allow/deny lists, URL rewrites, and env injection,
// - converts to ACP stdio server definitions used during session initialization.
func (m *Manager) resolveMcpServers(ctx context.Context, execution *AgentExecution, agentConfig agents.Agent) ([]agentctltypes.McpServer, error) {
	op, err := m.prepareExecutionMCP(ctx, execution, agentConfig)
	if err != nil {
		return nil, err
	}
	return op.servers, nil
}

func (m *Manager) resolveMcpServersForLaunch(ctx context.Context, req *LaunchRequest, agentConfig agents.Agent) ([]agentctltypes.McpServer, error) {
	if req == nil {
		return nil, nil
	}
	return m.resolveMcpServersForLaunchWithMetadata(ctx, req, req.Metadata, agentConfig)
}

func (m *Manager) resolveMcpServersForLaunchWithMetadata(ctx context.Context, req *LaunchRequest, metadata map[string]interface{}, agentConfig agents.Agent) ([]agentctltypes.McpServer, error) {
	if req == nil {
		return nil, nil
	}
	if m.mcpResolver != nil && req.WorkspaceID != "" {
		profileID := executionProfileID(req)
		return m.resolveEffectiveMcpServers(ctx, mcpconfig.ResolutionContext{
			WorkspaceID: req.WorkspaceID, RepositoryIDs: repositoryIDsFromLaunch(req),
			ProfileID: profileID, TaskID: req.TaskID, SessionID: req.SessionID, AutomationRunID: automationRunIDForLaunch(req),
		}, profileID, metadata, agentConfig, models.ExecutorType(req.ExecutorType).Runtime())
	}
	return m.resolveMcpServersWithParams(ctx, executionProfileID(req), metadata, agentConfig)
}

func (m *Manager) resolveEffectiveMcpServers(
	ctx context.Context, resolutionContext mcpconfig.ResolutionContext, profileID string, metadata map[string]interface{}, agentConfig agents.Agent, runtime agentruntime.Runtime,
) ([]agentctltypes.McpServer, error) {
	result, err := m.resolveEffectiveMCPResolution(ctx, resolutionContext, profileID, metadata, agentConfig, runtime)
	if err != nil {
		return nil, err
	}
	return mcpconfig.ToACPServers(result.Servers), nil
}

// resolveEffectiveMCPResolution applies executor policy to the process-bound automation selection.
// Unavailable template definitions remain visible as resolution decisions.
func (m *Manager) resolveEffectiveMCPResolution(
	ctx context.Context,
	resolutionContext mcpconfig.ResolutionContext,
	profileID string,
	metadata map[string]interface{},
	agentConfig agents.Agent,
	runtime agentruntime.Runtime,
) (*mcpconfig.EffectiveMCPResolution, error) {
	if agentConfig == nil {
		return &mcpconfig.EffectiveMCPResolution{}, nil
	}
	if runtime == "" {
		runtime = agentruntime.RuntimeStandalone
	}
	policy := mcpconfig.DefaultPolicyForRuntime(runtime)
	policy, executorID, err := m.applyExecutorMcpPolicy(profileID, "", metadata, policy)
	if err != nil {
		return nil, err
	}
	if raw, ok := metadata[mcpprofile.BuiltinBindingMetadataKey]; ok {
		binding, err := mcpprofile.ParseBuiltinBindingMetadata(raw)
		if err != nil {
			return nil, err
		}
		manifest := binding.BuiltinPackages
		if manifest.AutomationID != "" {
			resolutionContext.Automation = &mcpconfig.AutomationMCPContribution{AutomationID: manifest.AutomationID, WorkspaceID: manifest.WorkspaceID, TaskID: manifest.TaskID, Revision: manifest.AutomationRevision, DefinitionIDs: append([]string(nil), manifest.AutomationDefinitionIDs...)}
		}
	}
	result, err := m.mcpResolver.Resolve(ctx, resolutionContext, policy)
	if err != nil {
		return nil, err
	}
	mcpconfig.AddTemplateUnavailableDecisions(result, metadata)
	for _, decision := range result.Decisions {
		m.logger.Warn("MCP server was not attached",
			zap.String("profile_id", profileID), zap.String("executor_id", executorID),
			zap.String("definition_id", decision.DefinitionID), zap.String("reason_code", decision.ReasonCode))
	}
	return result, nil
}

// applyExecutorMcpPolicy reads executor metadata and applies any executor-scoped MCP policy
// override on top of the given default policy. It returns the updated policy and executor ID.
func (m *Manager) applyExecutorMcpPolicy(profileID string, executorID string, metadata map[string]interface{}, policy mcpconfig.Policy) (mcpconfig.Policy, string, error) {
	if metadata == nil {
		return policy, executorID, nil
	}
	if value, ok := metadata["executor_id"].(string); ok {
		executorID = value
	}
	value, ok := metadata["executor_mcp_policy"]
	if !ok {
		return policy, executorID, nil
	}
	updated, policyWarnings, err := mcpconfig.ApplyExecutorPolicy(policy, value)
	if err != nil {
		return policy, executorID, fmt.Errorf("invalid executor MCP policy: %w", err)
	}
	policy = updated
	for _, warning := range policyWarnings {
		m.logger.Warn("mcp policy warning",
			zap.String("profile_id", profileID),
			zap.String("executor_id", executorID),
			zap.String("warning", warning))
	}
	return policy, executorID, nil
}

// resolveMcpServersWithParams resolves MCP servers with explicit parameters.
// This is used by Launch() before the execution object exists.
func (m *Manager) resolveMcpServersWithParams(ctx context.Context, profileID string, metadata map[string]interface{}, agentConfig agents.Agent) ([]agentctltypes.McpServer, error) {
	if m.mcpProvider == nil || agentConfig == nil {
		return nil, nil
	}

	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		return nil, nil
	}

	config, err := m.mcpProvider.GetConfigByProfileID(ctx, profileID)
	if err != nil {
		if errors.Is(err, mcpconfig.ErrAgentMcpUnsupported) || errors.Is(err, mcpconfig.ErrAgentProfileNotFound) {
			return nil, nil
		}
		m.logger.Warn("failed to load MCP config",
			zap.String("profile_id", profileID),
			zap.Error(err))
		return nil, err
	}
	if config == nil || !config.Enabled {
		return nil, nil
	}

	// Get default runtime for MCP policy (used before execution exists)
	defaultRT, _ := m.getDefaultExecutorBackend()
	policy := mcpconfig.DefaultPolicyForRuntime(runtimeName(defaultRT))
	executorID := ""

	policy, executorID, err = m.applyExecutorMcpPolicy(profileID, executorID, metadata, policy)
	if err != nil {
		return nil, err
	}

	resolved, warnings, err := mcpconfig.Resolve(config, policy)
	if err != nil {
		return nil, err
	}
	for _, warning := range warnings {
		m.logger.Warn("mcp config warning",
			zap.String("profile_id", profileID),
			zap.String("executor_id", executorID),
			zap.String("warning", warning))
	}

	return mcpconfig.ToACPServers(resolved), nil
}

func runtimeName(rt ExecutorBackend) executor.Name {
	if rt == nil {
		return executor.NameUnknown
	}
	return rt.Name()
}

// resolveProfileSessionConfig resolves the ACP session config on an agent profile.
// Returns empty values if the profile cannot be resolved.
func (m *Manager) resolveProfileSessionConfig(ctx context.Context, profileID string) (string, string, map[string]string) {
	if profileID == "" || m.profileResolver == nil {
		return "", "", nil
	}
	info, err := m.profileResolver.ResolveProfile(ctx, profileID)
	if err != nil || info == nil {
		return "", "", nil
	}
	return info.Model, info.Mode, info.ConfigOptions
}

// resolveProfileSessionConfigAndPolicy resolves the ACP session config and
// the no-silent-model-fallback policy from a single ResolveProfile call.
// Session start needs both, so a shared lookup avoids two DB reads of the
// same profile per session.
func (m *Manager) resolveProfileSessionConfigAndPolicy(ctx context.Context, profileID string) (string, string, map[string]string, StartModelPolicy) {
	if profileID == "" || m.profileResolver == nil {
		return "", "", nil, StartModelPolicy{}
	}
	info, err := m.profileResolver.ResolveProfile(ctx, profileID)
	if err != nil || info == nil {
		return "", "", nil, StartModelPolicy{}
	}
	return info.Model, info.Mode, info.ConfigOptions, StartModelPolicy{
		Model:             info.Model,
		FallbackModel:     info.FallbackModel,
		AutoFallback:      info.AutoFallback,
		RequireExactModel: info.RequireExactModel,
	}
}

// resolveStartModelPolicy resolves the profile's no-silent-model-fallback
// policy (start model + optional fallback + legacy toggle). Returns a zero
// policy when the profile cannot be resolved, which the policy helper treats
// as "no start model configured".
func (m *Manager) resolveStartModelPolicy(ctx context.Context, profileID string) StartModelPolicy {
	if profileID == "" || m.profileResolver == nil {
		return StartModelPolicy{}
	}
	info, err := m.profileResolver.ResolveProfile(ctx, profileID)
	if err != nil || info == nil {
		return StartModelPolicy{}
	}
	return StartModelPolicy{
		Model:             info.Model,
		FallbackModel:     info.FallbackModel,
		AutoFallback:      info.AutoFallback,
		RequireExactModel: info.RequireExactModel,
	}
}

// initializeACPSession delegates to SessionManager for full ACP session initialization and prompting.
// We pass MarkBootReady (not MarkReady) for the no-prompt branches: dispatchInitialPrompt only
// invokes the callback when there's no taskDescription/attachments to send, which is a *boot*
// signal (the agent has never run a turn). When there IS a prompt, the callback is unused and
// MarkReady fires later from handleCompleteEvent — that path is the true turn-end.
//
// Persisted session runtime state and explicit overrides take precedence over
// profile defaults. This preserves user-selected model and reasoning-effort
// values across process recovery.
func (m *Manager) initializeACPSession(ctx context.Context, execution *AgentExecution, agentConfig agents.Agent, taskDescription string, attachments []MessageAttachment, mcpServers []agentctltypes.McpServer) error {
	profileModel, profileMode, profileConfigOptions, policy := m.resolveProfileSessionConfigAndPolicy(ctx, execution.AgentProfileID)
	info := m.sessionWorkspaceInfo(ctx, execution)
	reportableConfigOptions := unavailableLaunchSettingsCandidates(info)
	runtimeModel, runtimeMode, runtimeConfigOptions := sessionRuntimeOverridesFromInfo(info)
	profileModel, profileConfigOptions, runtimeModel, runtimeConfigOptions = applyStartingSessionSeed(
		info, profileModel, profileConfigOptions, runtimeModel, runtimeConfigOptions,
	)
	startupGeneration := execution.startupAttemptSnapshot()
	setup, revision, captured := capturedMCPSetup(ctx)
	markBootReady := func(executionID string) error {
		return m.markBootReadyForStartup(context.Background(), executionID, startupGeneration)
	}
	setupAccepted := func(attemptID string) {
		if captured {
			execution.withStartupAttempt(startupGeneration, func(string) {
				m.recordAcceptedMCPSetupOperation(context.Background(), execution, setup, revision, attemptID)
			})
		}
	}
	// The effective runtime model (user-selected, persisted session state)
	// takes precedence over the profile's start model for the session; the
	// policy still carries the profile's fallback settings so a gone
	// effective model is handled the same way (InitializeAndPromptWithLayers
	// resolves the effective model and applies the policy).
	return m.sessionManager.initializeAndPromptWithLayers(
		ctx, execution, agentConfig, taskDescription, attachments, mcpServers, markBootReady,
		profileModel, profileMode, profileConfigOptions,
		runtimeModel, runtimeMode, runtimeConfigOptions,
		policy, reportableConfigOptions, setupAccepted,
	)
}

func unavailableLaunchSettingsCandidates(info *WorkspaceInfo) map[string]string {
	if info == nil {
		return nil
	}
	options := maps.Clone(info.StartingConfigOptions)
	if options == nil {
		options = make(map[string]string, len(info.ExplicitRuntimeConfigOptions))
	}
	for id, value := range info.ExplicitRuntimeConfigOptions {
		options[id] = value
	}
	return options
}

func (m *Manager) sessionRuntimeOverrides(ctx context.Context, execution *AgentExecution) (string, string, map[string]string) {
	return sessionRuntimeOverridesFromInfo(m.sessionWorkspaceInfo(ctx, execution))
}

func sessionRuntimeOverridesFromInfo(info *WorkspaceInfo) (string, string, map[string]string) {
	if info == nil {
		return "", "", nil
	}
	var options map[string]string
	if info.RuntimeConfigOptionsSet {
		options = maps.Clone(info.RuntimeConfigOptions)
	}
	return info.RuntimeModel, info.SessionMode, options
}

// applyStartingSessionSeed folds a pending session's new-task seed into the
// pre-rule profile layer so first-launch capture includes it. Runtime override
// fields equal to the seed are already represented by that layer and are not
// replayed a second time; other runtime overrides (workflow sets or manual
// edits) remain in the runtime layer and apply after capture.
func applyStartingSessionSeed(
	info *WorkspaceInfo,
	profileModel string,
	profileConfigOptions map[string]string,
	runtimeModel string,
	runtimeConfigOptions map[string]string,
) (string, map[string]string, string, map[string]string) {
	if info == nil || (!info.StartingConfigOptionsSet && info.StartingModel == "") {
		return profileModel, profileConfigOptions, runtimeModel, runtimeConfigOptions
	}
	if info.StartingModel != "" {
		if runtimeModel == info.StartingModel {
			runtimeModel = ""
		}
		profileModel = info.StartingModel
	}
	if len(info.StartingConfigOptions) > 0 {
		merged := maps.Clone(profileConfigOptions)
		if merged == nil {
			merged = make(map[string]string, len(info.StartingConfigOptions))
		}
		for id, value := range info.StartingConfigOptions {
			merged[id] = value
			if runtimeConfigOptions[id] == value {
				delete(runtimeConfigOptions, id)
			}
		}
		profileConfigOptions = merged
	}
	return profileModel, profileConfigOptions, runtimeModel, runtimeConfigOptions
}

func (m *Manager) effectiveSessionRuntimeConfig(ctx context.Context, execution *AgentExecution, profileModel, profileMode string, profileConfigOptions map[string]string) (string, string, map[string]string) {
	model, mode, configOptions, _ := m.effectiveSessionRuntimeConfigWithPresence(
		ctx, execution, profileModel, profileMode, profileConfigOptions,
	)
	return model, mode, configOptions
}

func (m *Manager) effectiveSessionRuntimeConfigWithPresence(
	ctx context.Context,
	execution *AgentExecution,
	profileModel, profileMode string,
	profileConfigOptions map[string]string,
) (string, string, map[string]string, bool) {
	model := profileModel
	mode := profileMode
	configOptions := maps.Clone(profileConfigOptions)
	configOptionsSet := profileConfigOptions != nil
	info := m.sessionWorkspaceInfo(ctx, execution)
	if info == nil {
		return model, mode, configOptions, configOptionsSet
	}
	if info.RuntimeModel != "" {
		model = info.RuntimeModel
	}
	if info.SessionMode != "" {
		mode = info.SessionMode
	}
	if info.RuntimeConfigOptionsSet {
		configOptions = maps.Clone(info.RuntimeConfigOptions)
		if configOptions == nil {
			configOptions = make(map[string]string)
		}
		configOptionsSet = true
	}
	return model, mode, configOptions, configOptionsSet
}

// effectiveSessionMode prefers a session-level permission mode persisted in the
// session metadata (session_mode — declared via the set_session_mode workflow
// action or a user toggle) over the agent profile's default mode. This makes a
// fresh launch start in the declared mode before the first prompt, rather than
// reverting to the profile default. Falls back to profileMode when no provider
// is wired, the lookup fails, or no session mode is set. See issue #1183.
func (m *Manager) effectiveSessionMode(ctx context.Context, execution *AgentExecution, profileMode string) string {
	mode, _ := m.effectiveSessionModeWithSource(ctx, execution, profileMode)
	return mode
}

// ModeSource names which layer supplied the effective session mode.
type ModeSource string

const (
	// ModeSourceAgentProfile means the mode came from the agent profile.
	ModeSourceAgentProfile ModeSource = "agent_profile"
	// ModeSourceSessionOverride means a persisted session_mode won. It is
	// written both by the user's mode toggle and by a set_session_mode
	// workflow action, so a profile mode losing here is expected, not a bug —
	// but it has to be visible.
	ModeSourceSessionOverride ModeSource = "session_override"
	// ModeSourceNone means no layer requested a mode.
	ModeSourceNone ModeSource = "none"
)

// effectiveSessionModeWithSource returns the effective mode and the layer that
// supplied it. Without the source, a profile mode that lost to a persisted
// override is invisible: the session simply runs in a mode nobody can trace.
func (m *Manager) effectiveSessionModeWithSource(
	ctx context.Context, execution *AgentExecution, profileMode string,
) (string, ModeSource) {
	info := m.sessionWorkspaceInfo(ctx, execution)
	if info != nil && info.SessionMode != "" {
		return info.SessionMode, ModeSourceSessionOverride
	}
	if profileMode == "" {
		return "", ModeSourceNone
	}
	return profileMode, ModeSourceAgentProfile
}

func (m *Manager) sessionWorkspaceInfo(ctx context.Context, execution *AgentExecution) *WorkspaceInfo {
	if m.workspaceInfoProvider == nil || execution == nil {
		return nil
	}
	info, err := m.workspaceInfoProvider.GetWorkspaceInfoForSession(ctx, execution.TaskID, execution.SessionID)
	if err != nil {
		return nil
	}
	return info
}
