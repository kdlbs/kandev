package github

import (
	"context"
	"testing"
	"time"
)

func selectedCheckFixtures() []CheckRun {
	return []CheckRun{
		{Name: "build", Source: checkSourceCheckRun, Status: checkStatusCompleted, Conclusion: checkConclusionSuccess},
		{Name: "lint", Source: checkSourceCheckRun, Status: checkStatusCompleted, Conclusion: checkConclusionSkipped},
		{Name: "docs", Source: checkSourceStatusContext, Status: checkStatusCompleted, Conclusion: checkConclusionNeutral},
		{Name: "deploy", Source: checkSourceCheckRun, Status: checkStatusCompleted, Conclusion: checkConclusionCancelled},
		{Name: "test", Source: checkSourceCheckRun, Status: checkStatusInProgress},
	}
}

func TestCheckSummarySelectedSkipped(t *testing.T) {
	summary := summarizeSelectedChecks("head-a", selectedCheckFixtures())
	if summary == nil {
		t.Fatal("summarizeSelectedChecks returned nil")
	}
	if summary.HeadSHA != "head-a" {
		t.Fatalf("head = %q, want head-a", summary.HeadSHA)
	}
	if summary.Observed != 5 {
		t.Fatalf("observed = %d, want 5", summary.Observed)
	}
	if summary.Skipped != 1 {
		t.Fatalf("skipped = %d, want 1", summary.Skipped)
	}
	if summary.AllSkipped() {
		t.Fatal("mixed snapshot reported all skipped")
	}
}

func TestCheckSummaryAllSkippedRequiresEveryRecord(t *testing.T) {
	tests := []struct {
		name   string
		checks []CheckRun
		want   bool
	}{
		{
			name: "all skipped",
			checks: []CheckRun{
				{Name: "a", Status: checkStatusCompleted, Conclusion: checkConclusionSkipped},
				{Name: "b", Status: checkStatusCompleted, Conclusion: checkConclusionSkipped},
			},
			want: true,
		},
		{
			name: "skipped and cancelled",
			checks: []CheckRun{
				{Name: "a", Status: checkStatusCompleted, Conclusion: checkConclusionSkipped},
				{Name: "b", Status: checkStatusCompleted, Conclusion: checkConclusionCancelled},
			},
			want: false,
		},
		{
			name: "skipped and neutral",
			checks: []CheckRun{
				{Name: "a", Status: checkStatusCompleted, Conclusion: checkConclusionSkipped},
				{Name: "b", Status: checkStatusCompleted, Conclusion: checkConclusionNeutral},
			},
			want: false,
		},
		{
			name: "skipped plus running",
			checks: []CheckRun{
				{Name: "a", Status: checkStatusCompleted, Conclusion: checkConclusionSkipped},
				{Name: "b", Status: checkStatusInProgress},
			},
			want: false,
		},
		{name: "empty", checks: nil, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			summary := summarizeSelectedChecks("head-a", test.checks)
			if got := summary.AllSkipped(); got != test.want {
				t.Fatalf("AllSkipped = %v, want %v", got, test.want)
			}
		})
	}
}

func TestCheckSummaryRejectsMalformedMetadata(t *testing.T) {
	tests := []struct {
		name    string
		summary *CheckSummary
		head    string
	}{
		{name: "nil", summary: nil, head: "head-a"},
		{name: "wrong head", summary: &CheckSummary{HeadSHA: "head-b", Observed: 2}, head: "head-a"},
		{name: "empty head", summary: &CheckSummary{HeadSHA: "head-a", Observed: 2}, head: ""},
		{name: "skipped beyond observed", summary: &CheckSummary{HeadSHA: "head-a", Observed: 1, Skipped: 2}, head: "head-a"},
		{name: "negative observed", summary: &CheckSummary{HeadSHA: "head-a", Observed: -1}, head: "head-a"},
		{name: "oversized", summary: &CheckSummary{HeadSHA: "head-a", Observed: maxCheckSummaryObserved + 1}, head: "head-a"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := validCheckSummary(test.summary, test.head); got != nil {
				t.Fatalf("validCheckSummary = %#v, want nil", got)
			}
		})
	}
	valid := &CheckSummary{HeadSHA: "head-a", Observed: 3, Skipped: 3}
	if got := validCheckSummary(valid, "head-a"); got != valid {
		t.Fatalf("validCheckSummary rejected a valid summary: %#v", got)
	}
}

func TestCheckSummaryEmptySnapshotIsExplicit(t *testing.T) {
	summary := summarizeSelectedChecks("head-a", []CheckRun{})
	if summary == nil || summary.Observed != 0 || summary.Skipped != 0 {
		t.Fatalf("empty snapshot = %#v, want observed=0 skipped=0", summary)
	}
	if summary.AllSkipped() {
		t.Fatal("empty snapshot reported all skipped")
	}
}

func TestResolveTaskPRCheckSummaryLifecycle(t *testing.T) {
	previous := &TaskPR{
		HeadSHA:      "head-a",
		CheckSummary: &CheckSummary{HeadSHA: "head-a", Observed: 4, Skipped: 3},
	}

	rollupOnly := &PRStatus{PR: &PR{HeadSHA: "head-a"}}
	got := resolveTaskPRCheckSummary(previous, rollupOnly, "head-a")
	if got == nil || got.Skipped != 3 {
		t.Fatalf("rollup-only same-head summary = %#v, want preserved skipped=3", got)
	}

	detailed := &PRStatus{
		PR:              &PR{HeadSHA: "head-a"},
		ChecksPopulated: true,
		CheckSummary:    &CheckSummary{HeadSHA: "head-a", Observed: 2, Skipped: 0},
	}
	got = resolveTaskPRCheckSummary(previous, detailed, "head-a")
	if got == nil || got.Observed != 2 || got.Skipped != 0 {
		t.Fatalf("detailed replacement = %#v, want observed=2 skipped=0", got)
	}

	empty := &PRStatus{
		PR:              &PR{HeadSHA: "head-a"},
		ChecksPopulated: true,
		CheckSummary:    &CheckSummary{HeadSHA: "head-a", Observed: 0, Skipped: 0},
	}
	got = resolveTaskPRCheckSummary(previous, empty, "head-a")
	if got == nil || got.Observed != 0 {
		t.Fatalf("authoritative empty replacement = %#v, want observed=0", got)
	}

	newHead := &PRStatus{PR: &PR{HeadSHA: "head-b"}}
	got = resolveTaskPRCheckSummary(previous, newHead, "head-b")
	if got != nil {
		t.Fatalf("head change summary = %#v, want nil", got)
	}

	staleHeadSummary := &PRStatus{
		PR:              &PR{HeadSHA: "head-b"},
		ChecksPopulated: true,
		CheckSummary:    &CheckSummary{HeadSHA: "head-a", Observed: 1, Skipped: 1},
	}
	got = resolveTaskPRCheckSummary(previous, staleHeadSummary, "head-b")
	if got != nil {
		t.Fatalf("wrong-head detailed summary = %#v, want nil", got)
	}

	pendingAt := time.Date(2026, 12, 8, 18, 20, 0, 0, time.UTC)
	pendingStored := &TaskPR{
		HeadSHA: "head-c",
		CheckSummary: &CheckSummary{
			HeadSHA: "head-c", Observed: 2, Skipped: 0,
			Display: &CheckDisplayObservation{
				State: checkStatusPending, ObservedAt: pendingAt,
				Source: checkDisplaySourceSelected, FailureRecords: 1,
			},
		},
	}
	active := 1
	for poll := 1; poll <= 2; poll++ {
		activePoll := &PRStatus{
			PR:          &PR{HeadSHA: "head-c"},
			ChecksState: checkConclusionFail,
			CheckDisplay: &CheckDisplayObservation{
				State: checkConclusionFail, ObservedAt: pendingAt.Add(time.Duration(poll) * time.Minute),
				Source: checkDisplaySourceRollup, FailureRecords: 1, rollupActiveRecords: &active,
			},
		}
		got := resolveTaskPRCheckSummary(pendingStored, activePoll, "head-c")
		if got == nil || got.Display == nil ||
			got.Display.State != checkStatusPending ||
			got.Display.Source != checkDisplaySourceSelected ||
			got.Display.FailureRecords != 1 ||
			!got.Display.ObservedAt.Equal(pendingAt) {
			t.Fatalf("active poll %d display = %#v, want pending selected at %s", poll, got, pendingAt)
		}
		if activePoll.ChecksState != checkConclusionFail {
			t.Fatalf("active poll %d provider state = %q, want failure intact", poll, activePoll.ChecksState)
		}
		pendingStored = &TaskPR{HeadSHA: "head-c", CheckSummary: got}
	}

	detailedSuccess := &PRStatus{
		PR:              &PR{HeadSHA: "head-c"},
		ChecksPopulated: true,
		ChecksState:     checkStatusSuccess,
		CheckSummary:    &CheckSummary{HeadSHA: "head-c", Observed: 3, Skipped: 1},
		CheckDisplay: &CheckDisplayObservation{
			State: checkStatusSuccess, ObservedAt: pendingAt.Add(3 * time.Minute),
			Source: checkDisplaySourceSelected, FailureRecords: 1,
		},
	}
	got = resolveTaskPRCheckSummary(pendingStored, detailedSuccess, "head-c")
	if got == nil || got.Display == nil || got.Display.State != checkStatusSuccess ||
		got.Display.Source != checkDisplaySourceSelected {
		t.Fatalf("detailed success display = %#v, want selected success", got)
	}

	newHeadActive := &PRStatus{
		PR:          &PR{HeadSHA: "head-d"},
		ChecksState: checkConclusionFail,
		CheckDisplay: &CheckDisplayObservation{
			State: checkConclusionFail, ObservedAt: pendingAt.Add(4 * time.Minute),
			Source: checkDisplaySourceRollup, FailureRecords: 1, rollupActiveRecords: &active,
		},
	}
	got = resolveTaskPRCheckSummary(pendingStored, newHeadActive, "head-d")
	if got == nil || got.Display == nil ||
		got.Display.State != checkConclusionFail || got.Display.Source != checkDisplaySourceRollup {
		t.Fatalf(
			"changed-head display = %#v, want the new head's rollup failure without inherited pending",
			got,
		)
	}
	if newHeadActive.ChecksState != checkConclusionFail {
		t.Fatalf("changed-head provider state = %q, want failure intact", newHeadActive.ChecksState)
	}
}

func TestResolveTaskPRCheckSummaryKeepsNewerSameHeadSettlement(t *testing.T) {
	base := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	newer := &CheckSettlement{HeadSHA: "head-a", SetDigest: "newer", Finished: 1, Passed: 1,
		ObservedAt: base.Add(2 * time.Minute), UnchangedSince: base.Add(2 * time.Minute)}
	previous := &TaskPR{HeadSHA: "head-a", CheckSummary: &CheckSummary{HeadSHA: "head-a", Settlement: newer}}
	older := &PRStatus{PR: &PR{HeadSHA: "head-a"}, ChecksPopulated: true,
		CheckSummary: &CheckSummary{HeadSHA: "head-a", Settlement: &CheckSettlement{
			HeadSHA: "head-a", SetDigest: "older", Finished: 1, Failed: 1,
			ObservedAt: base.Add(time.Minute), UnchangedSince: base.Add(time.Minute),
		}}}
	got := resolveTaskPRCheckSummary(previous, older, "head-a")
	if got == nil || got.Settlement == nil || got.Settlement.SetDigest != "newer" ||
		!got.Settlement.ObservedAt.Equal(newer.ObservedAt) {
		t.Fatalf("older selected result replaced newer settlement: %#v", got)
	}
}

func TestSyncTaskPRPersistsObservedCommentCountAndPreservesAbsentCount(t *testing.T) {
	service, store, _ := setupSyncTest(t)
	ctx := context.Background()
	base := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	taskPR := &TaskPR{TaskID: "task-comments", Owner: "acme", Repo: "widget", PRNumber: 42,
		PRURL: "https://github.com/acme/widget/pull/42", PRTitle: "comments", State: prStateOpen,
		HeadSHA: "head-a", CreatedAt: base}
	if err := store.CreateTaskPR(ctx, taskPR); err != nil {
		t.Fatalf("create task PR: %v", err)
	}
	status := &PRStatus{PR: &PR{Number: 42, RepoOwner: "acme", RepoName: "widget", State: prStateOpen,
		HeadSHA: "head-a", ObservedAt: base}, CommentCount: 7, CommentCountPopulated: true, ObservedAt: base}
	if err := service.SyncTaskPR(ctx, taskPR.TaskID, status); err != nil {
		t.Fatalf("sync observed comments: %v", err)
	}
	stored, err := store.GetTaskPRByID(ctx, taskPR.ID)
	if err != nil {
		t.Fatalf("read synced task PR: %v", err)
	}
	if stored.CommentCount != 7 {
		t.Fatalf("comment_count = %d, want 7", stored.CommentCount)
	}
	status.CommentCount, status.CommentCountPopulated = 0, false
	status.ObservedAt = base.Add(time.Minute)
	status.PR.ObservedAt = status.ObservedAt
	if err := service.SyncTaskPR(ctx, taskPR.TaskID, status); err != nil {
		t.Fatalf("sync status without comments: %v", err)
	}
	stored, err = store.GetTaskPRByID(ctx, taskPR.ID)
	if err != nil {
		t.Fatalf("read task PR without comments: %v", err)
	}
	if stored.CommentCount != 7 {
		t.Fatalf("unpopulated comment count overwrote the prior total: %d", stored.CommentCount)
	}
}

func TestSyncTaskPRCheckSummaryLifecycle(t *testing.T) {
	svc, store, _ := setupSyncTest(t)
	ctx := context.Background()
	taskPR := &TaskPR{
		TaskID: "task-check-summary", Owner: "owner", Repo: "repo", PRNumber: 51,
		PRURL: "https://example.test/51", PRTitle: "skipped", State: "open",
		HeadSHA: "head-a", CreatedAt: nowUTC(),
	}
	if err := store.CreateTaskPR(ctx, taskPR); err != nil {
		t.Fatalf("seed TaskPR: %v", err)
	}

	detailed := &PRStatus{
		PR:              &PR{Number: 51, State: "open", HeadSHA: "head-a", RepoOwner: "owner", RepoName: "repo"},
		ChecksPopulated: true,
		CheckSummary:    &CheckSummary{HeadSHA: "head-a", Observed: 3, Skipped: 3},
	}
	if err := svc.SyncTaskPR(ctx, taskPR.TaskID, detailed); err != nil {
		t.Fatalf("SyncTaskPR (detailed): %v", err)
	}
	got := mustGetTaskPR(t, store, ctx, taskPR.ID)
	if got.CheckSummary == nil || got.CheckSummary.Skipped != 3 {
		t.Fatalf("persisted check summary = %#v, want skipped=3", got.CheckSummary)
	}

	rollupOnly := &PRStatus{
		PR: &PR{Number: 51, State: "open", HeadSHA: "head-a", RepoOwner: "owner", RepoName: "repo"},
	}
	if err := svc.SyncTaskPR(ctx, taskPR.TaskID, rollupOnly); err != nil {
		t.Fatalf("SyncTaskPR (rollup): %v", err)
	}
	got = mustGetTaskPR(t, store, ctx, taskPR.ID)
	if got.CheckSummary == nil || got.CheckSummary.Skipped != 3 {
		t.Fatalf("same-head rollup summary = %#v, want preserved skipped=3", got.CheckSummary)
	}

	newHead := &PRStatus{
		PR:              &PR{Number: 51, State: "open", HeadSHA: "head-b", RepoOwner: "owner", RepoName: "repo"},
		ChecksPopulated: true,
		CheckSummary:    &CheckSummary{HeadSHA: "head-b", Observed: 1, Skipped: 0},
	}
	if err := svc.SyncTaskPR(ctx, taskPR.TaskID, newHead); err != nil {
		t.Fatalf("SyncTaskPR (new head): %v", err)
	}
	got = mustGetTaskPR(t, store, ctx, taskPR.ID)
	if got.CheckSummary == nil || got.CheckSummary.HeadSHA != "head-b" || got.CheckSummary.Skipped != 0 {
		t.Fatalf("new-head summary = %#v, want head-b skipped=0", got.CheckSummary)
	}
}

func TestChooseCheckDisplayObservationCoverage(t *testing.T) {
	base := time.Date(2026, 12, 8, 18, 10, 0, 0, time.UTC)
	selected := func(state string, failures int) *CheckDisplayObservation {
		return &CheckDisplayObservation{
			State: state, ObservedAt: base, Source: checkDisplaySourceSelected, FailureRecords: failures,
		}
	}
	rollup := func(failures int, at time.Time) *CheckDisplayObservation {
		return &CheckDisplayObservation{
			State: checkConclusionFail, ObservedAt: at, Source: checkDisplaySourceRollup, FailureRecords: failures,
		}
	}
	activeRollup := func(failures, active int, at time.Time) *CheckDisplayObservation {
		display := rollup(failures, at)
		display.rollupActiveRecords = &active
		return display
	}
	legacy := &CheckDisplayObservation{State: checkStatusSuccess, ObservedAt: base}
	tests := []struct {
		name           string
		previous       *CheckDisplayObservation
		incoming       *CheckDisplayObservation
		wantState      string
		wantSource     string
		wantFailures   int
		wantObservedAt time.Time
	}{
		{
			name:     "covered rollup failure keeps selected success",
			previous: selected(checkStatusSuccess, 2), incoming: rollup(2, base.Add(time.Minute)),
			wantState: checkStatusSuccess, wantSource: checkDisplaySourceSelected, wantFailures: 2,
			wantObservedAt: base,
		},
		{
			name:     "new failure record replaces selected success",
			previous: selected(checkStatusSuccess, 2), incoming: rollup(3, base.Add(time.Minute)),
			wantState: checkConclusionFail, wantSource: checkDisplaySourceRollup, wantFailures: 3,
			wantObservedAt: base.Add(time.Minute),
		},
		{
			name:     "pending selection cannot cover a rollup failure with unknown activity",
			previous: selected(checkStatusPending, 2), incoming: rollup(2, base.Add(time.Minute)),
			wantState: checkConclusionFail, wantSource: checkDisplaySourceRollup, wantFailures: 2,
			wantObservedAt: base.Add(time.Minute),
		},
		{
			name:     "pending selection with active rollup keeps pending",
			previous: selected(checkStatusPending, 1), incoming: activeRollup(1, 1, base.Add(time.Minute)),
			wantState: checkStatusPending, wantSource: checkDisplaySourceSelected, wantFailures: 1,
			wantObservedAt: base,
		},
		{
			name:     "pending selection with zero rollup activity yields failure",
			previous: selected(checkStatusPending, 1), incoming: activeRollup(1, 0, base.Add(time.Minute)),
			wantState: checkConclusionFail, wantSource: checkDisplaySourceRollup, wantFailures: 1,
			wantObservedAt: base.Add(time.Minute),
		},
		{
			name:     "pending selection cannot cover an increased rollup failure count",
			previous: selected(checkStatusPending, 1), incoming: activeRollup(2, 1, base.Add(time.Minute)),
			wantState: checkConclusionFail, wantSource: checkDisplaySourceRollup, wantFailures: 2,
			wantObservedAt: base.Add(time.Minute),
		},
		{
			name:     "pending selection cannot cover a newer detailed failure with equal count",
			previous: selected(checkStatusPending, 1), incoming: &CheckDisplayObservation{
				State: checkConclusionFail, ObservedAt: base.Add(time.Minute),
				Source: checkDisplaySourceSelected, FailureRecords: 1,
			},
			wantState: checkConclusionFail, wantSource: checkDisplaySourceSelected, wantFailures: 1,
			wantObservedAt: base.Add(time.Minute),
		},
		{
			name:     "legacy observation cannot cover a rollup failure",
			previous: legacy, incoming: rollup(2, base.Add(time.Minute)),
			wantState: checkConclusionFail, wantSource: checkDisplaySourceRollup, wantFailures: 2,
			wantObservedAt: base.Add(time.Minute),
		},
		{
			name:     "selected failure keeps its higher record count",
			previous: selected(checkConclusionFail, 3), incoming: rollup(2, base.Add(time.Minute)),
			wantState: checkConclusionFail, wantSource: checkDisplaySourceSelected, wantFailures: 3,
			wantObservedAt: base,
		},
		{
			name:     "unknown rollup failure count is not covered",
			previous: selected(checkStatusSuccess, 0), incoming: rollup(0, base.Add(time.Minute)),
			wantState: checkConclusionFail, wantSource: checkDisplaySourceRollup, wantFailures: 0,
			wantObservedAt: base.Add(time.Minute),
		},
		{
			name:     "unknown count cannot cover a settled failure either",
			previous: selected(checkConclusionFail, 2), incoming: rollup(0, base.Add(time.Minute)),
			wantState: checkConclusionFail, wantSource: checkDisplaySourceRollup, wantFailures: 0,
			wantObservedAt: base.Add(time.Minute),
		},
		{
			name:     "detailed failure replaces selected success with the same count",
			previous: selected(checkStatusSuccess, 2), incoming: &CheckDisplayObservation{
				State: checkConclusionFail, ObservedAt: base.Add(time.Minute),
				Source: checkDisplaySourceSelected, FailureRecords: 2,
			},
			wantState: checkConclusionFail, wantSource: checkDisplaySourceSelected, wantFailures: 2,
			wantObservedAt: base.Add(time.Minute),
		},
		{
			name:     "non-failure rollup keeps normal freshness",
			previous: selected(checkStatusSuccess, 2), incoming: &CheckDisplayObservation{
				State: checkStatusSuccess, ObservedAt: base.Add(time.Minute),
				Source: checkDisplaySourceRollup,
			},
			wantState: checkStatusSuccess, wantSource: checkDisplaySourceRollup, wantFailures: 0,
			wantObservedAt: base.Add(time.Minute),
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := chooseCheckDisplayObservation(test.previous, test.incoming)
			if got.State != test.wantState || got.Source != test.wantSource ||
				got.FailureRecords != test.wantFailures || !got.ObservedAt.Equal(test.wantObservedAt) {
				t.Fatalf(
					"chooseCheckDisplayObservation = %#v, want state=%q source=%q failures=%d observed=%s",
					got, test.wantState, test.wantSource, test.wantFailures, test.wantObservedAt,
				)
			}
		})
	}
}

func TestCheckDisplaySemanticEqualIgnoresObservedAtOnly(t *testing.T) {
	base := time.Date(2026, 12, 8, 18, 10, 0, 0, time.UTC)
	left := &CheckDisplayObservation{
		State: checkStatusSuccess, ObservedAt: base, Source: checkDisplaySourceSelected, FailureRecords: 2,
	}
	sameFacts := *left
	sameFacts.ObservedAt = base.Add(time.Hour)
	if !checkDisplaySemanticEqual(left, &sameFacts) {
		t.Fatal("observation timestamp change reported a semantic difference")
	}
	moreFailures := sameFacts
	moreFailures.FailureRecords = 3
	if checkDisplaySemanticEqual(left, &moreFailures) {
		t.Fatal("failure record change reported no semantic difference")
	}
	rollup := sameFacts
	rollup.Source = checkDisplaySourceRollup
	if checkDisplaySemanticEqual(left, &rollup) {
		t.Fatal("source change reported no semantic difference")
	}
}

func TestValidCheckSummaryAcceptsLegacyDisplayEvidence(t *testing.T) {
	legacy := &CheckSummary{
		HeadSHA: "head-a", Observed: 2,
		Display: &CheckDisplayObservation{State: checkStatusSuccess, ObservedAt: time.Now().UTC()},
	}
	if got := validCheckSummary(legacy, "head-a"); got == nil || got.Display == nil ||
		got.Display.Source != "" {
		t.Fatalf("legacy display = %#v, want accepted without a source", got)
	}
	invalidSource := &CheckSummary{
		HeadSHA: "head-a", Observed: 2,
		Display: &CheckDisplayObservation{
			State: checkStatusSuccess, ObservedAt: time.Now().UTC(), Source: "provider",
		},
	}
	if got := validCheckSummary(invalidSource, "head-a"); got == nil || got.Display != nil {
		t.Fatalf("unknown source summary = %#v, want the observation dropped", got)
	}
	negativeRecords := &CheckSummary{
		HeadSHA: "head-a", Observed: 2,
		Display: &CheckDisplayObservation{
			State: checkStatusSuccess, ObservedAt: time.Now().UTC(),
			Source: checkDisplaySourceSelected, FailureRecords: -1,
		},
	}
	if got := validCheckSummary(negativeRecords, "head-a"); got == nil || got.Display != nil {
		t.Fatalf("negative failure records summary = %#v, want the observation dropped", got)
	}
}

func TestSyncTaskPRCheckSummaryPublishesOnlyOnChange(t *testing.T) {
	svc, store, eventBus := setupSyncTest(t)
	ctx := context.Background()
	taskPR := &TaskPR{
		TaskID: "task-check-publish", Owner: "owner", Repo: "repo", PRNumber: 52,
		PRURL: "https://example.test/52", PRTitle: "publish", State: "open",
		HeadSHA: "head-a", CreatedAt: nowUTC(),
	}
	if err := store.CreateTaskPR(ctx, taskPR); err != nil {
		t.Fatalf("seed TaskPR: %v", err)
	}
	status := &PRStatus{
		PR:              &PR{Number: 52, State: "open", HeadSHA: "head-a", RepoOwner: "owner", RepoName: "repo"},
		ChecksPopulated: true,
		CheckSummary:    &CheckSummary{HeadSHA: "head-a", Observed: 2, Skipped: 2},
	}
	if err := svc.SyncTaskPR(ctx, taskPR.TaskID, status); err != nil {
		t.Fatalf("first SyncTaskPR: %v", err)
	}
	first := eventBus.publishedCount()
	if first == 0 {
		t.Fatal("first sync with a new check summary published no event")
	}
	if err := svc.SyncTaskPR(ctx, taskPR.TaskID, status); err != nil {
		t.Fatalf("second SyncTaskPR: %v", err)
	}
	if eventBus.publishedCount() != first {
		t.Fatalf("unchanged check summary republished: %d -> %d", first, eventBus.publishedCount())
	}
}
