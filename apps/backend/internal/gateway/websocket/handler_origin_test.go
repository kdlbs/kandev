package websocket

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	gorillaws "github.com/gorilla/websocket"

	"github.com/kdlbs/kandev/apps/backend/internal/common/httpmw"
)

// startWSGateway serves the real /ws route backed by a running hub and returns
// the gateway plus the ws:// URL to dial.
func startWSGateway(t *testing.T) (*Gateway, string) {
	t.Helper()
	return startWSGatewayWithMiddleware(t)
}

func startWSGatewayWithMiddleware(t *testing.T, middleware ...gin.HandlerFunc) (*Gateway, string) {
	t.Helper()

	g := NewGateway(newTestProxyLogger())

	ctx, cancel := context.WithCancel(context.Background())
	hubDone := make(chan struct{})
	go func() {
		defer close(hubDone)
		g.Hub.Run(ctx)
	}()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	for _, use := range middleware {
		router.Use(use)
	}
	g.SetupRoutes(router)
	srv := httptest.NewServer(router)

	t.Cleanup(func() {
		srv.Close()
		cancel()
		<-hubDone
	})

	return g, "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
}

func dialWS(t *testing.T, wsURL, origin string) (*gorillaws.Conn, *http.Response, error) {
	t.Helper()

	header := http.Header{}
	if origin != "" {
		header.Set("Origin", origin)
	}
	conn, resp, err := gorillaws.DefaultDialer.Dial(wsURL, header)
	if resp != nil && resp.Body != nil {
		t.Cleanup(func() { _ = resp.Body.Close() })
	}
	return conn, resp, err
}

// waitForGatewayClientCount blocks until the hub observes the expected client count.
// Successful WebSocket dials can return before the handler goroutine has
// registered the client, so tests must synchronize on the hub before cleanup.
func waitForGatewayClientCount(t *testing.T, g *Gateway, want int) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for g.Hub.GetClientCount() != want {
		if time.Now().After(deadline) {
			t.Fatalf("hub has %d client(s), want %d", g.Hub.GetClientCount(), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestHandleConnection_RejectsForeignOrigin is the CSWSH regression test: a
// browser page on an attacker-controlled origin must not be able to complete
// a WebSocket upgrade against the gateway.
func TestHandleConnection_RejectsForeignOrigin(t *testing.T) {
	_, wsURL := startWSGateway(t)

	conn, resp, err := dialWS(t, wsURL, "https://attacker.example")
	if err == nil {
		_ = conn.Close()
		t.Fatal("expected upgrade with foreign Origin to fail")
	}
	if resp == nil {
		t.Fatalf("expected HTTP response on rejected upgrade, got err=%v", err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("rejected upgrade status = %d, want %d", resp.StatusCode, http.StatusForbidden)
	}
}

// TestHandleConnection_AllowsTrustedOrigins verifies legitimate clients still
// connect: same-origin browsers, loopback dev servers on another port, and
// non-browser clients that send no Origin header.
func TestHandleConnection_AllowsTrustedOrigins(t *testing.T) {
	g, wsURL := startWSGateway(t)

	sameOrigin := "http" + strings.TrimSuffix(strings.TrimPrefix(wsURL, "ws"), "/ws")

	for name, origin := range map[string]string{
		"no origin":              "",
		"same origin":            sameOrigin,
		"loopback cross port":    "http://localhost:5173",
		"loopback 127 with port": "http://127.0.0.1:12345",
	} {
		t.Run(name, func(t *testing.T) {
			conn, resp, err := dialWS(t, wsURL, origin)
			if err != nil {
				status := 0
				if resp != nil {
					status = resp.StatusCode
				}
				t.Fatalf("upgrade with origin %q failed (status %d): %v", origin, status, err)
			}
			waitForGatewayClientCount(t, g, 1)
			_ = conn.Close()
			waitForGatewayClientCount(t, g, 0)
		})
	}
}

// TestHandleConnection_AllowsBoundPreviewOriginWithInternalHost pins the
// preview gateway handshake: the assigned public origin is trusted even though
// the proxy forwards an internal host, and every other origin is rejected.
func TestHandleConnection_AllowsBoundPreviewOriginWithInternalHost(t *testing.T) {
	policy, err := httpmw.ParseOriginPolicy("https://preview.example")
	if err != nil {
		t.Fatalf("ParseOriginPolicy: %v", err)
	}
	bindPolicy := func(c *gin.Context) {
		c.Request = c.Request.WithContext(httpmw.WithOriginPolicy(c.Request.Context(), policy))
		c.Next()
	}
	g, wsURL := startWSGatewayWithMiddleware(t, bindPolicy)
	internalOrigin := "http" + strings.TrimSuffix(strings.TrimPrefix(wsURL, "ws"), "/ws")

	conn, resp, err := dialWS(t, wsURL, "https://preview.example")
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("assigned preview origin failed the handshake (status %d): %v", status, err)
	}
	waitForGatewayClientCount(t, g, 1)
	_ = conn.Close()
	waitForGatewayClientCount(t, g, 0)

	for name, origin := range map[string]string{
		"internal origin": internalOrigin,
		"foreign origin":  "https://attacker.example",
	} {
		t.Run(name, func(t *testing.T) {
			conn, resp, err := dialWS(t, wsURL, origin)
			if err == nil {
				_ = conn.Close()
				t.Fatalf("expected origin %q to be rejected", origin)
			}
			if resp == nil || resp.StatusCode != http.StatusForbidden {
				t.Fatalf("origin %q status = %v, want %d", origin, resp, http.StatusForbidden)
			}
		})
	}
}
