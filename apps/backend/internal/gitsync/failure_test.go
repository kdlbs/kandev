package gitsync

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kandev/kandev/internal/reposync"
)

func TestClassifyGitFailure(t *testing.T) {
	t.Parallel()
	exitErr := errors.New("exit status 128")
	tests := []struct {
		name   string
		output string
		want   error
	}{
		{
			name:   "host key unknown",
			output: "Host key verification failed.\nfatal: Could not read from remote repository.",
			want:   reposync.ErrGitSourceHostKeyUnknown,
		},
		{
			name:   "ssh key denied",
			output: "git@example.com: Permission denied (publickey).\nfatal: Could not read from remote repository.",
			want:   reposync.ErrGitSourceAuthDenied,
		},
		{
			name:   "credential rejected",
			output: "remote: Support for password authentication was removed.\nfatal: Authentication failed for 'https://example.com/repo/'",
			want:   reposync.ErrGitSourceAuthDenied,
		},
		{
			name:   "credential required",
			output: "fatal: could not read Username for 'https://example.com/repo': terminal prompts disabled",
			want:   reposync.ErrGitSourceAuthRequired,
		},
		{
			name:   "repository missing",
			output: "fatal: repository 'file:///srv/repos/x' does not exist",
			want:   reposync.ErrGitSourceNotFound,
		},
		{
			name:   "branch missing",
			output: "fatal: Remote branch no-such-branch not found in upstream origin",
			want:   reposync.ErrGitSourceNotFound,
		},
		{
			name:   "remote ref gone on fetch",
			output: "fatal: couldn't find remote ref dev",
			want:   reposync.ErrGitSourceNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := classifyGitFailure(tt.output, exitErr, nil)
			assert.ErrorIs(t, err, tt.want)
			assert.Contains(t, err.Error(), tt.want.Error())
		})
	}
}

func TestClassifyGitFailureKeepsCancellation(t *testing.T) {
	t.Parallel()
	canceled := context.Canceled
	assert.ErrorIs(t, classifyGitFailure("", canceled, nil), context.Canceled)
	deadline := context.DeadlineExceeded
	assert.ErrorIs(t, classifyGitFailure("", deadline, nil), context.DeadlineExceeded)
}

func TestClassifyGitFailureGenericKeepsDiagnostic(t *testing.T) {
	t.Parallel()
	err := classifyGitFailure("error: RPC failed; curl 56 Recv failure", errors.New("exit status 128"), nil)
	assert.Error(t, err)
	assert.NotErrorIs(t, err, reposync.ErrGitSourceNotFound)
	assert.Contains(t, err.Error(), "RPC failed")
}

func TestScrubGitOutput(t *testing.T) {
	t.Parallel()
	const token = "abc123token"
	output := "fatal: unable to access 'https://user:" + token + "@example.com/r/': " +
		"Authentication failed; password=hunter2; token " + token
	scrubbed := scrubGitOutput(output, token)
	assert.NotContains(t, scrubbed, token)
	assert.NotContains(t, scrubbed, "user:"+token)
	assert.NotContains(t, scrubbed, "hunter2")
	assert.Contains(t, scrubbed, "[REDACTED]")

	long := strings.Repeat("x", maxGitDiagnosticBytes+100)
	assert.LessOrEqual(t, len(scrubGitOutput(long, "")), maxGitDiagnosticBytes)
}
