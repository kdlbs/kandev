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

	// Requests run concurrently, so an older one can finish last.
	replace(`{"generation":4,"session_ids":["sess-a"]}`)
	replace(`{"generation":3,"session_ids":["sess-a"],"detail":true}`)
	replace(`{"generation":3,"session_ids":["sess-b"]}`)
	if len(tracker.replaced) != 2 || tracker.released != 1 || len(client.resourceSessions) != 1 {
		t.Fatalf("an older request changed newer demand: %#v", tracker)
	}
	replace(`{"generation":6,"session_ids":[]}`)
	replace(`{"generation":5,"session_ids":["sess-a"]}`)
	if len(tracker.replaced) != 2 || tracker.released != 2 || client.resourceSessions != nil {
		t.Fatalf("an older request revived released demand: %#v", tracker)
	}

	// A frame for a session the connection no longer wants is not queued.
	queued := len(client.send)
	client.hub.DeliverResource(client.ID, "sess-a", metrics.ResourceFrame{SessionID: "sess-a"})
	if len(client.send) != queued {
		t.Fatal("delivered a released session")
	}
}
