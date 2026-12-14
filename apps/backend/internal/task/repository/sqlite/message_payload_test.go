package sqlite

import (
	"context"
	"strings"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// shellOutputMetadata builds the metadata shape ProjectMessageMetadata/
// ExtractShellExecOutput/RehydrateShellOutput all understand: a
// normalized.shell_exec.output nested map holding stdout/stderr.
func shellOutputMetadata(stdout, stderr string) map[string]interface{} {
	return map[string]interface{}{
		"tool_call_id": "call-1",
		"normalized": map[string]interface{}{
			"shell_exec": map[string]interface{}{
				"command": "echo",
				"output": map[string]interface{}{
					"stdout":    stdout,
					"stderr":    stderr,
					"truncated": false,
				},
			},
		},
	}
}

func newShellMessage(id, sessionID string, stdout, stderr string) *models.Message {
	return &models.Message{
		ID:            id,
		TaskSessionID: sessionID,
		AuthorType:    models.MessageAuthorAgent,
		Type:          models.MessageTypeToolCall,
		Metadata:      shellOutputMetadata(stdout, stderr),
	}
}

// TestCreateMessageLeavesSmallMetadataInline confirms the common case (small
// tool output) is untouched: no externalization, no digest, other metadata
// keys preserved verbatim (message_clarification_response.go and friends
// read several of them via direct SQL json_extract).
func TestCreateMessageLeavesSmallMetadataInline(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedForMsgTest(t, repo, "task-payload-small", "sess-payload-small", "turn-1")

	msg := newShellMessage("msg-small", "sess-payload-small", "ok", "")
	msg.TurnID = "turn-1"
	if err := repo.CreateMessage(ctx, msg); err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}
	if msg.PayloadDigest != "" {
		t.Fatalf("PayloadDigest = %q, want empty for small output", msg.PayloadDigest)
	}

	got, err := repo.GetMessage(ctx, "msg-small")
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	if got.PayloadDigest != "" {
		t.Fatalf("persisted PayloadDigest = %q, want empty", got.PayloadDigest)
	}
	output, ok := models.ExtractShellExecOutput(got.Metadata)
	if !ok || output.Stdout != "ok" {
		t.Fatalf("ExtractShellExecOutput = (%+v, %v), want stdout=ok", output, ok)
	}
	if got.Metadata["tool_call_id"] != "call-1" {
		t.Fatalf("tool_call_id metadata key was lost: %+v", got.Metadata)
	}
}

// TestCreateMessageExternalizesLargeShellOutputAndRehydrates covers the
// write -> project -> lazy-load -> verify round trip end to end.
func TestCreateMessageExternalizesLargeShellOutputAndRehydrates(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedForMsgTest(t, repo, "task-payload-large", "sess-payload-large", "turn-1")

	largeStdout := strings.Repeat("x", largeMessagePayloadThresholdBytes+1)
	msg := newShellMessage("msg-large", "sess-payload-large", largeStdout, "")
	msg.TurnID = "turn-1"
	if err := repo.CreateMessage(ctx, msg); err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}
	if msg.PayloadDigest == "" {
		t.Fatal("PayloadDigest was not set for output over the externalization threshold")
	}

	// GetMessage (the lazy-detail read path) must return the small projected
	// summary, not the full stdout, until explicitly rehydrated.
	got, err := repo.GetMessage(ctx, "msg-large")
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	if got.PayloadDigest != msg.PayloadDigest {
		t.Fatalf("persisted PayloadDigest = %q, want %q", got.PayloadDigest, msg.PayloadDigest)
	}
	normalized, _ := got.Metadata["normalized"].(map[string]interface{})
	shellExec, _ := normalized["shell_exec"].(map[string]interface{})
	if shellExec == nil || shellExec["output"] == nil {
		t.Fatalf("projected metadata missing shell_exec output summary: %+v", got.Metadata)
	}
	if summary, ok := shellExec["output"].(map[string]interface{}); ok {
		if hasOutput, ok := summary["has_output"].(bool); !ok || !hasOutput {
			t.Fatalf("projected summary lost output presence: %+v", summary)
		}
		if stdoutBytes, ok := summary["stdout_bytes"].(float64); !ok || int(stdoutBytes) != len(largeStdout) {
			t.Fatalf("projected summary stdout_bytes = %v, want %d", summary["stdout_bytes"], len(largeStdout))
		}
		if _, hasStdout := summary["stdout"]; hasStdout {
			t.Fatal("projected summary must not include the raw stdout body")
		}
	}

	// Explicit authorized rehydration restores the full output.
	hydrationsBefore := metricMapValue(t, messagePayloadHydrationsTotal, "outcome=success")
	if err := repo.RehydrateMessagePayload(ctx, got); err != nil {
		t.Fatalf("RehydrateMessagePayload: %v", err)
	}
	output, ok := models.ExtractShellExecOutput(got.Metadata)
	if !ok || output.Stdout != largeStdout {
		t.Fatalf("rehydrated stdout length = %d, want %d (ok=%v)", len(output.Stdout), len(largeStdout), ok)
	}
	if delta := metricMapValue(t, messagePayloadHydrationsTotal, "outcome=success") - hydrationsBefore; delta != 1 {
		t.Fatalf("successful hydration metric delta = %d, want 1", delta)
	}
}

func TestUpdateMessagePreservesExternalizedProjectedPayload(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedForMsgTest(t, repo, "task-payload-update", "sess-payload-update", "turn-1")

	largeStdout := strings.Repeat("u", largeMessagePayloadThresholdBytes+1)
	msg := newShellMessage("msg-payload-update", "sess-payload-update", largeStdout, "")
	msg.TurnID = "turn-1"
	if err := repo.CreateMessage(ctx, msg); err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}
	if msg.PayloadDigest == "" {
		t.Fatal("PayloadDigest was not set for large output")
	}

	projected, err := repo.GetMessage(ctx, msg.ID)
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	projected.Content = "metadata-only update"
	projected.Metadata["status"] = "complete"
	if err := repo.UpdateMessage(ctx, projected); err != nil {
		t.Fatalf("UpdateMessage: %v", err)
	}

	got, err := repo.GetMessage(ctx, msg.ID)
	if err != nil {
		t.Fatalf("GetMessage after update: %v", err)
	}
	if got.PayloadDigest != msg.PayloadDigest {
		t.Fatalf("PayloadDigest = %q, want preserved %q", got.PayloadDigest, msg.PayloadDigest)
	}
	if err := repo.RehydrateMessagePayload(ctx, got); err != nil {
		t.Fatalf("RehydrateMessagePayload: %v", err)
	}
	output, ok := models.ExtractShellExecOutput(got.Metadata)
	if !ok || output.Stdout != largeStdout {
		t.Fatalf("rehydrated stdout length = %d, want %d (ok=%v)", len(output.Stdout), len(largeStdout), ok)
	}
}

func TestUpdateMessagePersistsNewExternalizedPayload(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedForMsgTest(t, repo, "task-payload-update-new", "sess-payload-update-new", "turn-1")

	message := newShellMessage("msg-payload-update-new", "sess-payload-update-new", "short", "")
	message.TurnID = "turn-1"
	if err := repo.CreateMessage(ctx, message); err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}

	updated, err := repo.GetMessage(ctx, message.ID)
	if err != nil {
		t.Fatalf("GetMessage before update: %v", err)
	}
	largeStdout := strings.Repeat("n", largeMessagePayloadThresholdBytes+1)
	updated.Metadata = shellOutputMetadata(largeStdout, "")
	updated.Content = "completed"
	if err := repo.UpdateMessage(ctx, updated); err != nil {
		t.Fatalf("UpdateMessage: %v", err)
	}

	got, err := repo.GetMessage(ctx, message.ID)
	if err != nil {
		t.Fatalf("GetMessage after update: %v", err)
	}
	if got.PayloadDigest == "" {
		t.Fatal("PayloadDigest was not persisted for large output added by an update")
	}
	if got.PayloadSize <= 0 {
		t.Fatalf("PayloadSize = %d, want a positive stored payload size", got.PayloadSize)
	}
	if err := repo.RehydrateMessagePayload(ctx, got); err != nil {
		t.Fatalf("RehydrateMessagePayload: %v", err)
	}
	output, ok := models.ExtractShellExecOutput(got.Metadata)
	if !ok || output.Stdout != largeStdout {
		t.Fatalf("rehydrated stdout length = %d, want %d (ok=%v)", len(output.Stdout), len(largeStdout), ok)
	}
}

func TestUpdateMessageReplacesAndClearsExternalizedPayload(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedForMsgTest(t, repo, "task-payload-update-replace", "sess-payload-update-replace", "turn-1")

	firstOutput := strings.Repeat("a", largeMessagePayloadThresholdBytes+1)
	message := newShellMessage("msg-payload-update-replace", "sess-payload-update-replace", firstOutput, "")
	message.TurnID = "turn-1"
	if err := repo.CreateMessage(ctx, message); err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}
	firstDigest := message.PayloadDigest

	updated, err := repo.GetMessage(ctx, message.ID)
	if err != nil {
		t.Fatalf("GetMessage before replacement: %v", err)
	}
	secondOutput := strings.Repeat("b", largeMessagePayloadThresholdBytes+2)
	updated.Metadata = shellOutputMetadata(secondOutput, "")
	if err := repo.UpdateMessage(ctx, updated); err != nil {
		t.Fatalf("UpdateMessage with replacement: %v", err)
	}

	got, err := repo.GetMessage(ctx, message.ID)
	if err != nil {
		t.Fatalf("GetMessage after replacement: %v", err)
	}
	if got.PayloadDigest == "" || got.PayloadDigest == firstDigest {
		t.Fatalf("replacement PayloadDigest = %q, want a new non-empty digest", got.PayloadDigest)
	}
	if err := repo.RehydrateMessagePayload(ctx, got); err != nil {
		t.Fatalf("RehydrateMessagePayload after replacement: %v", err)
	}
	output, ok := models.ExtractShellExecOutput(got.Metadata)
	if !ok || output.Stdout != secondOutput {
		t.Fatalf("replacement stdout length = %d, want %d (ok=%v)", len(output.Stdout), len(secondOutput), ok)
	}

	updated, err = repo.GetMessage(ctx, message.ID)
	if err != nil {
		t.Fatalf("GetMessage before inline transition: %v", err)
	}
	updated.Metadata = shellOutputMetadata("small", "")
	if err := repo.UpdateMessage(ctx, updated); err != nil {
		t.Fatalf("UpdateMessage with inline output: %v", err)
	}

	got, err = repo.GetMessage(ctx, message.ID)
	if err != nil {
		t.Fatalf("GetMessage after inline transition: %v", err)
	}
	if got.PayloadDigest != "" || got.PayloadSize != 0 {
		t.Fatalf("inline transition retained payload reference %q/%d", got.PayloadDigest, got.PayloadSize)
	}
	output, ok = models.ExtractShellExecOutput(got.Metadata)
	if !ok || output.Stdout != "small" {
		t.Fatalf("inline stdout = %q, want small (ok=%v)", output.Stdout, ok)
	}
}

// TestExternalizeMessagePayloadDedupesIdenticalContentAcrossMessages proves
// the content-addressed store never writes the same payload bytes twice:
// two different messages with byte-identical large output share one
// task_message_payloads row.
func TestExternalizeMessagePayloadDedupesIdenticalContentAcrossMessages(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedForMsgTest(t, repo, "task-payload-dedup", "sess-payload-dedup", "turn-1")

	largeStdout := strings.Repeat("y", largeMessagePayloadThresholdBytes+1)
	first := newShellMessage("msg-dedup-1", "sess-payload-dedup", largeStdout, "")
	first.TurnID = "turn-1"
	second := newShellMessage("msg-dedup-2", "sess-payload-dedup", largeStdout, "")
	second.TurnID = "turn-1"

	if err := repo.CreateMessage(ctx, first); err != nil {
		t.Fatalf("CreateMessage(first): %v", err)
	}
	if err := repo.CreateMessage(ctx, second); err != nil {
		t.Fatalf("CreateMessage(second): %v", err)
	}

	if first.PayloadDigest == "" || first.PayloadDigest != second.PayloadDigest {
		t.Fatalf("expected identical payload digests, got %q and %q", first.PayloadDigest, second.PayloadDigest)
	}

	count := countRows(t, repo, `SELECT COUNT(*) FROM task_message_payloads WHERE digest = ?`, first.PayloadDigest)
	if count != 1 {
		t.Fatalf("task_message_payloads rows for shared digest = %d, want 1 (content-addressed dedup)", count)
	}
}

// TestRehydrateMessagePayloadRejectsTamperedContent proves the integrity
// check is enforced: if the stored bytes no longer match the message's
// recorded digest (corruption, or a hostile write to the payload table), the
// rehydration must fail rather than silently return altered content.
func TestRehydrateMessagePayloadRejectsTamperedContent(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedForMsgTest(t, repo, "task-payload-tamper", "sess-payload-tamper", "turn-1")

	largeStdout := strings.Repeat("z", largeMessagePayloadThresholdBytes+1)
	msg := newShellMessage("msg-tamper", "sess-payload-tamper", largeStdout, "")
	msg.TurnID = "turn-1"
	if err := repo.CreateMessage(ctx, msg); err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}

	tampered, err := gzipCompress([]byte(`{"stdout":"not the original content"}`))
	if err != nil {
		t.Fatalf("gzipCompress: %v", err)
	}
	if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(
		`UPDATE task_message_payloads SET compressed_content = ? WHERE digest = ?`),
		tampered, msg.PayloadDigest); err != nil {
		t.Fatalf("tamper with stored payload: %v", err)
	}

	got, err := repo.GetMessage(ctx, "msg-tamper")
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	if err := repo.RehydrateMessagePayload(ctx, got); err == nil {
		t.Fatal("RehydrateMessagePayload accepted tampered content; want an integrity-check error")
	}
}

func TestRehydrateMessagePayloadRejectsOversizedStoredPayload(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedForMsgTest(t, repo, "task-payload-oversized", "sess-payload-oversized", "turn-1")

	largeStdout := strings.Repeat("z", largeMessagePayloadThresholdBytes+1)
	msg := newShellMessage("msg-oversized", "sess-payload-oversized", largeStdout, "")
	msg.TurnID = "turn-1"
	if err := repo.CreateMessage(ctx, msg); err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}

	replacementPayload := []byte(`{"stdout":"small but metadata claims it is too large"}`)
	oversizedCompressed, err := gzipCompress(replacementPayload)
	if err != nil {
		t.Fatalf("gzipCompress: %v", err)
	}
	oversizedDigest := sha256Hex(replacementPayload)
	if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(
		`UPDATE task_message_payloads
		 SET digest = ?, compressed_content = ?, uncompressed_size = ?, compressed_size = ?
		 WHERE digest = ?`),
		oversizedDigest, oversizedCompressed, maxMessagePayloadRehydrateBytes+1, len(oversizedCompressed), msg.PayloadDigest); err != nil {
		t.Fatalf("replace stored payload: %v", err)
	}
	if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(
		`UPDATE task_session_messages SET payload_digest = ?, payload_size = ? WHERE id = ?`),
		oversizedDigest, maxMessagePayloadRehydrateBytes+1, msg.ID); err != nil {
		t.Fatalf("point message at oversized payload: %v", err)
	}

	got, err := repo.GetMessage(ctx, "msg-oversized")
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	if err := repo.RehydrateMessagePayload(ctx, got); err == nil {
		t.Fatal("RehydrateMessagePayload accepted an oversized payload; want an error")
	}
}

func TestRehydrateMessagePayloadRejectsMismatchedStoredPayloadSize(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedForMsgTest(t, repo, "task-payload-size-mismatch", "sess-payload-size-mismatch", "turn-1")

	largeStdout := strings.Repeat("s", largeMessagePayloadThresholdBytes+1)
	msg := newShellMessage("msg-size-mismatch", "sess-payload-size-mismatch", largeStdout, "")
	msg.TurnID = "turn-1"
	if err := repo.CreateMessage(ctx, msg); err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}

	if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(
		`UPDATE task_message_payloads SET uncompressed_size = ? WHERE digest = ?`),
		len(largeStdout)-1, msg.PayloadDigest); err != nil {
		t.Fatalf("corrupt stored payload size: %v", err)
	}

	got, err := repo.GetMessage(ctx, "msg-size-mismatch")
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	if err := repo.RehydrateMessagePayload(ctx, got); err == nil {
		t.Fatal("RehydrateMessagePayload accepted mismatched payload size metadata")
	}
}

func TestRehydrateMessagePayloadRejectsMismatchedCompressedPayloadSize(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedForMsgTest(t, repo, "task-payload-compressed-size-mismatch", "sess-payload-compressed-size-mismatch", "turn-1")

	largeStdout := strings.Repeat("c", largeMessagePayloadThresholdBytes+1)
	msg := newShellMessage("msg-compressed-size-mismatch", "sess-payload-compressed-size-mismatch", largeStdout, "")
	msg.TurnID = "turn-1"
	if err := repo.CreateMessage(ctx, msg); err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}

	if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(
		`UPDATE task_message_payloads SET compressed_size = ? WHERE digest = ?`),
		1, msg.PayloadDigest); err != nil {
		t.Fatalf("corrupt stored compressed payload size: %v", err)
	}

	got, err := repo.GetMessage(ctx, "msg-compressed-size-mismatch")
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	if err := repo.RehydrateMessagePayload(ctx, got); err == nil {
		t.Fatal("RehydrateMessagePayload accepted mismatched compressed payload size metadata")
	}
}

func TestGzipDecompressRejectsActualOversize(t *testing.T) {
	compressed, err := gzipCompress([]byte("123456789"))
	if err != nil {
		t.Fatalf("gzipCompress: %v", err)
	}
	if _, err := gzipDecompress(compressed, 8); err == nil {
		t.Fatal("gzipDecompress accepted output beyond the configured cap")
	}
}

func TestGzipDecompressRejectsCompressedExpansionBomb(t *testing.T) {
	plain := strings.Repeat("b", 1<<20)
	compressed, err := gzipCompress([]byte(plain))
	if err != nil {
		t.Fatalf("gzipCompress: %v", err)
	}
	if len(compressed) >= len(plain) {
		t.Fatalf("fixture did not compress: compressed=%d plain=%d", len(compressed), len(plain))
	}
	if _, err := gzipDecompress(compressed, 1024); err == nil {
		t.Fatal("gzipDecompress accepted compressed expansion beyond the configured cap")
	}
}

func TestGzipDecompressRejectsExpectedOversize(t *testing.T) {
	compressed, err := gzipCompress([]byte("123456789"))
	if err != nil {
		t.Fatalf("gzipCompress: %v", err)
	}
	if _, err := gzipDecompressExpectedSize(compressed, 8, 9); err == nil {
		t.Fatal("gzipDecompressExpectedSize accepted an expected size above the configured cap")
	}
}
