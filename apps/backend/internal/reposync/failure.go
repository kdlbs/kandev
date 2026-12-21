package reposync

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/kandev/kandev/internal/common/authcircuit"
	"github.com/kandev/kandev/internal/common/securityutil"
	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/gitlab"
)

// GitHubConnectionFailureMessage is the sanitized message for a workspace
// without a usable GitHub connection.
const GitHubConnectionFailureMessage = "GitHub connection is not configured"

// ErrGitHubClientNotConfigured and ErrGitLabClientNotConfigured mark a
// workspace without a usable client for the configured provider. They are a
// configuration failure: retrying cannot fix a connection nobody created.
var (
	ErrGitHubClientNotConfigured = errors.New("GitHub is not authenticated; configure a GitHub connection for the workspace")
	ErrGitLabClientNotConfigured = errors.New("GitLab is not authenticated; configure a GitLab connection for the workspace")
	// ErrGitSourceNotConfigured marks a build without a git source reader
	// wired. It is a wiring failure: production always wires one.
	ErrGitSourceNotConfigured = errors.New("git source reader is not configured")
	// ErrGitSourceFileTooLarge marks a git source file larger than the shared
	// 1 MiB per-file limit, matching the provider readers' limit.
	ErrGitSourceFileTooLarge = errors.New("repository file is too large")
	// ErrGitSourceNotFound marks a git repository or branch the remote does
	// not have. It is a configuration failure: retrying cannot fix a missing
	// repository or branch.
	ErrGitSourceNotFound = errors.New("git repository or branch not found")
	// ErrGitSourceDirectoryMissing marks the configured directory absent from
	// the repository checkout.
	ErrGitSourceDirectoryMissing = errors.New("configured directory not found in repository")
	// ErrGitSourceAuthRequired marks an HTTPS git source that needs a
	// credential the source does not have.
	ErrGitSourceAuthRequired = errors.New("git source requires authentication; configure a git credential")
	// ErrGitSourceAuthDenied marks a git fetch the remote rejected the
	// configured credential for.
	ErrGitSourceAuthDenied = errors.New("git source rejected the configured credential")
	// ErrGitSourceHostKeyUnknown marks an SSH git host whose key is not in
	// the backend host's known_hosts.
	ErrGitSourceHostKeyUnknown = errors.New("git host key is not trusted; add the host key to the backend host's known_hosts")
)

// gitSafeSentinels are the git source failures whose fixed sentinel text is
// safe to show and persist: never the wrapped git output.
var gitSafeSentinels = []error{
	ErrGitSourceAuthRequired,
	ErrGitSourceAuthDenied,
	ErrGitSourceHostKeyUnknown,
	ErrGitSourceNotFound,
	ErrGitSourceDirectoryMissing,
	ErrGitSourceNotConfigured,
	ErrGitSourceFileTooLarge,
}

// The parameterized git suspension reasons share their fixed parts between
// the builder (gitSuspensionReason) and the stored-message whitelist
// (safeGitTemplateMessage), so both sides can never drift.
const (
	gitHostPrefix       = "git host "
	sshDeniedSuffix     = " denied SSH key authentication; add a usable key or ssh-agent identity to the backend host"
	hostKeySuffix       = " host key is not trusted; add it to the backend host's known_hosts"
	notFoundPrefix      = "git repository or branch not found: "
	branchMarker        = " (branch "
	dirMissingPrefix    = "configured directory not found in repository: "
	dirQuoteOfMarker    = `" of `
	gitCredentialHint   = "; update the git credential"
	maxGitStoredMessage = 512
)

// classifyError maps a sync failure to an authcircuit.FailureClass. Typed
// provider API errors carry the HTTP status, which is the boundary between a
// bad credential, a bad configuration, and a temporary provider failure.
func classifyError(err error) authcircuit.FailureClass {
	if err == nil {
		return authcircuit.FailureClassNone
	}
	if errors.Is(err, github.ErrGitHubHostMismatch) || errors.Is(err, ErrGitHubClientNotConfigured) || errors.Is(err, ErrGitLabClientNotConfigured) {
		return authcircuit.FailureClassConfig
	}
	if class, ok := classifyGitError(err); ok {
		return class
	}

	var ghErr *github.GitHubAPIError
	if errors.As(err, &ghErr) {
		return classifyGitHubAPIError(err, ghErr)
	}
	var glErr *gitlab.APIError
	if errors.As(err, &glErr) {
		return classifyStatusCode(glErr.StatusCode)
	}
	if errors.Is(err, github.ErrNoClient) || errors.Is(err, github.ErrGitHubConnectionInvalid) || errors.Is(err, github.ErrGitHubNotConfigured) {
		return authcircuit.FailureClassAuth
	}
	if errors.Is(err, gitlab.ErrInvalidToken) {
		return authcircuit.FailureClassAuth
	}
	return authcircuit.FailureClassTransient
}

// classifyGitError maps the git source sentinels: definite auth/access
// failures suspend, a missing repository/branch/directory or unwired reader
// is a configuration problem, and anything else a git run produces (network,
// TLS, cache, missing git binary) stays transient.
func classifyGitError(err error) (authcircuit.FailureClass, bool) {
	switch {
	case errors.Is(err, ErrGitSourceAuthRequired), errors.Is(err, ErrGitSourceAuthDenied), errors.Is(err, ErrGitSourceHostKeyUnknown):
		return authcircuit.FailureClassAuth, true
	case errors.Is(err, ErrGitSourceNotFound), errors.Is(err, ErrGitSourceDirectoryMissing), errors.Is(err, ErrGitSourceNotConfigured):
		return authcircuit.FailureClassConfig, true
	}
	return authcircuit.FailureClassNone, false
}

func classifyGitHubAPIError(err error, ghErr *github.GitHubAPIError) authcircuit.FailureClass {
	switch github.FailureKindOf(err) {
	case github.FailurePrimaryRateLimit, github.FailureSecondaryRateLimit:
		return authcircuit.FailureClassTransient
	case github.FailureInvalidCredentials:
		return authcircuit.FailureClassAuth
	case github.FailureMissingResource:
		return authcircuit.FailureClassConfig
	}
	if ghErr.StatusCode == http.StatusForbidden && githubRateLimitBody(ghErr.Body) {
		return authcircuit.FailureClassTransient
	}
	return classifyStatusCode(ghErr.StatusCode)
}

func githubRateLimitBody(body string) bool {
	body = strings.ToLower(body)
	return strings.Contains(body, "rate limit") || strings.Contains(body, "abuse detection")
}

func classifyStatusCode(status int) authcircuit.FailureClass {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return authcircuit.FailureClassAuth
	case http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusBadRequest:
		// The configured repository, branch, or path is not reachable with the
		// current valid credential: a configuration problem.
		return authcircuit.FailureClassConfig
	default:
		return authcircuit.FailureClassTransient
	}
}

// SafeErrorMessage removes provider response bodies before a sync failure is
// persisted or returned. generic is the feature's fallback summary.
func SafeErrorMessage(err error, generic string) string {
	if errors.Is(err, ErrGitHubClientNotConfigured) || errors.Is(err, github.ErrNoClient) ||
		errors.Is(err, github.ErrGitHubNotConfigured) || errors.Is(err, github.ErrGitHubConnectionInvalid) {
		return GitHubConnectionFailureMessage
	}
	var ghErr *github.GitHubAPIError
	if errors.As(err, &ghErr) {
		return fmt.Sprintf("GitHub request failed with HTTP status %d", ghErr.StatusCode)
	}
	var glErr *gitlab.APIError
	if errors.As(err, &glErr) {
		return fmt.Sprintf("GitLab request failed with HTTP status %d", glErr.StatusCode)
	}
	for _, sentinel := range gitSafeSentinels {
		if errors.Is(err, sentinel) {
			return sentinel.Error()
		}
	}
	return generic
}

// SafeStoredErrorMessage sanitizes an error value read back from storage,
// keeping only the exact safe summaries SafeErrorMessage writes.
func SafeStoredErrorMessage(message, generic string) string {
	if message == "" || message == generic || message == GitHubConnectionFailureMessage {
		return message
	}
	for _, prefix := range []string{
		"GitHub request failed with HTTP status ",
		"GitLab request failed with HTTP status ",
	} {
		statusText, ok := strings.CutPrefix(message, prefix)
		if !ok {
			continue
		}
		status, err := strconv.Atoi(statusText)
		if err == nil && status >= 100 && status <= 599 && strconv.Itoa(status) == statusText {
			return message
		}
	}
	if safeGitStoredMessage(message) {
		return message
	}
	return generic
}

// safeGitStoredMessage reports whether message is exactly one of the fixed
// git sentinel texts, the HTTPS credential hint, or one of the parameterized
// git templates with validated components. Raw git output, credential-shaped
// content, and broken template shapes fail closed to the generic summary.
func safeGitStoredMessage(message string) bool {
	if len(message) > maxGitStoredMessage || strings.ContainsAny(message, "\r\n") {
		return false
	}
	for _, sentinel := range gitSafeSentinels {
		if message == sentinel.Error() {
			return true
		}
	}
	if message == ErrGitSourceAuthDenied.Error()+gitCredentialHint {
		return true
	}
	return safeGitTemplateMessage(message)
}

func safeGitTemplateMessage(message string) bool {
	if rest, ok := strings.CutPrefix(message, gitHostPrefix); ok {
		for _, suffix := range []string{sshDeniedSuffix, hostKeySuffix} {
			if host, found := strings.CutSuffix(rest, suffix); found && validGitStoredHost(host) {
				return true
			}
		}
	}
	if rest, ok := strings.CutPrefix(message, notFoundPrefix); ok {
		urlPart, branch, found := strings.Cut(rest, branchMarker)
		if found && strings.HasSuffix(branch, ")") {
			branch = strings.TrimSuffix(branch, ")")
			if validGitStoredURL(urlPart) && securityutil.IsValidBranchName(branch) {
				return true
			}
		}
	}
	if rest, ok := strings.CutPrefix(message, dirMissingPrefix); ok {
		// strconv.Quote wrote the closing quote, so the marker carries it.
		dirPart, urlPart, found := strings.Cut(rest, dirQuoteOfMarker)
		if found && strings.HasPrefix(dirPart, `"`) &&
			validGitStoredDir(strings.TrimPrefix(dirPart, `"`)) && validGitStoredURL(urlPart) {
			return true
		}
	}
	return false
}

// validGitStoredURL reuses the save-time gate: a stored template can only
// carry a URL the configuration save accepted.
func validGitStoredURL(raw string) bool {
	return validateGitSourceURL(raw) == nil
}

func validGitStoredHost(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	for _, r := range host {
		allowed := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '.' || r == '-'
		if !allowed {
			return false
		}
	}
	return true
}

func validGitStoredDir(dir string) bool {
	return dir != "" && len(dir) <= 512 && !strings.ContainsAny(dir, "\"\\")
}

// gitSuspensionReason builds the user-actionable suspension reason for a
// definite git failure: it names the coordinates the user must fix (host,
// credential, URL, branch, directory) and never includes git output.
func gitSuspensionReason(src Source, err error) (string, bool) {
	switch {
	case errors.Is(err, ErrGitSourceAuthRequired):
		return ErrGitSourceAuthRequired.Error(), true
	case errors.Is(err, ErrGitSourceAuthDenied):
		if host := gitSSHHost(src.RepoURL); host != "" {
			return gitHostPrefix + host + sshDeniedSuffix, true
		}
		return ErrGitSourceAuthDenied.Error() + gitCredentialHint, true
	case errors.Is(err, ErrGitSourceHostKeyUnknown):
		if host := gitSSHHost(src.RepoURL); host != "" {
			return gitHostPrefix + host + hostKeySuffix, true
		}
		return ErrGitSourceHostKeyUnknown.Error(), true
	case errors.Is(err, ErrGitSourceNotFound):
		return notFoundPrefix + src.RepoURL + branchMarker + src.Branch + ")", true
	case errors.Is(err, ErrGitSourceDirectoryMissing):
		return dirMissingPrefix + strconv.Quote(src.Path) + " of " + src.RepoURL, true
	}
	return "", false
}

// gitSSHHost returns the host of an SSH git URL (ssh:// or scp-style), or ""
// for HTTPS and malformed URLs. SSH auth failures name the host the backend
// must trust or grant key access to.
func gitSSHHost(raw string) string {
	var authority string
	switch {
	case strings.HasPrefix(raw, "ssh://"):
		authority = strings.TrimPrefix(raw, "ssh://")
	case strings.Contains(raw, "://"):
		return ""
	default:
		authority = raw
	}
	if _, after, hasUser := strings.Cut(authority, "@"); hasUser {
		authority = after
	}
	host, _, _ := strings.Cut(authority, "/")
	host, _, _ = strings.Cut(host, ":")
	if host == "" || strings.ContainsAny(host, " \t") {
		return ""
	}
	return host
}
