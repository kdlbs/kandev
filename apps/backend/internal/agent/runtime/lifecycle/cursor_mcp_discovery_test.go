package lifecycle

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestCursorMCPDiscoveryOverlap(t *testing.T) {
	manager, execution, _ := newCursorMCPRecoveryFixture(t)
	core, observed := observer.New(zapcore.WarnLevel)
	log, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	manager.logger = log

	dir := t.TempDir()
	command := filepath.Join(dir, "cursor-agent")
	callLog := filepath.Join(dir, "calls")
	release := filepath.Join(dir, "release")
	started := filepath.Join(dir, "started")
	script := "#!/bin/sh\n" +
		"set -eu\n" +
		"printf '%s:%s\n' \"$MCP_MODE\" \"$MCP_ACCESS_TOKEN\" >> \"$MCP_CALLS\"\n" +
		"printf started > \"$MCP_STARTED\"\n" +
		"while [ ! -e \"$MCP_RELEASE\" ]; do sleep 0.01; done\n" +
		"if [ \"$MCP_MODE\" = fail ]; then printf 'token=canary-secret\n' >&2; exit 7; fi\n" +
		"printf 'Tools for harness-server (1):\n- fixture_tool ()\n'\n"
	require.NoError(t, os.WriteFile(command, []byte(script), 0o700))
	t.Cleanup(func() { _ = os.WriteFile(release, []byte("release"), 0o600) })
	setCursorMCPDiscoveryRuntimeEnv(execution, "fail", "credential-one", callLog, release, started)
	adapter := mcpconfig.CursorNativeMCPAdapter{
		Executable: command,
		Runner:     mcpconfig.ExecNativeMCPCommandRunner{},
		Timeout:    20 * time.Second,
	}
	target := cursorNativeMCPApprovalTarget{serverID: "harness-server", fingerprint: "config-fingerprint"}
	recorder := &prepareProgressRecorder{preparationID: "preparation-overlap"}

	firstCtx, cancelFirst := context.WithCancel(context.Background())
	defer cancelFirst()
	first := manager.beginCursorNativeMCPDiscovery(firstCtx, execution, recorder, target, adapter)
	waitForCursorMCPDiscoveryFile(t, started)

	secondCtx, cancelSecond := context.WithCancel(context.Background())
	defer cancelSecond()
	second := manager.beginCursorNativeMCPDiscovery(secondCtx, execution, recorder, target, adapter)
	assertCursorMCPDiscoveryWaiters(t, manager, execution, recorder, target, adapter, 2)
	require.Equal(t, []string{"fail:credential-one"}, cursorMCPDiscoveryCallLog(t, callLog))
	cancelFirst()
	firstResult := first.wait(firstCtx)
	require.Equal(t, "canceled", firstResult.ReasonCode)

	setCursorMCPDiscoveryRuntimeEnv(execution, "fail", "credential-two", callLog, release, started)
	distinctCredential := manager.beginCursorNativeMCPDiscovery(context.Background(), execution, recorder, target, adapter)
	waitForCursorMCPDiscoveryCalls(t, callLog, 2)
	require.NoError(t, os.WriteFile(release, []byte("release"), 0o600))
	failed := second.wait(secondCtx)
	distinctCredentialResult := distinctCredential.wait(context.Background())
	require.Equal(t, mcpconfig.NativeMCPStatusConnectionFailed, distinctCredentialResult.Status)
	require.Equal(t, mcpconfig.NativeMCPStatusConnectionFailed, failed.Status)
	require.NotNil(t, failed.Diagnostic)
	require.Equal(t, mcpconfig.NativeMCPDiagnosticOperation("list_tools"), failed.Diagnostic.Operation)
	require.Equal(t, mcpconfig.NativeMCPDiagnosticStage("wait"), failed.Diagnostic.Stage)
	require.NotNil(t, failed.Diagnostic.ExitCode)
	require.Equal(t, 7, *failed.Diagnostic.ExitCode)
	require.LessOrEqual(t, len(failed.Diagnostic.Message), 1024)
	require.NotContains(t, failed.Diagnostic.Message, "canary-secret")
	manager.logCursorMCPDiagnostic(execution, recorder, target.serverID, failed.Diagnostic)

	entries := observed.FilterMessage("native MCP preparation failed").All()
	require.Len(t, entries, 1)
	fields := entries[0].ContextMap()
	require.Equal(t, "preparation-overlap", fields["preparation_id"])
	require.Equal(t, "list_tools", fields["operation"])
	require.Equal(t, "wait", fields["stage"])
	require.Equal(t, int64(7), fields["exit_code"])
	require.NotContains(t, fields["message"], "canary-secret")
	callLogEntries := cursorMCPDiscoveryCallLog(t, callLog)
	require.NotContains(t, strings.Join(callLogEntries, "\n"), "canary-secret")
	require.Equal(t, []string{"fail:credential-one", "fail:credential-two"}, callLogEntries)

	setCursorMCPDiscoveryRuntimeEnv(execution, "fail", "credential-one", callLog, release, started)
	retrySameConfig := manager.beginCursorNativeMCPDiscovery(context.Background(), execution, recorder, target, adapter)
	retriedFailure := retrySameConfig.wait(context.Background())
	require.Equal(t, mcpconfig.NativeMCPStatusConnectionFailed, retriedFailure.Status)
	require.Equal(t, []string{"fail:credential-one", "fail:credential-two", "fail:credential-one"}, cursorMCPDiscoveryCallLog(t, callLog))

	setCursorMCPDiscoveryRuntimeEnv(execution, "success", "credential-two", callLog, release, started)
	retry := manager.beginCursorNativeMCPDiscovery(context.Background(), execution, recorder, target, adapter)
	retried := retry.wait(context.Background())
	require.Equal(t, mcpconfig.NativeMCPStatusReady, retried.Status)
	require.Nil(t, retried.Diagnostic)
	require.Equal(t, []string{"fail:credential-one", "fail:credential-two", "fail:credential-one", "success:credential-two"}, cursorMCPDiscoveryCallLog(t, callLog))
}

func TestCursorMCPDiscoveryOverlapCustomRunnerBypass(t *testing.T) {
	manager, execution, _ := newCursorMCPRecoveryFixture(t)
	dir := t.TempDir()
	command := filepath.Join(dir, "cursor-agent")
	require.NoError(t, os.WriteFile(command, []byte("#!/bin/sh\nprintf 'Tools for harness-server (1):\n- fixture_tool ()\n'\n"), 0o700))
	adapter := mcpconfig.CursorNativeMCPAdapter{Executable: command, Timeout: 20 * time.Second}
	target := cursorNativeMCPApprovalTarget{serverID: "harness-server", fingerprint: "config-fingerprint"}
	recorder := &prepareProgressRecorder{preparationID: "preparation-custom-runner"}
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	released := false
	t.Cleanup(func() {
		if !released {
			close(release)
		}
	})
	runner := cursorMCPDiscoveryBlockingRunner{started: started, release: release, credential: "canary-secret"}
	adapter.Runner = runner
	firstWaiter := beginCursorMCPDiscoveryAsync(manager, execution, recorder, target, adapter)
	waitForCursorMCPDiscoverySignal(t, started)

	adapter.Runner = runner
	secondWaiter := beginCursorMCPDiscoveryAsync(manager, execution, recorder, target, adapter)
	waitForCursorMCPDiscoverySignal(t, started)
	close(release)
	released = true

	first := <-firstWaiter
	second := <-secondWaiter
	require.Equal(t, mcpconfig.NativeMCPStatusReady, first.wait(context.Background()).Status)
	require.Equal(t, mcpconfig.NativeMCPStatusReady, second.wait(context.Background()).Status)
}

func beginCursorMCPDiscoveryAsync(
	manager *Manager,
	execution *AgentExecution,
	recorder *prepareProgressRecorder,
	target cursorNativeMCPApprovalTarget,
	adapter mcpconfig.CursorNativeMCPAdapter,
) <-chan *cursorNativeMCPDiscoveryWaiter {
	waiter := make(chan *cursorNativeMCPDiscoveryWaiter, 1)
	go func() {
		waiter <- manager.beginCursorNativeMCPDiscovery(context.Background(), execution, recorder, target, adapter)
	}()
	return waiter
}

type cursorMCPDiscoveryBlockingRunner struct {
	started    chan<- struct{}
	release    <-chan struct{}
	credential string
}

func (runner cursorMCPDiscoveryBlockingRunner) Run(
	context.Context,
	string,
	[]string,
	string,
	map[string]string,
) (mcpconfig.NativeMCPCommandResult, error) {
	runner.started <- struct{}{}
	<-runner.release
	return mcpconfig.NativeMCPCommandResult{
		Stdout: []byte("Tools for harness-server (1):\n- fixture_tool ()\n"), ExitCode: 0, ExitCodeObserved: true,
	}, nil
}

func waitForCursorMCPDiscoverySignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(2 * time.Second):
		t.Fatal("custom MCP command runner did not start independently")
	}
}

func setCursorMCPDiscoveryRuntimeEnv(execution *AgentExecution, mode, token, calls, release, started string) {
	execution.setRuntimeEnvironment(map[string]string{
		"HOME":             os.Getenv("HOME"),
		"MCP_MODE":         mode,
		"MCP_ACCESS_TOKEN": token,
		"MCP_CALLS":        calls,
		"MCP_RELEASE":      release,
		"MCP_STARTED":      started,
	})
}

func assertCursorMCPDiscoveryWaiters(
	t *testing.T,
	manager *Manager,
	execution *AgentExecution,
	recorder *prepareProgressRecorder,
	target cursorNativeMCPApprovalTarget,
	adapter mcpconfig.CursorNativeMCPAdapter,
	want int,
) {
	t.Helper()
	key, share := cursorNativeMCPDiscoveryFlightKey(execution, recorder, target, adapter, execution.RuntimeEnvironment())
	require.True(t, share)
	manager.cursorMCPDiscoveryFlights.mu.Lock()
	flight := manager.cursorMCPDiscoveryFlights.flights[key]
	got := 0
	if flight != nil {
		got = flight.waiters
	}
	manager.cursorMCPDiscoveryFlights.mu.Unlock()
	require.Equal(t, want, got)
}

func waitForCursorMCPDiscoveryFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		select {
		case <-deadline.C:
			t.Fatalf("timed out waiting for %s", path)
		case <-ticker.C:
		}
	}
}

func waitForCursorMCPDiscoveryCalls(t *testing.T, path string, count int) {
	t.Helper()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		if _, err := os.Stat(path); err == nil {
			if len(cursorMCPDiscoveryCallLog(t, path)) >= count {
				return
			}
		}
		select {
		case <-deadline.C:
			t.Fatalf("timed out waiting for %d command calls", count)
		case <-ticker.C:
		}
	}
}

func cursorMCPDiscoveryCallLog(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	return lines
}
