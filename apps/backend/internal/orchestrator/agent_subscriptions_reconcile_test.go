package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/stretchr/testify/require"
)

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-004.6
func TestAgentSubscriptionReconcileEndsRowsForMissingResources(t *testing.T) {
	tests := []struct {
		name             string
		subscriberTaskID string
		targetKind       models.AgentSubscriptionTargetKind
		targetKey        string
		targetTaskID     string
		targetSessionID  string
		missingTaskID    string
		missingSessionID string
		wantEndReason    models.AgentSubscriptionEndReason
		wantTerminalKey  string
	}{
		{
			name:             "subscriber task deleted",
			subscriberTaskID: "missing-subscriber-task",
			targetKind:       models.AgentSubscriptionTargetSession,
			targetKey:        "session:target-session",
			targetTaskID:     "target-task",
			targetSessionID:  "target-session",
			missingTaskID:    "missing-subscriber-task",
			wantEndReason:    models.AgentSubscriptionEndSubscriberTaskArchived,
		},
		{
			name:             "target session deleted",
			subscriberTaskID: "t1",
			targetKind:       models.AgentSubscriptionTargetSession,
			targetKey:        "session:missing-target-session",
			targetTaskID:     "target-task",
			targetSessionID:  "missing-target-session",
			missingSessionID: "missing-target-session",
			wantEndReason:    models.AgentSubscriptionEndTargetEnded,
			wantTerminalKey:  "deleted",
		},
		{
			name:             "target task deleted",
			subscriberTaskID: "t1",
			targetKind:       models.AgentSubscriptionTargetTask,
			targetKey:        "task:missing-target-task",
			targetTaskID:     "missing-target-task",
			missingTaskID:    "missing-target-task",
			wantEndReason:    models.AgentSubscriptionEndTargetEnded,
			wantTerminalKey:  "deleted",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := newLifecycleDeliveryFixture(t, false)
			ctx := context.Background()
			// A busy subscriber keeps queued terminal notices pending instead of
			// racing an asynchronous auto-drain before the assertions below.
			require.NoError(t, fixture.repo.UpdateTaskSessionState(
				ctx, "s1", models.TaskSessionStateRunning, "",
			))
			subscriberSessionID := "s1"
			if test.subscriberTaskID != "t1" {
				subscriberSessionID = "missing-subscriber-session"
				require.NoError(t, fixture.repo.CreateTask(ctx, &models.Task{ID: test.subscriberTaskID, WorkspaceID: "ws1", WorkflowID: "wf1", Title: "Subscriber", State: "in_progress", Priority: "medium"}))
				require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{ID: subscriberSessionID, TaskID: test.subscriberTaskID, State: models.TaskSessionStateRunning}))
			}
			require.NoError(t, fixture.repo.CreateTask(ctx, &models.Task{ID: test.targetTaskID, WorkspaceID: "ws1", WorkflowID: "wf1", Title: "Target", State: "in_progress", Priority: "medium"}))
			if test.targetSessionID != "" {
				require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{ID: test.targetSessionID, TaskID: test.targetTaskID, State: models.TaskSessionStateRunning}))
			}
			subscription, _, err := fixture.repo.AdmitAgentSubscription(ctx, &models.AgentSubscription{
				WorkspaceID:         "ws1",
				SubscriberTaskID:    test.subscriberTaskID,
				SubscriberSessionID: subscriberSessionID,
				TargetKind:          test.targetKind,
				TargetKey:           test.targetKey,
				TargetTaskID:        test.targetTaskID,
				TargetSessionID:     test.targetSessionID,
				Events:              []string{agentSubscriptionEventFailed},
			}, agentSubscriptionMaxActive)
			require.NoError(t, err)
			if test.missingSessionID != "" {
				_, err = fixture.repo.DB().ExecContext(ctx, `DELETE FROM task_sessions WHERE id = ?`, test.missingSessionID)
				require.NoError(t, err)
			}
			if test.missingTaskID != "" {
				_, err = fixture.repo.DB().ExecContext(ctx, `DELETE FROM tasks WHERE id = ?`, test.missingTaskID)
				require.NoError(t, err)
			}

			if test.missingTaskID != "" {
				_, err := fixture.repo.GetTask(ctx, test.missingTaskID)
				require.ErrorIs(t, err, repoerrors.ErrTaskNotFound)
			}
			if test.missingSessionID != "" {
				_, err := fixture.repo.GetTaskSession(ctx, test.missingSessionID)
				require.ErrorIs(t, err, models.ErrTaskSessionNotFound)
			}

			require.NoError(t, fixture.service.reconcileAgentSubscriptions(ctx))
			stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			require.NoError(t, err)
			require.Equal(t, models.AgentSubscriptionStatusEnded, stored.Status)
			require.Equal(t, test.wantEndReason, stored.EndReason)
			if test.wantTerminalKey == "" {
				require.Nil(t, stored.Occurrences[agentSubscriptionEventEnded].Pending)
				return
			}
			terminal := stored.Occurrences[agentSubscriptionEventEnded].Pending
			require.NotNil(t, terminal)
			require.True(t, terminal.Terminal)
			require.Equal(t, test.wantTerminalKey,
				stored.Occurrences[agentSubscriptionEventEnded].LastKey)
		})
	}
}

func TestAgentSubscriptionReconcileRestoresOccurrenceRecordedBeforeCrash(t *testing.T) {
	fixture, subscription := newAgentSubscriptionDeliveryFixture(t, "failed")
	ctx := context.Background()
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "s1", models.TaskSessionStateRunning, "",
	))
	_, changed, err := fixture.repo.RecordOccurrence(
		ctx, subscription.ID, agentSubscriptionEventFailed, "failure-before-queue",
	)
	require.NoError(t, err)
	require.True(t, changed)

	require.NoError(t, fixture.service.reconcileAgentSubscriptions(ctx))
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount)
	require.Equal(t, models.AgentSubscriptionPendingStateQueued,
		stored.Occurrences[agentSubscriptionEventFailed].Pending.State)
	require.Equal(t, 1, fixture.service.messageQueue.GetStatus(ctx, "s1").Count)

	require.NoError(t, fixture.service.reconcileAgentSubscriptions(ctx))
	replayed, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, replayed.WakeCount, "reconciliation is idempotent")
	require.Equal(t, 1, fixture.service.messageQueue.GetStatus(ctx, "s1").Count)
}

func TestAgentSubscriptionReconcileReusesQueuedEntryBeforeMark(t *testing.T) {
	fixture, subscription := newAgentSubscriptionDeliveryFixture(t, "failed")
	ctx := context.Background()
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "s1", models.TaskSessionStateRunning, "",
	))
	pendingSubscription, changed, err := fixture.repo.RecordOccurrence(
		ctx, subscription.ID, agentSubscriptionEventFailed, "failure-before-mark",
	)
	require.NoError(t, err)
	require.True(t, changed)
	pending := pendingSubscription.Occurrences[agentSubscriptionEventFailed].Pending
	recipient, err := fixture.repo.GetTaskSession(ctx, "s1")
	require.NoError(t, err)
	queued, identity, err := fixture.service.queueLifecyclePrompt(
		ctx, recipient, "t1",
		fixture.service.agentSubscriptionWakeText(ctx, pendingSubscription, agentSubscriptionEventFailed, pending),
		agentSubscriptionQueueMetadata(
			pendingSubscription, agentSubscriptionEventFailed, pending.OccurrenceID, false,
		),
		agentSubscriptionCoalesceKey(subscription.ID, agentSubscriptionEventFailed),
		errTaskPRAgentInactive,
	)
	require.NoError(t, err)
	require.Equal(t, 1, fixture.service.messageQueue.GetStatus(ctx, "s1").Count)

	require.NoError(t, fixture.service.reconcileAgentSubscriptions(ctx))
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount)
	require.Equal(t, queued.ID, stored.Occurrences[agentSubscriptionEventFailed].Pending.EntryID)
	require.Equal(t, 1, fixture.service.messageQueue.GetStatus(ctx, identity.SessionID).Count)

	require.NoError(t, fixture.service.reconcileAgentSubscriptions(ctx))
	replayed, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, replayed.WakeCount)
	require.Equal(t, 1, fixture.service.messageQueue.GetStatus(ctx, identity.SessionID).Count)
}

func TestAgentSubscriptionReconcileDoesNotRepeatAlreadyDrainedOccurrence(t *testing.T) {
	fixture, subscription := newAgentSubscriptionDeliveryFixture(t, "failed")
	ctx := context.Background()
	fixture.service.messageCreator = &persistedAgentSubscriptionMessageCreator{
		serviceBackedMessageCreator: fixture.service.messageCreator.(*serviceBackedMessageCreator),
	}
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "s1", models.TaskSessionStateWaitingForInput, "",
	))
	pendingSubscription, changed, err := fixture.repo.RecordOccurrence(
		ctx, subscription.ID, agentSubscriptionEventFailed, "failure-drained-before-mark",
	)
	require.NoError(t, err)
	require.True(t, changed)
	pending := pendingSubscription.Occurrences[agentSubscriptionEventFailed].Pending
	recipient, err := fixture.repo.GetTaskSession(ctx, "s1")
	require.NoError(t, err)
	queued, identity, err := fixture.service.queueLifecyclePrompt(
		ctx, recipient, "t1",
		fixture.service.agentSubscriptionWakeText(ctx, pendingSubscription, agentSubscriptionEventFailed, pending),
		agentSubscriptionQueueMetadata(
			pendingSubscription, agentSubscriptionEventFailed, pending.OccurrenceID, false,
		),
		agentSubscriptionCoalesceKey(subscription.ID, agentSubscriptionEventFailed),
		errTaskPRAgentInactive,
	)
	require.NoError(t, err)
	require.NoError(t, fixture.service.messageQueue.SetAutoRunForSession(ctx, identity, true))
	reserved, ok, _, err := fixture.service.messageQueue.ReserveQueuedWithAutoRunForSession(ctx, identity)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, queued.ID, reserved.ID)
	reservation := fixture.service.markQueuedDispatchInFlightWithIdentityLocked(
		ctx, identity, reserved.ID, reserved,
	)
	fixture.service.executeQueuedMessageWithReservation("s1", reserved, reservation)
	require.Equal(t, 1, fixture.calls)
	require.Equal(t, 1, fixture.count(t, "task_session_messages"))

	require.NoError(t, fixture.service.reconcileAgentSubscriptions(ctx))
	require.NoError(t, fixture.service.reconcileAgentSubscriptions(ctx))
	replayed, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.Nil(t, replayed.Occurrences[agentSubscriptionEventFailed].Pending)
	require.EqualValues(t, 0, replayed.WakeCount, "dispatch raced ahead of the durable mark")
	require.Equal(t, 1, fixture.calls, "reconciliation must not redeliver the cleared occurrence")
}

type persistedAgentSubscriptionMessageCreator struct {
	*serviceBackedMessageCreator
}

func (m *persistedAgentSubscriptionMessageCreator) CreateUserMessageIdempotent(
	ctx context.Context,
	messageID, taskID, content, sessionID, turnID string,
	metadata map[string]interface{},
) error {
	_, err := m.svc.CreateMessageIdempotent(ctx, messageID, &taskservice.CreateMessageRequest{
		TaskSessionID: sessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		Content:       content,
		AuthorType:    string(models.MessageAuthorUser),
		Type:          string(models.MessageTypeMessage),
		Metadata:      metadata,
	})
	return err
}

func TestAgentSubscriptionReconcileRecoversEventsAndTerminalNoticeOnce(t *testing.T) {
	fixture, subscription := newAgentSubscriptionDeliveryFixture(t, "settled")
	ctx := context.Background()
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "target-session", models.TaskSessionStateWaitingForInput, "",
	))
	require.NoError(t, fixture.repo.CreateTurn(ctx, &models.Turn{
		ID: "offline-turn", TaskID: "target-task", TaskSessionID: "target-session",
		StartedAt: time.Now().UTC(), CompletedAt: timePointer(time.Now().UTC()),
	}))

	require.NoError(t, fixture.service.reconcileAgentSubscriptions(ctx))
	require.NoError(t, fixture.service.reconcileAgentSubscriptions(ctx))
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	settledPending := stored.Occurrences[agentSubscriptionEventSettled].Pending
	require.NotNil(t, settledPending)
	require.Equal(t, models.AgentSubscriptionPendingStatePending, settledPending.State)
	require.EqualValues(t, 0, stored.WakeCount)

	require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "replacement-session", TaskID: "t1", State: models.TaskSessionStateIdle,
	}))
	fixture.service.onAgentSubscriptionSignal(ctx, "t1", "replacement-session")

	stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount)
	require.Equal(t, "replacement-session", stored.LastRecipientSessionID)

	// Keep the recipient busy so the queued terminal notice stays pending while
	// the assertions below inspect it instead of racing an async auto-drain.
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "replacement-session", models.TaskSessionStateRunning, "",
	))
	require.NoError(t, fixture.repo.ArchiveTask(ctx, "target-task"))
	require.NoError(t, fixture.service.reconcileAgentSubscriptions(ctx))
	ended, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.Equal(t, models.AgentSubscriptionStatusEnded, ended.Status)
	require.Equal(t, models.AgentSubscriptionEndTargetEnded, ended.EndReason)
	require.EqualValues(t, 2, ended.WakeCount)
	require.True(t, ended.Occurrences[agentSubscriptionEventEnded].Pending.Terminal)

	require.NoError(t, fixture.service.reconcileAgentSubscriptions(ctx))
	replayed, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 2, replayed.WakeCount, "the second reconciliation must not queue another notice")
}
