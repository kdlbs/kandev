package codexappserver

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestApplyNativeMCPKeepsResultWhenFailedWithoutError(t *testing.T) {
	result := map[string]any{"content": []any{map[string]any{"text": "result still available"}}}
	var event streams.AgentEvent

	applyNativeMCP(&event, map[string]any{
		"server": "example", "tool": "lookup", "arguments": map[string]any{},
		"status": "failed", "result": result, "error": nil,
	})

	require.Equal(t, "failed", event.ToolStatus)
	require.Equal(t, result, event.NormalizedPayload.Generic().Output)
}
