package process

import (
	"os"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/stretchr/testify/require"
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
	preserved, err := os.ReadFile(path + ".unreadable-rec-1")
	require.NoError(t, err)
	require.Equal(t, "damaged", string(preserved))
}
