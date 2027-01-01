package lifecycle

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSSHWindowsScriptRunnerUsesLoaderSemanticsAndUTF8BOM(t *testing.T) {
	invocation, err := newWindowsScriptRunnerInvocation("Write-Output 'café'", "powershell", time.Second)
	require.NoError(t, err)
	for _, want := range []string{
		"[System.Text.UTF8Encoding]::new($true)",
		"function Invoke-KandevNative",
		"$__kLastOk = $?",
		"if (-not $__kLastOk)",
		"if ($LASTEXITCODE -is [int] -and $LASTEXITCODE -ne 0) { exit $LASTEXITCODE }",
		"WriteState(statePath, runnerPid, runnerTicks, name, \"timeout_pending\")",
	} {
		require.Contains(t, invocation.runCommand, want)
	}
	require.Contains(t, invocation.confirmCommand, "$state.EndsWith('|timeout_pending')")
	require.Contains(t, invocation.confirmCommand, "kandev-script-timeout")
	encoded := base64.StdEncoding.EncodeToString([]byte("Write-Output 'café'"))
	require.Contains(t, invocation.runCommand, encoded)
}

func TestSSHWindowsTaskDirectoryMarkerStoresAndValidatesRunnerRoots(t *testing.T) {
	invocations := []scriptRunnerInvocation{
		{windowsRootName: "kandev-script-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		{windowsRootName: "kandev-script-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
	}
	create, err := windowsTaskDirMarkerCreateScript(`C:\tasks\task.marker`, invocations)
	require.NoError(t, err)
	require.Contains(t, create, `[System.IO.Path]::GetFullPath((Join-Path $env:TEMP 'kandev-script-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'))`)
	require.Contains(t, create, `[System.IO.Path]::GetFullPath((Join-Path $env:TEMP 'kandev-script-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb'))`)

	recovery := windowsTaskDirMarkerRecoveryScript(`C:\tasks\task.marker`)
	validate := strings.Index(recovery, `foreach ($root in $roots) { if ($root -cnotmatch $pattern) { exit 1 } }`)
	loadJob := strings.Index(recovery, "Add-Type -TypeDefinition")
	confirm := strings.Index(recovery, "[KandevScriptJob]::Confirm")
	removeMarker := strings.LastIndex(recovery, "[System.IO.File]::Delete($marker)")
	if validate < 0 || loadJob <= validate || confirm <= loadJob || removeMarker <= confirm {
		t.Fatalf("Windows marker recovery order is unsafe: %s", recovery)
	}
}

func TestSSHWindowsScriptRunnerJobObject(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows Job Objects require Windows")
	}
	for _, tc := range []struct {
		name    string
		limit   time.Duration
		wantRun bool
	}{
		{name: "timeout kills child", limit: 3 * time.Second, wantRun: false},
		{name: "success keeps background child", limit: 5 * time.Second, wantRun: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			pidPath := filepath.Join(root, "child.pid")
			markerPath := filepath.Join(root, "child-finished")
			childWait := 5
			if tc.wantRun {
				childWait = 2
			}
			child := "Start-Sleep -Seconds " + strconv.Itoa(childWait) + "; [System.IO.File]::WriteAllText(" +
				powerShellQuote(markerPath) + ", 'finished')"
			encodedChild := encodePowerShellCommand(child)
			start := "Start-Process powershell.exe -ArgumentList @('-NoProfile','-NonInteractive','-EncodedCommand','" +
				encodedChild + "') -PassThru"
			script := "$childProcess = " + start + "\nSet-Content -LiteralPath " + powerShellQuote(pidPath) +
				" -Value $childProcess.Id\n"
			if !tc.wantRun {
				script += "Start-Sleep -Seconds 30\n"
			}
			invocation, err := newWindowsScriptRunnerInvocation(script, "powershell", tc.limit)
			require.NoError(t, err)
			var commandResults []string
			run := func(ctx context.Context, command string) (string, error) {
				scriptPath := filepath.Join(root, fmt.Sprintf("command-%d.ps1", len(commandResults)+1))
				scriptFile := append([]byte{0xef, 0xbb, 0xbf}, []byte(command)...)
				if err := os.WriteFile(scriptPath, scriptFile, 0o600); err != nil {
					commandResults = append(commandResults, fmt.Sprintf("call %d: error=%v", len(commandResults)+1, err))
					return "", err
				}
				cmd := exec.CommandContext(ctx, "powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive",
					"-ExecutionPolicy", "Bypass", "-File", scriptPath)
				output, err := cmd.CombinedOutput()
				commandResults = append(commandResults, fmt.Sprintf("call %d: error=%v output=%s", len(commandResults)+1, err, strings.TrimSpace(string(output))))
				if len(commandResults) == 1 {
					statePath := filepath.Join(os.TempDir(), invocation.windowsRootName, "state.txt")
					state, stateErr := os.ReadFile(statePath)
					commandResults[0] += fmt.Sprintf(" state=%q stateErr=%v", strings.TrimSpace(string(state)), stateErr)
				}
				return string(output), err
			}
			result, err := runScriptWithConfirmation(context.Background(), invocation, run)
			diagnostics := fmt.Sprintf("runner and confirmation commands:\n%s", strings.Join(commandResults, "\n"))
			require.NoError(t, err, "%s", diagnostics)
			pidData, readErr := os.ReadFile(pidPath)
			require.NoError(t, readErr, "%s", diagnostics)
			pid, parseErr := strconv.Atoi(strings.TrimSpace(string(pidData)))
			require.NoError(t, parseErr, "%s", diagnostics)
			t.Cleanup(func() { stopWindowsTestProcess(pid) })
			if tc.wantRun {
				require.False(t, result.failed, "result=%+v\n%s", result, diagnostics)
				require.Eventually(t, func() bool {
					_, err := os.Stat(markerPath)
					return err == nil
				}, 5*time.Second, 100*time.Millisecond, "%s", diagnostics)
				require.Eventually(t, func() bool { return !windowsProcessAlive(pid) }, 5*time.Second, 100*time.Millisecond, "%s", diagnostics)
			} else {
				require.True(t, result.failed, "result=%+v\n%s", result, diagnostics)
				require.True(t, result.timedOut, "result=%+v\n%s", result, diagnostics)
				require.Eventually(t, func() bool { return !windowsProcessAlive(pid) }, 5*time.Second, 100*time.Millisecond, "%s", diagnostics)
				_, statErr := os.Stat(markerPath)
				require.True(t, os.IsNotExist(statErr), "timed-out child wrote after its parent stopped\n%s", diagnostics)
			}
		})
	}
}

func stopWindowsTestProcess(pid int) {
	cmd := exec.Command("powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-Command",
		"Stop-Process -Id "+strconv.Itoa(pid)+" -Force -ErrorAction SilentlyContinue")
	_ = cmd.Run()
}

func windowsProcessAlive(pid int) bool {
	cmd := exec.Command("powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-Command",
		"if (Get-Process -Id "+strconv.Itoa(pid)+" -ErrorAction SilentlyContinue) { exit 0 } else { exit 1 }")
	return cmd.Run() == nil
}
