package process

import (
	"context"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/journal"
)

const (
	journalReclaimInterval = 30 * time.Second
	journalReclaimAttempts = 10
)

// journalReclaimer owns the single reclamation opportunity of a journal that
// existed before this manager opened it.
type journalReclaimer struct {
	reopened bool
	interval time.Duration
	reclaim  func(context.Context, *journal.Journal) (journal.ReclaimResult, error)
	start    sync.Once
	wg       sync.WaitGroup
}

func newJournalReclaimer() journalReclaimer {
	return journalReclaimer{
		interval: journalReclaimInterval,
		reclaim: func(ctx context.Context, deliveryJournal *journal.Journal) (journal.ReclaimResult, error) {
			return deliveryJournal.ReclaimSmall(ctx)
		},
	}
}

// SetJournalReclamationInterval overrides the idle interval before
// StartJournalReclamation is called.
func (m *Manager) SetJournalReclamationInterval(interval time.Duration) {
	m.journalReclaim.interval = interval
}

// StartJournalReclamation schedules one background reclamation of a reopened
// journal. It returns immediately. Instance teardown cancels and drains it.
func (m *Manager) StartJournalReclamation() {
	if !m.journalReclaim.reopened {
		return
	}
	m.journalReclaim.start.Do(func() {
		m.admissionMu.Lock()
		defer m.admissionMu.Unlock()
		if m.stopping {
			return
		}
		m.journalReclaim.wg.Add(1)
		go m.runJournalReclamation(m.lifetimeCtx)
	})
}

func (m *Manager) runJournalReclamation(ctx context.Context) {
	defer m.journalReclaim.wg.Done()
	timer := time.NewTimer(m.journalReclaim.interval)
	defer timer.Stop()
	lastTxID := -1
	for range journalReclaimAttempts {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if m.attemptJournalReclamation(ctx, &lastTxID) {
			return
		}
		timer.Reset(m.journalReclaim.interval)
	}
}

// attemptJournalReclamation reports whether the opportunity is finished. The
// journal must stay unchanged for one interval before it is copied.
func (m *Manager) attemptJournalReclamation(ctx context.Context, lastTxID *int) bool {
	deliveryJournal, err := m.DeliveryJournal()
	if err != nil {
		return true
	}
	txID, err := deliveryJournal.LastTransactionID()
	if err != nil {
		return true
	}
	if txID != *lastTxID || m.hasForegroundOperation() {
		*lastTxID = txID
		return false
	}
	operationCtx, release, err := m.BeginOwnedOperation(ctx)
	if err != nil {
		return true
	}
	defer release()
	result, err := m.journalReclaim.reclaim(operationCtx, deliveryJournal)
	if err == nil && result.Retryable() {
		*lastTxID = -1
		return false
	}
	switch {
	case err != nil && operationCtx.Err() == nil:
		m.logger.Warn("delivery journal reclamation failed", zap.Error(err))
	case result.Outcome == journal.ReclaimCompacted:
		m.logger.Info("reclaimed delivery journal space", zap.Int64("bytes", result.ReclaimedBytes))
	}
	return true
}

func (m *Manager) hasForegroundOperation() bool {
	m.admissionMu.Lock()
	defer m.admissionMu.Unlock()
	return m.admissionCount > m.agentStreamAdmissions
}
