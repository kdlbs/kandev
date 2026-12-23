package backendapp

import (
	"testing"

	taskdto "github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/models"
)

func TestSelectionPresentWithholdsRowsWhenAnOptionIsNotProven(t *testing.T) {
	workflows := []*models.Workflow{{ID: "wf-a"}, {ID: "wf-b"}}
	repos := []taskdto.RepositoryDTO{{ID: "repo-1"}}
	tests := []struct {
		name        string
		workflowIDs []string
		repoIDs     []string
		reposLoaded bool
		wantPresent bool
	}{
		{"empty selection is always present", nil, nil, false, true},
		{"all workflows present", []string{"wf-a", "wf-b"}, nil, false, true},
		{"absent workflow", []string{"wf-a", "gone"}, nil, true, false},
		{"absent repository", nil, []string{"repo-1", "gone"}, true, false},
		{"known repository", nil, []string{"repo-1"}, true, true},
		{"repository list failed to load", nil, []string{"repo-1"}, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := selectionPresent(workflows, tc.workflowIDs, repos, tc.repoIDs, tc.reposLoaded)
			if got != tc.wantPresent {
				t.Fatalf("selectionPresent = %v, want %v", got, tc.wantPresent)
			}
		})
	}
}
