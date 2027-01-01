package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestAgentSubscriptionWakeTextNeedsInputGolden(t *testing.T) {
	service := &Service{}
	subscription := &models.AgentSubscription{
		ID: "sub-1", TargetKind: models.AgentSubscriptionTargetSession,
		SubscriberTaskID: "task-1", TargetTaskID: "task-1", TargetSessionID: "session-1",
		TargetLabel: `Session "API worker"`,
		Occurrences: map[string]models.AgentSubscriptionOccurrence{
			agentSubscriptionEventNeedsInput: {
				LastKey: "session-1:question-1",
				Pending: &models.AgentSubscriptionPendingOccurrence{
					OccurrenceID: "sub-1:needs_input:session-1:question-1",
					Detail:       "question",
				},
			},
		},
	}
	pending := &models.AgentSubscriptionPendingOccurrence{
		OccurrenceID: "sub-1:needs_input:session-1:question-1",
	}

	got := service.agentSubscriptionWakeText(
		context.Background(), subscription, agentSubscriptionEventNeedsInput, pending,
	)
	want := "<kandev-system>[kandev subscription=sub-1 event=needs_input occurrence=session-1:question-1]\n" +
		"Target: session:session-1\nRead current target state; notifications may coalesce.\nStop: unsubscribe_kandev subscription_id=sub-1</kandev-system>\n" +
		`**API worker** is waiting for an answer.`
	require.Equal(t, want, got)
}

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-002.6, AC-TASKS-AGENT-SUBSCRIPTIONS-004.1
func TestAgentSubscriptionTaskSettledWakeTextGolden(t *testing.T) {
	for _, test := range []struct {
		name   string
		detail string
		want   string
	}{
		{name: "all settled", detail: "All 3 sessions settled.", want: `Task **Build**: all 3 sessions finished.`},
		{name: "settled and ended", detail: "2 settled, 1 ended.", want: `Task **Build**: 2 finished, 1 ended.`},
	} {
		t.Run(test.name, func(t *testing.T) {
			subscription := &models.AgentSubscription{
				ID: "sub-1", TargetKind: models.AgentSubscriptionTargetTask,
				TargetTaskID: "task-1", TargetLabel: `Task "Build"`,
			}
			pending := &models.AgentSubscriptionPendingOccurrence{
				OccurrenceID: "sub-1:settled:cycle-1", Detail: test.detail,
			}
			got := (&Service{}).agentSubscriptionWakeText(
				context.Background(), subscription, agentSubscriptionEventSettled, pending,
			)
			want := "<kandev-system>[kandev subscription=sub-1 event=settled occurrence=cycle-1]\n" +
				"Target: task:task-1\nRead current target state; notifications may coalesce.\nStop: unsubscribe_kandev subscription_id=sub-1</kandev-system>\n" +
				test.want
			require.Equal(t, want, got)
		})
	}
}

func TestAgentSubscriptionWakeTextUsesRecordedFailureKind(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "step1")
	targetSession, err := repo.GetTaskSession(ctx, "session-1")
	require.NoError(t, err)
	targetSession.Name = "API worker"
	require.NoError(t, repo.RenameTaskSession(ctx, targetSession.ID, targetSession.Name))
	require.NoError(t, repo.SetSessionMetadataKey(ctx, "session-1", models.SessionMetaKeyLastAgentError, map[string]interface{}{
		"message": "provider token should never be copied into a wake",
		"code":    "provider_quota_limited",
	}))
	service := &Service{repo: repo}
	subscription := &models.AgentSubscription{
		ID: "sub-1", TargetKind: models.AgentSubscriptionTargetSession,
		SubscriberTaskID: "task-1", TargetTaskID: "task-1",
		TargetSessionID: "session-1", TargetLabel: `Session "API worker"`,
		Occurrences: map[string]models.AgentSubscriptionOccurrence{
			agentSubscriptionEventFailed: {
				LastKey: "session-1:failure-1",
				Pending: &models.AgentSubscriptionPendingOccurrence{
					OccurrenceID: "sub-1:failed:session-1:failure-1",
					Detail:       "provider quota limited",
				},
			},
		},
	}
	pending := subscription.Occurrences[agentSubscriptionEventFailed].Pending

	got := service.agentSubscriptionWakeText(ctx, subscription, agentSubscriptionEventFailed, pending)
	require.Contains(t, got, `**API worker** failed: provider quota limited.`)
	require.NotContains(t, got, "provider token")
}

func TestAgentSubscriptionWakeTextSanitizesAndBoundsUnicode(t *testing.T) {
	service := &Service{}
	subscription := &models.AgentSubscription{
		ID: "sub-1", TargetKind: models.AgentSubscriptionTargetSession,
		TargetSessionID: "target-session", TargetTaskID: "task-1", SubscriberTaskID: "task-1",
		TargetLabel: strings.Repeat("界\n", 800),
		Occurrences: map[string]models.AgentSubscriptionOccurrence{
			agentSubscriptionEventSettled: {LastKey: "turn-1"},
		},
	}
	pending := &models.AgentSubscriptionPendingOccurrence{
		OccurrenceID: "sub-1:settled:turn-1",
	}

	got := service.agentSubscriptionWakeText(
		context.Background(), subscription, agentSubscriptionEventSettled, pending,
	)
	require.LessOrEqual(t, len([]rune(got)), 600)
	require.Len(t, strings.Split(got, "\n"), 5)
}

func TestAgentSubscriptionNeedsInputDetailsAreRecorded(t *testing.T) {
	for _, test := range []struct {
		name        string
		event       string
		payload     map[string]interface{}
		wantDetails string
	}{
		{
			name:  "clarification",
			event: "clarification",
			payload: map[string]interface{}{
				"type": "clarification_request", "requests_input": true, "author_type": "agent",
				"task_id": "target-task", "session_id": "target-session",
				"metadata": map[string]interface{}{"pending_id": "question-1"},
			},
			wantDetails: "question",
		},
		{
			name:  "permission",
			event: "permission",
			payload: map[string]interface{}{
				"task_id": "target-task", "session_id": "target-session", "pending_id": "permission-1",
				"action_type":    "mcp_tool",
				"action_details": map[string]interface{}{"tool": "mcp__github__create_issue"},
			},
			wantDetails: "permission for mcp__github__create_issue",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture, subscription := newAgentSubscriptionDeliveryFixture(t, "needs_input")
			ctx := context.Background()
			switch test.event {
			case "clarification":
				require.NoError(t, fixture.service.handleAgentSubscriptionMessageAdded(
					ctx, bus.NewEvent(events.MessageAdded, "test", test.payload),
				))
			case "permission":
				require.NoError(t, fixture.service.handleAgentSubscriptionPermissionRequested(
					ctx, bus.NewEvent(events.PermissionRequestReceived, "test", test.payload),
				))
			}

			stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			require.NoError(t, err)
			pending := stored.Occurrences[agentSubscriptionEventNeedsInput].Pending
			require.NotNil(t, pending)
			require.Equal(t, test.wantDetails, pending.Detail)
		})
	}
}

func TestAgentSubscriptionFailureKindIsRecordedWithoutFailureText(t *testing.T) {
	fixture, subscription := newAgentSubscriptionDeliveryFixture(t, "failed")
	ctx := context.Background()
	require.NoError(t, fixture.repo.SetSessionMetadataKey(ctx, "target-session", models.SessionMetaKeyLastAgentError, map[string]interface{}{
		"message": "provider token must not be copied",
		"code":    "provider_quota_limited",
	}))
	require.NoError(t, fixture.service.recordAgentSubscriptionFailure(
		ctx, "target-task", "target-session", "turn-failure",
	))

	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	pending := stored.Occurrences[agentSubscriptionEventFailed].Pending
	require.NotNil(t, pending)
	require.Equal(t, "provider quota limited", pending.Detail)

	wake := fixture.service.agentSubscriptionWakeText(ctx, stored, agentSubscriptionEventFailed, pending)
	require.Contains(t, wake, `**Agent session** in "Target" failed: provider quota limited.`)
	require.NotContains(t, wake, "provider token")
}

func TestAgentSubscriptionNoRecipientRetriesWhenTaskSessionAppears(t *testing.T) {
	fixture, subscription := newAgentSubscriptionDeliveryFixture(t, "failed")
	ctx := context.Background()
	pending, changed, err := fixture.repo.RecordOccurrence(
		ctx, subscription.ID, agentSubscriptionEventFailed, "target-session:failure-1",
	)
	require.NoError(t, err)
	require.True(t, changed)
	require.NoError(t, fixture.service.deliverAgentSubscriptionOccurrence(
		ctx, pending, agentSubscriptionEventFailed,
	))

	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.Equal(t, models.AgentSubscriptionPendingStatePending,
		stored.Occurrences[agentSubscriptionEventFailed].Pending.State)
	require.EqualValues(t, 0, stored.WakeCount)

	require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "replacement-session", TaskID: "t1", State: models.TaskSessionStateIdle,
	}))
	fixture.service.onAgentSubscriptionSignal(ctx, "t1", "replacement-session")

	stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount)
	require.Equal(t, "replacement-session", stored.LastRecipientSessionID)
}

func TestAgentSubscriptionFencingRejectsReservedWakeAfterEnd(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	subscription := admitDeliveryTestSubscription(t, fixture, "failed")
	recorded, changed, err := fixture.repo.RecordOccurrence(
		ctx, subscription.ID, agentSubscriptionEventFailed, "failure-1",
	)
	require.NoError(t, err)
	require.True(t, changed)
	occurrenceID := recorded.Occurrences[agentSubscriptionEventFailed].Pending.OccurrenceID
	queued := fixture.reserve(t, agentSubscriptionQueueMetadata(
		recorded, agentSubscriptionEventFailed, occurrenceID, false,
	))
	_, changed, err = fixture.repo.MarkOccurrenceQueued(
		ctx, subscription.ID, agentSubscriptionEventFailed, occurrenceID,
		"s1", queued.ID, time.Now().UTC(),
	)
	require.NoError(t, err)
	require.True(t, changed)
	identity, err := fixture.service.messageQueue.ResolveSessionIdentity(ctx, "t1", "s1")
	require.NoError(t, err)
	reservation := fixture.service.markQueuedDispatchInFlightWithIdentityLocked(
		ctx, identity, queued.ID, queued,
	)

	_, changed, err = fixture.service.EndAgentSubscription(
		ctx, subscription.ID, models.AgentSubscriptionEndUnsubscribed,
	)
	require.NoError(t, err)
	require.True(t, changed)
	fixture.service.executeQueuedMessageWithReservation("s1", queued, reservation)

	require.Zero(t, fixture.calls)
	require.Zero(t, fixture.service.messageQueue.GetStatus(ctx, "s1").Count)
}

func TestAgentSubscriptionPassthroughDispatchFencing(t *testing.T) {
	for _, endedBeforeDispatch := range []bool{false, true} {
		name := "active"
		if endedBeforeDispatch {
			name = "ended"
		}
		t.Run(name, func(t *testing.T) {
			fixture := newLifecycleDeliveryFixture(t, false)
			fixture.manager.isPassthrough = true
			ctx := context.Background()
			subscription := admitDeliveryTestSubscription(t, fixture, "failed")
			recorded, changed, err := fixture.repo.RecordOccurrence(
				ctx, subscription.ID, agentSubscriptionEventFailed, "failure-1",
			)
			require.NoError(t, err)
			require.True(t, changed)
			occurrenceID := recorded.Occurrences[agentSubscriptionEventFailed].Pending.OccurrenceID
			queued := fixture.reserve(t, agentSubscriptionQueueMetadata(
				recorded, agentSubscriptionEventFailed, occurrenceID, false,
			))
			_, changed, err = fixture.repo.MarkOccurrenceQueued(
				ctx, subscription.ID, agentSubscriptionEventFailed, occurrenceID,
				"s1", queued.ID, time.Now().UTC(),
			)
			require.NoError(t, err)
			require.True(t, changed)
			identity, err := fixture.service.messageQueue.ResolveSessionIdentity(ctx, "t1", "s1")
			require.NoError(t, err)
			reservation := fixture.service.markQueuedDispatchInFlightWithIdentityLocked(
				ctx, identity, queued.ID, queued,
			)
			if endedBeforeDispatch {
				_, changed, err = fixture.service.EndAgentSubscription(
					ctx, subscription.ID, models.AgentSubscriptionEndUnsubscribed,
				)
				require.NoError(t, err)
				require.True(t, changed)
			}

			fixture.service.executeQueuedPassthroughMessageWithReservation(identity, queued, reservation)

			if endedBeforeDispatch {
				require.Zero(t, fixture.calls)
				require.Empty(t, fixture.manager.passthroughStdinCalls)
				require.Zero(t, fixture.service.messageQueue.GetStatus(ctx, "s1").Count)
				return
			}
			require.Len(t, fixture.manager.passthroughStdinCalls, 1,
				"positive control must reach passthrough transport")
		})
	}
}

func TestAgentSubscriptionFencingAllowsItsTerminalNotice(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	subscription := admitDeliveryTestSubscription(t, fixture, "failed")
	ended, changed, err := fixture.repo.EndAgentSubscription(
		ctx, subscription.ID, models.AgentSubscriptionEndTargetEnded,
		agentSubscriptionEventEnded, "completed",
	)
	require.NoError(t, err)
	require.True(t, changed)
	occurrenceID := ended.Occurrences[agentSubscriptionEventEnded].Pending.OccurrenceID
	queued := fixture.reserve(t, agentSubscriptionQueueMetadata(
		ended, agentSubscriptionEventEnded, occurrenceID, true,
	))
	_, changed, err = fixture.repo.MarkOccurrenceQueued(
		ctx, subscription.ID, agentSubscriptionEventEnded, occurrenceID,
		"s1", queued.ID, time.Now().UTC(),
	)
	require.NoError(t, err)
	require.True(t, changed)
	identity, err := fixture.service.messageQueue.ResolveSessionIdentity(ctx, "t1", "s1")
	require.NoError(t, err)

	require.True(t, fixture.service.guardAgentSubscriptionDispatch(ctx, identity, queued))
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.Nil(t, stored.Occurrences[agentSubscriptionEventEnded].Pending)
}

func TestAgentSubscriptionEndedFinalNoticeAndFallback(t *testing.T) {
	fixture, subscription := newAgentSubscriptionDeliveryFixture(t, "settled")
	ctx := context.Background()
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "target-session", models.TaskSessionStateCompleted, "",
	))

	require.NoError(t, fixture.service.evaluateAgentSubscriptionSession(ctx, "target-task", "target-session"))
	ended, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.Equal(t, models.AgentSubscriptionStatusEnded, ended.Status)
	require.Equal(t, models.AgentSubscriptionEndTargetEnded, ended.EndReason)
	terminal := ended.Occurrences[agentSubscriptionEventEnded].Pending
	require.NotNil(t, terminal)
	require.True(t, terminal.Terminal)
	require.Equal(t, string(models.TaskSessionStateCompleted),
		ended.Occurrences[agentSubscriptionEventEnded].LastKey)
	require.EqualValues(t, 0, ended.WakeCount, "no eligible subscriber session exists yet")

	require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "replacement-session", TaskID: "t1", State: models.TaskSessionStateIdle,
	}))
	fixture.service.onAgentSubscriptionSignal(ctx, "t1", "replacement-session")

	ended, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, ended.WakeCount)
	require.Equal(t, "replacement-session", ended.LastRecipientSessionID)
	require.Equal(t, "ended", ended.LastEvent)
}

// @covers AC-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001.4
func TestAgentSubscriptionTaskTargetSettledCyclesAndBlockers(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	// Keep the subscriber busy while inspecting its queued occurrence.
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "s1", models.TaskSessionStateRunning, "",
	))
	require.NoError(t, fixture.repo.CreateTask(ctx, &models.Task{
		ID: "target-task", WorkspaceID: "ws1", WorkflowID: "wf1", Title: "Target",
		Priority: "medium",
	}))
	for _, sessionID := range []string{"a-session", "z-session"} {
		require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
			ID: sessionID, TaskID: "target-task", State: models.TaskSessionStateWaitingForInput,
		}))
		turnID := "turn-z"
		if sessionID == "z-session" {
			turnID = "turn-a"
		}
		require.NoError(t, fixture.repo.CreateTurn(ctx, &models.Turn{
			ID: turnID, TaskID: "target-task", TaskSessionID: sessionID,
			StartedAt: time.Now().UTC(), CompletedAt: timePointer(time.Now().UTC()),
		}))
	}
	watch, _, err := fixture.repo.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetTask,
		TargetKey:  "task:target-task", TargetTaskID: "target-task",
		Events: []string{agentSubscriptionEventSettled},
	}, agentSubscriptionMaxActive)
	require.NoError(t, err)
	sessionWatch, _, err := fixture.repo.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetSession, TargetKey: "session:z-session",
		TargetTaskID: "target-task", TargetSessionID: "z-session", Events: []string{agentSubscriptionEventSettled},
	}, agentSubscriptionMaxActive)
	require.NoError(t, err)
	require.NoError(t, fixture.repo.CreateTask(ctx, &models.Task{ID: "external-target", WorkspaceID: "ws1", WorkflowID: "wf1", Title: "External", State: "in_progress", Priority: "medium"}))
	ownWatch := &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "target-task", SubscriberSessionID: "z-session",
		TargetKind: models.AgentSubscriptionTargetTask,
		TargetKey:  "task:external-target", TargetTaskID: "external-target", Mode: models.AgentSubscriptionModeWait,
		Events: []string{"failed"},
	}
	_, _, err = fixture.repo.AdmitAgentSubscription(ctx, ownWatch, agentSubscriptionMaxActive)
	require.NoError(t, err)

	require.NoError(t, fixture.service.evaluateAgentSubscriptionSession(ctx, "target-task", "z-session"))
	stored, err := fixture.repo.GetAgentSubscription(ctx, watch.ID)
	require.NoError(t, err)
	require.Zero(t, stored.WakeCount, "the target's own active subscription blocks task settlement")

	ownWatch.Mode = models.AgentSubscriptionModeObserve
	_, _, err = fixture.service.AdmitAgentSubscription(ctx, ownWatch)
	require.NoError(t, err)
	stored, err = fixture.repo.GetAgentSubscription(ctx, watch.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount)
	occurrence := stored.Occurrences[agentSubscriptionEventSettled]
	require.NotNil(t, occurrence.Pending)
	require.Equal(t, "All 2 sessions settled.", occurrence.Pending.Detail)
	firstCycle := occurrence.LastKey
	require.NotEmpty(t, firstCycle)
	sessionStored, err := fixture.repo.GetAgentSubscription(ctx, sessionWatch.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, sessionStored.WakeCount)
	ownWatch.Mode = models.AgentSubscriptionModeWait
	_, _, err = fixture.service.AdmitAgentSubscription(ctx, ownWatch)
	require.NoError(t, err)
	ownWatch.Mode = models.AgentSubscriptionModeObserve
	_, _, err = fixture.service.AdmitAgentSubscription(ctx, ownWatch)
	require.NoError(t, err)
	stored, err = fixture.repo.GetAgentSubscription(ctx, watch.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount, "same task cycle must not replay")
	sessionStored, err = fixture.repo.GetAgentSubscription(ctx, sessionWatch.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, sessionStored.WakeCount, "same session cycle must not replay")

	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "a-session", models.TaskSessionStateWaitingForInput, "",
	))
	require.NoError(t, fixture.repo.CreateTurn(ctx, &models.Turn{
		ID: "turn-0", TaskID: "target-task", TaskSessionID: "a-session",
		StartedAt: time.Now().UTC().Add(time.Second), CompletedAt: timePointer(time.Now().UTC().Add(2 * time.Second)),
	}))
	require.NoError(t, fixture.service.evaluateAgentSubscriptionSession(ctx, "target-task", "a-session"))
	stored, err = fixture.repo.GetAgentSubscription(ctx, watch.ID)
	require.NoError(t, err)
	require.EqualValues(t, 2, stored.WakeCount)
	require.NotEqual(t, firstCycle, stored.Occurrences[agentSubscriptionEventSettled].LastKey)

	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "a-session", models.TaskSessionStateCancelled, "",
	))
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "z-session", models.TaskSessionStateCompleted, "",
	))
	require.NoError(t, fixture.service.evaluateAgentSubscriptionSession(
		ctx, "target-task", "a-session",
	))
	stored, err = fixture.repo.GetAgentSubscription(ctx, watch.ID)
	require.NoError(t, err)
	require.EqualValues(t, 2, stored.WakeCount,
		"a task with no active sessions must not settle")
}

func TestAgentSubscriptionSettledSupersededTurnFiresOnlySuccessor(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	require.NoError(t, fixture.repo.CreateTask(ctx, &models.Task{
		ID: "target-task", WorkspaceID: "ws1", WorkflowID: "wf1", Title: "Target",
		Priority: "medium",
	}))
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "target-session", TaskID: "target-task", State: models.TaskSessionStateWaitingForInput,
	}))
	subscription, _, err := fixture.repo.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetSession,
		TargetKey:  "session:target-session", TargetTaskID: "target-task",
		TargetSessionID: "target-session", Events: []string{agentSubscriptionEventSettled},
	}, agentSubscriptionMaxActive)
	require.NoError(t, err)
	started := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	require.NoError(t, fixture.repo.CreateTurn(ctx, &models.Turn{
		ID: "turn-first", TaskID: "target-task", TaskSessionID: "target-session",
		StartedAt: started, CompletedAt: timePointer(started.Add(time.Minute)),
	}))
	queued, err := fixture.service.messageQueue.QueueMessageWithMetadata(
		ctx, "target-session", "target-task", "queued work", "", "user", false, nil, nil,
	)
	require.NoError(t, err)
	require.NoError(t, fixture.service.evaluateAgentSubscriptionSession(
		ctx, "target-task", "target-session",
	))
	assertSubscriptionNotSettled(t, fixture, subscription.ID)

	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "target-session", models.TaskSessionStateRunning, "",
	))
	require.NoError(t, fixture.repo.CreateTurn(ctx, &models.Turn{
		ID: "turn-successor", TaskID: "target-task", TaskSessionID: "target-session",
		StartedAt: started.Add(2 * time.Minute),
	}))
	require.NoError(t, fixture.service.evaluateAgentSubscriptionSession(
		ctx, "target-task", "target-session",
	))
	assertSubscriptionNotSettled(t, fixture, subscription.ID)

	identity, err := fixture.service.messageQueue.ResolveSessionIdentity(
		ctx, "target-task", "target-session",
	)
	require.NoError(t, err)
	_, err = fixture.service.messageQueue.RemoveEntryForSession(ctx, identity, queued.ID)
	require.NoError(t, err)
	require.NoError(t, fixture.repo.CompleteTurn(ctx, "turn-successor"))
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "target-session", models.TaskSessionStateWaitingForInput, "",
	))
	require.NoError(t, fixture.service.evaluateAgentSubscriptionSession(
		ctx, "target-task", "target-session",
	))

	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount)
	require.Equal(t, "turn-successor",
		stored.Occurrences[agentSubscriptionEventSettled].LastKey)
	require.NoError(t, fixture.service.evaluateAgentSubscriptionSession(
		ctx, "target-task", "target-session",
	))
	replayed, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, replayed.WakeCount)
}

func TestAgentSubscriptionSettledWaitsForEveryBlocker(t *testing.T) {
	fixture, watch := newAgentSubscriptionDeliveryFixture(t, "settled")
	ctx := context.Background()
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "s1", models.TaskSessionStateWaitingForInput, "",
	))
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "target-session", models.TaskSessionStateWaitingForInput, "",
	))
	require.NoError(t, fixture.repo.CreateTurn(ctx, &models.Turn{
		ID: "settled-turn", TaskID: "target-task", TaskSessionID: "target-session",
		StartedAt: time.Now().UTC(), CompletedAt: timePointer(time.Now().UTC()),
	}))
	require.NoError(t, fixture.repo.CreateTask(ctx, &models.Task{ID: "other-task", WorkspaceID: "ws1", WorkflowID: "wf1", Title: "Other", State: "in_progress", Priority: "medium"}))
	ownWatch, _, err := fixture.repo.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "target-task", SubscriberSessionID: "target-session",
		TargetKind: models.AgentSubscriptionTargetTask,
		TargetKey:  "task:other-task", TargetTaskID: "other-task", Events: []string{"failed"}, Mode: models.AgentSubscriptionModeWait,
	}, agentSubscriptionMaxActive)
	require.NoError(t, err)
	queued, err := fixture.service.messageQueue.QueueMessageWithMetadata(
		ctx, "target-session", "target-task", "queued work", "", "user", false, nil, nil,
	)
	require.NoError(t, err)
	require.NoError(t, fixture.repo.CreateMessage(ctx, &models.Message{
		ID: "question-message", TaskID: "target-task", TaskSessionID: "target-session",
		TurnID: "settled-turn", AuthorType: models.MessageAuthorAgent,
		Type: models.MessageTypeClarificationRequest, Content: "Continue?",
		RequestsInput: true, Metadata: map[string]interface{}{"pending_id": "question-1"},
	}))
	fixture.manager.listPermissionsFunc = func(
		context.Context, string,
	) ([]streams.PendingAgentPermission, error) {
		return []streams.PendingAgentPermission{{PendingID: "permission-1"}}, nil
	}
	eventBus := bus.NewMemoryEventBus(testLogger())
	fixture.service.eventBus = eventBus
	fixture.service.subscribeAgentSubscriptionEvents()
	publishSignal := func(subject string) {
		require.NoError(t, eventBus.Publish(
			ctx, subject, bus.NewEvent(subject, "test", map[string]interface{}{
				"task_id": "target-task", "session_id": "target-session",
			}),
		))
	}
	fixture.service.applyParkedTransition(
		ctx, "target-task", "target-session", true, executor.ProbeResultLive,
		true, models.TaskSessionStateWaitingForInput,
	)

	assertSubscriptionNotSettled(t, fixture, watch.ID)
	for _, clear := range []func(){
		func() {
			_, changed, err := fixture.service.EndAgentSubscription(
				ctx, ownWatch.ID, models.AgentSubscriptionEndUnsubscribed,
			)
			require.NoError(t, err)
			require.True(t, changed)
		},
		func() {
			identity, err := fixture.service.messageQueue.ResolveSessionIdentity(ctx, "target-task", "target-session")
			require.NoError(t, err)
			_, err = fixture.service.messageQueue.RemoveEntryForSession(ctx, identity, queued.ID)
			require.NoError(t, err)
			publishSignal(events.MessageQueueStatusChanged)
		},
		func() {
			require.NoError(t, fixture.repo.DeleteMessage(ctx, "question-message"))
			publishSignal(events.ClarificationAnswered)
		},
		func() {
			fixture.manager.listPermissionsFunc = func(
				context.Context, string,
			) ([]streams.PendingAgentPermission, error) {
				return nil, nil
			}
			publishSignal(events.SessionPendingActionChanged)
		},
	} {
		clear()
		assertSubscriptionNotSettled(t, fixture, watch.ID)
	}

	fixture.service.applyParkedTransition(
		ctx, "target-task", "target-session", false, executor.ProbeResultUnknown,
		false, models.TaskSessionStateWaitingForInput,
	)
	publishSignal(events.TaskSessionActivityChanged)
	stored, err := fixture.repo.GetAgentSubscription(ctx, watch.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount)
}

func assertSubscriptionNotSettled(t *testing.T, fixture *lifecycleDeliveryFixture, subscriptionID string) {
	t.Helper()
	require.NoError(t, fixture.service.evaluateAgentSubscriptionSession(
		context.Background(), "target-task", "target-session",
	))
	stored, err := fixture.repo.GetAgentSubscription(context.Background(), subscriptionID)
	require.NoError(t, err)
	require.Zero(t, stored.WakeCount)
	require.Empty(t, stored.Occurrences[agentSubscriptionEventSettled].LastKey)
}

func newAgentSubscriptionDeliveryFixture(
	t *testing.T,
	event string,
) (*lifecycleDeliveryFixture, *models.AgentSubscription) {
	t.Helper()
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "s1", models.TaskSessionStateCompleted, "",
	))
	require.NoError(t, fixture.repo.CreateTask(ctx, &models.Task{
		ID: "target-task", WorkspaceID: "ws1", WorkflowID: "wf1", Title: "Target",
		Priority: "medium",
	}))
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "target-session", TaskID: "target-task", State: models.TaskSessionStateRunning,
	}))
	subscription := &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetSession,
		TargetKey:  "session:target-session", TargetTaskID: "target-task",
		TargetSessionID: "target-session", TargetLabel: `Session "Target"`,
		Events: []string{event},
	}
	stored, _, err := fixture.repo.AdmitAgentSubscription(ctx, subscription, agentSubscriptionMaxActive)
	require.NoError(t, err)
	return fixture, stored
}

func admitDeliveryTestSubscription(
	t *testing.T,
	fixture *lifecycleDeliveryFixture,
	event string,
) *models.AgentSubscription {
	t.Helper()
	require.NoError(t, fixture.repo.CreateTask(context.Background(), &models.Task{ID: "target-task", WorkspaceID: "ws1", WorkflowID: "wf1", Title: "Target", State: "in_progress", Priority: "medium"}))
	subscription := &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetTask,
		TargetKey:  "task:target-task", TargetTaskID: "target-task",
		Events: []string{event},
	}
	stored, _, err := fixture.repo.AdmitAgentSubscription(
		context.Background(), subscription, agentSubscriptionMaxActive,
	)
	require.NoError(t, err)
	return stored
}
