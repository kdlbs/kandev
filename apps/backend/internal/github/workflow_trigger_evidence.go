package github

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const workflowTriggerDefinitionLimit = 1 << 20

type WorkflowTriggerEvent struct {
	Types          []string
	Branches       []string
	BranchesIgnore []string
	Unsupported    bool
}

type WorkflowTriggerDefinition struct {
	Events map[string]WorkflowTriggerEvent
}

type WorkflowTriggerEvidenceInput struct {
	WorkflowID               int64
	DefinitionRevision       string
	DefinitionRevisionProven bool
	Definition               WorkflowTriggerDefinition
	Run                      WorkflowRun
	LatestAttempt            bool
	PullRequestNumber        int
	HeadSHA                  string
	HeadBranch               string
	BaseBranch               string
	HeadRepositoryID         int64
	ReadyEpochKnown          bool
	ReadyEpochStartedAt      time.Time
	ReadyEpochEventID        string
}

type WorkflowTriggerEvidenceResult struct {
	Known      bool
	Registered bool
	Reason     string
}

type PullRequestReadinessEpoch struct {
	Known     bool
	StartedAt time.Time
	EventID   string
}

const workflowReadinessTimelinePageLimit = 20

const pullRequestReadinessTimelineQuery = `query ReadPullRequestReadinessEpoch($owner: String!, $repo: String!, $number: Int!, $after: String) {
	repository(owner: $owner, name: $repo) {
		pullRequest(number: $number) {
			timelineItems(first: 100, after: $after, itemTypes: [READY_FOR_REVIEW_EVENT, CONVERT_TO_DRAFT_EVENT]) {
				nodes {
					__typename
					... on ReadyForReviewEvent { id createdAt }
					... on ConvertToDraftEvent { id createdAt }
				}
				pageInfo { hasNextPage endCursor }
			}
		}
	}
}`

type pullRequestReadinessTimelineResponse struct {
	Errors []graphQLError `json:"errors"`
	Data   struct {
		Nodes      []completionRunNode `json:"nodes"`
		Repository *struct {
			PullRequest *struct {
				ReviewThreads *reviewThreadConnection `json:"reviewThreads"`
				TimelineItems struct {
					Nodes    []pullRequestReadinessTimelineNode `json:"nodes"`
					PageInfo graphQLPageInfo                    `json:"pageInfo"`
				} `json:"timelineItems"`
			} `json:"pullRequest"`
		} `json:"repository"`
	} `json:"data"`
}

type pullRequestReadinessTimelineNode struct {
	Type      string    `json:"__typename"`
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
}

func readPullRequestReadinessEpoch(
	ctx context.Context,
	executor GraphQLExecutor,
	owner, repo string,
	number int,
	createdAt time.Time,
	currentDraft bool,
) (PullRequestReadinessEpoch, error) {
	if executor == nil || strings.TrimSpace(owner) == "" || strings.TrimSpace(repo) == "" || number <= 0 {
		return PullRequestReadinessEpoch{}, fmt.Errorf("pull request readiness timeline identity is incomplete")
	}
	if currentDraft {
		return PullRequestReadinessEpoch{}, nil
	}
	events, err := readPullRequestReadinessEvents(ctx, executor, owner, repo, number)
	if err != nil {
		return PullRequestReadinessEpoch{}, err
	}
	return latestPullRequestReadinessEpoch(events, number, createdAt)
}

func readPullRequestReadinessEvents(
	ctx context.Context,
	executor GraphQLExecutor,
	owner, repo string,
	number int,
) ([]pullRequestReadinessTimelineNode, error) {
	var events []pullRequestReadinessTimelineNode
	cursor := ""
	seen := make(map[string]struct{})
	for page := 0; page < workflowReadinessTimelinePageLimit; page++ {
		response, err := readPullRequestReadinessTimelinePage(ctx, executor, owner, repo, number, cursor)
		if err != nil {
			return nil, err
		}
		pr := response.Data.Repository.PullRequest
		for _, event := range pr.TimelineItems.Nodes {
			if !validPullRequestReadinessEvent(event) {
				return nil, fmt.Errorf("pull request readiness timeline contains an invalid event")
			}
			events = append(events, event)
		}
		pageInfo := pr.TimelineItems.PageInfo
		if !pageInfo.HasNextPage {
			return events, nil
		}
		if pageInfo.EndCursor == "" {
			return nil, fmt.Errorf("pull request readiness timeline is missing its next cursor")
		}
		if _, exists := seen[pageInfo.EndCursor]; exists {
			return nil, fmt.Errorf("pull request readiness timeline repeated a cursor")
		}
		seen[pageInfo.EndCursor] = struct{}{}
		cursor = pageInfo.EndCursor
	}
	return nil, fmt.Errorf("pull request readiness timeline exceeded its page limit")
}

func readPullRequestReadinessTimelinePage(
	ctx context.Context,
	executor GraphQLExecutor,
	owner, repo string,
	number int,
	cursor string,
) (pullRequestReadinessTimelineResponse, error) {
	variables := map[string]any{"owner": owner, "repo": repo, "number": number}
	if cursor != "" {
		variables["after"] = cursor
	}
	var response pullRequestReadinessTimelineResponse
	if err := executor.ExecuteGraphQL(ctx, pullRequestReadinessTimelineQuery, variables, &response); err != nil {
		return pullRequestReadinessTimelineResponse{}, err
	}
	if len(response.Errors) > 0 {
		return pullRequestReadinessTimelineResponse{}, fmt.Errorf("pull request readiness timeline returned GraphQL errors")
	}
	if response.Data.Repository == nil || response.Data.Repository.PullRequest == nil {
		return pullRequestReadinessTimelineResponse{}, fmt.Errorf("pull request readiness timeline is incomplete")
	}
	return response, nil
}

func validPullRequestReadinessEvent(event pullRequestReadinessTimelineNode) bool {
	return (event.Type == "ReadyForReviewEvent" || event.Type == "ConvertToDraftEvent") &&
		strings.TrimSpace(event.ID) != "" && !event.CreatedAt.IsZero()
}

func latestPullRequestReadinessEpoch(
	events []pullRequestReadinessTimelineNode,
	number int,
	createdAt time.Time,
) (PullRequestReadinessEpoch, error) {
	var latest *pullRequestReadinessTimelineNode
	for i := range events {
		latest = &events[i]
	}
	if latest == nil {
		if createdAt.IsZero() {
			return PullRequestReadinessEpoch{}, fmt.Errorf("pull request creation time is missing")
		}
		return PullRequestReadinessEpoch{Known: true, StartedAt: createdAt, EventID: fmt.Sprintf("created:%d", number)}, nil
	}
	if latest.Type == "ConvertToDraftEvent" {
		return PullRequestReadinessEpoch{}, nil
	}
	return PullRequestReadinessEpoch{Known: true, StartedAt: latest.CreatedAt, EventID: latest.ID}, nil
}

// ParseWorkflowTriggerDefinition reads the GitHub Actions trigger events and
// applicability filters from a workflow file. Unknown filters on a candidate
// push or pull request event remain unsupported so they cannot prove a run.
func ParseWorkflowTriggerDefinition(data []byte) (WorkflowTriggerDefinition, error) {
	if len(data) == 0 || len(data) > workflowTriggerDefinitionLimit {
		return WorkflowTriggerDefinition{}, fmt.Errorf("workflow definition size is invalid")
	}
	var document yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&document); err != nil {
		return WorkflowTriggerDefinition{}, fmt.Errorf("decode workflow definition: %w", err)
	}
	triggerNode, err := workflowTriggerNode(document)
	if err != nil {
		return WorkflowTriggerDefinition{}, err
	}
	events, err := parseWorkflowTriggerEvents(triggerNode)
	if err != nil {
		return WorkflowTriggerDefinition{}, err
	}
	return WorkflowTriggerDefinition{Events: events}, nil
}

func workflowTriggerNode(document yaml.Node) (*yaml.Node, error) {
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("workflow definition must be a mapping")
	}
	var triggerNode *yaml.Node
	root := document.Content[0]
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value != "on" {
			continue
		}
		if triggerNode != nil {
			return nil, fmt.Errorf("workflow definition contains duplicate trigger keys")
		}
		triggerNode = root.Content[i+1]
	}
	if triggerNode == nil {
		return nil, fmt.Errorf("workflow trigger definition is missing")
	}
	return triggerNode, nil
}

func parseWorkflowTriggerEvents(triggerNode *yaml.Node) (map[string]WorkflowTriggerEvent, error) {
	events := make(map[string]WorkflowTriggerEvent)
	switch triggerNode.Kind {
	case yaml.ScalarNode:
		if err := addWorkflowTriggerEvent(events, strings.TrimSpace(triggerNode.Value), WorkflowTriggerEvent{}); err != nil {
			return nil, err
		}
	case yaml.SequenceNode:
		for _, node := range triggerNode.Content {
			if node.Kind != yaml.ScalarNode || strings.TrimSpace(node.Value) == "" {
				return nil, fmt.Errorf("workflow event list contains an invalid entry")
			}
			if err := addWorkflowTriggerEvent(events, strings.TrimSpace(node.Value), WorkflowTriggerEvent{}); err != nil {
				return nil, err
			}
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(triggerNode.Content); i += 2 {
			key, value := triggerNode.Content[i].Value, triggerNode.Content[i+1]
			event, err := parseWorkflowTriggerEvent(key, value)
			if err != nil {
				return nil, err
			}
			if err := addWorkflowTriggerEvent(events, key, event); err != nil {
				return nil, err
			}
		}
	default:
		return nil, fmt.Errorf("workflow trigger definition must be a string, list, or mapping")
	}
	if len(events) == 0 {
		return nil, fmt.Errorf("workflow has no trigger events")
	}
	return events, nil
}

func addWorkflowTriggerEvent(events map[string]WorkflowTriggerEvent, name string, event WorkflowTriggerEvent) error {
	if name == "" {
		return fmt.Errorf("workflow event is empty")
	}
	if _, exists := events[name]; exists {
		return fmt.Errorf("workflow event %q is duplicated", name)
	}
	events[name] = event
	return nil
}

func parseWorkflowTriggerEvent(name string, node *yaml.Node) (WorkflowTriggerEvent, error) {
	event := WorkflowTriggerEvent{}
	if node.Kind != yaml.MappingNode {
		return event, nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i].Value, node.Content[i+1]
		if err := applyWorkflowTriggerEventField(name, key, value, &event); err != nil {
			return WorkflowTriggerEvent{}, err
		}
	}
	return event, nil
}

func applyWorkflowTriggerEventField(name, key string, value *yaml.Node, event *WorkflowTriggerEvent) error {
	var target *[]string
	switch key {
	case "types":
		target = &event.Types
	case "branches":
		target = &event.Branches
	case "branches-ignore":
		target = &event.BranchesIgnore
	default:
		if workflowTriggerFilterUnsupported(name, key) {
			event.Unsupported = true
		}
		return nil
	}
	values, err := workflowTriggerStrings(value)
	if err != nil {
		return fmt.Errorf("workflow event %q has invalid %s: %w", name, key, err)
	}
	*target = values
	return nil
}

func workflowTriggerFilterUnsupported(name, key string) bool {
	if key == "paths" || key == "paths-ignore" || key == "tags" || key == "tags-ignore" || key == "workflows" {
		return name == "workflow_run" || name == "push" || name == workflowEventPullRequest || name == workflowEventPullRequestTarget
	}
	return name == "push" || name == workflowEventPullRequest || name == workflowEventPullRequestTarget
}

func workflowTriggerStrings(node *yaml.Node) ([]string, error) {
	if node.Kind == yaml.ScalarNode {
		value := strings.TrimSpace(node.Value)
		if value == "" {
			return nil, fmt.Errorf("value is empty")
		}
		return []string{value}, nil
	}
	if node.Kind != yaml.SequenceNode || len(node.Content) == 0 {
		return nil, fmt.Errorf("value must be a non-empty string list")
	}
	values := make([]string, 0, len(node.Content))
	for _, value := range node.Content {
		if value.Kind != yaml.ScalarNode || strings.TrimSpace(value.Value) == "" {
			return nil, fmt.Errorf("value must be a non-empty string list")
		}
		values = append(values, strings.TrimSpace(value.Value))
	}
	return values, nil
}

// EvaluateWorkflowTriggerEvidence proves registration only when the workflow
// definition, run revision, candidate identity, and latest trigger epoch agree.
func EvaluateWorkflowTriggerEvidence(input WorkflowTriggerEvidenceInput) WorkflowTriggerEvidenceResult {
	if !workflowTriggerDefinitionIsKnown(input) {
		return workflowTriggerUnknown("workflow_definition_unknown")
	}
	if !input.LatestAttempt || input.Run.RunAttempt <= 0 {
		return workflowTriggerUnknown("workflow_attempt_stale")
	}
	if !workflowTriggerCandidateIsKnown(input) {
		return workflowTriggerUnknown("workflow_candidate_mismatch")
	}
	eventName := strings.TrimSpace(input.Run.Event)
	event, hasEvent := input.Definition.Events[eventName]
	if eventName == "" || !hasEvent {
		return workflowTriggerUnknown("workflow_event_mismatch")
	}
	if event.Unsupported {
		return workflowTriggerUnknown("workflow_trigger_filter_unsupported")
	}
	return evaluateWorkflowTriggerEvent(input, eventName, event)
}

func workflowTriggerDefinitionIsKnown(input WorkflowTriggerEvidenceInput) bool {
	return input.WorkflowID > 0 && input.Run.WorkflowID == input.WorkflowID && input.DefinitionRevisionProven &&
		strings.TrimSpace(input.DefinitionRevision) != ""
}

func workflowTriggerCandidateIsKnown(input WorkflowTriggerEvidenceInput) bool {
	return input.PullRequestNumber > 0 && input.HeadSHA != "" && input.HeadBranch != "" && input.HeadRepositoryID > 0 &&
		input.Run.HeadSHA == input.HeadSHA && input.Run.HeadBranch == input.HeadBranch &&
		input.Run.HeadRepoID == input.HeadRepositoryID
}

func evaluateWorkflowTriggerEvent(
	input WorkflowTriggerEvidenceInput,
	eventName string,
	event WorkflowTriggerEvent,
) WorkflowTriggerEvidenceResult {
	switch eventName {
	case "push":
		if !workflowTriggerBranchMatches(event, input.HeadBranch) {
			return workflowTriggerUnknown("workflow_branch_mismatch")
		}
		return WorkflowTriggerEvidenceResult{Known: true, Registered: true, Reason: "head_only_push"}
	case workflowEventPullRequest, workflowEventPullRequestTarget:
		if !workflowTriggerBranchMatches(event, input.BaseBranch) {
			return workflowTriggerUnknown("workflow_branch_mismatch")
		}
		if !workflowRunHasExactCandidate(input.Run, input.PullRequestNumber, input.HeadSHA, input.HeadBranch, input.HeadRepositoryID) {
			return workflowTriggerUnknown("workflow_candidate_association_unknown")
		}
		return evaluatePullRequestTriggerEvidence(input, event)
	default:
		return workflowTriggerUnknown("workflow_event_unsupported")
	}
}

func evaluatePullRequestTriggerEvidence(
	input WorkflowTriggerEvidenceInput,
	event WorkflowTriggerEvent,
) WorkflowTriggerEvidenceResult {
	types := event.Types
	if len(types) == 0 {
		return WorkflowTriggerEvidenceResult{Known: true, Registered: true, Reason: "head_only_pull_request"}
	}
	readyForReview := containsWorkflowTriggerType(types, "ready_for_review")
	if readyForReview && len(types) != 1 {
		return workflowTriggerUnknown("workflow_trigger_action_ambiguous")
	}
	if readyForReview {
		if !input.ReadyEpochKnown || input.ReadyEpochStartedAt.IsZero() || input.ReadyEpochEventID == "" {
			return workflowTriggerUnknown("ready_epoch_unknown")
		}
		if input.Run.CreatedAt.IsZero() || !input.Run.CreatedAt.After(input.ReadyEpochStartedAt) {
			return workflowTriggerUnknown("ready_run_not_registered")
		}
		return WorkflowTriggerEvidenceResult{Known: true, Registered: true, Reason: "ready_epoch_run"}
	}
	for _, eventType := range types {
		switch strings.ToLower(strings.TrimSpace(eventType)) {
		case "labeled":
			if !strings.EqualFold(input.Run.Event, workflowEventPullRequest) {
				return workflowTriggerUnknown("workflow_trigger_action_unsupported")
			}
		case "opened", "synchronize", "reopened":
		default:
			return workflowTriggerUnknown("workflow_trigger_action_unsupported")
		}
	}
	return WorkflowTriggerEvidenceResult{Known: true, Registered: true, Reason: "head_only_pull_request"}
}

func containsWorkflowTriggerType(types []string, wanted string) bool {
	for _, value := range types {
		if strings.EqualFold(strings.TrimSpace(value), wanted) {
			return true
		}
	}
	return false
}

var workflowGlobMeta = regexp.MustCompile(`[\[\]{}]`)

func workflowTriggerBranchMatches(event WorkflowTriggerEvent, branch string) bool {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return false
	}
	if len(event.Branches) > 0 {
		matched := false
		for _, pattern := range event.Branches {
			if workflowBranchPatternMatches(pattern, branch) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	for _, pattern := range event.BranchesIgnore {
		if workflowBranchPatternMatches(pattern, branch) {
			return false
		}
	}
	return true
}

func workflowBranchPatternMatches(pattern, branch string) bool {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" || workflowGlobMeta.MatchString(pattern) {
		return false
	}
	if strings.Contains(pattern, "**") {
		quoted := regexp.QuoteMeta(pattern)
		expression := strings.ReplaceAll(quoted, `\*\*`, `.*`)
		expression = strings.ReplaceAll(expression, `\*`, `[^/]*`)
		expression = strings.ReplaceAll(expression, `\?`, `[^/]`)
		matched, err := regexp.MatchString("^"+expression+"$", branch)
		return err == nil && matched
	}
	matched, err := path.Match(pattern, branch)
	return err == nil && matched
}

func workflowRunHasExactCandidate(run WorkflowRun, number int, headSHA, headBranch string, headRepoID int64) bool {
	matches := 0
	for _, candidate := range run.PullRequests {
		if candidate.Number != number || candidate.HeadSHA != headSHA || candidate.HeadBranch != headBranch ||
			candidate.HeadRepoID != headRepoID {
			continue
		}
		matches++
	}
	return matches == 1
}

func workflowTriggerUnknown(reason string) WorkflowTriggerEvidenceResult {
	return WorkflowTriggerEvidenceResult{Reason: reason}
}
