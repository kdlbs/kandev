package github

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/common/githubhost"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

const maxSafeJSONInteger = int64(1<<53 - 1)

var (
	// ErrTaskPRObservationUnavailable hides whether an inaccessible,
	// unresolved, or ambiguous observation target exists.
	ErrTaskPRObservationUnavailable = errors.New("GitHub pull request is unavailable")
	// ErrTaskPRObservationSuppressed reports a detached tombstone that an
	// observation write must not resurrect.
	ErrTaskPRObservationSuppressed = errors.New("GitHub pull request association is suppressed")
)

// GitHubPullRequestURLIdentity is the canonical identity and canonical URL
// parsed from a GitHub pull request URL.
type GitHubPullRequestURLIdentity struct {
	Host                 string
	Owner                string
	Repo                 string
	Number               int
	URL                  string
	ProviderRepositoryID string
}

// ParseGitHubPullRequestURLIdentity strictly parses a full HTTPS GitHub pull
// request URL for chat/registration identity. Manual link parsing retains its
// wider legacy acceptance rules.
var errInvalidGitHubPullRequestURL = errors.New("invalid GitHub pull request URL")

func ParseGitHubPullRequestURLIdentity(raw string) (GitHubPullRequestURLIdentity, error) {
	if raw == "" || strings.TrimSpace(raw) != raw {
		return GitHubPullRequestURLIdentity{}, errInvalidGitHubPullRequestURL
	}
	parsed, host, err := parseGitHubPullRequestURL(raw)
	if err != nil {
		return GitHubPullRequestURLIdentity{}, err
	}
	parts, number, err := parseGitHubPullRequestPath(parsed)
	if err != nil {
		return GitHubPullRequestURLIdentity{}, err
	}
	return GitHubPullRequestURLIdentity{
		Host: host.String(), Owner: parts[0], Repo: parts[1], Number: number,
		URL: fmt.Sprintf("https://%s/%s/%s/pull/%d", host.String(), parts[0], parts[1], number),
	}, nil
}

func parseGitHubPullRequestURL(raw string) (*url.URL, githubhost.Host, error) {
	var zero githubhost.Host
	parsed, err := url.Parse(raw)
	if err != nil || parsed == nil {
		return nil, zero, errInvalidGitHubPullRequestURL
	}
	if !strings.EqualFold(parsed.Scheme, "https") || parsed.User != nil ||
		parsed.Opaque != "" || parsed.Host == "" {
		return nil, zero, errInvalidGitHubPullRequestURL
	}
	host, err := githubhost.Parse(parsed.Scheme + "://" + parsed.Host)
	if err != nil {
		return nil, zero, errInvalidGitHubPullRequestURL
	}
	escapedPath := parsed.EscapedPath()
	if escapedPath == "" || strings.Contains(escapedPath, "%") || !safeGitHubPath(escapedPath) {
		return nil, zero, errInvalidGitHubPullRequestURL
	}
	return parsed, host, nil
}

func parseGitHubPullRequestPath(parsed *url.URL) ([]string, int, error) {
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 4 || parts[2] != "pull" || !validGitHubPathPart(parts[0]) ||
		!validGitHubPathPart(parts[1]) {
		return nil, 0, errInvalidGitHubPullRequestURL
	}
	number, err := strconv.ParseInt(parts[3], 10, 64)
	if err != nil || number <= 0 || number > maxSafeJSONInteger {
		return nil, 0, errInvalidGitHubPullRequestURL
	}
	for _, suffix := range parts[4:] {
		if suffix == "" {
			return nil, 0, errInvalidGitHubPullRequestURL
		}
	}
	return parts, int(number), nil
}

// NormalizeGitHubRepositoryHost returns the validated authority stored for a
// workspace repository host. An empty legacy host is the public host.
func NormalizeGitHubRepositoryHost(host string) (string, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		host = defaultGitHubHost
	}
	parsed, err := githubhost.Parse(host)
	if err != nil {
		return "", err
	}
	return parsed.String(), nil
}

// RepositoryMatchesGitHubPullRequest reports whether a workspace repository
// record identifies the base repository named by a pull request URL.
func RepositoryMatchesGitHubPullRequest(repo *taskmodels.Repository, identity GitHubPullRequestURLIdentity) bool {
	if repo == nil || repo.DeletedAt != nil ||
		!strings.EqualFold(strings.TrimSpace(repo.Provider), githubProviderName) {
		return false
	}
	host, err := NormalizeGitHubRepositoryHost(repo.ProviderHost)
	if err != nil || host != identity.Host {
		return false
	}
	owner := strings.Trim(strings.TrimSpace(repo.ProviderOwner), "/")
	name := strings.Trim(strings.TrimSpace(repo.ProviderName), "/")
	if owner == "" || name == "" {
		return false
	}
	return strings.EqualFold(owner, identity.Owner) && strings.EqualFold(name, identity.Repo)
}

// ObservationTargetVerifier lets the composition boundary recheck the selected
// workspace repository target after the provider read and before commit.
type ObservationTargetVerifier func(
	ctx context.Context, workspaceID, taskID, repositoryID string, identity GitHubPullRequestURLIdentity,
) error

// RegisterExistingPRByURLForWorkspace persists a verified GitHub pull request
// as an observation-only task association. It returns the durable row for
// both newly linked and already-linked active associations.
func (s *Service) RegisterExistingPRByURLForWorkspace(
	ctx context.Context, workspaceID, userID, taskID, repositoryID, prURL string,
) (*TaskPR, error) {
	row, _, err := s.RegisterObservationPRByURLForWorkspace(ctx, workspaceID, userID, taskID, repositoryID, prURL, nil)
	return row, err
}

// RegisterObservationPRByURLForWorkspace is the detailed observation commit
// seam. created reports whether this call added the row; an existing active
// association returns created=false and a detached tombstone returns
// ErrTaskPRObservationSuppressed.
func (s *Service) RegisterObservationPRByURLForWorkspace(
	ctx context.Context,
	workspaceID, userID, taskID, repositoryID, prURL string,
	verify ObservationTargetVerifier,
) (*TaskPR, bool, error) {
	workspaceID, taskID, repositoryID, identity, err := s.prepareObservationRegistration(
		ctx, workspaceID, taskID, repositoryID, prURL, verify,
	)
	if err != nil {
		return nil, false, err
	}
	existing, err := s.existingObservationRow(ctx, taskID, repositoryID, identity.Number)
	if err != nil {
		return nil, false, err
	}
	if existing != nil {
		if existing.DetachedAt != nil {
			return existing, false, ErrTaskPRObservationSuppressed
		}
		return existing, false, nil
	}
	pr, operationCtx, err := s.resolveObservationForCommit(
		ctx, workspaceID, userID, taskID, repositoryID, identity, verify,
	)
	if err != nil {
		return nil, false, err
	}
	return s.commitObservation(operationCtx, workspaceID, taskID, repositoryID, identity, pr)
}

func (s *Service) prepareObservationRegistration(
	ctx context.Context, workspaceID, taskID, repositoryID, prURL string, verify ObservationTargetVerifier,
) (string, string, string, GitHubPullRequestURLIdentity, error) {
	if s == nil || s.store == nil {
		return "", "", "", GitHubPullRequestURLIdentity{}, errStoreUnavailable
	}
	workspaceID = strings.TrimSpace(workspaceID)
	taskID = strings.TrimSpace(taskID)
	repositoryID = strings.TrimSpace(repositoryID)
	if workspaceID == "" || taskID == "" || repositoryID == "" {
		return "", "", "", GitHubPullRequestURLIdentity{}, ErrTaskPRObservationUnavailable
	}
	identity, err := ParseGitHubPullRequestURLIdentity(prURL)
	if err != nil {
		return "", "", "", GitHubPullRequestURLIdentity{}, ErrTaskPRObservationUnavailable
	}
	if err := s.authorizeWorkspaceAccess(ctx, workspaceID); err != nil {
		return "", "", "", GitHubPullRequestURLIdentity{}, ErrTaskPRObservationUnavailable
	}
	identity, err = s.checkObservationTarget(ctx, workspaceID, taskID, repositoryID, identity, verify)
	if err != nil {
		return "", "", "", GitHubPullRequestURLIdentity{}, err
	}
	return workspaceID, taskID, repositoryID, identity, nil
}

// ExistingTaskPRRepositoryID returns which of the candidate repositories already
// holds this task's association for the PR number, active rows before detached
// tombstones. Several workspace entries can name one GitHub repository, and an
// association created on one of them must be reused rather than duplicated on
// another. An empty result means no candidate holds a row.
func (s *Service) ExistingTaskPRRepositoryID(
	ctx context.Context, taskID string, repositoryIDs []string, prNumber int,
) (string, error) {
	if s == nil || s.store == nil {
		return "", errStoreUnavailable
	}
	rows, err := s.store.ListTaskPRsByTaskIncludingDetached(ctx, taskID)
	if err != nil {
		return "", err
	}
	candidates := make(map[string]bool, len(repositoryIDs))
	for _, id := range repositoryIDs {
		candidates[id] = true
	}
	found := ""
	for _, row := range rows {
		if row == nil || row.PRNumber != prNumber || !candidates[row.RepositoryID] {
			continue
		}
		if row.DetachedAt == nil {
			return row.RepositoryID, nil
		}
		found = row.RepositoryID
	}
	return found, nil
}

func (s *Service) existingObservationRow(
	ctx context.Context, taskID, repositoryID string, prNumber int,
) (*TaskPR, error) {
	// An existing active association wins without contacting the provider.
	return s.store.GetTaskPRByRepoAndNumberIncludingDetached(ctx, taskID, repositoryID, prNumber)
}

func (s *Service) resolveObservationForCommit(
	ctx context.Context, workspaceID, userID, taskID, repositoryID string,
	identity GitHubPullRequestURLIdentity, verify ObservationTargetVerifier,
) (*PR, context.Context, error) {
	pr, resolved, operationCtx, err := s.fetchObservationPR(ctx, workspaceID, userID, identity)
	if err != nil {
		return nil, nil, ErrTaskPRObservationUnavailable
	}
	if err := validateObservationPRIdentity(pr, identity); err != nil {
		return nil, nil, ErrTaskPRObservationUnavailable
	}
	// Recheck every authority boundary after the provider read and before the
	// durable commit.
	if err := s.authorizeWorkspaceAccess(operationCtx, workspaceID); err != nil {
		return nil, nil, ErrTaskPRObservationUnavailable
	}
	if err := s.requireCurrentHost(operationCtx, workspaceID, resolved); err != nil {
		return nil, nil, ErrTaskPRObservationUnavailable
	}
	if _, err := s.checkObservationTarget(operationCtx, workspaceID, taskID, repositoryID, identity, verify); err != nil {
		return nil, nil, err
	}
	return pr, operationCtx, nil
}

func (s *Service) commitObservation(
	ctx context.Context, workspaceID, taskID, repositoryID string,
	identity GitHubPullRequestURLIdentity, pr *PR,
) (*TaskPR, bool, error) {
	ctx, unlock, err := s.lockResourceMutation(ctx, workspaceID)
	if err != nil {
		return nil, false, ErrTaskPRObservationUnavailable
	}
	defer unlock()
	observation := taskPRFromObservation(workspaceID, taskID, repositoryID, identity, pr)
	row, created, err := s.store.CreateTaskPRObservation(ctx, observation)
	if errors.Is(err, ErrTaskPRObservationSuppressed) {
		return row, false, ErrTaskPRObservationSuppressed
	}
	if err != nil {
		return nil, false, err
	}
	if !created {
		// A concurrent branch association won; no durable state was written.
		return row, false, nil
	}
	s.publishTaskPRObservation(ctx, row)
	return row, true, nil
}

func (s *Service) checkObservationTarget(
	ctx context.Context,
	workspaceID, taskID, repositoryID string,
	identity GitHubPullRequestURLIdentity,
	verify ObservationTargetVerifier,
) (GitHubPullRequestURLIdentity, error) {
	taskStore := s.getTaskIssueStore()
	if taskStore == nil {
		return identity, ErrTaskPRObservationUnavailable
	}
	task, err := taskStore.GetTask(ctx, taskID)
	if err != nil || task == nil || task.WorkspaceID != workspaceID {
		return identity, ErrTaskPRObservationUnavailable
	}
	repository, err := taskStore.GetRepository(ctx, repositoryID)
	if err != nil || repository == nil || repository.WorkspaceID != workspaceID {
		return identity, ErrTaskPRObservationUnavailable
	}
	if !RepositoryMatchesGitHubPullRequest(repository, identity) {
		return identity, ErrTaskPRObservationUnavailable
	}
	identity.Owner = strings.Trim(strings.TrimSpace(repository.ProviderOwner), "/")
	identity.Repo = strings.Trim(strings.TrimSpace(repository.ProviderName), "/")
	identity.ProviderRepositoryID = strings.TrimSpace(repository.ProviderRepoID)
	identity.URL = fmt.Sprintf("https://%s/%s/%s/pull/%d", identity.Host, identity.Owner, identity.Repo, identity.Number)
	if err := s.ensureRepositoryInWorkspaceScope(ctx, workspaceID, identity.Owner, identity.Repo); err != nil {
		return identity, ErrTaskPRObservationUnavailable
	}
	if verify != nil {
		if err := verify(ctx, workspaceID, taskID, repositoryID, identity); err != nil {
			return identity, ErrTaskPRObservationUnavailable
		}
	}
	return identity, nil
}

func (s *Service) fetchObservationPR(
	ctx context.Context, workspaceID, userID string, identity GitHubPullRequestURLIdentity,
) (*PR, *resolvedServiceClient, context.Context, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, nil, nil, ErrTaskPRObservationUnavailable
	}
	expectedCtx := withExpectedGitHubHost(ctx, identity.Host)
	resolved, err := s.resolvePersonalReadClient(expectedCtx, workspaceID, userID, identity.Owner, identity.Repo)
	if err != nil {
		return nil, nil, nil, err
	}
	if resolved.host().String() != identity.Host {
		return nil, nil, nil, ErrGitHubHostMismatch
	}
	fetchCtx := withGitHubOperationFence(expectedCtx, s, workspaceID, resolved)
	pr, err := resolved.Client.GetPR(fetchCtx, identity.Owner, identity.Repo, identity.Number)
	if err != nil {
		return nil, nil, nil, err
	}
	if err := requireGitHubOperationCurrent(fetchCtx); err != nil {
		return nil, nil, nil, err
	}
	return pr, resolved, fetchCtx, nil
}

func validateObservationPRIdentity(pr *PR, identity GitHubPullRequestURLIdentity) error {
	if pr == nil || pr.Number != identity.Number {
		return ErrTaskPRObservationUnavailable
	}
	baseOwner, baseName := pr.BaseRepoOwner, pr.BaseRepoName
	if strings.TrimSpace(baseOwner) == "" && strings.TrimSpace(baseName) == "" {
		baseOwner, baseName = pr.RepoOwner, pr.RepoName
	}
	if !strings.EqualFold(strings.TrimSpace(baseOwner), identity.Owner) ||
		!strings.EqualFold(strings.TrimSpace(baseName), identity.Repo) {
		return ErrTaskPRObservationUnavailable
	}
	if identity.ProviderRepositoryID != "" && pr.BaseRepoID > 0 &&
		strconv.FormatInt(pr.BaseRepoID, 10) != identity.ProviderRepositoryID {
		return ErrTaskPRObservationUnavailable
	}
	return nil
}

func taskPRFromObservation(
	workspaceID, taskID, repositoryID string,
	identity GitHubPullRequestURLIdentity,
	pr *PR,
) *TaskPR {
	now := time.Now().UTC()
	createdAt := pr.CreatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	state := strings.TrimSpace(pr.State)
	if state == "" {
		state = prStateOpen
	}
	var isDraft *bool
	if pr.IsDraftObserved || pr.Draft {
		draft := pr.Draft
		isDraft = &draft
	}
	return &TaskPR{
		GitHubHost:        identity.Host,
		WorkspaceID:       workspaceID,
		TaskID:            taskID,
		RepositoryID:      repositoryID,
		Owner:             identity.Owner,
		Repo:              identity.Repo,
		PRNumber:          identity.Number,
		PRURL:             identity.URL,
		PRTitle:           pr.Title,
		HeadBranch:        pr.HeadBranch,
		BaseBranch:        pr.BaseBranch,
		HeadSHA:           pr.HeadSHA,
		AuthorLogin:       pr.AuthorLogin,
		State:             state,
		IsDraft:           isDraft,
		MergeableState:    effectivePRMergeableState(pr),
		HasMergeConflicts: observedTaskPRMergeConflict(nil, pr, pr.MergeableState),
		Additions:         pr.Additions,
		Deletions:         pr.Deletions,
		CreatedAt:         createdAt,
		MergedAt:          pr.MergedAt,
		ClosedAt:          pr.ClosedAt,
		LastSyncedAt:      &now,
		Source:            TaskPRSourceObservation,
	}
}

func (s *Service) publishTaskPRObservation(ctx context.Context, row *TaskPR) {
	if s.eventBus == nil || row == nil {
		return
	}
	event := bus.NewEvent(events.GitHubTaskPRUpdated, "github", row)
	if err := s.eventBus.Publish(ctx, events.GitHubTaskPRUpdated, event); err != nil && s.logger != nil {
		s.logger.Debug("failed to publish observation task PR event",
			zap.String("task_id", row.TaskID), zap.Error(err))
	}
}
