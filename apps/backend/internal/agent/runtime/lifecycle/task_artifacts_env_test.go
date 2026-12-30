package lifecycle

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	storageworkspaces "github.com/kandev/kandev/internal/system/storage/workspaces"
)

// @covers AC-TASKS-ARTIFACTS-001.1
func TestTaskArtifactsEnv(t *testing.T) {
	root := filepath.Join(t.TempDir(), "task_ab12")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := storageworkspaces.WriteOwnershipMarker(root, storageworkspaces.OwnershipMarker{
		TaskID: "task", WorkspaceID: "ws", TaskDirName: "task_ab12",
		LayoutVersion: storageworkspaces.LayoutVersionSemantic, CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, ".kandev-artifacts")
	tests := []struct{ name, executor, workspace, want string }{
		{"task root", "worktree", root, want},
		{"single checkout", "worktree", filepath.Join(root, "repo"), want},
		{"other executor", "local", root, ""},
		{"unmarked workspace", "worktree", t.TempDir(), ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := map[string]string{envKeyTaskArtifactsDir: "/inherited"}
			setTaskArtifactsEnv(env, tc.executor, tc.workspace)
			if env[envKeyTaskArtifactsDir] != tc.want {
				t.Fatalf("folder = %q, want %q", env[envKeyTaskArtifactsDir], tc.want)
			}
			var definitions []runtimeenv.Definition
			appendStandardDefinitions(&definitions, "execution", &LaunchRequest{ExecutorType: tc.executor, WorkspacePath: tc.workspace})
			strict := ""
			for _, definition := range definitions {
				if definition.Key == envKeyTaskArtifactsDir {
					strict = definition.Literal
				}
			}
			if strict != tc.want {
				t.Fatalf("strict folder = %q, want %q", strict, tc.want)
			}
		})
	}
}
