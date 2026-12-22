package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/agent/agents"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/task/models"
)

// ErrMistralVibeReauthRequired is the sentinel for launches of the built-in
// Mistral Vibe agent refused because the read-only login resolver reports no
// usable Vibe login.
var ErrMistralVibeReauthRequired = errors.New("mistral vibe: re-authentication required")

// MistralVibeLoginRequiredError reports the login state that blocked a Vibe
// launch. It carries the usability state only, never credential material.
type MistralVibeLoginRequiredError struct {
	State agents.MistralVibeLoginState
}

func (e *MistralVibeLoginRequiredError) Error() string {
	return fmt.Sprintf("%s: login state %q", ErrMistralVibeReauthRequired, e.State)
}

func (e *MistralVibeLoginRequiredError) Unwrap() error { return ErrMistralVibeReauthRequired }

// mistralVibeAgentType is the registry agent type name of the built-in
// Mistral Vibe agent (MistralVibeACP.ID).
const mistralVibeAgentType = "mistral-vibe-acp"

// validateMistralVibeLoginAdmission blocks new launches of the built-in
// Mistral Vibe agent when the read-only login resolver reports no usable
// login. It runs in launchInternal and promoteWorkspaceExecution after agent
// and auth selection, and checks the effective API key with the normal launch
// environment rules before workspace mutation or runtime allocation. Other
// agent types and an unconfigured resolver pass through. Active sessions are
// untouched — recovery and interaction paths never call this guard.
//
// The controller login is only authoritative for host-local executors, which
// share the controller's environment. Remote and containerized executors
// resolve their credentials later through the auth-mode and environment
// machinery, so the guard skips them: consulting the controller resolver
// there would block launches whose executor holds valid credentials and wave
// through launches whose destination cannot use the controller's login.
func (m *Manager) validateMistralVibeLoginAdmission(
	ctx context.Context,
	agentTypeName, executorType string,
	req *LaunchRequest,
	agentConfig agents.Agent,
	profileInfo *AgentProfileInfo,
) error {
	if m.mistralVibeLogin == nil || agentTypeName != mistralVibeAgentType {
		return nil
	}
	if models.IsRemoteExecutorType(models.ExecutorType(executorType)) {
		return nil
	}
	configured, err := m.hasEffectiveMistralVibeAPIKey(ctx, req, agentConfig, profileInfo)
	if err != nil {
		return err
	}
	if configured {
		return nil
	}
	login := m.mistralVibeLogin(ctx)
	if err := ctx.Err(); err != nil {
		return err
	}
	if login.State == agents.MistralVibeLoginReady {
		return nil
	}
	return &MistralVibeLoginRequiredError{State: login.State}
}

func (m *Manager) hasEffectiveMistralVibeAPIKey(
	ctx context.Context,
	req *LaunchRequest,
	agentConfig agents.Agent,
	profileInfo *AgentProfileInfo,
) (bool, error) {
	if req == nil {
		return false, nil
	}
	if profileInfo == nil && executionProfileID(req) != "" && m.profileResolver != nil {
		resolved, err := m.profileResolver.ResolveProfile(ctx, executionProfileID(req))
		if err != nil {
			return false, fmt.Errorf("resolve agent profile for Mistral Vibe admission: %w", err)
		}
		profileInfo = resolved
	}
	// Reuse the launch environment builder for source precedence and auth-mode
	// filtering, while limiting resolution to the one credential this gate needs.
	keyReq := *req
	keyReq.Env = make(map[string]string, 1)
	if value, exists := req.Env["MISTRAL_API_KEY"]; exists {
		keyReq.Env["MISTRAL_API_KEY"] = value
	}
	keyReq.EnvironmentDefinitions = make([]runtimeenv.Definition, 0, 1)
	for _, definition := range req.EnvironmentDefinitions {
		if definition.Key == "MISTRAL_API_KEY" {
			keyReq.EnvironmentDefinitions = append(keyReq.EnvironmentDefinitions, definition)
		}
	}
	var keyProfile *AgentProfileInfo
	if profileInfo != nil {
		profileCopy := *profileInfo
		profileCopy.EnvVars = nil
		for _, entry := range profileInfo.EnvVars {
			if entry.Key == "MISTRAL_API_KEY" {
				profileCopy.EnvVars = append(profileCopy.EnvVars, entry)
			}
		}
		keyProfile = &profileCopy
	}
	env, err := m.buildEnvForExecution(m.launchSecretContext(ctx, &keyReq), "", &keyReq, agentConfig, keyProfile)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(env["MISTRAL_API_KEY"]) != "", nil
}
