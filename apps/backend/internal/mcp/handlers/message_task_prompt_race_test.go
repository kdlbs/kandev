package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
)

// promptFailureLauncher runs a hook at the point where another prompt can act
// on the session, then fails the direct prompt.
type promptFailureLauncher struct {
	*fakeOrchestrator
	beforeFailure func(context.Context)
	err           error
}

func (l *promptFailureLauncher) PromptTask(
	ctx context.Context, _, _, _, _ string, _ bool, _ []v1.MessageAttachment, _ bool,
) (*orchestrator.PromptResult, error) {
	l.beforeFailure(ctx)
	return nil, l.err
}

// @covers AC-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001.4
func TestPeerMessage_LosingPromptRaceKeepsAdoptedTurnAndQueues(t *testing.T) {
	for _, winnerRecordedMessage := range []bool{false, true} {
		t.Run(fmt.Sprintf("winner recorded message %t", winnerRecordedMessage), func(t *testing.T) {
			ctx := context.Background()
			taskSvc, repo := newTestTaskService(t)
			sender, target, session := seedTaskWithSession(t, taskSvc, repo, models.TaskSessionStateWaitingForInput)
			h, orch := newMessageTaskHandler(t, taskSvc, repo)
			var adoptedTurnID string
			h.sessionLauncher = &promptFailureLauncher{
				fakeOrchestrator: orch,
				err:              fmt.Errorf("%w, please wait for completion", orchestrator.ErrAgentPromptInProgress),
				beforeFailure: func(ctx context.Context) {
					claim, err := repo.ClaimPromptableTaskSessionIfActive(ctx, session.ID)
					require.NoError(t, err)
					require.Equal(t, models.PromptableTaskSessionClaimed, claim.Status)
					turn, err := taskSvc.GetActiveTurn(ctx, session.ID)
					require.NoError(t, err)
					require.NotNil(t, turn, "the direct message opens the turn that the winner adopts")
					adoptedTurnID = turn.ID
					if winnerRecordedMessage {
						_, err = taskSvc.CreateMessage(ctx, &service.CreateMessageRequest{
							TaskSessionID: session.ID, TaskID: target.ID, TurnID: turn.ID,
							Content: "winning prompt", AuthorType: "user",
						})
						require.NoError(t, err)
					}
				},
			}

			response, err := h.handleMessageTask(ctx, makeWSMessage(
				t, ws.ActionMCPMessageTask, senderPayload(target.ID, "losing prompt", sender.ID),
			))
			require.NoError(t, err)

			active, err := taskSvc.GetActiveTurn(ctx, session.ID)
			require.NoError(t, err)
			require.NotNil(t, active, "the winning prompt must keep its turn")
			require.Equal(t, adoptedTurnID, active.ID)

			var payload map[string]interface{}
			require.NoError(t, json.Unmarshal(response.Payload, &payload))
			require.Equal(t, taskMessageStatusQueued, payload[stopTaskStatusKey])
			entries := orch.queue.GetStatus(ctx, session.ID).Entries
			require.Len(t, entries, 1)
			require.Contains(t, entries[0].Content, "losing prompt")

			messages, err := taskSvc.ListMessages(ctx, session.ID)
			require.NoError(t, err)
			for _, message := range messages {
				require.NotContains(t, message.Content, "losing prompt")
			}
			current, err := taskSvc.GetTaskSession(ctx, session.ID)
			require.NoError(t, err)
			require.Equal(t, models.TaskSessionStateRunning, current.State)
		})
	}
}

// A failure can publish its own message on the provisional turn. That turn must
// still close, because no prompt runs on the idle session.
func TestPeerMessage_PromptFailureClosesReferencedProvisionalTurn(t *testing.T) {
	ctx := context.Background()
	taskSvc, repo := newTestTaskService(t)
	sender, target, session := seedTaskWithSession(t, taskSvc, repo, models.TaskSessionStateWaitingForInput)
	h, orch := newMessageTaskHandler(t, taskSvc, repo)
	h.sessionLauncher = &promptFailureLauncher{
		fakeOrchestrator: orch,
		err:              errors.New("provider unavailable"),
		beforeFailure: func(ctx context.Context) {
			_, err := taskSvc.CreateMessage(ctx, &service.CreateMessageRequest{
				TaskSessionID: session.ID, TaskID: target.ID, Content: "provider unavailable", AuthorType: "agent",
			})
			require.NoError(t, err)
		},
	}

	response, err := h.handleMessageTask(ctx, makeWSMessage(
		t, ws.ActionMCPMessageTask, senderPayload(target.ID, "failed prompt", sender.ID),
	))
	require.NoError(t, err)
	assertWSError(t, response, ws.ErrorCodeInternalError)
	active, err := taskSvc.GetActiveTurn(ctx, session.ID)
	require.NoError(t, err)
	require.Nil(t, active)
	require.Empty(t, orch.queue.GetStatus(ctx, session.ID).Entries)
}
