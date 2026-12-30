package executor

import (
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestResumeKeepsTheTargetOfAForkPullRequest(t *testing.T) {
	exec := newTestExecutor(t, &mockAgentManager{}, newMockRepository())
	target := &models.ComparisonTarget{TargetBranch: "main"}
	info := &repoInfo{
		RepositoryID: "repo-1", BaseBranch: "main", ComparisonTarget: target,
		Repository: &models.Repository{
			ID: "repo-1", LocalPath: t.TempDir(), Provider: "github", ProviderOwner: "fork", ProviderName: "kandev",
		},
	}
	req := &LaunchAgentRequest{TaskID: "task-1", SessionID: "sess-1", ExecutorType: string(models.ExecutorTypeLocalDocker)}
	session := &models.TaskSession{ID: "sess-1", TaskID: "task-1", RepositoryID: "repo-1", BaseBranch: "main"}
	if _, err := exec.applyResumeRepoConfig(t.Context(), &v1.Task{ID: "task-1"}, session, req, nil, []*repoInfo{info}); err != nil {
		t.Fatal(err)
	}
	if req.ComparisonTarget != target {
		t.Fatalf("comparison target = %v, want the pull request's", req.ComparisonTarget)
	}
}
