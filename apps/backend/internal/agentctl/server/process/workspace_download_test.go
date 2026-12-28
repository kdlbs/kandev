package process

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOpenFileDownload(t *testing.T) {
	dir, wt := setupTestDir(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("notes"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt:2-3"), []byte("literal"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "other.txt"), []byte("other"), 0o644))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "folder"), 0o755))
	outside := filepath.Join(t.TempDir(), "outside.txt")
	require.NoError(t, os.WriteFile(outside, []byte("outside"), 0o644))

	for path, want := range map[string]string{
		"notes.txt": "notes", "notes.txt:2-3": "literal", "other.txt:4-9": "other", outside: "outside",
	} {
		file, info, err := wt.OpenFileDownload(path)
		require.NoError(t, err, path)
		content, err := io.ReadAll(file)
		require.NoError(t, err)
		require.NoError(t, file.Close())
		require.Equal(t, want, string(content), path)
		require.EqualValues(t, len(want), info.Size())
	}

	_, _, err := wt.OpenFileDownload("missing.txt")
	require.ErrorIs(t, err, ErrFileNotFound)
	_, _, err = wt.OpenFileDownload("../" + filepath.Base(dir) + "-sibling")
	require.Error(t, err)
	_, _, err = wt.OpenFileDownload("folder")
	require.ErrorContains(t, err, "not a regular file")
}

func TestOpenFileDownloadHasNoSizeLimit(t *testing.T) {
	dir, wt := setupTestDir(t)
	path := filepath.Join(dir, "backup.dump")
	require.NoError(t, os.WriteFile(path, nil, 0o644))
	require.NoError(t, os.Truncate(path, maxFileSize+1))

	file, info, err := wt.OpenFileDownload("backup.dump")
	require.NoError(t, err)
	require.NoError(t, file.Close())
	require.EqualValues(t, maxFileSize+1, info.Size())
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
