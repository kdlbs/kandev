package lifecycle

import _ "embed"

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

//go:embed script_runner/common.sh
var scriptRunnerCommon string

//go:embed script_runner/runner.sh
var scriptRunnerProgram string

//go:embed script_runner/confirm.sh
var scriptRunnerConfirm string

const scriptRunnerConfirmTimeout = 15 * time.Second
const requiredScriptTimeout = 3 * time.Minute

var errEnvironmentScriptNotStopped = errors.New("environment_script_not_stopped")

type scriptNeverStartedError struct{ cause error }

func (e *scriptNeverStartedError) Error() string {
	return fmt.Sprintf("script never started: %v", e.cause)
}

func (e *scriptNeverStartedError) Unwrap() error { return e.cause }

type scriptRunnerInvocation struct {
	rootDir         string
	windowsRootName string
	stateDir        string
	runCommand      string
	confirmCommand  string
	runTimeout      time.Duration
}

type scriptRunResult struct {
	output   string
	exitCode *int
	failed   bool
	timedOut bool
}

type requiredEnvironmentStepsError struct {
	timedOut bool
	exitCode *int
}

func (e *requiredEnvironmentStepsError) Error() string {
	if e.timedOut {
		return "required environment steps failed: timed out"
	}
	if e.exitCode != nil {
		return fmt.Sprintf("required environment steps failed: exit status %d", *e.exitCode)
	}
	return "required environment steps failed"
}

func newScriptRunnerInvocation(command []string, limit time.Duration) (scriptRunnerInvocation, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return scriptRunnerInvocation{}, fmt.Errorf("create script runner identity: %w", err)
	}
	root := "/tmp/kandev-script-" + hex.EncodeToString(id[:])
	return buildScriptRunnerInvocation(root, command, limit)
}

func buildScriptRunnerInvocation(root string, command []string, limit time.Duration) (scriptRunnerInvocation, error) {
	if root == "" || len(command) == 0 || limit <= 0 {
		return scriptRunnerInvocation{}, errors.New("script runner root, command, and limit are required")
	}
	root = strings.TrimSuffix(root, "/")
	state := root + "/state"
	runner := root + "/runner.sh"
	confirm := root + "/confirm.sh"
	common := root + "/common.sh"
	limitSeconds := int((limit + time.Second - 1) / time.Second)
	setup := "caller_umask=$(umask)\numask 077\nmkdir " + shellQuote(root) + " || exit 125\n" +
		"printf %s " + shellQuote(scriptRunnerCommon) + " >" + shellQuote(common) + " || exit 125\n" +
		"printf %s " + shellQuote(scriptRunnerProgram) + " >" + shellQuote(runner) + " || exit 125\n" +
		"printf %s " + shellQuote(scriptRunnerConfirm) + " >" + shellQuote(confirm) + " || exit 125\n" +
		"chmod 700 " + shellQuote(runner) + " " + shellQuote(confirm) + " || exit 125\numask \"$caller_umask\"\n" +
		"sh " + shellQuote(runner) + " " + shellQuote(state) + " " + strconv.Itoa(limitSeconds) + " " + quoteShellArgs(command) + "\n" +
		"script_status=$?\nif [ \"$script_status\" -eq 0 ]; then rm -rf " + shellQuote(root) + "; fi\nexit \"$script_status\""
	confirmCommand := "sh " + shellQuote(confirm) + " " + shellQuote(state) + "\n" +
		"confirm_status=$?\nif [ \"$confirm_status\" -eq 0 ]; then rm -rf " + shellQuote(root) + "; fi\nexit \"$confirm_status\""
	return scriptRunnerInvocation{
		rootDir:  root,
		stateDir: state, runCommand: setup, confirmCommand: confirmCommand,
		runTimeout: limit + scriptRunnerConfirmTimeout,
	}, nil
}

func quoteShellArgs(values []string) string {
	quoted := make([]string, len(values))
	for index, value := range values {
		quoted[index] = shellQuote(value)
	}
	return strings.Join(quoted, " ")
}

func runScriptWithConfirmation(
	ctx context.Context,
	invocation scriptRunnerInvocation,
	run func(context.Context, string) (string, error),
) (scriptRunResult, error) {
	runCtx, runCancel := context.WithTimeout(ctx, invocation.runTimeout)
	output, runErr := run(runCtx, invocation.runCommand)
	runTimedOut := errors.Is(runCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil
	runCancel()
	if runErr == nil {
		return scriptRunResult{output: output}, nil
	}
	var notStarted *scriptNeverStartedError
	if errors.As(runErr, &notStarted) {
		return scriptRunResult{output: output}, runErr
	}
	confirmCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), scriptRunnerConfirmTimeout)
	confirmOutput, confirmErr := run(confirmCtx, invocation.confirmCommand)
	cancel()
	if confirmErr != nil {
		return scriptRunResult{output: output}, fmt.Errorf(
			"%w: confirm failed after %w", errEnvironmentScriptNotStopped, safeSpriteCommandError(runErr))
	}
	timedOut := hasScriptTimeoutMarker(confirmOutput)
	if ctx.Err() != nil {
		return scriptRunResult{output: output}, ctx.Err()
	}
	if runTimedOut {
		return scriptRunResult{output: output, failed: true, timedOut: timedOut}, nil
	}
	code, processFailure := scriptCommandExitStatus(runErr)
	if !processFailure {
		return scriptRunResult{output: output}, runErr
	}
	return scriptRunResult{output: output, exitCode: &code, failed: true, timedOut: timedOut}, nil
}

func hasScriptTimeoutMarker(output string) bool {
	for _, line := range strings.Split(output, "\n") {
		if strings.TrimSpace(line) == "kandev-script-timeout" {
			return true
		}
	}
	return false
}

func runScriptWithRequiredSteps(
	ctx context.Context,
	prepareScript string,
	requiredScript string,
	shell string,
	limit time.Duration,
	run func(context.Context, string) (string, error),
) (scriptRunResult, error) {
	prepareInvocation, requiredInvocation, err := newScriptRunnerInvocations(prepareScript, requiredScript, shell, limit)
	if err != nil {
		return scriptRunResult{}, err
	}
	return runScriptWithRequiredInvocations(ctx, prepareInvocation, requiredInvocation, run)
}

func newScriptRunnerInvocations(
	prepareScript string,
	requiredScript string,
	shell string,
	limit time.Duration,
) (scriptRunnerInvocation, scriptRunnerInvocation, error) {
	return newScriptRunnerInvocationsWithErrexit(prepareScript, requiredScript, shell, limit, false)
}

func newSSHScriptRunnerInvocations(
	prepareScript string,
	requiredScript string,
	shell string,
	limit time.Duration,
) (scriptRunnerInvocation, scriptRunnerInvocation, error) {
	return newScriptRunnerInvocationsWithErrexit(prepareScript, requiredScript, shell, limit, true)
}

func newScriptRunnerInvocationsWithErrexit(
	prepareScript string,
	requiredScript string,
	shell string,
	limit time.Duration,
	errexit bool,
) (scriptRunnerInvocation, scriptRunnerInvocation, error) {
	prepare, err := newScriptRunnerInvocation(shellScriptCommand(shell, prepareScript, errexit), limit)
	if err != nil {
		return scriptRunnerInvocation{}, scriptRunnerInvocation{}, err
	}
	required, err := newScriptRunnerInvocation(shellScriptCommand(shell, requiredScript, errexit), requiredScriptTimeout)
	if err != nil {
		return scriptRunnerInvocation{}, scriptRunnerInvocation{}, err
	}
	return prepare, required, nil
}

func shellScriptCommand(shell, script string, errexit bool) []string {
	command := []string{shell}
	if errexit {
		command = append(command, "-e")
	}
	return append(command, "-c", script)
}

func runScriptWithRequiredInvocations(
	ctx context.Context,
	prepareInvocation scriptRunnerInvocation,
	requiredInvocation scriptRunnerInvocation,
	run func(context.Context, string) (string, error),
) (scriptRunResult, error) {
	prepare, err := runScriptWithConfirmation(ctx, prepareInvocation, run)
	if err != nil || !prepare.failed {
		return prepare, err
	}
	required, err := runScriptWithConfirmation(ctx, requiredInvocation, run)
	prepare.output = strings.TrimSpace(prepare.output + "\n" + required.output)
	if err != nil {
		return prepare, err
	}
	if required.failed {
		if required.timedOut {
			return prepare, &requiredEnvironmentStepsError{timedOut: true}
		}
		if required.exitCode != nil {
			code := *required.exitCode
			return prepare, &requiredEnvironmentStepsError{exitCode: &code}
		}
		return prepare, &requiredEnvironmentStepsError{}
	}
	return prepare, nil
}

func scriptCommandExitStatus(err error) (int, bool) {
	var spriteErr *spriteCommandExitError
	if errors.As(err, &spriteErr) {
		return spriteErr.status, true
	}
	var processErr *agentctlProcessError
	if errors.As(err, &processErr) && processErr.exitCode != nil {
		return *processErr.exitCode, true
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), exitErr.ExitCode() >= 0
	}
	var remoteExit interface{ ExitStatus() int }
	if errors.As(err, &remoteExit) {
		return remoteExit.ExitStatus(), true
	}
	return 0, false
}
