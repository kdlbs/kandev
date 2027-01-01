package launcher

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"
)

type fakeManagedProcessTree struct {
	forced bool
	err    error
	calls  int
}

func (tree *fakeManagedProcessTree) terminateAndWait(context.Context) (bool, error) {
	tree.calls++
	return tree.forced, tree.err
}

func TestFinishGracefulShutdownReportsDescendantCleanup(t *testing.T) {
	tests := []struct {
		name         string
		forced       bool
		err          error
		wantForced   bool
		wantExitCode int
	}{
		{name: "empty tree", wantExitCode: 0},
		{name: "descendant terminated", forced: true, wantForced: true, wantExitCode: 1},
		{name: "tree status unavailable", err: errors.New("query active processes failed"), wantExitCode: 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tree := &fakeManagedProcessTree{forced: test.forced, err: test.err}
			proc := exitedManagedProcessForTreeTest(tree)
			result := proc.finishGracefulShutdown(time.Time{}, proc.cmd.Process.Pid, managedProcessShutdownResult{})
			if tree.calls != 1 {
				t.Fatalf("tree cleanup calls = %d, want 1", tree.calls)
			}
			if result.forceKilled != test.wantForced {
				t.Fatalf("forceKilled = %v, want %v", result.forceKilled, test.wantForced)
			}
			if !errors.Is(result.err, test.err) {
				t.Fatalf("cleanup error = %v, want %v", result.err, test.err)
			}
			if got := shutdownExitCode([]managedProcessShutdownResult{result}); got != test.wantExitCode {
				t.Fatalf("shutdown exit code = %d, want %d", got, test.wantExitCode)
			}
		})
	}
}

func exitedManagedProcessForTreeTest(tree managedProcessTree) *managedProcess {
	done := make(chan struct{})
	close(done)
	return &managedProcess{
		cmd:         &exec.Cmd{Process: &os.Process{Pid: 2_000_000_000}},
		processTree: tree,
		exited:      true,
		done:        done,
	}
}
