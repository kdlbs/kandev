package controller

import (
	"context"
	"database/sql"
	"errors"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/antigravityruntime"
	"github.com/kandev/kandev/internal/agent/copilotplugins"
	"github.com/kandev/kandev/internal/agent/hostutility"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/agent/settings/cliflags"
	"github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/secrets"
)

var (
	errWorkspaceProfileDiscovery = errors.New("workspace credentials require execution context")
	ErrInvalidProfileDiscovery   = errors.New("invalid profile discovery context")
	ErrProfileDiscoveryMissing   = errors.New("profile discovery target not found")
)

const agentAuthenticationRequiredMessage = "agent authentication is required"

func (c *Controller) FetchProfileDynamicModels(
	ctx context.Context,
	agentName string,
	req dto.ProfileCapabilityRequest,
) (*dto.DynamicModelsResponse, error) {
	return c.fetchProfileDynamicModels(ctx, agentName, req, nil)
}

// profileProbeObserver sees a completed probe with the exact context it ran in.
type profileProbeObserver func(hostutility.ProfileProbeContext, hostutility.ProfileCapabilityResult) *dto.CatalogPublicationDTO

func (c *Controller) fetchProfileDynamicModels(
	ctx context.Context,
	agentName string,
	req dto.ProfileCapabilityRequest,
	observe profileProbeObserver,
) (*dto.DynamicModelsResponse, error) {
	resp, err := c.probeProfileModels(ctx, agentName, req, observe)
	if errors.Is(err, errWorkspaceProfileDiscovery) {
		return resp, nil
	}
	if err != nil {
		return nil, err
	}
	return c.finishDynamicModels(ctx, agentName, resp, req.Refresh), nil
}

// probeProfileModels returns only what the profile's own account and environment
// offer. FetchProfileDynamicModels adds the models that the agent's command-line
// tool lists for the host account. errWorkspaceProfileDiscovery comes with a
// not_configured response.
func (c *Controller) probeProfileModels(
	ctx context.Context,
	agentName string,
	req dto.ProfileCapabilityRequest,
	observe profileProbeObserver,
) (*dto.DynamicModelsResponse, error) {
	if c.agentRegistry == nil {
		return nil, ErrAgentNotFound
	}
	if _, ok := c.agentRegistry.Get(agentName); !ok {
		return nil, ErrAgentNotFound
	}
	profileContext, err := c.resolveProfileProbeContext(ctx, agentName, req.AuthorizationScope, req.ProfileID, req.LaunchSettings, nil)
	if err != nil && !errors.Is(err, errWorkspaceProfileDiscovery) {
		return nil, err
	}
	resp := &dto.DynamicModelsResponse{
		AgentName: agentName, RuntimeVariant: c.localRuntimeVariant(ctx, agentName),
		Status: string(hostutility.StatusNotConfigured),
		Models: []dto.ModelEntryDTO{}, Modes: []dto.ModeEntryDTO{},
	}
	if err != nil {
		return resp, err
	}
	if c.hostUtility == nil {
		return resp, nil
	}
	provider, ok := c.hostUtility.(profileHostUtilityProvider)
	if !ok {
		resp.Status = string(hostutility.StatusUnsupported)
		message := "profile discovery is not supported by this host utility"
		resp.Error = &message
		return resp, nil
	}
	result, err := provider.ProbeProfileCapabilities(ctx, agentName, hostutility.ProfileCapabilityRequest{
		Context: profileContext, Refresh: req.Refresh,
	})
	if err != nil {
		return nil, err
	}
	caps := result.Capabilities
	currentVariant := c.localRuntimeVariant(ctx, agentName)
	if agentName == agents.AntigravityACPAgentID {
		if currentVariant == "" {
			resp.RuntimeVariant = ""
			resp.Status = string(hostutility.StatusNotInstalled)
			return resp, nil
		}
		if caps.RuntimeVariant != currentVariant {
			resp.RuntimeVariant = currentVariant
			resp.Status = string(hostutility.StatusProbing)
			return resp, nil
		}
	}
	applyProfileCapabilities(resp, agentName, &profileContext, result)
	if observe != nil {
		resp.Publication = observe(profileContext, result)
	}
	return resp, nil
}

func applyProfileCapabilities(
	resp *dto.DynamicModelsResponse,
	agentName string,
	profileContext *hostutility.ProfileProbeContext,
	result hostutility.ProfileCapabilityResult,
) {
	caps := result.Capabilities
	resp.RuntimeVariant = caps.RuntimeVariant
	resp.Status = string(caps.Status)
	resp.CheckedAt = caps.LastCheckedAt
	resp.ContextRevision = result.ContextRevision
	resp.RuntimeInfo = caps.RuntimeInfo
	resp.ReasonCode = profileProbeReasonCode(agentName, profileContext, caps.Status, result.ReasonCode)
	if caps.Error != "" {
		message := profileFailureMessage(caps.Status)
		resp.Error = &message
	}
	setProfileCatalog(resp, caps)
	if agentName == agents.CopilotACPAgentID && caps.Status == hostutility.StatusOK {
		resp.CopilotFusionTiers = result.CopilotFusionTiers
	}
}

func setProfileCatalog(resp *dto.DynamicModelsResponse, caps hostutility.AgentCapabilities) {
	resp.CurrentModelID = caps.CurrentModelID
	resp.CurrentModeID = caps.CurrentModeID
	for _, model := range caps.Models {
		resp.Models = append(resp.Models, dto.ModelEntryDTO{
			ID: model.ID, Name: model.Name, Description: model.Description,
			IsDefault: model.ID == caps.CurrentModelID, Meta: model.Meta,
		})
	}
	for _, mode := range caps.Modes {
		resp.Modes = append(resp.Modes, dto.ModeEntryDTO{ID: mode.ID, Name: mode.Name, Description: mode.Description, Meta: mode.Meta})
	}
	for _, command := range caps.Commands {
		resp.Commands = append(resp.Commands, dto.CommandEntryDTO{Name: command.Name, Description: command.Description})
	}
}

func profileProbeReasonCode(
	agentName string,
	profileContext *hostutility.ProfileProbeContext,
	status hostutility.Status,
	reasonCode string,
) string {
	if agentName != agents.CopilotACPAgentID || profileContext == nil ||
		len(profileContext.CopilotSelectedPlugins) == 0 || status != hostutility.StatusUnsupported ||
		reasonCode != string(copilotplugins.ReasonPolicyUnverified) {
		return ""
	}
	return reasonCode
}

func (c *Controller) resolveProfileProbeContext(
	ctx context.Context,
	agentName, authorizationScope, profileID string,
	launchSettings *dto.ProfileLaunchSettingsRequest,
	modeOverride *string,
) (hostutility.ProfileProbeContext, error) {
	if c.repo == nil || c.agentRegistry == nil || authorizationScope == "" {
		return hostutility.ProfileProbeContext{}, ErrInvalidProfileDiscovery
	}
	agentID, registered, inference, err := c.resolveProfileProbeAgent(ctx, agentName, profileID != "")
	if err != nil {
		return hostutility.ProfileProbeContext{}, err
	}
	profile, err := c.resolveProfileDiscoveryProfile(ctx, profileID, agentID)
	if err != nil {
		return hostutility.ProfileProbeContext{}, err
	}
	launch, err := c.resolveProfileProbeLaunchSettings(ctx, registered, profile, launchSettings)
	if err != nil {
		return hostutility.ProfileProbeContext{}, err
	}
	if err := validateDevinProfilePermissionIntent(
		agentName,
		profilePermissionIntentMode(profile, launchSettings, modeOverride),
		launch.envVars,
	); err != nil {
		return hostutility.ProfileProbeContext{}, err
	}
	if len(launch.copilotPlugins) > 0 && registered.ID() != agents.CopilotACPAgentID {
		return hostutility.ProfileProbeContext{}, ErrInvalidProfileDiscovery
	}
	if profileProbeHasWorkspaceSlots(profile, launchSettings, launch.envVars) {
		return hostutility.ProfileProbeContext{}, errWorkspaceProfileDiscovery
	}
	definitions := profileProbeEnvironmentDefinitions(inference, launch.envVars)
	resolvedEnv, _, err := runtimeenv.Resolve(ctx, definitions, c.revealProfileDiscoverySecret)
	if err != nil {
		return hostutility.ProfileProbeContext{}, ErrInvalidProfileDiscovery
	}
	credentialIdentity, credentialRevision, err := c.applyCopilotProbeGrant(ctx, registered.ID(), profile, launch.envVars, resolvedEnv)
	if err != nil {
		return hostutility.ProfileProbeContext{}, err
	}
	scope := profileProbeScope(authorizationScope, agentID, profile)
	profileContext := hostutility.ProfileProbeContext{
		ReuseScope: authorizationScope, Scope: scope, Env: resolvedEnv, CLIFlags: launch.cliTokens, CommandPrefix: launch.prefixTokens,
		CredentialIdentity: credentialIdentity,
		CredentialRevision: credentialRevision,
	}
	if len(launch.copilotPlugins) > 0 {
		profileContext.CopilotSelectedPlugins = launch.copilotPlugins
	}
	return profileContext, nil
}

// profilePermissionIntentMode chooses the mode that belongs to the request's
// permission intent. A draft snapshot or an explicit resolution mode overrides
// the saved mode; a saved-only request keeps the persisted value. When a draft
// omits its mode, no saved conflict is invented.
func profilePermissionIntentMode(
	profile *models.AgentProfile,
	launchSettings *dto.ProfileLaunchSettingsRequest,
	modeOverride *string,
) string {
	if modeOverride != nil {
		return *modeOverride
	}
	if launchSettings != nil {
		if launchSettings.Mode != nil {
			return *launchSettings.Mode
		}
		// An older client can send a launch snapshot without a mode. Fall back
		// to the saved profile so a genuine sandbox/mode conflict still fails.
		if profile != nil {
			return profile.Mode
		}
		return ""
	}
	if profile != nil {
		return profile.Mode
	}
	return ""
}

// resolveProfileProbeAgent resolves the registered provider identity for one
// discovery request. A supplied profile ID always requires the saved parent
// row; an omitted profile ID is a new draft that may be configured before its
// first save, so only the registry entry is required. The draft scope uses the
// canonical registry ID, which keeps it stable when the parent row is created.
func (c *Controller) resolveProfileProbeAgent(
	ctx context.Context,
	agentName string,
	requireSavedParent bool,
) (string, agents.Agent, agents.InferenceAgent, error) {
	registered, ok := c.agentRegistry.Get(agentName)
	if !ok || isDisabledOptionalAgent(registered) {
		return "", nil, nil, ErrAgentNotFound
	}
	inference, ok := c.agentRegistry.GetInferenceAgent(agentName)
	if !ok {
		return "", nil, nil, ErrInvalidProfileDiscovery
	}
	if !requireSavedParent {
		return registered.ID(), registered, inference, nil
	}
	agent, err := c.repo.GetAgentByName(ctx, agentName)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && agent == nil) {
		return "", nil, nil, ErrAgentNotFound
	}
	if err != nil {
		return "", nil, nil, err
	}
	return agent.ID, registered, inference, nil
}

func (c *Controller) resolveProfileDiscoveryProfile(
	ctx context.Context,
	profileID, agentID string,
) (*models.AgentProfile, error) {
	if profileID == "" {
		return nil, nil
	}
	profile, err := c.repo.GetAgentProfile(ctx, profileID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && profile == nil) {
		return nil, ErrProfileDiscoveryMissing
	}
	if err != nil {
		return nil, err
	}
	if profile.AgentID != agentID || profile.Role != "" || profileKind(profile) != "concrete" {
		return nil, ErrProfileDiscoveryMissing
	}
	if profile.WorkspaceID != "" {
		if c.workspaceAuthorizer == nil {
			return nil, ErrProfileDiscoveryMissing
		}
		if err := c.workspaceAuthorizer(ctx, profile.WorkspaceID); err != nil {
			return nil, ErrProfileDiscoveryMissing
		}
	}
	return profile, nil
}

type profileProbeLaunchSettings struct {
	envVars        []dto.ProfileEnvVarDTO
	cliTokens      []string
	prefixTokens   []string
	copilotPlugins []string
}

func (c *Controller) resolveProfileProbeLaunchSettings(
	ctx context.Context,
	registered agents.Agent,
	profile *models.AgentProfile,
	launchSettings *dto.ProfileLaunchSettingsRequest,
) (profileProbeLaunchSettings, error) {
	var envVars []dto.ProfileEnvVarDTO
	var cliFlags []dto.CLIFlagDTO
	var commandPrefix string
	var copilotPlugins []string
	cliPassthrough := false
	if launchSettings == nil {
		if profile == nil {
			return profileProbeLaunchSettings{}, ErrInvalidProfileDiscovery
		}
		envVars = envVarsToDTO(profile.EnvVars)
		cliFlags = cliFlagsToDTO(profile.CLIFlags)
		commandPrefix = profile.CommandPrefix
		cliPassthrough = profile.CLIPassthrough
		copilotPlugins = append([]string{}, profile.CopilotSelectedPlugins...)
	} else {
		if launchSettings.EnvVars == nil || launchSettings.CLIFlags == nil || launchSettings.CommandPrefix == nil {
			return profileProbeLaunchSettings{}, ErrInvalidProfileDiscovery
		}
		envVars = *launchSettings.EnvVars
		cliFlags = *launchSettings.CLIFlags
		commandPrefix = *launchSettings.CommandPrefix
		if profile != nil {
			cliPassthrough = profile.CLIPassthrough
			copilotPlugins = append([]string{}, profile.CopilotSelectedPlugins...)
		}
		if launchSettings.CopilotSelectedPlugins.Set {
			if err := dto.ValidateCopilotPluginSelection(launchSettings.CopilotSelectedPlugins); err != nil {
				return profileProbeLaunchSettings{}, ErrInvalidProfileDiscovery
			}
			copilotPlugins = append([]string{}, launchSettings.CopilotSelectedPlugins.Value...)
		}
	}
	copilotPlugins = copilotplugins.SortSelection(copilotPlugins)
	if validateProfileEnvVarDTOs(envVars) != nil || validateCLIFlagDTOs(cliFlags) != nil || validateCommandPrefix(commandPrefix) != nil {
		return profileProbeLaunchSettings{}, ErrInvalidProfileDiscovery
	}
	if err := validatePassthroughOnlyCLIFlags(registered, cliFlags, cliPassthrough); err != nil {
		return profileProbeLaunchSettings{}, ErrInvalidProfileDiscovery
	}
	if err := c.validateProfileDiscoverySecrets(ctx, envVars); err != nil {
		return profileProbeLaunchSettings{}, ErrInvalidProfileDiscovery
	}
	profileFlags := normalizeAntigravityCLIFlags(registered.ID(), cliFlagsFromDTO(cliFlags))
	if registered.ID() == agents.CopilotACPAgentID {
		if err := cliflags.ValidateFusion(profileFlags, "auto", nil, cliPassthrough); err != nil {
			return profileProbeLaunchSettings{}, ErrInvalidProfileDiscovery
		}
	}
	cliTokens, err := cliflags.Resolve(profileFlags)
	if err != nil {
		return profileProbeLaunchSettings{}, ErrInvalidProfileDiscovery
	}
	if registered.ID() == agents.AntigravityACPAgentID {
		cliTokens = antigravityruntime.FilterDangerouslySkipPermissionTokens(cliTokens)
	}
	prefixTokens, err := cliflags.Tokenise(commandPrefix)
	if err != nil {
		return profileProbeLaunchSettings{}, ErrInvalidProfileDiscovery
	}
	return profileProbeLaunchSettings{
		envVars: envVars, cliTokens: cliTokens, prefixTokens: prefixTokens, copilotPlugins: copilotPlugins,
	}, nil
}

func profileProbeEnvironmentDefinitions(
	inference agents.InferenceAgent,
	envVars []dto.ProfileEnvVarDTO,
) []runtimeenv.Definition {
	defaults := agents.RuntimeEnvFor(inference)
	profileKeys := make(map[string]struct{}, len(envVars))
	for _, envVar := range envVars {
		if envVar.Value == "" && envVar.SecretID == "" {
			continue
		}
		profileKeys[envVar.Key] = struct{}{}
	}
	definitions := make([]runtimeenv.Definition, 0, len(defaults)+len(envVars))
	for key, value := range defaults {
		if _, overridden := profileKeys[key]; overridden {
			continue
		}
		definitions = append(definitions, runtimeenv.Definition{
			Key: key, Literal: value, Origin: runtimeenv.OriginManagedAgentDefaults,
		})
	}
	for _, envVar := range envVars {
		if envVar.Value == "" && envVar.SecretID == "" {
			continue
		}
		definitions = append(definitions, runtimeenv.Definition{
			Key: envVar.Key, Literal: envVar.Value, SecretID: envVar.SecretID,
			Origin: runtimeenv.OriginAgentProfile,
		})
	}
	return definitions
}

func profileProbeScope(scope, agentID string, profile *models.AgentProfile) string {
	if profile != nil {
		return scope + ":" + profile.ID
	}
	return scope + ":draft:" + agentID
}

func (c *Controller) validateProfileDiscoverySecrets(ctx context.Context, envVars []dto.ProfileEnvVarDTO) error {
	for _, envVar := range envVars {
		if envVar.SecretID == "" {
			continue
		}
		if c.secretStore == nil {
			return errors.New("secret store unavailable")
		}
		if err := c.validateProfileSecretReference(ctx, envVar.SecretID); err != nil {
			return errors.New("secret reference unavailable")
		}
	}
	return nil
}

func (c *Controller) revealProfileDiscoverySecret(ctx context.Context, definition runtimeenv.Definition) (string, error) {
	if secrets.IsOrgSecretID(definition.SecretID) {
		if c.orgSecrets == nil {
			return "", secrets.ErrOrgSecretNotPermitted
		}
		return c.orgSecrets.ResolveOrgValue(ctx, secrets.WorkspaceSecretUse{EnvKey: definition.Key}, definition.SecretID, "")
	}
	if c.secretStore == nil || definition.SecretID == "" {
		return "", errors.New("secret resolver unavailable")
	}
	return secrets.RevealSelected(ctx, c.secretStore, definition.SecretID, "")
}

func profileFailureMessage(status hostutility.Status) string {
	switch status {
	case hostutility.StatusUnsupported:
		return "profile launch settings are unsupported by this agent"
	case hostutility.StatusAuthRequired:
		return agentAuthenticationRequiredMessage
	default:
		return "profile discovery failed"
	}
}

func profileProbeHasWorkspaceSlots(profile *models.AgentProfile, launch *dto.ProfileLaunchSettingsRequest, entries []dto.ProfileEnvVarDTO) bool {
	if launch != nil && (launch.ProviderAPIKeyWorkspaceSlotID != "" || (launch.ProviderAPIKeyWorkspaceProvided != nil && *launch.ProviderAPIKeyWorkspaceProvided)) {
		return true
	}
	if profile != nil && profile.ProviderAPIKeyWorkspaceSlotID != "" && (launch == nil || launch.ProviderAPIKeyWorkspaceProvided == nil || *launch.ProviderAPIKeyWorkspaceProvided) {
		return true
	}
	return profileEnvHasWorkspaceSlots(entries)
}
