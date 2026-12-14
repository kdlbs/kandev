package client

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/envfile"
	"github.com/kandev/kandev/internal/agentctl/types"
)

func TestListEnvFilesDecodesListing(t *testing.T) {
	srv, got := captureServer(t, jsonResponder(http.StatusOK, `{"truncated":true,"files":[{"path":".env","kind":"shared","tracked":false,"sha256":"a","entries":[{"key":"A","value":"1","line":1,"editable":true}]}]}`))
	listing, err := newHTTPOnlyClient(srv.URL).ListEnvFiles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Method != http.MethodGet || got.Path != "/api/v1/workspace/env-files" {
		t.Fatalf("request = %s %s", got.Method, got.Path)
	}
	if !listing.Truncated || listing.Files[0].Kind != types.EnvFileKindShared || listing.Files[0].Entries[0].Value != "1" {
		t.Fatalf("listing = %+v", listing)
	}
}

func TestListEnvFilesRejectsNonOKStatus(t *testing.T) {
	srv, _ := captureServer(t, jsonResponder(http.StatusInternalServerError, `{}`))
	if _, err := newHTTPOnlyClient(srv.URL).ListEnvFiles(context.Background()); err == nil {
		t.Fatal("expected error")
	}
}

func TestEditEnvFilePostsRequestAndPassesCodedRejections(t *testing.T) {
	request := types.EnvFileEditRequest{Path: ".env", ExpectedSHA256: "a", Ops: []envfile.Op{{Op: envfile.OpRemove, Key: "A"}}}

	srv, got := captureServer(t, jsonResponder(http.StatusOK, `{"file":{"path":".env","kind":"worktree","entries":[]}}`))
	response, err := newHTTPOnlyClient(srv.URL).EditEnvFile(context.Background(), request)
	if err != nil || response.File == nil || response.File.Path != ".env" {
		t.Fatalf("response = %+v, err = %v", response, err)
	}
	var sent types.EnvFileEditRequest
	if err := json.Unmarshal(got.Body, &sent); err != nil || got.Path != "/api/v1/workspace/env-files/edit" || sent.Ops[0].Key != "A" {
		t.Fatalf("sent %s %s: %+v (%v)", got.Method, got.Path, sent, err)
	}

	conflict, _ := captureServer(t, jsonResponder(http.StatusConflict, `{"code":"conflict","error":"changed"}`))
	response, err = newHTTPOnlyClient(conflict.URL).EditEnvFile(context.Background(), request)
	if err != nil || response.Code != types.EnvFileCodeConflict {
		t.Fatalf("conflict response = %+v, err = %v", response, err)
	}

	broken, _ := captureServer(t, jsonResponder(http.StatusBadGateway, `not json`))
	if _, err := newHTTPOnlyClient(broken.URL).EditEnvFile(context.Background(), request); err == nil {
		t.Fatal("expected error for an uncoded failure")
	}
}
