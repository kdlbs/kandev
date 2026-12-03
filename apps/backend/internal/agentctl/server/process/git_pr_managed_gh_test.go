package process

import (
	"errors"
	"os"
	"os/exec"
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
	for _, test := range []struct {
		name string
		env  []string
	}{
		{name: "missing PATH", env: []string{"LANG=C"}},
		{name: "empty PATH", env: []string{"PATH="}},
		{name: "PATH without gh", env: []string{"PATH=" + t.TempDir()}},
	} {
		t.Run(test.name, func(t *testing.T) {
			operator := NewGitOperator(t.TempDir(), newTestLogger(t), nil)
			operator.setEnvironmentProvider(func() []string { return test.env })

			stdout, _, err := operator.runRepositoryCommand(t.Context(), "gh", "pr", "create")
			if !errors.Is(err, exec.ErrNotFound) || stdout != "" {
				t.Fatalf("runRepositoryCommand = %q, %v, want lookup failure", stdout, err)
			}
		})
	}
}
