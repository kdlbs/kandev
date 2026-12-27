package lifecycle

import (
	"context"
	"errors"
	"testing"

	p "github.com/kandev/kandev/internal/mcp/profile"
)

// @covers AC-EXECUTORS-SESSION-ENV-RELOAD-001.4
func TestReloadRefusesSessionsWithAppliedMCPPackages(t *testing.T) {
	cases := map[string]func(*AgentExecution){
		"accepted provider binding": func(e *AgentExecution) {
			e.setMetadataValue(p.ProviderMCPBindingMetadataKey, map[string]any{"scope": "bound"})
		},
		"application in progress": func(e *AgentExecution) {
			e.setMetadataValue(p.ProviderMCPEffectsClosedMetadataKey, true)
		},
		"provider operation pending": func(e *AgentExecution) {
			e.setMetadataValue(p.ProviderMCPOperationMetadataKey, "operation-1")
		},
	}
	for name, apply := range cases {
		t.Run(name, func(t *testing.T) {
			f := newEnvironmentReloadFixture(t)
			apply(f.execution)
			f.secrets.rotate("token-2", "r2")

			if got := f.mgr.EnvironmentReloadEligibility(context.Background(), "session-1"); got != EnvironmentReloadMCPApplied {
				t.Fatalf("eligibility = %q, want %q", got, EnvironmentReloadMCPApplied)
			}
			err := f.mgr.ReloadAgentEnvironment(reloadContext(t), "session-1")
			if !errors.Is(err, ErrEnvironmentReloadUnavailable) {
				t.Fatalf("err = %v, want unavailable", err)
			}
			if actions := f.mock.getHTTPActions(); len(actions) != 0 {
				t.Fatalf("helper requests = %v, want none", actions)
			}
		})
	}
}
