package lifecycle

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	brokerllm "github.com/kdlbs/kandev/apps/backend/internal/agent/llmproxy"
	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestLLMProxyLaunchGate(t *testing.T) {
	owner := llmproxy.Owner{SessionID: "session-1", ExecutionID: "exec-1", HarnessGeneration: 2}
	intent := &llmproxy.Intent{
		Mode:  llmproxy.ModeA1Static,
		Owner: owner,
		Routes: []llmproxy.Route{{
			ID:       "/openai",
			Provider: llmproxy.ProviderOpenAI,
		}},
		Credentials: []llmproxy.CredentialRef{{RouteID: "/openai", SecretID: "secret-1"}},
	}
	newClient := func(t *testing.T, server *httptest.Server) *agentctl.Client {
		t.Helper()
		host, portText, err := net.SplitHostPort(strings.TrimPrefix(server.URL, "http://"))
		if err != nil {
			t.Fatal(err)
		}
		port, err := strconv.Atoi(portText)
		if err != nil {
			t.Fatal(err)
		}
		return agentctl.NewClient(host, port, newTestLogger())
	}

	t.Run("missing capability", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/identity" {
				_, _ = w.Write([]byte(`{"capabilities":["agent-survival.v1"]}`))
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}))
		defer server.Close()
		err := (&Manager{}).admitLLMProxyLaunch(context.Background(), newClient(t, server), intent)
		if err == nil || !strings.Contains(err.Error(), "update the execution runtime") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("tokenless helper", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/identity" {
				_, _ = w.Write([]byte(`{"capabilities":["llm_proxy.v1"]}`))
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
		}))
		defer server.Close()
		err := (&Manager{}).admitLLMProxyLaunch(context.Background(), newClient(t, server), intent)
		if err == nil || !strings.Contains(err.Error(), "authenticated instance control") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("authenticated probe", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/identity" {
				_, _ = w.Write([]byte(`{"capabilities":["llm_proxy.v1"]}`))
				return
			}
			if r.Header.Get(llmproxy.HeaderSessionID) != owner.SessionID ||
				r.Header.Get(llmproxy.HeaderExecutionID) != owner.ExecutionID {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"installed":false}`))
		}))
		defer server.Close()
		if err := (&Manager{}).admitLLMProxyLaunch(context.Background(), newClient(t, server), intent); err != nil {
			t.Fatalf("admission: %v", err)
		}
	})

	t.Run("mismatched installed owner", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/identity" {
				_, _ = w.Write([]byte(`{"capabilities":["llm_proxy.v1"]}`))
				return
			}
			_, _ = w.Write([]byte(`{"installed":true,"mode":"a1_static","owner":{"session_id":"other","execution_id":"exec-1","harness_generation":2},"credential_generation":1}`))
		}))
		defer server.Close()
		if err := (&Manager{}).admitLLMProxyLaunch(context.Background(), newClient(t, server), intent); err == nil {
			t.Fatal("mismatched installed owner was admitted")
		}
	})
}

func TestLLMProxyLaunchSuppressesRawCredentialsWithoutChangingAuthMode(t *testing.T) {
	intent := &llmproxy.Intent{
		Mode:        llmproxy.ModeA2,
		Owner:       llmproxy.Owner{SessionID: "session-1", ExecutionID: "exec-1", HarnessGeneration: 1},
		Routes:      []llmproxy.Route{{ID: "/openai", Provider: llmproxy.ProviderOpenAI}},
		Credentials: []llmproxy.CredentialRef{{RouteID: "/openai", SecretID: "secret-1"}},
	}
	req := &ExecutorCreateRequest{AgentAuthMode: authmode.Managed, LLMProxy: intent}
	if executorOwnsAgentAuth(req) {
		t.Fatal("llm proxy intent must not make the destination own agent auth")
	}
	if !suppressDirectProviderCredentials(req) {
		t.Fatal("llm proxy intent did not suppress direct provider credentials")
	}
	target := &agentctl.CreateInstanceRequest{}
	applyAgentAuthPolicyToCreateRequest(target, req)
	if target.AgentAuthMode != string(authmode.Managed) {
		t.Fatalf("agent auth mode = %q, want managed", target.AgentAuthMode)
	}
	if !target.AgentAuthModeExplicit {
		t.Fatal("llm proxy session should retain explicit managed auth")
	}
	if target.LLMProxy != intent {
		t.Fatal("llm proxy intent was not carried to the instance create request")
	}
	req.StateLayout = string(models.TaskSessionStateLayoutDurableStateV1)
	if !durableStateLayoutActive(req) {
		t.Fatal("llm proxy session lost durable state eligibility")
	}
}

func TestLLMProxyLaunchEnvironmentExclusion(t *testing.T) {
	manager := &Manager{logger: newTestLogger()}
	intent := &llmproxy.Intent{
		Mode:        llmproxy.ModeA1Static,
		Owner:       llmproxy.Owner{SessionID: "session-1", ExecutionID: "exec-1", HarnessGeneration: 1},
		Routes:      []llmproxy.Route{{ID: "/openai", Provider: llmproxy.ProviderOpenAI}},
		Credentials: []llmproxy.CredentialRef{{RouteID: "/openai", SecretID: "secret-1"}},
	}
	env, err := manager.buildEnvForExecution(context.Background(), "exec-1", &LaunchRequest{
		LLMProxy: intent,
		Env: map[string]string{
			"OPENAI_API_KEY": "must-not-leak",
			"KEEP_ME":        "yes",
		},
		EnvironmentFinalized: true,
	}, &testAgent{id: "codex-acp"}, nil)
	if err != nil {
		t.Fatalf("build environment: %v", err)
	}
	if _, exists := env["OPENAI_API_KEY"]; exists {
		t.Fatalf("provider credential survived llm proxy filtering: %v", env)
	}
	if env["KEEP_ME"] != "yes" {
		t.Fatalf("unrelated environment was removed: %v", env)
	}
}

func TestLLMProxyAuthRequiredReachesBootstrapRecovery(t *testing.T) {
	failure := bootstrapFailureFor(&AgentExecution{}, fmt.Errorf("bind: %w", brokerllm.ErrAuthRequired))
	if failure == nil {
		t.Fatal("missing bootstrap failure")
	}
	if failure.Code != models.AgentErrorCauseCodeAuthenticationRequired {
		t.Fatalf("code = %q, want authentication_required", failure.Code)
	}
}
