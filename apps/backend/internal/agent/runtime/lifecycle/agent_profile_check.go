package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/remoteauth"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/agentctl/server/utility"
	"github.com/kandev/kandev/internal/common/securityutil"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	// Agent check level values shared with the environment setup surface.
	AgentProfileCheckPassed = "passed"
	AgentProfileCheckFailed = "failed"
	AgentProfileCheckNotRun = "not_run"

	agentProfileCheckTimeout = 2 * time.Minute
	agentProfileCheckPrompt  = "Reply with the single word OK."
)

// AgentProfileCheckResult reports installed, signed in and answered a test
// prompt as separate levels for one agent profile.
type AgentProfileCheckResult struct {
	Installed   string `json:"installed"`
	SignedIn    string `json:"signed_in"`
	Prompted    string `json:"prompted"`
	Unsupported bool   `json:"unsupported"`
	Message     string `json:"message,omitempty"`
}

// CheckAgentProfile checks one agent profile in a prepared environment. It
// resolves the same profile environment, executor environment, selected
// executor authentication methods and provider gateway as a task launch of
// that agent. Unsupported agents return Unsupported without being reported as
// passed or failed.
func (m *Manager) CheckAgentProfile(ctx context.Context, sessionID, profileID string) (*AgentProfileCheckResult, error) {
	if m.profileResolver == nil {
		return nil, fmt.Errorf("agent profile resolver is not configured")
	}
	if strings.TrimSpace(sessionID) == "" {
		return nil, fmt.Errorf("session_id is required")
	}
	profile, err := m.profileResolver.ResolveProfile(ctx, profileID)
	if err != nil {
		if errors.Is(err, ErrVirtualProfile) {
			return unsupportedAgentCheck("dynamic agent profiles cannot be tested automatically"), nil
		}
		return nil, err
	}
	if profile == nil || profile.AgentID == "" {
		return nil, fmt.Errorf("agent profile %q is not executable", profileID)
	}
	agentName, ia, agentConfig, unsupported := m.agentForCheck(profile)
	if unsupported != "" {
		return unsupportedAgentCheck(unsupported), nil
	}
	defer m.acquireOpenCodeLaunchAdmission(agentConfig.ID())()
	execution, err := m.GetOrEnsureExecution(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("no execution available for session %s: %w", sessionID, err)
	}
	ctx = m.executionSecretContext(ctx, execution)
	executorProfile, workspaceID := m.executorProfileForAgentCheck(ctx, execution)
	if isLLMProxyBound(executorProfile, agentConfig) {
		return unsupportedAgentCheck("agents bound to the LLM proxy cannot be tested automatically"), nil
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return nil, fmt.Errorf("agentctl client not available for session %s", sessionID)
	}
	executorConfig := map[string]string(nil)
	var executorEnv []settingsmodels.ProfileEnvVar
	if executorProfile != nil {
		executorConfig = executorProfile.Config
		executorEnv = executorProfile.EnvVars
	}
	request, err := m.buildProfileInferencePromptRequest(
		ctx, execution, profile, agentName, agentConfig, ia, agentProfileCheckPrompt,
		executorConfig, workspaceID, executorEnv,
	)
	if err != nil {
		return &AgentProfileCheckResult{
			Installed: AgentProfileCheckFailed,
			SignedIn:  AgentProfileCheckNotRun,
			Prompted:  AgentProfileCheckNotRun,
			Message:   sanitizeAgentCheckMessage(err.Error()),
		}, nil
	}
	request.MaxTokens = 16
	result := &AgentProfileCheckResult{
		Installed: AgentProfileCheckNotRun,
		SignedIn:  AgentProfileCheckNotRun,
		Prompted:  AgentProfileCheckNotRun,
	}
	probe := &utility.ProbeRequest{
		AgentID:         agentName,
		Model:           profile.Model,
		Mode:            profile.Mode,
		ConfigOptions:   profile.ConfigOptions,
		InferenceConfig: request.InferenceConfig,
	}
	if probeAgentForCheck(ctx, client, probe, result) {
		promptAgentForCheck(ctx, client, request, result)
	}
	return result, nil
}

// agentForCheck returns the agent that runs the profile, or the reason why it
// cannot be tested without a user.
func (m *Manager) agentForCheck(profile *AgentProfileInfo) (string, agents.InferenceAgent, agents.Agent, string) {
	if profile.CLIPassthrough {
		return "", nil, nil, "passthrough agent profiles cannot be tested automatically"
	}
	agentName := profile.AgentName
	if agentName == "" {
		agentName = profile.AgentID
	}
	ia, ok := m.registry.GetInferenceAgent(agentName)
	if !ok {
		return "", nil, nil, fmt.Sprintf("agent %q does not support unattended prompts", agentName)
	}
	agentConfig, ok := ia.(agents.Agent)
	if !ok || !agentConfig.Enabled() {
		return "", nil, nil, fmt.Sprintf("agent %q is disabled or unavailable", agentName)
	}
	if cfg := ia.InferenceConfig(); cfg == nil || !cfg.Supported {
		return "", nil, nil, fmt.Sprintf("agent %q does not support unattended prompts", agentName)
	}
	return agentName, ia, agentConfig, ""
}

// probeAgentForCheck records whether the agent is installed and signed in, and
// reports whether a test prompt can follow.
func probeAgentForCheck(ctx context.Context, client *agentctl.Client, probe *utility.ProbeRequest, result *AgentProfileCheckResult) bool {
	probeCtx, cancel := context.WithTimeout(ctx, agentProfileCheckTimeout)
	defer cancel()
	resp, err := client.Probe(probeCtx, probe)
	switch {
	case err != nil:
		result.Installed = AgentProfileCheckFailed
		result.Message = sanitizeAgentCheckMessage(err.Error())
	case resp == nil:
		result.Installed = AgentProfileCheckFailed
		result.Message = "agent probe returned no response"
	case resp.Success:
		result.Installed = AgentProfileCheckPassed
		result.SignedIn = AgentProfileCheckPassed
		return true
	case isAgentAuthFailure(resp):
		result.Installed = AgentProfileCheckPassed
		result.SignedIn = AgentProfileCheckFailed
		result.Message = agentCheckMessage(resp.Error, "agent sign-in failed")
	default:
		result.Installed = AgentProfileCheckFailed
		result.Message = agentCheckMessage(resp.Error, "agent probe failed")
	}
	return false
}

func promptAgentForCheck(ctx context.Context, client *agentctl.Client, request *utility.PromptRequest, result *AgentProfileCheckResult) {
	promptCtx, cancel := context.WithTimeout(ctx, agentProfileCheckTimeout)
	defer cancel()
	resp, err := client.InferencePrompt(promptCtx, request)
	result.Prompted = AgentProfileCheckFailed
	switch {
	case err != nil:
		result.Message = sanitizeAgentCheckMessage(err.Error())
	case resp == nil:
		result.Message = "test prompt returned no response"
	case !resp.Success:
		result.Message = agentCheckMessage(resp.Error, "test prompt failed")
	case strings.TrimSpace(resp.Response) == "":
		result.Message = "test prompt returned an empty answer"
	default:
		result.Prompted = AgentProfileCheckPassed
	}
}

func agentCheckMessage(message, fallback string) string {
	if sanitized := sanitizeAgentCheckMessage(message); sanitized != "" {
		return sanitized
	}
	return fallback
}

func unsupportedAgentCheck(message string) *AgentProfileCheckResult {
	return &AgentProfileCheckResult{
		Installed:   AgentProfileCheckNotRun,
		SignedIn:    AgentProfileCheckNotRun,
		Prompted:    AgentProfileCheckNotRun,
		Unsupported: true,
		Message:     message,
	}
}

func isAgentAuthFailure(resp *utility.ProbeResponse) bool {
	if resp == nil {
		return false
	}
	if resp.FailureCode == utility.ProbeFailureAuthenticationRequired {
		return true
	}
	text := strings.ToLower(strings.TrimSpace(resp.Error))
	for _, marker := range []string{"authentication required", "not authenticated", "not logged in", "login required", "unauthorized", "sign in"} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func sanitizeAgentCheckMessage(message string) string {
	return securityutil.SanitizeCredentialsUnbounded(strings.TrimSpace(message))
}

func (m *Manager) executorProfileForAgentCheck(ctx context.Context, execution *AgentExecution) (*models.ExecutorProfile, string) {
	if execution == nil || m.executorProfileReader == nil {
		if execution != nil {
			return nil, execution.WorkspaceID
		}
		return nil, ""
	}
	profileID := strings.TrimSpace(execution.ExecutionProfileID)
	workspaceID := execution.WorkspaceID
	if session, err := m.executorProfileReader.GetTaskSession(ctx, execution.SessionID); err == nil && session != nil {
		if session.ExecutorProfileID != "" {
			profileID = session.ExecutorProfileID
		}
		if workspaceID == "" && session.TaskID != "" {
			if task, taskErr := m.executorProfileReader.GetTask(ctx, session.TaskID); taskErr == nil && task != nil {
				workspaceID = task.WorkspaceID
			}
		}
	}
	if profileID == "" {
		profileID = getMetadataString(execution.MetadataSnapshot(), MetadataKeyExecutorProfileID)
	}
	if profileID == "" {
		return nil, workspaceID
	}
	profile, err := m.executorProfileReader.GetExecutorProfile(ctx, profileID)
	if err != nil {
		return nil, workspaceID
	}
	return profile, workspaceID
}

func isLLMProxyBound(profile *models.ExecutorProfile, agentConfig agents.Agent) bool {
	if profile == nil || agentConfig == nil {
		return false
	}
	raw := strings.TrimSpace(profile.Config[remoteauth.LLMProxyBindingsConfigKey])
	if raw == "" {
		return false
	}
	return strings.Contains(raw, `"`+agentConfig.ID()+`"`)
}
