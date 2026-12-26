package acpv2

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	acp "github.com/coder/acp-go-sdk"
	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const terminalCancelTimeout = 5 * time.Second

type claudeShellStopTarget struct {
	session    wire.SessionID
	terminalID string
}

// BackgroundWorkSnapshot returns the observed background workloads for the
// current native session.
func (a *Adapter) BackgroundWorkSnapshot(_ context.Context) (*streams.BackgroundWorkSnapshot, error) {
	snapshot := &streams.BackgroundWorkSnapshot{CapturedAt: time.Now().UTC()}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session == "" {
		return snapshot, nil
	}
	for key, record := range a.state.backgroundWork {
		if key.session != a.session || record.observation.WorkID == "" {
			continue
		}
		snapshot.Workloads = append(snapshot.Workloads, record.observation)
	}
	sort.Slice(snapshot.Workloads, func(i, j int) bool {
		return snapshot.Workloads[i].WorkID < snapshot.Workloads[j].WorkID
	})
	return snapshot, nil
}

// PerformBackgroundWorkAction executes a targeted action on a background
// workload. ACP v2 supports cancellation only for tracked Claude shells that
// currently advertise the terminal capability.
func (a *Adapter) PerformBackgroundWorkAction(
	ctx context.Context, req streams.BackgroundWorkActionRequest,
) (*streams.BackgroundWorkActionResponse, error) {
	failure := func(message string, uncertain bool) *streams.BackgroundWorkActionResponse {
		return &streams.BackgroundWorkActionResponse{
			Success: false, WorkID: req.WorkID, RunID: req.RunID, Action: req.Action,
			Error: message, Uncertain: uncertain,
		}
	}
	if req.Action != streams.WorkloadActionStop {
		return failure(fmt.Sprintf("unsupported action: %s", req.Action), false), nil
	}
	if a.cfg == nil || a.cfg.AgentID != claudeShellAgentID {
		return failure("background terminal stop is unsupported by this adapter", false), nil
	}
	target, client, reason := a.resolveClaudeShellStopTarget(req.WorkID)
	if reason != "" {
		return failure(reason, false), nil
	}
	requestCtx, cancel := context.WithTimeout(ctx, terminalCancelTimeout)
	defer cancel()
	_, err := client.CancelTerminal(requestCtx, wire.CancelTerminalRequest{
		SessionID: target.session, TerminalID: wire.TerminalID(target.terminalID),
	})
	if err != nil {
		var rpcErr *acp.RequestError
		if errors.As(err, &rpcErr) && rpcErr.IsRemoteResponse() {
			return failure(err.Error(), false), nil
		}
		return failure("background terminal cancellation outcome is uncertain", true), nil
	}
	return &streams.BackgroundWorkActionResponse{
		Success: true, WorkID: req.WorkID, RunID: req.RunID, Action: req.Action,
	}, nil
}

func (a *Adapter) resolveClaudeShellStopTarget(
	workID string,
) (claudeShellStopTarget, *wire.ClientSideConnection, string) {
	workID = strings.TrimSpace(workID)
	if workID == "" {
		return claudeShellStopTarget{}, nil, "background work id is required"
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.terminalStopConnectionReadyLocked() {
		return claudeShellStopTarget{}, nil, "adapter is not connected to an active session"
	}
	prefix := entityID(a.session, "terminal:")
	matches := a.claudeShellStopTargetKeysLocked(prefix, workID)
	if len(matches) == 0 {
		return claudeShellStopTarget{}, nil, "background terminal not found"
	}
	if len(matches) > 1 {
		return claudeShellStopTarget{}, nil, "background terminal target is ambiguous"
	}
	terminal := a.state.terminals[matches[0]]
	if terminal.exit.IsSet() {
		return claudeShellStopTarget{}, nil, "background terminal has already ended"
	}
	terminalID := strings.TrimPrefix(matches[0], prefix)
	record, listed := a.state.backgroundWork[backgroundWorkKey{
		session: a.session, kind: streams.WorkloadKindShell, id: terminalID,
	}]
	if !listed || !record.listed {
		return claudeShellStopTarget{}, nil, "background terminal is no longer listed"
	}
	if !streams.WorkloadActionableState(record.observation.State) {
		return claudeShellStopTarget{}, nil, "background terminal is not running"
	}
	if !terminal.cancelCapable {
		return claudeShellStopTarget{}, nil, "background terminal does not support cancellation"
	}
	return claudeShellStopTarget{
		session: a.session, terminalID: terminalID,
	}, a.client, ""
}

func (a *Adapter) terminalStopConnectionReadyLocked() bool {
	if a.session == "" || a.client == nil || a.blocked || a.attach != nil || a.ctx.Err() != nil {
		return false
	}
	select {
	case <-a.client.Done():
		return false
	default:
		return true
	}
}

func (a *Adapter) claudeShellStopTargetKeysLocked(prefix, workID string) []string {
	keys := make([]string, 0, len(a.state.terminals))
	for key := range a.state.terminals {
		if strings.HasPrefix(key, prefix) && len(key) > len(prefix) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	matches := make([]string, 0, 1)
	for _, key := range keys {
		terminalID := strings.TrimPrefix(key, prefix)
		terminal := a.state.terminals[key]
		if workID == terminal.sourceCallID ||
			workID == entityID(a.session, "shell:"+terminalID) {
			matches = append(matches, key)
		}
	}
	return matches
}
