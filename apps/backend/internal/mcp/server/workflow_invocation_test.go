package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestWorkflowInvocationContextsRemainBoundToEndpointURL(t *testing.T) {
	server := &Server{}
	oldToken, err := server.RegisterWorkflowInvocation("turn-old")
	require.NoError(t, err)
	newToken, err := server.RegisterWorkflowInvocation("turn-new")
	require.NoError(t, err)
	require.NotEqual(t, "turn-old", oldToken)
	require.NotEqual(t, "turn-new", newToken)
	require.NotEqual(t, oldToken, newToken)

	oldRequest := httptest.NewRequest("POST", "/mcp?workflow_invocation_token="+oldToken, nil)
	newRequest := httptest.NewRequest("POST", "/mcp?workflow_invocation_token="+newToken, nil)

	oldContext := server.mcpHTTPContext(context.Background(), oldRequest)
	newContext := server.mcpSSEContext(context.Background(), newRequest)

	require.Equal(t, "turn-old", workflowInvocationIDFromContext(oldContext))
	require.Equal(t, "turn-new", workflowInvocationIDFromContext(newContext))
	require.Empty(t, workflowInvocationIDFromContext(server.mcpHTTPContext(
		context.Background(), httptest.NewRequest("POST", "/mcp?workflow_invocation_id=turn-old", nil),
	)))
	require.Empty(t, workflowInvocationIDFromContext(server.mcpHTTPContext(
		context.Background(), httptest.NewRequest("POST", "/mcp?workflow_invocation_token=unknown", nil),
	)))
}

func TestStepCompleteForwardsOnlyRegisteredWorkflowInvocation(t *testing.T) {
	backend := &testBackend{}
	server := New(backend, "session", "task", 10005, newTestLogger(t), "", false, ModeTask)
	token, err := server.RegisterWorkflowInvocation("turn-owner")
	require.NoError(t, err)

	tests := []struct {
		name          string
		query         string
		wantTurnID    string
		wantTurnIDSet bool
	}{
		{name: "registered route", query: "workflow_invocation_token=" + token, wantTurnID: "turn-owner", wantTurnIDSet: true},
		{name: "caller supplied turn id", query: "workflow_invocation_id=turn-owner"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest("POST", "/mcp?"+test.query, nil)
			ctx := server.mcpHTTPContext(context.Background(), request)
			result := callToolContext(t, ctx, server, "step_complete_kandev", map[string]interface{}{"summary": "done"})
			require.False(t, result.IsError)

			payload, ok := backend.lastPayload.(map[string]interface{})
			require.True(t, ok)
			turnID, exists := payload["workflow_invocation_id"]
			require.Equal(t, test.wantTurnIDSet, exists)
			if exists {
				require.Equal(t, test.wantTurnID, turnID)
			}
		})
	}
}

func TestStepCompleteForwardsVerifiedLateWorkflowInvocation(t *testing.T) {
	router := gin.New()
	backend := &testBackend{}
	server := New(backend, "session", "task", 10005, newTestLogger(t), "", false, ModeTask)
	server.RegisterRoutes(router)
	token, err := server.RegisterWorkflowInvocation("turn-owner")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, initializeWorkflowInvocationRoute(t, router, token).Code)

	request := httptest.NewRequest(http.MethodPost, "/mcp?workflow_invocation_token="+token, nil)
	ctx := server.mcpHTTPContext(context.Background(), request)
	result := callToolContext(t, ctx, server, "step_complete_kandev", map[string]interface{}{"summary": "done"})
	require.False(t, result.IsError)
	payload, ok := backend.lastPayload.(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, "turn-owner", payload["workflow_invocation_id"])
	require.Equal(t, true, payload["workflow_invocation_connected"])
}

// @covers AC-TASKS-STEP-AUTHORITY-001.2
func TestWorkflowInvocationHandshakeRequiresLatestRoute(t *testing.T) {
	router := gin.New()
	server := New(&testBackend{}, "session", "task", 10005, newTestLogger(t), "", false, ModeTask)
	server.RegisterRoutes(router)
	oldToken, err := server.RegisterWorkflowInvocation("turn-owner")
	require.NoError(t, err)
	newToken, err := server.RegisterWorkflowInvocation("turn-owner")
	require.NoError(t, err)

	require.Equal(t, http.StatusOK, initializeWorkflowInvocationRoute(t, router, oldToken).Code)
	waitCtx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	require.False(t, server.WaitForWorkflowInvocationConnected(waitCtx, "turn-owner"), "an older route must not satisfy the replacement handshake")
	cancel()
	oldContext := server.mcpHTTPContext(context.Background(), httptest.NewRequest(http.MethodPost, "/mcp?workflow_invocation_token="+oldToken, nil))
	require.False(t, server.workflowInvocationIsConnected(oldContext), "a superseded route must not prove the latest endpoint attached")

	require.Equal(t, http.StatusOK, initializeWorkflowInvocationRoute(t, router, newToken).Code)
	require.True(t, server.WaitForWorkflowInvocationConnected(context.Background(), "turn-owner"))
	oldContext = server.mcpHTTPContext(context.Background(), httptest.NewRequest(http.MethodPost, "/mcp?workflow_invocation_token="+oldToken, nil))
	newContext := server.mcpHTTPContext(context.Background(), httptest.NewRequest(http.MethodPost, "/mcp?workflow_invocation_token="+newToken, nil))
	require.False(t, server.workflowInvocationIsConnected(oldContext), "a superseded route must stay unverified after the replacement attaches")
	require.True(t, server.workflowInvocationIsConnected(newContext))
	require.Equal(t, "turn-owner", workflowInvocationIDFromContext(oldContext), "late calls on the older route keep their original binding")
}

func initializeWorkflowInvocationRoute(t *testing.T, router *gin.Engine, token string) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"handshake-test","version":"1"}}}`
	request := httptest.NewRequest(http.MethodPost, "/mcp?workflow_invocation_token="+token, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}
