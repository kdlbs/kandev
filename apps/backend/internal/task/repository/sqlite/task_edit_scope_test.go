package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/hierarchy"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

func TestOfficeTaskUpdateGuardsMembershipAtWrite(t *testing.T) {
	r := newRepoForEntityTests(t)
	ctx := context.Background()
	if err := r.CreateWorkspace(ctx, &models.Workspace{ID: "scope-w", Name: "Office"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"subject", "parent", "outside"} {
		p := "one"
		if id == "outside" {
			p = "two"
		}
		if err := r.CreateTask(ctx, &models.Task{ID: id, WorkspaceID: "scope-w", ProjectID: p, Title: id}); err != nil {
			t.Fatal(err)
		}
	}
	scope := &models.OfficeTaskEditScope{WorkspaceID: "scope-w", ProjectID: "one"}
	patch := func(parent, title string) error {
		_, err := r.UpdateTaskFieldsWithParentAdmission(ctx, "subject", models.TaskFieldUpdate{OfficeEditScope: scope, ParentID: &parent, Title: &title}, hierarchy.ValidateParent)
		return err
	}
	if err := patch("parent", "First"); err != nil {
		t.Fatal(err)
	}
	if err := patch("outside", "Bad"); !errors.Is(err, repoerrors.ErrOfficeTaskEditScope) {
		t.Fatal(err)
	}
	if _, err := r.DB().Exec(`INSERT INTO workflows (id,workspace_id,name,workflow_template_id,created_at,updated_at)
		VALUES ('hidden','scope-w','Routine','routine',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"parent", "subject"} {
		if _, err := r.DB().Exec("UPDATE tasks SET workflow_id='hidden' WHERE id=?", id); err != nil {
			t.Fatal(err)
		}
		for _, dest := range []string{"parent", ""} {
			if err := patch(dest, "Hidden"); !errors.Is(err, repoerrors.ErrOfficeTaskEditScope) {
				t.Fatalf("hidden %s, parent %q: %v", id, dest, err)
			}
		}
		if _, err := r.DB().Exec("UPDATE tasks SET workflow_id='' WHERE id=?", id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.DB().Exec("UPDATE tasks SET project_id='two' WHERE id='subject'"); err != nil {
		t.Fatal(err)
	}
	if err := patch("parent", "Stale"); !errors.Is(err, repoerrors.ErrOfficeTaskEditScope) {
		t.Fatal(err)
	}
	task, err := r.GetTask(ctx, "subject")
	if err != nil || task.Title != "First" || task.ParentID != "parent" {
		t.Fatalf("unexpected task %+v, %v", task, err)
	}
}
