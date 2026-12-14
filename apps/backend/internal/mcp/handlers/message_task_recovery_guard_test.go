package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/events"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
)

// @covers AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.8
func TestPeerMessage_RecoveryGuardRefusalKeepsMessageQueued(t *testing.T) {
	for _, test := range []struct {
		name    string
		state   models.TaskSessionState
		arrange func(*testing.T, *fakeOrchestrator)
	}{
		{
			name:  "prepared start",
			state: models.TaskSessionStateCreated,
			arrange: func(t *testing.T, orch *fakeOrchestrator) {
				t.Helper()
				orch.startCreatedErr = retryableRecoveryGuard("sess-1")
			},
		},
		{
			name:  "turn preparation",
			state: models.TaskSessionStateCreated,
			arrange: func(t *testing.T, orch *fakeOrchestrator) {
				t.Helper()
				orch.onTurnStart = func(context.Context, string, string) error {
					return retryableRecoveryGuard("sess-1")
				}
			},
		},
		{
			name:  "prompt with resume",
			state: models.TaskSessionStateWaitingForInput,
			arrange: func(t *testing.T, orch *fakeOrchestrator) {
				t.Helper()
				orch.promptErrFirst = retryableRecoveryGuard("sess-1")
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			taskSvc, repo := newTestTaskService(t)
			sender, target, session := seedTaskWithSession(t, taskSvc, repo, test.state)
			h, orch := newMessageTaskHandler(t, taskSvc, repo)
			originalTurn, err := taskSvc.StartTurn(ctx, session.ID)
			require.NoError(t, err)

			identity, err := orch.queue.ResolveSessionIdentity(ctx, target.ID, session.ID)
			require.NoError(t, err)
			older, err := orch.queue.QueueMessageWithMetadataForSession(
				ctx, identity, "older queued work", "", messagequeue.QueuedByAgent, false, nil,
				map[string]interface{}{"sender_task_id": sender.ID},
			)
			require.NoError(t, err)
			test.arrange(t, orch)

			response, err := h.handleMessageTask(ctx, makeWSMessage(
				t, ws.ActionMCPMessageTask,
				senderPayload(target.ID, "follow up during restart recovery", sender.ID),
			))
			require.NoError(t, err)
			var payload map[string]interface{}
			require.NoError(t, json.Unmarshal(response.Payload, &payload))
			require.Equal(t, taskMessageStatusQueued, payload[stopTaskStatusKey])
			require.Equal(t, session.ID, payload["session_id"])

			entries := orch.queue.GetStatus(ctx, session.ID).Entries
			require.Len(t, entries, 2)
			require.Equal(t, older.ID, entries[0].ID)
			require.Equal(t, "older queued work", entries[0].Content)
			require.Contains(t, entries[1].Content, "follow up during restart recovery")
			require.Equal(t, sender.ID, entries[1].Metadata["sender_task_id"])
			require.Equal(t, "sender-sess-1", entries[1].Metadata["sender_session_id"])

			activeTurn, err := taskSvc.GetActiveTurn(ctx, session.ID)
			require.NoError(t, err)
			require.NotNil(t, activeTurn)
			require.Equal(t, originalTurn.ID, activeTurn.ID)
			messages, err := taskSvc.ListMessages(ctx, session.ID)
			require.NoError(t, err)
			require.Empty(t, messages, "the refused follow-up must not remain as an undispatched message")

			current, err := taskSvc.GetTaskSession(ctx, session.ID)
			require.NoError(t, err)
			require.NotEqual(t, models.TaskSessionStateFailed, current.State,
				"a retryable recovery refusal must not fail the target session")
		})
	}
}

func TestPeerMessage_RecoveryGuardQueueRejectionKeepsOwnershipError(t *testing.T) {
	ctx := context.Background()
	taskSvc, repo := newTestTaskService(t)
	sender, target, session := seedTaskWithSession(t, taskSvc, repo, models.TaskSessionStateCreated)
	h, orch := newMessageTaskHandler(t, taskSvc, repo)
	orch.startCreatedErr = retryableRecoveryGuard(session.ID)

	identity, err := orch.queue.ResolveSessionIdentity(ctx, target.ID, session.ID)
	require.NoError(t, err)
	status := orch.queue.GetStatus(ctx, session.ID)
	for i := 0; i < status.Max; i++ {
		_, err := orch.queue.QueueMessageWithMetadataForSession(
			ctx, identity, "pre-existing queued message", "", messagequeue.QueuedByAgent, false, nil,
			map[string]interface{}{"position": i},
		)
		require.NoError(t, err)
	}

	response, err := h.handleMessageTask(ctx, makeWSMessage(
		t, ws.ActionMCPMessageTask,
		senderPayload(target.ID, "follow up during restart recovery", sender.ID),
	))
	require.NoError(t, err)
	assertWSError(t, response, messagequeue.QueueFullErrorCode)

	entries := orch.queue.GetStatus(ctx, session.ID).Entries
	require.Len(t, entries, status.Max, "the rejected follow-up must not enter the full queue")
	messages, err := taskSvc.ListMessages(ctx, session.ID)
	require.NoError(t, err)
	require.Empty(t, messages)
}

func TestPeerMessage_RecoveryGuardRejectedFallbackKeepsNewerQueueEntries(t *testing.T) {
	ctx := context.Background()
	taskSvc, repo := newTestTaskService(t)
	sender, target, session := seedTaskWithSession(t, taskSvc, repo, models.TaskSessionStateCreated)
	h, orch := newMessageTaskHandler(t, taskSvc, repo)

	identity, err := orch.queue.ResolveSessionIdentity(ctx, target.ID, session.ID)
	require.NoError(t, err)
	older, err := orch.queue.QueueMessageWithMetadataForSession(
		ctx, identity, "older queued work", "", messagequeue.QueuedByAgent, false, nil,
		map[string]interface{}{"sender_task_id": sender.ID},
	)
	require.NoError(t, err)

	var addedIDs []string
	orch.peerStartFunc = func(
		queueCtx context.Context,
		queueIdentity messagequeue.QueueSessionIdentity,
		_, _ string,
		_, _, _ bool,
		_ []v1.MessageAttachment,
		_ []v1.EntityReference,
	) (*executor.TaskExecution, error) {
		status := orch.queue.GetStatus(queueCtx, session.ID)
		for i := len(status.Entries); i < status.Max; i++ {
			entry, queueErr := orch.queue.QueueMessageWithMetadataForSession(
				queueCtx, queueIdentity, fmt.Sprintf("newer queued work %d", i), "",
				messagequeue.QueuedByAgent, false, nil, map[string]interface{}{"position": i},
			)
			require.NoError(t, queueErr)
			addedIDs = append(addedIDs, entry.ID)
		}
		return nil, retryableRecoveryGuard(session.ID)
	}

	response, err := h.handleMessageTask(ctx, makeWSMessage(
		t, ws.ActionMCPMessageTask,
		senderPayload(target.ID, "follow up during restart recovery", sender.ID),
	))
	require.NoError(t, err)
	assertWSError(t, response, messagequeue.QueueFullErrorCode)

	entries := orch.queue.GetStatus(ctx, session.ID).Entries
	require.Len(t, entries, orch.queue.GetStatus(ctx, session.ID).Max)
	require.Equal(t, older.ID, entries[0].ID)
	for _, id := range addedIDs {
		found := false
		for _, entry := range entries {
			if entry.ID == id {
				found = true
				break
			}
		}
		require.True(t, found, "queue entry %s added after the review snapshot was rolled back", id)
	}
	messages, err := taskSvc.ListMessages(ctx, session.ID)
	require.NoError(t, err)
	require.Empty(t, messages)
}

func TestPeerMessage_RecoveryGuardRefusalRemovesProvisionalTurn(t *testing.T) {
	for _, test := range []struct {
		name    string
		state   models.TaskSessionState
		arrange func(*testing.T, *fakeOrchestrator)
	}{
		{
			name:  "prepared start",
			state: models.TaskSessionStateCreated,
			arrange: func(t *testing.T, orch *fakeOrchestrator) {
				t.Helper()
				orch.startCreatedErr = retryableRecoveryGuard("sess-1")
			},
		},
		{
			name:  "prompt with resume",
			state: models.TaskSessionStateWaitingForInput,
			arrange: func(t *testing.T, orch *fakeOrchestrator) {
				t.Helper()
				orch.promptErrFirst = retryableRecoveryGuard("sess-1")
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			taskSvc, repo, eventBus := newTestTaskServiceWithEventBus(t)
			sender, target, session := seedTaskWithSession(t, taskSvc, repo, test.state)
			h, orch := newMessageTaskHandler(t, taskSvc, repo)
			require.NoError(t, orch.queue.SetAutoRun(ctx, session.ID, false))
			test.arrange(t, orch)

			var completed, removed atomic.Int32
			subscribe := func(eventType string, counter *atomic.Int32) {
				sub, err := eventBus.Subscribe(eventType, func(context.Context, *bus.Event) error {
					counter.Add(1)
					return nil
				})
				require.NoError(t, err)
				t.Cleanup(func() { _ = sub.Unsubscribe() })
			}
			subscribe(events.TurnCompleted, &completed)
			subscribe(events.TurnRemoved, &removed)

			before, err := taskSvc.GetActiveTurn(ctx, session.ID)
			require.NoError(t, err)
			require.Nil(t, before)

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
			require.Nil(t, active, "the refused follow-up must not leave an empty active turn")
			messages, err := taskSvc.ListMessages(ctx, session.ID)
			require.NoError(t, err)
			require.Empty(t, messages)
			require.Len(t, orch.queue.GetStatus(ctx, session.ID).Entries, 1)
			require.Zero(t, completed.Load(), "cleanup must not publish a normal empty turn completion")
			require.EqualValues(t, 1, removed.Load(), "cleanup must publish the removed provisional turn")
		})
	}
}

func TestPeerMessage_RecoveryGuardRejectsReplacedSessionIncarnation(t *testing.T) {
	ctx := context.Background()
	taskSvc, repo := newTestTaskService(t)
	sender, target, session := seedTaskWithSession(t, taskSvc, repo, models.TaskSessionStateCreated)
	h, orch := newMessageTaskHandler(t, taskSvc, repo)
	require.NotEmpty(t, session.QueueIncarnationID)

	orch.onTurnStart = func(turnCtx context.Context, _, sessionID string) error {
		_, err := repo.DB().ExecContext(turnCtx,
			"UPDATE task_sessions SET queue_incarnation_id = ? WHERE id = ?",
			"replacement-incarnation", sessionID,
		)
		require.NoError(t, err)
		return retryableRecoveryGuard(sessionID)
	}

	response, err := h.handleMessageTask(ctx, makeWSMessage(
		t, ws.ActionMCPMessageTask,
		senderPayload(target.ID, "follow up during restart recovery", sender.ID),
	))
	require.NoError(t, err)
	assertWSError(t, response, ws.ErrorCodeInternalError)

	require.Empty(t, orch.queue.GetStatus(ctx, session.ID).Entries,
		"a replacement incarnation must not receive the deferred follow-up")
	messages, err := taskSvc.ListMessages(ctx, session.ID)
	require.NoError(t, err)
	require.Empty(t, messages)
}

type promptRecoveryGuardLauncher struct {
	*fakeOrchestrator
	replaceIncarnation func(context.Context) error
}

func (l *promptRecoveryGuardLauncher) PromptTask(
	promptCtx context.Context,
	_, sessionID, _, _ string,
	_ bool,
	_ []v1.MessageAttachment,
	_ bool,
) (*orchestrator.PromptResult, error) {
	if err := l.replaceIncarnation(promptCtx); err != nil {
		return nil, err
	}
	return nil, retryableRecoveryGuard(sessionID)
}

func TestPeerMessage_RecoveryGuardPromptRejectsReplacedSessionIncarnation(t *testing.T) {
	ctx := context.Background()
	taskSvc, repo := newTestTaskService(t)
	sender, target, session := seedTaskWithSession(t, taskSvc, repo, models.TaskSessionStateWaitingForInput)
	h, orch := newMessageTaskHandler(t, taskSvc, repo)
	h.sessionLauncher = &promptRecoveryGuardLauncher{
		fakeOrchestrator: orch,
		replaceIncarnation: func(replaceCtx context.Context) error {
			_, err := repo.DB().ExecContext(replaceCtx,
				"UPDATE task_sessions SET queue_incarnation_id = ? WHERE id = ?",
				"replacement-incarnation", session.ID,
			)
			return err
		},
	}

	response, err := h.handleMessageTask(ctx, makeWSMessage(
		t, ws.ActionMCPMessageTask,
		senderPayload(target.ID, "follow up during restart recovery", sender.ID),
	))
	require.NoError(t, err)
	assertWSError(t, response, ws.ErrorCodeInternalError)
	require.Empty(t, orch.queue.GetStatus(ctx, session.ID).Entries)
	active, err := taskSvc.GetActiveTurn(ctx, session.ID)
	require.NoError(t, err)
	require.Nil(t, active, "the rejected prompt must not leave a provisional turn open")
	messages, err := taskSvc.ListMessages(ctx, session.ID)
	require.NoError(t, err)
	require.Empty(t, messages)
}

func retryableRecoveryGuard(sessionID string) error {
	return &agentruntime.SessionRecoveryGuardError{
		Cause: errors.New("remote owner is still being reconciled"), SessionID: sessionID, Retryable: true,
	}
}
