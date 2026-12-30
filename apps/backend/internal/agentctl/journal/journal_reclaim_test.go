//go:build !windows

package journal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	bolt "go.etcd.io/bbolt"

	"github.com/kandev/kandev/internal/system/metrics"
)

// fragmentedJournal returns an open journal that holds a few live records and
// mostly free pages, below the acknowledgment compaction threshold.
func fragmentedJournal(t *testing.T) (*Journal, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	j, err := Open(Config{Path: path})
	require.NoError(t, err)
	t.Cleanup(func() { _ = j.Close() })
	event := Event{
		SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 1,
		StreamID: "stream", Type: "message", Identity: "native-1",
	}
	var last Event
	for range 24 {
		event.Payload = []byte(`"` + strings.Repeat("x", 60_000) + `"`)
		last, err = j.Append(t.Context(), event)
		require.NoError(t, err)
		event.Identity = ""
	}
	require.NoError(t, j.Acknowledge(t.Context(), "stream", last.Sequence))
	event.Payload = []byte(`{"text":"unacknowledged"}`)
	_, err = j.Append(t.Context(), event)
	require.NoError(t, err)
	for id, state := range map[string]SubmissionState{
		"active": SubmissionDispatching, "uncertain": SubmissionInterruptedUnknown,
	} {
		_, err = j.PutSubmission(t.Context(), Submission{
			ID: id, StreamID: "stream", SessionID: "session", IncarnationID: "incarnation",
			HarnessGeneration: 1, Hash: "hash-" + id, Payload: []byte("prompt"), State: state,
		})
		require.NoError(t, err)
	}
	return j, path
}

// journalRecords lists every bucket sequence, key and value.
func journalRecords(t *testing.T, j *Journal) []string {
	t.Helper()
	var records []string
	var walk func(prefix string, bucket *bolt.Bucket) error
	walk = func(prefix string, bucket *bolt.Bucket) error {
		records = append(records, fmt.Sprintf("%s#%d", prefix, bucket.Sequence()))
		return bucket.ForEach(func(key, value []byte) error {
			if value == nil {
				return walk(prefix+"/"+string(key), bucket.Bucket(key))
			}
			records = append(records, prefix+"/"+string(key)+"="+string(value))
			return nil
		})
	}
	require.NoError(t, j.db.View(func(tx *bolt.Tx) error {
		return tx.ForEach(func(name []byte, bucket *bolt.Bucket) error { return walk(string(name), bucket) })
	}))
	return records
}

func fileAllocation(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	require.NoError(t, err)
	allocated, known := allocatedBytes(info)
	require.True(t, known)
	return allocated
}

func scratchFiles(t *testing.T, path string) []string {
	t.Helper()
	var scratch []string
	for _, pattern := range []string{".compact-*", ".reclaim*"} {
		matches, err := filepath.Glob(path + pattern)
		require.NoError(t, err)
		scratch = append(scratch, matches...)
	}
	return scratch
}

func requireNoScratch(t *testing.T, path string) {
	t.Helper()
	require.Empty(t, scratchFiles(t, path))
}

func TestSmallJournalReclamation(t *testing.T) {
	t.Run("keeps every record and shrinks once", func(t *testing.T) {
		j, path := fragmentedJournal(t)
		require.NoError(t, j.db.Update(func(tx *bolt.Tx) error {
			return tx.Bucket(bucketEvents).Bucket([]byte("stream")).SetSequence(77)
		}))
		records, before := journalRecords(t, j), fileAllocation(t, path)

		result, err := j.ReclaimSmall(t.Context())
		require.NoError(t, err)
		require.Equal(t, ReclaimCompacted, result.Outcome)
		after := fileAllocation(t, path)
		require.Less(t, after, before/2)
		require.Equal(t, before-after, result.ReclaimedBytes)
		require.Equal(t, records, journalRecords(t, j))
		requireNoScratch(t, path)

		appended, err := j.Append(t.Context(), Event{
			SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 1,
			StreamID: "stream", Type: "message", Payload: []byte(`{}`),
		})
		require.NoError(t, err)
		require.EqualValues(t, 26, appended.Sequence)
		_, err = Open(Config{Path: path, OpenTimeout: 20 * time.Millisecond})
		require.ErrorIs(t, err, bolt.ErrTimeout, "the replacement must stay owned")

		records = journalRecords(t, j)
		for range 2 {
			require.NoError(t, j.Close())
			j, err = Open(Config{Path: path})
			require.NoError(t, err)
			require.Equal(t, records, journalRecords(t, j))
			result, err = j.ReclaimSmall(t.Context())
			require.NoError(t, err)
			require.Equal(t, ReclaimIneligible, result.Outcome)
		}
		duplicate, err := j.Append(t.Context(), Event{
			SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 1, StreamID: "stream",
			Type: "message", Identity: "native-1", Payload: []byte(`"` + strings.Repeat("x", 60_000) + `"`),
		})
		require.NoError(t, err)
		require.EqualValues(t, 1, duplicate.Sequence, "a replayed event must keep its first sequence")
		require.NoError(t, j.Close())
	})

	t.Run("discards a stale copy", func(t *testing.T) {
		j, path := fragmentedJournal(t)
		candidate, outcome, err := j.prepareReclaim(t.Context())
		require.NoError(t, err)
		require.Empty(t, outcome)
		_, err = j.Append(t.Context(), Event{
			SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 1,
			StreamID: "stream", Type: "message", Payload: []byte(`{"text":"late"}`),
		})
		require.NoError(t, err)
		records := journalRecords(t, j)

		result, err := j.swapReclaimed(t.Context(), candidate, nil)
		require.NoError(t, err)
		require.Equal(t, ReclaimChanged, result.Outcome)
		candidate.discard()
		require.Equal(t, records, journalRecords(t, j))
		requireNoScratch(t, path)
	})

	t.Run("does not wait for a reader", func(t *testing.T) {
		j, _ := fragmentedJournal(t)
		candidate, _, err := j.prepareReclaim(t.Context())
		require.NoError(t, err)
		defer candidate.discard()
		j.mu.RLock()
		defer j.mu.RUnlock()
		result, err := j.swapReclaimed(t.Context(), candidate, nil)
		require.NoError(t, err)
		require.Equal(t, ReclaimBusy, result.Outcome)
	})

	t.Run("keeps the original when the swap fails", func(t *testing.T) {
		j, path := fragmentedJournal(t)
		records := journalRecords(t, j)
		candidate, _, err := j.prepareReclaim(t.Context())
		require.NoError(t, err)
		require.NoError(t, os.Remove(candidate.path))
		_, err = j.swapReclaimed(t.Context(), candidate, nil)
		require.ErrorIs(t, err, os.ErrNotExist)
		candidate.discard()
		require.Equal(t, records, journalRecords(t, j))
		require.NoError(t, j.Close())
		reopened, err := Open(Config{Path: path})
		require.NoError(t, err)
		require.Equal(t, records, journalRecords(t, reopened))
		require.NoError(t, reopened.Close())
	})

	t.Run("cancellation", func(t *testing.T) {
		j, path := fragmentedJournal(t)
		ctx, cancel := context.WithCancel(t.Context())
		candidate, _, err := j.prepareReclaim(ctx)
		require.NoError(t, err)
		cancel()
		_, err = j.swapReclaimed(ctx, candidate, nil)
		require.ErrorIs(t, err, context.Canceled)
		candidate.discard()
		result, err := j.ReclaimSmall(ctx)
		require.ErrorIs(t, err, context.Canceled)
		require.Equal(t, ReclaimCancelled, result.Outcome)
		requireNoScratch(t, path)
	})

	t.Run("skips without disk capacity evidence", func(t *testing.T) {
		for name, reader := range map[string]func(context.Context, string) (metrics.DiskCapacity, error){
			"unknown": func(context.Context, string) (metrics.DiskCapacity, error) {
				return metrics.DiskCapacity{}, errors.New("unavailable")
			},
			"low": func(context.Context, string) (metrics.DiskCapacity, error) {
				return metrics.DiskCapacity{TotalBytes: 1 << 40, AvailableBytes: uint64(DefaultDiskReserveBytes)}, nil
			},
		} {
			j, path := fragmentedJournal(t)
			j.config.DiskCapacityReader = reader
			j.diskCapacityAt = time.Time{}
			result, err := j.ReclaimSmall(t.Context())
			require.NoError(t, err, name)
			require.Equal(t, ReclaimNoCapacity, result.Outcome, name)
			requireNoScratch(t, path)
		}
	})

	t.Run("refuses a replaced file", func(t *testing.T) {
		j, path := fragmentedJournal(t)
		waiting := make(chan struct{})
		opened := make(chan error, 1)
		go func() {
			_, _, err := openDatabase(path, &bolt.Options{
				Timeout: 5 * time.Second,
				OpenFile: func(name string, flags int, mode os.FileMode) (*os.File, error) {
					file, err := os.OpenFile(name, flags, mode)
					close(waiting)
					return file, err
				},
			})
			opened <- err
		}()
		<-waiting
		result, err := j.ReclaimSmall(t.Context())
		require.NoError(t, err)
		require.Equal(t, ReclaimCompacted, result.Outcome)
		require.ErrorIs(t, <-opened, bolt.ErrTimeout, "an owner of the replaced file would lose its writes")
	})

	t.Run("guarded swap reports busy", func(t *testing.T) {
		j, path := fragmentedJournal(t)
		candidate, _, err := j.prepareReclaim(t.Context())
		require.NoError(t, err)
		records := journalRecords(t, j)
		result, err := j.swapReclaimed(t.Context(), candidate, func() bool { return false })
		require.NoError(t, err)
		require.Equal(t, ReclaimBusy, result.Outcome)
		candidate.discard()
		require.Equal(t, records, journalRecords(t, j))
		requireNoScratch(t, path)
	})
}

// A journal that grew past the bound after preflight still rejects the copy
// from the captured snapshot without creating the sibling file.
func TestJournalReclamationSnapshotBound(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	j, err := Open(Config{Path: path})
	require.NoError(t, err)
	t.Cleanup(func() { _ = j.Close() })
	event := Event{
		SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 1,
		StreamID: "stream", Type: "message",
	}
	for range 80 {
		event.Payload = []byte(`"` + strings.Repeat("x", 60_000) + `"`)
		_, err = j.Append(t.Context(), event)
		require.NoError(t, err)
	}
	require.NoError(t, j.db.View(func(tx *bolt.Tx) error {
		require.Greater(t, tx.Size(), maximumReclaimFileBytes)
		return nil
	}))
	candidate := &reclaimCandidate{
		source: j.db, allocated: fileAllocation(t, path), path: reclaimPath(path),
	}
	err = candidate.copySource(t.Context(), time.Second)
	require.ErrorIs(t, err, errReclaimSnapshotTooLarge)
	_, statErr := os.Lstat(candidate.path)
	require.ErrorIs(t, statErr, os.ErrNotExist)
	candidate.discard()
}

const reclaimCrashPathEnv = "KANDEV_TEST_RECLAIM_CRASH_PATH"

// TestJournalReclamationCrash kills the owner on each side of the rename.
func TestJournalReclamationCrash(t *testing.T) {
	if path := os.Getenv(reclaimCrashPathEnv); path != "" {
		j, err := Open(Config{Path: path})
		require.NoError(t, err)
		candidate, outcome, err := j.prepareReclaim(t.Context())
		require.NoError(t, err)
		require.Empty(t, outcome)
		if os.Getenv(reclaimCrashPathEnv+"_SWAP") != "" {
			_, err = j.swapReclaimed(t.Context(), candidate, nil)
			require.NoError(t, err)
		}
		process, err := os.FindProcess(os.Getpid())
		require.NoError(t, err)
		require.NoError(t, process.Kill())
		select {}
	}
	for _, swapped := range []string{"", "1"} {
		j, path := fragmentedJournal(t)
		records, before := journalRecords(t, j), fileAllocation(t, path)
		require.NoError(t, j.Close())
		kills := 1
		if swapped == "" {
			kills = 3
		}
		for range kills {
			child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestJournalReclamationCrash$")
			child.Env = append(os.Environ(), reclaimCrashPathEnv+"="+path, reclaimCrashPathEnv+"_SWAP="+swapped)
			var output bytes.Buffer
			child.Stdout, child.Stderr = &output, &output
			require.Error(t, child.Run())
			require.False(t, child.ProcessState.Exited(), output.String())
			if swapped == "" {
				require.Len(t, scratchFiles(t, path), 1, "repeated kills must not add copies")
			}
		}

		reopened, err := Open(Config{Path: path})
		require.NoError(t, err)
		require.Equal(t, records, journalRecords(t, reopened))
		requireNoScratch(t, path)
		if swapped != "" {
			require.Less(t, fileAllocation(t, path), before)
		}
		require.NoError(t, reopened.Close())
	}
}

// Only the journal owner may remove a copy, and only one that it can have made.
func TestJournalReclamationKeepsLiveAndForeignFiles(t *testing.T) {
	t.Run("copy of a live owner", func(t *testing.T) {
		j, path := fragmentedJournal(t)
		candidate, _, err := j.prepareReclaim(t.Context())
		require.NoError(t, err)
		defer candidate.discard()
		_, err = Open(Config{Path: path, OpenTimeout: 20 * time.Millisecond})
		require.ErrorIs(t, err, bolt.ErrTimeout)
		result, err := j.swapReclaimed(t.Context(), candidate, nil)
		require.NoError(t, err)
		require.Equal(t, ReclaimCompacted, result.Outcome)
	})

	t.Run("copy of the next owner", func(t *testing.T) {
		j, path := fragmentedJournal(t)
		late, _, err := j.prepareReclaim(t.Context())
		require.NoError(t, err)
		require.NoError(t, j.Close())
		next, err := Open(Config{Path: path})
		require.NoError(t, err)
		defer func() { _ = next.Close() }()
		candidate, _, err := next.prepareReclaim(t.Context())
		require.NoError(t, err)
		late.discard()
		result, err := next.swapReclaimed(t.Context(), candidate, nil)
		require.NoError(t, err)
		require.Equal(t, ReclaimCompacted, result.Outcome)
	})

	t.Run("foreign files", func(t *testing.T) {
		j, path := fragmentedJournal(t)
		require.NoError(t, j.Close())
		foreign := filepath.Join(t.TempDir(), "foreign")
		require.NoError(t, os.WriteFile(foreign, []byte("keep"), 0o600))
		require.NoError(t, os.Symlink(foreign, reclaimPath(path)))
		require.NoError(t, os.WriteFile(path+".compact-1", []byte("keep"), 0o600))
		reopened, err := Open(Config{Path: path})
		require.NoError(t, err)
		result, err := reopened.ReclaimSmall(t.Context())
		require.ErrorIs(t, err, os.ErrExist)
		require.Equal(t, ReclaimFailed, result.Outcome)
		require.NoError(t, reopened.Close())
		for _, name := range []string{foreign, reclaimPath(path), path + ".compact-1"} {
			content, err := os.ReadFile(name)
			require.NoError(t, err)
			require.Equal(t, "keep", string(content))
		}
	})
}
