package lifecycle

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
)

func TestSSHRemoteAgentEnvForwardsPiRemoteAuthKeys(t *testing.T) {
	env := map[string]string{}
	for _, method := range agents.NewPiACP().RemoteAuth().Methods {
		if method.Type == "env" {
			env[method.EnvVar] = "secret-for-" + method.EnvVar
		}
	}
	if len(env) == 0 {
		t.Fatal("Pi declares no environment-variable methods")
	}

	got := sshRemoteAgentEnv(&ExecutorCreateRequest{Env: env})
	for key, want := range env {
		if got[key] != want {
			t.Errorf("%s = %q, want the resolved secret forwarded to the SSH agent", key, got[key])
		}
	}
}

func TestSSHRemoteAgentEnvForwardsCopilotAndOMPCredentialKeys(t *testing.T) {
	env := map[string]string{
		"COPILOT_GITHUB_TOKEN": "copilot-secret",
		"GROQ_API_KEY":         "groq-secret",
		"META_API_KEY":         "meta-secret",
	}
	got := sshRemoteAgentEnv(&ExecutorCreateRequest{Env: env})
	for key, want := range env {
		if got[key] != want {
			t.Errorf("%s = %q, want %q", key, got[key], want)
		}
	}
}
