package codexappserver

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestMCPConformanceNative(t *testing.T) {
	e := &streams.AgentEvent{}
	input := map[string]any{"server": "kandev-rich-output", "tool": "show_rich_output_kandev", "arguments": map[string]any{"title": "Test"}, "result": map[string]any{"content": []any{}}}
	applyNativeMCP(e, input)
	require.True(t, e.NormalizedPayload.IsMCPTool())
	require.Equal(t, input["result"], e.NormalizedPayload.Generic().Output)
	input["error"] = "rejected"
	applyNativeMCP(e, input)
	require.Equal(t, "failed", e.ToolStatus)
}
