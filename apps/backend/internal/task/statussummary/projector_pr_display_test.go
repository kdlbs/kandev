package statussummary

import (
	"bytes"
	"encoding/json"
	"testing"
)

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
			wantAggregate: prStatePending,
		},
		{
			name:          "display success outranks a failing aggregate",
			fixture:       displayCIFixture{head: "head-a", checksState: "failure", displayState: "success", display: true, total: 4, passing: 1},
			wantState:     prCIStateNone,
			wantAggregate: prStatePassing,
		},
		{
			name:          "explicit empty display outranks older counts",
			fixture:       displayCIFixture{head: "head-a", checksState: "failure", displayState: "", display: true, total: 4, passing: 1},
			wantState:     prCIStateNone,
			wantAggregate: prStateNeutral,
		},
		{
			name:          "display pending outranks older passing counts",
			fixture:       displayCIFixture{head: "head-a", checksState: "", displayState: "pending", display: true, total: 4, passing: 4},
			wantState:     prCIStateInProgress,
			wantAggregate: prStatePending,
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

func TestPullRequestDisplayChecksExplicitEmptyOutranksProviderFailure(t *testing.T) {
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
	if rebuilt.AggregateState != prStateNeutral || event.AggregateState != prStateNeutral {
		t.Fatalf("explicit empty display aggregate = (%q, %q), want neutral", rebuilt.AggregateState, event.AggregateState)
	}
	if !rebuilt.Attention || !event.Attention {
		t.Fatalf("provider failure lost attention: rebuilt=%+v event=%+v", rebuilt, event)
	}
}

func TestPullRequestDisplayChecksProjectsSelectedActivity(t *testing.T) {
	fixture := displayCIFixture{
		head: "head-a", checksState: "failure", displayState: "failure", display: true,
	}
	event := displayCIEvent(fixture)
	event["pr_number"] = 43
	display := event["check_summary"].(map[string]interface{})["display"].(map[string]interface{})
	display["source"] = "selected"
	display["has_active_checks"] = true
	failure := displayCIEvent(fixture)
	running := displayCIEvent(displayCIFixture{
		head: "head-b", checksState: "pending", displayState: "pending", display: true,
	})
	running["pr_number"] = 44
	summary := summarizeCIEvent(t, failure, event, running)
	encoded, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	if summary.CIState != prCIStateFailed || summary.CIPRNumber != 43 || !bytes.Contains(encoded, []byte(`"ci_has_active_checks":true`)) {
		t.Fatalf("want compact failure with selected activity, got %s", encoded)
	}
	input := displayPullRequestInput(fixture)
	input.CheckDisplayActive = true
	rebuilt := BuildFromAuthoritative(RebuildInput{PRObserved: true, PullRequests: []PullRequestInput{input}}).PullRequest
	if !rebuilt.CIHasActiveChecks {
		t.Fatal("rebuild lost selected activity")
	}
	clear := displayCIEvent(fixture)
	clear["pr_number"] = 43
	cleared := summarizeCIEvent(t, failure, running, event, clear)
	if cleared.CIHasActiveChecks || cleared.CIPRNumber != 42 || cleared.CIState != prCIStateFailed {
		t.Fatalf("activity clear combined sibling PRs: %+v", cleared)
	}
	event["head_sha"] = "head-b"
	if wrongHead := summarizeCIEvent(t, event); wrongHead.CIHasActiveChecks {
		t.Fatalf("wrong-head event supplied activity: %+v", wrongHead)
	}
}
