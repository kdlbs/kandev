package codexappserver

import (
	"testing"

	agenttypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/stretchr/testify/require"
)

// @covers AC-TASKS-STEP-AUTHORITY-001.1
func TestWorkflowOwner(t *testing.T) {
	t.Run("owner-1", testWorkflowOwnerThreadConfigPreservesInvocationEndpoint)
}

func testWorkflowOwnerThreadConfigPreservesInvocationEndpoint(t *testing.T) {
	const endpoint = "http://localhost:10005/mcp?workflow_invocation_token=opaque-route"
	config := codexConfig([]agenttypes.McpServer{{Name: "kandev", Type: "http", URL: endpoint}})
	servers, ok := config["mcp_servers"].(map[string]any)
	require.True(t, ok)
	kandev, ok := servers["kandev"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, endpoint, kandev["url"])
}
