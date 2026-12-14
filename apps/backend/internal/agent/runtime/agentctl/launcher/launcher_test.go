package launcher

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
)

func TestLauncherConfigSupportsUnexpectedExitCallback(t *testing.T) {
	field, ok := reflect.TypeOf(Config{}).FieldByName("OnUnexpectedExit")
	if !ok {
		t.Fatal("launcher config has no unexpected-exit callback")
	}
	if field.Type != reflect.TypeOf((func())(nil)) {
		t.Fatalf("unexpected-exit callback type = %v, want func()", field.Type)
	}
}

func TestEnvironmentWithOverridesRemovesInheritedValues(t *testing.T) {
	got := environmentWithOverrides(
		[]string{"KANDEV_ACP_IDLE_TIMEOUT=host", "PATH=/bin", "DUP=old"},
		"KANDEV_ACP_IDLE_TIMEOUT=resolved",
		"DUP=new",
	)

	joined := strings.Join(got, "\n")
	if strings.Count(joined, "KANDEV_ACP_IDLE_TIMEOUT=") != 1 || !strings.Contains(joined, "KANDEV_ACP_IDLE_TIMEOUT=resolved") {
		t.Fatalf("resolved timeout override = %v", got)
	}
	if strings.Count(joined, "DUP=") != 1 || !strings.Contains(joined, "DUP=new") {
		t.Fatalf("duplicate override = %v", got)
	}
}

// The managed child must use the JSON relay envelope so private structured
// context cannot cross into backend logs through an inherited console format.
func TestChildEnvOverridesPinRelayParseableLogFormat(t *testing.T) {
	launcher := &Launcher{logger: newUnexpectedExitTestLogger(t)}

	overrides, err := launcher.childEnvOverrides("nonce")
	if err != nil {
		t.Fatalf("childEnvOverrides: %v", err)
	}

	env := environmentWithOverrides([]string{"AGENTCTL_LOG_FORMAT=console", "PATH=/bin", "AGENTCTL_LOG_FORMAT=text"}, overrides...)
	joined := strings.Join(env, "\n")
	if strings.Count(joined, "AGENTCTL_LOG_FORMAT=") != 1 || !strings.Contains(joined, "AGENTCTL_LOG_FORMAT=json") {
		t.Fatalf("managed child log format = %v, want a single pinned JSON override", env)
	}
}

func TestLauncherUnexpectedExitCallbackRunsForCleanAndFailedExit(t *testing.T) {
	for _, exitCode := range []int{0, 7} {
		t.Run(fmt.Sprintf("exit-%d", exitCode), func(t *testing.T) {
			called := startLauncherMonitorTest(t, exitCode, false)
			if !called {
				t.Fatalf("unexpected-exit callback was not called for exit code %d", exitCode)
			}
		})
	}
}

func TestRuntimeShutdownSuppressesRecovery(t *testing.T) {
	if called := startLauncherMonitorTest(t, 7, true); called {
		t.Fatal("unexpected-exit callback ran during intentional stop")
	}
}

func startLauncherMonitorTest(t *testing.T, exitCode int, stopping bool) bool {
	t.Helper()
	cmd := launcherExitCommand(exitCode)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatalf("start launcher child: %v", err)
	}

	callback := make(chan struct{}, 1)
	launcher := &Launcher{
		cmd:              cmd,
		exited:           make(chan struct{}),
		logger:           newUnexpectedExitTestLogger(t),
		onUnexpectedExit: func() { callback <- struct{}{} },
	}
	launcher.mu.Lock()
	launcher.stopping = stopping
	launcher.mu.Unlock()
	go launcher.monitorExit()

	select {
	case <-launcher.exited:
	case <-time.After(time.Second):
		t.Fatal("launcher monitor did not finish")
	}
	select {
	case <-callback:
		return true
	default:
		return false
	}
}

func launcherExitCommand(exitCode int) *exec.Cmd {
	code := strconv.Itoa(exitCode)
	if runtime.GOOS == "windows" {
		return exec.Command("cmd.exe", "/c", "exit", code)
	}
	return exec.Command("sh", "-c", "exit "+code)
}

func newUnexpectedExitTestLogger(t *testing.T) *logger.Logger {
	t.Helper()
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	if err != nil {
		t.Fatalf("new logger: %v", err)
	}
	return log
}

func TestCloseParentPipe_ClosesAndNils(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	defer func() { _ = r.Close() }()

	l := &Launcher{parentPipe: w}
	l.closeParentPipe()

	if l.parentPipe != nil {
		t.Error("parentPipe should be nil after closeParentPipe")
	}

	// Writing to the closed write-end should fail.
	_, err = w.Write([]byte("x"))
	if err == nil {
		t.Error("expected error writing to closed pipe")
	}
}

func TestCloseParentPipe_NilIsNoop(t *testing.T) {
	l := &Launcher{}
	// Must not panic.
	l.closeParentPipe()
	if l.parentPipe != nil {
		t.Error("parentPipe should remain nil")
	}
}

func TestCloseParentPipe_Idempotent(t *testing.T) {
	_, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}

	l := &Launcher{parentPipe: w}
	l.closeParentPipe()
	// Second call must not panic (double close).
	l.closeParentPipe()
}
