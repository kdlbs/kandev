package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/stretchr/testify/require"
)

// A running subscriber retains queued wakes for payload assertions.
func newQueuedChangeRequestWakeFixture(t *testing.T) *lifecycleDeliveryFixture {
	t.Helper()
	fixture := newLifecycleDeliveryFixture(t, false)
	require.NoError(t, fixture.repo.UpdateTaskSessionState(context.Background(), "s1", models.TaskSessionStateRunning, ""))
	return fixture
}

func TestAgentSubscriptionGitHubFeedbackFingerprintAndDecrease(t *testing.T) {
	fixture := newQueuedChangeRequestWakeFixture(t)
	ctx := context.Background()
	initial := &github.TaskPR{
		TaskID: "t1", WorkspaceID: "ws1", GitHubHost: "github.com", Owner: "acme", Repo: "app",
		PRNumber: 482, PRURL: "https://github.com/acme/app/pull/482", State: "open", HeadSHA: "head-a",
		ReviewCount: 1, CommentCount: 0,
	}
	ghService := &mockGitHubService{taskPRs: []*github.TaskPR{initial}}
	fixture.service.SetGitHubService(ghService)

	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetChangeRequest,
		TargetKey:  "change_request:github:github.com:acme/app#482", TargetTaskID: "t1",
		TargetURL: initial.PRURL, TargetLabel: "acme/app#482",
		Events: []string{"new_feedback"},
	})
	require.NoError(t, err)
	require.NotNil(t, subscription)

	updated := *initial
	updated.ReviewCount = 2
	publish := func(pr *github.TaskPR) {
		t.Helper()
		require.NoError(t, fixture.service.evaluateGitHubChangeRequestSubscription(ctx, subscription, pr))
	}
	publish(&updated)
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount, "a review count increase must wake once")
	firstOccurrence := agentSubscriptionPending(stored, agentSubscriptionEventNewFeedback)
	require.NotNil(t, firstOccurrence)
	require.NotNil(t, firstOccurrence.FeedbackWake)
	require.Equal(t, 1, firstOccurrence.FeedbackWake.NewApprovals)
	cleared, err := fixture.repo.ClearAgentSubscriptionOccurrence(ctx, subscription.ID,
		"new_feedback", firstOccurrence.OccurrenceID)
	require.NoError(t, err)
	require.True(t, cleared, "the first wake must be complete before a later recurrence is delivered")

	publish(&updated)
	stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount, "the same feedback fingerprint must stay silent")

	decreased := *initial
	publish(&decreased)
	stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount, "a decrease updates the baseline without a wake")

	publish(&updated)
	stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 2, stored.WakeCount, "a real increase after a decrease must wake again")
	require.Empty(t, stored.Occurrences["new_feedback"].SeenKeys,
		"feedback fingerprints compare with the previous observation only")

	stateChange := updated
	stateChange.ReviewState = "changes_requested"
	stateChange.UnresolvedReviewThreads = 2
	publish(&stateChange)
	stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	stateOccurrence := agentSubscriptionPending(stored, agentSubscriptionEventNewFeedback)
	require.NotNil(t, stateOccurrence)
	require.NotNil(t, stateOccurrence.FeedbackWake)
	require.Equal(t, ciAutomationChangesRequested, stateOccurrence.FeedbackWake.ReviewState)
	require.Equal(t, 2, stateOccurrence.FeedbackWake.UnresolvedThreads)
	require.Empty(t, stored.Occurrences["new_feedback"].SeenKeys)
}

func TestAgentSubscriptionGitHubRejectsStaleFeedbackSnapshot(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	base := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	initial := &github.TaskPR{
		TaskID: "t1", WorkspaceID: "ws1", GitHubHost: "github.com", Owner: "acme", Repo: "app",
		PRNumber: 482, PRURL: "https://github.com/acme/app/pull/482", State: "open", HeadSHA: "head-a",
		ReviewCount: 1, UpdatedAt: base,
	}
	fixture.service.SetGitHubService(&mockGitHubService{taskPRs: []*github.TaskPR{initial}})
	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetChangeRequest,
		TargetKey:  "change_request:github:github.com:acme/app#482", TargetTaskID: "t1",
		Events: []string{agentSubscriptionEventNewFeedback},
	})
	require.NoError(t, err)

	newer := *initial
	newer.UpdatedAt = base.Add(2 * time.Minute)
	newer.ReviewCount = 2
	require.NoError(t, fixture.service.evaluateGitHubChangeRequestSubscription(ctx, subscription, &newer))
	older := *initial
	older.UpdatedAt = base.Add(time.Minute)
	older.ReviewCount = 3
	require.NoError(t, fixture.service.evaluateGitHubChangeRequestSubscription(ctx, subscription, &older))
	require.NoError(t, fixture.service.evaluateGitHubChangeRequestSubscription(ctx, subscription, &newer))

	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount, "a stale feedback snapshot must not replace the newer baseline")
	require.Equal(t, agentSubscriptionFeedbackKey(taskPRFeedbackSnapshot(&newer)),
		stored.Occurrences[agentSubscriptionEventNewFeedback].LastKey)
}

func TestAgentSubscriptionNewHeadFeedbackResetAndRefillDoesNotWake(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	initial := &github.TaskPR{
		TaskID: "t1", WorkspaceID: "ws1", GitHubHost: "github.com", Owner: "acme", Repo: "app",
		PRNumber: 482, PRURL: "https://github.com/acme/app/pull/482", State: "open", HeadSHA: "head-a",
		ReviewCount: 1, ReviewState: "approved",
	}
	service := &mockGitHubService{taskPRs: []*github.TaskPR{initial}}
	fixture.service.SetGitHubService(service)
	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetChangeRequest,
		TargetKey:  "change_request:github:github.com:acme/app#482", TargetTaskID: "t1",
		TargetURL: initial.PRURL, TargetLabel: "acme/app#482", Events: []string{"new_feedback"},
	})
	require.NoError(t, err)

	reset := *initial
	reset.HeadSHA, reset.ReviewCount, reset.ReviewState = "head-b", 0, ""
	require.NoError(t, fixture.service.evaluateGitHubChangeRequestSubscription(ctx, subscription, &reset))
	refilled := reset
	refilled.ReviewCount, refilled.ReviewState = 1, "approved"
	refilledReviewCount := refilled.ReviewCount
	refilled.InboxEvidence = &github.InboxEvidence{ReviewHistory: &github.InboxEvidenceGroup{
		HeadSHA: refilled.HeadSHA, ReviewCount: &refilledReviewCount,
	}}
	require.NoError(t, fixture.service.evaluateGitHubChangeRequestSubscription(ctx, subscription, &refilled))
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.Zero(t, stored.WakeCount, "resetting and refilling old review evidence on a new head is not new feedback")
}

func TestAgentSubscriptionGitHubCommentIncreaseWakes(t *testing.T) {
	fixture := newQueuedChangeRequestWakeFixture(t)
	ctx := context.Background()
	initial := &github.TaskPR{
		TaskID: "t1", WorkspaceID: "ws1", GitHubHost: "github.com", Owner: "acme", Repo: "app",
		PRNumber: 482, PRURL: "https://github.com/acme/app/pull/482", State: "open", HeadSHA: "head-a",
		CommentCount: 2,
	}
	fixture.service.SetGitHubService(&mockGitHubService{taskPRs: []*github.TaskPR{initial}})
	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetChangeRequest,
		TargetKey:  "change_request:github:github.com:acme/app#482", TargetTaskID: "t1",
		TargetURL: initial.PRURL, TargetLabel: "acme/app#482", Events: []string{"new_feedback"},
	})
	require.NoError(t, err)

	updated := *initial
	updated.CommentCount++
	require.NoError(t, fixture.service.evaluateGitHubChangeRequestSubscription(ctx, subscription, &updated))
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount)
	pending := agentSubscriptionPending(stored, agentSubscriptionEventNewFeedback)
	require.NotNil(t, pending)
	require.NotNil(t, pending.FeedbackWake)
	require.Equal(t, 1, pending.FeedbackWake.NewComments)
}

func TestAgentSubscriptionGitHubChecksFinished(t *testing.T) {
	fixture := newQueuedChangeRequestWakeFixture(t)
	ctx := context.Background()
	base := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	initial := taskPRWithSettlement("head-a", "running", base, base,
		github.CheckSettlement{Running: 1, Unfinished: 1})
	ghService := &mockGitHubService{taskPRs: []*github.TaskPR{initial}}
	fixture.service.SetGitHubService(ghService)
	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetChangeRequest,
		TargetKey:  "change_request:github:github.com:acme/app#482", TargetTaskID: "t1",
		TargetURL: initial.PRURL, TargetLabel: "acme/app#482", Events: []string{"checks_finished"},
	})
	require.NoError(t, err)

	publish := func(pr *github.TaskPR) *models.AgentSubscription {
		t.Helper()
		require.NoError(t, fixture.service.evaluateGitHubChangeRequestSubscription(ctx, subscription, pr))
		stored, readErr := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
		require.NoError(t, readErr)
		return stored
	}
	mixed := taskPRWithSettlement("head-a", "mixed", base, base,
		github.CheckSettlement{Running: 1, Unfinished: 1, Finished: 1, Passed: 0, Failed: 1, FailedNames: []string{"lint"}})
	mixed.CheckSummary.Settlement.ObservedAt = base.Add(time.Hour)
	mixed.CheckSummary.Settlement.UnchangedSince = base
	ghService.taskPRs = []*github.TaskPR{mixed}
	require.Zero(t, publish(mixed).WakeCount, "a failed check must not fire while another check runs")

	rollupFailure := *mixed
	rollupFailure.CheckSummary = nil
	rollupFailure.ChecksState = "failure"
	require.Zero(t, publish(&rollupFailure).WakeCount, "rollup-only failure is not selected-set evidence")

	finishedAt := base.Add(20 * time.Minute)
	finished := taskPRWithSettlement("head-a", "finished-failed", finishedAt, finishedAt,
		github.CheckSettlement{Finished: 2, Passed: 1, Failed: 1, FailedNames: []string{"lint"}})
	require.Zero(t, publish(finished).WakeCount, "the first complete observation starts the confirmation window")
	finished = taskPRWithSettlement("head-a", "finished-failed", finishedAt, finishedAt,
		github.CheckSettlement{Finished: 2, Passed: 1, Failed: 1, FailedNames: []string{"lint"}})
	finished.CheckSummary.Settlement.ObservedAt = finishedAt.Add(time.Minute)
	failedWake := publish(finished)
	require.EqualValues(t, 1, failedWake.WakeCount)
	require.Equal(t, []string{"lint"}, failedWake.Occurrences["checks_finished"].Pending.CheckWake.FailedNames)
	finished.CheckSummary.Settlement.ObservedAt = finishedAt.Add(2 * time.Minute)
	require.EqualValues(t, 1, publish(finished).WakeCount, "the same check set fires only once")

	skippedAt := finishedAt.Add(10 * time.Minute)
	skipped := taskPRWithSettlement("head-b", "all-skipped", skippedAt, skippedAt,
		github.CheckSettlement{Finished: 2, Skipped: 2})
	_ = publish(skipped)
	skipped.CheckSummary.Settlement.ObservedAt = skippedAt.Add(time.Minute)
	skippedWake := publish(skipped)
	require.EqualValues(t, 2, skippedWake.WakeCount, "a distinct completed check set must wake while the prior occurrence is queued")
	require.Equal(t, 2, skippedWake.Occurrences["checks_finished"].Pending.CheckWake.Skipped)
	require.Contains(t, skippedWake.Occurrences["checks_finished"].SeenKeys, "all-skipped")

	passedAt := skippedAt.Add(10 * time.Minute)
	passed := taskPRWithSettlement("head-c", "all-passed", passedAt, passedAt,
		github.CheckSettlement{Finished: 2, Passed: 2})
	_ = publish(passed)
	passed.CheckSummary.Settlement.ObservedAt = passedAt.Add(time.Minute)
	passedWake := publish(passed)
	require.GreaterOrEqual(t, passedWake.WakeCount, int64(1))
	require.Greater(t, passedWake.WakeCount, int64(1), "a distinct completed check set must wake again")
	require.Equal(t, 2, passedWake.Occurrences["checks_finished"].Pending.CheckWake.Passed)
	require.Contains(t, passedWake.Occurrences["checks_finished"].SeenKeys, "all-passed")
	require.Len(t, passedWake.Occurrences["checks_finished"].SeenKeys, 3)

	staleHead := taskPRWithSettlement("head-old", "stale-set", passedAt, passedAt,
		github.CheckSettlement{Finished: 1, Passed: 1})
	staleHead.HeadSHA = "head-c"
	require.Equal(t, passedWake.WakeCount, publish(staleHead).WakeCount, "older-head evidence must not fire")
	require.Len(t, passedWake.Occurrences["checks_finished"].SeenKeys, 3)
}

func TestAgentSubscriptionGitHubStaleFinishedHeadCannotReplaceNewerRunningHead(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	base := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	initial := taskPRWithSettlement("head-a", "initial-running", base, base,
		github.CheckSettlement{Running: 1, Unfinished: 1})
	initial.UpdatedAt = base
	fixture.service.SetGitHubService(&mockGitHubService{taskPRs: []*github.TaskPR{initial}})
	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetChangeRequest,
		TargetKey:  "change_request:github:github.com:acme/app#482", TargetTaskID: "t1",
		Events: []string{agentSubscriptionEventChecksFinished},
	})
	require.NoError(t, err)

	newRunningHead := taskPRWithSettlement("head-b", "head-b-running", base.Add(2*time.Minute), base.Add(2*time.Minute),
		github.CheckSettlement{Running: 1, Unfinished: 1})
	newRunningHead.UpdatedAt = base.Add(2 * time.Minute)
	require.NoError(t, fixture.service.evaluateGitHubChangeRequestSubscription(ctx, subscription, newRunningHead))
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.Equal(t, base.Add(2*time.Minute), stored.Occurrences[agentSubscriptionEventChecksFinished].SourceUpdatedAt,
		"a running newer head still advances the snapshot fence")

	lateOldHead := taskPRWithSettlement("head-a", "head-a-finished", base.Add(2*time.Minute), base,
		github.CheckSettlement{Finished: 2, Passed: 2})
	lateOldHead.UpdatedAt = base.Add(time.Minute)
	require.NoError(t, fixture.service.evaluateGitHubChangeRequestSubscription(ctx, subscription, lateOldHead))

	stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.Zero(t, stored.WakeCount, "a late completion from an older PR row must not wake")
	require.Nil(t, stored.Occurrences[agentSubscriptionEventChecksFinished].Pending)
	require.Equal(t, "", stored.Occurrences[agentSubscriptionEventChecksFinished].LastKey)
}

func TestAgentSubscriptionCIStalledAndCycle(t *testing.T) {
	fixture := newQueuedChangeRequestWakeFixture(t)
	ctx := context.Background()
	base := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	initial := taskPRWithSettlement("head-a", "pending-gate", base, base,
		github.CheckSettlement{Unfinished: 1, UnfinishedRuns: []github.CheckSettlementUnfinished{{
			Name: "Full CI Gate", Description: "Add the run-full-ci label after review.\n\x1b",
		}}})
	ghService := &mockGitHubService{taskPRs: []*github.TaskPR{initial}}
	fixture.service.SetGitHubService(ghService)
	eventBus := bus.NewMemoryEventBus(testLogger())
	fixture.service.eventBus = eventBus
	fixture.service.subscribeAgentSubscriptionEvents()
	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetChangeRequest,
		TargetKey:  "change_request:github:github.com:acme/app#482", TargetTaskID: "t1",
		TargetURL: initial.PRURL, TargetLabel: "acme/app#482", Events: []string{"checks_finished"},
	})
	require.NoError(t, err)

	publish := func(pr *github.TaskPR) *models.AgentSubscription {
		t.Helper()
		require.NoError(t, eventBus.Publish(ctx, events.GitHubTaskPRUpdated,
			bus.NewEvent(events.GitHubTaskPRUpdated, "test", pr)))
		stored, readErr := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
		require.NoError(t, readErr)
		return stored
	}
	minuteFive := taskPRWithSettlement("head-a", "pending-gate", base, base,
		github.CheckSettlement{Unfinished: 1, UnfinishedRuns: []github.CheckSettlementUnfinished{{
			Name: "Full CI Gate", Description: "Add the run-full-ci label after review.",
		}}})
	minuteFive.CheckSummary.Settlement.ObservedAt = base.Add(5 * time.Minute)
	ghService.taskPRs = []*github.TaskPR{minuteFive}
	require.Zero(t, publish(minuteFive).WakeCount)
	reloaded, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.NoError(t, fixture.service.reconcileAgentSubscription(ctx, reloaded),
		"restart recovery at minute five must retain the observed timestamp")
	reloaded, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.Zero(t, reloaded.WakeCount, "a stopped poller must not be reported as a stall")

	minuteTen := taskPRWithSettlement("head-a", "pending-gate", base, base,
		github.CheckSettlement{Unfinished: 1, UnfinishedRuns: []github.CheckSettlementUnfinished{{
			Name: "Full CI Gate", Description: "Add the run-full-ci label after review.",
		}}})
	minuteTen.CheckSummary.Settlement.ObservedAt = base.Add(10 * time.Minute)
	ghService.taskPRs = []*github.TaskPR{minuteTen}
	stalled := publish(minuteTen)
	require.EqualValues(t, 1, stalled.WakeCount)
	stallPending := stalled.Occurrences[agentSubscriptionEventChecksStalled].Pending
	require.NotNil(t, stallPending)
	require.NotNil(t, stallPending.CheckWake)
	require.Equal(t, 1, stallPending.CheckWake.Unfinished)
	wake := fixture.service.agentSubscriptionWakeText(ctx, stalled, agentSubscriptionEventChecksStalled, stallPending)
	require.LessOrEqual(t, len([]rune(wake)), 600)
	require.Contains(t, wake, `"Add the run-full-ci label after review."`)
	minuteEleven := taskPRWithSettlement("head-a", "pending-gate", base, base,
		github.CheckSettlement{Unfinished: 1, UnfinishedRuns: []github.CheckSettlementUnfinished{{
			Name: "Full CI Gate", Description: "Add the run-full-ci label after review.",
		}}})
	minuteEleven.CheckSummary.Settlement.ObservedAt = base.Add(11 * time.Minute)
	require.EqualValues(t, 1, publish(minuteEleven).WakeCount, "stalled state stays silent after delivery")

	runAt := base.Add(12 * time.Minute)
	running := taskPRWithSettlement("head-a", "label-run", runAt, runAt,
		github.CheckSettlement{Running: 1, Unfinished: 1})
	ghService.taskPRs = []*github.TaskPR{running}
	require.EqualValues(t, 1, publish(running).WakeCount, "an in_progress check never stalls")
	finishedAt := runAt.Add(time.Minute)
	finished := taskPRWithSettlement("head-a", "label-run-finished", finishedAt, finishedAt,
		github.CheckSettlement{Finished: 2, Passed: 2})
	ghService.taskPRs = []*github.TaskPR{finished}
	require.EqualValues(t, 1, publish(finished).WakeCount)
	finished.CheckSummary.Settlement.ObservedAt = finishedAt.Add(time.Minute)
	passed := publish(finished)
	require.Equal(t, 2, passed.Occurrences[agentSubscriptionEventChecksFinished].Pending.CheckWake.Passed)
	require.Contains(t, passed.Occurrences[agentSubscriptionEventChecksFinished].SeenKeys, "label-run-finished")

	rerunAt := finishedAt.Add(2 * time.Minute)
	rerun := taskPRWithSettlement("head-a", "rerun-failure", rerunAt, rerunAt,
		github.CheckSettlement{Finished: 1, Failed: 1, FailedNames: []string{"unit"}})
	ghService.taskPRs = []*github.TaskPR{rerun}
	rerunBaseline := publish(rerun)
	require.NotContains(t, rerunBaseline.Occurrences[agentSubscriptionEventChecksFinished].SeenKeys, "rerun-failure",
		"a new same-head check set needs one minute of unchanged evidence")
	rerun.CheckSummary.Settlement.ObservedAt = rerunAt.Add(time.Minute)
	failed := publish(rerun)
	require.Equal(t, []string{"unit"}, failed.Occurrences[agentSubscriptionEventChecksFinished].Pending.CheckWake.FailedNames)
	require.Contains(t, failed.Occurrences[agentSubscriptionEventChecksFinished].SeenKeys, "rerun-failure")
}

func taskPRWithSettlement(
	headSHA, digest string,
	observedAt, unchangedSince time.Time,
	counts github.CheckSettlement,
) *github.TaskPR {
	counts.HeadSHA = headSHA
	counts.SetDigest = digest
	counts.ObservedAt = observedAt
	counts.UnchangedSince = unchangedSince
	return &github.TaskPR{
		TaskID: "t1", WorkspaceID: "ws1", GitHubHost: "github.com", Owner: "acme", Repo: "app",
		PRNumber: 482, PRURL: "https://github.com/acme/app/pull/482", State: "open", HeadSHA: headSHA,
		CheckSummary: &github.CheckSummary{HeadSHA: headSHA, Settlement: &counts},
	}
}

func TestAgentSubscriptionChangeRequestTerminalAndUnlinkReconciliation(t *testing.T) {
	for _, test := range []struct {
		name       string
		state      string
		endReason  models.AgentSubscriptionEndReason
		terminal   bool
		deleteLink bool
	}{
		{name: "merged", state: "merged", endReason: models.AgentSubscriptionEndMerged, terminal: true},
		{name: "closed", state: "closed", endReason: models.AgentSubscriptionEndClosed, terminal: true},
		{name: "unlinked", deleteLink: true, endReason: models.AgentSubscriptionEndUnlinked},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newQueuedChangeRequestWakeFixture(t)
			ctx := context.Background()
			linked := &github.TaskPR{
				TaskID: "t1", WorkspaceID: "ws1", GitHubHost: "github.com", Owner: "acme", Repo: "app",
				PRNumber: 482, PRURL: "https://github.com/acme/app/pull/482", State: "open", HeadSHA: "head-a",
			}
			ghService := &mockGitHubService{taskPRs: []*github.TaskPR{linked}}
			fixture.service.SetGitHubService(ghService)
			eventBus := bus.NewMemoryEventBus(testLogger())
			fixture.service.eventBus = eventBus
			fixture.service.subscribeAgentSubscriptionEvents()
			subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
				WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
				TargetKind: models.AgentSubscriptionTargetChangeRequest,
				TargetKey:  "change_request:github:github.com:acme/app#482", TargetTaskID: "t1",
				TargetURL: linked.PRURL, TargetLabel: "acme/app#482", Events: []string{"checks_finished"},
			})
			require.NoError(t, err)
			require.NotNil(t, subscription)

			if test.deleteLink {
				ghService.taskPRs = nil
				require.NoError(t, eventBus.Publish(ctx, events.GitHubTaskPRDeleted,
					bus.NewEvent(events.GitHubTaskPRDeleted, "test", &github.TaskPRDeletedEvent{
						WorkspaceID: "ws1", TaskID: "t1", AssociationID: "association-1",
					})))
			} else {
				terminal := *linked
				terminal.State = test.state
				require.NoError(t, eventBus.Publish(ctx, events.GitHubTaskPRUpdated,
					bus.NewEvent(events.GitHubTaskPRUpdated, "test", &terminal)))
			}

			stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
			require.NoError(t, err)
			require.Equal(t, models.AgentSubscriptionStatusEnded, stored.Status)
			require.Equal(t, test.endReason, stored.EndReason)
			if test.terminal {
				require.EqualValues(t, 1, stored.WakeCount)
				pending := agentSubscriptionPending(stored, string(test.endReason))
				require.NotNil(t, pending)
				require.True(t, pending.Terminal)
			} else {
				require.Zero(t, stored.WakeCount)
			}
		})
	}
}

func TestAgentSubscriptionResolveGitHubPullRequestTarget(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	linked := &github.TaskPR{
		TaskID: "t1", WorkspaceID: "ws1", GitHubHost: "github.com", Owner: "Acme", Repo: "App",
		PRNumber: 482, PRURL: "https://github.com/acme/app/pull/482", State: "open", HeadSHA: "head-a",
	}
	ghService := &mockGitHubService{taskPRs: []*github.TaskPR{linked}}
	fixture.service.SetGitHubService(ghService)
	identity := "github:github.com:acme/app#482"
	candidate, err := fixture.service.ResolveAgentSubscriptionChangeRequest(ctx, "ws1", "t1", identity)
	require.NoError(t, err)
	require.Equal(t, "change_request:"+identity, candidate.TargetKey)
	require.Equal(t, linked.PRURL, candidate.TargetURL)

	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetChangeRequest,
		TargetKey:  candidate.TargetKey, TargetTaskID: "t1", Events: []string{"checks_finished"},
	})
	require.NoError(t, err)
	now := time.Now().UTC()
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "s2", TaskID: "t1", State: models.TaskSessionStateWaitingForInput,
		StartedAt: now, UpdatedAt: now,
	}))
	_, _, err = fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s2",
		TargetKind: models.AgentSubscriptionTargetChangeRequest,
		TargetKey:  candidate.TargetKey, TargetTaskID: "t1", Events: []string{"new_feedback"},
	})
	require.NoError(t, err)
	targets, err := fixture.service.ListSubscribedPRTargets(ctx)
	require.NoError(t, err)
	require.Len(t, targets, 1)
	require.Equal(t, "acme", targets[0].Owner)
	require.Equal(t, "app", targets[0].Repo)
	require.Equal(t, 482, targets[0].PRNumber)
	require.ElementsMatch(t, []string{"checks_finished", "new_feedback"}, targets[0].Events)
	require.NotEmpty(t, subscription.ID)

	ghService.taskPRs = nil
	_, err = fixture.service.ResolveAgentSubscriptionChangeRequest(ctx, "ws1", "t1", identity)
	require.ErrorIs(t, err, repoerrors.ErrAgentSubscriptionNotLinked)
	ghService.taskPRs = []*github.TaskPR{linked}

	closed := *linked
	closed.State = "closed"
	ghService.taskPRs = []*github.TaskPR{&closed}
	_, err = fixture.service.ResolveAgentSubscriptionChangeRequest(ctx, "ws1", "t1", identity)
	require.ErrorIs(t, err, repoerrors.ErrAgentSubscriptionTargetUnavailable)

	ghService.taskPRs = []*github.TaskPR{linked}
	lockedService := &githubPullRequestLockReader{mockGitHubService: ghService, remote: &github.PR{
		Number: 482, State: "open", Locked: true,
	}}
	fixture.service.SetGitHubService(lockedService)
	_, err = fixture.service.ResolveAgentSubscriptionChangeRequest(ctx, "ws1", "t1", identity)
	require.ErrorIs(t, err, repoerrors.ErrAgentSubscriptionTargetUnavailable)
}

type githubPullRequestLockReader struct {
	*mockGitHubService
	remote *github.PR
}

func (s *githubPullRequestLockReader) GetPRForWorkspace(
	context.Context, string, string, string, string, int,
) (*github.PR, error) {
	return s.remote, nil
}
