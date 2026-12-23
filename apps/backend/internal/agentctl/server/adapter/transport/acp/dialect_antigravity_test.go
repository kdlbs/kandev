package acp

import (
	"encoding/json"
	"fmt"
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"
	agentacpcompat "github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	p "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/stretchr/testify/require"
)

// @covers AC-AGENTS-AGENT-RICH-OUTPUT-001.1, AC-AGENTS-AGENT-RICH-OUTPUT-002.9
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
	const agent = agentacpcompat.AntigravityAgentID
	const server = "kandev-rich-output"
	const wrapper = "call_mcp_tool"
	const tool = "show_rich_output_kandev"
	for _, tc := range []struct {
		label, agent, name, server string
		args, openingArgs          any
		want                       string
		packageID                  p.PackageID
		configured, failed         bool
	}{
		{label: "accepted", agent: agent, name: wrapper, server: server, args: args, want: server + "/" + tool, packageID: p.PackageRichOutput, configured: true},
		{label: "rejected", agent: agent, name: wrapper, server: server, args: args, want: server + "/" + tool, packageID: p.PackageRichOutput, configured: true, failed: true},
		{label: "partial arguments", agent: agent, name: wrapper, server: server, args: args, openingArgs: map[string]any{"version": float64(2)}, want: server + "/" + tool, packageID: p.PackageRichOutput, configured: true},
		{label: "foreign", agent: agent, name: wrapper, server: "other", args: args, want: "other/" + tool},
		{label: "unconfigured builtin", agent: agent, name: wrapper, server: server, args: args},
		{label: "wrong package marker", agent: agent, name: wrapper, server: server, args: args, packageID: p.PackageCore, configured: true},
		{label: "ambiguous", agent: agent, name: wrapper, server: "other/kandev", args: args},
		{label: "missing arguments", agent: agent, name: wrapper, server: server},
		{label: "misleading title", agent: agent, name: "run_command", server: server, args: args},
		{label: "different agent", agent: "cursor-acp", name: wrapper, server: server, args: args},
	} {
		t.Run(tc.label, func(t *testing.T) {
			a := newTestAdapter()
			a.agentID = tc.agent
			a.normalizer = NewNormalizer(tc.agent)
			a.dialect = newACPDialect(tc.agent)
			if tc.configured {
				a.replaceSessionBuiltinMCPServers("s", []types.McpServer{{Name: tc.server, BuiltinPackage: tc.packageID}})
			}
			input := map[string]any{"ServerName": tc.server, "ToolName": tool}
			openingArgs := tc.openingArgs
			if openingArgs == nil {
				openingArgs = tc.args
			}
			if openingArgs != nil {
				input["Arguments"] = openingArgs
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
			require.Equal(t, openingArgs, payload.Generic().Input)
			status, output, wantStatus := acpsdk.ToolCallStatusCompleted, "Rich output accepted.", toolStatusComplete
			if tc.failed {
				status, output, wantStatus = acpsdk.ToolCallStatusFailed, "Invalid spec", toolStatusError
			}
			input["Arguments"] = tc.args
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

// @covers AC-AGENTS-AGENT-RICH-OUTPUT-002.9
func TestAntigravityBuiltinMCPProvenanceFollowsSessionDelivery(t *testing.T) {
	const server = "kandev-rich-output"
	frame := mcpToolCallFrame{name: server + "/show_rich_output_kandev"}
	servers := []types.McpServer{{
		Name: server, Type: "http", URL: "http://localhost:10005/mcp/packages/rich-output",
		BuiltinPackage: p.PackageRichOutput,
	}}

	t.Run("new session", func(t *testing.T) {
		a, _ := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{Http: true})
		a.agentID = agentacpcompat.AntigravityAgentID
		a.dialect = newACPDialect(a.agentID)
		sessionID, err := a.NewSession(t.Context(), servers)
		require.NoError(t, err)
		require.True(t, a.mcpToolCallFrameTrusted(sessionID, frame))
	})

	t.Run("session load", func(t *testing.T) {
		a, capture := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{Http: true})
		a.agentID = agentacpcompat.AntigravityAgentID
		a.dialect = newACPDialect(a.agentID)
		capture.notifyBeforeLoad = func() error {
			if !a.mcpToolCallFrameTrusted("saved-session", frame) {
				return fmt.Errorf("load did not establish host MCP provenance before history replay")
			}
			return nil
		}
		require.NoError(t, a.LoadSession(t.Context(), "saved-session", servers))
	})

	t.Run("session resume", func(t *testing.T) {
		a, capture := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{Http: true})
		a.agentID = agentacpcompat.AntigravityAgentID
		a.dialect = newACPDialect(a.agentID)
		a.capabilities.SessionCapabilities.Resume = &acpsdk.SessionResumeCapabilities{}
		capture.notifyBeforeResume = func() error {
			if !a.mcpToolCallFrameTrusted("saved-session", frame) {
				return fmt.Errorf("resume did not establish host MCP provenance before notifications")
			}
			return nil
		}
		require.NoError(t, a.ResumeSession(t.Context(), "saved-session", servers))
	})
}
