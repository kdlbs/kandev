package handlers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
)

func TestExternalExecutionOptInUsesGoJSONCaseFolding(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(`{"Prompt":""}`))
	var body struct {
		Prompt *string `json:"prompt"`
	}
	fields, ok := decodeExternalManagementBody(c, &body)
	require.True(t, ok)
	require.NotNil(t, body.Prompt)
	require.Empty(t, *body.Prompt)
	binding := authn.ExternalAgentBinding{ManagementGrants: []string{"workspaces"}}

	require.False(t, requireExternalExecutionOptIn(c, binding, fields, "prompt"))
	require.Equal(t, http.StatusForbidden, recorder.Code)
}

func TestExternalManagementErrorLogRedactsPathAndCredential(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fixture := newExternalTaskAdmissionFixture(t)
	core, observed := observer.New(zap.ErrorLevel)
	log, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	fixture.handler.logger = log
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet,
		"/api/v1/external/workspaces/workspace-secret/workflows", nil)
	c.Params = gin.Params{{Key: "workspace_id", Value: "workspace-secret"}}

	fixture.handler.writeExternalManagementError(
		c, fmt.Errorf("open /home/alice/private/prompt.md token=sk_live_example_secret: denied"), "workflow",
	)

	require.Equal(t, http.StatusInternalServerError, recorder.Code)
	require.Len(t, observed.All(), 1)
	fields := observed.All()[0].ContextMap()
	errorText, ok := fields["error"].(string)
	require.True(t, ok)
	require.NotContains(t, errorText, "/home/alice/private")
	require.NotContains(t, errorText, "sk_live_example_secret")
	require.NotContains(t, fields, "workspace_id")
	require.NotContains(t, observed.All()[0].Message, "workspace-secret")
}
