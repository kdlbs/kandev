package handlers

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ws "github.com/kandev/kandev/pkg/websocket"
)

// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.11
func TestWsAppendToQueueEndsStopPause(t *testing.T) {
	for name, owner := range map[string]string{"extends the tail": "user-1", "inserts an entry": "agent"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			handlers, svc := setupQueueHandlers(t)
			_, err := svc.QueueMessage(ctx, "s", "t", "parked", "", owner, false, nil)
			require.NoError(t, err)
			paused, err := svc.PauseAutoRunForStop(ctx, "s", true)
			require.NoError(t, err)
			require.True(t, paused)

			response, err := handlers.wsAppendToQueue(ctx, createTestMessage(t, ws.ActionMessageQueueAppend,
				map[string]interface{}{"session_id": "s", "task_id": "t", "content": "finding", "user_id": "user-1"}))
			require.NoError(t, err)
			require.Equal(t, ws.MessageTypeResponse, response.Type)
			assert.True(t, svc.GetStatus(ctx, "s").AutoRun)
		})
	}
}
