package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// Completion reads retain both sources even when the display rollup would
// collapse a status and a check run under the same name.
type completionREST interface {
	completionGet(context.Context, string, any) error
}

func (c *PATClient) completionGet(ctx context.Context, endpoint string, out any) error {
	return c.get(ctx, "/"+endpoint, out)
}

func (c *GHClient) completionGet(ctx context.Context, endpoint string, out any) error {
	raw, err := c.run(ctx, "api", endpoint)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(raw), out)
}

func completionStatusContexts(ctx context.Context, client completionREST, owner, repo, ref string, runs []ghCheckRun) ([]CheckRun, error) {
	checks := convertRawCheckRuns(runs)
	required := completionStatusContextsToRead(workflowCompletionRequiredStatusChecks(ctx), checks)
	if len(required) == 0 {
		return checks, nil
	}
	var result struct {
		Statuses []ghStatusContext `json:"statuses"`
	}
	endpoint := fmt.Sprintf("repos/%s/%s/commits/%s/status", owner, repo, ref)
	if err := client.completionGet(ctx, endpoint, &result); err != nil {
		return nil, err
	}
	var rows []ghStatusContext
	for _, status := range result.Statuses {
		if required[status.Context] {
			rows = append(rows, status)
		}
	}
	statuses := convertRawStatusContexts(rows, ref)
	for i := range statuses {
		statuses[i].creator = rows[i].Creator
	}
	return mergeChecks(checks, statuses), nil
}

func completionStatusContextsToRead(required []RequiredStatusCheck, checks []CheckRun) map[string]bool {
	contexts := map[string]bool{}
	for _, rule := range required {
		if rule.Context == "" {
			continue
		}
		if rule.AppID > 0 && checkRunMatchesPinnedStatusContext(checks, rule) {
			continue
		}
		contexts[rule.Context] = true
	}
	return contexts
}

func checkRunMatchesPinnedStatusContext(checks []CheckRun, rule RequiredStatusCheck) bool {
	for _, check := range checks {
		if check.Source == checkSourceCheckRun && check.Name == rule.Context && check.AppID == rule.AppID {
			return true
		}
	}
	return false
}

type statusCreator struct {
	ID          int64
	Login, Type string
}

func resolveStatusProducers(ctx context.Context, client Client, checks []CheckRun, rules []RequiredStatusCheck) error {
	reader, ok := client.(completionREST)
	if !ok {
		return nil
	}
	pins := map[string]bool{}
	for _, rule := range rules {
		if rule.AppID > 0 {
			pins[rule.Context] = true
		}
	}
	verified := map[statusCreator]int64{}
	for i, check := range checks {
		if check.Source != checkSourceStatusContext || !pins[check.Name] {
			continue
		}
		appID, found := verified[check.creator]
		if !found {
			var err error
			appID, err = resolveStatusApp(ctx, reader, check.creator)
			if err != nil {
				return err
			}
			verified[check.creator] = appID
		}
		checks[i].AppID = appID
	}
	return nil
}

func resolveStatusApp(ctx context.Context, client completionREST, creator statusCreator) (int64, error) {
	slug, ok := strings.CutSuffix(creator.Login, "[bot]")
	if !ok || creator.Type != "Bot" || creator.ID <= 0 || slug == "" || strings.ContainsAny(slug, "./\\?#%") {
		return 0, nil
	}
	var app struct {
		ID   int64
		Slug string
	}
	if err := client.completionGet(ctx, "apps/"+url.PathEscape(slug), &app); err != nil {
		return unverifiedLookup(err)
	}
	if app.ID <= 0 || app.Slug != slug {
		return 0, nil
	}
	var bot statusCreator
	if err := client.completionGet(ctx, "users/"+url.PathEscape(creator.Login), &bot); err != nil {
		return unverifiedLookup(err)
	}
	if bot != creator {
		return 0, nil
	}
	return app.ID, nil
}

func unverifiedLookup(err error) (int64, error) {
	if gitHubAPIErrorHasStatus(err, 404) || isNotFoundErr(err) {
		return 0, nil
	}
	return 0, err
}

func (proof *completionProof) runEvidence(ctx context.Context, client Client, candidate *TaskPR, run WorkflowRun, name string, check *CheckRun) CompletionCheckEvidence {
	result := CompletionCheckEvidence{Name: name, Required: true, Current: true, Status: run.Status, Conclusion: run.Conclusion, runID: run.ID, attempt: run.RunAttempt, file: proof.keys[run.ID]}
	if check != nil {
		result.checkID, result.appID = check.ID, check.AppID
		result.Status, result.Conclusion = check.Status, check.Conclusion
	}
	result.Held = workflowCompletionRunIsHeld(result.Status, result.Conclusion, "", "")
	safe := workflowCompletionSafeProviderURL(run.HTMLURL, candidate.GitHubHost)
	expected := fmt.Sprintf("/%s/%s/actions/runs/%d", candidate.Owner, candidate.Repo, run.ID)
	if parsed, err := url.Parse(safe); err == nil && strings.EqualFold(parsed.EscapedPath(), expected) {
		result.Link = safe
	}
	if result.Status != workflowStatusWaiting || run.Status != workflowStatusWaiting {
		return result
	}
	environment := ""
	if check != nil {
		environment = check.deploymentEnv
		if environment == "" {
			return result
		}
	}
	if deploymentReviewPending(ctx, client, candidate, run.ID, environment) {
		result.holdReason = "deployment_approval_required"
	}
	return result
}

func deploymentReviewPending(ctx context.Context, client Client, candidate *TaskPR, id int64, environment string) bool {
	reader, ok := client.(completionREST)
	if !ok {
		return false
	}
	var pending []struct {
		Environment struct {
			ID   int64
			Name string
		}
		WaitTimer *int `json:"wait_timer"`
		Reviewers []struct {
			Type     string
			Reviewer struct{ ID int64 }
		}
	}
	endpoint := fmt.Sprintf("repos/%s/%s/actions/runs/%d/pending_deployments", candidate.Owner, candidate.Repo, id)
	if reader.completionGet(ctx, endpoint, &pending) != nil {
		return false
	}
	for _, item := range pending {
		if (environment != "" && item.Environment.Name != environment) || item.Environment.ID <= 0 || item.WaitTimer == nil || *item.WaitTimer != 0 {
			continue
		}
		for _, r := range item.Reviewers {
			if (r.Type == "User" || r.Type == "Team") && r.Reviewer.ID > 0 {
				return true
			}
		}
	}
	return false
}
