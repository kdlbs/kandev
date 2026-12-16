package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	settingscontroller "github.com/kandev/kandev/internal/agent/settings/controller"
	settingsdto "github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/externalagent/apiv1"
	externalprofiles "github.com/kandev/kandev/internal/externalagent/profiles"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
)

func (h *TaskHandlers) ListAgents(c *gin.Context) {
	caller, ok := h.externalProfileCaller(c)
	if !ok {
		return
	}
	agents, err := h.externalProfiles.ListAgents(c.Request.Context(), caller)
	if err != nil {
		h.writeExternalProfileError(c, err)
		return
	}
	response := apiv1.ManagedAgentsResponse{Agents: make([]apiv1.ManagedAgent, 0, len(agents))}
	for _, agent := range agents {
		projected := apiv1.ManagedAgent{Id: agent.ID, Name: agent.Name, Profiles: make([]apiv1.ManagedAgentProfile, 0, len(agent.Profiles))}
		for _, profile := range agent.Profiles {
			projected.Profiles = append(projected.Profiles, externalManagedProfile(profile))
		}
		response.Agents = append(response.Agents, projected)
	}
	c.JSON(http.StatusOK, response)
}

func (h *TaskHandlers) ListAgentProfiles(
	c *gin.Context, agentID apiv1.AgentId, params apiv1.ListAgentProfilesParams,
) {
	caller, ok := h.externalProfileCaller(c)
	if !ok {
		return
	}
	includeExecution := params.IncludeExecution != nil && *params.IncludeExecution
	profiles, err := h.externalProfiles.ListProfiles(
		c.Request.Context(), caller, agentID, includeExecution,
	)
	if err != nil {
		h.writeExternalProfileError(c, err)
		return
	}
	c.JSON(http.StatusOK, apiv1.AgentProfilesResponse{Profiles: externalManagedProfiles(profiles)})
}

func (h *TaskHandlers) CreateAgentProfile(c *gin.Context, agentID apiv1.AgentId) {
	caller, ok := h.externalProfileCaller(c)
	if !ok {
		return
	}
	var body apiv1.CreateAgentProfileRequest
	fields, ok := decodeExternalManagementBody(c, &body)
	if !ok || !rejectExternalNullFields(c, fields) ||
		!validateExternalProfileEnvVars(c, fields["env_vars"]) {
		return
	}
	created, err := h.externalProfiles.CreateProfile(c.Request.Context(), caller, agentID,
		externalprofiles.CreateRequest{
			Native:         externalCreateProfileRequest(agentID, body),
			SuppliedFields: externalProfileFieldSet(fields),
		})
	if err != nil {
		h.writeExternalProfileError(c, err)
		return
	}
	h.logExternalProfileMutation(caller.Identity, caller.Binding, "createAgentProfile", agentID, created.ID, "", "created")
	c.JSON(http.StatusCreated, apiv1.AgentProfileResponse{Profile: externalManagedProfile(*created)})
}

func (h *TaskHandlers) UpdateAgentProfile(
	c *gin.Context,
	agentID apiv1.AgentId,
	profileID apiv1.ProfileId,
) {
	caller, ok := h.externalProfileCaller(c)
	if !ok {
		return
	}
	profile, ok := h.updateExternalAgentProfile(c, caller, agentID, profileID, "")
	if !ok {
		return
	}
	h.logExternalProfileMutation(caller.Identity, caller.Binding, "updateAgentProfile", agentID, profile.ID, "", "updated")
	c.JSON(http.StatusOK, apiv1.AgentProfileResponse{Profile: externalManagedProfile(profile)})
}

func (h *TaskHandlers) DeleteAgentProfile(c *gin.Context, agentID apiv1.AgentId, profileID apiv1.ProfileId) {
	caller, ok := h.externalProfileCaller(c)
	if !ok {
		return
	}
	profile, err := h.externalProfiles.DeleteProfile(c.Request.Context(), caller, agentID, profileID, "")
	if err != nil {
		h.writeExternalProfileError(c, err)
		return
	}
	h.logExternalProfileMutation(caller.Identity, caller.Binding, "deleteAgentProfile", agentID, profile.ID, "", "deleted")
	c.JSON(http.StatusOK, apiv1.AgentProfileResponse{Profile: externalManagedProfile(*profile)})
}

func (h *TaskHandlers) ListOfficeAgentProfiles(c *gin.Context, workspaceID apiv1.WorkspaceId) {
	caller, ok := h.externalProfileCaller(c)
	if !ok {
		return
	}
	profiles, err := h.externalProfiles.ListOfficeProfiles(c.Request.Context(), caller, workspaceID)
	if err != nil {
		h.writeExternalProfileError(c, err)
		return
	}
	c.JSON(http.StatusOK, apiv1.AgentProfilesResponse{Profiles: externalManagedProfiles(profiles)})
}

func (h *TaskHandlers) CreateOfficeAgentProfile(c *gin.Context, workspaceID apiv1.WorkspaceId) {
	caller, ok := h.externalProfileCaller(c)
	if !ok {
		return
	}
	var body apiv1.CreateOfficeAgentProfileRequest
	fields, ok := decodeExternalManagementBody(c, &body)
	if !ok {
		return
	}
	request := externalprofiles.CreateOfficeProfileRequest{
		Name: body.Name, Role: string(body.Role), SuppliedFields: externalProfileFieldSet(fields),
	}
	if body.Icon != nil {
		request.Icon = *body.Icon
	}
	if body.AgentProfileId != nil {
		request.AgentProfileID = *body.AgentProfileId
	}
	created, err := h.externalProfiles.CreateOfficeProfile(c.Request.Context(), caller, workspaceID, request)
	if err != nil {
		h.writeExternalProfileError(c, err)
		return
	}
	h.logExternalProfileMutation(caller.Identity, caller.Binding, "createOfficeAgentProfile", "", created.ID, workspaceID, "created")
	c.JSON(http.StatusCreated, apiv1.AgentProfileResponse{Profile: externalManagedProfile(*created)})
}

func (h *TaskHandlers) UpdateOfficeAgentProfile(
	c *gin.Context,
	workspaceID apiv1.WorkspaceId,
	agentID apiv1.AgentId,
	profileID apiv1.ProfileId,
) {
	caller, ok := h.externalProfileCaller(c)
	if !ok {
		return
	}
	profile, ok := h.updateExternalAgentProfile(c, caller, agentID, profileID, workspaceID)
	if !ok {
		return
	}
	h.logExternalProfileMutation(caller.Identity, caller.Binding, "updateOfficeAgentProfile", agentID, profile.ID, workspaceID, "updated")
	c.JSON(http.StatusOK, apiv1.AgentProfileResponse{Profile: externalManagedProfile(profile)})
}

func (h *TaskHandlers) DeleteOfficeAgentProfile(
	c *gin.Context,
	workspaceID apiv1.WorkspaceId,
	agentID apiv1.AgentId,
	profileID apiv1.ProfileId,
) {
	caller, ok := h.externalProfileCaller(c)
	if !ok {
		return
	}
	profile, err := h.externalProfiles.DeleteProfile(c.Request.Context(), caller, agentID, profileID, workspaceID)
	if err != nil {
		h.writeExternalProfileError(c, err)
		return
	}
	h.logExternalProfileMutation(caller.Identity, caller.Binding, "deleteOfficeAgentProfile", agentID, profile.ID, workspaceID, "deleted")
	c.JSON(http.StatusOK, apiv1.AgentProfileResponse{Profile: externalManagedProfile(*profile)})
}

func (h *TaskHandlers) updateExternalAgentProfile(
	c *gin.Context,
	caller externalprofiles.Caller,
	agentID, profileID, workspaceID string,
) (externalprofiles.Profile, bool) {
	var body apiv1.UpdateAgentProfileRequest
	fields, ok := decodeExternalManagementBody(c, &body)
	if !ok || !rejectExternalNullFields(c, fields) ||
		!validateExternalProfileEnvVars(c, fields["env_vars"]) {
		return externalprofiles.Profile{}, false
	}
	if len(fields) == 0 {
		writeExternalError(c, http.StatusBadRequest, "at least one profile field is required")
		return externalprofiles.Profile{}, false
	}
	updated, err := h.externalProfiles.UpdateProfile(c.Request.Context(), caller, agentID, profileID, workspaceID,
		externalprofiles.UpdateRequest{
			Native:         externalUpdateProfileRequest(profileID, body),
			SuppliedFields: externalProfileFieldSet(fields),
		})
	if err != nil {
		h.writeExternalProfileError(c, err)
		return externalprofiles.Profile{}, false
	}
	return *updated, true
}

func (h *TaskHandlers) externalProfileCaller(c *gin.Context) (externalprofiles.Caller, bool) {
	identity, binding, ok := h.externalBinding(c)
	if !ok {
		return externalprofiles.Caller{}, false
	}
	if h.externalProfiles == nil {
		writeExternalErrorWithCode(c, http.StatusServiceUnavailable,
			"agent profile management is unavailable", authn.AuthUnavailableCode)
		return externalprofiles.Caller{}, false
	}
	return externalprofiles.Caller{Identity: identity, Binding: binding}, true
}

func (h *TaskHandlers) writeExternalProfileError(c *gin.Context, err error) {
	response := externalProfileErrorResponseFor(err)
	if response.status == http.StatusInternalServerError {
		h.logger.Error("external agent profile request failed",
			zap.String("error_code", response.code),
			zap.String("token_id", c.GetString(externalTokenIDKey)),
		)
	}
	writeExternalErrorWithCode(c, response.status, response.message, response.code)
}

type externalProfileErrorResponse struct {
	status  int
	code    string
	message string
}

func externalProfileErrorResponseFor(err error) externalProfileErrorResponse {
	switch {
	case errors.Is(err, externalprofiles.ErrInvalidInput),
		errors.Is(err, externalprofiles.ErrOfficeProfileValidation), isExternalProfileValidationError(err):
		return externalProfileErrorResponse{http.StatusBadRequest, "profile_invalid", "profile change is invalid"}
	case errors.Is(err, externalprofiles.ErrUnauthorized):
		return externalProfileErrorResponse{http.StatusUnauthorized, "authentication_required", "authentication required"}
	case errors.Is(err, externalprofiles.ErrForbidden), service.IsForbidden(err):
		return externalProfileErrorResponse{http.StatusForbidden, "insufficient_permissions", "insufficient permissions for this action"}
	case errors.Is(err, externalprofiles.ErrNotFound),
		errors.Is(err, settingscontroller.ErrAgentNotFound),
		errors.Is(err, settingscontroller.ErrAgentProfileNotFound):
		return externalProfileErrorResponse{http.StatusNotFound, "profile_not_found", "profile not found"}
	case errors.Is(err, externalprofiles.ErrUnavailable):
		return externalProfileErrorResponse{http.StatusServiceUnavailable, "profile_management_unavailable", "profile management is unavailable"}
	case isExternalProfileInUse(err):
		return externalProfileErrorResponse{http.StatusConflict, "profile_in_use", "profile is still in use"}
	case isExternalProfileConflict(err):
		return externalProfileErrorResponse{http.StatusConflict, "profile_conflict", "profile cannot be changed in its current state"}
	default:
		return externalProfileErrorResponse{http.StatusInternalServerError, "internal_error", "internal error"}
	}
}

func isExternalProfileInUse(err error) bool {
	var detail *settingscontroller.ErrProfileInUseDetail
	return errors.As(err, &detail)
}

func isExternalProfileConflict(err error) bool {
	return errors.Is(err, models.ErrProfileCredentialSourcesChanged) ||
		errors.Is(err, settingscontroller.ErrDynamicProfileVersionConflict) ||
		errors.Is(err, settingscontroller.ErrDynamicAgentRoutingDisabled) ||
		errors.Is(err, settingscontroller.ErrAgentFeatureDisabled) ||
		errors.Is(err, externalprofiles.ErrOfficeProfileConflict)
}

func isExternalProfileValidationError(err error) bool {
	for _, candidate := range externalProfileValidationErrors {
		if errors.Is(err, candidate) {
			return true
		}
	}
	return false
}

var externalProfileValidationErrors = []error{
	settingscontroller.ErrInvalidProfileEnvVars,
	settingscontroller.ErrInvalidCommandPrefix,
	settingscontroller.ErrInvalidProviderConfig,
	settingscontroller.ErrInvalidDevinPermissionIntent,
	settingscontroller.ErrRequireExactModelNeedsModel,
	settingscontroller.ErrRequireExactModelUnsupported,
	settingscontroller.ErrDynamicProfileCandidatesRequired,
	settingscontroller.ErrDynamicProfilePositions,
	settingscontroller.ErrDynamicProfileRule,
	settingscontroller.ErrDynamicProfileCandidate,
}

func (h *TaskHandlers) logExternalProfileMutation(
	identity authn.Identity,
	binding authn.ExternalAgentBinding,
	operation, agentID, profileID, workspaceID, result string,
) {
	h.logger.Info("external_agent.profile_management",
		zap.String("token_id", binding.TokenID),
		zap.String("user_id", identity.UserID),
		zap.String("operation", operation),
		zap.String("agent_id", agentID),
		zap.String("profile_id", profileID),
		zap.String("workspace_id", workspaceID),
		zap.String("result", result),
	)
}

func externalProfileFieldSet(fields map[string]json.RawMessage) externalprofiles.FieldSet {
	result := make(externalprofiles.FieldSet, len(fields))
	for field := range fields {
		result[field] = struct{}{}
	}
	return result
}

func externalCreateProfileRequest(agentID string, request apiv1.CreateAgentProfileRequest) settingscontroller.CreateProfileRequest {
	result := settingscontroller.CreateProfileRequest{AgentID: agentID, Name: request.Name}
	setString(&result.Model, request.Model)
	setString(&result.FallbackModel, request.FallbackModel)
	setString(&result.ExecutionGrade, request.ExecutionGrade)
	setString(&result.Mode, request.Mode)
	setString(&result.CommandPrefix, request.CommandPrefix)
	setString(&result.ProviderKind, request.ProviderKind)
	setString(&result.ProviderBaseURL, request.ProviderBaseUrl)
	setString(&result.ProviderAPIKeySecretID, request.ProviderApiKeySecretId)
	setString(&result.ProviderAPIKeyWorkspaceSlotID, request.ProviderApiKeyWorkspaceSlotId)
	if request.ProviderApiKeyWorkspaceProvided != nil {
		value := *request.ProviderApiKeyWorkspaceProvided
		result.ProviderAPIKeyWorkspaceProvided = &value
	}
	if request.EnvVars != nil {
		result.EnvVars = externalProfileEnvVars(*request.EnvVars)
	}
	setBool(&result.AutoFallback, request.AutoFallback)
	setBool(&result.RequireExactModel, request.RequireExactModel)
	setBool(&result.AllowIndexing, request.AllowIndexing)
	setBool(&result.AutoApprove, request.AutoApprove)
	setBool(&result.CLIPassthrough, request.CliPassthrough)
	if request.ConfigOptions != nil {
		result.ConfigOptions = *request.ConfigOptions
	}
	if request.CliFlags != nil {
		result.CLIFlags = externalCLIFlags(*request.CliFlags)
	}
	result.CursorMCPAuthEnabled = request.CursorMcpAuthEnabled
	result.CursorPluginsMCPEnabled = request.CursorPluginsMcpEnabled
	result.MCPSelectionMode = request.McpSelectionMode
	if request.McpSelectedServers != nil {
		result.MCPSelectedServers = request.McpSelectedServers
	}
	result.CopilotSelectedPlugins = request.CopilotSelectedPlugins
	return result
}

func externalUpdateProfileRequest(profileID string, request apiv1.UpdateAgentProfileRequest) settingscontroller.UpdateProfileRequest {
	result := settingscontroller.UpdateProfileRequest{ID: profileID}
	result.ExecutionGrade = request.ExecutionGrade
	result.Name = request.Name
	result.Model = request.Model
	result.FallbackModel = request.FallbackModel
	result.AutoFallback = request.AutoFallback
	result.RequireExactModel = request.RequireExactModel
	result.Mode = request.Mode
	result.ConfigOptions = request.ConfigOptions
	result.AllowIndexing = request.AllowIndexing
	result.AutoApprove = request.AutoApprove
	result.CLIPassthrough = request.CliPassthrough
	result.Enabled = request.Enabled
	result.CommandPrefix = request.CommandPrefix
	result.ProviderKind = request.ProviderKind
	result.ProviderBaseURL = request.ProviderBaseUrl
	result.ProviderAPIKeySecretID = request.ProviderApiKeySecretId
	result.ProviderAPIKeyWorkspaceSlotID = request.ProviderApiKeyWorkspaceSlotId
	result.ProviderAPIKeyWorkspaceProvided = request.ProviderApiKeyWorkspaceProvided
	if request.EnvVars != nil {
		vars := externalProfileEnvVars(*request.EnvVars)
		result.EnvVars = &vars
	}
	if request.RemovedWorkspaceSecretSlotIds != nil {
		result.RemovedWorkspaceSecretSlotIDs = *request.RemovedWorkspaceSecretSlotIds
	}
	result.CursorMCPAuthEnabled = request.CursorMcpAuthEnabled
	result.CursorPluginsMCPEnabled = request.CursorPluginsMcpEnabled
	result.MCPSelectionMode = request.McpSelectionMode
	result.MCPSelectedServers = request.McpSelectedServers
	result.CopilotSelectedPlugins = request.CopilotSelectedPlugins
	if request.CliFlags != nil {
		flags := externalCLIFlags(*request.CliFlags)
		result.CLIFlags = &flags
	}
	return result
}

func externalCLIFlags(flags []apiv1.AgentProfileCLIFlag) []settingsdto.CLIFlagDTO {
	result := make([]settingsdto.CLIFlagDTO, len(flags))
	for i, flag := range flags {
		result[i] = settingsdto.CLIFlagDTO{Flag: flag.Flag, Enabled: flag.Enabled}
	}
	return result
}

// validateExternalProfileEnvVars checks raw nested members because struct
// decoding collapses a missing source, an explicit null, and an empty string.
func validateExternalProfileEnvVars(c *gin.Context, raw json.RawMessage) bool {
	if len(raw) == 0 {
		return true
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil || entries == nil {
		writeExternalError(c, http.StatusBadRequest, "env_vars must be an array")
		return false
	}
	for _, entry := range entries {
		if !validateExternalProfileEnvVar(c, entry) {
			return false
		}
	}
	return true
}

func validateExternalProfileEnvVar(c *gin.Context, entry json.RawMessage) bool {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(entry, &members); err != nil || members == nil {
		writeExternalError(c, http.StatusBadRequest, "env_vars entries must be objects")
		return false
	}
	for _, value := range members {
		if isJSONNull(value) {
			writeExternalError(c, http.StatusBadRequest, "env_vars entries must not contain null values")
			return false
		}
	}
	_, hasValue := members["value"]
	secretID := rawJSONString(members["secret_id"])
	slotID := rawJSONString(members["workspace_secret_slot_id"])
	workspaceProvided := rawJSONBool(members["workspace_provided"])
	if hasValue && (secretID != "" || workspaceProvided || slotID != "") {
		writeExternalError(c, http.StatusBadRequest, "env_vars entries must use one source")
		return false
	}
	if secretID != "" && (workspaceProvided || slotID != "") {
		writeExternalError(c, http.StatusBadRequest, "env_vars entries must use one source")
		return false
	}
	return true
}

func rawJSONString(raw json.RawMessage) string {
	var value string
	if len(raw) == 0 || json.Unmarshal(raw, &value) != nil {
		return ""
	}
	return value
}

func rawJSONBool(raw json.RawMessage) bool {
	var value bool
	if len(raw) == 0 || json.Unmarshal(raw, &value) != nil {
		return false
	}
	return value
}

func externalProfileEnvVars(vars []apiv1.AgentProfileEnvVar) []settingsdto.ProfileEnvVarDTO {
	result := make([]settingsdto.ProfileEnvVarDTO, len(vars))
	for i, entry := range vars {
		result[i] = settingsdto.ProfileEnvVarDTO{
			Key: entry.Key, Value: externalStringValue(entry.Value),
			SecretID:              externalStringValue(entry.SecretId),
			WorkspaceProvided:     entry.WorkspaceProvided,
			WorkspaceSecretSlotID: externalStringValue(entry.WorkspaceSecretSlotId),
		}
	}
	return result
}

func setString(target *string, value *string) {
	if value != nil {
		*target = *value
	}
}

func setBool(target *bool, value *bool) {
	if value != nil {
		*target = *value
	}
}

func externalManagedProfiles(profiles []externalprofiles.Profile) []apiv1.ManagedAgentProfile {
	result := make([]apiv1.ManagedAgentProfile, 0, len(profiles))
	for _, profile := range profiles {
		result = append(result, externalManagedProfile(profile))
	}
	return result
}

func externalManagedProfile(profile externalprofiles.Profile) apiv1.ManagedAgentProfile {
	result := apiv1.ManagedAgentProfile{
		Id: profile.ID, AgentId: profile.AgentID, Kind: profile.Kind, Name: profile.Name,
		Model: profile.Model, AutoFallback: profile.AutoFallback,
		RequireExactModel: profile.RequireExactModel, Enabled: profile.Enabled,
	}
	if profile.Role != "" {
		role := profile.Role
		result.Role = &role
	}
	if profile.AgentDisplayName != "" {
		displayName := profile.AgentDisplayName
		result.AgentDisplayName = &displayName
	}
	if profile.FallbackModel != "" {
		fallbackModel := profile.FallbackModel
		result.FallbackModel = &fallbackModel
	}
	if profile.WorkspaceID != "" {
		workspaceID := profile.WorkspaceID
		result.WorkspaceId = &workspaceID
	}
	if !profile.CreatedAt.IsZero() {
		createdAt := profile.CreatedAt
		result.CreatedAt = &createdAt
	}
	if !profile.UpdatedAt.IsZero() {
		updatedAt := profile.UpdatedAt
		result.UpdatedAt = &updatedAt
	}
	if profile.Execution != nil {
		result.Execution = externalManagedExecution(profile.Execution)
	}
	return result
}

func externalManagedExecution(execution *externalprofiles.Execution) *apiv1.ManagedAgentProfileExecution {
	if execution == nil {
		return nil
	}
	result := &apiv1.ManagedAgentProfileExecution{
		ExecutionGrade:                  externalOptionalString(execution.ExecutionGrade),
		Mode:                            externalOptionalString(execution.Mode),
		AllowIndexing:                   externalBoolPointer(execution.AllowIndexing),
		AutoApprove:                     externalBoolPointer(execution.AutoApprove),
		CliPassthrough:                  externalBoolPointer(execution.CLIPassthrough),
		CommandPrefix:                   externalOptionalString(execution.CommandPrefix),
		EnvVars:                         make([]apiv1.AgentProfileEnvVar, 0, len(execution.EnvVars)),
		ProviderKind:                    externalOptionalString(execution.ProviderKind),
		ProviderBaseUrl:                 externalOptionalString(execution.ProviderBaseURL),
		ProviderApiKeySecretId:          externalOptionalString(execution.ProviderAPIKeySecretID),
		ProviderApiKeyWorkspaceProvided: externalBoolPointer(execution.ProviderAPIKeyWorkspaceProvided),
		ProviderApiKeyWorkspaceSlotId:   externalOptionalString(execution.ProviderAPIKeyWorkspaceSlotID),
		CursorMcpAuthEnabled:            externalBoolPointer(execution.CursorMCPAuthEnabled),
		CursorPluginsMcpEnabled:         externalBoolPointer(execution.CursorPluginsMCPEnabled),
		McpSelectionMode:                externalOptionalString(execution.MCPSelectionMode),
		McpSelectedServers:              &execution.MCPSelectedServers,
		CopilotSelectedPlugins:          &execution.CopilotSelectedPlugins,
	}
	if len(execution.CLIFlags) > 0 {
		flags := make([]apiv1.AgentProfileCLIFlag, 0, len(execution.CLIFlags))
		for _, flag := range execution.CLIFlags {
			flags = append(flags, apiv1.AgentProfileCLIFlag{Flag: flag.Flag, Enabled: flag.Enabled})
		}
		result.CliFlags = &flags
	}
	for _, entry := range execution.EnvVars {
		projected := apiv1.AgentProfileEnvVar{
			Key: entry.Key, WorkspaceProvided: entry.WorkspaceProvided,
			SecretId:              externalOptionalString(entry.SecretID),
			WorkspaceSecretSlotId: externalOptionalString(entry.WorkspaceSecretSlotID),
		}
		if entry.Value != nil {
			value := *entry.Value
			projected.Value = &value
		}
		result.EnvVars = append(result.EnvVars, projected)
	}
	if len(execution.Unavailable) > 0 {
		unavailable := append([]string{}, execution.Unavailable...)
		result.Unavailable = &unavailable
	}
	return result
}

func externalStringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func externalBoolPointer(value bool) *bool {
	return &value
}
