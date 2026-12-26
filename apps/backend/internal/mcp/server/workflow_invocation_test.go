package mcp

import (
	"context"
	"net/http/httptest"
	"testing"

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
