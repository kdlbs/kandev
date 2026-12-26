package mcp

import (
	"context"
	"testing"

	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/require"
)

func TestListSubscriptionsForwardsEmptyObjectWhenArgumentsAreOmitted(t *testing.T) {
	backend := &testBackend{}
	server := newTestServer(t, backend)
	handler := server.subscriptionToolHandler(ws.ActionMCPListSubscriptions)

	_, err := handler(context.Background(), mcp.CallToolRequest{})
	require.NoError(t, err)
	require.Equal(t, ws.ActionMCPListSubscriptions, backend.lastAction)
	require.Equal(t, map[string]interface{}{}, backend.lastPayload)
}
