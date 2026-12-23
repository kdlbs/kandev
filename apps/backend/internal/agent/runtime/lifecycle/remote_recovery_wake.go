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
	results map[string]RemoteRecoveryForegroundResult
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

func (m *Manager) joinRemoteSpriteWake(
	ctx context.Context,
	entry *remoteRecoveryRetry,
	probe foregroundRecoveryProbe,
	result RemoteRecoveryForegroundResult,
) (RemoteRecoveryForegroundResult, error) {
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
			results: make(map[string]RemoteRecoveryForegroundResult),
		}
		m.remoteWakes[probe.Key] = op
	}
	op.waiters[waiter] = struct{}{}
	m.remoteWakeMu.Unlock()
	if created {
		go m.runRemoteSpriteWake(op, probe)
	}
	select {
	case <-op.done:
		m.remoteWakeMu.Lock()
		outcome := op.results[waiter.sessionID]
		m.remoteWakeMu.Unlock()
		if outcome.Checked {
			return outcome, nil
		}
		return result, nil
	case <-ctx.Done():
		m.removeRemoteWakeWaiter(op, waiter)
		return result, ctx.Err()
	}
}

func (m *Manager) removeRemoteWakeWaiter(op *remoteWakeOperation, waiter *remoteWakeWaiter) {
	if op == nil || waiter == nil {
		return
	}
	m.remoteWakeMu.Lock()
	if m.remoteWakes[op.key] == op {
		delete(op.waiters, waiter)
		if len(op.waiters) == 0 {
			delete(m.remoteWakes, op.key)
			op.cancel()
		}
	}
	m.remoteWakeMu.Unlock()
}

func (m *Manager) runRemoteSpriteWake(op *remoteWakeOperation, probe foregroundRecoveryProbe) {
	defer func() {
		op.cancel()
		close(op.done)
	}()
	if op.ctx.Err() != nil {
		return
	}
	if err := probe.Wake(op.ctx); err != nil {
		if op.ctx.Err() != nil {
			return
		}
		reason := classifyRemoteRecoveryReason(err, remoteRecoveryStageAttach)
		if reason == "" {
			reason = RemoteRecoveryReasonProviderUnavailable
		}
		m.finishRemoteWakeWithReason(op, reason)
		return
	}
	if op.ctx.Err() != nil {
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
			m.retryRemoteRecovery(op.ctx, entry)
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

func (m *Manager) finishRemoteWakeWithReason(op *remoteWakeOperation, reason string) {
	m.remoteWakeMu.Lock()
	waiters := make([]*remoteWakeWaiter, 0, len(op.waiters))
	for waiter := range op.waiters {
		waiters = append(waiters, waiter)
	}
	m.remoteWakeMu.Unlock()
	m.remoteRecoveryMu.Lock()
	entries := make([]*remoteRecoveryRetry, 0, len(waiters))
	for _, waiter := range waiters {
		entry := m.remoteRecoveryPending[waiter.sessionID]
		if entry != nil && entry.record != nil && entry.record.AgentExecutionID == waiter.executionID {
			entries = append(entries, entry)
		}
	}
	m.remoteRecoveryMu.Unlock()
	for _, entry := range entries {
		m.recordRemoteRecoveryProgress(entry, RemoteRecoveryStageChecking, reason)
	}
	m.remoteWakeMu.Lock()
	for _, waiter := range waiters {
		op.results[waiter.sessionID] = RemoteRecoveryForegroundResult{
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
	m.remoteWakeMu.Lock()
	waiters := make([]*remoteWakeWaiter, 0, len(op.waiters))
	for waiter := range op.waiters {
		waiters = append(waiters, waiter)
	}
	m.remoteWakeMu.Unlock()
	for _, waiter := range waiters {
		entry := matched[waiter.sessionID]
		if entry == nil {
			op.results[waiter.sessionID] = RemoteRecoveryForegroundResult{
				Checked: true, Attached: false, Reason: RemoteRecoveryReasonOwnerMismatch,
			}
			continue
		}
		attached, reason := m.foregroundResultAfterCheck(entry)
		op.results[waiter.sessionID] = RemoteRecoveryForegroundResult{
			Checked: true, Attached: attached, Reason: reason,
		}
	}
}

var errRemoteWakeUnavailable = errors.New("remote wake is unavailable")
