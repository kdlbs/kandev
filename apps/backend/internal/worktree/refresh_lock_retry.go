package worktree

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/common/subproc"
)

const (
	// maxRefreshLockAttempts bounds one refresh command, including its first attempt.
	maxRefreshLockAttempts = 4
	// refreshLockInitialBackoff is doubled before each later attempt.
	refreshLockInitialBackoff = 200 * time.Millisecond
)

// refreshLockExhaustedError is the credential-safe result of persistent lock
// contention. It carries fixed wording and never includes raw Git output.
type refreshLockExhaustedError struct {
	operation string
	attempts  int
	cause     error
}

// Error returns fixed, credential-safe wording with the operation and attempts.
func (e *refreshLockExhaustedError) Error() string {
	return fmt.Sprintf(
		"git %s failed after %d attempts: repository lock contention persisted; retry the launch after the lock becomes available",
		e.operation, e.attempts,
	)
}

// Unwrap preserves the safe sentinel and final process error for inspection.
func (e *refreshLockExhaustedError) Unwrap() error { return e.cause }

// refreshLockRetryResult is one refresh command's final result after bounded retries.
type refreshLockRetryResult struct {
	output     []byte
	runErr     error
	execCtxErr error
	attempts   int
}

// refreshLockAttempt is one admitted Git command's result and execution deadline.
type refreshLockAttempt struct {
	output      []byte
	runErr      error
	execCtxErr  error
	deadline    time.Time
	hasDeadline bool
	admitted    bool
}

// runRefreshGitWithLockRetry re-executes one backend base-refresh command while
// Git reports recognized lock contention. The first admitted attempt starts the
// only execution budget; later attempts and backoff share its deadline.
func (m *Manager) runRefreshGitWithLockRetry(
	ctx context.Context,
	operation, repoPath, branch string,
	execTimeout time.Duration,
	args ...string,
) refreshLockRetryResult {
	var result refreshLockRetryResult
	retryCtx := ctx
	var retryCancel context.CancelFunc
	defer func() {
		if retryCancel != nil {
			retryCancel()
		}
	}()

	for attempt := 1; attempt <= maxRefreshLockAttempts; attempt++ {
		if attempt > 1 {
			delay := refreshLockBackoff(attempt)
			if waitErr := waitRefreshLockBackoff(retryCtx, delay); waitErr != nil {
				result.runErr = waitErr
				result.execCtxErr = waitErr
				return result
			}
			if operation == "pull" {
				if guardErr := m.verifyRefreshPullCheckout(retryCtx, repoPath, branch); guardErr != nil {
					result.runErr = guardErr
					result.execCtxErr = retryCtx.Err()
					return result
				}
			}
		}
		attemptResult := m.runRefreshGitAttempt(retryCtx, repoPath, execTimeout, args...)
		if attemptResult.admitted {
			result.attempts++
		}
		result.output = attemptResult.output
		result.runErr = attemptResult.runErr
		result.execCtxErr = attemptResult.execCtxErr
		if result.runErr == nil {
			return result
		}
		if !isRetryableRefreshLockFailure(string(result.output), result.execCtxErr, result.runErr) ||
			attempt == maxRefreshLockAttempts {
			break
		}
		if attempt == 1 {
			retryCtx, retryCancel = refreshLockRetryContext(ctx, attemptResult)
			if ctxErr := retryCtx.Err(); ctxErr != nil {
				result.runErr = ctxErr
				result.execCtxErr = ctxErr
				return result
			}
		}
		m.logger.Debug("retrying git refresh after lock contention",
			zap.String("operation", operation),
			zap.String("repository_path", repoPath),
			zap.String("branch", branch),
			zap.Int("attempt", attempt),
			zap.Int("next_attempt", attempt+1),
			zap.Duration("backoff", refreshLockBackoff(attempt+1)))
	}
	if isRetryableRefreshLockFailure(string(result.output), result.execCtxErr, result.runErr) {
		result.runErr = &refreshLockExhaustedError{
			operation: operation,
			attempts:  result.attempts,
			cause:     errors.Join(ErrGitCommandFailed, result.runErr),
		}
	}
	return result
}

// runRefreshGitAttempt runs one classified Git command and captures the
// post-admission deadline that later retries and backoff share.
func (m *Manager) runRefreshGitAttempt(
	ctx context.Context, repoPath string, execTimeout time.Duration, args ...string,
) refreshLockAttempt {
	var attempt refreshLockAttempt
	attempt.output, attempt.runErr, attempt.execCtxErr = subproc.RunGitCombinedAfterAcquire(
		ctx,
		subproc.GitLifecycle,
		execTimeout,
		func(execCtx context.Context) *exec.Cmd {
			attempt.deadline, attempt.hasDeadline = execCtx.Deadline()
			return m.newNonInteractiveGitCmd(execCtx, repoPath, args...)
		},
	)
	attempt.admitted = !errors.Is(attempt.runErr, subproc.ErrAdmissionCanceled)
	return attempt
}

// verifyRefreshPullCheckout prevents a delayed retry from fast-forwarding a
// different branch after an external checkout switch.
func (m *Manager) verifyRefreshPullCheckout(ctx context.Context, repoPath, branch string) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	current := m.currentBranch(ctx, repoPath)
	if current == branch {
		return nil
	}
	return fmt.Errorf(
		"git pull retry aborted because the checkout moved from %q to %q: %w",
		branch, current, ErrGitCommandFailed,
	)
}

// refreshLockRetryContext derives retries from the caller lifetime and the
// first post-admission deadline, never from the completed attempt's context.
func refreshLockRetryContext(ctx context.Context, attempt refreshLockAttempt) (context.Context, context.CancelFunc) {
	if attempt.hasDeadline {
		return context.WithDeadline(ctx, attempt.deadline)
	}
	return context.WithCancel(ctx)
}

// refreshLockBackoff returns the delay before the numbered retry.
func refreshLockBackoff(attempt int) time.Duration {
	if attempt <= 2 {
		return refreshLockInitialBackoff
	}
	return refreshLockInitialBackoff * time.Duration(1<<(attempt-2))
}

// waitRefreshLockBackoff waits for the retry delay or the shared deadline.
func waitRefreshLockBackoff(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// isRetryableRefreshLockFailure separates real contention causes from
// permission, read-only, namespace, authentication, and incidental
// lock-filename failures.
func isRetryableRefreshLockFailure(output string, contextErr, runErr error) bool {
	if classifyRefreshDiagnostic(output, runErr, contextErr).code != refreshDiagnosticLock {
		return false
	}
	lower := strings.ToLower(output)
	if hasNonRetryableRefreshFailure(lower) {
		return false
	}
	for line := range strings.SplitSeq(lower, "\n") {
		if isRetryableRefreshLockLine(line) {
			return true
		}
	}
	return false
}

// hasNonRetryableRefreshFailure checks the permanent categories that can share
// combined output with a lock message. These mirror the diagnostic classifier's
// authentication, transport, repository, invalid-ref, and permission cases.
func hasNonRetryableRefreshFailure(lower string) bool {
	for _, fragment := range []string{
		"authentication failed",
		"terminal prompts disabled",
		"could not read username",
		"permission denied",
		"host key verification failed",
		"could not resolve host",
		"connection refused",
		"certificate verify failed",
		"repository not found",
		"read-only file system",
		"operation not permitted",
		"fatal: bad ref ",
	} {
		if strings.Contains(lower, fragment) {
			return true
		}
	}
	return false
}

// isRetryableRefreshLockLine recognizes one concrete contention cause.
func isRetryableRefreshLockLine(line string) bool {
	if strings.Contains(line, "another git process seems to be running") {
		return true
	}
	if strings.Contains(line, "file exists") &&
		(strings.Contains(line, "unable to create") ||
			strings.Contains(line, "cannot lock ref") ||
			strings.Contains(line, "index.lock")) {
		return true
	}
	// A concurrent ref update can lose Git's compare-and-swap check without an
	// existing lock file. The changed ref is safe to re-read on another attempt.
	return strings.Contains(line, "cannot lock ref") &&
		strings.Contains(line, " is at ") &&
		strings.Contains(line, " but expected ")
}
