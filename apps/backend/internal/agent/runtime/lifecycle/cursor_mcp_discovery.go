package lifecycle

import (
	"context"
	"sync"

	"github.com/kandev/kandev/internal/agent/mcpconfig"
)

type cursorNativeMCPDiscoveryFlightGroup struct {
	mu      sync.Mutex
	flights map[string]*cursorNativeMCPDiscoveryFlight
}

type cursorNativeMCPDiscoveryFlight struct {
	done      chan struct{}
	cancel    context.CancelFunc
	waiters   int
	readiness mcpconfig.NativeMCPReadiness
}

type cursorNativeMCPDiscoveryWaiter struct {
	group     *cursorNativeMCPDiscoveryFlightGroup
	key       string
	flight    *cursorNativeMCPDiscoveryFlight
	readiness *mcpconfig.NativeMCPReadiness
}

type cursorNativeMCPDiscoveryIdentity struct {
	PreparationID string
	ExecutionID   string
	TaskID        string
	SessionID     string
	Owner         ExecutionOwner
	WorkspaceID   string
	WorkspacePath string
	ProfileID     string
	ServerID      string
	Fingerprint   string
	Executable    string
	TimeoutNanos  int64
	Environment   string
}

func (m *Manager) beginCursorNativeMCPDiscovery(
	ctx context.Context,
	execution *AgentExecution,
	progress *prepareProgressRecorder,
	target cursorNativeMCPApprovalTarget,
	adapter mcpconfig.CursorNativeMCPAdapter,
) *cursorNativeMCPDiscoveryWaiter {
	if execution == nil {
		readiness := mcpconfig.NativeMCPReadiness{
			Status: mcpconfig.NativeMCPStatusUnavailable, ReasonCode: pluginExecutorStateUnavailable,
		}
		return &cursorNativeMCPDiscoveryWaiter{readiness: &readiness}
	}
	env := execution.RuntimeEnvironment()
	run := func(runCtx context.Context) mcpconfig.NativeMCPReadiness {
		return adapter.Verify(runCtx, execution.WorkspacePath, env, target.serverID)
	}
	key, share := cursorNativeMCPDiscoveryFlightKey(execution, progress, target, adapter, env)
	if !share {
		readiness := run(ctx)
		return &cursorNativeMCPDiscoveryWaiter{readiness: &readiness}
	}
	return m.cursorMCPDiscoveryFlights.begin(ctx, key, run)
}

func cursorNativeMCPDiscoveryFlightKey(
	execution *AgentExecution,
	progress *prepareProgressRecorder,
	target cursorNativeMCPApprovalTarget,
	adapter mcpconfig.CursorNativeMCPAdapter,
	env map[string]string,
) (string, bool) {
	if execution == nil || progress == nil || progress.preparationID == "" ||
		execution.WorkspacePath == "" || target.serverID == "" || target.fingerprint == "" ||
		!cursorNativeMCPCommandRunnerCanShare(adapter.Runner) {
		return "", false
	}
	envFingerprint, err := canonicalJSONFingerprint(env)
	if err != nil {
		return "", false
	}
	identity := cursorNativeMCPDiscoveryIdentity{
		PreparationID: progress.preparationID,
		ExecutionID:   execution.ID,
		TaskID:        execution.TaskID,
		SessionID:     execution.SessionID,
		Owner:         execution.OwnerSnapshot(),
		WorkspaceID:   execution.WorkspaceID,
		WorkspacePath: execution.WorkspacePath,
		ProfileID:     execution.AgentProfileID,
		ServerID:      target.serverID,
		Fingerprint:   target.fingerprint,
		Executable:    adapter.Executable,
		TimeoutNanos:  int64(adapter.Timeout),
		Environment:   envFingerprint,
	}
	fingerprint, err := canonicalJSONFingerprint(identity)
	if err != nil {
		return "", false
	}
	return fingerprint, true
}

func cursorNativeMCPCommandRunnerCanShare(runner mcpconfig.NativeMCPCommandRunner) bool {
	switch value := runner.(type) {
	case nil:
		return true
	case mcpconfig.ExecNativeMCPCommandRunner:
		return value.OutputLimit <= 0
	case *mcpconfig.ExecNativeMCPCommandRunner:
		return value != nil && value.OutputLimit <= 0
	default:
		return false
	}
}

func (g *cursorNativeMCPDiscoveryFlightGroup) begin(
	ctx context.Context,
	key string,
	run func(context.Context) mcpconfig.NativeMCPReadiness,
) *cursorNativeMCPDiscoveryWaiter {
	if ctx == nil {
		ctx = context.Background()
	}
	g.mu.Lock()
	if g.flights == nil {
		g.flights = make(map[string]*cursorNativeMCPDiscoveryFlight)
	}
	flight := g.flights[key]
	if flight != nil {
		flight.waiters++
		g.mu.Unlock()
		return &cursorNativeMCPDiscoveryWaiter{group: g, key: key, flight: flight}
	}
	runCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cursorMCPPreparationTimeout)
	flight = &cursorNativeMCPDiscoveryFlight{done: make(chan struct{}), cancel: cancel, waiters: 1}
	g.flights[key] = flight
	g.mu.Unlock()
	go func() {
		flight.readiness = run(runCtx)
		g.mu.Lock()
		if g.flights[key] == flight {
			delete(g.flights, key)
		}
		g.mu.Unlock()
		close(flight.done)
		cancel()
	}()
	return &cursorNativeMCPDiscoveryWaiter{group: g, key: key, flight: flight}
}

func (w *cursorNativeMCPDiscoveryWaiter) wait(ctx context.Context) mcpconfig.NativeMCPReadiness {
	if w == nil {
		return cursorMCPUnavailableReadiness()
	}
	if w.readiness != nil {
		return *w.readiness
	}
	if w.flight == nil {
		return cursorMCPUnavailableReadiness()
	}
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-w.flight.done:
		return w.flight.readiness
	case <-ctx.Done():
		w.group.leave(w.key, w.flight)
		return mcpconfig.NativeMCPReadiness{Status: mcpconfig.NativeMCPStatusUnavailable, ReasonCode: cursorMCPFailureCodeCanceled}
	}
}

func (g *cursorNativeMCPDiscoveryFlightGroup) leave(key string, flight *cursorNativeMCPDiscoveryFlight) {
	g.mu.Lock()
	if flight.waiters > 0 {
		flight.waiters--
	}
	if flight.waiters != 0 {
		g.mu.Unlock()
		return
	}
	if g.flights[key] == flight {
		delete(g.flights, key)
	}
	cancel := flight.cancel
	g.mu.Unlock()
	cancel()
}
