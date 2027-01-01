package acp

import (
	"context"
	"errors"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types"
)

func (a *Adapter) ProviderMCPReplacementSupported() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if !shared.ProviderWorkloadProbeSupported() || a.cfg == nil || a.agentInfo == nil ||
		(a.capabilities.SessionCapabilities.Resume == nil && !a.capabilities.LoadSession) {
		return false
	}
	if a.agentID == types.ProjectMCPDeliveryAgentPi {
		return validProjectMCPDelivery(a.cfg.ProjectMCPDelivery) != nil
	}
	return a.cfg.ProjectMCPDelivery == nil && effectiveMcpCapabilities(a.capabilities.McpCapabilities, a.cfg).Http
}

func (a *Adapter) ProviderMCPReplacementReady(ctx context.Context) error {
	// An update that starts an OMP job can still be queued after its prompt ended.
	if a.tracksOMPJobs() && !a.syncNotifQueueThenBounded(ctx, ompUpdateDrainTimeout, nil) {
		return errors.New("provider updates are pending")
	}
	a.mu.RLock()
	id := a.sessionID
	busy := a.closed || a.acpConn == nil || a.isLoadingSession || id == "" || len(a.pendingWakeups) > 0 ||
		a.sessionHasUnresolvedBackgroundWorkLocked(id)
	a.mu.RUnlock()
	a.promptTurnMu.Lock()
	busy = busy || a.promptTurn != nil || a.pendingPromptAdmissions > 0 || a.scheduledTurn != nil
	a.promptTurnMu.Unlock()
	a.asyncTurnMu.Lock()
	busy = busy || a.asyncTurnFinalizers[id] != nil
	a.asyncTurnMu.Unlock()
	a.wakeup.mu.Lock()
	busy = busy || a.wakeup.timer != nil
	a.wakeup.mu.Unlock()
	if busy {
		return errors.New("provider work is active")
	}
	return nil
}

// RecordedProviderSettlementStart returns the first prompt or session
// attachment observed by this ACP adapter process for the named session.
func (a *Adapter) RecordedProviderSettlementStart(id string) (time.Time, bool) {
	a.asyncTurnMu.Lock()
	defer a.asyncTurnMu.Unlock()
	start, ok := a.providerSettlementStartedAt[id]
	return start, ok && !start.IsZero()
}

func (a *Adapter) recordProviderSettlementStart(id string) {
	if id == "" {
		return
	}
	a.asyncTurnMu.Lock()
	defer a.asyncTurnMu.Unlock()
	if _, recorded := a.providerSettlementStartedAt[id]; !recorded {
		a.providerSettlementStartedAt[id] = time.Now()
	}
}

// LoadSession sends the complete filtered server list with the named resume
// or load request and suppresses replay. It never creates a fresh session.
func (a *Adapter) ResumeWithMCPConfig(ctx context.Context, id string, servers []types.McpServer) error {
	if err := a.LoadSession(ctx, id, servers); err != nil {
		return err
	}
	// A second save can arrive before the first prompt on this process.
	a.asyncTurnMu.Lock()
	if _, ok := a.turnStartedAt[id]; !ok {
		a.turnStartedAt[id] = time.Now()
	}
	a.asyncTurnMu.Unlock()
	return nil
}
