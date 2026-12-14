package backendapp

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/auth"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/httpmw"
	"github.com/kdlbs/kandev/apps/backend/internal/externalagent/apiv1"
	officeprojects "github.com/kdlbs/kandev/apps/backend/internal/office/projects"
	taskhandlers "github.com/kdlbs/kandev/apps/backend/internal/task/handlers"
)

type externalAgentProjectAdapter struct {
	projects *officeprojects.ProjectService
}

func (a externalAgentProjectAdapter) ListProjectsForExternalAgent(
	ctx context.Context, workspaceID string,
) ([]taskhandlers.ExternalAgentProject, error) {
	projects, err := a.projects.ListProjectsWithCountsFromConfig(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	result := make([]taskhandlers.ExternalAgentProject, 0, len(projects))
	for _, project := range projects {
		if project == nil {
			continue
		}
		result = append(result, taskhandlers.ExternalAgentProject{ID: project.ID, Name: project.Name})
	}
	return result, nil
}

const externalAgentBaseURL = "/api/v1/external"

// registerExternalAgentAPI mounts the bearer-only external route group on the
// generated bindings. The group middleware is the only authenticator: the
// global cookie/PAT path is deliberately bypassed for this prefix.
func registerExternalAgentAPI(p routeParams, taskH *taskhandlers.TaskHandlers) {
	if p.authSvc == nil || taskH == nil {
		return
	}
	group := p.router.Group("", externalAgentAuthMiddleware(p.authSvc))
	apiv1.RegisterHandlersWithOptions(group, taskH, apiv1.GinServerOptions{
		BaseURL: externalAgentBaseURL,
		ErrorHandler: func(c *gin.Context, err error, statusCode int) {
			c.AbortWithStatusJSON(statusCode, apiv1.Error{Error: err.Error()})
		},
	})
	p.log.Info("Registered external agent HTTP API", zap.String("base_url", externalAgentBaseURL))
}

// externalAgentAuthMiddleware accepts only kandev_agent_ bearers. Disabled and
// setup instances answer 404 so the group does not exist before authentication
// is fully enabled.
func externalAgentAuthMiddleware(authSvc *auth.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if authSvc == nil || authSvc.Mode() != auth.ModeEnabled {
			c.AbortWithStatusJSON(http.StatusNotFound, apiv1.Error{Error: "not found"})
			return
		}
		bearer := httpmw.BearerToken(c.Request)
		if bearer == "" {
			c.Header("WWW-Authenticate", "Bearer")
			c.AbortWithStatusJSON(http.StatusUnauthorized, apiv1.Error{Error: "authentication required"})
			return
		}
		identity, binding, ok, err := authSvc.ResolveExternalAgentToken(c.Request.Context(), bearer)
		if err != nil {
			authn.AbortAuthenticationUnavailable(c)
			return
		}
		if !ok {
			c.Header("WWW-Authenticate", "Bearer")
			c.AbortWithStatusJSON(http.StatusUnauthorized, apiv1.Error{Error: "invalid external agent token"})
			return
		}
		authn.SetOnGin(c, identity)
		authn.SetExternalAgentOnGin(c, binding)
		c.Next()
	}
}
