package acpv2

import (
	"encoding/json"
	"os"
	"testing"

	acp "github.com/coder/acp-go-sdk"
	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestMCPConformance(t *testing.T) {
	f := newWireFixture(t)
	f.adapter.cfg.AgentID = "codex-acp"
	f.initialize()
	f.newSession(fixtureSession)
	f.update(fixtureSession, map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "exec-1", "kind": "execute", "status": "in_progress", "_meta": map[string]any{"is_mcp_tool_call": true}, "rawInput": map[string]any{"server": "kandev-rich-output", "tool": "show_rich_output_kandev", "arguments": map[string]any{"title": "Sign in"}}})
	start := f.event(streams.EventTypeToolCall)
	require.True(t, start.NormalizedPayload.IsMCPTool(), "%v", start.NormalizedPayload.Kind())
	f.update(fixtureSession, map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "exec-1", "status": "completed", "rawOutput": map[string]any{"result": map[string]any{"content": []any{}}}})
	end := f.event(streams.EventTypeToolUpdate)
	require.True(t, end.NormalizedPayload.IsMCPTool())
	g := end.NormalizedPayload.Generic()
	require.Equal(t, "kandev-rich-output/show_rich_output_kandev", g.Name)
	require.Equal(t, "Sign in", g.Input.(map[string]any)["title"])
	require.NotNil(t, g.Output)
}

func TestMCPCompletionAfterForegroundTurnUsesCapturedIdentity(t *testing.T) {
	f := newWireFixture(t)
	f.adapter.cfg.AgentID = "codex-acp"
	f.initialize()
	f.newSession(fixtureSession)
	state := projection{}
	start := streams.AgentEvent{PromptGeneration: 7, DeliverySubmissionID: "submission-7"}
	startPatch := wire.ToolCallUpdate{
		ToolCallID: "background-mcp",
		Kind:       acp.OptionalValue("execute"),
		Status:     acp.OptionalValue("in_progress"),
		Meta:       acp.OptionalValue(json.RawMessage(`{"is_mcp_tool_call":true}`)),
		RawInput:   acp.OptionalValue(json.RawMessage(`{"server":"kandev-rich-output","tool":"show_rich_output_kandev","arguments":{"title":"Sign in"}}`)),
	}
	require.True(t, f.adapter.projectTool(&state, fixtureSession, startPatch, nil, &start, true))
	require.True(t, start.NormalizedPayload.IsMCPTool())

	late := streams.AgentEvent{}
	endPatch := wire.ToolCallUpdate{
		ToolCallID: "background-mcp",
		Status:     acp.OptionalValue("completed"),
		RawOutput:  acp.OptionalValue(json.RawMessage(`{"result":{"content":[]}}`)),
	}
	require.True(t, f.adapter.projectTool(&state, fixtureSession, endPatch, nil, &late, true))
	require.Equal(t, uint64(7), late.PromptGeneration)
	require.Equal(t, "submission-7", late.DeliverySubmissionID)
	require.True(t, late.NormalizedPayload.IsMCPTool())
}

func TestMCPConformanceCorpus(t *testing.T) {
	var frames []struct {
		Agent, Name string
		Meta, Input map[string]any
	}
	data, err := os.ReadFile("../shared/testdata/mcp.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &frames))
	for _, f := range frames {
		t.Run(f.Agent, func(t *testing.T) {
			fixture := newWireFixture(t)
			a := fixture.adapter
			a.cfg.AgentID = f.Agent
			state := projection{trustedMCP: map[string]map[string]struct{}{"one": {"kandev-rich-output": {}}}}
			input, _ := json.Marshal(f.Input)
			meta, _ := json.Marshal(f.Meta)
			patch := wire.ToolCallUpdate{ToolCallID: "shared", Name: acp.OptionalValue(f.Name), Kind: acp.OptionalValue("execute"), RawInput: acp.OptionalValue(json.RawMessage(input)), Meta: acp.OptionalValue(json.RawMessage(meta))}
			event := streams.AgentEvent{PromptGeneration: 1}
			require.True(t, a.projectTool(&state, "one", patch, nil, &event, true))
			require.True(t, event.NormalizedPayload.IsMCPTool())
			end := wire.ToolCallUpdate{ToolCallID: "shared", Status: acp.OptionalValue("completed")}
			later := streams.AgentEvent{PromptGeneration: 2}
			require.False(t, a.projectTool(&state, "one", end, nil, &later, true))
			require.True(t, a.projectTool(&state, "one", end, nil, &event, true))
			require.Equal(t, "Sign in", event.NormalizedPayload.Generic().Input.(map[string]any)["title"])
			require.False(t, a.projectTool(&state, "one", end, nil, &event, true))
			shell := wire.ToolCallUpdate{ToolCallID: "shared", Kind: acp.OptionalValue("execute"), RawInput: acp.OptionalValue(json.RawMessage(`{"command":"pwd"}`))}
			require.True(t, a.projectTool(&state, "two", shell, nil, &later, true))
			require.False(t, later.NormalizedPayload.IsMCPTool())
		})
	}
}
