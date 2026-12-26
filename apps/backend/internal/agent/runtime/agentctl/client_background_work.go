package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// ExecuteBackgroundWorkAction executes an action on a background workload in agentctl.
func (c *Client) ExecuteBackgroundWorkAction(ctx context.Context, req streams.BackgroundWorkActionRequest) (streams.BackgroundWorkActionResponse, error) {
	var resp streams.BackgroundWorkActionResponse
	bodyBytes, err := json.Marshal(req)
	if err != nil {
		return resp, fmt.Errorf("marshal background action request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/v1/agent/background-work/action", bytes.NewReader(bodyBytes))
	if err != nil {
		return resp, fmt.Errorf("create background action request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return resp, fmt.Errorf("execute background action: %w", err)
	}
	defer func() { _ = httpResp.Body.Close() }()
	if err := json.NewDecoder(httpResp.Body).Decode(&resp); err != nil {
		return resp, fmt.Errorf("decode background action response: %w", err)
	}
	return resp, nil
}

// ListTurnProcessGroups returns a hold-scoped process-group inventory.
func (c *Client) ListTurnProcessGroups(
	ctx context.Context,
	req streams.TurnProcessGroupListRequest,
) (streams.TurnProcessGroupListResponse, error) {
	var resp streams.TurnProcessGroupListResponse
	bodyBytes, err := json.Marshal(req)
	if err != nil {
		return resp, fmt.Errorf("marshal turn process group request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(
		ctx, http.MethodPost, c.baseURL+"/api/v1/agent/background-work/process-groups",
		bytes.NewReader(bodyBytes),
	)
	if err != nil {
		return resp, fmt.Errorf("create turn process group request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return resp, fmt.Errorf("list turn process groups: %w", err)
	}
	defer func() { _ = httpResp.Body.Close() }()
	if err := json.NewDecoder(httpResp.Body).Decode(&resp); err != nil {
		return resp, fmt.Errorf("decode turn process group response: %w", err)
	}
	return resp, nil
}
