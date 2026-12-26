package backendapp

import (
	"context"
	"errors"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/environmentsetup"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/secrets"
)

// newEnvironmentSetupService composes the environment setup service from the
// existing task, orchestrator, agent settings and secret services.
func newEnvironmentSetupService(
	cfg *config.Config,
	services *Services,
	repos *Repositories,
	orchestratorSvc *orchestrator.Service,
	lifecycleMgr agentruntime.AgentProfileChecker,
	eventBus bus.EventBus,
	secretStore secrets.SecretStore,
	log *logger.Logger,
) *environmentsetup.Service {
	timeout := cfg.Tasks.PreparationTimeout
	enabled := cfg.Features.EnvironmentSetup
	return environmentsetup.NewService(environmentsetup.Dependencies{
		Enabled:               enabled,
		Store:                 repos.Task,
		Tasks:                 services.Task,
		Launcher:              orchestratorSvc,
		SessionStopper:        orchestratorSvc,
		PromptSender:          orchestratorSvc,
		AgentProfiles:         repos.AgentSettings,
		AgentValidator:        services.Task,
		WorkflowSteps:         services.Workflow,
		Secrets:               secretStore,
		ValidateSecretBinding: services.Task.ValidateEnvironmentSetupSecretBinding,
		Repositories:          repos.Task,
		EventBus:              eventBus,
		AgentCheckRunner:      &environmentSetupAgentCheckAdapter{manager: lifecycleMgr},
		PreparationTimeout:    timeout,
		Logger:                log,
	})
}

var _ environmentsetup.SessionLauncher = (*orchestrator.Service)(nil)
var _ environmentsetup.SessionStopper = (*orchestrator.Service)(nil)
var _ environmentsetup.SessionCompleter = (*orchestrator.Service)(nil)
var _ environmentsetup.PromptSender = (*orchestrator.Service)(nil)

// environmentSetupAgentCheckAdapter converts the lifecycle agent check result
// into the environment setup service's result type.
type environmentSetupAgentCheckAdapter struct {
	manager agentruntime.AgentProfileChecker
}

func (a *environmentSetupAgentCheckAdapter) CheckAgentProfile(
	ctx context.Context,
	sessionID, agentProfileID string,
) (*environmentsetup.AgentProfileCheckResult, error) {
	if a == nil || a.manager == nil {
		return nil, errors.New("lifecycle manager is unavailable")
	}
	result, err := a.manager.CheckAgentProfile(ctx, sessionID, agentProfileID)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, nil
	}
	return &environmentsetup.AgentProfileCheckResult{
		Installed: result.Installed, SignedIn: result.SignedIn, Prompted: result.Prompted,
		Unsupported: result.Unsupported, Message: result.Message,
	}, nil
}
