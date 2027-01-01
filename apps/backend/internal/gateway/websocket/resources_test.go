package websocket

import (
	"context"
	"encoding/json"
	"testing"
	"time"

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
	replace(`{"generation":3,"session_ids":["sess-a"],"detail_session_ids":["sess-a"]}`)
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

type historyResourceTracker struct {
	recordingResourceTracker
	histories []metrics.ResourceHistory
	calls     int
}

func (t *historyResourceTracker) SessionHistories(sessionIDs []string) []metrics.ResourceHistory {
	t.calls++
	wanted := make(map[string]bool, len(sessionIDs))
	for _, sessionID := range sessionIDs {
		wanted[sessionID] = true
	}
	var out []metrics.ResourceHistory
	for _, history := range t.histories {
		if wanted[history.SessionID] {
			out = append(out, history)
		}
	}
	return out
}

func nextControlMessage(t *testing.T, client *Client) ws.Message {
	t.Helper()
	select {
	case frame := <-client.controlSend:
		var message ws.Message
		if err := json.Unmarshal(frame.data, &message); err != nil {
			t.Fatalf("decode control message: %v", err)
		}
		return message
	case frame := <-client.send:
		var message ws.Message
		if err := json.Unmarshal(frame.data, &message); err != nil {
			t.Fatalf("decode send message: %v", err)
		}
		return message
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for response")
		return ws.Message{}
	}
}

type recordingResourceLister struct {
	cursor string
	limit  int
	userID string
	calls  int
}

func (l *recordingResourceLister) ListResourceSessions(
	ctx context.Context, cursor string, limit int,
) (metrics.ResourceSessionPage, error) {
	l.calls++
	l.cursor = cursor
	l.limit = limit
	if identity, ok := authn.IdentityFromContext(ctx); ok {
		l.userID = identity.UserID
	}
	return metrics.ResourceSessionPage{
		Sessions: []metrics.ResourceSessionRow{{
			SessionID: "sess-a", TaskID: "task-a", TaskTitle: "Build", ExecutorLabel: "Local",
		}},
		NextCursor: "sess-a",
	}, nil
}

// @covers AC-PLATFORM-RESOURCES-004.2, AC-PLATFORM-RESOURCES-001.5
func TestResourceListReturnsAuthorizedPageWithoutSamplingLeases(t *testing.T) {
	fixture := newDispatchScopeFixture(t, authn.Identity{UserID: "user-a"})
	client := fixture.client
	tracker := &recordingResourceTracker{}
	lister := &recordingResourceLister{}
	client.hub.SetResourceInterestTracker(tracker)
	client.hub.SetResourceSessionLister(lister)
	client.hub.mu.Lock()
	client.hub.clients[client] = true
	client.hub.mu.Unlock()

	client.handleMessage(&ws.Message{
		ID: "1", Type: ws.MessageTypeRequest,
		Action:  ws.ActionSystemResourcesList,
		Payload: []byte(`{"cursor":"sess-0","limit":25}`),
	})
	message := nextControlMessage(t, client)
	var page metrics.ResourceSessionPage
	if err := json.Unmarshal(message.Payload, &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Sessions) != 1 || page.Sessions[0].TaskTitle != "Build" ||
		page.NextCursor != "sess-a" || lister.userID != "user-a" ||
		lister.cursor != "sess-0" || lister.limit != 25 {
		t.Fatalf("list page = %#v, lister = %#v", page, lister)
	}
	if len(tracker.replaced) != 0 || tracker.released != 0 {
		t.Fatalf("list acquired sampling leases: %#v", tracker)
	}

	client.handleMessage(&ws.Message{
		ID: "2", Type: ws.MessageTypeRequest,
		Action:  ws.ActionSystemResourcesList,
		Payload: []byte(`{"limit":51}`),
	})
	refused := nextControlMessage(t, client)
	if refused.Type == ws.MessageTypeResponse || lister.calls != 1 {
		t.Fatalf("oversized page was accepted: %s calls=%d", refused.Payload, lister.calls)
	}
}

// @covers AC-PLATFORM-RESOURCES-002.2
func TestResourceStreamReplaceCarriesAuthorizedHistoryOnce(t *testing.T) {
	fixture := newDispatchScopeFixture(t, authn.Identity{UserID: "user-a"})
	client := fixture.client
	tracker := &historyResourceTracker{histories: []metrics.ResourceHistory{{
		SessionID: "sess-a", ExecutionID: "exec-a", IntervalSeconds: 5,
		Samples: []metrics.HistorySample{{Time: 1000}},
	}}}
	client.hub.SetResourceInterestTracker(tracker)
	client.hub.mu.Lock()
	client.hub.clients[client] = true
	client.hub.mu.Unlock()

	client.handleMessage(&ws.Message{
		ID: "1", Type: ws.MessageTypeRequest,
		Action:  ws.ActionSystemResourcesReplace,
		Payload: []byte(`{"generation":1,"session_ids":["sess-a"]}`),
	})
	message := nextControlMessage(t, client)
	var payload struct {
		Success   bool                      `json:"success"`
		Histories []metrics.ResourceHistory `json:"histories"`
	}
	if err := json.Unmarshal(message.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.Success || len(payload.Histories) != 1 || payload.Histories[0].SessionID != "sess-a" {
		t.Fatalf("replace response = %#v, want authorized session history", payload)
	}

	client.handleMessage(&ws.Message{
		ID: "2", Type: ws.MessageTypeRequest,
		Action:  ws.ActionSystemResourcesReplace,
		Payload: []byte(`{"generation":2,"session_ids":["sess-a","sess-b"]}`),
	})
	refused := nextControlMessage(t, client)
	var refusedPayload map[string]json.RawMessage
	if err := json.Unmarshal(refused.Payload, &refusedPayload); err != nil {
		t.Fatal(err)
	}
	if _, ok := refusedPayload["histories"]; ok || tracker.calls != 1 {
		t.Fatalf("denied replace leaked history: %s calls=%d", refused.Payload, tracker.calls)
	}
}

// @covers AC-PLATFORM-RESOURCES-001.4
func TestValidResourceDemandAllowsPagePlusFocusedSession(t *testing.T) {
	ids := make([]string, 0, 51)
	for index := 0; index < 51; index++ {
		ids = append(ids, "session-"+string(rune('A'+index%26))+string(rune('a'+index/26)))
	}
	if !validResourceDemand(metrics.ResourceDemand{Generation: 1, SessionIDs: ids}) {
		t.Fatal("page of 50 leases plus the focused session was rejected")
	}
	oversized := append(append([]string(nil), ids...), make([]string, 450)...)
	for index := 51; index < len(oversized); index++ {
		oversized[index] = "extra-" + string(rune('A'+index%26)) + string(rune('a'+index/26))
	}
	if validResourceDemand(metrics.ResourceDemand{Generation: 1, SessionIDs: oversized[:501]}) {
		t.Fatal("oversized resource demand was accepted")
	}
	if !validResourceDemand(metrics.ResourceDemand{Generation: 1, SessionIDs: ids[:2], DetailSessionIDs: ids[:2]}) {
		t.Fatal("detail subset for multiple sessions was rejected")
	}
	if validResourceDemand(metrics.ResourceDemand{Generation: 1, SessionIDs: ids[:2], DetailSessionIDs: []string{ids[2]}}) {
		t.Fatal("detail session outside session_ids was accepted")
	}
	if validResourceDemand(metrics.ResourceDemand{Generation: 1, SessionIDs: ids[:2], DetailSessionIDs: []string{ids[0], ids[0]}}) {
		t.Fatal("duplicate detail session was accepted")
	}
}
