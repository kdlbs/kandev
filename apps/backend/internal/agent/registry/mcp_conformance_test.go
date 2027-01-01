package registry

import (
	"testing"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/stretchr/testify/require"
)

func TestMCPConformanceInventory(t *testing.T) {
	for _, native := range []bool{false, true} {
		r := NewRegistry(logger.Default())
		r.LoadDefaults(native)
		for _, agent := range r.List() {
			switch agent.ID() {
			case "codex-app-server": // Native typed items.
			case "grok-acp", "codex-acp", "cursor-acp", "antigravity-acp": // Shared ACP evidence corpus.
			case "claude-acp", "muse-acp", "pi-acp", "gemini", "iflow-acp", "droid-acp", "auggie", "amp-acp", "qwen-acp", "kilocode-acp", "kimi-acp", "minimax-acp", "kiro-acp", "qoder-acp", "trae-acp", "omp-acp", "devin-acp", "hermes-acp", "goose-acp", "freehand-acp", "copilot-acp", "opencode-acp", "zcode-acp", "mistral-vibe-acp", "maki-acp", "dynamic", "mock-agent": // No required provider echo.
			default:
				require.Failf(t, "missing MCP disposition", "%s", agent.ID())
			}
		}
	}
}
