package main

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/stretchr/testify/require"
)

func TestDeliveryJournalFixtureReadsRetirementWhileOwnerIsOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	submission := journal.Submission{ID: "interrupted", SessionID: "session", IncarnationID: "incarnation",
		HarnessGeneration: 1, Hash: "hash", Payload: []byte("prompt"), State: journal.SubmissionInterruptedUnknown}
	input, err := json.Marshal(map[string]any{"path": path, "submission": submission})
	require.NoError(t, err)
	require.NoError(t, runDeliveryJournalFixture("seed", bytes.NewReader(input), &bytes.Buffer{}))
	owner, err := journal.Open(journal.Config{Path: path})
	require.NoError(t, err)
	t.Cleanup(func() { _ = owner.Close() })
	_, err = owner.RetireSubmission(context.Background(), submission.ID, 1)
	require.NoError(t, err)
	var output bytes.Buffer
	require.NoError(t, runDeliveryJournalFixture("read", bytes.NewReader(input), &output))
	var retained journal.Submission
	require.NoError(t, json.Unmarshal(output.Bytes(), &retained))
	require.True(t, retained.Retired)
	require.Equal(t, submission.State, retained.State)
	require.Equal(t, submission.Payload, retained.Payload)
}

func TestDeliveryJournalFixtureSeedWaitsForOwnerLockRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	first := journal.Submission{ID: "first", SessionID: "session", IncarnationID: "incarnation",
		HarnessGeneration: 1, Hash: "hash-first", Payload: []byte("first prompt"), State: journal.SubmissionInterruptedUnknown}
	input, err := json.Marshal(map[string]any{"path": path, "submission": first})
	require.NoError(t, err)
	require.NoError(t, runDeliveryJournalFixture("seed", bytes.NewReader(input), &bytes.Buffer{}))

	owner, err := journal.Open(journal.Config{Path: path})
	require.NoError(t, err)

	second := journal.Submission{ID: "second", SessionID: "session", IncarnationID: "incarnation",
		HarnessGeneration: 1, Hash: "hash-second", Payload: []byte("second prompt"), State: journal.SubmissionInterruptedUnknown}
	seedInput, err := json.Marshal(map[string]any{"path": path, "submission": second})
	require.NoError(t, err)
	started := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		close(started)
		result <- runDeliveryJournalFixture("seed", bytes.NewReader(seedInput), &bytes.Buffer{})
	}()
	<-started

	select {
	case err := <-result:
		require.NoError(t, owner.Close())
		t.Fatalf("fixture seed returned while the owner still held the journal: %v", err)
	case <-time.After(16 * time.Second):
	}
	require.NoError(t, owner.Close())
	select {
	case err := <-result:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("fixture seed did not continue after the journal owner released its lock")
	}
}
