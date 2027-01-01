package acp

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMCPConformance(t *testing.T) {
	var frames []struct {
		Agent, Name string
		Meta, Input map[string]any
	}
	data, err := os.ReadFile("../shared/testdata/mcp.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &frames))
	for _, f := range frames {
		t.Run(f.Agent, func(t *testing.T) {
			d := newACPDialect(f.Agent)
			frame, ok := d.parseMCPToolCall(&f.Name, f.Meta, f.Input)
			require.True(t, ok)
			require.Equal(t, "kandev-rich-output/show_rich_output_kandev", frame.name)
			payload, _ := InterpretMCP(f.Agent, f.Name, f.Meta, f.Input, nil, map[string]struct{}{"kandev-rich-output": {}})
			require.True(t, payload.IsMCPTool())
			require.Equal(t, frame.arguments, payload.Generic().Input)
			if f.Agent == "antigravity-acp" || f.Agent == "codex-acp" {
				untrusted, _ := InterpretMCP(f.Agent, f.Name, nil, f.Input, nil, nil)
				require.Nil(t, untrusted)
			}
		})
	}
}
