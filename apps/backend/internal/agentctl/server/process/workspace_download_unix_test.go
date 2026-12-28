//go:build unix

package process

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOpenFileDownloadRefusesUnsafeEntries(t *testing.T) {
	dir, wt := setupTestDir(t)
	require.NoError(t, syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o600))
	outside := filepath.Join(t.TempDir(), "secret.txt")
	require.NoError(t, os.WriteFile(outside, []byte("secret"), 0o600))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "escape")))

	for _, path := range []string{"pipe", "escape"} {
		done := make(chan error, 1)
		go func() {
			_, _, err := wt.OpenFileDownload(path)
			done <- err
		}()
		select {
		case err := <-done:
			require.Error(t, err, path)
			require.NotContains(t, err.Error(), "not implemented")
		case <-time.After(5 * time.Second):
			t.Fatalf("opening %s blocked", path)
		}
	}
}
