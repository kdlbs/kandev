package acp

import (
	"encoding/json"
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestCodexMCPUpdateFirstRichOutput(t *testing.T) {
	a := newTestAdapterForAgent(codexAgentID)
	a.sessionID = "session-1"
	other := newTestAdapterForAgent(codexAgentID)
	other.sessionID = "session-2"
	frames := []string{
		`{"sessionId":"session-1","update":{"_meta":{"is_mcp_tool_call":true},"kind":"execute","rawInput":{"server":"kandev-rich-output","tool":"show_rich_output_kandev","arguments":{"version":2,"catalog_version":1,"title":"Mockups","spec":{"root":"preview","elements":{"preview":{"type":"FilePreview","props":{"path":"previews/mockup.png"},"children":[]}}}}},"sessionUpdate":"tool_call_update","status":"in_progress","title":"kandev-rich-output: show_rich_output_kandev","toolCallId":"image-preview"}}`,
		`{"sessionId":"session-1","update":{"rawOutput":{"result":{"content":[{"type":"text","text":"Rich output accepted."}],"structuredContent":null,"_meta":null},"error":null},"sessionUpdate":"tool_call_update","status":"completed","toolCallId":"image-preview"}}`,
	}
	for i, frame := range frames {
		var notification acpsdk.SessionNotification
		require.NoError(t, json.Unmarshal([]byte(frame), &notification))
		if i == 1 {
			unmatched := notification
			unmatched.SessionId = "session-2"
			other.handleACPUpdate(unmatched, 0)
			for _, event := range drainEvents(other) {
				require.False(t, event.NormalizedPayload != nil && event.NormalizedPayload.IsMCPTool())
			}
		}
		a.handleACPUpdate(notification, 0)
		events := drainEvents(a)
		require.Len(t, events, 1)
		event := events[0]
		require.NotNil(t, event.NormalizedPayload, "frame %d", i)
		require.Equal(t, streams.ToolKindGeneric, event.NormalizedPayload.Kind())
		require.True(t, event.NormalizedPayload.IsMCPTool())
		payload := event.NormalizedPayload.Generic()
		require.Equal(t, "kandev-rich-output/show_rich_output_kandev", payload.Name)
		require.Equal(t, "Mockups", payload.Input.(map[string]any)["title"])
		if i == 1 {
			require.Equal(t, toolStatusComplete, event.ToolStatus)
			require.NotNil(t, payload.Output)
		}
	}
}

func TestCodexMCPUpdateFirstValidationAndRetirement(t *testing.T) {
	for _, tc := range []struct {
		name, server string
		marker       bool
		arguments    any
		valid        bool
	}{
		{"marked", "kandev-rich-output", true, map[string]any{"title": "preview"}, true},
		{"foreign", "foreign", true, map[string]any{}, true},
		{"unmarked", "kandev-rich-output", false, map[string]any{}, false},
		{"missing server", "", true, map[string]any{}, false},
		{"malformed arguments", "kandev-rich-output", true, "not an object", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestAdapter()
			a.agentID = codexAgentID
			a.dialect = newACPDialect(codexAgentID)
			running := acpsdk.ToolCallStatus("in_progress")
			opening := &acpsdk.SessionToolCallUpdate{
				ToolCallId: "call", Status: &running,
				Meta:     map[string]any{"is_mcp_tool_call": tc.marker},
				RawInput: map[string]any{"server": tc.server, "tool": "show_rich_output_kandev", "arguments": tc.arguments},
			}
			first := a.convertToolCallResultUpdate("session", opening)
			if !tc.valid {
				require.Nil(t, first.NormalizedPayload)
				return
			}
			require.Equal(t, tc.server+"/show_rich_output_kandev", first.NormalizedPayload.Generic().Name)
			repeated := a.convertToolCallResultUpdate("session", opening)
			require.Equal(t, first.NormalizedPayload.Generic().Input, repeated.NormalizedPayload.Generic().Input)
			failed := acpsdk.ToolCallStatus("failed")
			terminal := a.convertToolCallResultUpdate("session", &acpsdk.SessionToolCallUpdate{
				ToolCallId: "call", Status: &failed,
				RawOutput: map[string]any{"result": map[string]any{"isError": true}},
			})
			require.Equal(t, toolStatusError, terminal.ToolStatus)
			require.True(t, terminal.NormalizedPayload.IsMCPTool())
			require.Equal(t, map[string]any{"isError": true}, terminal.NormalizedPayload.Generic().Output)
			late := a.convertToolCallResultUpdate("session", opening)
			require.Nil(t, late.NormalizedPayload)
			require.True(t, late.SettledToolUpdate)
		})
	}
}
