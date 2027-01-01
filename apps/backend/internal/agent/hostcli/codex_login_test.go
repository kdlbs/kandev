package hostcli

import (
	"context"
	"strings"
	"testing"
)

// @covers AC-AGENTS-CODEX-LOGIN-001.2 AC-AGENTS-CODEX-LOGIN-001.3 AC-AGENTS-CODEX-LOGIN-001.4
func TestCodexLogin(t *testing.T) {
	const device = `{"type":"chatgptDeviceCode","loginId":"a","verificationUrl":"https://auth.openai.com/codex/device","userCode":"TEST-CODE"}`
	const browser = `{"type":"chatgpt","loginId":"a","authUrl":"https://auth.openai.com/oauth/authorize?state=test"}`
	const completed = `{"method":"account/login/completed","params":{"loginId":"a","success":true}}`
	for _, tc := range []struct{ name, method, response, account, want string }{
		{"early browser completion", "browser", browser, "chatgpt", "succeeded"},
		{"device", "device", device, "chatgpt", "succeeded"},
		{"wrong mode", "device", device, "apiKey", "failed"},
		{"unsafe URL", "device", strings.Replace(device, "openai.com", "openai.com.invalid", 1), "chatgpt", "failed"},
		{"wrong method", "browser", device, "chatgpt", "failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proc := newScriptedProcess(func(method string, _ *int) (string, bool) {
				switch method {
				case "initialize":
					return `{"id":1,"result":{}}`, true
				case "account/login/start":
					return strings.Replace(completed, `"a"`, `"foreign"`, 1) + "\n" + completed + "\n" + `{"id":2,"result":` + tc.response + `}`, true
				case "account/read":
					return `{"id":3,"result":{"requiresOpenaiAuth":true,"account":{"type":"` + tc.account + `"}}}`, true
				}
				return "", false
			})
			runner := &fakeRunner{startFunc: func(context.Context, []string) (Process, error) { return proc, nil }}
			var events []LoginProgress
			got := RunCodexLogin(t.Context(), runner, []string{"codex", "app-server"}, tc.method, func(p LoginProgress) { events = append(events, p) })
			if got != tc.want || proc.waits != 1 {
				t.Fatalf("outcome %s waits %d", got, proc.waits)
			}
			if tc.want == "succeeded" && (len(events) != 2 || events[0].URL == "" || events[1].State != "verifying") {
				t.Fatal("missing progress")
			}
			if tc.name == "unsafe URL" && len(events) != 0 {
				t.Fatal("unsafe link published")
			}
		})
	}
}

// @covers AC-AGENTS-CODEX-LOGIN-001.4
func TestCancelCodexDeviceLogin(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	proc := newScriptedProcess(func(method string, _ *int) (string, bool) {
		switch method {
		case "initialize":
			return `{"id":1,"result":{}}`, true
		case "account/login/start":
			return `{"id":2,"result":{"type":"chatgptDeviceCode","loginId":"pending","verificationUrl":"https://auth.openai.com/codex/device","userCode":"TEST-CODE"}}`, true
		}
		return "", false
	})
	runner := &fakeRunner{startFunc: func(context.Context, []string) (Process, error) { return proc, nil }}
	got := RunCodexLogin(ctx, runner, []string{"codex", "app-server"}, "device", func(LoginProgress) { cancel() })
	last := proc.requests[len(proc.requests)-1]
	if got != "cancelled" || proc.waits != 1 || !strings.Contains(last, "account/login/cancel") || !strings.Contains(last, `"loginId":"pending"`) {
		t.Fatal("login was not cancelled and reaped")
	}
}

func TestCodexLoginUnsupportedProtocol(t *testing.T) {
	for _, early := range []bool{false, true} {
		proc := newScriptedProcess(func(method string, _ *int) (string, bool) {
			if method == "initialize" {
				return `{"id":1,"result":{}}`, true
			}
			if method == "account/login/start" {
				return `{"id":2,"error":{"code":-32600,"message":"unknown variant"}}`, true
			}
			return "", false
		})
		if early {
			_ = proc.stdoutWriter.Close()
		}
		runner := &fakeRunner{startFunc: func(context.Context, []string) (Process, error) { return proc, nil }}
		if got := RunCodexLogin(t.Context(), runner, []string{"codex", "app-server"}, "device", func(LoginProgress) {}); got != "unsupported" || proc.waits != 1 {
			t.Errorf("early=%v outcome=%s waits=%d", early, got, proc.waits)
		}
	}
}
