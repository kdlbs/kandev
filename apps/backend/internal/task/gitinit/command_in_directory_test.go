//go:build linux || darwin

package gitinit

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/common/subproc"
)

func TestInDirectoryKeepsPreparedEnvironment(t *testing.T) {
	path := t.TempDir()
	directory, err := os.Open(path)
	if err != nil {
		t.Fatalf("Open directory: %v", err)
	}
	t.Cleanup(func() { _ = directory.Close() })

	git := subproc.NewGitCommand(context.Background(), "-c", "alias.probe=!pwd -P; printenv SCOPED INHERITED", "probe")
	t.Setenv("INHERITED", "from-process")
	git.Env = []string{"PATH=" + os.Getenv("PATH"), "SCOPED=from-command"}

	command, err := InDirectory(context.Background(), git, directory)
	if err != nil {
		t.Fatalf("InDirectory: %v", err)
	}
	// printenv exits non-zero because INHERITED must be absent.
	output, _ := command.Output()
	want, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}
	if got := strings.Split(strings.TrimRight(string(output), "\n"), "\n"); len(got) != 2 || got[0] != want || got[1] != "from-command" {
		t.Fatalf("output = %q, want %q and the command environment only", output, want)
	}
}
