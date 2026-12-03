package process

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCreateGitHubPRUsesTaskGH(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell wrapper test is Unix-only")
	}
	hostPath, taskPath := t.TempDir(), t.TempDir()
	writeExecutable(t, filepath.Join(hostPath, "gh"), "#!/bin/sh\necho 'unauthenticated host gh' >&2\nexit 1\n")
	writeExecutable(t, filepath.Join(taskPath, "gh"), "#!/bin/sh\nprintf 'https://github.com/kdlbs/kandev/pull/42\\n'\n")
	t.Setenv("PATH", hostPath)
	operator := NewGitOperator(t.TempDir(), newTestLogger(t), nil)
	operator.setEnvironmentProvider(func() []string {
		return []string{"PATH=" + taskPath + string(os.PathListSeparator) + hostPath}
	})

	got, err := operator.createGitHubPR(t.Context(), &PRCreateResult{}, "feature", "Title", "Body", "main", true)
	if err != nil || !got.Success || got.PRURL != "https://github.com/kdlbs/kandev/pull/42" {
		t.Fatalf("createGitHubPR = %+v, %v", got, err)
	}
}

func TestRepositoryGHDoesNotFallBackOutsideTaskPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell wrapper test is Unix-only")
	}
	hostPath := t.TempDir()
	writeExecutable(t, filepath.Join(hostPath, "gh"), "#!/bin/sh\necho 'unexpected host gh'\n")
	t.Setenv("PATH", hostPath)
	operator := NewGitOperator(t.TempDir(), newTestLogger(t), nil)
	operator.setEnvironmentProvider(func() []string { return []string{"PATH=" + t.TempDir()} })

	stdout, _, err := operator.runRepositoryCommand(context.Background(), "gh", "pr", "create")
	if err == nil || stdout != "" {
		t.Fatalf("runRepositoryCommand = %q, %v, want lookup failure", stdout, err)
	}
}
