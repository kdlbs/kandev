package lifecycle

import (
	"context"
	"errors"
	"sync"

	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/task/models"
)

type foregroundRecoveryProbeState string

const (
	foregroundRecoveryActive  foregroundRecoveryProbeState = "active"
	foregroundRecoveryCold    foregroundRecoveryProbeState = "cold"
	foregroundRecoveryMissing foregroundRecoveryProbeState = "missing"
	foregroundRecoveryUnknown foregroundRecoveryProbeState = "unknown"
)

// foregroundRecoveryProbe is one authorized read-only classification. Wake is
// non-nil only for a confirmed cold Sprite using its existing command transport.
type foregroundRecoveryProbe struct {
	State  foregroundRecoveryProbeState
	Key    string
	Reason string
	Wake   func(context.Context) error
}

type foregroundRemoteRecoveryProber interface {
	ProbeForegroundRecovery(ctx context.Context, record *models.ExecutorRunning) (foregroundRecoveryProbe, error)
}

type remoteWakeWaiter struct {
	sessionID   string
	executionID string
}

type remoteWakeOperation struct {
	key        string
	ctx        context.Context
	cancel     context.CancelFunc
	done       chan struct{}
	waiters    map[*remoteWakeWaiter]struct{}
	results    map[*remoteWakeWaiter]RemoteRecoveryForegroundResult
	finishOnce sync.Once
}

func (m *Manager) requestForegroundSpriteRecovery(
	ctx context.Context,
	entry *remoteRecoveryRetry,
	snapshot *RemoteRecoverySnapshot,
	probe foregroundRecoveryProbe,
	result RemoteRecoveryForegroundResult,
) (RemoteRecoveryForegroundResult, error) {
	switch probe.State {
	case foregroundRecoveryActive:
		return m.requestForegroundImmediateRetry(ctx, entry, snapshot, result)
	case foregroundRecoveryCold:
		if probe.Wake == nil {
			result.Reason = RemoteRecoveryReasonProviderUnavailable
			m.recordRemoteRecoveryProgress(entry, RemoteRecoveryStageChecking, result.Reason)
			return result, nil
		}
		return m.joinRemoteSpriteWake(ctx, entry, probe, result)
	case foregroundRecoveryMissing:
		result.Reason = RemoteRecoveryReasonProviderMissing
		m.recordRemoteRecoveryProgress(entry, RemoteRecoveryStageChecking, result.Reason)
		return result, nil
	default:
		result.Reason = probe.Reason
		if result.Reason == "" {
			result.Reason = RemoteRecoveryReasonControllerUnavailable
		}
		m.recordRemoteRecoveryProgress(entry, RemoteRecoveryStageChecking, result.Reason)
		return result, nil
	}
}

func (m *Manager) remoteRecoveryWakeEntryCurrent(entry *remoteRecoveryRetry) bool {
	if entry == nil || entry.record == nil {
		return false
	}
	m.remoteRecoveryMu.Lock()
	defer m.remoteRecoveryMu.Unlock()
	return m.remoteRecoveryPending[entry.record.SessionID] == entry && !entry.stopRequested
}

func (m *Manager) joinRemoteSpriteWake(
	ctx context.Context,
	entry *remoteRecoveryRetry,
	probe foregroundRecoveryProbe,
	result RemoteRecoveryForegroundResult,
) (RemoteRecoveryForegroundResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if !m.remoteRecoveryWakeEntryCurrent(entry) {
		return result, nil
	}
	waiter := &remoteWakeWaiter{sessionID: entry.record.SessionID, executionID: entry.record.AgentExecutionID}
	m.remoteWakeMu.Lock()
	if m.remoteWakes == nil {
		m.remoteWakes = make(map[string]*remoteWakeOperation)
	}
	op := m.remoteWakes[probe.Key]
	created := op == nil
	if created {
		base := context.Background()
		if m.stopContext != nil {
			base = m.stopContext
		}
		opCtx, cancel := context.WithTimeout(base, constants.AgentLaunchTimeout)
		op = &remoteWakeOperation{
			key: probe.Key, ctx: opCtx, cancel: cancel, done: make(chan struct{}),
			waiters: make(map[*remoteWakeWaiter]struct{}),
			results: make(map[*remoteWakeWaiter]RemoteRecoveryForegroundResult),
		}
		m.remoteWakes[probe.Key] = op
	}
	op.waiters[waiter] = struct{}{}
	m.remoteWakeMu.Unlock()
	if created {
		m.advanceRemoteRecoveryProgress(entry, RemoteRecoveryStageWaking)
		go m.runRemoteSpriteWake(op, probe)
	}
	defer m.removeRemoteWakeWaiter(op, waiter)
	select {
	case <-op.done:
		m.remoteWakeMu.Lock()
		outcome, recorded := op.results[waiter]
		m.remoteWakeMu.Unlock()
		if recorded && outcome.Checked {
			return outcome, nil
		}
		return result, nil
	case <-ctx.Done():
		return result, ctx.Err()
	}
}

func (m *Manager) removeRemoteWakeWaiter(op *remoteWakeOperation, waiter *remoteWakeWaiter) {
	if op == nil || waiter == nil {
		return
	}
	m.remoteWakeMu.Lock()
	delete(op.waiters, waiter)
	delete(op.results, waiter)
	if m.remoteWakes[op.key] == op && len(op.waiters) == 0 {
		delete(m.remoteWakes, op.key)
		op.cancel()
	}
	m.remoteWakeMu.Unlock()
}

func (m *Manager) completeRemoteWakeOperation(op *remoteWakeOperation) {
	if op == nil {
		return
	}
	m.remoteWakeMu.Lock()
	m.closeRemoteWakeOperationLocked(op)
	m.remoteWakeMu.Unlock()
}

func (m *Manager) closeRemoteWakeOperationLocked(op *remoteWakeOperation) {
	if m.remoteWakes[op.key] == op {
		delete(m.remoteWakes, op.key)
	}
	op.cancel()
	op.finishOnce.Do(func() { close(op.done) })
}

func (m *Manager) currentRemoteWakeEntry(waiter *remoteWakeWaiter) *remoteRecoveryRetry {
	if waiter == nil {
		return nil
	}
	m.remoteRecoveryMu.Lock()
	defer m.remoteRecoveryMu.Unlock()
	entry := m.remoteRecoveryPending[waiter.sessionID]
	if entry == nil || entry.record == nil || entry.stopRequested || entry.record.AgentExecutionID != waiter.executionID {
		return nil
	}
	return entry
}

func (m *Manager) runRemoteSpriteWake(op *remoteWakeOperation, probe foregroundRecoveryProbe) {
	defer m.completeRemoteWakeOperation(op)
	if err := op.ctx.Err(); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			m.finishRemoteWakeWithReason(op, RemoteRecoveryReasonProviderTimeout)
		}
		return
	}
	err := probe.Wake(op.ctx)
	if err != nil {
		if contextErr := op.ctx.Err(); contextErr != nil {
			if errors.Is(contextErr, context.DeadlineExceeded) {
				m.finishRemoteWakeWithReason(op, RemoteRecoveryReasonProviderTimeout)
			}
			return
		}
		reason := classifyRemoteRecoveryReason(err, remoteRecoveryStageAttach)
		if reason == "" {
			reason = RemoteRecoveryReasonProviderUnavailable
		}
		m.finishRemoteWakeWithReason(op, reason)
		return
	}
	if err := op.ctx.Err(); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			m.finishRemoteWakeWithReason(op, RemoteRecoveryReasonProviderTimeout)
		}
		return
	}
	entries := m.pendingRemoteRecoveryEntriesForKey(op.key)
	for _, entry := range entries {
		m.advanceRemoteRecoveryProgress(entry, RemoteRecoveryStageChecking)
	}
	var wg sync.WaitGroup
	for _, entry := range entries {
		entry := entry
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = m.joinAndRetryRemoteRecovery(op.ctx, entry)
		}()
	}
	wg.Wait()
	m.finishRemoteWakeResults(op, entries)
}

func (m *Manager) pendingRemoteRecoveryEntriesForKey(key string) []*remoteRecoveryRetry {
	m.remoteRecoveryMu.Lock()
	defer m.remoteRecoveryMu.Unlock()
	entries := make([]*remoteRecoveryRetry, 0)
	for _, entry := range m.remoteRecoveryPending {
		if entry == nil || entry.record == nil || entry.snapshot == nil {
			continue
		}
		if remoteRecoveryWakeKey(entry.snapshot, entry.record) == key {
			entries = append(entries, entry)
		}
	}
	return entries
}

func (m *Manager) removedRemoteWakeResult(waiter *remoteWakeWaiter) RemoteRecoveryForegroundResult {
	// An independent retry may have attached this owner while the shared wake was settling.
	if m.pendingRemoteRecoveryForSession(waiter.sessionID) == nil {
		if execution, ok := m.executionStore.GetBySessionID(waiter.sessionID); ok && execution.ID == waiter.executionID {
			return RemoteRecoveryForegroundResult{Checked: true, Attached: true}
		}
	}
	return RemoteRecoveryForegroundResult{Checked: true, Reason: RemoteRecoveryReasonOwnerMismatch}
}

func (m *Manager) finishRemoteWakeWithReason(op *remoteWakeOperation, reason string) {
	m.finishRemoteWakeWaiters(op, func(waiter *remoteWakeWaiter) RemoteRecoveryForegroundResult {
		entry := m.currentRemoteWakeEntry(waiter)
		if entry == nil {
			return m.removedRemoteWakeResult(waiter)
		}
		m.recordRemoteRecoveryProgress(entry, RemoteRecoveryStageChecking, reason)
		return RemoteRecoveryForegroundResult{Checked: true, Reason: reason}
	})
}

func (m *Manager) finishRemoteWakeResults(op *remoteWakeOperation, entries []*remoteRecoveryRetry) {
	checked := make(map[remoteWakeIdentity]*remoteRecoveryRetry, len(entries))
	for _, entry := range entries {
		if entry != nil && entry.record != nil {
			checked[remoteWakeIdentity{
				sessionID: entry.record.SessionID, executionID: entry.record.AgentExecutionID,
			}] = entry
		}
	}
	m.finishRemoteWakeWaiters(op, func(waiter *remoteWakeWaiter) RemoteRecoveryForegroundResult {
		identity := remoteWakeIdentity{waiter.sessionID, waiter.executionID}
		entry, found := checked[identity]
		if !found {
			entry = m.currentRemoteWakeEntry(waiter)
			if entry == nil {
				return m.removedRemoteWakeResult(waiter)
			}
			if remoteRecoveryWakeKey(entry.snapshot, entry.record) != op.key {
				return RemoteRecoveryForegroundResult{Checked: true, Reason: RemoteRecoveryReasonOwnerMismatch}
			}
			m.advanceRemoteRecoveryProgress(entry, RemoteRecoveryStageChecking)
			if op.ctx.Err() == nil {
				_ = m.joinAndRetryRemoteRecovery(op.ctx, entry)
			}
			checked[identity] = entry
		}
		return m.remoteWakeResultAfterCheck(waiter, entry)
	})
}

func (m *Manager) finishRemoteWakeWaiters(
	op *remoteWakeOperation,
	resultFor func(*remoteWakeWaiter) RemoteRecoveryForegroundResult,
) {
	outcomes := make(map[*remoteWakeWaiter]RemoteRecoveryForegroundResult)
	for {
		m.remoteWakeMu.Lock()
		batch := missingRemoteWakeOutcomes(op, outcomes)
		if len(batch) == 0 {
			for waiter, outcome := range outcomes {
				if _, waiting := op.waiters[waiter]; waiting {
					op.results[waiter] = outcome
				}
			}
			m.closeRemoteWakeOperationLocked(op)
			m.remoteWakeMu.Unlock()
			return
		}
		m.remoteWakeMu.Unlock()
		for _, waiter := range batch {
			outcomes[waiter] = resultFor(waiter)
		}
	}
}

type remoteWakeIdentity struct {
	sessionID   string
	executionID string
}

func missingRemoteWakeOutcomes(
	op *remoteWakeOperation,
	outcomes map[*remoteWakeWaiter]RemoteRecoveryForegroundResult,
) []*remoteWakeWaiter {
	batch := make([]*remoteWakeWaiter, 0)
	for waiter := range op.waiters {
		if _, ok := outcomes[waiter]; ok {
			continue
		}
		batch = append(batch, waiter)
	}
	return batch
}

func (m *Manager) remoteWakeResultAfterCheck(
	waiter *remoteWakeWaiter,
	entry *remoteRecoveryRetry,
) RemoteRecoveryForegroundResult {
	if entry == nil || entry.record == nil || entry.record.AgentExecutionID != waiter.executionID {
		return RemoteRecoveryForegroundResult{Checked: true, Reason: RemoteRecoveryReasonOwnerMismatch}
	}
	current := m.pendingRemoteRecoveryForSession(waiter.sessionID)
	if current != nil && current.record.AgentExecutionID != waiter.executionID {
		return RemoteRecoveryForegroundResult{Checked: true, Reason: RemoteRecoveryReasonOwnerMismatch}
	}
	if execution, tracked := m.executionStore.GetBySessionID(waiter.sessionID); tracked {
		if execution.ID != waiter.executionID {
			return RemoteRecoveryForegroundResult{Checked: true, Reason: RemoteRecoveryReasonOwnerMismatch}
		}
		return RemoteRecoveryForegroundResult{Checked: true, Attached: true}
	}
	if current == nil {
		return RemoteRecoveryForegroundResult{Checked: true}
	}
	if progress := m.RemoteRecoveryProgress(waiter.sessionID, waiter.executionID); progress != nil {
		return RemoteRecoveryForegroundResult{Checked: true, Reason: progress.Reason}
	}
	return RemoteRecoveryForegroundResult{Checked: true, Reason: RemoteRecoveryReasonRecoveryBlocked}
}
