package controller

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	runtimeenv "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/environment"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/dto"
)

type profileDiscoveryRuntimeAgent struct {
	agents.Agent
	agents.InferenceAgent
	env map[string]string
}

func (a profileDiscoveryRuntimeAgent) Runtime() *agents.RuntimeConfig {
	return &agents.RuntimeConfig{Env: a.env}
}

func TestProfileProbeEnvironmentDefinitionsUseSecretProfileOverride(t *testing.T) {
	baseAgent := agents.NewClaudeACP()
	inference := profileDiscoveryRuntimeAgent{
		Agent:          baseAgent,
		InferenceAgent: baseAgent,
		env:            map[string]string{"PROFILE_SECRET": "managed-default"},
	}
	definitions := profileProbeEnvironmentDefinitions(inference, []dto.ProfileEnvVarDTO{{
		Key: "PROFILE_SECRET", SecretID: "secret-1",
	}})
	resolved, _, err := runtimeenv.Resolve(context.Background(), definitions, func(context.Context, runtimeenv.Definition) (string, error) {
		return "profile-secret", nil
	})
	if err != nil {
		t.Fatalf("resolve profile environment: %v", err)
	}
	if got := resolved["PROFILE_SECRET"]; got != "profile-secret" {
		t.Fatalf("resolved secret override = %q, want profile-secret", got)
	}
}

func TestProfileProbeEnvironmentDefinitionsIgnoreEmptyProfileOverrides(t *testing.T) {
	baseAgent := agents.NewCodexACP()
	inference := profileDiscoveryRuntimeAgent{
		Agent:          baseAgent,
		InferenceAgent: baseAgent,
		env:            map[string]string{"CODEX_PATH": "/configured/codex"},
	}
	definitions := profileProbeEnvironmentDefinitions(inference, []dto.ProfileEnvVarDTO{{
		Key: "CODEX_PATH",
	}})
	resolved, _, err := runtimeenv.Resolve(context.Background(), definitions, func(context.Context, runtimeenv.Definition) (string, error) {
		return "", nil
	})
	if err != nil {
		t.Fatalf("resolve profile environment: %v", err)
	}
	if got := resolved["CODEX_PATH"]; got != "/configured/codex" {
		t.Fatalf("resolved empty profile CODEX_PATH = %q, want configured agent value", got)
	}
}
