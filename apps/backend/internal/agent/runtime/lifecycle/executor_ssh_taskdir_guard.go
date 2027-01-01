package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
)

const sshUnconfirmedTaskMarkerSuffix = ".kandev-environment-script-stop-unconfirmed"

var sshRunnerRootPattern = regexp.MustCompile(`^/tmp/kandev-script-[0-9a-f]{32}$`)
var windowsRunnerRootNamePattern = regexp.MustCompile(`^kandev-script-[0-9a-f]{32}$`)
var windowsRunnerRootPathPattern = regexp.MustCompile(`^(?:[A-Za-z]:[\\/]|\\\\[^\\/]+[\\/][^\\/]+[\\/]).*[\\/]kandev-script-[0-9a-f]{32}$`)

var activeScriptRunnerRoots = struct {
	sync.Mutex
	roots map[string]int
}{roots: make(map[string]int)}

var errSSHEnvironmentScriptStillRunning = errors.New("ssh: environment script still running")

func reserveSSHTaskDir(ctx context.Context, client *ssh.Client, taskDir string, invocations ...scriptRunnerInvocation) error {
	marker := taskDir + sshUnconfirmedTaskMarkerSuffix
	var err error
	if isWindowsRemotePath(taskDir) {
		script, buildErr := windowsTaskDirMarkerCreateScript(marker, invocations)
		if buildErr != nil {
			return errors.New("ssh: reserve task directory for environment script")
		}
		_, _, err = runPowerShell(ctx, client, defaultWindowsLoginShell, script, false)
	} else {
		roots, buildErr := posixRunnerRoots(invocations)
		if buildErr != nil {
			return errors.New("ssh: reserve task directory for environment script")
		}
		script := "umask 077; set -C; printf '%s\\n' " + quoteShellArgs(roots) + " >" + shellQuote(marker)
		_, _, err = runSSHCommand(ctx, client, sshPOSIXCommand(script))
	}
	if err != nil {
		if recoveryErr := checkSSHTaskDirStopMarker(ctx, client, taskDir); recoveryErr != nil {
			return recoveryErr
		}
		return errors.New("ssh: reserve task directory for environment script")
	}
	return nil
}

func posixRunnerRoots(invocations []scriptRunnerInvocation) ([]string, error) {
	if len(invocations) == 0 {
		return nil, errors.New("script runner roots are required")
	}
	roots := make([]string, len(invocations))
	for index, invocation := range invocations {
		if !sshRunnerRootPattern.MatchString(invocation.rootDir) {
			return nil, errors.New("invalid script runner root")
		}
		roots[index] = invocation.rootDir
	}
	return roots, nil
}

func releaseSSHTaskDirReservation(ctx context.Context, client *ssh.Client, taskDir string) error {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sshCleanupTimeout)
	defer cancel()
	marker := taskDir + sshUnconfirmedTaskMarkerSuffix
	var err error
	if isWindowsRemotePath(taskDir) {
		script := "[System.IO.File]::Delete(" + powerShellQuote(marker) + ")"
		_, _, err = runPowerShell(cleanupCtx, client, defaultWindowsLoginShell, script, false)
	} else {
		_, _, err = runSSHCommand(cleanupCtx, client, sshPOSIXCommand("rm -f "+shellQuote(marker)))
	}
	if err != nil {
		return errors.New("ssh: release task directory after confirmed environment script stop")
	}
	return nil
}

func preserveUnconfirmedSSHTaskDir(_ context.Context, _ *ssh.Client, _ string, cause error) error {
	if !errors.Is(cause, errEnvironmentScriptNotStopped) {
		return cause
	}
	return fmt.Errorf("ssh: task directory retained and retry blocked after an unconfirmed stop: %w", cause)
}

func checkSSHTaskDirStopMarker(ctx context.Context, client *ssh.Client, taskDir string) error {
	if isWindowsRemotePath(taskDir) {
		return recoverWindowsSSHTaskDirStopMarker(ctx, client, taskDir)
	}
	return recoverPOSIXSSHTaskDirStopMarker(ctx, client, taskDir)
}

func recoverPOSIXSSHTaskDirStopMarker(ctx context.Context, client *ssh.Client, taskDir string) error {
	marker := taskDir + sshUnconfirmedTaskMarkerSuffix
	read := "if [ -e " + shellQuote(marker) + " ]; then printf 'kandev-marker-present\\n'; cat " + shellQuote(marker) + "; else printf 'kandev-marker-absent\\n'; fi"
	output, _, err := runSSHCommand(ctx, client, sshPOSIXCommand(read))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("ssh: check task directory stop marker failed")
	}
	roots, present, err := parsePOSIXRunnerRoots(output)
	if err != nil {
		return retainedSSHTaskDirError()
	}
	if !present {
		return nil
	}
	for _, root := range roots {
		if isActiveScriptRunnerRoot("posix:" + root) {
			return errSSHEnvironmentScriptStillRunning
		}
	}
	for _, root := range roots {
		if err := confirmPOSIXRunnerRoot(ctx, client, root); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return retainedSSHTaskDirError()
		}
	}
	if err := releaseSSHTaskDirReservation(ctx, client, taskDir); err != nil {
		return retainedSSHTaskDirError()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return nil
}

func parsePOSIXRunnerRoots(output string) ([]string, bool, error) {
	lines := strings.Split(output, "\n")
	markerIndex := -1
	for index, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		if line == "kandev-marker-absent" {
			return nil, false, nil
		}
		if line == "kandev-marker-present" {
			markerIndex = index
			break
		}
	}
	if markerIndex < 0 {
		return nil, false, errors.New("invalid task directory marker")
	}
	lines = lines[markerIndex+1:]
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 || lines[0] == "" {
		return nil, false, errors.New("empty task directory marker")
	}
	for _, root := range lines {
		if !sshRunnerRootPattern.MatchString(root) {
			return nil, false, errors.New("invalid task directory runner root")
		}
	}
	return lines, true, nil
}

func confirmPOSIXRunnerRoot(ctx context.Context, client *ssh.Client, root string) error {
	check := "if [ -e " + shellQuote(root) + " ]; then printf 'kandev-runner-root-present\\n'; else printf 'kandev-runner-root-missing\\n'; fi"
	output, _, err := runSSHCommand(ctx, client, sshPOSIXCommand(check))
	if err != nil {
		return err
	}
	status, parseErr := parsePOSIXRunnerRootStatus(output)
	if parseErr != nil {
		return parseErr
	}
	if status == kubernetesStatusMissing {
		return nil
	}
	confirmCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), scriptRunnerConfirmTimeout)
	defer cancel()
	_, _, err = runSSHCommand(confirmCtx, client, sshPOSIXCommand(scriptRunnerConfirmCommand(root)))
	if err == nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func parsePOSIXRunnerRootStatus(output string) (string, error) {
	status := ""
	for _, line := range strings.Split(output, "\n") {
		switch strings.TrimSuffix(line, "\r") {
		case "kandev-runner-root-present":
			if status != "" {
				return "", errors.New("invalid runner root check result")
			}
			status = "present"
		case "kandev-runner-root-missing":
			if status != "" {
				return "", errors.New("invalid runner root check result")
			}
			status = kubernetesStatusMissing
		}
	}
	if status == "" {
		return "", errors.New("invalid runner root check result")
	}
	return status, nil
}

func scriptRunnerConfirmCommand(root string) string {
	confirm := root + "/confirm.sh"
	state := root + "/state"
	return "sh " + shellQuote(confirm) + " " + shellQuote(state) + "\nconfirm_status=$?\n" +
		"if [ \"$confirm_status\" -eq 0 ]; then rm -rf " + shellQuote(root) + "; fi\nexit \"$confirm_status\""
}

func recoverWindowsSSHTaskDirStopMarker(ctx context.Context, client *ssh.Client, taskDir string) error {
	marker := taskDir + sshUnconfirmedTaskMarkerSuffix
	readCtx, readCancel := context.WithTimeout(context.WithoutCancel(ctx), scriptRunnerConfirmTimeout)
	readOutput, _, readErr := runPowerShell(readCtx, client, defaultWindowsLoginShell, windowsTaskDirMarkerReadScript(marker), false)
	readCancel()
	if readErr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return retainedSSHTaskDirError()
	}
	roots, present, parseErr := parseWindowsRunnerRoots(readOutput)
	if parseErr != nil {
		return retainedSSHTaskDirError()
	}
	if !present {
		return nil
	}
	for _, root := range roots {
		if isActiveScriptRunnerRoot("windows:" + strings.ToLower(windowsRootName(root))) {
			return errSSHEnvironmentScriptStillRunning
		}
	}
	script := windowsTaskDirMarkerRecoveryScript(marker)
	confirmCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), scriptRunnerConfirmTimeout)
	defer cancel()
	if _, _, err := runPowerShell(confirmCtx, client, defaultWindowsLoginShell, script, false); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return retainedSSHTaskDirError()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return nil
}

func windowsTaskDirMarkerReadScript(marker string) string {
	return `$ErrorActionPreference = 'Stop'
$marker = ` + powerShellQuote(marker) + `
if (-not (Test-Path -LiteralPath $marker -PathType Leaf)) { Write-Output 'kandev-marker-absent'; exit 0 }
try { $roots = [System.IO.File]::ReadAllLines($marker) } catch { exit 1 }
$tempRoot = [System.IO.Path]::GetFullPath([System.IO.Path]::GetTempPath()).TrimEnd([char[]]@('\\', '/'))
$pattern = '^' + [regex]::Escape($tempRoot) + '[\\/]+kandev-script-[0-9a-f]{32}$'
if ($roots.Length -eq 0) { exit 1 }
foreach ($root in $roots) { if ($root -cnotmatch $pattern) { exit 1 } }
Write-Output 'kandev-marker-present'
foreach ($root in $roots) { Write-Output $root }
`
}

func parseWindowsRunnerRoots(output string) ([]string, bool, error) {
	lines := strings.Split(output, "\n")
	markerIndex := -1
	for index, raw := range lines {
		line := strings.TrimSuffix(raw, "\r")
		if line == "kandev-marker-absent" {
			return nil, false, nil
		}
		if line == "kandev-marker-present" {
			markerIndex = index
			break
		}
	}
	if markerIndex < 0 {
		return nil, false, errors.New("invalid Windows task directory marker")
	}
	roots := make([]string, 0, len(lines)-markerIndex-1)
	for _, raw := range lines[markerIndex+1:] {
		root := strings.TrimSuffix(raw, "\r")
		if root == "" {
			continue
		}
		if !windowsRunnerRootPathPattern.MatchString(root) || !windowsRunnerRootNamePattern.MatchString(windowsRootName(root)) {
			return nil, false, errors.New("invalid Windows script runner root")
		}
		roots = append(roots, root)
	}
	if len(roots) == 0 {
		return nil, false, errors.New("empty Windows task directory marker")
	}
	return roots, true, nil
}

func windowsRootName(root string) string {
	root = strings.ReplaceAll(root, `\`, "/")
	return root[strings.LastIndex(root, "/")+1:]
}

func registerActiveScriptRunnerRoots(invocations []scriptRunnerInvocation) func() {
	keys := make([]string, 0, len(invocations))
	activeScriptRunnerRoots.Lock()
	for _, invocation := range invocations {
		key := invocation.rootDir
		if invocation.windowsRootName != "" {
			key = "windows:" + strings.ToLower(invocation.windowsRootName)
		} else {
			key = "posix:" + key
		}
		if key == "posix:" || key == "windows:" {
			continue
		}
		activeScriptRunnerRoots.roots[key]++
		keys = append(keys, key)
	}
	activeScriptRunnerRoots.Unlock()
	return func() {
		activeScriptRunnerRoots.Lock()
		defer activeScriptRunnerRoots.Unlock()
		for _, key := range keys {
			if activeScriptRunnerRoots.roots[key] <= 1 {
				delete(activeScriptRunnerRoots.roots, key)
			} else {
				activeScriptRunnerRoots.roots[key]--
			}
		}
	}
}

func isActiveScriptRunnerRoot(key string) bool {
	activeScriptRunnerRoots.Lock()
	defer activeScriptRunnerRoots.Unlock()
	return activeScriptRunnerRoots.roots[key] > 0
}

func windowsTaskDirMarkerCreateScript(marker string, invocations []scriptRunnerInvocation) (string, error) {
	if len(invocations) == 0 {
		return "", errors.New("script runner roots are required")
	}
	roots := make([]string, 0, len(invocations))
	for _, invocation := range invocations {
		if !windowsRunnerRootNamePattern.MatchString(invocation.windowsRootName) {
			return "", errors.New("invalid Windows script runner root")
		}
		roots = append(roots, "[System.IO.Path]::GetFullPath((Join-Path $env:TEMP "+powerShellQuote(invocation.windowsRootName)+"))")
	}
	return "$marker = " + powerShellQuote(marker) + "\n$roots = @(" + strings.Join(roots, ", ") + ")\n" +
		"$content = [string]::Join([Environment]::NewLine, $roots) + [Environment]::NewLine\n" +
		"$stream = [System.IO.File]::Open($marker, [System.IO.FileMode]::CreateNew, [System.IO.FileAccess]::Write, [System.IO.FileShare]::None)\n" +
		"try { $writer = [System.IO.StreamWriter]::new($stream, [System.Text.UTF8Encoding]::new($false)); $writer.Write($content); $writer.Dispose() } finally { $stream.Dispose() }", nil
}

func windowsTaskDirMarkerRecoveryScript(marker string) string {
	return `$ErrorActionPreference = 'Stop'
$marker = ` + powerShellQuote(marker) + `
if (-not (Test-Path -LiteralPath $marker -PathType Leaf)) { exit 0 }
try { $roots = [System.IO.File]::ReadAllLines($marker) } catch { exit 1 }
$tempRoot = [System.IO.Path]::GetFullPath([System.IO.Path]::GetTempPath()).TrimEnd([char[]]@('\', '/'))
$pattern = '^' + [regex]::Escape($tempRoot) + '[\\/]+kandev-script-([0-9a-f]{32})$'
if ($roots.Length -eq 0) { exit 1 }
foreach ($root in $roots) { if ($root -cnotmatch $pattern) { exit 1 } }
Add-Type -TypeDefinition @'
` + windowsScriptJobType + `
'@
foreach ($root in $roots) {
  if (Test-Path -LiteralPath $root) {
    $match = [regex]::Match($root, $pattern)
    $jobName = 'Local\KandevScript-' + $match.Groups[1].Value
    $statePath = Join-Path $root 'state.txt'
    if (-not [KandevScriptJob]::Confirm($statePath, $jobName)) { exit 1 }
    Remove-Item -LiteralPath $root -Recurse -Force
  }
}
[System.IO.File]::Delete($marker)
`
}

func retainedSSHTaskDirError() error {
	return errors.New("ssh: task directory is retained after an unconfirmed script stop")
}

func sshPOSIXCommand(command string) string {
	return "sh -c " + crossShellQuote(command)
}
