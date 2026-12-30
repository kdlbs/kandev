package lifecycle

import (
	"path/filepath"

	storageworkspaces "github.com/kandev/kandev/internal/system/storage/workspaces"
	"github.com/kandev/kandev/internal/task/models"
)

const envKeyTaskArtifactsDir = "KANDEV_TASK_ARTIFACTS_DIR"

// taskArtifactsDir returns the disposable output folder for a worktree launch,
// or "" when the workspace is not inside a marked task root.
func taskArtifactsDir(executorType, workspacePath string) string {
	if executorType != string(models.ExecutorTypeWorktree) || !filepath.IsAbs(workspacePath) {
		return ""
	}
	clean := filepath.Clean(workspacePath)
	for _, root := range []string{clean, filepath.Dir(clean)} {
		marker, found, err := storageworkspaces.ReadOwnershipMarker(root)
		if err == nil && found && marker.LayoutVersion == storageworkspaces.LayoutVersionSemantic &&
			marker.TaskDirName == filepath.Base(root) {
			return filepath.Join(root, storageworkspaces.TaskArtifactsDirName)
		}
	}
	return ""
}

// setTaskArtifactsEnv replaces any inherited or configured value, so a launch
// never points at another task's folder.
func setTaskArtifactsEnv(env map[string]string, executorType, workspacePath string) {
	delete(env, envKeyTaskArtifactsDir)
	if dir := taskArtifactsDir(executorType, workspacePath); dir != "" {
		env[envKeyTaskArtifactsDir] = dir
	}
}
