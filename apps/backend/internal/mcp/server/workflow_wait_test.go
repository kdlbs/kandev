package mcp

import (
	"context"
	"net/http/httptest"
	"testing"

	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func TestWorkflowWaitToolCatalog(t *testing.T) {
	for _, test := range []struct {
		mode string
		want bool
	}{
		{mode: ModeTask, want: true},
		{mode: ModeTaskTitlePending, want: true},
		{mode: ModeConfig},
		{mode: ModeExternal},
		{mode: ModeOffice},
		{mode: ModeAutomation},
		{mode: ModeCoordinator},
		{mode: ModeProjectCoordinator},
		{mode: ModeProjectWorker},
	} {
		t.Run(test.mode, func(t *testing.T) {
			server := New(&testBackend{}, "session", "task", 10005, newTestLogger(t), "", false, test.mode)
			_, found := server.mcpServer.ListTools()["wait_for_event_kandev"]
			require.Equal(t, test.want, found)
		})
	}
}

func TestWorkflowWait(t *testing.T) {
	t.Run("wait-1/forwards_only_the_registered_invocation", func(t *testing.T) {
		backend := &testBackend{response: map[string]interface{}{
			"status": "discovered", "sources": []map[string]interface{}{}, "active_waits": []map[string]interface{}{},
		}}
		server := New(backend, "session", "task", 10005, newTestLogger(t), "", false, ModeTask)
		token, err := server.RegisterWorkflowInvocation("turn-owner")
		require.NoError(t, err)
		request := httptest.NewRequest("POST", "/mcp?workflow_invocation_token="+token, nil)
		ctx := server.mcpHTTPContext(context.Background(), request)

		result := callToolContext(t, ctx, server, "wait_for_event_kandev", map[string]interface{}{"operation": "discover"})
		require.False(t, result.IsError)
		require.Equal(t, ws.ActionMCPWaitForEvent, backend.lastAction)
		payload, ok := backend.lastPayload.(map[string]any)
		require.True(t, ok)
		require.Equal(t, "turn-owner", payload["workflow_invocation_id"])
		require.Equal(t, "task", payload["task_id"])
		require.Equal(t, "session", payload["session_id"])
	})
}
