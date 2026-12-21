package reposync

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/authcircuit"
)

const genericForTest = "sync failed"

func gitErr(sentinel error, detail string) error {
	return fmt.Errorf("%w: %s", sentinel, detail)
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.4, AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.3
func TestClassifySyncErr_GitSentinels(t *testing.T) {
	auth := []error{ErrGitSourceAuthRequired, ErrGitSourceAuthDenied, ErrGitSourceHostKeyUnknown}
	for _, sentinel := range auth {
		assert.Equal(t, authcircuit.FailureClassAuth, classifyError(sentinel), sentinel.Error())
		// Wrapped errors (the real call sites always wrap) must classify too.
		assert.Equal(t, authcircuit.FailureClassAuth, classifyError(gitErr(sentinel, "scrubbed detail")), sentinel.Error())
	}
	config := []error{ErrGitSourceNotFound, ErrGitSourceDirectoryMissing, ErrGitSourceNotConfigured}
	for _, sentinel := range config {
		assert.Equal(t, authcircuit.FailureClassConfig, classifyError(sentinel), sentinel.Error())
		assert.Equal(t, authcircuit.FailureClassConfig, classifyError(gitErr(sentinel, "scrubbed detail")), sentinel.Error())
	}
	// Anything else a git fetch can produce (network, TLS, cache, missing
	// git binary) is transient and keeps the existing backoff.
	assert.Equal(t, authcircuit.FailureClassTransient,
		classifyError(gitErr(errors.New("exit status 128"), "connection reset by peer")))
	assert.Equal(t, authcircuit.FailureClassTransient, classifyError(errors.New("git not found")))
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.3
func TestSafeErrorMessage_GitSentinelsHideDetails(t *testing.T) {
	for _, sentinel := range []error{
		ErrGitSourceAuthRequired, ErrGitSourceAuthDenied, ErrGitSourceHostKeyUnknown,
		ErrGitSourceNotFound, ErrGitSourceDirectoryMissing, ErrGitSourceNotConfigured, ErrGitSourceFileTooLarge,
	} {
		err := gitErr(sentinel, "fatal: fixture: secret-token=abc123")
		message := SafeErrorMessage(err, genericForTest)
		assert.Equal(t, sentinel.Error(), message)
		assert.NotContains(t, message, "secret-token")
		assert.NotContains(t, message, "fatal")
	}
	// Unrecognized git output still falls back to the generic summary.
	assert.Equal(t, genericForTest, SafeErrorMessage(errors.New("git exploded"), genericForTest))
}

func TestSafeStoredErrorMessage_GitMessages(t *testing.T) {
	accepted := []string{
		"git source requires authentication; configure a git credential",
		"git source rejected the configured credential",
		"git source rejected the configured credential; update the git credential",
		"git host key is not trusted; add the host key to the backend host's known_hosts",
		"git repository or branch not found",
		"configured directory not found in repository",
		"git source reader is not configured",
		"repository file is too large",
		"git host code.example.org denied SSH key authentication; add a usable key or ssh-agent identity to the backend host",
		"git host code.example.org host key is not trusted; add it to the backend host's known_hosts",
		"git repository or branch not found: https://example.com/repo.git (branch main)",
		`configured directory not found in repository: "docs/plans" of https://example.com/repo.git`,
	}
	for _, message := range accepted {
		assert.Equal(t, message, SafeStoredErrorMessage(message, genericForTest), message)
	}

	rejected := []string{
		// Raw git output never belongs in storage, even scrubbed.
		"git operation failed: fatal: unable to access 'https://example.com/repo/': Authentication failed",
		// Credential-shaped content fails closed.
		"git host code.example.org denied SSH key authentication; password=abc123",
		"git repository or branch not found: https://example.com/repo.git (branch main) token=abc123",
		// Broken template shapes.
		"git host  denied SSH key authentication; add a usable key or ssh-agent identity to the backend host",
		"git host code.example.org denied SSH key authentication; something else",
		"git repository or branch not found: https://example.com/repo.git",
		"git repository or branch not found:  (branch main)",
		"git repository or branch not found: https://example.com/repo.git branch main",
		`configured directory not found in repository: docs/plans of https://example.com/repo.git`,
		`configured directory not found in repository: "docs/plans" https://example.com/repo.git`,
		// Newlines and oversized messages.
		"git repository or branch not found: https://example.com/repo.git (branch\nmain)",
		strings.Repeat("g", 513),
	}
	for _, message := range rejected {
		assert.Equal(t, genericForTest, SafeStoredErrorMessage(message, genericForTest), message)
	}

	// The GitHub status summaries keep their existing behavior.
	assert.Equal(t, "GitHub request failed with HTTP status 401",
		SafeStoredErrorMessage("GitHub request failed with HTTP status 401", genericForTest))
	assert.Equal(t, genericForTest, SafeStoredErrorMessage("GitHub request failed with HTTP status abc", genericForTest))
}

func gitDirectiveInput() FailureInput {
	return FailureInput{
		Provider:        ProviderGit,
		IntervalSeconds: 300,
		GenericMessage:  genericForTest,
		Source: Source{
			WorkspaceID: "ws-1", Provider: ProviderGit,
			RepoURL: "https://example.com/repo.git", Branch: "main", Path: ".kandev/workflows",
		},
	}
}

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.3, AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.4, AC-INTEGRATIONS-GIT-SYNC-SOURCE-004.3
func TestBuildFailureDirective_GitSuspendsDefiniteFailures(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	noJitter := func(time.Duration) time.Duration { return 0 }

	tests := []struct {
		name   string
		err    error
		source Source
		reason string
		class  authcircuit.FailureClass
	}{
		{
			name:   "auth required",
			err:    gitErr(ErrGitSourceAuthRequired, "could not read Username"),
			reason: "git source requires authentication; configure a git credential",
			class:  authcircuit.FailureClassAuth,
		},
		{
			name:   "credential denied over HTTPS",
			err:    gitErr(ErrGitSourceAuthDenied, "Authentication failed"),
			reason: "git source rejected the configured credential; update the git credential",
			class:  authcircuit.FailureClassAuth,
		},
		{
			name:   "key denied over SSH names the host",
			err:    gitErr(ErrGitSourceAuthDenied, "Permission denied (publickey)"),
			source: Source{Provider: ProviderGit, RepoURL: "ssh://git@code.example.org:2222/repo.git", Branch: "main"},
			reason: "git host code.example.org denied SSH key authentication; add a usable key or ssh-agent identity to the backend host",
			class:  authcircuit.FailureClassAuth,
		},
		{
			name:   "unknown host key names the host",
			err:    gitErr(ErrGitSourceHostKeyUnknown, "Host key verification failed"),
			source: Source{Provider: ProviderGit, RepoURL: "git@code.example.org:repo.git", Branch: "main"},
			reason: "git host code.example.org host key is not trusted; add it to the backend host's known_hosts",
			class:  authcircuit.FailureClassAuth,
		},
		{
			name:   "missing repository or branch names URL and branch",
			err:    gitErr(ErrGitSourceNotFound, "repository not found"),
			reason: "git repository or branch not found: https://example.com/repo.git (branch main)",
			class:  authcircuit.FailureClassConfig,
		},
		{
			name:   "missing directory names directory and URL",
			err:    gitErr(ErrGitSourceDirectoryMissing, `"docs/plans" is not a directory`),
			source: Source{Provider: ProviderGit, RepoURL: "https://example.com/repo.git", Branch: "main", Path: "docs/plans"},
			reason: `configured directory not found in repository: "docs/plans" of https://example.com/repo.git`,
			class:  authcircuit.FailureClassConfig,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := gitDirectiveInput()
			if tt.source.RepoURL != "" {
				input.Source = tt.source
			}
			directive := BuildFailureDirective(input, tt.err, now, noJitter)
			assert.True(t, directive.Suspended)
			assert.Equal(t, tt.reason, directive.SuspensionReason)
			assert.Equal(t, string(tt.class), directive.Class)
			assert.Equal(t, tt.class, directive.CircuitClass)
			assert.Equal(t, 1, directive.Consecutive)
			assert.Nil(t, directive.NextAttemptAt)
			// The persisted reason never carries raw git output.
			assert.NotContains(t, directive.SuspensionReason, "repository not found")
		})
	}
}

func TestBuildFailureDirective_GitTransientBacksOff(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	directive := BuildFailureDirective(gitDirectiveInput(),
		gitErr(errors.New("exit status 128"), "connection reset by peer"), now, func(time.Duration) time.Duration { return 0 })
	assert.False(t, directive.Suspended)
	assert.Empty(t, directive.SuspensionReason)
	assert.Equal(t, string(authcircuit.FailureClassTransient), directive.Class)
	require.NotNil(t, directive.NextAttemptAt)
	assert.False(t, directive.NextAttemptAt.Before(now))

	// A wiring failure (no reader) is a configuration problem, not a
	// suspension: it retries on the backoff schedule instead.
	notConfigured := BuildFailureDirective(gitDirectiveInput(), ErrGitSourceNotConfigured, now, func(time.Duration) time.Duration { return 0 })
	assert.False(t, notConfigured.Suspended)
	assert.Equal(t, string(authcircuit.FailureClassConfig), notConfigured.Class)
	assert.NotNil(t, notConfigured.NextAttemptAt)
}

// The GitHub and GitLab directive behavior must be untouched by the git
// branch (AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.6).
func TestBuildFailureDirective_OtherProvidersUnchanged(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	gitlab := BuildFailureDirective(FailureInput{Provider: ProviderGitLab, IntervalSeconds: 300},
		gitErr(ErrGitSourceAuthDenied, "Authentication failed"), now, func(time.Duration) time.Duration { return 0 })
	assert.False(t, gitlab.Suspended)
}
