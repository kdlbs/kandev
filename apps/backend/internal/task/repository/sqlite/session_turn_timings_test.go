package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// sessionTurnTimingFixtureBase keeps every seeded timestamp on whole seconds so
// SQLite and PostgreSQL round-trip the same values.
var sessionTurnTimingFixtureBase = time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)

func sessionTurnTimingMicroStart() time.Time {
	return sessionTurnTimingFixtureBase.Add(5*time.Hour + 123456*time.Microsecond)
}

func TestListSessionTurnTimings(t *testing.T) {
	repo := newRepoForSessionTests(t)
	seedSessionTurnTimingFixture(t, repo)
	assertSessionTurnTimingQueries(t, repo)
}

func TestListSessionTurnTimingsInvalidSelector(t *testing.T) {
	repo := newRepoForSessionTests(t)
	seedSessionTurnTimingFixture(t, repo)
	ctx := context.Background()
	for _, filter := range []models.SessionTurnTimingFilter{
		{WorkspaceID: "workspace-one", Limit: 10},
		{WorkspaceID: "workspace-one", TaskID: "task-one", SessionID: "session-one", Limit: 10},
		{TaskID: "task-one", Limit: 10},
	} {
		if _, err := repo.ListSessionTurnTimings(ctx, filter); err == nil {
			t.Fatalf("selector %+v was accepted; want an invalid-selector error", filter)
		}
	}
}

func seedSessionTurnTimingFixture(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	for _, workspace := range []*models.Workspace{
		{ID: "workspace-one", Name: "One"},
		{ID: "workspace-two", Name: "Two"},
	} {
		if err := repo.CreateWorkspace(ctx, workspace); err != nil {
			t.Fatalf("CreateWorkspace(%s): %v", workspace.ID, err)
		}
	}
	archivedAt := sessionTurnTimingFixtureBase.Add(-24 * time.Hour)
	tasks := []*models.Task{
		{ID: "task-one", WorkspaceID: "workspace-one", Title: "Archived history", ArchivedAt: &archivedAt},
		{ID: "task-empty", WorkspaceID: "workspace-one", Title: "No turns"},
		{ID: "task-no-sessions", WorkspaceID: "workspace-one", Title: "No sessions"},
		{ID: "task-micro", WorkspaceID: "workspace-one", Title: "Microsecond bounds"},
		{ID: "task-foreign", WorkspaceID: "workspace-two", Title: "Foreign"},
	}
	for _, task := range tasks {
		if err := repo.CreateTask(ctx, task); err != nil {
			t.Fatalf("CreateTask(%s): %v", task.ID, err)
		}
	}
	sessions := []*models.TaskSession{
		{ID: "session-one", TaskID: "task-one", State: models.TaskSessionStateRunning},
		{ID: "session-two", TaskID: "task-one", State: models.TaskSessionStateRunning},
		{ID: "session-empty", TaskID: "task-empty", State: models.TaskSessionStateRunning},
		{ID: "session-micro", TaskID: "task-micro", State: models.TaskSessionStateRunning},
		{ID: "session-foreign", TaskID: "task-foreign", State: models.TaskSessionStateRunning},
	}
	for _, session := range sessions {
		if err := repo.CreateTaskSession(ctx, session); err != nil {
			t.Fatalf("CreateTaskSession(%s): %v", session.ID, err)
		}
	}
	completed := func(offset time.Duration) *time.Time {
		value := sessionTurnTimingFixtureBase.Add(offset)
		return &value
	}
	turns := []*models.Turn{
		{
			ID: "turn-one-start", TaskSessionID: "session-one", TaskID: "task-one",
			StartedAt: sessionTurnTimingFixtureBase, CompletedAt: completed(10 * time.Minute),
		},
		{
			ID: "turn-two-start", TaskSessionID: "session-two", TaskID: "task-one",
			StartedAt: sessionTurnTimingFixtureBase.Add(30 * time.Minute), CompletedAt: completed(40 * time.Minute),
		},
		{
			ID: "turn-open", TaskSessionID: "session-one", TaskID: "task-one",
			StartedAt: sessionTurnTimingFixtureBase.Add(time.Hour),
		},
		{
			ID: "turn-zero", TaskSessionID: "session-one", TaskID: "task-one",
			StartedAt:   sessionTurnTimingFixtureBase.Add(2 * time.Hour),
			CompletedAt: completed(2 * time.Hour),
		},
		{
			ID: "turn-lifecycle", TaskSessionID: "session-one", TaskID: "task-one",
			StartedAt: sessionTurnTimingFixtureBase.Add(3 * time.Hour), CompletedAt: completed(3*time.Hour + 5*time.Minute),
			Metadata: map[string]interface{}{models.TurnMetaKeyLifecycleOnly: true},
		},
		{
			ID: "turn-reserved-private", TaskSessionID: "session-one", TaskID: "task-one",
			StartedAt: sessionTurnTimingFixtureBase.Add(3*time.Hour + 30*time.Minute),
			Metadata:  map[string]interface{}{models.TurnMetaKeyPromptDispatchPending: true},
		},
		{
			ID: "turn-reserved-visible", TaskSessionID: "session-one", TaskID: "task-one",
			StartedAt: sessionTurnTimingFixtureBase.Add(4 * time.Hour),
			Metadata:  map[string]interface{}{models.TurnMetaKeyPromptDispatchPending: true},
		},
		{
			ID: "turn-micro", TaskSessionID: "session-micro", TaskID: "task-micro",
			StartedAt: sessionTurnTimingMicroStart(), CompletedAt: timePtr(sessionTurnTimingMicroStart().Add(5 * time.Minute)),
		},
		{
			ID: "turn-foreign", TaskSessionID: "session-foreign", TaskID: "task-foreign",
			StartedAt: sessionTurnTimingFixtureBase, CompletedAt: completed(15 * time.Minute),
		},
	}
	for _, turn := range turns {
		if err := repo.CreateTurn(ctx, turn); err != nil {
			t.Fatalf("CreateTurn(%s): %v", turn.ID, err)
		}
	}
	if err := repo.CreateMessage(ctx, &models.Message{
		ID: "message-visible-reservation", TaskSessionID: "session-one", TaskID: "task-one",
		TurnID: "turn-reserved-visible", AuthorType: models.MessageAuthorAgent,
		Content: "visible reservation", CreatedAt: sessionTurnTimingFixtureBase.Add(4 * time.Hour),
	}); err != nil {
		t.Fatalf("CreateMessage(visible reservation): %v", err)
	}
}

func assertSessionTurnTimingQueries(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	taskResult, err := repo.ListSessionTurnTimings(ctx, models.SessionTurnTimingFilter{
		WorkspaceID: "workspace-one", TaskID: "task-one", Limit: 100,
	})
	if err != nil {
		t.Fatalf("ListSessionTurnTimings(task): %v", err)
	}
	if !taskResult.TargetVisible {
		t.Fatal("archived task target must stay visible")
	}
	assertSessionTurnTimingRows(t, taskResult.Items, []string{
		"turn-one-start", "turn-two-start", "turn-open", "turn-zero", "turn-reserved-visible",
	})
	open := taskResult.Items[2]
	if open.CompletedAt != nil {
		t.Fatalf("open turn completion = %v, want nil", open.CompletedAt)
	}
	if open.SessionID != "session-one" || !open.StartedAt.Equal(sessionTurnTimingFixtureBase.Add(time.Hour)) {
		t.Fatalf("open turn projection = %+v", open)
	}
	zero := taskResult.Items[3]
	if zero.CompletedAt == nil || !zero.CompletedAt.Equal(zero.StartedAt) {
		t.Fatalf("zero-duration turn = %+v, want equal start and completion", zero)
	}

	sessionResult, err := repo.ListSessionTurnTimings(ctx, models.SessionTurnTimingFilter{
		WorkspaceID: "workspace-one", SessionID: "session-one", Limit: 100,
	})
	if err != nil {
		t.Fatalf("ListSessionTurnTimings(session): %v", err)
	}
	assertSessionTurnTimingRows(t, sessionResult.Items, []string{
		"turn-one-start", "turn-open", "turn-zero", "turn-reserved-visible",
	})

	bounded, err := repo.ListSessionTurnTimings(ctx, models.SessionTurnTimingFilter{
		WorkspaceID: "workspace-one", TaskID: "task-one",
		StartedFrom:   sessionTurnTimingTimePtr(sessionTurnTimingFixtureBase),
		StartedBefore: sessionTurnTimingTimePtr(sessionTurnTimingFixtureBase.Add(time.Hour)), Limit: 100,
	})
	if err != nil {
		t.Fatalf("ListSessionTurnTimings(bounds): %v", err)
	}
	assertSessionTurnTimingRows(t, bounded.Items, []string{"turn-one-start", "turn-two-start"})

	microStart := sessionTurnTimingMicroStart()
	microAfter := microStart.Add(time.Nanosecond)
	microBefore := microStart.Add(time.Hour)
	excludedFrom, err := repo.ListSessionTurnTimings(ctx, models.SessionTurnTimingFilter{
		WorkspaceID: "workspace-one", SessionID: "session-micro",
		StartedFrom: &microAfter, StartedBefore: &microBefore, Limit: 100,
	})
	if err != nil || !excludedFrom.TargetVisible || len(excludedFrom.Items) != 0 {
		t.Fatalf("sub-microsecond started_from = %+v, err=%v; want the stored microsecond excluded", excludedFrom, err)
	}
	excludedBefore, err := repo.ListSessionTurnTimings(ctx, models.SessionTurnTimingFilter{
		WorkspaceID: "workspace-one", SessionID: "session-micro",
		StartedFrom: sessionTurnTimingTimePtr(microStart.Add(-time.Hour)), StartedBefore: &microAfter, Limit: 100,
	})
	if err != nil {
		t.Fatalf("sub-microsecond started_before: %v", err)
	}
	assertSessionTurnTimingRows(t, excludedBefore.Items, []string{"turn-micro"})
	alignedFrom, err := repo.ListSessionTurnTimings(ctx, models.SessionTurnTimingFilter{
		WorkspaceID: "workspace-one", SessionID: "session-micro",
		StartedFrom: &microStart, StartedBefore: &microBefore, Limit: 100,
	})
	if err != nil {
		t.Fatalf("aligned started_from: %v", err)
	}
	assertSessionTurnTimingRows(t, alignedFrom.Items, []string{"turn-micro"})
	alignedBefore, err := repo.ListSessionTurnTimings(ctx, models.SessionTurnTimingFilter{
		WorkspaceID: "workspace-one", SessionID: "session-micro",
		StartedFrom: sessionTurnTimingTimePtr(microStart.Add(-time.Hour)), StartedBefore: &microStart, Limit: 100,
	})
	if err != nil || !alignedBefore.TargetVisible || len(alignedBefore.Items) != 0 {
		t.Fatalf("aligned started_before = %+v, err=%v; want the exact bound excluded", alignedBefore, err)
	}

	limited, err := repo.ListSessionTurnTimings(ctx, models.SessionTurnTimingFilter{
		WorkspaceID: "workspace-one", TaskID: "task-one", Limit: 2,
	})
	if err != nil {
		t.Fatalf("ListSessionTurnTimings(limit): %v", err)
	}
	assertSessionTurnTimingRows(t, limited.Items, []string{"turn-one-start", "turn-two-start"})
	if !limited.TargetVisible {
		t.Fatal("limited page target must stay visible")
	}

	visibilityOnly, err := repo.ListSessionTurnTimings(ctx, models.SessionTurnTimingFilter{
		WorkspaceID: "workspace-one", SessionID: "session-one", Limit: 0,
	})
	if err != nil {
		t.Fatalf("ListSessionTurnTimings(visibility): %v", err)
	}
	if !visibilityOnly.TargetVisible || len(visibilityOnly.Items) != 0 {
		t.Fatalf("visibility-only read = %+v, want visible with no items", visibilityOnly)
	}

	emptySession, err := repo.ListSessionTurnTimings(ctx, models.SessionTurnTimingFilter{
		WorkspaceID: "workspace-one", SessionID: "session-empty", Limit: 100,
	})
	if err != nil || !emptySession.TargetVisible || len(emptySession.Items) != 0 {
		t.Fatalf("empty session = %+v, err=%v; want visible with no items", emptySession, err)
	}
	taskWithoutSessions, err := repo.ListSessionTurnTimings(ctx, models.SessionTurnTimingFilter{
		WorkspaceID: "workspace-one", TaskID: "task-no-sessions", Limit: 100,
	})
	if err != nil || !taskWithoutSessions.TargetVisible || len(taskWithoutSessions.Items) != 0 {
		t.Fatalf("task without sessions = %+v, err=%v; want visible with no items", taskWithoutSessions, err)
	}

	for _, filter := range []models.SessionTurnTimingFilter{
		{WorkspaceID: "workspace-one", TaskID: "task-foreign", Limit: 100},
		{WorkspaceID: "workspace-one", SessionID: "session-foreign", Limit: 100},
		{WorkspaceID: "workspace-one", TaskID: "task-missing", Limit: 100},
		{WorkspaceID: "workspace-one", SessionID: "session-missing", Limit: 100},
	} {
		result, err := repo.ListSessionTurnTimings(ctx, filter)
		if err != nil {
			t.Fatalf("ListSessionTurnTimings(%+v): %v", filter, err)
		}
		if result.TargetVisible || len(result.Items) != 0 {
			t.Fatalf("foreign or missing target %+v = %+v, want invisible with no items", filter, result)
		}
	}
}

func TestSessionTurnTimingSQLBound(t *testing.T) {
	microAligned := time.Date(2026, 11, 2, 9, 0, 0, 123456000, time.UTC)
	subMicrosecond := microAligned.Add(time.Nanosecond)
	nextMicrosecond := microAligned.Add(time.Microsecond)
	cases := []struct {
		name       string
		driverName string
		value      time.Time
		want       time.Time
	}{
		{name: "sqlite keeps sub-microsecond precision", driverName: "sqlite3", value: subMicrosecond, want: subMicrosecond},
		{name: "postgres keeps aligned bounds", driverName: "pgx", value: microAligned, want: microAligned},
		{name: "postgres rounds up inclusive bound", driverName: "pgx", value: subMicrosecond, want: nextMicrosecond},
		{name: "postgres rounds up exclusive bound", driverName: "pgx", value: microAligned.Add(999 * time.Nanosecond), want: nextMicrosecond},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sessionTurnTimingSQLBound(tc.driverName, tc.value); !got.Equal(tc.want) {
				t.Fatalf("bound = %s, want %s", got.Format(time.RFC3339Nano), tc.want.Format(time.RFC3339Nano))
			}
		})
	}
}

func assertSessionTurnTimingRows(t *testing.T, items []models.SessionTurnTiming, wantIDs []string) {
	t.Helper()
	if len(items) != len(wantIDs) {
		t.Fatalf("timing rows = %+v, want %d rows %v", items, len(wantIDs), wantIDs)
	}
	for i, wantID := range wantIDs {
		if items[i].TurnID != wantID {
			t.Fatalf("timing row %d = %s, want %s (rows=%+v)", i, items[i].TurnID, wantID, items)
		}
	}
}

func sessionTurnTimingTimePtr(value time.Time) *time.Time { return &value }
