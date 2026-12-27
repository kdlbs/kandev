//go:build unix

package mcpconfig

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestExecNativeMCPCommandRunnerRetainsWaitDelayExitStatus(t *testing.T) {
	root := t.TempDir()
	pidPath := filepath.Join(root, "child.pid")
	command := filepath.Join(root, "native-fixture")
	script := "#!/bin/sh\n(sleep 30) &\nprintf '%s\\n' \"$!\" > \"" + pidPath + "\"\nprintf complete\nexit 0\n"
	if err := os.WriteFile(command, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}

	result, err := (ExecNativeMCPCommandRunner{}).Run(context.Background(), command, []string{"mcp"}, root, nil)
	if !errors.Is(err, exec.ErrWaitDelay) {
		t.Fatalf("runner error = %v, want exec.ErrWaitDelay", err)
	}
	if result.ExitCode != 0 {
		t.Fatalf("runner exit code = %d, want observed zero exit code", result.ExitCode)
	}
	pidData, err := os.ReadFile(pidPath)
	if err != nil {
		t.Fatalf("read child PID: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(pidData)))
	if err != nil {
		t.Fatalf("parse child PID: %v", err)
	}
	waitForNativeMCPProcessGone(t, pid)
}

func TestNativeMCPCommandNonzeroExitKeepsOutputClassificationWithCleanupFailure(t *testing.T) {
	for _, tc := range []struct {
		name      string
		operation string
		stderr    string
		want      NativeMCPStatus
	}{
		{name: "authentication", operation: "list-tools", stderr: "Failed to list tools: Authentication required", want: NativeMCPStatusAuthenticationRequired},
		{name: "approval", operation: "enable", want: NativeMCPStatusApprovalFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command("sh", "-c", "exit 7")
			err := cmd.Run()
			if err == nil {
				t.Fatal("fixture command unexpectedly succeeded")
			}
			exitCode := cmd.ProcessState.ExitCode()
			code, diagnostic, resultErr := nativeMCPCommandResult(err, errors.New("cleanup token=private"), exitCode, &exitCode)
			if resultErr != nil {
				t.Fatalf("nativeMCPCommandResult error = %v, want output classification to continue", resultErr)
			}
			if code != 7 || diagnostic == nil {
				t.Fatalf("command result = code %d, diagnostic %#v; want exit 7 and cleanup detail", code, diagnostic)
			}
			if diagnostic.ExitCode == nil || *diagnostic.ExitCode != 7 {
				t.Fatalf("diagnostic exit code = %v, want observed 7", diagnostic.ExitCode)
			}
			result := NativeMCPCommandResult{
				ExitCode: code, ExitCodeObserved: true, Stderr: []byte(tc.stderr), Diagnostic: diagnostic,
			}
			adapter := CursorNativeMCPAdapter{Executable: "cursor-agent", Runner: oneShotNativeMCPRunner{result: result}}
			var readiness NativeMCPReadiness
			if tc.operation == "enable" {
				readiness = adapter.Enable(context.Background(), "/workspace", nil, "server")
			} else {
				readiness = adapter.Verify(context.Background(), "/workspace", nil, "server")
			}
			if readiness.Status != tc.want {
				t.Fatalf("readiness status = %q, want %q", readiness.Status, tc.want)
			}
			if readiness.Diagnostic == nil || readiness.Diagnostic.CleanupMessage == "" || strings.Contains(readiness.Diagnostic.CleanupMessage, "private") {
				t.Fatalf("readiness diagnostic = %#v, want sanitized cleanup detail", readiness.Diagnostic)
			}
		})
	}
}

func TestExecNativeMCPCommandRunnerBoundsInheritedPipeAfterCancellation(t *testing.T) {
	root := t.TempDir()
	started := filepath.Join(root, "started")
	pidPath := filepath.Join(root, "child.pid")
	command := filepath.Join(root, "native-fixture")
	script := "#!/bin/sh\n(sleep 30) &\nprintf '%s\\n' \"$!\" > \"" + pidPath + "\"\nprintf started > \"" + started + "\"\nwait\n"
	if err := os.WriteFile(command, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type result struct {
		value NativeMCPCommandResult
		err   error
	}
	finished := make(chan result, 1)
	go func() {
		value, err := (ExecNativeMCPCommandRunner{}).Run(ctx, command, []string{"mcp"}, root, map[string]string{"PATH": os.Getenv("PATH")})
		finished <- result{value: value, err: err}
	}()
	waitForNativeMCPFile(t, started)
	pidData, err := os.ReadFile(pidPath)
	if err != nil {
		t.Fatalf("read child PID: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(pidData)))
	if err != nil {
		t.Fatalf("parse child PID: %v", err)
	}
	cancel()
	select {
	case got := <-finished:
		if !errors.Is(got.err, context.Canceled) {
			t.Fatalf("runner error = %v, want context cancellation", got.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("runner remained blocked by descendant inheriting stdout")
	}
	waitForNativeMCPProcessGone(t, pid)
}

// @covers AC-AGENTS-MCP-PREP-002.11
func TestNativeMCPCleanupSignalErrorRequiresGroupExit(t *testing.T) {
	const pid = 4242
	for _, tc := range []struct {
		name          string
		probesPresent int
		want          error
	}{
		{name: "group exits after the signal error", probesPresent: 2},
		{name: "group survives the cleanup deadline", probesPresent: -1, want: syscall.EPERM},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			probes := 0
			err := terminateNativeMCPProcessGroup(ctx, pid, func(target int, signal syscall.Signal) error {
				if target != -pid {
					t.Fatalf("signal target = %d, want process group %d", target, -pid)
				}
				if signal == syscall.SIGKILL {
					return syscall.EPERM
				}
				probes++
				if tc.probesPresent >= 0 && probes > tc.probesPresent {
					return syscall.ESRCH
				}
				return syscall.EPERM
			})
			if !errors.Is(err, tc.want) {
				t.Fatalf("cleanup error = %v, want %v", err, tc.want)
			}
			if tc.want != nil && ctx.Err() == nil {
				t.Fatal("cleanup reported a surviving group before its deadline")
			}
		})
	}
}

func isNativeMCPProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	if runtime.GOOS == "linux" {
		if raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid)); err == nil {
			if end := bytes.LastIndexByte(raw, ')'); end >= 0 && end+2 < len(raw) {
				return raw[end+2] != 'Z'
			}
		}
	}
	return true
}

func waitForNativeMCPProcessGone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for isNativeMCPProcessAlive(pid) {
		select {
		case <-deadline.C:
			t.Fatalf("descendant process %d survived command cancellation", pid)
		case <-ticker.C:
		}
	}
}

func waitForNativeMCPFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %q", path)
}
