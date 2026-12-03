package journal

import (
	"context"
	"path/filepath"
	"testing"
)

func TestRetireStaleSubmissionSealsNonTerminalSameGeneration(t *testing.T) {
	ctx := context.Background()
	store, err := Open(Config{Path: filepath.Join(t.TempDir(), "delivery.bbolt")})
	if err != nil {
		t.Fatalf("open journal: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	for _, state := range []SubmissionState{SubmissionPrepared, SubmissionAccepted, SubmissionDispatching} {
		submission := Submission{ID: string(state), SessionID: "session", IncarnationID: "incarnation",
			HarnessGeneration: 2, StreamID: "stream", Hash: "hash", Payload: []byte("prompt"), State: state}
		if _, err := store.PutSubmission(ctx, submission); err != nil {
			t.Fatalf("put %s submission: %v", state, err)
		}
		if _, err := store.RetireSubmission(ctx, submission.ID, 2); err == nil {
			t.Fatalf("strict retirement unexpectedly retired %s work", state)
		}
		retired, err := store.RetireStaleSubmission(ctx, submission.ID, 2)
		if err != nil {
			t.Fatalf("retire stale %s submission: %v", state, err)
		}
		if !retired.Retired || retired.State != SubmissionInterruptedUnknown {
			t.Fatalf("%s retirement = %+v; want retired interrupted_unknown", state, retired)
		}
		if string(retired.Payload) != "prompt" || retired.Hash != "hash" {
			t.Fatalf("%s retirement changed immutable payload evidence", state)
		}
	}
}

func TestRetiredStaleSubmissionCannotBeReplayedAfterReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	store, err := Open(Config{Path: path})
	if err != nil {
		t.Fatalf("open journal: %v", err)
	}
	submission := Submission{ID: "stale", SessionID: "session", IncarnationID: "incarnation",
		HarnessGeneration: 2, StreamID: "stream", Hash: "hash", Payload: []byte("prompt"), State: SubmissionAccepted}
	if _, err := store.PutSubmission(ctx, submission); err != nil {
		t.Fatalf("put submission: %v", err)
	}
	if _, err := store.RetireStaleSubmission(ctx, submission.ID, 2); err != nil {
		t.Fatalf("retire stale submission: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close journal: %v", err)
	}
	store, err = Open(Config{Path: path})
	if err != nil {
		t.Fatalf("reopen journal: %v", err)
	}
	defer func() { _ = store.Close() }()
	retired, err := store.GetSubmission(ctx, submission.ID)
	if err != nil {
		t.Fatalf("read retired submission: %v", err)
	}
	if !retired.Retired || retired.State != SubmissionInterruptedUnknown {
		t.Fatalf("retired submission = %+v; want retired interrupted_unknown", retired)
	}
	replay := submission
	replay.State = SubmissionPrepared
	if _, err := store.PutSubmission(ctx, replay); err == nil {
		t.Fatal("retired submission ID must not be replayable")
	}
}
