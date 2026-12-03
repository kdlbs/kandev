package acp

import (
	"strings"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const (
	copilotManagedPluginsPreparedWarning = "Some plugins required by your organization admin could not be prepared. Continuing with the current setup."
	copilotManagedPluginsCheckedWarning  = "Plugins required by your organization admin could not be checked. Continuing with the current setup."

	copilotMarketplaceRemoteFailure = "Could not reach the marketplace remote"
)

// copilotManagedPluginsWarningEvent recognizes the non-blocking managed-plugin
// warning Copilot writes as an assistant text chunk when it cannot refresh the
// marketplace. The warning has no message ID and carries remote-specific detail
// after the fixed continuation text.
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
