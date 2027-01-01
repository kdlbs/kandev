package journal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	bolt "go.etcd.io/bbolt"
)

func operationJournalEvent(t *testing.T, operationID, eventType, reason string) Event {
	t.Helper()
	data := map[string]any{
		"automation_id":  "aut_1",
		"automation_run": int64(1),
	}
	if reason != "" {
		data["reason"] = reason
	}
	payload, err := json.Marshal(map[string]any{
		"session_id":   "ses-root",
		"operation_id": operationID,
		"type":         eventType,
		"data":         data,
	})
	if err != nil {
		t.Fatal(err)
	}
	return Event{
		SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 1,
		StreamID: "stream", OperationID: operationID, Type: eventType, Payload: payload,
	}
}

func operationScheduledEvent(
	t *testing.T, streamID, operationID, eventType string, fields map[string]any,
) Event {
	t.Helper()
	payload := map[string]any{
		"session_id":   "ses-root",
		"operation_id": operationID,
		"type":         eventType,
		"data": map[string]any{
			"automation_id":  "aut_1",
			"automation_run": int64(1),
		},
	}
	for key, value := range fields {
		if key == "data" {
			if extra, ok := value.(map[string]any); ok {
				data := payload["data"].(map[string]any)
				for dataKey, dataValue := range extra {
					data[dataKey] = dataValue
				}
			}
			continue
		}
		payload[key] = value
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return Event{
		SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 1,
		StreamID: streamID, OperationID: operationID, Type: eventType, Payload: raw,
	}
}

func TestOperationStateSurvivesAcknowledgeAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	ctx := context.Background()
	j, err := Open(Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	start := operationScheduledEvent(t, "stream", "opencode-scheduled:aut_1:1", "turn_started", nil)
	text := operationScheduledEvent(t, "stream", "opencode-scheduled:aut_1:1", "message_chunk", map[string]any{
		"protocol_message_id": "assistant-1", "text": "Checking ",
		"data": map[string]any{"assistant_ordinal": 0, "text_offset": 0},
	})
	tool := operationScheduledEvent(t, "stream", "opencode-scheduled:aut_1:1", "tool_call", map[string]any{
		"tool_call_id": "tool-1", "tool_name": "shell", "tool_title": "check",
		"normalized": map[string]any{"kind": "generic", "generic": map[string]any{
			"name": "shell", "input": map[string]any{"command": "echo ok"},
		}},
	})
	if _, err := j.AppendBatch(ctx, []Event{start, text, tool}); err != nil {
		t.Fatal(err)
	}
	if err := j.Acknowledge(ctx, "stream", 3); err != nil {
		t.Fatal(err)
	}
	if _, _, err := j.Replay(ctx, "stream", 0, 10); !errors.Is(err, ErrCursorExpired) {
		t.Fatalf("replay after acknowledge error = %v, want cursor expired", err)
	}
	if err := j.Compact(ctx); err != nil {
		t.Fatal(err)
	}
	evidence, err := j.OperationEvidence(ctx, "stream", "opencode-scheduled:aut_1:1")
	if err != nil {
		t.Fatal(err)
	}
	if !evidence.Started || evidence.Terminal || evidence.TextBytes != len("Checking ") ||
		evidence.TextOffsets["assistant-1:0"] != len("Checking ") ||
		len(evidence.Tools) != 1 || evidence.Tools[0].Name != "shell" ||
		string(evidence.Tools[0].Input) != `{"command":"echo ok"}` {
		t.Fatalf("evidence after acknowledge = %+v", evidence)
	}
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}
	j, err = Open(Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	evidence, err = j.OperationEvidence(ctx, "stream", "opencode-scheduled:aut_1:1")
	if err != nil || !evidence.Started || evidence.TextOffsets == nil {
		t.Fatalf("evidence after reopen = %+v, err=%v", evidence, err)
	}
	if evidence.TextOffsets["assistant-1:0"] != len("Checking ") || evidence.TextBytes != len("Checking ") {
		t.Fatalf("snapshot after reopen = %+v", evidence)
	}
	complete := operationScheduledEvent(t, "stream", "opencode-scheduled:aut_1:1", "complete", nil)
	if _, err := j.Append(ctx, complete); err != nil {
		t.Fatal(err)
	}
	if err := j.Acknowledge(ctx, "stream", 4); err != nil {
		t.Fatal(err)
	}
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}
	readOnly, err := Open(Config{Path: path, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	evidence, err = readOnly.OperationEvidence(ctx, "stream", "opencode-scheduled:aut_1:1")
	if err != nil || !evidence.Started || !evidence.Terminal {
		t.Fatalf("read-only terminal evidence = %+v, err=%v", evidence, err)
	}
	if err := readOnly.Close(); err != nil {
		t.Fatal(err)
	}
	j, err = Open(Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = j.Close() })
	evidence, err = j.OperationEvidence(ctx, "stream", "opencode-scheduled:aut_1:1")
	if err != nil || !evidence.Started || !evidence.Terminal || len(evidence.TextOffsets) != 0 ||
		len(evidence.Tools) != 0 {
		t.Fatalf("terminal evidence after acknowledge/reopen = %+v, err=%v", evidence, err)
	}
	unknown, err := j.OperationEvidence(ctx, "other-stream", "opencode-scheduled:aut_1:1")
	if err != nil || unknown.Started || unknown.Terminal {
		t.Fatalf("foreign stream evidence = %+v, err=%v", unknown, err)
	}
}

func TestOperationStateBoundsRolloverAndAbandonCleanup(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	j, err := Open(Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = j.Close() })
	var batch []Event
	for index := 0; index <= maxTrackedOperationsPerStream+4; index++ {
		operationID := fmt.Sprintf("op-%03d", index)
		batch = append(batch,
			operationScheduledEvent(t, "bounded", operationID, "turn_started", nil),
			operationScheduledEvent(t, "bounded", operationID, "complete", nil),
		)
	}
	if _, err := j.AppendBatch(ctx, batch); err != nil {
		t.Fatal(err)
	}
	if err := j.Acknowledge(ctx, "bounded", uint64(len(batch))); err != nil {
		t.Fatal(err)
	}
	if err := j.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(bucketOperations).Bucket([]byte("bounded"))
		if bucket == nil || bucket.Stats().KeyN > maxTrackedOperationsPerStream {
			t.Fatalf("bounded operation bucket stats = %+v", bucket)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	latest := fmt.Sprintf("op-%03d", maxTrackedOperationsPerStream+4)
	evidence, err := j.OperationEvidence(ctx, "bounded", latest)
	if err != nil || !evidence.Started || !evidence.Terminal {
		t.Fatalf("latest terminal evidence = %+v, err=%v", evidence, err)
	}

	start := operationScheduledEvent(t, "old", "roll-op", "turn_started", nil)
	if _, err := j.Append(ctx, start); err != nil {
		t.Fatal(err)
	}
	if err := j.Acknowledge(ctx, "old", 1); err != nil {
		t.Fatal(err)
	}
	if err := j.RolloverStream(ctx, "old", Stream{StreamID: "new"}); err != nil {
		t.Fatal(err)
	}
	if evidence, err := j.OperationEvidence(ctx, "old", "roll-op"); err != nil || evidence.Started {
		t.Fatalf("old stream evidence after rollover = %+v, err=%v", evidence, err)
	}
	if evidence, err := j.OperationEvidence(ctx, "new", "roll-op"); err != nil || !evidence.Started {
		t.Fatalf("new stream evidence after rollover = %+v, err=%v", evidence, err)
	}
	chunk := operationScheduledEvent(t, "new", "roll-op", "message_chunk", map[string]any{
		"protocol_message_id": "assistant-1", "text": "new",
		"data": map[string]any{"assistant_ordinal": 0, "text_offset": 0},
	})
	if _, err := j.Append(ctx, chunk); err != nil {
		t.Fatal(err)
	}
	if evidence, err := j.OperationEvidence(ctx, "new", "roll-op"); err != nil ||
		evidence.TextOffsets["assistant-1:0"] != 3 {
		t.Fatalf("new stream snapshot after rollover = %+v, err=%v", evidence, err)
	}

	abandonStart := operationScheduledEvent(t, "abandoned", "abandon-op", "turn_started", nil)
	if _, err := j.Append(ctx, abandonStart); err != nil {
		t.Fatal(err)
	}
	stream, err := j.GetStream(ctx, "abandoned")
	if err != nil {
		t.Fatal(err)
	}
	if err := j.AbandonStream(ctx, stream); err != nil {
		t.Fatal(err)
	}
	if evidence, err := j.OperationEvidence(ctx, "abandoned", "abandon-op"); err != nil || evidence.Started {
		t.Fatalf("abandoned stream evidence = %+v, err=%v", evidence, err)
	}
	if _, err := j.Append(ctx, operationScheduledEvent(t, "abandoned", "abandon-op", "turn_started", nil)); err != nil {
		t.Fatalf("reusing abandoned stream id: %v", err)
	}
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	if evidence, err := reopened.OperationEvidence(ctx, "new", "roll-op"); err != nil ||
		evidence.TextOffsets["assistant-1:0"] != 3 {
		t.Fatalf("rollover snapshot after reopen = %+v, err=%v", evidence, err)
	}
	if evidence, err := reopened.OperationEvidence(
		ctx, "abandoned", "abandon-op",
	); err != nil || !evidence.Started {
		t.Fatalf("reused abandoned stream evidence = %+v, err=%v", evidence, err)
	}
}

func TestOpenOperationsAndOperationEvents(t *testing.T) {
	j, err := Open(Config{Path: filepath.Join(t.TempDir(), "delivery.bbolt")})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = j.Close() }()
	ctx := context.Background()
	events := []Event{
		operationJournalEvent(t, "opencode-scheduled:aut_1:1", "turn_started", ""),
		operationJournalEvent(t, "opencode-scheduled:aut_1:1", "message_chunk", ""),
		operationJournalEvent(t, "opencode-scheduled:aut_1:1", "scheduled_turn_uncertain",
			"scheduled turn ownership was lost before replay"),
		operationJournalEvent(t, "opencode-scheduled:aut_1:2", "turn_started", ""),
	}
	if _, err := j.AppendBatch(ctx, events); err != nil {
		t.Fatal(err)
	}
	open, err := j.OpenOperations(ctx, "stream")
	if err != nil {
		t.Fatal(err)
	}
	if len(open) != 2 || open[0].OperationID != "opencode-scheduled:aut_1:1" ||
		open[1].OperationID != "opencode-scheduled:aut_1:2" {
		t.Fatalf("open operations = %+v", open)
	}
	if !open[0].Started || open[0].Terminal || !open[0].Uncertain ||
		open[0].AutomationID != "aut_1" || open[0].Run != 1 ||
		open[0].NativeSessionID != "ses-root" ||
		open[0].UncertainReason != "scheduled turn ownership was lost before replay" {
		t.Fatalf("first open operation = %+v", open[0])
	}
	opEvents, err := j.OperationEvents(ctx, "stream", "opencode-scheduled:aut_1:1")
	if err != nil {
		t.Fatal(err)
	}
	if len(opEvents) != 3 || opEvents[0].Type != "turn_started" {
		t.Fatalf("operation events = %+v", opEvents)
	}
	if _, err := j.Append(ctx, operationJournalEvent(
		t, "opencode-scheduled:aut_1:1", "complete", "",
	)); err != nil {
		t.Fatal(err)
	}
	open, err = j.OpenOperations(ctx, "stream")
	if err != nil {
		t.Fatal(err)
	}
	if len(open) != 1 || open[0].OperationID != "opencode-scheduled:aut_1:2" {
		t.Fatalf("open operations after terminal = %+v", open)
	}
	evidence, err := j.OperationEvidence(ctx, "stream", "opencode-scheduled:aut_1:1")
	if err != nil {
		t.Fatal(err)
	}
	if !evidence.Started || !evidence.Terminal || !evidence.Uncertain {
		t.Fatalf("operation evidence = %+v", evidence)
	}
}
