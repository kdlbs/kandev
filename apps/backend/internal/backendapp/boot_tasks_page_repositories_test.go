package backendapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	taskservice "github.com/kandev/kandev/internal/task/service"
	userservice "github.com/kandev/kandev/internal/user/service"
)

// TestTasksPageBootDataWithholdsRouteDataWhenRepositoriesFail pins the fallback:
// without the repository list the tasks page is not served from boot, so the
// client bootstraps the route, retries the read, and reports a failure instead
// of rendering an empty page.
func TestTasksPageBootDataWithholdsRouteDataWhenRepositoriesFail(t *testing.T) {
	harness := newBootStateTestHarness(t)
	ctx := context.Background()
	if _, err := harness.taskSvc.CreateWorkspace(ctx, &taskservice.CreateWorkspaceRequest{Name: "Repository Failure"}); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	workspace := nonFallbackWorkspace(t, ctx, harness.taskSvc)
	if _, err := harness.userSvc.UpdateUserSettings(ctx, &userservice.UpdateUserSettingsRequest{
		WorkspaceID: &workspace.ID,
	}); err != nil {
		t.Fatalf("UpdateUserSettings: %v", err)
	}
	// Only the repository read fails: its table is renamed away in this test's database.
	if _, err := harness.db.ExecContext(ctx, `ALTER TABLE repositories RENAME TO repositories_unavailable`); err != nil {
		t.Fatalf("rename repositories table: %v", err)
	}
	builder := bootStateBuilder{p: routeParams{taskSvc: harness.taskSvc, userCtrl: harness.userCtrl}}
	state, routeData := builder.tasksPageBootData(ctx, httptest.NewRequest(http.MethodGet, "/tasks", nil))
	if routeData != nil {
		t.Fatalf("routeData = %#v, want nil so the client bootstraps the route", routeData)
	}
	if state["workspaces"] == nil {
		t.Fatal("boot state lost the workspace list")
	}
}
