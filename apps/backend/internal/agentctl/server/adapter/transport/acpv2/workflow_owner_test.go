package acpv2

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/stretchr/testify/require"
)

// @covers AC-TASKS-STEP-AUTHORITY-001.1
func TestWorkflowOwner(t *testing.T) {
	t.Run("owner-1", testWorkflowOwnerResumePreservesInvocationEndpoint)
}

func testWorkflowOwnerResumePreservesInvocationEndpoint(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.initialize()
	const endpoint = "http://localhost:10005/mcp?workflow_invocation_token=opaque-route"
	done := asyncCall(func() error {
		return fixture.adapter.ResumeSession(fixture.ctx, fixtureSession, []types.McpServer{{
			Name: "kandev", Type: "http", URL: endpoint,
		}})
	})
	request := fixture.read("session/resume")
	servers, ok := request.Params["mcpServers"].([]any)
	require.True(t, ok)
	require.Equal(t, []any{map[string]any{"name": "kandev", "type": "http", "url": endpoint}}, servers)
	fixture.reply(request, map[string]any{})
	fixture.update(fixtureSession, map[string]any{"sessionUpdate": "replay_complete"})
	require.NoError(t, fixture.wait(done))
}
