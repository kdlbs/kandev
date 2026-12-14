package backendapp

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/registry"
)

func TestProviderModelResolverOnlyQualifiesDeclaredCapabilities(t *testing.T) {
	agentRegistry := registry.NewRegistry(newTestLogger())
	if err := agentRegistry.Register(agents.NewOmpACP()); err != nil {
		t.Fatalf("register OMP agent: %v", err)
	}
	mockAgent := agents.NewMockAgentWithID("mock-agent", "Mock", "Mock")
	mockAgent.SetEnabled(true)
	if err := agentRegistry.Register(mockAgent); err != nil {
		t.Fatalf("register mock agent: %v", err)
	}

	resolve := providerModelResolver(agentRegistry)
	if got := resolve("omp-acp", "OpenAI-Codex/gpt"); got != "openai-codex" {
		t.Fatalf("OMP provider = %q, want %q", got, "openai-codex")
	}
	if got := resolve("mock-agent", "effort/high"); got != "" {
		t.Fatalf("non-capability harness returned provider %q", got)
	}
	if got := resolve("missing-agent", "anthropic/x"); got != "" {
		t.Fatalf("unknown agent returned provider %q", got)
	}
	if got := providerModelResolver(nil)("omp-acp", "anthropic/x"); got != "" {
		t.Fatalf("nil registry returned provider %q", got)
	}
}
