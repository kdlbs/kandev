package journal

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func newOwnedJournalPath(t *testing.T) string {
	t.Helper()
	location, err := ResolveLocation(t.TempDir(), "owner-1")
	require.NoError(t, err)
	require.NoError(t, PrepareFreshOwner(location.Path))
	j, err := Open(Config{Path: location.Path})
	require.NoError(t, err)
	require.NoError(t, j.Close())
	return location.Path
}

func TestJournalSetAside(t *testing.T) {
	path := newOwnedJournalPath(t)
	damaged := []byte("not a journal")
	require.NoError(t, os.WriteFile(path, damaged, 0o600))
	_, err := Open(Config{Path: path, ExistingOnly: true})
	require.True(t, IsCorrupt(err), "open error: %v", err)

	require.NoError(t, SetAsideCorrupt(path, "rec-1"))
	// A repeat after an interrupted recovery keeps the single preserved copy.
	require.NoError(t, SetAsideCorrupt(path, "rec-1"))

	kept, err := os.ReadFile(path + ".unreadable-rec-1")
	require.NoError(t, err)
	require.Equal(t, damaged, kept)
	fresh, err := Open(Config{Path: path})
	require.NoError(t, err)
	require.NoError(t, fresh.Close())
	copies, err := filepath.Glob(path + ".unreadable-*")
	require.NoError(t, err)
	require.Len(t, copies, 1)
}

func TestJournalSetAsideRefusals(t *testing.T) {
	t.Run("never overwrites a preserved copy", func(t *testing.T) {
		path := newOwnedJournalPath(t)
		require.NoError(t, os.WriteFile(path+".unreadable-rec-1", []byte("first"), 0o600))
		require.Error(t, SetAsideCorrupt(path, "rec-1"))
		kept, err := os.ReadFile(path + ".unreadable-rec-1")
		require.NoError(t, err)
		require.Equal(t, []byte("first"), kept)
	})
	t.Run("foreign owner", func(t *testing.T) {
		path := newOwnedJournalPath(t)
		require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(path), ownerMarkerName), []byte("other\n"), 0o600))
		require.Error(t, SetAsideCorrupt(path, "rec-1"))
		require.FileExists(t, path)
	})
	t.Run("storage marked lost", func(t *testing.T) {
		path := newOwnedJournalPath(t)
		require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(path), lostMarkerName), []byte("owner-1\n"), 0o600))
		require.Error(t, SetAsideCorrupt(path, "rec-1"))
		require.FileExists(t, path)
	})
	t.Run("unsafe recovery id", func(t *testing.T) {
		path := newOwnedJournalPath(t)
		require.Error(t, SetAsideCorrupt(path, "../x"))
		require.FileExists(t, path)
	})
	t.Run("other open failures are not corruption", func(t *testing.T) {
		require.False(t, IsCorrupt(ErrJournalNewerVersion))
		require.False(t, IsCorrupt(os.ErrPermission))
		require.False(t, IsCorrupt(errors.New("busy")))
	})
}
