package orchestrator

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestAgentSubscriptionSettledCycles(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "subscriber-task", "subscriber-session", "step1")
	if err := repo.UpdateTaskSessionState(ctx, "subscriber-session", models.TaskSessionStateRunning, ""); err != nil {
		t.Fatalf("set subscriber running: %v", err)
	}
	if err := repo.CreateTask(ctx, &models.Task{
		ID: "target-task", WorkspaceID: "ws1", WorkflowID: "wf1",
		WorkflowStepID: "step1", Title: "Target", State: v1.TaskStateInProgress, Priority: "medium",
	}); err != nil {
		t.Fatalf("create target task: %v", err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "target-session", TaskID: "target-task", State: models.TaskSessionStateWaitingForInput,
	}); err != nil {
		t.Fatalf("create target session: %v", err)
	}
	turn := &models.Turn{
		ID: "turn-first", TaskID: "target-task", TaskSessionID: "target-session",
		StartedAt: time.Now().UTC(), CompletedAt: timePointer(time.Now().UTC()),
	}
	if err := repo.CreateTurn(ctx, turn); err != nil {
		t.Fatalf("create completed target turn: %v", err)
	}
	subscription := &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "subscriber-task", SubscriberSessionID: "subscriber-session",
		TargetKind: models.AgentSubscriptionTargetSession, TargetKey: "session:target-session",
		TargetTaskID: "target-task", TargetSessionID: "target-session", Events: []string{"settled"},
	}
	if _, _, err := repo.AdmitAgentSubscription(ctx, subscription, 20); err != nil {
		t.Fatalf("admit subscription: %v", err)
	}

	service := createTestService(repo, newQueueTestStepGetter("step1"), newMockTaskRepo())
	if err := service.evaluateAgentSubscriptionSession(ctx, "target-task", "target-session"); err != nil {
		t.Fatalf("evaluate first settled cycle: %v", err)
	}
	first, err := repo.GetAgentSubscription(ctx, subscription.ID)
	if err != nil {
		t.Fatalf("read first occurrence: %v", err)
	}
	if first.WakeCount != 1 || first.Occurrences["settled"].LastKey != "turn-first" {
		t.Fatalf("first settled occurrence = %+v", first)
	}

	if err := service.evaluateAgentSubscriptionSession(ctx, "target-task", "target-session"); err != nil {
		t.Fatalf("repeat settled evaluation: %v", err)
	}
	replayed, err := repo.GetAgentSubscription(ctx, subscription.ID)
	if err != nil {
		t.Fatalf("read replayed occurrence: %v", err)
	}
	if replayed.WakeCount != 1 {
		t.Fatalf("replayed cycle wake count = %d, want 1", replayed.WakeCount)
	}

	next := &models.Turn{
		ID: "turn-second", TaskID: "target-task", TaskSessionID: "target-session",
		StartedAt: time.Now().UTC(), CompletedAt: timePointer(time.Now().UTC()),
	}
	if err := repo.CreateTurn(ctx, next); err != nil {
		t.Fatalf("create successor turn: %v", err)
	}
	if err := service.evaluateAgentSubscriptionSession(ctx, "target-task", "target-session"); err != nil {
		t.Fatalf("evaluate successor settled cycle: %v", err)
	}
	successor, err := repo.GetAgentSubscription(ctx, subscription.ID)
	if err != nil {
		t.Fatalf("read successor occurrence: %v", err)
	}
	if successor.WakeCount != 2 || successor.Occurrences["settled"].LastKey != "turn-second" {
		t.Fatalf("successor settled occurrence = %+v", successor)
	}
	queue := service.messageQueue.GetStatus(ctx, "subscriber-session")
	if queue.Count != 1 || !strings.Contains(queue.Entries[0].Content, "turn-second") {
		t.Fatalf("coalesced subscription wake = %+v", queue.Entries)
	}
}

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-001.3, AC-TASKS-AGENT-SUBSCRIPTIONS-002.1
func TestAgentSubscriptionAdmissionBaselinesSettledTarget(t *testing.T) {
	for _, kind := range []models.AgentSubscriptionTargetKind{
		models.AgentSubscriptionTargetSession,
		models.AgentSubscriptionTargetTask,
	} {
		for _, addEvent := range []bool{false, true} {
			name := string(kind)
			if addEvent {
				name += " with settled added on update"
			}
			t.Run(name, func(t *testing.T) {
				fixture := newLifecycleDeliveryFixture(t, false)
				ctx := context.Background()
				if err := fixture.repo.UpdateTaskSessionState(
					ctx, "s1", models.TaskSessionStateRunning, "",
				); err != nil {
					t.Fatal(err)
				}
				if err := fixture.repo.CreateTask(ctx, &models.Task{
					ID: "target-task", WorkspaceID: "ws1", WorkflowID: "wf1",
					Title: "Target", State: v1.TaskStateInProgress, Priority: "medium",
				}); err != nil {
					t.Fatal(err)
				}
				if err := fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
					ID: "target-session", TaskID: "target-task",
					State: models.TaskSessionStateWaitingForInput,
				}); err != nil {
					t.Fatal(err)
				}
				firstTurnAt := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
				if err := fixture.repo.CreateTurn(ctx, &models.Turn{
					ID: "turn-baseline", TaskID: "target-task", TaskSessionID: "target-session",
					StartedAt: firstTurnAt, CompletedAt: timePointer(firstTurnAt.Add(time.Minute)),
				}); err != nil {
					t.Fatal(err)
				}

				eventBus := bus.NewMemoryEventBus(testLogger())
				fixture.service.eventBus = eventBus
				fixture.service.subscribeAgentSubscriptionEvents()
				publishState := func(state models.TaskSessionState) {
					t.Helper()
					if err := eventBus.Publish(
						ctx, events.TaskSessionStateChanged,
						bus.NewEvent(events.TaskSessionStateChanged, "test", map[string]interface{}{
							"task_id":    "target-task",
							"session_id": "target-session",
							"new_state":  string(state),
							"updated_at": firstTurnAt.Add(2 * time.Minute).Format(time.RFC3339Nano),
						}),
					); err != nil {
						t.Fatal(err)
					}
				}
				candidate := func(requestedEvents []string) *models.AgentSubscription {
					targetKey := "session:target-session"
					if kind == models.AgentSubscriptionTargetTask {
						targetKey = "task:target-task"
					}
					subscription := &models.AgentSubscription{
						WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
						TargetKind: kind, TargetKey: targetKey, TargetTaskID: "target-task",
						Events: requestedEvents,
					}
					if kind == models.AgentSubscriptionTargetSession {
						subscription.TargetSessionID = "target-session"
					}
					return subscription
				}
				if addEvent {
					if _, _, err := fixture.service.AdmitAgentSubscription(
						ctx, candidate([]string{agentSubscriptionEventFailed}),
					); err != nil {
						t.Fatal(err)
					}
				}
				subscription, created, err := fixture.service.AdmitAgentSubscription(
					ctx, candidate([]string{agentSubscriptionEventFailed, agentSubscriptionEventSettled}),
				)
				if err != nil {
					t.Fatal(err)
				}
				if created == addEvent {
					t.Fatalf("created = %v, want %v", created, !addEvent)
				}
				stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
				if err != nil {
					t.Fatal(err)
				}
				baseline := stored.Occurrences[agentSubscriptionEventSettled].LastKey
				if baseline == "" {
					t.Error("settled baseline key is empty")
				}
				if kind == models.AgentSubscriptionTargetSession && baseline != "turn-baseline" {
					t.Errorf("session baseline = %q, want turn-baseline", baseline)
				}
				if kind == models.AgentSubscriptionTargetTask && len(baseline) != 64 {
					t.Errorf("task baseline length = %d, want 64", len(baseline))
				}

				publishState(models.TaskSessionStateWaitingForInput)
				if err := fixture.service.reconcileAgentSubscriptions(ctx); err != nil {
					t.Fatal(err)
				}
				stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
				if err != nil {
					t.Fatal(err)
				}
				if stored.WakeCount != 0 ||
					stored.Occurrences[agentSubscriptionEventSettled].Pending != nil {
					t.Fatalf("already-settled target produced a wake: %+v", stored)
				}

				if err := fixture.repo.UpdateTaskSessionState(
					ctx, "target-session", models.TaskSessionStateRunning, "",
				); err != nil {
					t.Fatal(err)
				}
				nextTurn := &models.Turn{
					ID: "turn-after-subscribe", TaskID: "target-task",
					TaskSessionID: "target-session", StartedAt: firstTurnAt.Add(2 * time.Minute),
				}
				if err := fixture.repo.CreateTurn(ctx, nextTurn); err != nil {
					t.Fatal(err)
				}
				publishState(models.TaskSessionStateRunning)
				if err := fixture.repo.CompleteTurn(
					ctx, nextTurn.ID,
				); err != nil {
					t.Fatal(err)
				}
				if err := fixture.repo.UpdateTaskSessionState(
					ctx, "target-session", models.TaskSessionStateWaitingForInput, "",
				); err != nil {
					t.Fatal(err)
				}
				publishState(models.TaskSessionStateWaitingForInput)

				stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
				if err != nil {
					t.Fatal(err)
				}
				if stored.WakeCount != 1 ||
					stored.Occurrences[agentSubscriptionEventSettled].LastKey == baseline {
					t.Fatalf("successor activity cycle was not delivered: %+v", stored)
				}
			})
		}
	}
}

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-002.3, AC-TASKS-AGENT-SUBSCRIPTIONS-002.4
type agentSubscriptionAdmissionBaselineCase struct {
	name       string
	event      string
	pendingID  string
	turnID     string
	permission bool
	failed     bool
}

func TestAgentSubscriptionAdmissionBaselinesExistingInputAndFailure(t *testing.T) {
	tests := []agentSubscriptionAdmissionBaselineCase{
		{
			name:   "failure",
			event:  agentSubscriptionEventFailed,
			turnID: "turn-failure",
			failed: true,
		},
		{
			name:      "clarification",
			event:     agentSubscriptionEventNeedsInput,
			pendingID: "question-1",
			turnID:    "turn-question",
		},
		{
			name:       "permission",
			event:      agentSubscriptionEventNeedsInput,
			pendingID:  "permission-1",
			permission: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := newLifecycleDeliveryFixture(t, false)
			ctx := context.Background()
			if err := fixture.repo.UpdateTaskSessionState(
				ctx, "s1", models.TaskSessionStateRunning, "",
			); err != nil {
				t.Fatal(err)
			}
			if err := fixture.repo.CreateTask(ctx, &models.Task{
				ID: "target-task", WorkspaceID: "ws1", WorkflowID: "wf1",
				Title: "Target", State: v1.TaskStateInProgress, Priority: "medium",
			}); err != nil {
				t.Fatal(err)
			}
			if err := fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
				ID: "target-session", TaskID: "target-task",
				State: models.TaskSessionStateWaitingForInput,
			}); err != nil {
				t.Fatal(err)
			}
			seedAgentSubscriptionAdmissionBaselineTarget(t, fixture, test)
			if test.permission {
				fixture.manager.listPermissionsFunc = func(
					context.Context, string,
				) ([]streams.PendingAgentPermission, error) {
					return []streams.PendingAgentPermission{{PendingID: test.pendingID}}, nil
				}
			}
			subscription, _, err := fixture.service.AdmitAgentSubscription(
				ctx, &models.AgentSubscription{
					WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
					TargetKind: models.AgentSubscriptionTargetSession,
					TargetKey:  "session:target-session", TargetTaskID: "target-task",
					TargetSessionID: "target-session", Events: []string{test.event},
				},
			)
			if err != nil {
				t.Fatal(err)
			}
			wantKeys := []string{"target-session:" + test.pendingID}
			if test.failed {
				wantKeys = []string{"target-session:" + test.turnID}
			} else if test.name == "clarification" {
				wantKeys = []string{
					"target-session:question-1", "target-session:question-2",
				}
			}
			stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got := stored.Occurrences[test.event]; got.LastKey != "" ||
				!reflect.DeepEqual(got.SeenKeys, wantKeys) {
				t.Errorf("baseline occurrence = %+v, want seen keys %v and empty last key",
					got, wantKeys)
			}
			for range 2 {
				if err := fixture.service.reconcileAgentSubscriptions(ctx); err != nil {
					t.Fatal(err)
				}
			}
			stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			if err != nil {
				t.Fatal(err)
			}
			if stored.WakeCount != 0 ||
				stored.Occurrences[test.event].Pending != nil {
				t.Errorf("already-existing %s condition produced a wake: %+v", test.event, stored)
			}
			switch test.name {
			case "failure":
				nextTurn := &models.Turn{
					ID: "turn-after-subscribe", TaskID: "target-task",
					TaskSessionID: "target-session",
					StartedAt:     time.Date(2026, 12, 24, 13, 0, 0, 0, time.UTC),
					CompletedAt:   timePointer(time.Date(2026, 12, 24, 13, 1, 0, 0, time.UTC)),
					Metadata:      map[string]interface{}{models.TurnMetaKeyErrorTerminated: true},
				}
				if err := fixture.repo.CreateTurn(ctx, nextTurn); err != nil {
					t.Fatal(err)
				}
			case "clarification":
				if err := fixture.repo.CreateMessage(ctx, &models.Message{
					ID: "question-message-2", TaskID: "target-task",
					TaskSessionID: "target-session", TurnID: test.turnID,
					AuthorType: models.MessageAuthorAgent,
					Type:       models.MessageTypeClarificationRequest, Content: "One more thing?",
					RequestsInput: true,
					Metadata:      map[string]interface{}{"pending_id": "question-3"},
				}); err != nil {
					t.Fatal(err)
				}
			case "permission":
				fixture.manager.listPermissionsFunc = func(
					context.Context, string,
				) ([]streams.PendingAgentPermission, error) {
					return []streams.PendingAgentPermission{
						{PendingID: test.pendingID}, {PendingID: "permission-2"},
					}, nil
				}
			}
			if err := fixture.service.reconcileAgentSubscriptions(ctx); err != nil {
				t.Fatal(err)
			}
			stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			if err != nil {
				t.Fatal(err)
			}
			if stored.WakeCount != 1 {
				t.Errorf("new %s condition wake count = %d, want 1", test.event, stored.WakeCount)
			}
		})
	}
}

func seedAgentSubscriptionAdmissionBaselineTarget(
	t *testing.T,
	fixture *lifecycleDeliveryFixture,
	test agentSubscriptionAdmissionBaselineCase,
) {
	t.Helper()
	if test.turnID == "" {
		return
	}
	startedAt := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	turn := &models.Turn{
		ID: test.turnID, TaskID: "target-task", TaskSessionID: "target-session",
		StartedAt: startedAt,
	}
	if test.failed {
		turn.CompletedAt = timePointer(startedAt.Add(time.Minute))
		turn.Metadata = map[string]interface{}{
			models.TurnMetaKeyErrorTerminated: true,
		}
	}
	if err := fixture.repo.CreateTurn(context.Background(), turn); err != nil {
		t.Fatal(err)
	}
	if test.event != agentSubscriptionEventNeedsInput {
		return
	}
	seedAgentSubscriptionAdmissionBaselineInput(t, fixture, test)
}

func seedAgentSubscriptionAdmissionBaselineInput(
	t *testing.T,
	fixture *lifecycleDeliveryFixture,
	test agentSubscriptionAdmissionBaselineCase,
) {
	t.Helper()
	message := &models.Message{
		ID: "question-message", TaskID: "target-task",
		TaskSessionID: "target-session", TurnID: test.turnID,
		AuthorType: models.MessageAuthorAgent,
		Type:       models.MessageTypeClarificationRequest, Content: "Continue?",
		RequestsInput: true,
		Metadata:      map[string]interface{}{"pending_id": test.pendingID},
	}
	if err := fixture.repo.CreateMessage(context.Background(), message); err != nil {
		t.Fatal(err)
	}
	if test.name != "clarification" {
		return
	}
	extra := &models.Message{
		ID: "question-message-extra", TaskID: "target-task",
		TaskSessionID: "target-session", TurnID: test.turnID,
		AuthorType: models.MessageAuthorAgent,
		Type:       models.MessageTypeClarificationRequest,
		Content:    "One more thing?", RequestsInput: true,
		Metadata: map[string]interface{}{"pending_id": "question-2"},
	}
	if err := fixture.repo.CreateMessage(context.Background(), extra); err != nil {
		t.Fatal(err)
	}
}

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-001.3, AC-TASKS-AGENT-SUBSCRIPTIONS-002.3, AC-TASKS-AGENT-SUBSCRIPTIONS-002.4
func TestAgentSubscriptionTaskAdmissionBaselinesAllExistingEventKeys(t *testing.T) {
	for _, event := range []string{agentSubscriptionEventNeedsInput, agentSubscriptionEventFailed} {
		t.Run(event, func(t *testing.T) {
			fixture := newLifecycleDeliveryFixture(t, false)
			ctx := context.Background()
			require.NoError(t, fixture.repo.CreateTask(ctx, &models.Task{
				ID: "target-task", WorkspaceID: "ws1", WorkflowID: "wf1",
				Title: "Target", State: v1.TaskStateInProgress, Priority: "medium",
			}))

			now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
			for _, sessionID := range []string{"a-session", "z-session"} {
				state := models.TaskSessionStateWaitingForInput
				if event == agentSubscriptionEventFailed {
					state = models.TaskSessionStateFailed
				}
				require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
					ID: sessionID, TaskID: "target-task", State: state,
				}))
				turn := &models.Turn{
					ID: "turn-" + sessionID, TaskID: "target-task",
					TaskSessionID: sessionID, StartedAt: now,
					CompletedAt: timePointer(now.Add(time.Minute)),
				}
				if event == agentSubscriptionEventFailed {
					turn.Metadata = map[string]interface{}{
						models.TurnMetaKeyErrorTerminated: true,
					}
				}
				require.NoError(t, fixture.repo.CreateTurn(ctx, turn))
				if event == agentSubscriptionEventNeedsInput {
					require.NoError(t, fixture.repo.CreateMessage(ctx, &models.Message{
						ID: "question-" + sessionID, TaskID: "target-task",
						TaskSessionID: sessionID, TurnID: turn.ID,
						AuthorType: models.MessageAuthorAgent,
						Type:       models.MessageTypeClarificationRequest,
						Content:    "Continue?", RequestsInput: true,
						Metadata: map[string]interface{}{
							"pending_id": "pending-" + sessionID,
						},
					}))
				}
			}

			subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
				WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
				TargetKind: models.AgentSubscriptionTargetTask,
				TargetKey:  "task:target-task", TargetTaskID: "target-task",
				Events: []string{event},
			})
			require.NoError(t, err)

			require.NoError(t, fixture.service.reconcileAgentSubscriptions(ctx))
			stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			require.NoError(t, err)
			require.Zero(t, stored.WakeCount, "pre-existing event keys must not wake")
			require.Nil(t, stored.Occurrences[event].Pending)
			require.Empty(t, stored.Occurrences[event].LastKey,
				"baseline keys are not the most recently recorded occurrence")
			wantKeys := []string{"a-session:pending-a-session", "z-session:pending-z-session"}
			if event == agentSubscriptionEventFailed {
				wantKeys = []string{"a-session:turn-a-session", "z-session:turn-z-session"}
			}
			require.Equal(t, wantKeys, stored.Occurrences[event].SeenKeys)
			require.NoError(t, fixture.service.reconcileAgentSubscriptions(ctx))
			stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			require.NoError(t, err)
			require.Zero(t, stored.WakeCount, "second reconciliation must not replay baseline keys")

			if event == agentSubscriptionEventFailed {
				require.NoError(t, fixture.repo.CreateTurn(ctx, &models.Turn{
					ID: "turn-new-failure", TaskID: "target-task", TaskSessionID: "a-session",
					StartedAt:   now.Add(2 * time.Minute),
					CompletedAt: timePointer(now.Add(3 * time.Minute)),
					Metadata: map[string]interface{}{
						models.TurnMetaKeyErrorTerminated: true,
					},
				}))
			} else {
				require.NoError(t, fixture.repo.CreateMessage(ctx, &models.Message{
					ID: "question-new", TaskID: "target-task", TaskSessionID: "a-session",
					TurnID: "turn-a-session", AuthorType: models.MessageAuthorAgent,
					Type: models.MessageTypeClarificationRequest, Content: "One more thing?",
					RequestsInput: true, Metadata: map[string]interface{}{"pending_id": "pending-new"},
				}))
			}
			require.NoError(t, fixture.service.reconcileAgentSubscriptions(ctx))
			stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			require.NoError(t, err)
			require.EqualValues(t, 1, stored.WakeCount, "a new event key must still wake")
		})
	}
}

func timePointer(value time.Time) *time.Time { return &value }
