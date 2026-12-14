package process

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/githubauth"
)

func TestCreateGitHubPRUsesTaskGH(t *testing.T) {
	hostPath, taskPath := t.TempDir(), t.TempDir()
	writeGitHubCLITestFixture(t, taskPath)
	t.Setenv("PATH", hostPath)
	t.Setenv("PATHEXT", ".CMD")
	t.Setenv(githubauth.CredentialLeaseEnv, "host-lease")
	operator := NewGitOperator(t.TempDir(), newTestLogger(t), nil)
	operator.setEnvironmentProvider(func() []string {
		return []string{
			"PATH=" + taskPath + string(os.PathListSeparator) + hostPath,
			"PATHEXT=.EXE;.CMD",
			githubauth.CredentialLeaseEnv + "=task-lease",
			kandevTestFixtureEnv + "=gh-task",
		}
	})

	got, err := operator.createGitHubPR(t.Context(), &PRCreateResult{}, "feature", "Title", "Body", "main", true)
	if err != nil || !got.Success || got.PRURL != "https://github.com/kdlbs/kandev/pull/42" {
		t.Fatalf("createGitHubPR = %+v, %v", got, err)
	}
}

func writeGitHubCLITestFixture(t *testing.T, directory string) {
	t.Helper()
	name := "gh"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	currentBinary, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable() error = %v", err)
	}
	binary, err := os.ReadFile(currentBinary)
	if err != nil {
		t.Fatalf("read test executable: %v", err)
	}
	if err := os.WriteFile(filepath.Join(directory, name), binary, 0o700); err != nil {
		t.Fatalf("write gh fixture: %v", err)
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
