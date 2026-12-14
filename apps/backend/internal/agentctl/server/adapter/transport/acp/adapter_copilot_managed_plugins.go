package acp

import (
	"strings"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
)

const (
	copilotManagedPluginsPreparedPrefix  = "Some plugins required by your organization admin could not be prepared"
	copilotManagedPluginsPreparedWarning = copilotManagedPluginsPreparedPrefix + ". Continuing with the current setup."
	copilotManagedPluginsCheckedWarning  = "Plugins required by your organization admin could not be checked. Continuing with the current setup."

	copilotMarketplaceRemoteFailure = "Could not reach the marketplace remote"
)

// copilotManagedPluginsWarningEvent recognizes the non-blocking managed-plugin
// warning Copilot writes as an assistant text chunk when it cannot refresh the
// marketplace. The uncorrelated warning carries provider-specific details.
func copilotManagedPluginsWarningEvent(
	agentID, sessionID string,
	update acp.SessionUpdate,
) (*AgentEvent, bool) {
	if agentID != copilotAgentID {
		return nil, false
	}
	chunk := update.AgentMessageChunk
	if chunk == nil || chunk.MessageId != nil || chunk.Content.Text == nil {
		return nil, false
	}
	if !isCopilotManagedPluginsWarningText(chunk.Content.Text.Text) {
		return nil, false
	}
	return &AgentEvent{
		Type:      streams.EventTypeCopilotManagedPluginsWarning,
		SessionID: sessionID,
		Data: map[string]any{
			streams.AgentEventDataCopilotManagedPluginsWarning: streams.CopilotManagedPluginsWarningType,
		},
	}, true
}

func isCopilotManagedPluginsWarningText(raw string) bool {
	text := strings.TrimSpace(raw)
	if strings.HasPrefix(text, "Warning: "+copilotManagedPluginsPreparedPrefix) {
		return true
	}
	text = strings.TrimPrefix(text, "Warning: ")
	text = strings.TrimPrefix(text, "Managed plugin policy could not be applied. ")
	for _, fixed := range []string{
		copilotManagedPluginsPreparedWarning,
		copilotManagedPluginsCheckedWarning,
	} {
		if strings.HasPrefix(text, fixed) {
			return isCopilotManagedPluginsWarningDetail(strings.TrimPrefix(text, fixed))
		}
	}
	return false
}

func isCopilotManagedPluginsWarningDetail(rest string) bool {
	if rest == "" {
		return true
	}
	if !strings.HasPrefix(rest, "\n") {
		return false
	}
	lines := strings.Split(strings.TrimSpace(rest), "\n")
	if len(lines) != 1 {
		return false
	}
	detail := strings.TrimSpace(lines[0])
	return detail == "" || detail == copilotMarketplaceRemoteFailure ||
		strings.HasPrefix(detail, copilotMarketplaceRemoteFailure+" ")
}
