package environment

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPreferAgentProviderLiterals(t *testing.T) {
	t.Parallel()
	keys := map[string]struct{}{"ANTHROPIC_API_KEY": {}}

	definitions := []Definition{
		{Key: "ANTHROPIC_API_KEY", Literal: "agent-value", Origin: OriginAgentProfile},
		{Key: "ANTHROPIC_API_KEY", Literal: "executor-value", Origin: OriginExecutorProfile},
		{Key: "HTTP_PROXY", Literal: "executor", Origin: OriginExecutorProfile},
	}
	filtered := PreferAgentProviderLiterals(definitions, keys)
	resolved, _, err := Resolve(context.Background(), filtered, nil)
	require.NoError(t, err)
	require.Equal(t, "agent-value", resolved["ANTHROPIC_API_KEY"])
	require.Equal(t, "executor", resolved["HTTP_PROXY"])

	// A conflicting secret identity still fails closed.
	conflict := []Definition{
		{Key: "ANTHROPIC_API_KEY", Literal: "agent-value", Origin: OriginAgentProfile},
		{Key: "ANTHROPIC_API_KEY", SecretID: "secret-1", Origin: OriginExecutorProfile},
	}
	_, _, err = Resolve(context.Background(), PreferAgentProviderLiterals(conflict, keys),
		func(context.Context, Definition) (string, error) { return "value", nil })
	require.Error(t, err)
}
