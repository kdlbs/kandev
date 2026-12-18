package environment

import (
	"reflect"
	"testing"
)

func TestSelectSourcesReportsPolicyAndResolutionDispositions(t *testing.T) {
	definitions := []Definition{
		{Key: "ANTHROPIC_API_KEY", Literal: "executor-value", Origin: OriginExecutorProfile},
		{Key: "ANTHROPIC_API_KEY", Literal: "agent-value", Origin: OriginAgentProfile},
		{Key: "DATABASE_URL", Literal: "repo-value", Origin: RepositoryOrigin("api")},
		{Key: "DATABASE_URL", Literal: "profile-value", Origin: OriginAgentProfile},
		{Key: "NPM_TOKEN", SecretID: "private-one", Origin: RepositoryOrigin("api")},
		{Key: "NPM_TOKEN", Literal: "profile-value", Origin: OriginAgentProfile},
	}
	policy := &ProviderPolicy{Mode: ProviderPolicyAgentLiteralsFirst, Keys: []string{"ANTHROPIC_API_KEY"}}

	selection := SelectSources(definitions, policy)
	wantSources := []SourceDisposition{
		{Key: "ANTHROPIC_API_KEY", Origin: OriginAgentProfile, Disposition: DispositionSelected},
		{Key: "ANTHROPIC_API_KEY", Origin: OriginExecutorProfile, Disposition: DispositionExcluded},
		{Key: "DATABASE_URL", Origin: OriginAgentProfile, Disposition: DispositionOverridden},
		{Key: "DATABASE_URL", Origin: RepositoryOrigin("api"), Disposition: DispositionSelected},
		{Key: "NPM_TOKEN", Origin: OriginAgentProfile, Disposition: DispositionConflicting},
		{Key: "NPM_TOKEN", Origin: RepositoryOrigin("api"), Disposition: DispositionConflicting},
	}
	if !reflect.DeepEqual(selection.Sources, wantSources) {
		t.Fatalf("sources = %+v, want %+v", selection.Sources, wantSources)
	}
	if len(selection.Conflicts) != 1 || selection.Conflicts[0].Key != "NPM_TOKEN" {
		t.Fatalf("conflicts = %+v, want only NPM_TOKEN", selection.Conflicts)
	}
	if len(selection.Definitions) != len(definitions)-1 {
		t.Fatalf("filtered definitions = %d, want %d", len(selection.Definitions), len(definitions)-1)
	}
}

func TestSelectSourcesUsesExecutorOwnedAndProxyExclusions(t *testing.T) {
	definitions := []Definition{
		{Key: "ANTHROPIC_API_KEY", SecretID: "repo-secret", Origin: RepositoryOrigin("api")},
		{Key: "ANTHROPIC_API_KEY", SecretID: "profile-secret", Origin: OriginExecutorProfile},
		{Key: "ANTHROPIC_API_KEY", Literal: "agent-value", Origin: OriginAgentProfile},
		{Key: "ANTHROPIC_BASE_URL", Literal: "https://proxy.invalid", Origin: OriginAgentProfile},
		{Key: "NPM_TOKEN", Literal: "npm-value", Origin: OriginExecutorProfile},
	}

	executor := SelectSources(definitions, &ProviderPolicy{
		Mode: ProviderPolicyExecutorOwned, Keys: []string{"ANTHROPIC_API_KEY"},
	})
	if len(executor.Conflicts) != 0 {
		t.Fatalf("executor-owned conflicts = %+v, want repository-only provider input", executor.Conflicts)
	}
	wantExecutor := []SourceDisposition{
		{Key: "ANTHROPIC_API_KEY", Origin: OriginAgentProfile, Disposition: DispositionExcluded},
		{Key: "ANTHROPIC_API_KEY", Origin: OriginExecutorProfile, Disposition: DispositionExcluded},
		{Key: "ANTHROPIC_API_KEY", Origin: RepositoryOrigin("api"), Disposition: DispositionSelected},
		{Key: "ANTHROPIC_BASE_URL", Origin: OriginAgentProfile, Disposition: DispositionSelected},
		{Key: "NPM_TOKEN", Origin: OriginExecutorProfile, Disposition: DispositionSelected},
	}
	if !reflect.DeepEqual(executor.Sources, wantExecutor) {
		t.Fatalf("executor-owned sources = %+v, want %+v", executor.Sources, wantExecutor)
	}

	proxy := SelectSources(definitions, &ProviderPolicy{
		Mode: ProviderPolicyProxy, Keys: []string{"ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL"},
	})
	if len(proxy.Conflicts) != 0 {
		t.Fatalf("proxy conflicts = %+v, want no provider inputs", proxy.Conflicts)
	}
	wantProxy := []SourceDisposition{
		{Key: "ANTHROPIC_API_KEY", Origin: OriginAgentProfile, Disposition: DispositionExcluded},
		{Key: "ANTHROPIC_API_KEY", Origin: OriginExecutorProfile, Disposition: DispositionExcluded},
		{Key: "ANTHROPIC_API_KEY", Origin: RepositoryOrigin("api"), Disposition: DispositionExcluded},
		{Key: "ANTHROPIC_BASE_URL", Origin: OriginAgentProfile, Disposition: DispositionExcluded},
		{Key: "NPM_TOKEN", Origin: OriginExecutorProfile, Disposition: DispositionSelected},
	}
	if !reflect.DeepEqual(proxy.Sources, wantProxy) {
		t.Fatalf("proxy sources = %+v, want %+v", proxy.Sources, wantProxy)
	}
}
