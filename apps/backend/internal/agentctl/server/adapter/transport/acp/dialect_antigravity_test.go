package acp

import (
	"encoding/json"
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestAntigravityMCPRichOutput(t *testing.T) {
	var args map[string]any
	require.NoError(t, json.Unmarshal([]byte(`{
  "version":2,"catalog_version":1,"title":"Mockups","spec":{"root":"report","elements":{
   "report":{"type":"Stack","props":{"direction":"vertical"},"children":["a","b","c"]},
   "a":{"type":"FilePreview","props":{"path":"prepare.png"}},
   "b":{"type":"FilePreview","props":{"path":"controller.png"}},
   "c":{"type":"FilePreview","props":{"path":"remote.png"}}
  }}
 }`), &args))
	const agent = "antigravity-acp"
	const server = "kandev-rich-output"
	const wrapper = "call_mcp_tool"
	const tool = "show_rich_output_kandev"
	for _, tc := range []struct {
		label, agent, name, server string
		args                       any
		want                       string
		failed                     bool
	}{
		{"accepted", agent, wrapper, server, args, server + "/" + tool, false},
		{"rejected", agent, wrapper, server, args, server + "/" + tool, true},
		{"foreign", agent, wrapper, "other", args, "other/" + tool, false},
		{"ambiguous", agent, wrapper, "other/kandev", args, "", false},
		{"missing arguments", agent, wrapper, server, nil, "", false},
		{"misleading title", agent, "run_command", server, args, "", false},
		{"different agent", "cursor-acp", wrapper, server, args, "", false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			a := newTestAdapter()
			a.agentID = tc.agent
			a.normalizer = NewNormalizer(tc.agent)
			a.dialect = newACPDialect(tc.agent)
			input := map[string]any{"ServerName": tc.server, "ToolName": tool}
			if tc.args != nil {
				input["Arguments"] = tc.args
			}
			initial := a.convertToolCallUpdate("s", &acpsdk.SessionUpdateToolCall{
				ToolCallId: "call", Name: &tc.name, Kind: "execute",
				Title: "MCP Tool " + tool, Status: toolStatusInProgress, RawInput: input,
			})
			require.NotNil(t, initial)
			payload := initial.NormalizedPayload
			if tc.want == "" {
				require.Equal(t, streams.ToolKindShellExec, payload.Kind())
				return
			}
			require.Equal(t, streams.ToolKindGeneric, payload.Kind())
			require.True(t, payload.IsMCPTool())
			require.Equal(t, tc.want, initial.ToolName)
			require.Equal(t, args, payload.Generic().Input)
			status, output, wantStatus := acpsdk.ToolCallStatusCompleted, "Rich output accepted.", toolStatusComplete
			if tc.failed {
				status, output, wantStatus = acpsdk.ToolCallStatusFailed, "Invalid spec", toolStatusError
			}
			terminal := a.convertToolCallResultUpdate("s", &acpsdk.SessionToolCallUpdate{
				ToolCallId: "call", Status: &status, Name: &tc.name, RawInput: input, RawOutput: output,
			})
			require.NotNil(t, terminal)
			require.Equal(t, wantStatus, terminal.ToolStatus)
			require.True(t, terminal.NormalizedPayload.IsMCPTool())
			require.Equal(t, tc.want, terminal.NormalizedPayload.Generic().Name)
			require.Equal(t, args, terminal.NormalizedPayload.Generic().Input)
			require.Equal(t, output, terminal.NormalizedPayload.Generic().Output)
		})
	}
}
