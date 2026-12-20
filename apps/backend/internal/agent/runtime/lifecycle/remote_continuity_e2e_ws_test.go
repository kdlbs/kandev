//go:build sprites_e2e || remote_continuity_e2e

package lifecycle

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type remoteContinuityWSRequestFrame struct {
	ID            string `json:"id"`
	Type          string `json:"type"`
	Action        string `json:"action"`
	PayloadMarker string `json:"-"`
	Payload       struct {
		Marker string `json:"marker"`
	} `json:"payload"`
}

type remoteContinuityWSCall struct {
	socket *websocket.Conn
	ID     string
	Action string
}

func (c *remoteContinuityController) openWSRequest(ctx context.Context, action string, payload any) (*remoteContinuityWSCall, error) {
	if ctx == nil || c.BaseURL == "" {
		return nil, fmt.Errorf("continuity WebSocket request identity is incomplete")
	}
	target := c.WSURL
	if target == "" {
		target = c.BaseURL
	}
	endpoint := "ws" + strings.TrimPrefix(target, "http") + "/ws"
	requestID := fmt.Sprintf("continuity-%d", time.Now().UnixNano())
	header := http.Header{"Origin": []string{c.BaseURL}}
	socket, _, err := (&websocket.Dialer{HandshakeTimeout: remoteContinuityRequestTimeout}).DialContext(ctx, endpoint, header)
	if err != nil {
		return nil, err
	}
	request := map[string]any{
		"id": requestID, "type": "request", "action": action, "payload": payload,
		"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
	}
	_ = socket.SetWriteDeadline(time.Now().Add(remoteContinuityRequestTimeout))
	if err := socket.WriteJSON(request); err != nil {
		_ = socket.Close()
		return nil, err
	}
	return &remoteContinuityWSCall{socket: socket, ID: requestID, Action: action}, nil
}

func (c *remoteContinuityWSCall) Close() error {
	if c == nil || c.socket == nil {
		return nil
	}
	return c.socket.Close()
}

func (c *remoteContinuityWSCall) ReadResponse(ctx context.Context) (json.RawMessage, error) {
	if c == nil || c.socket == nil || ctx == nil {
		return nil, fmt.Errorf("continuity WebSocket response identity is incomplete")
	}
	deadline := time.Now().Add(60 * time.Second)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	if err := c.socket.SetReadDeadline(deadline); err != nil {
		return nil, err
	}
	for {
		var message struct {
			ID      string          `json:"id"`
			Type    string          `json:"type"`
			Payload json.RawMessage `json:"payload"`
		}
		if err := c.socket.ReadJSON(&message); err != nil {
			return nil, err
		}
		if message.ID != c.ID {
			continue
		}
		if message.Type == "error" {
			return nil, fmt.Errorf("continuity WebSocket %s request failed", c.Action)
		}
		return message.Payload, nil
	}
}

func newRemoteContinuityTestWS(t *testing.T, respond func(remoteContinuityWSRequestFrame) ([]byte, bool)) *httptest.Server {
	t.Helper()
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connection, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = connection.Close() }()
		for {
			var request remoteContinuityWSRequestFrame
			if err := connection.ReadJSON(&request); err != nil {
				return
			}
			request.PayloadMarker = request.Payload.Marker
			response, ok := respond(request)
			if !ok {
				continue
			}
			_ = connection.WriteMessage(websocket.TextMessage, response)
		}
	}))
	return server
}

type remoteContinuityLateResponseProxy struct {
	server      *httptest.Server
	firstHeld   chan struct{}
	release     chan struct{}
	connection  atomic.Int32
	holdOnce    sync.Once
	releaseOnce sync.Once
}

func newRemoteContinuityLateResponseProxy(t *testing.T, upstreamBaseURL string) *remoteContinuityLateResponseProxy {
	t.Helper()
	proxy := &remoteContinuityLateResponseProxy{firstHeld: make(chan struct{}), release: make(chan struct{})}
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	proxy.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connectionNumber := proxy.connection.Add(1)
		client, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = client.Close() }()
		upstreamURL := "ws" + strings.TrimPrefix(upstreamBaseURL, "http") + "/ws"
		upstreamHeader := http.Header{"Origin": []string{upstreamBaseURL}}
		upstream, _, err := (&websocket.Dialer{HandshakeTimeout: remoteContinuityRequestTimeout}).Dial(upstreamURL, upstreamHeader)
		if err != nil {
			return
		}
		defer func() { _ = upstream.Close() }()
		forwardDone := make(chan struct{})
		go func() {
			defer close(forwardDone)
			for {
				messageType, payload, readErr := client.ReadMessage()
				if readErr != nil {
					return
				}
				if writeErr := upstream.WriteMessage(messageType, payload); writeErr != nil {
					return
				}
			}
		}()
		for {
			messageType, payload, readErr := upstream.ReadMessage()
			if readErr != nil {
				return
			}
			if connectionNumber == 1 && websocketResponseID(payload) != "" {
				proxy.holdOnce.Do(func() { close(proxy.firstHeld) })
				select {
				case <-proxy.release:
				case <-forwardDone:
					return
				}
			}
			if writeErr := client.WriteMessage(messageType, payload); writeErr != nil {
				return
			}
		}
	}))
	t.Cleanup(proxy.Close)
	return proxy
}

func websocketResponseID(payload []byte) string {
	var response struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(payload, &response) != nil {
		return ""
	}
	return response.ID
}

func (p *remoteContinuityLateResponseProxy) URL() string {
	return p.server.URL
}

func (p *remoteContinuityLateResponseProxy) ReleaseFirstResponse() {
	p.holdOnce.Do(func() { close(p.firstHeld) })
	p.releaseOnce.Do(func() { close(p.release) })
}

func (p *remoteContinuityLateResponseProxy) Close() {
	if p == nil {
		return
	}
	p.ReleaseFirstResponse()
	p.server.Close()
}
