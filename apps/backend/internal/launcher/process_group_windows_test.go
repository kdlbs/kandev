//go:build windows

package launcher

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

const launcherWindowsHelperEnv = "KANDEV_LAUNCHER_WINDOWS_HELPER"

func TestWindowsManagedProcessGroupPreservesTaskkillErrorAfterRootExit(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=TestWindowsLauncherHelper")
	cmd.Env = append(os.Environ(), launcherWindowsHelperEnv+"=1")
	configureManagedProcess(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	pid := cmd.Process.Pid
	if err := cmd.Wait(); err != nil {
		t.Fatalf("wait helper: %v", err)
	}

	wantErr := errors.New("localized taskkill failure")
	oldTaskkill := runLauncherTaskkill
	runLauncherTaskkill = func(...string) error { return wantErr }
	t.Cleanup(func() { runLauncherTaskkill = oldTaskkill })
	if err := killManagedProcessGroup(pid); !errors.Is(err, wantErr) {
		t.Fatalf("killManagedProcessGroup() error = %v, want taskkill error", err)
	}
}

func TestWindowsLauncherHelper(t *testing.T) {
	if os.Getenv(launcherWindowsHelperEnv) != "1" {
		return
	}
	os.Exit(0)
}

const launcherCooperativeHelperEnv = "KANDEV_LAUNCHER_COOPERATIVE_HELPER"

// A console-less child (as launched by the desktop shell) cannot receive
// taskkill's window-close request, so the graceful stop must reach it through
// the cooperative shutdown request and let its signal-driven teardown exit 0.
func TestWindowsManagedProcessGracefulStopReachesConsolelessChild(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestWindowsLauncherCooperativeHelper$")
	cmd.Env = append(os.Environ(), launcherCooperativeHelperEnv+"=1")
	configureManagedProcess(cmd)
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	exited := make(chan struct{})
	var waitErr error
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		select {
		case <-exited:
		case <-time.After(5 * time.Second):
		}
	})
	ready := make(chan struct{})
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			if strings.TrimSpace(scanner.Text()) == "helper-ready" {
				close(ready)
				break
			}
		}
		_, _ = io.Copy(io.Discard, stdout)
		waitErr = cmd.Wait()
		close(exited)
	}()
	select {
	case <-ready:
	case <-time.After(30 * time.Second):
		t.Fatal("helper did not arm its shutdown handler")
	}

	pid := cmd.Process.Pid
	if err := terminateManagedProcess(pid, pid, true); err != nil {
		t.Fatalf("graceful stop request for console-less child failed: %v", err)
	}
	select {
	case <-exited:
		if waitErr != nil {
			t.Fatalf("helper exit = %v, want clean exit from its own teardown", waitErr)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("helper did not exit after the graceful stop request")
	}
}

const launcherWindowsOwnedTreeRootEnv = "KANDEV_LAUNCHER_WINDOWS_OWNED_TREE_ROOT"
const launcherWindowsOwnedTreeDescendantEnv = "KANDEV_LAUNCHER_WINDOWS_OWNED_TREE_DESCENDANT"

func TestWindowsManagedProcessTreeCleanupWaitsForDescendantsAfterRootExit(t *testing.T) {
	rootReady := filepath.Join(t.TempDir(), "root-ready")
	descendantReady := filepath.Join(t.TempDir(), "descendant-ready")
	env := append(os.Environ(),
		launcherWindowsOwnedTreeRootEnv+"=1",
		"KANDEV_LAUNCHER_WINDOWS_OWNED_TREE_DESCENDANT_READY="+descendantReady,
		"KANDEV_LAUNCHER_WINDOWS_OWNED_TREE_ROOT_READY="+rootReady,
	)
	proc, _, err := startProcess(os.Args[0], []string{"-test.run=^TestWindowsLauncherOwnedTreeRootHelper$"}, "", env, true, "owned-tree-root", newSupervisor())
	if err != nil {
		t.Fatalf("start owned tree helper: %v", err)
	}
	cleaned := false
	t.Cleanup(func() {
		if cleaned {
			return
		}
		result := proc.forceKill("test cleanup")
		if result.err != nil {
			t.Errorf("cleanup owned process tree: %v", result.err)
		}
	})
	waitForSupervisorShutdownFile(t, rootReady)
	waitForSupervisorShutdownFile(t, descendantReady)
	select {
	case <-proc.done:
	case <-time.After(15 * time.Second):
		t.Fatal("timed out waiting for owned tree root to exit")
	}
	if exited, code := proc.Exited(); !exited || code != 0 {
		t.Fatalf("owned tree root exit = exited:%v code:%d, want true/0", exited, code)
	}

	result := proc.finishGracefulShutdown(time.Now(), proc.cmd.Process.Pid, managedProcessShutdownResult{})
	cleaned = true
	if !result.graceful || !result.forceKilled || result.err != nil {
		t.Fatalf("tree cleanup result graceful=%v forceKilled=%v err=%v, want true/true/nil",
			result.graceful, result.forceKilled, result.err)
	}
	if got := shutdownExitCode([]managedProcessShutdownResult{result}); got == 0 {
		t.Fatal("shutdown reported success after it had to terminate a descendant")
	}
}

func TestWindowsLauncherOwnedTreeRootHelper(t *testing.T) {
	if os.Getenv(launcherWindowsOwnedTreeRootEnv) != "1" {
		return
	}
	readyFile := os.Getenv("KANDEV_LAUNCHER_WINDOWS_OWNED_TREE_DESCENDANT_READY")
	descendant := exec.Command(os.Args[0], "-test.run=^TestWindowsLauncherOwnedTreeDescendantHelper$")
	descendant.Env = append(os.Environ(),
		launcherWindowsOwnedTreeDescendantEnv+"=1",
		"KANDEV_LAUNCHER_WINDOWS_OWNED_TREE_DESCENDANT_READY="+readyFile,
	)
	if err := descendant.Start(); err != nil {
		t.Fatalf("start descendant: %v", err)
	}
	if err := os.WriteFile(os.Getenv("KANDEV_LAUNCHER_WINDOWS_OWNED_TREE_ROOT_READY"), []byte("ready"), 0o600); err != nil {
		t.Fatalf("write root ready file: %v", err)
	}
}

func TestWindowsLauncherOwnedTreeDescendantHelper(t *testing.T) {
	if os.Getenv(launcherWindowsOwnedTreeDescendantEnv) != "1" {
		return
	}
	if err := os.WriteFile(os.Getenv("KANDEV_LAUNCHER_WINDOWS_OWNED_TREE_DESCENDANT_READY"), []byte("ready"), 0o600); err != nil {
		t.Fatalf("write descendant ready file: %v", err)
	}
	<-make(chan struct{})
}

func TestWindowsLauncherCooperativeHelper(t *testing.T) {
	if os.Getenv(launcherCooperativeHelperEnv) != "1" {
		return
	}
	newSupervisor().attachSignals()
	fmt.Println("helper-ready")
	time.Sleep(60 * time.Second)
	os.Exit(3)
}
