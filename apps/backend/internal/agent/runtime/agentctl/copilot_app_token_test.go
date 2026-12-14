package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types"
)

func TestStartWithCopilotAppTokenSendsOneShotFieldOnly(t *testing.T) {
	var startBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/identity":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"capabilities": []string{types.CopilotAppCredentialCapability},
			})
		case "/api/v1/start":
			_ = json.NewDecoder(r.Body).Decode(&startBody)
			_, _ = w.Write([]byte(`{"success":true,"command":"copilot acp"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	command, err := newHTTPOnlyClient(server.URL).StartWithCopilotAppToken(context.Background(), "ghu_start_sentinel")
	if err != nil || command != "copilot acp" {
		t.Fatalf("StartWithCopilotAppToken() = %q, %v", command, err)
	}
	if startBody["copilot_app_token"] != "ghu_start_sentinel" {
		t.Fatalf("start body = %#v", startBody)
	}
	if _, ok := startBody["env"]; ok {
		t.Fatalf("start body leaked a shared environment: %#v", startBody)
	}
}

func TestStartWithCopilotAppTokenRequiresCapability(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/identity" {
			_, _ = w.Write([]byte(`{"capabilities":[]}`))
			return
		}
		t.Errorf("unexpected request %s", r.URL.Path)
	}))
	defer server.Close()

	if _, err := newHTTPOnlyClient(server.URL).StartWithCopilotAppToken(context.Background(), "ghu_token"); err == nil {
		t.Fatal("start without helper capability succeeded")
	}
}
