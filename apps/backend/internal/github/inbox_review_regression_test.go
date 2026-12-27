package github

import (
	"context"
	"errors"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestInboxReviewConcurrentEvidenceGroups(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	row := &TaskPR{TaskID: "inbox-task", WorkspaceID: "inbox-workspace", Owner: "acme", Repo: "widget", PRNumber: 4, State: "open", HeadSHA: "h", BaseBranch: "main", CreatedAt: at,
		InboxEvidence: &InboxEvidence{IdentityObservedAt: at, BaseSHA: "b", Checks: &InboxEvidenceGroup{HeadSHA: "h", ObservedAt: at, ChecksState: "pending"}}}
	if err := store.CreateTaskPR(ctx, row); err != nil {
		t.Fatal(err)
	}
	older, err := store.GetTaskPRByID(ctx, row.ID)
	if err != nil {
		t.Fatal(err)
	}
	row.InboxEvidence.Checks = &InboxEvidenceGroup{HeadSHA: "h", ObservedAt: at.Add(time.Minute), ChecksState: "success"}
	if err = store.UpdateTaskPR(ctx, row); err != nil {
		t.Fatal(err)
	}
	older.InboxEvidence.Threads = &InboxEvidenceGroup{HeadSHA: "h", ObservedAt: at.Add(2 * time.Minute), UnresolvedReviewThreads: intPtr(1)}
	if err = store.UpdateTaskPR(ctx, older); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetTaskPRByID(ctx, row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.InboxEvidence.Checks.ChecksState != "success" || got.InboxEvidence.Threads == nil {
		t.Fatalf("concurrent group observations lost: %#v", got.InboxEvidence)
	}
	older.InboxEvidence = nil
	older.State = prStateMerged
	mergedAt := at.Add(3 * time.Minute)
	older.MergedAt = &mergedAt
	if err = store.UpdateTaskPR(ctx, older); err != nil {
		t.Fatal(err)
	}
	got, err = store.GetTaskPRByID(ctx, row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != prStateMerged || got.MergedAt == nil {
		t.Fatalf("nil-evidence update discarded non-evidence fields: %#v", got)
	}
	if got.InboxEvidence == nil || got.InboxEvidence.Checks == nil || got.InboxEvidence.Checks.ChecksState != "success" || got.InboxEvidence.Threads == nil {
		t.Fatalf("nil-evidence update wiped existing inbox evidence: %#v", got.InboxEvidence)
	}
}

func TestInboxReviewRefreshPartialResults(t *testing.T) {
	s, tasks := newInboxTestService(t)
	a := seedInboxRefreshPR(t, s, tasks, "a", 1)
	b := seedInboxRefreshPR(t, s, tasks, "b", 2)
	c := seedInboxRefreshPR(t, s, tasks, "c", 3)
	client := installInboxRefreshClient(t, s, func(_ context.Context, owner, repo string, number int) (*PRStatus, error) {
		if number == 2 {
			return nil, errors.New("unavailable")
		}
		if number == 3 {
			return nil, nil
		}
		return inboxRefreshStatus(owner, repo, number), nil
	})
	if err := s.refreshInboxAssociations(t.Context(), "workspace", []*TaskPR{a, b, c}); err == nil {
		t.Fatal("incomplete refresh reported success")
	}
	if client.calls != 3 {
		t.Fatalf("sibling failures stopped provider reads: %d", client.calls)
	}
	got, err := s.store.GetTaskPRByID(t.Context(), a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != prStateClosed {
		t.Fatal("successful target discarded")
	}
	fp, err := s.WorkspaceConnectionFingerprint(t.Context(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []*TaskPR{a, b, c} {
		key := "workspace\x00" + fp + "\x00" + inboxMonitorTarget(row.WorkspaceID, row.GitHubHost, row.Owner, row.Repo, row.PRNumber)
		health := s.inboxHealth[key]
		if row == a && health.State != "ready" {
			t.Fatal("successful target recorded as failed")
		}
		if row != a && health.State != "degraded" {
			t.Fatalf("missing failed target health: %#v", health)
		}
	}
}

func TestInboxReviewWatchedResultUpdatesLinkedConsumerAndRejectsOldTerminal(t *testing.T) {
	_, s, _, store := setupPollerTest(t)
	seedTask(t, store, "watched-a", false)
	seedTask(t, store, "linked-b", false)
	watch := createResultEventWatch(t, s, "watched-a", 42, "feature")
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	status := resultEventStatus(watch, "current", at)
	status.PR.ObservedAt = at
	if _, _, err := s.applyPRWatchStatusResult(t.Context(), watch, status, at, false); err != nil {
		t.Fatal(err)
	}
	a, err := store.GetTaskPRByRepoAndNumber(t.Context(), "watched-a", "repo-1", 42)
	if err != nil {
		t.Fatal(err)
	}
	b := *a
	b.ID = ""
	b.TaskID = "linked-b"
	if err = store.CreateTaskPR(t.Context(), &b); err != nil {
		t.Fatal(err)
	}
	status.PR.Title = "updated through watch"
	status.PR.ObservedAt = at.Add(time.Minute)
	if _, _, err = s.applyPRWatchStatusResult(t.Context(), watch, status, at.Add(time.Minute), false); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetTaskPRByID(t.Context(), b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.PRTitle != "updated through watch" {
		t.Fatal("linked task starved behind another task's watch")
	}
	old := *status
	pr := *status.PR
	old.PR = &pr
	old.PR.State = prStateClosed
	old.PR.ObservedAt = at
	applied, _, err := s.applyPRWatchStatusResult(t.Context(), watch, &old, at.Add(2*time.Minute), true)
	if err != nil {
		t.Fatal(err)
	}
	if applied {
		t.Fatal("old terminal observation accepted")
	}
	observer := &discoveryComparisonTargetObserver{store: store}
	s.SetComparisonTargetObserver(observer)
	require.NoError(t, s.SyncTaskPR(t.Context(), watch.TaskID, &old))
	require.Zero(t, observer.syncCalls, "rejected direct sync must not reconcile comparison targets")

	watches, err := store.ListPRWatchesByTask(t.Context(), "watched-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(watches) != 1 || watches[0].PRNumber != 42 {
		t.Fatal("rejected terminal result reset watch")
	}
}

func TestInboxReviewStaleMarkingIsCredentialScoped(t *testing.T) {
	s, tasks := newInboxTestService(t)
	row := seedInboxRefreshPR(t, s, tasks, "zzz-scoped", 1)
	seedInboxRefreshPR(t, s, tasks, "prefix", 2)
	for number := 10; number < 1010; number++ {
		filler := &TaskPR{WorkspaceID: row.WorkspaceID, TaskID: "prefix", Owner: row.Owner, Repo: row.Repo, PRNumber: number, HeadSHA: "h", State: prStateOpen}
		if err := s.store.CreateTaskPR(t.Context(), filler); err != nil {
			t.Fatal(err)
		}
	}
	row.InboxEvidence.Reviews.ConnectionFingerprint = "another-principal"
	if err := s.store.UpdateTaskPR(t.Context(), row); err != nil {
		t.Fatal(err)
	}
	s.markInboxWatchFailures(inboxHealthAttempt(s, row), "workspace", []*PRWatch{{WorkspaceID: row.WorkspaceID, GitHubHost: row.GitHubHost, Owner: row.Owner, Repo: row.Repo, PRNumber: row.PRNumber}}, errors.New("unavailable"), s.now().Add(time.Minute))
	got, err := s.store.GetTaskPRByID(t.Context(), row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.InboxEvidence.Reviews.Stale {
		t.Fatal("failure marked another principal's observations stale")
	}
	if !got.InboxEvidence.Checks.Stale {
		t.Fatal("current principal's older facts should be stale")
	}
}

func TestInboxReviewEarlierHeadContextAndNegativeRecovery(t *testing.T) {
	at := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	s, tasks := newInboxTestService(t)
	s.SetClock(func() time.Time { return at })
	row := seedInboxRefreshPR(t, s, tasks, "history", 1)
	fp, err := s.WorkspaceConnectionFingerprint(t.Context(), "workspace")
	require.NoError(t, err)
	ctx := context.WithValue(t.Context(), inboxEvidenceFingerprintKey{}, fp)
	oldHead := row.HeadSHA
	unknown := &PRStatus{PR: &PR{HeadSHA: "next", BaseBranch: "main", ObservedAt: at.Add(time.Second), State: prStateOpen}}
	require.NoError(t, s.reconcileTaskPRLifecycle(ctx, row, unknown))
	persisted, err := s.store.GetTaskPRByID(t.Context(), row.ID)
	require.NoError(t, err)
	page, err := s.ListInboxAttention(t.Context(), "workspace", 50, "")
	require.NoError(t, err)
	require.False(t, page.Complete)
	require.Len(t, page.Tasks, 1)
	require.Len(t, page.Tasks[0].PRs[0].Reasons, 1)
	reason := page.Tasks[0].PRs[0].Reasons[0]
	require.Equal(t, inboxReasonManualMerge, reason.Kind)
	require.Equal(t, oldHead, reason.PreviousHeadSHA)
	require.True(t, reason.Stale)
	require.Len(t, classifyInboxPR(persisted, false, fp, at.Add(time.Second)).reasons, 1, "reloaded evidence retains prior context")
	require.Empty(t, classifyInboxPR(persisted, false, "another-principal", at.Add(time.Second)).reasons)
	unknownChecks := &PRStatus{PR: unknown.PR, ObservedAt: at.Add(time.Second), ChecksPopulated: true}
	persisted.InboxEvidence = resolveTaskPRInboxEvidence(ctx, persisted, unknownChecks, "next")
	require.Len(t, classifyInboxPR(persisted, false, fp, at.Add(time.Second)).reasons, 1, "unknown checks cannot resolve earlier-head context")
	pending := &PRStatus{PR: unknown.PR, ObservedAt: at.Add(2 * time.Second), ChecksPopulated: true, ChecksState: "pending"}
	persisted.InboxEvidence = resolveTaskPRInboxEvidence(ctx, persisted, pending, "next")
	require.Empty(t, classifyInboxPR(persisted, false, fp, at.Add(2*time.Second)).reasons, "fresh pending-only state clears old readiness")
	third := &PRStatus{PR: &PR{HeadSHA: "third", BaseBranch: "main", ObservedAt: at.Add(3 * time.Second), State: prStateOpen}}
	persisted.InboxEvidence = resolveTaskPRInboxEvidence(ctx, persisted, third, "third")
	persisted.HeadSHA = "third"
	require.Empty(t, classifyInboxPR(persisted, false, fp, at.Add(3*time.Second)).reasons, "later heads cannot resurrect disproven readiness")
}

func TestInboxReviewRefreshContinuesAfterPersistenceFailure(t *testing.T) {
	s, tasks := newInboxTestService(t)
	a := seedInboxRefreshPR(t, s, tasks, "a", 1)
	b := seedInboxRefreshPR(t, s, tasks, "b", 2)
	c := seedInboxRefreshPR(t, s, tasks, "c", 3)
	if _, err := s.store.db.Exec(`CREATE TRIGGER fail_inbox_b BEFORE UPDATE ON github_task_prs WHEN NEW.task_id = 'b' BEGIN SELECT RAISE(FAIL,'write failed'); END`); err != nil {
		t.Fatal(err)
	}
	installInboxRefreshClient(t, s, func(_ context.Context, owner, repo string, number int) (*PRStatus, error) {
		return inboxRefreshStatus(owner, repo, number), nil
	})
	if err := s.refreshInboxAssociations(t.Context(), "workspace", []*TaskPR{a, b, c}); err == nil {
		t.Fatal("persistence failure was hidden")
	}
	for _, row := range []*TaskPR{a, c} {
		stored, err := s.store.GetTaskPRByID(t.Context(), row.ID)
		if err != nil {
			t.Fatal(err)
		}
		if stored.State != prStateClosed {
			t.Fatal("sibling write was discarded or skipped")
		}
	}
	fp, err := s.WorkspaceConnectionFingerprint(t.Context(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	key := "workspace\x00" + fp + "\x00" + inboxMonitorTarget(a.WorkspaceID, a.GitHubHost, a.Owner, a.Repo, a.PRNumber)
	if s.inboxHealth[key].State != "ready" {
		t.Fatal("later failure replaced successful target health")
	}
}

func TestInboxReviewRestorePreservesNewerFacts(t *testing.T) {
	store := newTestStore(t)
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	row := &TaskPR{TaskID: "restore", Owner: "acme", Repo: "widget", PRNumber: 4, State: prStateOpen, HeadSHA: "new", BaseBranch: "main", CreatedAt: at, DetachedAt: &at, InboxEvidence: &InboxEvidence{IdentityObservedAt: at}}
	if err := store.CreateTaskPR(t.Context(), row); err != nil {
		t.Fatal(err)
	}
	restored, err := store.RestoreTaskPR(t.Context(), "", row.TaskID, "", &PRStatus{PR: &PR{Number: 4, HeadSHA: "old", ObservedAt: at.Add(-time.Minute)}})
	if err != nil {
		t.Fatal(err)
	}
	if restored.DetachedAt != nil || restored.HeadSHA != "new" {
		t.Fatalf("restore did not restore association while preserving facts: %#v", restored)
	}
}

func TestInboxReviewObservedNoneUsesEffectiveState(t *testing.T) {
	for _, tc := range []struct {
		name     string
		checks   []CheckRun
		override *string
		none     bool
	}{
		{name: "empty", none: true},
		{name: "pending", checks: []CheckRun{{Status: "in_progress"}}},
		{name: "skipped", checks: []CheckRun{{Status: "completed", Conclusion: "skipped"}}, none: true},
		{name: "explicit pending", override: stringPtr("pending")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := newPRStatusWithCheckState(&PR{}, nil, tc.checks, nil, tc.override, 0)
			if got.ChecksObservedNone == nil || *got.ChecksObservedNone != tc.none {
				t.Fatalf("observed none inconsistent with %q", got.ChecksState)
			}
		})
	}
}

func TestInboxReviewRESTEvidenceKeepsProviderObservationTime(t *testing.T) {
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	pr := &PR{HeadSHA: "h", ObservedAt: at}
	status := newPRStatus(pr, nil, []CheckRun{{Status: checkStatusCompleted, Conclusion: checkConclusionSuccess}})
	evidence := resolveTaskPRInboxEvidence(t.Context(), &TaskPR{HeadSHA: "h"}, status, "h")
	require.Equal(t, at, evidence.Checks.ObservedAt, "later processing must not certify an older provider read as fresh")
}

type personalFeedbackConnectionReader struct {
	workspace *WorkspaceConnection
	user      *UserConnection
}

func (r personalFeedbackConnectionReader) GetWorkspaceConnection(context.Context, string) (*WorkspaceConnection, error) {
	return r.workspace, nil
}

func (r personalFeedbackConnectionReader) GetUserConnection(_ context.Context, _, userID string) (*UserConnection, error) {
	if r.user != nil && r.user.UserID == userID {
		return r.user, nil
	}
	return nil, nil
}

func TestInboxReviewPersonalFeedbackPreservesAutomationEvidence(t *testing.T) {
	_, svc, automationClient, store := setupPollerTest(t)
	ctx := context.Background()
	svc.resolver.connections = personalFeedbackConnectionReader{
		workspace: &WorkspaceConnection{
			WorkspaceID: testWorkspaceID, GitHubHost: defaultGitHubHost,
			Source: ConnectionSourcePAT, Login: "test-user",
			Status: ConnectionStatusActive, CredentialGeneration: 1,
		},
		user: &UserConnection{
			WorkspaceID: testWorkspaceID, UserID: "user-1",
			AppRegistrationID: "reg-1", GitHubUserID: 99,
			Login: "personal-user", Status: ConnectionStatusActive,
			CredentialGeneration: 1,
		},
	}
	seedTask(t, store, "task-1", false)
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	fp, err := svc.WorkspaceConnectionFingerprint(ctx, testWorkspaceID)
	require.NoError(t, err)

	decision := "REVIEW_REQUIRED"
	threads := 2
	no := false
	seedFeedbackTaskPR(t, store, "task-1", 2408, func(tp *TaskPR) {
		tp.HeadSHA = feedbackSyncHead
		tp.InboxEvidence = &InboxEvidence{
			IdentityObservedAt: at,
			BaseSHA:            "base-sha",
			ReviewPolicy: &InboxEvidenceGroup{
				HeadSHA: feedbackSyncHead, BaseBranch: "main", BaseSHA: "base-sha",
				ConnectionFingerprint: fp, ObservedAt: at, ReviewDecision: &decision,
			},
			Threads: &InboxEvidenceGroup{
				HeadSHA: feedbackSyncHead, ConnectionFingerprint: fp, ObservedAt: at,
				UnresolvedReviewThreads: &threads,
			},
			Queue: &InboxEvidenceGroup{
				HeadSHA: feedbackSyncHead, ConnectionFingerprint: fp, ObservedAt: at,
				MergeQueueState: "QUEUED",
			},
			Workflow: &InboxEvidenceGroup{
				HeadSHA: feedbackSyncHead, ConnectionFingerprint: fp, ObservedAt: at,
			},
			AutoMerge: &InboxEvidenceGroup{
				HeadSHA: feedbackSyncHead, ConnectionFingerprint: fp, ObservedAt: at,
				AutoMergeEnabled: &no,
			},
		}
	})

	personalClient := NewMockClient()
	mergedAt := at.Add(5 * time.Minute)
	addMergedFeedbackPR(automationClient, 2408, mergedAt)
	addMergedFeedbackPR(personalClient, 2408, mergedAt)
	svc.resolver.users = fixedUserCredentialProvider{client: personalClient}

	updated := subscribeTaskPRUpdated(t, svc)
	_, err = svc.GetPRFeedbackForWorkspace(
		ctx, testWorkspaceID, "user-1", feedbackSyncOwner, feedbackSyncRepo, 2408,
	)
	require.NoError(t, err)
	awaitTaskPRUpdated(t, updated)

	got, err := store.GetTaskPRByRepoAndNumber(ctx, "task-1", "repo-1", 2408)
	require.NoError(t, err)
	require.Equal(t, prStateMerged, got.State)
	require.NotNil(t, got.InboxEvidence)
	require.NotNil(t, got.InboxEvidence.ReviewPolicy)
	require.Equal(t, "REVIEW_REQUIRED", *got.InboxEvidence.ReviewPolicy.ReviewDecision)
	require.NotNil(t, got.InboxEvidence.Threads)
	require.Equal(t, 2, *got.InboxEvidence.Threads.UnresolvedReviewThreads)
	require.NotNil(t, got.InboxEvidence.Queue)
	require.Equal(t, "QUEUED", got.InboxEvidence.Queue.MergeQueueState)
	require.NotNil(t, got.InboxEvidence.Workflow)

	personalFenceCtx := withGitHubOperationFence(ctx, svc, testWorkspaceID, &resolvedServiceClient{
		purpose:   CredentialPurposePersonalRead,
		Principal: AuthPrincipal{UserID: "user-1"},
	})
	unchanged := resolveTaskPRInboxEvidence(personalFenceCtx, got, &PRStatus{
		PR: &PR{HeadSHA: "different-head", BaseBranch: "main", ObservedAt: at.Add(10 * time.Minute)},
	}, "different-head")
	require.Same(t, got.InboxEvidence, unchanged)
}

func TestInboxReviewUpdateTaskPRNilEvidenceAllowsNonEvidenceFields(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	decision := reviewStateApproved
	row := &TaskPR{
		TaskID: "merge-nil-evidence", WorkspaceID: "inbox-workspace",
		Owner: "acme", Repo: "widget", PRNumber: 12, State: prStateOpen,
		HeadSHA: "h", BaseBranch: "main", CreatedAt: at,
		InboxEvidence: &InboxEvidence{
			IdentityObservedAt: at,
			BaseSHA:            "b",
			ReviewPolicy:       &InboxEvidenceGroup{HeadSHA: "h", BaseBranch: "main", BaseSHA: "b", ObservedAt: at, ReviewDecision: &decision},
		},
	}
	require.NoError(t, store.CreateTaskPR(ctx, row))

	mergedAt := at.Add(time.Minute)
	require.NoError(t, store.UpdateTaskPR(ctx, &TaskPR{
		ID: row.ID, State: prStateMerged, MergedAt: &mergedAt, ClosedAt: &mergedAt,
		HeadSHA: "h", BaseBranch: "main", InboxEvidence: nil,
	}))

	got, err := store.GetTaskPRByID(ctx, row.ID)
	require.NoError(t, err)
	require.Equal(t, prStateMerged, got.State)
	require.NotNil(t, got.MergedAt)
	require.NotNil(t, got.InboxEvidence)
	require.NotNil(t, got.InboxEvidence.ReviewPolicy)
}

func TestInboxReviewPreviousHeadClearedOnCompleteCurrentHead(t *testing.T) {
	at := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	healthy := inboxTestPR(at)
	healthy.InboxEvidence.Checks.ChecksState = "pending"
	healthy.InboxEvidence.IdentityObservedAt = at
	for _, g := range []*InboxEvidenceGroup{
		healthy.InboxEvidence.Reviews, healthy.InboxEvidence.ReviewHistory, healthy.InboxEvidence.ReviewPolicy,
		healthy.InboxEvidence.Checks, healthy.InboxEvidence.Threads,
		healthy.InboxEvidence.Mergeability, healthy.InboxEvidence.Queue,
		healthy.InboxEvidence.AutoMerge, healthy.InboxEvidence.Workflow,
	} {
		g.ConnectionFingerprint = ""
	}
	healthyNext := resolveTaskPRInboxEvidence(t.Context(), healthy, &PRStatus{
		PR: &PR{HeadSHA: "new-head", BaseBranch: "main", ObservedAt: at.Add(time.Minute), State: prStateOpen},
	}, "new-head")
	require.Nil(t, healthyNext.PreviousHead, "healthy PR head change must not bloat evidence with PreviousHead")

	ready := inboxTestPR(at)
	for _, g := range []*InboxEvidenceGroup{
		ready.InboxEvidence.Reviews, ready.InboxEvidence.ReviewHistory, ready.InboxEvidence.ReviewPolicy,
		ready.InboxEvidence.Checks, ready.InboxEvidence.Threads,
		ready.InboxEvidence.Mergeability, ready.InboxEvidence.Queue,
		ready.InboxEvidence.AutoMerge, ready.InboxEvidence.Workflow,
	} {
		g.ConnectionFingerprint = ""
	}
	ready.InboxEvidence.IdentityObservedAt = at
	incomplete := resolveTaskPRInboxEvidence(t.Context(), ready, &PRStatus{
		PR: &PR{HeadSHA: "next-head", BaseBranch: "main", ObservedAt: at.Add(time.Minute), State: prStateOpen},
	}, "next-head")
	require.NotNil(t, incomplete.PreviousHead)

	ready.HeadSHA = "next-head"
	ready.InboxEvidence = incomplete
	zero := 0
	no := false
	approved := reviewStateApproved
	completeStatus := &PRStatus{
		PR: &PR{
			HeadSHA: "next-head", BaseBranch: "main", BaseSHA: "base", State: prStateOpen,
			ObservedAt: at.Add(2 * time.Minute), IsDraftObserved: true, Draft: false,
			RequestedReviewCount: &zero, ReviewDecision: &approved, ReviewDecisionObserved: true,
			MergeableState: inboxMergeClean, AutoMergeObserved: true, AutoMergeEnabled: false,
		},
		ObservedAt:                       at.Add(2 * time.Minute),
		ChecksState:                      checkStatusSuccess,
		ChecksObservedNone:               &no,
		ChecksPopulated:                  true,
		ReviewCountsPopulated:            true,
		UnresolvedReviewThreads:          0,
		UnresolvedReviewThreadsPopulated: true,
		OutcomeFieldsPopulated:           true,
		mergeQueuePopulated:              true,
		WorkflowAttentionPopulated:       true,
		WorkflowAttention:                &WorkflowAttention{State: WorkflowAttentionNone, HeadSHA: "next-head", ObservedAt: at.Add(2 * time.Minute)},
	}
	completed := resolveTaskPRInboxEvidence(t.Context(), ready, completeStatus, "next-head")
	require.Nil(t, completed.PreviousHead, "complete current-head evidence must clear PreviousHead")
}

func TestInboxReviewPreviousManualMergeResolvedByNonCleanMergeabilityAndPolicy(t *testing.T) {
	at := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	prev := inboxTestPR(at)
	makeRow := func(mergeState string, decision *string) *TaskPR {
		row := &TaskPR{
			ID: "assoc", TaskID: "task", WorkspaceID: "workspace",
			Owner: "acme", Repo: "app", PRNumber: 1, State: prStateOpen,
			HeadSHA: "next", BaseBranch: "main", IsDraft: clonePointer(prev.IsDraft),
			InboxEvidence: &InboxEvidence{
				IdentityObservedAt: at.Add(time.Minute),
				BaseSHA:            "base",
				PreviousHead: &InboxPreviousHead{
					HeadSHA:    prev.HeadSHA,
					BaseBranch: prev.BaseBranch,
					IsDraft:    clonePointer(prev.IsDraft),
					Evidence:   cloneInboxEvidence(prev.InboxEvidence),
					Workflow:   cloneWorkflowAttention(prev.WorkflowAttention),
				},
			},
		}
		if mergeState != "" {
			row.InboxEvidence.Mergeability = &InboxEvidenceGroup{
				HeadSHA: "next", BaseBranch: "main", BaseSHA: "base",
				ConnectionFingerprint: "fp", ObservedAt: at.Add(time.Minute),
				MergeableState: mergeState,
			}
		}
		if decision != nil {
			row.InboxEvidence.ReviewPolicy = &InboxEvidenceGroup{
				HeadSHA: "next", BaseBranch: "main", BaseSHA: "base",
				ConnectionFingerprint: "fp", ObservedAt: at.Add(time.Minute),
				ReviewDecision: decision,
			}
		}
		return row
	}

	unknownMerge := makeRow("unknown", nil)
	gotUnknown := classifyInboxPR(unknownMerge, false, "fp", at.Add(time.Minute))
	require.Len(t, gotUnknown.reasons, 1)
	require.Equal(t, inboxReasonManualMerge, gotUnknown.reasons[0].Kind)

	for _, state := range []string{"blocked", "behind", "dirty", "unstable"} {
		got := classifyInboxPR(makeRow(state, nil), false, "fp", at.Add(time.Minute))
		require.Empty(t, got.reasons, "non-clean mergeability %q must suppress stale awaiting_manual_merge", state)
	}

	req := "REVIEW_REQUIRED"
	gotPolicy := classifyInboxPR(makeRow("", &req), false, "fp", at.Add(time.Minute))
	require.Len(t, gotPolicy.reasons, 1)
	require.Equal(t, "review_required", gotPolicy.reasons[0].Kind)
}
