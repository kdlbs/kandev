package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/journal"
)

func TestDeliveryAPIStatusCursorView(t *testing.T) {
	server, _, j := newDurableDeliveryTestServer(t)
	event := journal.Event{
		SessionID: "session-1", IncarnationID: "session-1", HarnessGeneration: 1,
		StreamID: "session-1", OperationID: "opencode-scheduled:job:1",
		Type: "turn_started", Payload: []byte(`{"session_id":"native"}`),
	}
	if _, err := j.Append(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	read := func(query string) journal.RecoveryDescriptor {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agent/delivery"+query, nil)
		req.Header.Set(journal.DeliveryProtocolHeader, "2")
		resp := httptest.NewRecorder()
		server.Router().ServeHTTP(resp, req)
		var status journal.RecoveryDescriptor
		if resp.Code != http.StatusOK {
			t.Fatalf("status %d: %s", resp.Code, resp.Body)
		}
		if err := json.Unmarshal(resp.Body.Bytes(), &status); err != nil {
			t.Fatal(err)
		}
		return status
	}
	full, cursor := read(""), read("?view=cursor")
	if len(full.ScheduledOperations) != 1 || len(cursor.ScheduledOperations) != 0 {
		t.Fatalf("scheduled operations: full %v, cursor %v", full.ScheduledOperations, cursor.ScheduledOperations)
	}
	if unknown := read("?view=other"); !reflect.DeepEqual(unknown, full) {
		t.Fatal("unknown view changed full status")
	}
	full.ScheduledOperations = nil
	if !reflect.DeepEqual(cursor, full) {
		t.Fatalf("cursor metadata differs: %+v vs %+v", cursor, full)
	}
}

func TestDeliveryAPIStatusErrors(t *testing.T) {
	server, _, _ := newDurableDeliveryTestServer(t)
	for _, view := range []string{"", "?view=cursor"} {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agent/delivery"+view, nil).WithContext(ctx)
		req.Header.Set(journal.DeliveryProtocolHeader, "2")
		resp := httptest.NewRecorder()
		server.Router().ServeHTTP(resp, req)
		if resp.Code != http.StatusRequestTimeout {
			t.Fatalf("cancelled status %s = %d: %s", view, resp.Code, resp.Body)
		}
	}
}
