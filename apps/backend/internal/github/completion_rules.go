package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

const (
	completionDefaultBranchPattern     = "~DEFAULT_BRANCH"
	completionRulesetWorkflowsRuleType = "workflows"
	completionRulesetEnforcementActive = "active"
)

// RequiredWorkflow identifies one workflow referenced by a required-workflow
// ruleset. SHA is present when the ruleset pins the workflow definition.
type RequiredWorkflow struct {
	RepositoryID int64  `json:"repository_id"`
	Path         string `json:"path"`
	Ref          string `json:"ref,omitempty"`
	SHA          string `json:"sha,omitempty"`
}

// WorkflowCompletionRuleInventory contains all required check contexts and
// required workflows from the base branch policy.
type WorkflowCompletionRuleInventory struct {
	RequiredChecks    []RequiredStatusCheck
	RequiredWorkflows []RequiredWorkflow
}

// WorkflowCompletionRuleInventoryReader performs a fresh read of branch
// protection and applicable branch rulesets.
type WorkflowCompletionRuleInventoryReader interface {
	FetchWorkflowCompletionRuleInventory(
		ctx context.Context,
		owner, repo, baseBranch, defaultBranch string,
	) (WorkflowCompletionRuleInventory, error)
}

func (c *PATClient) FetchWorkflowCompletionRuleInventory(
	ctx context.Context,
	owner, repo, baseBranch, defaultBranch string,
) (WorkflowCompletionRuleInventory, error) {
	return fetchWorkflowCompletionRuleInventory(ctx, c, owner, repo, baseBranch, defaultBranch)
}

func (c *GHClient) FetchWorkflowCompletionRuleInventory(
	ctx context.Context,
	owner, repo, baseBranch, defaultBranch string,
) (WorkflowCompletionRuleInventory, error) {
	return fetchWorkflowCompletionRuleInventory(ctx, c, owner, repo, baseBranch, defaultBranch)
}

type workflowCompletionInventoryReader interface {
	workflowCompletionRepositoryReader
	readCompletionBranchProtection(context.Context, string, string, string) (BranchProtection, bool, error)
	readCompletionRulesets(context.Context, string, string) ([]completionRuleSet, error)
}

func fetchWorkflowCompletionRuleInventory(
	ctx context.Context,
	client workflowCompletionInventoryReader,
	owner, repo, baseBranch, defaultBranch string,
) (WorkflowCompletionRuleInventory, error) {
	var inventory WorkflowCompletionRuleInventory
	branchProtection, hasProtection, err := client.readCompletionBranchProtection(ctx, owner, repo, baseBranch)
	if err != nil {
		return WorkflowCompletionRuleInventory{}, err
	}
	if hasProtection {
		inventory.RequiredChecks = append(inventory.RequiredChecks, branchProtection.RequiredStatusChecks...)
	}
	rulesets, err := client.readCompletionRulesets(ctx, owner, repo)
	if err != nil {
		return WorkflowCompletionRuleInventory{}, err
	}
	if strings.TrimSpace(defaultBranch) == "" && completionRulesetsUseDefaultBranch(rulesets) {
		defaultBranch, err = readCompletionDefaultBranch(ctx, client, owner, repo)
		if err != nil {
			return WorkflowCompletionRuleInventory{}, err
		}
	}
	for _, ruleset := range rulesets {
		applies, applyErr := workflowCompletionRulesetApplies(ruleset, baseBranch, defaultBranch)
		if applyErr != nil {
			return WorkflowCompletionRuleInventory{}, applyErr
		}
		if !applies {
			continue
		}
		if err := addCompletionRuleset(&inventory, ruleset); err != nil {
			return WorkflowCompletionRuleInventory{}, err
		}
	}
	inventory.RequiredChecks = canonicalRequiredStatusChecks(inventory.RequiredChecks)
	inventory.RequiredWorkflows = canonicalRequiredWorkflows(inventory.RequiredWorkflows)
	return inventory, nil
}

type rawCompletionRuleSetSummary struct {
	ID          int64  `json:"id"`
	Enforcement string `json:"enforcement"`
}

type completionRuleSet struct {
	ID          int64                    `json:"id"`
	Target      string                   `json:"target"`
	Enforcement string                   `json:"enforcement"`
	Conditions  completionRuleConditions `json:"conditions"`
	Rules       []completionRule         `json:"rules"`
}

type completionRuleConditions struct {
	RefName *completionRefNameCondition `json:"ref_name"`
}

type completionRefNameCondition struct {
	Include []string `json:"include"`
	Exclude []string `json:"exclude"`
}

type completionRule struct {
	Type       string          `json:"type"`
	Parameters json.RawMessage `json:"parameters"`
}

type completionRequiredStatusChecksParameters struct {
	RequiredStatusChecks []struct {
		Context       string `json:"context"`
		IntegrationID int64  `json:"integration_id"`
	} `json:"required_status_checks"`
}

type completionRequiredWorkflowsParameters struct {
	Workflows []RequiredWorkflow `json:"workflows"`
}

type workflowCompletionRepositoryReader interface {
	GetRepository(ctx context.Context, owner, repo string) (*GitHubRepository, error)
}

func readCompletionDefaultBranch(ctx context.Context, client workflowCompletionRepositoryReader, owner, repo string) (string, error) {
	if client == nil {
		return "", fmt.Errorf("completion ruleset requires an unavailable default branch")
	}
	repository, err := client.GetRepository(ctx, owner, repo)
	if err != nil {
		return "", fmt.Errorf("read repository default branch for completion: %w", err)
	}
	if repository == nil || strings.TrimSpace(repository.DefaultBranch) == "" {
		return "", fmt.Errorf("repository default branch is unavailable for completion ruleset")
	}
	return strings.TrimSpace(repository.DefaultBranch), nil
}

func completionRulesetsUseDefaultBranch(rulesets []completionRuleSet) bool {
	for _, ruleset := range rulesets {
		if !strings.EqualFold(ruleset.Target, "branch") || !completionRuleSetMayBeActive(ruleset.Enforcement) || ruleset.Conditions.RefName == nil {
			continue
		}
		for _, patterns := range [][]string{ruleset.Conditions.RefName.Include, ruleset.Conditions.RefName.Exclude} {
			for _, pattern := range patterns {
				if strings.TrimSpace(pattern) == completionDefaultBranchPattern {
					return true
				}
			}
		}
	}
	return false
}

func (c *PATClient) readCompletionBranchProtection(
	ctx context.Context,
	owner, repo, branch string,
) (BranchProtection, bool, error) {
	endpoint := fmt.Sprintf("/repos/%s/%s/branches/%s/protection", owner, repo, url.PathEscape(branch))
	var raw rawBranchProtectionResponse
	if err := c.get(ctx, endpoint, &raw); err != nil {
		if gitHubAPIErrorHasStatus(err, http.StatusNotFound) {
			return BranchProtection{}, false, nil
		}
		return BranchProtection{}, false, err
	}
	return branchProtectionFromResponse(raw), true, nil
}

func (c *GHClient) readCompletionBranchProtection(
	ctx context.Context,
	owner, repo, branch string,
) (BranchProtection, bool, error) {
	endpoint := fmt.Sprintf("repos/%s/%s/branches/%s/protection", owner, repo, url.PathEscape(branch))
	out, err := c.run(ctx, "api", endpoint)
	if err != nil {
		if isNotFoundErr(err) {
			return BranchProtection{}, false, nil
		}
		return BranchProtection{}, false, fmt.Errorf("read branch protection for completion: %w", err)
	}
	var raw rawBranchProtectionResponse
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		return BranchProtection{}, false, fmt.Errorf("decode branch protection for completion: %w", err)
	}
	return branchProtectionFromResponse(raw), true, nil
}

func (c *PATClient) readCompletionRulesets(
	ctx context.Context,
	owner, repo string,
) ([]completionRuleSet, error) {
	endpoint := fmt.Sprintf("/repos/%s/%s/rulesets?includes_parents=true&per_page=100&targets=branch", owner, repo)
	var summaries []rawCompletionRuleSetSummary
	for endpoint != "" {
		var page []rawCompletionRuleSetSummary
		next, err := c.getPaginated(ctx, endpoint, &page)
		if err != nil {
			return nil, fmt.Errorf("list completion branch rulesets: %w", err)
		}
		summaries = append(summaries, page...)
		endpoint = next
	}
	return c.readCompletionRulesetDetails(ctx, owner, repo, summaries)
}

func (c *GHClient) readCompletionRulesets(
	ctx context.Context,
	owner, repo string,
) ([]completionRuleSet, error) {
	endpoint := fmt.Sprintf("repos/%s/%s/rulesets?includes_parents=true&per_page=100&targets=branch", owner, repo)
	var summaries []rawCompletionRuleSetSummary
	if workflowCompletionReadBudgetActive(ctx) {
		var err error
		summaries, err = runGHAPIPages[rawCompletionRuleSetSummary](c, ctx, endpoint, "")
		if err != nil {
			return nil, fmt.Errorf("list completion branch rulesets: %w", err)
		}
	} else {
		out, err := c.run(ctx, "api", "--paginate", endpoint, "--jq", ".[]")
		if err != nil {
			return nil, fmt.Errorf("list completion branch rulesets: %w", err)
		}
		summaries, err = decodeJSONStream[rawCompletionRuleSetSummary](out)
		if err != nil {
			return nil, fmt.Errorf("decode completion branch rulesets: %w", err)
		}
	}
	return c.readCompletionRulesetDetails(ctx, owner, repo, summaries)
}

func (c *PATClient) readCompletionRulesetDetails(
	ctx context.Context,
	owner, repo string,
	summaries []rawCompletionRuleSetSummary,
) ([]completionRuleSet, error) {
	rulesets := make([]completionRuleSet, 0, len(summaries))
	for _, summary := range summaries {
		if !completionRuleSetMayBeActive(summary.Enforcement) {
			continue
		}
		if summary.ID <= 0 {
			return nil, fmt.Errorf("completion ruleset has an invalid ID")
		}
		endpoint := fmt.Sprintf("/repos/%s/%s/rulesets/%d?includes_parents=true", owner, repo, summary.ID)
		var ruleset completionRuleSet
		if err := c.get(ctx, endpoint, &ruleset); err != nil {
			return nil, fmt.Errorf("read completion ruleset %d: %w", summary.ID, err)
		}
		if ruleset.ID != summary.ID {
			return nil, fmt.Errorf("completion ruleset identity changed during read")
		}
		rulesets = append(rulesets, ruleset)
	}
	return rulesets, nil
}

func (c *GHClient) readCompletionRulesetDetails(
	ctx context.Context,
	owner, repo string,
	summaries []rawCompletionRuleSetSummary,
) ([]completionRuleSet, error) {
	rulesets := make([]completionRuleSet, 0, len(summaries))
	for _, summary := range summaries {
		if !completionRuleSetMayBeActive(summary.Enforcement) {
			continue
		}
		if summary.ID <= 0 {
			return nil, fmt.Errorf("completion ruleset has an invalid ID")
		}
		endpoint := fmt.Sprintf("repos/%s/%s/rulesets/%d?includes_parents=true", owner, repo, summary.ID)
		out, err := c.run(ctx, "api", endpoint)
		if err != nil {
			return nil, fmt.Errorf("read completion ruleset %d: %w", summary.ID, err)
		}
		var ruleset completionRuleSet
		if err := json.Unmarshal([]byte(out), &ruleset); err != nil {
			return nil, fmt.Errorf("decode completion ruleset %d: %w", summary.ID, err)
		}
		if ruleset.ID != summary.ID {
			return nil, fmt.Errorf("completion ruleset identity changed during read")
		}
		rulesets = append(rulesets, ruleset)
	}
	return rulesets, nil
}

func completionRuleSetMayBeActive(enforcement string) bool {
	switch strings.ToLower(strings.TrimSpace(enforcement)) {
	case completionRulesetEnforcementActive, "enabled", "":
		return true
	case "disabled", "evaluate":
		return false
	default:
		return true
	}
}

func workflowCompletionRulesetApplies(
	ruleset completionRuleSet,
	baseBranch, defaultBranch string,
) (bool, error) {
	if strings.TrimSpace(ruleset.Target) == "" {
		return false, fmt.Errorf("completion ruleset has no target")
	}
	if !strings.EqualFold(ruleset.Target, "branch") {
		return false, nil
	}
	switch strings.ToLower(strings.TrimSpace(ruleset.Enforcement)) {
	case "disabled", "evaluate":
		return false, nil
	case completionRulesetEnforcementActive, "enabled":
	default:
		return false, fmt.Errorf("completion ruleset %d has unknown enforcement", ruleset.ID)
	}
	if ruleset.ID <= 0 || ruleset.Conditions.RefName == nil {
		return false, fmt.Errorf("completion ruleset has incomplete branch conditions")
	}
	condition := ruleset.Conditions.RefName
	if len(condition.Include) == 0 {
		return false, fmt.Errorf("completion ruleset %d has no branch include patterns", ruleset.ID)
	}
	ref := "refs/heads/" + strings.TrimSpace(baseBranch)
	if strings.TrimSpace(baseBranch) == "" {
		return false, fmt.Errorf("completion ruleset base branch is missing")
	}
	included, err := anyCompletionRefPatternMatches(condition.Include, ref, defaultBranch)
	if err != nil || !included {
		return false, err
	}
	excluded, err := anyCompletionRefPatternMatches(condition.Exclude, ref, defaultBranch)
	return !excluded, err
}

func anyCompletionRefPatternMatches(patterns []string, ref, defaultBranch string) (bool, error) {
	for _, pattern := range patterns {
		pattern = strings.TrimSpace(pattern)
		if pattern == "~ALL" || pattern == completionDefaultBranchPattern && baseRefIsDefault(ref, defaultBranch) {
			return true, nil
		}
		if pattern == completionDefaultBranchPattern {
			if strings.TrimSpace(defaultBranch) == "" {
				return false, fmt.Errorf("completion ruleset default branch is unavailable")
			}
			continue
		}
		matched, err := doublestar.Match(pattern, ref)
		if err != nil {
			return false, fmt.Errorf("invalid completion ruleset ref pattern")
		}
		if matched {
			return true, nil
		}
	}
	return false, nil
}

func baseRefIsDefault(ref, defaultBranch string) bool {
	return strings.TrimPrefix(ref, "refs/heads/") == strings.TrimSpace(defaultBranch) && strings.TrimSpace(defaultBranch) != ""
}

func addCompletionRuleset(inventory *WorkflowCompletionRuleInventory, ruleset completionRuleSet) error {
	if !strings.EqualFold(ruleset.Target, "branch") || !completionRuleSetMayBeActive(ruleset.Enforcement) {
		return nil
	}
	for _, rule := range ruleset.Rules {
		switch rule.Type {
		case "required_status_checks":
			if err := addCompletionRequiredChecks(inventory, ruleset.ID, rule.Parameters); err != nil {
				return err
			}
		case completionRulesetWorkflowsRuleType:
			if err := addCompletionRequiredWorkflows(inventory, ruleset.ID, rule.Parameters); err != nil {
				return err
			}
		}
	}
	return nil
}

func addCompletionRequiredChecks(
	inventory *WorkflowCompletionRuleInventory,
	rulesetID int64,
	parameters json.RawMessage,
) error {
	var raw completionRequiredStatusChecksParameters
	if err := json.Unmarshal(parameters, &raw); err != nil {
		return fmt.Errorf("decode required checks for ruleset %d: %w", rulesetID, err)
	}
	if len(raw.RequiredStatusChecks) == 0 {
		return fmt.Errorf("completion ruleset %d has an empty required check rule", rulesetID)
	}
	for _, check := range raw.RequiredStatusChecks {
		inventory.RequiredChecks = append(inventory.RequiredChecks, normalizeRequiredStatusCheck(RequiredStatusCheck{
			Context: check.Context,
			AppID:   check.IntegrationID,
		}))
	}
	return nil
}

func addCompletionRequiredWorkflows(
	inventory *WorkflowCompletionRuleInventory,
	rulesetID int64,
	parameters json.RawMessage,
) error {
	var raw completionRequiredWorkflowsParameters
	if err := json.Unmarshal(parameters, &raw); err != nil {
		return fmt.Errorf("decode required workflows for ruleset %d: %w", rulesetID, err)
	}
	if len(raw.Workflows) == 0 {
		return fmt.Errorf("completion ruleset %d has an empty required workflow rule", rulesetID)
	}
	for _, workflow := range raw.Workflows {
		if workflow.RepositoryID <= 0 || strings.TrimSpace(workflow.Path) == "" {
			return fmt.Errorf("completion ruleset %d has an incomplete required workflow", rulesetID)
		}
		inventory.RequiredWorkflows = append(inventory.RequiredWorkflows, workflow)
	}
	return nil
}

func canonicalRequiredStatusChecks(checks []RequiredStatusCheck) []RequiredStatusCheck {
	checks = append([]RequiredStatusCheck(nil), checks...)
	for index := range checks {
		checks[index] = normalizeRequiredStatusCheck(checks[index])
	}
	sort.Slice(checks, func(i, j int) bool {
		if checks[i].Context != checks[j].Context {
			return checks[i].Context < checks[j].Context
		}
		return checks[i].AppID < checks[j].AppID
	})
	return slicesCompactRequiredChecks(checks)
}

func slicesCompactRequiredChecks(checks []RequiredStatusCheck) []RequiredStatusCheck {
	if len(checks) < 2 {
		return checks
	}
	write := 1
	for read := 1; read < len(checks); read++ {
		if checks[read] == checks[write-1] {
			continue
		}
		checks[write] = checks[read]
		write++
	}
	return checks[:write]
}

func canonicalRequiredWorkflows(workflows []RequiredWorkflow) []RequiredWorkflow {
	workflows = append([]RequiredWorkflow(nil), workflows...)
	sort.Slice(workflows, func(i, j int) bool {
		left, right := workflows[i], workflows[j]
		if left.RepositoryID != right.RepositoryID {
			return left.RepositoryID < right.RepositoryID
		}
		if left.Path != right.Path {
			return left.Path < right.Path
		}
		if left.SHA != right.SHA {
			return left.SHA < right.SHA
		}
		return left.Ref < right.Ref
	})
	if len(workflows) < 2 {
		return workflows
	}
	write := 1
	for read := 1; read < len(workflows); read++ {
		if workflows[read] == workflows[write-1] {
			continue
		}
		workflows[write] = workflows[read]
		write++
	}
	return workflows[:write]
}

func gitHubAPIErrorHasStatus(err error, status int) bool {
	var apiErr *GitHubAPIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == status
}
