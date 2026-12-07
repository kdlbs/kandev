package statussummary

import "testing"

type displayCIFixture struct {
	head          string
	checksState   string
	displayState  string
	displayHead   string
	display       bool
	total         int
	passing       int
	workflowState string
}

func displayPullRequestInput(f displayCIFixture) PullRequestInput {
	displayHead := f.displayHead
	if displayHead == "" {
		displayHead = f.head
	}
	return PullRequestInput{
		Key:                    "repo-1#42",
		Owner:                  "acme",
		Repo:                   "widget",
		State:                  "open",
		Number:                 42,
		ChecksState:            f.checksState,
		CheckDisplayState:      f.displayState,
		CheckDisplayHeadSHA:    displayHead,
		CheckDisplayObserved:   f.display,
		ChecksTotal:            f.total,
		ChecksPassing:          f.passing,
		HeadSHA:                f.head,
		WorkflowAttentionState: f.workflowState,
		WorkflowAttentionHeadSHA: func() string {
			if f.workflowState != "" {
				return f.head
			}
			return ""
		}(),
		// Force the CI row to select this PR.
		MergeableState: "clean",
	}
}

func displayCIEvent(f displayCIFixture) map[string]interface{} {
	event := map[string]interface{}{
		"repository_id":   "repo-1",
		"owner":           "acme",
		"repo":            "widget",
		"pr_number":       42,
		"state":           "open",
		"head_sha":        f.head,
		"checks_state":    f.checksState,
		"checks_total":    f.total,
		"checks_passing":  f.passing,
		"mergeable_state": "clean",
	}
	if f.display {
		summaryHead := f.displayHead
		if summaryHead == "" {
			summaryHead = f.head
		}
		event["check_summary"] = map[string]interface{}{
			"head_sha": summaryHead,
			"observed": 2,
			"skipped":  0,
			"display": map[string]interface{}{
				"state":       f.displayState,
				"observed_at": "2026-12-04T12:00:00Z",
			},
		}
	}
	if f.workflowState != "" {
		event["workflow_attention"] = map[string]interface{}{
			"state": f.workflowState, "head_sha": f.head,
		}
	}
	return event
}

func TestPullRequestDisplayChecksProjection(t *testing.T) {
	tests := []struct {
		name          string
		fixture       displayCIFixture
		wantState     string
		wantAggregate string
	}{
		{
			name:          "display progress outranks a failing aggregate",
			fixture:       displayCIFixture{head: "head-a", checksState: "failure", displayState: "pending", display: true, total: 4, passing: 1},
			wantState:     prCIStateInProgress,
			wantAggregate: prStateFailure,
		},
		{
			name:          "display success outranks a failing aggregate",
			fixture:       displayCIFixture{head: "head-a", checksState: "failure", displayState: "success", display: true, total: 4, passing: 1},
			wantState:     prCIStateNone,
			wantAggregate: prStateFailure,
		},
		{
			name:          "explicit empty display outranks older counts",
			fixture:       displayCIFixture{head: "head-a", checksState: "failure", displayState: "", display: true, total: 4, passing: 1},
			wantState:     prCIStateNone,
			wantAggregate: prStateFailure,
		},
		{
			name:          "display pending outranks older passing counts",
			fixture:       displayCIFixture{head: "head-a", checksState: "", displayState: "pending", display: true, total: 4, passing: 4},
			wantState:     prCIStateInProgress,
			wantAggregate: prStateReady,
		},
		{
			name:          "real display failure stays failed",
			fixture:       displayCIFixture{head: "head-a", checksState: "failure", displayState: "failure", display: true, total: 2, passing: 1},
			wantState:     prCIStateFailed,
			wantAggregate: prStateFailure,
		},
		{
			name:          "wrong-head display keeps the provider aggregate",
			fixture:       displayCIFixture{head: "head-a", checksState: "failure", displayState: "success", display: true, displayHead: "head-b", total: 2, passing: 1},
			wantState:     prCIStateFailed,
			wantAggregate: prStateFailure,
		},
		{
			name:          "missing display keeps the provider aggregate",
			fixture:       displayCIFixture{head: "head-a", checksState: "failure", total: 2, passing: 1},
			wantState:     prCIStateFailed,
			wantAggregate: prStateFailure,
		},
		{
			name:          "workflow approval still outranks display progress",
			fixture:       displayCIFixture{head: "head-a", displayState: "pending", display: true, total: 2, passing: 1, workflowState: "approval_required"},
			wantState:     prCIStateApprovalRequired,
			wantAggregate: prStatePending,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rebuilt := BuildFromAuthoritative(RebuildInput{
				PRObserved:   true,
				PullRequests: []PullRequestInput{displayPullRequestInput(test.fixture)},
			}).PullRequest
			event := summarizeCIEvent(t, displayCIEvent(test.fixture))
			if rebuilt == nil || event == nil {
				t.Fatal("expected both summaries")
			}
			for label, summary := range map[string]*PullRequestSummary{"rebuild": rebuilt, "event": event} {
				if summary.CIState != test.wantState {
					t.Fatalf("%s ci_state = %q, want %q", label, summary.CIState, test.wantState)
				}
				if summary.AggregateState != test.wantAggregate {
					t.Fatalf("%s aggregate_state = %q, want %q", label, summary.AggregateState, test.wantAggregate)
				}
			}
			if rebuilt.CIState != event.CIState || rebuilt.CIPRNumber != event.CIPRNumber ||
				rebuilt.CIRepository != event.CIRepository || rebuilt.CIStale != event.CIStale {
				t.Fatalf("rebuild/event CI mismatch: rebuilt=%+v event=%+v", rebuilt, event)
			}
		})
	}
}

func TestPullRequestDisplayChecksExplicitEmptyKeepsProviderReadiness(t *testing.T) {
	fixture := displayCIFixture{
		head: "head-a", checksState: "failure", displayState: "", display: true, total: 4, passing: 1,
	}
	rebuilt := BuildFromAuthoritative(RebuildInput{
		PRObserved:   true,
		PullRequests: []PullRequestInput{displayPullRequestInput(fixture)},
	}).PullRequest
	event := summarizeCIEvent(t, displayCIEvent(fixture))
	if rebuilt == nil || event == nil {
		t.Fatal("expected both summaries")
	}
	if rebuilt.CIState != prCIStateNone || event.CIState != prCIStateNone {
		t.Fatalf("explicit empty display ci_state = (%q, %q), want none", rebuilt.CIState, event.CIState)
	}
	if rebuilt.AggregateState != prStateFailure || event.AggregateState != prStateFailure {
		t.Fatalf("provider failure aggregate = (%q, %q), want failure", rebuilt.AggregateState, event.AggregateState)
	}
	if !rebuilt.Attention || !event.Attention {
		t.Fatalf("provider failure lost attention: rebuilt=%+v event=%+v", rebuilt, event)
	}
}
