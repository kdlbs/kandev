package process

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/config"
)

func newReclaimManager(t *testing.T, reopened bool) *Manager {
	t.Helper()
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	if reopened {
		existing, err := journal.Open(journal.Config{Path: path})
		require.NoError(t, err)
		require.NoError(t, existing.Close())
	}
	mgr := NewManager(&config.InstanceConfig{
		WorkDir: t.TempDir(), SessionID: "session", DurableJournalPath: path,
	}, newTestLogger(t))
	mgr.journalReclaim.interval = time.Millisecond
	t.Cleanup(func() { _ = mgr.StopForTeardown(context.Background()) })
	_, err := mgr.DeliveryJournal()
	require.NoError(t, err)
	return mgr
}

func TestManagerJournalReclamationGuard(t *testing.T) {
	type attempt = func(context.Context, *journal.Journal, func() bool) (journal.ReclaimResult, error)
	count := func(calls chan struct{}, result journal.ReclaimResult) attempt {
		return func(context.Context, *journal.Journal, func() bool) (journal.ReclaimResult, error) {
			calls <- struct{}{}
			return result, nil
		}
	}

	t.Run("fresh journal", func(t *testing.T) {
		mgr := newReclaimManager(t, false)
		calls := make(chan struct{}, journalReclaimAttempts)
		mgr.journalReclaim.reclaim = count(calls, journal.ReclaimResult{Outcome: journal.ReclaimCompacted})
		mgr.StartJournalReclamation()
		mgr.journalReclaim.wg.Wait()
		require.Empty(t, calls)
	})

	t.Run("one successful attempt", func(t *testing.T) {
		mgr := newReclaimManager(t, true)
		calls := make(chan struct{}, journalReclaimAttempts)
		mgr.journalReclaim.reclaim = count(calls, journal.ReclaimResult{Outcome: journal.ReclaimCompacted})
		mgr.StartJournalReclamation()
		mgr.StartJournalReclamation()
		mgr.journalReclaim.wg.Wait()
		require.Len(t, calls, 1)
	})

	t.Run("bounded retries", func(t *testing.T) {
		mgr := newReclaimManager(t, true)
		calls := make(chan struct{}, journalReclaimAttempts)
		mgr.journalReclaim.reclaim = count(calls, journal.ReclaimResult{Outcome: journal.ReclaimChanged})
		mgr.StartJournalReclamation()
		mgr.journalReclaim.wg.Wait()
		require.NotEmpty(t, calls)
		require.Less(t, len(calls), journalReclaimAttempts)
	})

	t.Run("defers to foreground work but not to a stream", func(t *testing.T) {
		mgr := newReclaimManager(t, true)
		calls := make(chan struct{}, 1)
		mgr.journalReclaim.reclaim = count(calls, journal.ReclaimResult{Outcome: journal.ReclaimCompacted})
		_, releaseStream, err := mgr.BeginAgentStream(t.Context())
		require.NoError(t, err)
		defer releaseStream()
		_, release, err := mgr.BeginOwnedOperation(t.Context())
		require.NoError(t, err)
		defer release()
		deliveryJournal, err := mgr.DeliveryJournal()
		require.NoError(t, err)
		quiet, err := deliveryJournal.LastTransactionID()
		require.NoError(t, err)

		require.False(t, mgr.attemptJournalReclamation(t.Context(), &quiet))
		require.Empty(t, calls)
		release()
		_, err = deliveryJournal.Append(t.Context(), journal.Event{
			SessionID: "session", StreamID: "stream", Type: "message", Payload: []byte(`{}`),
		})
		require.NoError(t, err)
		require.False(t, mgr.attemptJournalReclamation(t.Context(), &quiet), "a recent write must defer")
		require.Empty(t, calls)
		require.True(t, mgr.attemptJournalReclamation(t.Context(), &quiet))
		require.Len(t, calls, 1)
	})

	t.Run("foreground admission waits for active reclamation", func(t *testing.T) {
		mgr := newReclaimManager(t, true)
		entered := make(chan struct{})
		proceed := make(chan struct{})
		var openOnce sync.Once
		open := func() { openOnce.Do(func() { close(proceed) }) }
		defer open()
		swapAllowed := make(chan bool, 1)
		mgr.journalReclaim.reclaim = func(ctx context.Context, _ *journal.Journal, allowSwap func() bool) (journal.ReclaimResult, error) {
			swapAllowed <- allowSwap()
			close(entered)
			select {
			case <-proceed:
				return journal.ReclaimResult{Outcome: journal.ReclaimCompacted}, nil
			case <-ctx.Done():
				return journal.ReclaimResult{Outcome: journal.ReclaimCancelled}, ctx.Err()
			}
		}
		deliveryJournal, err := mgr.DeliveryJournal()
		require.NoError(t, err)
		quiet, err := deliveryJournal.LastTransactionID()
		require.NoError(t, err)
		done := make(chan bool, 1)
		go func() { done <- mgr.attemptJournalReclamation(t.Context(), &quiet) }()
		<-entered
		require.True(t, <-swapAllowed)
		canceled, cancel := context.WithCancel(t.Context())
		cancel()
		_, releaseBlocked, err := mgr.BeginOwnedOperation(canceled)
		require.ErrorIs(t, err, context.Canceled)
		require.Nil(t, releaseBlocked)
		_, releaseStream, err := mgr.BeginAgentStream(t.Context())
		require.NoError(t, err)
		releaseStream()
		open()
		require.True(t, <-done)
		_, release, err := mgr.BeginOwnedOperation(t.Context())
		require.NoError(t, err)
		release()
	})

	t.Run("teardown cancels preparation and starts nothing", func(t *testing.T) {
		mgr := newReclaimManager(t, true)
		entered := make(chan struct{})
		mgr.journalReclaim.reclaim = func(ctx context.Context, _ *journal.Journal, _ func() bool) (journal.ReclaimResult, error) {
			close(entered)
			<-ctx.Done()
			return journal.ReclaimResult{Outcome: journal.ReclaimCancelled}, ctx.Err()
		}
		mgr.StartJournalReclamation()
		<-entered
		require.NoError(t, mgr.StopForTeardown(t.Context()))

		stopped := newReclaimManager(t, true)
		calls := make(chan struct{}, 1)
		stopped.journalReclaim.reclaim = count(calls, journal.ReclaimResult{Outcome: journal.ReclaimCompacted})
		require.NoError(t, stopped.StopForTeardown(t.Context()))
		stopped.StartJournalReclamation()
		stopped.journalReclaim.wg.Wait()
		require.Empty(t, calls)
	})
}
