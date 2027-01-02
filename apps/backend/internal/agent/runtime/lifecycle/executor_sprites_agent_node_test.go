package lifecycle

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Only Sprites images choose Node.js from the workspace, so the shared builder
// that plugin executors also use must leave the field unset.
func TestSpritesInstanceRequestIsolatesAgentNode(t *testing.T) {
	req := &ExecutorCreateRequest{Metadata: map[string]interface{}{}, TaskEnvironmentID: "env-1"}

	sprite, err := spritesAgentctlCreateRequest(req)
	require.NoError(t, err)
	require.True(t, sprite.IsolateAgentNode)
	require.False(t, agentctlInstanceRequest(req, spritesWorkspacePath).IsolateAgentNode)
}
