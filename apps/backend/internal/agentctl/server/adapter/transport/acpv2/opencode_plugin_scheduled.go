package acpv2

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const openCodeAgentID = "opencode-acp"

// ReserveOpenCodePluginPrompt admits one foreground prompt before the v2
// session/prompt RPC. It fails while a scheduled turn owns the connection.
func (a *Adapter) ReserveOpenCodePluginPrompt() (func(), bool) {
	if a == nil || a.scheduledOwnership == nil {
		return nil, false
	}
	return a.scheduledOwnership.ReservePrompt()
}

// OpenCodePluginScheduledBinding returns the bound root session generation.
func (a *Adapter) OpenCodePluginScheduledBinding() (opencodeplugin.ScheduledTurnBinding, bool) {
	if a == nil || a.cfg == nil || a.cfg.AgentID != openCodeAgentID || a.scheduledOwnership == nil {
		return opencodeplugin.ScheduledTurnBinding{}, false
	}
	sessionID, generation, ok := a.scheduledOwnership.Binding()
	if !ok {
		return opencodeplugin.ScheduledTurnBinding{}, false
	}
	return opencodeplugin.ScheduledTurnBinding{
		NativeSessionID: sessionID, NativeGeneration: generation,
	}, true
}

func (a *Adapter) OpenCodePluginScheduledTurnActive() bool {
	return a != nil && a.scheduledOwnership != nil && a.scheduledOwnership.Active()
}

func (a *Adapter) WaitOpenCodePluginScheduledTurn(ctx context.Context) error {
	if a == nil || a.scheduledOwnership == nil {
		return nil
	}
	return a.scheduledOwnership.Wait(ctx)
}

// ValidateOpenCodePluginAdmission fences scheduled observations to the active
// owner and generation. Shell outcomes remain unsupported on ACP v2 and fail
// closed until an adapter-owned claim contract exists.
func (a *Adapter) ValidateOpenCodePluginAdmission(admission opencodeplugin.Admission) bool {
	if a == nil {
		return false
	}
	if admission.BehaviorID == opencodeplugin.BehaviorContextWindow {
		return a.contextWindowOwnership.ValidateAdmission(admission)
	}
	if a.scheduledOwnership == nil {
		return false
	}
	return a.scheduledOwnership.Validate(admission)
}

func (a *Adapter) BeginOpenCodePluginAdmission(admission opencodeplugin.Admission) (func(), bool) {
	if a == nil {
		return nil, false
	}
	if admission.BehaviorID == opencodeplugin.BehaviorContextWindow {
		return a.contextWindowOwnership.BeginAdmission(admission)
	}
	if a.scheduledOwnership == nil {
		return nil, false
	}
	return a.scheduledOwnership.BeginAdmission(admission)
}

func (a *Adapter) BeginOpenCodePluginScheduledObservation(
	admission opencodeplugin.Admission,
) (func(), func(), func(), error) {
	if a == nil || a.scheduledOwnership == nil {
		return nil, nil, nil, opencodeplugin.ErrAdmissionRevoked
	}
	return a.scheduledOwnership.BeginScheduledObservation(admission)
}

func (a *Adapter) bindOpenCodePluginScheduledSession(sessionID string) {
	if a == nil || a.scheduledOwnership == nil || a.cfg == nil ||
		a.cfg.AgentID != openCodeAgentID || sessionID == "" {
		return
	}
	a.scheduledOwnership.BindSession(sessionID)
}

func (a *Adapter) detachOpenCodePluginScheduledSession() {
	if a == nil || a.scheduledOwnership == nil {
		return
	}
	a.scheduledOwnership.DetachSession()
}

func (a *Adapter) ControlWakeups(ctx context.Context, b opencodeplugin.ScheduledTurnBinding, req streams.BackgroundWorkActionRequest) (string, error) {
	if err := a.acquire(ctx); err != nil {
		return "", err
	}
	defer a.release()
	a.mu.Lock()
	active := a.turn != nil || a.scopeBlocksPromptLocked()
	a.mu.Unlock()
	if active || a.OpenCodePluginScheduledTurnActive() {
		return "", errors.New("OpenCode session owns an active turn")
	}
	if req.RunID == "" {
		return a.ControlSessionWakeups(ctx, b, req.Data)
	}
	return a.AutomaticControl.ControlWakeups(ctx, b, req)
}
