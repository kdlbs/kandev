package backendapp

import (
	"context"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
)

func agentPermissionScopeEngine(h *officeScopeHarness, userID string, reached *string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(authn.WithIdentity(
			c.Request.Context(), authn.Identity{UserID: userID, Role: authn.RoleMember}))
		c.Next()
	})
	group := engine.Group("/api/v1/office")
	group.Use(officeWorkspaceScopeMiddleware(h.authSvc, h.taskSvc, h.officeRepo))
	group.POST("/workspaces/:wsId/agents", func(c *gin.Context) {
		*reached = c.FullPath()
		c.Status(http.StatusOK)
	})
	group.PATCH("/agents/:id", func(c *gin.Context) {
		*reached = c.FullPath()
		c.Status(http.StatusOK)
	})
	return engine
}

func TestOfficeAgentPermissionReplacementRequiresWorkspaceManage(t *testing.T) {
	h := newOfficeScopeHarness(t)
	workspaceID := h.workspaces[officeScopeUserA]
	if _, err := h.taskSvc.UpsertWorkspaceMember(
		authn.WithIdentity(context.Background(), authn.Identity{UserID: officeScopeUserA, Role: authn.RoleMember}),
		workspaceID, "viewer-user", "viewer",
	); err != nil {
		t.Fatalf("seed viewer membership: %v", err)
	}

	tests := []struct {
		name   string
		method string
		path   string
		body   string
		status int
	}{
		{
			name:   "viewer cannot create an agent with permissions",
			method: http.MethodPost,
			path:   "/api/v1/office/workspaces/" + workspaceID + "/agents",
			body:   `{"name":"new","role":"worker","permissions":"{}"}`,
			status: http.StatusForbidden,
		},
		{
			name:   "viewer cannot replace an agent permission map",
			method: http.MethodPatch,
			path:   "/api/v1/office/agents/agent-user-a",
			body:   `{"permissions":"{}"}`,
			status: http.StatusForbidden,
		},
		{
			name:   "viewer cannot replace permissions using alternate JSON casing",
			method: http.MethodPatch,
			path:   "/api/v1/office/agents/agent-user-a",
			body:   `{"Permissions":"{}"}`,
			status: http.StatusForbidden,
		},
		{
			name:   "viewer can make an unrelated agent update",
			method: http.MethodPatch,
			path:   "/api/v1/office/agents/agent-user-a",
			body:   `{"name":"renamed"}`,
			status: http.StatusOK,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var reached string
			engine := agentPermissionScopeEngine(h, "viewer-user", &reached)
			req := officeScopeCase{method: tc.method, body: tc.body}
			rec := officeScopeRequest(t, engine, req, tc.path)
			if rec.Code != tc.status {
				t.Fatalf("status = %d (%s), want %d", rec.Code, rec.Body.String(), tc.status)
			}
			if (tc.status == http.StatusOK) != (reached != "") {
				t.Fatalf("handler reached = %q, want status %d", reached, tc.status)
			}
		})
	}

	t.Run("workspace manager can replace the permission map", func(t *testing.T) {
		var reached string
		engine := agentPermissionScopeEngine(h, officeScopeUserA, &reached)
		req := officeScopeCase{method: http.MethodPatch, body: `{"permissions":"{}"}`}
		rec := officeScopeRequest(t, engine, req, "/api/v1/office/agents/agent-user-a")
		if rec.Code != http.StatusOK || reached == "" {
			t.Fatalf("status = %d (%s), reached = %q, want authorized manager", rec.Code, rec.Body.String(), reached)
		}
	})
}
