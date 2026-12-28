package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

type completionRunNode struct {
	ID         string
	RunAttempt int
	File       struct{ Path, RepositoryName, RepositoryFileURL string }
}

// The first timeline page also identifies the immutable workflow files.
// Later pages must not replace the first observation of a run attempt.
type completionTimeline struct {
	GraphQLExecutor
	readThreads bool
	threads     *reviewThreadConnection
	ids         []string
	nodes       map[string]completionRunNode
}

func (t *completionTimeline) ExecuteGraphQL(ctx context.Context, query string, vars map[string]any, out any) error {
	if vars["after"] != nil {
		return t.GraphQLExecutor.ExecuteGraphQL(ctx, query, vars, out)
	}
	if t.readThreads {
		query = strings.Replace(query, "timelineItems(", "reviewThreads(first:100){totalCount nodes{isResolved} pageInfo{hasNextPage endCursor}} timelineItems(", 1)
	}
	if len(t.ids) > 0 {
		ids, _ := json.Marshal(t.ids)
		query = strings.TrimSuffix(query, "}") + " nodes(ids:" + string(ids) + "){... on WorkflowRun { id runAttempt file {path repositoryName repositoryFileUrl} }} }"
	}
	if err := t.GraphQLExecutor.ExecuteGraphQL(ctx, query, vars, out); err != nil {
		return err
	}
	data := out.(*pullRequestReadinessTimelineResponse).Data
	if data.Repository != nil && data.Repository.PullRequest != nil {
		t.threads = data.Repository.PullRequest.ReviewThreads
	}
	for _, node := range data.Nodes {
		t.nodes[node.ID] = node
	}
	return nil
}

type workflowFileKey struct{ owner, repo, path, revision string }
type completionProof struct {
	readThreads, threadsComplete bool
	unresolved                   int
	files                        map[workflowFileKey][]byte
	keys                         map[int64]workflowFileKey
	jobs                         map[runAttemptKey][]WorkflowJob
	epoch                        PullRequestReadinessEpoch
}

type runAttemptKey struct {
	id      int64
	attempt int
}

func (proof *completionProof) jobsFor(ctx context.Context, client Client, candidate *TaskPR, run WorkflowRun) ([]WorkflowJob, error) {
	key := runAttemptKey{run.ID, run.RunAttempt}
	if jobs, ok := proof.jobs[key]; ok {
		return jobs, nil
	}
	jobs, err := client.ListWorkflowRunJobs(ctx, candidate.Owner, candidate.Repo, run.ID, run.RunAttempt)
	if err == nil {
		proof.jobs[key] = jobs
	}
	return jobs, err
}

func (inputs workflowCompletionCIInputs) requiredRuns(pr *PR, checks []CheckRun) map[int64]WorkflowRun {
	needed := map[int64]WorkflowRun{}
	for _, rule := range inputs.inventory.RequiredChecks {
		if _, run, found := findCurrentRequiredCheck(pr, checks, inputs.workflowRuns, rule); found && run.ID > 0 {
			needed[run.ID] = run
		}
	}
	for _, rule := range inputs.inventory.RequiredWorkflows {
		if run, found := findCurrentRequiredWorkflow(pr, inputs.workflowRuns, rule); found {
			needed[run.ID] = run
		}
	}
	return needed
}

func (inputs workflowCompletionCIInputs) prepare(ctx context.Context, client Client, candidate *TaskPR, pr *PR, checks []CheckRun) error {
	needed := inputs.requiredRuns(pr, checks)
	exec, ok := client.(GraphQLExecutor)
	if !ok {
		return nil
	}
	timeline := &completionTimeline{readThreads: inputs.proof.readThreads, GraphQLExecutor: exec, nodes: map[string]completionRunNode{}}
	for _, run := range needed {
		if run.nodeID != "" && !strings.Contains(run.Path, "@") && run.Event != workflowEventPush {
			timeline.ids = append(timeline.ids, run.nodeID)
		}
	}
	epoch, err := readPullRequestReadinessEpoch(ctx, timeline, pr.RepoOwner, pr.RepoName, pr.Number, pr.CreatedAt, pr.Draft)
	if err != nil {
		return nil
	}
	inputs.proof.epoch = epoch
	if timeline.threads != nil && inputs.proof.readThreads {
		if err := inputs.proof.finishThreads(ctx, exec, pr, *timeline.threads); err != nil {
			return err
		}
	}
	return inputs.collectDefinitions(ctx, client, candidate, pr, timeline, needed)
}

func (inputs workflowCompletionCIInputs) collectDefinitions(ctx context.Context, client Client, candidate *TaskPR, pr *PR, timeline *completionTimeline, needed map[int64]WorkflowRun) error {
	var missing []workflowFileKey
	for _, run := range needed {
		key, valid := completionFileForRun(candidate, pr, run, timeline.nodes[run.nodeID], inputs.inventory.RequiredWorkflows)
		if !valid {
			continue
		}
		inputs.proof.keys[run.ID] = key
		if isForkApprovalGate(run) && isForkWorkflowRun(run, candidate.Owner, candidate.Repo) {
			continue
		}
		if _, cached := inputs.proof.files[key]; cached {
			continue
		}
		if strings.Contains(run.Path, "@") || run.Event == workflowEventPush {
			data, err := client.GetRepoFileContent(ctx, key.owner, key.repo, key.path, key.revision)
			if err != nil {
				return err
			}
			inputs.proof.files[key] = data
		} else {
			missing = append(missing, key)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return inputs.proof.loadFiles(ctx, timeline.GraphQLExecutor, missing)
}

func completionFileForRun(candidate *TaskPR, pr *PR, run WorkflowRun, node completionRunNode, rules []RequiredWorkflow) (workflowFileKey, bool) {
	path, revision, ok := splitWorkflowRunPath(run.Path)
	if !ok {
		return workflowFileKey{}, false
	}
	rule, ok := requiredWorkflowForRun(pr, path, rules)
	if !ok {
		return workflowFileKey{}, false
	}
	if revision != "" || run.Event == workflowEventPush {
		owner, repo, rev, valid := workflowDefinitionReadTarget(candidate, pr, run, rule, revision)
		if revision != "" && isWorkflowRevisionSHA(revision) && revision != rev {
			valid = false
		}
		return workflowFileKey{owner, repo, path, rev}, valid
	}
	return bareWorkflowFile(candidate, pr, run, node, path, rule)
}

func bareWorkflowFile(candidate *TaskPR, pr *PR, run WorkflowRun, node completionRunNode, path string, rule *RequiredWorkflow) (workflowFileKey, bool) {
	if !bareWorkflowNodeMatches(run, node, path) {
		return workflowFileKey{}, false
	}
	key, ok := bareWorkflowFileKey(node.File.RepositoryFileURL, candidate.GitHubHost, node.File.RepositoryName, path)
	if !ok || !requiredWorkflowPinMatches(rule, key) {
		return workflowFileKey{}, false
	}
	return key, workflowOriginMatches(candidate, pr, run, key)
}

func bareWorkflowNodeMatches(run WorkflowRun, node completionRunNode, path string) bool {
	return node.ID != "" && node.ID == run.nodeID && node.RunAttempt == run.RunAttempt && path == node.File.Path
}

func bareWorkflowFileKey(rawURL, host, repositoryName, path string) (workflowFileKey, bool) {
	u, err := url.Parse(workflowCompletionSafeProviderURL(rawURL, host))
	if err != nil || u.Host == "" || u.RawPath != "" {
		return workflowFileKey{}, false
	}
	parts := strings.SplitN(strings.TrimPrefix(u.Path, "/"), "/", 5)
	if len(parts) != 5 || parts[2] != "blob" || !isWorkflowRevisionSHA(parts[3]) || parts[4] != path || !strings.EqualFold(parts[0]+"/"+parts[1], repositoryName) {
		return workflowFileKey{}, false
	}
	return workflowFileKey{parts[0], parts[1], path, parts[3]}, true
}

func requiredWorkflowPinMatches(rule *RequiredWorkflow, key workflowFileKey) bool {
	return rule == nil || (rule.SHA == "" || rule.SHA == key.revision) &&
		(!isWorkflowRevisionSHA(rule.Ref) || rule.Ref == key.revision)
}

func workflowOriginMatches(candidate *TaskPR, pr *PR, run WorkflowRun, key workflowFileKey) bool {
	switch run.Event {
	case workflowEventPullRequest:
		return workflowRepoIdentityMatches(key.owner, key.repo, run.HeadRepoOwner, run.HeadRepoName) && run.HeadRepoID == pr.HeadRepoID && key.revision == pr.HeadSHA
	case workflowEventPullRequestTarget:
		for _, assoc := range run.PullRequests {
			if assoc.Number == pr.Number && assoc.baseRepoID == pr.BaseRepoID && assoc.baseSHA == key.revision && workflowRepoIdentityMatches(key.owner, key.repo, candidate.Owner, candidate.Repo) {
				return true
			}
		}
	}
	return false
}

func (proof *completionProof) loadFiles(ctx context.Context, exec GraphQLExecutor, keys []workflowFileKey) error {
	var q strings.Builder
	q.WriteString("query CompletionDefinitions {")
	for i, key := range keys {
		fmt.Fprintf(&q, " f%d: repository(owner:%q,name:%q){object(expression:%q){... on Blob {isTruncated text}}}", i, key.owner, key.repo, key.revision+":"+key.path)
	}
	q.WriteString("}")
	var response struct {
		Errors []graphQLError
		Data   map[string]struct {
			Object struct {
				Text        *string
				IsTruncated *bool
			}
		}
	}
	if err := exec.ExecuteGraphQL(ctx, q.String(), nil, &response); err != nil {
		return err
	}
	if len(response.Errors) > 0 {
		return nil
	}
	for i, key := range keys {
		blob := response.Data[fmt.Sprintf("f%d", i)].Object
		if blob.Text != nil && blob.IsTruncated != nil && !*blob.IsTruncated {
			proof.files[key] = []byte(*blob.Text)
		}
	}
	return nil
}

func newCompletionProof() *completionProof {
	return &completionProof{files: map[workflowFileKey][]byte{}, keys: map[int64]workflowFileKey{}, jobs: map[runAttemptKey][]WorkflowJob{}}
}

func (proof *completionProof) finishThreads(ctx context.Context, exec GraphQLExecutor, pr *PR, threads reviewThreadConnection) error {
	status := &PRStatus{UnresolvedReviewThreads: unresolvedReviewThreadCount(threads.Nodes)}
	if threads.PageInfo.HasNextPage {
		next, err := newReviewThreadContinuation(graphQLPRRef{Owner: pr.RepoOwner, Repo: pr.RepoName, Number: pr.Number}, threads, status)
		if err != nil {
			return err
		}
		if err = completeReviewThreadContinuations(ctx, exec, []reviewThreadContinuation{next}); err != nil {
			return err
		}
	} else {
		if threads.TotalCount != len(threads.Nodes) || threads.Nodes == nil {
			return nil
		}
		status.UnresolvedReviewThreadsPopulated = true
	}
	if !status.UnresolvedReviewThreadsPopulated {
		return nil
	}
	proof.unresolved = status.UnresolvedReviewThreads
	proof.threadsComplete = true
	return nil
}
