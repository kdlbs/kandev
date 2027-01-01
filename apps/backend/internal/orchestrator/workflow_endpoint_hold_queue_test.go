package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/stretchr/testify/require"
)

func queuePersonMessage(t *testing.T, svc *Service, session *models.TaskSession, content string) {
	t.Helper()
	_, err := svc.messageQueue.QueueMessage(
		t.Context(), session.ID, session.TaskID, content, "", messagequeue.QueuedByUser, false, nil,
	)
	require.NoError(t, err)
}

func leaveWorkflowEntry(t *testing.T, repo *sqliterepo.Repository, taskID string) {
	t.Helper()
	task, err := repo.GetTask(t.Context(), taskID)
	require.NoError(t, err)
	task.WorkflowStepID = "workflow-endpoint-hold-next"
	require.NoError(t, repo.UpdateTask(t.Context(), task))
}

func requirePrompts(t *testing.T, manager *mockAgentManager, want ...string) {
	t.Helper()
	require.Eventually(t, func() bool {
		manager.mu.Lock()
		defer manager.mu.Unlock()
		return len(manager.capturedPrompts) >= len(want)
	}, 3*time.Second, 10*time.Millisecond)
	manager.mu.Lock()
	defer manager.mu.Unlock()
	require.Equal(t, want, manager.capturedPrompts)
}

func TestHeldPromptKeepsAdoptedTurnOpen(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, session, step, creator := newWorkflowEndpointHoldFixture(t)
	earlier, err := creator.svc.StartTurn(ctx, session.ID)
	require.NoError(t, err)

	require.NoError(t, svc.autoStartStepPromptWithPromptContext(
		ctx, session.TaskID, session, step, "held step prompt", false, false, nil, "",
	))

	require.Equal(t, 1, svc.messageQueue.GetStatus(ctx, session.ID).Count)
	turn, err := repo.GetTurn(ctx, earlier.ID)
	require.NoError(t, err)
	require.Nil(t, turn.CompletedAt)
	require.NotContains(t, turn.Metadata, models.TurnMetaKeyLifecycleOnly)
	require.NotContains(t, turn.Metadata, models.TurnMetaKeyWorkflowEndpointUnattachedReason)
}

func TestHeldPromptKeepsOneCopyOfMergedHandoff(t *testing.T) {
	ctx := context.Background()
	svc, _, _, session, step, _ := newWorkflowEndpointHoldFixture(t)
	queuePersonMessage(t, svc, session, "queued handoff")

	require.NoError(t, svc.autoStartStepPromptWithPromptContext(
		ctx, session.TaskID, session, step, "held step prompt", false, false, nil, "",
	))

	entries := svc.messageQueue.GetStatus(ctx, session.ID).Entries
	require.Len(t, entries, 1)
	require.Equal(t, "held step prompt\n\nqueued handoff", entries[0].Content)
	pending, err := svc.messageQueue.ListPendingQueueDispatches(ctx)
	require.NoError(t, err)
	require.Empty(t, pending, "a restart must not recover the merged handoff again")
}

func TestSendAllSkipsHeldPromptFromEarlierEntry(t *testing.T) {
	for _, personFirst := range []bool{false, true} {
		name := "held prompt first"
		if personFirst {
			name = "person message first"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			svc, repo, manager, session, step, _ := newWorkflowEndpointHoldFixture(t)
			t.Cleanup(svc.stopSendNowWorkers)
			require.NoError(t, svc.autoStartStepPromptWithPromptContext(
				ctx, session.TaskID, session, step, "stale held prompt", false, false, nil, "",
			))
			held := svc.messageQueue.GetStatus(ctx, session.ID).Entries[0]
			queuePersonMessage(t, svc, session, "person message")
			if personFirst {
				message, ok, err := svc.messageQueue.TakeQueuedEntry(ctx, session.ID, held.ID)
				require.NoError(t, err)
				require.True(t, ok)
				message.Position += 100
				_, err = svc.messageQueue.RestoreMessage(ctx, message)
				require.NoError(t, err)
			}
			leaveWorkflowEntry(t, repo, session.TaskID)

			sent, err := svc.SendQueuedNow(ctx, session.ID, QueueSendNowScopeAll, "")

			require.NoError(t, err)
			require.Equal(t, 1, sent)
			requirePrompts(t, manager, "person message")
		})
	}
}

func TestReleaseWorkflowEndpointHolds(t *testing.T) {
	for _, tc := range []struct {
		name         string
		reason       string
		leaveEntry   bool
		wantReleased bool
	}{
		{name: "background work can finish", reason: models.WorkflowEndpointReasonBackgroundWork, wantReleased: true},
		{name: "unsupported waits for a person", reason: models.WorkflowEndpointReasonUnsupported},
		{name: "unverified waits for a person", reason: models.WorkflowEndpointReasonUnverified},
		{name: "earlier entry", reason: models.WorkflowEndpointReasonUnsupported, leaveEntry: true, wantReleased: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			svc, repo, _, session, step, _ := newWorkflowEndpointHoldFixture(t)
			svc.agentManager.(*unattachedWorkflowAgentManager).reason = tc.reason
			require.NoError(t, svc.autoStartStepPromptWithPromptContext(
				ctx, session.TaskID, session, step, "held step prompt", false, false, nil, "",
			))
			if tc.leaveEntry {
				leaveWorkflowEntry(t, repo, session.TaskID)
			}

			svc.releaseWorkflowEndpointHolds(ctx, session.ID)

			entries := svc.messageQueue.GetStatus(ctx, session.ID).Entries
			require.Len(t, entries, 1)
			require.Equal(t, !tc.wantReleased, entries[0].IsWorkflowEndpointHeld())
		})
	}
}

func TestQueuedHoldRetriesOnceAndLetsPersonMessageRun(t *testing.T) {
	ctx := context.Background()
	svc, _, manager, session, step, _ := newWorkflowEndpointHoldFixture(t)
	t.Cleanup(svc.stopSendNowWorkers)
	svc.agentManager.(*unattachedWorkflowAgentManager).reason = models.WorkflowEndpointReasonBackgroundWork
	require.NoError(t, svc.autoStartStepPromptWithPromptContext(
		ctx, session.TaskID, session, step, "held step prompt", false, false, nil, "",
	))
	queuePersonMessage(t, svc, session, "person message")

	svc.releaseWorkflowEndpointHolds(ctx, session.ID)
	require.True(t, svc.drainQueuedMessageForPromptableSession(ctx, session.ID))

	requirePrompts(t, manager, "person message")
	entries := svc.messageQueue.GetStatus(ctx, session.ID).Entries
	require.Len(t, entries, 1)
	require.True(t, entries[0].IsWorkflowEndpointHeld())
}
