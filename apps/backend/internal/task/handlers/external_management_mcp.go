package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/securityutil"
	"github.com/kandev/kandev/internal/externalagent/apiv1"
	externalmcp "github.com/kandev/kandev/internal/externalagent/mcp"
	"github.com/kandev/kandev/internal/secrets"
)

func (h *TaskHandlers) ListMCPServers(c *gin.Context, workspaceID apiv1.WorkspaceId) {
	caller, ok := h.externalMCPCaller(c)
	if !ok {
		return
	}
	servers, err := h.externalMCP.ListServers(c.Request.Context(), caller, workspaceID)
	if err != nil {
		h.writeExternalMCPError(c, err)
		return
	}
	projected := make([]apiv1.MCPServer, 0, len(servers))
	for _, server := range servers {
		if server != nil {
			projected = append(projected, externalManagedMCPServer(server))
		}
	}
	c.JSON(http.StatusOK, apiv1.MCPServersResponse{Servers: projected})
}

func (h *TaskHandlers) GetMCPServer(
	c *gin.Context, workspaceID apiv1.WorkspaceId, serverID apiv1.ServerId,
) {
	caller, ok := h.externalMCPCaller(c)
	if !ok {
		return
	}
	server, err := h.externalMCP.GetServer(c.Request.Context(), caller, workspaceID, serverID)
	if err != nil {
		h.writeExternalMCPError(c, err)
		return
	}
	c.JSON(http.StatusOK, externalManagedMCPServer(server))
}

func (h *TaskHandlers) CreateMCPServer(c *gin.Context, workspaceID apiv1.WorkspaceId) {
	caller, ok := h.externalMCPCaller(c)
	if !ok {
		return
	}
	var body apiv1.CreateMCPServerRequest
	fields, ok := decodeExternalManagementBody(c, &body)
	if !ok || !rejectExternalNullFields(c, fields) {
		return
	}
	connection := apiv1.MCPServerConnection{}
	if body.Connection != nil {
		connection = *body.Connection
	}
	created, err := h.externalMCP.CreateServer(c.Request.Context(), caller, workspaceID,
		externalmcp.CreateServerRequest{
			RuntimeName: body.RuntimeName, DisplayName: body.DisplayName,
			Description: externalStringValue(body.Description), Enabled: body.Enabled,
			ExecutionMode:  mcpconfig.ExecutionMode(body.ExecutionMode),
			Transport:      mcpconfig.ServerType(body.Transport),
			Connection:     externalMCPConnection(connection),
			SecretBindings: externalMCPSecretBindings(body.SecretBindings),
		})
	if err != nil {
		h.writeExternalMCPError(c, err)
		return
	}
	h.logExternalResourceMutation(caller.Identity, caller.Binding, workspaceID, created.ID, "createMCPServer")
	c.JSON(http.StatusCreated, externalManagedMCPServer(created))
}

func (h *TaskHandlers) UpdateMCPServer(
	c *gin.Context, workspaceID apiv1.WorkspaceId, serverID apiv1.ServerId,
) {
	caller, ok := h.externalMCPCaller(c)
	if !ok {
		return
	}
	var body apiv1.UpdateMCPServerRequest
	fields, ok := decodeExternalManagementBody(c, &body)
	if !ok || !rejectExternalNullFields(c, fields) {
		return
	}
	request := externalmcp.UpdateServerRequest{
		ExpectedRevision: body.ExpectedRevision, RuntimeName: body.RuntimeName,
		DisplayName: body.DisplayName, Description: body.Description, Enabled: body.Enabled,
		SecretBindings: externalMCPOptionalSecretBindings(body.SecretBindings),
	}
	if body.ExecutionMode != nil {
		mode := mcpconfig.ExecutionMode(*body.ExecutionMode)
		request.ExecutionMode = &mode
	}
	if body.Transport != nil {
		transport := mcpconfig.ServerType(*body.Transport)
		request.Transport = &transport
	}
	if body.Connection != nil {
		connection := externalMCPConnection(*body.Connection)
		request.Connection = &connection
	}
	updated, err := h.externalMCP.UpdateServer(
		c.Request.Context(), caller, workspaceID, serverID, request,
	)
	if err != nil {
		h.writeExternalMCPError(c, err)
		return
	}
	h.logExternalResourceMutation(caller.Identity, caller.Binding, workspaceID, updated.ID, "updateMCPServer")
	c.JSON(http.StatusOK, externalManagedMCPServer(updated))
}

func (h *TaskHandlers) GetAgentProfileMCPSelections(
	c *gin.Context, workspaceID apiv1.WorkspaceId, profileID apiv1.ProfileId,
) {
	caller, ok := h.externalMCPCaller(c)
	if !ok {
		return
	}
	ids, err := h.externalMCP.GetProfileSelections(
		c.Request.Context(), caller, workspaceID, profileID,
	)
	if err != nil {
		h.writeExternalMCPError(c, err)
		return
	}
	c.JSON(http.StatusOK, apiv1.MCPProfileSelections{
		WorkspaceId: workspaceID, ProfileId: profileID, DefinitionIds: ids,
	})
}

func (h *TaskHandlers) ReplaceAgentProfileMCPSelections(
	c *gin.Context, workspaceID apiv1.WorkspaceId, profileID apiv1.ProfileId,
) {
	caller, ok := h.externalMCPCaller(c)
	if !ok {
		return
	}
	var body apiv1.ReplaceMCPProfileSelectionsRequest
	fields, ok := decodeExternalManagementBody(c, &body)
	if !ok || !rejectExternalNullFields(c, fields) {
		return
	}
	expectedRaw, hasExpected := fields["expected_definition_ids"]
	if !hasExpected || isJSONNull(expectedRaw) {
		writeExternalError(c, http.StatusBadRequest, "expected_definition_ids is required")
		return
	}
	definitionRaw, hasDefinitions := fields["definition_ids"]
	if !hasDefinitions || isJSONNull(definitionRaw) {
		writeExternalError(c, http.StatusBadRequest, "definition_ids is required")
		return
	}
	if !validateExternalSelectionIDs(c, expectedRaw) ||
		!validateExternalSelectionIDs(c, definitionRaw) {
		return
	}
	expected := body.ExpectedDefinitionIds
	if expected == nil {
		expected = []string{}
	}
	definitionIDs := body.DefinitionIds
	if definitionIDs == nil {
		definitionIDs = []string{}
	}
	ids, err := h.externalMCP.ReplaceProfileSelections(
		c.Request.Context(), caller, workspaceID, profileID, expected, definitionIDs,
	)
	if err != nil {
		h.writeExternalMCPError(c, err)
		return
	}
	h.logExternalResourceMutation(
		caller.Identity, caller.Binding, workspaceID, profileID, "replaceAgentProfileMCPSelections",
	)
	c.JSON(http.StatusOK, apiv1.MCPProfileSelections{
		WorkspaceId: workspaceID, ProfileId: profileID, DefinitionIds: ids,
	})
}

func (h *TaskHandlers) externalMCPCaller(c *gin.Context) (externalmcp.Caller, bool) {
	identity, binding, ok := h.externalBinding(c)
	if !ok {
		return externalmcp.Caller{}, false
	}
	if h.externalMCP == nil {
		writeExternalErrorWithCode(c, http.StatusServiceUnavailable,
			"workspace MCP management is unavailable", authn.AuthUnavailableCode)
		return externalmcp.Caller{}, false
	}
	return externalmcp.Caller{Identity: identity, Binding: binding}, true
}

func (h *TaskHandlers) writeExternalMCPError(c *gin.Context, err error) {
	var revisionConflict *mcpconfig.MCPRevisionConflictError
	switch {
	case errors.Is(err, externalmcp.ErrUnauthorized):
		writeExternalError(c, http.StatusUnauthorized, "authentication required")
	case errors.Is(err, externalmcp.ErrForbidden):
		writeExternalError(c, http.StatusForbidden, "insufficient permissions for this action")
	case errors.Is(err, externalmcp.ErrUnavailable):
		writeExternalErrorWithCode(c, http.StatusServiceUnavailable,
			"workspace MCP management is unavailable", authn.AuthUnavailableCode)
	case errors.Is(err, externalmcp.ErrInvalidInput),
		errors.Is(err, mcpconfig.ErrMCPInvalidDefinition),
		errors.Is(err, mcpconfig.ErrMCPRuntimeNameReserved),
		errors.Is(err, mcpconfig.ErrMCPDeleteConfirmation),
		errors.Is(err, secrets.ErrNotFound),
		errors.Is(err, secrets.ErrSecretValidation),
		errors.Is(err, secrets.ErrWorkspaceAccessDenied):
		writeExternalError(c, http.StatusBadRequest, "MCP configuration is invalid")
	case errors.Is(err, externalmcp.ErrConnectionUnavailable):
		writeExternalErrorWithCode(c, http.StatusConflict,
			"MCP connection has hidden settings that cannot be replaced externally",
			"mcp_connection_unavailable")
	case errors.Is(err, externalmcp.ErrBindingsUnavailable):
		writeExternalErrorWithCode(c, http.StatusConflict,
			"MCP secret bindings contain hidden references that cannot be replaced externally",
			"mcp_secret_bindings_unavailable")
	case errors.As(err, &revisionConflict), errors.Is(err, mcpconfig.ErrMCPRevisionConflict):
		writeExternalErrorWithCode(c, http.StatusConflict,
			"MCP definition changed since it was read", "mcp_revision_conflict")
	case errors.Is(err, mcpconfig.ErrMCPRuntimeNameConflict):
		writeExternalErrorWithCode(c, http.StatusConflict,
			"MCP runtime name already exists", "mcp_runtime_name_conflict")
	case errors.Is(err, mcpconfig.ErrMCPSelectionConflict):
		writeExternalErrorWithCode(c, http.StatusConflict,
			"MCP selections changed", "mcp_selection_conflict")
	case errors.Is(err, secrets.ErrOrgSecretNotPermitted),
		errors.Is(err, secrets.ErrSharedSecretNotPermitted),
		errors.Is(err, mcpconfig.ErrMCPManagementAccess):
		writeExternalError(c, http.StatusForbidden, "insufficient permissions for this action")
	case errors.Is(err, externalmcp.ErrNotFound),
		errors.Is(err, mcpconfig.ErrMCPServerDefinitionNotFound),
		errors.Is(err, mcpconfig.ErrMCPWorkspaceAccess),
		errors.Is(err, mcpconfig.ErrMCPSelectionOwnerAccess):
		writeExternalError(c, http.StatusNotFound, "MCP configuration not found")
	default:
		h.logger.Error("external MCP management request failed",
			zap.String("token_id", c.GetString(externalTokenIDKey)),
			zap.Error(securityutil.SanitizeError(err)))
		writeExternalError(c, http.StatusInternalServerError, "internal error")
	}
}

func externalManagedMCPServer(server *externalmcp.Definition) apiv1.MCPServer {
	projected := apiv1.MCPServer{
		Id: server.ID, WorkspaceId: server.WorkspaceID,
		RuntimeName: server.RuntimeName, DisplayName: server.DisplayName,
		Description:   externalOptionalString(server.Description),
		Enabled:       server.Enabled,
		ExecutionMode: apiv1.MCPServerExecutionMode(server.ExecutionMode),
		Transport:     apiv1.MCPServerTransport(server.Transport),
		Connection:    externalManagedMCPConnection(server.Configuration),
		Revision:      server.Revision,
	}
	if len(server.Unavailable) > 0 {
		unavailable := append([]string{}, server.Unavailable...)
		projected.Unavailable = &unavailable
	}
	if server.TeamManaged {
		teamManaged := true
		projected.TeamManaged = &teamManaged
	}
	if server.CanManage {
		canManage := true
		projected.CanManage = &canManage
	}
	if len(server.SecretBindings) > 0 {
		bindings := make([]apiv1.MCPServerSecretBinding, 0, len(server.SecretBindings))
		for _, binding := range server.SecretBindings {
			bindings = append(bindings, apiv1.MCPServerSecretBinding{
				InputName: binding.InputName, SecretId: binding.SecretID,
			})
		}
		projected.SecretBindings = &bindings
	}
	if !server.CreatedAt.IsZero() {
		createdAt := server.CreatedAt
		projected.CreatedAt = &createdAt
	}
	if !server.UpdatedAt.IsZero() {
		updatedAt := server.UpdatedAt
		projected.UpdatedAt = &updatedAt
	}
	return projected
}

func externalManagedMCPConnection(configuration mcpconfig.MCPServerConfiguration) apiv1.MCPServerConnection {
	return apiv1.MCPServerConnection{
		Command:                 externalOptionalString(configuration.Command),
		Args:                    externalOptionalStrings(configuration.Args),
		Url:                     externalOptionalString(configuration.URL),
		PackageType:             externalOptionalString(configuration.PackageType),
		PackageName:             externalOptionalString(configuration.PackageName),
		PackageVersion:          externalOptionalString(configuration.PackageVersion),
		PackageRegistry:         externalOptionalString(configuration.PackageRegistry),
		PackageExecutable:       externalOptionalString(configuration.PackageExecutable),
		PackageRuntimeArguments: externalOptionalStrings(configuration.PackageRuntimeArguments),
		PackageArguments:        externalOptionalStrings(configuration.PackageArguments),
	}
}

func externalMCPConnection(connection apiv1.MCPServerConnection) mcpconfig.MCPServerConfiguration {
	return mcpconfig.MCPServerConfiguration{
		Command:                 externalStringValue(connection.Command),
		Args:                    externalStringSlice(connection.Args),
		URL:                     externalStringValue(connection.Url),
		PackageType:             externalStringValue(connection.PackageType),
		PackageName:             externalStringValue(connection.PackageName),
		PackageVersion:          externalStringValue(connection.PackageVersion),
		PackageRegistry:         externalStringValue(connection.PackageRegistry),
		PackageExecutable:       externalStringValue(connection.PackageExecutable),
		PackageRuntimeArguments: externalStringSlice(connection.PackageRuntimeArguments),
		PackageArguments:        externalStringSlice(connection.PackageArguments),
	}
}

func externalMCPSecretBindings(bindings *[]apiv1.MCPServerSecretBinding) []mcpconfig.MCPSecretBinding {
	if bindings == nil {
		return nil
	}
	result := make([]mcpconfig.MCPSecretBinding, 0, len(*bindings))
	for _, binding := range *bindings {
		result = append(result, mcpconfig.MCPSecretBinding{
			InputName: binding.InputName, SecretID: binding.SecretId,
		})
	}
	return result
}

func externalMCPOptionalSecretBindings(
	bindings *[]apiv1.MCPServerSecretBinding,
) *[]mcpconfig.MCPSecretBinding {
	if bindings == nil {
		return nil
	}
	converted := externalMCPSecretBindings(bindings)
	return &converted
}

func externalOptionalStrings(values []string) *[]string {
	if values == nil {
		return nil
	}
	copied := append([]string{}, values...)
	return &copied
}

func externalStringSlice(values *[]string) []string {
	if values == nil {
		return nil
	}
	return append([]string{}, (*values)...)
}

func isJSONNull(raw json.RawMessage) bool {
	return len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

// validateExternalSelectionIDs rejects null, non-string, and blank members
// before decoded []string blanks can turn an intended replacement into a clear.
func validateExternalSelectionIDs(c *gin.Context, raw json.RawMessage) bool {
	var entries []json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil || entries == nil {
		writeExternalError(c, http.StatusBadRequest, "selection IDs must be an array")
		return false
	}
	for _, entry := range entries {
		var id string
		if isJSONNull(entry) || json.Unmarshal(entry, &id) != nil || id == "" {
			writeExternalError(c, http.StatusBadRequest, "selection IDs must be non-empty strings")
			return false
		}
	}
	return true
}
