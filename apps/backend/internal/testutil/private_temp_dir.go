package testutil

import (
	"os"
	"testing"
)

// PrivateTempDir makes a test directory with owner-only permissions.
func PrivateTempDir(t testing.TB) string {
	t.Helper()
	dir, err := os.MkdirTemp(t.TempDir(), "private-")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
