package process

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	storageworkspaces "github.com/kandev/kandev/internal/system/storage/workspaces"
)

// RichOutputFileStatus reports whether a rich-output file exists without
// reading its content. The second result is false when the check cannot
// determine existence.
func (m *Manager) RichOutputFileStatus(repo, filePath string) (exists, known bool) {
	if m == nil || m.cfg == nil {
		return false, false
	}
	scopedPath, err := m.JoinRepoPath(repo, filePath)
	if err != nil {
		// A listed repository that cannot be resolved is a workspace problem;
		// any other name is a wrong reference.
		scope := filepath.ToSlash(filepath.Clean(strings.TrimSpace(repo)))
		return false, !slices.Contains(m.RepoSubpaths(), scope)
	}
	tracker := m.GetWorkspaceTracker()
	if tracker == nil {
		return false, false
	}
	_, err = tracker.withReadablePath(scopedPath, statRichOutputFile)
	if err == nil {
		return true, true
	}
	if errors.Is(err, ErrFileNotFound) {
		return false, true
	}
	return false, false
}

func statRichOutputFile(path string) error {
	// codeql[go/path-injection] path is canonical containment-validated by withReadablePath.
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w: %w", ErrFileNotFound, err)
		}
		return fmt.Errorf("failed to stat file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return errors.New("path is not a regular file")
	}
	return nil
}

// TaskArtifactsAvailable reports whether a marked task has an artifacts folder.
func (m *Manager) TaskArtifactsAvailable() bool {
	if m == nil || m.cfg == nil {
		return false
	}
	root := storageworkspaces.TaskArtifactsDir(m.cfg.WorkDir)
	info, err := os.Lstat(root)
	return err == nil && info.Mode()&os.ModeSymlink == 0 && info.IsDir()
}
