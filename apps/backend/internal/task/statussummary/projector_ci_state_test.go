package statussummary

import (
	"encoding/json"
	"testing"
)

type ciEventFixture struct {
	State                       string
	HeadSHA                     string
	ChecksState                 string
	ChecksTotal                 int
	ChecksPassing               int
	MergeableState              string
	ReviewState                 string
	ReviewCount                 int
	RequiredReviews             int
	IsDraft                     *bool
	ReviewDecisionRequired      *bool
	HasMergeConflicts           *bool
	WorkflowAttentionState      string
	WorkflowAttentionHeadSHA    string
	WorkflowAttentionStale      bool
	CheckDisplayState           string
	CheckDisplaySource          string
	CheckDisplayHasActiveChecks bool
	CheckDisplayObservedAt      string
	CheckDisplayHeadSHA         string
}

func (f ciEventFixture) hasCheckDisplay() bool {
	return f.CheckDisplayState != "" || f.CheckDisplaySource != "" ||
		f.CheckDisplayHasActiveChecks || f.CheckDisplayObservedAt != "" ||
		f.CheckDisplayHeadSHA != ""
}

func (f ciEventFixture) checkDisplayHead() string {
	if f.CheckDisplayHeadSHA != "" {
		return f.CheckDisplayHeadSHA
	}
	return f.HeadSHA
}

func ciEvent(number int, fixture ciEventFixture) map[string]interface{} {
	event := map[string]interface{}{
		"repository_id":    "repo-1",
		"owner":            "acme",
		"repo":             "widget",
		"pr_number":        number,
		"state":            fixture.State,
		"head_sha":         fixture.HeadSHA,
		"checks_state":     fixture.ChecksState,
		"checks_total":     fixture.ChecksTotal,
		"checks_passing":   fixture.ChecksPassing,
		"mergeable_state":  fixture.MergeableState,
		"review_state":     fixture.ReviewState,
		"review_count":     fixture.ReviewCount,
		"required_reviews": fixture.RequiredReviews,
	}
	if fixture.IsDraft != nil {
		event["is_draft"] = *fixture.IsDraft
	}
	if fixture.ReviewDecisionRequired != nil {
		event["review_decision_required"] = *fixture.ReviewDecisionRequired
	}
	if fixture.HasMergeConflicts != nil {
		event["has_merge_conflicts"] = *fixture.HasMergeConflicts
	}
	if fixture.WorkflowAttentionState != "" || fixture.WorkflowAttentionHeadSHA != "" {
		event["workflow_attention"] = map[string]interface{}{
			"state":    fixture.WorkflowAttentionState,
			"head_sha": fixture.WorkflowAttentionHeadSHA,
			"stale":    fixture.WorkflowAttentionStale,
		}
	}
	if fixture.hasCheckDisplay() {
		display := map[string]interface{}{"state": fixture.CheckDisplayState}
		if fixture.CheckDisplaySource != "" {
			display["source"] = fixture.CheckDisplaySource
		}
		if fixture.CheckDisplayHasActiveChecks {
			display["has_active_checks"] = true
		}
		if fixture.CheckDisplayObservedAt != "" {
			display["observed_at"] = fixture.CheckDisplayObservedAt
		}
		event["check_summary"] = map[string]interface{}{
			"head_sha": fixture.checkDisplayHead(),
			"display":  display,
		}
	}
	return event
}

func summarizeCIEvent(t *testing.T, fixtures ...map[string]interface{}) *PullRequestSummary {
	t.Helper()
	state := newProjectionState()
	projector := &Projector{}
	for _, event := range fixtures {
		if !projector.applyPREventLocked(state, event) {
			t.Fatalf("PR event was not applied: %#v", event)
		}
	}
	return derivePullRequestSummary(state)
}

func TestCIStateProjectionMatrix(t *testing.T) {
	tests := []struct {
		name    string
		fixture ciEventFixture
		want    string
	}{
		{
			name:    "explicit failure",
			fixture: ciEventFixture{State: "open", HeadSHA: "head-a", ChecksState: "failure"},
			want:    prCIStateFailed,
		},
		{
			name:    "approval without started checks",
			fixture: ciEventFixture{State: "open", HeadSHA: "head-a", WorkflowAttentionState: "approval_required", WorkflowAttentionHeadSHA: "head-a"},
			want:    prCIStateApprovalRequired,
		},
		{
			name:    "other workflow attention",
			fixture: ciEventFixture{State: "open", HeadSHA: "head-a", WorkflowAttentionState: "action_required", WorkflowAttentionHeadSHA: "head-a"},
			want:    prCIStateAttention,
		},
		{
			name:    "unstable rollup",
			fixture: ciEventFixture{State: "open", HeadSHA: "head-a", ChecksState: "unstable"},
			want:    prCIStateAttention,
		},
		{
			name:    "pending checks",
			fixture: ciEventFixture{State: "open", HeadSHA: "head-a", ChecksState: "pending"},
			want:    prCIStateInProgress,
		},
		{
			name:    "successful checks",
			fixture: ciEventFixture{State: "open", HeadSHA: "head-a", ChecksState: "success"},
			want:    prCIStateNone,
		},
		{
			name:    "empty checks",
			fixture: ciEventFixture{State: "open", HeadSHA: "head-a"},
			want:    prCIStateNone,
		},
		{
			name:    "failure beats approval",
			fixture: ciEventFixture{State: "open", HeadSHA: "head-a", ChecksState: "failure", WorkflowAttentionState: "approval_required", WorkflowAttentionHeadSHA: "head-a"},
			want:    prCIStateFailed,
		},
		{
			name:    "approval beats other attention",
			fixture: ciEventFixture{State: "open", HeadSHA: "head-a", WorkflowAttentionState: "approval_required", WorkflowAttentionHeadSHA: "head-a", ChecksState: "unstable"},
			want:    prCIStateApprovalRequired,
		},
		{
			name:    "attention beats pending",
			fixture: ciEventFixture{State: "open", HeadSHA: "head-a", WorkflowAttentionState: "action_required", WorkflowAttentionHeadSHA: "head-a", ChecksState: "pending"},
			want:    prCIStateAttention,
		},
		{
			name:    "wrong-head approval is ineligible",
			fixture: ciEventFixture{State: "open", HeadSHA: "head-b", WorkflowAttentionState: "approval_required", WorkflowAttentionHeadSHA: "head-a"},
			want:    prCIStateNone,
		},
		{
			name:    "closed failure",
			fixture: ciEventFixture{State: "closed", HeadSHA: "head-a", ChecksState: "failure"},
			want:    prCIStateNone,
		},
		{
			name:    "merged approval",
			fixture: ciEventFixture{State: "merged", HeadSHA: "head-a", WorkflowAttentionState: "approval_required", WorkflowAttentionHeadSHA: "head-a"},
			want:    prCIStateNone,
		},
		{
			name:    "draft failure stays failed",
			fixture: ciEventFixture{State: "open", HeadSHA: "head-a", ChecksState: "failure", MergeableState: "draft"},
			want:    prCIStateFailed,
		},
		{
			name:    "review state alone is not CI",
			fixture: ciEventFixture{State: "open", HeadSHA: "head-a", ReviewState: "changes_requested"},
			want:    prCIStateNone,
		},
		{
			name:    "mergeability alone is not CI",
			fixture: ciEventFixture{State: "open", HeadSHA: "head-a", MergeableState: "dirty"},
			want:    prCIStateNone,
		},
		{
			name:    "count shortfall is not running work",
			fixture: ciEventFixture{State: "open", HeadSHA: "head-a", ChecksTotal: 4, ChecksPassing: 1},
			want:    prCIStateNone,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := summarizeCIEvent(t, ciEvent(42, test.fixture))
			if got == nil {
				t.Fatal("pull request summary is nil")
			}
			if got.CIState != test.want {
				t.Fatalf("ci_state = %q, want %q", got.CIState, test.want)
			}
			if test.want == prCIStateNone && got.CIPRNumber != 0 {
				t.Fatalf("ci_pr_number = %d for none state, want 0", got.CIPRNumber)
			}
		})
	}
}

func TestCIStateProjectionIdentityAndStaleness(t *testing.T) {
	got := summarizeCIEvent(t, ciEvent(42, ciEventFixture{
		State: "open", HeadSHA: "head-a", ChecksState: "failure",
	}))
	if got.CIState != prCIStateFailed || got.CIPRNumber != 42 || got.CIRepository != "acme/widget" {
		t.Fatalf("failure identity = %+v, want acme/widget #42", got)
	}
	if got.CIStale {
		t.Fatal("fresh failure marked stale")
	}

	stale := summarizeCIEvent(t, ciEvent(43, ciEventFixture{
		State: "open", HeadSHA: "head-b", WorkflowAttentionState: "approval_required",
		WorkflowAttentionHeadSHA: "head-b", WorkflowAttentionStale: true,
	}))
	if stale.CIState != prCIStateApprovalRequired || !stale.CIStale {
		t.Fatalf("stale approval = %+v, want stale approval", stale)
	}
}

func TestCIStateProjectionAggregatesOpenPRsAndPrioritizes(t *testing.T) {
	got := summarizeCIEvent(t,
		ciEvent(42, ciEventFixture{State: "open", HeadSHA: "head-a", ChecksState: "pending"}),
		ciEvent(43, ciEventFixture{State: "open", HeadSHA: "head-b", WorkflowAttentionState: "approval_required", WorkflowAttentionHeadSHA: "head-b"}),
		ciEvent(44, ciEventFixture{State: "merged", HeadSHA: "head-c", ChecksState: "failure"}),
	)
	if got.CIState != prCIStateApprovalRequired || got.CIPRNumber != 43 {
		t.Fatalf("aggregate = %+v, want approval from #43", got)
	}

	failure := summarizeCIEvent(t,
		ciEvent(45, ciEventFixture{State: "open", HeadSHA: "head-d", ChecksState: "failure"}),
		ciEvent(46, ciEventFixture{State: "open", HeadSHA: "head-e", WorkflowAttentionState: "approval_required", WorkflowAttentionHeadSHA: "head-e"}),
	)
	if failure.CIState != prCIStateFailed || failure.CIPRNumber != 45 {
		t.Fatalf("failure aggregate = %+v, want failure from #45", failure)
	}

	tie := summarizeCIEvent(t,
		ciEvent(48, ciEventFixture{State: "open", HeadSHA: "head-f", WorkflowAttentionState: "action_required", WorkflowAttentionHeadSHA: "head-f"}),
		ciEvent(47, ciEventFixture{State: "open", HeadSHA: "head-g", WorkflowAttentionState: "action_required", WorkflowAttentionHeadSHA: "head-g"}),
	)
	if tie.CIState != prCIStateAttention || tie.CIPRNumber != 47 {
		t.Fatalf("attention tie = %+v, want #47", tie)
	}

	idleConflict := summarizeCIEvent(t,
		ciEvent(50, ciEventFixture{State: "open", HeadSHA: "head-h", MergeableState: "dirty"}),
		ciEvent(51, ciEventFixture{
			State: "open", HeadSHA: "head-i", MergeableState: "dirty",
			CheckDisplayState: "pending", CheckDisplayHeadSHA: "head-i",
		}),
	)
	if !idleConflict.CornerHasProgress || idleConflict.Number != 51 {
		t.Fatalf("active conflict did not win with its own progress: %+v", idleConflict)
	}
	progressingConflict := summarizeCIEvent(t,
		ciEvent(53, ciEventFixture{
			State: "open", HeadSHA: "head-j", MergeableState: "dirty",
			CheckDisplayState: "pending", CheckDisplayHeadSHA: "head-j",
		}),
		ciEvent(54, ciEventFixture{State: "open", HeadSHA: "head-k", MergeableState: "dirty"}),
	)
	if !progressingConflict.CornerHasProgress {
		t.Fatalf("selected conflict lost its own progress: %+v", progressingConflict)
	}
	failureWithoutActivity := summarizeCIEvent(t,
		ciEvent(55, ciEventFixture{
			State: "open", HeadSHA: "head-l",
			WorkflowAttentionState: "approval_required", WorkflowAttentionHeadSHA: "head-l",
			CheckDisplayState: "pending", CheckDisplayHeadSHA: "head-l",
		}),
		ciEvent(56, ciEventFixture{State: "open", HeadSHA: "head-m", ChecksState: "failure"}),
	)
	if failureWithoutActivity.CIState != prCIStateFailed || failureWithoutActivity.CornerHasProgress {
		t.Fatalf("selected CI representative borrowed sibling progress: %+v", failureWithoutActivity)
	}
}

func TestCIStateEventRebuildParity(t *testing.T) {
	fixtures := []ciEventFixture{
		{State: "open", HeadSHA: "head-a", ChecksState: "failure"},
		{State: "open", HeadSHA: "head-b", WorkflowAttentionState: "approval_required", WorkflowAttentionHeadSHA: "head-b", WorkflowAttentionStale: true},
		{State: "open", HeadSHA: "head-c", WorkflowAttentionState: "action_required", WorkflowAttentionHeadSHA: "head-c"},
		{State: "open", HeadSHA: "head-d", ChecksState: "unstable"},
		{State: "open", HeadSHA: "head-e", ChecksState: "pending"},
		{State: "open", HeadSHA: "head-f", ChecksState: "success"},
		{State: "closed", HeadSHA: "head-g", ChecksState: "failure"},
		{
			State: "open", HeadSHA: "head-h", MergeableState: "dirty",
			CheckDisplayState: "pending", CheckDisplayHeadSHA: "head-h",
		},
		{
			State: "open", HeadSHA: "head-i", WorkflowAttentionState: "approval_required",
			WorkflowAttentionHeadSHA: "head-i", CheckDisplayState: "pending",
			CheckDisplayHeadSHA: "head-i",
		},
		{
			State: "open", HeadSHA: "head-j", CheckDisplayState: "failure",
			CheckDisplaySource: "selected", CheckDisplayHasActiveChecks: true,
			CheckDisplayObservedAt: "2026-12-04T12:00:00Z", CheckDisplayHeadSHA: "head-j",
		},
	}
	for index, fixture := range fixtures {
		t.Run(fixture.ChecksState+fixture.WorkflowAttentionState, func(t *testing.T) {
			number := 50 + index
			eventSummary := summarizeCIEvent(t, ciEvent(number, fixture))
			input := RebuildInput{
				PRObserved: true,
				PullRequests: []PullRequestInput{{
					Key:                      "repo-1#50",
					Owner:                    "acme",
					Repo:                     "widget",
					State:                    fixture.State,
					Number:                   number,
					ChecksState:              fixture.ChecksState,
					ChecksTotal:              fixture.ChecksTotal,
					ChecksPassing:            fixture.ChecksPassing,
					MergeableState:           fixture.MergeableState,
					ReviewState:              fixture.ReviewState,
					HasMergeConflicts:        fixture.HasMergeConflicts,
					HeadSHA:                  fixture.HeadSHA,
					WorkflowAttentionState:   fixture.WorkflowAttentionState,
					WorkflowAttentionHeadSHA: fixture.WorkflowAttentionHeadSHA,
					WorkflowAttentionStale:   fixture.WorkflowAttentionStale,
					CheckDisplayState:        fixture.CheckDisplayState,
					CheckDisplayHeadSHA:      fixture.checkDisplayHead(),
					CheckDisplayObserved:     fixture.hasCheckDisplay(),
					CheckDisplayActive:       fixture.CheckDisplayHasActiveChecks,
				}},
			}
			rebuilt := BuildFromAuthoritative(input).PullRequest
			if rebuilt == nil || eventSummary == nil {
				t.Fatal("expected both summaries to be present")
			}
			if rebuilt.CIState != eventSummary.CIState ||
				rebuilt.CIPRNumber != eventSummary.CIPRNumber ||
				rebuilt.CIRepository != eventSummary.CIRepository ||
				rebuilt.CIStale != eventSummary.CIStale ||
				rebuilt.CIHasActiveChecks != eventSummary.CIHasActiveChecks ||
				rebuilt.CornerHasProgress != eventSummary.CornerHasProgress {
				t.Fatalf("rebuild/event CI mismatch: rebuilt=%+v event=%+v", rebuilt, eventSummary)
			}
		})
	}
}

func TestCIStateWinnerOwnsCIAndConflictCorner(t *testing.T) {
	mixed := ciEventFixture{State: "open", HeadSHA: "head", CheckDisplayState: "failure",
		CheckDisplaySource: "selected", CheckDisplayHasActiveChecks: true,
		CheckDisplayObservedAt: "2026-12-04T12:00:00Z", CheckDisplayHeadSHA: "head"}
	conflict := mixed
	conflict.MergeableState = "dirty"
	for _, failed := range []bool{true, false} {
		if !failed {
			conflict.CheckDisplayState = "pending"
			conflict.CheckDisplayHasActiveChecks = false
		}
		got := summarizeCIEvent(t, ciEvent(1, mixed), ciEvent(2, conflict))
		wantCI := prCIStateInProgress
		if failed {
			wantCI = prCIStateFailed
		}
		if !got.CornerHasProgress || got.CornerHasFailure != failed ||
			got.CIPRNumber != 2 || got.Number != 2 || got.CIState != wantCI {
			t.Fatalf("conflict failure = %t, summary = %+v", failed, got)
		}
	}
}

// @covers AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.2
// @covers AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.3
func TestCIStateProjectionRecognizesRequiredReviewShortfall(t *testing.T) {
	got := summarizeCIEvent(t,
		ciEvent(200, ciEventFixture{
			State: prStateOpen, ReviewState: prStateApproved,
			ChecksState: prStateSuccess, MergeableState: "clean",
			ReviewCount: 1, RequiredReviews: 2,
		}),
		ciEvent(1, ciEventFixture{
			State: prStateOpen, ChecksState: prStateSuccess, MergeableState: prStateBlocked,
		}),
	)
	if got.Number != 200 || got.AggregateState != prStateAwaiting ||
		got.CIState != prCIStateNone || got.HasMergeConflicts {
		t.Fatalf("winner = %+v, want #200 awaiting review with no CI or conflict", got)
	}
}

func TestCIStateCornerHasProgress(t *testing.T) {
	tests := []struct {
		name         string
		fixtures     []ciEventFixture
		want         bool
		wantActiveCI bool
	}{
		{
			name: "conflict progress on the same PR",
			fixtures: []ciEventFixture{{
				State: "open", HeadSHA: "head-a", MergeableState: "dirty",
				CheckDisplayState: "pending", CheckDisplayHeadSHA: "head-a",
			}},
			want: true,
		},
		{
			name: "lower-ranked sibling progress does not mark the selected idle conflict PR",
			fixtures: []ciEventFixture{
				{State: "open", HeadSHA: "head-a", MergeableState: "dirty"},
				{
					State: "open", HeadSHA: "head-b",
					CheckDisplayState: "pending", CheckDisplayHeadSHA: "head-b",
				},
			},
			want: false,
		},
		{
			name: "approval with pending checks",
			fixtures: []ciEventFixture{{
				State: "open", HeadSHA: "head-a",
				WorkflowAttentionState: "approval_required", WorkflowAttentionHeadSHA: "head-a",
				CheckDisplayState: "pending", CheckDisplayHeadSHA: "head-a",
			}},
			want: true,
		},
		{
			name: "approval alone has no activity",
			fixtures: []ciEventFixture{{
				State: "open", HeadSHA: "head-a",
				WorkflowAttentionState: "approval_required", WorkflowAttentionHeadSHA: "head-a",
			}},
			want: false,
		},
		{
			name: "failure with active checks",
			fixtures: []ciEventFixture{{
				State: "open", HeadSHA: "head-a", CheckDisplayState: "failure",
				CheckDisplaySource: "selected", CheckDisplayHasActiveChecks: true,
				CheckDisplayObservedAt: "2026-12-04T12:00:00Z", CheckDisplayHeadSHA: "head-a",
			}},
			want:         true,
			wantActiveCI: true,
		},
		{
			name: "progress alone is not a combined center",
			fixtures: []ciEventFixture{{
				State: "open", HeadSHA: "head-a",
				CheckDisplayState: "pending", CheckDisplayHeadSHA: "head-a",
			}},
			want: false,
		},
		{
			name: "wrong-head display supplies no activity",
			fixtures: []ciEventFixture{{
				State: "open", HeadSHA: "head-a", WorkflowAttentionState: "approval_required",
				WorkflowAttentionHeadSHA: "head-a", CheckDisplayState: "pending",
				CheckDisplayHeadSHA: "head-b",
			}},
			want: false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			events := make([]map[string]interface{}, len(test.fixtures))
			for index, fixture := range test.fixtures {
				events[index] = ciEvent(42+index, fixture)
			}
			got := summarizeCIEvent(t, events...)
			if got == nil {
				t.Fatal("pull request summary is nil")
			}
			if got.CornerHasProgress != test.want {
				t.Fatalf("corner_has_progress = %v, want %v (%+v)", got.CornerHasProgress, test.want, got)
			}
			if got.CIHasActiveChecks != test.wantActiveCI {
				t.Fatalf("ci_has_active_checks = %v, want %v (%+v)", got.CIHasActiveChecks, test.wantActiveCI, got)
			}
		})
	}
}

func TestCIStateCornerHasProgressClearsOnOmission(t *testing.T) {
	state := newProjectionState()
	projector := &Projector{}
	fixture := ciEventFixture{
		State: "open", HeadSHA: "head-a",
		WorkflowAttentionState: "approval_required", WorkflowAttentionHeadSHA: "head-a",
		CheckDisplayState: "pending", CheckDisplayHeadSHA: "head-a",
	}
	if !projector.applyPREventLocked(state, ciEvent(42, fixture)) {
		t.Fatal("initial event was not applied")
	}
	if got := derivePullRequestSummary(state); got == nil || !got.CornerHasProgress {
		t.Fatalf("initial corner_has_progress = %+v, want true", got)
	}
	cleared := ciEvent(42, ciEventFixture{
		State: "open", HeadSHA: "head-a",
		WorkflowAttentionState: "approval_required", WorkflowAttentionHeadSHA: "head-a",
	})
	if !projector.applyPREventLocked(state, cleared) {
		t.Fatal("clearing event was not applied")
	}
	if got := derivePullRequestSummary(state); got == nil || got.CornerHasProgress {
		t.Fatalf("cleared corner_has_progress = %+v, want false", got)
	}
}

func TestCIStateSerializesCornerHasProgress(t *testing.T) {
	got := summarizeCIEvent(t, ciEvent(42, ciEventFixture{
		State: "open", HeadSHA: "head-a",
		WorkflowAttentionState: "approval_required", WorkflowAttentionHeadSHA: "head-a",
		CheckDisplayState: "pending", CheckDisplayHeadSHA: "head-a",
	}))
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("marshal summary: %v", err)
	}
	var fields map[string]interface{}
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatalf("unmarshal summary: %v", err)
	}
	if fields["corner_has_progress"] != true {
		t.Fatalf("serialized corner_has_progress = %#v, want true; payload=%s", fields["corner_has_progress"], encoded)
	}
}

func TestCIStateTerminalCleanup(t *testing.T) {
	state := newProjectionState()
	projector := &Projector{}
	if !projector.applyPREventLocked(state, ciEvent(42, ciEventFixture{State: "open", HeadSHA: "head-a", ChecksState: "failure"})) {
		t.Fatal("initial failure event was not applied")
	}
	if got := derivePullRequestSummary(state); got == nil || got.CIState != prCIStateFailed {
		t.Fatalf("initial ci_state = %+v, want failed", got)
	}
	if !projector.applyPREventLocked(state, ciEvent(42, ciEventFixture{State: "merged", HeadSHA: "head-a", ChecksState: "failure"})) {
		t.Fatal("terminal event was not applied")
	}
	if got := derivePullRequestSummary(state); got == nil || got.CIState != prCIStateNone || got.CIPRNumber != 0 {
		t.Fatalf("terminal ci_state = %+v, want explicit none", got)
	}
}

func TestCIStateSerializesExplicitNone(t *testing.T) {
	got := summarizeCIEvent(t, ciEvent(42, ciEventFixture{State: "open", HeadSHA: "head-a", ChecksState: "success"}))
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("marshal summary: %v", err)
	}
	var fields map[string]interface{}
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatalf("unmarshal summary: %v", err)
	}
	if fields["ci_state"] != prCIStateNone {
		t.Fatalf("serialized ci_state = %#v, want %q; payload=%s", fields["ci_state"], prCIStateNone, encoded)
	}
}

func TestMultiPRApprovalShortfallTransitionEventAndRebuild(t *testing.T) {
	reviewDecisionRequired, reviewDecisionSatisfied := true, false
	blocked := ciEventFixture{
		State: "open", HeadSHA: "head-b", ChecksState: prStateSuccess,
		MergeableState: prStateBlocked,
	}
	shortfall := ciEventFixture{
		State: "open", HeadSHA: "head-a", ChecksState: prStateSuccess,
		ReviewState: prStateApproved, MergeableState: "clean",
		ReviewCount: 1, RequiredReviews: 2,
		ReviewDecisionRequired: &reviewDecisionRequired,
	}
	complete := shortfall
	complete.ReviewCount = 2
	complete.ReviewDecisionRequired = &reviewDecisionSatisfied

	t.Run("event", func(t *testing.T) {
		state := newProjectionState()
		projector := &Projector{}
		if !projector.applyPREventLocked(state, ciEvent(42, shortfall)) ||
			!projector.applyPREventLocked(state, ciEvent(43, blocked)) {
			t.Fatal("initial PR events were not applied")
		}
		if got := derivePullRequestSummary(state); got == nil || got.Number != 42 || got.AggregateState != prStateAwaiting {
			t.Fatalf("initial summary = %+v, want #42 awaiting review", got)
		}
		if !projector.applyPREventLocked(state, ciEvent(42, complete)) {
			t.Fatal("approval completion event was not applied")
		}
		if got := derivePullRequestSummary(state); got == nil || got.Number != 43 || got.AggregateState != prStateBlocked {
			t.Fatalf("updated summary = %+v, want blocked sibling #43 after #42 reaches 2/2", got)
		}
	})

	t.Run("rebuild", func(t *testing.T) {
		build := func(reviewCount int) *PullRequestSummary {
			candidate := PullRequestInput{
				Key: "candidate", State: prStateOpen, Number: 42,
				ChecksState: prStateSuccess, ReviewState: prStateApproved,
				MergeableState: "clean", ReviewCount: reviewCount, RequiredReviews: 2,
			}
			other := PullRequestInput{Key: "blocked", State: prStateOpen, Number: 43, ChecksState: prStateSuccess, MergeableState: prStateBlocked}
			return BuildFromAuthoritative(RebuildInput{PRObserved: true, PullRequests: []PullRequestInput{candidate, other}}).PullRequest
		}
		if got := build(1); got == nil || got.Number != 42 || got.AggregateState != prStateAwaiting {
			t.Fatalf("initial rebuild = %+v, want #42 awaiting review", got)
		}
		if got := build(2); got == nil || got.Number != 43 || got.AggregateState != prStateBlocked {
			t.Fatalf("updated rebuild = %+v, want blocked sibling #43 after #42 reaches 2/2", got)
		}
	})
}

func TestPRProjectionUsesDraftFlagFromTaskPREvent(t *testing.T) {
	draft, active := true, false
	conflict := true
	got := summarizeCIEvent(t,
		ciEvent(20, ciEventFixture{
			State: prStateOpen, HeadSHA: "draft", IsDraft: &draft,
			MergeableState: "clean", ChecksState: prStateFailure,
			HasMergeConflicts: &conflict,
		}),
		ciEvent(10, ciEventFixture{
			State: prStateOpen, HeadSHA: "active", IsDraft: &active,
			MergeableState: "clean", ChecksState: prStateSuccess,
			ReviewState: prStateApproved,
		}),
	)
	if got == nil || got.Number != 10 {
		t.Fatalf("summary = %+v, want explicit non-draft #10 to outrank conflicted draft #20", got)
	}
	if got.HasMergeConflicts || !got.HasAnyMergeConflicts {
		t.Fatalf("winner and sibling conflict flags = %v/%v, want false/true", got.HasMergeConflicts, got.HasAnyMergeConflicts)
	}
}
