package orchestrator

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestAgentSubscriptionEventBusRecordsInputAndFailureOnce(t *testing.T) {
	fixture, subscription := newAgentSubscriptionDeliveryFixture(t, "needs_input")
	ctx := context.Background()
	subscription.Events = []string{
		agentSubscriptionEventNeedsInput,
		agentSubscriptionEventFailed,
		agentSubscriptionEventSettled,
	}
	subscription, _, err := fixture.repo.AdmitAgentSubscription(ctx, subscription, agentSubscriptionMaxActive)
	require.NoError(t, err)
	eventBus := bus.NewMemoryEventBus(testLogger())
	fixture.service.eventBus = eventBus
	fixture.service.subscribeAgentSubscriptionEvents()

	clarification := map[string]interface{}{
		"type": "clarification_request", "requests_input": true, "author_type": "agent",
		"task_id": "target-task", "session_id": "target-session",
		"metadata": map[string]interface{}{"pending_id": "question-1"},
	}
	for range 2 {
		require.NoError(t, eventBus.Publish(
			ctx, events.MessageAdded, bus.NewEvent(events.MessageAdded, "test", clarification),
		))
	}
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	question := stored.Occurrences[agentSubscriptionEventNeedsInput].Pending
	require.NotNil(t, question)
	require.Equal(t, subscription.ID+":needs_input:target-session:question-1", question.OccurrenceID)
	require.Equal(t, "question", question.Detail)

	permission := map[string]interface{}{
		"task_id": "target-task", "session_id": "target-session", "pending_id": "permission-1",
		"action_type": "mcp_tool", "action_details": map[string]interface{}{
			"tool": "mcp__github__create_issue",
		},
	}
	for range 2 {
		require.NoError(t, eventBus.Publish(
			ctx, events.BuildPermissionRequestSubject("target-session"),
			bus.NewEvent(events.PermissionRequestReceived, "test", permission),
		))
	}
	stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	permissionPending := stored.Occurrences[agentSubscriptionEventNeedsInput].Pending
	require.NotNil(t, permissionPending)
	require.Equal(t, "permission for mcp__github__create_issue", permissionPending.Detail)
	require.Equal(t, "target-session:permission-1",
		stored.Occurrences[agentSubscriptionEventNeedsInput].LastKey)

	failure := map[string]interface{}{
		"task_id": "target-task", "session_id": "target-session", "turn_id": "failed-turn",
	}
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "target-session", models.TaskSessionStateFailed, "",
	))
	require.NoError(t, fixture.repo.CreateTurn(ctx, &models.Turn{
		ID: "failed-turn", TaskID: "target-task", TaskSessionID: "target-session",
		StartedAt:   time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC),
		CompletedAt: timePointer(time.Date(2026, 12, 24, 12, 0, 1, 0, time.UTC)),
		Metadata:    map[string]interface{}{models.TurnMetaKeyErrorTerminated: true},
	}))
	for range 2 {
		require.NoError(t, eventBus.Publish(
			ctx, events.TaskSessionTurnFailed,
			bus.NewEvent(events.TaskSessionTurnFailed, "test", failure),
		))
	}
	stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	failed := stored.Occurrences[agentSubscriptionEventFailed].Pending
	require.NotNil(t, failed)
	require.Equal(t, "target-session:failed-turn",
		stored.Occurrences[agentSubscriptionEventFailed].LastKey)
	require.Equal(t, "agent turn", failed.Detail)
	require.Empty(t, stored.Occurrences[agentSubscriptionEventSettled].LastKey,
		"an error-terminated turn must not also settle")
	require.Zero(t, stored.WakeCount, "the subscriber session is not eligible")
}

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-002.3, AC-TASKS-AGENT-SUBSCRIPTIONS-002.4, AC-TASKS-AGENT-SUBSCRIPTIONS-004.6
func TestAgentSubscriptionTaskReconciliationDoesNotReplayLiveKeys(t *testing.T) {
	for _, eventName := range []string{
		agentSubscriptionEventNeedsInput, agentSubscriptionEventFailed,
	} {
		t.Run(eventName, func(t *testing.T) {
			fixture := newLifecycleDeliveryFixture(t, false)
			ctx := context.Background()
			// A busy subscriber keeps each occurrence queued instead of letting
			// an asynchronous auto-drain change wake coalescing under load.
			require.NoError(t, fixture.repo.UpdateTaskSessionState(
				ctx, "s1", models.TaskSessionStateRunning, "",
			))
			require.NoError(t, fixture.repo.CreateTask(ctx, &models.Task{
				ID: "target-task", WorkspaceID: "ws1", WorkflowID: "wf1",
				Title: "Target", State: "in_progress", Priority: "medium",
			}))
			now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
			for _, sessionID := range []string{"a-session", "b-session"} {
				require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
					ID: sessionID, TaskID: "target-task", State: models.TaskSessionStateRunning,
				}))
			}
			subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
				WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
				TargetKind: models.AgentSubscriptionTargetTask,
				TargetKey:  "task:target-task", TargetTaskID: "target-task",
				Events: []string{eventName},
			})
			require.NoError(t, err)

			eventBus := bus.NewMemoryEventBus(testLogger())
			fixture.service.eventBus = eventBus
			fixture.service.subscribeAgentSubscriptionEvents()
			for _, sessionID := range []string{"a-session", "b-session"} {
				if eventName == agentSubscriptionEventNeedsInput {
					turnID := "input-" + sessionID
					require.NoError(t, fixture.repo.CreateTurn(ctx, &models.Turn{
						ID: turnID, TaskID: "target-task", TaskSessionID: sessionID,
						StartedAt: now,
					}))
					message := &models.Message{
						ID: "question-" + sessionID, TaskID: "target-task",
						TaskSessionID: sessionID, TurnID: turnID,
						AuthorType: models.MessageAuthorAgent,
						Type:       models.MessageTypeClarificationRequest, Content: "Continue?",
						RequestsInput: true,
						Metadata:      map[string]interface{}{"pending_id": "pending-" + sessionID},
					}
					require.NoError(t, fixture.repo.CreateMessage(ctx, message))
					require.NoError(t, eventBus.Publish(
						ctx, events.MessageAdded,
						bus.NewEvent(events.MessageAdded, "test", map[string]any{
							"type": "clarification_request", "requests_input": true,
							"author_type": "agent", "task_id": "target-task",
							"session_id": sessionID,
							"metadata":   map[string]any{"pending_id": "pending-" + sessionID},
						}),
					))
					continue
				}

				turnID := "failed-" + sessionID
				require.NoError(t, fixture.repo.UpdateTaskSessionState(
					ctx, sessionID, models.TaskSessionStateFailed, "",
				))
				require.NoError(t, fixture.repo.CreateTurn(ctx, &models.Turn{
					ID: turnID, TaskID: "target-task", TaskSessionID: sessionID,
					StartedAt: now, CompletedAt: timePointer(now.Add(time.Minute)),
				}))
				require.NoError(t, eventBus.Publish(
					ctx, events.TaskSessionTurnFailed,
					bus.NewEvent(events.TaskSessionTurnFailed, "test", map[string]any{
						"task_id": "target-task", "session_id": sessionID, "turn_id": turnID,
					}),
				))
			}

			stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			require.NoError(t, err)
			require.EqualValues(t, 2, stored.WakeCount,
				"each live key should create one occurrence")
			for range 2 {
				require.NoError(t, fixture.service.reconcileAgentSubscriptions(ctx))
			}
			stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			require.NoError(t, err)
			require.EqualValues(t, 2, stored.WakeCount,
				"reconciliation must suppress every key already recorded live")
		})
	}
}

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-002.4, AC-TASKS-AGENT-SUBSCRIPTIONS-004.6
func TestAgentSubscriptionFailureWithoutTurnKeepsStableKey(t *testing.T) {
	for _, test := range []struct {
		name                   string
		failureBeforeAdmission bool
		wantWakeCount          int64
	}{
		{name: "failure predates task subscription", failureBeforeAdmission: true},
		{name: "live failure", wantWakeCount: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newLifecycleDeliveryFixture(t, false)
			ctx := context.Background()
			require.NoError(t, fixture.repo.CreateTask(ctx, &models.Task{
				ID: "target-task", WorkspaceID: "ws1", WorkflowID: "wf1",
				Title: "Target", State: "in_progress", Priority: "medium",
			}))
			for _, sessionID := range []string{"target-session", "other-session"} {
				require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
					ID: sessionID, TaskID: "target-task", State: models.TaskSessionStateRunning,
				}))
			}
			if test.failureBeforeAdmission {
				require.NoError(t, fixture.repo.UpdateTaskSessionState(
					ctx, "target-session", models.TaskSessionStateFailed, "",
				))
			}

			eventBus := bus.NewMemoryEventBus(testLogger())
			fixture.service.eventBus = eventBus
			fixture.service.subscribeAgentSubscriptionEvents()
			subscription, _, err := fixture.service.AdmitAgentSubscription(
				ctx, &models.AgentSubscription{
					WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
					TargetKind: models.AgentSubscriptionTargetTask,
					TargetKey:  "task:target-task", TargetTaskID: "target-task",
					Events: []string{agentSubscriptionEventFailed},
				},
			)
			require.NoError(t, err)

			if !test.failureBeforeAdmission {
				require.NoError(t, fixture.repo.UpdateTaskSessionState(
					ctx, "target-session", models.TaskSessionStateFailed, "",
				))
				failedSession, err := fixture.repo.GetTaskSession(ctx, "target-session")
				require.NoError(t, err)
				require.NotNil(t, failedSession.CompletedAt)
				require.NoError(t, eventBus.Publish(
					ctx, events.TaskSessionStateChanged,
					bus.NewEvent(events.TaskSessionStateChanged, "test", map[string]any{
						"task_id": "target-task", "session_id": "target-session",
						"new_state":  string(models.TaskSessionStateFailed),
						"updated_at": failedSession.UpdatedAt.Format(time.RFC3339Nano),
					}),
				))
			}

			beforePrimaryChange, err := fixture.repo.GetTaskSession(ctx, "target-session")
			require.NoError(t, err)
			require.NotNil(t, beforePrimaryChange.CompletedAt)
			require.NoError(t, fixture.repo.SetSessionPrimary(ctx, "other-session"))
			afterPrimaryChange, err := fixture.repo.GetTaskSession(ctx, "target-session")
			require.NoError(t, err)
			require.NotEqual(t, beforePrimaryChange.UpdatedAt, afterPrimaryChange.UpdatedAt)
			require.Equal(t, beforePrimaryChange.CompletedAt, afterPrimaryChange.CompletedAt)

			for range 2 {
				require.NoError(t, fixture.service.reconcileAgentSubscriptions(ctx))
			}
			stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			require.NoError(t, err)
			require.EqualValues(t, test.wantWakeCount, stored.WakeCount,
				"an unrelated primary change must not create another failure occurrence")
		})
	}
}

func TestAgentSubscriptionEventBusEvaluatesSessionAndTaskSettled(t *testing.T) {
	fixture, _ := newAgentSubscriptionDeliveryFixture(t, "settled")
	ctx := context.Background()
	taskWatch, _, err := fixture.repo.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetTask, TargetKey: "task:target-task",
		TargetTaskID: "target-task", Events: []string{agentSubscriptionEventSettled},
	}, agentSubscriptionMaxActive)
	require.NoError(t, err)
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "target-session", models.TaskSessionStateWaitingForInput, "",
	))
	require.NoError(t, fixture.repo.CreateTurn(ctx, &models.Turn{
		ID: "settled-turn", TaskID: "target-task", TaskSessionID: "target-session",
		StartedAt:   time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC),
		CompletedAt: timePointer(time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)),
	}))
	eventBus := bus.NewMemoryEventBus(testLogger())
	fixture.service.eventBus = eventBus
	fixture.service.subscribeAgentSubscriptionEvents()

	signal := map[string]interface{}{
		"task_id": "target-task", "session_id": "target-session",
		"new_state":  string(models.TaskSessionStateWaitingForInput),
		"updated_at": time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC).Format(time.RFC3339Nano),
	}
	for range 2 {
		require.NoError(t, eventBus.Publish(
			ctx, events.TaskSessionStateChanged,
			bus.NewEvent(events.TaskSessionStateChanged, "test", signal),
		))
	}
	sessionRows, err := fixture.repo.ListActiveByTargetKey(ctx, "ws1", "session:target-session")
	require.NoError(t, err)
	require.Len(t, sessionRows, 1)
	sessionWatch, err := fixture.repo.GetAgentSubscription(ctx, sessionRows[0].ID)
	require.NoError(t, err)
	require.Equal(t, "settled-turn",
		sessionWatch.Occurrences[agentSubscriptionEventSettled].LastKey)
	require.NotNil(t, sessionWatch.Occurrences[agentSubscriptionEventSettled].Pending)
	require.Zero(t, sessionWatch.WakeCount)

	storedTaskWatch, err := fixture.repo.GetAgentSubscription(ctx, taskWatch.ID)
	require.NoError(t, err)
	require.Len(t, storedTaskWatch.Occurrences[agentSubscriptionEventSettled].LastKey, 64)
	require.NotNil(t, storedTaskWatch.Occurrences[agentSubscriptionEventSettled].Pending)
	require.Zero(t, storedTaskWatch.WakeCount)
}

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-002.1, AC-TASKS-AGENT-SUBSCRIPTIONS-004.1
func TestAgentSubscriptionEventBusKeepsOneQueuedWakeAfterNestedDelivery(t *testing.T) {
	for _, test := range []struct {
		name        string
		event       string
		targetState models.TaskSessionState
		turnID      string
	}{
		{
			name:        "settled",
			event:       agentSubscriptionEventSettled,
			targetState: models.TaskSessionStateWaitingForInput,
			turnID:      "settled-turn",
		},
		{
			name:        "terminal end",
			event:       agentSubscriptionEventEnded,
			targetState: models.TaskSessionStateCompleted,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture, subscription := newAgentSubscriptionDeliveryFixture(
				t, agentSubscriptionEventSettled,
			)
			ctx := context.Background()
			require.NoError(t, fixture.repo.UpdateTaskSessionState(
				ctx, "s1", models.TaskSessionStateRunning, "",
			))
			require.NoError(t, fixture.repo.UpdateTaskSessionState(
				ctx, "target-session", test.targetState, "",
			))
			if test.turnID != "" {
				require.NoError(t, fixture.repo.CreateTurn(ctx, &models.Turn{
					ID: test.turnID, TaskID: "target-task", TaskSessionID: "target-session",
					StartedAt:   time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC),
					CompletedAt: timePointer(time.Date(2026, 12, 24, 12, 0, 1, 0, time.UTC)),
				}))
			}

			eventBus := bus.NewMemoryEventBus(testLogger())
			fixture.service.eventBus = eventBus
			fixture.service.subscribeAgentSubscriptionEvents()
			require.NoError(t, eventBus.Publish(
				ctx, events.TaskSessionStateChanged,
				bus.NewEvent(events.TaskSessionStateChanged, "test", map[string]interface{}{
					"task_id":    "target-task",
					"session_id": "target-session",
					"new_state":  string(test.targetState),
					"updated_at": "2026-12-24T12:00:01Z",
				}),
			))

			stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			require.NoError(t, err)
			wakeEvent := test.event
			if wakeEvent == agentSubscriptionEventEnded {
				require.Equal(t, models.AgentSubscriptionStatusEnded, stored.Status)
			}
			pending := stored.Occurrences[wakeEvent].Pending
			require.NotNil(t, pending)
			require.Equal(t, models.AgentSubscriptionPendingStateQueued, pending.State)
			require.NotEmpty(t, pending.EntryID)
			require.EqualValues(t, 1, stored.WakeCount)
			require.Equal(t, 1, fixture.service.messageQueue.GetStatus(ctx, "s1").Count)
		})
	}
}

func TestAgentSubscriptionEventBusEndsRowsForSessionAndTaskLifecycle(t *testing.T) {
	t.Run("session removed", func(t *testing.T) {
		fixture, subscription := newAgentSubscriptionDeliveryFixture(t, "settled")
		ctx := context.Background()
		eventBus := bus.NewMemoryEventBus(testLogger())
		fixture.service.eventBus = eventBus
		fixture.service.subscribeAgentSubscriptionEvents()
		payload := map[string]interface{}{"task_id": "target-task", "session_id": "target-session"}

		for range 2 {
			require.NoError(t, eventBus.Publish(
				ctx, events.SessionRemoved, bus.NewEvent(events.SessionRemoved, "test", payload),
			))
		}
		stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
		require.NoError(t, err)
		require.Equal(t, models.AgentSubscriptionStatusEnded, stored.Status)
		require.Equal(t, models.AgentSubscriptionEndTargetEnded, stored.EndReason)
		require.True(t, stored.Occurrences[agentSubscriptionEventEnded].Pending.Terminal)
		require.EqualValues(t, 0, stored.WakeCount)
	})

	for _, state := range []models.TaskSessionState{
		models.TaskSessionStateCompleted,
		models.TaskSessionStateCancelled,
	} {
		t.Run(string(state), func(t *testing.T) {
			fixture, subscription := newAgentSubscriptionDeliveryFixture(t, "settled")
			ctx := context.Background()
			require.NoError(t, fixture.repo.UpdateTaskSessionState(
				ctx, "target-session", state, "",
			))
			eventBus := bus.NewMemoryEventBus(testLogger())
			fixture.service.eventBus = eventBus
			fixture.service.subscribeAgentSubscriptionEvents()
			payload := map[string]interface{}{
				"task_id": "target-task", "session_id": "target-session",
				"new_state":  string(state),
				"updated_at": "2026-12-24T12:00:00Z",
			}
			for range 2 {
				require.NoError(t, eventBus.Publish(
					ctx, events.TaskSessionStateChanged,
					bus.NewEvent(events.TaskSessionStateChanged, "test", payload),
				))
			}
			stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			require.NoError(t, err)
			require.Equal(t, models.AgentSubscriptionStatusEnded, stored.Status)
			require.Equal(t, string(state),
				stored.Occurrences[agentSubscriptionEventEnded].LastKey)
			require.True(t, stored.Occurrences[agentSubscriptionEventEnded].Pending.Terminal)
			require.EqualValues(t, 0, stored.WakeCount)
		})
	}

	for _, test := range []struct {
		name         string
		subject      string
		taskID       string
		archivedAt   interface{}
		wantReason   models.AgentSubscriptionEndReason
		wantTerminal bool
		wantKey      string
	}{
		{
			name: "subscriber archived", subject: events.TaskUpdated, taskID: "t1",
			archivedAt: "2026-12-24T12:00:00Z",
			wantReason: models.AgentSubscriptionEndSubscriberTaskArchived,
		},
		{
			name: "target archived", subject: events.TaskUpdated, taskID: "target-task",
			archivedAt: "2026-12-24T12:00:00Z", wantReason: models.AgentSubscriptionEndTargetEnded,
			wantTerminal: true, wantKey: "archived",
		},
		{
			name: "subscriber deleted", subject: events.TaskDeleted, taskID: "t1",
			wantReason: models.AgentSubscriptionEndSubscriberTaskArchived,
		},
		{
			name: "target deleted", subject: events.TaskDeleted, taskID: "target-task",
			wantReason: models.AgentSubscriptionEndTargetEnded, wantTerminal: true, wantKey: "deleted",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture, subscription := newAgentSubscriptionDeliveryFixture(t, "failed")
			ctx := context.Background()
			eventBus := bus.NewMemoryEventBus(testLogger())
			fixture.service.eventBus = eventBus
			fixture.service.subscribeAgentSubscriptionEvents()
			payload := map[string]interface{}{"task_id": test.taskID}
			if test.archivedAt != nil {
				payload["archived_at"] = test.archivedAt
			}
			for range 2 {
				require.NoError(t, eventBus.Publish(
					ctx, test.subject, bus.NewEvent(test.subject, "test", payload),
				))
			}
			stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			if test.subject == events.TaskDeleted && test.taskID == subscription.SubscriberTaskID {
				require.ErrorIs(t, err, sql.ErrNoRows)
				return
			}
			require.NoError(t, err)
			require.Equal(t, models.AgentSubscriptionStatusEnded, stored.Status)
			require.Equal(t, test.wantReason, stored.EndReason)
			if test.wantTerminal {
				terminal := stored.Occurrences[agentSubscriptionEventEnded].Pending
				require.NotNil(t, terminal)
				require.True(t, terminal.Terminal)
				require.Equal(t, test.wantKey,
					stored.Occurrences[agentSubscriptionEventEnded].LastKey)
			} else {
				require.Nil(t, stored.Occurrences[agentSubscriptionEventFailed].Pending)
			}
		})
	}
}
