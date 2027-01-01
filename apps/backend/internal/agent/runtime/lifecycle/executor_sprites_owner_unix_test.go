//go:build !windows

package lifecycle

import (
	"os"
	"syscall"
	"testing"
)

func requireOwnedByCurrentUser(t *testing.T, info os.FileInfo) {
	t.Helper()
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || int(stat.Uid) != os.Getuid() {
		t.Fatalf("published controller owner does not match expected uid %d", os.Getuid())
	}
}
