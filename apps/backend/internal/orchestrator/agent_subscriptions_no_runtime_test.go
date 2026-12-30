package orchestrator

import (
	"context"
	"testing"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestAgentSubscriptionNeedsInputBaselineAllowsSessionWithoutRuntime(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	require.NoError(t, fixture.repo.CreateTask(ctx, &models.Task{
		ID: "target-task", WorkspaceID: "ws1", WorkflowID: "wf1",
		Title: "Target", State: "in_progress", Priority: "medium",
	}))
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "target-session", TaskID: "target-task", State: models.TaskSessionStateWaitingForInput,
	}))
	fixture.manager.listPermissionsFunc = func(context.Context, string) ([]streams.PendingAgentPermission, error) {
		return nil, agentruntime.ErrNoExecutionForSession
	}

	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetSession,
		TargetKey:  "session:target-session", TargetTaskID: "target-task",
		TargetSessionID: "target-session", Events: []string{agentSubscriptionEventNeedsInput},
	})
	require.NoError(t, err)
	require.NoError(t, fixture.service.reconcileAgentSubscriptions(ctx))
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.Zero(t, stored.WakeCount)
}

func TestAgentSubscriptionSettlesWhenPermissionReadHasNoRuntime(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	require.NoError(t, fixture.repo.CreateTask(ctx, &models.Task{
		ID: "target-task", WorkspaceID: "ws1", WorkflowID: "wf1",
		Title: "Target", State: "in_progress", Priority: "medium",
	}))
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "target-session", TaskID: "target-task", State: models.TaskSessionStateRunning,
	}))
	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetSession,
		TargetKey:  "session:target-session", TargetTaskID: "target-task",
		TargetSessionID: "target-session", Events: []string{agentSubscriptionEventSettled},
	})
	require.NoError(t, err)
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	require.NoError(t, fixture.repo.CreateTurn(ctx, &models.Turn{
		ID: "target-turn", TaskID: "target-task", TaskSessionID: "target-session",
		StartedAt: now, CompletedAt: timePointer(now.Add(time.Minute)),
	}))
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "target-session", models.TaskSessionStateWaitingForInput, "",
	))
	fixture.manager.listPermissionsFunc = func(context.Context, string) ([]streams.PendingAgentPermission, error) {
		return nil, agentruntime.ErrNoExecutionForSession
	}

	require.NoError(t, fixture.service.evaluateAgentSubscriptionSession(
		ctx, "target-task", "target-session",
	))
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount)
}
