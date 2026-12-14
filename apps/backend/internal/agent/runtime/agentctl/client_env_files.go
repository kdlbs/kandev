package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/kandev/kandev/internal/agentctl/types"
	"go.uber.org/zap"
)

// ListEnvFiles requests the env files of every workspace repository.
func (c *Client) ListEnvFiles(ctx context.Context) (*types.EnvFileListing, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/v1/workspace/env-files", nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create env file request: %w", err)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to list env files: %w", err)
	}
	defer c.closeEnvFileBody(resp)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("env file listing failed with status %d", resp.StatusCode)
	}
	var listing types.EnvFileListing
	if err := json.NewDecoder(resp.Body).Decode(&listing); err != nil {
		return nil, fmt.Errorf("failed to parse env file listing: %w", err)
	}
	return &listing, nil
}

// EditEnvFile applies an env file edit. A rejection that carries a stable
// code is returned as a response so callers can show it; other failures are
// errors.
func (c *Client) EditEnvFile(ctx context.Context, request types.EnvFileEditRequest) (*types.EnvFileEditResponse, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("failed to encode env file edit: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v1/workspace/env-files/edit", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create env file edit request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to edit env file: %w", err)
	}
	defer c.closeEnvFileBody(resp)
	var response types.EnvFileEditResponse
	decodeErr := json.NewDecoder(resp.Body).Decode(&response)
	if resp.StatusCode == http.StatusOK && decodeErr == nil && response.File != nil {
		return &response, nil
	}
	if decodeErr == nil && response.Code != "" {
		return &response, nil
	}
	return nil, fmt.Errorf("env file edit failed with status %d", resp.StatusCode)
}

func (c *Client) closeEnvFileBody(resp *http.Response) {
	if err := resp.Body.Close(); err != nil {
		c.logger.Debug("failed to close env file response body", zap.Error(err))
	}
}
