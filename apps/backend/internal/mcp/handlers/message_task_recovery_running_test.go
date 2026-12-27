package handlers

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
)

// A refused follow-up opens a provisional turn. If another prompt claims the
// session while the refusal is in flight, that prompt may adopt the turn, so the
// release keeps it instead of removing it.
func TestPeerMessage_RecoveryGuardRefusalWhileSessionRunsKeepsProvisionalTurn(t *testing.T) {
	for _, runningState := range []models.TaskSessionState{
		models.TaskSessionStateRunning,
		models.TaskSessionStateStarting,
	} {
		t.Run(string(runningState), func(t *testing.T) {
			ctx := context.Background()
			taskSvc, repo, eventBus := newTestTaskServiceWithEventBus(t)
			sender, target, session := seedTaskWithSession(t, taskSvc, repo, models.TaskSessionStateWaitingForInput)
			h, orch := newMessageTaskHandler(t, taskSvc, repo)
			require.NoError(t, orch.queue.SetAutoRun(ctx, session.ID, false))
			h.sessionLauncher = &promptFailureLauncher{
				fakeOrchestrator: orch,
				err:              retryableRecoveryGuard(session.ID),
				beforeFailure: func(hookCtx context.Context) {
					_, err := repo.DB().ExecContext(hookCtx,
						"UPDATE task_sessions SET state = ? WHERE id = ?", string(runningState), session.ID)
					require.NoError(t, err)
				},
			}

			var removed atomic.Int32
			sub, err := eventBus.Subscribe(events.TurnRemoved, func(context.Context, *bus.Event) error {
				removed.Add(1)
				return nil
			})
			require.NoError(t, err)
			t.Cleanup(func() { _ = sub.Unsubscribe() })

			response, err := h.handleMessageTask(ctx, makeWSMessage(
				t, ws.ActionMCPMessageTask,
				senderPayload(target.ID, "follow up during restart recovery", sender.ID),
			))
			require.NoError(t, err)
			var payload map[string]interface{}
			require.NoError(t, json.Unmarshal(response.Payload, &payload))
			require.Equal(t, taskMessageStatusQueued, payload[stopTaskStatusKey])

			active, err := taskSvc.GetActiveTurn(ctx, session.ID)
			require.NoError(t, err)
			require.NotNil(t, active, "the provisional turn stays open while the session is %s", runningState)
			messages, err := taskSvc.ListMessages(ctx, session.ID)
			require.NoError(t, err)
			require.Empty(t, messages, "the refused follow-up must not remain as a message")
			require.Zero(t, removed.Load(), "a kept provisional turn must not publish turn.removed")
		})
	}
}
