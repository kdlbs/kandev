package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

type cloneSourceTestProber struct{}

func (cloneSourceTestProber) RequiresCloneURL(executorType string) bool {
	switch models.ExecutorType(executorType) {
	case models.ExecutorTypeSSH, models.ExecutorTypeRemoteDocker, models.ExecutorTypeKubernetes:
		return true
	default:
		return false
	}
}

type cloneSourceFixture struct {
	svc      *Service
	repo     *sqliterepo.Repository
	local    *models.Repository
	remote   *models.Repository
	sshID    string
	dockerID string
}

func newCloneSourceFixture(t *testing.T) cloneSourceFixture {
	t.Helper()
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-clone-source", Name: "Clone source"}); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if err := repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-clone-source", WorkspaceID: "ws-clone-source", Name: "Workflow"}); err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}
	local := &models.Repository{
		ID: "repo-local-only", WorkspaceID: "ws-clone-source", Name: "local-only",
		SourceType: sourceTypeLocal, LocalPath: t.TempDir(), DefaultBranch: "main",
	}
	remote := &models.Repository{
		ID: "repo-remote", WorkspaceID: "ws-clone-source", Name: "remote",
		SourceType: "github", RemoteURL: "https://github.com/kdlbs/remote.git", DefaultBranch: "main",
	}
	for _, repository := range []*models.Repository{local, remote} {
		if err := repo.CreateRepository(ctx, repository); err != nil {
			t.Fatalf("CreateRepository(%s): %v", repository.ID, err)
		}
	}
	for _, executor := range []*models.Executor{
		{ID: "executor-ssh", Name: "SSH", Type: models.ExecutorTypeSSH, Status: models.ExecutorStatusActive},
		{ID: "executor-local-docker", Name: "Local Docker", Type: models.ExecutorTypeLocalDocker, Status: models.ExecutorStatusActive},
	} {
		if err := repo.CreateExecutor(ctx, executor); err != nil {
			t.Fatalf("CreateExecutor(%s): %v", executor.ID, err)
		}
	}
	for _, profile := range []*models.ExecutorProfile{
		{ID: "profile-ssh", ExecutorID: "executor-ssh", Name: "SSH"},
		{ID: "profile-local-docker", ExecutorID: "executor-local-docker", Name: "Local Docker"},
	} {
		if err := repo.CreateExecutorProfile(ctx, profile); err != nil {
			t.Fatalf("CreateExecutorProfile(%s): %v", profile.ID, err)
		}
	}
	svc.SetExecutorCapabilityProber(cloneSourceTestProber{})
	database := sqlx.NewDb(repo.DB(), "sqlite3")
	officeRepo, err := officesqlite.NewWithDB(database, database, nil)
	if err != nil {
		t.Fatalf("create Office repository: %v", err)
	}
	svc.SetWorkspacePolicyAttacher(NewHandoffService(repo, nil, nil, officeRepo, officeRepo, nil))
	return cloneSourceFixture{
		svc: svc, repo: repo, local: local, remote: remote,
		sshID: "profile-ssh", dockerID: "profile-local-docker",
	}
}

func (f cloneSourceFixture) createTask(
	ctx context.Context,
	title string,
	profileID string,
	parentID string,
	policy *WorkspacePolicy,
	repositories ...TaskRepositoryInput,
) (CreateTaskResult, error) {
	return f.svc.CreateTask(ctx, &CreateTaskRequest{
		WorkspaceID: "ws-clone-source", WorkflowID: "wf-clone-source", WorkflowStepID: "step-clone-source",
		Title: title, ExecutorProfileID: profileID, ExecutorProfileIDExplicit: profileID != "",
		ParentID: parentID, WorkspacePolicy: policy, Repositories: repositories,
	})
}

func TestCreateTaskCloneSourceRejectsLocalOnlyRepositoryForNamedExecutor(t *testing.T) {
	f := newCloneSourceFixture(t)
	cases := []struct {
		name         string
		repositories []TaskRepositoryInput
	}{
		{
			name:         "single repository",
			repositories: []TaskRepositoryInput{{RepositoryID: f.local.ID, BaseBranch: "main"}},
		},
		{
			name: "local-only repository is second",
			repositories: []TaskRepositoryInput{
				{RepositoryID: f.remote.ID, BaseBranch: "main"},
				{RepositoryID: f.local.ID, BaseBranch: "main"},
			},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := f.createTask(context.Background(), "Rejected clone source", f.sshID, "", nil, testCase.repositories...)
			if !errors.Is(err, ErrInvalidWorkspaceSource) {
				t.Fatalf("CreateTask error = %v, want ErrInvalidWorkspaceSource", err)
			}
			for _, expected := range []string{"no cloneable remote", "origin remote", "local executor"} {
				if !strings.Contains(err.Error(), expected) {
					t.Errorf("CreateTask error = %q, want it to contain %q", err, expected)
				}
			}
		})
	}
	var taskCount int
	if err := f.repo.DB().QueryRowContext(context.Background(), `SELECT COUNT(*) FROM tasks WHERE workspace_id = ?`, "ws-clone-source").Scan(&taskCount); err != nil {
		t.Fatalf("count tasks after rejection: %v", err)
	}
	if taskCount != 0 {
		t.Fatalf("task rows after rejected requests = %d, want 0", taskCount)
	}
}

func TestCreateTaskCloneSourceAllowsRemoteLocalDockerAndInheritedWorkspace(t *testing.T) {
	t.Run("remote source for SSH", func(t *testing.T) {
		f := newCloneSourceFixture(t)
		result, err := f.createTask(context.Background(), "Remote source", f.sshID, "", nil,
			TaskRepositoryInput{RepositoryID: f.remote.ID, BaseBranch: "main"},
		)
		if err != nil || result.Task == nil {
			t.Fatalf("CreateTask(remote source) = %v, %v", result.Task, err)
		}
	})

	t.Run("local-only source for Local Docker", func(t *testing.T) {
		f := newCloneSourceFixture(t)
		result, err := f.createTask(context.Background(), "Local Docker source", f.dockerID, "", nil,
			TaskRepositoryInput{RepositoryID: f.local.ID, BaseBranch: "main"},
		)
		if err != nil || result.Task == nil {
			t.Fatalf("CreateTask(Local Docker) = %v, %v", result.Task, err)
		}
	})

	t.Run("inherited workspace for SSH", func(t *testing.T) {
		f := newCloneSourceFixture(t)
		parent, err := f.createTask(context.Background(), "Parent", "", "", nil,
			TaskRepositoryInput{RepositoryID: f.local.ID, BaseBranch: "main"},
		)
		if err != nil {
			t.Fatalf("CreateTask(parent) = %v", err)
		}
		result, err := f.createTask(context.Background(), "Inherited child", f.sshID, parent.Task.ID,
			&WorkspacePolicy{Mode: workspaceModeInheritParent},
		)
		if err != nil || result.Task == nil {
			t.Fatalf("CreateTask(inherited workspace) = %v, %v", result.Task, err)
		}
	})
}

func TestCreateTaskRemoteDockerRejectsWorkspaceFoldersBeforeInsert(t *testing.T) {
	for _, testCase := range []struct {
		name    string
		sources func(cloneSourceFixture) []WorkspaceSourceInput
	}{
		{
			name: "folder only",
			sources: func(cloneSourceFixture) []WorkspaceSourceInput {
				return []WorkspaceSourceInput{{Kind: WorkspaceSourceFolder, LocalPath: t.TempDir(), DisplayName: "assets"}}
			},
		},
		{
			name: "folder plus repository",
			sources: func(f cloneSourceFixture) []WorkspaceSourceInput {
				return []WorkspaceSourceInput{
					{Kind: WorkspaceSourceFolder, LocalPath: t.TempDir(), DisplayName: "assets"},
					{Kind: WorkspaceSourceRepository, RepositoryID: f.remote.ID, BaseBranch: "main"},
				}
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			f := newCloneSourceFixture(t)
			sources := testCase.sources(f)
			_, err := f.svc.CreateTask(context.Background(), &CreateTaskRequest{
				WorkspaceID: "ws-clone-source", WorkflowID: "wf-clone-source", WorkflowStepID: "step-clone-source",
				Title: "Remote Docker folder", ExecutorType: string(models.ExecutorTypeRemoteDocker),
				WorkspaceSources: &sources,
			})
			if !errors.Is(err, ErrInvalidWorkspaceSource) {
				t.Fatalf("CreateTask error = %v, want ErrInvalidWorkspaceSource", err)
			}
			for _, expected := range []string{"workspace folders", "worktree", "remove"} {
				if !strings.Contains(err.Error(), expected) {
					t.Errorf("CreateTask error = %q, want it to contain %q", err, expected)
				}
			}
			var taskCount int
			if countErr := f.repo.DB().QueryRowContext(context.Background(),
				"SELECT COUNT(*) FROM tasks WHERE workspace_id = ?", "ws-clone-source").Scan(&taskCount); countErr != nil {
				t.Fatalf("count tasks after rejection: %v", countErr)
			}
			if taskCount != 0 {
				t.Fatalf("task rows after rejected request = %d, want 0", taskCount)
			}
		})
	}
}

func TestCreateTaskWorktreeAllowsWorkspaceFolders(t *testing.T) {
	f := newCloneSourceFixture(t)
	sources := []WorkspaceSourceInput{{Kind: WorkspaceSourceFolder, LocalPath: t.TempDir(), DisplayName: "assets"}}
	result, err := f.svc.CreateTask(context.Background(), &CreateTaskRequest{
		WorkspaceID: "ws-clone-source", WorkflowID: "wf-clone-source", WorkflowStepID: "step-clone-source",
		Title: "Worktree folder", ExecutorType: string(models.ExecutorTypeWorktree), WorkspaceSources: &sources,
	})
	if err != nil || result.Task == nil {
		t.Fatalf("CreateTask(worktree folder) = %v, %v; want task", result.Task, err)
	}
}

func TestCreateTaskCloneSourceAllowsExecutorWhenOriginLookupTimesOut(t *testing.T) {
	f := newCloneSourceFixture(t)
	gitDir := t.TempDir()
	gitPath := filepath.Join(gitDir, "git")
	if err := os.WriteFile(gitPath, []byte("#!/bin/sh\nsleep 6\nexit 0\n"), 0o700); err != nil {
		t.Fatalf("write slow git command: %v", err)
	}
	t.Setenv("PATH", gitDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	result, err := f.createTask(context.Background(), "Lookup timeout", f.sshID, "", nil,
		TaskRepositoryInput{RepositoryID: f.local.ID, BaseBranch: "main"},
	)
	if err != nil || result.Task == nil {
		t.Fatalf("CreateTask after origin lookup timeout = %v, %v", result.Task, err)
	}
}
