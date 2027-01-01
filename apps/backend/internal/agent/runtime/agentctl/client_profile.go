package client

import (
	"context"
	"fmt"
	"net/http"
)

// AgentctlProfile requests an allowlisted process-wide profile through the configured transport.
func (c *Client) AgentctlProfile(ctx context.Context, profile string) (*http.Response, error) {
	var path string
	switch profile {
	case "heap", "allocs":
		path = "/debug/pprof/" + profile
	case "memory":
		path = "/api/v1/debug/memory"
	default:
		return nil, fmt.Errorf("unsupported agentctl profile")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	client := *c.httpClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return client.Do(req)
}
