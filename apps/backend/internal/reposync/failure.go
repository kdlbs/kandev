package reposync

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/kandev/kandev/internal/common/authcircuit"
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
)

// ErrProviderUnavailable marks a stored sync config whose provider is no
// longer contributed by an installed, active plugin. Like the
// client-not-configured sentinels it is a configuration failure: retrying
// cannot fix a plugin that was removed or deactivated. Its message is
// locally generated — never a provider response body — so the sanitizers
// keep it as is.
var ErrProviderUnavailable = errors.New("sync provider is no longer available; install or enable the plugin that contributes it, or choose another provider")

// ErrConnectionRequired marks a plugin-contributed sync whose workspace has
// no usable integration connection: the contributing plugin returned
// credential-unavailable. Retrying cannot fix a connection nobody created,
// so it is a configuration failure with an actionable message.
var ErrConnectionRequired = errors.New("provider connection is not configured for the workspace; connect the provider to sync")

// ErrCredentialRejected marks a fetch the provider rejected (401/403): the
// connection's stored secret is bad or revoked. Updating the connection
// fixes it, so it is an authentication failure.
var ErrCredentialRejected = errors.New("provider rejected the workspace credential; update the provider connection")

// ErrBranchNotFound marks a configured branch the source repository does not
// have. It is a configuration failure: the branch must be corrected.
var ErrBranchNotFound = errors.New("repository branch was not found; check the configured branch")

// ErrSyncDirectoryNotFound marks a configured sync directory the source
// repository does not have. It is a configuration failure: the path must be
// corrected. An existing but empty directory is not this failure — it applies
// an empty file set, matching the built-in providers.
var ErrSyncDirectoryNotFound = errors.New("sync directory was not found in the repository; check the configured path")

// safeSentinelMessages are the locally generated failure messages the
// sanitizers preserve. Every entry is constant — never provider response
// body or user input — so a stored message can be matched exactly.
var safeSentinelMessages = []string{
	GitHubConnectionFailureMessage,
	ErrProviderUnavailable.Error(),
	ErrConnectionRequired.Error(),
	ErrCredentialRejected.Error(),
	ErrBranchNotFound.Error(),
	ErrSyncDirectoryNotFound.Error(),
}

// classifyError maps a sync failure to an authcircuit.FailureClass. Typed
// provider API errors carry the HTTP status, which is the boundary between a
// bad credential, a bad configuration, and a temporary provider failure.
func classifyError(err error) authcircuit.FailureClass {
	if err == nil {
		return authcircuit.FailureClassNone
	}
	if errors.Is(err, github.ErrGitHubHostMismatch) || errors.Is(err, ErrGitHubClientNotConfigured) ||
		errors.Is(err, ErrGitLabClientNotConfigured) || errors.Is(err, ErrProviderUnavailable) ||
		errors.Is(err, ErrConnectionRequired) || errors.Is(err, ErrBranchNotFound) ||
		errors.Is(err, ErrSyncDirectoryNotFound) {
		return authcircuit.FailureClassConfig
	}
	if errors.Is(err, ErrCredentialRejected) {
		return authcircuit.FailureClassAuth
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
	if errors.Is(err, ErrProviderUnavailable) {
		return ErrProviderUnavailable.Error()
	}
	for _, sentinel := range []error{ErrConnectionRequired, ErrCredentialRejected, ErrBranchNotFound, ErrSyncDirectoryNotFound} {
		if errors.Is(err, sentinel) {
			return sentinel.Error()
		}
	}
	var ghErr *github.GitHubAPIError
	if errors.As(err, &ghErr) {
		return fmt.Sprintf("GitHub request failed with HTTP status %d", ghErr.StatusCode)
	}
	var glErr *gitlab.APIError
	if errors.As(err, &glErr) {
		return fmt.Sprintf("GitLab request failed with HTTP status %d", glErr.StatusCode)
	}
	return generic
}

// SafeStoredErrorMessage sanitizes an error value read back from storage,
// keeping only the exact safe summaries SafeErrorMessage writes.
func SafeStoredErrorMessage(message, generic string) string {
	if message == "" || message == generic {
		return message
	}
	for _, safe := range safeSentinelMessages {
		if message == safe {
			return message
		}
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
	return generic
}
