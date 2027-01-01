//go:build !windows

package utility

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	protocol "github.com/kandev/kandev/pkg/codexappserver"
	"go.uber.org/zap"
)

// @covers AC-AGENTS-SETUP-READINESS-001.2
func TestCodexAppServerSetupAuth(t *testing.T) {
	cases := []struct {
		name      string
		result    string
		rpcError  string
		wantState ProbeSetupAuthState
	}{
		{name: "ChatGPT account requiring OpenAI auth", result: `{"account":{"type":"chatgpt","email":"private@example.test","planType":"plus"},"requiresOpenaiAuth":true}`, wantState: ProbeSetupAuthSignedIn},
		{name: "requires sign-in", result: `{"account":null,"requiresOpenaiAuth":true}`, wantState: ProbeSetupAuthSignedOut},
		{name: "missing account", result: `{"requiresOpenaiAuth":true}`, wantState: ProbeSetupAuthUnknown},
		{name: "missing account without requirement", result: `{"requiresOpenaiAuth":false}`, wantState: ProbeSetupAuthUnknown},
		{name: "API key account", result: `{"account":{"type":"apiKey"},"requiresOpenaiAuth":false}`, wantState: ProbeSetupAuthUnknown},
		{name: "ChatGPT account does not require OpenAI auth", result: `{"account":{"type":"chatgpt"},"requiresOpenaiAuth":false}`, wantState: ProbeSetupAuthSignedIn},
		{name: "malformed account", result: `{"account":null}`, wantState: ProbeSetupAuthUnknown},
		{name: "explicit RPC auth rejection", rpcError: `{"code":-32000,"message":"Authentication required"}`, wantState: ProbeSetupAuthSignedOut},
		{name: "HTTP 401 status", rpcError: `{"code":-32000,"message":"HTTP 401 Unauthorized"}`, wantState: ProbeSetupAuthSignedOut},
		{name: "401 digits inside an unrelated identifier", rpcError: `{"code":-32000,"message":"request 4012 failed"}`, wantState: ProbeSetupAuthUnknown},
		{name: "credential store failure", rpcError: `{"code":-32000,"message":"Failed to read auth store"}`, wantState: ProbeSetupAuthUnknown},
		{name: "account method unavailable", rpcError: `{"code":-32601,"message":"Method not found: account/read"}`, wantState: ProbeSetupAuthUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			workDir := t.TempDir()
			requestPath := filepath.Join(workDir, "requests.jsonl")
			writeCodexAppServerFakeNpx(t, filepath.Join(workDir, "npx"), `#!/bin/sh
while IFS= read -r request; do
  printf '%s\n' "$request" >> "$CODEX_SETUP_REQUESTS"
  id=$(printf '%s\n' "$request" | sed -n 's/.*"id":\([0-9][0-9]*\).*/\1/p')
  case "$request" in
    *'"method":"initialize"'*) printf '{"id":%s,"result":{}}\n' "$id" ;;
    *'"method":"account/read"'*)
      if [ -n "$CODEX_SETUP_RPC_ERROR" ]; then
        printf '{"id":%s,"error":%s}\n' "$id" "$CODEX_SETUP_RPC_ERROR"
      else
        printf '{"id":%s,"result":%s}\n' "$id" "$CODEX_SETUP_RESULT"
      fi
      ;;
    *'"method":"model/list"'*) printf '{"id":%s,"result":{"data":[{"id":"gpt-fake"}]}}\n' "$id" ;;
  esac
done
`)
			t.Setenv("PATH", workDir+string(os.PathListSeparator)+os.Getenv("PATH"))
			command := agents.NewCodexAppServer(true).InferenceConfig().Command.Args()
			response, err := NewCodexAppServerInferenceExecutor(zap.NewNop()).Probe(context.Background(), &ProbeRequest{
				AgentID: "codex-app-server",
				InferenceConfig: &InferenceConfigDTO{
					Command: command, WorkDir: workDir,
					Env: map[string]string{
						"CODEX_SETUP_REQUESTS":  requestPath,
						"CODEX_SETUP_RESULT":    tc.result,
						"CODEX_SETUP_RPC_ERROR": tc.rpcError,
					},
				},
			})
			if err != nil || !response.Success {
				t.Fatalf("Probe = (%#v, %v), want success", response, err)
			}
			if response.SetupAuth == nil || response.SetupAuth.State != tc.wantState {
				t.Fatalf("setup auth = %#v, want state %q", response.SetupAuth, tc.wantState)
			}
			encoded, err := json.Marshal(response.SetupAuth)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(encoded), "private@example.test") {
				t.Fatal("setup auth response retained account identity")
			}
			requests, err := os.ReadFile(requestPath)
			if err != nil {
				t.Fatal(err)
			}
			accountRequest := ""
			for _, line := range strings.Split(string(requests), "\n") {
				if strings.Contains(line, `"method":"account/read"`) {
					accountRequest = line
				}
			}
			if !strings.Contains(accountRequest, `"refreshToken":false`) || strings.Contains(accountRequest, `"refreshToken":true`) {
				t.Fatalf("account/read params = %q, want refreshToken=false", accountRequest)
			}
		})
	}
}

func TestUnknownCodexAccountRequest(t *testing.T) {
	result := codexSetupAuthFailure(t.Context(), &protocol.RPCError{Code: -32600, Message: "unknown variant"})
	if result.ReasonCode != "unsupported_context" {
		t.Fatalf("expected unsupported context, got %s", result.ReasonCode)
	}
}
