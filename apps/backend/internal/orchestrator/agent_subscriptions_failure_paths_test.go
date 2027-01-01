package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/stretchr/testify/require"
)

type agentSubscriptionGetTaskFailureRepo struct {
	Repository *sqliterepo.Repository
	taskID     string
	err        error
	remaining  int
}

func (r *agentSubscriptionGetTaskFailureRepo) GetTask(
	ctx context.Context,
	taskID string,
) (*models.Task, error) {
	if taskID == r.taskID && r.remaining > 0 {
		r.remaining--
		return nil, r.err
	}
	return r.Repository.GetTask(ctx, taskID)
}

type agentSubscriptionClearFailureRepo struct {
	Repository *sqliterepo.Repository
	err        error
	remaining  int
}

func (r *agentSubscriptionClearFailureRepo) ClearAgentSubscriptionOccurrence(
	ctx context.Context,
	subscriptionID, event, occurrenceID string,
) (bool, error) {
	if r.remaining > 0 {
		r.remaining--
		return false, r.err
	}
	return r.Repository.ClearAgentSubscriptionOccurrence(ctx, subscriptionID, event, occurrenceID)
}

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-004.1, AC-TASKS-AGENT-SUBSCRIPTIONS-004.6
func TestAgentSubscriptionDispatchRetriesTransientReadAndClearErrors(t *testing.T) {
	for _, failure := range []string{"target read", "occurrence clear"} {
		t.Run(failure, func(t *testing.T) {
			fixture, subscription := newAgentSubscriptionDeliveryFixture(t, agentSubscriptionEventFailed)
			ctx := context.Background()
			require.NoError(t, fixture.repo.UpdateTaskSessionState(
				ctx, "s1", models.TaskSessionStateWaitingForInput, "",
			))
			recorded, _, err := fixture.service.recordAgentSubscriptionOccurrence(
				ctx, subscription.ID, agentSubscriptionEventFailed, "failure-1",
			)
			require.NoError(t, err)
			pending := agentSubscriptionPending(recorded, agentSubscriptionEventFailed)
			require.NotNil(t, pending)
			identity, err := fixture.service.messageQueue.ResolveSessionIdentity(ctx, "t1", "s1")
			require.NoError(t, err)
			queued := queueAgentSubscriptionNotice(
				t, fixture, identity, recorded, agentSubscriptionEventFailed, pending.OccurrenceID, false,
			)
			_, changed, err := fixture.repo.MarkOccurrenceQueued(
				ctx, subscription.ID, agentSubscriptionEventFailed, pending.OccurrenceID,
				"s1", queued.ID, time.Now().UTC(),
			)
			require.NoError(t, err)
			require.True(t, changed)

			temporaryErr := errors.New("temporary subscription dispatch read failure")
			switch failure {
			case "target read":
				fixture.service.repo = newRepoDouble(&agentSubscriptionGetTaskFailureRepo{
					Repository: fixture.repo, taskID: "t1", err: temporaryErr, remaining: 1,
				})
			case "occurrence clear":
				fixture.service.repo = newRepoDouble(&agentSubscriptionClearFailureRepo{
					Repository: fixture.repo, err: temporaryErr, remaining: 1,
				})
			}

			require.False(t, fixture.service.guardAgentSubscriptionDispatch(ctx, identity, queued))
			require.Len(t, fixture.service.messageQueue.GetStatus(ctx, "s1").Entries, 1,
				"transient errors must release, not discard, the queued wake")
			stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			require.NoError(t, err)
			require.Equal(t, models.AgentSubscriptionPendingStateQueued,
				stored.Occurrences[agentSubscriptionEventFailed].Pending.State)

			fixture.service.repo = fixture.repo
			retryAt := stored.Occurrences[agentSubscriptionEventFailed].Pending.NextRetryAt
			require.NotNil(t, retryAt)
			fixture.service.agentSubscriptionRetryClock = func() time.Time { return *retryAt }
			status := fixture.service.messageQueue.GetStatus(ctx, "s1")
			retry, ok, _, err := fixture.service.messageQueue.ReserveQueuedForDeliveryWithAutoRunForSession(ctx, identity)
			require.NoError(t, err)
			require.True(t, ok)
			require.Equal(t, status.Entries[0].ID, retry.ID)
			fixture.execute(t, retry)

			require.Equal(t, 1, fixture.calls, "the released wake must reach the prompt transport")
			require.Empty(t, fixture.service.messageQueue.GetStatus(ctx, "s1").Entries)
			stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			require.NoError(t, err)
			require.Nil(t, stored.Occurrences[agentSubscriptionEventFailed].Pending)
		})
	}
}

func queueAgentSubscriptionOccurrence(
	t *testing.T,
	fixture *lifecycleDeliveryFixture,
	subscription *models.AgentSubscription,
	event, key string,
	terminal bool,
) (*messagequeue.QueuedMessage, messagequeue.QueueSessionIdentity) {
	t.Helper()
	ctx := context.Background()
	var (
		recorded *models.AgentSubscription
		err      error
	)
	if terminal {
		recorded, _, err = fixture.repo.EndAgentSubscription(
			ctx, subscription.ID, models.AgentSubscriptionEndTargetEnded, event, key,
		)
	} else {
		recorded, _, err = fixture.service.recordAgentSubscriptionOccurrence(
			ctx, subscription.ID, event, key,
		)
	}
	require.NoError(t, err)
	pending := agentSubscriptionPending(recorded, event)
	require.NotNil(t, pending)
	identity, err := fixture.service.messageQueue.ResolveSessionIdentity(ctx, "t1", "s1")
	require.NoError(t, err)
	queued := queueAgentSubscriptionNotice(
		t, fixture, identity, recorded, event, pending.OccurrenceID, terminal,
	)
	_, changed, err := fixture.repo.MarkOccurrenceQueued(
		ctx, subscription.ID, event, pending.OccurrenceID, "s1", queued.ID, time.Now().UTC(),
	)
	require.NoError(t, err)
	require.True(t, changed)
	return queued, identity
}

func queueAgentSubscriptionNotice(
	t *testing.T,
	fixture *lifecycleDeliveryFixture,
	identity messagequeue.QueueSessionIdentity,
	subscription *models.AgentSubscription,
	event, occurrenceID string,
	terminal bool,
) *messagequeue.QueuedMessage {
	t.Helper()
	ctx := context.Background()
	queued, _, accepted, err := fixture.service.messageQueue.QueueLifecycleMessageWithCoalesceKeyForSession(
		ctx, identity, "subscription notice", "", messagequeue.QueuedByWorkflow,
		false, nil, agentSubscriptionQueueMetadata(subscription, event, occurrenceID, terminal),
		agentSubscriptionCoalesceKey(subscription.ID, event), true,
	)
	require.NoError(t, err)
	require.True(t, accepted)
	require.NoError(t, fixture.service.messageQueue.SetAutoRunForSession(ctx, identity, true))
	reserved, ok, _, err := fixture.service.messageQueue.ReserveQueuedWithAutoRunForSession(ctx, identity)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, queued.ID, reserved.ID)
	return reserved
}

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-002.2, AC-TASKS-AGENT-SUBSCRIPTIONS-004.5
func TestDiscardedTerminalSubscriptionNoticeClearsSettlingBlocker(t *testing.T) {
	fixture, terminal, settledWatch := newTerminalSettlementFixture(t)
	ctx := context.Background()
	queued, identity := queueAgentSubscriptionOccurrence(
		t, fixture, terminal, agentSubscriptionEventEnded, "completed", true,
	)
	require.NoError(t, fixture.service.evaluateAgentSubscriptionSession(ctx, "t1", "s1"))
	assertSubscriptionWakeCount(t, fixture, settledWatch.ID, 0)

	fixture.service.discardAgentSubscriptionReservation(ctx, identity, queued, "ended")

	ended, err := fixture.repo.GetAgentSubscription(ctx, terminal.ID)
	require.NoError(t, err)
	require.Nil(t, ended.Occurrences[agentSubscriptionEventEnded].Pending)
	assertSubscriptionWakeCount(t, fixture, settledWatch.ID, 1)
}

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-002.2, AC-TASKS-AGENT-SUBSCRIPTIONS-004.5
func TestRemovedTerminalSubscriptionNoticeClearsSettlingBlocker(t *testing.T) {
	fixture, terminal, settledWatch := newTerminalSettlementFixture(t)
	ctx := context.Background()
	recorded, _, err := fixture.repo.EndAgentSubscription(
		ctx, terminal.ID, models.AgentSubscriptionEndTargetEnded,
		agentSubscriptionEventEnded, "completed",
	)
	require.NoError(t, err)
	pending := agentSubscriptionPending(recorded, agentSubscriptionEventEnded)
	require.NotNil(t, pending)
	entry, err := fixture.service.messageQueue.QueueMessageWithMetadata(
		ctx, "s1", "t1", "terminal notice", "", messagequeue.QueuedByWorkflow,
		false, nil, agentSubscriptionQueueMetadata(
			recorded, agentSubscriptionEventEnded, pending.OccurrenceID, true,
		),
	)
	require.NoError(t, err)
	_, changed, err := fixture.repo.MarkOccurrenceQueued(
		ctx, terminal.ID, agentSubscriptionEventEnded, pending.OccurrenceID,
		"s1", entry.ID, time.Now().UTC(),
	)
	require.NoError(t, err)
	require.True(t, changed)
	require.NoError(t, fixture.service.evaluateAgentSubscriptionSession(ctx, "t1", "s1"))
	assertSubscriptionWakeCount(t, fixture, settledWatch.ID, 0)

	eventBus := bus.NewMemoryEventBus(testLogger())
	fixture.service.eventBus = eventBus
	fixture.service.subscribeAgentSubscriptionEvents()
	identity, err := fixture.service.messageQueue.ResolveSessionIdentity(ctx, "t1", "s1")
	require.NoError(t, err)
	_, err = fixture.service.messageQueue.RemoveEntryForSession(ctx, identity, entry.ID)
	require.NoError(t, err)
	require.NoError(t, eventBus.Publish(
		ctx, events.MessageQueueStatusChanged,
		bus.NewEvent(events.MessageQueueStatusChanged, "test", map[string]any{
			"task_id": "t1", "session_id": "s1",
		}),
	))

	ended, err := fixture.repo.GetAgentSubscription(ctx, terminal.ID)
	require.NoError(t, err)
	require.Nil(t, ended.Occurrences[agentSubscriptionEventEnded].Pending)
	assertSubscriptionWakeCount(t, fixture, settledWatch.ID, 1)
}

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-002.2, AC-TASKS-AGENT-SUBSCRIPTIONS-004.1
func TestReservedTerminalNoticeRemainsBlockerOnQueueStatus(t *testing.T) {
	fixture, terminal, settledWatch := newTerminalSettlementFixture(t)
	ctx := context.Background()
	queued, identity := queueAgentSubscriptionOccurrence(
		t, fixture, terminal, agentSubscriptionEventEnded, "completed", true,
	)
	eventBus := bus.NewMemoryEventBus(testLogger())
	fixture.service.eventBus = eventBus
	fixture.service.subscribeAgentSubscriptionEvents()

	require.NoError(t, eventBus.Publish(
		ctx, events.MessageQueueStatusChanged,
		bus.NewEvent(events.MessageQueueStatusChanged, "test", map[string]any{
			"task_id": identity.TaskID, "session_id": identity.SessionID,
		}),
	))

	stored, err := fixture.repo.GetAgentSubscription(ctx, terminal.ID)
	require.NoError(t, err)
	require.NotNil(t, stored.Occurrences[agentSubscriptionEventEnded].Pending,
		"a reserved terminal entry is still in the queue")
	assertSubscriptionWakeCount(t, fixture, settledWatch.ID, 0)
	entries, err := fixture.service.messageQueue.ListEntries(ctx, identity.SessionID)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, queued.ID, entries[0].ID)
}

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-002.2, AC-TASKS-AGENT-SUBSCRIPTIONS-004.1
func TestReservedTerminalNoticeSettlesOnlyAfterItsTurnCompletes(t *testing.T) {
	fixture, terminal, settledWatch := newTerminalSettlementFixture(t)
	ctx := context.Background()
	queued, identity := queueAgentSubscriptionOccurrence(
		t, fixture, terminal, agentSubscriptionEventEnded, "completed", true,
	)
	eventBus := bus.NewMemoryEventBus(testLogger())
	fixture.service.eventBus = eventBus
	fixture.service.subscribeAgentSubscriptionEvents()
	changedEvents := 0
	_, err := eventBus.Subscribe(events.AgentSubscriptionChanged, func(context.Context, *bus.Event) error {
		changedEvents++
		return nil
	})
	require.NoError(t, err)
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, identity.SessionID, models.TaskSessionStateRunning, "",
	))
	require.NoError(t, fixture.repo.CreateTurn(ctx, &models.Turn{
		ID: "terminal-notice-turn", TaskID: identity.TaskID,
		TaskSessionID: identity.SessionID, StartedAt: now,
	}))

	require.True(t, fixture.service.guardAgentSubscriptionDispatch(ctx, identity, queued))
	assertSubscriptionWakeCount(t, fixture, settledWatch.ID, 0)
	require.Zero(t, changedEvents,
		"successful dispatch admission must not trigger settlement evaluation")
	blocked, err := fixture.service.agentSubscriptionSessionBlocked(ctx, identity.SessionID)
	require.NoError(t, err)
	require.True(t, blocked, "the reserved notice blocks settlement after dispatch admission")

	require.NoError(t, fixture.service.messageQueue.AcknowledgeQueuedForSession(
		ctx, identity, queued,
	))
	require.NoError(t, fixture.repo.CompleteTurn(ctx, "terminal-notice-turn"))
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, identity.SessionID, models.TaskSessionStateWaitingForInput, "",
	))
	fixture.service.onAgentSubscriptionSignal(ctx, identity.TaskID, identity.SessionID)
	assertSubscriptionWakeCount(t, fixture, settledWatch.ID, 1)
}

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-004.4
func TestTaskTransferCleanupRemovesQueuedSubscriptionEntries(t *testing.T) {
	for _, side := range []string{"subscriber", "target"} {
		t.Run(side, func(t *testing.T) {
			fixture := newLifecycleDeliveryFixture(t, false)
			ctx := context.Background()
			subscriberTaskID, subscriberSessionID := "t1", "s1"
			targetTaskID, targetKey := "transfer-target", "task:transfer-target"
			transferTaskID := "t1"
			if side == "target" {
				subscriberTaskID, subscriberSessionID = "transfer-subscriber", "transfer-subscriber-session"
				targetTaskID, targetKey = "t1", "task:t1"
				require.NoError(t, fixture.repo.CreateTask(ctx, &models.Task{
					ID: subscriberTaskID, WorkspaceID: "ws1", WorkflowID: "wf1",
					Title: "Subscriber", State: "in_progress", Priority: "medium",
				}))
				require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
					ID: subscriberSessionID, TaskID: subscriberTaskID,
					State: models.TaskSessionStateRunning,
				}))
			} else {
				require.NoError(t, fixture.repo.CreateTask(ctx, &models.Task{
					ID: targetTaskID, WorkspaceID: "ws1", WorkflowID: "wf1",
					Title: "Target", State: "in_progress", Priority: "medium",
				}))
			}
			subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
				WorkspaceID: "ws1", SubscriberTaskID: subscriberTaskID,
				SubscriberSessionID: subscriberSessionID,
				TargetKind:          models.AgentSubscriptionTargetTask, TargetKey: targetKey,
				TargetTaskID: targetTaskID, Events: []string{agentSubscriptionEventFailed},
			})
			require.NoError(t, err)
			recorded, _, err := fixture.service.recordAgentSubscriptionOccurrence(
				ctx, subscription.ID, agentSubscriptionEventFailed, "transfer-failure",
			)
			require.NoError(t, err)
			pending := agentSubscriptionPending(recorded, agentSubscriptionEventFailed)
			require.NotNil(t, pending)
			queued, err := fixture.service.messageQueue.QueueMessageWithMetadata(
				ctx, subscriberSessionID, subscriberTaskID, "subscription wake", "",
				messagequeue.QueuedByWorkflow, false, nil,
				agentSubscriptionQueueMetadata(
					recorded, agentSubscriptionEventFailed, pending.OccurrenceID, false,
				),
			)
			require.NoError(t, err)
			_, changed, err := fixture.repo.MarkOccurrenceQueued(
				ctx, subscription.ID, agentSubscriptionEventFailed, pending.OccurrenceID,
				subscriberSessionID, queued.ID, time.Now().UTC(),
			)
			require.NoError(t, err)
			require.True(t, changed)
			require.NoError(t, fixture.repo.DB().QueryRowContext(ctx, `
				UPDATE agent_subscriptions
				SET status = 'ended', end_reason = 'task_transferred',
					ended_at = CURRENT_TIMESTAMP, revision = revision + 1
				WHERE id = ?
				RETURNING id
			`, subscription.ID).Scan(new(string)))

			eventBus := &recordingEventBus{}
			fixture.service.eventBus = eventBus
			require.NoError(t, fixture.service.handleAgentSubscriptionTaskUpdated(
				ctx, bus.NewEvent(events.TaskUpdated, "test", map[string]any{
					"task_id": transferTaskID, "source_workspace_id": "ws1",
					"agent_subscriptions": []models.TaskTransferAgentSubscriptionReceipt{{
						ID: subscription.ID, WorkspaceID: subscription.WorkspaceID,
						SubscriberTaskID:    subscriberTaskID,
						SubscriberSessionID: subscriberSessionID,
						TargetTaskID:        targetTaskID, TargetKind: subscription.TargetKind,
						Status:    models.AgentSubscriptionStatusEnded,
						EndReason: models.AgentSubscriptionEndTaskTransferred,
						Revision:  subscription.Revision + 1,
						Pending: []models.TaskTransferAgentSubscriptionPendingReceipt{{
							Event:              agentSubscriptionEventFailed,
							OccurrenceID:       pending.OccurrenceID,
							RecipientSessionID: subscriberSessionID,
							EntryID:            queued.ID,
						}},
					}},
				}),
			))

			require.Empty(t, fixture.service.messageQueue.GetStatus(ctx, subscriberSessionID).Entries)
			ended, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			require.NoError(t, err)
			require.Nil(t, ended.Occurrences[agentSubscriptionEventFailed].Pending)
			published := false
			for _, event := range eventBus.events {
				if event.subject != events.AgentSubscriptionChanged {
					continue
				}
				payload, _ := event.event.Data.(map[string]interface{})
				if eventSubscriptionID, _ := payload["subscription_id"].(string); eventSubscriptionID == subscription.ID {
					published = true
				}
			}
			require.True(t, published, "the ended subscription must publish after transfer")
		})
	}
}

func newTerminalSettlementFixture(
	t *testing.T,
) (*lifecycleDeliveryFixture, *models.AgentSubscription, *models.AgentSubscription) {
	t.Helper()
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	require.NoError(t, fixture.repo.CreateTask(ctx, &models.Task{
		ID: "terminal-target-task", WorkspaceID: "ws1", WorkflowID: "wf1",
		Title: "Terminal target", State: "in_progress", Priority: "medium",
	}))
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "terminal-target-session", TaskID: "terminal-target-task",
		State: models.TaskSessionStateRunning,
	}))
	terminal, _, err := fixture.repo.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetSession,
		TargetKey:  "session:terminal-target-session", TargetTaskID: "terminal-target-task",
		TargetSessionID: "terminal-target-session", Events: []string{agentSubscriptionEventFailed},
		Mode: models.AgentSubscriptionModeWait,
	}, agentSubscriptionMaxActive)
	require.NoError(t, err)
	require.NoError(t, fixture.repo.CreateTurn(ctx, &models.Turn{
		ID: "settled-subscriber-turn", TaskID: "t1", TaskSessionID: "s1",
		StartedAt: time.Now().UTC(), CompletedAt: timePointer(time.Now().UTC()),
	}))

	require.NoError(t, fixture.repo.CreateTask(ctx, &models.Task{
		ID: "observer-task", WorkspaceID: "ws1", WorkflowID: "wf1",
		Title: "Observer", State: "in_progress", Priority: "medium",
	}))
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "observer-session", TaskID: "observer-task", State: models.TaskSessionStateRunning,
	}))
	settledWatch, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "observer-task", SubscriberSessionID: "observer-session",
		TargetKind: models.AgentSubscriptionTargetSession, TargetKey: "session:s1",
		TargetTaskID: "t1", TargetSessionID: "s1", Events: []string{agentSubscriptionEventSettled},
	})
	require.NoError(t, err)
	return fixture, terminal, settledWatch
}

func assertSubscriptionWakeCount(
	t *testing.T,
	fixture *lifecycleDeliveryFixture,
	subscriptionID string,
	want int64,
) {
	t.Helper()
	stored, err := fixture.repo.GetAgentSubscription(context.Background(), subscriptionID)
	require.NoError(t, err)
	require.Equal(t, want, stored.WakeCount)
}
