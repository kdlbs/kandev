package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/task/models"
)

func TestAgentSubscriptionFeedbackWakeReachesAgent(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	dispatched := make(chan struct{}, 1)
	fixture.atTransport = func() {
		select {
		case dispatched <- struct{}{}:
		default:
		}
	}
	initial := &github.TaskPR{
		TaskID: "t1", WorkspaceID: "ws1", GitHubHost: "github.com", Owner: "acme", Repo: "app",
		PRNumber: 482, PRURL: "https://github.com/acme/app/pull/482", State: "open", HeadSHA: "head-a",
	}
	fixture.service.SetGitHubService(&mockGitHubService{taskPRs: []*github.TaskPR{initial}})
	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetChangeRequest,
		TargetKey:  "change_request:github:github.com:acme/app#482", TargetTaskID: "t1",
		TargetURL: initial.PRURL, TargetLabel: "acme/app#482",
		Events: []string{agentSubscriptionEventNewFeedback},
	})
	require.NoError(t, err)

	updated := *initial
	updated.CommentCount = 1
	require.NoError(t, fixture.service.evaluateGitHubChangeRequestSubscription(ctx, subscription, &updated))

	require.Eventually(t, func() bool {
		stored, readErr := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
		return readErr == nil && stored.Occurrences[agentSubscriptionEventNewFeedback].Pending == nil &&
			fixture.service.messageQueue.GetStatus(ctx, "s1").Count == 0
	}, 5*time.Second, 10*time.Millisecond)
	select {
	case <-dispatched:
	case <-time.After(5 * time.Second):
		t.Fatal("the feedback wake did not reach the agent")
	}
	require.Equal(t, 1, fixture.calls, "the feedback wake must reach the agent")

	// A replay after a lost dispatch must survive a later non-firing observation.
	delivered, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	wakeID := delivered.Occurrences[agentSubscriptionEventNewFeedback].WakeID
	lowered := updated
	lowered.CommentCount = 0
	require.NoError(t, fixture.service.evaluateGitHubChangeRequestSubscription(ctx, delivered, &lowered))
	rebased, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.NotEqual(t, delivered.Occurrences[agentSubscriptionEventNewFeedback].LastKey,
		rebased.Occurrences[agentSubscriptionEventNewFeedback].LastKey)
	_, reason := agentSubscriptionDispatchPendingMatches(rebased, agentSubscriptionEventNewFeedback, wakeID, false)
	require.Empty(t, reason)
}
