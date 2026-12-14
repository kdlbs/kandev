package dialect

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/db"
)

func TestIsPostgres(t *testing.T) {
	if !IsPostgres(PGX) {
		t.Error("expected pgx to be postgres")
	}
	if IsPostgres(SQLite3) {
		t.Error("expected sqlite3 to not be postgres")
	}
}

func TestTimestampType(t *testing.T) {
	if got := TimestampType(SQLite3); got != "DATETIME" {
		t.Errorf("sqlite: got %q", got)
	}
	if got := TimestampType(PGX); got != "TIMESTAMPTZ" {
		t.Errorf("pgx: got %q", got)
	}
}

func TestByteOrderedText(t *testing.T) {
	if got := ByteOrderedText(SQLite3, "t.id"); got != "t.id" {
		t.Errorf("sqlite: expected bare expression, got %q", got)
	}
	if got := ByteOrderedText(PGX, "t.id"); got != `t.id COLLATE "C"` {
		t.Errorf("pgx: expected explicit C collation, got %q", got)
	}
}

func TestBoolToInt(t *testing.T) {
	if BoolToInt(true) != 1 {
		t.Error("expected 1 for true")
	}
	if BoolToInt(false) != 0 {
		t.Error("expected 0 for false")
	}
}

func TestBlobType(t *testing.T) {
	if BlobType(SQLite3) != "BLOB" {
		t.Errorf("sqlite: got %q", BlobType(SQLite3))
	}
	if BlobType(PGX) != "BYTEA" {
		t.Errorf("pgx: got %q", BlobType(PGX))
	}
}

func TestByteLength(t *testing.T) {
	if got := ByteLength(SQLite3, "name"); got != "length(CAST(name AS BLOB))" {
		t.Errorf("sqlite: got %q", got)
	}
	if got := ByteLength(PGX, "name"); got != "octet_length(name)" {
		t.Errorf("postgres: got %q", got)
	}
}

func TestJSONExtract(t *testing.T) {
	got := JSONExtract(SQLite3, "metadata", "status")
	if got != "json_extract(metadata, '$.status')" {
		t.Errorf("sqlite: got %q", got)
	}
	got = JSONExtract(PGX, "metadata", "status")
	if got != "metadata::jsonb->>'status'" {
		t.Errorf("pgx: got %q", got)
	}
}

func TestJSONExtractPath(t *testing.T) {
	got := JSONExtractPath(SQLite3, "m.metadata", "question_id")
	if got != "json_extract(m.metadata, '$.question_id')" {
		t.Errorf("sqlite single segment: got %q", got)
	}
	got = JSONExtractPath(PGX, "m.metadata", "question_id")
	if got != "m.metadata::jsonb->>'question_id'" {
		t.Errorf("pgx single segment: got %q", got)
	}

	got = JSONExtractPath(SQLite3, "m.metadata", "question", "id")
	if got != "json_extract(m.metadata, '$.question.id')" {
		t.Errorf("sqlite nested: got %q", got)
	}
	got = JSONExtractPath(PGX, "m.metadata", "question", "id")
	if got != "m.metadata::jsonb->'question'->>'id'" {
		t.Errorf("pgx nested: got %q", got)
	}
}

func TestJSONTypeIsBoolean(t *testing.T) {
	if got := JSONTypeIsBoolean(SQLite3, "summary", "has_running_session"); got != "json_type(summary, '$.has_running_session') IN ('true', 'false')" {
		t.Errorf("sqlite: got %q", got)
	}
	if got := JSONTypeIsBoolean(PGX, "summary", "has_running_session"); got != "jsonb_typeof(summary::jsonb->'has_running_session') = 'boolean'" {
		t.Errorf("pgx: got %q", got)
	}
}

func TestJSONExtractIsNotNull(t *testing.T) {
	got := JSONExtractIsNotNull(SQLite3, "m", "id")
	if got != "json_extract(m, '$.id') IS NOT NULL" {
		t.Errorf("sqlite: got %q", got)
	}
	got = JSONExtractIsNotNull(PGX, "m", "id")
	if got != "m::jsonb->>'id' IS NOT NULL" {
		t.Errorf("pgx: got %q", got)
	}
}

func TestJSONSet(t *testing.T) {
	got := JSONSet(SQLite3, "metadata", "status", "complete")
	if got != "json_set(metadata, '$.status', 'complete')" {
		t.Errorf("sqlite: got %q", got)
	}
	got = JSONSet(PGX, "metadata", "status", "complete")
	if got != `jsonb_set(metadata::jsonb, '{status}', '"complete"')::text` {
		t.Errorf("pgx: got %q", got)
	}
}

func TestExcludeConfigModePredicate(t *testing.T) {
	got := ExcludeConfigModePredicate(SQLite3, "metadata")
	if got != "json_extract(metadata, '$.config_mode') IS NOT 1" {
		t.Errorf("sqlite: got %q", got)
	}
	got = ExcludeConfigModePredicate(PGX, "metadata")
	if got != "COALESCE(metadata::jsonb->>'config_mode', '') NOT IN ('true', '1')" {
		t.Errorf("pgx: got %q", got)
	}
}

func TestExcludeTruthyMetadataPredicate(t *testing.T) {
	got := ExcludeTruthyMetadataPredicate(SQLite3, "m.metadata", "parent_question")
	if got != "json_extract(m.metadata, '$.parent_question') IS NOT 1" {
		t.Errorf("sqlite: got %q", got)
	}
	got = ExcludeTruthyMetadataPredicate(PGX, "m.metadata", "parent_question")
	if got != "COALESCE(m.metadata::jsonb->>'parent_question', '') NOT IN ('true', '1')" {
		t.Errorf("pgx: got %q", got)
	}
}

func TestDurationMs(t *testing.T) {
	got := DurationMs(SQLite3, "completed_at", "started_at")
	if got != "(julianday(completed_at) - julianday(started_at)) * 86400000" {
		t.Errorf("sqlite: got %q", got)
	}
	got = DurationMs(PGX, "completed_at", "started_at")
	if got != "EXTRACT(EPOCH FROM (completed_at - started_at)) * 1000" {
		t.Errorf("pgx: got %q", got)
	}
}

func TestDateOf(t *testing.T) {
	got := DateOf(SQLite3, "created_at")
	if got != "date(created_at)" {
		t.Errorf("sqlite: got %q", got)
	}
	got = DateOf(PGX, "created_at")
	if got != "(created_at)::date" {
		t.Errorf("pgx: got %q", got)
	}
}

func TestDateText(t *testing.T) {
	if got := DateText(SQLite3, "date"); got != "date(date)" {
		t.Errorf("sqlite: got %q", got)
	}
	if got := DateText(PGX, "date"); got != "to_char(date, 'YYYY-MM-DD')" {
		t.Errorf("pgx: got %q", got)
	}
}

func TestDateTimeOf(t *testing.T) {
	got := DateTimeOf(SQLite3, "activation.value")
	if got != "datetime(activation.value)" {
		t.Errorf("sqlite: got %q", got)
	}
	got = DateTimeOf(PGX, "activation.value")
	if got != "(activation.value)::timestamptz" {
		t.Errorf("pgx: got %q", got)
	}
}

func TestNullableTimestamp(t *testing.T) {
	if got := NullableTimestamp(SQLite3, "?"); got != "?" {
		t.Errorf("sqlite: got %q", got)
	}
	if got := NullableTimestamp(PGX, "?"); got != "(?)::timestamptz" {
		t.Errorf("pgx: got %q", got)
	}
}

func TestNaiveUTCTimestampOf(t *testing.T) {
	got := NaiveUTCTimestampOf(SQLite3, "ts.started_at")
	if got != "datetime(ts.started_at)" {
		t.Errorf("sqlite: got %q", got)
	}
	got = NaiveUTCTimestampOf(PGX, "ts.started_at")
	if got != "(ts.started_at AT TIME ZONE 'UTC')" {
		t.Errorf("pgx: got %q", got)
	}
}

func TestSecondPrecisionText(t *testing.T) {
	got := SecondPrecisionText(SQLite3, "MAX(c.updated_at)")
	if got != "strftime('%Y-%m-%d %H:%M:%S', MAX(c.updated_at))" {
		t.Errorf("sqlite: got %q", got)
	}
	got = SecondPrecisionText(PGX, "MAX(c.updated_at)")
	if got != "to_char(MAX(c.updated_at), 'YYYY-MM-DD HH24:MI:SS')" {
		t.Errorf("pgx: got %q", got)
	}
}

func TestNow(t *testing.T) {
	if Now(SQLite3) != "datetime('now')" {
		t.Errorf("sqlite: got %q", Now(SQLite3))
	}
	if Now(PGX) != "NOW()" {
		t.Errorf("pgx: got %q", Now(PGX))
	}
}

func TestNowMinusHours(t *testing.T) {
	got := NowMinusHours(SQLite3, "ws.hours")
	if got != "datetime('now', '-' || ws.hours || ' hours')" {
		t.Errorf("sqlite: got %q", got)
	}
	got = NowMinusHours(PGX, "ws.hours")
	if got != "NOW() - (ws.hours || ' hours')::interval" {
		t.Errorf("pgx: got %q", got)
	}
}

func TestGreatestTimestamp(t *testing.T) {
	got := GreatestTimestamp(SQLite3, "t.updated_at", "MAX(ts.updated_at)")
	if got != "max(t.updated_at, MAX(ts.updated_at))" {
		t.Errorf("sqlite: got %q", got)
	}
	got = GreatestTimestamp(PGX, "t.updated_at", "MAX(ts.updated_at)")
	if got != "GREATEST(t.updated_at, MAX(ts.updated_at))" {
		t.Errorf("pgx: got %q", got)
	}
}

func TestCurrentDate(t *testing.T) {
	if CurrentDate(SQLite3) != "date('now')" {
		t.Errorf("sqlite: got %q", CurrentDate(SQLite3))
	}
	if CurrentDate(PGX) != "(CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date" {
		t.Errorf("pgx: got %q", CurrentDate(PGX))
	}
}

func TestDateNowMinusDays(t *testing.T) {
	got := DateNowMinusDays(SQLite3, "?")
	if got != "date('now', '-' || ? || ' days')" {
		t.Errorf("sqlite: got %q", got)
	}
	got = DateNowMinusDays(PGX, "?")
	if got != "(CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date - (?::int)" {
		t.Errorf("pgx: got %q", got)
	}
}

func TestDatePlusOneDay(t *testing.T) {
	got := DatePlusOneDay(SQLite3, "date")
	if got != "date(date, '+1 day')" {
		t.Errorf("sqlite: got %q", got)
	}
	got = DatePlusOneDay(PGX, "date")
	if got != "(date)::date + 1" {
		t.Errorf("pgx: got %q", got)
	}
}

func TestLike(t *testing.T) {
	if Like(SQLite3) != "LIKE" {
		t.Errorf("sqlite: got %q", Like(SQLite3))
	}
	if Like(PGX) != "ILIKE" {
		t.Errorf("pgx: got %q", Like(PGX))
	}
}

func TestInsertReturningID_SQLite(t *testing.T) {
	tmpDir := t.TempDir()
	rawDB, err := db.OpenSQLite(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	sqlxDB := sqlx.NewDb(rawDB, SQLite3)
	t.Cleanup(func() { _ = sqlxDB.Close() })

	_, err = sqlxDB.Exec(`CREATE TABLE test_insert (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`)
	if err != nil {
		t.Fatalf("create table: %v", err)
	}

	id, err := InsertReturningID(context.Background(), sqlxDB, `INSERT INTO test_insert (name) VALUES (?)`, "hello")
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if id != 1 {
		t.Errorf("expected id 1, got %d", id)
	}

	id, err = InsertReturningID(context.Background(), sqlxDB, `INSERT INTO test_insert (name) VALUES (?)`, "world")
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if id != 2 {
		t.Errorf("expected id 2, got %d", id)
	}
}
