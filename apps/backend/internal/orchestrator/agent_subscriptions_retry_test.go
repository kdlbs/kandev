package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"

	"github.com/stretchr/testify/require"
)

func TestAgentSubscriptionRetryPersistsGuardFailure(t *testing.T) {
	fixture, subscription := newAgentSubscriptionDeliveryFixture(t, agentSubscriptionEventFailed)
	ctx := context.Background()
	queued, identity := queueAgentSubscriptionOccurrence(t, fixture, subscription, agentSubscriptionEventFailed, "failure-1", false)
	fixture.service.repo = newRepoDouble(&agentSubscriptionGetTaskFailureRepo{
		Repository: fixture.repo, taskID: "t1", err: errors.New("temporary failure"), remaining: 1,
	})
	require.False(t, fixture.service.guardAgentSubscriptionDispatch(ctx, identity, queued))
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	encoded, err := json.Marshal(stored.Occurrences[agentSubscriptionEventFailed].Pending)
	require.NoError(t, err)
	var pending map[string]any
	require.NoError(t, json.Unmarshal(encoded, &pending))
	require.EqualValues(t, 1, pending["retry_attempt"])
	require.NotEmpty(t, pending["next_retry_at"])
}

func TestAgentSubscriptionRetryRecoversAutomaticallyAfterDeadline(t *testing.T) {
	for _, clearMarker := range []bool{false, true} {
		name := "retained marker"
		if clearMarker {
			name = "cleared marker"
		}
		t.Run(name, func(t *testing.T) {
			fixture, subscription := newAgentSubscriptionDeliveryFixture(t, agentSubscriptionEventFailed)
			ctx := t.Context()
			require.NoError(t, fixture.repo.UpdateTaskSessionState(ctx, "s1", models.TaskSessionStateWaitingForInput, ""))
			queued, identity := queueAgentSubscriptionOccurrence(t, fixture, subscription, agentSubscriptionEventFailed, "auto-retry", false)
			if clearMarker {
				current, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
				require.NoError(t, err)
				changed, err := fixture.repo.ClearAgentSubscriptionOccurrence(ctx, subscription.ID, agentSubscriptionEventFailed, agentSubscriptionPending(current, agentSubscriptionEventFailed).OccurrenceID)
				require.NoError(t, err)
				require.True(t, changed)
			}
			fixture.service.repo = newRepoDouble(&agentSubscriptionGetTaskFailureRepo{
				Repository: fixture.repo, taskID: "t1", err: errors.New("temporary failure"), remaining: 1,
			})
			require.False(t, fixture.service.guardAgentSubscriptionDispatch(ctx, identity, queued))
			fixture.service.repo = fixture.repo
			stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			require.NoError(t, err)
			pending := agentSubscriptionPending(stored, agentSubscriptionEventFailed)
			require.NotNil(t, pending)
			require.Equal(t, 5*time.Second, pending.NextRetryAt.Sub(*pending.FirstRetryAt))
			fixture.service.agentSubscriptionRetryClock = func() time.Time { return pending.NextRetryAt.Add(-time.Nanosecond) }
			require.NoError(t, fixture.service.recoverAgentSubscriptionWakes(ctx, false))
			require.False(t, fixture.service.isQueuedDispatchInFlight(identity.SessionID))
			require.Zero(t, fixture.calls)
			// Ordinary queue consumption uses the same due-time guard as recovery.
			early, ok, _, err := fixture.service.messageQueue.ReserveQueuedForDeliveryWithAutoRunForSession(ctx, identity)
			require.NoError(t, err)
			require.True(t, ok)
			fixture.execute(t, early)
			require.Zero(t, fixture.calls)
			fixture.service.agentSubscriptionRetryClock = func() time.Time { return *pending.NextRetryAt }
			transported := make(chan struct{}, 1)
			fixture.atTransport = func() { transported <- struct{}{} }
			require.NoError(t, fixture.service.recoverAgentSubscriptionWakes(ctx, false))
			select {
			case <-transported:
			case <-time.After(5 * time.Second):
				t.Fatal("wake did not reach transport without an external event")
			}
			require.Eventually(t, func() bool { return !fixture.service.isQueuedDispatchInFlight(identity.SessionID) }, 5*time.Second, 10*time.Millisecond)
			require.Equal(t, 1, fixture.calls)
			require.Empty(t, fixture.service.messageQueue.GetStatus(ctx, identity.SessionID).Entries)
			stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			require.NoError(t, err)
			require.Nil(t, agentSubscriptionPending(stored, agentSubscriptionEventFailed))
		})
	}
}

func TestAgentSubscriptionRetryCancelledAndSuperseded(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		for _, supersede := range []bool{false, true} {
			name := fmt.Sprintf("passthrough=%t/superseded=%t", passthrough, supersede)
			t.Run(name, func(t *testing.T) {
				fixture, subscription := newAgentSubscriptionDeliveryFixture(t, agentSubscriptionEventFailed)
				ctx := t.Context()
				require.NoError(t, fixture.repo.UpdateTaskSessionState(ctx, "s1", models.TaskSessionStateWaitingForInput, ""))
				fixture.manager.isPassthrough = passthrough
				queued, identity := queueAgentSubscriptionOccurrence(t, fixture, subscription, agentSubscriptionEventFailed, "stale-retry", false)
				fixture.service.repo = newRepoDouble(&agentSubscriptionGetTaskFailureRepo{
					Repository: fixture.repo, taskID: "t1", err: errors.New("temporary failure"), remaining: 1,
				})
				require.False(t, fixture.service.guardAgentSubscriptionDispatch(ctx, identity, queued))
				fixture.service.repo = fixture.repo
				if supersede {
					_, changed, err := fixture.repo.RecordOccurrence(ctx, subscription.ID, agentSubscriptionEventFailed, "successor")
					require.NoError(t, err)
					require.True(t, changed)
				} else {
					_, changed, err := fixture.repo.EndAgentSubscription(ctx, subscription.ID, models.AgentSubscriptionEndRemovedByUser, "", "")
					require.NoError(t, err)
					require.True(t, changed)
				}
				retry, ok, _, err := fixture.service.messageQueue.ReserveQueuedForDeliveryWithAutoRunForSession(ctx, identity)
				require.NoError(t, err)
				require.True(t, ok)
				if passthrough {
					reservation := fixture.service.markQueuedDispatchInFlightWithIdentityLocked(ctx, identity, retry.ID, retry)
					fixture.service.executeQueuedPassthroughMessageWithReservation(identity, retry, reservation)
				} else {
					fixture.execute(t, retry)
				}
				require.Zero(t, fixture.calls)
				require.Empty(t, fixture.manager.passthroughStdinCalls)
				require.Empty(t, fixture.service.messageQueue.GetStatus(ctx, "s1").Entries)
				stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
				require.NoError(t, err)
				if supersede {
					require.Contains(t, agentSubscriptionPending(stored, agentSubscriptionEventFailed).OccurrenceID, "successor")
				}
			})
		}
	}
}

type unavailableAgentSubscriptionRetryStore struct {
	Repository *sqliterepo.Repository
}

func (r *unavailableAgentSubscriptionRetryStore) GetTask(context.Context, string) (*models.Task, error) {
	return nil, errors.New("temporarily unavailable")
}

func (r *unavailableAgentSubscriptionRetryStore) SetAgentSubscriptionRetry(context.Context, string, string, int64, models.AgentSubscriptionPendingOccurrence) (*models.AgentSubscription, bool, error) {
	return nil, false, errors.New("temporarily unavailable")
}

func TestAgentSubscriptionRetryFindsQueueWithoutRetryMetadata(t *testing.T) {
	fixture, subscription := newAgentSubscriptionDeliveryFixture(t, agentSubscriptionEventFailed)
	ctx := t.Context()
	require.NoError(t, fixture.repo.UpdateTaskSessionState(ctx, "s1", models.TaskSessionStateWaitingForInput, ""))
	queued, identity := queueAgentSubscriptionOccurrence(t, fixture, subscription, agentSubscriptionEventFailed, "storage-outage", false)
	occurrenceID, _ := queued.Metadata["occurrence_id"].(string)
	cleared, err := fixture.repo.ClearAgentSubscriptionOccurrence(ctx, subscription.ID, agentSubscriptionEventFailed, occurrenceID)
	require.NoError(t, err)
	require.True(t, cleared)
	fixture.service.repo = newRepoDouble(&unavailableAgentSubscriptionRetryStore{Repository: fixture.repo})
	require.False(t, fixture.service.guardAgentSubscriptionDispatch(ctx, identity, queued))
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.Nil(t, agentSubscriptionPending(stored, agentSubscriptionEventFailed))
	fixture.service.repo = fixture.repo
	transported := make(chan struct{}, 1)
	fixture.atTransport = func() { transported <- struct{}{} }
	require.NoError(t, fixture.service.recoverAgentSubscriptionWakes(ctx, false))
	select {
	case <-transported:
	case <-time.After(5 * time.Second):
		t.Fatal("retained queue entry was not rediscovered after storage recovery")
	}
	require.Eventually(t, func() bool { return !fixture.service.isQueuedDispatchInFlight(identity.SessionID) }, 5*time.Second, 10*time.Millisecond)
	require.Equal(t, 1, fixture.calls)
	require.Empty(t, fixture.service.messageQueue.GetStatus(ctx, identity.SessionID).Entries)
}

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-004.7, AC-TASKS-AGENT-SUBSCRIPTIONS-004.8
func TestAgentSubscriptionRetryRecoversAfterRecipientReplacement(t *testing.T) {
	tests := []struct {
		name             string
		replaceRecipient bool
		discardEntry     bool
		admitted         bool
	}{
		{name: "orphaned reservation is reclaimed"},
		{name: "queue row removed after replacement", replaceRecipient: true, discardEntry: true},
		{name: "admitted occurrence survives replacement", replaceRecipient: true, admitted: true},
		{name: "admitted occurrence survives replacement after queue removal", replaceRecipient: true, discardEntry: true, admitted: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture, subscription := newAgentSubscriptionDeliveryFixture(t, agentSubscriptionEventFailed)
			ctx := t.Context()
			require.NoError(t, fixture.repo.UpdateTaskSessionState(
				ctx, "s1", models.TaskSessionStateWaitingForInput, "",
			))
			queued, oldIdentity := queueAgentSubscriptionOccurrence(
				t, fixture, subscription, agentSubscriptionEventFailed, "recipient-replaced", false,
			)
			require.True(t, queued.IsReservedDelivery())
			identity := oldIdentity
			if test.admitted {
				current, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
				require.NoError(t, err)
				pending := agentSubscriptionPending(current, agentSubscriptionEventFailed)
				require.NotNil(t, pending)
				cleared, err := fixture.repo.ClearAgentSubscriptionOccurrence(
					ctx, subscription.ID, agentSubscriptionEventFailed, pending.OccurrenceID,
				)
				require.NoError(t, err)
				require.True(t, cleared)
			}
			if test.replaceRecipient {
				_, err := fixture.repo.DB().ExecContext(
					ctx,
					`UPDATE task_sessions SET queue_incarnation_id = ? WHERE id = ?`,
					"replacement-incarnation", oldIdentity.SessionID,
				)
				require.NoError(t, err)
				identity, err = fixture.service.messageQueue.ResolveSessionIdentity(
					ctx, oldIdentity.TaskID, oldIdentity.SessionID,
				)
				require.NoError(t, err)
				require.NotEqual(t, oldIdentity.SessionIncarnationID, identity.SessionIncarnationID)
				if test.discardEntry {
					fixture.service.discardLifecycleReservationForReplacedSession(
						ctx, queued, oldIdentity,
					)
					_, err = fixture.service.messageQueue.FindEntryByID(ctx, queued.ID)
					require.ErrorIs(t, err, messagequeue.ErrEntryNotFound)
				}
			}

			oldService := fixture.service
			fresh := createTestServiceWithAgent(
				fixture.repo, newQueueTestStepGetter("step1"), newMockTaskRepo(), fixture.manager,
			)
			db := sqlx.NewDb(fixture.repo.DB(), "sqlite3")
			queueRepo, err := messagequeue.NewSQLiteRepository(db, db)
			require.NoError(t, err)
			fresh.messageQueue = messagequeue.NewService(
				queueRepo, messagequeue.DefaultMaxPerSession, testLogger(),
			)
			fresh.SetTurnService(oldService.turnService)
			fresh.messageCreator, fresh.executor = oldService.messageCreator, oldService.executor
			t.Cleanup(fresh.cancelAllTransientRetries)

			transported := make(chan struct{}, 1)
			fixture.atTransport = func() { transported <- struct{}{} }
			require.NoError(t, fresh.recoverAgentSubscriptionWakes(ctx, false))
			select {
			case <-transported:
			case <-time.After(5 * time.Second):
				t.Fatal("subscription wake was not recovered from its durable occurrence")
			}
			require.Eventually(t, func() bool {
				return !fresh.isQueuedDispatchInFlight(identity.SessionID)
			}, 5*time.Second, 10*time.Millisecond)
			require.Equal(t, 1, fixture.calls)
			require.Empty(t, fresh.messageQueue.GetStatus(ctx, identity.SessionID).Entries)
			stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			require.NoError(t, err)
			require.Nil(t, agentSubscriptionPending(stored, agentSubscriptionEventFailed))
			require.Equal(t, "recipient-replaced", stored.Occurrences[agentSubscriptionEventFailed].LastKey)
			if test.replaceRecipient {
				require.Equal(t, int64(2), stored.WakeCount)
			} else {
				require.Equal(t, int64(1), stored.WakeCount)
			}
		})
	}
}

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-004.5, AC-TASKS-AGENT-SUBSCRIPTIONS-004.7
func TestRemovedTerminalNoticeStaysClearedAfterStaleReservationDiscard(t *testing.T) {
	fixture, terminal, settledWatch := newTerminalSettlementFixture(t)
	ctx := t.Context()
	queued, oldIdentity := queueAgentSubscriptionOccurrence(
		t, fixture, terminal, agentSubscriptionEventEnded, "completed", true,
	)
	require.NoError(t, fixture.service.evaluateAgentSubscriptionSession(ctx, "t1", "s1"))
	assertSubscriptionWakeCount(t, fixture, settledWatch.ID, 0)

	eventBus := bus.NewMemoryEventBus(testLogger())
	fixture.service.eventBus = eventBus
	fixture.service.subscribeAgentSubscriptionEvents()
	require.NoError(t, fixture.service.messageQueue.ReleaseQueuedDeliveryForSession(
		ctx, oldIdentity, queued,
	))
	_, err := fixture.service.messageQueue.RemoveEntryForSession(ctx, oldIdentity, queued.ID)
	require.NoError(t, err)
	_, err = fixture.repo.DB().ExecContext(
		ctx,
		`UPDATE task_sessions SET queue_incarnation_id = ? WHERE id = ?`,
		"replacement-incarnation", oldIdentity.SessionID,
	)
	require.NoError(t, err)

	fixture.service.recoverStaleAgentSubscriptionReservation(
		ctx, fixture.repo, agentSubscriptionEventEnded, queued,
	)
	fixture.service.discardLifecycleReservationForReplacedSession(ctx, queued, oldIdentity)
	_, err = fixture.service.messageQueue.FindEntryByID(ctx, queued.ID)
	require.ErrorIs(t, err, messagequeue.ErrEntryNotFound)
	require.NoError(t, fixture.service.recoverAgentSubscriptionWakes(ctx, true),
		"recovery can race ahead of the queue-change notification")
	recovered, err := fixture.repo.GetAgentSubscription(ctx, terminal.ID)
	require.NoError(t, err)
	require.Nil(t, recovered.Occurrences[agentSubscriptionEventEnded].Pending,
		"an orphan marker must clear rather than re-arm a removed occurrence")
	assertSubscriptionWakeCount(t, fixture, settledWatch.ID, 1)
	require.Zero(t, fixture.calls)
	retained, err := fixture.service.messageQueue.ListLifecycleEntriesByOrigin(
		ctx, agentSubscriptionOrigin, "", 100,
	)
	require.NoError(t, err)
	for _, entry := range retained {
		entryOccurrenceID, _ := entry.Metadata["occurrence_id"].(string)
		require.NotEqual(t, queued.Metadata["occurrence_id"], entryOccurrenceID,
			"recovery must not retain or dispatch the removed terminal wake")
	}
	require.NoError(t, eventBus.Publish(
		ctx, events.MessageQueueStatusChanged,
		bus.NewEvent(events.MessageQueueStatusChanged, "test", map[string]any{
			"task_id": oldIdentity.TaskID, "session_id": oldIdentity.SessionID,
		}),
	))

	stored, err := fixture.repo.GetAgentSubscription(ctx, terminal.ID)
	require.NoError(t, err)
	require.Nil(t, stored.Occurrences[agentSubscriptionEventEnded].Pending,
		"the delayed queue-change event must not restore the explicitly removed terminal wake")
	assertSubscriptionWakeCount(t, fixture, settledWatch.ID, 1)
	require.Zero(t, fixture.calls, "recovery must not dispatch the explicitly removed terminal notice")
	require.Empty(t, fixture.service.messageQueue.GetStatus(ctx, oldIdentity.SessionID).Entries)

	require.NoError(t, fixture.service.recoverAgentSubscriptionWakes(ctx, true))
	stored, err = fixture.repo.GetAgentSubscription(ctx, terminal.ID)
	require.NoError(t, err)
	require.Nil(t, stored.Occurrences[agentSubscriptionEventEnded].Pending,
		"recovery must not re-arm an explicitly removed occurrence")
	require.Empty(t, fixture.service.messageQueue.GetStatus(ctx, oldIdentity.SessionID).Entries)
	assertSubscriptionWakeCount(t, fixture, settledWatch.ID, 1)
}

type agentSubscriptionReopenBeforeClearRepo struct {
	Repository *sqliterepo.Repository
	expected   models.AgentSubscriptionPendingOccurrence
}

func (r *agentSubscriptionReopenBeforeClearRepo) ClearAgentSubscriptionQueuedOccurrence(
	ctx context.Context,
	subscriptionID, event string,
	expected models.AgentSubscriptionPendingOccurrence,
) (bool, error) {
	_, changed, err := r.Repository.ReopenAgentSubscriptionQueueOccurrence(
		ctx, subscriptionID, event, expected,
	)
	if err != nil {
		return false, err
	}
	if !changed {
		return false, errors.New("terminal occurrence was not re-armed")
	}
	return r.Repository.ClearAgentSubscriptionQueuedOccurrence(
		ctx, subscriptionID, event, r.expected,
	)
}

func TestAgentSubscriptionRemovedTerminalCleanupPreservesRearmedOccurrence(t *testing.T) {
	fixture, terminal, _ := newTerminalSettlementFixture(t)
	ctx := t.Context()
	recorded, _, err := fixture.repo.EndAgentSubscription(
		ctx, terminal.ID, models.AgentSubscriptionEndTargetEnded,
		agentSubscriptionEventEnded, "completed",
	)
	require.NoError(t, err)
	expected := *agentSubscriptionPending(recorded, agentSubscriptionEventEnded)
	identity, err := fixture.service.messageQueue.ResolveSessionIdentity(ctx, "t1", "s1")
	require.NoError(t, err)
	queued, err := fixture.service.messageQueue.QueueMessageWithMetadata(
		ctx, "s1", "t1", "terminal notice", "", messagequeue.QueuedByWorkflow,
		false, nil, agentSubscriptionQueueMetadata(
			recorded, agentSubscriptionEventEnded, expected.OccurrenceID, true,
		),
	)
	require.NoError(t, err)
	_, changed, err := fixture.repo.MarkOccurrenceQueued(
		ctx, terminal.ID, agentSubscriptionEventEnded, expected.OccurrenceID,
		"s1", queued.ID, time.Now().UTC(),
	)
	require.NoError(t, err)
	require.True(t, changed)
	stored, err := fixture.repo.GetAgentSubscription(ctx, terminal.ID)
	require.NoError(t, err)
	expected = *agentSubscriptionPending(stored, agentSubscriptionEventEnded)
	_, err = fixture.service.messageQueue.RemoveEntryForSession(ctx, identity, queued.ID)
	require.NoError(t, err)
	fixture.service.repo = newRepoDouble(&agentSubscriptionReopenBeforeClearRepo{
		Repository: fixture.repo, expected: expected,
	})

	require.NoError(t, fixture.service.clearRemovedTerminalAgentSubscriptionNotices(
		ctx, identity.TaskID, identity.SessionID,
	))

	stored, err = fixture.repo.GetAgentSubscription(ctx, terminal.ID)
	require.NoError(t, err)
	pending := agentSubscriptionPending(stored, agentSubscriptionEventEnded)
	require.NotNil(t, pending, "cleanup must not clear a re-armed occurrence with the same ID")
	require.Equal(t, expected.OccurrenceID, pending.OccurrenceID)
	require.Equal(t, models.AgentSubscriptionPendingStatePending, pending.State)
	require.Empty(t, pending.EntryID)
}

func TestAgentSubscriptionRetryWorkerFollowsServiceGeneration(t *testing.T) {
	service := &Service{running: true}
	old, cancelOld := context.WithCancel(t.Context())
	defer cancelOld()
	current, cancelCurrent := context.WithCancel(t.Context())
	defer cancelCurrent()
	service.recoveryLifecycleCtx = current
	service.startAgentSubscriptionRetries(old)
	require.Nil(t, service.agentSubscriptionRetryDone)
	service.startAgentSubscriptionRetries(current)
	done := service.agentSubscriptionRetryDone
	require.NotNil(t, done)
	service.startAgentSubscriptionRetries(current)
	require.Equal(t, done, service.agentSubscriptionRetryDone)
	cancelCurrent()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("retry worker outlived its service generation")
	}
}

func TestAgentSubscriptionRetryBackoffSurvivesFreshService(t *testing.T) {
	fixture, subscription := newAgentSubscriptionDeliveryFixture(t, agentSubscriptionEventFailed)
	ctx := t.Context()
	require.NoError(t, fixture.repo.UpdateTaskSessionState(ctx, "s1", models.TaskSessionStateWaitingForInput, ""))
	queued, identity := queueAgentSubscriptionOccurrence(t, fixture, subscription, agentSubscriptionEventFailed, "restart", false)
	now := time.Now().UTC()
	fixture.service.agentSubscriptionRetryClock = func() time.Time { return now }
	fixture.service.repo = newRepoDouble(&agentSubscriptionGetTaskFailureRepo{
		Repository: fixture.repo, taskID: "t1", err: errors.New("temporary failure"), remaining: 6,
	})
	for _, delay := range []time.Duration{5, 10, 20, 40, 60, 60} {
		require.False(t, fixture.service.guardAgentSubscriptionDispatch(ctx, identity, queued))
		stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
		require.NoError(t, err)
		pending := agentSubscriptionPending(stored, agentSubscriptionEventFailed)
		require.NotNil(t, pending)
		require.Equal(t, delay*time.Second, pending.NextRetryAt.Sub(now))
		now = *pending.NextRetryAt
		queued, _, _, err = fixture.service.messageQueue.ReserveQueuedForDeliveryWithAutoRunForSession(ctx, identity)
		require.NoError(t, err)
		require.NotNil(t, queued)
	}
	require.NoError(t, fixture.service.messageQueue.ReleaseQueuedDeliveryForSession(ctx, identity, queued))
	old := fixture.service
	fresh := createTestServiceWithAgent(fixture.repo, newQueueTestStepGetter("step1"), newMockTaskRepo(), fixture.manager)
	db := sqlx.NewDb(fixture.repo.DB(), "sqlite3")
	queueRepo, err := messagequeue.NewSQLiteRepository(db, db)
	require.NoError(t, err)
	fresh.messageQueue = messagequeue.NewService(queueRepo, messagequeue.DefaultMaxPerSession, testLogger())
	fresh.SetTurnService(old.turnService)
	fresh.messageCreator, fresh.executor = old.messageCreator, old.executor
	fresh.agentSubscriptionRetryClock = func() time.Time { return now }
	t.Cleanup(fresh.cancelAllTransientRetries)
	transported := make(chan struct{}, 1)
	fixture.atTransport = func() { transported <- struct{}{} }
	require.NoError(t, fresh.recoverAgentSubscriptionWakes(ctx, true))
	select {
	case <-transported:
	case <-time.After(5 * time.Second):
		t.Fatal("fresh service did not recover the durable wake")
	}
	require.Eventually(t, func() bool { return !fresh.isQueuedDispatchInFlight(identity.SessionID) }, 5*time.Second, 10*time.Millisecond)
	require.Equal(t, 1, fixture.calls)
	require.Empty(t, fresh.messageQueue.GetStatus(ctx, identity.SessionID).Entries)
}
