package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

type workflowCompletionPageItem struct {
	ID int `json:"id"`
}

func TestRunGHAPIPagesCollectsEveryPageWithinBudget(t *testing.T) {
	firstPage := make([]workflowCompletionPageItem, 100)
	for i := range firstPage {
		firstPage[i].ID = i + 1
	}
	firstJSON, err := json.Marshal(map[string][]workflowCompletionPageItem{"items": firstPage})
	if err != nil {
		t.Fatal(err)
	}
	secondJSON, err := json.Marshal(map[string][]workflowCompletionPageItem{
		"items": {{ID: 101}},
	})
	if err != nil {
		t.Fatal(err)
	}

	calls := newFakeGH(t,
		ghResponse{
			Prefix: "api repos/acme/widget/actions/runs?head_sha=feature%2Fsha&page=1&per_page=100",
			Stdout: string(firstJSON),
		},
		ghResponse{
			Prefix: "api repos/acme/widget/actions/runs?head_sha=feature%2Fsha&page=2&per_page=100",
			Stdout: string(secondJSON),
		},
	)
	ctx, cancel := withWorkflowCompletionReadBudget(context.Background())
	defer cancel()

	items, err := runGHAPIPages[workflowCompletionPageItem](
		NewGHClient(), ctx, "repos/acme/widget/actions/runs?head_sha=feature%2Fsha", "items",
	)
	if err != nil {
		t.Fatalf("runGHAPIPages: %v", err)
	}
	if len(items) != 101 {
		t.Fatalf("items = %d, want 101 items from both pages", len(items))
	}
	if items[0].ID != 1 || items[100].ID != 101 {
		t.Fatalf("first and last item IDs = %d and %d, want 1 and 101", items[0].ID, items[100].ID)
	}

	recorded := calls(t)
	if len(recorded) != 2 {
		t.Fatalf("gh calls = %d, want 2: %q", len(recorded), recorded)
	}
	assertGHArgv(t, recorded, 0, []string{
		"api", "repos/acme/widget/actions/runs?head_sha=feature%2Fsha&page=1&per_page=100", "--jq", ".",
	})
	assertGHArgv(t, recorded, 1, []string{
		"api", "repos/acme/widget/actions/runs?head_sha=feature%2Fsha&page=2&per_page=100", "--jq", ".",
	})
}

func TestRunGHAPIPagesStopsAtCompletionBudget(t *testing.T) {
	fullPage := make([]workflowCompletionPageItem, 100)
	for i := range fullPage {
		fullPage[i].ID = i + 1
	}
	pageJSON, err := json.Marshal(fullPage)
	if err != nil {
		t.Fatal(err)
	}
	calls := newFakeGH(t, ghResponse{
		Prefix: "api repos/acme/widget/pulls/42/reviews?per_page=100&page=",
		Stdout: string(pageJSON),
	})
	ctx, cancel := withWorkflowCompletionReadBudget(context.Background())
	defer cancel()

	_, err = runGHAPIPages[workflowCompletionPageItem](
		NewGHClient(), ctx, "repos/acme/widget/pulls/42/reviews?per_page=100", "",
	)
	if !errors.Is(err, ErrWorkflowCompletionReadBudgetExceeded) {
		t.Fatalf("runGHAPIPages error = %v, want read-budget exceeded", err)
	}

	recorded := calls(t)
	if len(recorded) != workflowCompletionReadRequestLimit {
		t.Fatalf("gh calls = %d, want %d", len(recorded), workflowCompletionReadRequestLimit)
	}
	for page, invocation := range recorded {
		want := fmt.Sprintf("repos/acme/widget/pulls/42/reviews?per_page=100&page=%d", page+1)
		if len(invocation) < 2 || invocation[0] != "api" || invocation[1] != want {
			t.Fatalf("gh invocation %d = %q, want page endpoint %q", page+1, invocation, want)
		}
		for _, arg := range invocation {
			if arg == "--paginate" {
				t.Fatalf("gh invocation %d unexpectedly uses hidden pagination: %q", page+1, invocation)
			}
		}
	}
}
