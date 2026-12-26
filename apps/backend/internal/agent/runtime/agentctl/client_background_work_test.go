package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestListTurnProcessGroupsUsesTypedAgentctlRoute(t *testing.T) {
	startedAt := time.Now().UTC().Truncate(time.Second)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/agent/background-work/process-groups" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		var req streams.TurnProcessGroupListRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		if !req.TurnStartedAt.Equal(startedAt) || len(req.Candidates) != 1 ||
			req.Candidates[0].WorkID != "reported-shell" {
			t.Errorf("request payload = %+v", req)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"known","groups":[{"handle":"opaque","command":"sleep 30","started_at":"2026-12-24T20:00:00Z","stop_available":true}]}`))
	}))
	defer server.Close()

	client := &Client{baseURL: server.URL, httpClient: server.Client()}
	response, err := client.ListTurnProcessGroups(context.Background(), streams.TurnProcessGroupListRequest{
		TurnStartedAt: startedAt,
		Candidates: []streams.TurnProcessGroupMatchCandidate{{
			WorkID: "reported-shell", Command: "sleep 30", StartedAt: startedAt,
		}},
	})
	if err != nil {
		t.Fatalf("ListTurnProcessGroups: %v", err)
	}
	if response.Status != streams.TurnProcessGroupListKnown ||
		len(response.Groups) != 1 || response.Groups[0].Handle != "opaque" {
		t.Fatalf("response = %+v", response)
	}
}
