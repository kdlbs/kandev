package acpv2

import (
	"context"
	"errors"
	"time"

	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types"
)

func (a *Adapter) ProviderMCPReplacementSupported() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !shared.ProviderWorkloadProbeSupported() || a.cfg == nil || a.cfg.ProjectMCPDelivery != nil || a.info == nil || a.info.ProtocolVersion != 2 {
		return false
	}
	caps := a.info.Capabilities
	return caps != nil && caps.Session != nil && caps.Session.MCP != nil && caps.Session.MCP.HTTP != nil
}

func (a *Adapter) ProviderMCPReplacementReady(context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session == "" || a.client == nil || a.ctx.Err() != nil || a.blocked || a.turn != nil || a.attach != nil || a.state.unsolicitedRunning || a.state.unsolicitedActivity || a.scheduledOwnership.Active() {
		return errors.New("provider work is active")
	}
	if a.state.providerRunning || a.state.providerBackground {
		return errors.New("provider reports active work")
	}
	for _, work := range a.state.backgroundWork {
		if !work.observation.State.IsTerminal() {
			return errors.New("provider background work has not settled")
		}
	}
	return nil
}

// RecordedTurnStart reports the latest prompt-dispatch baseline for the
// attached native session. Provider-MCP resume may seed a fallback baseline
// before the first prompt, matching the v1 adapter.
func (a *Adapter) RecordedTurnStart(id string) (time.Time, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.turnStartedAt, string(a.session) == id && !a.turnStartedAt.IsZero()
}

// RecordedProviderSettlementStart retains the provider generation boundary for
// replacement safety. It deliberately remains independent from the later
// prompt-dispatch baseline used by parking liveness probes.
func (a *Adapter) RecordedProviderSettlementStart(id string) (time.Time, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.sessionStarted, string(a.session) == id && !a.sessionStarted.IsZero()
}

// ResumeSession returns only after replay is complete for the requested ID.
func (a *Adapter) ResumeWithMCPConfig(ctx context.Context, id string, servers []types.McpServer) error {
	if err := a.ResumeSession(ctx, id, servers); err != nil {
		return err
	}
	a.mu.Lock()
	if string(a.session) == id && a.turnStartedAt.IsZero() {
		a.turnStartedAt = time.Now()
	}
	a.mu.Unlock()
	return nil
}

// Keep the activity guard independent of background work display settings.
// A missing list cannot clear a previously reported live workload.
func (p *projection) recordProviderActivity(update *wire.StateUpdate) {
	p.providerRunning = update.State != wire.StateIdle
	if background, ok := update.Background.Get(); ok {
		p.providerBackground = len(background) > 0
	}
}
