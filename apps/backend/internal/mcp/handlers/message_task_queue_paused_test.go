package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func decodeResponsePayload(t *testing.T, resp *ws.Message) map[string]interface{} {
	t.Helper()
	require.NotNil(t, resp)
	require.Equal(t, ws.MessageTypeResponse, resp.Type, "unexpected error payload: %s", string(resp.Payload))
	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal(resp.Payload, &payload))
	return payload
}

// @covers AC-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001.6
func TestMessageTaskQueuePaused_PausedTarget(t *testing.T) {
	cases := []struct {
		name      string
		setup     func(t *testing.T, orch *fakeOrchestrator, senderID, targetID string) map[string]interface{}
		state     models.TaskSessionState
		wantCount int
	}{
		{
			name:  "ordinary queue",
			state: models.TaskSessionStateRunning,
			setup: func(t *testing.T, orch *fakeOrchestrator, senderID, targetID string) map[string]interface{} {
				return senderPayload(targetID, "hello ordinary", senderID)
			},
			wantCount: 1,
		},
		{
			name:  "interrupt that errors after insertion",
			state: models.TaskSessionStateRunning,
			setup: func(t *testing.T, orch *fakeOrchestrator, senderID, targetID string) map[string]interface{} {
				orch.interruptErr = errors.New("interrupt failed after queue")
				return senderPayloadWithMode(targetID, "hello interrupt err", senderID, "interrupt")
			},
			wantCount: 1,
		},
		{
			name:  "interrupt that does not dispatch",
			state: models.TaskSessionStateRunning,
			setup: func(t *testing.T, orch *fakeOrchestrator, senderID, targetID string) map[string]interface{} {
				orch.interruptSkippedNoError = true
				return senderPayloadWithMode(targetID, "hello interrupt queued", senderID, "interrupt")
			},
			wantCount: 1,
		},
		{
			name:  "workflow promotion",
			state: models.TaskSessionStateWaitingForInput,
			setup: func(t *testing.T, orch *fakeOrchestrator, senderID, targetID string) map[string]interface{} {
				orch.turnStartResult = orchestrator.ProcessOnTurnStartResult{Queued: true}
				return senderPayload(targetID, "hello workflow promotion", senderID)
			},
			wantCount: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			svc, repo := newTestTaskService(t)
			sender, target, sess := seedChildTaskWithSession(t, svc, repo, tc.state)
			h, orch := newMessageTaskHandler(t, svc, repo)
			require.NoError(t, orch.queue.SetAutoRun(ctx, sess.ID, false))

			payload := tc.setup(t, orch, sender.ID, target.ID)
			resp, err := h.handleMessageTask(ctx, makeWSMessage(t, ws.ActionMCPMessageTask, payload))
			require.NoError(t, err)

			body := decodeResponsePayload(t, resp)
			require.Equal(t, "queued", body["status"])
			require.Equal(t, true, body["queue_paused"])

			status := orch.queue.GetStatus(ctx, sess.ID)
			require.Equal(t, tc.wantCount, status.Count)
			require.False(t, status.AutoRun, "sending a peer message must not turn Auto-run ON")
		})
	}
}

// @covers AC-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001.6
func TestMessageTaskQueuePaused_FieldAbsent(t *testing.T) {
	t.Run("auto-run ON", func(t *testing.T) {
		ctx := context.Background()
		svc, repo := newTestTaskService(t)
		sender, target, sess := seedTaskWithSession(t, svc, repo, models.TaskSessionStateRunning)
		h, orch := newMessageTaskHandler(t, svc, repo)
		require.NoError(t, orch.queue.SetAutoRun(ctx, sess.ID, true))

		resp, err := h.handleMessageTask(ctx, makeWSMessage(t, ws.ActionMCPMessageTask, senderPayload(target.ID, "hi", sender.ID)))
		require.NoError(t, err)
		body := decodeResponsePayload(t, resp)
		require.Equal(t, "queued", body["status"])
		_, hasField := body["queue_paused"]
		require.False(t, hasField)
	})

	t.Run("dispatched interrupt returning sent", func(t *testing.T) {
		ctx := context.Background()
		svc, repo := newTestTaskService(t)
		sender, target, sess := seedChildTaskWithSession(t, svc, repo, models.TaskSessionStateRunning)
		h, orch := newMessageTaskHandler(t, svc, repo)
		require.NoError(t, orch.queue.SetAutoRun(ctx, sess.ID, false))
		orch.interruptSkippedNoError = false
		resp, err := h.handleMessageTask(ctx, makeWSMessage(t, ws.ActionMCPMessageTask, senderPayloadWithMode(target.ID, "urgent", sender.ID, "interrupt")))
		require.NoError(t, err)
		body := decodeResponsePayload(t, resp)
		require.Equal(t, "sent", body["status"])
		_, hasField := body["queue_paused"]
		require.False(t, hasField)
	})

	t.Run("failed snapshot read omits field", func(t *testing.T) {
		ctx := context.Background()
		svc, repo := newTestTaskService(t)
		sender, target, sess := seedTaskWithSession(t, svc, repo, models.TaskSessionStateRunning)
		h, orch := newMessageTaskHandler(t, svc, repo)
		baseRepo := messagequeue.NewMemoryRepositoryWithAuthority(
			func(ctx context.Context, taskID, sessionID string) (messagequeue.QueueSessionIdentity, error) {
				session, err := repo.GetTaskSession(ctx, sessionID)
				if err != nil {
					return messagequeue.QueueSessionIdentity{}, err
				}
				if session == nil || session.TaskID != taskID || session.QueueIncarnationID == "" {
					return messagequeue.QueueSessionIdentity{}, messagequeue.ErrSessionIdentityMismatch
				}
				return messagequeue.QueueSessionIdentity{
					TaskID: taskID, SessionID: sessionID, SessionIncarnationID: session.QueueIncarnationID,
				}, nil
			},
		)
		require.NoError(t, baseRepo.SetAutoRun(ctx, sess.ID, false))
		orch.queue = messagequeue.NewService(&failingQueueSnapshotRepository{
			Repository:    baseRepo,
			failSessionID: sess.ID,
		}, messagequeue.DefaultMaxPerSession, testLogger(t))

		resp, err := h.handleMessageTask(ctx, makeWSMessage(t, ws.ActionMCPMessageTask, senderPayload(target.ID, "hi", sender.ID)))
		require.NoError(t, err)
		body := decodeResponsePayload(t, resp)
		require.Equal(t, "queued", body["status"])
		_, hasField := body["queue_paused"]
		require.False(t, hasField)
	})

	t.Run("replayed operation omits field", func(t *testing.T) {
		ctx := context.Background()
		svc, repo := newTestTaskService(t)
		sender, target, sess := seedTaskWithSession(t, svc, repo, models.TaskSessionStateRunning)
		h, orch := newMessageTaskHandler(t, svc, repo)
		h.SetSendOperationStore(repo)
		require.NoError(t, orch.queue.SetAutoRun(ctx, sess.ID, false))
		principalCtx := sendOperationTestContext(sender.ID, "sender-sess-1")
		p := senderPayload(target.ID, "idempotent", sender.ID)
		p["operation_id"] = "op-paused-replay-1"

		first, err := h.handleMessageTask(principalCtx, makeWSMessage(t, ws.ActionMCPMessageTask, p))
		require.NoError(t, err)
		firstBody := decodeResponsePayload(t, first)
		require.Equal(t, "queued", firstBody["status"])
		require.Equal(t, true, firstBody["queue_paused"])

		replay, err := h.handleMessageTask(principalCtx, makeWSMessage(t, ws.ActionMCPMessageTask, p))
		require.NoError(t, err)
		replayBody := decodeResponsePayload(t, replay)
		require.Equal(t, "queued", replayBody["status"])
		_, hasField := replayBody["queue_paused"]
		require.False(t, hasField, "replayed operation must not include queue_paused")
	})
}
