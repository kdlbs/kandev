package process

import (
	"strings"
	"testing"
)

// @covers AC-PLATFORM-RESOURCES-001.1
func TestResourceCommandMasksSecrets(t *testing.T) {
	const secret = "hunter2"
	for _, args := range [][]string{
		{"tool", "--password", secret},
		{"tool", "--db-password=" + secret + " two words"},
		{"tool", "-token", secret + " two words"},
		{"curl", "-u", "me:" + secret, "https://example.com"},
		{"curl", "-H", "X-Auth-Key: " + secret},
		{"curl", "-H", "Authorization: Basic " + secret},
		{"curl", "https://me:" + secret + "@example.com/a"},
		{"curl", "https://example.com/a?sig=" + secret},
		{"bash", "-c", "DB_PASS=" + secret + " AWS_SECRET_ACCESS_KEY='" + secret + "' make run"},
		{"bash", "-lc", `deploy --api-key "` + secret + `" --verbose`},
		{"bash", "-c", "mysql -h db -p" + secret + " app"},
		{"sshpass", "-p", secret, "ssh", "host"},
		{"redis-cli", "-h", "x", "-a", secret},
		{"tool", "c0ffee" + secret + "0123456789abcdef"},
		{"tool", "abc/DEF0123456789" + secret + "+ghiJKLmnop"},
		{"tool", strings.Repeat("a ", maxResourceCommandInput/2-3) + "--x " + secret},
	} {
		if got := resourceCommand(args); strings.Contains(got, secret) {
			t.Errorf("%q leaks: %q", args, got)
		}
	}
}

func TestResourceCommandStaysReadable(t *testing.T) {
	for want, args := range map[string][]string{
		"go test ./internal/system/... -run TestResourceStream": {"bash", "-c", "go test ./internal/system/... -run TestResourceStream"},
		"node ~/app/node_modules/.bin/vite --port 5173":         {"node", "/home/someone/app/node_modules/.bin/vite", "--port", "5173"},
		"python -u train.py":            {"python", "-u", "train.py"},
		"tool --password *** --verbose": {"tool", "--password", "x y", "--verbose"},
		"make a && make b":              {"sh", "-c", "make a &&\n  make b"},
		"":                              nil,
	} {
		if got := resourceCommand(args); got != want {
			t.Errorf("resourceCommand(%q) = %q, want %q", args, got, want)
		}
	}
	if got := resourceCommand([]string{strings.Repeat("é ", 2000)}); len(got) > maxTurnProcessGroupCommandBytes {
		t.Errorf("command has %d bytes", len(got))
	}
}

// @covers AC-PLATFORM-RESOURCES-004.3
func TestResourceProgramAndArgumentsSplitArgv(t *testing.T) {
	const secret = "hunter2"
	for _, tc := range []struct {
		name, program, arguments string
		args                     []string
	}{
		{"spaces in a POSIX path", "Google Chrome", "--type=renderer", []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "--type=renderer"}},
		{"Windows path with spaces", "node.exe", "server.js", []string{`C:\Program Files\nodejs\node.exe`, "server.js"}},
		{"home path in arguments", "node", "~/app/main.js", []string{"/home/alice/.local/bin/node", "/home/alice/app/main.js"}},
		{"masked secret argument", "tool", "--password ***", []string{"/opt/bin/tool", "--password", secret}},
		{"program without arguments", "sleep", "", []string{"sleep"}},
		{"no argv", "", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := resourceProgram(tc.args); got != tc.program {
				t.Fatalf("program = %q, want %q", got, tc.program)
			}
			if got := resourceArguments(tc.args); got != tc.arguments {
				t.Fatalf("arguments = %q, want %q", got, tc.arguments)
			}
		})
	}
}
