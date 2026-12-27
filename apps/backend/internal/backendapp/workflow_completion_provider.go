package backendapp

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/github"
	mcphandlers "github.com/kandev/kandev/internal/mcp/handlers"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

type workflowCompletionTaskReader interface {
	GetTask(context.Context, string) (*models.Task, error)
}

type workflowCompletionEvidenceProvider interface {
	ListTaskPRs(context.Context, []string) (map[string][]*github.TaskPR, error)
	ReadWorkflowCompletionProviderEvidence(
		context.Context,
		string,
		*github.TaskPR,
		github.CompletionPredicateInput,
	) (github.CompletionProviderEvidence, error)
}

type workflowCompletionCandidateReader interface {
	GetTaskChangeRequests(context.Context, string) (mcphandlers.TaskChangeRequestReadResponse, error)
}

type workflowCompletionEvidenceReader struct {
	tasks      workflowCompletionTaskReader
	provider   workflowCompletionEvidenceProvider
	candidates workflowCompletionCandidateReader
}

type workflowCompletionEvidenceRead struct {
	Result             github.CompletionEvidenceResult
	ChangeRequest      *github.TaskPR
	CandidateID        string
	CandidateUpdatedAt time.Time
	CandidateHead      string
	CandidateBase      string
	CandidateKnown     bool
}

func (r workflowCompletionEvidenceReader) Read(
	ctx context.Context,
	taskID string,
	conditions *wfmodels.CompletionConditions,
	selectedCandidateID string,
) (workflowCompletionEvidenceRead, error) {
	if conditions == nil {
		return workflowCompletionEvidenceRead{Result: github.CompletionEvidenceResult{Satisfied: true}}, nil
	}
	if err := conditions.Validate(); err != nil {
		return workflowCompletionEvidenceRead{Result: github.CompletionEvidenceResult{
			Reason: "policy_invalid", Expected: "a supported workflow completion policy",
			Observed: "workflow completion policy is invalid", Action: "repair_workflow_policy",
		}}, nil
	}
	if r.tasks == nil || r.provider == nil {
		return workflowCompletionEvidenceRead{Result: workflowCompletionReadUnavailable()}, nil
	}
	task, err := r.tasks.GetTask(ctx, strings.TrimSpace(taskID))
	if err != nil {
		return workflowCompletionEvidenceRead{}, err
	}
	if task == nil || strings.TrimSpace(task.WorkspaceID) == "" {
		return workflowCompletionEvidenceRead{Result: github.CompletionEvidenceResult{
			Reason: "candidate_unknown", Expected: string(conditions.State),
			Observed: "task workspace or linked change request is unavailable", Action: "link_change_request",
		}}, nil
	}
	candidate, candidateLink, result := r.selectCandidate(ctx, task, conditions.State, selectedCandidateID)
	if candidate == nil {
		if result.Link == "" {
			result.Link = candidateLink
		}
		return workflowCompletionEvidenceRead{Result: result}, nil
	}
	return r.readSelectedCandidate(ctx, task, conditions, candidate, candidateLink), nil
}

func (r workflowCompletionEvidenceReader) selectCandidate(
	ctx context.Context,
	task *models.Task,
	state wfmodels.CompletionRequestState,
	selectedCandidateID string,
) (*github.TaskPR, string, github.CompletionEvidenceResult) {
	if r.candidates != nil {
		return r.selectIndexedCandidate(ctx, task, state, selectedCandidateID)
	}
	byTask, err := r.provider.ListTaskPRs(ctx, []string{task.ID})
	if err != nil {
		return nil, "", workflowCompletionReadUnavailable()
	}
	if selectedCandidateID != "" {
		for _, candidate := range byTask[task.ID] {
			if candidate != nil && candidate.ID == selectedCandidateID && candidate.TaskID == task.ID &&
				candidate.WorkspaceID == task.WorkspaceID && candidate.DetachedAt == nil && strings.EqualFold(candidate.State, "open") {
				return candidate, workflowCompletionSafePRURL(candidate), github.CompletionEvidenceResult{}
			}
		}
		return nil, "", workflowCompletionUnknownCandidate(state, "selected linked change request is no longer available")
	}
	candidate, result := selectWorkflowCompletionCandidate(task, byTask[task.ID], state)
	return candidate, "", result
}

func (r workflowCompletionEvidenceReader) selectIndexedCandidate(
	ctx context.Context,
	task *models.Task,
	state wfmodels.CompletionRequestState,
	selectedCandidateID string,
) (*github.TaskPR, string, github.CompletionEvidenceResult) {
	requests, err := r.candidates.GetTaskChangeRequests(ctx, task.ID)
	if err != nil || !requests.Complete || requests.TaskID != task.ID {
		return nil, "", workflowCompletionReadUnavailable()
	}
	if selectedCandidateID != "" {
		return r.selectIndexedCandidateByID(ctx, task, state, selectedCandidateID, requests.ChangeRequests)
	}
	return r.selectUnselectedIndexedCandidate(ctx, task, state, requests.ChangeRequests)
}

func (r workflowCompletionEvidenceReader) selectIndexedCandidateByID(
	ctx context.Context,
	task *models.Task,
	state wfmodels.CompletionRequestState,
	selectedCandidateID string,
	requests []mcphandlers.TaskChangeRequest,
) (*github.TaskPR, string, github.CompletionEvidenceResult) {
	byTask, err := r.provider.ListTaskPRs(ctx, []string{task.ID})
	if err != nil {
		return nil, "", workflowCompletionReadUnavailable()
	}
	candidate := findWorkflowCompletionLinkedCandidate(byTask[task.ID], task, selectedCandidateID)
	if candidate == nil {
		return nil, "", workflowCompletionUnknownCandidate(state, "selected linked change request is no longer available")
	}
	selected := findWorkflowCompletionChangeRequest(requests, candidate)
	if selected == nil || selected.IdentityStatus != mcphandlers.TaskChangeRequestIdentityResolved ||
		!strings.EqualFold(selected.State, "open") || !strings.EqualFold(candidate.State, "open") {
		return nil, workflowCompletionSafePRURL(candidate), workflowCompletionUnknownCandidate(state, "selected change request is stale")
	}
	link := workflowCompletionSafeChangeRequestURL(selected.URL)
	if link == "" {
		link = workflowCompletionSafePRURL(candidate)
	}
	return candidate, link, github.CompletionEvidenceResult{}
}

func findWorkflowCompletionLinkedCandidate(
	linkedCandidates []*github.TaskPR,
	task *models.Task,
	selectedCandidateID string,
) *github.TaskPR {
	for _, candidate := range linkedCandidates {
		if candidate == nil || candidate.ID != selectedCandidateID || candidate.TaskID != task.ID ||
			candidate.WorkspaceID != task.WorkspaceID || candidate.DetachedAt != nil {
			continue
		}
		return candidate
	}
	return nil
}

func findWorkflowCompletionChangeRequest(
	requests []mcphandlers.TaskChangeRequest,
	candidate *github.TaskPR,
) *mcphandlers.TaskChangeRequest {
	for index := range requests {
		request := &requests[index]
		if !strings.EqualFold(strings.TrimSpace(request.Provider), mcphandlers.TaskChangeRequestProviderGitHub) ||
			request.RepositoryID == nil || *request.RepositoryID != candidate.RepositoryID || request.Number != candidate.PRNumber {
			continue
		}
		return request
	}
	return nil
}

func (r workflowCompletionEvidenceReader) selectUnselectedIndexedCandidate(
	ctx context.Context,
	task *models.Task,
	state wfmodels.CompletionRequestState,
	requests []mcphandlers.TaskChangeRequest,
) (*github.TaskPR, string, github.CompletionEvidenceResult) {
	selected, result := selectWorkflowCompletionChangeRequest(task, requests, state)
	if selected == nil {
		return nil, result.Link, result
	}
	link := workflowCompletionSafeChangeRequestURL(selected.URL)
	if !strings.EqualFold(strings.TrimSpace(selected.Provider), mcphandlers.TaskChangeRequestProviderGitHub) {
		return nil, link, github.CompletionEvidenceResult{
			Reason: "provider_unsupported", Expected: string(state),
			Observed: "selected change request provider does not expose the required completion evidence",
			Action:   "inspect_change_request", Link: link,
		}
	}
	byTask, err := r.provider.ListTaskPRs(ctx, []string{task.ID})
	if err != nil {
		result := workflowCompletionReadUnavailable()
		result.Link = link
		return nil, link, result
	}
	candidate, result := selectWorkflowCompletionCandidate(task, byTask[task.ID], state)
	if candidate != nil && (candidate.RepositoryID != *selected.RepositoryID || candidate.PRNumber != selected.Number) {
		result = workflowCompletionUnknownCandidate(state, "selected change request association is unavailable")
		result.Link = link
		return nil, link, result
	}
	return candidate, link, result
}

func (r workflowCompletionEvidenceReader) readSelectedCandidate(
	ctx context.Context,
	task *models.Task,
	conditions *wfmodels.CompletionConditions,
	candidate *github.TaskPR,
	candidateLink string,
) workflowCompletionEvidenceRead {
	predicate := github.CompletionPredicateInput{
		State:           string(conditions.State),
		RequiredCI:      conditions.RequiredCI,
		ResolvedThreads: conditions.ResolvedThreads,
		HumanApproval:   conditions.HumanApproval,
	}
	evidence, err := r.provider.ReadWorkflowCompletionProviderEvidence(ctx, task.WorkspaceID, candidate, predicate)
	if err != nil {
		link := workflowCompletionSafePRURL(candidate)
		if link == "" {
			link = candidateLink
		}
		return workflowCompletionEvidenceRead{
			ChangeRequest: candidate,
			Result: github.CompletionEvidenceResult{
				Reason: "provider_read_failed", Expected: "fresh authorized provider evidence",
				Observed: "provider evidence is unavailable", Action: "refresh_evidence", Link: link,
			},
		}
	}
	result := github.EvaluateCompletionEvidence(predicate, evidence)
	if result.Link == "" {
		result.Link = workflowCompletionSafePRURL(candidate)
		if result.Link == "" {
			result.Link = candidateLink
		}
	}
	return workflowCompletionEvidenceRead{
		Result:             result,
		ChangeRequest:      candidate,
		CandidateID:        candidate.ID,
		CandidateUpdatedAt: candidate.UpdatedAt,
		CandidateHead:      strings.TrimSpace(evidence.CandidateHeadSHA),
		CandidateBase:      strings.TrimSpace(evidence.CandidateBaseSHA),
		CandidateKnown:     evidence.CandidateKnown,
	}
}

func (r workflowCompletionEvidenceReader) VerifyWorkflowCompletion(
	ctx context.Context,
	taskID string,
	step *wfmodels.WorkflowStep,
	selectedCandidateID string,
) (orchestrator.WorkflowCompletionVerification, error) {
	read, err := r.Read(ctx, taskID, step.CompletionConditions, selectedCandidateID)
	if err != nil {
		return orchestrator.WorkflowCompletionVerification{}, err
	}
	return orchestrator.WorkflowCompletionVerification{
		Satisfied:          read.Result.Satisfied,
		Reason:             read.Result.Reason,
		Expected:           read.Result.Expected,
		Observed:           read.Result.Observed,
		Action:             read.Result.Action,
		Link:               read.Result.Link,
		CandidateID:        read.CandidateID,
		CandidateUpdatedAt: read.CandidateUpdatedAt,
		CandidateHead:      read.CandidateHead,
		CandidateBase:      read.CandidateBase,
		CandidateKnown:     read.CandidateKnown,
	}, nil
}

func selectWorkflowCompletionChangeRequest(
	task *models.Task,
	requests []mcphandlers.TaskChangeRequest,
	state wfmodels.CompletionRequestState,
) (*mcphandlers.TaskChangeRequest, github.CompletionEvidenceResult) {
	if task == nil || task.ID == "" || task.WorkspaceID == "" {
		return nil, workflowCompletionUnknownCandidate(state, "task identity is unavailable")
	}
	if len(requests) == 0 {
		return nil, workflowCompletionUnknownCandidate(state, "no linked change request was found")
	}
	if len(requests) > 1 {
		return nil, github.CompletionEvidenceResult{
			Reason: "candidate_ambiguous", Expected: "one authorized open change request",
			Observed: fmt.Sprintf("%d linked change requests match", len(requests)), Action: "select_change_request",
		}
	}
	request := requests[0]
	if strings.TrimSpace(request.Provider) == "" || request.RepositoryID == nil ||
		strings.TrimSpace(*request.RepositoryID) == "" || request.Number <= 0 ||
		request.IdentityStatus != mcphandlers.TaskChangeRequestIdentityResolved {
		return nil, workflowCompletionUnknownCandidate(state, "linked change request identity is incomplete")
	}
	if !strings.EqualFold(strings.TrimSpace(request.State), "open") {
		return nil, github.CompletionEvidenceResult{
			Reason: "candidate_not_open", Expected: "open change request", Observed: "change request is closed or merged",
			Action: "open_pull_request", Link: workflowCompletionSafeChangeRequestURL(request.URL),
		}
	}
	return &request, github.CompletionEvidenceResult{}
}

func workflowCompletionSafePRURL(candidate *github.TaskPR) string {
	if candidate == nil {
		return ""
	}
	identity, err := github.ParseGitHubPullRequestURLIdentity(candidate.PRURL)
	if err != nil {
		return ""
	}
	host, err := github.NormalizeGitHubRepositoryHost(candidate.GitHubHost)
	if err != nil || identity.Host != host || identity.Number != candidate.PRNumber ||
		!strings.EqualFold(identity.Owner, candidate.Owner) || !strings.EqualFold(identity.Repo, candidate.Repo) {
		return ""
	}
	return identity.URL
}

func workflowCompletionSafeChangeRequestURL(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed == nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.Host == "" ||
		parsed.User != nil || parsed.Opaque != "" {
		return ""
	}
	parsed.RawQuery = ""
	parsed.ForceQuery = false
	parsed.Fragment = ""
	parsed.RawFragment = ""
	return parsed.String()
}

func selectWorkflowCompletionCandidate(
	task *models.Task,
	linked []*github.TaskPR,
	state wfmodels.CompletionRequestState,
) (*github.TaskPR, github.CompletionEvidenceResult) {
	if task == nil || task.ID == "" || task.WorkspaceID == "" {
		return nil, workflowCompletionUnknownCandidate(state, "task identity is unavailable")
	}
	active := make([]*github.TaskPR, 0, len(linked))
	for _, candidate := range linked {
		if candidate == nil || candidate.DetachedAt != nil {
			continue
		}
		if reason := workflowCompletionCandidateIdentityError(task, candidate); reason != "" {
			return nil, workflowCompletionUnknownCandidate(state, reason)
		}
		active = append(active, candidate)
	}
	if len(active) == 0 {
		return nil, workflowCompletionUnknownCandidate(state, "no linked change request was found")
	}
	if len(active) > 1 {
		return nil, github.CompletionEvidenceResult{
			Reason: "candidate_ambiguous", Expected: "one authorized linked change request",
			Observed: fmt.Sprintf("%d linked change requests match", len(active)), Action: "select_change_request",
		}
	}
	return active[0], github.CompletionEvidenceResult{}
}

func workflowCompletionCandidateIdentityError(task *models.Task, candidate *github.TaskPR) string {
	if candidate.TaskID != task.ID || candidate.WorkspaceID != task.WorkspaceID ||
		strings.TrimSpace(candidate.RepositoryID) == "" || strings.TrimSpace(candidate.Owner) == "" ||
		strings.TrimSpace(candidate.Repo) == "" || candidate.PRNumber <= 0 {
		return "linked change request identity is incomplete"
	}
	if _, err := github.NormalizeGitHubRepositoryHost(candidate.GitHubHost); err != nil {
		return "linked change request host is invalid"
	}
	return ""
}

func workflowCompletionUnknownCandidate(state wfmodels.CompletionRequestState, observed string) github.CompletionEvidenceResult {
	return github.CompletionEvidenceResult{
		Reason: "candidate_unknown", Expected: string(state), Observed: observed, Action: "link_change_request",
	}
}

func workflowCompletionReadUnavailable() github.CompletionEvidenceResult {
	return github.CompletionEvidenceResult{
		Reason: "provider_read_failed", Expected: "fresh authorized provider evidence",
		Observed: "provider evidence is unavailable", Action: "refresh_evidence",
	}
}
