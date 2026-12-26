package orchestrator

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/stretchr/testify/require"
)

type agentSubscriptionAdmissionHookRepo struct {
	Repository  *sqliterepo.Repository
	beforeAdmit func(context.Context)
}

func (r *agentSubscriptionAdmissionHookRepo) AdmitAgentSubscription(
	ctx context.Context,
	candidate *models.AgentSubscription,
	maxActive int,
) (*models.AgentSubscription, bool, error) {
	if r.beforeAdmit != nil {
		r.beforeAdmit(ctx)
	}
	return r.Repository.AdmitAgentSubscription(ctx, candidate, maxActive)
}

type agentSubscriptionBaselineHookRepo struct {
	Repository       *sqliterepo.Repository
	targetSessionID  string
	targetReads      atomic.Int32
	beforeSecondRead func(context.Context)
}

func (r *agentSubscriptionBaselineHookRepo) GetTaskSession(
	ctx context.Context,
	sessionID string,
) (*models.TaskSession, error) {
	if sessionID == r.targetSessionID && r.targetReads.Add(1) == 2 {
		r.beforeSecondRead(ctx)
	}
	return r.Repository.GetTaskSession(ctx, sessionID)
}

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-002.4, AC-TASKS-AGENT-SUBSCRIPTIONS-004.6
func TestAgentSubscriptionAdmissionEvaluatesConditionStartedBeforeInsert(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	require.NoError(t, fixture.repo.CreateTask(ctx, &models.Task{
		ID: "target-task", WorkspaceID: "ws1", WorkflowID: "wf1",
		Title: "Target", State: "in_progress", Priority: "medium",
	}))
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "target-session", TaskID: "target-task", State: models.TaskSessionStateRunning,
	}))

	eventBus := bus.NewMemoryEventBus(testLogger())
	fixture.service.eventBus = eventBus
	fixture.service.subscribeAgentSubscriptionEvents()
	raceRepo := &agentSubscriptionAdmissionHookRepo{
		Repository: fixture.repo,
		beforeAdmit: func(ctx context.Context) {
			now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
			require.NoError(t, fixture.repo.UpdateTaskSessionState(
				ctx, "target-session", models.TaskSessionStateFailed, "",
			))
			require.NoError(t, fixture.repo.CreateTurn(ctx, &models.Turn{
				ID: "failed-during-admission", TaskID: "target-task",
				TaskSessionID: "target-session", StartedAt: now,
				CompletedAt: timePointer(now.Add(time.Minute)),
			}))
			require.NoError(t, eventBus.Publish(
				ctx, events.TaskSessionStateChanged,
				bus.NewEvent(events.TaskSessionStateChanged, "test", map[string]any{
					"task_id": "target-task", "session_id": "target-session",
					"new_state":  string(models.TaskSessionStateFailed),
					"updated_at": now.Format(time.RFC3339Nano),
				}),
			))
		},
	}
	fixture.service.repo = newRepoDouble(raceRepo)

	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetSession,
		TargetKey:  "session:target-session", TargetTaskID: "target-task",
		TargetSessionID: "target-session", Events: []string{agentSubscriptionEventFailed},
	})
	require.NoError(t, err)

	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount,
		"a condition that begins after baselining but before insertion must be evaluated")
	require.Equal(t, "target-session:failed-during-admission",
		stored.Occurrences[agentSubscriptionEventFailed].LastKey)
}

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-001.1, AC-TASKS-AGENT-SUBSCRIPTIONS-002.4
func TestAgentSubscriptionAdmissionReadsStateAfterBaseline(t *testing.T) {
	const targetSessionID = "target-session"
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	require.NoError(t, fixture.repo.CreateTask(ctx, &models.Task{
		ID: "target-task", WorkspaceID: "ws1", WorkflowID: "wf1",
		Title: "Target", State: "in_progress", Priority: "medium",
	}))
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: targetSessionID, TaskID: "target-task", State: models.TaskSessionStateRunning,
	}))
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	fixture.service.repo = newRepoDouble(&agentSubscriptionBaselineHookRepo{
		Repository:      fixture.repo,
		targetSessionID: targetSessionID,
		beforeSecondRead: func(ctx context.Context) {
			require.NoError(t, fixture.repo.UpdateTaskSessionState(
				ctx, targetSessionID, models.TaskSessionStateFailed, "",
			))
			require.NoError(t, fixture.repo.CreateTurn(ctx, &models.Turn{
				ID: "failed-after-baseline", TaskID: "target-task",
				TaskSessionID: targetSessionID, StartedAt: now,
			}))
		},
	})

	subscription, _, state, _, err := fixture.service.AdmitAgentSubscriptionWithState(
		ctx, &models.AgentSubscription{
			WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
			TargetKind: models.AgentSubscriptionTargetSession,
			TargetKey:  "session:target-session", TargetTaskID: "target-task",
			TargetSessionID: targetSessionID, Events: []string{agentSubscriptionEventFailed},
		},
	)
	require.NoError(t, err)
	require.Equal(t, agentSubscriptionEventFailed, state,
		"the state is read after the baseline and reflects a concurrent change")

	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount)
	require.Equal(t, "target-session:failed-after-baseline",
		stored.Occurrences[agentSubscriptionEventFailed].LastKey)
}
