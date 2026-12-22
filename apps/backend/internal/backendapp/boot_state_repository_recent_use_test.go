package backendapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kandev/kandev/internal/webapp"
)

func TestBootInitialStateIncludesAccessibleRepositoryRecentUse(t *testing.T) {
	harness := newBootStateTestHarness(t)
	harness.userSvc.SetSidebarWorkspaceAccess(func(context.Context) ([]string, error) {
		return []string{"workspace-visible"}, nil
	})
	for _, workspaceID := range []string{"workspace-visible", "workspace-inaccessible"} {
		if _, err := harness.userSvc.RecordRepositoryRecentUse(t.Context(), workspaceID, []string{"repo-" + workspaceID}); err != nil {
			t.Fatalf("record %s history: %v", workspaceID, err)
		}
	}

	params := routeParams{userCtrl: harness.userCtrl}
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	state := bootInitialState(t.Context(), request, params, webapp.RouteClassification{Route: webapp.RouteHome})
	recentUse, ok := state["repositoryRecentUse"].(map[string]any)
	if !ok {
		t.Fatalf("repositoryRecentUse = %#v, want boot state", state["repositoryRecentUse"])
	}
	if loaded, ok := recentUse["loaded"].(bool); !ok || !loaded {
		t.Fatalf("repositoryRecentUse.loaded = %#v, want true", recentUse["loaded"])
	}
	records, ok := recentUse["records"].(map[string]any)
	if !ok || len(records) != 1 {
		t.Fatalf("repositoryRecentUse.records = %#v, want only accessible workspace", recentUse["records"])
	}
	record, ok := records["workspace-visible"].(map[string]any)
	if !ok {
		t.Fatalf("visible workspace record = %#v", records["workspace-visible"])
	}
	if ids, ok := record["repositoryIds"].([]string); !ok || len(ids) != 1 || ids[0] != "repo-workspace-visible" {
		t.Fatalf("repositoryIds = %#v, want visible workspace repository", record["repositoryIds"])
	}
	if _, exists := records["workspace-inaccessible"]; exists {
		t.Fatal("boot repository history included an inaccessible workspace")
	}
}

// @covers AC-TASKS-REPO-PICKER-RANKING-003.5
func TestBootInitialStateFailsOpenWhenRepositoryRecentUseStoreIsUnavailable(t *testing.T) {
	harness := newBootStateTestHarness(t)
	if _, err := harness.db.ExecContext(t.Context(), "DROP TABLE user_repository_recent_use"); err != nil {
		t.Fatalf("drop repository recent-use table: %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	state := bootInitialState(t.Context(), request, routeParams{userCtrl: harness.userCtrl}, webapp.RouteClassification{Route: webapp.RouteHome})
	if _, ok := state["repositoryRecentUse"]; ok {
		t.Fatalf("repositoryRecentUse = %#v, want omitted when its store is unavailable", state["repositoryRecentUse"])
	}
}
