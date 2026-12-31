package github

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestInboxEvidenceRoundTripPostgres(t *testing.T) {
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	if _, err := database.Exec(`CREATE TABLE workspaces (id TEXT PRIMARY KEY); ` + placementTablesSQL + `CREATE TABLE tasks (id TEXT PRIMARY KEY,workspace_id TEXT NOT NULL, archived_at TIMESTAMPTZ);INSERT INTO workspaces VALUES ('ws');INSERT INTO tasks VALUES ('task','ws',NULL)`); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(database, database)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	row := &TaskPR{TaskID: "task", WorkspaceID: "ws", Owner: "acme", Repo: "widget", PRNumber: 7, HeadSHA: "h", BaseBranch: "main", State: "open", CreatedAt: at, InboxEvidence: &InboxEvidence{BaseSHA: "b", IdentityObservedAt: at, Reviews: &InboxEvidenceGroup{HeadSHA: "h", ObservedAt: at, RequestedReviewCount: intPtr(1)}}}
	ctx := context.Background()
	if err = store.CreateTaskPR(ctx, row); err != nil {
		t.Fatal(err)
	}
	if _, err = NewStore(database, database); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetTaskPRByID(ctx, row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.InboxEvidence == nil || got.InboxEvidence.Reviews == nil || !got.InboxEvidence.Reviews.ObservedAt.Equal(at) {
		t.Fatalf("roundtrip: %#v", got.InboxEvidence)
	}
	assertInboxPostgresGroupMerge(t, store, row.ID, at)
	stale, changed, err := store.MarkTaskPRInboxEvidenceStale(ctx, row, "", "", at.Add(time.Minute))
	if err != nil || !changed || stale == nil || !stale.InboxEvidence.Reviews.Stale {
		t.Fatalf("stale transition: %#v %v %v", stale, changed, err)
	}
	workflow := &WorkflowAttention{State: WorkflowAttentionNone, HeadSHA: "h", ObservedAt: at.Add(2 * time.Minute)}
	observed, changed, err := store.UpdateTaskPRWorkflowAttention(ctx, row.TaskID, "", 7, "h", workflow)
	if err != nil || !changed || observed == nil || observed.InboxEvidence.Workflow == nil || !observed.InboxEvidence.Workflow.ObservedAt.Equal(workflow.ObservedAt) {
		t.Fatalf("postgres workflow provenance: %#v %v %v", observed, changed, err)
	}
	old := *got
	got.HeadSHA = "new"
	got.InboxEvidence = &InboxEvidence{IdentityObservedAt: at.Add(time.Hour)}
	if err = store.UpdateTaskPR(ctx, got); err != nil {
		t.Fatal(err)
	}
	if err = store.UpdateTaskPR(ctx, &old); err != nil {
		t.Fatal(err)
	}
	got, err = store.GetTaskPRByID(ctx, row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.HeadSHA != "new" || got.InboxEvidence.Reviews != nil {
		t.Fatalf("old head overwrite: %#v", got)
	}
}

func TestInboxEvidenceConcurrentHeadFencePostgres(t *testing.T) {
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	database.SetMaxOpenConns(3)
	database.SetMaxIdleConns(3)
	if _, err := database.Exec(`CREATE TABLE workspaces (id TEXT PRIMARY KEY); ` + placementTablesSQL + `CREATE TABLE tasks (id TEXT PRIMARY KEY,workspace_id TEXT NOT NULL, archived_at TIMESTAMPTZ)`); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(database, database)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	row := &TaskPR{TaskID: "concurrent", Owner: "acme", Repo: "widget", PRNumber: 8, HeadSHA: "old", State: "open", CreatedAt: at, InboxEvidence: &InboxEvidence{IdentityObservedAt: at}}
	if err = store.CreateTaskPR(ctx, row); err != nil {
		t.Fatal(err)
	}
	stale := *row
	tx, err := database.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	row.HeadSHA = "new"
	row.InboxEvidence = &InboxEvidence{IdentityObservedAt: at.Add(time.Minute)}
	if err = store.UpdateTaskPRTx(ctx, tx, row); err != nil {
		t.Fatal(err)
	}
	var winnerPID int
	if err = tx.Get(&winnerPID, `SELECT pg_backend_pid()`); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- store.UpdateTaskPR(ctx, &stale) }()
	// Both implementations block on the winning transaction: the guarded
	// reader waits before observing; an unguarded reader waits at its UPDATE.
	require.Eventually(t, func() bool {
		var waiting bool
		queryErr := database.Get(&waiting, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid() AND wait_event_type = 'Lock' AND $1 = ANY(pg_blocking_pids(pid)))`, winnerPID)
		return queryErr == nil && waiting
	}, 5*time.Second, 10*time.Millisecond)
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case err = <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("stale writer did not settle")
	}
	got, err := store.GetTaskPRByID(ctx, row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.HeadSHA != "new" {
		t.Fatalf("concurrent old-head writer overwrote successor: %s", got.HeadSHA)
	}
}

// An association without a repository changes only its workspace in a move.
func TestInboxEvidenceStaleMarkFollowsNoMovePostgres(t *testing.T) {
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	database.SetMaxOpenConns(3)
	database.SetMaxIdleConns(3)
	_, err := database.Exec(`CREATE TABLE workspaces (id TEXT PRIMARY KEY); ` + placementTablesSQL + `CREATE TABLE tasks (id TEXT PRIMARY KEY,workspace_id TEXT NOT NULL, archived_at TIMESTAMPTZ);
		INSERT INTO workspaces VALUES ('ws'), ('ws-destination'); INSERT INTO tasks VALUES ('task','ws',NULL)`)
	require.NoError(t, err)
	store, err := NewStore(database, database)
	require.NoError(t, err)
	ctx := context.Background()
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	row := &TaskPR{TaskID: "task", WorkspaceID: "ws", Owner: "acme", Repo: "widget", PRNumber: 7, HeadSHA: "h", State: "open", CreatedAt: at,
		InboxEvidence: &InboxEvidence{IdentityObservedAt: at, Reviews: &InboxEvidenceGroup{HeadSHA: "h", ObservedAt: at, RequestedReviewCount: intPtr(1)}}}
	require.NoError(t, store.CreateTaskPR(ctx, row))
	move, err := database.BeginTxx(ctx, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = move.Rollback() })
	var movePID int
	require.NoError(t, move.Get(&movePID, `SELECT pg_backend_pid()`))
	_, err = move.Exec(`UPDATE github_task_prs SET workspace_id = 'ws-destination'`)
	require.NoError(t, err)
	type result struct {
		changed bool
		err     error
	}
	done := make(chan result, 1)
	go func() {
		_, changed, err := store.MarkTaskPRInboxEvidenceStale(ctx, row, "", "", at.Add(time.Minute))
		done <- result{changed, err}
	}()
	require.Eventually(t, func() bool {
		var waiting bool
		err := database.Get(&waiting, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid)))`, movePID)
		return err == nil && waiting
	}, 5*time.Second, 10*time.Millisecond)
	require.NoError(t, move.Commit())
	select {
	case got := <-done:
		require.NoError(t, got.err)
		require.False(t, got.changed)
	case <-time.After(5 * time.Second):
		t.Fatal("stale mark did not settle")
	}
}

func assertInboxPostgresGroupMerge(t *testing.T, store *Store, id string, at time.Time) {
	t.Helper()
	current, err := store.GetTaskPRByID(t.Context(), id)
	require.NoError(t, err)
	partial, err := store.GetTaskPRByID(t.Context(), id)
	require.NoError(t, err)
	current.InboxEvidence.Checks = &InboxEvidenceGroup{HeadSHA: "h", ObservedAt: at.Add(time.Second), ChecksState: checkStatusSuccess}
	require.NoError(t, store.UpdateTaskPR(t.Context(), current))
	partial.InboxEvidence.Threads = &InboxEvidenceGroup{HeadSHA: "h", ObservedAt: at.Add(2 * time.Second), UnresolvedReviewThreads: intPtr(1)}
	require.NoError(t, store.UpdateTaskPR(t.Context(), partial))
	got, err := store.GetTaskPRByID(t.Context(), id)
	require.NoError(t, err)
	require.Equal(t, checkStatusSuccess, got.InboxEvidence.Checks.ChecksState)
	require.Equal(t, 1, *got.InboxEvidence.Threads.UnresolvedReviewThreads)
}
