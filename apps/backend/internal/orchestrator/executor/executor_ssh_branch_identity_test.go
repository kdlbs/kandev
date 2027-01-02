package executor

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

type sshCheckoutIdentityTestManager struct {
	*mockAgentManager
	verify func(context.Context, string, string, string, string, string, string) error
}

func (m *sshCheckoutIdentityTestManager) VerifySSHCloneCheckoutIdentity(
	ctx context.Context,
	sessionID, taskID, environmentID, relativePath, origin, branch string,
) error {
	if m.verify == nil {
		return nil
	}
	return m.verify(ctx, sessionID, taskID, environmentID, relativePath, origin, branch)
}

func TestValidateReuseEnvironmentInventoryRepairsVerifiedSSHCloneBranch(t *testing.T) {
	exec, repo, req, env, manager := sshCloneBranchIdentityFixture(t)
	var verified atomic.Int32
	manager.verify = func(_ context.Context, sessionID, taskID, environmentID, relativePath, origin, branch string) error {
		verified.Add(1)
		if sessionID != "live-session" || taskID != req.TaskID || environmentID != env.ID ||
			relativePath != req.WorkspaceRelativePath || origin != "ssh://git@example.com/acme/repo.git" ||
			branch != "feature/review" {
			return fmt.Errorf("unexpected SSH identity probe arguments")
		}
		return nil
	}

	if err := exec.validateReuseEnvironmentInventory(context.Background(), req, env); err != nil {
		t.Fatalf("validateReuseEnvironmentInventory() error = %v", err)
	}
	if got := repo.taskEnvironmentRepos[env.ID][0].BranchSlug; got != "feature-review" {
		t.Fatalf("branch slug = %q, want feature-review", got)
	}
	if req.Repositories[0].BranchIdentitySlug != "feature-review" || verified.Load() != 1 {
		t.Fatalf("launch identity = %q, probes = %d; want feature-review and one probe", req.Repositories[0].BranchIdentitySlug, verified.Load())
	}
}

func TestValidateReuseEnvironmentInventoryFailsClosedForSSHCloneIdentity(t *testing.T) {
	tests := []struct {
		name       string
		probeError error
		mutate     func(*LaunchAgentRequest, *models.TaskEnvironment, *mockRepository)
		check      string
	}{
		{
			name:       "wrong path",
			probeError: errors.New("checkout path mismatch"),
			check:      "checkout path mismatch",
		},
		{
			name:       "lost SSH connection",
			probeError: errors.New("SSH connection lost"),
			check:      "SSH connection lost",
		},
		{
			name: "multiple rows",
			mutate: func(_ *LaunchAgentRequest, env *models.TaskEnvironment, repo *mockRepository) {
				second := *env.Repos[0]
				second.ID = "slot-duplicate"
				env.Repos = append(env.Repos, &second)
				repo.taskEnvironmentRepos[env.ID] = env.Repos
			},
			check: "canonical workspace repository inventory",
		},
		{
			name: "foreign environment",
			mutate: func(_ *LaunchAgentRequest, env *models.TaskEnvironment, _ *mockRepository) {
				env.TaskID = "other-task"
			},
			check: "canonical workspace repository inventory",
		},
		{
			name: "missing live session",
			mutate: func(_ *LaunchAgentRequest, _ *models.TaskEnvironment, repo *mockRepository) {
				repo.listActiveTaskSessionsByTaskIDFunc = func(context.Context, string) ([]*models.TaskSession, error) {
					return nil, nil
				}
			},
			check: "SSH clone checkout session check failed",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			exec, repo, req, env, manager := sshCloneBranchIdentityFixture(t)
			if test.mutate != nil {
				test.mutate(req, env, repo)
			}
			manager.verify = func(context.Context, string, string, string, string, string, string) error {
				return test.probeError
			}

			err := exec.validateReuseEnvironmentInventory(context.Background(), req, env)
			if !errors.Is(err, models.ErrWorkspaceReuseUnsafe) || !strings.Contains(err.Error(), test.check) {
				t.Fatalf("validateReuseEnvironmentInventory() error = %v, want fail-closed %q", err, test.check)
			}
			for _, row := range repo.taskEnvironmentRepos["env-ssh-identity"] {
				if row.BranchSlug != "main" {
					t.Fatalf("failed check changed branch slug: %+v", row)
				}
			}
		})
	}
}

func TestConcurrentSSHCloneBranchIdentityRepairConverges(t *testing.T) {
	exec, repo, reqA, envA, manager := sshCloneBranchIdentityFixture(t)
	reqB := *reqA
	reqB.SessionID = "session-b"
	reqB.Repositories = append([]RepoSpec(nil), reqA.Repositories...)
	envB := *envA

	ready := make(chan struct{})
	release := make(chan struct{})
	var probes atomic.Int32
	var releaseOnce sync.Once
	manager.verify = func(context.Context, string, string, string, string, string, string) error {
		if probes.Add(1) == 2 {
			releaseOnce.Do(func() { close(ready) })
		}
		<-release
		return nil
	}

	rowsA := cloneEnvironmentRepoRows(repo.taskEnvironmentRepos[envA.ID])
	rowsB := cloneEnvironmentRepoRows(repo.taskEnvironmentRepos[envA.ID])
	results := make(chan error, 2)
	go func() {
		_, err := exec.repairSSHCloneBranchIdentity(context.Background(), reqA, envA, &reqA.Repositories[0], rowsA)
		results <- err
	}()
	go func() {
		_, err := exec.repairSSHCloneBranchIdentity(context.Background(), &reqB, &envB, &reqB.Repositories[0], rowsB)
		results <- err
	}()

	<-ready
	close(release)
	for range 2 {
		if err := <-results; err != nil {
			t.Fatalf("concurrent repair error = %v", err)
		}
	}
	if probes.Load() != 2 || repo.taskEnvironmentRepos[envA.ID][0].BranchSlug != "feature-review" {
		t.Fatalf("converged branch = %q, probes = %d", repo.taskEnvironmentRepos[envA.ID][0].BranchSlug, probes.Load())
	}

	// A subsequent attachment sees the corrected durable identity and passes
	// ordinary inventory admission without requiring another repair.
	reqC := *reqA
	reqC.SessionID = "session-c"
	envC := *envA
	if err := exec.validateReuseEnvironmentInventory(context.Background(), &reqC, &envC); err != nil {
		t.Fatalf("validateReuseEnvironmentInventory() after concurrent repair: %v", err)
	}
}

func sshCloneBranchIdentityFixture(
	t *testing.T,
) (*Executor, *mockRepository, *LaunchAgentRequest, *models.TaskEnvironment, *sshCheckoutIdentityTestManager) {
	t.Helper()
	repo := newMockRepository()
	const taskID = "task-ssh-identity"
	const environmentID = "env-ssh-identity"
	repo.repositories["repo-ssh-identity"] = &models.Repository{
		ID: "repo-ssh-identity", RemoteURL: "ssh://git@example.com/acme/repo.git",
	}
	repo.taskEnvironmentRepos[environmentID] = []*models.TaskEnvironmentRepo{{
		ID: "slot-ssh-identity", TaskEnvironmentID: environmentID, RepositoryID: "repo-ssh-identity",
		BranchSlug: "main", WorkspaceRelativePath: "repository", Status: taskEnvironmentRepoStatusActive,
		WorktreeOrigin: models.WorktreeOriginKandev,
	}}
	repo.listActiveTaskSessionsByTaskIDFunc = func(context.Context, string) ([]*models.TaskSession, error) {
		return []*models.TaskSession{{
			ID: "live-session", TaskID: taskID, TaskEnvironmentID: environmentID,
			ExecutionRuntime: "ssh", AgentExecutionID: "live-execution",
		}}, nil
	}
	baseManager := &mockAgentManager{getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
		return "live-execution", nil
	}}
	manager := &sshCheckoutIdentityTestManager{mockAgentManager: baseManager}
	env := &models.TaskEnvironment{
		ID: environmentID, TaskID: taskID, ExecutorType: string(models.ExecutorTypeSSH),
		Status: models.TaskEnvironmentStatusReady, Repos: repo.taskEnvironmentRepos[environmentID],
	}
	req := &LaunchAgentRequest{
		TaskID: taskID, SessionID: "session-new", TaskEnvironmentID: environmentID,
		WorkspaceReuseRequired: true, ExecutorType: string(models.ExecutorTypeSSH),
		RepositoryID: "repo-ssh-identity", BaseBranch: "main", CheckoutBranch: "feature/review",
		WorkspaceRelativePath: "repository",
		Repositories: []RepoSpec{{
			RepositoryID: "repo-ssh-identity", BaseBranch: "main", CheckoutBranch: "feature/review",
			WorkspaceRelativePath: "repository", BranchIdentitySlug: "feature-review",
		}},
	}
	return newTestExecutor(t, manager, repo), repo, req, env, manager
}

func cloneEnvironmentRepoRows(rows []*models.TaskEnvironmentRepo) []*models.TaskEnvironmentRepo {
	cloned := make([]*models.TaskEnvironmentRepo, 0, len(rows))
	for _, row := range rows {
		if row == nil {
			cloned = append(cloned, nil)
			continue
		}
		copy := *row
		cloned = append(cloned, &copy)
	}
	return cloned
}
