package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestAgentSubscriptionRepeatedObservationDoesNotBumpRevision(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	fixture.service.SetGitHubService(&mockGitHubService{taskPRs: []*github.TaskPR{{
		TaskID: "t1", WorkspaceID: "ws1", GitHubHost: "github.com", Owner: "acme", Repo: "app",
		PRNumber: 482, PRURL: "https://github.com/acme/app/pull/482", State: "open", HeadSHA: "head-a",
		ReviewCount: 1, ReviewState: "approved",
	}}})
	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetChangeRequest,
		TargetKey:  "change_request:github:github.com:acme/app#482", TargetTaskID: "t1",
		Events: []string{"new_feedback"},
	})
	require.NoError(t, err)
	observedAt := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	feedback := agentSubscriptionFeedbackSnapshot{ReviewCount: 1, ReviewState: "approved"}
	require.NoError(t, fixture.service.evaluateAgentSubscriptionChangeRequest(ctx,
		subscription.ID, nil, feedback, observedAt, observedAt))
	first, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.Zero(t, first.WakeCount, "an unchanged feedback baseline must not create a wake")
	require.NoError(t, fixture.service.evaluateAgentSubscriptionChangeRequest(ctx,
		subscription.ID, nil, feedback, observedAt, observedAt))
	second, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.Equal(t, first.Revision, second.Revision, "unchanged observation must not write or bump revision")
	require.NoError(t, fixture.service.evaluateAgentSubscriptionChangeRequest(ctx,
		subscription.ID, nil, feedback, observedAt.Add(-time.Minute), observedAt.Add(-time.Minute)))
	third, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.Equal(t, second.Revision, third.Revision, "an older unchanged observation must not write")
	require.Equal(t, observedAt, *third.LastObservedAt, "last_observed_at must not move backwards")
}

func TestAgentSubscriptionCheckSettlementThresholds(t *testing.T) {
	base := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name     string
		snapshot agentSubscriptionCheckSnapshot
		want     string
	}{
		{
			name: "finished before confirmation delay",
			snapshot: agentSubscriptionCheckSnapshot{
				SetDigest: "finished", Finished: 2, Passed: 2,
				UnchangedSince: base, ObservedAt: base.Add(time.Minute - time.Second),
			},
		},
		{
			name: "finished after confirmation delay",
			snapshot: agentSubscriptionCheckSnapshot{
				HeadSHA: "head-a", SetDigest: "finished", Finished: 2, Passed: 1, Failed: 1,
				FailedNames: []string{"lint"}, UnchangedSince: base, ObservedAt: base.Add(time.Minute),
			},
			want: agentSubscriptionEventChecksFinished,
		},
		{
			name: "running check never stalls",
			snapshot: agentSubscriptionCheckSnapshot{
				SetDigest: "running", Running: 1, Unfinished: 1,
				UnchangedSince: base, ObservedAt: base.Add(time.Hour),
			},
		},
		{
			name: "unfinished waits until ten minutes",
			snapshot: agentSubscriptionCheckSnapshot{
				SetDigest: "queued", Unfinished: 1,
				UnchangedSince: base, ObservedAt: base.Add(10*time.Minute - time.Second),
			},
		},
		{
			name: "unfinished stalls at ten minutes",
			snapshot: agentSubscriptionCheckSnapshot{
				SetDigest: "queued", Unfinished: 1,
				UnchangedSince: base, ObservedAt: base.Add(10 * time.Minute),
			},
			want: agentSubscriptionEventChecksStalled,
		},
		{
			name: "empty check set stalls",
			snapshot: agentSubscriptionCheckSnapshot{
				SetDigest: "empty", UnchangedSince: base, ObservedAt: base.Add(10 * time.Minute),
			},
			want: agentSubscriptionEventChecksStalled,
		},
		{
			name: "poller pause is not elapsed evidence",
			snapshot: agentSubscriptionCheckSnapshot{
				SetDigest: "queued", Unfinished: 1,
				UnchangedSince: base, ObservedAt: base.Add(5 * time.Minute),
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			event := agentSubscriptionCheckEvent(&test.snapshot)
			require.Equal(t, test.want, event)
		})
	}
}
