package backendapp

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/github"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

type readyForkContributionResolver struct {
	resolution github.ContributionForkResolution
}

func (r readyForkContributionResolver) DescribeTaskGitCredentialPolicy(
	context.Context,
	string,
) (github.TaskGitCredentialPolicy, error) {
	return github.TaskGitCredentialPolicy{Mode: github.TaskGitCredentialsModeManaged}, nil
}

func (r readyForkContributionResolver) ResolveContributionForkForWorkspace(
	context.Context,
	string,
	string,
	string,
	bool,
) (github.ContributionForkResolution, error) {
	return r.resolution, nil
}

func TestCreateImproveKandevTaskUsesCanonicalIDWithReadyFork(t *testing.T) {
	harness := newBootStateTestHarness(t)
	ctx := context.Background()
	const workspaceID = "ws-improve-kandev"
	const workflowID = "wf-improve-kandev"
	templateID := "improve-kandev"
	if err := harness.taskRepo.CreateWorkspace(ctx, &taskmodels.Workspace{
		ID: workspaceID, Name: "Improve Kandev",
	}); err != nil {
		t.Fatal(err)
	}
	if err := harness.taskRepo.CreateWorkflow(ctx, &taskmodels.Workflow{
		ID: workflowID, WorkspaceID: workspaceID, Name: "Improve Kandev", WorkflowTemplateID: &templateID,
	}); err != nil {
		t.Fatal(err)
	}
	if err := harness.taskRepo.CreateRepository(ctx, &taskmodels.Repository{
		ID: "repo-kandev", WorkspaceID: workspaceID, Name: "kandev", Provider: "github",
		ProviderHost: "https://github.com", ProviderOwner: "kdlbs", ProviderName: "kandev",
		RemoteURL: "https://github.com/kdlbs/kandev.git", DefaultBranch: "main",
	}); err != nil {
		t.Fatal(err)
	}

	destination := &taskmodels.ContributionDestination{
		Version: taskmodels.ContributionDestinationVersion, Provider: taskmodels.ContributionDestinationProviderGitHub,
		SourceRepository: taskmodels.ContributionDestinationRepository{
			Host: "github.com", Path: "kdlbs/kandev", ProviderID: "100", RemoteURL: "https://github.com/kdlbs/kandev.git",
		},
		TargetRepository: taskmodels.ContributionDestinationRepository{
			Host: "github.com", Path: "alice/kandev", ProviderID: "200", RemoteURL: "https://github.com/alice/kandev.git",
		},
	}
	harness.taskSvc.SetContributionDestinationPreparer(&githubContributionDestinationPreparer{
		service: readyForkContributionResolver{resolution: github.ContributionForkResolution{
			Status: github.ContributionForkStatusReady, Repository: &github.GitHubRepository{ID: 200}, Destination: destination,
		}},
		taskSvc: harness.taskSvc,
	})

	created, err := harness.taskSvc.CreateTask(ctx, &taskservice.CreateTaskRequest{
		WorkspaceID: workspaceID,
		WorkflowID:  workflowID,
		Title:       "Improve repository identity handling",
		Repositories: []taskservice.TaskRepositoryInput{{
			RepositoryID: "repo-kandev", BaseBranch: "main",
		}},
	})
	if err != nil {
		t.Fatalf("CreateTask with ready fork: %v", err)
	}

	attachments, err := harness.taskRepo.ListTaskRepositories(ctx, created.Task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(attachments) != 1 {
		t.Fatalf("task repositories = %d, want 1", len(attachments))
	}
	repository, err := harness.taskRepo.GetRepository(ctx, attachments[0].RepositoryID)
	if err != nil {
		t.Fatal(err)
	}
	if repository.ProviderRepoID != "100" {
		t.Fatalf("task repository provider ID = %q, want canonical upstream ID 100", repository.ProviderRepoID)
	}
	got, ok, err := taskmodels.LoadContributionDestination(attachments[0].Metadata)
	if err != nil {
		t.Fatal(err)
	}
	if !ok || got.TargetRepository.ProviderID != "200" || got.SourceRepository.ProviderID != "100" {
		t.Fatalf("persisted contribution destination = %#v, present=%t", got, ok)
	}
}
