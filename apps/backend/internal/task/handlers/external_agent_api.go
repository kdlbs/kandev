package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	agentdto "github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/externalagent/apiv1"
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

func (h *TaskHandlers) externalBinding(c *gin.Context) (authn.Identity, authn.ExternalAgentBinding, bool) {
	identity, ok := authn.FromGin(c)
	if !ok || identity.Synthetic {
		writeExternalError(c, http.StatusUnauthorized, "authentication required")
		return authn.Identity{}, authn.ExternalAgentBinding{}, false
	}
	binding, ok := authn.ExternalAgentFromGin(c)
	if !ok || binding.WorkspaceID == "" {
		writeExternalError(c, http.StatusUnauthorized, "authentication required")
		return authn.Identity{}, authn.ExternalAgentBinding{}, false
	}
	return identity, binding, true
}

// requireExternalWorkspace binds the route workspace to the token and applies
// the caller's current workspace read scope.
func (h *TaskHandlers) requireExternalWorkspace(
	c *gin.Context, workspaceID string, binding authn.ExternalAgentBinding,
) bool {
	if workspaceID == "" || workspaceID != binding.WorkspaceID {
		writeExternalError(c, http.StatusNotFound, "workspace not found")
		return false
	}
	if err := h.service.AuthorizeWorkspaceScope(c.Request.Context(), workspaceID, authz.ScopeWorkspaceRead); err != nil {
		writeExternalServiceError(c, err)
		return false
	}
	return true
}

func writeExternalError(c *gin.Context, status int, message string) {
	c.JSON(status, apiv1.Error{Error: message})
}

func writeExternalServiceError(c *gin.Context, err error) {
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
	case errors.Is(err, repoerrors.ErrWorkspaceNotFound):
		writeExternalError(c, http.StatusNotFound, "workspace not found")
	case errors.Is(err, taskrepo.ErrTaskNotFound):
		writeExternalError(c, http.StatusNotFound, "task not found")
	case service.IsForbidden(err):
		writeExternalError(c, http.StatusForbidden, "insufficient permissions for this action")
	default:
		writeExternalError(c, http.StatusInternalServerError, "internal error")
	}
}
