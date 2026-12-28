package github

import (
	"context"
	"encoding/hex"
	"errors"
	"net/url"
	"path"
	"slices"
	"strings"
)

func readWorkflowCompletionCIEvidence(
	ctx context.Context,
	resolved *resolvedServiceClient,
	candidate *TaskPR,
	pr *PR,
	evidence CompletionProviderEvidence,
	threads bool,
) (CompletionProviderEvidence, error) {
	if pr == nil {
		return evidence, nil
	}
	if err := workflowCompletionCIAuthorization(resolved); err != nil {
		evidence.CheckAccessDenied = errors.Is(err, ErrGitHubCapabilityDenied)
		return evidence, nil
	}
	inputs, available, err := readWorkflowCompletionCIInputs(ctx, resolved, candidate, pr)
	if err != nil {
		return CompletionProviderEvidence{}, err
	}
	if !available {
		return evidence, nil
	}
	evidence.CheckInventoryComplete = true
	evidence.CheckRegistrationKnown = true
	if len(inputs.inventory.RequiredChecks) == 0 && len(inputs.inventory.RequiredWorkflows) == 0 {
		if err := inputs.prepare(ctx, resolved.Client, candidate, pr, nil); err != nil {
			return CompletionProviderEvidence{}, err
		}
		evidence.CheckRegistrationProven = true
		stable, err := confirmWorkflowCompletionCISnapshot(ctx, resolved, candidate, pr, inputs, nil, true)
		evidence.CheckRegistrationProven = stable
		return evidence, err
	}
	inputs.proof.readThreads = threads
	checks, registered, err := readRequiredWorkflowCompletionChecks(ctx, resolved.Client, candidate, pr, inputs)
	if err != nil {
		return CompletionProviderEvidence{}, err
	}
	evidence.ThreadsComplete = inputs.proof.threadsComplete
	evidence.UnresolvedThreads = inputs.proof.unresolved
	evidence.Checks = append(evidence.Checks, checks...)
	stable, err := confirmWorkflowCompletionCISnapshot(ctx, resolved, candidate, pr, inputs, checks, registered)
	evidence.CheckRegistrationProven = registered && stable
	return evidence, err
}

func confirmWorkflowCompletionCISnapshot(
	ctx context.Context,
	resolved *resolvedServiceClient,
	candidate *TaskPR,
	initialPR *PR,
	initial workflowCompletionCIInputs,
	initialChecks []CompletionCheckEvidence,
	initialRegistered bool,
) (bool, error) {
	if !initialRegistered {
		return false, nil
	}
	if err := requireGitHubOperationCurrent(ctx); err != nil {
		return false, err
	}
	currentPR, err := resolved.Client.GetPR(ctx, candidate.Owner, candidate.Repo, candidate.PRNumber)
	if err != nil {
		return false, err
	}
	if !workflowCompletionPRSnapshotMatches(initialPR, currentPR) {
		return false, nil
	}
	current, available, err := readWorkflowCompletionCIInputs(ctx, resolved, candidate, currentPR)
	if err != nil || !available {
		return false, err
	}
	if !workflowCompletionRuleInventoriesEqual(initial.inventory, current.inventory) {
		return false, nil
	}
	current.proof.files = initial.proof.files
	current.proof.readThreads = initial.proof.readThreads
	currentChecks, currentRegistered, err := readRequiredWorkflowCompletionChecks(ctx, resolved.Client, candidate, currentPR, current)
	if err != nil || !currentRegistered {
		return false, err
	}
	return initial.proof.threadsComplete == current.proof.threadsComplete && initial.proof.unresolved == current.proof.unresolved && initial.proof.epoch == current.proof.epoch && slices.Equal(initialChecks, currentChecks), nil
}

func workflowCompletionPRSnapshotMatches(initial, current *PR) bool {
	return initial != nil && current != nil && workflowCompletionPRIdentityMatches(initial, current) &&
		workflowCompletionPRStateMatches(initial, current) && workflowCompletionPRHeadMatches(initial, current) &&
		workflowCompletionPRBaseMatches(initial, current) && workflowCompletionPRAuthorMatches(initial, current)
}

func workflowCompletionPRIdentityMatches(initial, current *PR) bool {
	return initial.Number == current.Number && strings.EqualFold(initial.RepoOwner, current.RepoOwner) &&
		strings.EqualFold(initial.RepoName, current.RepoName)
}

func workflowCompletionPRStateMatches(initial, current *PR) bool {
	return strings.EqualFold(initial.State, current.State) && initial.Draft == current.Draft &&
		initial.IsDraftObserved == current.IsDraftObserved && initial.CreatedAt.Equal(current.CreatedAt)
}

func workflowCompletionPRHeadMatches(initial, current *PR) bool {
	return initial.HeadSHA == current.HeadSHA && initial.HeadBranch == current.HeadBranch && initial.HeadRepoID == current.HeadRepoID
}

func workflowCompletionPRBaseMatches(initial, current *PR) bool {
	initialBaseSHA := strings.TrimSpace(initial.BaseSHA)
	currentBaseSHA := strings.TrimSpace(current.BaseSHA)
	return initialBaseSHA != "" && initialBaseSHA == currentBaseSHA &&
		initial.BaseBranch == current.BaseBranch && initial.BaseRepoID == current.BaseRepoID &&
		strings.EqualFold(initial.BaseRepoOwner, current.BaseRepoOwner) &&
		strings.EqualFold(initial.BaseRepoName, current.BaseRepoName) &&
		initial.BaseDefaultBranch == current.BaseDefaultBranch
}

func workflowCompletionPRAuthorMatches(initial, current *PR) bool {
	return initial.AuthorID == current.AuthorID && initial.AuthorLogin == current.AuthorLogin
}

func workflowCompletionRuleInventoriesEqual(initial, current WorkflowCompletionRuleInventory) bool {
	return slices.Equal(canonicalRequiredStatusChecks(initial.RequiredChecks), canonicalRequiredStatusChecks(current.RequiredChecks)) &&
		slices.Equal(canonicalRequiredWorkflows(initial.RequiredWorkflows), canonicalRequiredWorkflows(current.RequiredWorkflows))
}

type workflowCompletionCIInputs struct {
	proof        *completionProof
	inventory    WorkflowCompletionRuleInventory
	checkRuns    []CheckRun
	workflowRuns []WorkflowRun
}

func readWorkflowCompletionCIInputs(
	ctx context.Context,
	resolved *resolvedServiceClient,
	candidate *TaskPR,
	pr *PR,
) (workflowCompletionCIInputs, bool, error) {
	reader, ok := resolved.Client.(WorkflowCompletionRuleInventoryReader)
	if !ok {
		return workflowCompletionCIInputs{}, false, nil
	}
	inventory, err := reader.FetchWorkflowCompletionRuleInventory(
		ctx, candidate.Owner, candidate.Repo, pr.BaseBranch, pr.BaseDefaultBranch,
	)
	if err != nil {
		return workflowCompletionCIInputs{}, false, err
	}
	checkCtx := withWorkflowCompletionRequiredStatusChecks(ctx, inventory.RequiredChecks)
	checkRuns, err := resolved.Client.ListCheckRuns(checkCtx, candidate.Owner, candidate.Repo, pr.HeadSHA)
	if err != nil {
		return workflowCompletionCIInputs{}, false, err
	}
	if err := resolveStatusProducers(ctx, resolved.Client, checkRuns, inventory.RequiredChecks); err != nil {
		return workflowCompletionCIInputs{}, false, err
	}
	workflowRuns, err := resolved.Client.ListWorkflowRuns(ctx, candidate.Owner, candidate.Repo, pr.HeadSHA)
	if err != nil {
		return workflowCompletionCIInputs{}, false, err
	}
	return workflowCompletionCIInputs{proof: newCompletionProof(), inventory: inventory, checkRuns: checkRuns, workflowRuns: workflowRuns}, true, nil
}

func readRequiredWorkflowCompletionChecks(
	ctx context.Context,
	client Client,
	candidate *TaskPR,
	pr *PR,
	inputs workflowCompletionCIInputs,
) ([]CompletionCheckEvidence, bool, error) {
	checks := selectWorkflowCompletionChecks(pr, inputs.checkRuns, inputs.workflowRuns)
	if inputs.proof == nil {
		inputs.proof = newCompletionProof()
	}
	if err := inputs.prepare(ctx, client, candidate, pr, checks); err != nil {
		return nil, false, err
	}
	epoch := inputs.proof.epoch
	evidence := make([]CompletionCheckEvidence, 0, len(inputs.inventory.RequiredChecks)+len(inputs.inventory.RequiredWorkflows))
	registered := true
	for _, required := range inputs.inventory.RequiredChecks {
		check, proven, err := readRequiredStatusCheckEvidence(ctx, client, candidate, pr, checks, inputs, required, epoch)
		if err != nil {
			return nil, false, err
		}
		if !proven {
			registered = false
			continue
		}
		evidence = append(evidence, check)
	}
	for _, required := range inputs.inventory.RequiredWorkflows {
		check, proven, err := readRequiredWorkflowEvidence(ctx, client, candidate, pr, inputs, required)
		if err != nil {
			return nil, false, err
		}
		if !proven {
			registered = false
			continue
		}
		evidence = append(evidence, check)
	}
	return evidence, registered, nil
}

func selectWorkflowCompletionChecks(pr *PR, checks []CheckRun, runs []WorkflowRun) []CheckRun {
	return selectCurrentPRChecks(pr, checks, runs).Checks
}

func readRequiredStatusCheckEvidence(
	ctx context.Context,
	client Client,
	candidate *TaskPR,
	pr *PR,
	checks []CheckRun,
	inputs workflowCompletionCIInputs,
	required RequiredStatusCheck,
	epoch PullRequestReadinessEpoch,
) (CompletionCheckEvidence, bool, error) {
	check, run, found := findCurrentRequiredCheck(pr, checks, inputs.workflowRuns, required)
	if !found {
		return CompletionCheckEvidence{}, false, nil
	}
	if check.Source == checkSourceStatusContext {
		evidence, proven, err := completionCheckFromStatusContext(pr, check, required, epoch)
		if proven {
			if evidence.Status == checkStatusInProgress {
				evidence.Status = checkStatusPending
			}
			evidence.Link = workflowCompletionSafeProviderURL(check.HTMLURL, candidate.GitHubHost)
			evidence.Held = workflowCompletionRunIsHeld(check.Status, check.Conclusion, "", "")
		}
		return evidence, proven, err
	}
	proven, err := proveWorkflowRunRegistration(
		ctx, client, candidate, pr, inputs, run, &check,
	)
	if err != nil || !proven {
		return CompletionCheckEvidence{}, false, err
	}
	return inputs.proof.runEvidence(ctx, client, candidate, run, required.Context, &check), true, nil
}

func completionCheckFromStatusContext(
	pr *PR,
	check CheckRun,
	required RequiredStatusCheck,
	epoch PullRequestReadinessEpoch,
) (CompletionCheckEvidence, bool, error) {
	if !currentCommitStatusIsProven(pr, check, required) || !statusContextBelongsToReadinessEpoch(epoch, check) {
		return CompletionCheckEvidence{}, false, nil
	}
	return CompletionCheckEvidence{
		checkID: check.ID, appID: check.AppID, creatorID: check.creator.ID, Name: required.Context, Status: check.Status, Conclusion: check.Conclusion, Required: true, Current: true,
	}, true, nil
}

// statusContextBelongsToReadinessEpoch requires promotion evidence for legacy
// commit statuses. Without a trusted head-only producer, a status created
// before a ready event cannot prove registration for the current epoch.
func statusContextBelongsToReadinessEpoch(epoch PullRequestReadinessEpoch, check CheckRun) bool {
	if !epoch.Known || epoch.StartedAt.IsZero() || strings.TrimSpace(epoch.EventID) == "" ||
		check.StartedAt == nil || check.StartedAt.IsZero() {
		return false
	}
	return strings.HasPrefix(epoch.EventID, "created:") && !check.StartedAt.Before(epoch.StartedAt)
}

func readRequiredWorkflowEvidence(
	ctx context.Context,
	client Client,
	candidate *TaskPR,
	pr *PR,
	inputs workflowCompletionCIInputs,
	required RequiredWorkflow,
) (CompletionCheckEvidence, bool, error) {
	run, found := findCurrentRequiredWorkflow(pr, inputs.workflowRuns, required)
	if !found {
		return CompletionCheckEvidence{}, false, nil
	}
	if isForkApprovalGate(run) && isForkWorkflowRun(run, candidate.Owner, candidate.Repo) {
		if !pinnedForkHold(pr, run, required, inputs.proof.keys[run.ID]) {
			return CompletionCheckEvidence{}, false, nil
		}
		jobs, err := inputs.proof.jobsFor(ctx, client, candidate, run)
		if err != nil {
			return CompletionCheckEvidence{}, false, err
		}
		if len(jobs) == 0 {
			hold := inputs.proof.runEvidence(ctx, client, candidate, run, required.Path, nil)
			hold.holdReason = "workflow_approval_required"
			return hold, true, nil
		}
	}
	proven, err := proveWorkflowRunRegistration(
		ctx, client, candidate, pr, inputs, run, nil,
	)
	if err != nil || !proven {
		return CompletionCheckEvidence{}, false, err
	}
	return inputs.proof.runEvidence(ctx, client, candidate, run, required.Path, nil), true, nil
}

func pinnedForkHold(pr *PR, run WorkflowRun, rule RequiredWorkflow, key workflowFileKey) bool {
	pin := rule.SHA
	if pin == "" {
		pin = rule.Ref
	}
	return isWorkflowRevisionSHA(pin) && key.revision == pin && key.path == rule.Path &&
		run.HeadRepoID == pr.HeadRepoID && run.HeadBranch == pr.HeadBranch &&
		workflowRunHasExactCandidate(run, pr.Number, pr.HeadSHA, pr.HeadBranch, pr.HeadRepoID)
}

func workflowCompletionRunIsHeld(checkStatus, checkConclusion, runStatus, runConclusion string) bool {
	isHeld := func(value string) bool {
		value = strings.TrimSpace(value)
		return strings.EqualFold(value, workflowStatusWaiting) || strings.EqualFold(value, "action_required")
	}
	return isHeld(checkStatus) || isHeld(checkConclusion) || isHeld(runStatus) || isHeld(runConclusion)
}

func workflowCompletionSafeProviderURL(raw, expectedHost string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed == nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.Host == "" ||
		parsed.User != nil || parsed.Opaque != "" {
		return ""
	}
	expected, err := NormalizeGitHubRepositoryHost(expectedHost)
	if err != nil {
		return ""
	}
	actual, err := NormalizeGitHubRepositoryHost(parsed.Scheme + "://" + parsed.Host)
	if err != nil || actual != expected {
		return ""
	}
	parsed.RawQuery = ""
	parsed.ForceQuery = false
	parsed.Fragment = ""
	parsed.RawFragment = ""
	return parsed.String()
}

func workflowCompletionCIAuthorization(resolved *resolvedServiceClient) error {
	for _, capability := range []GitHubAppCapability{CapabilityRepositoryRead, CapabilityChecksRead, CapabilityStatusesRead, CapabilityActionsRead, CapabilityBranchProtectionRead} {
		if err := requireGitHubCapability(resolved, capability); err != nil {
			return err
		}
	}
	return nil
}

func findCurrentRequiredCheck(
	pr *PR,
	checks []CheckRun,
	runs []WorkflowRun,
	required RequiredStatusCheck,
) (CheckRun, WorkflowRun, bool) {
	var matches []CheckRun
	for _, check := range checks {
		if !workflowCompletionCheckMatchesRequired(check, required) {
			continue
		}
		matches = append(matches, check)
	}
	if len(matches) != 1 {
		return CheckRun{}, WorkflowRun{}, false
	}
	if matches[0].Source == checkSourceStatusContext {
		return matches[0], WorkflowRun{}, true
	}
	run, found := latestWorkflowRunByID(runs, matches[0].WorkflowRunID)
	if !found || !workflowRunMatchesForCheckSelection(run, pr) || run.HeadSHA != pr.HeadSHA {
		return CheckRun{}, WorkflowRun{}, false
	}
	return matches[0], run, true
}

func workflowCompletionCheckMatchesRequired(check CheckRun, required RequiredStatusCheck) bool {
	if check.Name != required.Context || check.ID <= 0 {
		return false
	}
	switch check.Source {
	case checkSourceCheckRun:
		return check.AppID > 0 && (required.AppID == 0 || required.AppID == check.AppID) &&
			check.CheckSuiteID > 0 && check.WorkflowRunID > 0
	case checkSourceStatusContext:
		return required.AppID == 0 || check.AppID == required.AppID
	default:
		return false
	}
}

// currentCommitStatusIsProven accepts a legacy status only from the exact head
// commit queried by the provider and when its identity and timestamps are known.
func currentCommitStatusIsProven(pr *PR, check CheckRun, required RequiredStatusCheck) bool {
	if pr == nil || pr.HeadSHA == "" || check.CommitRef != pr.HeadSHA || check.Source != checkSourceStatusContext || check.ID <= 0 ||
		!workflowCompletionCheckMatchesRequired(check, required) || check.StartedAt == nil || check.StartedAt.IsZero() {
		return false
	}
	if strings.EqualFold(check.Status, checkStatusCompleted) {
		return check.CompletedAt != nil && !check.CompletedAt.IsZero()
	}
	return strings.EqualFold(check.Status, checkStatusInProgress)
}

func latestWorkflowRunByID(runs []WorkflowRun, id int64) (WorkflowRun, bool) {
	var latest *WorkflowRun
	for i := range runs {
		candidate := &runs[i]
		if candidate.ID != id || candidate.RunAttempt <= 0 {
			continue
		}
		if latest == nil || workflowRunNewer(*candidate, *latest) {
			latest = candidate
			continue
		}
		if candidate.RunAttempt == latest.RunAttempt && candidate.UpdatedAt.Equal(latest.UpdatedAt) &&
			(candidate.HeadSHA != latest.HeadSHA || candidate.Path != latest.Path || candidate.Status != latest.Status ||
				candidate.Conclusion != latest.Conclusion) {
			return WorkflowRun{}, false
		}
	}
	if latest == nil {
		return WorkflowRun{}, false
	}
	return *latest, true
}

func findCurrentRequiredWorkflow(pr *PR, runs []WorkflowRun, required RequiredWorkflow) (WorkflowRun, bool) {
	if pr == nil || required.RepositoryID <= 0 || required.RepositoryID != pr.BaseRepoID || strings.TrimSpace(required.Path) == "" {
		return WorkflowRun{}, false
	}
	var matches []WorkflowRun
	for _, run := range runs {
		path, _, ok := splitWorkflowRunPath(run.Path)
		if !ok || path != required.Path || !workflowRunMatchesForCheckSelection(run, pr) || run.RunAttempt <= 0 {
			continue
		}
		matches = append(matches, run)
	}
	if len(matches) == 0 {
		return WorkflowRun{}, false
	}
	latest := matches[0]
	for _, candidate := range matches[1:] {
		if workflowRunNewer(candidate, latest) {
			latest = candidate
		}
	}
	verified, found := latestWorkflowRunByID(runs, latest.ID)
	return verified, found && verified.RunAttempt == latest.RunAttempt
}

func proveWorkflowRunRegistration(ctx context.Context, client Client, candidate *TaskPR, pr *PR, inputs workflowCompletionCIInputs, run WorkflowRun, check *CheckRun) (bool, error) {
	proof := inputs.proof
	epoch := proof.epoch
	key, ok := proof.keys[run.ID]
	headPush := strings.TrimSpace(run.Event) == workflowEventPush
	if !ok || !latestWorkflowRunAttempt(run, inputs.workflowRuns) || (!epoch.Known && !headPush) ||
		run.CreatedAt.IsZero() || run.CreatedAt.Before(pr.CreatedAt) {
		return false, nil
	}
	content := proof.files[key]
	revision := key.revision
	definition, err := ParseWorkflowTriggerDefinition(content)
	if err != nil {
		return false, nil
	}
	if check != nil {
		jobs, err := proof.jobsFor(ctx, client, candidate, run)
		if err != nil || !requiredCheckRunHasCurrentJob(jobs, *check) {
			return false, err
		}
	}
	trigger := EvaluateWorkflowTriggerEvidence(WorkflowTriggerEvidenceInput{
		WorkflowID: run.WorkflowID, DefinitionRevision: revision, DefinitionRevisionProven: true,
		Definition: definition, Run: run, LatestAttempt: true,
		PullRequestNumber: pr.Number, HeadSHA: pr.HeadSHA, HeadBranch: pr.HeadBranch,
		BaseBranch: pr.BaseBranch, HeadRepositoryID: pr.HeadRepoID,
		ReadyEpochKnown: epoch.Known, ReadyEpochStartedAt: epoch.StartedAt, ReadyEpochEventID: epoch.EventID,
	})
	return trigger.Known && trigger.Registered, nil
}

func requiredWorkflowForRun(pr *PR, path string, workflows []RequiredWorkflow) (*RequiredWorkflow, bool) {
	var matched *RequiredWorkflow
	for i := range workflows {
		workflow := &workflows[i]
		if workflow.RepositoryID != pr.BaseRepoID || workflow.Path != path {
			continue
		}
		if matched != nil && *matched != *workflow {
			return nil, false
		}
		matched = workflow
	}
	return matched, true
}

func workflowDefinitionReadTarget(
	candidate *TaskPR,
	pr *PR,
	run WorkflowRun,
	required *RequiredWorkflow,
	pathRevision string,
) (string, string, string, bool) {
	if candidate == nil || pr == nil {
		return "", "", "", false
	}
	if strings.EqualFold(run.Event, workflowEventPush) {
		if run.HeadRepoID != pr.HeadRepoID || run.HeadRepoOwner == "" || run.HeadRepoName == "" || !isWorkflowRevisionSHA(run.HeadSHA) {
			return "", "", "", false
		}
		return run.HeadRepoOwner, run.HeadRepoName, run.HeadSHA, true
	}
	if required != nil {
		if required.RepositoryID != pr.BaseRepoID {
			return "", "", "", false
		}
		if isWorkflowRevisionSHA(required.SHA) {
			return candidate.Owner, candidate.Repo, required.SHA, true
		}
		if isWorkflowRevisionSHA(required.Ref) {
			return candidate.Owner, candidate.Repo, required.Ref, true
		}
	}
	if isWorkflowRevisionSHA(pathRevision) {
		return candidate.Owner, candidate.Repo, pathRevision, true
	}
	return "", "", "", false
}

func latestWorkflowRunAttempt(run WorkflowRun, runs []WorkflowRun) bool {
	if run.ID <= 0 || run.RunAttempt <= 0 {
		return false
	}
	latest, found := latestWorkflowRunByID(runs, run.ID)
	return found && latest.RunAttempt == run.RunAttempt
}

func requiredCheckRunHasCurrentJob(jobs []WorkflowJob, check CheckRun) bool {
	matches := 0
	for _, job := range jobs {
		if job.CheckRunID != check.ID {
			continue
		}
		matches++
		if !strings.EqualFold(job.Status, check.Status) || !strings.EqualFold(job.Conclusion, check.Conclusion) {
			return false
		}
	}
	return matches == 1
}

func splitWorkflowRunPath(value string) (string, string, bool) {
	value = strings.TrimSpace(value)
	separator := strings.LastIndex(value, "@")
	if separator == 0 || separator == len(value)-1 {
		return "", "", false
	}
	workflowPath, revision := value, ""
	if separator > 0 {
		workflowPath, revision = value[:separator], value[separator+1:]
	}
	cleanPath := path.Clean(workflowPath)
	if cleanPath != workflowPath || strings.HasPrefix(cleanPath, "/") ||
		!strings.HasPrefix(cleanPath, ".github/workflows/") ||
		(!strings.HasSuffix(cleanPath, ".yml") && !strings.HasSuffix(cleanPath, ".yaml")) {
		return "", "", false
	}
	return cleanPath, revision, true
}

func isWorkflowRevisionSHA(value string) bool {
	if len(value) != 40 && len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}
