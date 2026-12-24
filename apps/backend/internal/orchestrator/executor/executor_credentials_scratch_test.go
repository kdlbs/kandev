package executor

import (
	"testing"

	"github.com/kandev/kandev/internal/gitcredentials"
	"github.com/kandev/kandev/internal/task/models"
)

func TestScratchGitHubCLILaunchUsesResolvedExecutorAssignment(t *testing.T) {
	repo := newMockRepository()
	repo.sessions["session"] = &models.TaskSession{
		ID: "session", TaskID: "task", ExecutorID: "previous-executor", State: models.TaskSessionStateStarting,
	}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	issuer := &fakeGitHubCredentialLeaseIssuer{lease: gitcredentials.Lease{Token: "opaque"}}
	exec.SetGitHubCredentialBroker(issuer, "https://example.org/resolve")
	exec.SetTaskGitCredentialPolicyResolver(fakeTaskGitCredentialPolicyResolver{policy: TaskGitCredentialPolicy{
		Mode: "managed", WorkspaceMethod: "gh_cli", WorkspaceActor: "personal", WorkspaceHost: "https://github.com", Generation: 2,
	}})
	req := &LaunchAgentRequest{
		TaskID: "task", SessionID: "session", WorkspaceID: "workspace",
		ExecutorType: string(models.ExecutorTypeWorktree), scratchCLIExecutorID: "selected-executor",
	}

	if err := exec.configureGitCredentialBrokerForRepositories(t.Context(), req, nil); err != nil {
		t.Fatal(err)
	}
	if issuer.request.ExecutorID != "selected-executor" {
		t.Fatalf("scratch lease executor = %q, want selected-executor", issuer.request.ExecutorID)
	}
	if got := repo.sessions["session"].ExecutorID; got != "selected-executor" {
		t.Fatalf("persisted session executor = %q, want selected-executor", got)
	}
}

func TestScratchGitHubCLIResumeUsesResolvedExecutorAssignment(t *testing.T) {
	repo := newMockRepository()
	repo.sessions["session"] = &models.TaskSession{
		ID: "session", TaskID: "task", ExecutorID: "previous-executor", State: models.TaskSessionStateStarting,
	}
	session := &models.TaskSession{
		ID: "session", TaskID: "task", ExecutorID: "selected-executor", State: models.TaskSessionStateStarting,
	}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	issuer := &fakeGitHubCredentialLeaseIssuer{lease: gitcredentials.Lease{Token: "opaque"}}
	exec.SetGitHubCredentialBroker(issuer, "https://example.org/resolve")
	exec.SetTaskGitCredentialPolicyResolver(fakeTaskGitCredentialPolicyResolver{policy: TaskGitCredentialPolicy{
		Mode: "managed", WorkspaceMethod: "gh_cli", WorkspaceActor: "personal", WorkspaceHost: "https://github.com", Generation: 2,
	}})
	req := &LaunchAgentRequest{
		TaskID: "task", SessionID: "session", WorkspaceID: "workspace",
		ExecutorType: string(models.ExecutorTypeWorktree),
	}

	if err := exec.configureResumeGitHubCredentialsWithProfileEnvAndBridge(
		t.Context(), req, session, nil, nil, nil, true,
	); err != nil {
		t.Fatal(err)
	}
	if issuer.request.ExecutorID != "selected-executor" {
		t.Fatalf("scratch lease executor = %q, want selected-executor", issuer.request.ExecutorID)
	}
	if got := repo.sessions["session"].ExecutorID; got != "selected-executor" {
		t.Fatalf("persisted session executor = %q, want selected-executor", got)
	}
}
