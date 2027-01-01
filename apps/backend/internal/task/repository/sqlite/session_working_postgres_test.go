//go:build postgres_integration

package sqlite

import (
	"context"
	"os"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

func TestPostgresHasWorkingTaskSession(t *testing.T) {
	dsn := os.Getenv("KANDEV_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Fatal("KANDEV_TEST_POSTGRES_DSN is required for explicit PostgreSQL verification")
	}
	db := openIsolatedPostgresMultiConn(t, dsn, 2)
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := repo.CreateTask(ctx, &models.Task{ID: "working-test", Title: "working-test"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{ID: "working-session", TaskID: "working-test", State: models.TaskSessionStateWaitingForInput}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		state models.TaskSessionState
		want  bool
	}{
		{models.TaskSessionStateWaitingForInput, false}, {models.TaskSessionStateStarting, true},
		{models.TaskSessionStateRunning, true}, {models.TaskSessionStateCompleted, false},
	} {
		if err := repo.UpdateTaskSessionState(ctx, "working-session", tc.state, ""); err != nil {
			t.Fatal(err)
		}
		got, err := repo.HasWorkingTaskSession(ctx)
		if err != nil || got != tc.want {
			t.Fatalf("state %s: got %v, %v; want %v", tc.state, got, err, tc.want)
		}
	}
	assertWorkingSessionIgnoresMalformedSnapshot(t, repo, "working-session")
}
