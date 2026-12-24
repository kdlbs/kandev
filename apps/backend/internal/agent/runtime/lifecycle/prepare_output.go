package lifecycle

import (
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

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
	safeErr := safeSpriteCommandError(err)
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
