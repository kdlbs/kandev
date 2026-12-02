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
