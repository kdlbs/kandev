package hostcli

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type authExitError int

func (e authExitError) Error() string { return "exit status" }
func (e authExitError) ExitCode() int { return int(e) }

// @covers AC-AGENTS-SETUP-READINESS-001.2
func TestHostSetupAuthEvidence(t *testing.T) {
	t.Run("Claude Code", func(t *testing.T) {
		cases := []struct {
			name   string
			output string
			err    error
			want   AuthState
		}{
			{name: "first-party account", output: `{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty","email":"private@example.test"}`, want: AuthStateSignedIn},
			{name: "oauth token", output: `{"loggedIn":true,"authMethod":"oauth_token","apiProvider":"firstParty"}`, want: AuthStateSignedIn},
			{name: "explicit signed out", output: `{"loggedIn":false,"authMethod":"none","apiProvider":"firstParty"}`, want: AuthStateSignedOut},
			{name: "contradictory status", output: `{"loggedIn":true,"authMethod":"none","apiProvider":"firstParty"}`, want: AuthStateUnknown},
			{name: "custom provider", output: `{"loggedIn":true,"authMethod":"api_key","apiProvider":"anthropic"}`, want: AuthStateUnknown},
			{name: "malformed response", output: `{"loggedIn":true`, want: AuthStateUnknown},
			{name: "documented signed-out exit", output: `{"loggedIn":false,"authMethod":"none","apiProvider":"firstParty"}`, err: authExitError(1), want: AuthStateSignedOut},
			{name: "exit one without status payload", err: authExitError(1), want: AuthStateUnknown},
			{name: "ambiguous output on signed-out exit", output: `{"loggedIn":false,"authMethod":"none","apiProvider":"firstParty"}` + "\ncredential store unavailable", err: authExitError(1), want: AuthStateUnknown},
			{name: "other exit with signed-out payload", output: `{"loggedIn":false,"authMethod":"none","apiProvider":"firstParty"}`, err: authExitError(2), want: AuthStateUnknown},
			{name: "credential store error", output: `{"loggedIn":false,"authMethod":"none","apiProvider":"firstParty"}`, err: errors.New("failed to read credential store"), want: AuthStateUnknown},
			{name: "Codex auth sentinel is not Claude status evidence", output: `{"loggedIn":false,"authMethod":"none","apiProvider":"firstParty"}`, err: ErrNotLoggedIn, want: AuthStateUnknown},
			{name: "timeout", err: context.DeadlineExceeded, want: AuthStateUnknown},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				runner := &fakeRunner{output: tc.output, err: tc.err}
				got := CheckClaudeAuth(context.Background(), runner, "/usr/bin/claude")
				if got.State != tc.want {
					t.Fatalf("state = %q, want %q (reason %q)", got.State, tc.want, got.ReasonCode)
				}
				encoded, err := json.Marshal(got)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(string(encoded), "private@example.test") {
					t.Fatal("auth evidence retained account identity")
				}
			})
		}
	})

	t.Run("Codex", func(t *testing.T) {
		cases := []struct {
			name   string
			result string
			rpcErr string
			want   AuthState
		}{
			{name: "ChatGPT account requiring OpenAI auth", result: `{"account":{"type":"chatgpt","email":"private@example.test","planType":"plus"},"requiresOpenaiAuth":true}`, want: AuthStateSignedIn},
			{name: "requires sign in", result: `{"account":null,"requiresOpenaiAuth":true}`, want: AuthStateSignedOut},
			{name: "missing account", result: `{"requiresOpenaiAuth":true}`, want: AuthStateUnknown},
			{name: "missing account without requirement", result: `{"requiresOpenaiAuth":false}`, want: AuthStateUnknown},
			{name: "API key account", result: `{"account":{"type":"apiKey"},"requiresOpenaiAuth":false}`, want: AuthStateUnknown},
			{name: "ChatGPT account does not require OpenAI auth", result: `{"account":{"type":"chatgpt"},"requiresOpenaiAuth":false}`, want: AuthStateSignedIn},
			{name: "missing auth requirement", result: `{"account":null}`, want: AuthStateUnknown},
			{name: "malformed account", result: `"not-an-account-response"`, want: AuthStateUnknown},
			{name: "explicit RPC auth rejection", rpcErr: `{"code":-32000,"message":"Authentication required"}`, want: AuthStateSignedOut},
			{name: "HTTP 401 status", rpcErr: `{"code":-32000,"message":"HTTP 401 Unauthorized"}`, want: AuthStateSignedOut},
			{name: "401 digits inside an unrelated identifier", rpcErr: `{"code":-32000,"message":"request 4012 failed"}`, want: AuthStateUnknown},
			{name: "credential store failure", rpcErr: `{"code":-32000,"message":"Failed to read auth store"}`, want: AuthStateUnknown},
			{name: "account method unavailable", rpcErr: `{"code":-32601,"message":"Method not found: account/read"}`, want: AuthStateUnknown},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				proc := newScriptedProcess(func(method string, id *int) (string, bool) {
					switch method {
					case "initialize":
						return `{"id":1,"result":{"userAgent":"codex"}}`, true
					case "account/read":
						if tc.rpcErr != "" {
							return `{"id":2,"error":` + tc.rpcErr + `}`, true
						}
						return `{"id":2,"result":` + tc.result + `}`, true
					default:
						return "", false
					}
				})
				runner := &fakeRunner{startFunc: func(context.Context, []string) (Process, error) {
					return proc, nil
				}}
				got := CheckCodexAuth(context.Background(), runner, "/usr/bin/codex")
				if got.State != tc.want {
					t.Fatalf("state = %q, want %q (reason %q)", got.State, tc.want, got.ReasonCode)
				}
				encoded, err := json.Marshal(got)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(string(encoded), "private@example.test") {
					t.Fatal("auth evidence retained account identity")
				}
				if len(proc.requests) != 3 || !strings.Contains(proc.requests[2], `"method":"account/read"`) || !strings.Contains(proc.requests[2], `"refreshToken":false`) {
					t.Fatalf("account/read request must not refresh tokens: %v", proc.requests)
				}
				_ = proc.Kill()
			})
		}
	})
}
