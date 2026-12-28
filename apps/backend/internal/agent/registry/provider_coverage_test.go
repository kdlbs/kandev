package registry

import (
	"testing"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/stretchr/testify/require"
)

// Every registered provider needs a disposition. These are proof obligations,
// never a runtime allowlist. Runtime eligibility comes from the live adapter.
func TestProviderReplacementInventory(t *testing.T) {
	r := NewRegistry(logger.Default())
	r.LoadDefaults(true)
	cases := map[string][]string{
		"TestProviderReplacementManagedCodexConformance": {"codex-app-server"},
		"TestProviderReplacementClaude":                  {"claude-acp"},
		"requires private generation attachment":         {"muse-acp"},
		"TestProviderReplacementAttachment":              {"cursor-acp", "pi-acp"},
		"recovery disabled":                              {"gemini", "iflow-acp", "droid-acp"},
		"requires negotiated native restore and complete HTTP delivery": {
			"auggie", "amp-acp", "qwen-acp", "kilocode-acp", "kimi-acp", "minimax-acp", "kiro-acp", "qoder-acp", "trae-acp", "omp-acp", "devin-acp", "grok-acp", "hermes-acp", "goose-acp", "freehand-acp", "antigravity-acp", "codex-acp", "copilot-acp", "opencode-acp", "zcode-acp", "mistral-vibe-acp", "maki-acp",
		},
		"requires runtime resolution": {"dynamic"},
		"test fixture":                {"mock-agent"},
	}
	seen := map[string]bool{}
	for disposition, ids := range cases {
		for _, id := range ids {
			ag, ok := r.Get(id)
			require.True(t, ok, "unknown provider %s", id)
			require.False(t, seen[id], "duplicate provider %s", id)
			seen[id] = true
			if disposition == "recovery disabled" {
				require.False(t, ag.Runtime().SessionConfig.SupportsRecovery(), id)
			}
			t.Logf("%s - %s", id, disposition)
		}
	}
	for _, ag := range r.List() {
		require.True(t, seen[ag.ID()], "missing native replacement disposition for %s", ag.ID())
	}
}
