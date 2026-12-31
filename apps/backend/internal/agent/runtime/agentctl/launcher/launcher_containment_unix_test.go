//go:build unix

package launcher

import (
	"bufio"
	"errors"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/processidentity"
)

func TestLauncherExitContainsOwnedDescendants(t *testing.T) {
	unrelated := exec.Command("sleep", "90")
	if err := unrelated.Start(); err != nil {
		t.Fatalf("start unrelated process: %v", err)
	}
	t.Cleanup(func() {
		_ = unrelated.Process.Kill()
		_ = unrelated.Wait()
	})

	cmd, identity, childIdentity := startLauncherDescendantFixture(t)

	exitReports := make(chan ExitReport, 1)
	launcher := &Launcher{
		cmd:             cmd,
		exited:          make(chan struct{}),
		logger:          newUnexpectedExitTestLogger(t),
		processIdentity: identity,
		onRuntimeExit:   func(report ExitReport) { exitReports <- report },
	}
	go launcher.monitorExit()
	select {
	case <-launcher.exited:
	case <-time.After(5 * time.Second):
		t.Fatal("launcher monitor did not finish")
	}

	select {
	case report := <-exitReports:
		if runtime.GOOS == "darwin" {
			if report.Contained || !errors.Is(report.ContainErr, processidentity.ErrUnverifiableIdentity) {
				t.Fatalf("unverifiable orphan ownership was not refused: %+v", report)
			}
		} else if !report.Contained {
			t.Fatalf("unexpected exit was not contained: %v", report.ContainErr)
		}
		if report.Identity != identity {
			t.Fatalf("reported identity = %#v, want %#v", report.Identity, identity)
		}
	case <-time.After(time.Second):
		t.Fatal("unexpected exit report was not delivered")
	}

	state, err := processidentity.Inspect(childIdentity)
	if err != nil {
		t.Fatalf("inspect descendant after containment: %v", err)
	}
	wantState := processidentity.StateExited
	if runtime.GOOS == "darwin" {
		wantState = processidentity.StateAlive
	}
	if state != wantState {
		t.Fatalf("descendant state = %q, want %q", state, wantState)
	}
	if err := syscall.Kill(unrelated.Process.Pid, 0); err != nil {
		t.Fatalf("unrelated sentinel process was affected: %v", err)
	}
}

func startLauncherDescendantFixture(t *testing.T) (*exec.Cmd, processidentity.Identity, processidentity.Identity) {
	t.Helper()
	cmd := exec.Command("sh", "-c", "sleep 90 & echo $!; read release; exit 0")
	cmd.SysProcAttr = buildSysProcAttr(false)
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("stdin pipe: %v", err)
	}
	t.Cleanup(func() { _ = input.Close() })
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	t.Cleanup(func() { _ = stdout.Close() })
	if err := cmd.Start(); err != nil {
		t.Fatalf("start owned runtime: %v", err)
	}
	released := false
	t.Cleanup(func() {
		if !released {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			_ = cmd.Wait()
		}
	})
	identity, err := processidentity.Capture(cmd.Process.Pid)
	if err != nil {
		t.Fatalf("capture runtime identity: %v", err)
	}
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("read descendant pid: %v", err)
	}
	childPID, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || childPID <= 0 {
		t.Fatalf("descendant pid = %q, err = %v", line, err)
	}
	childIdentity, err := processidentity.Capture(childPID)
	if err != nil {
		t.Fatalf("capture descendant identity: %v", err)
	}
	_ = stdout.Close()
	t.Cleanup(func() {
		state, err := processidentity.Inspect(childIdentity)
		if err == nil && state == processidentity.StateAlive {
			_ = syscall.Kill(childPID, syscall.SIGKILL)
		}
	})
	if err := input.Close(); err != nil {
		t.Fatalf("release owned runtime: %v", err)
	}
	released = true
	return cmd, identity, childIdentity

}
