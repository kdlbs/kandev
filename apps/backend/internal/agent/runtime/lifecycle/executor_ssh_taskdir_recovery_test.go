package lifecycle

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSSHTaskDirectoryMarkerRecoversInterruptedScript(t *testing.T) {
	for _, mode := range []string{"live late writer", "already finished", "runner root removed"} {
		t.Run(mode, func(t *testing.T) {
			taskDir, marker := newSSHRecoveryTaskDir(t)
			root, state := newSSHRecoveryRunnerRoot(t)
			var process *exec.Cmd
			log := filepath.Join(filepath.Dir(taskDir), "late.log")
			if mode == "live late writer" {
				process = startSSHRecoveryWriter(t, root, state, log)
			} else if mode == "already finished" {
				process = startSSHRecoveryFinishedProcess(t, root, state)
			} else if err := os.RemoveAll(root); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(marker, []byte(root+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			processRecord := filepath.Join(filepath.Dir(taskDir), "process-record")
			if data, err := os.ReadFile(filepath.Join(state, "process")); err == nil {
				if err := os.WriteFile(processRecord, data, 0o600); err != nil {
					t.Fatal(err)
				}
			}

			server := newLocalShellSSHServer(t)
			if _, err := ensureRemoteTaskDir(context.Background(), server.dial(t), filepath.Dir(filepath.Dir(taskDir)), filepath.Base(taskDir), SSHRemotePlatform{}); err != nil {
				t.Fatalf("recover task directory: %v", err)
			}
			if _, err := os.Stat(taskDir); err != nil {
				t.Fatalf("task directory was not created after recovery: %v", err)
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatalf("recovery kept marker: %v", err)
			}
			if mode == "live late writer" {
				assertGroupStopped(t, processRecord)
				assertQuietFile(t, log)
			}
			stopSSHRecoveryProcess(process)
		})
	}
}

func TestSSHTaskDirectoryMarkerIgnoresLoginShellNoise(t *testing.T) {
	taskDir, marker := newSSHRecoveryTaskDir(t)
	root, _ := newSSHRecoveryRunnerRoot(t)
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte(root+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := newNoisyLocalShellSSHServer(t)
	if _, err := ensureRemoteTaskDir(context.Background(), server.dial(t), filepath.Dir(filepath.Dir(taskDir)), filepath.Base(taskDir), SSHRemotePlatform{}); err != nil {
		t.Fatalf("recover task directory through noisy login shell: %v", err)
	}
	if _, err := os.Stat(taskDir); err != nil {
		t.Fatalf("task directory was not created: %v", err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("marker remains after recovery: %v", err)
	}
}

func TestSSHActiveRunnerRootBlocksRecoveryUntilScriptFinishes(t *testing.T) {
	taskDir, marker := newSSHRecoveryTaskDir(t)
	finished := filepath.Join(filepath.Dir(taskDir), "finished")
	invocation, err := newScriptRunnerInvocation([]string{"sh", "-c", "sleep 0.3; printf done >" + shellQuote(finished)}, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	server := newLocalShellSSHServer(t)
	client := server.dial(t)
	runDone := make(chan error, 1)
	go func() {
		_, runErr := runSSHScriptWithTaskDirReservation(context.Background(), client, taskDir, []scriptRunnerInvocation{invocation}, func() (scriptRunResult, error) {
			result, runErr := runScriptWithConfirmation(context.Background(), invocation, runShellInvocation)
			return result, runErr
		})
		runDone <- runErr
	}()
	if err := waitForFile(filepath.Join(invocation.stateDir, "process"), 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := checkSSHTaskDirStopMarker(context.Background(), client, taskDir); err == nil || !strings.Contains(err.Error(), "environment script still running") {
		t.Fatalf("active runner recovery error = %v, want still-running error", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("active marker was removed: %v", err)
	}
	if err := <-runDone; err != nil {
		t.Fatalf("original prepare launch: %v", err)
	}
	if data, err := os.ReadFile(finished); err != nil || string(data) != "done" {
		t.Fatalf("prepare completion = %q, err=%v", data, err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("marker was not released after script completion: %v", err)
	}
}

func TestSSHWindowsActiveRunnerRootBlocksMarkerRecovery(t *testing.T) {
	const rootName = "kandev-script-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	root := `C:\Users\runner\AppData\Local\Temp\` + rootName
	invocation := scriptRunnerInvocation{windowsRootName: rootName}
	release := registerActiveScriptRunnerRoots([]scriptRunnerInvocation{invocation})
	defer release()
	var commands []string
	server := newFakeSSHServer(t, func(command, input string) sshExecResult {
		commands = append(commands, command+"\n"+input)
		if strings.Contains(input, "kandev-marker-present") {
			return sshExecResult{Stdout: "login-shell-noise\nkandev-marker-present\n" + root + "\n"}
		}
		return sshOK
	})
	err := checkSSHTaskDirStopMarker(context.Background(), server.dial(t), `C:\tasks\task-1`)
	if err == nil || !strings.Contains(err.Error(), "environment script still running") {
		t.Fatalf("Windows active runner recovery error = %v, want still-running error", err)
	}
	if len(commands) != 1 || strings.Contains(commands[0], "KandevScriptJob") {
		t.Fatalf("Windows recovery commands = %#v, want marker read only", commands)
	}
}

func TestSSHRunnerStatusParsersIgnoreLoginShellNoise(t *testing.T) {
	roots, present, err := parsePOSIXRunnerRoots("login-shell-noise\nkandev-marker-present\n/tmp/kandev-script-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n")
	if err != nil || !present || len(roots) != 1 {
		t.Fatalf("POSIX roots = %#v, present=%t, err=%v", roots, present, err)
	}
	for _, line := range []string{"kandev-runner-root-present", "kandev-runner-root-missing"} {
		status, err := parsePOSIXRunnerRootStatus("login-shell-noise\n" + line + "\n")
		if err != nil || !strings.HasSuffix(line, status) {
			t.Errorf("POSIX status for %q = %q, err=%v", line, status, err)
		}
	}
	windowsRoots, present, err := parseWindowsRunnerRoots("login-shell-noise\nkandev-marker-present\nC:\\Users\\runner\\Temp\\kandev-script-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb\n")
	if err != nil || !present || len(windowsRoots) != 1 {
		t.Fatalf("Windows roots = %#v, present=%t, err=%v", windowsRoots, present, err)
	}
}

func TestSSHTaskDirectoryMarkerBlocksWhenConfirmationFails(t *testing.T) {
	taskDir, marker := newSSHRecoveryTaskDir(t)
	root, state := newSSHRecoveryRunnerRoot(t)
	if err := os.WriteFile(marker, []byte(root+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := newLocalShellSSHServer(t)
	_, err := ensureRemoteTaskDir(context.Background(), server.dial(t), filepath.Dir(filepath.Dir(taskDir)), filepath.Base(taskDir), SSHRemotePlatform{})
	if err == nil {
		t.Fatal("task directory launch passed an unconfirmed stop")
	}
	if _, statErr := os.Stat(taskDir); !os.IsNotExist(statErr) {
		t.Fatalf("failed confirmation wrote task directory: %v", statErr)
	}
	if _, statErr := os.Stat(marker); statErr != nil {
		t.Fatalf("failed confirmation removed marker: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(state, "stopped")); statErr == nil {
		t.Fatal("missing process record was reported stopped")
	}
}

func TestSSHTaskDirectoryMarkerRejectsTamperedRunnerPath(t *testing.T) {
	taskDir, marker := newSSHRecoveryTaskDir(t)
	const tampered = "/tmp/kandev-script-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/../untrusted"
	if err := os.WriteFile(marker, []byte(tampered+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var commands []string
	server := newFakeSSHServer(t, func(command, _ string) sshExecResult {
		commands = append(commands, command)
		cmd := exec.Command("sh", "-c", command)
		output, err := cmd.CombinedOutput()
		return sshExecResult{Stdout: string(output), ExitCode: exitCode(err)}
	})
	_, err := ensureRemoteTaskDir(context.Background(), server.dial(t), filepath.Dir(filepath.Dir(taskDir)), filepath.Base(taskDir), SSHRemotePlatform{})
	if err == nil {
		t.Fatal("tampered runner path was accepted")
	}
	if _, statErr := os.Stat(taskDir); !os.IsNotExist(statErr) {
		t.Fatalf("tampered marker wrote task directory: %v", statErr)
	}
	if len(commands) != 1 || strings.Contains(strings.Join(commands, "\n"), "/confirm.sh") {
		t.Fatalf("tampered marker ran a confirmation command: %#v", commands)
	}
}

func TestSSHTaskDirectoryMarkerBlocksUnreadableMarker(t *testing.T) {
	taskDir, marker := newSSHRecoveryTaskDir(t)
	if err := os.Mkdir(marker, 0o700); err != nil {
		t.Fatal(err)
	}
	server := newLocalShellSSHServer(t)
	_, err := ensureRemoteTaskDir(context.Background(), server.dial(t), filepath.Dir(filepath.Dir(taskDir)), filepath.Base(taskDir), SSHRemotePlatform{})
	if err == nil {
		t.Fatal("unreadable marker was accepted")
	}
	if _, statErr := os.Stat(taskDir); !os.IsNotExist(statErr) {
		t.Fatalf("unreadable marker wrote task directory: %v", statErr)
	}
}

func TestSSHUnconfirmedStopRetainsBothRunnerRoots(t *testing.T) {
	var commands []string
	server := newFakeSSHServer(t, func(command, _ string) sshExecResult {
		commands = append(commands, command)
		return sshOK
	})
	invocations := []scriptRunnerInvocation{
		{rootDir: "/tmp/kandev-script-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		{rootDir: "/tmp/kandev-script-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
	}
	_, err := runSSHScriptWithTaskDirReservation(context.Background(), server.dial(t), "/remote/task", invocations,
		func() (scriptRunResult, error) { return scriptRunResult{}, errEnvironmentScriptNotStopped })
	if !errors.Is(err, errEnvironmentScriptNotStopped) {
		t.Fatalf("unconfirmed script error = %v", err)
	}
	if len(commands) != 1 || !strings.Contains(commands[0], invocations[0].rootDir) || !strings.Contains(commands[0], invocations[1].rootDir) {
		t.Fatalf("reservation commands = %#v, want one marker with both runner roots", commands)
	}
}

func newLocalShellSSHServer(t *testing.T) *fakeSSHServer {
	t.Helper()
	return newFakeSSHServer(t, func(command, _ string) sshExecResult {
		cmd := exec.Command("sh", "-c", command)
		output, err := cmd.CombinedOutput()
		return sshExecResult{Stdout: string(output), ExitCode: exitCode(err)}
	})
}

func newNoisyLocalShellSSHServer(t *testing.T) *fakeSSHServer {
	t.Helper()
	return newFakeSSHServer(t, func(command, _ string) sshExecResult {
		cmd := exec.Command("sh", "-c", command)
		output, err := cmd.CombinedOutput()
		return sshExecResult{Stdout: "login-shell-noise\n" + string(output), ExitCode: exitCode(err)}
	})
}

func newSSHRecoveryTaskDir(t *testing.T) (string, string) {
	t.Helper()
	parent := t.TempDir()
	taskDir := filepath.Join(parent, "tasks", "task-1")
	if err := os.MkdirAll(filepath.Dir(taskDir), 0o700); err != nil {
		t.Fatal(err)
	}
	return taskDir, taskDir + sshUnconfirmedTaskMarkerSuffix
}

func newSSHRecoveryRunnerRoot(t *testing.T) (string, string) {
	t.Helper()
	invocation, err := newScriptRunnerInvocation([]string{"sh", "-c", "true"}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(invocation.stateDir)
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"common.sh":  scriptRunnerCommon,
		"runner.sh":  scriptRunnerProgram,
		"confirm.sh": scriptRunnerConfirm,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(invocation.stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	return root, invocation.stateDir
}

func startSSHRecoveryWriter(t *testing.T, root, state, log string) *exec.Cmd {
	t.Helper()
	command := []string{"bash", "-c", "trap '' TERM HUP; while :; do printf x >>" + shellQuote(log) + "; sleep 0.05; done"}
	cmd := startSSHRecoveryRunner(t, root, state, command)
	if err := waitForFile(log, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatalf("kill interrupted runner: %v", err)
	}
	_ = cmd.Wait()
	return nil
}

func startSSHRecoveryFinishedProcess(t *testing.T, root, state string) *exec.Cmd {
	t.Helper()
	cmd := startSSHRecoveryRunner(t, root, state, []string{"sh", "-c", "exit 7"})
	if err := cmd.Wait(); exitCode(err) != 7 {
		t.Fatalf("finished process exit = %v, want 7", err)
	}
	return nil
}

func startSSHRecoveryRunner(t *testing.T, root, state string, command []string) *exec.Cmd {
	t.Helper()
	if err := os.RemoveAll(state); err != nil {
		t.Fatalf("reset runner state directory: %v", err)
	}
	runnerCommand := "exec sh " + shellQuote(filepath.Join(root, "runner.sh")) + " " +
		shellQuote(state) + " 30 " + quoteShellArgs(command)
	cmd := exec.Command("sh", "-c", runnerCommand)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
		_ = exec.Command("sh", "-c", scriptRunnerConfirmCommand(root)).Run()
	})
	if err := waitForFile(filepath.Join(state, "process"), 3*time.Second); err != nil {
		t.Fatal(err)
	}
	return cmd
}

func stopSSHRecoveryProcess(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil || cmd.ProcessState != nil {
		return
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
}
