package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/statussummary"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
)

// fullScanUnreadState is the reference implementation: it reads every stored
// row after the cursor, applies the full Go predicate, and keeps the newest
// qualifying rank. It shares only the cursor loader and row decoder with the
// production lookup, never the probe or paged-walk decisions.
func fullScanUnreadState(
	t *testing.T,
	repo *Repository,
	db *sqlx.DB,
	sessionIDs []string,
) map[string]statussummary.SessionUnreadState {
	t.Helper()
	cursors, err := repo.loadSessionReadCursors(context.Background(), sessionIDs)
	if err != nil {
		t.Fatalf("load cursors: %v", err)
	}
	nmMsg := dialect.NormalizedMicrosecond(db.DriverName(), "m.created_at")
	expected := make(map[string]statussummary.SessionUnreadState, len(cursors))
	for sessionID, cursor := range cursors {
		query := `
			SELECT m.id, m.author_type, m.type,
			       CASE WHEN m.type = 'status' THEN m.content ELSE '' END,
			       m.metadata, m.created_at, ` + nmMsg + `
			FROM task_session_messages m
			WHERE m.task_session_id = ?
			ORDER BY ` + nmMsg + ` DESC, m.id DESC`
		rows, err := db.Queryx(db.Rebind(query), sessionID)
		if err != nil {
			t.Fatalf("scan session %s: %v", sessionID, err)
		}
		newest := cursor.rank
		for rows.Next() {
			var id, authorType, messageType, content, metadataJSON string
			var rawCreatedAt, key interface{}
			if err := rows.Scan(&id, &authorType, &messageType, &content, &metadataJSON, &rawCreatedAt, &key); err != nil {
				_ = rows.Close()
				t.Fatalf("scan row for %s: %v", sessionID, err)
			}
			row, err := buildUnreadWalkRow(id, authorType, messageType, content, metadataJSON, rawCreatedAt, key)
			if err != nil {
				_ = rows.Close()
				t.Fatalf("decode row for %s: %v", sessionID, err)
			}
			if row.qualifies && row.rank.After(cursor.rank) {
				newest = row.rank
				break
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			t.Fatalf("iterate rows for %s: %v", sessionID, err)
		}
		_ = rows.Close()
		expected[sessionID] = statussummary.SessionUnreadState{Read: cursor.rank, Newest: newest}
	}
	return expected
}

func seedUnreadProbeShapes(t *testing.T, repo *Repository, db *sqlx.DB) []string {
	t.Helper()
	sessionIDs := []string{
		"s-probe-qualifies", "s-probe-cursorless", "s-probe-actions-head",
		"s-probe-hidden-head", "s-probe-deleted-cursor", "s-probe-caught-up",
		"s-probe-hidden-only", "s-probe-own-prompt", "s-probe-empty",
		"s-probe-micro-tie", "s-probe-65-exclusions",
	}
	seed := newUnreadSeed(t, repo, db, "task-unread-probe", sessionIDs...)
	for _, sessionID := range []string{"s-probe-qualifies", "s-probe-actions-head", "s-probe-hidden-head", "s-probe-65-exclusions"} {
		cursorID := sessionID + "-read"
		seed.add(t, sessionID, cursorID, "message", "seen", nil)
		seed.markRead(t, sessionID, cursorID)
	}
	// Newest output qualifies: one probe row resolves it.
	for i := range 100 {
		seed.add(t, "s-probe-qualifies", fmt.Sprintf("q-%03d", i), "message", "reply", nil)
	}
	// Cursorless session with output.
	for i := range 5 {
		seed.add(t, "s-probe-cursorless", fmt.Sprintf("c-%03d", i), "message", "reply", nil)
	}
	// A qualifying row older than many Go-rejected metadata rows.
	seed.add(t, "s-probe-actions-head", "actions-qual", "message", "reply", nil)
	for i := range 65 {
		seed.add(t, "s-probe-actions-head", fmt.Sprintf("actions-%03d", i), "message", "hidden", map[string]interface{}{
			"actions": []interface{}{map[string]interface{}{"type": "ws_request"}},
		})
	}
	// Hidden types are filtered in SQL, so the probe sees the qualifying row.
	seed.add(t, "s-probe-hidden-head", "hidden-head-qual", "message", "reply", nil)
	for i := range 65 {
		seed.add(t, "s-probe-hidden-head", fmt.Sprintf("perm-%03d", i), "permission_request", "", nil)
	}
	// A deleted cursor has no lower bound and the walk must page through
	// rejected candidates before finding output.
	seed.add(t, "s-probe-deleted-cursor", "deleted-read", "message", "seen", nil)
	seed.markRead(t, "s-probe-deleted-cursor", "deleted-read")
	for i := range 70 {
		seed.add(t, "s-probe-deleted-cursor", fmt.Sprintf("del-hidden-%03d", i), "message", "hidden", map[string]interface{}{
			"actions": []interface{}{map[string]interface{}{"type": "ws_request"}},
		})
	}
	seed.add(t, "s-probe-deleted-cursor", "deleted-qual", "message", "reply", nil)
	if _, err := db.Exec(db.Rebind(`DELETE FROM task_session_messages WHERE id = ?`), "deleted-read"); err != nil {
		t.Fatalf("delete cursor message: %v", err)
	}
	// Caught up after the cursor.
	seed.add(t, "s-probe-caught-up", "caught-read", "message", "seen", nil)
	seed.markRead(t, "s-probe-caught-up", "caught-read")
	seed.add(t, "s-probe-caught-up", "caught-tail", "message", "seen", nil)
	seed.markRead(t, "s-probe-caught-up", "caught-tail")
	for i := range 3 {
		seed.add(t, "s-probe-hidden-only", fmt.Sprintf("only-hidden-%03d", i), "permission_request", "", nil)
	}
	seed.addAuthored(t, "s-probe-own-prompt", "own-1", "user", "message", "mine", nil)
	// 65 metadata exclusions after the cursor, then a qualifying row.
	seed.add(t, "s-probe-65-exclusions", "excl-qual", "message", "reply", nil)
	for i := range 65 {
		seed.add(t, "s-probe-65-exclusions", fmt.Sprintf("excl-%03d", i), "message", "hidden", map[string]interface{}{
			"actions": []interface{}{map[string]interface{}{"type": "ws_request"}},
		})
	}

	// Same microsecond: ids decide the order, not raw nanoseconds.
	base := time.Date(2026, 10, 3, 10, 0, 0, 123456100, time.UTC)
	insertMicro := func(id string, authorType, messageType, metadata string, at time.Time) {
		if _, err := db.Exec(db.Rebind(`
			INSERT INTO task_session_messages
				(id, task_session_id, task_id, turn_id, author_type, author_id, content, requests_input, type, metadata, created_at)
			VALUES (?, 's-probe-micro-tie', 'task-unread-probe', 'turn-s-probe-micro-tie', ?, '', 'tie', 0, ?, ?, ?)
		`), id, authorType, messageType, metadata, at); err != nil {
			t.Fatalf("insert micro row %s: %v", id, err)
		}
	}
	insertMicro("tie-0", "agent", "message", "{}", base)
	if err := repo.UpdateTaskSessionLastReadMessageID(context.Background(), "s-probe-micro-tie", "tie-0"); err != nil {
		t.Fatalf("mark micro cursor: %v", err)
	}
	// The newest id at this microsecond is rejected, so resolving tie-a
	// requires the paged fallback strictly below tie-z.
	insertMicro("tie-a", "agent", "message", "{}", base.Add(300*time.Nanosecond))
	insertMicro("tie-z", "agent", "message",
		`{"actions":[{"type":"ws_request"}]}`, base.Add(300*time.Nanosecond))
	return sessionIDs
}

// @covers AC-TASKS-INTERACTION-LATENCY-001.1
func TestListSessionUnreadStateProbeMatchesFullScan(t *testing.T) {
	repo, db := newTaskStatusSummaryTestRepo(t)
	sessionIDs := seedUnreadProbeShapes(t, repo, db)
	requested := append(append([]string{}, sessionIDs...), "s-probe-missing")
	states, trace, err := repo.listSessionUnreadState(context.Background(), requested)
	if err != nil {
		t.Fatalf("list unread: %v", err)
	}
	// A missing session stays absent.
	if _, ok := states["s-probe-missing"]; ok {
		t.Fatal("missing session must be absent")
	}
	expected := fullScanUnreadState(t, repo, db, requested)
	if len(states) != len(expected) {
		t.Fatalf("got %d states, want %d", len(states), len(expected))
	}
	for sessionID, want := range expected {
		if got := states[sessionID]; got != want {
			t.Fatalf("session %s state = %+v, want %+v", sessionID, got, want)
		}
	}
	// Every existing session decodes at most one probe row.
	if trace.TailRows > len(expected) {
		t.Fatalf("tail decoded %d rows for %d sessions, want at most one per session", trace.TailRows, len(expected))
	}
	if trace.WalkQueries == 0 {
		t.Fatal("excluded heads must fall back to the paged walk")
	}
}

// @covers AC-TASKS-INTERACTION-LATENCY-001.1
func TestListSessionUnreadStateProbeResolvesQualifyingHeadsWithoutWalker(t *testing.T) {
	repo, db := newTaskStatusSummaryTestRepo(t)
	ids := make([]string, 0, 20)
	for i := range 20 {
		ids = append(ids, fmt.Sprintf("s-head-%02d", i))
	}
	seed := newUnreadSeed(t, repo, db, "task-unread-heads", ids...)
	for _, sessionID := range ids {
		for j := range 100 {
			seed.add(t, sessionID, fmt.Sprintf("%s-msg-%03d", sessionID, j), "message", "reply", nil)
		}
	}
	states, trace, err := repo.listSessionUnreadState(context.Background(), ids)
	if err != nil {
		t.Fatalf("list unread: %v", err)
	}
	if len(states) != len(ids) {
		t.Fatalf("got %d states, want %d", len(states), len(ids))
	}
	if trace.TailRows != len(ids) {
		t.Fatalf("tail decoded %d rows, want one per session (%d)", trace.TailRows, len(ids))
	}
	if trace.WalkQueries != 0 || trace.WalkRows != 0 {
		t.Fatalf("qualifying heads walked %d queries / %d rows, want none", trace.WalkQueries, trace.WalkRows)
	}
}

// @covers AC-TASKS-INTERACTION-LATENCY-001.1
func TestListSessionUnreadStateProbeExcludedHeadsResumeBelowTheCandidate(t *testing.T) {
	repo, db := newTaskStatusSummaryTestRepo(t)
	ids := []string{"s-excluded-metadata", "s-excluded-deleted", "s-excluded-empty"}
	seed := newUnreadSeed(t, repo, db, "task-unread-excluded", ids...)

	seed.add(t, "s-excluded-metadata", "meta-read", "message", "seen", nil)
	seed.markRead(t, "s-excluded-metadata", "meta-read")
	seed.add(t, "s-excluded-metadata", "meta-qual", "message", "reply", nil)
	for i := range 65 {
		seed.add(t, "s-excluded-metadata", fmt.Sprintf("meta-%03d", i), "message", "hidden", map[string]interface{}{
			"actions": []interface{}{map[string]interface{}{"type": "ws_request"}},
		})
	}

	seed.add(t, "s-excluded-deleted", "deleted-read", "message", "seen", nil)
	seed.markRead(t, "s-excluded-deleted", "deleted-read")
	seed.add(t, "s-excluded-deleted", "deleted-qual", "message", "reply", nil)
	for i := range 65 {
		seed.add(t, "s-excluded-deleted", fmt.Sprintf("deleted-%03d", i), "message", "hidden", map[string]interface{}{
			"actions": []interface{}{map[string]interface{}{"type": "ws_request"}},
		})
	}
	if _, err := db.Exec(db.Rebind(`DELETE FROM task_session_messages WHERE id = ?`), "deleted-read"); err != nil {
		t.Fatalf("delete cursor: %v", err)
	}

	states, trace, err := repo.listSessionUnreadState(context.Background(), ids)
	if err != nil {
		t.Fatalf("list unread: %v", err)
	}
	expected := fullScanUnreadState(t, repo, db, ids)
	for sessionID, want := range expected {
		if got := states[sessionID]; got != want {
			t.Fatalf("session %s state = %+v, want %+v", sessionID, got, want)
		}
	}
	if trace.TailRows != 2 {
		t.Fatalf("tail decoded %d rows, want one probe row for each session with a candidate", trace.TailRows)
	}
	if trace.WalkQueries < 2 {
		t.Fatalf("walk queries = %d, want resumption pages for both excluded sessions", trace.WalkQueries)
	}
	if got := states["s-excluded-metadata"].Newest.ID; got != "meta-qual" {
		t.Fatalf("metadata-excluded newest = %q, want meta-qual", got)
	}
	if got := states["s-excluded-deleted"].Newest.ID; got != "deleted-qual" {
		t.Fatalf("deleted-cursor newest = %q, want deleted-qual", got)
	}
	if got, ok := states["s-excluded-empty"]; !ok || got.Unread() {
		t.Fatalf("empty session state = %+v (present %v), want present and read", got, ok)
	}
}

// @covers AC-TASKS-INTERACTION-LATENCY-001.1
func TestListSessionUnreadStateProbeSameMicrosecondResumesByID(t *testing.T) {
	repo, db := newTaskStatusSummaryTestRepo(t)
	seedUnreadProbeShapes(t, repo, db)
	states, trace, err := repo.listSessionUnreadState(context.Background(), []string{"s-probe-micro-tie"})
	if err != nil {
		t.Fatalf("list unread: %v", err)
	}
	// tie-a and tie-z share a microsecond. tie-z has the larger id and is
	// rejected, so the fallback must resume by id and return tie-a.
	if got := states["s-probe-micro-tie"].Newest.ID; got != "tie-a" {
		t.Fatalf("same-microsecond newest = %q, want tie-a", got)
	}
	if trace.WalkQueries == 0 {
		t.Fatal("same-microsecond rejection did not resume the paged walk")
	}
}

func TestPostgresListSessionUnreadStateProbeMatchesFullScan(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("init postgres schema: %v", err)
	}
	sessionIDs := seedUnreadProbeShapes(t, repo, db)
	states, trace, err := repo.listSessionUnreadState(context.Background(), sessionIDs)
	if err != nil {
		t.Fatalf("list unread: %v", err)
	}
	expected := fullScanUnreadState(t, repo, db, sessionIDs)
	if len(states) != len(expected) {
		t.Fatalf("got %d states, want %d", len(states), len(expected))
	}
	for sessionID, want := range expected {
		if got := states[sessionID]; got != want {
			t.Fatalf("session %s state = %+v, want %+v", sessionID, got, want)
		}
	}
	if trace.TailRows > len(expected) {
		t.Fatalf("tail decoded %d rows for %d sessions", trace.TailRows, len(expected))
	}
}

type unreadBenchFixture struct {
	sessionIDs []string
}

// seedUnreadBenchFixture builds the 64-task, 79-session, 100-message workload
// from the plan. Half the sessions have a cursor before the latest page; the
// other half have never been opened. Every row carries 4 KiB of metadata so a
// wide first read is visible in allocations as well as time.
func seedUnreadBenchFixture(tb testing.TB, repo *Repository, db *sqlx.DB) unreadBenchFixture {
	tb.Helper()
	const (
		taskCount         = 64
		sessionCount      = 79
		messagesPerSess   = 100
		metadataBlobBytes = 4 << 10
	)
	now := time.Now().UTC()
	tx, err := db.Beginx()
	if err != nil {
		tb.Fatalf("begin fixture: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	blob := strings.Repeat("m", metadataBlobBytes)
	metadata, err := json.Marshal(map[string]interface{}{"blob": blob})
	if err != nil {
		tb.Fatalf("encode metadata: %v", err)
	}
	for i := range taskCount {
		if _, err := tx.Exec(db.Rebind(`
			INSERT INTO tasks (id, workspace_id, title, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?)
		`), fmt.Sprintf("bench-task-%02d", i), "bench-ws", "Bench task", now, now); err != nil {
			tb.Fatalf("insert task: %v", err)
		}
	}
	sessionIDs := make([]string, 0, sessionCount)
	for i := range sessionCount {
		sessionID := fmt.Sprintf("bench-sess-%02d", i)
		taskID := fmt.Sprintf("bench-task-%02d", i%taskCount)
		turnID := "bench-turn-" + sessionID
		if _, err := tx.Exec(db.Rebind(`
			INSERT INTO task_sessions
				(id, queue_incarnation_id, task_id, state, is_primary, started_at, updated_at)
			VALUES (?, ?, ?, ?, 0, ?, ?)
		`), sessionID, "bench-inc-"+sessionID, taskID, models.TaskSessionStateWaitingForInput, now, now); err != nil {
			tb.Fatalf("insert session: %v", err)
		}
		if _, err := tx.Exec(db.Rebind(`
			INSERT INTO task_session_turns (id, task_session_id, task_id, started_at, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)
		`), turnID, sessionID, taskID, now, now, now); err != nil {
			tb.Fatalf("insert turn: %v", err)
		}
		base := now.Add(time.Duration(i*messagesPerSess) * time.Second)
		for j := range messagesPerSess {
			if _, err := tx.Exec(db.Rebind(`
				INSERT INTO task_session_messages
					(id, task_session_id, task_id, turn_id, author_type, author_id, content, requests_input, type, metadata, created_at)
				VALUES (?, ?, ?, ?, 'agent', '', 'reply', 0, 'message', ?, ?)
			`), fmt.Sprintf("%s-msg-%03d", sessionID, j), sessionID, taskID, turnID, string(metadata),
				base.Add(time.Duration(j)*time.Second)); err != nil {
				tb.Fatalf("insert message: %v", err)
			}
		}
		sessionIDs = append(sessionIDs, sessionID)
	}
	if err := tx.Commit(); err != nil {
		tb.Fatalf("commit fixture: %v", err)
	}
	// Half the sessions read up to just before the latest 64 rows.
	for i := 0; i < sessionCount/2; i++ {
		sessionID := sessionIDs[i]
		cursorID := fmt.Sprintf("%s-msg-%03d", sessionID, messagesPerSess-unreadWalkPageSize-1)
		if err := repo.UpdateTaskSessionLastReadMessageID(context.Background(), sessionID, cursorID); err != nil {
			tb.Fatalf("mark bench cursor: %v", err)
		}
	}
	return unreadBenchFixture{sessionIDs: sessionIDs}
}

// @covers AC-TASKS-INTERACTION-LATENCY-001.2
func BenchmarkTaskUnreadLookup(b *testing.B) {
	repo, db := newTaskStatusSummaryTestRepo(b)
	fixture := seedUnreadBenchFixture(b, repo, db)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	var trace unreadLookupTrace
	for range b.N {
		states, measured, err := repo.listSessionUnreadState(ctx, fixture.sessionIDs)
		if err != nil {
			b.Fatalf("list unread: %v", err)
		}
		if len(states) != len(fixture.sessionIDs) {
			b.Fatalf("got %d states, want %d", len(states), len(fixture.sessionIDs))
		}
		trace = measured
	}
	b.StopTimer()
	b.ReportMetric(float64(trace.TailQueries), "tail_queries/op")
	b.ReportMetric(float64(trace.TailRows), "tail_rows/op")
	b.ReportMetric(float64(trace.WalkQueries), "walk_queries/op")
	b.ReportMetric(float64(trace.WalkRows), "walk_rows/op")
}

// seedUnreadExcludedBenchFixture builds the same session count with a page of
// Go-rejected metadata rows above the newest qualifying output. It is the
// fallback-risk shape: the probe rejects its one row and the paged walk must
// resume below it for every session.
func seedUnreadExcludedBenchFixture(tb testing.TB, repo *Repository, db *sqlx.DB) unreadBenchFixture {
	tb.Helper()
	const (
		taskCount       = 64
		sessionCount    = 79
		messagesPerSess = 100
	)
	now := time.Now().UTC()
	hiddenMetadata, err := json.Marshal(map[string]interface{}{
		"blob":    strings.Repeat("m", 4<<10),
		"actions": []interface{}{map[string]interface{}{"type": "ws_request"}},
	})
	if err != nil {
		tb.Fatalf("encode metadata: %v", err)
	}
	tx, err := db.Beginx()
	if err != nil {
		tb.Fatalf("begin fixture: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	for i := range taskCount {
		if _, err := tx.Exec(db.Rebind(`
			INSERT INTO tasks (id, workspace_id, title, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?)
		`), fmt.Sprintf("excl-task-%02d", i), "excl-ws", "Bench task", now, now); err != nil {
			tb.Fatalf("insert task: %v", err)
		}
	}
	sessionIDs := make([]string, 0, sessionCount)
	for i := range sessionCount {
		sessionID := fmt.Sprintf("excl-sess-%02d", i)
		taskID := fmt.Sprintf("excl-task-%02d", i%taskCount)
		turnID := "excl-turn-" + sessionID
		if _, err := tx.Exec(db.Rebind(`
			INSERT INTO task_sessions
				(id, queue_incarnation_id, task_id, state, is_primary, started_at, updated_at)
			VALUES (?, ?, ?, ?, 0, ?, ?)
		`), sessionID, "excl-inc-"+sessionID, taskID, models.TaskSessionStateWaitingForInput, now, now); err != nil {
			tb.Fatalf("insert session: %v", err)
		}
		if _, err := tx.Exec(db.Rebind(`
			INSERT INTO task_session_turns (id, task_session_id, task_id, started_at, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)
		`), turnID, sessionID, taskID, now, now, now); err != nil {
			tb.Fatalf("insert turn: %v", err)
		}
		base := now.Add(time.Duration(i*messagesPerSess) * time.Second)
		insert := func(index int, authorType, messageType, metadata string) {
			if _, err := tx.Exec(db.Rebind(`
				INSERT INTO task_session_messages
					(id, task_session_id, task_id, turn_id, author_type, author_id, content, requests_input, type, metadata, created_at)
				VALUES (?, ?, ?, ?, ?, '', 'reply', 0, ?, ?, ?)
			`), fmt.Sprintf("%s-msg-%03d", sessionID, index), sessionID, taskID, turnID, authorType,
				messageType, metadata, base.Add(time.Duration(index)*time.Second)); err != nil {
				tb.Fatalf("insert message: %v", err)
			}
		}
		insert(0, "agent", "message", "{}")
		insert(1, "agent", "message", "{}")
		for index := 2; index < messagesPerSess; index++ {
			insert(index, "agent", "message", string(hiddenMetadata))
		}
		sessionIDs = append(sessionIDs, sessionID)
	}
	if err := tx.Commit(); err != nil {
		tb.Fatalf("commit fixture: %v", err)
	}
	for _, sessionID := range sessionIDs {
		// The cursor sits before the qualifying row at index 1.
		if err := repo.UpdateTaskSessionLastReadMessageID(context.Background(), sessionID, sessionID+"-msg-000"); err != nil {
			tb.Fatalf("mark bench cursor: %v", err)
		}
	}
	return unreadBenchFixture{sessionIDs: sessionIDs}
}

// @covers AC-TASKS-INTERACTION-LATENCY-001.2
func BenchmarkTaskUnreadLookupExcludedHeads(b *testing.B) {
	repo, db := newTaskStatusSummaryTestRepo(b)
	fixture := seedUnreadExcludedBenchFixture(b, repo, db)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	var trace unreadLookupTrace
	for range b.N {
		states, measured, err := repo.listSessionUnreadState(ctx, fixture.sessionIDs)
		if err != nil {
			b.Fatalf("list unread: %v", err)
		}
		if len(states) != len(fixture.sessionIDs) {
			b.Fatalf("got %d states, want %d", len(states), len(fixture.sessionIDs))
		}
		trace = measured
	}
	b.StopTimer()
	b.ReportMetric(float64(trace.TailQueries), "tail_queries/op")
	b.ReportMetric(float64(trace.TailRows), "tail_rows/op")
	b.ReportMetric(float64(trace.WalkQueries), "walk_queries/op")
	b.ReportMetric(float64(trace.WalkRows), "walk_rows/op")
}

// @covers AC-TASKS-INTERACTION-LATENCY-001.2
func BenchmarkTaskListJourney(b *testing.B) {
	repo, db := newTaskStatusSummaryTestRepo(b)
	fixture := seedUnreadBenchFixture(b, repo, db)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		tasks, total, err := repo.ListTasksByWorkspace(
			ctx, "bench-ws", "", "", "", 1, 100, "", false, false, false, false,
		)
		if err != nil {
			b.Fatalf("list tasks: %v", err)
		}
		if total != 64 || len(tasks) != 64 {
			b.Fatalf("listed %d/%d tasks, want 64", len(tasks), total)
		}
		states, err := repo.ListSessionUnreadState(ctx, fixture.sessionIDs)
		if err != nil {
			b.Fatalf("list unread: %v", err)
		}
		if len(states) != len(fixture.sessionIDs) {
			b.Fatalf("got %d states", len(states))
		}
	}
}
