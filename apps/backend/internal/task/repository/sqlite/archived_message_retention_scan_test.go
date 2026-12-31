package sqlite

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Message metadata is reduced only for a task archived by the cutoff or a
// terminal task that is inactive at the cutoff; an active, unarchived or
// recently touched task keeps its history.
func TestHistoryTaskEligibleRequiresArchivedOrFinished(t *testing.T) {
	cutoff := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name, mutation string
		want           bool
	}{
		{"finished and inactive", "", true},
		{"active task", `UPDATE tasks SET state='IN_PROGRESS'`, false},
		{"live session", `UPDATE task_sessions SET state='RUNNING'`, false},
		{"recently touched", `UPDATE tasks SET updated_at='2026-02-01'`, false},
		{"archived by cutoff", `UPDATE tasks SET state='IN_PROGRESS',archived_at='2025-06-01T00:00:00Z'`, true},
		{"archived at cutoff", `UPDATE tasks SET state='IN_PROGRESS',archived_at='2026-01-01T00:00:00Z'`, true},
		{"archived at cutoff with offset", `UPDATE tasks SET state='IN_PROGRESS',archived_at='2025-12-31T20:00:00-04:00'`, true},
		{"archived after cutoff", `UPDATE tasks SET state='IN_PROGRESS',archived_at='2026-02-01T00:00:00Z'`, false},
		{"unreadable archive time", `UPDATE tasks SET state='IN_PROGRESS',archived_at='invalid'`, false},
		{"numeric Julian archive time", `UPDATE tasks SET state='IN_PROGRESS',archived_at=2461041.5`, false},
		{"normalized invalid archive date", `UPDATE tasks SET state='IN_PROGRESS',archived_at='2025-02-31T00:00:00Z'`, false},
		{"archived live session", `UPDATE tasks SET state='IN_PROGRESS',archived_at='2025-06-01'; UPDATE task_sessions SET state='RUNNING'`, false},
		{"archived queued message", `UPDATE tasks SET state='IN_PROGRESS',archived_at='2025-06-01'; INSERT INTO queued_messages VALUES('task','session')`, false},
		{"archived pending move", `UPDATE tasks SET state='IN_PROGRESS',archived_at='2025-06-01'; INSERT INTO pending_moves VALUES('task','session')`, false},
		{"archived unfinished run", `UPDATE tasks SET state='IN_PROGRESS',archived_at='2025-06-01'; INSERT INTO runs(status,payload,session_id) VALUES('queued','{"task_id":"task"}','')`, false},
		{"missing task", `DELETE FROM tasks`, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := payloadScanFixture(t)
			_, err := d.Exec(`ALTER TABLE tasks ADD COLUMN archived_at TIMESTAMP`)
			require.NoError(t, err)
			if tt.mutation != "" {
				_, err = d.Exec(tt.mutation)
				require.NoError(t, err)
			}
			got, err := HistoryTaskEligible(context.Background(), d, "sqlite3", "task", cutoff)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestHistoryTaskEligibleRejectsOtherDrivers(t *testing.T) {
	d := payloadScanFixture(t)
	_, err := HistoryTaskEligible(context.Background(), d, "postgres", "task", time.Now())
	require.Error(t, err)
}

// A body is loaded only while it still has the measured size, and the rewrite
// only applies to the value the reduction was computed from.
func TestArchivedMessageMetadataRequiresMeasuredSize(t *testing.T) {
	ctx := context.Background()
	d := cleanupJobScanFixture(t)
	_, err := d.Exec(`CREATE TABLE task_session_messages(id TEXT PRIMARY KEY,task_session_id TEXT,metadata TEXT,
	 task_id TEXT DEFAULT 'task',author_type TEXT DEFAULT 'agent',type TEXT DEFAULT 'tool_execute',
	 payload_digest TEXT NOT NULL DEFAULT '', payload_size INTEGER NOT NULL DEFAULT 0,
	 created_at TIMESTAMP NOT NULL DEFAULT '2020-01-01T00:00:00Z');
	 CREATE TABLE task_message_payloads(digest TEXT PRIMARY KEY, compressed_content BLOB, uncompressed_size INTEGER, compressed_size INTEGER, created_at TIMESTAMP);
	 INSERT INTO task_session_messages(id,task_session_id,metadata) VALUES('m','s','{"a":1}')`)
	require.NoError(t, err)
	snapshotAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	upper, _, err := HistoryUpperMessageBoundary(ctx, d)
	require.NoError(t, err)
	rows, err := NextArchivedMessageRows(ctx, d, "s", 0, upper, snapshotAt, 10)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	raw, err := ArchivedMessageMetadata(ctx, d, rows[0].RowID, "m", rows[0].Bytes)
	require.NoError(t, err)
	require.Equal(t, `{"a":1}`, raw)

	tx, err := d.Beginx()
	require.NoError(t, err)
	require.Error(t, WriteReducedMessageMetadata(ctx, tx, "m", `{"a":2}`, `{}`, ""))
	require.NoError(t, WriteReducedMessageMetadata(ctx, tx, "m", `{"a":1}`, `{"a":12345}`, ""))
	require.NoError(t, tx.Commit())
	_, err = ArchivedMessageMetadata(ctx, d, rows[0].RowID, "m", rows[0].Bytes)
	require.ErrorIs(t, err, sql.ErrNoRows)
	_, err = d.Exec(`INSERT INTO task_session_messages(id,task_session_id,metadata,created_at)
	 VALUES('m-late','s','{"a":1}','2026-01-02T00:00:00Z')`)
	require.NoError(t, err)
	rows, err = NextArchivedMessageRows(ctx, d, "s", 0, upper, snapshotAt, 10)
	require.NoError(t, err)
	require.Len(t, rows, 1, "rows created after the pass started are not walked")
	require.Equal(t, "m", rows[0].ID)
}

func TestHistoryMessageBoundaryExcludesRowsAppendedAfterCapture(t *testing.T) {
	ctx := context.Background()
	d := cleanupJobScanFixture(t)
	_, err := d.Exec(`CREATE TABLE task_session_messages(id TEXT PRIMARY KEY,task_session_id TEXT,task_id TEXT,author_type TEXT,type TEXT NOT NULL DEFAULT 'tool_execute',metadata TEXT,
	 payload_digest TEXT NOT NULL DEFAULT '', payload_size INTEGER NOT NULL DEFAULT 0,
	 created_at TIMESTAMP NOT NULL DEFAULT '2020-01-01T00:00:00Z');
	 CREATE TABLE task_message_payloads(digest TEXT PRIMARY KEY, compressed_content BLOB, uncompressed_size INTEGER, compressed_size INTEGER, created_at TIMESTAMP);
	 INSERT INTO task_session_messages(id,task_session_id,metadata) VALUES('before','s','{}')`)
	require.NoError(t, err)

	snapshotAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	upper, boundaryID, err := HistoryUpperMessageBoundary(ctx, d)
	require.NoError(t, err)
	require.Equal(t, "before", boundaryID)
	_, err = d.Exec(`INSERT INTO task_session_messages(id,task_session_id,metadata,created_at)
	 VALUES('after','s','{}','2026-01-02T00:00:00Z')`)
	require.NoError(t, err)

	rows, err := NextArchivedMessageRows(ctx, d, "s", 0, upper, snapshotAt, 10)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, []string{"before"}, []string{rows[0].ID})
}

func TestHistoryMessageBoundaryDetectsDeletedAndReusedHighestRowID(t *testing.T) {
	ctx := context.Background()
	d := cleanupJobScanFixture(t)
	_, err := d.Exec(`CREATE TABLE task_session_messages(id TEXT PRIMARY KEY,task_session_id TEXT,task_id TEXT,author_type TEXT,type TEXT NOT NULL DEFAULT 'tool_execute',metadata TEXT,
	 payload_digest TEXT NOT NULL DEFAULT '', payload_size INTEGER NOT NULL DEFAULT 0,
	 created_at TIMESTAMP NOT NULL DEFAULT '2020-01-01T00:00:00Z');
	 CREATE TABLE task_message_payloads(digest TEXT PRIMARY KEY, compressed_content BLOB, uncompressed_size INTEGER, compressed_size INTEGER, created_at TIMESTAMP);
	 INSERT INTO task_session_messages(id,task_session_id,metadata) VALUES('before','s','{}')`)
	require.NoError(t, err)

	upper, boundaryID, err := HistoryUpperMessageBoundary(ctx, d)
	require.NoError(t, err)
	_, err = d.Exec(`DELETE FROM task_session_messages WHERE id='before';
	 INSERT INTO task_session_messages(id,task_session_id,metadata) VALUES('after','s','{}')`)
	require.NoError(t, err)
	var reusedRowID int64
	require.NoError(t, d.Get(&reusedRowID, `SELECT rowid FROM task_session_messages WHERE id='after'`))
	require.Equal(t, upper, reusedRowID, "SQLite reuses the deleted highest rowid")

	matches, err := HistoryMessageBoundaryMatches(ctx, d, upper, boundaryID)
	require.NoError(t, err)
	require.False(t, matches)
	rows, err := NextArchivedMessageRows(ctx, d, "s", 0, upper, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 10)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, []string{"after"}, []string{rows[0].ID}, "the stale upper rowid would otherwise admit the new message")
}

func TestNextArchivedMessageRowsExcludesReusedHighestRowID(t *testing.T) {
	ctx := context.Background()
	d := cleanupJobScanFixture(t)
	_, err := d.Exec(`CREATE TABLE task_session_messages(id TEXT PRIMARY KEY,task_session_id TEXT,metadata TEXT,
	 task_id TEXT DEFAULT 'task',author_type TEXT DEFAULT 'agent',type TEXT DEFAULT 'tool_execute',
	 payload_digest TEXT NOT NULL DEFAULT '', payload_size INTEGER NOT NULL DEFAULT 0,created_at TIMESTAMP NOT NULL);
	 CREATE TABLE task_message_payloads(digest TEXT PRIMARY KEY, compressed_content BLOB, uncompressed_size INTEGER, compressed_size INTEGER, created_at TIMESTAMP);
	 INSERT INTO task_session_messages(id,task_session_id,metadata,created_at) VALUES
	 ('m-first','s','{}','2020-01-01T00:00:00Z'),('m-upper','s','{}','2020-01-01T00:00:00Z')`)
	require.NoError(t, err)
	snapshotAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	upper, _, err := HistoryUpperMessageBoundary(ctx, d)
	require.NoError(t, err)
	require.EqualValues(t, 2, upper)
	_, err = d.Exec(`DELETE FROM task_session_messages WHERE id='m-upper'`)
	require.NoError(t, err)
	result, err := d.Exec(`INSERT INTO task_session_messages(id,task_session_id,metadata,created_at)
	 VALUES('m-late','s','{}','2026-01-02T00:00:00Z')`)
	require.NoError(t, err)
	rowID, err := result.LastInsertId()
	require.NoError(t, err)
	require.EqualValues(t, upper, rowID, "SQLite may reuse a deleted highest rowid")

	rows, err := NextArchivedMessageRows(ctx, d, "s", 0, upper, snapshotAt, 10)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "m-first", rows[0].ID)
}
