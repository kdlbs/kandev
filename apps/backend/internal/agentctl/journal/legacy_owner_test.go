package journal

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAdoptLegacyJournalRequiresMatchingSession(t *testing.T) {
	for _, session := range []string{"owner", "foreign"} {
		t.Run(session, func(t *testing.T) {
			root := t.TempDir()
			// The pre-marker format stored the same buckets without writing .owner.
			oldPath := filepath.Join(root, "legacy", "delivery.bbolt")
			j, err := Open(Config{Path: oldPath})
			require.NoError(t, err)
			_, err = j.Append(context.Background(), Event{
				StreamID: "stream", SessionID: session, IncarnationID: "incarnation",
				HarnessGeneration: 1, Type: "message", Payload: []byte("retained"),
			})
			require.NoError(t, err)
			require.NoError(t, j.Close())
			location, err := ResolveLocation(root, "owner")
			require.NoError(t, err)
			dir := filepath.Dir(location.Path)
			require.NoError(t, os.MkdirAll(filepath.Dir(dir), 0o700))
			require.NoError(t, os.Rename(filepath.Dir(oldPath), dir))
			ownerMarker := filepath.Join(dir, ownerMarkerName)
			config := Config{Path: location.Path, ExistingOnly: true, LegacySessionID: "owner"}
			j, err = Open(config)
			if session != "owner" {
				require.ErrorIs(t, err, ErrOwnerMismatch)
				require.NoFileExists(t, ownerMarker)
				return
			}
			require.NoError(t, err)
			events, _, err := j.Replay(context.Background(), "stream", 0, 5)
			require.NoError(t, err)
			require.Len(t, events, 1)
			require.Equal(t, []byte("retained"), events[0].Payload)
			require.NoError(t, j.Close())
			require.FileExists(t, ownerMarker)
			require.NoError(t, os.Remove(ownerMarker))
			_, err = Open(config)
			require.ErrorIs(t, err, ErrJournalCorrupt, "marker loss after adoption must fail closed")
		})
	}
}

func TestCheckStorageLeavesUncommittedPreparationRetryable(t *testing.T) {
	root := t.TempDir()
	location, err := ResolveLocation(root, "owner")
	require.NoError(t, err)
	dir := filepath.Dir(location.Path)
	blockedInit := filepath.Join(dir, InitializeMarkerName)
	require.NoError(t, os.MkdirAll(blockedInit, 0o700))
	require.False(t, CheckStorage(root, "owner").Durable)
	require.NoFileExists(t, filepath.Join(dir, ownerMarkerName))
	require.NoError(t, os.Remove(blockedInit))
	require.True(t, CheckStorage(root, "owner").Durable)
	require.True(t, FreshOwnerPrepared(location.Path))
}
