package controller

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/copilotplugins"
	"github.com/kandev/kandev/internal/agent/profileenv"
	"github.com/kandev/kandev/internal/agent/settings/cliflags"
	"github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/agent/settings/profileconfig"
	"github.com/kandev/kandev/internal/agent/settings/store"
	"github.com/kandev/kandev/internal/common/acpprovider"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/system/sessioncapacity"
)

const dynamicProfileKind = "dynamic"

func cursorMCPAuthEnabled(value *bool) bool {
	return value == nil || *value
}

func cursorPluginsMCPEnabled(value *bool) bool {
	return value == nil || *value
}

func mcpSelectionModeOrInherit(mode *string) string {
	if mode == nil || *mode == "" {
		return dto.MCPSelectionModeInherit
	}
	return *mode
}

func selectedServersOrEmpty(servers *[]string) []string {
	if servers == nil {
		return []string{}
	}
	return append([]string{}, (*servers)...)
}

func mcpSelectionValues(mode *string, servers *[]string) (string, []string) {
	return mcpSelectionModeOrInherit(mode), selectedServersOrEmpty(servers)
}

// normalizeCopilotPluginSelection validates applicability and returns a
// deterministic canonical set. A nil request means the caller omitted the
// field: creation defaults to an empty set and updates keep the committed
// value. An explicit empty list clears the selection on any profile so shared
// clients can normalize their payloads.
func normalizeCopilotPluginSelection(agentName string, requested *[]string, existing []string) ([]string, error) {
	if requested == nil {
		if existing == nil {
			return []string{}, nil
		}
		return append([]string{}, existing...), nil
	}
	if len(*requested) == 0 {
		return []string{}, nil
	}
	if agentName != agents.CopilotACPAgentID {
		return nil, fmt.Errorf("copilot_selected_plugins requires a concrete Copilot profile")
	}
	if err := copilotplugins.ValidateSelection(*requested); err != nil {
		return nil, fmt.Errorf("copilot_selected_plugins is invalid: %w", err)
	}
	return copilotplugins.SortSelection(*requested), nil
}

func (c *Controller) agentNameForProfile(ctx context.Context, profile *models.AgentProfile) (string, error) {
	agent, err := c.repo.GetAgent(ctx, profile.AgentID)
	if err != nil {
		return "", err
	}
	if agent == nil {
		return "", errors.New("agent not found for profile")
	}
	return agent.Name, nil
}

type CreateProfileRequest struct {
	ExecutionGrade    string
	AgentID           string
	Name              string
	Model             string
	FallbackModel     string
	AutoFallback      bool
	RequireExactModel bool
	Mode              string
	ConfigOptions     map[string]string
	AllowIndexing     bool
	AutoApprove       bool
	CLIPassthrough    bool
	// CLIFlags is the explicit list to persist. When nil, the profile is
	// seeded from the agent's curated PermissionSettings() list so a fresh
	// profile opens with the agent's recommended flags (all disabled by
	// default unless the curated entry specifies Default: true).
	CLIFlags []dto.CLIFlagDTO
	EnvVars  []dto.ProfileEnvVarDTO
	// DevinSandboxInherited is a request-only intent flag. It marks an explicit
	// "Use CLI settings" choice on a new Devin profile so creation does not add
	// the default disabled override.
	DevinSandboxInherited bool
	// CommandPrefix is an optional launcher prefix prepended to the agent
	// command (e.g. "greywall --"). Shell-tokenised at launch time.
	CommandPrefix string
	// ProviderKind / ProviderBaseURL / ProviderAPIKeySecretID configure an
	// injected OpenAI-compatible provider. Empty ProviderKind = native.
	ProviderKind                    string
	ProviderBaseURL                 string
	ProviderAPIKeyWorkspaceSlotID   string
	ProviderAPIKeyWorkspaceProvided *bool
	ProviderAPIKeySecretID          string
	CursorMCPAuthEnabled            *bool
	CursorPluginsMCPEnabled         *bool
	MCPSelectionMode                *string
	MCPSelectedServers              *[]string
	CopilotSelectedPlugins          *[]string
	Dynamic                         *dto.DynamicAgentProfileDTO
}

// AgentProfileExists reports whether id names a profile. It exists so callers
// that only need to validate a caller-supplied ID do not have to read and
// discard a whole profile, and so a missing row is not reported as an error.
func (c *Controller) AgentProfileExists(ctx context.Context, id string) (bool, error) {
	if id == "" {
		return false, nil
	}
	profile, err := c.repo.GetAgentProfile(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return profile != nil, nil
}

func (c *Controller) AgentProfileName(ctx context.Context, id string) (string, error) {
	if id == "" {
		return "", nil
	}
	profile, err := c.repo.GetAgentProfile(ctx, id)
	if err != nil {
		return "", err
	}
	if profile == nil {
		return "", nil
	}
	return profile.Name, nil
}

func (c *Controller) CreateProfile(ctx context.Context, req CreateProfileRequest) (*dto.AgentProfileDTO, error) {
	if err := sessioncapacity.ValidateGrade(req.ExecutionGrade); err != nil {
		return nil, err
	}
	// Model is optional — the profile reconciler fills it from the host
	// utility probe cache on boot, and session start applies it via
	// ACP model selection. An empty model means "use the agent's default".
	agent, err := c.repo.GetAgent(ctx, req.AgentID)
	if err != nil {
		return nil, err
	}
	agentConfig, agOk := c.agentRegistry.Get(agent.Name)
	if !agOk {
		return nil, fmt.Errorf("unknown agent: %s", agent.Name)
	}
	if isDisabledOptionalAgent(agentConfig) {
		return nil, ErrAgentFeatureDisabled
	}
	if err := validateRequireExactModelPolicy(req.Model, req.RequireExactModel, req.CLIPassthrough, agent.Name == agents.DynamicAgentID); err != nil {
		return nil, err
	}
	if err := dto.ValidateMCPSelection(req.MCPSelectionMode, req.MCPSelectedServers); err != nil {
		return nil, err
	}
	copilotPlugins, err := normalizeCopilotPluginSelection(agent.Name, req.CopilotSelectedPlugins, nil)
	if err != nil {
		return nil, err
	}
	displayName, err := c.resolveDisplayName(agentConfig, agent.Name)
	if err != nil {
		return nil, err
	}
	if agent.Name == agents.DynamicAgentID {
		if profileEnvHasWorkspaceSlots(req.EnvVars) || workspaceProviderRequested(req.ProviderAPIKeyWorkspaceSlotID, req.ProviderAPIKeyWorkspaceProvided) {
			return nil, fmt.Errorf("%w: workspace slots require a concrete profile", ErrInvalidProfileEnvVars)
		}
		return c.createDynamicProfile(ctx, agent, displayName, req)
	}
	cliFlags := cliFlagsFromDTO(req.CLIFlags)
	if req.CLIFlags == nil {
		cliFlags = seedCLIFlags(agentConfig)
	} else if err := validateCLIFlagDTOs(req.CLIFlags); err != nil {
		return nil, err
	} else if err := validatePassthroughOnlyCLIFlags(agentConfig, req.CLIFlags, req.CLIPassthrough); err != nil {
		return nil, err
	}
	cliFlags = normalizeAntigravityCLIFlags(agentConfig.ID(), cliFlags)
	if err := validateProfileEnvVarDTOs(req.EnvVars); err != nil {
		return nil, err
	}
	if err := c.validateGlobalSecretRefs(ctx, req.EnvVars); err != nil {
		return nil, err
	}
	if err := validateCommandPrefix(req.CommandPrefix); err != nil {
		return nil, err
	}
	mcpSelectionMode, mcpSelectedServers := mcpSelectionValues(req.MCPSelectionMode, req.MCPSelectedServers)
	mode, envVars := devinProfilePermissionDefaults(
		agent.Name, req.Mode, req.EnvVars, !req.DevinSandboxInherited,
	)
	if err := validateProfileEnvVarDTOs(envVars); err != nil {
		return nil, err
	}
	if err := validateClaudeExactModelAliasConflict(agent.Name, req.Model, req.RequireExactModel, envVarsFromDTO(envVars)); err != nil {
		return nil, err
	}
	if err := validateDevinProfilePermissionIntent(agent.Name, mode, envVars); err != nil {
		return nil, err
	}
	profile := &models.AgentProfile{
		AgentID:                       req.AgentID,
		Name:                          req.Name,
		ExecutionGrade:                req.ExecutionGrade,
		AgentDisplayName:              displayName,
		Model:                         req.Model,
		FallbackModel:                 strings.TrimSpace(req.FallbackModel),
		AutoFallback:                  req.AutoFallback,
		RequireExactModel:             req.RequireExactModel,
		Mode:                          mode,
		ConfigOptions:                 profileconfig.SanitizeConfigOptions(req.ConfigOptions),
		AllowIndexing:                 req.AllowIndexing,
		AutoApprove:                   req.AutoApprove,
		CLIPassthrough:                req.CLIPassthrough,
		CursorMCPAuthEnabled:          cursorMCPAuthEnabled(req.CursorMCPAuthEnabled),
		CursorPluginsMCPEnabled:       cursorPluginsMCPEnabled(req.CursorPluginsMCPEnabled),
		MCPSelectionMode:              mcpSelectionMode,
		MCPSelectedServers:            mcpSelectedServers,
		CopilotSelectedPlugins:        copilotPlugins,
		Enabled:                       true,
		CLIFlags:                      cliFlags,
		EnvVars:                       envVarsFromDTO(envVars),
		CommandPrefix:                 strings.TrimSpace(req.CommandPrefix),
		ProviderKind:                  req.ProviderKind,
		ProviderBaseURL:               req.ProviderBaseURL,
		ProviderAPIKeySecretID:        req.ProviderAPIKeySecretID,
		ProviderAPIKeyWorkspaceSlotID: req.ProviderAPIKeyWorkspaceSlotID,
		UserModified:                  true,
	}
	if agent.Name == agents.CopilotACPAgentID {
		if err := cliflags.ValidateFusion(profile.CLIFlags, profile.Model, profile.ConfigOptions, profile.CLIPassthrough); err != nil {
			return nil, err
		}
	}
	prepared, err := profileenv.PrepareSlots(profile.EnvVars, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidProfileEnvVars, err)
	}
	profile.EnvVars = prepared
	if err := prepareProviderSlot(profile, nil, req.ProviderAPIKeyWorkspaceProvided, req.ProviderAPIKeyWorkspaceSlotID != ""); err != nil {
		return nil, err
	}
	canonicalizePiThinkingProfile(agent.Name, profile, false)
	if err := c.normalizeProviderConfig(ctx, profile, agent.Name); err != nil {
		return nil, err
	}
	if err := c.repo.CreateAgentProfile(ctx, profile); err != nil {
		return nil, err
	}
	result := toProfileDTO(profile)
	c.decorateProviderSupport(agent.Name, &result)
	return &result, nil
}

func (c *Controller) createDynamicProfile(
	ctx context.Context,
	agent *models.Agent,
	displayName string,
	req CreateProfileRequest,
) (*dto.AgentProfileDTO, error) {
	if !c.dynamicAgentRoutingEnabled {
		return nil, ErrDynamicAgentRoutingDisabled
	}
	tiersActivation, err := c.prepareTierSelections(nil, "", req.Dynamic)
	if err != nil {
		return nil, err
	}
	dynamicRepo, err := c.dynamicProfileRepository()
	if err != nil {
		return nil, err
	}
	if err := validateDynamicAgentProfile(req.Dynamic); err != nil {
		return nil, err
	}
	profile := &models.AgentProfile{
		ID:                      uuid.NewString(),
		AgentID:                 agent.ID,
		Name:                    strings.TrimSpace(req.Name),
		ExecutionGrade:          req.ExecutionGrade,
		AgentDisplayName:        displayName,
		Enabled:                 true,
		CursorMCPAuthEnabled:    cursorMCPAuthEnabled(req.CursorMCPAuthEnabled),
		CursorPluginsMCPEnabled: cursorPluginsMCPEnabled(req.CursorPluginsMCPEnabled),
		MCPSelectionMode:        mcpSelectionModeOrInherit(req.MCPSelectionMode),
		MCPSelectedServers:      selectedServersOrEmpty(req.MCPSelectedServers),
		CLIFlags:                []models.CLIFlag{},
		EnvVars:                 []models.ProfileEnvVar{},
		UserModified:            true,
	}
	routes, err := c.validateDynamicCandidates(ctx, profile.ID, req.Dynamic)
	if err != nil {
		return nil, err
	}
	if err := c.repo.CreateAgentProfile(ctx, profile); err != nil {
		return nil, err
	}
	dynamic := &models.DynamicAgentProfile{
		ProfileID: profile.ID, Version: 1,
		MidTurnFailoverEnabled:      boolValue(req.Dynamic.MidTurnFailoverEnabled),
		FailedRouteAutoRetryEnabled: boolValue(req.Dynamic.FailedRouteAutoRetryEnabled),
		FailedRouteAutoRetryMax:     models.DefaultFailedRouteAutoRetryMax,
		TiersActivation:             tiersActivation,
	}
	if req.Dynamic.FailedRouteAutoRetryMax != nil {
		dynamic.FailedRouteAutoRetryMax = *req.Dynamic.FailedRouteAutoRetryMax
	}
	if err := dynamicRepo.CreateDynamicAgentProfile(ctx, dynamic, routes); err != nil {
		if cleanupErr := c.repo.DeleteAgentProfile(ctx, profile.ID); cleanupErr != nil {
			return nil, fmt.Errorf("%w; cleanup dynamic profile parent: %v", err, cleanupErr)
		}
		return nil, err
	}
	result := toProfileDTO(profile)
	result.Dynamic, err = dynamicProfileDTO(dynamic, routes)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Controller) dynamicProfileRepository() (store.DynamicProfileRepository, error) {
	dynamicRepo, ok := c.repo.(store.DynamicProfileRepository)
	if !ok {
		return nil, fmt.Errorf("dynamic profile store is unavailable")
	}
	return dynamicRepo, nil
}

func (c *Controller) validateDynamicCandidates(
	ctx context.Context,
	profileID string,
	dynamic *dto.DynamicAgentProfileDTO,
) ([]models.DynamicAgentRoute, error) {
	routes, err := dynamicRoutesFromDTO(profileID, dynamic)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(routes))
	for _, route := range routes {
		if route.ExecutionProfileID == profileID {
			return nil, fmt.Errorf("%w: a profile cannot reference itself", ErrDynamicProfileCandidate)
		}
		if _, ok := seen[route.ExecutionProfileID]; ok {
			return nil, fmt.Errorf("%w: duplicate execution profile %q", ErrDynamicProfileCandidate, route.ExecutionProfileID)
		}
		seen[route.ExecutionProfileID] = struct{}{}
		candidate, err := c.repo.GetAgentProfileIncludingDeleted(ctx, route.ExecutionProfileID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, fmt.Errorf("%w: profile %q was not found", ErrDynamicProfileCandidate, route.ExecutionProfileID)
			}
			return nil, err
		}
		if candidate.DeletedAt != nil {
			return nil, fmt.Errorf("%w: profile %q is deleted", ErrDynamicProfileCandidate, route.ExecutionProfileID)
		}
		candidateAgent, err := c.repo.GetAgent(ctx, candidate.AgentID)
		if err != nil {
			return nil, fmt.Errorf("%w: profile %q has no agent family", ErrDynamicProfileCandidate, route.ExecutionProfileID)
		}
		if candidate.AgentID == agents.DynamicAgentID || candidateAgent.Name == agents.DynamicAgentID {
			return nil, fmt.Errorf("%w: dynamic profiles cannot be candidates", ErrDynamicProfileCandidate)
		}
		if candidate.WorkspaceID != "" || candidate.Role != "" {
			return nil, fmt.Errorf("%w: rich Office profiles cannot be candidates", ErrDynamicProfileCandidate)
		}
		if candidate.AutoFallback {
			return nil, fmt.Errorf("%w: AutoFallback profiles cannot be candidates", ErrDynamicProfileCandidate)
		}
		if _, ok := c.agentRegistry.GetInferenceAgent(candidateAgent.Name); !ok {
			return nil, fmt.Errorf("%w: profile %q is not launchable", ErrDynamicProfileCandidate, route.ExecutionProfileID)
		}
	}
	return routes, nil
}

// seedCLIFlags builds the default cli_flags list for a new profile from the
// agent's curated PermissionSettings() catalogue. Only entries that target a
// CLI flag are included; per-flag metadata (description, flag text, default
// enabled) is copied into the row so the profile is self-contained.
func seedCLIFlags(agent agents.Agent) []models.CLIFlag {
	settings := agents.CatalogPermissionSettings(agent)
	flags := make([]models.CLIFlag, 0, len(settings))
	for key, s := range settings {
		if !s.Supported || s.ApplyMethod != agents.PermissionApplyMethodCLIFlag || s.CLIFlag == "" {
			continue
		}
		// dangerously_skip_permissions is wired to the profile's dedicated
		// DangerouslySkipPermissions column; the passthrough launch path emits
		// the flag via PermissionValues. Seeding it as a curated cli_flag too
		// would surface a duplicate toggle in the UI and double-emit the flag.
		if key == agents.PermissionKeyDangerouslySkipPermissions {
			continue
		}
		flagText := s.CLIFlag
		if s.CLIFlagValue != "" {
			flagText = s.CLIFlag + " " + s.CLIFlagValue
		}
		flags = append(flags, models.CLIFlag{
			Description: firstNonEmpty(s.Description, s.Label),
			Flag:        flagText,
			Enabled:     s.Default,
		})
	}
	sort.Slice(flags, func(i, j int) bool { return flags[i].Flag < flags[j].Flag })
	return flags
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

const (
	dynamicRouteActionRetrySame = "retry_same"
	dynamicRouteActionTryNext   = "try_next"
	dynamicRouteActionStop      = "stop"
)

func validateDynamicAgentProfile(profile *dto.DynamicAgentProfileDTO) error {
	if profile == nil || len(profile.Candidates) == 0 {
		return ErrDynamicProfileCandidatesRequired
	}
	for position, candidate := range profile.Candidates {
		if candidate.Position != position {
			return fmt.Errorf("%w: candidate %d has position %d", ErrDynamicProfilePositions, position, candidate.Position)
		}
		if strings.TrimSpace(candidate.ExecutionProfileID) == "" {
			return fmt.Errorf("%w: candidate %d has no execution profile", ErrDynamicProfileCandidate, position)
		}
		if err := normalizeDynamicCandidatePolicy(&profile.Candidates[position]); err != nil {
			return err
		}
		if err := validateTierSelection(profile.Candidates[position].Policies.Selection, position); err != nil {
			return err
		}
	}
	if limit := profile.FailedRouteAutoRetryMax; limit != nil && !models.ValidFailedRouteAutoRetryMax(*limit) {
		return fmt.Errorf("%w: failed_route_auto_retry_max must be between %d and %d",
			ErrDynamicProfileRule, models.MinFailedRouteAutoRetryMax, models.MaxFailedRouteAutoRetryMax)
	}
	return nil
}

func dynamicRoutesFromDTO(profileID string, profile *dto.DynamicAgentProfileDTO) ([]models.DynamicAgentRoute, error) {
	if err := validateDynamicAgentProfile(profile); err != nil {
		return nil, err
	}
	routes := make([]models.DynamicAgentRoute, 0, len(profile.Candidates))
	for _, candidate := range profile.Candidates {
		if candidate.Policies == nil {
			return nil, fmt.Errorf("%w: candidate %d has no normalized policy", ErrDynamicProfileRule, candidate.Position)
		}
		policyJSON, err := json.Marshal(candidate.Policies)
		if err != nil {
			return nil, fmt.Errorf("marshal dynamic route policy: %w", err)
		}
		routes = append(routes, models.DynamicAgentRoute{
			DynamicProfileID:   profileID,
			Position:           candidate.Position,
			ExecutionProfileID: strings.TrimSpace(candidate.ExecutionProfileID),
			Enabled:            candidate.Enabled,
			RulesJSON:          string(policyJSON),
		})
	}
	return routes, nil
}

func dynamicProfileDTO(profile *models.DynamicAgentProfile, routes []models.DynamicAgentRoute) (*dto.DynamicAgentProfileDTO, error) {
	if profile == nil {
		return nil, nil
	}
	midTurnFailoverEnabled := profile.MidTurnFailoverEnabled
	failedRouteAutoRetryEnabled := profile.FailedRouteAutoRetryEnabled
	failedRouteAutoRetryMax := profile.FailedRouteAutoRetryMax
	if !models.ValidFailedRouteAutoRetryMax(failedRouteAutoRetryMax) {
		failedRouteAutoRetryMax = models.DefaultFailedRouteAutoRetryMax
	}
	activation := profile.TiersActivation
	if activation == "" {
		hasTiers := false
		for _, route := range routes {
			policy, decodeErr := decodeDynamicPolicyDocument(route.RulesJSON, route.Position)
			if decodeErr != nil {
				continue
			}
			object, objectErr := tierObject(policy.Selection)
			if objectErr == nil && hasOwnedTierFields(object) {
				hasTiers = true
				break
			}
		}
		activation = models.NormalizeTiersActivation("", hasTiers)
	}
	result := &dto.DynamicAgentProfileDTO{
		Version:                     profile.Version,
		Candidates:                  make([]dto.DynamicAgentCandidateDTO, 0, len(routes)),
		MidTurnFailoverEnabled:      &midTurnFailoverEnabled,
		FailedRouteAutoRetryEnabled: &failedRouteAutoRetryEnabled,
		FailedRouteAutoRetryMax:     &failedRouteAutoRetryMax,
		TiersActivation:             activation,
	}
	for _, route := range routes {
		policy, err := decodeDynamicPolicyDocument(route.RulesJSON, route.Position)
		if err != nil {
			return nil, err
		}
		result.Candidates = append(result.Candidates, dto.DynamicAgentCandidateDTO{
			Position:           route.Position,
			ExecutionProfileID: route.ExecutionProfileID,
			Enabled:            route.Enabled,
			Policies:           &policy,
		})
	}
	return result, nil
}

// applyDynamicProfileSettings fills the profile-level routing settings of an
// update. An omitted setting keeps the value stored at the expected version;
// when the stored version has moved on, the versioned write rejects the update
// anyway, so a stale editor never overwrites a newer value.
func applyDynamicProfileSettings(
	ctx context.Context,
	repo store.DynamicProfileRepository,
	dynamic *models.DynamicAgentProfile,
	request *dto.DynamicAgentProfileDTO,
) error {
	if limit := request.FailedRouteAutoRetryMax; limit != nil && !models.ValidFailedRouteAutoRetryMax(*limit) {
		return fmt.Errorf("%w: failed_route_auto_retry_max must be between %d and %d",
			ErrDynamicProfileRule, models.MinFailedRouteAutoRetryMax, models.MaxFailedRouteAutoRetryMax)
	}
	dynamic.FailedRouteAutoRetryMax = models.DefaultFailedRouteAutoRetryMax
	if request.MidTurnFailoverEnabled == nil || request.FailedRouteAutoRetryEnabled == nil ||
		request.FailedRouteAutoRetryMax == nil {
		stored, _, err := repo.GetDynamicAgentProfile(ctx, dynamic.ProfileID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil && stored != nil && stored.Version == request.Version {
			dynamic.MidTurnFailoverEnabled = stored.MidTurnFailoverEnabled
			dynamic.FailedRouteAutoRetryEnabled = stored.FailedRouteAutoRetryEnabled
			dynamic.FailedRouteAutoRetryMax = stored.FailedRouteAutoRetryMax
		}
	}
	if request.MidTurnFailoverEnabled != nil {
		dynamic.MidTurnFailoverEnabled = *request.MidTurnFailoverEnabled
	}
	if request.FailedRouteAutoRetryEnabled != nil {
		dynamic.FailedRouteAutoRetryEnabled = *request.FailedRouteAutoRetryEnabled
	}
	if request.FailedRouteAutoRetryMax != nil {
		dynamic.FailedRouteAutoRetryMax = *request.FailedRouteAutoRetryMax
	}
	return nil
}

func boolValue(value *bool) bool {
	return value != nil && *value
}

type UpdateProfileRequest struct {
	ExecutionGrade    *string
	ID                string
	Name              *string
	Model             *string
	FallbackModel     *string
	AutoFallback      *bool
	RequireExactModel *bool
	Mode              *string
	ConfigOptions     *map[string]string
	AllowIndexing     *bool
	AutoApprove       *bool
	CLIPassthrough    *bool
	// Enabled replaces the value when non-nil. Nil means "leave unchanged".
	Enabled *bool
	// CLIFlags replaces the entire list when non-nil. Nil means "leave
	// unchanged" — the UI always sends the full desired list on save.
	CLIFlags *[]dto.CLIFlagDTO
	// EnvVars replaces the entire list when non-nil.
	EnvVars                       *[]dto.ProfileEnvVarDTO
	RemovedWorkspaceSecretSlotIDs []string
	// CommandPrefix replaces the value when non-nil. Nil means "leave
	// unchanged" — the UI always sends the desired value on save.
	CommandPrefix *string
	// Provider* replace their value when non-nil. When any of the three is
	// non-nil the provider configuration is re-validated and normalized.
	ProviderKind                    *string
	ProviderBaseURL                 *string
	ProviderAPIKeyWorkspaceSlotID   *string
	ProviderAPIKeyWorkspaceProvided *bool
	ProviderAPIKeySecretID          *string
	CursorMCPAuthEnabled            *bool
	CursorPluginsMCPEnabled         *bool
	MCPSelectionMode                *string
	MCPSelectedServers              *[]string
	CopilotSelectedPlugins          *[]string
	Dynamic                         *dto.DynamicAgentProfileDTO
	Force                           bool
}

func (req UpdateProfileRequest) touchesProvider() bool {
	return req.ProviderAPIKeyWorkspaceSlotID != nil || req.ProviderAPIKeyWorkspaceProvided != nil || req.ProviderKind != nil || req.ProviderBaseURL != nil || req.ProviderAPIKeySecretID != nil
}

func enabledOnlyUpdate(req UpdateProfileRequest) bool {
	return req.Enabled != nil && req.Name == nil && req.Model == nil &&
		req.ExecutionGrade == nil && req.FallbackModel == nil && req.AutoFallback == nil && req.RequireExactModel == nil && req.Mode == nil &&
		req.ConfigOptions == nil && req.AllowIndexing == nil && req.AutoApprove == nil &&
		req.CLIPassthrough == nil && req.CLIFlags == nil && req.EnvVars == nil &&
		req.CommandPrefix == nil && !req.touchesProvider() && req.CursorMCPAuthEnabled == nil &&
		req.CursorPluginsMCPEnabled == nil && req.MCPSelectionMode == nil && req.MCPSelectedServers == nil &&
		req.CopilotSelectedPlugins == nil && req.Dynamic == nil
}

func (c *Controller) UpdateProfile(ctx context.Context, req UpdateProfileRequest) (*dto.AgentProfileDTO, error) {
	ctx = store.WithExecutionGradeUpdate(ctx, req.ExecutionGrade)
	if req.ExecutionGrade != nil {
		if err := sessioncapacity.ValidateGrade(*req.ExecutionGrade); err != nil {
			return nil, err
		}
	}
	if err := dto.ValidateMCPSelection(req.MCPSelectionMode, req.MCPSelectedServers); err != nil {
		return nil, err
	}
	profile, err := c.repo.GetAgentProfile(ctx, req.ID)
	if err != nil {
		return nil, ErrAgentProfileNotFound
	}
	profile.CaptureCredentialSources()
	savedModel := profile.Model
	savedRequireExactModel := profile.RequireExactModel
	savedEnvVars := append([]models.ProfileEnvVar(nil), profile.EnvVars...)
	var resolvedAgentName string
	agentNameResolved := false
	resolveAgentName := func() (string, error) {
		if agentNameResolved {
			return resolvedAgentName, nil
		}
		name, err := c.agentNameForProfile(ctx, profile)
		if err != nil {
			return "", err
		}
		resolvedAgentName = name
		agentNameResolved = true
		return resolvedAgentName, nil
	}
	if err := applyCopilotPluginSelection(profile, req.CopilotSelectedPlugins, resolveAgentName); err != nil {
		return nil, err
	}
	isDynamic := profileKind(profile) == dynamicProfileKind
	if isDynamic && dynamicUpdateHasWorkspaceSlots(req) {
		return nil, fmt.Errorf("%w: workspace slots require a concrete profile", ErrInvalidProfileEnvVars)
	}
	if isDynamic && !c.dynamicAgentRoutingEnabled {
		return nil, ErrDynamicAgentRoutingDisabled
	}
	var (
		dynamicRepo   store.DynamicProfileRepository
		dynamic       *models.DynamicAgentProfile
		dynamicRoutes []models.DynamicAgentRoute
	)
	if isDynamic && req.Dynamic != nil {
		if req.Dynamic.Version <= 0 {
			return nil, fmt.Errorf("dynamic profile version is required")
		}
		dynamicRepo, err = c.dynamicProfileRepository()
		if err != nil {
			return nil, err
		}
		storedDynamic, storedRoutes, loadErr := dynamicRepo.GetDynamicAgentProfile(ctx, profile.ID)
		if loadErr != nil {
			return nil, loadErr
		}
		storedActivation := ""
		if storedDynamic != nil {
			storedActivation = storedDynamic.TiersActivation
		}
		tiersActivation, err := c.prepareTierSelections(storedRoutes, storedActivation, req.Dynamic)
		if err != nil {
			return nil, err
		}
		dynamicRoutes, err = c.validateDynamicCandidates(ctx, profile.ID, req.Dynamic)
		if err != nil {
			return nil, err
		}
		dynamicRepo, err = c.dynamicProfileRepository()
		if err != nil {
			return nil, err
		}
		dynamic = &models.DynamicAgentProfile{ProfileID: profile.ID, TiersActivation: tiersActivation}
		if err := applyDynamicProfileSettings(ctx, dynamicRepo, dynamic, req.Dynamic); err != nil {
			return nil, err
		}
		dynamic.TiersActivation = tiersActivation
	}
	var validateEnabledChange func() error
	if req.Enabled != nil {
		validateEnabledChange = func() error {
			return c.validateProfileEnabledChange(ctx, req)
		}
	}
	if err := c.applyProfileChanges(ctx, profile, req, savedModel, savedRequireExactModel, savedEnvVars, isDynamic, resolveAgentName, validateEnabledChange); err != nil {
		return nil, err
	}
	if enabledOnlyUpdate(req) {
		updatedAt, err := c.repo.UpdateAgentProfileEnabled(ctx, profile.ID, profile.Enabled)
		if err != nil {
			return nil, err
		}
		profile.UpdatedAt = updatedAt
		result := toProfileDTO(profile)
		c.decorateProviderSupportByAgentID(ctx, &result)
		return &result, nil
	}
	if dynamic != nil {
		result, handled, atomicErr := c.updateDynamicProfileAtomically(
			ctx, profile, dynamic, req.Dynamic.Version, dynamicRoutes, req.Enabled,
		)
		if atomicErr != nil {
			return nil, atomicErr
		}
		if handled {
			return result, nil
		}
	}
	if dynamicRepo != nil && dynamic != nil {
		if err := dynamicRepo.UpdateDynamicAgentProfile(ctx, dynamic, req.Dynamic.Version, dynamicRoutes); err != nil {
			return nil, err
		}
	}
	selectionIntent := req.CopilotSelectedPlugins
	if selectionIntent != nil {
		selectionIntent = &profile.CopilotSelectedPlugins
	}
	if intent, ok := c.repo.(store.AgentProfileSelectionIntent); ok {
		if err := intent.UpdateAgentProfileWithSelectionIntent(ctx, profile, req.Enabled, selectionIntent); err != nil {
			return nil, err
		}
	} else if err := c.repo.UpdateAgentProfileWithEnabledIntent(ctx, profile, req.Enabled); err != nil {
		return nil, err
	}
	result := toProfileDTO(profile)
	c.decorateProviderSupportByAgentID(ctx, &result)
	if dynamicRepo != nil && dynamic != nil {
		result.Dynamic, err = dynamicProfileDTO(dynamic, dynamicRoutes)
		if err != nil {
			return nil, err
		}
	}
	return &result, nil
}

func (c *Controller) validateProfileEnabledChange(ctx context.Context, req UpdateProfileRequest) error {
	dynamicRefs, err := c.listDynamicProfileReferences(ctx, req.ID)
	if err != nil {
		return err
	}
	if *req.Enabled || req.Force {
		return nil
	}
	detail := &ErrProfileInUseDetail{DynamicProfiles: dynamicRefs}
	if c.utilityDeps != nil {
		detail.UtilityAgents, err = c.utilityDeps.ListUtilityAgentsByAgentProfile(ctx, req.ID)
		if err != nil {
			return fmt.Errorf("check utility agents using this profile: %w", err)
		}
	}
	if len(detail.DynamicProfiles) == 0 && len(detail.UtilityAgents) == 0 {
		return nil
	}
	return detail
}

func applyCopilotPluginSelection(
	profile *models.AgentProfile,
	requested *[]string,
	resolveAgentName func() (string, error),
) error {
	if requested == nil {
		return nil
	}
	agentName, err := resolveAgentName()
	if err != nil {
		return err
	}
	selection, err := normalizeCopilotPluginSelection(agentName, requested, profile.CopilotSelectedPlugins)
	if err != nil {
		return err
	}
	profile.CopilotSelectedPlugins = selection
	return nil
}

func (c *Controller) applyProfileChanges(
	ctx context.Context,
	profile *models.AgentProfile,
	req UpdateProfileRequest,
	savedModel string,
	savedRequireExactModel bool,
	savedEnvVars []models.ProfileEnvVar,
	isDynamic bool,
	resolveAgentName func() (string, error),
	validateEnabledChange func() error,
) error {
	applyProfileScalarChanges(profile, req)
	if err := validateRequireExactModelPolicy(profile.Model, profile.RequireExactModel, profile.CLIPassthrough, isDynamic); err != nil {
		return err
	}
	if req.Enabled != nil {
		if validateEnabledChange != nil {
			if err := validateEnabledChange(); err != nil {
				return err
			}
		}
		profile.Enabled = *req.Enabled
	}
	if enabledOnlyUpdate(req) {
		profile.UserModified = true
		return nil
	}
	if err := c.applyProfileCLIFlagChanges(ctx, profile, req, resolveAgentName); err != nil {
		return err
	}
	if err := c.applyProfileEnvironmentChanges(
		ctx, profile, req, savedModel, savedRequireExactModel, savedEnvVars, resolveAgentName,
	); err != nil {
		return err
	}
	if err := c.applyProfileRuntimeChanges(ctx, profile, req, resolveAgentName); err != nil {
		return err
	}
	profile.UserModified = true
	return nil
}

func applyProfileScalarChanges(profile *models.AgentProfile, req UpdateProfileRequest) {
	if req.Name != nil {
		profile.Name = *req.Name
	}
	if req.Model != nil {
		profile.Model = *req.Model
	}
	if req.FallbackModel != nil {
		profile.FallbackModel = strings.TrimSpace(*req.FallbackModel)
	}
	if req.AutoFallback != nil {
		profile.AutoFallback = *req.AutoFallback
	}
	if req.RequireExactModel != nil {
		profile.RequireExactModel = *req.RequireExactModel
	}
	if req.Mode != nil {
		profile.Mode = *req.Mode
	}
	if req.ConfigOptions != nil {
		profile.ConfigOptions = profileconfig.SanitizeConfigOptions(*req.ConfigOptions)
	}
	if req.AllowIndexing != nil {
		profile.AllowIndexing = *req.AllowIndexing
	}
	if req.AutoApprove != nil {
		profile.AutoApprove = *req.AutoApprove
	}
	if req.CLIPassthrough != nil {
		profile.CLIPassthrough = *req.CLIPassthrough
	}
	if req.CursorMCPAuthEnabled != nil {
		profile.CursorMCPAuthEnabled = *req.CursorMCPAuthEnabled
	}
	if req.CursorPluginsMCPEnabled != nil {
		profile.CursorPluginsMCPEnabled = *req.CursorPluginsMCPEnabled
	}
	if req.MCPSelectionMode != nil {
		profile.MCPSelectionMode = *req.MCPSelectionMode
	}
	if req.MCPSelectedServers != nil {
		profile.MCPSelectedServers = append([]string{}, (*req.MCPSelectedServers)...)
	}
}

func (c *Controller) applyProfileCLIFlagChanges(
	ctx context.Context,
	profile *models.AgentProfile,
	req UpdateProfileRequest,
	resolveAgentName func() (string, error),
) error {
	if req.CLIFlags != nil {
		if err := validateCLIFlagDTOs(*req.CLIFlags); err != nil {
			return err
		}
		profile.CLIFlags = cliFlagsFromDTO(*req.CLIFlags)
	}
	if len(profile.CLIFlags) > 0 && (req.CLIFlags != nil || req.Model != nil || req.ConfigOptions != nil || req.CLIPassthrough != nil) {
		name, err := resolveAgentName()
		if err != nil {
			return err
		}
		if name == agents.CopilotACPAgentID {
			if err := cliflags.ValidateFusion(profile.CLIFlags, profile.Model, profile.ConfigOptions, profile.CLIPassthrough); err != nil {
				return err
			}
		}
	}
	// Judge the flags the profile ends up with against the passthrough mode it
	// ends up in. Validating only the submitted list let a partial update that
	// just turns passthrough off keep an enabled flag that cannot reach the
	// agent over ACP. profile.CLIPassthrough already carries the requested
	// value at this point.
	if req.CLIFlags != nil || req.CLIPassthrough != nil {
		if agentConfig, ok := c.agentConfigForProfile(ctx, profile); ok {
			profile.CLIFlags = normalizeAntigravityCLIFlags(agentConfig.ID(), profile.CLIFlags)
			if err := validatePassthroughOnlyCLIFlags(
				agentConfig, cliFlagsToDTO(profile.CLIFlags), profile.CLIPassthrough,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *Controller) applyProfileEnvironmentChanges(
	ctx context.Context,
	profile *models.AgentProfile,
	req UpdateProfileRequest,
	savedModel string,
	savedRequireExactModel bool,
	savedEnvVars []models.ProfileEnvVar,
	resolveAgentName func() (string, error),
) error {
	if req.EnvVars != nil {
		if err := validateProfileEnvVarDTOs(*req.EnvVars); err != nil {
			return err
		}
		if err := c.validateGlobalSecretRefs(ctx, *req.EnvVars, savedEnvVars); err != nil {
			return err
		}
		prepared, err := profileenv.PrepareSlots(envVarsFromDTO(*req.EnvVars), savedEnvVars, req.RemovedWorkspaceSecretSlotIDs...)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidProfileEnvVars, err)
		}
		profile.EnvVars = prepared
	}
	if (req.Model != nil || req.RequireExactModel != nil || req.EnvVars != nil) &&
		isNewClaudeExactModelAliasConflict(
			profile.Model, profile.RequireExactModel, profile.EnvVars,
			savedModel, savedRequireExactModel, savedEnvVars,
		) {
		agentName, err := resolveAgentName()
		if err != nil {
			return err
		}
		if err := validateClaudeExactModelAliasConflict(agentName, profile.Model, profile.RequireExactModel, profile.EnvVars); err != nil {
			return err
		}
	}
	return nil
}

func (c *Controller) applyProfileRuntimeChanges(
	ctx context.Context,
	profile *models.AgentProfile,
	req UpdateProfileRequest,
	resolveAgentName func() (string, error),
) error {
	if req.ExecutionGrade != nil {
		profile.ExecutionGrade = *req.ExecutionGrade
	}
	if req.CommandPrefix != nil {
		if err := validateCommandPrefix(*req.CommandPrefix); err != nil {
			return err
		}
		profile.CommandPrefix = strings.TrimSpace(*req.CommandPrefix)
	}
	if err := c.applyProviderConfigUpdate(ctx, req, profile); err != nil {
		return err
	}
	if req.Mode != nil || req.ConfigOptions != nil {
		agentName, err := resolveAgentName()
		if err != nil {
			return err
		}
		canonicalizePiThinkingProfile(agentName, profile, req.ConfigOptions == nil)
	}
	if req.Mode != nil || req.EnvVars != nil {
		agentName, err := resolveAgentName()
		if err != nil {
			return err
		}
		if err := validateDevinProfilePermissionIntent(agentName, profile.Mode, envVarsToDTO(profile.EnvVars)); err != nil {
			return err
		}
	}
	return nil
}

// applyProviderConfigUpdate applies any provider-field overrides carried by req,
// then re-normalizes the provider configuration when those fields changed or
// when only the model changed on a profile that already routes through an
// OpenAI-compatible provider. That last case matters because a model id
// containing '/' otherwise slips back to the target CLI's built-in vendor
// provider without ever being rejected.
func (c *Controller) applyProviderConfigUpdate(
	ctx context.Context, req UpdateProfileRequest, profile *models.AgentProfile,
) error {
	previous := *profile
	savedKind, savedURL, savedKey := profile.ProviderKind, profile.ProviderBaseURL, profile.ProviderAPIKeySecretID
	if req.touchesProvider() {
		if req.ProviderKind != nil {
			profile.ProviderKind = *req.ProviderKind
		}
		if req.ProviderBaseURL != nil {
			profile.ProviderBaseURL = *req.ProviderBaseURL
		}
		if req.ProviderAPIKeySecretID != nil {
			profile.ProviderAPIKeySecretID = *req.ProviderAPIKeySecretID
		}
	}
	if req.ProviderAPIKeyWorkspaceSlotID != nil {
		profile.ProviderAPIKeyWorkspaceSlotID = *req.ProviderAPIKeyWorkspaceSlotID
	}
	if err := prepareProviderSlot(profile, &previous, req.ProviderAPIKeyWorkspaceProvided, req.ProviderAPIKeyWorkspaceSlotID != nil || req.ProviderAPIKeySecretID != nil); err != nil {
		return err
	}
	modelChangedOnProviderProfile := req.Model != nil &&
		strings.TrimSpace(profile.ProviderKind) == models.ProviderKindOpenAICompatible
	passthroughEnabledOnProviderProfile := req.CLIPassthrough != nil && *req.CLIPassthrough &&
		strings.TrimSpace(profile.ProviderKind) == models.ProviderKindOpenAICompatible
	if !req.touchesProvider() && !modelChangedOnProviderProfile && !passthroughEnabledOnProviderProfile {
		return nil
	}
	agentName := ""
	if ag, agErr := c.repo.GetAgent(ctx, profile.AgentID); agErr == nil && ag != nil {
		agentName = ag.Name
	}
	return c.normalizeProviderConfig(ctx, profile, agentName, savedKind == profile.ProviderKind && savedURL == profile.ProviderBaseURL && savedKey == profile.ProviderAPIKeySecretID && secrets.IsOrgSecretID(savedKey))
}

// validateRequireExactModelPolicy validates the merged profile policy before
// it reaches storage. Dynamic selectors and terminal passthrough profiles do
// not own a concrete ACP model, so they cannot promise exact selection.
func validateRequireExactModelPolicy(model string, requireExactModel, cliPassthrough, dynamic bool) error {
	if !requireExactModel {
		return nil
	}
	if dynamic || cliPassthrough {
		return ErrRequireExactModelUnsupported
	}
	if strings.TrimSpace(model) == "" {
		return ErrRequireExactModelNeedsModel
	}
	return nil
}

func (c *Controller) updateDynamicProfileAtomically(
	ctx context.Context,
	profile *models.AgentProfile,
	dynamic *models.DynamicAgentProfile,
	version int64,
	routes []models.DynamicAgentRoute,
	enabled *bool,
) (*dto.AgentProfileDTO, bool, error) {
	atomicRepo, ok := c.repo.(store.AtomicDynamicProfileRepository)
	if !ok {
		return nil, false, nil
	}
	if err := atomicRepo.UpdateAgentProfileWithDynamicEnabledIntent(ctx, profile, dynamic, version, routes, enabled); err != nil {
		return nil, true, err
	}
	result := toProfileDTO(profile)
	var err error
	result.Dynamic, err = dynamicProfileDTO(dynamic, routes)
	if err != nil {
		return nil, true, err
	}
	return &result, true, nil
}

type DuplicateProfileRequest struct {
	ID        string
	Changes   *UpdateProfileRequest
	MCPConfig *UpdateAgentProfileMcpConfigRequest
}

// DuplicateProfile creates an independent copy of an existing profile. The
// copy keeps every configuration field (model, mode, config options, CLI
// flags, env vars, launcher prefix, auto-approve flags, enabled state, MCP
// config) under a fresh row named "<source> Copy", so a user can start a
// variant from a working profile without re-entering it. Runtime state is
// intentionally not copied: the copy starts idle with no pause reason,
// last-run timestamp, or consecutive-failure count. No in-use checks apply —
// a brand-new row cannot be referenced by sessions, watchers, automations,
// or routing tiers yet.
//
// The copy is committed in one repository transaction (row + MCP config), so
// a failure leaves no partial profile and a disabled source never becomes
// briefly selectable.
//
// The source profile and MCP row are read up front, then the repository
// re-verifies those revisions inside the transaction; a concurrent writer
// between the reads and the insert aborts with a retryable error, so the
// copy always reflects one consistent snapshot of the source.
func (c *Controller) DuplicateProfile(ctx context.Context, req DuplicateProfileRequest) (*dto.AgentProfileDTO, error) {
	source, err := c.repo.GetAgentProfile(ctx, req.ID)
	if err != nil {
		if isProfileNotFoundErr(err) {
			return nil, ErrAgentProfileNotFound
		}
		return nil, err
	}
	// Office-scoped profiles are owned by the workspace-scoped office API
	// surface and hidden from this instance-level settings surface (the UI
	// filters them via filterGlobalProfiles). Refuse to duplicate them here so
	// the endpoint cannot read or clone another workspace's configuration;
	// 404 keeps the existence of office profiles hidden.
	if source.WorkspaceID != "" {
		return nil, ErrAgentProfileNotFound
	}
	if profileKind(source) == dynamicProfileKind {
		return nil, ErrDynamicProfileDuplicationUnsupported
	}
	if req.Changes != nil && req.Changes.Dynamic != nil {
		return nil, ErrDuplicateProfileChangesDynamic
	}
	var storedAgent *models.Agent
	if agent, err := c.repo.GetAgent(ctx, source.AgentID); err == nil && agent != nil {
		storedAgent = agent
		if agentConfig, ok := c.agentRegistry.Get(storedAgent.Name); ok && isDisabledOptionalAgent(agentConfig) {
			return nil, ErrAgentFeatureDisabled
		}
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if req.MCPConfig != nil {
		if storedAgent == nil {
			return nil, ErrAgentNotFound
		}
		if !storedAgent.SupportsMCP {
			return nil, ErrAgentMcpUnsupported
		}
	}
	for attempt := 0; ; attempt++ {
		clone := duplicateClone(source)
		if req.Changes != nil {
			changes := *req.Changes
			changes.ID = source.ID
			changes.Force = false
			remapDuplicateWorkspaceSlots(source, clone, &changes)
			clone.CaptureCredentialSources()
			resolveAgentName := func() (string, error) {
				return c.agentNameForProfile(ctx, clone)
			}
			if err := applyCopilotPluginSelection(clone, changes.CopilotSelectedPlugins, resolveAgentName); err != nil {
				return nil, err
			}
			if err := c.applyProfileChanges(
				ctx, clone, changes, clone.Model, clone.RequireExactModel,
				append([]models.ProfileEnvVar(nil), clone.EnvVars...), profileKind(clone) == dynamicProfileKind,
				resolveAgentName, nil,
			); err != nil {
				return nil, err
			}
		}
		// A source without an MCP row leaves the copy without one: the
		// default-config semantics and boot EnsureDefaultMcpConfig cover
		// MCP-supporting agents.
		var sourceMcp *models.AgentProfileMcpConfig
		sourceMcp, err = c.repo.GetAgentProfileMcpConfig(ctx, source.ID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if errors.Is(err, sql.ErrNoRows) {
			sourceMcp = nil
		}
		var mcpCopy *models.AgentProfileMcpConfig
		if req.MCPConfig != nil {
			mcpCopy, err = profileMcpConfigToModel(clone.ID, *req.MCPConfig)
			if err != nil {
				return nil, err
			}
		} else if sourceMcp != nil {
			mcpCopy = &models.AgentProfileMcpConfig{
				Enabled: sourceMcp.Enabled,
				Servers: cloneStringInterfaceMap(sourceMcp.Servers),
				Meta:    cloneStringInterfaceMap(sourceMcp.Meta),
			}
		}
		err = c.repo.DuplicateAgentProfile(ctx, store.DuplicateAgentProfileInput{
			Source:    source,
			SourceMcp: sourceMcp,
			Profile:   clone,
			McpConfig: mcpCopy,
		})
		if err == nil {
			result := toProfileDTO(clone)
			c.decorateProviderSupportByAgentID(ctx, &result)
			return &result, nil
		}
		// A source deleted between the snapshot read and the transaction is a
		// deterministic 404, not a retryable race: the copy has nothing to
		// reflect, so surface it immediately instead of re-reading the source
		// up to maxDuplicateRetries times.
		if errors.Is(err, store.ErrSourceProfileNotFound) {
			return nil, ErrAgentProfileNotFound
		}
		if !isRetryableDuplicateErr(err) || attempt >= maxDuplicateRetries {
			return nil, err
		}
		source, err = c.repo.GetAgentProfile(ctx, req.ID)
		if err != nil {
			if isProfileNotFoundErr(err) {
				return nil, ErrAgentProfileNotFound
			}
			return nil, err
		}
	}
}

func remapDuplicateWorkspaceSlots(source, clone *models.AgentProfile, req *UpdateProfileRequest) {
	oldToNew := make(map[string]string, len(source.EnvVars)+1)
	if source.ProviderAPIKeyWorkspaceSlotID != "" && clone.ProviderAPIKeyWorkspaceSlotID != "" {
		oldToNew[source.ProviderAPIKeyWorkspaceSlotID] = clone.ProviderAPIKeyWorkspaceSlotID
	}
	for i := 0; i < len(source.EnvVars) && i < len(clone.EnvVars); i++ {
		oldSlot := source.EnvVars[i].WorkspaceSecretSlotID
		newSlot := clone.EnvVars[i].WorkspaceSecretSlotID
		if oldSlot != "" && newSlot != "" {
			oldToNew[oldSlot] = newSlot
		}
	}
	if req.ProviderAPIKeyWorkspaceSlotID != nil {
		if slot := oldToNew[*req.ProviderAPIKeyWorkspaceSlotID]; slot != "" {
			req.ProviderAPIKeyWorkspaceSlotID = &slot
		}
	}
	if req.EnvVars != nil {
		entries := append([]dto.ProfileEnvVarDTO(nil), (*req.EnvVars)...)
		for i := range entries {
			if slot := oldToNew[entries[i].WorkspaceSecretSlotID]; slot != "" {
				entries[i].WorkspaceSecretSlotID = slot
			}
		}
		req.EnvVars = &entries
	}
	if len(req.RemovedWorkspaceSecretSlotIDs) > 0 {
		removed := append([]string(nil), req.RemovedWorkspaceSecretSlotIDs...)
		for i, oldSlot := range removed {
			if slot := oldToNew[oldSlot]; slot != "" {
				removed[i] = slot
			}
		}
		req.RemovedWorkspaceSecretSlotIDs = removed
	}
}

func isDisabledOptionalAgent(agentConfig agents.Agent) bool {
	if agentConfig == nil || agentConfig.Enabled() {
		return false
	}
	preserver, ok := agentConfig.(agents.StoredProfilePreserver)
	return ok && preserver.PreserveStoredProfilesWhenDisabled()
}

// maxDuplicateRetries bounds the number of re-attempts after a concurrent
// source change. One retry covers the common single-writer race; the cap
// prevents a hot loop under sustained concurrent edits.
const maxDuplicateRetries = 2

// isRetryableDuplicateErr reports whether a duplicate attempt failed because
// the source changed concurrently (revision mismatch or a WAL snapshot-isolation
// busy error on the write) rather than deterministically. A deleted source is
// intentionally absent: DuplicateProfile maps ErrSourceProfileNotFound to 404
// before consulting this set.
func isRetryableDuplicateErr(err error) bool {
	return errors.Is(err, store.ErrProfileChanged) ||
		strings.Contains(err.Error(), "database is locked") ||
		strings.Contains(err.Error(), "database table is locked")
}

// duplicateClone builds the copy row from the source profile. Runtime state
// is intentionally not copied: the copy starts idle with no pause reason,
// last-run timestamp, or consecutive-failure count.
func duplicateClone(source *models.AgentProfile) *models.AgentProfile {
	return &models.AgentProfile{
		AgentID:                       source.AgentID,
		Name:                          strings.TrimSpace(source.Name) + " Copy",
		ExecutionGrade:                source.ExecutionGrade,
		AgentDisplayName:              source.AgentDisplayName,
		Model:                         source.Model,
		FallbackModel:                 strings.TrimSpace(source.FallbackModel),
		AutoFallback:                  source.AutoFallback,
		RequireExactModel:             source.RequireExactModel,
		Mode:                          source.Mode,
		ConfigOptions:                 profileconfig.SanitizeConfigOptions(cloneStringMap(source.ConfigOptions)),
		AllowIndexing:                 source.AllowIndexing,
		AutoApprove:                   source.AutoApprove,
		CLIPassthrough:                source.CLIPassthrough,
		CLIFlags:                      cloneCLIFlags(source.CLIFlags),
		EnvVars:                       cloneEnvVars(source.EnvVars),
		CommandPrefix:                 source.CommandPrefix,
		ProviderKind:                  source.ProviderKind,
		ProviderBaseURL:               source.ProviderBaseURL,
		ProviderAPIKeySecretID:        source.ProviderAPIKeySecretID,
		ProviderAPIKeyWorkspaceSlotID: cloneSlotID(source.ProviderAPIKeyWorkspaceSlotID),
		CursorMCPAuthEnabled:          source.CursorMCPAuthEnabled,
		CursorPluginsMCPEnabled:       source.CursorPluginsMCPEnabled,
		MCPSelectionMode:              mcpSelectionModeOrInherit(&source.MCPSelectionMode),
		MCPSelectedServers:            append([]string{}, source.MCPSelectedServers...),
		CopilotSelectedPlugins:        append([]string{}, source.CopilotSelectedPlugins...),
		UserModified:                  true,
		Enabled:                       source.Enabled,
		WorkspaceID:                   source.WorkspaceID,
		Role:                          source.Role,
		Icon:                          source.Icon,
		ReportsTo:                     source.ReportsTo,
		SkillIDs:                      source.SkillIDs,
		DesiredSkills:                 source.DesiredSkills,
		MaxConcurrentSessions:         source.MaxConcurrentSessions,
		CooldownSec:                   source.CooldownSec,
		SkipIdleRuns:                  source.SkipIdleRuns,
		FailureThreshold:              cloneIntPtr(source.FailureThreshold),
		ExecutorPreference:            source.ExecutorPreference,
		BudgetMonthlyCents:            source.BudgetMonthlyCents,
		Settings:                      source.Settings,
		Permissions:                   source.Permissions,
		DangerouslySkipPermissions:    source.DangerouslySkipPermissions,
		CustomPrompt:                  source.CustomPrompt,
	}
}

// isProfileNotFoundErr reports whether err means "no live profile row with
// that ID". The sqlite store surfaces it as sql.ErrNoRows from GetAgentProfile
// and as an "agent profile not found" message from the update/delete paths;
// fakes and future stores may use either shape.
func isProfileNotFoundErr(err error) bool {
	return errors.Is(err, sql.ErrNoRows) || strings.Contains(err.Error(), "agent profile not found")
}

// cloneCLIFlags returns a copy of the profile's CLI flag list so the
// duplicated profile never shares slice memory with the source.
func cloneCLIFlags(in []models.CLIFlag) []models.CLIFlag {
	out := make([]models.CLIFlag, len(in))
	copy(out, in)
	return out
}

// cloneEnvVars returns a copy of the profile's env-var list (secret
// references included) so the duplicated profile never shares slice memory
// with the source.
func cloneEnvVars(in []models.ProfileEnvVar) []models.ProfileEnvVar {
	out := make([]models.ProfileEnvVar, len(in))
	copy(out, in)
	for i := range out {
		out[i].WorkspaceSecretSlotID = cloneSlotID(out[i].WorkspaceSecretSlotID)
		out[i].WorkspaceProvided = nil
	}
	return out
}

// cloneStringMap returns a shallow copy of a string map, preserving nil so a
// source with no config options stays nil on the copy.
func cloneStringMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// cloneStringInterfaceMap returns a shallow copy of a string-keyed interface
// map (used for MCP servers/meta), preserving nil.
func cloneStringInterfaceMap(in map[string]interface{}) map[string]interface{} {
	if in == nil {
		return nil
	}
	out := make(map[string]interface{}, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// cloneIntPtr returns a copy of an int pointer so the duplicated profile never
// aliases the source's field, preserving nil.
func cloneIntPtr(in *int) *int {
	if in == nil {
		return nil
	}
	v := *in
	return &v
}

func (c *Controller) validateGlobalSecretRefs(ctx context.Context, envVars []dto.ProfileEnvVarDTO, previous ...[]models.ProfileEnvVar) error {
	for i, envVar := range envVars {
		if strings.TrimSpace(envVar.SecretID) == "" || (c.secretStore == nil && !secrets.IsOrgSecretID(envVar.SecretID)) {
			continue
		}
		if secrets.IsOrgSecretID(envVar.SecretID) && unchangedOrgEnvReference(previous, envVar.Key, envVar.SecretID) {
			continue
		}
		if err := c.validateProfileSecretReference(ctx, envVar.SecretID); err != nil {
			return fmt.Errorf("%w: env_vars[%d] secret must be global", ErrInvalidProfileEnvVars, i)
		}
	}
	return nil
}

// validateCLIFlagDTOs rejects entries with an empty flag string or malformed
// shell tokens (unterminated quotes, trailing backslash). Empty descriptions
// are allowed (custom flags often don't have one). Tokenising here keeps the
// launch path's cliflags.Resolve error branch unreachable in practice: a
// single bad entry must not silently drop every other enabled flag at task
// start, which is what would happen if we let it slip through to the
// subprocess builder.
func validateCLIFlagDTOs(in []dto.CLIFlagDTO) error {
	for i, f := range in {
		if strings.TrimSpace(f.Flag) == "" {
			return invalidCLIFlagValidationError{cause: fmt.Errorf("cli_flags[%d].flag is required", i)}
		}
		tokens, err := cliflags.Tokenise(f.Flag)
		if err != nil {
			return invalidCLIFlagValidationError{cause: fmt.Errorf("cli_flags[%d]: %w", i, err)}
		}
		// Reject entries where the primary token (the flag name itself) is
		// empty — e.g. `""` or `''` passes TrimSpace but tokenises to a
		// single blank argv element, which would reach the subprocess
		// argv and likely confuse the agent. Secondary tokens can still
		// be empty (`--empty ""` legitimately passes an empty value).
		if len(tokens) == 0 || tokens[0] == "" {
			return invalidCLIFlagValidationError{cause: fmt.Errorf("cli_flags[%d].flag is required", i)}
		}
	}
	return nil
}

type invalidCLIFlagValidationError struct{ cause error }

func (e invalidCLIFlagValidationError) Error() string { return e.cause.Error() }

func (e invalidCLIFlagValidationError) Unwrap() error { return e.cause }

func (e invalidCLIFlagValidationError) Is(target error) bool { return target == ErrInvalidCLIFlags }

// validateCommandPrefix rejects a launcher prefix with malformed shell tokens
// (unterminated quotes, trailing backslash). An empty/whitespace-only prefix is
// valid — it means "run the agent command unwrapped". Tokenising here keeps the
// launch path's cliflags.Tokenise error branch unreachable in practice, so a
// bad prefix surfaces at save time rather than silently dropping at task start.
func validateCommandPrefix(prefix string) error {
	if err := cliflags.ValidateCommandPrefix(prefix); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidCommandPrefix, err)
	}
	return nil
}

// providerSupported reports whether the profile's agent advertises a generic
// OpenAI-compatible provider (base URL + bearer key) that Kandev can inject.
func (c *Controller) providerSupported(agentName string) bool {
	if c.agentRegistry == nil {
		return false
	}
	ag, ok := c.agentRegistry.Get(agentName)
	if !ok {
		return false
	}
	return agents.OpenAICompatibleProviderSpecFor(ag) != nil
}

// normalizeProviderConfig validates and normalizes the provider fields on a
// profile in place. When the kind is not openai_compatible every provider field
// is cleared so a stale base URL or secret ref can never linger active. When it
// is openai_compatible the agent must support it, the base URL must be an
// absolute http(s) URL, and the model id must not contain '/' (the target CLI
// routes a slash-prefixed model to its built-in vendor provider). The secret
// ref, when set, must resolve to a global secret, and the base URL must then be
// https or a loopback host so the bearer key is never sent in cleartext.
func (c *Controller) normalizeProviderConfig(ctx context.Context, p *models.AgentProfile, agentName string, preserveOrgReference ...bool) error {
	if strings.TrimSpace(p.ProviderKind) != models.ProviderKindOpenAICompatible {
		p.ProviderKind = models.ProviderKindNative
		p.ProviderBaseURL = ""
		p.ProviderAPIKeySecretID = ""
		p.ProviderAPIKeyWorkspaceSlotID = ""
		return nil
	}
	p.ProviderKind = models.ProviderKindOpenAICompatible
	if !c.providerSupported(agentName) {
		return fmt.Errorf("%w: agent %q does not support an OpenAI-compatible provider", ErrInvalidProviderConfig, agentName)
	}
	if p.CLIPassthrough {
		return fmt.Errorf("%w: CLI passthrough cannot use an OpenAI-compatible provider", ErrInvalidProviderConfig)
	}
	p.ProviderBaseURL = strings.TrimSpace(p.ProviderBaseURL)
	p.ProviderAPIKeySecretID = strings.TrimSpace(p.ProviderAPIKeySecretID)
	validateBaseURL := acpprovider.ValidateBaseURL
	if p.ProviderAPIKeySecretID != "" || p.ProviderAPIKeyWorkspaceSlotID != "" {
		validateBaseURL = acpprovider.ValidateCredentialedBaseURL
	}
	if err := validateBaseURL(p.ProviderBaseURL); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidProviderConfig, err)
	}
	if strings.Contains(p.Model, "/") {
		return fmt.Errorf("%w: model id %q must not contain '/'", ErrInvalidProviderConfig, p.Model)
	}
	if p.ProviderAPIKeySecretID != "" && c.secretStore != nil && (len(preserveOrgReference) == 0 || !preserveOrgReference[0]) {
		if err := c.validateProfileSecretReference(ctx, p.ProviderAPIKeySecretID); err != nil {
			return fmt.Errorf("%w: API key secret must be global", ErrInvalidProviderConfig)
		}
	}
	return nil
}

func (c *Controller) DeleteProfile(ctx context.Context, id string, force bool) (*dto.AgentProfileDTO, error) {
	profile, err := c.repo.GetAgentProfile(ctx, id)
	if err != nil {
		// The read path reports a missing (or already soft-deleted) row as
		// sql.ErrNoRows, not as the "agent profile not found" message the
		// update/delete paths use, so this has to go through the helper that
		// knows both shapes or the sentinel is never returned.
		if isProfileNotFoundErr(err) {
			return nil, ErrAgentProfileNotFound
		}
		return nil, err
	}
	if profileKind(profile) == dynamicProfileKind && !c.dynamicAgentRoutingEnabled {
		return nil, ErrDynamicAgentRoutingDisabled
	}
	if err := c.prepareProfileDeletion(ctx, id, force); err != nil {
		return nil, err
	}
	// Automations are disabled BEFORE the row is deleted and a failure here
	// aborts the whole delete. See disableReferencingAutomations for why this
	// pass runs in the opposite order to the watcher pass below.
	if err := c.disableReferencingAutomations(ctx, id); err != nil {
		return nil, err
	}
	if err := c.repo.DeleteAgentProfile(ctx, id); err != nil {
		if isProfileNotFoundErr(err) {
			return nil, ErrAgentProfileNotFound
		}
		return nil, err
	}
	c.removeStaleDynamicRoutes(ctx, id)
	// Watchers, by contrast, are disabled only AFTER the row is gone, so a
	// failed delete never strands watchers disabled against a still-live
	// profile. They can afford that ordering because they have a genuine second
	// chance: the dispatch coordinator's preflight re-resolves the profile on
	// every watcher poll and disables the row itself when the profile has
	// vanished. So a failure here is logged and ignored — the next poll fixes
	// it. Automations have no such preflight, which is the whole reason they
	// are handled above instead of here.
	if force {
		if c.utilityDeps != nil {
			if err := c.utilityDeps.ClearUtilityAgentProfileBindings(ctx, id); err != nil {
				return nil, fmt.Errorf("clear utility agents using this profile: %w", err)
			}
		}
		c.disableReferencingWatchers(ctx, id, profile.Name)
	}
	result := toProfileDTO(profile)
	return &result, nil
}

// prepareProfileDeletion collects every reference to the profile and returns a
// single *ErrProfileInUseDetail so the UI shows all blockers at once. A
// soft-deleted dynamic profile holds no live route, so it never blocks.
// Routing-tier references are hard blockers even when force=true because a
// deleted profile would orphan workspace tier mappings; they are reported
// together with the soft blockers so the dialog can list both. force=true
// skips only the soft blockers, which DeleteProfile then clears: it disables
// referencing automations before the row goes away and referencing watchers
// after it does.
func (c *Controller) prepareProfileDeletion(ctx context.Context, profileID string, force bool) error {
	detail, err := c.collectProfileReferences(ctx, profileID, force)
	if err != nil {
		return err
	}
	if len(detail.RoutingTiers) > 0 || (!force && hasSoftProfileReferences(detail)) {
		return detail
	}
	// Clean up ephemeral tasks (quick chat, config chat) using this profile.
	// Done after the force check since these don't need user confirmation.
	c.cleanupEphemeralTasks(ctx, profileID)
	return nil
}

// collectProfileReferences gathers every reference a delete must report.
// Session, watcher, and automation lookups only matter when force is false,
// because force skips those blockers.
func (c *Controller) collectProfileReferences(ctx context.Context, profileID string, force bool) (*ErrProfileInUseDetail, error) {
	detail := &ErrProfileInUseDetail{}
	var err error
	if detail.DynamicProfiles, err = c.listDynamicProfileReferences(ctx, profileID); err != nil {
		return nil, err
	}
	if detail.RoutingTiers, err = c.listRoutingTierReferences(ctx, profileID); err != nil {
		return nil, err
	}
	if c.utilityDeps != nil {
		if detail.UtilityAgents, err = c.utilityDeps.ListUtilityAgentsByAgentProfile(ctx, profileID); err != nil {
			return nil, fmt.Errorf("check utility agents using this profile: %w", err)
		}
	}
	if force || c.sessionChecker == nil {
		return detail, nil
	}
	if detail.ActiveSessions, err = c.sessionChecker.GetActiveTaskInfoByAgentProfile(ctx, profileID); err != nil {
		return nil, err
	}
	detail.Watchers = c.listWatcherReferences(ctx, profileID)
	if detail.Automations, err = c.listAutomationReferences(ctx, profileID); err != nil {
		return nil, err
	}
	return detail, nil
}

// hasSoftProfileReferences reports blockers that force may skip. An enabled
// automation is one: nothing is running, so it never appears in the
// active-session list, but its next firing would go looking for a profile that
// is gone, and a schedule fails quietly, hours later, with nobody watching.
func hasSoftProfileReferences(detail *ErrProfileInUseDetail) bool {
	return len(detail.DynamicProfiles) > 0 || len(detail.UtilityAgents) > 0 ||
		len(detail.ActiveSessions) > 0 || len(detail.Watchers) > 0 || len(detail.Automations) > 0
}

func (c *Controller) listWatcherReferences(ctx context.Context, profileID string) []WatcherReference {
	if c.watcherDeps == nil {
		return nil
	}
	refs, err := c.watcherDeps.ListWatchersByAgentProfile(ctx, profileID)
	if err != nil {
		c.logger.Warn("watcher deps lookup failed; proceeding without watcher info",
			zap.String("profile_id", profileID), zap.Error(err))
		return nil
	}
	return refs
}

func (c *Controller) listAutomationReferences(ctx context.Context, profileID string) ([]AutomationReference, error) {
	if c.automationDeps == nil {
		return nil, nil
	}
	refs, err := c.automationDeps.ListEnabledAutomationsByAgentProfile(ctx, profileID)
	if err != nil {
		// Fails closed, unlike the watcher lookup above. A watcher this
		// path misses is disabled anyway by the force pass afterwards;
		// an automation is not, so a lookup that silently returned
		// nothing would orphan exactly the references this check was
		// added to catch. Refusing is recoverable — the user retries.
		return nil, fmt.Errorf("check automations using this profile: %w", err)
	}
	return refs, nil
}

// removeStaleDynamicRoutes drops candidate rows that point at the deleted
// profile from dynamic parents that were already soft-deleted. Those routes
// can never run, and leaving them behind would keep reporting a dependency on
// a profile that no longer exists. Best-effort: the profile row is already
// gone, so a failure is logged rather than turned into a delete error.
func (c *Controller) removeStaleDynamicRoutes(ctx context.Context, profileID string) {
	dynamicRepo, ok := c.repo.(store.DynamicProfileRepository)
	if !ok {
		return
	}
	removed, err := dynamicRepo.DeleteDynamicAgentRoutesForDeletedProfiles(ctx, profileID)
	if err != nil {
		c.logger.Warn("failed to remove stale dynamic profile routes",
			zap.String("profile_id", profileID), zap.Error(err))
		return
	}
	if removed > 0 {
		c.logger.Info("removed stale dynamic profile routes on profile delete",
			zap.String("profile_id", profileID), zap.Int64("count", removed))
	}
}

func (c *Controller) listRoutingTierReferences(ctx context.Context, profileID string) ([]RoutingTierReference, error) {
	if c.routingTierDeps == nil {
		return nil, nil
	}
	refs, err := c.routingTierDeps.ListRoutingTierReferencesByAgentProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}
	return refs, nil
}

func (c *Controller) listDynamicProfileReferences(ctx context.Context, profileID string) ([]DynamicProfileReference, error) {
	dynamicRepo, ok := c.repo.(store.DynamicProfileRepository)
	if !ok {
		return nil, nil
	}
	refs, err := dynamicRepo.ListDynamicProfileReferencesByExecutionProfile(ctx, profileID)
	if err != nil {
		return nil, fmt.Errorf("check dynamic profiles using this profile: %w", err)
	}
	out := make([]DynamicProfileReference, 0, len(refs))
	for _, ref := range refs {
		out = append(out, DynamicProfileReference{ID: ref.ProfileID, Name: ref.Name})
	}
	return out, nil
}

// disableReferencingAutomations turns off every automation bound to the profile
// about to be deleted, and reports failure so DeleteProfile can abort.
//
// A force-delete is the user saying "yes, break these" — but an automation is
// not broken loudly. It is a standing instruction on a schedule, so left
// enabled it keeps firing into a profile that no longer exists, hours later,
// with nobody watching. Disabling is the honest outcome of the confirmation
// they just gave, and it is reversible: the automation is still there, and
// re-enabling it after picking a new profile is one toggle.
//
// This runs before the delete and is not best-effort, because the two failure
// directions cost wildly different amounts:
//
//   - disable fails, delete aborted — automation still enabled, profile still
//     there. Nothing is inconsistent, the error reaches the caller, and a retry
//     costs one click.
//   - disable fails, delete proceeds — automation enabled and bound to a row
//     that is gone. Nothing ever notices. Automations have no equivalent of the
//     watcher preflight to re-resolve the profile, so the binding is permanent
//     and every future schedule fails quietly.
//
// The residual case is disable-succeeds-then-delete-fails, which leaves an
// automation disabled against a still-live profile. That is the direction we
// choose to lose in: it is visible on the automation page and one toggle to
// undo, where the other direction is silent and unrecoverable.
//
// Runs on both the force and non-force paths. On the non-force path
// prepareProfileDeletion has already refused the delete if any automation was
// enabled, so this is normally a no-op — except in the window where one is
// enabled between that check and this call, which it also closes.
func (c *Controller) disableReferencingAutomations(ctx context.Context, profileID string) error {
	if c.automationDeps == nil {
		return nil
	}
	disabled, err := c.automationDeps.DisableAutomationsByAgentProfile(ctx, profileID)
	if err != nil {
		return fmt.Errorf("disable automations using this profile: %w", err)
	}
	if len(disabled) > 0 {
		c.logger.Info("disabled referencing automations before profile delete",
			zap.String("profile_id", profileID), zap.Int("count", len(disabled)))
	}
	return nil
}

// disableReferencingWatchers stamps the deletion cause onto every watcher
// row that referenced this profile so the UI shows "disabled because the
// agent profile was deleted" the moment the request returns. Without this
// eager disable, watchers whose filter no longer matches anything after the
// profile is gone would stay enabled-but-orphaned indefinitely — the
// dispatch coordinator's preflight only runs when a new external event
// fires the watcher.
//
// Best-effort: a failure is logged and ignored so the delete still proceeds.
// The preflight remains as a safety net for reconciler-driven deletes that
// don't pass through this path.
func (c *Controller) disableReferencingWatchers(ctx context.Context, profileID, profileName string) {
	if c.watcherDeps == nil {
		return
	}
	cause := formatDeletedProfileCause(profileID, profileName)
	disabled, err := c.watcherDeps.DisableWatchersByAgentProfile(ctx, profileID, cause)
	if err != nil {
		c.logger.Warn("failed to disable referencing watchers on force-delete",
			zap.String("profile_id", profileID), zap.Error(err))
		return
	}
	if len(disabled) > 0 {
		c.logger.Info("disabled referencing watchers on profile force-delete",
			zap.String("profile_id", profileID), zap.Int("count", len(disabled)))
	}
}

// profileNameCauseMaxLen caps the rendered profile name in the deletion
// cause. Mirrors the orchestrator preflight's cap (80 runes); both strings
// land in the same settings-page watcher banner, and the name is user-typed
// with no DB-level length constraint.
const profileNameCauseMaxLen = 80

// formatDeletedProfileCause renders the human-readable string stamped onto a
// watcher's last_error when its profile is force-deleted. Includes the profile
// name (truncated) so the settings banner shows "Kilo Profile" rather than a
// bare UUID — matching the shape of the orchestrator preflight's cause.
func formatDeletedProfileCause(profileID, profileName string) string {
	name := profileName
	if runes := []rune(name); len(runes) > profileNameCauseMaxLen {
		name = string(runes[:profileNameCauseMaxLen-1]) + "…"
	}
	if name != "" {
		return fmt.Sprintf("agent profile %q (%s) was deleted", name, profileID)
	}
	return fmt.Sprintf("agent profile %s was deleted", profileID)
}

// cleanupEphemeralTasks removes ephemeral tasks (quick chat, config chat) associated with a profile.
func (c *Controller) cleanupEphemeralTasks(ctx context.Context, profileID string) {
	if c.sessionChecker == nil {
		return
	}
	deleted, err := c.sessionChecker.DeleteEphemeralTasksByAgentProfile(ctx, profileID)
	if err != nil {
		c.logger.Warn("failed to delete ephemeral tasks for profile",
			zap.String("profile_id", profileID), zap.Error(err))
		return
	}
	if deleted > 0 {
		c.logger.Info("deleted ephemeral tasks for profile deletion",
			zap.String("profile_id", profileID), zap.Int64("count", deleted))
	}
}

func (c *Controller) toAgentDTO(agent *models.Agent, profiles []*models.AgentProfile) dto.AgentDTO {
	return c.toAgentDTOWithAccountBlock(agent, profiles, false)
}

func (c *Controller) toAgentDTOWithAccountBlock(
	agent *models.Agent, profiles []*models.AgentProfile, includeAccountBlock bool,
) dto.AgentDTO {
	profileDTOs := make([]dto.AgentProfileDTO, 0, len(profiles))
	for _, profile := range profiles {
		profileDTO := toProfileDTO(profile)
		if includeAccountBlock {
			profileDTO.AccountBlockHeld = c.accountBlockHeld(profile)
		}
		profileDTOs = append(profileDTOs, profileDTO)
	}
	result := dto.AgentDTO{
		ID:            agent.ID,
		Name:          agent.Name,
		WorkspaceID:   agent.WorkspaceID,
		SupportsMCP:   agent.SupportsMCP,
		MCPConfigPath: agent.MCPConfigPath,
		Profiles:      profileDTOs,
		CreatedAt:     agent.CreatedAt,
		UpdatedAt:     agent.UpdatedAt,
	}
	if agent.TUIConfig != nil {
		result.TUIConfig = &dto.TUIConfigDTO{
			Command:               agent.TUIConfig.Command,
			DisplayName:           agent.TUIConfig.DisplayName,
			Model:                 agent.TUIConfig.Model,
			Description:           agent.TUIConfig.Description,
			CommandArgs:           agent.TUIConfig.CommandArgs,
			WaitForTerminal:       agent.TUIConfig.WaitForTerminal,
			MCPStrategy:           agent.TUIConfig.MCPStrategy,
			Protocol:              agent.TUIConfig.Protocol,
			DisableBracketedPaste: agent.TUIConfig.DisableBracketedPaste,
		}
	}
	if c.agentRegistry != nil {
		_, result.InferenceCapable = c.agentRegistry.GetInferenceAgent(agent.Name)
	}
	return result
}

// decorateAgentDTO attaches the dynamic document only after the parent
// profile list has been assembled. Concrete profiles stay on the existing
// lightweight path, while settings clients get the version and ordered
// candidates for dynamic profiles without reading secrets.
func (c *Controller) decorateAgentDTO(ctx context.Context, result *dto.AgentDTO) error {
	if result == nil {
		return nil
	}
	dynamicRepo, ok := c.repo.(store.DynamicProfileRepository)
	if !ok {
		for _, profile := range result.Profiles {
			if profile.Kind == dynamicProfileKind {
				return fmt.Errorf("dynamic profile store is unavailable")
			}
		}
		return nil
	}
	for index := range result.Profiles {
		if result.Profiles[index].Kind != dynamicProfileKind {
			continue
		}
		config, routes, err := dynamicRepo.GetDynamicAgentProfile(ctx, result.Profiles[index].ID)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		result.Profiles[index].Dynamic, err = dynamicProfileDTO(config, routes)
		if err != nil {
			return err
		}
	}
	return nil
}

func toProfileDTO(profile *models.AgentProfile) dto.AgentProfileDTO {
	return dto.AgentProfileDTO{
		ID:                            profile.ID,
		AgentID:                       profile.AgentID,
		Kind:                          profileKind(profile),
		Name:                          profile.Name,
		AgentDisplayName:              profile.AgentDisplayName,
		Model:                         profile.Model,
		FallbackModel:                 profile.FallbackModel,
		AutoFallback:                  profile.AutoFallback,
		RequireExactModel:             profile.RequireExactModel,
		Mode:                          profile.Mode,
		ConfigOptions:                 profileconfig.SanitizeConfigOptions(profile.ConfigOptions),
		AllowIndexing:                 profile.AllowIndexing,
		AutoApprove:                   profile.AutoApprove,
		CLIFlags:                      cliFlagsToDTO(profile.CLIFlags),
		EnvVars:                       envVarsToDTO(profile.EnvVars),
		ExecutionGrade:                profile.ExecutionGrade,
		CLIPassthrough:                profile.CLIPassthrough,
		Enabled:                       profile.Enabled,
		CommandPrefix:                 profile.CommandPrefix,
		ProviderKind:                  profile.ProviderKind,
		ProviderBaseURL:               profile.ProviderBaseURL,
		ProviderAPIKeySecretID:        profile.ProviderAPIKeySecretID,
		ProviderAPIKeyWorkspaceSlotID: profile.ProviderAPIKeyWorkspaceSlotID,
		CursorMCPAuthEnabled:          profile.CursorMCPAuthEnabled,
		CursorPluginsMCPEnabled:       profile.CursorPluginsMCPEnabled,
		MCPSelectionMode:              mcpSelectionModeOrInherit(&profile.MCPSelectionMode),
		MCPSelectedServers:            append([]string{}, profile.MCPSelectedServers...),
		CopilotSelectedPlugins:        append([]string{}, profile.CopilotSelectedPlugins...),
		UserModified:                  profile.UserModified,
		WorkspaceID:                   profile.WorkspaceID,
		CreatedAt:                     profile.CreatedAt,
		UpdatedAt:                     profile.UpdatedAt,
	}
}

// decorateProviderSupport sets the computed ProviderSupported flag on a single
// profile DTO from the agent registry.
func (c *Controller) decorateProviderSupport(agentName string, d *dto.AgentProfileDTO) {
	d.ProviderSupported = c.providerSupported(agentName)
}

// decorateProviderSupportByAgentID resolves the profile's agent family from the
// DTO's AgentID and sets the computed ProviderSupported flag. Mutation responses
// (update, duplicate) run through this: the frontend swaps its cached profile
// for the response, so an undecorated DTO hides the provider section until the
// agent list is fetched again.
func (c *Controller) decorateProviderSupportByAgentID(ctx context.Context, d *dto.AgentProfileDTO) {
	ag, err := c.repo.GetAgent(ctx, d.AgentID)
	if err != nil || ag == nil {
		return
	}
	d.ProviderSupported = c.providerSupported(ag.Name)
}

func profileKind(profile *models.AgentProfile) string {
	if profile != nil && profile.AgentID == agents.DynamicAgentID {
		return dynamicProfileKind
	}
	return "concrete"
}

func cliFlagsToDTO(in []models.CLIFlag) []dto.CLIFlagDTO {
	out := make([]dto.CLIFlagDTO, len(in))
	for i, f := range in {
		out[i] = dto.CLIFlagDTO{Description: f.Description, Flag: f.Flag, Enabled: f.Enabled}
	}
	return out
}

func cliFlagsFromDTO(in []dto.CLIFlagDTO) []models.CLIFlag {
	out := make([]models.CLIFlag, len(in))
	for i, f := range in {
		out[i] = models.CLIFlag{Description: f.Description, Flag: f.Flag, Enabled: f.Enabled}
	}
	return out
}

func envVarsToDTO(in []models.ProfileEnvVar) []dto.ProfileEnvVarDTO {
	if len(in) == 0 {
		return nil
	}
	out := make([]dto.ProfileEnvVarDTO, len(in))
	for i, ev := range in {
		out[i] = dto.ProfileEnvVarDTO{Key: ev.Key, Value: ev.Value, SecretID: ev.SecretID, WorkspaceSecretSlotID: ev.WorkspaceSecretSlotID}
	}
	return out
}

func envVarsFromDTO(in []dto.ProfileEnvVarDTO) []models.ProfileEnvVar {
	out := make([]models.ProfileEnvVar, 0, len(in))
	for _, ev := range in {
		if strings.TrimSpace(ev.Key) == "" {
			continue
		}
		out = append(out, models.ProfileEnvVar{
			Key:               strings.TrimSpace(ev.Key),
			Value:             ev.Value,
			SecretID:          ev.SecretID,
			WorkspaceProvided: ev.WorkspaceProvided, WorkspaceSecretSlotID: ev.WorkspaceSecretSlotID,
		})
	}
	return out
}

const (
	maxProfileEnvVars = profileenv.MaxEntries
)

func validateProfileEnvVarDTOs(in []dto.ProfileEnvVarDTO) error {
	entries := make([]models.ProfileEnvVar, len(in))
	for i, ev := range in {
		entries[i] = models.ProfileEnvVar{Key: ev.Key, Value: ev.Value, SecretID: ev.SecretID, WorkspaceProvided: ev.WorkspaceProvided, WorkspaceSecretSlotID: ev.WorkspaceSecretSlotID}
	}
	if err := profileenv.Validate(entries); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidProfileEnvVars, err)
	}
	return nil
}
