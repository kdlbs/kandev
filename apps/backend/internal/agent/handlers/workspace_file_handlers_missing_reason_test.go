package handlers

import (
	"context"
	"net/http"
	"testing"

	ws "github.com/kandev/kandev/pkg/websocket"
)

func TestWorkspaceFileHandlersFileContentNotFoundReportsReason(t *testing.T) {
	h := workspaceHandlerServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"file not found"}`))
	})
	msg, err := ws.NewRequest("id", ws.ActionWorkspaceFileContentGet, map[string]any{
		"session_id": "s",
		"path":       "gone.go",
	})
	if err != nil {
		t.Fatal(err)
	}
	response, err := h.wsGetFileContent(context.Background(), msg)
	if err != nil {
		t.Fatalf("wsGetFileContent returned error: %v", err)
	}
	assertWorkspaceContentSearchErrorCode(t, response, ws.ErrorCodeNotFound)
	var payload ws.ErrorPayload
	if err := response.ParsePayload(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Details["reason"] != "file_not_found" {
		t.Fatalf("details = %#v, want reason file_not_found", payload.Details)
	}
}
