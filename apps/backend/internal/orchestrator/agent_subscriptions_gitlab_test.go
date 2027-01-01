package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/gitlab"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/stretchr/testify/require"
)

type gitlabDiscussionCountRecorder struct {
	*mockGitLabMRAutomationService
	snapshotCalls int
	ids           []string
	counts        []int
}

func (r *gitlabDiscussionCountRecorder) GetMRAutomationSnapshot(
	ctx context.Context, workspaceID, host, projectPath string, mrIID int,
) (*gitlab.MRAutomationSnapshot, error) {
	r.snapshotCalls++
	return r.mockGitLabMRAutomationService.GetMRAutomationSnapshot(ctx, workspaceID, host, projectPath, mrIID)
}

func (r *gitlabDiscussionCountRecorder) UpdateTaskMRUnresolvedDiscussionsAt(
	_ context.Context, id string, count int,
) (time.Time, error) {
	r.ids = append(r.ids, id)
	r.counts = append(r.counts, count)
	return time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC).Add(time.Duration(len(r.ids)) * time.Microsecond), nil
}

func TestAgentSubscriptionGitLabResolutionAndProviderTargets(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	linked := &gitlab.TaskMR{
		ID: "association-42", TaskID: "t1", Host: "https://GitLab.example.com", ProjectPath: "Acme/App", MRIID: 42,
		MRURL: "https://gitlab.example.com/Acme/App/-/merge_requests/42", State: "open", HeadSHA: "head-a",
	}
	service := &mockGitLabMRAutomationService{taskMRs: []*gitlab.TaskMR{linked}}
	fixture.service.SetGitLabMRAutomationService(service)

	candidate, err := fixture.service.ResolveAgentSubscriptionChangeRequest(
		ctx, "ws1", "t1", "gitlab:gitlab.example.com/acme/app#42",
	)
	require.NoError(t, err)
	require.Equal(t, "change_request:gitlab:gitlab.example.com/acme/app#42", candidate.TargetKey)
	require.Equal(t, "Acme/App!42", candidate.TargetLabel)
	require.Equal(t, linked.MRURL, candidate.TargetURL)

	_, err = fixture.service.ResolveAgentSubscriptionChangeRequest(ctx, "ws1", "t1", "gitlab:gitlab.example.com/acme/app#43")
	require.ErrorIs(t, err, repoerrors.ErrAgentSubscriptionNotLinked)

	_, _, err = fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: candidate.TargetKind, TargetKey: candidate.TargetKey, TargetTaskID: candidate.TargetTaskID,
		TargetURL: candidate.TargetURL, TargetLabel: candidate.TargetLabel,
		Events: []string{agentSubscriptionEventChecksFinished, agentSubscriptionEventNewFeedback},
	})
	require.NoError(t, err)
	targets, err := fixture.service.ListSubscribedMRTargets(ctx)
	require.NoError(t, err)
	require.Len(t, targets, 1)
	require.Equal(t, "ws1", targets[0].WorkspaceID)
	require.Equal(t, "t1", targets[0].TaskID)
	require.Equal(t, linked.Host, targets[0].GitLabHost)
	require.Equal(t, linked.ProjectPath, targets[0].ProjectPath)
	require.Equal(t, 42, targets[0].MRIID)

	service.taskMRs = []*gitlab.TaskMR{{
		ID: "association-42", TaskID: "t1", Host: "https://gitlab.example.com", ProjectPath: "acme/app",
		MRIID: 42, MRURL: linked.MRURL, State: "merged", HeadSHA: "head-a",
	}}
	_, err = fixture.service.ResolveAgentSubscriptionChangeRequest(ctx, "ws1", "t1", "gitlab:gitlab.example.com/acme/app#42")
	require.ErrorIs(t, err, repoerrors.ErrAgentSubscriptionTargetUnavailable)
}

func TestAgentSubscriptionGitLabSwitchlessFeedbackStoresDiscussionCount(t *testing.T) {
	fixture := newQueuedChangeRequestWakeFixture(t)
	ctx := context.Background()
	initial := &gitlab.TaskMR{
		ID: "association-42", TaskID: "t1", Host: "https://gitlab.example.com", ProjectPath: "acme/app", MRIID: 42,
		MRURL: "https://gitlab.example.com/acme/app/-/merge_requests/42", State: "open", HeadSHA: "head-a",
		ApprovalCount: 1, ApprovalState: "pending", UpdatedAt: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC),
	}
	service := &gitlabDiscussionCountRecorder{
		mockGitLabMRAutomationService: &mockGitLabMRAutomationService{
			taskMRs:  []*gitlab.TaskMR{initial},
			snapshot: &gitlab.MRAutomationSnapshot{UnresolvedDiscussions: 2},
		},
	}
	fixture.service.SetGitLabMRAutomationService(service)
	candidate, err := fixture.service.ResolveAgentSubscriptionChangeRequest(
		ctx, "ws1", "t1", "gitlab:gitlab.example.com/acme/app#42",
	)
	require.NoError(t, err)
	candidate.WorkspaceID = "ws1"
	candidate.SubscriberTaskID = "t1"
	candidate.SubscriberSessionID = "s1"
	candidate.Events = []string{agentSubscriptionEventNewFeedback}
	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, candidate)
	require.NoError(t, err)
	require.Equal(t, 2, initial.UnresolvedDiscussions, "admission stores the discussion snapshot before seeding the baseline")
	require.Equal(t, time.Date(2026, 12, 30, 12, 0, 0, 1_000, time.UTC), initial.UpdatedAt,
		"the snapshot version used by evaluation is the timestamp written by the discussion update")
	require.Equal(t, []int{2}, service.counts)

	require.NoError(t, fixture.service.handleTaskMRLifecycleAutomationWithObservation(ctx, initial, nil))
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.Zero(t, stored.WakeCount, "feedback already present at admission is part of the baseline")
	require.Equal(t, 2, service.snapshotCalls)
	require.Equal(t, []string{"association-42", "association-42"}, service.ids)
	require.Equal(t, []int{2, 2}, service.counts)

	updated := *initial
	service.snapshot = &gitlab.MRAutomationSnapshot{UnresolvedDiscussions: 3}
	updated.UnresolvedDiscussions = 2
	service.taskMRs = []*gitlab.TaskMR{&updated}
	require.NoError(t, fixture.service.handleTaskMRLifecycleAutomationWithObservation(ctx, &updated, nil))
	require.Equal(t, 3, service.snapshotCalls)
	stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount, "one discussion added after admission gives one wake")
	pending := agentSubscriptionPending(stored, agentSubscriptionEventNewFeedback)
	require.NotNil(t, pending)
	require.NotNil(t, pending.FeedbackWake)
	require.Equal(t, 3, pending.FeedbackWake.UnresolvedThreads)
	text := fixture.service.agentSubscriptionWakeText(ctx, stored, agentSubscriptionEventNewFeedback, pending)
	require.Contains(t, text, `**MR !42**: 3 unresolved threads.`)
	require.NotContains(t, text, "Pull request")
}

func TestAgentSubscriptionGitLabRejectsStaleFeedbackSnapshot(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	base := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	initial := &gitlab.TaskMR{
		ID: "association-42", TaskID: "t1", Host: "https://gitlab.example.com", ProjectPath: "acme/app", MRIID: 42,
		MRURL: "https://gitlab.example.com/acme/app/-/merge_requests/42", State: "open", HeadSHA: "head-a",
		ApprovalCount: 1, UpdatedAt: base,
	}
	provider := &mockGitLabMRAutomationService{taskMRs: []*gitlab.TaskMR{initial}}
	fixture.service.SetGitLabMRAutomationService(provider)
	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetChangeRequest,
		TargetKey:  "change_request:gitlab:gitlab.example.com/acme/app#42", TargetTaskID: "t1",
		Events: []string{agentSubscriptionEventNewFeedback},
	})
	require.NoError(t, err)

	newer := *initial
	newer.UpdatedAt = base.Add(2 * time.Minute)
	newer.ApprovalCount = 2
	require.NoError(t, fixture.service.evaluateGitLabChangeRequestSubscription(ctx, subscription, &newer))
	older := *initial
	older.UpdatedAt = base.Add(time.Minute)
	older.ApprovalCount = 3
	require.NoError(t, fixture.service.evaluateGitLabChangeRequestSubscription(ctx, subscription, &older))
	require.NoError(t, fixture.service.evaluateGitLabChangeRequestSubscription(ctx, subscription, &newer))

	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount, "a stale MR snapshot must not replace the newer feedback baseline")
	require.Equal(t, agentSubscriptionFeedbackKey(agentSubscriptionGitLabFeedbackSnapshot(&newer)),
		stored.Occurrences[agentSubscriptionEventNewFeedback].LastKey)
}

func TestAgentSubscriptionGitLabMergeEndsAndUnlinkIsSilent(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	linked := &gitlab.TaskMR{
		ID: "association-42", TaskID: "t1", Host: "https://gitlab.example.com", ProjectPath: "acme/app", MRIID: 42,
		MRURL: "https://gitlab.example.com/acme/app/-/merge_requests/42", State: "open", HeadSHA: "head-a",
	}
	service := &mockGitLabMRAutomationService{taskMRs: []*gitlab.TaskMR{linked}}
	fixture.service.SetGitLabMRAutomationService(service)
	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetChangeRequest,
		TargetKey:  "change_request:gitlab:gitlab.example.com/acme/app#42", TargetTaskID: "t1",
		TargetURL: linked.MRURL, TargetLabel: "acme/app!42", Events: []string{agentSubscriptionEventNewFeedback},
	})
	require.NoError(t, err)

	service.taskMRs = []*gitlab.TaskMR{{
		ID: linked.ID, TaskID: linked.TaskID, Host: linked.Host, ProjectPath: linked.ProjectPath,
		MRIID: linked.MRIID, MRURL: linked.MRURL, State: "merged", HeadSHA: linked.HeadSHA,
	}}
	require.NoError(t, fixture.service.evaluateAgentSubscriptionGitLabMRRows(ctx, "ws1", service.taskMRs[0], []*models.AgentSubscription{subscription}))
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.Equal(t, models.AgentSubscriptionStatusEnded, stored.Status)
	require.Equal(t, models.AgentSubscriptionEndMerged, stored.EndReason)
	require.EqualValues(t, 1, stored.WakeCount)

	linked.State = "open"
	service.taskMRs = []*gitlab.TaskMR{linked}
	unlinked, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetChangeRequest,
		TargetKey:  "change_request:gitlab:gitlab.example.com/acme/app#42", TargetTaskID: "t1",
		TargetURL: linked.MRURL, TargetLabel: "acme/app!42", Events: []string{agentSubscriptionEventNewFeedback},
	})
	require.NoError(t, err)
	eventBus := bus.NewMemoryEventBus(testLogger())
	fixture.service.eventBus = eventBus
	fixture.service.subscribeAgentSubscriptionEvents()
	service.taskMRs = nil
	require.NoError(t, eventBus.Publish(ctx, events.GitLabTaskMRDeleted, bus.NewEvent(
		events.GitLabTaskMRDeleted, "test", &gitlab.TaskMRDeletedEvent{WorkspaceID: "ws1", TaskID: "t1", AssociationID: "association-42"},
	)))
	stored, err = fixture.repo.GetAgentSubscription(ctx, unlinked.ID)
	require.NoError(t, err)
	require.Equal(t, models.AgentSubscriptionStatusEnded, stored.Status)
	require.Equal(t, models.AgentSubscriptionEndUnlinked, stored.EndReason)
	require.Zero(t, stored.WakeCount)
}

func TestAgentSubscriptionGitLabManualPipelineStallsThenFinishesThroughSync(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	require.NoError(t, fixture.repo.UpdateTaskSessionState(ctx, "s1", models.TaskSessionStateRunning, ""))
	base := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	projectPath := "acme/app"
	const iid = 42
	const headSHA = "gitlab-head-a"

	db := sqlx.NewDb(fixture.repo.DB(), "sqlite3")
	gitlabStore, err := gitlab.NewStore(db, db)
	require.NoError(t, err)
	client := gitlab.NewMockClient("https://gitlab.example.com")
	client.SeedMR(projectPath, &gitlab.MR{
		IID: iid, State: "opened", HeadBranch: "feature", HeadSHA: headSHA, BaseBranch: "main",
		WebURL: "https://gitlab.example.com/acme/app/-/merge_requests/42",
	})
	client.SeedPipelines(projectPath, []gitlab.Pipeline{{ID: 700, Status: "success", SHA: headSHA}})
	client.SeedPipelineJobs(700, []gitlab.PipelineJob{{
		ID: 1, Name: "Full CI Gate", Status: "manual", AllowFailure: false,
	}})
	client.SetObservedAt(base)
	gitlabService := gitlab.NewService("https://gitlab.example.com", client, gitlab.AuthMethodPAT, nil, testLogger())
	gitlabService.SetStore(gitlabStore)
	fixture.service.SetGitLabMRAutomationService(gitlabService)

	first, err := gitlabService.SyncTaskMR(ctx, "t1", "", projectPath, iid)
	require.NoError(t, err)
	require.NotNil(t, first.CheckSettlement)
	require.Equal(t, base, first.CheckSettlement.UnchangedSince)
	require.Equal(t, base, first.CheckSettlement.ObservedAt)

	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind:   models.AgentSubscriptionTargetChangeRequest,
		TargetKey:    "change_request:gitlab:gitlab.example.com/acme/app#42",
		TargetTaskID: "t1", TargetURL: first.MRURL, TargetLabel: "acme/app!42",
		Events: []string{agentSubscriptionEventChecksFinished},
	})
	require.NoError(t, err)

	syncAndEvaluate := func(observedAt time.Time) *gitlab.TaskMR {
		t.Helper()
		client.SetObservedAt(observedAt)
		mr, syncErr := gitlabService.SyncTaskMR(ctx, "t1", "", projectPath, iid)
		require.NoError(t, syncErr)
		require.NotNil(t, mr)
		require.Equal(t, headSHA, mr.HeadSHA, "the pipeline observations stay on the same head")
		require.NoError(t, fixture.service.handleTaskMRLifecycleAutomationWithObservation(ctx, mr, nil))
		return mr
	}

	stalled := syncAndEvaluate(base.Add(10 * time.Minute))
	require.Equal(t, base, stalled.CheckSettlement.UnchangedSince)
	require.Equal(t, base.Add(10*time.Minute), stalled.CheckSettlement.ObservedAt)
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount)
	stallPending := stored.Occurrences[agentSubscriptionEventChecksStalled].Pending
	require.NotNil(t, stallPending)
	require.NotNil(t, stallPending.CheckWake)
	require.Len(t, stallPending.CheckWake.UnfinishedRuns, 1)
	require.Equal(t, "Full CI Gate", stallPending.CheckWake.UnfinishedRuns[0].Name)
	require.Contains(t, fixture.service.agentSubscriptionWakeText(ctx, stored,
		agentSubscriptionEventChecksStalled, stallPending), "Full CI Gate")
	manualAgain := syncAndEvaluate(base.Add(11 * time.Minute))
	require.Equal(t, base, manualAgain.CheckSettlement.UnchangedSince)
	require.EqualValues(t, 1, mustSubscriptionWakeCount(t, fixture, subscription.ID),
		"an unchanged manual pipeline does not repeat the stall")

	client.SeedPipelines(projectPath, []gitlab.Pipeline{{ID: 700, Status: "success", SHA: headSHA}})
	client.SeedPipelineJobs(700, []gitlab.PipelineJob{{
		ID: 1, Name: "Full CI Gate", Status: "success", AllowFailure: false,
	}})
	finishedFirst := syncAndEvaluate(base.Add(12 * time.Minute))
	require.Equal(t, base.Add(12*time.Minute), finishedFirst.CheckSettlement.UnchangedSince)
	require.EqualValues(t, 1, mustSubscriptionWakeCount(t, fixture, subscription.ID),
		"the first terminal observation starts the finish confirmation window")
	finished := syncAndEvaluate(base.Add(13 * time.Minute))
	require.Equal(t, base.Add(12*time.Minute), finished.CheckSettlement.UnchangedSince)
	require.Equal(t, base.Add(13*time.Minute), finished.CheckSettlement.ObservedAt)
	stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 2, stored.WakeCount)
	finishedPending := stored.Occurrences[agentSubscriptionEventChecksFinished].Pending
	require.NotNil(t, finishedPending)
	require.NotNil(t, finishedPending.CheckWake)
	require.Equal(t, 1, finishedPending.CheckWake.Passed)
}

func TestAgentSubscriptionGitLabRetriedJobFailureWakesAgainOnSameHead(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	require.NoError(t, fixture.repo.UpdateTaskSessionState(ctx, "s1", models.TaskSessionStateRunning, ""))
	base := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	projectPath := "acme/app"
	const iid = 42
	const headSHA = "gitlab-retry-head"
	db := sqlx.NewDb(fixture.repo.DB(), "sqlite3")
	gitlabStore, err := gitlab.NewStore(db, db)
	require.NoError(t, err)
	client := gitlab.NewMockClient("https://gitlab.example.com")
	client.SeedMR(projectPath, &gitlab.MR{
		IID: iid, State: "opened", HeadBranch: "feature", HeadSHA: headSHA, BaseBranch: "main",
		WebURL: "https://gitlab.example.com/acme/app/-/merge_requests/42",
	})
	client.SeedPipelines(projectPath, []gitlab.Pipeline{{ID: 700, Status: "running", SHA: headSHA}})
	client.SeedPipelineJobs(700, []gitlab.PipelineJob{{ID: 10, Name: "lint", Status: "running"}})
	client.SetObservedAt(base)
	gitlabService := gitlab.NewService("https://gitlab.example.com", client, gitlab.AuthMethodPAT, nil, testLogger())
	gitlabService.SetStore(gitlabStore)
	fixture.service.SetGitLabMRAutomationService(gitlabService)

	syncAndEvaluate := func(observedAt time.Time) *gitlab.TaskMR {
		t.Helper()
		client.SetObservedAt(observedAt)
		mr, syncErr := gitlabService.SyncTaskMR(ctx, "t1", "", projectPath, iid)
		require.NoError(t, syncErr)
		require.NotNil(t, mr.CheckSettlement)
		require.Equal(t, headSHA, mr.HeadSHA)
		require.NoError(t, fixture.service.handleTaskMRLifecycleAutomationWithObservation(ctx, mr, nil))
		return mr
	}

	_, err = gitlabService.SyncTaskMR(ctx, "t1", "", projectPath, iid)
	require.NoError(t, err)
	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetChangeRequest,
		TargetKey:  "change_request:gitlab:gitlab.example.com/acme/app#42", TargetTaskID: "t1",
		TargetURL: "https://gitlab.example.com/acme/app/-/merge_requests/42", TargetLabel: "acme/app!42",
		Events: []string{agentSubscriptionEventChecksFinished},
	})
	require.NoError(t, err)

	client.SeedPipelines(projectPath, []gitlab.Pipeline{{ID: 700, Status: "failed", SHA: headSHA}})
	client.SeedPipelineJobs(700, []gitlab.PipelineJob{{ID: 11, Name: "lint", Status: "failed"}})
	firstFailure := syncAndEvaluate(base.Add(time.Minute))
	require.Equal(t, 1, firstFailure.CheckSettlement.Failed)
	require.EqualValues(t, 0, mustSubscriptionWakeCount(t, fixture, subscription.ID))
	_ = syncAndEvaluate(base.Add(2 * time.Minute))
	require.EqualValues(t, 1, mustSubscriptionWakeCount(t, fixture, subscription.ID))

	client.SeedPipelines(projectPath, []gitlab.Pipeline{{ID: 700, Status: "running", SHA: headSHA}})
	client.SeedPipelineJobs(700, []gitlab.PipelineJob{{ID: 12, Name: "lint", Status: "running"}})
	retryRunning := syncAndEvaluate(base.Add(3 * time.Minute))
	require.Equal(t, 0, retryRunning.CheckSettlement.Failed)
	require.EqualValues(t, 1, mustSubscriptionWakeCount(t, fixture, subscription.ID))
	client.SeedPipelines(projectPath, []gitlab.Pipeline{{ID: 700, Status: "failed", SHA: headSHA}})
	client.SeedPipelineJobs(700, []gitlab.PipelineJob{{ID: 12, Name: "lint", Status: "failed"}})
	secondFailure := syncAndEvaluate(base.Add(4 * time.Minute))
	require.Equal(t, 1, secondFailure.CheckSettlement.Failed)
	_ = syncAndEvaluate(base.Add(5 * time.Minute))
	require.EqualValues(t, 2, mustSubscriptionWakeCount(t, fixture, subscription.ID))
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	finishedPending := stored.Occurrences[agentSubscriptionEventChecksFinished].Pending
	require.NotNil(t, finishedPending)
	require.NotNil(t, finishedPending.CheckWake)
	require.Equal(t, []string{"lint"}, finishedPending.CheckWake.FailedNames)
	require.Contains(t, fixture.service.agentSubscriptionWakeText(ctx, stored,
		agentSubscriptionEventChecksFinished, finishedPending), "lint")
}

func mustSubscriptionWakeCount(t *testing.T, fixture *lifecycleDeliveryFixture, id string) int64 {
	t.Helper()
	subscription, err := fixture.repo.GetAgentSubscription(context.Background(), id)
	require.NoError(t, err)
	return subscription.WakeCount
}
