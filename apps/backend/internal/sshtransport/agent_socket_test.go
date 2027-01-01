package sshtransport

import (
	"os"
	"runtime"
	"testing"
)

func agentSocketTestDir(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "darwin" {
		return t.TempDir()
	}

	dir, err := os.MkdirTemp("/private/tmp", "kss.")
	if err != nil {
		t.Fatalf("create short SSH agent socket directory: %v", err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Errorf("remove SSH agent socket directory: %v", err)
		}
	})
	return dir
}
