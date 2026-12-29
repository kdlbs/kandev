package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/journal"
)

func TestDeliveryClientStatusErrors(t *testing.T) {
	for _, body := range []string{"", " ", "null", "{"} {
		t.Run(body, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(body))
			}))
			t.Cleanup(server.Close)
			host, port := splitTestServerHostPort(t, server)
			c := NewClient(host, port, newTestLogger())
			if _, err := c.GetDeliveryStatus(context.Background(), ""); err == nil {
				t.Fatal("invalid status response accepted")
			}
			if _, ok := c.DeliveryRecoveryDescriptor(); ok {
				t.Fatal("invalid status populated recovery cache")
			}
		})
	}
}

func TestDeliveryClientCursorView(t *testing.T) {
	var replaced atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := "first"
		if replaced.Load() {
			id = "replacement"
		}
		if r.URL.Query().Get("stream_id") != "stream" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(DeliveryStatus{
			ProcessManagerID: id, StreamID: "stream", HarnessGeneration: 1,
			StorageCapability:   journal.StorageCapability{Version: journal.CurrentVersion, Durable: true, ReplayBytes: 1024},
			ScheduledOperations: []journal.ScheduledOperationSummary{{OperationID: "scheduled", Started: true}},
		})
	}))
	t.Cleanup(server.Close)
	host, port := splitTestServerHostPort(t, server)
	c := NewClient(host, port, newTestLogger())
	ctx := context.Background()
	if _, err := c.GetDeliveryCursorStatus(ctx, "stream"); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.DeliveryRecoveryDescriptor(); ok || c.ProcessManagerID() != "first" || c.DeliveryReplayPageLimit(8) != 8 {
		t.Fatal("cold cursor read must supply transport metadata only")
	}
	if _, err := c.GetDeliveryStatus(ctx, "stream"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetDeliveryCursorStatus(ctx, "stream"); err != nil {
		t.Fatal(err)
	}
	if full, ok := c.DeliveryRecoveryDescriptor(); !ok || len(full.ScheduledOperations) != 1 {
		t.Fatal("same-owner cursor read invalidated full descriptor")
	}
	replaced.Store(true)
	if _, err := c.GetDeliveryCursorStatus(ctx, "stream"); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.DeliveryRecoveryDescriptor(); ok || c.ProcessManagerID() != "replacement" {
		t.Fatal("manager replacement left stale identity or full descriptor")
	}
}

// @covers AC-PLATFORM-BACKLOG-RESUME-001.1
func TestDeliveryClientConcurrentStatusViews(t *testing.T) {
	for _, test := range []struct {
		name      string
		fullOwner string
		wantErr   bool
	}{
		{"same owner", "owner", false},
		{"replaced owner", "previous", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			entered, release := make(chan struct{}), make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				status := DeliveryStatus{ProcessManagerID: "owner", StreamID: "stream", HarnessGeneration: 1}
				if r.URL.Query().Get("view") == "" {
					close(entered)
					<-release
					status.ProcessManagerID = test.fullOwner
					status.ScheduledOperations = []journal.ScheduledOperationSummary{{OperationID: "scheduled", Started: true}}
				}
				_ = json.NewEncoder(w).Encode(status)
			}))
			t.Cleanup(server.Close)
			host, port := splitTestServerHostPort(t, server)
			c := NewClient(host, port, newTestLogger())
			ctx := context.Background()
			full := make(chan error, 1)
			go func() {
				_, err := c.GetDeliveryStatus(ctx, "stream")
				full <- err
			}()
			<-entered
			_, cursorErr := c.GetDeliveryCursorStatus(ctx, "stream")
			close(release)
			if cursorErr != nil {
				t.Fatal(cursorErr)
			}
			if err := <-full; (err != nil) != test.wantErr {
				t.Fatalf("overtaken full read error = %v, want error %t", err, test.wantErr)
			}
			descriptor, ok := c.DeliveryRecoveryDescriptor()
			if ok == test.wantErr || (ok && len(descriptor.ScheduledOperations) != 1) {
				t.Fatalf("cached full descriptor = %+v, %t", descriptor, ok)
			}
			if c.ProcessManagerID() != "owner" {
				t.Fatalf("process manager = %q", c.ProcessManagerID())
			}
		})
	}
}
