package process

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/kandev/kandev/internal/common/turnchanges"
)

func TestTurnCheckpointUnknownObjectFormatIsUnsupported(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a POSIX shell wrapper for Git")
	}
	repoDir, cleanup := setupTestRepo(t)
	t.Cleanup(cleanup)
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	scriptDir := t.TempDir()
	writeExecutable(t, filepath.Join(scriptDir, "git"), fmt.Sprintf(`#!/bin/sh
if [ "$3" = "rev-parse" ] && [ "$4" = "--absolute-git-dir" ] && [ "$5" = "--show-object-format" ]; then
  printf '%%s\n%%s\n' "$KANDEV_TEST_GIT_DIR" sha3
  exit 0
fi
exec %q "$@"
`, realGit))
	t.Setenv("PATH", scriptDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("KANDEV_TEST_GIT_DIR", filepath.Join(repoDir, ".git"))

	operator := NewGitOperator(repoDir, newTestLogger(t), nil)
	_, _, err = operator.turnCheckpointRepository(context.Background())
	var checkpointErr *TurnCheckpointError
	if !errors.As(err, &checkpointErr) || checkpointErr.Reason != turnchanges.ReasonUnsupportedExecutor {
		t.Fatalf("unknown repository object format error = %v, want unsupported executor", err)
	}
}
