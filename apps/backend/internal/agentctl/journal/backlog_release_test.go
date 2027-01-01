package journal

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestJournalBacklogReleaseRollback(t *testing.T) {
	checkBacklogRelease(t, 1)
}

func TestJournalBacklogCompaction(t *testing.T) {
	if os.Getenv("KANDEV_TEST_LARGE_BACKLOG") != "1" {
		t.Skip("large journal fixture is opt-in")
	}
	checkBacklogRelease(t, 138)
}

func checkBacklogRelease(t *testing.T, batchCount int) {
	t.Helper()
	ctx := context.Background()
	cfg := Config{Path: filepath.Join(t.TempDir(), "delivery.bbolt")}
	j, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = j.Close() })
	appendOperationBacklog(t, j, batchCount)
	terminal := appendBacklogTerminal(t, ctx, j)
	if _, err := j.Append(ctx, Event{
		SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 1,
		StreamID: "stream", Type: "message_chunk", Payload: []byte(`{"text":"unprojected"}`),
	}); err != nil {
		t.Fatal(err)
	}

	// The first check admits the transaction. The second is after
	// pruning the completed submission's payload in the same transaction.
	cancelled := &operationScanContext{Context: ctx, cancelAt: 2}
	if err := j.Acknowledge(cancelled, "stream", terminal); !errors.Is(err, context.Canceled) {
		t.Fatalf("release cancellation: %v", err)
	}
	assertBacklogRelease(t, ctx, j, 0)
	readCtx, stopReading := context.WithCancel(ctx)
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		for readCtx.Err() == nil {
			_, _, _ = j.Replay(readCtx, "stream", 0, 1)
		}
	}()
	defer func() {
		stopReading()
		<-readDone
	}()
	started := time.Now()
	releaseCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := j.Acknowledge(releaseCtx, "stream", terminal); err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(started)
	t.Logf("verified release and inline compaction: %s", elapsed)
	if releaseCtx.Err() != nil {
		t.Fatalf("healthy release exceeded three-second attempt budget: %s", elapsed)
	}

	if err := j.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	assertBacklogRelease(t, ctx, reopened, terminal)
	events, _, err := reopened.Replay(ctx, "stream", terminal, 2)
	if err != nil || len(events) != 1 || events[0].Sequence != terminal+1 {
		t.Fatalf("unprojected suffix lost: %v, %v", events, err)
	}
}

func appendBacklogTerminal(t *testing.T, ctx context.Context, j *Journal) uint64 {
	t.Helper()
	const submission = "backlog"
	if _, err := j.PutSubmission(ctx, Submission{
		ID: submission, SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 1,
		Hash: submission, Payload: []byte("prunable prompt"),
	}); err != nil {
		t.Fatal(err)
	}
	for _, state := range []SubmissionState{SubmissionAccepted, SubmissionDispatching} {
		if _, err := j.TransitionSubmission(ctx, submission, state, time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	terminal, err := j.Append(ctx, Event{
		SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 1,
		StreamID: "stream", SubmissionID: submission, Type: "complete", Terminal: true, Payload: []byte("done"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := j.TransitionSubmission(ctx, submission, SubmissionCompleted, time.Time{}); err != nil {
		t.Fatal(err)
	}
	return terminal.Sequence
}

func assertBacklogRelease(t *testing.T, ctx context.Context, j *Journal, acknowledged uint64) {
	t.Helper()
	stream, err := j.GetStream(ctx, "stream")
	if err != nil || stream.Acknowledged != acknowledged || stream.FirstRetained != acknowledged+1 {
		t.Fatalf("stream after release: %+v, %v", stream, err)
	}
	submission, err := j.GetSubmission(ctx, "backlog")
	if err != nil || (len(submission.Payload) == 0) != (acknowledged > 0) {
		t.Fatalf("prunable submission length = %d, error %v", len(submission.Payload), err)
	}
}
