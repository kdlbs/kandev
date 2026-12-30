package journal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"reflect"
	"testing"

	bolt "go.etcd.io/bbolt"
)

func appendOperationEvents(t *testing.T, j *Journal, events ...Event) {
	t.Helper()
	if _, err := j.AppendBatch(context.Background(), events); err != nil {
		t.Fatal(err)
	}
}

// appendWithoutIndex reproduces a version 2 writer that predates the operations
// bucket: the event is committed while the existing index stays unchanged.
func appendWithoutIndex(t *testing.T, j *Journal, event Event) {
	t.Helper()
	snapshot := func(tx *bolt.Tx) map[string][]byte {
		records := map[string][]byte{}
		if bucket := tx.Bucket(bucketOperations).Bucket([]byte(event.StreamID)); bucket != nil {
			_ = bucket.ForEach(func(key, value []byte) error {
				records[string(key)] = append([]byte(nil), value...)
				return nil
			})
		}
		return records
	}
	var before map[string][]byte
	if err := j.db.View(func(tx *bolt.Tx) error { before = snapshot(tx); return nil }); err != nil {
		t.Fatal(err)
	}
	appendOperationEvents(t, j, event)
	if err := j.db.Update(func(tx *bolt.Tx) error {
		operations := tx.Bucket(bucketOperations)
		if operations.Bucket([]byte(event.StreamID)) != nil {
			if err := operations.DeleteBucket([]byte(event.StreamID)); err != nil {
				return err
			}
		}
		if len(before) == 0 {
			return nil
		}
		bucket, err := operations.CreateBucket([]byte(event.StreamID))
		if err != nil {
			return err
		}
		for key, value := range before {
			if err := bucket.Put([]byte(key), value); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

type operationReads struct {
	Scheduled []ScheduledOperationSummary
	Open      []OperationEvidence
}

func readOperations(t *testing.T, j *Journal, streamID string) operationReads {
	t.Helper()
	descriptor, err := j.RecoveryDescriptor(context.Background(), "session", "incarnation", 1, streamID)
	if err != nil {
		t.Fatal(err)
	}
	open, err := j.OpenOperations(context.Background(), streamID)
	if err != nil {
		t.Fatal(err)
	}
	return operationReads{Scheduled: descriptor.ScheduledOperations, Open: open}
}

// readOperationsByMerge forces retained-event reconstruction on the same handle.
func readOperationsByMerge(t *testing.T, j *Journal, streamID string) operationReads {
	t.Helper()
	previous := j.coverage.unverified
	j.coverage.unverified = map[string]uint64{streamID: math.MaxUint64}
	defer func() { j.coverage.unverified = previous }()
	return readOperations(t, j, streamID)
}

// @covers AC-PLATFORM-BACKLOG-RESUME-001.6
func TestOperationCoverageParity(t *testing.T) {
	const stream = "stream"
	event := func(id, kind string) Event {
		return operationScheduledEvent(t, stream, id, kind, map[string]any{"text": "output"})
	}
	scheduled := func(i int) string { return fmt.Sprintf("%saut:%d", scheduledOperationPrefix, i) }
	starts := func(count int) func(*testing.T, *Journal) {
		return func(t *testing.T, j *Journal) {
			for i := 0; i < count; i++ {
				appendOperationEvents(t, j, event(scheduled(i), "turn_started"), event(scheduled(i), "message_chunk"))
			}
		}
	}
	payloadOnly := func(id, kind string) Event {
		e := event(id, kind)
		e.OperationID = ""
		return e
	}
	tests := []struct {
		name       string
		build      func(*testing.T, *Journal)
		unverified bool
		open       int
	}{
		{name: "no operations", build: func(t *testing.T, j *Journal) {
			appendOperationEvents(t, j, payloadOnly("", "message_chunk"), payloadOnly("", "turn_started"))
		}},
		{name: "one", build: starts(1), open: 1},
		{name: "below limit", build: starts(63), open: 63},
		{name: "at limit", build: starts(64), open: 64},
		{name: "evicted", build: starts(65), open: 65},
		{name: "mixed states", build: func(t *testing.T, j *Journal) {
			appendOperationEvents(t, j,
				event(scheduled(1), "turn_started"), event(scheduled(1), "complete"),
				event(scheduled(2), "turn_started"), event(scheduled(2), "scheduled_turn_uncertain"),
				event(scheduled(3), "tool_call"), payloadOnly(scheduled(4), "turn_started"))
		}, open: 2},
		{name: "older writer adds a start", build: func(t *testing.T, j *Journal) {
			appendOperationEvents(t, j, event(scheduled(1), "turn_started"))
			appendWithoutIndex(t, j, event(scheduled(2), "turn_started"))
		}, unverified: true, open: 2},
		{name: "older writer adds a payload-only start", build: func(t *testing.T, j *Journal) {
			appendWithoutIndex(t, j, payloadOnly(scheduled(1), "turn_started"))
		}, unverified: true, open: 1},
		{name: "newer writer continues an unindexed start", build: func(t *testing.T, j *Journal) {
			appendWithoutIndex(t, j, event(scheduled(1), "turn_started"))
			appendOperationEvents(t, j, event(scheduled(1), "complete"))
		}, unverified: true},
		{name: "older writer adds only output", build: func(t *testing.T, j *Journal) {
			appendOperationEvents(t, j, event(scheduled(1), "turn_started"))
			appendWithoutIndex(t, j, event(scheduled(1), "message_chunk"))
		}, open: 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "delivery.bbolt")
			j, err := Open(Config{Path: path})
			if err != nil {
				t.Fatal(err)
			}
			test.build(t, j)
			if err := j.Close(); err != nil {
				t.Fatal(err)
			}
			check := func(j *Journal) operationReads {
				t.Helper()
				got, want := readOperations(t, j, stream), readOperationsByMerge(t, j, stream)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("indexed read differs from merge\n got %+v\nwant %+v", got, want)
				}
				return got
			}
			for _, readOnly := range []bool{false, true} {
				j, err := Open(Config{Path: path, ReadOnly: readOnly})
				if err != nil {
					t.Fatal(err)
				}
				if got := len(check(j).Open); got != test.open {
					t.Fatalf("open operations = %d, want %d", got, test.open)
				}
				if got := j.coverage.unverified[stream] != 0; got != test.unverified {
					t.Fatalf("read only %t: unverified = %t, want %t", readOnly, got, test.unverified)
				}
				if err := j.Close(); err != nil {
					t.Fatal(err)
				}
			}
			j, err = Open(Config{Path: path})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = j.Close() }()
			status, err := j.RecoveryDescriptor(context.Background(), "session", "incarnation", 1, stream)
			if err != nil {
				t.Fatal(err)
			}
			for _, cursor := range []uint64{1, status.Stream.HighWater} {
				if err := j.Acknowledge(context.Background(), stream, cursor); err != nil {
					t.Fatal(err)
				}
				check(j)
			}
			if err := j.Compact(context.Background()); err != nil {
				t.Fatal(err)
			}
			check(j)
		})
	}
}

// @covers AC-PLATFORM-BACKLOG-RESUME-001.6
func TestRetainedEventType(t *testing.T) {
	encode := func(event Event) string {
		raw, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	hostile := `x,"type":"turn_started","payload":`
	tests := []struct {
		name, raw, want string
	}{
		{"start", encode(Event{Type: "turn_started", OperationID: "op", Payload: []byte("{}")}), "turn_started"},
		{"field names inside values", encode(Event{
			Identity: hostile, OperationID: hostile, Type: "message_chunk", Payload: []byte(hostile),
		}), "message_chunk"},
		{"null payload", encode(Event{Type: "complete"}), "complete"},
		{"empty type", encode(Event{Payload: []byte("{}")}), ""},
		{"escaped type", `{"stream_id":"s","type":"turn\u005fstarted","payload":"e30="}`, ""},
		{"reordered fields", `{"type":"turn_started","sequence":1,"payload":"e30="}`, ""},
		{"missing payload", `{"stream_id":"s","type":"turn_started"}`, ""},
		{"oversized header", encode(Event{Identity: string(make([]byte, 4096)), Type: "message_chunk"}), ""},
		{"empty", "", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, known := retainedEventType([]byte(test.raw))
			if known != (test.want != "") || (known && string(got) != test.want) {
				t.Fatalf("type = %q, known = %t, want %q", got, known, test.want)
			}
		})
	}
}

// @covers AC-PLATFORM-BACKLOG-RESUME-001.5
func TestOperationCoverageCancellation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	j, err := Open(Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = j.Close() }()
	id := scheduledOperationPrefix + "aut:1"
	appendOperationEvents(t, j,
		operationScheduledEvent(t, "stream", id, "turn_started", nil),
		operationScheduledEvent(t, "stream", id, "message_chunk", nil),
		operationScheduledEvent(t, "stream", id, "message_chunk", nil),
		operationScheduledEvent(t, "stream", id, "message_chunk", nil))
	open, err := j.OpenOperations(&operationScanContext{Context: context.Background(), cancelAt: 3}, "stream")
	if !errors.Is(err, context.Canceled) || open != nil {
		t.Fatalf("cancelled check returned %+v, error %v", open, err)
	}
	if _, cached := j.coverage.unverified["stream"]; cached {
		t.Fatal("cancelled check was remembered as complete")
	}
	if open, err = j.OpenOperations(context.Background(), "stream"); err != nil || len(open) != 1 {
		t.Fatalf("read after cancellation = %+v, error %v", open, err)
	}
}
