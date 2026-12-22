package controller

import "github.com/kandev/kandev/internal/agent/settings/dto"

// CreateProfileRequestFromDTO is the single transport-to-domain conversion for
// profile creation. It intentionally copies values without applying defaults;
// CreateProfile owns those defaults.
func CreateProfileRequestFromDTO(request dto.ProfileCreateRequest) CreateProfileRequest {
	return CreateProfileRequest{
		AgentID:                         request.AgentID,
		Name:                            request.Name,
		ExecutionGrade:                  request.ExecutionGrade,
		Model:                           request.Model,
		FallbackModel:                   request.FallbackModel,
		AutoFallback:                    request.AutoFallback,
		RequireExactModel:               request.RequireExactModel,
		Mode:                            request.Mode,
		ConfigOptions:                   request.ConfigOptions,
		AllowIndexing:                   request.AllowIndexing,
		AutoApprove:                     request.AutoApprove,
		CLIPassthrough:                  request.CLIPassthrough,
		CLIFlags:                        request.CLIFlags,
		EnvVars:                         request.EnvVars,
		DevinSandboxInherited:           request.DevinSandboxInherited,
		CommandPrefix:                   request.CommandPrefix,
		CommandOverride:                 request.CommandOverride,
		ProviderKind:                    request.ProviderKind,
		ProviderBaseURL:                 request.ProviderBaseURL,
		ProviderAPIKeySecretID:          request.ProviderAPIKeySecretID,
		ProviderAPIKeyWorkspaceSlotID:   request.ProviderAPIKeyWorkspaceSlotID,
		ProviderAPIKeyWorkspaceProvided: request.ProviderAPIKeyWorkspaceProvided,
		CursorMCPAuthEnabled:            request.CursorMCPAuthEnabled,
		CursorPluginsMCPEnabled:         request.CursorPluginsMCPEnabled,
		MCPSelectionMode:                request.MCPSelectionMode,
		MCPSelectedServers:              request.MCPSelectedServers,
		CopilotSelectedPlugins:          request.CopilotSelectedPlugins.Pointer(),
		Dynamic:                         request.Dynamic,
	}
}

// UpdateProfileRequestFromDTO is the single transport-to-domain conversion
// for partial profile updates. Pointer fields preserve omission and explicit
// empty values all the way to the controller.
func UpdateProfileRequestFromDTO(request dto.ProfileUpdateRequest) UpdateProfileRequest {
	return UpdateProfileRequest{
		ID:                              request.ID,
		Name:                            request.Name,
		ExecutionGrade:                  request.ExecutionGrade,
		Model:                           request.Model,
		FallbackModel:                   request.FallbackModel,
		AutoFallback:                    request.AutoFallback,
		RequireExactModel:               request.RequireExactModel,
		Mode:                            request.Mode,
		ConfigOptions:                   request.ConfigOptions,
		AllowIndexing:                   request.AllowIndexing,
		AutoApprove:                     request.AutoApprove,
		CLIPassthrough:                  request.CLIPassthrough,
		Enabled:                         request.Enabled,
		CLIFlags:                        request.CLIFlags,
		EnvVars:                         request.EnvVars,
		RemovedWorkspaceSecretSlotIDs:   request.RemovedWorkspaceSecretSlotIDs,
		CommandPrefix:                   request.CommandPrefix,
		CommandOverride:                 request.CommandOverride,
		ProviderKind:                    request.ProviderKind,
		ProviderBaseURL:                 request.ProviderBaseURL,
		ProviderAPIKeySecretID:          request.ProviderAPIKeySecretID,
		ProviderAPIKeyWorkspaceSlotID:   request.ProviderAPIKeyWorkspaceSlotID,
		ProviderAPIKeyWorkspaceProvided: request.ProviderAPIKeyWorkspaceProvided,
		CursorMCPAuthEnabled:            request.CursorMCPAuthEnabled,
		CursorPluginsMCPEnabled:         request.CursorPluginsMCPEnabled,
		MCPSelectionMode:                request.MCPSelectionMode,
		MCPSelectedServers:              request.MCPSelectedServers,
		CopilotSelectedPlugins:          request.CopilotSelectedPlugins.Pointer(),
		Dynamic:                         request.Dynamic,
		Force:                           request.Force,
	}
}
