package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestTurnProcessGroupRoutesFailClosed(t *testing.T) {
	server := newTestServer(t)

	listBody, err := json.Marshal(streams.TurnProcessGroupListRequest{
		TurnStartedAt: time.Now().Add(-time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}
	listRequest := httptest.NewRequest(
		http.MethodPost, "/api/v1/agent/background-work/process-groups", bytes.NewReader(listBody),
	)
	listRequest.Header.Set("Content-Type", "application/json")
	listResponse := httptest.NewRecorder()
	server.router.ServeHTTP(listResponse, listRequest)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d: %s", listResponse.Code, http.StatusOK, listResponse.Body.String())
	}
	var listed streams.TurnProcessGroupListResponse
	if err := json.Unmarshal(listResponse.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if listed.Status != streams.TurnProcessGroupListUnknown {
		t.Fatalf("list status = %q, want unknown", listed.Status)
	}

	actionBody := []byte(`{"work_id":"turn-process-group:stale","run_id":"hold-revision","action":"stop","data":"kandev_process_group:stale"}`)
	actionRequest := httptest.NewRequest(
		http.MethodPost, "/api/v1/agent/background-work/action", bytes.NewReader(actionBody),
	)
	actionRequest.Header.Set("Content-Type", "application/json")
	actionResponse := httptest.NewRecorder()
	server.router.ServeHTTP(actionResponse, actionRequest)
	if actionResponse.Code != http.StatusOK {
		t.Fatalf("stop status = %d, want %d: %s", actionResponse.Code, http.StatusOK, actionResponse.Body.String())
	}
	var stopped streams.BackgroundWorkActionResponse
	if err := json.Unmarshal(actionResponse.Body.Bytes(), &stopped); err != nil {
		t.Fatal(err)
	}
	if stopped.Success || !stopped.Uncertain {
		t.Fatalf("stale handle response = %+v, want failed and retryable", stopped)
	}
}
