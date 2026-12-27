package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	agentdto "github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/securityutil"
	"github.com/kandev/kandev/internal/externalagent/apiv1"
	externalmcp "github.com/kandev/kandev/internal/externalagent/mcp"
	externalprofiles "github.com/kandev/kandev/internal/externalagent/profiles"
	externalsessions "github.com/kandev/kandev/internal/externalagent/sessions"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskrepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/service"
)

// externalAgentAgentLister lists the configured agent catalog without exposing
// workspace-scoped profiles.
type ExternalAgentAgentLister interface {
	ListAgents(ctx context.Context) (*agentdto.ListAgentsResponse, error)
}

// ExternalAgentProject is the narrow Office project projection this surface
// publishes. It keeps the task package independent of Office's model.
type ExternalAgentProject struct {
	ID   string
	Name string
}

// ExternalAgentProjectLister lists Office projects for one workspace.
type ExternalAgentProjectLister interface {
	ListProjectsForExternalAgent(ctx context.Context, workspaceID string) ([]ExternalAgentProject, error)
}

// SetExternalAgentDependencies installs the catalog readers the external API
// projects. Both are optional: a missing reader yields an empty list.
func (h *TaskHandlers) SetExternalAgentDependencies(
	agents ExternalAgentAgentLister, projects ExternalAgentProjectLister,
) {
	h.externalAgents = agents
	h.externalProjects = projects
}

// SetExternalManagementSessionService wires session and clarification
// operations for the bearer-only external agent API.
func (h *TaskHandlers) SetExternalManagementSessionService(svc *externalsessions.Service) {
	h.externalSessions = svc
}

// SetExternalManagementResources wires workspace and workflow operations for
// the bearer-only external agent API.
func (h *TaskHandlers) SetExternalManagementResources(resources *ExternalManagementResources) {
	h.externalManagement = resources
}

// SetExternalManagementProfileService wires global and workspace-owned agent
// profile operations for the bearer-only external API.
func (h *TaskHandlers) SetExternalManagementProfileService(svc *externalprofiles.Service) {
	h.externalProfiles = svc
}

// SetExternalMCPManagementService installs the shared native MCP catalog and
// typed selection services used for external workspace MCP operations.
func (h *TaskHandlers) SetExternalMCPManagementService(svc *externalmcp.Service) {
	h.externalMCP = svc
}

const (
	externalTokenIDKey     = "external_agent_token_id"
	externalWorkspaceIDKey = "external_agent_workspace_id"
	externalCreateKey      = "external_agent_create_surface"
)

func isExternalCreateSurface(c *gin.Context) bool {
	return c.GetBool(externalCreateKey)
}

func (h *TaskHandlers) externalBinding(c *gin.Context) (authn.Identity, authn.ExternalAgentBinding, bool) {
	identity, ok := authn.FromGin(c)
	if !ok || !identity.CanUseExternalAgentCredentials() {
		writeExternalError(c, http.StatusUnauthorized, "authentication required")
		return authn.Identity{}, authn.ExternalAgentBinding{}, false
	}
	binding, ok := authn.ExternalAgentFromGin(c)
	validScope := binding.WorkspaceMode == "selected" && len(binding.WorkspaceIDs) > 0 ||
		binding.WorkspaceMode == "all_accessible" && len(binding.WorkspaceIDs) == 0
	if !ok || !validScope || binding.Access == "" {
		writeExternalError(c, http.StatusUnauthorized, "authentication required")
		return authn.Identity{}, authn.ExternalAgentBinding{}, false
	}
	c.Set(externalTokenIDKey, binding.TokenID)
	if binding.WorkspaceID != "" {
		c.Set(externalWorkspaceIDKey, binding.WorkspaceID)
	}
	return identity, binding, true
}

// requireExternalWorkspace binds the route workspace to the token and applies
// the caller's current workspace read scope.
func (h *TaskHandlers) requireExternalWorkspace(
	c *gin.Context, workspaceID string, binding authn.ExternalAgentBinding,
) bool {
	if !binding.AllowsWorkspace(workspaceID) {
		writeExternalError(c, http.StatusNotFound, "workspace not found")
		return false
	}
	if err := h.service.AuthorizeWorkspaceScope(c.Request.Context(), workspaceID, authz.ScopeWorkspaceRead); err != nil {
		h.writeExternalServiceError(c, err)
		return false
	}
	return true
}

func writeExternalError(c *gin.Context, status int, message string) {
	c.JSON(status, apiv1.Error{Error: message})
}

func writeExternalErrorWithCode(c *gin.Context, status int, message, code string) {
	c.JSON(status, apiv1.Error{Error: message, Code: &code})
}

func (h *TaskHandlers) externalScopeAvailable(c *gin.Context, workspaceID string, scope authz.Scope) (bool, error) {
	err := h.service.AuthorizeWorkspaceScope(c.Request.Context(), workspaceID, scope)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, service.ErrWorkspaceAccessLookupUnavailable) {
		return false, err
	}
	if errors.Is(err, repoerrors.ErrWorkspaceNotFound) || service.IsForbidden(err) {
		return false, nil
	}
	return false, err
}

func (h *TaskHandlers) writeExternalServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrExternalIDInvalid),
		errors.Is(err, service.ErrInvalidExternalLaunchProfile):
		writeExternalError(c, http.StatusBadRequest, err.Error())
	case errors.Is(err, service.ErrProjectNotFound), errors.Is(err, service.ErrProjectWorkspaceMismatch):
		writeExternalError(c, http.StatusNotFound, "project not found")
	case errors.Is(err, service.ErrProjectWorkspaceReaderUnavailable), errors.Is(err, service.ErrProjectWorkspaceLookupUnavailable):
		writeExternalError(c, http.StatusServiceUnavailable, "project membership lookup is unavailable")
	case errors.Is(err, repoerrors.ErrProjectMembershipChanged):
		writeExternalError(c, http.StatusConflict, "project membership changed during task creation")
	case errors.Is(err, service.ErrWorkspaceAccessLookupUnavailable):
		writeExternalErrorWithCode(c, http.StatusServiceUnavailable,
			"workspace membership lookup is unavailable", authn.AuthUnavailableCode)
	case errors.Is(err, repoerrors.ErrWorkspaceNotFound):
		writeExternalError(c, http.StatusNotFound, "workspace not found")
	case errors.Is(err, taskrepo.ErrTaskNotFound):
		writeExternalError(c, http.StatusNotFound, "task not found")
	case service.IsForbidden(err):
		writeExternalError(c, http.StatusForbidden, "insufficient permissions for this action")
	default:
		h.logger.Error("external agent request failed",
			zap.Error(securityutil.SanitizeError(err)),
			zap.String("token_id", c.GetString(externalTokenIDKey)),
			zap.String("workspace_id", c.GetString(externalWorkspaceIDKey)))
		writeExternalError(c, http.StatusInternalServerError, "internal error")
	}
}
