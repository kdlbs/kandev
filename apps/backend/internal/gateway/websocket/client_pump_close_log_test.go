package websocket

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	gorillaws "github.com/gorilla/websocket"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/logger"
)

// runClientPumps connects a browser to a Client, lets end finish the
// connection, and returns the log records after both pumps returned.
func runClientPumps(t *testing.T, end func(*Client, *gorillaws.Conn)) *observer.ObservedLogs {
	t.Helper()
	core, logs := observer.New(zapcore.DebugLevel)
	log, err := logger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatalf("NewFromZap: %v", err)
	}
	hub := NewHub(nil, log)
	hubCtx, cancelHub := context.WithCancel(context.Background())
	hubDone := make(chan struct{})
	go func() {
		defer close(hubDone)
		hub.Run(hubCtx)
	}()
	t.Cleanup(func() {
		cancelHub()
		<-hubDone
	})

	ready := make(chan *Client, 1)
	pumpsDone := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, upgradeErr := testWSUpgrader.Upgrade(w, r, nil)
		if upgradeErr != nil {
			return
		}
		client := NewClient("client-1", authn.Identity{}, conn, hub, log)
		hub.Register(client)
		ready <- client
		writeDone := make(chan struct{})
		go func() {
			defer close(writeDone)
			client.WritePump()
		}()
		client.ReadPump(r.Context())
		client.closeSend()
		<-writeDone
		close(pumpsDone)
	}))
	t.Cleanup(srv.Close)

	browser, resp, err := gorillaws.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		t.Fatalf("dial gateway: %v", err)
	}
	t.Cleanup(func() { _ = browser.Close() })
	end(<-ready, browser)
	select {
	case <-pumpsDone:
	case <-time.After(wsTestTimeout):
		t.Fatalf("client pumps did not return within %s", wsTestTimeout)
	}
	return logs
}

func TestReadPumpReportsServerCloseWithoutError(t *testing.T) {
	logs := runClientPumps(t, func(client *Client, _ *gorillaws.Conn) { client.closeSend() })

	if errors := logs.FilterLevelExact(zapcore.ErrorLevel).All(); len(errors) != 0 {
		t.Fatalf("a close by this side logged errors: %v", errors)
	}
	entries := logs.FilterMessage("WebSocket closed by server").All()
	if len(entries) != 1 {
		t.Fatalf("server close entries = %d, want 1", len(entries))
	}
	if got := entries[0].ContextMap()["reason"]; got != "send_closed" {
		t.Errorf("reason = %v, want %q", got, "send_closed")
	}
}

func TestReadPumpReportsLostPeerWithTiming(t *testing.T) {
	logs := runClientPumps(t, func(_ *Client, browser *gorillaws.Conn) { _ = browser.NetConn().Close() })

	entries := logs.FilterMessage("WebSocket read error").FilterLevelExact(zapcore.ErrorLevel).All()
	if len(entries) != 1 {
		t.Fatalf("read error entries = %d, want 1", len(entries))
	}
	fields := entries[0].ContextMap()
	if fields["outcome"] != deliveryOutcomeAbnormal {
		t.Errorf("outcome = %v, want %q", fields["outcome"], deliveryOutcomeAbnormal)
	}
	for _, key := range []string{"connection_age_ms", "since_last_received_ms"} {
		if _, ok := fields[key].(int64); !ok {
			t.Errorf("%s = %v, want a duration", key, fields[key])
		}
	}
}

func TestReadPumpKeepsNormalPeerCloseSilent(t *testing.T) {
	logs := runClientPumps(t, func(_ *Client, browser *gorillaws.Conn) {
		_ = browser.WriteControl(gorillaws.CloseMessage,
			gorillaws.FormatCloseMessage(gorillaws.CloseGoingAway, ""), time.Now().Add(time.Second))
	})

	for _, message := range []string{"WebSocket read error", "WebSocket closed by server"} {
		if got := logs.FilterMessage(message).Len(); got != 0 {
			t.Errorf("%q entries = %d, want none", message, got)
		}
	}
}
