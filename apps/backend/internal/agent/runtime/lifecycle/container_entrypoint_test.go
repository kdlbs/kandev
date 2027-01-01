package lifecycle

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/constants"
)

func TestContainerEntrypointRecoversPrepareFailureAndRecordsResult(t *testing.T) {
	root := t.TempDir()
	controller := filepath.Join(root, "controller-started")
	required := filepath.Join(root, "required-step")
	resultPath := filepath.Join(root, "prepare-result")
	stub := writeEntrypointStub(t, root, "agentctl", "printf started >"+shellQuote(controller)+"\n")
	script := containerEntrypointForTest(t, stub, resultPath)
	if err := runContainerEntrypoint(t, script, map[string]string{
		"KANDEV_PREPARE_SCRIPT":        "false; printf prepare-failed; exit 7",
		"KANDEV_REQUIRED_STEPS_SCRIPT": "printf required >" + shellQuote(required),
		"KANDEV_PREPARE_RESULT_PATH":   resultPath,
	}); err != nil {
		t.Fatalf("entrypoint failed: %v", err)
	}
	for _, path := range []string{controller, required} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected entrypoint output %s: %v", path, err)
		}
	}
	if output, err := readEntrypointLogForTest(t, script, map[string]string{
		"KANDEV_PREPARE_SCRIPT":        "false; printf prepare-failed; exit 7",
		"KANDEV_REQUIRED_STEPS_SCRIPT": "true",
		"KANDEV_PREPARE_RESULT_PATH":   resultPath,
	}); err != nil || !strings.Contains(output, "prepare-failed") {
		t.Fatalf("failed prepare output log = %q, err=%v", output, err)
	}
	info, err := os.Stat(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() > 32772 || info.Mode().Perm() != 0o600 {
		t.Fatalf("prepare result file = size %d, mode %o; want bounded private file", info.Size(), info.Mode().Perm())
	}
	if data, err := os.ReadFile(resultPath); err != nil || string(data) != "7\n0\nprepare-failed" {
		t.Fatalf("prepare result = %q, err=%v", data, err)
	}
}

func TestContainerEntrypointDistinguishesTimeoutFromExit124(t *testing.T) {
	previousTimeout := constants.SetupScriptTimeout
	constants.SetupScriptTimeout = time.Second
	t.Cleanup(func() { constants.SetupScriptTimeout = previousTimeout })
	for _, tc := range []struct {
		name   string
		script string
		want   string
	}{
		{name: "timeout", script: "sleep 3", want: "124\n1\n"},
		{name: "exit 124", script: "exit 124", want: "124\n0\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			resultPath := filepath.Join(root, "result")
			stub := writeEntrypointStub(t, root, "agentctl", "exit 0\n")
			script := containerEntrypointForTest(t, stub, resultPath)
			if _, err := runContainerEntrypointWithUmask(t, script, map[string]string{
				"KANDEV_PREPARE_SCRIPT":        tc.script,
				"KANDEV_REQUIRED_STEPS_SCRIPT": "true",
				"KANDEV_PREPARE_RESULT_PATH":   resultPath,
			}, "0022"); err != nil {
				t.Fatalf("entrypoint failed: %v", err)
			}
			data, err := os.ReadFile(resultPath)
			if err != nil || !strings.HasPrefix(string(data), tc.want) {
				t.Fatalf("prepare result = %q, err=%v; want prefix %q", data, err, tc.want)
			}
		})
	}
}

func TestContainerTimeoutMarkerAllowsShellNoise(t *testing.T) {
	script := "confirm_output='bash warning: locale unavailable\nkandev-script-timeout\n'; KANDEV_SCRIPT_TIMED_OUT=0\n" +
		containerScriptTimeoutMarkerCheck + "\nprintf %s \"$KANDEV_SCRIPT_TIMED_OUT\""
	output, err := exec.Command("sh", "-c", script).CombinedOutput()
	if err != nil || string(output) != "1" {
		t.Fatalf("Docker timeout marker result = %q, err=%v", output, err)
	}
}

func TestContainerEntrypointLogsPrepareOutputOnSuccess(t *testing.T) {
	root := t.TempDir()
	stub := writeEntrypointStub(t, root, "agentctl", "exit 0\n")
	script := containerEntrypointForTest(t, stub, filepath.Join(root, "result"))
	output, err := readEntrypointLogForTest(t, script, map[string]string{
		"KANDEV_PREPARE_SCRIPT":      "printf successful-prepare-output",
		"KANDEV_PREPARE_RESULT_PATH": filepath.Join(root, "result"),
	})
	if err != nil {
		t.Fatalf("entrypoint failed: %v", err)
	}
	if !strings.Contains(output, "successful-prepare-output") {
		t.Fatalf("container log missing prepare output: %q", output)
	}
}

func TestContainerEntrypointResultWriteFailureDoesNotFailLaunch(t *testing.T) {
	root := t.TempDir()
	blocked := filepath.Join(root, "blocked")
	if err := os.Mkdir(blocked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(blocked, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(blocked, 0o700) })
	controller := filepath.Join(root, "controller-started")
	stub := writeEntrypointStub(t, root, "agentctl", "printf started >"+shellQuote(controller)+"\n")
	resultPath := filepath.Join(blocked, "result")
	script := containerEntrypointForTest(t, stub, resultPath)
	output, err := readEntrypointLogForTest(t, script, map[string]string{
		"KANDEV_PREPARE_SCRIPT":      "printf completed",
		"KANDEV_PREPARE_RESULT_PATH": resultPath,
	})
	if err != nil {
		t.Fatalf("result write failure stopped launch: %v: %s", err, output)
	}
	if _, err := os.Stat(controller); err != nil {
		t.Fatalf("agentctl did not start: %v", err)
	}
	if !strings.Contains(output, "prepare result unavailable") {
		t.Fatalf("container log missing unavailable warning: %q", output)
	}
}

func TestContainerEntrypointPreservesScriptAndAgentctlUmask(t *testing.T) {
	for _, durable := range []bool{false, true} {
		t.Run(strconv.FormatBool(durable), func(t *testing.T) {
			root := t.TempDir()
			scriptUmask := filepath.Join(root, "script-umask")
			installed := filepath.Join(root, "installed")
			agentctlUmask := filepath.Join(root, "agentctl-umask")
			stub := writeEntrypointStub(t, root, "agentctl", "umask >"+shellQuote(agentctlUmask)+"\n")
			resultPath := filepath.Join(root, "result")
			script := containerEntrypointForTest(t, stub, resultPath)
			env := map[string]string{
				"KANDEV_PREPARE_SCRIPT":      "umask >" + shellQuote(scriptUmask) + "; : >" + shellQuote(installed),
				"KANDEV_PREPARE_RESULT_PATH": resultPath,
			}
			if durable {
				env["KANDEV_DURABLE_STATE_REQUIRED"] = "1"
				env["KANDEV_DURABLE_STATE_SCRIPT"] = "true"
			}
			if _, err := runContainerEntrypointWithUmask(t, script, env, "0027"); err != nil {
				t.Fatalf("entrypoint failed: %v", err)
			}
			for path, want := range map[string]string{scriptUmask: "0027", agentctlUmask: map[bool]string{true: "0077", false: "0027"}[durable]} {
				data, err := os.ReadFile(path)
				if err != nil || strings.TrimSpace(string(data)) != want {
					t.Fatalf("umask at %s = %q, err=%v; want %s", path, data, err, want)
				}
			}
			info, err := os.Stat(installed)
			if err != nil || info.Mode().Perm() != 0o640 {
				t.Fatalf("installed file mode = %v, err=%v; want 640", info, err)
			}
		})
	}
}

func TestContainerRequiredStepsUseSharedThreeMinuteLimit(t *testing.T) {
	previousTimeout := constants.SetupScriptTimeout
	constants.SetupScriptTimeout = 12 * time.Minute
	t.Cleanup(func() { constants.SetupScriptTimeout = previousTimeout })
	script := containerScriptRunnerBootstrap(containerPrepareResultPath)
	if !strings.Contains(script, "required) (umask \"$entrypoint_umask\"; sh \"$runner_dir/runner.sh\" \"$runner_dir/state\" 180 ") {
		t.Fatalf("required runner does not use three minutes: %s", script)
	}
}

func TestDockerPrepareResultUnavailableReportsWarning(t *testing.T) {
	var got PrepareStep
	reportDockerPrepareResultUnavailable(func(step PrepareStep, _, _ int) { got = step })
	if got.Status != PrepareStepCompleted || got.Warning != "Prepare script result is unavailable" ||
		got.WarningDetail != got.Warning {
		t.Fatalf("unavailable prepare result step = %+v", got)
	}
}

func TestContainerEntrypointRequiredStepFailureBlocksAgentctl(t *testing.T) {
	root := t.TempDir()
	controller := filepath.Join(root, "controller-started")
	required := filepath.Join(root, "required-continued")
	stub := writeEntrypointStub(t, root, "agentctl", "printf started >"+shellQuote(controller)+"\n")
	script := containerEntrypointForTest(t, stub, filepath.Join(root, "prepare-result"))
	err := runContainerEntrypoint(t, script, map[string]string{
		"KANDEV_PREPARE_SCRIPT":        "exit 7",
		"KANDEV_REQUIRED_STEPS_SCRIPT": "false; printf required >" + shellQuote(required) + "; exit 9",
		"KANDEV_PREPARE_RESULT_PATH":   filepath.Join(root, "prepare-result"),
	})
	if err == nil || !strings.Contains(err.Error(), "exit status 9") {
		t.Fatalf("entrypoint error = %v, want required-step exit 9", err)
	}
	if contents, err := os.ReadFile(required); err != nil || string(contents) != "required" {
		t.Fatalf("required script did not preserve shell semantics: contents=%q err=%v", contents, err)
	}
	if _, err := os.Stat(controller); !os.IsNotExist(err) {
		t.Fatalf("agentctl started after required step failure: %v", err)
	}
}

func TestContainerEntrypointRunsDurableStateAfterPrepareFailure(t *testing.T) {
	root := t.TempDir()
	controller := filepath.Join(root, "controller-started")
	state := filepath.Join(root, "state-prepared")
	stub := writeEntrypointStub(t, root, "agentctl", "printf started >"+shellQuote(controller)+"\n")
	script := containerEntrypointForTest(t, stub, filepath.Join(root, "prepare-result"))
	if err := runContainerEntrypoint(t, script, map[string]string{
		"KANDEV_PREPARE_SCRIPT":         "exit 7",
		"KANDEV_REQUIRED_STEPS_SCRIPT":  "true",
		"KANDEV_DURABLE_STATE_SCRIPT":   "false; printf prepared >" + shellQuote(state),
		"KANDEV_DURABLE_STATE_REQUIRED": "1",
		"KANDEV_PREPARE_RESULT_PATH":    filepath.Join(root, "prepare-result"),
	}); err != nil {
		t.Fatalf("entrypoint failed: %v", err)
	}
	for _, path := range []string{state, controller} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected output %s: %v", path, err)
		}
	}
}

func TestContainerEntrypointStopsLateWriterBeforeRequiredSteps(t *testing.T) {
	previousTimeout := constants.SetupScriptTimeout
	constants.SetupScriptTimeout = time.Second
	t.Cleanup(func() { constants.SetupScriptTimeout = previousTimeout })
	root := t.TempDir()
	controller := filepath.Join(root, "controller-started")
	required := filepath.Join(root, "required-step")
	logPath := filepath.Join(root, "late-writer.log")
	pidPath := filepath.Join(root, "late-writer.pid")
	stub := writeEntrypointStub(t, root, "agentctl", "printf started >"+shellQuote(controller)+"\n")
	script := containerEntrypointForTest(t, stub, filepath.Join(root, "prepare-result"))
	prepare := "(trap '' TERM; while :; do printf x >>" + shellQuote(logPath) + "; sleep 0.1; done) & " +
		"echo $! >" + shellQuote(pidPath) + "; exit 7"
	if err := runContainerEntrypoint(t, script, map[string]string{
		"KANDEV_PREPARE_SCRIPT":        prepare,
		"KANDEV_REQUIRED_STEPS_SCRIPT": "printf required >" + shellQuote(required),
		"KANDEV_PREPARE_RESULT_PATH":   filepath.Join(root, "prepare-result"),
	}); err != nil {
		t.Fatalf("entrypoint failed: %v", err)
	}
	for _, path := range []string{controller, required} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected output %s: %v", path, err)
		}
	}
	before, err := os.Stat(logPath)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	after, err := os.Stat(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if before.Size() != after.Size() {
		t.Fatalf("late writer changed checkout after required steps: size %d -> %d", before.Size(), after.Size())
	}
	pidBytes, err := os.ReadFile(pidPath)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(pidBytes)))
	if err != nil {
		t.Fatal(err)
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = process.Kill() })
	if lateWriterAlive(pid) {
		t.Fatalf("late-writer process %d remains alive", pid)
	}
}

func containerEntrypointForTest(t *testing.T, stub, resultPath string) string {
	t.Helper()
	command := buildContainerEntrypoint(ContainerConfig{AgentctlExecutable: stub, PrepareResultPath: resultPath})
	if len(command) != 3 {
		t.Fatalf("entrypoint command = %#v", command)
	}
	return command[2]
}

func runContainerEntrypoint(t *testing.T, script string, env map[string]string) error {
	t.Helper()
	_, err := runContainerEntrypointWithUmask(t, script, env, "")
	return err
}

func readEntrypointLogForTest(t *testing.T, script string, env map[string]string) (string, error) {
	t.Helper()
	return runContainerEntrypointWithUmask(t, script, env, "")
}

func runContainerEntrypointWithUmask(t *testing.T, script string, env map[string]string, initialUmask string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if initialUmask != "" {
		script = "umask " + initialUmask + "\n" + script
	}
	cmd := exec.CommandContext(ctx, "sh", "-c", script)
	cmd.Env = os.Environ()
	for key, value := range env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return string(output), ctx.Err()
	}
	if err != nil {
		return string(output), &entrypointCommandError{err: err, output: string(output)}
	}
	return string(output), nil
}

type entrypointCommandError struct {
	err    error
	output string
}

func (e *entrypointCommandError) Error() string {
	return e.err.Error() + ": " + e.output
}

func writeEntrypointStub(t *testing.T, root, name, body string) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}
