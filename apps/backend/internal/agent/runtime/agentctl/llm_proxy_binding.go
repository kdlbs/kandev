package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gorilla/websocket"
	llmproxytypes "github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
)

var (
	// ErrLLMProxyControlAuthRequired reports a tokenless or stale helper that
	// cannot authorize a protected binding operation.
	ErrLLMProxyControlAuthRequired = errors.New("llm proxy control authentication required")
	// ErrLLMProxyEndpointUnavailable reports a helper without the protected
	// binding endpoint.
	ErrLLMProxyEndpointUnavailable = errors.New("llm proxy endpoint unavailable")
	// ErrLLMProxyBindingAuthRequired preserves the helper's structured
	// auth_required outcome so lifecycle can route to session auth recovery.
	ErrLLMProxyBindingAuthRequired = errors.New("llm proxy binding auth required")
	// ErrLLMProxyOwnerMismatch reports a binding owned by another peer.
	ErrLLMProxyOwnerMismatch = errors.New("llm proxy owner mismatch")
)

const llmProxyBindingPath = "/api/v1/llm-proxy/binding"
const llmProxyRevokePath = "/api/v1/llm-proxy/revoke"
const llmProxyTunnelPath = "/api/v1/llm-proxy/tunnel"

func ownerHeaders(owner llmproxytypes.Owner) http.Header {
	header := http.Header{}
	header.Set(llmproxytypes.HeaderSessionID, owner.SessionID)
	header.Set(llmproxytypes.HeaderExecutionID, owner.ExecutionID)
	header.Set(llmproxytypes.HeaderHarnessGeneration, strconv.FormatUint(owner.HarnessGeneration, 10))
	return header
}

func (c *Client) noRedirectClient() *http.Client {
	clone := *c.httpClient
	clone.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &clone
}

func (c *Client) llmProxyRequest(
	ctx context.Context,
	method string,
	path string,
	header http.Header,
	payload any,
	out any,
) error {
	var reader io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return err
	}
	for key, values := range header {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.noRedirectClient().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return &AgentctlTransportError{Cause: err}
	}
	defer func() { _ = resp.Body.Close() }()
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 4097))
	if err != nil {
		return err
	}
	if len(responseBody) > 4096 {
		return fmt.Errorf("llm proxy response exceeds the bounded size")
	}
	if err := classifyLLMProxyResponse(resp.StatusCode, responseBody); err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(responseBody, out)
}

func classifyLLMProxyResponse(status int, body []byte) error {
	switch {
	case status >= 300 && status < 400:
		return fmt.Errorf("llm proxy endpoint redirect is not allowed")
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		if strings.Contains(string(body), `"code":"auth_required"`) {
			return fmt.Errorf("%w: status %d", ErrLLMProxyBindingAuthRequired, status)
		}
		if strings.Contains(string(body), `"code":"owner_mismatch"`) {
			return fmt.Errorf("%w: status %d", ErrLLMProxyOwnerMismatch, status)
		}
		return fmt.Errorf("%w: status %d", ErrLLMProxyControlAuthRequired, status)
	case status == http.StatusNotFound || status == http.StatusServiceUnavailable:
		return fmt.Errorf("%w: status %d", ErrLLMProxyEndpointUnavailable, status)
	case status != http.StatusOK:
		return fmt.Errorf("llm proxy request failed with status %d", status)
	default:
		return nil
	}
}

// ProbeLLMProxyBinding reads the protected binding state for the exact owner.
func (c *Client) ProbeLLMProxyBinding(
	ctx context.Context,
	owner llmproxytypes.Owner,
) (llmproxytypes.BindingStatus, error) {
	header := ownerHeaders(owner)
	var status llmproxytypes.BindingStatus
	err := c.llmProxyRequest(ctx, http.MethodGet, llmProxyBindingPath, header, nil, &status)
	return status, err
}

// InstallLLMProxyBinding applies a compare-and-swap binding snapshot.
func (c *Client) InstallLLMProxyBinding(
	ctx context.Context,
	req llmproxytypes.InstallRequest,
) (llmproxytypes.BindingStatus, error) {
	header := ownerHeaders(req.Binding.Owner)
	header.Set(llmproxytypes.HeaderCredentialGeneration, strconv.FormatUint(req.Binding.Generation, 10))
	var status llmproxytypes.BindingStatus
	err := c.llmProxyRequest(ctx, http.MethodPut, llmProxyBindingPath, header, req, &status)
	return status, err
}

// RevokeLLMProxyBinding advances the helper's revocation marker.
func (c *Client) RevokeLLMProxyBinding(
	ctx context.Context,
	req llmproxytypes.RevokeRequest,
) (llmproxytypes.BindingStatus, error) {
	header := ownerHeaders(req.Owner)
	header.Set(llmproxytypes.HeaderCredentialGeneration, strconv.FormatUint(req.Generation, 10))
	var status llmproxytypes.BindingStatus
	err := c.llmProxyRequest(ctx, http.MethodPost, llmProxyRevokePath, header, req, &status)
	return status, err
}

// DialLLMProxyTunnel opens the authenticated Mode A2 control tunnel.
func (c *Client) DialLLMProxyTunnel(
	ctx context.Context,
	owner llmproxytypes.Owner,
	generation uint64,
) (*websocket.Conn, error) {
	header := ownerHeaders(owner)
	header.Set(llmproxytypes.HeaderCredentialGeneration, strconv.FormatUint(generation, 10))
	conn, response, err := c.dialWebSocket(
		ctx,
		llmProxyTunnelPath,
		header,
		llmproxytypes.TunnelSubprotocol,
	)
	if err != nil {
		if response != nil && response.StatusCode == http.StatusUnauthorized {
			return nil, fmt.Errorf("%w: status %d", ErrLLMProxyControlAuthRequired, response.StatusCode)
		}
		return nil, err
	}
	return conn, nil
}
