//go:build !windows

package instance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/process"
)

func TestJournalReclamationAfterPublication(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	owner, err := journal.Open(journal.Config{Path: path})
	require.NoError(t, err)
	event := journal.Event{SessionID: "session", StreamID: "stream", Type: "message"}
	for range 24 {
		event.Payload = []byte(`"` + strings.Repeat("x", 60_000) + `"`)
		_, err = owner.Append(t.Context(), event)
		require.NoError(t, err)
	}
	require.NoError(t, owner.Acknowledge(t.Context(), "stream", 23))
	require.NoError(t, owner.Close())
	before, err := os.Stat(path)
	require.NoError(t, err)

	mgr := newConcurrencyTestManager(t, 1)
	const id = "reclaim"
	var releaseAdmission func()
	mgr.afterTrackerStart = func() {
		mgr.mu.RLock()
		procMgr := mgr.provisional[id].procMgr.(*process.Manager)
		mgr.mu.RUnlock()
		procMgr.SetJournalReclamationInterval(50 * time.Millisecond)
		var err error
		_, releaseAdmission, err = procMgr.BeginOwnedOperation(t.Context())
		require.NoError(t, err)
	}
	request := &CreateRequest{
		ID: id, SessionID: "session", WorkspacePath: t.TempDir(), DurableJournalPath: path,
	}
	_, err = mgr.CreateInstance(t.Context(), request)
	require.NoError(t, err)
	require.NotNil(t, releaseAdmission)
	defer func() { releaseAdmission() }()
	published, err := os.Stat(path)
	require.NoError(t, err)
	require.True(t, os.SameFile(before, published), "publication must not wait for reclamation")

	releaseAdmission()
	require.Eventually(t, func() bool {
		info, err := os.Stat(path)
		return err == nil && !os.SameFile(before, info) && info.Size() < before.Size()
	}, 10*time.Second, 10*time.Millisecond)
	require.NoError(t, mgr.StopInstance(t.Context(), id))

	reopened, err := journal.Open(journal.Config{Path: path})
	require.NoError(t, err)
	defer func() { _ = reopened.Close() }()
	events, _, err := reopened.Replay(t.Context(), "stream", 23, 10)
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.EqualValues(t, 24, events[0].Sequence)
}
