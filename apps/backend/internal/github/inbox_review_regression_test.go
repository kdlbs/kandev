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
	older.HeadSHA = "old"
	if err = store.UpdateTaskPR(ctx, older); err != nil {
		t.Fatal(err)
	}
	got, err = store.GetTaskPRByID(ctx, row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.HeadSHA != "h" {
		t.Fatal("nil-evidence stale snapshot changed canonical head")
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
	restored, err := store.RestoreTaskPR(t.Context(), row.TaskID, "", &PRStatus{PR: &PR{Number: 4, HeadSHA: "old", ObservedAt: at.Add(-time.Minute)}})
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
			got := newPRStatusWithCheckState(&PR{}, nil, tc.checks, nil, tc.override)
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
