package sqlite

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

const shellPackCrashHelperEnv = "KANDEV_TEST_SHELL_PACK_CRASH"

type shellPackFixture struct {
	t        *testing.T
	repo     *Repository
	conn     *sqlx.DB
	now      time.Time
	activity time.Time
	taskID   string
	session  string
	turn     string
}

func newShellPackFixture(t *testing.T) *shellPackFixture {
	t.Helper()
	repo, conn := openDetailPackRepo(t, filepath.Join(t.TempDir(), "shell-pack.db"))
	t.Cleanup(func() { _ = conn.Close() })
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	activity := now.AddDate(0, 0, -30)
	f := &shellPackFixture{
		t: t, repo: repo, conn: conn, now: now, activity: activity,
		taskID: "task-shell-pack", session: "session-shell-pack", turn: "turn-shell-pack",
	}
	seedForMsgTest(t, repo, f.taskID, f.session, f.turn)
	f.age(f.taskID, f.session, f.turn, activity)
	return f
}

func (f *shellPackFixture) age(taskID, sessionID, turnID string, activity time.Time) {
	for _, statement := range []struct {
		query string
		args  []any
	}{
		{`UPDATE tasks SET state = 'COMPLETED', archived_at = NULL, created_at = ?, updated_at = ? WHERE id = ?`,
			[]any{activity, activity, taskID}},
		{`UPDATE task_sessions SET state = 'COMPLETED', started_at = ?, completed_at = ?, updated_at = ? WHERE id = ?`,
			[]any{activity, activity, activity, sessionID}},
		{`UPDATE task_session_turns SET started_at = ?, completed_at = ?, created_at = ?, updated_at = ? WHERE id = ?`,
			[]any{activity, activity, activity, activity, turnID}},
	} {
		if _, err := f.repo.db.ExecContext(context.Background(), f.repo.db.Rebind(statement.query), statement.args...); err != nil {
			f.t.Fatalf("age shell packing task: %v", err)
		}
	}
}

func (f *shellPackFixture) insertRawMessage(id, metadata string, createdAt, updatedAt time.Time) {
	if _, err := f.repo.db.ExecContext(context.Background(), f.repo.db.Rebind(`
		INSERT INTO task_session_messages
			(id, task_session_id, task_id, turn_id, author_type, author_id, content, requests_input, type,
			 metadata, created_at, updated_at, prompt_seq, payload_digest, payload_size)
		VALUES (?, ?, ?, ?, 'agent', '', ?, 0, 'tool_execute', ?, ?, ?, 0, '', 0)`),
		id, f.session, f.taskID, f.turn, "command-"+id, metadata, createdAt, updatedAt); err != nil {
		f.t.Fatalf("insert message %s: %v", id, err)
	}
}

func shellInlineMetadata(stdout, stderr string, exitCode *int, truncated bool, status string) map[string]any {
	output := map[string]any{"stdout": stdout, "stderr": stderr, "truncated": truncated}
	if exitCode != nil {
		output["exit_code"] = *exitCode
	}
	return map[string]any{
		"tool_call_id": "tool-inline",
		"title":        "command",
		"status":       status,
		"normalized": map[string]any{
			"kind":       "shell_exec",
			"shell_exec": map[string]any{"command": "run", "output": output},
		},
	}
}

func shellSnapshot(stdout, stderr string, exitCode *int, truncated bool) models.ShellExecOutputSnapshot {
	return models.ShellExecOutputSnapshot{Stdout: stdout, Stderr: stderr, ExitCode: exitCode, Truncated: truncated}
}

func (f *shellPackFixture) insertInline(id string, metadata map[string]any, createdAt time.Time) {
	raw, err := json.Marshal(metadata)
	if err != nil {
		f.t.Fatalf("marshal inline metadata: %v", err)
	}
	f.insertRawMessage(id, string(raw), createdAt, createdAt)
}

func (f *shellPackFixture) insertIncremental(
	id, stdout, stderr string,
	exitCode *int,
	truncated bool,
	status string,
	createdAt time.Time,
) string {
	output := streams.ShellExecOutput{Stdout: stdout, Stderr: stderr, ExitCode: exitCode, Truncated: truncated}
	patch, err := streams.EncodeShellOutputPatch(nil, output, "epoch-"+id, true)
	if err != nil {
		f.t.Fatalf("encode shell patch: %v", err)
	}
	header, err := shellOutputHeader(patch, output)
	if err != nil {
		f.t.Fatalf("shell header: %v", err)
	}
	full := map[string]any{
		"tool_call_id": "tool-" + id,
		"title":        "command",
		"status":       status,
		"normalized": map[string]any{
			"kind": "shell_exec",
			"shell_exec": map[string]any{"command": "run", "output": map[string]any{
				"stdout": stdout, "stderr": stderr, "truncated": truncated, "exit_code": exitCodeValue(exitCode),
			}},
		},
	}
	projected := models.ProjectMessageMetadata(full)
	projected[models.ShellOutputStorageKey] = 1
	raw, err := json.Marshal(projected)
	if err != nil {
		f.t.Fatalf("marshal incremental metadata: %v", err)
	}
	f.insertRawMessage(id, string(raw), createdAt, createdAt)
	ctx := context.Background()
	if _, err := f.repo.db.ExecContext(ctx, f.repo.db.Rebind(`
		INSERT INTO task_message_shell_output
			(message_id, identity, header, stdout_start, stdout_end, stderr_start, stderr_end, last_sequence)
		VALUES (?, ?, ?, 0, ?, 0, ?, 1)`),
		id, `["stream","sub","tool","",0]`, header, len(stdout), len(stderr)); err != nil {
		f.t.Fatalf("insert shell head: %v", err)
	}
	f.insertChunks(id, "stdout", stdout)
	f.insertChunks(id, "stderr", stderr)
	return string(raw)
}

func exitCodeValue(exitCode *int) any {
	if exitCode == nil {
		return nil
	}
	return *exitCode
}

func (f *shellPackFixture) insertChunks(messageID, field, content string) {
	for ordinal, offset := 0, 0; offset < len(content); ordinal, offset = ordinal+1, offset+shellOutputChunkBytes {
		end := min(offset+shellOutputChunkBytes, len(content))
		if _, err := f.repo.db.ExecContext(context.Background(), f.repo.db.Rebind(`
			INSERT INTO task_message_shell_output_chunks(message_id, field, ordinal, content) VALUES (?, ?, ?, ?)`),
			messageID, field, ordinal, []byte(content[offset:end])); err != nil {
			f.t.Fatalf("insert shell chunk: %v", err)
		}
	}
}

func (f *shellPackFixture) runUntilIdle() models.DetailPackingBatchResult {
	var last models.DetailPackingBatchResult
	for attempt := 0; attempt < 30; attempt++ {
		result, err := f.repo.RunDetailPackingBatch(context.Background(), models.DetailPackingBatchOptions{Now: f.now})
		if err != nil {
			f.t.Fatalf("run detail packing: %v", err)
		}
		last = result
		if !result.Continuation {
			break
		}
	}
	return last
}

func (f *shellPackFixture) messageRow(id string) (string, string, int64, time.Time) {
	var metadata, digest string
	var size int64
	var updated time.Time
	if err := f.repo.db.QueryRow(f.repo.db.Rebind(`
		SELECT metadata, COALESCE(payload_digest,''), COALESCE(payload_size,0), updated_at
		FROM task_session_messages WHERE id = ?`), id).Scan(&metadata, &digest, &size, &updated); err != nil {
		f.t.Fatalf("read message %s: %v", id, err)
	}
	return metadata, digest, size, updated
}

func (f *shellPackFixture) count(query string, args ...any) int {
	var n int
	if err := f.repo.db.Get(&n, f.repo.db.Rebind(query), args...); err != nil {
		f.t.Fatalf("count query %q: %v", query, err)
	}
	return n
}

func (f *shellPackFixture) assertReadable(id string, want models.ShellExecOutputSnapshot) {
	message, err := f.repo.GetMessage(context.Background(), id)
	if err != nil {
		f.t.Fatalf("GetMessage(%s): %v", id, err)
	}
	if err := f.repo.RehydrateMessagePayload(context.Background(), message); err != nil {
		f.t.Fatalf("RehydrateMessagePayload(%s): %v", id, err)
	}
	got, ok := models.ExtractShellExecOutput(message.Metadata)
	if !ok || !shellSnapshotEqual(got, want) {
		f.t.Fatalf("shell output %s = (%+v,%v), want %+v", id, got, ok, want)
	}
}

func shellSnapshotEqual(a, b models.ShellExecOutputSnapshot) bool {
	if a.Stdout != b.Stdout || a.Stderr != b.Stderr || a.Truncated != b.Truncated {
		return false
	}
	if a.ExitCode == nil || b.ExitCode == nil {
		return a.ExitCode == nil && b.ExitCode == nil
	}
	return *a.ExitCode == *b.ExitCode
}

func TestDetailPackingShellContent(t *testing.T) {
	f := newShellPackFixture(t)
	ctx := context.Background()
	exitSeven, exitThree := 7, 3
	smallStdout := strings.Repeat("s", largeMessagePayloadThresholdBytes)
	inlineStdout := strings.Repeat("aé🙂", 1400)
	inlineStderr := "inline-error"
	incStdout := strings.Repeat("incrément-✓-", 500)
	incStderr := "chunk-warn"
	sharedStdout := strings.Repeat("shared-output-", 500)

	f.insertInline("msg-inline-small", shellInlineMetadata(smallStdout, "", nil, false, "complete"), f.activity)
	f.insertInline("msg-inline-large", shellInlineMetadata(inlineStdout, inlineStderr, &exitSeven, true, "complete"), f.activity.Add(time.Second))
	f.insertIncremental("msg-inc-large", incStdout, incStderr, &exitThree, true, "complete", f.activity.Add(2*time.Second))
	f.insertInline("msg-shared-a", shellInlineMetadata(sharedStdout, "", nil, false, "complete"), f.activity.Add(3*time.Second))
	f.insertInline("msg-shared-b", shellInlineMetadata(sharedStdout, "", nil, false, "complete"), f.activity.Add(4*time.Second))
	f.insertInline("msg-removed", map[string]any{
		"tool_call_id": "tool-removed", "status": "complete",
		"normalized": map[string]any{"kind": "shell_exec", "shell_exec": map[string]any{
			"output": map[string]any{"stdout": inlineStdout, "stderr": ""},
		}},
		"payload_retention": map[string]any{"version": 1, "removed_at": "2026-01-01T00:00:00Z"},
	}, f.activity.Add(5*time.Second))
	f.insertIncremental("msg-nonterminal", incStdout, "", nil, false, "running", f.activity.Add(6*time.Second))
	f.insertIncremental("msg-baseline", incStdout, "", nil, false, "complete", f.activity.Add(7*time.Second))
	f.insertIncremental("msg-inc-small", "tiny chunk output", "", nil, false, "complete", f.activity.Add(8*time.Second))
	f.insertIncremental("msg-bad-header", incStdout, "", nil, false, "complete", f.activity.Add(9*time.Second))
	if _, err := f.conn.Exec(f.conn.Rebind(`
		UPDATE task_message_shell_output_chunks SET content = ? WHERE message_id = ? AND field = 'stdout' AND ordinal = 0`),
		[]byte(strings.Repeat("z", len(incStdout))[:shellOutputChunkBytes]), "msg-baseline"); err != nil {
		t.Fatalf("corrupt baseline chunk: %v", err)
	}
	if _, err := f.conn.Exec(f.conn.Rebind(`
		UPDATE task_message_shell_output SET header = '{bad' WHERE message_id = ?`), "msg-bad-header"); err != nil {
		t.Fatalf("corrupt shell header: %v", err)
	}

	beforeList, err := f.repo.ListMessages(ctx, f.session)
	if err != nil {
		t.Fatalf("ListMessages before: %v", err)
	}
	beforeTimes := map[string]time.Time{}
	for _, message := range beforeList {
		beforeTimes[message.ID] = message.UpdatedAt
	}
	staleInline, err := f.repo.GetMessage(ctx, "msg-inline-large")
	if err != nil {
		t.Fatalf("stale inline: %v", err)
	}
	staleIncremental, err := f.repo.GetMessage(ctx, "msg-inc-large")
	if err != nil {
		t.Fatalf("stale incremental: %v", err)
	}
	beforeRevision, err := f.repo.ReadConversationRevision(ctx, f.session)
	if err != nil {
		t.Fatalf("revision before: %v", err)
	}

	result := f.runUntilIdle()
	if result.RowsPacked != 4 || result.RowsSkipped != 2 || result.SessionsCompleted != 1 || result.Continuation {
		t.Fatalf("pack result = %+v, want 4 packed, 2 skipped, session completed", result)
	}
	if f.count(`SELECT COUNT(1) FROM task_message_payloads`) != 3 {
		t.Fatalf("payload rows = %d, want 3 distinct shared outputs", f.count(`SELECT COUNT(1) FROM task_message_payloads`))
	}
	if f.count(`SELECT COUNT(1) FROM task_message_shell_output WHERE message_id IN ('msg-inc-large','msg-baseline','msg-bad-header')`) != 2 {
		t.Fatal("converted incremental head remained or skipped heads removed")
	}
	if f.count(`SELECT COUNT(1) FROM task_message_shell_output_chunks WHERE message_id IN ('msg-inc-large')`) != 0 {
		t.Fatal("converted incremental chunks remained")
	}
	for _, id := range []string{"msg-nonterminal", "msg-baseline", "msg-bad-header", "msg-inc-small"} {
		if f.count(`SELECT COUNT(1) FROM task_message_shell_output WHERE message_id = ?`, id) != 1 {
			t.Fatalf("skipped incremental head %s missing", id)
		}
	}
	for _, id := range []string{"msg-inline-small", "msg-removed", "msg-nonterminal", "msg-baseline", "msg-bad-header", "msg-inc-small"} {
		_, digest, size, updated := f.messageRow(id)
		if digest != "" || size != 0 {
			t.Fatalf("skipped message %s gained payload %q/%d", id, digest, size)
		}
		if !updated.Equal(beforeTimes[id]) {
			t.Fatalf("skipped message %s updated_at changed: %v -> %v", id, beforeTimes[id], updated)
		}
	}
	largeMetadata, largeDigest, largeSize, largeUpdated := f.messageRow("msg-inline-large")
	if largeDigest == "" || largeSize <= 0 || !largeUpdated.Equal(beforeTimes["msg-inline-large"]) {
		t.Fatalf("converted inline metadata/digest/size/updated = %q/%d/%v", largeDigest, largeSize, largeUpdated)
	}
	projectedInline := models.ProjectMessageMetadata(shellInlineMetadata(inlineStdout, inlineStderr, &exitSeven, true, "complete"))
	assertMetadataJSONEqual(t, "inline projected", largeMetadata, projectedInline)
	incMetadata, incDigest, _, incUpdated := f.messageRow("msg-inc-large")
	if incDigest == "" || !incUpdated.Equal(beforeTimes["msg-inc-large"]) || strings.Contains(incMetadata, models.ShellOutputStorageKey) {
		t.Fatalf("converted incremental metadata unexpected: %q", incMetadata)
	}
	sharedA, digestA, _, _ := f.messageRow("msg-shared-a")
	sharedB, digestB, _, _ := f.messageRow("msg-shared-b")
	if digestA != digestB || digestA == "" || sharedA != sharedB {
		t.Fatalf("shared payload digests/metadata differ: %q/%q", digestA, digestB)
	}
	f.assertReadable("msg-inline-large", shellSnapshot(inlineStdout, inlineStderr, &exitSeven, true))
	f.assertReadable("msg-inc-large", shellSnapshot(incStdout, incStderr, &exitThree, true))
	f.assertReadable("msg-shared-a", shellSnapshot(sharedStdout, "", nil, false))
	f.assertReadable("msg-inline-small", shellSnapshot(smallStdout, "", nil, false))
	byTool, err := f.repo.GetMessageByToolCallID(ctx, f.session, "tool-msg-inc-large")
	if err != nil {
		t.Fatalf("GetMessageByToolCallID: %v", err)
	}
	if err := f.repo.RehydrateMessagePayload(ctx, byTool); err != nil {
		t.Fatalf("rehydrate by tool call: %v", err)
	}
	if output, ok := models.ExtractShellExecOutput(byTool.Metadata); !ok || !shellSnapshotEqual(output, shellSnapshot(incStdout, incStderr, &exitThree, true)) {
		t.Fatalf("agent tool-call read output = %+v", output)
	}

	afterList, err := f.repo.ListMessages(ctx, f.session)
	if err != nil {
		t.Fatalf("ListMessages after: %v", err)
	}
	if len(afterList) != len(beforeList) {
		t.Fatalf("message count changed %d -> %d", len(beforeList), len(afterList))
	}
	for index, before := range beforeList {
		after := afterList[index]
		if after.ID != before.ID || !after.CreatedAt.Equal(before.CreatedAt) || !after.UpdatedAt.Equal(before.UpdatedAt) || after.Content != before.Content {
			t.Fatalf("message order/timestamps changed at %d", index)
		}
	}
	page, err := f.repo.ReadConversationMessagesPage(ctx, models.ConversationMessagePageRequest{SessionID: f.session, Limit: 50})
	if err != nil {
		t.Fatalf("ReadConversationMessagesPage: %v", err)
	}
	if page.Revision <= beforeRevision.Revision || len(page.Messages) != len(beforeList) {
		t.Fatalf("conversation page revision/rows = %d/%d", page.Revision, len(page.Messages))
	}
	for index, message := range page.Messages {
		if message.ID != beforeList[index].ID || !message.UpdatedAt.Equal(beforeTimes[message.ID]) {
			t.Fatalf("conversation read changed identity/timestamps for %s", message.ID)
		}
	}
	if _, ok := models.ExtractShellExecOutput(page.Messages[1].Metadata); ok {
		t.Fatal("conversation read returned inline output for converted message")
	}

	staleInline.Content = "late inline update"
	staleInline.Metadata["status"] = "complete"
	if err := f.repo.UpdateMessage(ctx, staleInline); err != nil {
		t.Fatalf("UpdateMessage stale inline: %v", err)
	}
	storedInline, storedDigest, _, _ := f.messageRow("msg-inline-large")
	if storedDigest != largeDigest || strings.Contains(storedInline, inlineStdout) {
		t.Fatalf("late inline update restored or lost output: digest=%q metadata=%q", storedDigest, storedInline)
	}
	staleIncremental.Content = "late incremental update"
	if _, err := f.repo.UpdateMessageWithConversationReceipt(ctx, staleIncremental); err != nil {
		t.Fatalf("UpdateMessageWithConversationReceipt stale incremental: %v", err)
	}
	storedInc, storedIncDigest, _, _ := f.messageRow("msg-inc-large")
	if storedIncDigest != incDigest || strings.Contains(storedInc, models.ShellOutputStorageKey) {
		t.Fatalf("late incremental update restored storage or lost digest: %q", storedInc)
	}
	if f.count(`SELECT COUNT(1) FROM task_message_shell_output_chunks WHERE message_id = 'msg-inc-large'`) != 0 {
		t.Fatal("late incremental update recreated chunks")
	}
	if f.count(`SELECT COUNT(1) FROM task_message_payloads`) != 3 {
		t.Fatal("late updates duplicated payload rows")
	}
	f.assertReadable("msg-inline-large", shellSnapshot(inlineStdout, inlineStderr, &exitSeven, true))
	f.assertReadable("msg-inc-large", shellSnapshot(incStdout, incStderr, &exitThree, true))
	recordCount := f.count(`SELECT COUNT(1) FROM task_session_detail_packs WHERE session_id = ?`, f.session)
	if recordCount != 1 {
		t.Fatalf("detail pack records = %d, want 1", recordCount)
	}
	again := f.runUntilIdle()
	if again.Candidates != 0 || again.RowsPacked != 0 || again.RowsSkipped != 0 || again.Continuation {
		t.Fatalf("idle shell packing pass = %+v, want no work", again)
	}
}

func assertMetadataJSONEqual(t *testing.T, label, got string, want map[string]any) {
	t.Helper()
	var gotMap, wantMap map[string]any
	if err := json.Unmarshal([]byte(got), &gotMap); err != nil {
		t.Fatalf("%s metadata invalid JSON: %v", label, err)
	}
	encoded, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, &wantMap); err != nil {
		t.Fatal(err)
	}
	gotEncoded, _ := json.Marshal(gotMap)
	wantEncoded, _ := json.Marshal(wantMap)
	if !bytes.Equal(gotEncoded, wantEncoded) {
		t.Fatalf("%s metadata = %s, want %s", label, gotEncoded, wantEncoded)
	}
}

func TestDetailPackingShellCrash(t *testing.T) {
	fixedNow := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	if os.Getenv(shellPackCrashHelperEnv) == "1" {
		runShellPackCrashHelper(t, fixedNow)
		return
	}
	path := filepath.Join(t.TempDir(), "shell-crash.db")
	repo, conn := openDetailPackRepo(t, path)
	seedForMsgTest(t, repo, "task-shell-crash", "session-shell-crash", "turn-shell-crash")
	activity := fixedNow.AddDate(0, 0, -30)
	update := func(query string, args ...any) {
		if _, err := repo.db.Exec(repo.db.Rebind(query), args...); err != nil {
			t.Fatalf("seed query: %v", err)
		}
	}
	update(`UPDATE tasks SET state='COMPLETED', created_at=?, updated_at=? WHERE id=?`, activity, activity, "task-shell-crash")
	update(`UPDATE task_sessions SET state='COMPLETED', started_at=?, completed_at=?, updated_at=? WHERE id=?`, activity, activity, activity, "session-shell-crash")
	update(`UPDATE task_session_turns SET started_at=?, completed_at=?, created_at=?, updated_at=? WHERE id=?`, activity, activity, activity, activity, "turn-shell-crash")
	f := &shellPackFixture{t: t, repo: repo, conn: conn, now: fixedNow, activity: activity, taskID: "task-shell-crash", session: "session-shell-crash", turn: "turn-shell-crash"}
	exitFive := 5
	incStdout := strings.Repeat("crash-chunk-", 600)
	inlineStdout := strings.Repeat("crash-inline-", 500)
	f.insertIncremental("shell-crash-inc", incStdout, "crash-err", &exitFive, true, "complete", activity)
	f.insertInline("shell-crash-inline", shellInlineMetadata(inlineStdout, "", nil, false, "complete"), activity.Add(time.Second))
	if err := conn.Close(); err != nil {
		t.Fatalf("close seeded db: %v", err)
	}

	runShellPackCrashSubprocess(t, path, "before_commit")
	repo, conn = reopenDetailPackRepo(t, path)
	f = &shellPackFixture{repo: repo, conn: conn, now: fixedNow, activity: activity, taskID: "task-shell-crash", session: "session-shell-crash", turn: "turn-shell-crash"}
	if _, digest, _, _ := f.messageRow("shell-crash-inc"); digest != "" {
		t.Fatal("before_commit crash left a payload reference")
	}
	if f.count(`SELECT COUNT(1) FROM task_message_payloads`) != 0 ||
		f.count(`SELECT COUNT(1) FROM task_message_shell_output_chunks WHERE message_id='shell-crash-inc'`) == 0 ||
		f.count(`SELECT COUNT(1) FROM task_session_detail_packs`) != 0 {
		t.Fatal("before_commit crash was not atomic")
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("close rollback db: %v", err)
	}

	runShellPackCrashSubprocess(t, path, "after_commit")
	repo, conn = reopenDetailPackRepo(t, path)
	f = &shellPackFixture{repo: repo, conn: conn, now: fixedNow, activity: activity, taskID: "task-shell-crash", session: "session-shell-crash", turn: "turn-shell-crash"}
	if _, digest, _, _ := f.messageRow("shell-crash-inc"); digest == "" {
		t.Fatal("after_commit crash lost payload reference")
	}
	if f.count(`SELECT COUNT(1) FROM task_message_payloads`) != 1 ||
		f.count(`SELECT COUNT(1) FROM task_message_shell_output WHERE message_id='shell-crash-inc'`) != 0 ||
		f.count(`SELECT COUNT(1) FROM task_session_detail_packs`) != 0 {
		t.Fatal("after_commit crash left partial converted message")
	}
	for attempt := 0; attempt < 10; attempt++ {
		result, err := repo.RunDetailPackingBatch(context.Background(), models.DetailPackingBatchOptions{Now: fixedNow})
		if err != nil {
			t.Fatalf("resume shell packing: %v", err)
		}
		if !result.Continuation && result.SessionsCompleted > 0 {
			break
		}
	}
	if f.count(`SELECT COUNT(1) FROM task_message_shell_output_chunks`) != 0 || f.count(`SELECT COUNT(1) FROM task_message_payloads`) != 2 {
		t.Fatal("resume did not convert both shell messages cleanly")
	}
	if f.count(`SELECT COUNT(1) FROM task_session_detail_packs`) != 1 {
		t.Fatal("resume did not write the session record")
	}
	f.assertReadable("shell-crash-inc", shellSnapshot(incStdout, "crash-err", &exitFive, true))
	f.assertReadable("shell-crash-inline", shellSnapshot(inlineStdout, "", nil, false))
	if err := conn.Close(); err != nil {
		t.Fatalf("close resumed db: %v", err)
	}

	t.Run("concurrent change wins", func(t *testing.T) {
		f := newShellPackFixture(t)
		f.insertIncremental("msg-concurrent", incStdout, "", nil, false, "complete", f.activity)
		changed := false
		f.repo.detailPackAfterMessagePlan = func() {
			if changed {
				return
			}
			changed = true
			metadata, _, _, _ := f.messageRow("msg-concurrent")
			var parsed map[string]any
			_ = json.Unmarshal([]byte(metadata), &parsed)
			parsed["status"] = "running"
			updated, _ := json.Marshal(parsed)
			if _, err := f.conn.Exec(f.conn.Rebind(`UPDATE task_session_messages SET metadata=? WHERE id='msg-concurrent'`), string(updated)); err != nil {
				t.Errorf("concurrent update: %v", err)
			}
		}
		result := f.runUntilIdle()
		if !changed || result.RowsPacked != 0 || result.RowsSkipped != 0 {
			t.Fatalf("concurrent batch = %+v changed=%v", result, changed)
		}
		metadata, digest, _, _ := f.messageRow("msg-concurrent")
		var parsed map[string]any
		if err := json.Unmarshal([]byte(metadata), &parsed); err != nil || parsed["status"] != "running" || digest != "" {
			t.Fatalf("concurrent change did not win: %s digest=%q", metadata, digest)
		}
		if f.count(`SELECT COUNT(1) FROM task_message_payloads`) != 0 ||
			f.count(`SELECT COUNT(1) FROM task_message_shell_output WHERE message_id='msg-concurrent'`) != 1 {
			t.Fatal("concurrent skipped message lost output storage")
		}
		f.assertReadable("msg-concurrent", shellSnapshot(incStdout, "", nil, false))
	})
	t.Run("resumed task wins", func(t *testing.T) {
		f := newShellPackFixture(t)
		f.insertIncremental("msg-resumed", incStdout, "", nil, false, "complete", f.activity)
		resumed := false
		f.repo.detailPackAfterMessagePlan = func() {
			if resumed {
				return
			}
			resumed = true
			if _, err := f.conn.Exec(f.conn.Rebind(`UPDATE tasks SET state='IN_PROGRESS', updated_at=? WHERE id=?`), f.now, f.taskID); err != nil {
				t.Errorf("resume task: %v", err)
			}
			if _, err := f.conn.Exec(f.conn.Rebind(`UPDATE task_sessions SET state='RUNNING', updated_at=? WHERE id=?`), f.now, f.session); err != nil {
				t.Errorf("resume session: %v", err)
			}
		}
		result := f.runUntilIdle()
		if !resumed || result.RowsPacked != 0 || result.SessionsCompleted != 0 {
			t.Fatalf("resumed shell batch = %+v resumed=%v", result, resumed)
		}
		_, digest, _, _ := f.messageRow("msg-resumed")
		if digest != "" || f.count(`SELECT COUNT(1) FROM task_message_payloads`) != 0 ||
			f.count(`SELECT COUNT(1) FROM task_session_detail_packs`) != 0 {
			t.Fatal("resumed task message changed during packing")
		}
		f.assertReadable("msg-resumed", shellSnapshot(incStdout, "", nil, false))
	})
}

func runShellPackCrashHelper(t *testing.T, fixedNow time.Time) {
	t.Helper()
	path := os.Getenv("KANDEV_TEST_SHELL_PACK_PATH")
	target := os.Getenv("KANDEV_TEST_SHELL_PACK_STEP")
	repo, conn := reopenDetailPackRepo(t, path)
	repo.detailPackingFailpoint = func(step string) error {
		if step == target {
			os.Exit(23)
		}
		return nil
	}
	if _, err := repo.RunDetailPackingBatch(context.Background(), models.DetailPackingBatchOptions{
		Now: fixedNow, MaxRows: 1,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "shell pack helper failed: %v\n", err)
		os.Exit(2)
	}
	_ = conn.Close()
	os.Exit(0)
}

func runShellPackCrashSubprocess(t *testing.T, path, step string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestDetailPackingShellCrash$", "-test.count=1")
	cmd.Env = append(os.Environ(),
		shellPackCrashHelperEnv+"=1",
		"KANDEV_TEST_SHELL_PACK_PATH="+path,
		"KANDEV_TEST_SHELL_PACK_STEP="+step,
	)
	output, err := cmd.CombinedOutput()
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 23 {
		t.Fatalf("shell crash helper %s exited with %v, output:\n%s", step, err, output)
	}
}
