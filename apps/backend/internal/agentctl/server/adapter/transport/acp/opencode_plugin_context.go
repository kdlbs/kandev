package acp

import (
	"strconv"

	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func contextWindowTurnID(promptGeneration uint64) string {
	if promptGeneration == 0 {
		return ""
	}
	return strconv.FormatUint(promptGeneration, 10)
}

// OpenCodePluginContextBinding returns the active root binding for plugin
// context measurements. It is disabled for other providers and whenever the
// foreground turn is absent, superseded, or taken over by native usage.
// SetOpenCodePluginContextObserver receives a callback when the bound native
// session, turn, or native-takeover state changes.
func (a *Adapter) SetOpenCodePluginContextObserver(observer func()) {
	if a == nil || a.contextWindowOwnership == nil {
		return
	}
	a.contextWindowOwnership.SetObserver(observer)
}

func (a *Adapter) OpenCodePluginContextBinding() (opencodeplugin.ContextWindowBinding, bool) {
	if a == nil || a.agentID != openCodeAgentID || a.contextWindowOwnership == nil {
		return opencodeplugin.ContextWindowBinding{}, false
	}
	return a.contextWindowOwnership.Binding()
}

func (a *Adapter) beginContextWindowTurn(sessionID string, promptGeneration uint64) uint64 {
	if a == nil || a.agentID != openCodeAgentID || a.contextWindowOwnership == nil {
		return 0
	}
	return a.contextWindowOwnership.BeginTurn(sessionID, contextWindowTurnID(promptGeneration))
}

func (a *Adapter) endContextWindowTurn(token uint64) {
	if a == nil || a.contextWindowOwnership == nil {
		return
	}
	a.contextWindowOwnership.EndTurn(token)
}

func (a *Adapter) endContextWindowTurnOnTerminal(event AgentEvent) {
	if a == nil || a.contextWindowOwnership == nil {
		return
	}
	if event.Type != streams.EventTypeComplete && event.Type != streams.EventTypeError {
		return
	}
	a.contextWindowOwnership.EndTurnForPrompt(event.SessionID, contextWindowTurnID(event.PromptGeneration))
}

func (a *Adapter) markNativeContextWindow(sessionID string, promptGeneration uint64) {
	if a == nil || a.contextWindowOwnership == nil {
		return
	}
	a.contextWindowOwnership.MarkNativeReading(sessionID, contextWindowTurnID(promptGeneration))
}

func (a *Adapter) revokeContextWindowOwnership() {
	if a == nil || a.contextWindowOwnership == nil {
		return
	}
	a.contextWindowOwnership.Close()
}
