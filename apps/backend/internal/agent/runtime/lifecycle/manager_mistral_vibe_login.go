package lifecycle

import (
	"errors"
	"fmt"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/task/models"
)

// ErrMistralVibeReauthRequired is the sentinel for launches of the built-in
// Mistral Vibe agent refused because the read-only login resolver reports no
// usable Vibe login (AC-AGENTS-MISTRAL-VIBE-002.5).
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
// login. It runs at the points where the launch path has already resolved the
// agent type name (launchInternal and promoteWorkspaceExecution), so it adds
// no profile resolution of its own and fires before credential preparation,
// workspace mutation, runtime allocation, or agent command building. Other
// agent types and an unconfigured resolver pass through. Active sessions are
// untouched — recovery and interaction paths never call this guard.
//
// The controller login is only authoritative for host-local executors, which
// share the controller's environment. Remote and containerized executors
// resolve their credentials later through the auth-mode and environment
// machinery, so the guard skips them: consulting the controller resolver
// there would block launches whose executor holds valid credentials and wave
// through launches whose destination cannot use the controller's login.
func (m *Manager) validateMistralVibeLoginAdmission(agentTypeName, executorType string) error {
	if m.mistralVibeLogin == nil || agentTypeName != mistralVibeAgentType {
		return nil
	}
	if models.IsRemoteExecutorType(models.ExecutorType(executorType)) {
		return nil
	}
	login := m.mistralVibeLogin()
	if login.State == agents.MistralVibeLoginReady {
		return nil
	}
	return &MistralVibeLoginRequiredError{State: login.State}
}
