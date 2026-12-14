package llmproxy

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	agentctlproxy "github.com/kdlbs/kandev/apps/backend/internal/agentctl/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
)

func TestLLMProxyHairpinStreaming(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if websocket.IsWebSocketUpgrade(r) {
			upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer func() { _ = conn.Close() }()
			for {
				kind, payload, readErr := conn.ReadMessage()
				if readErr != nil {
					return
				}
				if writeErr := conn.WriteMessage(kind, payload); writeErr != nil {
					return
				}
			}
		}
		if r.URL.Query().Get("sse") == "1" {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			flusher, _ := w.(http.Flusher)
			_, _ = io.WriteString(w, "data: hairpin\n\n")
			flusher.Flush()
			return
		}
		_, _ = io.WriteString(w, "upstream:"+r.Header.Get("Authorization"))
	}))
	defer upstream.Close()

	fixture := newBrokerFixture(t)
	fixture.broker.routes = testRegistry(t, upstream.URL)
	fixture.broker.SetTunnelConfig(TunnelConfig{
		TLSConfig: &tls.Config{InsecureSkipVerify: true},
	})
	fixture.install(t, 1, llmproxy.ModeA2)

	helper, nonce := newHairpinHelper(t, fixture.owner)
	tunnelServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		helper.ServeTunnel(w, r)
	}))
	defer tunnelServer.Close()
	client := tunnelClientForURL(t, tunnelServer.URL)

	if err := fixture.broker.StartTunnel(context.Background(), fixture.evidence(), client); err != nil {
		t.Fatalf("start tunnel: %v", err)
	}
	t.Cleanup(func() { fixture.broker.StopTunnel(fixture.owner) })

	request := func(path string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, helper.Endpoint()+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+nonce)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("hairpin request: %v", err)
		}
		return resp
	}

	waitFor(t, func() bool {
		return probeLLMProxyStatus(helper.Endpoint(), nonce, "/openai/ready") == http.StatusOK
	})
	resp := request("/openai/hello")
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body=%s", resp.StatusCode, body)
	}
	if string(body) != "upstream:Bearer secret-/openai" {
		t.Fatalf("body = %q", body)
	}
	if strings.Contains(string(body), nonce) {
		t.Fatal("local nonce leaked to the upstream")
	}

	sse := request("/openai/stream?sse=1")
	sseBody, _ := io.ReadAll(sse.Body)
	_ = sse.Body.Close()
	if sse.StatusCode != http.StatusOK || !strings.Contains(string(sseBody), "data: hairpin") {
		t.Fatalf("sse status=%d body=%q", sse.StatusCode, sseBody)
	}

	wsHeader := http.Header{}
	wsHeader.Set("Authorization", "Bearer "+nonce)
	wsURL := "ws" + strings.TrimPrefix(helper.Endpoint(), "http") + "/openai/ws"
	wsConn, _, err := websocket.DefaultDialer.Dial(wsURL, wsHeader)
	if err != nil {
		t.Fatalf("dial hairpin ws: %v", err)
	}
	if err := wsConn.WriteMessage(websocket.TextMessage, []byte("tunnel-ping")); err != nil {
		t.Fatalf("write hairpin ws: %v", err)
	}
	_ = wsConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	kind, payload, err := wsConn.ReadMessage()
	_ = wsConn.Close()
	if err != nil {
		t.Fatalf("read hairpin ws: %v", err)
	}
	if kind != websocket.TextMessage || string(payload) != "tunnel-ping" {
		t.Fatalf("hairpin ws echo = %d %q", kind, payload)
	}

	// A control disconnect before response headers is retryable 503, not 401.
	fixture.broker.StopTunnel(fixture.owner)
	waitFor(t, func() bool {
		return probeLLMProxyStatus(helper.Endpoint(), nonce, "/openai/after-disconnect") == http.StatusServiceUnavailable
	})

	// A restored control tunnel serves the next request with the same nonce.
	if err := fixture.broker.StartTunnel(context.Background(), fixture.evidence(), client); err != nil {
		t.Fatalf("restart tunnel: %v", err)
	}
	waitFor(t, func() bool {
		return probeLLMProxyStatus(helper.Endpoint(), nonce, "/openai/ready") == http.StatusOK
	})
	resp = request("/openai/restored")
	body, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "secret-/openai") {
		t.Fatalf("restored status=%d body=%q", resp.StatusCode, body)
	}
}

func newHairpinHelper(t *testing.T, owner llmproxy.Owner) (*agentctlproxy.Server, string) {
	t.Helper()
	return newHairpinHelperWithRoutes(t, owner, []llmproxy.Route{{
		ID:       "/openai",
		Provider: llmproxy.ProviderOpenAI,
		AuthKind: llmproxy.AuthBearer,
	}})
}

func newHairpinHelperWithRoutes(t *testing.T, owner llmproxy.Owner, routes []llmproxy.Route) (*agentctlproxy.Server, string) {
	t.Helper()
	return newHairpinHelperConfigured(t, owner, routes, agentctlproxy.Limits{})
}

func newHairpinHelperConfigured(
	t *testing.T,
	owner llmproxy.Owner,
	routes []llmproxy.Route,
	limits agentctlproxy.Limits,
) (*agentctlproxy.Server, string) {
	t.Helper()
	helper := agentctlproxy.New(agentctlproxy.Config{Logger: logger.Default(), Limits: limits})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = helper.Close(ctx)
	})
	env, err := helper.BeginProcess()
	if err != nil {
		t.Fatalf("begin helper process: %v", err)
	}
	if _, err := helper.Install(llmproxy.InstallRequest{
		ExpectedGeneration: 0,
		Binding: llmproxy.Binding{
			Mode:       llmproxy.ModeA2,
			Owner:      owner,
			Generation: 1,
			Routes:     routes,
		},
	}); err != nil {
		t.Fatalf("install helper a2 binding: %v", err)
	}
	return helper, env[agentctlproxy.EnvToken]
}

func tunnelClientForURL(t *testing.T, rawURL string) *agentctl.Client {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse tunnel url: %v", err)
	}
	port := 0
	if _, portText, splitErr := net.SplitHostPort(parsed.Host); splitErr == nil {
		for _, digit := range portText {
			port = port*10 + int(digit-'0')
		}
	}
	return agentctl.NewClient(parsed.Hostname(), port, logger.Default())
}

func probeLLMProxyStatus(endpoint, nonce, path string) int {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+path, nil)
	if err != nil {
		return 0
	}
	req.Header.Set("Authorization", "Bearer "+nonce)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("condition not met before deadline")
}

type hairpinScenario struct {
	fixture      *brokerFixture
	helper       *agentctlproxy.Server
	nonce        string
	tunnelServer *httptest.Server
	client       *agentctl.Client
}

func newHairpinScenario(t *testing.T, upstreamURL string) *hairpinScenario {
	t.Helper()
	return newHairpinScenarioWithLimits(t, upstreamURL, agentctlproxy.Limits{})
}

func newHairpinScenarioWithLimits(t *testing.T, upstreamURL string, limits agentctlproxy.Limits) *hairpinScenario {
	t.Helper()
	fixture := newBrokerFixture(t)
	fixture.broker.routes = testRegistry(t, upstreamURL)
	fixture.broker.SetTunnelConfig(TunnelConfig{TLSConfig: &tls.Config{InsecureSkipVerify: true}})
	fixture.install(t, 1, llmproxy.ModeA2)
	helper, nonce := newHairpinHelperConfigured(t, fixture.owner, []llmproxy.Route{{
		ID:       "/openai",
		Provider: llmproxy.ProviderOpenAI,
		AuthKind: llmproxy.AuthBearer,
	}}, limits)
	tunnelServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		helper.ServeTunnel(w, r)
	}))
	t.Cleanup(tunnelServer.Close)
	client := tunnelClientForURL(t, tunnelServer.URL)
	t.Cleanup(func() { fixture.broker.StopTunnel(fixture.owner) })
	return &hairpinScenario{
		fixture: fixture, helper: helper, nonce: nonce,
		tunnelServer: tunnelServer, client: client,
	}
}

func (s *hairpinScenario) probeStatus(path string) int {
	return probeLLMProxyStatus(s.helper.Endpoint(), s.nonce, path)
}

func (s *hairpinScenario) request(t *testing.T, path string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, s.helper.Endpoint()+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+s.nonce)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("hairpin request: %v", err)
	}
	return resp
}

func TestLLMProxyHairpinRestart(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer upstream.Close()
	scenario := newHairpinScenario(t, upstream.URL)
	if err := scenario.fixture.broker.StartTunnel(context.Background(), scenario.fixture.evidence(), scenario.client); err != nil {
		t.Fatalf("start tunnel: %v", err)
	}
	waitFor(t, func() bool {
		return scenario.probeStatus("/openai/ready") == http.StatusOK
	})
	resp := scenario.request(t, "/openai/first")
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("first status = %d", resp.StatusCode)
	}
	scenario.fixture.broker.StopTunnel(scenario.fixture.owner)
	waitFor(t, func() bool {
		return scenario.probeStatus("/openai/offline") == http.StatusServiceUnavailable
	})
	if err := scenario.fixture.broker.StartTunnel(context.Background(), scenario.fixture.evidence(), scenario.client); err != nil {
		t.Fatalf("restart tunnel: %v", err)
	}
	waitFor(t, func() bool {
		return scenario.probeStatus("/openai/ready") == http.StatusOK
	})
	resp = scenario.request(t, "/openai/restored")
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("restored status = %d", resp.StatusCode)
	}
}

func TestLLMProxyHairpinRevoke(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer upstream.Close()
	scenario := newHairpinScenario(t, upstream.URL)
	if err := scenario.fixture.broker.StartTunnel(context.Background(), scenario.fixture.evidence(), scenario.client); err != nil {
		t.Fatalf("start tunnel: %v", err)
	}
	if _, err := scenario.helper.Revoke(llmproxy.RevokeRequest{Owner: scenario.fixture.owner, Generation: 1}); err != nil {
		t.Fatalf("helper revoke: %v", err)
	}
	if _, _, err := scenario.fixture.broker.Revoke(context.Background(), scenario.fixture.evidence(), scenario.fixture.peer, 2); err != nil {
		t.Fatalf("broker revoke: %v", err)
	}
	if _, err := scenario.fixture.broker.ResolveStream(context.Background(), scenario.fixture.evidence(), "/openai"); !errors.Is(err, ErrAuthRequired) {
		t.Fatalf("resolve error = %v, want auth_required", err)
	}
	waitFor(t, func() bool {
		return scenario.probeStatus("/openai/revoked") == http.StatusUnauthorized
	})
}

func TestLLMProxyHairpinChunkedAndDisconnect(t *testing.T) {
	started := make(chan struct{})
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/chunked":
			w.Header().Set("Content-Type", "text/plain")
			flusher, _ := w.(http.Flusher)
			for _, chunk := range []string{"one", "-two", "-three"} {
				_, _ = io.WriteString(w, chunk)
				flusher.Flush()
			}
		case "/sse":
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			flusher, _ := w.(http.Flusher)
			_, _ = io.WriteString(w, "data: open\n\n")
			flusher.Flush()
			close(started)
			<-r.Context().Done()
		default:
			_, _ = io.WriteString(w, "ok")
		}
	}))
	defer upstream.Close()
	scenario := newHairpinScenario(t, upstream.URL)
	if err := scenario.fixture.broker.StartTunnel(context.Background(), scenario.fixture.evidence(), scenario.client); err != nil {
		t.Fatalf("start tunnel: %v", err)
	}
	waitFor(t, func() bool {
		return scenario.probeStatus("/openai/ready") == http.StatusOK
	})

	credentialQuery := scenario.request(t, "/openai/chunked?api_key=leak")
	_ = credentialQuery.Body.Close()
	if credentialQuery.StatusCode != http.StatusBadRequest {
		t.Fatalf("credential query status = %d, want 400", credentialQuery.StatusCode)
	}

	chunked := scenario.request(t, "/openai/chunked")
	body, _ := io.ReadAll(chunked.Body)
	_ = chunked.Body.Close()
	if string(body) != "one-two-three" {
		t.Fatalf("chunked body = %q", body)
	}

	sse := scenario.request(t, "/openai/sse")
	t.Cleanup(func() { _ = sse.Body.Close() })
	reader := bufio.NewReader(sse.Body)
	line, err := reader.ReadString('\n')
	if err != nil || line != "data: open\n" {
		t.Fatalf("first SSE line = %q err=%v", line, err)
	}
	<-started
	scenario.fixture.broker.StopTunnel(scenario.fixture.owner)
	readDone := make(chan error, 1)
	go func() {
		_, err := io.Copy(io.Discard, sse.Body)
		readDone <- err
	}()
	select {
	case err := <-readDone:
		if err == nil {
			t.Fatal("open SSE stream ended without surfacing control loss")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("open SSE stream did not surface control loss")
	}
	_ = sse.Body.Close()
}

func TestLLMProxyHairpinGatewayPathAndAuth(t *testing.T) {
	type capturedRequest struct {
		path string
		auth string
	}
	captured := make(chan capturedRequest, 1)
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/base/ready" {
			captured <- capturedRequest{path: r.URL.Path, auth: r.Header.Get("Authorization")}
		}
		_, _ = io.WriteString(w, "ok")
	}))
	defer upstream.Close()

	fixture := newBrokerFixture(t)
	registry, err := NewRegistry([]RegistryEntry{{
		ID:                      "/gateway/acme",
		Provider:                llmproxy.ProviderGateway,
		UpstreamURL:             upstream.URL + "/base",
		AllowedAuthKinds:        []llmproxy.AuthKind{llmproxy.AuthBearer},
		DefaultAuthKind:         llmproxy.AuthBearer,
		AllowPrivateDestination: true,
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	fixture.broker.routes = registry
	fixture.broker.SetTunnelConfig(TunnelConfig{TLSConfig: &tls.Config{InsecureSkipVerify: true}})
	if _, err := fixture.broker.Install(context.Background(), fixture.evidence(), fixture.peer, InstallOptions{
		Mode:        llmproxy.ModeA2,
		Generation:  1,
		Routes:      []RouteSelection{{RouteID: "/gateway/acme"}},
		Credentials: []CredentialRef{{RouteID: "/gateway/acme", SecretID: "secret"}},
	}); err != nil {
		t.Fatal(err)
	}
	helper, nonce := newHairpinHelperWithRoutes(t, fixture.owner, []llmproxy.Route{{
		ID: "/gateway/acme", Provider: llmproxy.ProviderGateway, AuthKind: llmproxy.AuthBearer,
	}})
	tunnelServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		helper.ServeTunnel(w, r)
	}))
	defer tunnelServer.Close()
	client := tunnelClientForURL(t, tunnelServer.URL)
	if err := fixture.broker.StartTunnel(context.Background(), fixture.evidence(), client); err != nil {
		t.Fatal(err)
	}
	defer fixture.broker.StopTunnel(fixture.owner)
	waitFor(t, func() bool {
		return probeLLMProxyStatus(helper.Endpoint(), nonce, "/gateway/acme/ready") == http.StatusOK
	})
	req, _ := http.NewRequest(http.MethodGet, helper.Endpoint()+"/gateway/acme/models", nil)
	req.Header.Set("Authorization", "Bearer "+nonce)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	got := <-captured
	if got.path != "/base/models" {
		t.Fatalf("upstream path = %q", got.path)
	}
	if got.auth != "Bearer secret-/gateway/acme" {
		t.Fatalf("upstream auth = %q", got.auth)
	}
}
