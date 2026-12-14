package lifecycle

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestTaskWorkspaceRootForLaunch(t *testing.T) {
	manager := &Manager{}
	cases := []struct {
		name string
		req  *LaunchRequest
		want string
	}{
		{
			name: "single worktree uses task folder",
			req: &LaunchRequest{
				ExecutorType: string(models.ExecutorTypeWorktree), WorkspacePath: "/tasks/task-1/primary",
				TaskDirName: "task-1",
			},
			want: "/tasks/task-1",
		},
		{
			name: "legacy flat worktree keeps containment at the checkout",
			req: &LaunchRequest{
				ExecutorType: string(models.ExecutorTypeWorktree), WorkspacePath: "/shared/worktrees/repo-feature",
			},
			want: "/shared/worktrees/repo-feature",
		},
		{
			name: "task-root layout uses workspace path",
			req: &LaunchRequest{
				ExecutorType: string(models.ExecutorTypeWorktree), WorkspacePath: "/tasks/task-1",
				WorkspaceLayout: workspaceLayoutTaskRoot,
			},
			want: "/tasks/task-1",
		},
		{
			name: "local executor uses workspace path",
			req:  &LaunchRequest{ExecutorType: string(models.ExecutorTypeLocal), WorkspacePath: "/home/user/repo"},
			want: "/home/user/repo",
		},
		{
			name: "remote executor has no host root",
			req:  &LaunchRequest{ExecutorType: string(models.ExecutorTypeSSH), WorkspacePath: "/remote/ws"},
			want: "",
		},
		{name: "nil request", req: nil, want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := manager.taskWorkspaceRootForLaunch(tc.req); got != tc.want {
				t.Fatalf("taskWorkspaceRootForLaunch() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestPrepareWorkspaceExecutionUsesTaskWorkspaceRoot pins the cold-reopen half
// of AC-TASKS-AGENT-WORKTREE-ADOPTION-003.6: workspace-only execution creation
// must receive the same discovery boundary as the original launch, so agentctl
// restores the tracker for an adopted sibling checkout after a backend restart.
func TestPrepareWorkspaceExecutionUsesTaskWorkspaceRoot(t *testing.T) {
	t.Run("repository layout uses the owning task directory", func(t *testing.T) {
		taskRoot := canonicalTempDir(t)
		primary := filepath.Join(taskRoot, "widgets")
		adopted := filepath.Join(taskRoot, ".claude", "worktrees", "fix-b")
		mustMkdirAll(t, primary, adopted)

		request := prepareWorkspaceExecutionRequest(t, &WorkspaceInfo{
			TaskID: "task-1", SessionID: "session-1",
			ExecutorType: string(models.ExecutorTypeWorktree), WorkspacePath: primary,
			WorkspaceLayout: "repository", TaskDirName: filepath.Base(taskRoot),
			WorkspaceRepositories: []WorkspaceRepositorySpec{
				{RepositoryID: "repo-1", RepositoryPath: primary, WorktreePath: primary, RepoName: "widgets"},
				{
					RepositoryID: "repo-2", RepositoryPath: primary, WorktreePath: adopted,
					RepoName: "widgets", WorkspaceRelativePath: ".claude/worktrees/fix-b",
				},
			},
		})

		if request.WorkspacePath != primary {
			t.Fatalf("WorkspacePath = %q, want the primary checkout %q", request.WorkspacePath, primary)
		}
		if request.TaskWorkspaceRoot != taskRoot {
			t.Fatalf("TaskWorkspaceRoot = %q, want the owning task directory %q", request.TaskWorkspaceRoot, taskRoot)
		}
		if !containsPath(request.WorkspaceSourceRoots, adopted) {
			t.Fatalf("WorkspaceSourceRoots = %q, want adopted checkout %q", request.WorkspaceSourceRoots, adopted)
		}
	})

	t.Run("legacy flat layout keeps containment at the checkout", func(t *testing.T) {
		sharedRoot := t.TempDir()
		primary := filepath.Join(sharedRoot, "widgets-feature")
		mustMkdirAll(t, primary)

		request := prepareWorkspaceExecutionRequest(t, &WorkspaceInfo{
			TaskID: "task-1", SessionID: "session-1",
			ExecutorType: string(models.ExecutorTypeWorktree), WorkspacePath: primary,
			WorkspaceLayout: "repository", TaskDirName: "task-1",
		})

		if request.TaskWorkspaceRoot != primary {
			t.Fatalf("TaskWorkspaceRoot = %q, want the checkout %q for a legacy flat layout", request.TaskWorkspaceRoot, primary)
		}
	})

	t.Run("task-root layout uses the workspace path", func(t *testing.T) {
		taskRoot := t.TempDir()

		request := prepareWorkspaceExecutionRequest(t, &WorkspaceInfo{
			TaskID: "task-1", SessionID: "session-1",
			ExecutorType: string(models.ExecutorTypeWorktree), WorkspacePath: taskRoot,
			WorkspaceLayout: workspaceLayoutTaskRoot, TaskDirName: filepath.Base(taskRoot),
		})

		if request.TaskWorkspaceRoot != taskRoot {
			t.Fatalf("TaskWorkspaceRoot = %q, want the task root %q", request.TaskWorkspaceRoot, taskRoot)
		}
	})
}

func prepareWorkspaceExecutionRequest(t *testing.T, info *WorkspaceInfo) *ExecutorCreateRequest {
	t.Helper()
	prepared, err := newTestManager(t).prepareExecutionCreateRequestForPurpose(
		context.Background(), info.TaskID, info, "execution-1", false,
	)
	if err != nil {
		t.Fatalf("prepareExecutionCreateRequestForPurpose() error = %v", err)
	}
	return prepared.request
}

func mustMkdirAll(t *testing.T, paths ...string) {
	t.Helper()
	for _, path := range paths {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatalf("create directory %q: %v", path, err)
		}
	}
}

func containsPath(paths []string, want string) bool {
	for _, path := range paths {
		if path == want {
			return true
		}
	}
	return false
}
