package sqlite

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

func TestHasWorkingTaskSession(t *testing.T) {
	fixture := seedSessionBatchFixture(t)
	ctx := context.Background()
	cases := []struct {
		state models.TaskSessionState
		want  bool
	}{
		{models.TaskSessionStateRunning, true},
		{models.TaskSessionStateStarting, true},
		{models.TaskSessionStateWaitingForInput, false},
		{models.TaskSessionStateCreated, false},
		{models.TaskSessionStateCompleted, false},
	}
	for _, tc := range cases {
		t.Run(string(tc.state), func(t *testing.T) {
			if err := fixture.repo.UpdateTaskSessionState(ctx, "session-b1-primary", tc.state, ""); err != nil {
				t.Fatal(err)
			}
			got, err := fixture.repo.HasWorkingTaskSession(ctx)
			if err != nil || got != tc.want {
				t.Fatalf("got %v, %v; want %v", got, err, tc.want)
			}
		})
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := fixture.repo.HasWorkingTaskSession(ctx); err == nil {
		t.Fatal("canceled read must fail")
	}
}

func TestHasWorkingTaskSessionIgnoresMalformedUnrelatedSnapshot(t *testing.T) {
	fixture := seedSessionBatchFixture(t)
	assertWorkingSessionIgnoresMalformedSnapshot(t, fixture.repo, "session-b1-primary")
}

func assertWorkingSessionIgnoresMalformedSnapshot(t *testing.T, repo *Repository, sessionID string) {
	t.Helper()
	ctx := context.Background()
	if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(`UPDATE task_sessions SET agent_profile_snapshot = ? WHERE id = ?`), "[]", sessionID); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		state models.TaskSessionState
		want  bool
	}{
		{models.TaskSessionStateRunning, true},
		{models.TaskSessionStateWaitingForInput, false},
	} {
		if err := repo.UpdateTaskSessionState(ctx, sessionID, tc.state, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.ListActiveTaskSessions(ctx); err == nil {
			t.Fatal("full-session read unexpectedly accepted a malformed snapshot")
		}
		got, err := repo.HasWorkingTaskSession(ctx)
		if err != nil || got != tc.want {
			t.Fatalf("state %s: got %v, %v; want %v", tc.state, got, err, tc.want)
		}
	}
}
