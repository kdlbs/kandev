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
	key     string
	ctx     context.Context
	cancel  context.CancelFunc
	done    chan struct{}
	waiters map[*remoteWakeWaiter]struct{}
	results map[*remoteWakeWaiter]RemoteRecoveryForegroundResult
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
	if !m.remoteRecoveryWakeEntryCurrent(entry) {
		return result, nil
	}
	m.advanceRemoteRecoveryProgress(entry, RemoteRecoveryStageWaking)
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
	op.cancel()
	m.remoteWakeMu.Lock()
	if m.remoteWakes[op.key] == op {
		delete(m.remoteWakes, op.key)
	}
	m.remoteWakeMu.Unlock()
	close(op.done)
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

func (m *Manager) remoteWakeWaiters(op *remoteWakeOperation) []*remoteWakeWaiter {
	m.remoteWakeMu.Lock()
	defer m.remoteWakeMu.Unlock()
	waiters := make([]*remoteWakeWaiter, 0, len(op.waiters))
	for waiter := range op.waiters {
		waiters = append(waiters, waiter)
	}
	return waiters
}

func (m *Manager) finishRemoteWakeWithReason(op *remoteWakeOperation, reason string) {
	waiters := m.remoteWakeWaiters(op)
	m.remoteRecoveryMu.Lock()
	entries := make(map[*remoteWakeWaiter]*remoteRecoveryRetry, len(waiters))
	unique := make(map[*remoteRecoveryRetry]struct{}, len(waiters))
	for _, waiter := range waiters {
		entry := m.remoteRecoveryPending[waiter.sessionID]
		if entry != nil && entry.record != nil && entry.record.AgentExecutionID == waiter.executionID {
			entries[waiter] = entry
			unique[entry] = struct{}{}
		}
	}
	m.remoteRecoveryMu.Unlock()
	for entry := range unique {
		m.recordRemoteRecoveryProgress(entry, RemoteRecoveryStageChecking, reason)
	}
	m.remoteWakeMu.Lock()
	for _, waiter := range waiters {
		if _, waiting := op.waiters[waiter]; !waiting {
			continue
		}
		op.results[waiter] = RemoteRecoveryForegroundResult{
			Checked: true, Attached: false, Reason: reason,
		}
	}
	m.remoteWakeMu.Unlock()
}

func (m *Manager) finishRemoteWakeResults(op *remoteWakeOperation, entries []*remoteRecoveryRetry) {
	matched := make(map[string]*remoteRecoveryRetry, len(entries))
	for _, entry := range entries {
		if entry != nil && entry.record != nil {
			matched[entry.record.SessionID] = entry
		}
	}
	waiters := m.remoteWakeWaiters(op)
	outcomes := make(map[*remoteWakeWaiter]RemoteRecoveryForegroundResult, len(waiters))
	for _, waiter := range waiters {
		entry := matched[waiter.sessionID]
		if entry == nil || entry.record.AgentExecutionID != waiter.executionID {
			outcomes[waiter] = RemoteRecoveryForegroundResult{
				Checked: true, Attached: false, Reason: RemoteRecoveryReasonOwnerMismatch,
			}
			continue
		}
		attached, reason := m.foregroundResultAfterCheck(entry)
		outcomes[waiter] = RemoteRecoveryForegroundResult{
			Checked: true, Attached: attached, Reason: reason,
		}
	}
	m.remoteWakeMu.Lock()
	for waiter, outcome := range outcomes {
		if _, waiting := op.waiters[waiter]; waiting {
			op.results[waiter] = outcome
		}
	}
	m.remoteWakeMu.Unlock()
}

var errRemoteWakeUnavailable = errors.New("remote wake is unavailable")
