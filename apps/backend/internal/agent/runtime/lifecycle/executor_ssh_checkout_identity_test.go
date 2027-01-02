package lifecycle

import (
	"context"
	"strings"
	"testing"
)

func TestSSHCloneCheckoutIdentityProbe(t *testing.T) {
	tests := []struct {
		name      string
		root      string
		origin    string
		branch    string
		wantCheck string
		wantPath  string
		wantCount int
	}{
		{name: "matches nested checkout", root: "/remote/task/repo", origin: "https://example.test/team/repo.git", branch: "feature/review", wantPath: "/remote/task/repo", wantCount: 4},
		{name: "wrong checkout root", root: "/remote/other", origin: "https://example.test/team/repo.git", branch: "feature/review", wantCheck: "path", wantCount: 2},
		{name: "wrong origin", root: "/remote/task/repo", origin: "https://example.test/team/other.git", branch: "feature/review", wantCheck: "origin", wantCount: 3},
		{name: "wrong branch", root: "/remote/task/repo", origin: "https://example.test/team/repo.git", branch: "main", wantCheck: "branch", wantCount: 4},
		{name: "detached head", root: "/remote/task/repo", origin: "https://example.test/team/repo.git", wantCheck: "branch", wantCount: 4},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := newFakeSSHServer(t, func(command, _ string) sshExecResult {
				switch {
				case strings.Contains(command, "pwd -P"):
					return sshOut("/remote/task/repo\n")
				case strings.Contains(command, "rev-parse --show-toplevel"):
					return sshOut(tc.root + "\n")
				case strings.Contains(command, "config --get remote.origin.url"):
					return sshOut(tc.origin + "\n")
				case strings.Contains(command, "symbolic-ref --quiet --short HEAD"):
					if tc.name == "detached head" {
						return sshFail("not a symbolic ref")
					}
					return sshOut(tc.branch + "\n")
				default:
					return sshOK
				}
			})
			runtime := &SSHExecutor{logger: newTestLogger(), sessions: map[string]*sshSessionState{
				"execution-1": {
					client: server.dial(t), remoteTaskDir: "/remote/task",
				},
			}}
			err := runtime.VerifySSHCloneCheckoutIdentity(
				context.Background(), "execution-1", "repo", "https://example.test/team/repo.git", "feature/review",
			)
			if tc.wantCheck == "" {
				if err != nil {
					t.Fatalf("VerifySSHCloneCheckoutIdentity() = %v, want nil", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantCheck) {
				t.Fatalf("VerifySSHCloneCheckoutIdentity() = %v, want failed %s check", err, tc.wantCheck)
			}
			commands := server.commands()
			if len(commands) != tc.wantCount {
				t.Fatalf("probe command count = %d, want %d: %v", len(commands), tc.wantCount, commands)
			}
			for _, command := range commands {
				if strings.Contains(command, "fetch ") || strings.Contains(command, "checkout ") ||
					strings.Contains(command, "reset ") || strings.Contains(command, "config --set") {
					t.Fatalf("probe command can mutate checkout: %q", command)
				}
			}
		})
	}
}

func TestSSHCloneCheckoutIdentityProbeWindowsCommandsAreReadOnly(t *testing.T) {
	probe := 0
	var scripts []string
	server := newFakeSSHServer(t, func(_, stdin string) sshExecResult {
		probe++
		scripts = append(scripts, stdin)
		switch probe {
		case 1:
			return sshOut("C:\\remote\\task\\repo")
		case 2:
			return sshOut("C:\\remote\\task\\repo\n")
		case 3:
			return sshOut("https://example.test/team/repo.git\n")
		case 4:
			return sshOut("feature/review\n")
		default:
			return sshOK
		}
	})
	runtime := &SSHExecutor{logger: newTestLogger(), sessions: map[string]*sshSessionState{
		"execution-windows": {
			client: server.dial(t), remoteTaskDir: "C:\\remote\\task",
			platform: SSHRemotePlatform{GOOS: "windows", GOARCH: "amd64"},
		},
	}}
	if err := runtime.VerifySSHCloneCheckoutIdentity(
		context.Background(), "execution-windows", "repo", "https://example.test/team/repo.git", "feature/review",
	); err != nil {
		t.Fatalf("VerifySSHCloneCheckoutIdentity() = %v, want nil", err)
	}
	for _, command := range server.commands() {
		if strings.Contains(command, "Set-Content") || strings.Contains(command, "checkout ") ||
			strings.Contains(command, "fetch ") || strings.Contains(command, "config --set") {
			t.Fatalf("Windows probe command can mutate checkout: %q", command)
		}
	}
	for _, script := range scripts {
		if strings.Contains(script, "Set-Content") || strings.Contains(script, "checkout ") ||
			strings.Contains(script, "fetch ") || strings.Contains(script, "config --set") {
			t.Fatalf("Windows probe script can mutate checkout: %q", script)
		}
	}
}
