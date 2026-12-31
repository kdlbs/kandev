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
	require.Equal(t, 1, fixture.calls, "the feedback wake must reach the agent")
}

func TestAgentSubscriptionOccurrenceCurrentID(t *testing.T) {
	pending := models.AgentSubscriptionOccurrence{
		LastKey: "newer",
		Pending: &models.AgentSubscriptionPendingOccurrence{OccurrenceID: "sub:new_feedback:older:3"},
	}
	require.True(t, pending.IsCurrentOccurrenceID("sub", "new_feedback", "sub:new_feedback:older:3"),
		"a moved baseline must not discard the pending wake")
	require.False(t, pending.IsCurrentOccurrenceID("sub", "new_feedback", "sub:new_feedback:older:2"))

	admitted := models.AgentSubscriptionOccurrence{LastKey: "key"}
	require.True(t, admitted.IsCurrentOccurrenceID("sub", "new_feedback", "sub:new_feedback:key:4"))
	require.True(t, admitted.IsCurrentOccurrenceID("sub", "checks_finished", "sub:checks_finished:key"))
	require.False(t, admitted.IsCurrentOccurrenceID("sub", "checks_finished", "sub:checks_finished:key:4"))
}
