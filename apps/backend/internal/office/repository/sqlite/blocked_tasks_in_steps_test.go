package sqlite_test

import (
	"context"
	"slices"
	"testing"
	"time"

	settingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	"github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/repository/sqlite"
	taskrepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/testutil"
	workflowrepo "github.com/kandev/kandev/internal/workflow/repository"
)

func TestListBlockedTaskIDsInSteps(t *testing.T) {
	repo, _ := newTestRepoWithTaskSchema(t)
	assertListBlockedTaskIDsInSteps(t, repo)
}

// Skips unless KANDEV_TEST_POSTGRES_DSN is set.
func TestPostgresListBlockedTaskIDsInSteps(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	if _, _, err := settingsstore.Provide(db, db, nil); err != nil {
		t.Fatalf("init settings store: %v", err)
	}
	if _, err := taskrepo.NewWithDB(db, db, nil); err != nil {
		t.Fatalf("init task repo: %v", err)
	}
	if _, err := workflowrepo.NewWithDB(db, db, nil); err != nil {
		t.Fatalf("init workflow repo: %v", err)
	}
	repo, err := sqlite.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("init office repo: %v", err)
	}
	assertListBlockedTaskIDsInSteps(t, repo)
}

func assertListBlockedTaskIDsInSteps(t *testing.T, repo *sqlite.Repository) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	seed := func(id, stepID, state string, archivedAt *time.Time) {
		t.Helper()
		if _, err := repo.ExecRaw(ctx, `
			INSERT INTO tasks (id, workspace_id, workflow_step_id, state, title, description, archived_at, created_at, updated_at)
			VALUES (?, 'ws-1', ?, ?, ?, '', ?, ?, ?)
		`, id, stepID, state, id, archivedAt, now, now); err != nil {
			t.Fatalf("seed %s: %v", id, err)
		}
	}
	dependsOn := func(taskID, predecessorID string) {
		t.Helper()
		if err := repo.CreateTaskBlocker(ctx, &models.TaskBlocker{TaskID: taskID, BlockerTaskID: predecessorID}); err != nil {
			t.Fatalf("block %s on %s: %v", taskID, predecessorID, err)
		}
	}

	seed("no-dependency", "feeder", "TODO", nil)
	want := []string{}
	for _, state := range []string{
		"CREATED", "SCHEDULING", "TODO", "IN_PROGRESS", "REVIEW", "BLOCKED",
		"WAITING_FOR_INPUT", "COMPLETED", "FAILED", "CANCELLED",
	} {
		seed("predecessor-"+state, "elsewhere", state, nil)
		dependent := "after-" + state
		seed(dependent, "feeder", "TODO", nil)
		dependsOn(dependent, "predecessor-"+state)
		if state != "COMPLETED" {
			want = append(want, dependent)
		}
	}
	seed("archived-completed", "elsewhere", "COMPLETED", &now)
	seed("archived-unfinished", "elsewhere", "TODO", &now)
	seed("after-archived-completed", "feeder", "TODO", nil)
	dependsOn("after-archived-completed", "archived-completed")
	seed("after-archived-unfinished", "feeder", "TODO", nil)
	dependsOn("after-archived-unfinished", "archived-unfinished")
	seed("two-unfinished", "target", "TODO", nil)
	dependsOn("two-unfinished", "predecessor-TODO")
	dependsOn("two-unfinished", "predecessor-FAILED")
	seed("one-of-two-unfinished", "target", "TODO", nil)
	dependsOn("one-of-two-unfinished", "predecessor-COMPLETED")
	dependsOn("one-of-two-unfinished", "predecessor-REVIEW")
	want = append(want, "after-archived-unfinished", "two-unfinished", "one-of-two-unfinished")

	seed("after-deleted", "feeder", "TODO", nil)
	dependsOn("after-deleted", "deleted-predecessor")
	seed("archived-dependent", "feeder", "TODO", &now)
	dependsOn("archived-dependent", "predecessor-TODO")
	seed("other-step", "elsewhere", "TODO", nil)
	dependsOn("other-step", "predecessor-TODO")

	got, err := repo.ListBlockedTaskIDsInSteps(ctx, []string{"target", "feeder"})
	if err != nil {
		t.Fatalf("ListBlockedTaskIDsInSteps: %v", err)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("blocked tasks = %v, want %v", got, want)
	}

	none, err := repo.ListBlockedTaskIDsInSteps(ctx, nil)
	if err != nil || len(none) != 0 {
		t.Fatalf("blocked tasks without steps = %v, %v; want none", none, err)
	}

	const deferred = `{"deferred_launch":{"intent":"start","start_when_unblocked":true}}`
	if _, err := repo.ExecRaw(ctx, `UPDATE tasks SET metadata = ? WHERE id IN ('one-of-two-unfinished','archived-dependent','no-dependency')`, deferred); err != nil {
		t.Fatal(err)
	}
	candidates, err := repo.ListDependencyLaunchCandidates(ctx)
	if err != nil || !slices.Equal(candidates, []string{"one-of-two-unfinished"}) {
		t.Fatalf("startup candidates = %v, %v", candidates, err)
	}
	if err := repo.DeleteTaskBlocker(ctx, "one-of-two-unfinished", "predecessor-REVIEW"); err != nil {
		t.Fatal(err)
	}
}
