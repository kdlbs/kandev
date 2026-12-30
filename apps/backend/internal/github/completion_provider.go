package github

import (
	"context"
	"strings"
)

// ReadWorkflowCompletionProviderEvidence reads the current linked request
// through the workspace automation principal. It deliberately bypasses the
// summary caches used by task list and feedback projections.
func (s *Service) ReadWorkflowCompletionProviderEvidence(
	ctx context.Context,
	workspaceID string,
	candidate *TaskPR,
	predicate CompletionPredicateInput,
) (CompletionProviderEvidence, error) {
	ctx, cancel := withWorkflowCompletionReadBudget(ctx)
	defer cancel()
	resolved, err := s.resolveWorkflowCompletionClient(ctx, workspaceID, candidate)
	if err != nil {
		return CompletionProviderEvidence{}, err
	}
	ctx = withGitHubOperationFence(ctx, s, workspaceID, resolved)
	pr, err := resolved.Client.GetPR(ctx, candidate.Owner, candidate.Repo, candidate.PRNumber)
	if err != nil {
		return CompletionProviderEvidence{}, err
	}
	if err := requireGitHubOperationCurrent(ctx); err != nil {
		return CompletionProviderEvidence{}, err
	}
	if !workflowCompletionPRMatchesCandidate(pr, candidate) {
		return CompletionProviderEvidence{}, ErrRepoNotResolvable
	}
	evidence := workflowCompletionBaseEvidence(candidate, pr)
	if !evidence.CandidateKnown {
		return evidence, nil
	}
	evidence, err = s.readWorkflowCompletionPredicateEvidence(ctx, resolved, candidate, pr, predicate, evidence)
	if err != nil {
		return CompletionProviderEvidence{}, err
	}
	if !predicate.RequiredCI {
		evidence, err = confirmWorkflowCompletionPRSnapshot(ctx, resolved.Client, candidate, pr, evidence)
		if err != nil {
			return CompletionProviderEvidence{}, err
		}
	}
	if err := requireGitHubOperationCurrent(ctx); err != nil {
		return CompletionProviderEvidence{}, err
	}
	return evidence, nil
}

func confirmWorkflowCompletionPRSnapshot(
	ctx context.Context,
	client Client,
	candidate *TaskPR,
	initial *PR,
	evidence CompletionProviderEvidence,
) (CompletionProviderEvidence, error) {
	if err := requireGitHubOperationCurrent(ctx); err != nil {
		return CompletionProviderEvidence{}, err
	}
	current, err := client.GetPR(ctx, candidate.Owner, candidate.Repo, candidate.PRNumber)
	if err != nil {
		return CompletionProviderEvidence{}, err
	}
	if !workflowCompletionPRSnapshotMatches(initial, current) {
		return CompletionProviderEvidence{}, nil
	}
	return evidence, nil
}

func (s *Service) resolveWorkflowCompletionClient(
	ctx context.Context,
	workspaceID string,
	candidate *TaskPR,
) (*resolvedServiceClient, error) {
	if s == nil {
		return nil, ErrRepoNotResolvable
	}
	if err := validateWorkflowCompletionCandidate(workspaceID, candidate); err != nil {
		return nil, err
	}
	if err := s.ensureRepositoryInWorkspaceScope(ctx, workspaceID, candidate.Owner, candidate.Repo); err != nil {
		return nil, err
	}
	candidateHost, err := NormalizeGitHubRepositoryHost(candidate.GitHubHost)
	if err != nil {
		return nil, err
	}
	if !workflowCompletionLinkedIdentityMatches(candidate, candidateHost) {
		return nil, ErrRepoNotResolvable
	}
	resolved, err := s.resolveAutomationClient(ctx, workspaceID, candidate.Owner, candidate.Repo)
	if err != nil {
		return nil, err
	}
	if resolved.host().String() != candidateHost {
		return nil, ErrGitHubHostMismatch
	}
	if err := s.requireAttachedGitHubHost(ctx, candidate.RepositoryID, resolved.host()); err != nil {
		return nil, err
	}
	if err := requireGitHubCapability(resolved, CapabilityPullRequestRead); err != nil {
		return nil, err
	}
	return resolved, nil
}

func validateWorkflowCompletionCandidate(workspaceID string, candidate *TaskPR) error {
	if candidate == nil || strings.TrimSpace(workspaceID) == "" {
		return ErrRepoNotResolvable
	}
	if candidate.WorkspaceID != workspaceID || strings.TrimSpace(candidate.RepositoryID) == "" ||
		strings.TrimSpace(candidate.Owner) == "" || strings.TrimSpace(candidate.Repo) == "" || candidate.PRNumber <= 0 {
		return ErrRepoNotResolvable
	}
	if candidate.DetachedAt != nil {
		return ErrRepoNotResolvable
	}
	return nil
}

func workflowCompletionLinkedIdentityMatches(candidate *TaskPR, host string) bool {
	identity, err := ParseGitHubPullRequestURLIdentity(candidate.PRURL)
	return err == nil && identity.Host == host && identity.Number == candidate.PRNumber &&
		strings.EqualFold(identity.Owner, candidate.Owner) && strings.EqualFold(identity.Repo, candidate.Repo)
}

func workflowCompletionPRMatchesCandidate(pr *PR, candidate *TaskPR) bool {
	return pr != nil && pr.Number == candidate.PRNumber &&
		strings.EqualFold(pr.RepoOwner, candidate.Owner) && strings.EqualFold(pr.RepoName, candidate.Repo)
}

func workflowCompletionBaseEvidence(candidate *TaskPR, pr *PR) CompletionProviderEvidence {
	baseOwner, baseRepo := pr.BaseRepoOwner, pr.BaseRepoName
	if baseOwner == "" {
		baseOwner = pr.RepoOwner
	}
	if baseRepo == "" {
		baseRepo = pr.RepoName
	}
	return CompletionProviderEvidence{
		CandidateKnown: pr.HeadSHA != "" && pr.HeadBranch != "" && pr.HeadRepoID > 0 && pr.BaseRepoID > 0 && pr.BaseBranch != "" &&
			strings.EqualFold(baseOwner, candidate.Owner) && strings.EqualFold(baseRepo, candidate.Repo),
		CandidateOpen:    strings.EqualFold(pr.State, prStateOpen),
		DraftKnown:       pr.IsDraftObserved,
		Draft:            pr.Draft,
		CandidateHeadSHA: strings.TrimSpace(pr.HeadSHA),
		CandidateBaseSHA: strings.TrimSpace(pr.BaseSHA),
	}
}

func (s *Service) readWorkflowCompletionPredicateEvidence(
	ctx context.Context,
	resolved *resolvedServiceClient,
	candidate *TaskPR,
	pr *PR,
	predicate CompletionPredicateInput,
	evidence CompletionProviderEvidence,
) (CompletionProviderEvidence, error) {
	if predicate.ResolvedThreads && !predicate.RequiredCI {
		executor, ok := resolved.Client.(GraphQLExecutor)
		if !ok {
			return evidence, nil
		}
		statuses, readErr := runBatchedPRQuery(ctx, executor, []graphQLPRRef{{
			Owner: candidate.Owner, Repo: candidate.Repo, Number: candidate.PRNumber,
		}})
		if readErr != nil {
			return CompletionProviderEvidence{}, readErr
		}
		status := statuses[prStatusCacheKey(candidate.Owner, candidate.Repo, candidate.PRNumber)]
		if status == nil || !status.UnresolvedReviewThreadsPopulated {
			return evidence, nil
		}
		evidence.ThreadsComplete = true
		evidence.UnresolvedThreads = status.UnresolvedReviewThreads
	}
	if predicate.HumanApproval {
		reviews, readErr := resolved.Client.ListPRReviews(ctx, candidate.Owner, candidate.Repo, candidate.PRNumber)
		if readErr != nil {
			return CompletionProviderEvidence{}, readErr
		}
		evidence.HumanApproved, evidence.ReviewsComplete = currentHumanApproval(reviews, pr)
	}
	if predicate.RequiredCI {
		verified, err := readWorkflowCompletionCIEvidence(ctx, resolved, candidate, pr, evidence, predicate.ResolvedThreads)
		if err != nil || !verified.CheckRegistrationProven || !predicate.HumanApproval || !verified.HumanApproved {
			return verified, err
		}
		reviews, err := resolved.Client.ListPRReviews(ctx, candidate.Owner, candidate.Repo, candidate.PRNumber)
		if err != nil {
			return CompletionProviderEvidence{}, err
		}
		verified.HumanApproved, verified.ReviewsComplete = currentHumanApproval(reviews, pr)
		return verified, nil
	}
	return evidence, nil
}

func hasCurrentHumanApproval(reviews []PRReview, pr *PR) bool {
	approved, complete := currentHumanApproval(reviews, pr)
	return complete && approved
}

func currentHumanApproval(reviews []PRReview, pr *PR) (bool, bool) {
	if !pullRequestReviewIdentityKnown(pr) {
		return false, false
	}
	latest := make(map[string]PRReview, len(reviews))
	for _, review := range reviews {
		if !completeReviewIdentity(review) {
			return false, false
		}
		if strings.EqualFold(strings.TrimSpace(review.State), "PENDING") {
			continue
		}
		current, ok := latest[review.AuthorID]
		if !ok || reviewIsNewer(review, current) {
			latest[review.AuthorID] = review
			continue
		}
		if reviewDuplicatesConflict(review, current) {
			return false, false
		}
	}
	for reviewerID, review := range latest {
		if reviewIsEligibleCurrentApproval(reviewerID, review, pr) {
			return true, true
		}
	}
	return false, true
}

func pullRequestReviewIdentityKnown(pr *PR) bool {
	return pr != nil && pr.HeadSHA != "" && strings.TrimSpace(pr.AuthorID) != "" && strings.TrimSpace(pr.AuthorLogin) != ""
}

func completeReviewIdentity(review PRReview) bool {
	if review.ID <= 0 || strings.TrimSpace(review.AuthorID) == "" || strings.TrimSpace(review.Author) == "" ||
		!knownReviewAuthorAssociation(review.AuthorAssociation) || !knownReviewState(strings.ToUpper(strings.TrimSpace(review.State))) {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(review.State), "PENDING") {
		return true
	}
	return !review.CreatedAt.IsZero() && strings.TrimSpace(review.HeadSHA) != ""
}

func reviewIsNewer(candidate, current PRReview) bool {
	return candidate.CreatedAt.After(current.CreatedAt) ||
		(candidate.CreatedAt.Equal(current.CreatedAt) && candidate.ID > current.ID)
}

func reviewDuplicatesConflict(candidate, current PRReview) bool {
	return candidate.CreatedAt.Equal(current.CreatedAt) && candidate.ID == current.ID &&
		(candidate.State != current.State || candidate.HeadSHA != current.HeadSHA)
}

func reviewIsEligibleCurrentApproval(reviewerID string, review PRReview, pr *PR) bool {
	return reviewerID != pr.AuthorID && !review.AuthorIsBot && !strings.HasSuffix(strings.ToLower(review.Author), "[bot]") &&
		reviewAuthorAssociationEligible(review.AuthorAssociation) && strings.EqualFold(review.State, reviewStateApproved) &&
		strings.EqualFold(review.HeadSHA, pr.HeadSHA)
}

func knownReviewAuthorAssociation(association string) bool {
	switch strings.ToUpper(strings.TrimSpace(association)) {
	case "OWNER", "MEMBER", "COLLABORATOR", "CONTRIBUTOR", "FIRST_TIME_CONTRIBUTOR", "FIRST_TIMER", "NONE", "MANNEQUIN":
		return true
	default:
		return false
	}
}

func reviewAuthorAssociationEligible(association string) bool {
	switch strings.ToUpper(strings.TrimSpace(association)) {
	case "OWNER", "MEMBER", "COLLABORATOR":
		return true
	default:
		return false
	}
}

func knownReviewState(state string) bool {
	switch state {
	case reviewStateApproved, reviewStateChangesRequested, "COMMENTED", "PENDING", "DISMISSED":
		return true
	default:
		return false
	}
}
