package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/system/metrics"
)

func (c *Client) SystemMetrics(ctx context.Context, metricIDs []string, diskPath string) (*metrics.SourceSnapshot, error) {
	values := url.Values{}
	if len(metricIDs) > 0 {
		values.Set("metrics", strings.Join(metricIDs, ","))
	}
	if diskPath != "" {
		values.Set("disk_path", diskPath)
	}
	path := "/api/v1/system/metrics"
	if encoded := values.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var result metrics.SourceSnapshot
	status, err := c.fetchJSONResult(ctx, path, &result)
	if err != nil {
		return nil, err
	}
	if status >= 400 {
		return &result, fmt.Errorf("system metrics failed with status %d", status)
	}
	return &result, nil
}

// ResourceCounters gets one live process-counter snapshot for this instance.
func (c *Client) ResourceCounters(
	ctx context.Context,
	request streams.ResourceCountersRequest,
) (*metrics.ResourceTreeCounters, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, c.baseURL+"/api/v1/system/resource-counters", bytes.NewReader(body),
	)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound && resourceAgentNotRunning(resp) {
		return nil, metrics.ErrResourceSessionNotRunning
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("resource counters failed with status %d", resp.StatusCode)
	}
	data, err := readResponseBody(resp)
	if err != nil {
		return nil, err
	}
	var snapshot metrics.ResourceTreeCounters
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return nil, fmt.Errorf("failed to parse resource counters: %w", err)
	}
	return &snapshot, nil
}

// resourceAgentNotRunning separates an instance without a live agent from a
// server that has no counters route.
func resourceAgentNotRunning(resp *http.Response) bool {
	data, err := readResponseBody(resp)
	if err != nil {
		return false
	}
	var body struct {
		Code string `json:"code"`
	}
	return json.Unmarshal(data, &body) == nil && body.Code == streams.ResourceAgentNotRunningCode
}
