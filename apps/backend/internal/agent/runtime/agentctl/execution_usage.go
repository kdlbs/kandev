package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agent/usage"
)

type executionUsagePolicyKey struct{}

// WithExecutionUsagePolicy attaches the backend-owned usage policy that the
// next configure request sends to agentctl. A nil policy keeps the legacy
// configure payload, so disabled installs never inspect credentials.
func WithExecutionUsagePolicy(ctx context.Context, policy *usage.ExecutionUsagePolicy) context.Context {
	if policy == nil {
		return ctx
	}
	copy := *policy
	return context.WithValue(ctx, executionUsagePolicyKey{}, &copy)
}

func executionUsagePolicyFromContext(ctx context.Context) *usage.ExecutionUsagePolicy {
	policy, _ := ctx.Value(executionUsagePolicyKey{}).(*usage.ExecutionUsagePolicy)
	return policy
}

func (c *Client) ReadExecutionUsage(ctx context.Context, model string) (*usage.ExecutionUsageReport, error) {
	var report usage.ExecutionUsageReport
	request, err := http.NewRequestWithContext(ctx, "GET", c.baseURL+"/api/v1/agent/usage?model="+url.QueryEscape(model), nil)
	if err != nil {
		return nil, err
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := readResponseBody(response)
	if err != nil {
		return nil, err
	}
	if response.StatusCode == http.StatusNotFound && strings.HasPrefix(response.Header.Get("Content-Type"), "text/plain") && strings.TrimSpace(string(body)) == "404 page not found" {
		return &usage.ExecutionUsageReport{Reason: "native_usage_unsupported", Model: model}, nil
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("execution usage read failed: status %d", response.StatusCode)
	}
	if err := json.Unmarshal(body, &report); err != nil {
		return nil, fmt.Errorf("invalid execution usage report: %w", err)
	}
	return &report, nil
}

// ExecutionUsageAdmissionError maps a measured exhausted window to the routing
// quota error. A nil, unlimited or rebound report admits.
func ExecutionUsageAdmissionError(report *usage.ExecutionUsageReport) error {
	if report == nil {
		return nil
	}
	// A changed account binding is reported as unknown usage, not a refusal:
	// the feature only blocks what it measured on the execution's own account.
	if report.BindingChanged || !report.Limited {
		return nil
	}
	return &routingerr.Error{Code: routingerr.CodeQuotaLimited, Class: routingerr.ClassHard, CatalogueVersion: routingerr.CatalogueVersion, Confidence: routingerr.ConfHigh, Phase: routingerr.PhasePromptSend, FallbackAllowed: true, AutoRetryable: report.ResetAt != nil, ResetHint: report.ResetAt, ClassifierRule: "native_measured_usage_limit"}
}

func (c *Client) CheckExecutionUsage(ctx context.Context, model string) error {
	report, err := c.ReadExecutionUsage(ctx, model)
	if err != nil {
		return err
	}
	return ExecutionUsageAdmissionError(report)
}
