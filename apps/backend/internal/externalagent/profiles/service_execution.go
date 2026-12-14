package profiles

import (
	"context"
	"net/url"
	"sort"
	"strings"

	"github.com/kandev/kandev/internal/agent/settings/dto"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/externalagent/safety"
)

// Execution is the nonsecret execution projection of a global profile. Bound
// environment inputs and workspace provider sources carry identity metadata
// only; literal values never accompany a bound entry.
type Execution struct {
	ExecutionGrade                  string    `json:"execution_grade"`
	Mode                            string    `json:"mode"`
	AllowIndexing                   bool      `json:"allow_indexing"`
	AutoApprove                     bool      `json:"auto_approve"`
	CLIPassthrough                  bool      `json:"cli_passthrough"`
	CLIFlags                        []CLIFlag `json:"cli_flags"`
	CommandPrefix                   string    `json:"command_prefix"`
	EnvVars                         []EnvVar  `json:"env_vars"`
	ProviderKind                    string    `json:"provider_kind"`
	ProviderBaseURL                 string    `json:"provider_base_url"`
	ProviderAPIKeySecretID          string    `json:"provider_api_key_secret_id,omitempty"`
	ProviderAPIKeyWorkspaceProvided bool      `json:"provider_api_key_workspace_provided"`
	ProviderAPIKeyWorkspaceSlotID   string    `json:"provider_api_key_workspace_slot_id,omitempty"`
	CursorMCPAuthEnabled            bool      `json:"cursor_mcp_auth_enabled"`
	CursorPluginsMCPEnabled         bool      `json:"cursor_plugins_mcp_enabled"`
	MCPSelectionMode                string    `json:"mcp_selection_mode"`
	MCPSelectedServers              []string  `json:"mcp_selected_servers"`
	CopilotSelectedPlugins          []string  `json:"copilot_selected_plugins"`
	Unavailable                     []string  `json:"unavailable,omitempty"`
}

// EnvVar is one externally visible environment input. A literal source carries
// Value, including an explicit empty literal. Secret and workspace sources
// carry their reference metadata only.
type EnvVar struct {
	Key                   string  `json:"key"`
	Value                 *string `json:"value,omitempty"`
	SecretID              string  `json:"secret_id,omitempty"`
	WorkspaceProvided     *bool   `json:"workspace_provided,omitempty"`
	WorkspaceSecretSlotID string  `json:"workspace_secret_slot_id,omitempty"`
}

// SecretReferenceVisibility reports whether the current caller can see a saved
// secret reference. It must not return or log the value.
type SecretReferenceVisibility interface {
	SecretReferenceVisible(context.Context, string) bool
}

// CLIFlag is one passthrough CLI permission flag.
type CLIFlag struct {
	Flag    string `json:"flag"`
	Enabled bool   `json:"enabled"`
}

// executionProjection allowlists saved nonsecret settings. Literal environment
// values are returned only for unbound entries; a bound entry keeps its source
// reference and never repeats stale literal text. Unsafe legacy values and
// invisible references are omitted and recorded in Unavailable.
func (s *Service) executionProjection(ctx context.Context, profile *dto.AgentProfileDTO) *Execution {
	execution := &Execution{
		ExecutionGrade: profile.ExecutionGrade, Mode: profile.Mode,
		AllowIndexing: profile.AllowIndexing, AutoApprove: profile.AutoApprove,
		CLIPassthrough:          profile.CLIPassthrough,
		ProviderKind:            profile.ProviderKind,
		CursorMCPAuthEnabled:    profile.CursorMCPAuthEnabled,
		CursorPluginsMCPEnabled: profile.CursorPluginsMCPEnabled,
		MCPSelectionMode:        profile.MCPSelectionMode,
		MCPSelectedServers:      append([]string{}, profile.MCPSelectedServers...),
		CopilotSelectedPlugins:  append([]string{}, profile.CopilotSelectedPlugins...),
		CLIFlags:                make([]CLIFlag, 0, len(profile.CLIFlags)),
		EnvVars:                 make([]EnvVar, 0, len(profile.EnvVars)),
	}
	if safety.TextHasInlineCredentials(profile.CommandPrefix) {
		execution.Unavailable = append(execution.Unavailable, "command_prefix")
	} else {
		execution.CommandPrefix = profile.CommandPrefix
	}
	if raw, ok := safeProviderBaseURL(profile.ProviderBaseURL); ok {
		execution.ProviderBaseURL = raw
	} else {
		execution.Unavailable = append(execution.Unavailable, "provider_base_url")
	}
	unsafeFlags := false
	for _, flag := range profile.CLIFlags {
		if safety.TextHasInlineCredentials(flag.Flag) {
			unsafeFlags = true
			continue
		}
		execution.CLIFlags = append(execution.CLIFlags, CLIFlag{Flag: flag.Flag, Enabled: flag.Enabled})
	}
	if unsafeFlags {
		execution.Unavailable = append(execution.Unavailable, "cli_flags")
	}
	for _, entry := range profile.EnvVars {
		projected, unavailable := s.envVarProjection(ctx, entry)
		execution.EnvVars = append(execution.EnvVars, projected)
		if unavailable != "" {
			execution.Unavailable = append(execution.Unavailable, unavailable)
		}
	}
	if profile.ProviderKind == settingsmodels.ProviderKindOpenAICompatible {
		switch {
		case profile.ProviderAPIKeyWorkspaceSlotID != "":
			execution.ProviderAPIKeyWorkspaceProvided = true
			execution.ProviderAPIKeyWorkspaceSlotID = profile.ProviderAPIKeyWorkspaceSlotID
		case s.referenceVisible(ctx, profile.ProviderAPIKeySecretID):
			execution.ProviderAPIKeySecretID = profile.ProviderAPIKeySecretID
		default:
			execution.Unavailable = append(execution.Unavailable, "provider_api_key_secret_id")
		}
	}
	sort.Strings(execution.Unavailable)
	return execution
}

// safeProviderBaseURL returns a URL safe to project. A legacy URL with
// credentials is reported as unavailable, not silently converted to empty.
func safeProviderBaseURL(raw string) (string, bool) {
	if strings.TrimSpace(raw) == "" {
		return "", true
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User != nil || safety.URLHasInlineCredentials(raw) {
		return "", false
	}
	return raw, true
}

func (s *Service) envVarProjection(
	ctx context.Context, entry dto.ProfileEnvVarDTO,
) (EnvVar, string) {
	projected := EnvVar{Key: entry.Key}
	if entry.SecretID != "" {
		if !s.referenceVisible(ctx, entry.SecretID) {
			return projected, "env_vars." + entry.Key + ".secret_id"
		}
		projected.SecretID = entry.SecretID
		return projected, ""
	}
	if entry.WorkspaceSecretSlotID != "" || (entry.WorkspaceProvided != nil && *entry.WorkspaceProvided) {
		provided := true
		projected.WorkspaceProvided = &provided
		projected.WorkspaceSecretSlotID = entry.WorkspaceSecretSlotID
		return projected, ""
	}
	if safety.EnvInputHasCredentials(entry.Key, entry.Value) {
		return projected, "env_vars." + entry.Key + ".value"
	}
	value := entry.Value
	projected.Value = &value
	return projected, ""
}

func validateProfileExecutionInput(
	envVars []dto.ProfileEnvVarDTO,
	cliFlags []dto.CLIFlagDTO,
	commandPrefix, providerBaseURL string,
) error {
	if safety.TextHasInlineCredentials(commandPrefix) ||
		safety.URLHasInlineCredentials(providerBaseURL) {
		return ErrInvalidInput
	}
	for _, flag := range cliFlags {
		if safety.TextHasInlineCredentials(flag.Flag) {
			return ErrInvalidInput
		}
	}
	for _, entry := range envVars {
		workspace := entry.WorkspaceSecretSlotID != "" ||
			(entry.WorkspaceProvided != nil && *entry.WorkspaceProvided)
		if entry.SecretID != "" || workspace {
			continue
		}
		if entry.Value == "" || safety.EnvInputHasCredentials(entry.Key, entry.Value) {
			return ErrInvalidInput
		}
	}
	return nil
}

func externalStringPointer(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func (s *Service) referenceVisible(ctx context.Context, secretID string) bool {
	if strings.TrimSpace(secretID) == "" {
		return true
	}
	if s.references == nil {
		return false
	}
	return s.references.SecretReferenceVisible(ctx, secretID)
}
