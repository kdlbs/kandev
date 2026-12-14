package llmproxy

import (
	"bufio"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
)

func TestLLMProxyDirectStreaming(t *testing.T) {
	firstChunk := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseStream := func() { releaseOnce.Do(func() { close(release) }) }
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("sse") == "1" {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			flusher, _ := w.(http.Flusher)
			_, _ = io.WriteString(w, "data: one\n\n")
			flusher.Flush()
			close(firstChunk)
			<-release
			_, _ = io.WriteString(w, "data: two\n\n")
			flusher.Flush()
			return
		}
		if websocket.IsWebSocketUpgrade(r) {
			upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer func() { _ = conn.Close() }()
			for {
				kind, payload, err := conn.ReadMessage()
				if err != nil {
					return
				}
				if err := conn.WriteMessage(kind, payload); err != nil {
					return
				}
			}
		}
		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			_, _ = w.Write(body)
			return
		}
		_, _ = io.WriteString(w, "ok")
	}))
	t.Cleanup(upstream.Close)
	t.Cleanup(releaseStream)

	proxy, nonce, _ := testProxy(t, upstream, Limits{})
	base := proxy.Endpoint()

	t.Run("sse flushes before upstream finishes", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, base+"/openai/stream?sse=1", nil)
		req.Header.Set("Authorization", "Bearer "+nonce)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d", resp.StatusCode)
		}
		reader := bufio.NewReader(resp.Body)
		got := make(chan string, 1)
		go func() {
			line, _ := reader.ReadString('\n')
			got <- line
		}()
		select {
		case <-firstChunk:
		case <-time.After(2 * time.Second):
			t.Fatal("upstream did not send the first chunk")
		}
		select {
		case line := <-got:
			if line != "data: one\n" {
				t.Fatalf("first line = %q", line)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("first SSE chunk did not flush")
		}
		releaseStream()
		rest, _ := io.ReadAll(reader)
		if !strings.Contains(string(rest), "data: two") {
			t.Fatalf("rest = %q", rest)
		}
	})

	t.Run("chunked request body", func(t *testing.T) {
		pr, pw := io.Pipe()
		go func() {
			_, _ = pw.Write([]byte("hello "))
			_, _ = pw.Write([]byte("world"))
			_ = pw.Close()
		}()
		req, _ := http.NewRequest(http.MethodPost, base+"/openai/echo", pr)
		req.Header.Set("Authorization", "Bearer "+nonce)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, _ := io.ReadAll(resp.Body)
		if string(body) != "hello world" {
			t.Fatalf("echo = %q", body)
		}
	})

	t.Run("websocket echo", func(t *testing.T) {
		header := http.Header{}
		header.Set("Authorization", "Bearer "+nonce)
		wsURL := "ws" + strings.TrimPrefix(base, "http") + "/openai/ws"
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, header)
		if err != nil {
			t.Fatalf("dial ws: %v", err)
		}
		defer func() { _ = conn.Close() }()
		if err := conn.WriteMessage(websocket.TextMessage, []byte("ping")); err != nil {
			t.Fatalf("write: %v", err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		kind, payload, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if kind != websocket.TextMessage || string(payload) != "ping" {
			t.Fatalf("echo = %d %q", kind, payload)
		}
	})
}

func TestLLMProxyLimits(t *testing.T) {
	release := make(chan struct{})
	firstStarted := make(chan struct{})
	var startedOnce sync.Once
	var releaseOnce sync.Once
	releaseStreams := func() { releaseOnce.Do(func() { close(release) }) }
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		startedOnce.Do(func() { close(firstStarted) })
		<-release
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(upstream.Close)
	t.Cleanup(releaseStreams)

	proxy, nonce, _ := testProxy(t, upstream, Limits{
		MaxStreams:     1,
		MaxHeaderBytes: 1 << 20,
		MaxBodyBytes:   4,
	})
	base := proxy.Endpoint()

	firstDone := make(chan struct{})
	go func() {
		defer close(firstDone)
		req, _ := http.NewRequest(http.MethodGet, base+"/openai/slow", nil)
		req.Header.Set("Authorization", "Bearer "+nonce)
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
	}()
	select {
	case <-firstStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("first stream did not reach upstream")
	}

	req, _ := http.NewRequest(http.MethodGet, base+"/openai/slow", nil)
	req.Header.Set("Authorization", "Bearer "+nonce)
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("second request: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("stream cap status = %d, want 429", resp.StatusCode)
	}
	releaseStreams()
	<-firstDone

	headerProxy, headerNonce, _ := testProxy(t, upstream, Limits{MaxHeaderBytes: 128})
	req, _ = http.NewRequest(http.MethodGet, headerProxy.Endpoint()+"/openai/small", nil)
	req.Header.Set("Authorization", "Bearer "+headerNonce)
	req.Header.Set("X-Large", strings.Repeat("x", 256))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("header request: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusRequestHeaderFieldsTooLarge {
		t.Fatalf("header cap status = %d, want 431", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodPost, base+"/openai/body", strings.NewReader("too-large"))
	req.Header.Set("Authorization", "Bearer "+nonce)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("body request: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("body cap status = %d, want 413", resp.StatusCode)
	}
}

func TestLLMProxyDirectStreamCountsMetrics(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(w, r.Body)
	}))
	defer upstream.Close()
	proxy, nonce, _ := testProxy(t, upstream, Limits{})
	req, _ := http.NewRequest(http.MethodPost, proxy.Endpoint()+"/openai/echo", strings.NewReader("payload"))
	req.Header.Set("Authorization", "Bearer "+nonce)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	var active map[llmproxy.Provider]int
	var streams map[llmproxy.Provider]map[Direction]uint64
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); {
		active, streams = proxy.Metrics().Snapshot()
		if active[llmproxy.ProviderOpenAI] == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if active[llmproxy.ProviderOpenAI] != 0 {
		t.Fatalf("active streams = %d", active[llmproxy.ProviderOpenAI])
	}
	if streams[llmproxy.ProviderOpenAI][DirectionRequest] == 0 ||
		streams[llmproxy.ProviderOpenAI][DirectionResponse] == 0 {
		t.Fatalf("stream bytes = %+v", streams)
	}
}

func TestLLMProxyDirectRevokeCancelsStream(t *testing.T) {
	started := make(chan struct{})
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		_, _ = io.WriteString(w, "data: open\n\n")
		flusher.Flush()
		close(started)
		<-r.Context().Done()
	}))
	defer upstream.Close()
	proxy, nonce, owner := testProxy(t, upstream, Limits{})
	req, _ := http.NewRequest(http.MethodGet, proxy.Endpoint()+"/openai/stream", nil)
	req.Header.Set("Authorization", "Bearer "+nonce)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	<-started
	if _, err := proxy.Revoke(llmproxy.RevokeRequest{Owner: owner, Generation: 8}); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		_, _ = io.Copy(io.Discard, resp.Body)
	}()
	select {
	case <-readDone:
	case <-time.After(2 * time.Second):
		t.Fatal("revoked stream was not canceled")
	}
}

func TestLLMProxyA1ExpiryEndsOpenStream(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		_, _ = io.WriteString(w, "data: one\n\n")
		flusher.Flush()
		<-r.Context().Done()
	}))
	defer upstream.Close()
	proxy := New(Config{TLSConfig: &tls.Config{InsecureSkipVerify: true}})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = proxy.Close(ctx)
	})
	env, err := proxy.BeginProcess()
	if err != nil {
		t.Fatal(err)
	}
	owner := llmproxy.Owner{SessionID: "s", ExecutionID: "e", HarnessGeneration: 1}
	expiry := time.Now().Add(150 * time.Millisecond)
	route := llmproxy.Route{
		ID: "/openai", Provider: llmproxy.ProviderOpenAI, AuthKind: llmproxy.AuthBearer,
		UpstreamURL: upstream.URL, AllowPrivateDestination: true,
	}
	if _, err := proxy.Install(llmproxy.InstallRequest{ExpectedGeneration: 0, Binding: llmproxy.Binding{
		Mode: llmproxy.ModeA1, Owner: owner, Generation: 1,
		Routes: []llmproxy.Route{route},
		Credentials: []llmproxy.RouteCredential{{
			Route: route, Credential: llmproxy.Credential{Value: "short", ExpiresAt: &expiry},
		}},
	}}); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodGet, proxy.Endpoint()+"/openai/sse", nil)
	req.Header.Set("Authorization", "Bearer "+env[EnvToken])
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	reader := bufio.NewReader(resp.Body)
	if line, err := reader.ReadString('\n'); err != nil || line != "data: one\n" {
		t.Fatalf("first line = %q err=%v", line, err)
	}
	time.Sleep(300 * time.Millisecond)
	done := make(chan error, 1)
	go func() {
		_, err := io.Copy(io.Discard, reader)
		done <- err
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("expired stream stayed open")
	}

	// A same-generation refresh after expiry is allowed once the old binding
	// is cleared; Reconcile relies on this for short-lived A1 tokens.
	fresh := time.Now().Add(time.Minute)
	refreshRoute := route
	if _, err := proxy.Install(llmproxy.InstallRequest{ExpectedGeneration: 0, Binding: llmproxy.Binding{
		Mode: llmproxy.ModeA1, Owner: owner, Generation: 1,
		Routes: []llmproxy.Route{refreshRoute},
		Credentials: []llmproxy.RouteCredential{{
			Route: refreshRoute, Credential: llmproxy.Credential{Value: "fresh", ExpiresAt: &fresh},
		}},
	}}); err != nil {
		t.Fatalf("refresh expired A1 binding: %v", err)
	}
	req, _ = http.NewRequest(http.MethodGet, proxy.Endpoint()+"/openai/models", nil)
	req.Header.Set("Authorization", "Bearer "+env[EnvToken])
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("refreshed status = %d", resp.StatusCode)
	}
}

func TestLLMProxyUpstreamHeaderTimeoutReturns504(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	proxy, nonce, _ := testProxy(t, upstream, Limits{ResponseHeaderTimeout: 50 * time.Millisecond})
	req, _ := http.NewRequest(http.MethodGet, proxy.Endpoint()+"/openai/models", nil)
	req.Header.Set("Authorization", "Bearer "+nonce)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("status = %d, want 504", resp.StatusCode)
	}
}

func TestLLMProxyDirectRejectsCredentialQuery(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	proxy, nonce, _ := testProxy(t, upstream, Limits{})
	req, _ := http.NewRequest(http.MethodGet, proxy.Endpoint()+"/openai/models?api_key=leak", nil)
	req.Header.Set("Authorization", "Bearer "+nonce)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
}

func TestLLMProxyStalledHeaderTimeout(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	proxy, _, _ := testProxy(t, upstream, Limits{DialTimeout: 50 * time.Millisecond})
	conn, err := net.Dial("tcp", strings.TrimPrefix(proxy.Endpoint(), "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := io.WriteString(conn, "GET /openai/x HTTP/1.1\r\n"); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Read(make([]byte, 1)); err == nil {
		t.Fatal("stalled header connection was not closed by the proxy timeout")
	}
}

func TestLLMProxyChunkedBodyCap(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	proxy, nonce, _ := testProxy(t, upstream, Limits{MaxBodyBytes: 4})
	pr, pw := io.Pipe()
	go func() {
		_, _ = pw.Write([]byte("too-large"))
		_ = pw.Close()
	}()
	req, _ := http.NewRequest(http.MethodPost, proxy.Endpoint()+"/openai/echo", pr)
	req.Header.Set("Authorization", "Bearer "+nonce)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", resp.StatusCode)
	}
}

func TestLLMProxyDirectDeniesUnapprovedPrivateDestination(t *testing.T) {
	var hits int32
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	proxy := New(Config{TLSConfig: &tls.Config{InsecureSkipVerify: true}})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = proxy.Close(ctx)
	})
	env, err := proxy.BeginProcess()
	if err != nil {
		t.Fatal(err)
	}
	owner := llmproxy.Owner{SessionID: "s", ExecutionID: "e", HarnessGeneration: 1}
	route := llmproxy.Route{ID: "/openai", Provider: llmproxy.ProviderOpenAI, AuthKind: llmproxy.AuthBearer, UpstreamURL: upstream.URL}
	if _, err := proxy.Install(llmproxy.InstallRequest{ExpectedGeneration: 0, Binding: llmproxy.Binding{
		Mode: llmproxy.ModeA1Static, Owner: owner, Generation: 1,
		Routes: []llmproxy.Route{route},
		Credentials: []llmproxy.RouteCredential{{
			Route: route, Credential: llmproxy.Credential{Value: "secret"},
		}},
	}}); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodGet, proxy.Endpoint()+"/openai/models", nil)
	req.Header.Set("Authorization", "Bearer "+env[EnvToken])
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", resp.StatusCode)
	}
	if atomic.LoadInt32(&hits) != 0 {
		t.Fatal("unapproved private destination was reached")
	}
}

func TestLLMProxyRejectsEncodedRouteSeparatorOnWire(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	proxy, nonce, _ := testProxy(t, upstream, Limits{})
	req, err := http.NewRequest(http.MethodGet, proxy.Endpoint()+"/openai/models%2Ffoo", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+nonce)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
}
