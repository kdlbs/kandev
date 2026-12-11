package github

import (
	"context"
	"strings"
	"testing"
	"time"
)

func displayCounts(total, runs, statuses int, runCounts, statusCounts []batchedCheckStateCount) *batchedStatusCheckContexts {
	return &batchedStatusCheckContexts{
		TotalCount:                 total,
		CheckRunCount:              runs,
		StatusContextCount:         statuses,
		CheckRunCountsByState:      runCounts,
		StatusContextCountsByState: statusCounts,
	}
}

func TestDisplayCheckStateFromRollupCounts(t *testing.T) {
	tests := []struct {
		name         string
		counts       *batchedStatusCheckContexts
		want         string
		wantFailures int
		wantActive   int
		ok           bool
	}{
		{
			name: "running checks with a cancellation",
			counts: displayCounts(3, 3, 0,
				[]batchedCheckStateCount{{State: "SUCCESS", Count: 1}, {State: "IN_PROGRESS", Count: 1}, {State: "CANCELLED", Count: 1}},
				nil),
			want:       checkStatusPending,
			wantActive: 1,
			ok:         true,
		},
		{
			name: "real failure wins over running siblings",
			counts: displayCounts(2, 2, 0,
				[]batchedCheckStateCount{{State: "FAILURE", Count: 1}, {State: "QUEUED", Count: 1}},
				nil),
			want:         checkConclusionFail,
			wantFailures: 1,
			wantActive:   1,
			ok:           true,
		},
		{
			name: "status context error is failure",
			counts: displayCounts(1, 0, 1, nil,
				[]batchedCheckStateCount{{State: "ERROR", Count: 1}}),
			want:         checkConclusionFail,
			wantFailures: 1,
			ok:           true,
		},
		{
			name: "all passing",
			counts: displayCounts(2, 1, 1,
				[]batchedCheckStateCount{{State: "SUCCESS", Count: 1}},
				[]batchedCheckStateCount{{State: "SUCCESS", Count: 1}}),
			want: checkStatusSuccess,
			ok:   true,
		},
		{
			name: "ignored outcomes only",
			counts: displayCounts(2, 2, 0,
				[]batchedCheckStateCount{{State: "CANCELLED", Count: 1}, {State: "SKIPPED", Count: 1}},
				nil),
			want: "",
			ok:   true,
		},
		{
			name: "combined total mismatch",
			counts: displayCounts(4, 1, 1,
				[]batchedCheckStateCount{{State: "SUCCESS", Count: 1}}, nil),
			ok: false,
		},
		{
			name: "unknown state",
			counts: displayCounts(1, 1, 0,
				[]batchedCheckStateCount{{State: "SOMETHING_NEW", Count: 1}}, nil),
			ok: false,
		},
		{
			name: "count sum mismatch",
			counts: displayCounts(2, 2, 0,
				[]batchedCheckStateCount{{State: "SUCCESS", Count: 1}}, nil),
			ok: false,
		},
		{name: "missing contexts", counts: nil, ok: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, failures, active, ok := displayCheckStateFromRollupCounts(test.counts)
			if ok != test.ok || got != test.want || failures != test.wantFailures || active != test.wantActive {
				t.Fatalf(
					"displayCheckStateFromRollupCounts = (%q, %d, %d, %v), want (%q, %d, %d, %v)",
					got, failures, active, ok, test.want, test.wantFailures, test.wantActive, test.ok,
				)
			}
		})
	}
}

func TestBatchedPRDisplayCheckObservation(t *testing.T) {
	failureRollup := &batchedStatusCheckRollup{
		State: "FAILURE",
		Contexts: displayCounts(3, 3, 0,
			[]batchedCheckStateCount{
				{State: "SUCCESS", Count: 1},
				{State: "IN_PROGRESS", Count: 1},
				{State: "CANCELLED", Count: 1},
			}, nil),
	}
	tests := []struct {
		name         string
		rollup       *batchedStatusCheckRollup
		commitOID    string
		headOID      string
		wantState    string
		wantFailures int
		wantChecks   string
	}{
		{
			name:       "failing aggregate with running checks displays progress",
			rollup:     failureRollup,
			commitOID:  "head-a",
			headOID:    "head-a",
			wantState:  checkStatusPending,
			wantChecks: checkConclusionFail,
		},
		{
			name: "failing aggregate with a real failure keeps failure",
			rollup: &batchedStatusCheckRollup{
				State: "FAILURE",
				Contexts: displayCounts(2, 2, 0,
					[]batchedCheckStateCount{{State: "FAILURE", Count: 1}, {State: "SUCCESS", Count: 1}}, nil),
			},
			commitOID:    "head-a",
			headOID:      "head-a",
			wantState:    checkConclusionFail,
			wantFailures: 1,
			wantChecks:   checkConclusionFail,
		},
		{
			name: "failing aggregate counts every failing record",
			rollup: &batchedStatusCheckRollup{
				State: "FAILURE",
				Contexts: displayCounts(3, 3, 0,
					[]batchedCheckStateCount{
						{State: "FAILURE", Count: 2}, {State: "SUCCESS", Count: 1},
					}, nil),
			},
			commitOID:    "head-a",
			headOID:      "head-a",
			wantState:    checkConclusionFail,
			wantFailures: 2,
			wantChecks:   checkConclusionFail,
		},
		{
			name: "failing aggregate counts failing status contexts",
			rollup: &batchedStatusCheckRollup{
				State: "FAILURE",
				Contexts: displayCounts(2, 1, 1,
					[]batchedCheckStateCount{{State: "SUCCESS", Count: 1}},
					[]batchedCheckStateCount{{State: "ERROR", Count: 1}}),
			},
			commitOID:    "head-a",
			headOID:      "head-a",
			wantState:    checkConclusionFail,
			wantFailures: 1,
			wantChecks:   checkConclusionFail,
		},
		{
			name: "incomplete counters keep the rollup fallback",
			rollup: &batchedStatusCheckRollup{
				State: "FAILURE",
				Contexts: displayCounts(2, 2, 0,
					[]batchedCheckStateCount{{State: "SUCCESS", Count: 1}}, nil),
			},
			commitOID:  "head-a",
			headOID:    "head-a",
			wantState:  checkConclusionFail,
			wantChecks: checkConclusionFail,
		},
		{
			name: "missing counters keep the rollup fallback",
			rollup: &batchedStatusCheckRollup{
				State: "FAILURE",
			},
			commitOID:  "head-a",
			headOID:    "head-a",
			wantState:  checkConclusionFail,
			wantChecks: checkConclusionFail,
		},
		{
			name:       "counter sample for a different commit is ignored",
			rollup:     failureRollup,
			commitOID:  "head-b",
			headOID:    "head-a",
			wantState:  checkConclusionFail,
			wantChecks: checkConclusionFail,
		},
		{
			name: "non-failing aggregate keeps its rollup state",
			rollup: &batchedStatusCheckRollup{
				State: "SUCCESS",
				Contexts: displayCounts(1, 1, 0,
					[]batchedCheckStateCount{{State: "SUCCESS", Count: 1}}, nil),
			},
			commitOID:  "head-a",
			headOID:    "head-a",
			wantState:  checkStatusSuccess,
			wantChecks: checkStatusSuccess,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			raw := &batchedPRResult{State: "OPEN", HeadRefOid: test.headOID}
			raw.Commits.Nodes = []batchedPRCommitNode{{
				Commit: batchedPRCommit{OID: test.commitOID, StatusCheckRollup: test.rollup},
			}}
			status := convertBatchedPRResult(raw, "owner", "repo", 42)
			if status.ChecksState != test.wantChecks {
				t.Fatalf("ChecksState = %q, want %q", status.ChecksState, test.wantChecks)
			}
			if status.CheckDisplay == nil {
				t.Fatal("CheckDisplay is nil")
			}
			if status.CheckDisplay.State != test.wantState {
				t.Fatalf("CheckDisplay.State = %q, want %q", status.CheckDisplay.State, test.wantState)
			}
			if status.CheckDisplay.Source != checkDisplaySourceRollup {
				t.Fatalf("CheckDisplay.Source = %q, want rollup", status.CheckDisplay.Source)
			}
			if status.CheckDisplay.FailureRecords != test.wantFailures {
				t.Fatalf(
					"CheckDisplay.FailureRecords = %d, want %d",
					status.CheckDisplay.FailureRecords, test.wantFailures,
				)
			}
			if status.CheckDisplay.ObservedAt.IsZero() {
				t.Fatal("CheckDisplay.ObservedAt is zero")
			}
		})
	}
}

func TestBatchedPRDisplayCheckObservationMissingCommitIsUnobserved(t *testing.T) {
	status := convertBatchedPRResult(&batchedPRResult{State: "OPEN", HeadRefOid: "head-a"}, "owner", "repo", 42)
	if status.CheckDisplay != nil {
		t.Fatalf("CheckDisplay = %#v, want nil when the batch observed no commit", status.CheckDisplay)
	}
}

func TestPRFieldsBlockRequestsDisplayCounters(t *testing.T) {
	block := prFieldsBlock()
	for _, want := range []string{
		"statusCheckRollup { state",
		"contexts(first: 0)",
		"checkRunCountsByState { count state }",
		"statusContextCountsByState { count state }",
	} {
		if !strings.Contains(block, want) {
			t.Errorf("prFieldsBlock() missing %q: %s", want, block)
		}
	}
}

func TestTaskPRDisplayChecksAcrossRefresh(t *testing.T) {
	svc, store, _ := setupSyncTest(t)
	ctx := context.Background()
	base := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	taskPR := &TaskPR{
		TaskID: "task-display-refresh", Owner: "owner", Repo: "repo", PRNumber: 61,
		PRURL: "https://example.test/61", PRTitle: "display", State: "open",
		HeadSHA: "head-a", ChecksState: checkConclusionFail, CreatedAt: base,
	}
	if err := store.CreateTaskPR(ctx, taskPR); err != nil {
		t.Fatalf("seed TaskPR: %v", err)
	}
	syncStatus := func(head, providerState, display string, observedAt time.Time, populated bool, total, passing int, summary *CheckSummary) *TaskPR {
		t.Helper()
		status := &PRStatus{
			ObservedAt:      observedAt,
			PR:              &PR{Number: 61, State: "open", HeadSHA: head, RepoOwner: "owner", RepoName: "repo"},
			ChecksState:     providerState,
			ChecksPopulated: populated,
			ChecksTotal:     total,
			ChecksPassing:   passing,
			CheckSummary:    summary,
			CheckDisplay:    &CheckDisplayObservation{State: display, ObservedAt: observedAt},
		}
		if err := svc.SyncTaskPR(ctx, taskPR.TaskID, status); err != nil {
			t.Fatalf("SyncTaskPR: %v", err)
		}
		return mustGetTaskPR(t, store, ctx, taskPR.ID)
	}

	// The first batch is display-only: it carries no selected counts.
	batch := syncStatus("head-a", checkConclusionFail, checkStatusPending, base.Add(time.Minute), false, 0, 0, nil)
	if batch.ChecksState != checkConclusionFail {
		t.Fatalf("batch provider state = %q, want failure", batch.ChecksState)
	}
	if batch.CheckSummary == nil || batch.CheckSummary.Display == nil || batch.CheckSummary.Display.State != checkStatusPending {
		t.Fatalf("batch display summary = %#v, want pending", batch.CheckSummary)
	}
	if batch.CheckSummary.Observed != 0 || batch.CheckSummary.Skipped != 0 {
		t.Fatalf("display-only summary counts = %d/%d, want 0/0", batch.CheckSummary.Observed, batch.CheckSummary.Skipped)
	}

	// A detailed read supplies the counts and the same display state.
	detailed := syncStatus("head-a", checkStatusPending, checkStatusPending, base.Add(2*time.Minute), true, 3, 2,
		&CheckSummary{HeadSHA: "head-a", Observed: 3, Skipped: 1})
	if detailed.CheckSummary == nil || detailed.CheckSummary.Observed != 3 || detailed.CheckSummary.Skipped != 1 {
		t.Fatalf("detailed summary = %#v, want observed=3 skipped=1", detailed.CheckSummary)
	}
	if detailed.CheckSummary.Display == nil || detailed.CheckSummary.Display.State != checkStatusPending {
		t.Fatalf("detailed display = %#v, want pending", detailed.CheckSummary.Display)
	}

	// Another batch preserves the selected counts.
	nextBatch := syncStatus("head-a", checkConclusionFail, checkStatusPending, base.Add(3*time.Minute), false, 0, 0, nil)
	if nextBatch.CheckSummary == nil || nextBatch.CheckSummary.Observed != 3 || nextBatch.CheckSummary.Skipped != 1 {
		t.Fatalf("same-head batch summary = %#v, want preserved counts", nextBatch.CheckSummary)
	}

	// An older sample cannot replace newer display evidence.
	older := syncStatus("head-a", checkConclusionFail, checkConclusionFail, base.Add(-time.Minute), false, 0, 0, nil)
	if older.CheckSummary == nil || older.CheckSummary.Display == nil || older.CheckSummary.Display.State != checkStatusPending {
		t.Fatalf("older display sample = %#v, want pending retained", older.CheckSummary)
	}

	// A detailed refresh can update selected counts without supplying display
	// metadata; the newer display observation must survive.
	if err := svc.SyncTaskPR(ctx, taskPR.TaskID, &PRStatus{
		ObservedAt:      base.Add(-30 * time.Second),
		PR:              &PR{Number: 61, State: "open", HeadSHA: "head-a", RepoOwner: "owner", RepoName: "repo"},
		ChecksState:     checkConclusionFail,
		ChecksPopulated: true,
		ChecksTotal:     5,
		ChecksPassing:   4,
		CheckSummary:    &CheckSummary{HeadSHA: "head-a", Observed: 5, Skipped: 0},
	}); err != nil {
		t.Fatalf("SyncTaskPR (older detailed): %v", err)
	}
	olderDetailed := mustGetTaskPR(t, store, ctx, taskPR.ID)
	if olderDetailed.CheckSummary == nil || olderDetailed.CheckSummary.Display == nil ||
		olderDetailed.CheckSummary.Display.State != checkStatusPending {
		t.Fatalf("older detailed display = %#v, want pending retained", olderDetailed.CheckSummary)
	}
	if olderDetailed.CheckSummary.Observed != 5 || olderDetailed.CheckSummary.Skipped != 0 {
		t.Fatalf("older detailed counts = %#v, want 5/0", olderDetailed.CheckSummary)
	}

	// A head change discards prior display evidence and old counts.
	changed := syncStatus("head-b", checkConclusionFail, checkStatusPending, base.Add(4*time.Minute), false, 0, 0, nil)
	if changed.HeadSHA != "head-b" || changed.CheckSummary == nil || changed.CheckSummary.HeadSHA != "head-b" {
		t.Fatalf("head-change summary = %#v, want a head-b summary", changed.CheckSummary)
	}
	if changed.CheckSummary.Observed != 0 || changed.CheckSummary.Display == nil ||
		changed.CheckSummary.Display.State != checkStatusPending {
		t.Fatalf("head-change display = %#v, want pending with zero counts", changed.CheckSummary)
	}
}

func TestTaskPRDisplayChecksLegacyRefresh(t *testing.T) {
	svc, store, _ := setupSyncTest(t)
	ctx := context.Background()
	base := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	taskPR := &TaskPR{
		TaskID: "task-display-legacy", Owner: "owner", Repo: "repo", PRNumber: 62,
		PRURL: "https://example.test/62", PRTitle: "legacy", State: "open",
		HeadSHA: "head-a", ChecksState: checkConclusionFail, CreatedAt: base,
	}
	if err := store.CreateTaskPR(ctx, taskPR); err != nil {
		t.Fatalf("seed TaskPR: %v", err)
	}
	// A populated legacy path with no display and no detailed metadata uses
	// its selected state until a refresh supplies display evidence.
	status := &PRStatus{
		ObservedAt:      base.Add(time.Minute),
		PR:              &PR{Number: 62, State: "open", HeadSHA: "head-a", RepoOwner: "owner", RepoName: "repo"},
		ChecksState:     checkStatusPending,
		ChecksPopulated: true,
		ChecksTotal:     2,
		ChecksPassing:   1,
	}
	if err := svc.SyncTaskPR(ctx, taskPR.TaskID, status); err != nil {
		t.Fatalf("SyncTaskPR: %v", err)
	}
	got := mustGetTaskPR(t, store, ctx, taskPR.ID)
	if got.CheckSummary == nil || got.CheckSummary.Display == nil || got.CheckSummary.Display.State != checkStatusPending {
		t.Fatalf("legacy summary = %#v, want pending display from ChecksState", got.CheckSummary)
	}
	if got.ChecksTotal != 2 || got.ChecksPassing != 1 {
		t.Fatalf("checks counts = %d/%d, want 2/1", got.ChecksPassing, got.ChecksTotal)
	}
}

func TestTaskPRDisplayChecksClearsActivityWithCompleteBatch(t *testing.T) {
	svc, store, _ := setupSyncTest(t)
	ctx := t.Context()
	at := nowUTC().Add(-time.Minute)
	taskPR := &TaskPR{
		TaskID: "task-mixed", Owner: "owner", Repo: "repo", PRNumber: 64,
		PRURL: "https://example.test/64", State: prStateOpen, HeadSHA: "head-a", CreatedAt: at,
	}
	if err := store.CreateTaskPR(ctx, taskPR); err != nil {
		t.Fatal(err)
	}
	pr := &PR{Number: 64, State: prStateOpen, HeadSHA: taskPR.HeadSHA, RepoOwner: "owner", RepoName: "repo", ObservedAt: at}
	mixed := func(observedAt time.Time) *PRStatus {
		observedPR := *pr
		observedPR.ObservedAt = observedAt
		return newPRStatusWithCheckState(&observedPR, nil, []CheckRun{
			{Name: "failure", Status: checkStatusCompleted, Conclusion: checkConclusionFail},
			{Name: "running", Status: checkStatusInProgress},
		}, nil, nil, 1)
	}
	active := 0
	settled := func(observedAt time.Time) *PRStatus {
		return &PRStatus{
			PR: pr, ChecksState: checkConclusionFail, ObservedAt: observedAt,
			CheckDisplay: &CheckDisplayObservation{
				State: checkConclusionFail, Source: checkDisplaySourceRollup, ObservedAt: observedAt,
				FailureRecords: 1, rollupActiveRecords: &active,
			},
		}
	}
	firstClear := at.Add(time.Second)
	latestClear := at.Add(3 * time.Second)
	newActivity := at.Add(4 * time.Second)
	for i, refresh := range []struct {
		status       *PRStatus
		wantObserved time.Time
		wantActive   bool
	}{
		{mixed(at), at, true},
		{settled(firstClear), firstClear, false},
		{mixed(at), firstClear, false},
		{settled(latestClear), latestClear, false},
		{mixed(at.Add(2 * time.Second)), latestClear, false},
		{mixed(newActivity), newActivity, true},
	} {
		if err := svc.SyncTaskPR(ctx, taskPR.TaskID, refresh.status); err != nil {
			t.Fatal(err)
		}
		stored := mustGetTaskPR(t, store, ctx, taskPR.ID)
		display := storedCheckDisplay(stored.CheckSummary, pr.HeadSHA)
		if display == nil || display.State != checkConclusionFail ||
			display.IsFailureWithActiveChecks() != refresh.wantActive || !display.ObservedAt.Equal(refresh.wantObserved) {
			t.Fatalf("refresh %d stored display = %+v, want failure with activity=%v at %s", i, display, refresh.wantActive, refresh.wantObserved)
		}
	}
}

func TestUpdateTaskPRPreservesNewerStoredDisplay(t *testing.T) {
	_, store, _ := setupSyncTest(t)
	ctx := context.Background()
	base := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	taskPR := &TaskPR{
		TaskID: "task-display-concurrent", Owner: "owner", Repo: "repo", PRNumber: 63,
		PRURL: "https://example.test/63", PRTitle: "concurrent", State: "open",
		HeadSHA: "head-a", CreatedAt: base,
		CheckSummary: &CheckSummary{
			HeadSHA: "head-a", Observed: 2, Skipped: 0,
			Display: &CheckDisplayObservation{State: checkStatusSuccess, ObservedAt: base.Add(time.Minute)},
		},
	}
	if err := store.CreateTaskPR(ctx, taskPR); err != nil {
		t.Fatalf("seed TaskPR: %v", err)
	}
	stale := mustGetTaskPR(t, store, ctx, taskPR.ID)
	stale.PRTitle = "stale writer"
	stale.CheckSummary.Display = &CheckDisplayObservation{
		State: checkConclusionFail, ObservedAt: base.Add(-time.Minute),
	}
	if err := store.UpdateTaskPR(ctx, stale); err != nil {
		t.Fatalf("UpdateTaskPR: %v", err)
	}
	got := mustGetTaskPR(t, store, ctx, taskPR.ID)
	if got.CheckSummary == nil || got.CheckSummary.Display == nil ||
		got.CheckSummary.Display.State != checkStatusSuccess {
		t.Fatalf("concurrent display = %#v, want newer success retained", got.CheckSummary)
	}
	if got.PRTitle != "stale writer" {
		t.Fatalf("PR title = %q, want the stale writer's other fields applied", got.PRTitle)
	}
}
