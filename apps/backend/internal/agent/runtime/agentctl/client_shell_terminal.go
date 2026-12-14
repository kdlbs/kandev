package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types"
)

// StartShellTerminal creates a new per-terminal shell session on agentctl.
// Retries on transient connection errors (common with Sprites proxy tunnels).
func (c *Client) StartShellTerminal(ctx context.Context, terminalID string, cols, rows int) error {
	_, err := c.StartShellTerminalWithSettings(ctx, types.ShellTerminalStartRequest{
		TerminalID: terminalID, Cols: cols, Rows: rows,
	})
	return err
}

type ShellTerminalStartError struct{ StatusCode int }

func (e *ShellTerminalStartError) Error() string {
	return fmt.Sprintf("start shell terminal failed: %d", e.StatusCode)
}

func (c *Client) StartShellTerminalWithSettings(ctx context.Context, settings types.ShellTerminalStartRequest) (types.ShellTerminalStartResult, error) {
	payload, _ := json.Marshal(settings)
	var result types.ShellTerminalStartResult

	const maxAttempts = 3
	backoff := 200 * time.Millisecond
	var lastErr error

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/v1/shell/terminal/start", bytes.NewReader(payload))
		if err != nil {
			return result, err
		}
		req.Header.Set("Content-Type", "application/json")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			if attempt < maxAttempts && isTransientConnError(err) {
				time.Sleep(backoff)
				backoff *= 2
				continue
			}
			return result, err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return result, &ShellTerminalStartError{StatusCode: resp.StatusCode}
		}
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil && err != io.EOF {
			return result, fmt.Errorf("read shell terminal start result: %w", err)
		}
		return result, nil
	}
	return result, lastErr
}

func isTransientConnError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "connection refused") ||
		err == io.EOF ||
		strings.Contains(msg, io.ErrUnexpectedEOF.Error())
}

// StreamShellTerminal opens a binary WebSocket connection to a per-terminal shell.
// The caller is responsible for closing the returned connection.
func (c *Client) StreamShellTerminal(ctx context.Context, terminalID string) (*websocket.Conn, error) {
	wsRoute := "/api/v1/shell/terminal/" + terminalID + "/stream"
	conn, _, err := c.dialWebSocket(ctx, wsRoute, c.wsAuthHeaders())
	if err != nil {
		return nil, fmt.Errorf("failed to connect to shell terminal stream: %w", err)
	}
	return conn, nil
}

// ShellTerminalBuffer returns the buffered output for a per-terminal shell session.
func (c *Client) ShellTerminalBuffer(ctx context.Context, terminalID string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", c.baseURL+"/api/v1/shell/terminal/"+terminalID+"/buffer", nil)
	if err != nil {
		return "", err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("shell terminal buffer failed: %s", resp.Status)
	}

	var result ShellBufferResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	return result.Data, nil
}

// StopShellTerminal stops a per-terminal shell session.
func (c *Client) StopShellTerminal(ctx context.Context, terminalID string) error {
	return c.StopScopedShellTerminal(ctx, terminalID, types.ShellTerminalScope{})
}

func (c *Client) StopScopedShellTerminal(ctx context.Context, terminalID string, scope types.ShellTerminalScope) error {
	path := c.baseURL + "/api/v1/shell/terminal/" + url.PathEscape(terminalID)
	if scope.EnvironmentID != "" {
		path += "?" + url.Values{"environment_id": {scope.EnvironmentID}, "task_id": {scope.TaskID}}.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, path, nil)
	if err != nil {
		return err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("stop shell terminal failed: %s", resp.Status)
	}
	return nil
}

func (c *Client) ListShellTerminals(ctx context.Context) ([]types.ShellTerminalState, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/v1/shell/terminals", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list shell terminals failed: %s", resp.Status)
	}
	var states []types.ShellTerminalState
	if err := json.NewDecoder(resp.Body).Decode(&states); err != nil {
		return nil, err
	}
	return states, nil
}
