package acpv2

import (
	"context"

	wire "github.com/coder/acp-go-sdk/experimental/v2"
)

// topLevelChildLocked resolves a known subagent session to its ancestor
// directly under the root. The root's background list names that ancestor while it
// or any of its descendants works.
func (a *Adapter) topLevelChildLocked(session wire.SessionID) wire.SessionID {
	for range len(a.state.children) {
		child, known := a.state.children[session]
		if !known || child.toolCallID == "" {
			return ""
		}
		if child.parent == a.session {
			return session
		}
		session = child.parent
	}
	return ""
}

// syncChildScopesLocked matches the background interaction scopes to a live
// root state. An omitted list certifies no background subagent.
func (a *Adapter) syncChildScopesLocked(update *wire.StateUpdate) {
	items, _ := update.Background.Get()
	listed := make(map[wire.SessionID]struct{}, len(items))
	for _, item := range items {
		if item.Type == "subagent" && item.SessionID != nil && *item.SessionID != "" {
			listed[*item.SessionID] = struct{}{}
		}
	}
	for child, scope := range a.childScopes {
		_, ok := listed[child]
		scope.unlisted = !ok
		if !ok && !scope.blocked {
			a.retireChildScopeLocked(child, "child_finished")
		}
	}
	for child := range listed {
		if a.childScopes[child] == nil {
			a.openChildScopeLocked(child)
		}
	}
}

func (a *Adapter) openChildScopeLocked(child wire.SessionID) {
	if a.ctx.Err() != nil {
		return
	}
	if a.childScopes == nil {
		a.childScopes = make(map[wire.SessionID]*interactionScope)
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.childScopes[child] = &interactionScope{root: a.session, ctx: ctx, cancel: cancel}
}

func (a *Adapter) retireChildScopeLocked(child wire.SessionID, reason string) {
	scope := a.childScopes[child]
	delete(a.childScopes, child)
	scope.cancel()
	a.logInteractionCancelled("child_scope", reason)
}

// blockChildScopesLocked rejects requests from the subagents that are running
// when the user stops the session. Providers keep background subagents alive
// across a root cancel, so the block lasts until the next prompt.
func (a *Adapter) blockChildScopesLocked() {
	for _, scope := range a.childScopes {
		if !scope.blocked {
			scope.blocked = true
			scope.cancel()
			a.logInteractionCancelled("child_scope", "explicit_cancel")
		}
	}
}

// BlockBackgroundRequests applies a stop to background subagents when the
// session has no foreground turn to cancel.
func (a *Adapter) BlockBackgroundRequests() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.blockChildScopesLocked()
}

func (a *Adapter) unblockChildScopesLocked() {
	for child, scope := range a.childScopes {
		switch {
		case !scope.blocked:
		case scope.unlisted:
			delete(a.childScopes, child)
		default:
			a.openChildScopeLocked(child)
		}
	}
}

// retireInteractionsLocked ends every agent-started interaction scope when the
// session or its connection goes away.
func (a *Adapter) retireInteractionsLocked(reason string) {
	a.retireInteractionScopeLocked(reason)
	for child := range a.childScopes {
		a.retireChildScopeLocked(child, reason)
	}
}
