package llmproxy

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	agentctlproxy "github.com/kandev/kandev/internal/agentctl/llmproxy"
	"github.com/kandev/kandev/internal/agentctl/types/llmproxy"
)

type countingTunnelDialer struct {
	inner TunnelDialer
	calls atomic.Int32
}

func (d *countingTunnelDialer) DialLLMProxyTunnel(
	ctx context.Context,
	owner llmproxy.Owner,
	generation uint64,
) (*websocket.Conn, error) {
	d.calls.Add(1)
	return d.inner.DialLLMProxyTunnel(ctx, owner, generation)
}

func TestLLMProxyHairpinWatchdogReturnsGatewayTimeout(t *testing.T) {
	release := make(chan struct{})
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ready" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(upstream.Close)
	t.Cleanup(func() { close(release) })

	scenario := newHairpinScenarioWithLimits(t, upstream.URL, agentctlproxy.Limits{
		DialTimeout:           time.Second,
		TLSHandshakeTimeout:   time.Second,
		ResponseHeaderTimeout: 5 * time.Second,
		InactivityTimeout:     100 * time.Millisecond,
	})
	if err := scenario.fixture.broker.StartTunnel(context.Background(), scenario.fixture.evidence(), scenario.client); err != nil {
		t.Fatalf("start tunnel: %v", err)
	}
	waitFor(t, func() bool {
		resp := scenario.request(t, "/openai/ready")
		defer func() { _ = resp.Body.Close() }()
		return resp.StatusCode == http.StatusNoContent
	})

	resp := scenario.request(t, "/openai/stall")
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("status = %d body=%q, want 504", resp.StatusCode, body)
	}
}

func TestLLMProxyHairpinReconnectsAfterTransportLoss(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer upstream.Close()
	scenario := newHairpinScenario(t, upstream.URL)
	dialer := &countingTunnelDialer{inner: scenario.client}
	if err := scenario.fixture.broker.StartTunnel(context.Background(), scenario.fixture.evidence(), dialer); err != nil {
		t.Fatalf("start tunnel: %v", err)
	}
	waitFor(t, func() bool {
		resp := scenario.request(t, "/openai/ready")
		defer func() { _ = resp.Body.Close() }()
		return resp.StatusCode == http.StatusOK
	})
	dropActiveTunnel(t, scenario)
	waitFor(t, func() bool {
		resp := scenario.request(t, "/openai/reconnected")
		defer func() { _ = resp.Body.Close() }()
		return resp.StatusCode == http.StatusOK
	})
	if got := dialer.calls.Load(); got < 2 {
		t.Fatalf("tunnel dials = %d, want at least 2", got)
	}
}

func TestLLMProxyHairpinStopDuringReconnect(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer upstream.Close()
	scenario := newHairpinScenario(t, upstream.URL)
	dialer := &countingTunnelDialer{inner: scenario.client}
	if err := scenario.fixture.broker.StartTunnel(context.Background(), scenario.fixture.evidence(), dialer); err != nil {
		t.Fatalf("start tunnel: %v", err)
	}
	waitFor(t, func() bool {
		resp := scenario.request(t, "/openai/ready")
		defer func() { _ = resp.Body.Close() }()
		return resp.StatusCode == http.StatusOK
	})

	dropActiveTunnel(t, scenario)
	// The reconnect loop backs off for one second before dialing again.
	time.Sleep(200 * time.Millisecond)
	scenario.fixture.broker.StopTunnel(scenario.fixture.owner)
	time.Sleep(1500 * time.Millisecond)

	if got := dialer.calls.Load(); got != 1 {
		t.Fatalf("tunnel dials after stop = %d, want 1", got)
	}
	resp := scenario.request(t, "/openai/after-stop")
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", resp.StatusCode)
	}
}

func dropActiveTunnel(t *testing.T, scenario *hairpinScenario) {
	t.Helper()
	scenario.fixture.broker.tunnelsMu.Lock()
	tunnel := scenario.fixture.broker.tunnels[scenario.fixture.owner]
	scenario.fixture.broker.tunnelsMu.Unlock()
	if tunnel == nil {
		t.Fatal("active tunnel not found")
	}
	_ = tunnel.conn.Close()
}
