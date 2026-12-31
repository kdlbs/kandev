package backendapp

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/kandev/kandev/internal/auth/authn"
	commonlogger "github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/gitlab"
	mcp "github.com/kandev/kandev/internal/mcp/handlers"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"go.uber.org/zap"
)

// taskChangeLinkCoordinator is the provider-neutral MCP seam. It keeps task
// reach checks and repository identity resolution at the host boundary, then
// delegates persistence and provider reads to the established services.
type taskChangeLinkCoordinator struct {
	tasks              *taskservice.Service
	github             githubChangeLinkProvider
	gitlab             gitlabChangeLinkProvider
	logger             *commonlogger.Logger
	singleUserIdentity func() (authn.Identity, bool)
}

func (c taskChangeLinkCoordinator) ManageTaskChangeRequest(
	ctx context.Context, req mcp.TaskChangeLinkRequest,
) (mcp.TaskChangeLinkMutationResult, error) {
	switch req.Operation {
	case "", "link":
		if req.AssociationMode == mcp.TaskChangeAssociationModeObservation {
			return c.observeTaskChangeRequest(ctx, req)
		}
		return c.simpleMutation(ctx, req, c.LinkTaskChange)
	case "unlink":
		return c.simpleMutation(ctx, req, c.UnlinkTaskChange)
	case "replace":
		return c.replaceTaskChangeResult(ctx, req)
	default:
		return c.taskChangeMutationFailure(req.TaskID, fmt.Errorf("unsupported task change operation %q", req.Operation))
	}
}

func (c taskChangeLinkCoordinator) simpleMutation(
	ctx context.Context,
	req mcp.TaskChangeLinkRequest,
	apply func(context.Context, mcp.TaskChangeLinkRequest) ([]mcp.TaskChangeLink, error),
) (mcp.TaskChangeLinkMutationResult, error) {
	links, err := apply(ctx, req)
	if err != nil {
		return c.taskChangeMutationFailure(req.TaskID, err)
	}
	return mcp.TaskChangeLinkMutationResult{TaskID: req.TaskID, Links: links, StateKnown: true}, nil
}

const (
	taskChangeMutationOperationError = "task change request operation failed"
	taskChangeMutationRollbackError  = "task change request rollback could not be completed"
	taskChangeMutationReadbackError  = "task change request state readback failed"
)

func (c taskChangeLinkCoordinator) taskChangeMutationFailure(taskID string, err error) (mcp.TaskChangeLinkMutationResult, error) {
	c.logMutationError(taskID, "operation", err)
	return mcp.TaskChangeLinkMutationResult{
		TaskID: taskID, OperationError: taskChangeMutationOperationError, StateKnown: false,
	}, err
}

func (c taskChangeLinkCoordinator) logMutationError(taskID, stage string, err error) {
	if c.logger == nil || err == nil {
		return
	}
	c.logger.Error("task change request mutation failed",
		zap.String("task_id", taskID), zap.String("stage", stage), zap.Error(err))
}

const (
	taskChangeProviderGitHub = "github"
	taskChangeProviderGitLab = "gitlab"
)

type githubChangeLinkProvider interface {
	AssociateExistingPRByURLForWorkspace(context.Context, string, string, string, string, string) (*github.TaskPR, error)
	DetachTaskPR(context.Context, string, string) (*github.TaskPR, error)
	ListTaskPRs(context.Context, []string) (map[string][]*github.TaskPR, error)
}

type githubObservationLinkProvider interface {
	RegisterExistingPRByURLForWorkspace(context.Context, string, string, string, string, string) (*github.TaskPR, error)
}

type githubExistingPRRepositoryProvider interface {
	ExistingTaskPRRepositoryID(context.Context, string, []string, int) (string, error)
}

type githubDetailedObservationLinkProvider interface {
	RegisterObservationPRByURLForWorkspace(
		context.Context, string, string, string, string, string, github.ObservationTargetVerifier,
	) (*github.TaskPR, bool, error)
}

type gitlabChangeLinkProvider interface {
	AssociateExistingMRByURL(context.Context, string, string, string, string) (*gitlab.TaskMR, error)
	ListTaskMRsByTask(context.Context, string) ([]*gitlab.TaskMR, error)
	UnlinkTaskMR(context.Context, string, string) error
}

func (c taskChangeLinkCoordinator) LinkTaskChange(ctx context.Context, req mcp.TaskChangeLinkRequest) ([]mcp.TaskChangeLink, error) {
	if req.AssociationMode == mcp.TaskChangeAssociationModeObservation {
		result, err := c.observeTaskChangeRequest(ctx, req)
		if err != nil {
			return nil, err
		}
		if result.Outcome == mcp.TaskChangeLinkOutcomeLinked ||
			result.Outcome == mcp.TaskChangeLinkOutcomeAlreadyLinked {
			return result.Links, nil
		}
		return result.Links, fmt.Errorf("task change observation outcome: %s", result.Outcome)
	}
	if err := c.link(ctx, req.TaskID, req.Link); err != nil {
		return nil, err
	}
	return c.list(ctx, req.TaskID)
}

type observationRegistrationRequest struct {
	task       *models.Task
	repository *models.Repository
	identity   github.GitHubPullRequestURLIdentity
	caller     authn.Identity
}

func (c taskChangeLinkCoordinator) observeTaskChangeRequest(
	ctx context.Context, req mcp.TaskChangeLinkRequest,
) (mcp.TaskChangeLinkMutationResult, error) {
	result := mcp.TaskChangeLinkMutationResult{
		TaskID: req.TaskID, Links: []mcp.TaskChangeLink{}, StateKnown: false,
	}
	if req.Operation != "" && req.Operation != "link" {
		return result, fmt.Errorf("observation mode is only valid for link")
	}
	if req.Link != (mcp.TaskChangeLink{}) || strings.TrimSpace(req.URL) == "" {
		return c.taskChangeMutationFailure(req.TaskID, fmt.Errorf("invalid observation link request"))
	}
	outcome := mcp.TaskChangeLinkOutcomeUnavailable
	defer func() { c.logObservationOutcome(req.TaskID, outcome) }()
	resolved, ok := c.resolveObservationRequest(ctx, req)
	if !ok {
		result.Outcome = outcome
		result.StateKnown = c.fillObservationLinks(ctx, req.TaskID, &result)
		return result, nil
	}
	row, created, err := c.registerObservation(
		ctx, resolved.task, resolved.repository, resolved.identity, resolved.caller, c.verifyObservationTarget,
	)
	if err != nil {
		result, outcome = c.observationRegistrationFailure(ctx, req.TaskID, err, result, outcome)
		return result, nil
	}
	if row == nil {
		result.Outcome = outcome
		result.StateKnown = c.fillObservationLinks(ctx, req.TaskID, &result)
		return result, nil
	}
	if created {
		outcome = mcp.TaskChangeLinkOutcomeLinked
	} else {
		outcome = mcp.TaskChangeLinkOutcomeAlreadyLinked
	}
	result.Outcome = outcome
	result.StateKnown = c.fillObservationLinks(ctx, req.TaskID, &result)
	return result, nil
}

func (c taskChangeLinkCoordinator) resolveObservationRequest(
	ctx context.Context, req mcp.TaskChangeLinkRequest,
) (observationRegistrationRequest, bool) {
	var zero observationRegistrationRequest
	if c.tasks == nil || c.github == nil {
		return zero, false
	}
	task, err := c.tasks.GetTask(ctx, req.TaskID)
	if err != nil || task == nil || strings.TrimSpace(task.WorkspaceID) == "" {
		return zero, false
	}
	identity, err := github.ParseGitHubPullRequestURLIdentity(req.URL)
	if err != nil {
		return zero, false
	}
	repository, err := c.resolveObservationRepository(ctx, task, identity)
	if err != nil {
		return zero, false
	}
	caller, ok := c.githubCallerIdentity(ctx)
	if !ok {
		return zero, false
	}
	return observationRegistrationRequest{
		task: task, repository: repository, identity: identity, caller: caller,
	}, true
}

func (c taskChangeLinkCoordinator) observationRegistrationFailure(
	ctx context.Context, taskID string, registerErr error,
	result mcp.TaskChangeLinkMutationResult, outcome string,
) (mcp.TaskChangeLinkMutationResult, string) {
	switch {
	case errors.Is(registerErr, github.ErrTaskPRObservationSuppressed):
		outcome = mcp.TaskChangeLinkOutcomeSuppressed
	case errors.Is(registerErr, github.ErrTaskPRObservationUnavailable):
		outcome = mcp.TaskChangeLinkOutcomeUnavailable
	default:
		result.StateKnown = false
		result.OperationError = taskChangeMutationOperationError
	}
	result.Outcome = outcome
	if outcome != mcp.TaskChangeLinkOutcomeUnavailable ||
		errors.Is(registerErr, github.ErrTaskPRObservationUnavailable) {
		result.StateKnown = c.fillObservationLinks(ctx, taskID, &result)
	}
	return result, outcome
}

func (c taskChangeLinkCoordinator) logObservationOutcome(taskID, outcome string) {
	if c.logger == nil {
		return
	}
	c.logger.Info("task change observation completed",
		zap.String("task_id", taskID), zap.String("outcome", outcome))
}

func (c taskChangeLinkCoordinator) fillObservationLinks(
	ctx context.Context, taskID string, result *mcp.TaskChangeLinkMutationResult,
) bool {
	links, err := c.list(ctx, taskID)
	if err != nil {
		result.Links = []mcp.TaskChangeLink{}
		return false
	}
	result.Links = links
	return true
}

func (c taskChangeLinkCoordinator) githubCallerIdentity(ctx context.Context) (authn.Identity, bool) {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok && c.singleUserIdentity != nil {
		identity, ok = c.singleUserIdentity()
	}
	if !ok || strings.TrimSpace(identity.UserID) == "" {
		return authn.Identity{}, false
	}
	return identity, true
}

func (c taskChangeLinkCoordinator) resolveObservationRepository(
	ctx context.Context, task *models.Task, identity github.GitHubPullRequestURLIdentity,
) (*models.Repository, error) {
	repositories, err := c.tasks.ListRepositories(ctx, task.WorkspaceID)
	if err != nil {
		return nil, github.ErrTaskPRObservationUnavailable
	}
	matches := observationRepositoriesForIdentity(repositories, identity)
	if len(matches) == 0 {
		return nil, github.ErrTaskPRObservationUnavailable
	}
	attachments, err := c.tasks.ListTaskRepositories(ctx, task.ID)
	if err != nil {
		return nil, github.ErrTaskPRObservationUnavailable
	}
	ids := make([]string, 0, len(matches))
	for _, match := range matches {
		ids = append(ids, match.ID)
	}
	if provider, ok := c.github.(githubExistingPRRepositoryProvider); ok {
		existingID, err := provider.ExistingTaskPRRepositoryID(ctx, task.ID, ids, identity.Number)
		if err != nil {
			return nil, github.ErrTaskPRObservationUnavailable
		}
		for _, match := range matches {
			if existingID != "" && match.ID == existingID {
				return match, nil
			}
		}
	}
	return selectObservationRepository(attachments, matches), nil
}

// selectObservationRepository picks one of several workspace entries for the
// same GitHub repository when the task holds no association for the pull
// request yet. Branch discovery keys associations by the attached repository,
// so preferring it keeps one association per pull request. The oldest entry is
// the stable choice when none is attached. matches must not be empty.
func selectObservationRepository(attachments []*models.TaskRepository, matches []*models.Repository) *models.Repository {
	for _, attached := range attachments {
		for _, match := range matches {
			if attached.RepositoryID == match.ID {
				return match
			}
		}
	}
	return slices.MinFunc(matches, func(a, b *models.Repository) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
}

func observationRepositoriesForIdentity(
	repositories []*models.Repository, identity github.GitHubPullRequestURLIdentity,
) []*models.Repository {
	matches := make([]*models.Repository, 0, 1)
	for _, repository := range repositories {
		if repository != nil && github.RepositoryMatchesGitHubPullRequest(repository, identity) {
			matches = append(matches, repository)
		}
	}
	return matches
}

func (c taskChangeLinkCoordinator) verifyObservationTarget(
	ctx context.Context, workspaceID, taskID, repositoryID string,
	identity github.GitHubPullRequestURLIdentity,
) error {
	task, err := c.tasks.GetTask(ctx, taskID)
	if err != nil || task == nil || task.WorkspaceID != workspaceID {
		return github.ErrTaskPRObservationUnavailable
	}
	repositories, err := c.tasks.ListRepositories(ctx, workspaceID)
	if err != nil {
		return github.ErrTaskPRObservationUnavailable
	}
	for _, match := range observationRepositoriesForIdentity(repositories, identity) {
		if match.ID == repositoryID {
			return nil
		}
	}
	return github.ErrTaskPRObservationUnavailable
}

func (c taskChangeLinkCoordinator) registerObservation(
	ctx context.Context,
	task *models.Task,
	repository *models.Repository,
	identity github.GitHubPullRequestURLIdentity,
	caller authn.Identity,
	verifier github.ObservationTargetVerifier,
) (*github.TaskPR, bool, error) {
	if detailed, ok := c.github.(githubDetailedObservationLinkProvider); ok {
		return detailed.RegisterObservationPRByURLForWorkspace(
			ctx, task.WorkspaceID, caller.UserID, task.ID, repository.ID, identity.URL, verifier,
		)
	}
	provider, ok := c.github.(githubObservationLinkProvider)
	if !ok {
		return nil, false, github.ErrTaskPRObservationUnavailable
	}
	priorLinks, _ := c.githubLinks(ctx, task.ID)
	previous := false
	for _, pr := range priorLinks {
		if pr != nil && pr.RepositoryID == repository.ID && pr.PRNumber == identity.Number {
			previous = true
			break
		}
	}
	row, err := provider.RegisterExistingPRByURLForWorkspace(
		ctx, task.WorkspaceID, caller.UserID, task.ID, repository.ID, identity.URL,
	)
	if err != nil {
		return row, false, err
	}
	return row, !previous, nil
}

func (c taskChangeLinkCoordinator) UnlinkTaskChange(ctx context.Context, req mcp.TaskChangeLinkRequest) ([]mcp.TaskChangeLink, error) {
	ctx, release, err := c.holdTask(ctx, req.TaskID)
	if err != nil {
		return nil, err
	}
	defer release()
	if err := c.unlink(ctx, req.TaskID, req.Link); err != nil {
		return nil, err
	}
	return c.list(ctx, req.TaskID)
}

// holdTask keeps the task in its workspace while its associations are changed
// one after another. Each is found by its repository, which a move replaces.
func (c taskChangeLinkCoordinator) holdTask(ctx context.Context, taskID string) (context.Context, func(), error) {
	task, _, err := c.taskRepository(ctx, taskID, "")
	if err != nil {
		return nil, nil, err
	}
	return c.tasks.ReserveTaskPlacement(ctx, task.ID, task.WorkspaceID)
}

func (c taskChangeLinkCoordinator) ReplaceTaskChange(ctx context.Context, req mcp.TaskChangeLinkRequest) ([]mcp.TaskChangeLink, error) {
	result, err := c.replaceTaskChangeResult(ctx, req)
	return result.Links, err
}

func (c taskChangeLinkCoordinator) replaceTaskChangeResult(
	ctx context.Context, req mcp.TaskChangeLinkRequest,
) (mcp.TaskChangeLinkMutationResult, error) {
	result := mcp.TaskChangeLinkMutationResult{TaskID: req.TaskID}
	if req.Old == nil {
		return c.taskChangeMutationFailure(req.TaskID, fmt.Errorf("current task change identity is required"))
	}
	// Replacing an association with the exact same identity is already the
	// requested final state. Do not detach it after the idempotent link.
	if req.Link == *req.Old {
		links, err := c.list(ctx, req.TaskID)
		if err != nil {
			return c.taskChangeMutationFailure(req.TaskID, err)
		}
		result.Links, result.StateKnown = links, true
		return result, nil
	}
	if req.Link.Provider != req.Old.Provider {
		return c.taskChangeMutationFailure(req.TaskID, fmt.Errorf("cross-provider task change replacement is not supported"))
	}
	ctx, release, err := c.holdTask(ctx, req.TaskID)
	if err != nil {
		return c.taskChangeMutationFailure(req.TaskID, err)
	}
	defer release()
	before, err := c.list(ctx, req.TaskID)
	if err != nil {
		return c.taskChangeMutationFailure(req.TaskID, err)
	}
	result.Links, result.StateKnown = before, true
	newAlreadyLinked := taskChangeLinksContain(before, req.Link)
	// Resolve and persist the incoming association first. A failed provider
	// fetch therefore leaves the current association untouched.
	if err := c.link(ctx, req.TaskID, req.Link); err != nil {
		c.logMutationError(req.TaskID, "link replacement", err)
		result.OperationError = taskChangeMutationOperationError
		return result, err
	}
	if err := c.unlink(ctx, req.TaskID, *req.Old); err != nil {
		if newAlreadyLinked {
			return c.readReplacementFailureState(ctx, result, err)
		}
		return c.rollbackReplacementResult(ctx, req, result, err)
	}
	links, listErr := c.list(ctx, req.TaskID)
	if listErr != nil {
		c.logMutationError(req.TaskID, "replacement readback", listErr)
		result.OperationError = taskChangeMutationReadbackError
		result.StateKnown = false
		result.Links = nil
		return result, listErr
	}
	result.Links, result.StateKnown = links, true
	return result, nil
}

func (c taskChangeLinkCoordinator) readReplacementFailureState(
	ctx context.Context, result mcp.TaskChangeLinkMutationResult, operationErr error,
) (mcp.TaskChangeLinkMutationResult, error) {
	links, stateErr := c.list(ctx, result.TaskID)
	c.logMutationError(result.TaskID, "replacement operation", operationErr)
	result.OperationError = taskChangeMutationOperationError
	if stateErr != nil {
		c.logMutationError(result.TaskID, "replacement readback", stateErr)
		result.StateKnown = false
		result.Links = nil
		return result, errors.Join(operationErr, fmt.Errorf("active task change links unavailable after failed replacement: %w", stateErr))
	}
	result.Links, result.StateKnown = links, true
	return result, operationErr
}

func (c taskChangeLinkCoordinator) rollbackReplacementResult(
	ctx context.Context,
	req mcp.TaskChangeLinkRequest,
	result mcp.TaskChangeLinkMutationResult,
	operationErr error,
) (mcp.TaskChangeLinkMutationResult, error) {
	rollbackErr := c.unlink(ctx, req.TaskID, req.Link)
	c.logMutationError(req.TaskID, "replacement operation", operationErr)
	result.OperationError = taskChangeMutationOperationError
	if rollbackErr == nil {
		links, stateErr := c.list(ctx, req.TaskID)
		if stateErr != nil {
			c.logMutationError(req.TaskID, "rollback readback", stateErr)
			result.OperationError = taskChangeMutationReadbackError
			result.StateKnown = false
			result.Links = nil
			return result, errors.Join(operationErr, fmt.Errorf("active task change links unavailable after rollback: %w", stateErr))
		}
		result.Links, result.StateKnown = links, true
		return result, operationErr
	}
	c.logMutationError(req.TaskID, "replacement rollback", rollbackErr)
	result.RollbackError = taskChangeMutationRollbackError
	activeLinks, stateErr := c.list(ctx, req.TaskID)
	if stateErr != nil {
		c.logMutationError(req.TaskID, "rollback readback", stateErr)
		result.StateKnown = false
		result.Links = nil
		return result, errors.Join(
			operationErr,
			fmt.Errorf("rollback new task change link: %w", rollbackErr),
			fmt.Errorf("active task change links unavailable after failed replacement: %w", stateErr),
		)
	}
	result.Links, result.StateKnown = activeLinks, true
	return result, errors.Join(
		operationErr,
		fmt.Errorf("rollback new task change link: %w", rollbackErr),
		fmt.Errorf("active task change links after failed replacement: %v", activeLinks),
	)
}

func taskChangeLinksContain(links []mcp.TaskChangeLink, target mcp.TaskChangeLink) bool {
	for _, link := range links {
		if link.Provider == target.Provider && link.RepositoryID == target.RepositoryID && link.Number == target.Number {
			return true
		}
	}
	return false
}

func (c taskChangeLinkCoordinator) link(ctx context.Context, taskID string, link mcp.TaskChangeLink) error {
	task, repo, err := c.taskRepository(ctx, taskID, link.RepositoryID)
	if err != nil {
		return err
	}
	switch link.Provider {
	case taskChangeProviderGitHub:
		if c.github == nil {
			return fmt.Errorf("GitHub PR links are not available")
		}
		url, err := githubChangeURL(repo.ProviderHost, repo.ProviderOwner, repo.ProviderName, link.Number)
		if err != nil {
			return err
		}
		identity, ok := authn.IdentityFromContext(ctx)
		if !ok && c.singleUserIdentity != nil {
			identity, ok = c.singleUserIdentity()
		}
		if !ok || strings.TrimSpace(identity.UserID) == "" {
			return fmt.Errorf("authenticated user identity is required for GitHub PR links")
		}
		_, err = c.github.AssociateExistingPRByURLForWorkspace(ctx, task.WorkspaceID, identity.UserID, task.ID, repo.ID, url)
		return err
	case taskChangeProviderGitLab:
		if c.gitlab == nil {
			return fmt.Errorf("GitLab MR links are not available")
		}
		url, err := gitlabChangeURL(repo.ProviderHost, repo.ProviderOwner, repo.ProviderName, link.Number)
		if err != nil {
			return err
		}
		_, err = c.gitlab.AssociateExistingMRByURL(ctx, task.WorkspaceID, task.ID, repo.ID, url)
		return err
	default:
		return fmt.Errorf("unsupported provider %q", link.Provider)
	}
}

func (c taskChangeLinkCoordinator) unlink(ctx context.Context, taskID string, link mcp.TaskChangeLink) error {
	task, _, err := c.taskRepository(ctx, taskID, "")
	if err != nil {
		return err
	}
	switch link.Provider {
	case taskChangeProviderGitHub:
		if c.github == nil {
			return fmt.Errorf("GitHub PR links are not available")
		}
		prs, err := c.githubLinks(ctx, task.ID)
		if err != nil {
			return err
		}
		for _, pr := range prs {
			if pr.RepositoryID == link.RepositoryID && pr.PRNumber == link.Number {
				_, err = c.github.DetachTaskPR(ctx, task.WorkspaceID, pr.ID)
				return err
			}
		}
		return nil
	case taskChangeProviderGitLab:
		if c.gitlab == nil {
			return fmt.Errorf("GitLab MR links are not available")
		}
		mrs, err := c.gitlab.ListTaskMRsByTask(ctx, task.ID)
		if err != nil {
			return err
		}
		identityResolver := gitlabTaskChangeRequestAdapter{tasks: c.tasks}
		targetRepositoryID := strings.TrimSpace(link.RepositoryID)
		// A persisted canonical identity is sufficient to identify the exact
		// association, even when its repository was later removed from the task.
		// Scan these rows before resolving legacy rows so an unrelated legacy MR
		// with the same IID cannot prevent cleanup of the requested association.
		for _, mr := range mrs {
			if mr == nil || mr.MRIID != link.Number {
				continue
			}
			if strings.TrimSpace(mr.RepositoryID) == targetRepositoryID {
				return c.gitlab.UnlinkTaskMR(ctx, task.WorkspaceID, mr.ID)
			}
		}
		for _, mr := range mrs {
			if mr == nil || mr.MRIID != link.Number || strings.TrimSpace(mr.RepositoryID) != "" {
				continue
			}
			repositoryID, identityStatus, resolveErr := identityResolver.resolveGitLabRepositoryIdentityWithError(ctx, task, mr)
			if resolveErr != nil {
				return fmt.Errorf("GitLab MR identity lookup failed: %w", resolveErr)
			}
			if identityStatus == mcp.TaskChangeRequestIdentityAmbiguous {
				candidates := identityResolver.gitLabRepositoryCandidates(ctx, task, mr)
				if _, matchesTarget := candidates[targetRepositoryID]; matchesTarget {
					return fmt.Errorf("GitLab MR identity is ambiguous")
				}
			}
			if identityStatus == mcp.TaskChangeRequestIdentityResolved && repositoryID == targetRepositoryID {
				return c.gitlab.UnlinkTaskMR(ctx, task.WorkspaceID, mr.ID)
			}
		}
		return nil
	default:
		return fmt.Errorf("unsupported provider %q", link.Provider)
	}
}

func (c taskChangeLinkCoordinator) list(ctx context.Context, taskID string) ([]mcp.TaskChangeLink, error) {
	task, _, err := c.taskRepository(ctx, taskID, "")
	if err != nil {
		return nil, err
	}
	links := []mcp.TaskChangeLink{}
	if c.github != nil {
		prs, err := c.githubLinks(ctx, taskID)
		if err != nil {
			return nil, err
		}
		for _, pr := range prs {
			links = append(links, mcp.TaskChangeLink{Provider: taskChangeProviderGitHub, RepositoryID: pr.RepositoryID, Number: pr.PRNumber})
		}
	}
	if c.gitlab != nil {
		mrs, err := c.gitlab.ListTaskMRsByTask(ctx, taskID)
		if err != nil {
			return nil, err
		}
		identityResolver := gitlabTaskChangeRequestAdapter{tasks: c.tasks}
		for _, mr := range mrs {
			if mr == nil {
				continue
			}
			repositoryID := strings.TrimSpace(mr.RepositoryID)
			if repositoryID == "" {
				resolvedID, identityStatus := identityResolver.resolveGitLabRepositoryIdentity(ctx, task, mr)
				if identityStatus == mcp.TaskChangeRequestIdentityResolved {
					repositoryID = resolvedID
				}
			}
			links = append(links, mcp.TaskChangeLink{Provider: taskChangeProviderGitLab, RepositoryID: repositoryID, Number: mr.MRIID})
		}
	}
	return links, nil
}

func (c taskChangeLinkCoordinator) githubLinks(ctx context.Context, taskID string) ([]*github.TaskPR, error) {
	byTask, err := c.github.ListTaskPRs(ctx, []string{taskID})
	if err != nil {
		return nil, err
	}
	return byTask[taskID], nil
}

func (c taskChangeLinkCoordinator) taskRepository(ctx context.Context, taskID, repositoryID string) (*models.Task, *models.Repository, error) {
	if c.tasks == nil {
		return nil, nil, fmt.Errorf("task service is not available")
	}
	task, err := c.tasks.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return nil, nil, fmt.Errorf("task not found")
	}
	if repositoryID == "" {
		return task, nil, nil
	}
	for _, taskRepo := range task.Repositories {
		if taskRepo.RepositoryID != repositoryID {
			continue
		}
		repo, getErr := c.tasks.GetRepository(ctx, repositoryID)
		if getErr != nil || repo == nil || repo.WorkspaceID != task.WorkspaceID {
			return nil, nil, fmt.Errorf("repository not found for task")
		}
		return task, repo, nil
	}
	return nil, nil, mcp.ErrTaskChangeRepositoryNotAttached
}

func githubChangeURL(host, owner, name string, number int) (string, error) {
	normalizedHost, err := normalizedGitHubHost(host)
	if err != nil {
		return "", err
	}
	owner = strings.TrimSpace(owner)
	name = strings.TrimSpace(name)
	if owner == "" || name == "" {
		return "", fmt.Errorf("repository has no canonical GitHub identity")
	}
	return fmt.Sprintf("https://%s/%s/%s/pull/%d", normalizedHost, owner, name, number), nil
}

func normalizedGitHubHost(host string) (string, error) {
	rawHost := strings.TrimSpace(host)
	if rawHost == "" {
		return "", fmt.Errorf("repository has no canonical GitHub host")
	}
	if !strings.Contains(rawHost, "://") {
		rawHost = "https://" + rawHost
	}
	parsed, err := url.Parse(rawHost)
	if err != nil || parsed.User != nil || parsed.Host == "" || parsed.Path != "" && parsed.Path != "/" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("repository has invalid GitHub host")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.Port() != "" {
		return "", fmt.Errorf("repository has invalid GitHub host")
	}
	normalizedHost := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if normalizedHost != "github.com" && !strings.HasSuffix(normalizedHost, ".github.com") {
		return "", fmt.Errorf("repository is not a GitHub repository")
	}
	return normalizedHost, nil
}

func gitlabChangeURL(host, owner, name string, number int) (string, error) {
	host = strings.TrimRight(strings.TrimSpace(host), "/")
	if host == "" || strings.TrimSpace(owner) == "" || strings.TrimSpace(name) == "" {
		return "", fmt.Errorf("repository has no canonical GitLab identity")
	}
	if !strings.HasPrefix(host, "https://") && !strings.HasPrefix(host, "http://") {
		return "", fmt.Errorf("repository has invalid GitLab host")
	}
	return fmt.Sprintf("%s/%s/%s/-/merge_requests/%d", host, owner, name, number), nil
}
