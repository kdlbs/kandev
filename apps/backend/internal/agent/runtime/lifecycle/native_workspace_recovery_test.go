package lifecycle

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestRecoveryKeepsRecordedNativeWorkspace(t *testing.T) {
	for _, tc := range []struct {
		name           string
		selected       bool
		recordedAtRoot bool
		project        bool
		wantAtTaskRoot bool
	}{
		{name: "recorded task root", selected: true, recordedAtRoot: true, wantAtTaskRoot: true},
		{name: "recorded checkout", selected: true},
		{name: "no recorded workspace", recordedAtRoot: true},
		{name: "project at task root", selected: true, recordedAtRoot: true, project: true, wantAtTaskRoot: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			fixture := newLifecycleMissingCheckoutRecoveryFixture(t)
			runLifecycleMissingCheckoutGit(t, fixture.repositoryPath, "worktree", "add", fixture.worktreePath, fixture.branch)
			manager := newTestManager(t)
			manager.SetWorktreeManager(fixture.manager)
			taskRoot := filepath.Dir(fixture.worktreePath)
			recorded := fixture.worktreePath
			if tc.recordedAtRoot {
				recorded = taskRoot
			}
			info := &WorkspaceInfo{
				TaskID: fixture.taskID, SessionID: fixture.sessionID, TaskEnvironmentID: fixture.environmentID,
				EnvironmentOwnerTaskID: fixture.taskID, OwnershipGeneration: 1,
				RecoveryErrorObservation: &models.WorkspaceRecoveryErrorObservation{
					TaskID: fixture.taskID, SessionID: fixture.sessionID, TaskEnvironmentID: fixture.environmentID,
					EnvironmentOwnerTaskID: fixture.taskID, OwnershipGeneration: 1,
					SessionState: models.TaskSessionStateWaitingForInput, SelectionSnapshot: fixture.selectionSnapshot,
				},
				ExecutorType: string(models.ExecutorTypeWorktree), TaskDirName: fixture.taskDirName,
				WorkspacePath: recorded, NativeWorkspaceSelected: tc.selected,
				WorkspaceRepositories: []WorkspaceRepositorySpec{{
					RepositoryID: fixture.repositoryID, RepositoryPath: fixture.repositoryPath,
					WorktreeID: fixture.worktreeID, WorktreePath: fixture.worktreePath, BranchSlug: fixture.branchSlug,
					RepoName: "repository", BaseBranch: "main", DefaultBranch: "main",
				}},
			}
			if tc.project {
				info.ProjectWorkspace = &ProjectWorkspaceAccess{PrimaryRepositoryID: fixture.repositoryID}
			}
			want := fixture.worktreePath
			if tc.wantAtTaskRoot {
				want = taskRoot
			}

			admission, err := manager.admitWorkspaceRecovery(ctx, info)
			require.NoError(t, err)
			if admission != nil {
				t.Cleanup(func() { _ = admission.Release(context.Background()) })
			}
			require.Equal(t, want, info.WorkspacePath)

			if tc.project {
				require.NoError(t, manager.reconcileWorkspaceWorktrees(ctx, fixture.taskID, info))
				require.Equal(t, want, info.WorkspacePath)
			}
		})
	}
}
