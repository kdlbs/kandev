package process

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	storageworkspaces "github.com/kandev/kandev/internal/system/storage/workspaces"
	"github.com/stretchr/testify/require"
)

func taskArtifactTracker(t *testing.T) (string, *WorkspaceTracker) {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	require.NoError(t, os.Mkdir(repo, 0o700))
	require.NoError(t, storageworkspaces.WriteOwnershipMarker(root, storageworkspaces.OwnershipMarker{
		TaskID: "task", TaskDirName: filepath.Base(root), LayoutVersion: storageworkspaces.LayoutVersionSemantic, CreatedAt: time.Now(),
	}))
	artifactDir := filepath.Join(root, storageworkspaces.TaskArtifactsDirName)
	require.NoError(t, os.Mkdir(artifactDir, 0o700))
	return artifactDir, NewWorkspaceTracker(repo, newTestLogger(t))
}

func TestTaskArtifactReadsStayWithinMarkedArtifactFolder(t *testing.T) {
	artifactDir, tracker := taskArtifactTracker(t)
	require.NoError(t, os.WriteFile(filepath.Join(artifactDir, "image.png"), []byte("artifact"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(tracker.workDir, "image.png"), []byte("checkout"), 0o600))
	for _, path := range []string{".kandev-artifacts/image.png", "./.kandev-artifacts//image.png"} {
		content, _, _, linkTarget, err := tracker.GetFileContent(path)
		require.NoError(t, err)
		require.Equal(t, "artifact", content)
		require.Empty(t, linkTarget, "an artifact is not a symlink")
	}
	file, _, err := tracker.OpenFileDownload(".kandev-artifacts/image.png")
	require.NoError(t, err)
	download, err := io.ReadAll(file)
	require.NoError(t, err)
	require.NoError(t, file.Close())
	require.Equal(t, "artifact", string(download))
	content, _, _, _, err := tracker.GetFileContent("image.png")
	require.NoError(t, err)
	require.Equal(t, "checkout", content)
	_, _, _, _, err = tracker.GetFileContent(".kandev-artifacts/missing.png")
	require.ErrorIs(t, err, ErrFileNotFound)
	require.NoError(t, os.WriteFile(filepath.Join(tracker.workDir, "outside.png"), []byte("checkout"), 0o600))
	_, _, _, _, err = tracker.GetFileContent(".kandev-artifacts/../outside.png")
	require.ErrorIs(t, err, errPathTraversal)
	outside := filepath.Join(t.TempDir(), "outside.png")
	require.NoError(t, os.WriteFile(outside, []byte("outside"), 0o600))
	require.NoError(t, os.Symlink(outside, filepath.Join(artifactDir, "outside.png")))
	_, _, _, _, err = tracker.GetFileContent(".kandev-artifacts/outside.png")
	require.Error(t, err)
}

func TestTaskArtifactSaveIsRejectedWithoutCheckoutWrites(t *testing.T) {
	artifactDir, tracker := taskArtifactTracker(t)
	artifact := filepath.Join(artifactDir, "note.txt")
	require.NoError(t, os.WriteFile(artifact, []byte("original"), 0o600))
	matching := fmt.Sprintf("%x", sha256.Sum256([]byte("original")))
	for _, hash := range []string{matching, "stale"} {
		_, _, err := tracker.ApplyFileDiff(context.Background(), ".kandev-artifacts/note.txt", "note.txt", "", hash, stringPointer("replacement"))
		require.ErrorContains(t, err, "read-only")
	}
	checkout := filepath.Join(tracker.workDir, "outside.txt")
	require.NoError(t, os.WriteFile(checkout, []byte("checkout"), 0o600))
	_, _, err := tracker.ApplyFileDiff(context.Background(), ".kandev-artifacts/../outside.txt", "outside.txt", "", "stale", stringPointer("changed"))
	require.ErrorIs(t, err, errPathTraversal)
	content, err := os.ReadFile(artifact)
	require.NoError(t, err)
	require.Equal(t, "original", string(content))
	_, err = os.Stat(filepath.Join(filepath.Dir(artifactDir), "repo", storageworkspaces.TaskArtifactsDirName))
	require.ErrorIs(t, err, os.ErrNotExist)
	content, err = os.ReadFile(checkout)
	require.NoError(t, err)
	require.Equal(t, "checkout", string(content))
}

func TestTaskArtifactSaveFromTaskRootWritesArtifact(t *testing.T) {
	artifactDir, _ := taskArtifactTracker(t)
	artifact := filepath.Join(artifactDir, "note.txt")
	require.NoError(t, os.WriteFile(artifact, []byte("original"), 0o600))
	tracker := NewWorkspaceTracker(filepath.Dir(artifactDir), newTestLogger(t))
	_, _, err := tracker.ApplyFileDiff(context.Background(), ".kandev-artifacts/note.txt", "note.txt", "", "stale", stringPointer("replacement"))
	require.NoError(t, err)
	content, err := os.ReadFile(artifact)
	require.NoError(t, err)
	require.Equal(t, "replacement", string(content))
}

func TestTaskArtifactPrefixIsOrdinaryWorkspacePathWithoutArtifactFolder(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	relative := filepath.Join(storageworkspaces.TaskArtifactsDirName, "note.txt")
	path := filepath.Join(repo, relative)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, storageworkspaces.WriteOwnershipMarker(root, storageworkspaces.OwnershipMarker{
		TaskID: "task", TaskDirName: filepath.Base(root), LayoutVersion: storageworkspaces.LayoutVersionSemantic,
	}))
	require.NoError(t, os.WriteFile(path, []byte("workspace"), 0o600))
	tracker := NewWorkspaceTracker(repo, newTestLogger(t))

	content, _, _, _, err := tracker.GetFileContent(".kandev-artifacts/note.txt")
	require.NoError(t, err)
	require.Equal(t, "workspace", content)

	_, _, err = tracker.ApplyFileDiff(context.Background(), ".kandev-artifacts/note.txt", "note.txt", "", "stale", stringPointer("updated workspace"))
	require.NoError(t, err)
	updated, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "updated workspace", string(updated))
}

func stringPointer(value string) *string { return &value }
