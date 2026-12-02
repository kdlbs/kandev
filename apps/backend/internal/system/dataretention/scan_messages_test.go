package dataretention

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/db"
	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
)

// messageService runs over the real task schema, so the finished-task
// inactivity contract the message target shares with tool payload retention is
// reachable.
func messageService(t *testing.T, opts Options) (*Service, *sqlx.DB) {
	t.Helper()
	conn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "retention.db"))
	require.NoError(t, err)
	d := sqlx.NewDb(conn, "sqlite3")
	t.Cleanup(func() { _ = d.Close() })
	_, err = tasksqlite.NewWithDB(d, d, nil)
	require.NoError(t, err)
	// The inactivity contract also reads queued work and office wakeups.
	_, err = officesqlite.NewWithDB(d, d, nil)
	require.NoError(t, err)
	_, err = messagequeue.NewSQLiteRepository(d, d)
	require.NoError(t, err)
	_, err = d.Exec(`CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at TEXT NOT NULL DEFAULT '')`)
	require.NoError(t, err)
	return New(db.NewPool(d, d), opts), d
}

func reducibleMetadata() string {
	return `{"tool_call_id":"id","normalized":{"kind":"shell_exec","shell_exec":{"output":{"stdout":"` +
		strings.Repeat("payload", 400) + `"}}},"result":"` + strings.Repeat("secret", 400) + `"}`
}

func seedMessageTasks(t *testing.T, d *sqlx.DB, reducible string) {
	t.Helper()
	_, err := d.Exec(`INSERT INTO tasks(id,workspace_id,title,state,created_at,updated_at) VALUES
	 ('done','','r','COMPLETED','2020-01-01','2020-01-01'),('live','','r','COMPLETED','2020-01-01','2020-01-01'),
	 ('active','','r','IN_PROGRESS','2020-01-01','2020-01-01'),('archived-live','','r','IN_PROGRESS','2020-01-01','2020-01-01');
	 INSERT INTO task_sessions(id,task_id,state,started_at,completed_at,updated_at) VALUES
	 ('s-done','done','COMPLETED','2020-01-01','2020-01-01','2020-01-01'),('s-live','live','RUNNING','2020-01-01',NULL,'2020-01-01'),
	 ('s-active','active','COMPLETED','2020-01-01','2020-01-01','2020-01-01'),('s-archived-live','archived-live','RUNNING','2020-01-01',NULL,'2020-01-01');
	 INSERT INTO task_session_turns(id,task_id,task_session_id,started_at,completed_at,created_at,updated_at) VALUES
	 ('t-done','done','s-done','2020-01-01','2020-01-01','2020-01-01','2020-01-01'),
	 ('t-live','live','s-live','2020-01-01','2020-01-01','2020-01-01','2020-01-01'),
	 ('t-active','active','s-active','2020-01-01','2020-01-01','2020-01-01','2020-01-01'),
	 ('t-archived-live','archived-live','s-archived-live','2020-01-01','2020-01-01','2020-01-01','2020-01-01');`)
	require.NoError(t, err)
	_, err = d.Exec(`UPDATE tasks SET archived_at='2020-01-01' WHERE id='archived-live'`)
	require.NoError(t, err)
	for _, m := range []struct{ id, session, task, turn, made string }{
		{"m-done-1", "s-done", "done", "t-done", "2020-01-01"},
		{"m-done-2", "s-done", "done", "t-done", "2020-01-02"},
		{"m-live", "s-live", "live", "t-live", "2020-01-01"},
		{"m-active", "s-active", "active", "t-active", "2020-01-01"},
		{"m-archived-live", "s-archived-live", "archived-live", "t-archived-live", "2020-01-01"},
	} {
		_, err := d.Exec(`INSERT INTO task_session_messages(id,task_session_id,task_id,turn_id,author_type,content,type,metadata,created_at,updated_at)
		 VALUES(?,?,?,?,'agent','hello','tool_execute',?,?,?)`, m.id, m.session, m.task, m.turn, reducible, m.made, m.made)
		require.NoError(t, err)
	}
}

func messageMetadata(t *testing.T, d *sqlx.DB, id string) string {
	t.Helper()
	var raw string
	require.NoError(t, d.Get(&raw, `SELECT COALESCE(metadata,'') FROM task_session_messages WHERE id=?`, id))
	return raw
}

func TestMessageTargetReducesFinishedTasksOnly(t *testing.T) {
	var changed []string
	s, d := messageService(t, Options{Changed: func(_ context.Context, ids []string) { changed = append(changed, ids...) }})
	reducible := reducibleMetadata()
	seedMessageTasks(t, d, reducible)
	order := func() []string {
		var rows []string
		require.NoError(t, d.Select(&rows, `SELECT quote(rowid)||','||id||','||type||','||content||','||created_at FROM task_session_messages ORDER BY rowid`))
		return rows
	}
	before := order()

	update := enabledSnapshots(7, 0, choiceSkip)
	update.CleanupSnapshots.Enabled = false
	update.Messages.Enabled = true
	_, err := s.Save(context.Background(), update)
	require.NoError(t, err)
	status := runTicks(t, s, lastRunEnded)

	require.Equal(t, stateSucceeded, status.LastRun.State)
	require.Equal(t, []string{TargetMessages}, status.LastRun.Targets)
	result := status.LastRun.Results[TargetMessages]
	require.EqualValues(t, 2, result.Reduced)
	require.EqualValues(t, 2, result.Skipped[skipProtected], "live terminal and archived tasks are kept; the active task is not a candidate")
	require.ElementsMatch(t, []string{"m-done-1", "m-done-2"}, changed)
	require.Equal(t, before, order(), "only metadata may change")

	reduced := messageMetadata(t, d, "m-done-1")
	var fields map[string]any
	require.NoError(t, json.Unmarshal([]byte(reduced), &fields))
	require.Contains(t, fields, "payload_retention")
	require.NotContains(t, reduced, strings.Repeat("secret", 400))
	require.Equal(t, reducible, messageMetadata(t, d, "m-live"))
	require.Equal(t, reducible, messageMetadata(t, d, "m-active"))
	require.Equal(t, reducible, messageMetadata(t, d, "m-archived-live"))
}

func TestCleanupRechecksArchivedTaskActivityInsideWriterTransaction(t *testing.T) {
	s, d := messageService(t, Options{})
	reducible := reducibleMetadata()
	seedMessageTasks(t, d, reducible)
	_, err := d.Exec(`INSERT INTO tasks(id,workspace_id,title,state,created_at,updated_at,archived_at)
	 VALUES('archived-live','','r','IN_PROGRESS','2020-01-01','2020-01-01','2025-06-01T00:00:00Z');
	 INSERT INTO task_sessions(id,task_id,state,started_at,completed_at,updated_at)
	 VALUES('s-archived-live','archived-live','COMPLETED','2020-01-01','2020-01-01','2020-01-01');
	 INSERT INTO task_session_turns(id,task_id,task_session_id,started_at,completed_at,created_at,updated_at)
	 VALUES('t-archived-live','archived-live','s-archived-live','2020-01-01','2020-01-01','2020-01-01','2020-01-01');
	 INSERT INTO task_session_messages(id,task_session_id,task_id,turn_id,author_type,content,type,metadata,created_at,updated_at)
	 VALUES('m-archived-live','s-archived-live','archived-live','t-archived-live','agent','hello','tool_execute',?,'2020-01-01','2020-01-01')`, reducible)
	require.NoError(t, err)

	update := enabledSnapshots(7, 0, choiceSkip)
	update.CleanupSnapshots.Enabled = false
	update.Messages.Enabled = true
	_, err = s.Save(context.Background(), update)
	require.NoError(t, err)
	_, err = s.tick(context.Background())
	require.NoError(t, err)
	status, err := s.Get(context.Background())
	require.NoError(t, err)
	require.NotNil(t, status.Operation)

	// The session becomes live after the pass captures its cursor, before the
	// writer transaction makes its per-task eligibility decision.
	_, err = d.Exec(`UPDATE task_sessions SET state='RUNNING',completed_at=NULL WHERE id='s-archived-live'`)
	require.NoError(t, err)
	require.NoError(t, s.stepCleanup(context.Background(), status.Operation.ID))

	status, err = s.Get(context.Background())
	require.NoError(t, err)
	require.Equal(t, reducible, messageMetadata(t, d, "m-archived-live"))
	require.Positive(t, status.LastRun.Results[TargetMessages].Skipped[skipProtected])
}

func TestMessageTargetSwitchIsIndependent(t *testing.T) {
	s, d := messageService(t, Options{})
	reducible := reducibleMetadata()
	seedMessageTasks(t, d, reducible)
	// Only the cleanup-snapshot target is enabled: the message target is not
	// part of the pass, and its rows stay untouched.
	_, err := s.Save(context.Background(), enabledSnapshots(7, 0, choiceSkip))
	require.NoError(t, err)
	status := runTicks(t, s, lastRunEnded)
	require.Equal(t, []string{TargetCleanupSnapshots}, status.LastRun.Targets)
	require.NotContains(t, status.LastRun.Results, TargetMessages)
	require.Equal(t, reducible, messageMetadata(t, d, "m-done-1"))

	// Enabling the second target widens the approved policy and needs a choice.
	update := enabledSnapshots(7, status.Policy.Revision, "")
	update.Messages.Enabled = true
	_, err = s.Save(context.Background(), update)
	require.EqualError(t, err, "backup_choice_required")
}

func TestMessageTargetRemovesIncrementalShellOutput(t *testing.T) {
	s, d := messageService(t, Options{})
	withChunks := `{"tool_call_id":"id","shell_output_storage":1,"normalized":{"kind":"shell_exec","shell_exec":{"output":{"stdout":"` +
		strings.Repeat("payload", 400) + `"}}}}`
	seedMessageTasks(t, d, withChunks)
	_, err := d.Exec(`INSERT INTO task_message_shell_output(message_id,identity,header,stdout_start,stdout_end,stderr_start,stderr_end,last_sequence)
	 VALUES('m-done-1','i','{}',0,10,0,0,1),('m-live','i','{}',0,10,0,0,1)`)
	require.NoError(t, err)

	update := enabledSnapshots(7, 0, choiceSkip)
	update.CleanupSnapshots.Enabled = false
	update.Messages.Enabled = true
	_, err = s.Save(context.Background(), update)
	require.NoError(t, err)
	status := runTicks(t, s, lastRunEnded)
	require.EqualValues(t, 2, status.LastRun.Results[TargetMessages].Reduced)

	var heads []string
	require.NoError(t, d.Select(&heads, `SELECT message_id FROM task_message_shell_output ORDER BY message_id`))
	require.Equal(t, []string{"m-live"}, heads, "a reduced message drops its chunk rows; a kept one keeps them")
}

func TestAnalysisReportsEveryTargetSeparately(t *testing.T) {
	s, d := messageService(t, Options{})
	seedMessageTasks(t, d, reducibleMetadata())
	_, err := s.Analyze(context.Background(), DefaultPolicy())
	require.NoError(t, err)
	status := runTicks(t, s, func(s Status) bool { return s.LastAnalysis != nil })
	require.Equal(t, []string{TargetCleanupSnapshots, TargetMessages}, status.LastAnalysis.Targets)
	require.EqualValues(t, 2, status.LastAnalysis.Results[TargetMessages].Eligible)
	require.Zero(t, status.LastAnalysis.Results[TargetMessages].Reduced)
	require.Zero(t, status.LastAnalysis.Results[TargetCleanupSnapshots].Rows)
}

func TestMessageTargetEndsPartialWhenCapturedBoundaryChanges(t *testing.T) {
	s, d := messageService(t, Options{})
	seedMessageTasks(t, d, reducibleMetadata())
	rowID, boundaryID, err := tasksqlite.HistoryUpperMessageBoundary(context.Background(), d)
	require.NoError(t, err)
	var schemaVersion int
	require.NoError(t, d.Get(&schemaVersion, `PRAGMA schema_version`))
	r := record{
		Status: Status{Operation: &Operation{
			ID: "operation", Kind: kindAnalysis, State: stateRunning,
			Targets: []string{TargetMessages}, Cutoffs: map[string]time.Time{TargetMessages: time.Now()},
			Results: map[string]*TargetResult{TargetMessages: {}},
		}},
		Progress: progress{
			SchemaVersion: schemaVersion, Phase: TargetMessages,
			UpperMessageRow: rowID, UpperMessageID: boundaryID + "-replaced",
		},
	}

	_, err = s.scanBatch(context.Background(), d, &r, false)

	require.NoError(t, err)
	require.Equal(t, statePartial, r.Operation.State)
	require.Equal(t, skipMessageBoundaryChanged, r.Operation.Error)
	require.EqualValues(t, 1, r.Operation.Results[TargetMessages].Skipped[skipMessageBoundaryChanged])
}
