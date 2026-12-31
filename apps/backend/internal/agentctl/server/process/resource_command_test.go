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
