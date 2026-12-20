package github

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

// ErrForkCIApprovalIneligible means current provider evidence no longer
// matches the held run or the linked PR. No approval request is sent.
var ErrForkCIApprovalIneligible = errors.New("fork CI approval is not eligible")

var (
	errForkCIApprovalNotAuthorized   = errors.New("fork CI approval is no longer authorized")
	errForkCIApprovalHostUnsupported = errors.New("fork CI approval requires github.com")
)

// ForkCIApprovalError carries the stable localized reason and exact run
// identity for one approval rejection.
type ForkCIApprovalError struct {
	Code       string
	RunID      int64
	RunAttempt int
	HeadSHA    string
	Err        error
}

func (e *ForkCIApprovalError) Error() string { return e.Err.Error() }
func (e *ForkCIApprovalError) Unwrap() error { return e.Err }

func firstHeldRun(pr *TaskPR) WorkflowAttentionRun {
	if pr == nil || pr.WorkflowAttention == nil {
		return WorkflowAttentionRun{}
	}
	for _, run := range pr.WorkflowAttention.Runs {
		if run.Reason == workflowAttentionApprovalRequiredReason {
			return run
		}
	}
	return WorkflowAttentionRun{}
}

func forkCIApprovalErrorCode(err error) string {
	if err == nil {
		return ForkCIApprovalErrorUnavailable
	}
	if errors.Is(err, ErrGitHubCapabilityDenied) || errors.Is(err, ErrRepoOutsideWorkspaceScope) ||
		errors.Is(err, errForkCIApprovalHostUnsupported) || errors.Is(err, ErrGitHubHostMismatch) ||
		errors.Is(err, ErrGitHubNotConfigured) {
		return ForkCIApprovalErrorPermission
	}
	var apiErr *GitHubAPIError
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case 401, 403:
			return ForkCIApprovalErrorPermission
		case 404, 422:
			return ForkCIApprovalErrorRejected
		}
	}
	if errors.Is(err, ErrForkCIApprovalIneligible) {
		return ForkCIApprovalErrorAmbiguous
	}
	return ForkCIApprovalErrorUnavailable
}

func (s *Service) recordForkCIApprovalFailure(
	ctx context.Context, pr *TaskPR, code string, run WorkflowAttentionRun, cause error,
) error {
	if code == "" {
		code = ForkCIApprovalErrorUnavailable
	}
	record := TaskCIForkCIApprovalError{
		TaskID: pr.TaskID, RepositoryID: pr.RepositoryID, PRNumber: pr.PRNumber,
		RunID: run.RunID, RunAttempt: run.RunAttempt, HeadSHA: pr.HeadSHA, Code: code,
	}
	unchanged := false
	if s.store != nil {
		if state, err := s.store.GetTaskCIPRState(ctx, pr.TaskID, pr.RepositoryID, pr.PRNumber); err == nil && state != nil {
			unchanged = state.ForkCIApprovalRunID == record.RunID &&
				state.ForkCIApprovalRunAttempt == record.RunAttempt &&
				state.ForkCIApprovalHeadSHA == record.HeadSHA &&
				state.ForkCIApprovalErrorCode == record.Code
		}
		if !unchanged {
			if err := s.store.RecordTaskCIForkCIApprovalError(context.WithoutCancel(ctx), record); err != nil {
				s.logger.Debug("record fork CI approval failure", zap.Error(err))
			}
		}
	}
	if !unchanged {
		s.publishTaskCIOptionsState(context.WithoutCancel(ctx), pr.TaskID)
	}
	return &ForkCIApprovalError{
		Code: code, RunID: record.RunID, RunAttempt: record.RunAttempt,
		HeadSHA: record.HeadSHA, Err: cause,
	}
}

func (s *Service) publishTaskCIOptionsState(ctx context.Context, taskID string) {
	if s == nil || s.eventBus == nil || s.store == nil || taskID == "" {
		return
	}
	// Policy and approval-error changes do not touch github_task_ci_options,
	// so advance its payload version in the same transaction as the read. A
	// concurrent save then always carries a newer version than this snapshot.
	options, err := s.store.AdvanceTaskCIOptionsVersion(ctx, taskID)
	if err != nil {
		s.logger.Debug("load CI options for fork CI state publish failed", zap.Error(err))
		return
	}
	response, err := s.buildTaskCIOptionsResponse(ctx, options)
	if err != nil {
		s.logger.Debug("build CI options for fork CI state publish failed", zap.Error(err))
		return
	}
	if taskStore := s.getTaskIssueStore(); taskStore != nil {
		if task, taskErr := taskStore.GetTask(ctx, taskID); taskErr == nil && task != nil {
			response.WorkspaceID = task.WorkspaceID
		}
	}
	event := bus.NewEvent(events.GitHubTaskCIOptionsUpdated, "fork_ci_approval", response)
	if err := s.eventBus.Publish(ctx, events.GitHubTaskCIOptionsUpdated, event); err != nil {
		s.logger.Debug("publish fork CI options state failed", zap.Error(err))
	}
}

// RecordTaskCIForkCIApprovalError stores localized approval feedback.
func (s *Service) RecordTaskCIForkCIApprovalError(ctx context.Context, record TaskCIForkCIApprovalError) error {
	if s.store == nil {
		return errStoreUnavailable
	}
	return s.store.RecordTaskCIForkCIApprovalError(ctx, record)
}

// ClearTaskCIForkCIApprovalError removes approval feedback for one linked PR.
func (s *Service) ClearTaskCIForkCIApprovalError(ctx context.Context, taskID, repositoryID string, prNumber int) error {
	if s.store == nil {
		return errStoreUnavailable
	}
	changed, err := s.store.ClearTaskCIForkCIApprovalError(ctx, taskID, repositoryID, prNumber)
	if err == nil && changed {
		s.publishTaskCIOptionsState(context.WithoutCancel(ctx), taskID)
	}
	return err
}

// WorkflowPolicyReader supplies the workflow policy and task membership needed
// by fork CI approval. It is optional so focused embeddings stay unchanged.
type WorkflowPolicyReader interface {
	GetWorkflow(ctx context.Context, workflowID string) (*taskmodels.Workflow, error)
	ListTasks(ctx context.Context, workflowID string) ([]*taskmodels.Task, error)
}

// SetWorkflowPolicyReader wires workflow policy reads for the approval path.
func (s *Service) SetWorkflowPolicyReader(reader WorkflowPolicyReader) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.workflowPolicyReader = reader
}

func (s *Service) getWorkflowPolicyReader() WorkflowPolicyReader {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.workflowPolicyReader
}

// ForkCIApprovalOptions is the effective workflow policy shown beside the
// selected PR. It is absent when the task has no readable workflow.
type ForkCIApprovalOptions struct {
	Enabled      bool   `json:"enabled"`
	WorkflowID   string `json:"workflow_id,omitempty"`
	WorkflowName string `json:"workflow_name,omitempty"`
}

func (s *Service) forkCIApprovalOptions(ctx context.Context, taskID string) *ForkCIApprovalOptions {
	taskStore := s.getTaskIssueStore()
	reader := s.getWorkflowPolicyReader()
	if taskStore == nil || reader == nil {
		return nil
	}
	task, err := taskStore.GetTask(ctx, taskID)
	if err != nil || task == nil || strings.TrimSpace(task.WorkflowID) == "" {
		return nil
	}
	workflow, err := reader.GetWorkflow(ctx, task.WorkflowID)
	if err != nil || workflow == nil {
		return nil
	}
	return &ForkCIApprovalOptions{
		Enabled:      workflow.AutoApproveForkCI,
		WorkflowID:   workflow.ID,
		WorkflowName: workflow.Name,
	}
}

// ApproveForkCIForTaskPR approves the currently held Actions runs for one
// linked PR when the task's workflow opts in. It re-reads the task, link,
// workflow, provider head, runs, and job evidence before every provider write.
func (s *Service) ApproveForkCIForTaskPR(ctx context.Context, taskID, repositoryID string, prNumber int) error {
	workflow, err := s.forkCIApprovalWorkflow(ctx, taskID)
	if err != nil || workflow == nil || !workflow.AutoApproveForkCI {
		return err
	}
	pr, err := s.forkCIApprovalTaskPR(ctx, taskID, repositoryID, prNumber)
	if err != nil || pr == nil {
		return err
	}
	ctx, resolved, approver, err := s.forkCIApprover(ctx, pr)
	if err != nil || approver == nil {
		return s.handleForkCIApprovalResult(ctx, pr, err)
	}
	return s.handleForkCIApprovalResult(ctx, pr, s.approveForkCIRunsForPR(ctx, resolved, approver, pr))
}

func (s *Service) handleForkCIApprovalResult(ctx context.Context, pr *TaskPR, err error) error {
	if err == nil || forkCIApprovalPassthrough(err) {
		return err
	}
	var approvalErr *ForkCIApprovalError
	if errors.As(err, &approvalErr) {
		return err
	}
	return s.recordForkCIApprovalFailure(
		ctx, pr, forkCIApprovalErrorCode(err), firstHeldRun(pr), err,
	)
}

// forkCIApprovalPassthrough reports errors that must reach the caller without
// durable provider feedback. A deferral, authorization change, or cancelled
// context did not prove that the run is unapprovable.
func forkCIApprovalPassthrough(err error) bool {
	return errors.Is(err, ErrForkCIApprovalDeferred) ||
		errors.Is(err, errForkCIApprovalNotAuthorized) ||
		errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded)
}

func (s *Service) forkCIApprovalWorkflow(ctx context.Context, taskID string) (*taskmodels.Workflow, error) {
	if s.store == nil {
		return nil, errStoreUnavailable
	}
	taskStore := s.getTaskIssueStore()
	reader := s.getWorkflowPolicyReader()
	if taskStore == nil || reader == nil {
		return nil, nil
	}
	task, err := taskStore.GetTask(ctx, taskID)
	if err != nil || task == nil || task.ArchivedAt != nil {
		return nil, err
	}
	if strings.TrimSpace(task.WorkflowID) == "" {
		return nil, nil
	}
	return reader.GetWorkflow(ctx, task.WorkflowID)
}

func (s *Service) forkCIApprovalTaskPR(
	ctx context.Context, taskID, repositoryID string, prNumber int,
) (*TaskPR, error) {
	pr, err := s.store.GetTaskPRByRepoAndNumber(ctx, taskID, repositoryID, prNumber)
	if err != nil || pr == nil || pr.DetachedAt != nil || IsObservationTaskPR(pr) {
		return nil, err
	}
	if !strings.EqualFold(strings.TrimSpace(pr.State), "open") || strings.TrimSpace(pr.HeadSHA) == "" {
		return nil, nil
	}
	if !forkCIApprovalHoldsForCurrentHead(pr) {
		return nil, nil
	}
	return pr, nil
}

func (s *Service) forkCIApprover(
	ctx context.Context, pr *TaskPR,
) (context.Context, *resolvedServiceClient, ForkWorkflowRunApprover, error) {
	if defaultAuthFlowHost(pr.GitHubHost) != defaultGitHubHost {
		return ctx, nil, nil, errForkCIApprovalHostUnsupported
	}
	ctx = withExpectedGitHubHost(ctx, defaultGitHubHost)
	if err := s.ensureRepositoryInWorkspaceScope(ctx, pr.WorkspaceID, pr.Owner, pr.Repo); err != nil {
		return ctx, nil, nil, err
	}
	resolved, err := s.resolveAutomationClient(ctx, pr.WorkspaceID, pr.Owner, pr.Repo)
	if err != nil {
		return ctx, nil, nil, err
	}
	if !resolved.host().IsPublic() {
		return ctx, nil, nil, errForkCIApprovalHostUnsupported
	}
	ctx = withGitHubOperationFence(ctx, s, pr.WorkspaceID, resolved)
	if err := requireGitHubCapability(resolved, CapabilityActionsWrite); err != nil {
		return ctx, nil, nil, err
	}
	approver, ok := resolved.Client.(ForkWorkflowRunApprover)
	if !ok {
		return ctx, nil, nil, fmt.Errorf(
			"%w: the configured GitHub client cannot approve workflow runs",
			ErrForkCIApprovalIneligible,
		)
	}
	return ctx, resolved, approver, nil
}

func forkCIApprovalHoldsForCurrentHead(pr *TaskPR) bool {
	if pr == nil || pr.WorkflowAttention == nil || pr.WorkflowAttention.HeadSHA != pr.HeadSHA {
		return false
	}
	for _, run := range pr.WorkflowAttention.Runs {
		if run.Reason == workflowAttentionApprovalRequiredReason {
			return true
		}
	}
	return false
}

// HasForkCIApprovalHold reports whether the stored observation still holds
// the current PR head for maintainer approval.
func HasForkCIApprovalHold(pr *TaskPR) bool {
	return forkCIApprovalHoldsForCurrentHead(pr)
}

func (s *Service) approveForkCIRunsForPR(
	ctx context.Context,
	resolved *resolvedServiceClient,
	approver ForkWorkflowRunApprover,
	pr *TaskPR,
) error {
	if err := s.revalidateForkCIApproval(ctx, pr, pr.HeadSHA); err != nil {
		return err
	}
	freshPR, err := resolved.Client.GetPR(ctx, pr.Owner, pr.Repo, pr.PRNumber)
	if err != nil {
		return fmt.Errorf("read current pull request: %w", err)
	}
	if freshPR == nil || !strings.EqualFold(strings.TrimSpace(freshPR.State), "open") {
		return nil
	}
	if freshPR.HeadSHA != pr.HeadSHA {
		return fmt.Errorf("%w: the pull request head changed", ErrForkCIApprovalIneligible)
	}
	var firstErr error
	for _, observed := range pr.WorkflowAttention.Runs {
		if observed.Reason != workflowAttentionApprovalRequiredReason {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		err := s.approveObservedForkCIRun(ctx, resolved, approver, pr, freshPR, observed)
		if err == nil {
			continue
		}
		if firstErr == nil {
			firstErr = err
		}
		if ctx.Err() != nil || forkCIApprovalPassthrough(err) {
			return err
		}
	}
	return firstErr
}

type forkCICandidate struct {
	run     WorkflowRun
	attempt int
}

// approveObservedForkCIRun re-reads one observed hold by ID, verifies the
// current provider evidence, and approves it. An unverifiable hold records a
// per-run approval error instead of disappearing behind an empty candidate
// list.
func (s *Service) approveObservedForkCIRun(
	ctx context.Context,
	resolved *resolvedServiceClient,
	approver ForkWorkflowRunApprover,
	pr *TaskPR,
	freshPR *PR,
	observed WorkflowAttentionRun,
) error {
	candidate, err := s.forkCICandidateForObservedRun(ctx, resolved.Client, freshPR, observed)
	if err != nil {
		return s.handleObservedForkCIError(ctx, pr, observed, err)
	}
	if candidate == nil {
		return nil
	}
	return s.handleObservedForkCIError(
		ctx, pr, observed,
		s.approveOneForkCIRun(ctx, resolved, approver, pr, freshPR, *candidate),
	)
}

// handleObservedForkCIError records provider feedback only for errors that
// prove the observed hold is unapprovable. Deferrals and cancellation reach
// the caller unchanged so a later eligible attempt retries them.
func (s *Service) handleObservedForkCIError(
	ctx context.Context, pr *TaskPR, observed WorkflowAttentionRun, err error,
) error {
	var approvalErr *ForkCIApprovalError
	if err == nil || errors.As(err, &approvalErr) || forkCIApprovalPassthrough(err) {
		return err
	}
	return s.recordForkCIApprovalFailure(ctx, pr, forkCIApprovalErrorCode(err), observed, err)
}

// forkCICandidateForObservedRun re-reads a stored approval hold. A run that is
// no longer action_required, or that now has jobs, needs no approval. Any
// other mismatch is an unverifiable hold, never a silent success.
func (s *Service) forkCICandidateForObservedRun(
	ctx context.Context, client Client, pr *PR, observed WorkflowAttentionRun,
) (*forkCICandidate, error) {
	reader, ok := client.(WorkflowRunReader)
	if !ok {
		return nil, fmt.Errorf(
			"%w: the GitHub client cannot read a workflow run by ID", ErrForkCIApprovalIneligible,
		)
	}
	run, err := reader.GetWorkflowRun(ctx, pr.RepoOwner, pr.RepoName, observed.RunID)
	if err != nil {
		return nil, fmt.Errorf("read workflow run %d: %w", observed.RunID, err)
	}
	if run == nil {
		return nil, fmt.Errorf("%w: workflow run %d is missing", ErrForkCIApprovalIneligible, observed.RunID)
	}
	if !strings.EqualFold(run.Conclusion, workflowConclusionActionRequired) {
		return nil, nil
	}
	if run.HeadSHA != pr.HeadSHA {
		return nil, fmt.Errorf("%w: workflow run is not for the current fork head", ErrForkCIApprovalIneligible)
	}
	jobs, err := client.ListWorkflowRunJobs(ctx, pr.RepoOwner, pr.RepoName, run.ID, run.RunAttempt)
	if err != nil {
		return nil, fmt.Errorf("read workflow run jobs: %w", err)
	}
	if len(jobs) > 0 {
		return nil, nil
	}
	if !isForkApprovalGate(*run) {
		return nil, fmt.Errorf("%w: workflow run is not a fork approval hold", ErrForkCIApprovalIneligible)
	}
	if err := s.verifyForkCIRunOwnership(ctx, client, pr, *run); err != nil {
		return nil, err
	}
	return &forkCICandidate{run: *run, attempt: run.RunAttempt}, nil
}

// verifyForkCIRunOwnership confirms the run belongs to this exact fork head.
// GitHub can omit pull_requests from a fork run, so an empty association needs
// a complete base-repository listing that maps the fork branch and SHA to
// exactly this PR. Review-event runs can report the base repository as their
// source, so they verify that source shape separately.
func (s *Service) verifyForkCIRunOwnership(ctx context.Context, client Client, pr *PR, run WorkflowRun) error {
	if run.HeadSHA != pr.HeadSHA {
		return fmt.Errorf("%w: workflow run is not for the current fork head", ErrForkCIApprovalIneligible)
	}
	if isWorkflowRunReviewEvent(run.Event) {
		return s.verifyReviewEventForkRunOwnership(ctx, client, pr, run)
	}
	if !isForkWorkflowRun(run, pr.RepoOwner, pr.RepoName) {
		return fmt.Errorf("%w: workflow run is not for the current fork head", ErrForkCIApprovalIneligible)
	}
	identity := workflowRepositoryIdentityFromRun(run)
	if !workflowRepositoryIdentityMatchesPR(identity, pr) {
		return fmt.Errorf("%w: workflow run fork identity does not match the pull request", ErrForkCIApprovalIneligible)
	}
	if len(run.PullRequests) > 0 {
		return verifyAssociatedForkRun(run, pr)
	}
	return verifyUnassociatedForkRun(ctx, client, pr)
}

// verifyReviewEventForkRunOwnership accepts the shape GitHub reports for
// review-event runs on a fork pull request: the source is the base or fork
// repository and the run can carry no association. A complete fork-branch
// listing must still map the run to exactly this PR.
func (s *Service) verifyReviewEventForkRunOwnership(
	ctx context.Context, client Client, pr *PR, run WorkflowRun,
) error {
	if run.HeadBranch != pr.HeadBranch ||
		!workflowRunSourceMatchesPRRepository(run, pr.RepoOwner, pr.RepoName, pr) {
		return fmt.Errorf("%w: review workflow run source does not match the pull request", ErrForkCIApprovalIneligible)
	}
	if len(run.PullRequests) > 0 {
		if err := verifyAssociatedForkRun(run, pr); err != nil {
			return err
		}
	}
	return verifyUnassociatedForkRun(ctx, client, pr)
}

func verifyAssociatedForkRun(run WorkflowRun, pr *PR) error {
	if !workflowRunHasPRAssociation(run, pr) {
		return fmt.Errorf("%w: workflow run is associated with another pull request", ErrForkCIApprovalIneligible)
	}
	return nil
}

func verifyUnassociatedForkRun(ctx context.Context, client Client, pr *PR) error {
	lister, ok := client.(ForkPRHeadLister)
	if !ok {
		return fmt.Errorf("%w: the GitHub client cannot list pull requests for the fork branch", ErrForkCIApprovalIneligible)
	}
	allPRs, complete, err := lister.ListPRsByHeadAllStates(
		ctx, pr.RepoOwner, pr.RepoName, pr.HeadRepoOwner, pr.HeadRepoName, pr.HeadBranch,
	)
	if err != nil {
		return fmt.Errorf("list pull requests for fork run: %w", err)
	}
	if !complete {
		return fmt.Errorf("%w: pull request listing for the fork branch is incomplete", ErrForkCIApprovalIneligible)
	}
	var matches []*PR
	for _, candidate := range allPRs {
		if candidate == nil || !strings.EqualFold(candidate.HeadBranch, pr.HeadBranch) ||
			candidate.HeadSHA != pr.HeadSHA {
			continue
		}
		candidateIdentity := workflowRepositoryIdentity{
			ID: candidate.HeadRepoID, Owner: candidate.HeadRepoOwner, Name: candidate.HeadRepoName,
		}
		if !workflowRepositoryIdentityMatchesPR(candidateIdentity, pr) {
			continue
		}
		matches = append(matches, candidate)
	}
	if len(matches) != 1 || matches[0].Number != pr.Number {
		return fmt.Errorf("%w: the fork run does not map uniquely to the linked pull request", ErrForkCIApprovalIneligible)
	}
	return nil
}

func (s *Service) revalidateForkCIApproval(ctx context.Context, pr *TaskPR, expectedHeadSHA string) error {
	if err := requireGitHubOperationCurrent(ctx); err != nil {
		return fmt.Errorf("%w: GitHub host or connection changed", ErrForkCIApprovalDeferred)
	}
	workflow, err := s.forkCIApprovalWorkflow(ctx, pr.TaskID)
	if err != nil {
		return err
	}
	if workflow == nil || !workflow.AutoApproveForkCI {
		return errForkCIApprovalNotAuthorized
	}
	current, err := s.forkCIApprovalTaskPR(ctx, pr.TaskID, pr.RepositoryID, pr.PRNumber)
	if err != nil {
		return err
	}
	if current == nil || current.HeadSHA != expectedHeadSHA ||
		!sameRepositoryIdentity(current.Owner, current.Repo, pr.Owner, pr.Repo) ||
		defaultAuthFlowHost(current.GitHubHost) != defaultGitHubHost {
		return errForkCIApprovalNotAuthorized
	}
	if err := s.ensureRepositoryInWorkspaceScope(ctx, current.WorkspaceID, current.Owner, current.Repo); err != nil {
		if errors.Is(err, ErrRepoOutsideWorkspaceScope) {
			return errForkCIApprovalNotAuthorized
		}
		return err
	}
	return nil
}

func (s *Service) approveOneForkCIRun(
	ctx context.Context,
	resolved *resolvedServiceClient,
	approver ForkWorkflowRunApprover,
	pr *TaskPR,
	freshPR *PR,
	candidate forkCICandidate,
) error {
	if err := s.revalidateForkCIApproval(ctx, pr, freshPR.HeadSHA); err != nil {
		return err
	}
	claim := ForkCIApprovalClaim{
		WorkspaceID: pr.WorkspaceID, Owner: pr.Owner, Repo: pr.Repo,
		RunID: candidate.run.ID, RunAttempt: candidate.attempt, HeadSHA: freshPR.HeadSHA,
		TaskID: pr.TaskID, RepositoryID: pr.RepositoryID, PRNumber: pr.PRNumber,
	}
	claimed, err := s.store.ClaimForkCIApproval(ctx, claim)
	if err != nil {
		return err
	}
	if !claimed {
		return nil
	}
	if err := s.revalidateForkCIApproval(ctx, pr, freshPR.HeadSHA); err != nil {
		_ = s.store.ReleaseForkCIApprovalClaim(context.WithoutCancel(ctx), claim)
		if errors.Is(err, errForkCIApprovalNotAuthorized) {
			return nil
		}
		return err
	}
	if err := approver.ApproveForkWorkflowRun(ctx, pr.Owner, pr.Repo, candidate.run.ID); err != nil {
		return s.handleForkCIRunDispatchFailure(ctx, pr, claim, candidate, err)
	}
	if err := s.store.CompleteForkCIApproval(
		context.WithoutCancel(ctx), claim, ForkCIApprovalStateApproved, "",
	); err != nil {
		s.logger.Debug("record approved fork CI run", zap.Error(err))
	}
	cleared, clearErr := s.store.ClearTaskCIForkCIApprovalErrorForRun(
		context.WithoutCancel(ctx), pr.TaskID, pr.RepositoryID, pr.PRNumber,
		candidate.run.ID, candidate.attempt, freshPR.HeadSHA,
	)
	if clearErr != nil {
		s.logger.Debug("clear approved fork CI error", zap.Error(clearErr))
	}
	if cleared {
		s.publishTaskCIOptionsState(context.WithoutCancel(ctx), pr.TaskID)
	}
	s.invalidateWorkflowAttentionForResolvedPR(resolved, pr.Owner, pr.Repo, pr.PRNumber, pr.HeadSHA)
	return nil
}

func (s *Service) handleForkCIRunDispatchFailure(
	ctx context.Context, pr *TaskPR, claim ForkCIApprovalClaim, candidate forkCICandidate, err error,
) error {
	if errors.Is(err, ErrForkCIApprovalDeferred) {
		if releaseErr := s.store.ReleaseForkCIApprovalClaim(context.WithoutCancel(ctx), claim); releaseErr != nil {
			s.logger.Debug("release deferred fork CI approval claim", zap.Error(releaseErr))
		}
		return err
	}
	if completeErr := s.store.CompleteForkCIApproval(
		context.WithoutCancel(ctx), claim, ForkCIApprovalStateFailed, "",
	); completeErr != nil {
		s.logger.Debug("record failed fork CI approval", zap.Error(completeErr))
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return s.recordForkCIApprovalFailure(ctx, pr, forkCIApprovalErrorCode(err), WorkflowAttentionRun{
		RunID: candidate.run.ID, RunAttempt: candidate.attempt, Name: candidate.run.Name,
		URL: candidate.run.HTMLURL, Reason: workflowAttentionApprovalRequiredReason,
	}, err)
}

// startForkCIPolicyRefresh runs the post-save refresh outside the synchronous
// event bus so a workflow save does not wait for provider reads.
func (s *Service) startForkCIPolicyRefresh(workflowID string, enabled bool) {
	if s == nil || s.stopCtx == nil || s.getWorkflowPolicyReader() == nil {
		return
	}
	s.bgMu.Lock()
	if s.bgStopped {
		s.bgMu.Unlock()
		return
	}
	s.bgWG.Add(1)
	s.bgMu.Unlock()
	go func() {
		defer s.bgWG.Done()
		ctx, cancel := context.WithTimeout(s.stopCtx, 2*time.Minute)
		defer cancel()
		s.RefreshForkCIApprovalPolicyForWorkflow(ctx, workflowID, enabled)
	}()
}

// RefreshForkCIApprovalPolicyForWorkflow refreshes linked PRs after the
// workflow switch changes. Enabling also re-syncs and approves already-waiting
// runs through the same evaluation the normal worker uses.
func (s *Service) RefreshForkCIApprovalPolicyForWorkflow(ctx context.Context, workflowID string, enabled bool) {
	reader := s.getWorkflowPolicyReader()
	if reader == nil || s.store == nil {
		return
	}
	workflow, err := reader.GetWorkflow(ctx, workflowID)
	if err != nil || workflow == nil {
		return
	}
	tasks, err := reader.ListTasks(ctx, workflowID)
	if err != nil {
		s.logger.Debug("list workflow tasks for fork CI refresh failed", zap.Error(err))
		return
	}
	prsByTask, err := s.loadForkCIWorkflowTaskPRs(ctx, tasks)
	if err != nil {
		s.logger.Debug("list workflow PR links for fork CI refresh failed", zap.Error(err))
		return
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].ID < tasks[j].ID })
	for _, task := range tasks {
		if task == nil || task.ArchivedAt != nil || !hasOpenTaskPR(prsByTask[task.ID]) {
			continue
		}
		s.publishTaskCIOptionsState(ctx, task.ID)
		if enabled {
			s.recheckForkCIApprovalsForTask(ctx, task.ID)
		}
	}
}

func (s *Service) loadForkCIWorkflowTaskPRs(
	ctx context.Context, tasks []*taskmodels.Task,
) (map[string][]*TaskPR, error) {
	taskIDs := make([]string, 0, len(tasks))
	for _, task := range tasks {
		if task != nil && task.ArchivedAt == nil {
			taskIDs = append(taskIDs, task.ID)
		}
	}
	prsByTask := make(map[string][]*TaskPR, len(taskIDs))
	for _, chunk := range chunkRefs(taskIDs, 500) {
		rows, err := s.store.ListTaskPRsByTaskIDs(ctx, chunk)
		if err != nil {
			return nil, err
		}
		for taskID, prs := range rows {
			prsByTask[taskID] = prs
		}
	}
	return prsByTask, nil
}

func hasOpenTaskPR(prs []*TaskPR) bool {
	for _, pr := range prs {
		if pr == nil || pr.DetachedAt != nil || IsObservationTaskPR(pr) {
			continue
		}
		state := strings.ToLower(strings.TrimSpace(pr.State))
		if state != "closed" && state != "merged" {
			return true
		}
	}
	return false
}

func (s *Service) recheckForkCIApprovalsForTask(ctx context.Context, taskID string) {
	detached, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	prs, syncErr := s.TriggerPRSyncAll(detached, taskID)
	if syncErr != nil {
		s.logger.Debug("recheck fork CI after workflow save failed",
			zap.String("task_id", taskID), zap.Error(syncErr))
	}
	for _, pr := range prs {
		if pr == nil || IsObservationTaskPR(pr) || !forkCIApprovalHoldsForCurrentHead(pr) {
			continue
		}
		s.recheckForkCIApprovalForPR(detached, pr)
	}
}

func (s *Service) recheckForkCIApprovalForPR(ctx context.Context, pr *TaskPR) {
	approvalCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	err := s.ApproveForkCIForTaskPR(approvalCtx, pr.TaskID, pr.RepositoryID, pr.PRNumber)
	if err == nil {
		return
	}
	var approvalErr *ForkCIApprovalError
	if errors.As(err, &approvalErr) {
		s.logger.Debug("approve held fork CI after workflow save failed",
			zap.String("task_id", pr.TaskID),
			zap.String("reason", approvalErr.Code),
			zap.Int64("run_id", approvalErr.RunID))
		return
	}
	if !errors.Is(err, ErrForkCIApprovalDeferred) && !errors.Is(err, errForkCIApprovalNotAuthorized) {
		s.logger.Debug("approve held fork CI after workflow save failed",
			zap.String("task_id", pr.TaskID),
			zap.String("reason", "unavailable"))
	}
}
