//go:build unix

package process

import (
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Literal colon names exist only here. NTFS reads the colon as a data stream.
func TestOpenFileDownloadPrefersALiteralColonName(t *testing.T) {
	dir, wt := setupTestDir(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("notes"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt:2-3"), []byte("literal"), 0o644))

	file, info, err := wt.OpenFileDownload("notes.txt:2-3")
	require.NoError(t, err)
	content, err := io.ReadAll(file)
	require.NoError(t, err)
	require.NoError(t, file.Close())
	require.Equal(t, "literal", string(content))
	require.EqualValues(t, len("literal"), info.Size())
}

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

func TestGetFileContentReportsTheSizeOfATooLargeColonName(t *testing.T) {
	dir := t.TempDir()
	name := "notes.txt:2-3"
	file, err := os.Create(filepath.Join(dir, name))
	require.NoError(t, err)
	require.NoError(t, file.Truncate(maxFileSize+1))
	require.NoError(t, file.Close())

	_, size, _, _, err := NewWorkspaceTracker(dir, newTestLogger(t)).GetFileContent(name)

	require.Error(t, err)
	require.EqualValues(t, maxFileSize+1, size)
}
