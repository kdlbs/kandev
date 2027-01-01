package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
)

func TestGetTaskSessionStatus_NeedsWorkspaceRestore(t *testing.T) {
	tests := []struct {
		name             string
		executorType     string
		workspacePath    string
		worktreePath     string
		wantRestore      bool
		checkNeedsResume bool
		wantWorktreePath string
	}{
		{
			name:             "terminal session with worktree",
			executorType:     "worktree",
			workspacePath:    "/tmp",
			worktreePath:     "/tmp/worktrees/session1",
			wantRestore:      true,
			checkNeedsResume: true,
		},
		{
			name: "terminal session without worktree",
		},
		{
			name:             "repositoryless retained environment",
			executorType:     "local",
			workspacePath:    "/tmp/task1",
			wantRestore:      true,
			wantWorktreePath: "/tmp/task1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateCompleted)

			if tt.executorType != "" {
				if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
					ID: "env1", TaskID: "task1", ExecutorType: tt.executorType,
					WorkspacePath: tt.workspacePath, Status: models.TaskEnvironmentStatusReady,
				}); err != nil {
					t.Fatalf("CreateTaskEnvironment: %v", err)
				}
			}
			if tt.worktreePath != "" {
				if err := repo.CreateTaskEnvironmentRepo(ctx, &models.TaskEnvironmentRepo{
					ID: "wt1", TaskEnvironmentID: "env1", WorktreeID: "wid1", RepositoryID: "repo1",
					WorktreePath: tt.worktreePath, WorktreeBranch: "feature/test", CreatedAt: time.Now().UTC(),
				}); err != nil {
					t.Fatalf("CreateTaskEnvironmentRepo: %v", err)
				}
			}

			agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
			svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
			svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

			resp, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
			if err != nil {
				t.Fatalf("GetTaskSessionStatus returned error: %v", err)
			}
			if resp.NeedsWorkspaceRestore != tt.wantRestore {
				t.Fatalf("NeedsWorkspaceRestore = %v, want %v", resp.NeedsWorkspaceRestore, tt.wantRestore)
			}
			if tt.checkNeedsResume && resp.NeedsResume {
				t.Fatal("expected NeedsResume=false for terminal session")
			}
			if tt.wantWorktreePath != "" && (resp.WorktreePath == nil || *resp.WorktreePath != tt.wantWorktreePath) {
				t.Fatalf("WorktreePath = %v, want canonical workspace path %q", resp.WorktreePath, tt.wantWorktreePath)
			}
		})
	}
}
