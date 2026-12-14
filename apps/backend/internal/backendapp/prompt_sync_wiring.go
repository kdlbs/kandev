package backendapp

import (
	"context"
	"errors"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/github"
	"github.com/kdlbs/kandev/apps/backend/internal/gitlab"
	promptservice "github.com/kdlbs/kandev/apps/backend/internal/prompts/service"
	"github.com/kdlbs/kandev/apps/backend/internal/promptsync"
	"github.com/kdlbs/kandev/apps/backend/internal/reposync"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
	workflowrepository "github.com/kdlbs/kandev/apps/backend/internal/workflow/repository"
)

// initPromptSyncServiceRequired wires the install-wide prompt sync service.
// Either provider may be nil; a configuration for it fails at sync time.
func initPromptSyncServiceRequired(
	dbPool *db.Pool, githubSvc *github.Service, gitlabSvc *gitlab.Service,
	promptSvc *promptservice.Service, repos *Repositories, taskSvc *taskservice.Service, log *logger.Logger,
) (*promptsync.Service, func() error, error) {
	var githubClients reposync.GitHubClientProvider
	if githubSvc != nil {
		githubClients = githubSvc
	}
	var gitlabClients reposync.GitLabClientProvider
	if gitlabSvc != nil {
		gitlabClients = gitlabSvc
	}
	svc, cleanup, err := promptsync.Provide(
		dbPool.Writer(), dbPool.Reader(), githubClients, gitlabClients,
		promptSvc, promptReferenceSource{repo: repos.Workflow}, log,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("prompt-sync store: %w", err)
	}
	svc.SetWorkspaceAuthorizer(taskSvc.AuthorizeWorkspaceAccess)
	svc.SetWorkspaceExists(func(ctx context.Context, workspaceID string) (bool, error) {
		_, err := repos.Task.GetWorkspace(ctx, workspaceID)
		if errors.Is(err, repoerrors.ErrWorkspaceNotFound) {
			return false, nil
		}
		return err == nil, err
	})
	return svc, cleanup, nil
}

// promptReferenceSource adapts workflow and step prompts for prompt sync's
// deletion guard.
type promptReferenceSource struct {
	repo *workflowrepository.Repository
}

func (s promptReferenceSource) ListPromptReferenceTexts(ctx context.Context) ([]promptservice.PromptReferenceText, error) {
	if s.repo == nil {
		return nil, nil
	}
	texts, err := s.repo.ListPromptReferenceTexts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]promptservice.PromptReferenceText, len(texts))
	for i, text := range texts {
		out[i] = promptservice.PromptReferenceText{Owner: text.WorkflowID, Text: text.Text}
	}
	return out, nil
}
