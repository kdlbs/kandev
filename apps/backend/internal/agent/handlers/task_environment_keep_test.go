package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func pendingPayload(t *testing.T, reader fakeTaskEnvironmentReader) map[string]any {
	t.Helper()
	checker := &fakeConflictChecker{
		recorded: true, revision: "rev-now",
		pending: []runtimeenv.KeyChange{{Key: "API_URL", Change: runtimeenv.KeyChanged, Cause: runtimeenv.CauseDefinition}},
	}
	h := NewTaskEnvironmentHandlers(nil, checker, reader, newTestLogger())
	msg, _ := ws.NewRequest("id", ws.ActionTaskEnvironmentPending, map[string]string{"session_id": "session-1"})
	response, err := h.wsTaskEnvironmentPending(context.Background(), msg)
	if err != nil || response.Type != ws.MessageTypeResponse {
		t.Fatalf("response = %+v, %v", response, err)
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestTaskEnvironmentPendingReportsTheKeptRevision(t *testing.T) {
	notKept := pendingPayload(t, fakeTaskEnvironmentReader{keptRevision: "rev-before"})
	if notKept["revision"] != "rev-now" || notKept["kept"] != nil {
		t.Fatalf("older kept revision: payload = %v, want revision rev-now and no kept", notKept)
	}
	kept := pendingPayload(t, fakeTaskEnvironmentReader{keptRevision: "rev-now"})
	if kept["revision"] != "rev-now" || kept["kept"] != true {
		t.Fatalf("current kept revision: payload = %v, want kept", kept)
	}
	failed := pendingPayload(t, fakeTaskEnvironmentReader{keptErr: errors.New("db down")})
	if failed["kept"] != nil || len(failed["keys"].([]any)) != 1 {
		t.Fatalf("kept lookup failure: payload = %v, want the warning shown", failed)
	}
}

func keepRequest(t *testing.T, reader fakeTaskEnvironmentReader, payload map[string]any) *ws.Message {
	t.Helper()
	h := NewTaskEnvironmentHandlers(nil, &fakeConflictChecker{}, reader, newTestLogger())
	msg, _ := ws.NewRequest("id", ws.ActionTaskEnvironmentKeep, payload)
	response, err := h.wsTaskEnvironmentKeep(context.Background(), msg)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func TestTaskEnvironmentKeepStoresAndClearsTheRevision(t *testing.T) {
	var keeps []string
	reader := fakeTaskEnvironmentReader{keeps: &keeps}
	kept := keepRequest(t, reader, map[string]any{"session_id": "session-1", "revision": "rev-now", "keep": true})
	cleared := keepRequest(t, reader, map[string]any{"session_id": "session-1", "revision": "rev-now", "keep": false})
	if kept.Type != ws.MessageTypeResponse || cleared.Type != ws.MessageTypeResponse {
		t.Fatalf("responses = %s / %s", kept.Payload, cleared.Payload)
	}
	if !reflect.DeepEqual(keeps, []string{"rev-now", ""}) {
		t.Fatalf("stored revisions = %q, want rev-now then cleared", keeps)
	}
	if string(kept.Payload) != `{"kept":true}` || string(cleared.Payload) != `{"kept":false}` {
		t.Fatalf("payloads = %s / %s", kept.Payload, cleared.Payload)
	}
}

func TestTaskEnvironmentKeepRejectsBadRequestsWithoutLeaks(t *testing.T) {
	var keeps []string
	missing := keepRequest(t, fakeTaskEnvironmentReader{keeps: &keeps}, map[string]any{"session_id": "session-1", "keep": true})
	if missing.Type != ws.MessageTypeError || len(keeps) != 0 {
		t.Fatalf("keep without revision = %s, stored %q", missing.Payload, keeps)
	}
	foreign := keepRequest(t, fakeTaskEnvironmentReader{keepErr: repoerrors.ErrTaskNotFound},
		map[string]any{"session_id": "session-1", "revision": "rev-now", "keep": true})
	if foreign.Type != ws.MessageTypeError || !strings.Contains(string(foreign.Payload), "NOT_FOUND") {
		t.Fatalf("foreign keep = %s, want not found", foreign.Payload)
	}
	broken := keepRequest(t, fakeTaskEnvironmentReader{keepErr: errors.New("sqlite: /var/lib/kandev locked")},
		map[string]any{"session_id": "session-1", "revision": "rev-now", "keep": true})
	if broken.Type != ws.MessageTypeError || strings.Contains(string(broken.Payload), "/var/lib") {
		t.Fatalf("failed keep = %s, want a generic error", broken.Payload)
	}
}
