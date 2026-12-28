package sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestTaskDeletePressure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delete.db")
	writer, err := db.OpenSQLite(path)
	require.NoError(t, err)
	defer func() { _ = writer.Close() }()
	reader, err := db.OpenSQLiteReader(path)
	require.NoError(t, err)
	defer func() { _ = reader.Close() }()
	w, r := sqlx.NewDb(writer, "sqlite3"), sqlx.NewDb(reader, "sqlite3")
	repo, err := NewWithDB(w, r, nil)
	require.NoError(t, err)
	for _, id := range []string{"target", "other"} {
		createUsageEventsTestTask(t, repo, id)
		createUsageEventsTestSession(t, repo, id+"-session", id)
	}
	require.NoError(t, seedTurn(t, repo, "turn", "other-session", "other"))
	const idx = "idx_task_step_transitions_session"
	var fresh int
	require.NoError(t, r.Get(&fresh, "SELECT count(*) FROM sqlite_master WHERE type='index' AND name=?", idx))
	_, err = w.Exec("DROP INDEX IF EXISTS " + idx)
	require.NoError(t, err)
	for _, n := range []int{100, 99900} {
		_, err = w.Exec(`WITH RECURSIVE seq(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM seq WHERE i<?)
  INSERT INTO task_step_transitions(task_id,session_id,trigger,actor_kind,contract_version,occurred_at)
  SELECT 'other','other-session','manual','user',1,CURRENT_TIMESTAMP FROM seq`, n)
		require.NoError(t, err)
		measureCascade(t, w)
	}
	start := time.Now()
	repo, err = NewWithDB(w, r, nil)
	require.NoError(t, err)
	t.Log("upgrade", time.Since(start))
	measureCascade(t, w)
	require.Equal(t, 1, fresh)
	var plan []struct {
		ID      int
		Parent  int
		Notused int
		Detail  string
	}
	require.NoError(t, w.Select(&plan, "EXPLAIN QUERY PLAN DELETE FROM task_sessions WHERE id='target-session'"))
	var indexed bool
	for _, row := range plan {
		if strings.Contains(row.Detail, "SEARCH task_step_transitions") {
			indexed = true
		}
	}
	require.True(t, indexed, "expected indexed cascade")
	require.NoError(t, seedTurn(t, repo, "target-turn", "target-session", "target"))
	checkConcurrentDelete(t, repo, w, r)
	reopened, err := db.OpenSQLiteReader(path)
	require.NoError(t, err)
	defer func() { _ = reopened.Close() }()
	r = sqlx.NewDb(reopened, "sqlite3")
	var count int
	require.NoError(t, r.Get(&count, "SELECT count(*) FROM task_session_messages WHERE id='survivor'"))
	require.Equal(t, 1, count)
	require.NoError(t, r.Get(&count, "SELECT count(*) FROM tasks WHERE id='target'"))
	require.Zero(t, count)
	require.NoError(t, r.Get(&count, "SELECT count(*) FROM task_step_transitions WHERE session_id='other-session'"))
	require.Equal(t, 100000, count)
	require.NoError(t, r.Get(&count, "SELECT count(*) FROM pragma_foreign_key_check"))
	require.Zero(t, count)
}

func measureCascade(t *testing.T, w *sqlx.DB) {
	t.Helper()
	for range 5 {
		tx, err := w.Beginx()
		require.NoError(t, err)
		start := time.Now()
		_, err = tx.Exec("DELETE FROM tasks WHERE id='target'")
		require.NoError(t, err)
		require.NoError(t, tx.Rollback())
		t.Log("cascade and rollback", time.Since(start))
	}
}

// checkConcurrentDelete cancels DeleteTask after its cascade ran and while a
// message write waits for the writer, then proves the rollback before retrying.
func checkConcurrentDelete(t *testing.T, repo *Repository, w, r *sqlx.DB) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	waits := w.Stats().WaitCount
	hooked := false
	repo.queuePurgePrepare = func(context.Context, string) {
		hooked = true
		go func() {
			done <- repo.CreateMessage(t.Context(), &models.Message{ID: "survivor", TurnID: "turn", TaskSessionID: "other-session", AuthorType: models.MessageAuthorUser, Content: "kept"})
		}()
		require.Eventually(t, func() bool { return w.Stats().WaitCount > waits }, 5*time.Second, time.Millisecond)
		cancel()
	}
	require.Error(t, repo.DeleteTask(ctx, "target"))
	require.True(t, hooked, "deletion never reached the cancellation point")
	require.NoError(t, <-done)
	repo.queuePurgePrepare = nil

	for query, want := range map[string]int{
		"SELECT count(*) FROM tasks WHERE id='target'":                   1,
		"SELECT count(*) FROM task_sessions WHERE id='target-session'":   1,
		"SELECT count(*) FROM task_session_turns WHERE id='target-turn'": 1,
		"SELECT count(*) FROM task_session_messages WHERE id='survivor'": 1,
	} {
		var count int
		require.NoError(t, r.Get(&count, query))
		require.Equal(t, want, count, query)
	}
	require.NoError(t, repo.DeleteTask(t.Context(), "target"))
}
