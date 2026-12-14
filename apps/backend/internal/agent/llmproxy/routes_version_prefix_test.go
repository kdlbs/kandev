package llmproxy

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
)

func TestBuiltinOpenCodeRoutesCarryVersionPrefixes(t *testing.T) {
	t.Parallel()

	registry, err := NewBuiltinRegistry(nil)
	require.NoError(t, err)
	for _, tc := range []struct {
		routeID string
		prefix  string
		kind    llmproxy.AuthKind
	}{
		{"/opencode/openai", "/v1", llmproxy.AuthBearer},
		{"/opencode/anthropic", "/v1", llmproxy.AuthXAPIKey},
	} {
		route, kind, err := registry.Lookup(tc.routeID, "")
		require.NoError(t, err)
		require.Equal(t, tc.prefix, route.Entry.VersionPrefix)
		require.Equal(t, tc.kind, kind)
	}
}
