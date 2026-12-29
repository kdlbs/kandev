package websocket

import (
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/system/metrics"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type recordingResourceTracker struct {
	replaced []metrics.ResourceDemand
	released int
}

func (r *recordingResourceTracker) Replace(_ string, demand metrics.ResourceDemand) {
	r.replaced = append(r.replaced, demand)
}

func (r *recordingResourceTracker) Release(string) { r.released++ }

// @covers AC-PLATFORM-RESOURCES-001.2
func TestResourceStreamBatch(t *testing.T) {
	fixture := newDispatchScopeFixture(t, authn.Identity{UserID: "user-a"})
	client := fixture.client
	tracker := &recordingResourceTracker{}
	client.hub.SetResourceInterestTracker(tracker)
	client.hub.mu.Lock()
	client.hub.clients[client] = true
	client.hub.mu.Unlock()
	replace := func(payload string) {
		client.handleMessage(&ws.Message{
			ID: "1", Type: ws.MessageTypeRequest,
			Action: ws.ActionSystemResourcesReplace, Payload: []byte(payload),
		})
	}

	replace(`{"generation":1,"session_ids":["sess-a"]}`)
	if len(tracker.replaced) != 1 {
		t.Fatalf("owned session was not accepted: %#v", tracker)
	}
	replace(`{"generation":2,"session_ids":["sess-a","sess-b"]}`)
	if len(tracker.replaced) != 1 || tracker.released != 1 || client.resourceSessions != nil {
		t.Fatalf("mixed batch was not rejected and released: %#v", tracker)
	}

	// A frame for a session the connection no longer wants is not queued.
	queued := len(client.send)
	client.hub.DeliverResource(client.ID, "sess-a", metrics.ResourceFrame{SessionID: "sess-a"})
	if len(client.send) != queued {
		t.Fatal("delivered a released session")
	}
}
