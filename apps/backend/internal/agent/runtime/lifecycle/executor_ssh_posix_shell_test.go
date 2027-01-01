package lifecycle

import (
	"context"
	"os/exec"
	"testing"
)

func TestSSHTaskDirectoryMarkerWorksThroughPOSIXShell(t *testing.T) {
	shells := []struct {
		name string
		path string
	}{{name: "sh", path: "/bin/sh"}}
	if fish, err := exec.LookPath("fish"); err == nil {
		shells = append(shells, struct{ name, path string }{name: "fish", path: fish})
	}
	for _, shell := range shells {
		t.Run(shell.name, func(t *testing.T) {
			server := newFakeSSHServer(t, func(command, _ string) sshExecResult {
				cmd := exec.Command(shell.path, "-c", command)
				output, err := cmd.CombinedOutput()
				return sshExecResult{Stdout: string(output), ExitCode: exitCode(err)}
			})
			if err := checkSSHTaskDirStopMarker(context.Background(), server.dial(t), t.TempDir()+"/task"); err != nil {
				t.Fatalf("check task directory marker through %s: %v", shell.name, err)
			}
		})
	}
}

func TestSSHScriptRunnerCommandsWorkThroughLoginShells(t *testing.T) {
	loginShells := []struct {
		name string
		path string
	}{{name: "sh", path: "/bin/sh"}}
	if fish, err := exec.LookPath("fish"); err == nil {
		loginShells = append(loginShells, struct{ name, path string }{name: "fish", path: fish})
	}
	configuredShells := []struct {
		name string
		path string
	}{{name: "sh", path: "/bin/sh"}}
	if bash, err := exec.LookPath("bash"); err == nil {
		configuredShells = append(configuredShells, struct{ name, path string }{name: "bash", path: bash})
	}
	if fish, err := exec.LookPath("fish"); err == nil {
		configuredShells = append(configuredShells, struct{ name, path string }{name: "fish", path: fish})
	}
	payload := "backtick `echo tick` and $(echo substitution), double \"quote\", single 'quote', backslash \\ and literal '`tick`'\nsecond line"
	script := "printf '%s' " + shellQuote(payload)
	want, err := exec.Command("sh", "-c", script).CombinedOutput()
	if err != nil {
		t.Fatalf("run direct script: %v: %s", err, want)
	}
	for _, login := range loginShells {
		for _, configured := range configuredShells {
			t.Run(login.name+"/"+configured.name, func(t *testing.T) {
				wrapped := WrapLoginShell(configured.path, sshPOSIXCommand(script))
				proc := exec.Command(login.path, "-c", wrapped)
				got, runErr := proc.CombinedOutput()
				if runErr != nil || string(got) != string(want) {
					t.Fatalf("wrapped output = %q, err=%v; direct output = %q", got, runErr, want)
				}
			})
		}
	}
}

func TestCrossShellQuotePreservesOneLineText(t *testing.T) {
	want := `it's a \ backslash, "double" and $HOME`
	for _, name := range []string{"sh", "bash", "zsh", "fish", "tcsh"} {
		t.Run(name, func(t *testing.T) {
			shell, err := exec.LookPath(name)
			if err != nil {
				t.Skipf("%s is unavailable", name)
			}
			got, err := exec.Command(shell, "-c", "/usr/bin/printf %s "+crossShellQuote(want)).CombinedOutput()
			if err != nil || string(got) != want {
				t.Fatalf("output = %q, err=%v; want %q", got, err, want)
			}
		})
	}
}
