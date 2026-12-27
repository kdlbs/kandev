package handlers

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.11
// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.12
func TestMessageTaskStopPause_PeerWorkflowWaitDoesNotResume(t *testing.T) {
	ctx := context.Background()
	svc, repo := newTestTaskService(t)
	sender, target, sess := seedTaskWithSession(t, svc, repo, models.TaskSessionStateWaitingForInput)
	h, orch := newMessageTaskHandler(t, svc, repo)

	_, err := orch.queue.QueueMessage(ctx, sess.ID, target.ID, "parked", "", messagequeue.QueuedByUser, false, nil)
	require.NoError(t, err)
	paused, err := orch.queue.PauseAutoRunForStop(ctx, sess.ID, true)
	require.NoError(t, err)
	require.True(t, paused)
	stopID, err := orch.queue.GetAutoRunStopID(ctx, sess.ID)
	require.NoError(t, err)
	require.NotEmpty(t, stopID)

	orch.turnStartResult.Queued = true
	resp, err := h.handleMessageTask(ctx, makeWSMessage(t, ws.ActionMCPMessageTask, senderPayload(target.ID, "peer wait", sender.ID)))
	require.NoError(t, err)
	body := decodeResponsePayload(t, resp)
	assert.Equal(t, "queued", body["status"])
	assert.Equal(t, true, body["queue_paused"])

	status := orch.queue.GetStatus(ctx, sess.ID)
	assert.False(t, status.AutoRun, "peer message waiting on workflow admission must not end a Stop pause")
	gotID, err := orch.queue.GetAutoRunStopID(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, stopID, gotID)
}
