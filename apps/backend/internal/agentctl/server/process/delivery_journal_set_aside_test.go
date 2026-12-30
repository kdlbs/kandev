package process

import (
	"os"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/stretchr/testify/require"
	bolt "go.etcd.io/bbolt"
)

func TestJournalSetAsideOnInstanceStart(t *testing.T) {
	location, err := journal.ResolveLocation(t.TempDir(), "owner-1")
	require.NoError(t, err)
	path := location.Path
	initialize, existing := true, false
	start := func(initializeFlag *bool, setAsideID string) *Manager {
		m := NewManager(&config.InstanceConfig{
			DurableJournalPath: path, DurableJournalInitialize: initializeFlag,
			DeliveryJournalSetAsideID: setAsideID, SessionID: "session", WorkDir: t.TempDir(),
		}, newTestLogger(t))
		t.Cleanup(func() { require.NoError(t, m.closeDeliveryJournal()) })
		return m
	}
	require.NoError(t, start(&initialize, "").closeDeliveryJournal())
	require.NoError(t, os.WriteFile(path, []byte("damaged"), 0o600))

	blocked := start(&existing, "")
	_, err = blocked.DeliveryJournal()
	require.True(t, journal.IsCorrupt(err))
	unchanged, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "damaged", string(unchanged))

	recovered := start(&existing, "rec-1")
	require.True(t, recovered.DeliveryCapability().Durable)
	require.False(t, recovered.journalReclaim.reopened, "a replacement is a fresh journal")
	preserved, err := os.ReadFile(path + ".unreadable-rec-1")
	require.NoError(t, err)
	require.Equal(t, "damaged", string(preserved))

	// A crash after the set-aside leaves no journal for the retained owner.
	require.NoError(t, recovered.closeDeliveryJournal())
	require.NoError(t, journal.SetAsideCorrupt(path, "rec-2"))
	require.False(t, start(&existing, "").DeliveryCapability().Durable)
	require.True(t, start(&existing, "rec-2").DeliveryCapability().Durable)
}

func TestJournalSetAsideRefusedOnInstanceStart(t *testing.T) {
	setUp := func(t *testing.T) (string, func() *Manager) {
		location, err := journal.ResolveLocation(t.TempDir(), "owner-1")
		require.NoError(t, err)
		require.NoError(t, journal.PrepareFreshOwner(location.Path))
		created, err := journal.Open(journal.Config{Path: location.Path})
		require.NoError(t, err)
		require.NoError(t, created.Close())
		existing := false
		return location.Path, func() *Manager {
			m := NewManager(&config.InstanceConfig{
				DurableJournalPath: location.Path, DurableJournalInitialize: &existing,
				DeliveryJournalSetAsideID: "rec-1", SessionID: "session", WorkDir: t.TempDir(),
			}, newTestLogger(t))
			t.Cleanup(func() { require.NoError(t, m.closeDeliveryJournal()) })
			return m
		}
	}
	requireUntouched := func(t *testing.T, path string, m *Manager) error {
		require.False(t, m.DeliveryCapability().Durable)
		require.NoFileExists(t, path+".unreadable-rec-1")
		require.FileExists(t, path)
		_, err := m.DeliveryJournal()
		require.Error(t, err)
		return err
	}

	t.Run("locked", func(t *testing.T) {
		path, start := setUp(t)
		holder, err := journal.Open(journal.Config{Path: path})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, holder.Close()) })
		require.False(t, journal.IsCorrupt(requireUntouched(t, path, start())))
	})
	t.Run("newer version", func(t *testing.T) {
		path, start := setUp(t)
		db, err := bolt.Open(path, 0o600, nil)
		require.NoError(t, err)
		require.NoError(t, db.Update(func(tx *bolt.Tx) error {
			return tx.Bucket([]byte("meta")).Put([]byte("version"), []byte{0xff, 0, 0, 0})
		}))
		require.NoError(t, db.Close())
		require.ErrorIs(t, requireUntouched(t, path, start()), journal.ErrJournalNewerVersion)
	})
	t.Run("preserved copy already exists", func(t *testing.T) {
		path, start := setUp(t)
		require.NoError(t, os.WriteFile(path, []byte("damaged"), 0o600))
		require.NoError(t, os.WriteFile(path+".unreadable-rec-1", []byte("first"), 0o600))
		_, err := start().DeliveryJournal()
		require.True(t, journal.IsCorrupt(err))
		require.ErrorContains(t, err, "preserved journal already exists")
	})
}
