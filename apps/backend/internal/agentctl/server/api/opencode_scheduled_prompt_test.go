package api

import (
	"context"
	"sync"
	"testing"
	"time"

	ws "github.com/kandev/kandev/pkg/websocket"
)

type scheduledReservationAdapter struct {
	promptErrorAdapter
	mu           sync.Mutex
	blocked      bool
	reservations int
	releases     int
}

func (a *scheduledReservationAdapter) ReserveOpenCodePluginPrompt() (func(), bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.blocked {
		return nil, false
	}
	a.reservations++
	var once sync.Once
	return func() {
		once.Do(func() {
			a.mu.Lock()
			a.releases++
			a.mu.Unlock()
		})
	}, true
}

func (a *scheduledReservationAdapter) releaseCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.releases
}

func TestHandleWSPromptFencesScheduledTurnUntilPublication(t *testing.T) {
	server := newTestServer(t)
	prompted := make(chan uint64, 1)
	adapter := &scheduledReservationAdapter{
		promptErrorAdapter: promptErrorAdapter{sessionID: "session-1", prompted: prompted},
		blocked:            true,
	}
	server.procMgr.SetAdapterForTest(adapter)

	msg, err := ws.NewRequest("req-1", "agent.prompt", PromptRequest{
		Text: "hello", PromptGeneration: 7,
	})
	if err != nil {
		t.Fatal(err)
	}
	resp := server.handleWSPrompt(context.Background(), msg)
	if resp.Type != ws.MessageTypeError {
		t.Fatalf("conflict response type = %q, want error", resp.Type)
	}
	var conflict ws.ErrorPayload
	if err := resp.ParsePayload(&conflict); err != nil {
		t.Fatal(err)
	}
	if conflict.Code != ws.ErrorCodeConflict || conflict.Details["kind"] != "scheduled_turn_active" {
		t.Fatalf("conflict = %#v", conflict)
	}
	select {
	case generation := <-prompted:
		t.Fatalf("blocked prompt dispatched with generation %d", generation)
	case <-time.After(100 * time.Millisecond):
	}

	adapter.mu.Lock()
	adapter.blocked = false
	adapter.mu.Unlock()
	resp = server.handleWSPrompt(context.Background(), msg)
	if resp.Type != ws.MessageTypeResponse {
		t.Fatalf("admitted response type = %q, want response", resp.Type)
	}
	select {
	case generation := <-prompted:
		if generation != 7 {
			t.Fatalf("prompt generation = %d, want 7", generation)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("admitted prompt was not dispatched after scheduled release")
	}
	deadline := time.Now().Add(2 * time.Second)
	for adapter.releaseCount() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if adapter.releaseCount() != 1 {
		t.Fatalf("prompt reservation releases = %d, want 1", adapter.releaseCount())
	}
}
