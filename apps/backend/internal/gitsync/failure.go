package gitsync

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/kandev/kandev/internal/reposync"
)

const (
	// maxGitDiagnosticBytes caps the git output embedded in an error,
	// mirroring repoclone's diagnostic bound.
	maxGitDiagnosticBytes = 4096

	// gitFilterFlag is the partial-clone filter option attempted on clone.
	gitFilterFlag = "--filter=blob:none"
)

var (
	// gitURLUserInfoPattern and gitCredentialPattern mirror repoclone's
	// output redaction so credential material never survives in an error.
	gitURLUserInfoPattern = regexp.MustCompile(`(?i)(https?://)[^/\s@]+@`)
	gitCredentialPattern  = regexp.MustCompile(`(?i)\b(password|token|secret|authorization)(\s*[:=]\s*)[^\r\n]+`)
)

// classifyGitFailure maps a failed git command onto a sync failure sentinel
// so the sync services can suspend polling on definite failures and back off
// on transient ones. Context cancellation and deadlines pass through wrapped
// so callers can still detect them; the git output rides along scrubbed.
func classifyGitFailure(output string, runErr error, cred *Credential) error {
	if runErr == nil {
		return nil
	}
	if errors.Is(runErr, context.Canceled) || errors.Is(runErr, context.DeadlineExceeded) {
		return fmt.Errorf("git operation interrupted: %w", runErr)
	}
	detail := scrubGitOutput(output, credentialToken(cred))
	if detail == "" {
		// Commands that fail before producing output (git missing, spawn
		// errors) carry their only diagnostic in the error itself.
		detail = scrubGitOutput(runErr.Error(), credentialToken(cred))
	}
	lower := strings.ToLower(output)
	switch {
	case strings.Contains(lower, "host key verification failed"):
		return fmt.Errorf("%w: %s", reposync.ErrGitSourceHostKeyUnknown, detail)
	case strings.Contains(lower, "could not read username"), strings.Contains(lower, "could not read password"):
		return fmt.Errorf("%w: %s", reposync.ErrGitSourceAuthRequired, detail)
	case strings.Contains(lower, "permission denied (publickey)"),
		strings.Contains(lower, "authentication failed"),
		strings.Contains(lower, "support for password authentication was removed"):
		return fmt.Errorf("%w: %s", reposync.ErrGitSourceAuthDenied, detail)
	case isGitSourceMissing(lower):
		return fmt.Errorf("%w: %s", reposync.ErrGitSourceNotFound, detail)
	default:
		return fmt.Errorf("git operation failed: %s", detail)
	}
}

// isGitSourceMissing recognizes the remote-side "repository or branch is
// not there" failures. It deliberately never matches the ambiguous
// "Could not read from remote repository" line, which both auth denials
// and missing repositories print.
func isGitSourceMissing(lower string) bool {
	switch {
	case strings.Contains(lower, "does not appear to be a git repository"):
		return true
	case strings.Contains(lower, "couldn't find remote ref"):
		return true
	case strings.Contains(lower, "remote branch") && strings.Contains(lower, "not found"):
		return true
	case strings.Contains(lower, "repository") &&
		(strings.Contains(lower, "not found") || strings.Contains(lower, "does not exist")):
		return true
	}
	return false
}

// filterRejected reports whether a clone failed because the server rejected
// the partial-clone filter, in which case the clone is retried without it.
func filterRejected(output string) bool {
	lower := strings.ToLower(output)
	if !strings.Contains(lower, "filter") {
		return false
	}
	return strings.Contains(lower, "not supported") || strings.Contains(lower, "unsupported") ||
		strings.Contains(lower, "does not support") || strings.Contains(lower, "reject")
}

func credentialToken(cred *Credential) string {
	if cred == nil {
		return ""
	}
	return cred.Token
}

// scrubGitOutput redacts credential material from git output: the configured
// token everywhere it appears, URL userinfo, and password/token/secret/
// authorization assignments. It mirrors repoclone's redactCloneOutput and
// caps the result at maxGitDiagnosticBytes.
func scrubGitOutput(output, token string) string {
	redacted := output
	if token != "" {
		redacted = strings.ReplaceAll(redacted, token, "[REDACTED]")
	}
	redacted = gitURLUserInfoPattern.ReplaceAllString(redacted, `${1}[REDACTED]@`)
	redacted = gitCredentialPattern.ReplaceAllString(redacted, `${1}${2}[REDACTED]`)
	if len(redacted) > maxGitDiagnosticBytes {
		return redacted[:maxGitDiagnosticBytes]
	}
	return redacted
}
