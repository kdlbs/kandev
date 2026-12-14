package llmproxy

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
)

func TestLLMProxyHairpinRevokeBeforeHeadersReturns401(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ready" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		close(started)
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(upstream.Close)
	t.Cleanup(func() { close(release) })

	scenario := newHairpinScenario(t, upstream.URL)
	if err := scenario.fixture.broker.StartTunnel(context.Background(), scenario.fixture.evidence(), scenario.client); err != nil {
		t.Fatalf("start tunnel: %v", err)
	}
	waitFor(t, func() bool {
		return scenario.probeStatus("/openai/ready") == http.StatusNoContent
	})

	response := make(chan *http.Response, 1)
	go func() {
		req, err := http.NewRequest(http.MethodGet, scenario.helper.Endpoint()+"/openai/stall", nil)
		if err != nil {
			response <- nil
			return
		}
		req.Header.Set("Authorization", "Bearer "+scenario.nonce)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			response <- nil
			return
		}
		response <- resp
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream request did not start")
	}

	if _, err := scenario.helper.Revoke(llmproxy.RevokeRequest{Owner: scenario.fixture.owner, Generation: 1}); err != nil {
		t.Fatalf("revoke helper: %v", err)
	}
	select {
	case resp := <-response:
		if resp == nil {
			t.Fatal("hairpin request failed instead of returning a status")
		}
		defer func() { _ = resp.Body.Close() }()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status = %d body=%q, want 401", resp.StatusCode, body)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("hairpin request did not return after revoke")
	}
}
