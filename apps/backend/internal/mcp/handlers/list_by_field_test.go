package handlers

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/logger"
	taskrepository "github.com/kandev/kandev/internal/task/repository"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func TestListByUnknownWorkspaceNamesTheToolThatListsThem(t *testing.T) {
	h := &Handlers{logger: logger.Default()}
	msg := makeWSMessage(t, ws.ActionMCPListWorkflows, map[string]interface{}{"workspace_id": "a-session-id"})
	resp, err := h.handleListByField(context.Background(), msg, "workspace_id", "failed", "Failed to list workflows",
		func(context.Context, string) (any, error) {
			return nil, fmt.Errorf("list: %w", taskrepository.ErrWorkspaceNotFound)
		})
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, resp.Type)
	require.Contains(t, string(resp.Payload), "list_workspaces_kandev")
}
