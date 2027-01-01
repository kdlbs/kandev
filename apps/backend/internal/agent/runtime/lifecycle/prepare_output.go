package lifecycle

import (
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/kandev/kandev/internal/common/securityutil"
)

const prepareScriptTimedOutWarning = "Prepare script timed out"

// ansiEscapeSequence matches SGR/CSI and OSC escape sequences emitted by shell
// tooling (for example pnpm progress output) that should not reach persisted
// prepare step diagnostics.
var ansiEscapeSequence = regexp.MustCompile(`\x1b(?:\[[\x30-\x3f]*[\x20-\x2f]*[\x40-\x7e]|\][^\x07\x1b]*(?:\x07|\x1b\\))`)

func stripPrepareANSI(s string) string {
	if !strings.Contains(s, "\x1b") {
		return s
	}
	return ansiEscapeSequence.ReplaceAllString(s, "")
}

func sanitizePrepareText(value string, secrets map[string]string) string {
	value = securityutil.RedactSecretValues(value, secrets)
	value = securityutil.SanitizeCredentialsUnbounded(strings.ToValidUTF8(value, "�"))
	value = strings.ReplaceAll(value, "<kandev-system>", "")
	value = strings.ReplaceAll(value, "</kandev-system>", "")
	return value
}

func sanitizePrepareStep(step PrepareStep, secrets map[string]string) PrepareStep {
	step.Command = sanitizePrepareText(step.Command, secrets)
	step.Output = tailPrepareOutput(sanitizePrepareText(step.Output, secrets), MaxStepOutputBytes)
	step.Error = sanitizePrepareText(step.Error, secrets)
	step.Warning = sanitizePrepareText(step.Warning, secrets)
	step.WarningDetail = tailPrepareOutput(sanitizePrepareText(step.WarningDetail, secrets), MaxStepOutputBytes)
	return step
}

func prepareSecretEnvironmentValues(env map[string]string, approvedKeys []string) map[string]string {
	values := make(map[string]string)
	for _, key := range approvedKeys {
		if value := env[key]; value != "" {
			values[key] = value
		}
	}
	for key, value := range env {
		name := strings.ToUpper(key)
		if len(value) >= securityutil.MinSecretValueLength && (strings.Contains(name, "SECRET") || strings.Contains(name, "TOKEN") ||
			strings.Contains(name, "PASSWORD") || strings.Contains(name, "CREDENTIAL") ||
			strings.Contains(name, "PRIVATE_KEY") || strings.Contains(name, "API_KEY")) {
			values[key] = value
		}
	}
	return values
}

func tailPrepareOutput(output string, limit int) string {
	if limit <= 0 || len(output) <= limit {
		return output
	}
	const marker = "... (truncated)\n"
	budget := limit - len(marker)
	start := len(output) - budget
	for start < len(output) && !utf8.RuneStart(output[start]) {
		start++
	}
	return marker + output[start:]
}

type prepareScriptFailure struct {
	message string
	cause   error
}

func (e *prepareScriptFailure) Error() string {
	return e.message
}

func (e *prepareScriptFailure) Unwrap() error {
	return e.cause
}

func prepareScriptFailureError(err error) error {
	var requiredStepsFailure *requiredEnvironmentStepsError
	if errors.As(err, &requiredStepsFailure) {
		return &prepareScriptFailure{
			message: fmt.Sprintf("prepare script failed: %s", stripPrepareANSI(requiredStepsFailure.Error())),
			cause:   err,
		}
	}
	if errors.Is(err, errEnvironmentScriptNotStopped) {
		return &prepareScriptFailure{
			message: fmt.Sprintf("prepare script failed: %s", stripPrepareANSI(err.Error())),
			cause:   err,
		}
	}
	safeErr := safeSpriteCommandError(err)
	var scriptNotStarted *scriptNeverStartedError
	if errors.As(err, &scriptNotStarted) {
		return &prepareScriptFailure{
			message: fmt.Sprintf("prepare script failed: %s", stripPrepareANSI(safeErr.Error())),
			cause:   safeErr,
		}
	}
	if status, ok := spriteExitStatus(err, safeErr); ok {
		message := fmt.Sprintf("exit status %d", status)
		if status == 137 {
			message += " (killed by SIGKILL, possible OOM)"
		}
		return &prepareScriptFailure{
			message: fmt.Sprintf("prepare script failed: %s", stripPrepareANSI(message)),
			cause:   safeErr,
		}
	}
	return &prepareScriptFailure{
		message: fmt.Sprintf("prepare script failed: %s", stripPrepareANSI(safeErr.Error())),
		cause:   safeErr,
	}
}

func prepareFailureWarning(result scriptRunResult) string {
	if result.timedOut {
		return prepareScriptTimedOutWarning + "; required steps completed"
	}
	return "Prepare script failed; required steps completed"
}

func spriteExitStatus(errs ...error) (int, bool) {
	for _, err := range errs {
		var commandErr *spriteCommandExitError
		if errors.As(err, &commandErr) && commandErr != nil {
			return commandErr.status, true
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr != nil {
			if code := exitErr.ExitCode(); code >= 0 {
				return code, true
			}
		}
	}
	return 0, false
}
