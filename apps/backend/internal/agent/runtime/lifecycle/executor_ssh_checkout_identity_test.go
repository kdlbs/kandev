package lifecycle

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf16"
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
		{name: "wrong checkout root", root: "/remote/other", origin: "https://example.test/team/repo.git", branch: "feature/review", wantPath: "/remote/task/repo", wantCheck: "path", wantCount: 2},
		{name: "wrong origin", root: "/remote/task/repo", origin: "https://example.test/team/other.git", branch: "feature/review", wantPath: "/remote/task/repo", wantCheck: "origin", wantCount: 3},
		{name: "wrong branch", root: "/remote/task/repo", origin: "https://example.test/team/repo.git", branch: "main", wantPath: "/remote/task/repo", wantCheck: "branch", wantCount: 4},
		{name: "detached head", root: "/remote/task/repo", origin: "https://example.test/team/repo.git", wantPath: "/remote/task/repo", wantCheck: "branch", wantCount: 4},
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
				if tc.wantPath != "" && !strings.Contains(command, tc.wantPath) {
					t.Fatalf("probe command %q does not target checkout %q", command, tc.wantPath)
				}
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
	var envelopes []string
	server := newFakeSSHServer(t, func(_, stdin string) sshExecResult {
		probe++
		envelopes = append(envelopes, stdin)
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
	commands := server.commands()
	if len(commands) != 4 || len(envelopes) != 4 {
		t.Fatalf("Windows probe counts = commands:%d envelopes:%d, want four checks", len(commands), len(envelopes))
	}
	const wantWindowsPath = "C:\\remote\\task\\repo"
	for index, command := range commands {
		loader := decodeWindowsPowerShellCommand(t, command)
		if !strings.Contains(loader, "ConvertFrom-Json") {
			t.Fatalf("Windows probe command does not use the PowerShell envelope loader: %q", loader)
		}
		var envelope struct {
			Script string `json:"script"`
		}
		if err := json.Unmarshal([]byte(envelopes[index]), &envelope); err != nil {
			t.Fatalf("decode Windows probe envelope: %v", err)
		}
		if !strings.Contains(envelope.Script, wantWindowsPath) {
			t.Fatalf("Windows probe script %q does not target checkout %q", envelope.Script, wantWindowsPath)
		}
		if strings.Contains(envelope.Script, "Set-Content") || strings.Contains(envelope.Script, "checkout ") ||
			strings.Contains(envelope.Script, "fetch ") || strings.Contains(envelope.Script, "reset ") ||
			strings.Contains(envelope.Script, "config --set") {
			t.Fatalf("Windows probe script can mutate checkout: %q", envelope.Script)
		}
	}
}

func decodeWindowsPowerShellCommand(t *testing.T, command string) string {
	t.Helper()
	fields := strings.Fields(command)
	for index, field := range fields {
		if !strings.EqualFold(field, "-EncodedCommand") || index+1 == len(fields) {
			continue
		}
		encoded, err := base64.StdEncoding.DecodeString(fields[index+1])
		if err != nil {
			t.Fatalf("decode Windows probe command: %v", err)
		}
		if len(encoded)%2 != 0 {
			t.Fatalf("Windows probe command has an odd UTF-16 byte count: %d", len(encoded))
		}
		units := make([]uint16, len(encoded)/2)
		for i := range units {
			units[i] = binary.LittleEndian.Uint16(encoded[i*2:])
		}
		return string(utf16.Decode(units))
	}
	t.Fatal("Windows probe command has no -EncodedCommand payload")
	return ""
}
