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
		wantPresent bool
	}{
		{"empty selection is always present", nil, nil, true},
		{"all workflows present", []string{"wf-a", "wf-b"}, nil, true},
		{"absent workflow", []string{"wf-a", "gone"}, nil, false},
		{"absent repository", nil, []string{"repo-1", "gone"}, false},
		{"known repository", nil, []string{"repo-1"}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := selectionPresent(workflows, tc.workflowIDs, repos, tc.repoIDs)
			if got != tc.wantPresent {
				t.Fatalf("selectionPresent = %v, want %v", got, tc.wantPresent)
			}
		})
	}
}
