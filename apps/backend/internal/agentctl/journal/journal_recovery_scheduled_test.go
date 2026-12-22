package journal

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecoveryDescriptorRetainsBoundedScheduledOperationEvidence(t *testing.T) {
	ctx := context.Background()
	j, err := Open(Config{Path: filepath.Join(t.TempDir(), "delivery.bbolt")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = j.Close() })
	const operationID = "opencode-scheduled:aut_1:1"
	start := operationScheduledEvent(t, "stream", operationID, "turn_started", nil)
	text := operationScheduledEvent(t, "stream", operationID, "message_chunk", map[string]any{
		"protocol_message_id": "assistant-1", "text": "private answer",
		"data": map[string]any{"assistant_ordinal": 0, "text_offset": 0},
	})
	tool := operationScheduledEvent(t, "stream", operationID, "tool_call", map[string]any{
		"tool_call_id": "tool-1", "tool_name": "shell", "tool_title": "check",
		"normalized": map[string]any{"kind": "generic", "generic": map[string]any{
			"name": "shell", "input": map[string]any{"command": "private command"},
		}},
	})
	if _, err := j.AppendBatch(ctx, []Event{start, text, tool}); err != nil {
		t.Fatal(err)
	}
	if err := j.Acknowledge(ctx, "stream", 3); err != nil {
		t.Fatal(err)
	}
	descriptor, err := j.RecoveryDescriptor(ctx, "session", "incarnation", 1, "stream")
	if err != nil {
		t.Fatal(err)
	}
	if len(descriptor.ScheduledOperations) != 1 {
		t.Fatalf("scheduled operations = %+v", descriptor.ScheduledOperations)
	}
	operation := descriptor.ScheduledOperations[0]
	if operation.OperationID != operationID || operation.NativeSessionID != "ses-root" ||
		!operation.Started || operation.Terminal || operation.Uncertain ||
		operation.LastSequence != 3 {
		t.Fatalf("scheduled operation evidence = %+v", operation)
	}
	encoded, err := json.Marshal(descriptor)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"private answer", "private command"} {
		if strings.Contains(string(encoded), private) {
			t.Fatalf("recovery descriptor leaked operation content %q: %s", private, encoded)
		}
	}

	uncertainty := operationScheduledEvent(t, "stream", operationID, "scheduled_turn_uncertain", map[string]any{
		"data": map[string]any{"reason": "scheduled turn ownership was lost before replay"},
	})
	if _, err := j.Append(ctx, uncertainty); err != nil {
		t.Fatal(err)
	}
	descriptor, err = j.RecoveryDescriptor(ctx, "session", "incarnation", 1, "stream")
	if err != nil {
		t.Fatal(err)
	}
	operation = descriptor.ScheduledOperations[0]
	if !operation.Uncertain || operation.Terminal ||
		operation.UncertainReason != "scheduled turn ownership was lost before replay" ||
		operation.LastSequence != 4 {
		t.Fatalf("uncertain scheduled operation evidence = %+v", operation)
	}

	terminal := operationScheduledEvent(t, "stream", operationID, "complete", nil)
	if _, err := j.Append(ctx, terminal); err != nil {
		t.Fatal(err)
	}
	if err := j.Acknowledge(ctx, "stream", 5); err != nil {
		t.Fatal(err)
	}
	descriptor, err = j.RecoveryDescriptor(ctx, "session", "incarnation", 1, "stream")
	if err != nil {
		t.Fatal(err)
	}
	operation = descriptor.ScheduledOperations[0]
	if !operation.Started || !operation.Terminal || !operation.Uncertain ||
		operation.UncertainReason != "scheduled turn ownership was lost before replay" ||
		operation.LastSequence != 5 {
		t.Fatalf("terminal scheduled operation evidence = %+v", operation)
	}
}
