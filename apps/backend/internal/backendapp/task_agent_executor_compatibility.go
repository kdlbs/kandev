package backendapp

import (
	"context"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/registry"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
	agentsettingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

type taskAgentExecutorCompatibilityValidator struct {
	profiles              agentProfileCompatibilityReader
	agentRegistry         *registry.Registry
	dynamicResolver       profileExecutionValidator
	secrets               secrets.SecretStore
	validateOrgSecret     func(context.Context, string, string) (bool, error)
	validateWorkspaceSlot func(context.Context, string, string) error
}

type profileExecutionValidator interface {
	ValidateProfile(context.Context, string) error
}

type agentProfileCompatibilityReader interface {
	GetAgent(ctx context.Context, id string) (*agentsettingsmodels.Agent, error)
}

func (v taskAgentExecutorCompatibilityValidator) validateAgentFamily(
	ctx context.Context,
	profile *agentsettingsmodels.AgentProfile,
) (agents.Agent, error) {
	if v.profiles == nil || v.agentRegistry == nil {
		return nil, fmt.Errorf("agent compatibility registry is unavailable")
	}
	settingsAgent, err := v.profiles.GetAgent(ctx, profile.AgentID)
	if err != nil {
		return nil, fmt.Errorf("load agent family: %w", err)
	}
	if settingsAgent == nil {
		return nil, fmt.Errorf("agent family is unavailable")
	}
	if settingsAgent.Name == agents.DynamicAgentID {
		if v.dynamicResolver == nil {
			return nil, fmt.Errorf("dynamic agent routing validator is unavailable")
		}
		return nil, nil
	}
	registeredAgent, ok := v.agentRegistry.Get(settingsAgent.Name)
	if !ok || registeredAgent == nil || !registeredAgent.Enabled() || agents.IsVirtualAgent(registeredAgent) {
		return nil, fmt.Errorf("agent family %q cannot execute", settingsAgent.Name)
	}
	return registeredAgent, nil
}

func (v taskAgentExecutorCompatibilityValidator) ValidateAgentProfileForExecutor(
	ctx context.Context,
	profile *agentsettingsmodels.AgentProfile,
	executor *models.Executor,
	executorProfile *models.ExecutorProfile,
) error {
	if profile == nil {
		return fmt.Errorf("agent profile is unavailable")
	}
	if executor == nil {
		return fmt.Errorf("executor is unavailable")
	}
	if v.dynamicResolver != nil {
		if err := v.dynamicResolver.ValidateProfile(ctx, profile.ID); err != nil {
			return err
		}
	}
	registeredAgent, err := v.validateAgentFamily(ctx, profile)
	if err != nil {
		return err
	}
	if registeredAgent == nil {
		// Dynamic profiles have already passed the runtime validator and resolve
		// to a concrete candidate at launch.
		return nil
	}
	if !models.IsRemoteExecutorType(executor.Type) {
		return nil
	}
	if executorProfile == nil {
		return fmt.Errorf("remote executor profile is required")
	}
	return validateRemoteAgentCredentials(ctx, registeredAgent, profile, executor, executorProfile, v.secrets, v.validateOrgSecret, v.validateWorkspaceSlot)
}

func validateRemoteAgentCredentials(ctx context.Context, agent agents.Agent, profile *agentsettingsmodels.AgentProfile, executor *models.Executor, executorProfile *models.ExecutorProfile, store secrets.SecretStore, validateOrg func(context.Context, string, string) (bool, error), validateSlot func(context.Context, string, string) error) error {
	agentDeclaresProviderEnv := remoteauth.DeclaresProviderEnv(agent, profile.EnvVars) ||
		remoteauth.DeclaresProviderEnv(agent, executorProfile.EnvVars)
	mode, err := authmode.Resolve(authmode.Input{
		ExecutorType:             string(executor.Type),
		Config:                   executorProfile.Config,
		AgentDeclaresProviderEnv: agentDeclaresProviderEnv,
	})
	if err != nil {
		return fmt.Errorf("invalid agent authentication mode: %w", err)
	}
	return remoteauth.ValidateCredentialAdmission(ctx, remoteauth.AdmissionInput{
		ValidateOrgSecret:      validateOrg,
		ValidateWorkspaceSlot:  validateSlot,
		AgentID:                agent.ID(),
		ProfileEnvVars:         profile.EnvVars,
		ExecutorEnvVars:        executorProfile.EnvVars,
		ExecutorConfig:         executorProfile.Config,
		AuthMode:               mode,
		WorkspaceID:            models.ExecutorWorkspaceFromContext(ctx),
		ProviderEnvKeys:        remoteauth.ProviderEnvKeys(agent),
		ProviderEnvKeyPrefixes: remoteauth.ProviderEnvKeyPrefixes(agent),
		Catalog:                remoteauth.BuildCatalog([]agents.Agent{agent}),
		SecretStore:            store,
	})
}

func (v *taskAgentExecutorCompatibilityValidator) SetOrgSecretValidator(validate func(context.Context, string, string) (bool, error)) {
	v.validateOrgSecret = validate
}

func (v *taskAgentExecutorCompatibilityValidator) SetWorkspaceSlotValidator(validate func(context.Context, string, string) error) {
	v.validateWorkspaceSlot = validate
}
