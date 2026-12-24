package lifecycle

import (
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agentctl/server/utility"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

func TestAgentProfileCheckFailureClassification(t *testing.T) {
	if !isAgentAuthFailure(&utility.ProbeResponse{Success: false, Error: "Not authenticated: run login"}) {
		t.Fatal("expected auth failure marker to classify as sign-in failure")
	}
	if isAgentAuthFailure(&utility.ProbeResponse{Success: false, FailureCode: utility.ProbeFailureUnsupportedContext}) {
		t.Fatal("generic probe failure must not classify as auth failure")
	}
	if got := sanitizeAgentCheckMessage("token=secret-value login required"); strings.Contains(got, "secret-value") {
		t.Fatalf("sanitized message leaked credential: %q", got)
	}
}

type testLLMProxyAgent struct {
	agents.Agent
	id string
}

func (a testLLMProxyAgent) ID() string { return a.id }

func TestAgentProfileCheckDetectsLLMProxyBindingAndUnsupportedResult(t *testing.T) {
	profile := &taskmodels.ExecutorProfile{Config: map[string]string{
		"llm_proxy_bindings": `{"claude-acp":{"some":"binding"}}`,
	}}
	if !isLLMProxyBound(profile, testLLMProxyAgent{id: "claude-acp"}) {
		t.Fatal("expected bound agent to be detected")
	}
	if isLLMProxyBound(profile, testLLMProxyAgent{id: "codex"}) {
		t.Fatal("unbound agent must not be blocked")
	}
	result := unsupportedAgentCheck("passthrough agent profiles cannot be tested automatically")
	if !result.Unsupported || result.Installed != AgentProfileCheckNotRun || result.SignedIn != AgentProfileCheckNotRun {
		t.Fatalf("unsupported result = %+v", result)
	}
}
