package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func envFileHandlers(t *testing.T, handler http.HandlerFunc) *TaskEnvironmentHandlers {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	u, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(u.Port())
	execution := &lifecycle.AgentExecution{SessionID: "session-1"}
	execution.SetAgentCtlClientForTesting(agentctl.NewClient(u.Hostname(), port, newTestLogger()))
	lookup := &mockExecutionLookup{executions: map[string]*lifecycle.AgentExecution{"session-1": execution}}
	return NewTaskEnvironmentHandlers(lookup, nil, fakeTaskEnvironmentReader{}, newTestLogger())
}

func TestEnvFilesListProxiesAgentctl(t *testing.T) {
	h := envFileHandlers(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/workspace/env-files" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"truncated":false,"files":[{"path":".env","kind":"worktree","entries":[]}]}`))
	})
	msg, _ := ws.NewRequest("id", ws.ActionWorkspaceEnvFilesList, map[string]any{"session_id": "session-1"})
	response, err := h.wsListEnvFiles(context.Background(), msg)
	if err != nil || response.Type != ws.MessageTypeResponse {
		t.Fatalf("response = %+v, %v", response, err)
	}
	var listing types.EnvFileListing
	if err := json.Unmarshal(response.Payload, &listing); err != nil || len(listing.Files) != 1 {
		t.Fatalf("listing = %+v (%v)", listing, err)
	}
}

func TestEnvFilesEditForwardsRequestAndCodedRejection(t *testing.T) {
	var sent types.EnvFileEditRequest
	h := envFileHandlers(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&sent)
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"code":"conflict","error":"changed"}`))
	})
	msg, _ := ws.NewRequest("id", ws.ActionWorkspaceEnvFilesEdit, map[string]any{
		"session_id": "session-1", "repository_name": "api", "path": ".env", "expected_sha256": "a",
		"ops": []map[string]string{{"op": "set", "key": "A", "value": "1"}},
	})
	response, err := h.wsEditEnvFile(context.Background(), msg)
	if err != nil || response.Type != ws.MessageTypeResponse {
		t.Fatalf("response = %+v, %v", response, err)
	}
	var body types.EnvFileEditResponse
	if err := json.Unmarshal(response.Payload, &body); err != nil || body.Code != types.EnvFileCodeConflict {
		t.Fatalf("body = %+v (%v)", body, err)
	}
	if sent.RepositoryName != "api" || sent.Path != ".env" || sent.ExpectedSHA256 != "a" || sent.Ops[0].Value != "1" {
		t.Fatalf("sent = %+v", sent)
	}
}

func TestEnvFilesValidateBeforeLookup(t *testing.T) {
	lookup := &countingWorkspaceExecutionLookup{}
	h := NewTaskEnvironmentHandlers(lookup, nil, fakeTaskEnvironmentReader{}, newTestLogger())
	cases := []struct {
		name    string
		action  string
		payload map[string]any
		invoke  func(*TaskEnvironmentHandlers, context.Context, *ws.Message) (*ws.Message, error)
	}{
		{"list session", ws.ActionWorkspaceEnvFilesList, map[string]any{}, (*TaskEnvironmentHandlers).wsListEnvFiles},
		{"edit session", ws.ActionWorkspaceEnvFilesEdit, map[string]any{"path": ".env"}, (*TaskEnvironmentHandlers).wsEditEnvFile},
		{"edit path", ws.ActionWorkspaceEnvFilesEdit, map[string]any{"session_id": "s"}, (*TaskEnvironmentHandlers).wsEditEnvFile},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msg, _ := ws.NewRequest("id", tc.action, tc.payload)
			response, _ := tc.invoke(h, context.Background(), msg)
			assertWorkspaceContentSearchErrorCode(t, response, ws.ErrorCodeValidation)
		})
	}
	if lookup.calls != 0 {
		t.Fatalf("lookup called %d times before validation", lookup.calls)
	}
}

func TestEnvFilesRejectUnauthorizedSessionBeforeLookup(t *testing.T) {
	lookup := &countingWorkspaceExecutionLookup{}
	h := NewTaskEnvironmentHandlers(lookup, nil, fakeTaskEnvironmentReader{}, newTestLogger())
	list, _ := ws.NewRequest("id", ws.ActionWorkspaceEnvFilesList, map[string]any{"session_id": "other"})
	response, _ := h.wsListEnvFiles(context.Background(), list)
	assertWorkspaceContentSearchErrorCode(t, response, ws.ErrorCodeNotFound)
	edit, _ := ws.NewRequest("id", ws.ActionWorkspaceEnvFilesEdit, map[string]any{"session_id": "other", "path": ".env"})
	response, _ = h.wsEditEnvFile(context.Background(), edit)
	assertWorkspaceContentSearchErrorCode(t, response, ws.ErrorCodeNotFound)
	if lookup.calls != 0 {
		t.Fatalf("lookup called %d times for an unauthorized session", lookup.calls)
	}
}
