package linear

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/integrations/workspacescope"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func TestManagementDenialsReachHTTPAndWebSocketClients(t *testing.T) {
	f := newSvcFixture(t)
	f.svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Role: authz.WorkspaceRoleViewer, Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleViewer)}, nil
	})
	controller := &Controller{service: f.svc}
	for _, tc := range []struct {
		method, path, body string
		handler            gin.HandlerFunc
	}{{http.MethodPost, "/config", `{"auth_method":"api_key","secret":"value"}`, controller.httpSetConfig}, {http.MethodDelete, "/config", "", controller.httpDeleteConfig}, {http.MethodPost, "/test", `{"auth_method":"api_key","secret":"value"}`, controller.httpTestConfig}} {
		response := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(response)
		ctx.Request = httptest.NewRequest(tc.method, tc.path+"?workspace_id=default", strings.NewReader(tc.body))
		ctx.Request.Header.Set("Content-Type", "application/json")
		tc.handler(ctx)
		require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())
	}
	response := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(response)
	controller.writeClientError(ctx, workspacescope.ErrManagementForbidden)
	require.Equal(t, http.StatusForbidden, response.Code)
	message, err := wsFail(&ws.Message{ID: "request", Action: "linear.config.set"}, workspacescope.ErrManagementForbidden)
	require.NoError(t, err)
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(message.Payload, &payload))
	require.Equal(t, ws.ErrorCodeForbidden, payload.Code)
}
