package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
)

// RuntimeDrainRequest and RuntimeDrainReceipt are the agentctl seal-and-drain
// wire types shared with the agentctl control server.
type (
	RuntimeDrainRequest = agentctltypes.RuntimeDrainRequest
	RuntimeDrainReceipt = agentctltypes.RuntimeDrainReceipt
)

// SealAndDrainRuntime asks agentctl to stop accepting work and stop its
// managed process groups, and validates the reply before treating it as
// evidence. A transport error, non-200 status, or reply that does not match
// the request yields no receipt.
func (c *ControlClient) SealAndDrainRuntime(ctx context.Context, drain RuntimeDrainRequest) (*RuntimeDrainReceipt, error) {
	body, err := json.Marshal(drain)
	if err != nil {
		return nil, fmt.Errorf("marshal runtime drain request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v1/runtime/seal-and-drain", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("runtime seal-and-drain failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, &RuntimeDrainRejectedError{StatusCode: resp.StatusCode}
	}
	var receipt RuntimeDrainReceipt
	if err := json.NewDecoder(resp.Body).Decode(&receipt); err != nil {
		return nil, fmt.Errorf("decode runtime drain receipt: %w", err)
	}
	if receipt.RequestID != drain.RequestID || receipt.ServerIdentity != drain.ExpectedServerIdentity ||
		!receipt.Sealed || !receipt.Drained || receipt.Scope != agentctltypes.RuntimeDrainScope ||
		receipt.Version != agentctltypes.RuntimeDrainVersion || receipt.CompletedAt.IsZero() {
		return nil, errors.New("runtime seal-and-drain returned incomplete or mismatched evidence")
	}
	return &receipt, nil
}

// RuntimeDrainRejectedError is a seal-and-drain reply that agentctl sent with
// a non-200 status. A 412 means the runtime identity differs from the expected
// one; a 409 means another request owns the drain.
type RuntimeDrainRejectedError struct{ StatusCode int }

func (e *RuntimeDrainRejectedError) Error() string {
	return fmt.Sprintf("runtime seal-and-drain rejected: status %d", e.StatusCode)
}

// HostAPIProbeError is a probe reply whose status was not 204.
type HostAPIProbeError struct{ StatusCode int }

func (e *HostAPIProbeError) Error() string {
	return fmt.Sprintf("host API probe answered status %d", e.StatusCode)
}

// ProbeHostAPI asks agentctl to request the host's ping route under
// hostAPIURL with the probe token. Only a 204 reply is success.
func (c *ControlClient) ProbeHostAPI(ctx context.Context, hostAPIURL, token string) error {
	return c.ProbeHostAPIURL(ctx, strings.TrimRight(hostAPIURL, "/")+agentctltypes.HostAPIPingPath, token)
}

// ProbeHostAPIURL is ProbeHostAPI with the full ping URL.
func (c *ControlClient) ProbeHostAPIURL(ctx context.Context, pingURL, token string) error {
	body, err := json.Marshal(agentctltypes.HostAPIProbeRequest{URL: pingURL, Token: token})
	if err != nil {
		return fmt.Errorf("marshal host API probe request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v1/runtime/probe-host-api", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("host API probe failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("host API probe was refused: status %d", resp.StatusCode)
	}
	var reply agentctltypes.HostAPIProbeResponse
	if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
		return fmt.Errorf("decode host API probe reply: %w", err)
	}
	if reply.StatusCode != http.StatusNoContent {
		return &HostAPIProbeError{StatusCode: reply.StatusCode}
	}
	return nil
}
