package manifest

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLiveUsageActionContextRequiresScopeAndCapability(t *testing.T) {
	const declaration = `
capabilities:
  api_read: [session_usage]
actions:
  - key: cost
    scope: task
    max_body_bytes: 128
    live_usage_source: true
`
	for _, invalid := range []string{
		strings.Replace(declaration, "scope: task", "scope: workspace", 1),
		strings.Replace(declaration, "api_read: [session_usage]", "api_read: [sessions]", 1),
	} {
		m, err := Parse([]byte(invalid))
		require.NoError(t, err)
		require.True(t, m.Actions[0].LiveUsageSource)
		require.ErrorContains(t, m.validateActions()[0], "live_usage_source requires task scope and api_read: session_usage")
	}
}
